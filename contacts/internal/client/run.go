package client

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/clientbus"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
)

const (
	fontPx     = 14
	busTimeout = 5 * time.Second
)

// Start is what the program starts with: the window by itself for the zero
// Start.
type Start struct {
	// Wait has no window until one is asked for.
	Wait bool
	// New begins a contact.
	New bool
	// Person is who to show, "" for nobody.
	Person contactsapi.CardID
	// Files are contacts to bring in, by their absolute paths.
	Files []string
}

func (s Start) args() []string {
	switch {
	case s.Wait:
		return []string{appcli.ServiceArg}
	case s.New:
		return []string{appcli.NewArg}
	case s.Person != "":
		return []string{addressOf(s.Person).String()}
	default:
		return s.Files
	}
}

func startOf(args []string) Start {
	if len(args) == 1 {
		if a, err := link.Parse(args[0]); err == nil {
			return Start{Person: contactsapi.CardID(a.ID)}
		}
	}
	switch {
	case slices.Equal(args, Start{Wait: true}.args()):
		return Start{Wait: true}
	case slices.Equal(args, Start{New: true}.args()):
		return Start{New: true}
	default:
		return Start{Files: args}
	}
}

// Run shows the window until it closes, or has the instance that runs already do
// so.
func Run(start Start) error {
	var forwarded func(args []string, token string)
	inv := app.Invocation{Token: os.Getenv(xdg.ActivationTokenEnv), Args: start.args()}
	ins, primary, err := app.ClaimInstance(app.InstanceConfig{
		AppID:         contactsapi.AppID,
		OnCommandLine: func(args []string, token string) { forwarded(args, token) },
	}, inv)
	switch {
	case err != nil:
		log.Printf("contacts: single instance: %v", err)
	case !primary:
		return nil
	}
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("contacts: load the desktop config: %w", err)
	}
	defer svc.Close()
	term := func() (string, error) { return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv) }
	apps := opener.NewIndex(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	defer apps.Close()
	started, err := apptheme.Start(apptheme.App{Program: contactsapi.ClientProgram, ID: contactsapi.AppID}, svc, fontPx, app.WithOpener(opener.Opener(apps.Wait, term, spawn.New())))
	if err != nil {
		return fmt.Errorf("contacts: %w", err)
	}
	defer started.Close()
	application, theme := started.App, started.Theme
	defer theme.Follow(svc.Subscribe, application.Invoke)()
	conn, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		return fmt.Errorf("contacts: connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	state, ok := xdg.OS.StateDir(contactsapi.ClientProgram)
	if !ok {
		return errors.New("contacts: neither XDG_STATE_HOME nor HOME is an absolute path, so the window cannot remember its layout")
	}
	shared, ok := xdg.OS.RuntimeDir(contactsapi.ClientProgram)
	if !ok {
		return errors.New("contacts: XDG_RUNTIME_DIR is no absolute path, so contacts cannot be dragged to other programs")
	}
	t := locale.T()
	h := &apphost.Host{App: application, Font: app.FontFallback(started.Face), Labels: apphost.Labels{
		Undo: t.Get("contacts-undo"), Cancel: t.Get("contacts-cancel"), Close: t.Get("contacts-close"),
		NoSettings: t.Get("contacts-settings-failed"),
	}}
	defer h.Wait()
	service := contactsapi.NewClient(conn)
	w := &window{app: application, theme: theme, host: h, cfg: Config{
		Metrics: widgets.Metrics{Font: h.Font, Scale: float64(svc.Config().Styling.Scale)},
		Host:    h, Service: service, Sheet: theme.Sheet, KeySym: application.KeySym,
		Around: Around{
			Mail: mailapi.NewClient(conn), MailWindow: mailapi.NewApp(conn),
			Events: calendarapi.NewClient(conn), EventWindow: calendarapi.NewApp(conn),
			Notes: notesapi.NewClient(conn), NoteWindow: notesapi.NewApp(conn),
		},
		Files: Disk{Shared: shared}, Clock: barview.ClockNames(shelllocale.Desktop()),
		Zone: time.Local, Now: time.Now, Log: log.Default(), Memory: remember.In[Remembered](state),
	}}
	defer w.close()
	h.Open = func() error { return w.show("", func(*Client) {}) }
	w.release = application.Hold()
	defer application.QuitOnSignal()()
	if err := w.start(start, inv.Token); err != nil {
		return err
	}
	defer h.Follow("the contacts", service.Changes, func() {
		if w.client != nil {
			w.client.Changed()
		}
	})()
	release, err := clientbus.Serve(conn, asked{Client: service, w: w})
	if err != nil {
		return fmt.Errorf("contacts: %w", err)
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
	// release lets the program end with its window.
	release func()
}

func (w *window) start(s Start, token string) error {
	switch {
	case s.Wait:
		return nil
	case s.New:
		return w.show(token, func(c *Client) { c.Begin(contactsapi.Mailbox{}) })
	case s.Person != "":
		return w.show(token, func(c *Client) { c.Open(s.Person) })
	case len(s.Files) > 0:
		return w.show(token, func(c *Client) { c.ReadFiles(s.Files) })
	default:
		return w.show(token, func(*Client) {})
	}
}

// show has the window at the front, and do show in it what was asked for.
func (w *window) show(token string, do func(*Client)) error {
	if w.client == nil {
		c := New(w.cfg)
		win, err := w.app.NewWindow(app.WindowConfig{
			Title: locale.T().Get("contacts-title"), AppID: contactsapi.AppID, Width: windowWidth, Height: windowHeight,
			Root: c.Root(), Background: w.theme.RenderPalette().Surface, OnKey: c.OnKey(),
			OnClosed: w.close,
		})
		if err != nil {
			c.Close()
			return fmt.Errorf("contacts: window: %w", err)
		}
		w.host.Win, w.client = win, c
		c.Start()
		w.release()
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
		w.client = nil
	}
}

// asked is the window as others ask it over the bus.
type asked struct {
	contactsapi.Client
	w *window
}

func (a asked) raise(token string, do func(*Client)) {
	a.w.app.Invoke(func() {
		if err := a.w.show(token, do); err != nil {
			log.Print(err)
		}
	})
}

// Open implements clientbus.Host.
func (a asked) Open(id contactsapi.CardID, token string) {
	a.raise(token, func(c *Client) { c.Open(id) })
}

// Search implements clientbus.Host.
func (a asked) Search(words, token string) { a.raise(token, func(c *Client) { c.Find(words) }) }

// Begin implements clientbus.Host.
func (a asked) Begin(who contactsapi.Mailbox, token string) {
	a.raise(token, func(c *Client) { c.Begin(who) })
}
