package client

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/agentsapp"
	"github.com/stubbedev/lys/agents/agentsock"
	"github.com/stubbedev/lys/agents/internal/client/clientbus"
	"github.com/stubbedev/lys/agents/internal/client/locale"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/app"
)

const (
	fontPx     = 14
	busTimeout = 5 * time.Second
)

// SessionArg is the argument before a session to show.
const SessionArg = "--session"

// Start is what the program starts with: the window by itself for the zero
// Start.
type Start struct {
	// Wait has no window until one is asked for.
	Wait bool
	// New begins a session.
	New bool
	// Session is one to show, by its id or the beginning of it, and Folder the
	// absolute path of a project to.
	Session agentsapi.SessionID
	Folder  string
}

// args are s for the instance that runs already, which startOf reads.
func (s Start) args() []string {
	switch {
	case s.Wait:
		return []string{appcli.ServiceArg}
	case s.New:
		return []string{appcli.NewArg}
	case s.Session != "":
		return []string{SessionArg, string(s.Session)}
	case s.Folder != "":
		return []string{"", s.Folder}
	default:
		return nil
	}
}

func startOf(args []string) Start {
	if len(args) == 2 {
		if args[0] == SessionArg {
			return Start{Session: agentsapi.SessionID(args[1])}
		}
		return Start{Folder: args[1]}
	}
	return Start{Wait: slices.Contains(args, appcli.ServiceArg), New: slices.Contains(args, appcli.NewArg)}
}

// Run shows the window until it closes, or has the instance that runs already
// do so.
func Run(start Start) error {
	var forwarded func(args []string, token string)
	inv := app.Invocation{Token: os.Getenv(xdg.ActivationTokenEnv), Args: start.args()}
	ins, primary, err := app.ClaimInstance(app.InstanceConfig{
		AppID:         agentsapp.AppID,
		OnCommandLine: func(args []string, token string) { forwarded(args, token) },
	}, inv)
	switch {
	case err != nil:
		log.Printf("agents: single instance: %v", err)
	case !primary:
		return nil
	}
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("agents: load the desktop config: %w", err)
	}
	defer svc.Close()
	socket, err := agentsock.SocketPath(xdg.OS)
	if err != nil {
		return fmt.Errorf("agents: find the service: %w", err)
	}
	state, ok := xdg.OS.StateDir(agentsapi.Program)
	if !ok {
		return errors.New("agents: neither XDG_STATE_HOME nor HOME is an absolute path, so the window cannot remember its layout")
	}
	home, ok := xdg.OS.Home()
	if !ok {
		return errors.New("agents: HOME is not an absolute path")
	}
	term := func() (string, error) { return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv) }
	db := mime.Load(xdg.OS.DataSearchPath())
	apps := opener.NewIndex(xdg.OS, db)
	defer apps.Close()
	started, err := apptheme.Start(apptheme.App{Program: agentsapi.Program, ID: agentsapp.AppID}, svc, fontPx, app.WithOpener(opener.Opener(apps.Wait, term, spawn.New())))
	if err != nil {
		return fmt.Errorf("agents: %w", err)
	}
	defer started.Close()
	application, theme := started.App, started.Theme
	defer theme.Follow(svc.Subscribe, application.Invoke)()
	conn, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		return fmt.Errorf("agents: connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	t, service := locale.T(), agentsock.NewClient(socket)
	w := &window{app: application, theme: theme}
	w.host = &apphost.Host{App: application, Font: app.FontFallback(started.Face), Labels: apphost.Labels{
		Undo: t.Get("agents-undo"), Cancel: t.Get("agents-cancel"), Close: t.Get("agents-close"),
	}, Open: func() error { return w.show("", func(*Client) {}) }}
	defer w.host.Wait()
	look := widgets.Metrics{Font: w.host.Font, Scale: float64(svc.Config().Styling.Scale)}
	w.cfg = Config{
		Metrics: look,
		Host:    w.host, Service: service, Home: home,
		Pictures: preview.Sources{
			MIME: db, Fonts: htmlview.DesktopFonts(func() config.GeneralConfig { return svc.Config().General }, log.Default()),
			Pictures: preview.NewPictures(preview.PictureBudget),
		}, Sheet: theme.Sheet, KeySym: application.KeySym,
		Zone: time.Local, Now: time.Now, Environ: os.Environ, Log: log.Default(), Memory: remember.In[Remembered](state),
	}
	defer w.close()
	w.release = application.Hold()
	defer application.QuitOnSignal()()
	if err := w.start(startOf(inv.Args), inv.Token); err != nil {
		return err
	}
	release, err := clientbus.Serve(conn, caller{Client: service, w: w})
	if err != nil {
		return fmt.Errorf("agents: %w", err)
	}
	defer release()
	if ins != nil {
		forwarded = func(args []string, token string) {
			if err := w.start(startOf(args), token); err != nil {
				log.Print(err)
			}
		}
		ins.Bind(application)
	}
	return app.Ended(application.Run())
}

// window is the application's one window, opened when first asked for.
type window struct {
	app    *app.Application
	theme  *apptheme.Theme
	host   *apphost.Host
	cfg    Config
	client *Client
	// release lets the program end with its last window.
	release func()
}

func (w *window) start(s Start, token string) error {
	switch {
	case s.Wait:
		return nil
	case s.New:
		return w.show(token, (*Client).Begin)
	case s.Session != "":
		return w.show(token, func(c *Client) { c.Find(s.Session) })
	case s.Folder != "":
		return w.show(token, func(c *Client) { c.OpenProject(s.Folder) })
	default:
		return w.show(token, func(*Client) {})
	}
}

// show has the window at the front, and do show in it what was asked for.
func (w *window) show(token string, do func(*Client)) error {
	if w.client == nil {
		c := New(w.cfg)
		win, err := w.app.NewWindow(app.WindowConfig{
			Title: locale.T().Get("agents-title"), AppID: agentsapp.AppID, Width: windowWidth, Height: windowHeight,
			Background: w.theme.RenderPalette().Surface, Root: c.Root(), OnKey: c.OnKey(), OnActive: c.Active,
			OnClosed: func() {
				c.Close()
				w.client, w.host.Win = nil, nil
			},
		})
		if err != nil {
			c.Close()
			return fmt.Errorf("agents: window: %w", err)
		}
		w.release()
		w.host.Win, w.client = win, c
		c.Start()
	}
	do(w.client)
	if token != "" {
		w.host.Win.Activate(token)
		return nil
	}
	w.host.Win.RequestAttention()
	return nil
}

func (w *window) close() {
	if w.client != nil {
		w.client.Close()
	}
}

// caller is the window as others ask it over the bus.
type caller struct {
	*agentsock.Client
	w *window
}

func (a caller) show(token string, do func(*Client)) {
	a.w.app.Invoke(func() {
		if err := a.w.show(token, do); err != nil {
			log.Print(err)
		}
	})
}

// Open implements clientbus.Host.
func (a caller) Open(id agentsapi.SessionID, token string) {
	a.show(token, func(c *Client) { c.turnTo(id) })
}

// OpenProject implements clientbus.Host.
func (a caller) OpenProject(root, token string) {
	a.show(token, func(c *Client) { c.OpenProject(root) })
}

// Begin implements clientbus.Host.
func (a caller) Begin(token string) { a.show(token, (*Client).Begin) }
