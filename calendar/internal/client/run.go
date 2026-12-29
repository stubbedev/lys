package client

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/clientbus"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/region"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/glibclocale"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	fontPx     = 14
	busTimeout = 5 * time.Second
)

// Mode is what the program starts as.
type Mode uint8

const (
	// Window opens the window.
	Window Mode = iota
	// Waiting waits to be asked for one.
	Waiting
)

func (m Mode) args(open []string) []string {
	if m == Waiting {
		return []string{appcli.ServiceArg}
	}
	return open
}

// Run shows the window until it closes, or has the instance that runs already
// show its own. It opens the files and the calendars on the web of open, by
// their absolute paths and addresses.
func Run(mode Mode, open []string) error {
	var forwarded func(args []string, token string)
	inv := app.Invocation{Token: os.Getenv(xdg.ActivationTokenEnv), Args: mode.args(open)}
	ins, primary, err := app.ClaimInstance(app.InstanceConfig{
		AppID:         calendarapi.AppID,
		OnCommandLine: func(args []string, token string) { forwarded(args, token) },
	}, inv)
	switch {
	case err != nil:
		log.Printf("calendar: single instance: %v", err)
	case !primary:
		return nil
	}
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("calendar: load the desktop config: %w", err)
	}
	defer svc.Close()
	term := func() (string, error) { return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv) }
	apps := opener.NewIndex(xdg.OS, mime.Load(xdg.OS.DataSearchPath()))
	defer apps.Close()
	started, err := apptheme.Start(calendarapi.ClientProgram, svc, fontPx, app.WithOpener(opener.Opener(apps.Wait, term, spawn.New())))
	if err != nil {
		return fmt.Errorf("calendar: %w", err)
	}
	defer started.Close()
	application, theme := started.App, started.Theme
	defer theme.Follow(svc.Subscribe, application.Invoke)()
	conn, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		return fmt.Errorf("calendar: connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	state, ok := xdg.OS.StateDir(calendarapi.ClientProgram)
	if !ok {
		return errors.New("calendar: neither XDG_STATE_HOME nor HOME is an absolute path, so the window cannot remember its layout")
	}
	prefs, err := region.Read(glibclocale.System(os.Getenv), os.Getenv)
	if err != nil {
		return fmt.Errorf("calendar: %w", err)
	}
	paperLocale := glibclocale.CategoryLocale(os.Getenv, posixlocale.Paper)
	paper, err := glibclocale.System(os.Getenv).Paper(paperLocale)
	if err != nil {
		return fmt.Errorf("calendar: the paper of %s: %w", paperLocale, err)
	}
	clock := barview.ClockNames(shelllocale.Desktop())
	widget.SetMessageCatalog(Words{Clock: clock})
	font := app.FontFallback(started.Face)
	t := locale.T()
	h := &apphost.Host{App: application, Font: font, Labels: apphost.Labels{
		Undo: t.Get("calendar-undo"), Cancel: t.Get("calendar-cancel"), Close: t.Get("calendar-close"),
	}}
	defer h.Wait()
	service := calendarapi.NewClient(conn)
	w := &window{app: application, theme: theme, host: h, cfg: Config{
		Font: font, Scale: float64(svc.Config().Styling.Scale),
		Host: h, Service: service, Accounts: accountsapi.NewClient(conn), People: mailed{mailapi.NewClient(conn)}, Sheet: theme.Sheet, KeySym: application.KeySym,
		Zone: time.Local, Now: time.Now, Clock: clock,
		Region: Region{WeekStart: svc.Config().Clock.CalendarWeekdayStart.Weekday(prefs.WeekStart), TwelveHour: prefs.TwelveHour},
		Reader: quickadd.For(t.Languages()[0].String()),
		Log:    log.Default(), Memory: remember.In[Remembered](state),
		Files: Disk{}, Paper: PaperOf(paper), OnPaper: theme.OnPaper,
	}}
	defer w.close()
	h.Open = func() error { return w.show("", func(*Client) {}) }
	w.release = application.Hold()
	if err := w.start(inv); err != nil {
		return err
	}
	stop := follow(service, w)
	defer stop()
	release, err := clientbus.Serve(conn, asked{service: service, w: w})
	if err != nil {
		return fmt.Errorf("calendar: %w", err)
	}
	defer release()
	if ins != nil {
		forwarded = func(args []string, token string) {
			if err := w.start(app.Invocation{Args: args, Token: token}); err != nil {
				log.Print(err)
			}
		}
		ins.Bind(application)
	}
	return app.Ended(application.Run())
}

// mailed are the people the user has mailed with.
type mailed struct{ mail mailapi.Client }

// Find implements People.
func (m mailed) Find(ctx context.Context, term string, limit uint32) ([]mailapi.Address, error) {
	return m.mail.Addresses(ctx, term, limit)
}

// asked is the window as others ask it over the bus.
type asked struct {
	service calendarapi.Client
	w       *window
}

// Event implements clientbus.Host.
func (a asked) Event(ctx context.Context, k calendarapi.Key) (calendarapi.Details, error) {
	return one(a.service.Details(ctx, []calendarapi.Key{k}))
}

// Todo implements clientbus.Host.
func (a asked) Todo(ctx context.Context, k calendarapi.Key) (calendarapi.Task, error) {
	return one(a.service.Todos(ctx, []calendarapi.Key{k}))
}

// ShowDay implements clientbus.Host.
func (a asked) ShowDay(day calendarapi.Moment, token string) {
	a.raise(token, func(c *Client) { c.ShowDay(day) })
}

// ShowEvent implements clientbus.Host.
func (a asked) ShowEvent(d calendarapi.Details, token string) {
	a.raise(token, func(c *Client) { c.ShowEvent(d) })
}

// ShowTodo implements clientbus.Host.
func (a asked) ShowTodo(t calendarapi.Task, token string) {
	a.raise(token, func(c *Client) { c.ShowTodo(t) })
}

// Begin implements clientbus.Host.
func (a asked) Begin(d calendarapi.Draft, token string) {
	a.raise(token, func(c *Client) { c.Begin(d) })
}

func (a asked) raise(token string, do func(*Client)) {
	a.w.app.Invoke(func() {
		if err := a.w.show(token, do); err != nil {
			log.Print(err)
		}
	})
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

func (w *window) start(inv app.Invocation) error {
	if slices.Contains(inv.Args, appcli.ServiceArg) {
		return nil
	}
	return w.show(inv.Token, func(c *Client) { c.Open(inv.Args) })
}

// show has the window at the front, and do show in it what was asked for.
func (w *window) show(token string, do func(*Client)) error {
	if w.client == nil {
		c := New(w.cfg)
		win, err := w.app.NewWindow(app.WindowConfig{
			Title: locale.T().Get("calendar-title"), AppID: calendarapi.AppID, Width: windowWidth, Height: windowHeight,
			Root: c.Root(), Background: w.theme.RenderPalette().Surface, OnKey: c.OnKey(),
		})
		if err != nil {
			return fmt.Errorf("calendar: window: %w", err)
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
	}
}

// follow has the window read again whatever changes in the service.
func follow(service calendarapi.Client, w *window) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	changes, unwatch, err := service.Changes(ctx)
	if err != nil {
		cancel()
		log.Printf("calendar: follow the changes: %v", err)
		return func() {}
	}
	w.host.Spawn(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-changes:
				if !ok {
					return
				}
				w.app.Invoke(func() {
					if w.client != nil {
						w.client.Changed()
					}
				})
			}
		}
	})
	return func() {
		cancel()
		if err := unwatch(); err != nil {
			log.Printf("calendar: %v", err)
		}
	}
}
