package client

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/fontfiles"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/mail/internal/client/clientbus"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
	"github.com/stubbedev/lys/mail/shelf"
)

const (
	Program                   = "lys-mail-client"
	ServiceArg                = "--service"
	windowWidth, windowHeight = 1200, 760
	fontPx                    = 14
	toastLife                 = 5 * time.Second
	busTimeout                = 5 * time.Second
	shortcutsWidth            = 480
	shortcutsHeight           = 560
)

type Mode uint8

const (
	Window Mode = iota
	Service
)

func (m Mode) args() []string {
	if m == Service {
		return []string{ServiceArg}
	}
	return nil
}

func composing(args []string) (mailto.Mail, bool, error) {
	at := slices.IndexFunc(args, mailto.IsURI)
	if at < 0 {
		return mailto.Mail{}, false, nil
	}
	m, err := mailto.Parse(args[at])
	return m, true, err
}

func Run(mode Mode, uri string) error {
	var forwarded func(args []string, token string)
	args := mode.args()
	if uri != "" {
		args = append(args, uri)
	}
	inv := app.Invocation{Token: os.Getenv("XDG_ACTIVATION_TOKEN"), Args: args}
	ins, primary, err := app.ClaimInstance(app.InstanceConfig{
		AppID:         mailapi.AppID,
		OnCommandLine: func(args []string, token string) { forwarded(args, token) },
	}, inv)
	switch {
	case err != nil:
		log.Printf("mail: single instance: %v", err)
	case !primary:
		return nil
	}
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("mail: load the desktop config: %w", err)
	}
	defer svc.Close()
	term := func() (string, error) { return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv) }
	db := mime.Load(xdg.OS.DataSearchPath())
	apps := opener.NewIndex(xdg.OS, db)
	defer apps.Close()
	started, err := apptheme.Start(Program, svc, fontPx, app.WithOpener(opener.Opener(apps.Wait, term, spawn.New())))
	if err != nil {
		return fmt.Errorf("mail: %w", err)
	}
	defer started.Close()
	application, theme, typeface := started.App, started.Theme, started.Face
	stop := theme.Follow(svc.Subscribe, application.Invoke)
	defer stop()
	conn, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		return fmt.Errorf("mail: connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	root, ok := xdg.OS.RuntimeDir(Program)
	if !ok {
		return errors.New("mail: XDG_RUNTIME_DIR is not an absolute path, so no message can be shown")
	}
	shelved, err := shelf.Open(root)
	if err != nil {
		return fmt.Errorf("mail: %w", err)
	}
	defer func() {
		if err := shelved.Close(); err != nil {
			log.Printf("mail: %v", err)
		}
	}()
	h := &host{app: application, theme: theme}
	defer h.work.Wait()
	src := preview.Sources{MIME: db, Pictures: preview.NewPictures(preview.PictureBudget), Documents: dochelper.Opener("")}
	font := app.FontFallback(typeface)
	h.font = font
	scale := func() float64 { return float64(svc.Config().Styling.Scale) }
	h.look = quicklook.New(quicklook.Deps{
		Windows: quicklook.Of(application, theme.Sheet, h.output), Invoke: application.Invoke, Spawn: h.Spawn,
		Font: font, Scale: scale, MIME: db, Pages: true, OpenFile: h.OpenFile,
		Load: func(ctx context.Context, req preview.Request) preview.Content { return preview.Load(ctx, src, req) },
	})
	mail := mailapi.NewClient(conn)
	w := &window{app: application, theme: theme, host: h, cfg: Config{
		Host: h, Mail: mail, Shelf: shelved, Files: OSFiles{MIME: db}, Font: font, Scale: scale(), Sheet: theme.Sheet, KeySym: application.KeySym, MIME: db,
		Fonts: htmlview.NewFonts(fontfiles.Installed{}, func() htmlview.Families { return htmlview.FamiliesOf(svc.Config().General) }, log.Default()), OpenURI: h.OpenURI, Zone: time.Local, Now: time.Now, Log: log.Default(),
	}}
	defer w.close()
	h.opened = w.opened
	h.main = func() error { return w.show(func(*Client) {}, "") }
	w.release = application.Hold()
	if err := w.start(mode, inv); err != nil {
		return err
	}
	if stopBus := serveApp(conn, mail, w); stopBus != nil {
		defer stopBus()
	}
	if stopSignals := follow(conn, w); stopSignals != nil {
		defer stopSignals()
	}
	if ins != nil {
		forwarded = func(args []string, token string) {
			if err := w.start(Window, app.Invocation{Args: args, Token: token}); err != nil {
				log.Printf("mail: %v", err)
			}
		}
		ins.Bind(application)
	}
	return app.Ended(application.Run())
}

type window struct {
	app     *app.Application
	theme   *apptheme.Theme
	host    *host
	cfg     Config
	client  *Client
	release func()
}

func (w *window) show(do func(*Client), token string) error {
	if w.client == nil {
		c := New(w.cfg)
		win, err := w.app.NewWindow(app.WindowConfig{
			Title: locale.T().Get("mail-title"), AppID: mailapi.AppID, Width: windowWidth, Height: windowHeight,
			Root: c.Root(), Background: w.theme.RenderPalette().Surface, OnKey: c.OnKey(),
		})
		if err != nil {
			return fmt.Errorf("mail: window: %w", err)
		}
		w.host.win, w.client = win, c
		c.Start(Unified())
		w.opened()
	}
	do(w.client)
	if token != "" {
		w.host.win.Activate(token)
		return nil
	}
	w.host.win.RequestAttention()
	return nil
}

func (w *window) start(mode Mode, inv app.Invocation) error {
	m, compose, err := composing(inv.Args)
	switch {
	case err != nil:
		return fmt.Errorf("mail: %w", err)
	case compose:
		w.compose(NewMessage(m), inv.Token)
		return nil
	case mode == Service || slices.Contains(inv.Args, ServiceArg):
		return nil
	default:
		return w.show(func(*Client) {}, inv.Token)
	}
}

func (w *window) compose(s Seed, token string) {
	w.host.token = token
	after := func(text string) {
		if w.client != nil {
			w.client.composed(text)
		}
	}
	Compose(w.cfg, s, after)
}

func (w *window) opened() {
	if w.release != nil {
		w.release()
		w.release = nil
	}
}

func (w *window) close() {
	if w.client != nil {
		w.client.Close()
	}
}

type appHost struct {
	mail mailapi.Client
	w    *window
}

func (a appHost) Envelope(ctx context.Context, id int64) (mailapi.Envelope, error) {
	return a.mail.Envelope(ctx, id)
}

func (a appHost) Compose(c clientbus.Composition, token string) error {
	files, err := Receive(a.w.cfg.Shelf, a.w.cfg.Files, c.Files)
	if err != nil {
		return err
	}
	a.w.app.Invoke(func() { a.w.compose(NewMessageWith(mailto.Mail{To: c.To}, files), token) })
	return nil
}

func (a appHost) Answer(how mailapi.Answer, env mailapi.Envelope, token string) {
	a.w.app.Invoke(func() { a.w.compose(Answering(how, env.ID), token) })
}

func (a appHost) Show(env mailapi.Envelope, token string) {
	a.raise(func(c *Client) { c.Reveal(env) }, token)
}

func (a appHost) Gone(token string) { a.raise((*Client).Gone, token) }

func (a appHost) raise(do func(*Client), token string) {
	a.w.app.Invoke(func() {
		if err := a.w.show(do, token); err != nil {
			log.Printf("mail: %v", err)
		}
	})
}

func serveApp(conn *dbus.Conn, mail mailapi.Client, w *window) (stop func()) {
	release, err := clientbus.Serve(conn, appHost{mail: mail, w: w})
	if err != nil {
		log.Printf("mail: %v", err)
		return nil
	}
	return release
}

func follow(conn *dbus.Conn, w *window) (stop func()) {
	on := func(fn func(*Client)) {
		w.app.Invoke(func() {
			if w.client != nil {
				fn(w.client)
			}
		})
	}
	watch, err := dbusx.WatchSignals(context.Background(), conn, dbusx.FromOwner(mailapi.BusName), func(err error) { log.Printf("mail: %v", err) },
		dbusx.On(mailapi.CountsChanged, mailapi.Path, func(v mailapi.CountsEvent, _ dbus.Sequence) error {
			on(func(c *Client) { c.CountsChanged(v) })
			return nil
		}),
		dbusx.On(mailapi.NewMail, mailapi.Path, func(v mailapi.NewMailEvent, _ dbus.Sequence) error {
			on(func(c *Client) { c.NewMail(v) })
			return nil
		}),
		dbusx.On(mailapi.AccountChanged, mailapi.Path, func(v mailapi.AccountEvent, _ dbus.Sequence) error {
			on(func(c *Client) { c.AccountChanged(v) })
			return nil
		}),
		dbusx.On(mailapi.AccountsChanged, mailapi.Path, func(v mailapi.AccountsEvent, _ dbus.Sequence) error {
			on(func(c *Client) { c.AccountsChanged(v.Accounts) })
			return nil
		}))
	if err != nil {
		log.Printf("mail: follow %s: %v", mailapi.BusName, err)
		return nil
	}
	return func() { _ = watch.Stop() }
}

type host struct {
	app    *app.Application
	win    *app.Window
	look   *quicklook.QuickLook
	work   sync.WaitGroup
	theme  *apptheme.Theme
	font   render.Font
	opened func()
	main   func() error
	token  string
}

func (h *host) Invoke(fn func()) { h.app.Invoke(fn) }

func (h *host) Spawn(fn func()) { h.work.Go(fn) }

func (h *host) After(d time.Duration, fn func()) func() {
	t := time.AfterFunc(d, func() { h.app.Invoke(fn) })
	return func() { t.Stop() }
}

func (h *host) Focus(w widget.Widget) error { return h.win.SetFocus(w) }

func (h *host) SetTitle(title string) { h.win.SetTitle(title) }

func (h *host) output() *app.Output {
	if h.win == nil {
		return nil
	}
	return quicklook.FirstOutput(h.win.Outputs())
}

func (h *host) Toast(text string, undo func()) {
	if h.win == nil {
		if err := h.main(); err != nil {
			log.Printf("mail: %v; %s", err, text)
			return
		}
	}
	toast, err := h.app.ShowToast(text, toastLife, &app.ToastConfig{Host: h.win, CloseOnPress: true})
	if err != nil {
		log.Printf("mail: toast %q: %v", text, err)
		return
	}
	if undo != nil {
		toast.SetAction(locale.T().Get("mail-undo"), undo)
	}
}

const (
	answerYes    = "yes"
	answerCancel = "cancel"
)

func dialog(a *app.Application, parent *app.Window, cfg app.DialogConfig) {
	cfg.Modal = true
	if _, err := a.NewDialog(parent, cfg); err != nil {
		log.Printf("mail: dialog %q: %v", cfg.Title, err)
	}
}

func (h *host) dialog(cfg app.DialogConfig) { dialog(h.app, h.win, cfg) }

func (h *host) Confirm(q Confirmation) { confirm(h.app, h.win, q) }

func confirm(a *app.Application, parent *app.Window, q Confirmation) {
	dialog(a, parent, app.DialogConfig{
		Title: q.Title, Description: q.Body, DefaultResponse: answerCancel, CancelResponse: answerCancel,
		Buttons: []app.DialogButton{
			{Label: locale.T().Get("mail-cancel"), Response: answerCancel, Role: app.ButtonRoleCancel},
			{Label: q.Verb, Response: answerYes, Appearance: app.AppearanceDestructive},
		},
		OnResponse: func(response string) {
			if response == answerYes {
				q.Yes()
			}
		},
	})
}

func (h *host) Choose(title string, options []string, chose func(i int)) {
	buttons := make([]app.DialogButton, 0, len(options)+1)
	buttons = append(buttons, app.DialogButton{Label: locale.T().Get("mail-cancel"), Response: answerCancel, Role: app.ButtonRoleCancel})
	for i, o := range options {
		buttons = append(buttons, app.DialogButton{Label: o, Response: strconv.Itoa(i)})
	}
	h.dialog(app.DialogConfig{
		Title: title, CancelResponse: answerCancel, Buttons: buttons,
		OnResponse: func(response string) {
			if i, err := strconv.Atoi(response); err == nil && i >= 0 && i < len(options) {
				chose(i)
			}
		},
	})
}

func (h *host) Shortcuts(title string, sections []widget.ShortcutSection) {
	h.dialog(app.DialogConfig{
		Title: title, Width: shortcutsWidth, Height: shortcutsHeight, Content: widget.NewShortcutsView(h.font, sections),
		CancelResponse: answerCancel,
		Buttons:        []app.DialogButton{{Label: locale.T().Get("mail-close"), Response: answerCancel, Role: app.ButtonRoleCancel}},
	})
}

func (h *host) OpenFile(path string) {
	h.app.OpenPath(path, func(err error) {
		if err != nil {
			log.Printf("mail: open %s: %v", path, err)
			h.Toast(locale.T().Get("mail-attachment-failed", i18n.Str("name", filepath.Base(path))), nil)
		}
	})
}

func (h *host) OpenURI(uri string) {
	h.app.OpenURL(uri, func(err error) {
		if err != nil {
			log.Printf("mail: open %s: %v", uri, err)
		}
	})
}

func (h *host) QuickLook(path string) { h.look.Open(quicklook.Item{Path: path}, quicklook.Look{}) }

const composeWidth, composeHeight = 760, 640

func (h *host) OpenWindow(spec WindowSpec) (ChildWindow, error) {
	win, err := h.app.NewWindow(app.WindowConfig{
		Title: spec.Title, AppID: mailapi.AppID, Width: composeWidth, Height: composeHeight,
		Root: spec.Root, Background: h.theme.RenderPalette().Surface, OnKey: spec.OnKey, OnClosed: spec.Closed,
	})
	if err != nil {
		return nil, fmt.Errorf("mail: compose window: %w", err)
	}
	win.SetCloseRequest(spec.Closing)
	if h.token != "" {
		win.Activate(h.token)
		h.token = ""
	}
	h.opened()
	return &composeWindow{h: h, win: win}, nil
}

type composeWindow struct {
	h   *host
	win *app.Window
}

func (c *composeWindow) Focus(w widget.Widget) error { return c.win.SetFocus(w) }

func (c *composeWindow) SetTitle(title string) { c.win.SetTitle(title) }

func (c *composeWindow) Close() { c.win.Close() }

func (c *composeWindow) Toast(text string) {
	if _, err := c.h.app.ShowToast(text, toastLife, &app.ToastConfig{Host: c.win, CloseOnPress: true}); err != nil {
		log.Printf("mail: toast %q: %v", text, err)
	}
}

func (c *composeWindow) Confirm(q Confirmation) { confirm(c.h.app, c.win, q) }

func (c *composeWindow) ChooseFiles(title string, chose func(paths []string)) {
	if _, err := c.h.app.OpenFilesDialog(c.win, app.FileDialogConfig{Title: title, OnOpen: chose}); err != nil {
		log.Printf("mail: choose files: %v", err)
	}
}
