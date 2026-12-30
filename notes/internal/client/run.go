package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/personcard"
	"github.com/stubbedev/lys/desktop/appcli"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/emoji"
	"github.com/stubbedev/lys/desktop/filemanager"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/apphost"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/pagetitle"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/notes/internal/client/clientbus"
	"github.com/stubbedev/lys/notes/internal/client/editing"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

const (
	fontPx     = 14
	busTimeout = 5 * time.Second
	// pageTimeout is how long a page of the web may take to tell its title.
	pageTimeout = 10 * time.Second
	// flushTimeout bounds how long the end of the program waits for the notes to
	// be saved.
	flushTimeout = 5 * time.Second
)

// SmallArg is the argument that has a new note begin in a small window.
const SmallArg = "--small"

// Start is what the program starts with: the window by itself for the zero
// Start.
type Start struct {
	// Wait has no window until one is asked for.
	Wait bool
	// New begins a note, and Small does in a small window of its own.
	New, Small bool
	// Note is one to open, "" for none, and At what the block of it to go to
	// begins with.
	Note notesapi.ID
	At   string
}

func (s Start) args() []string {
	switch {
	case s.Wait:
		return []string{appcli.ServiceArg}
	case s.Small:
		return []string{SmallArg}
	case s.New:
		return []string{appcli.NewArg}
	case s.Note != "":
		return []string{"", string(s.Note), s.At}
	default:
		return nil
	}
}

func startOf(args []string) Start {
	if len(args) == 3 {
		return Start{Note: notesapi.ID(args[1]), At: args[2]}
	}
	return Start{Wait: slices.Contains(args, appcli.ServiceArg), New: slices.Contains(args, appcli.NewArg), Small: slices.Contains(args, SmallArg)}
}

// Run shows the window until it closes, or has the instance that runs already
// do so.
func Run(start Start) error {
	var forwarded func(args []string, token string)
	inv := app.Invocation{Token: os.Getenv(xdg.ActivationTokenEnv), Args: start.args()}
	ins, primary, err := app.ClaimInstance(app.InstanceConfig{
		AppID:         notesapi.AppID,
		OnCommandLine: func(args []string, token string) { forwarded(args, token) },
	}, inv)
	switch {
	case err != nil:
		log.Printf("notes: single instance: %v", err)
	case !primary:
		return nil
	}
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("notes: load the desktop config: %w", err)
	}
	defer svc.Close()
	term := func() (string, error) { return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv) }
	types := mime.Load(xdg.OS.DataSearchPath())
	apps := opener.NewIndex(xdg.OS, types)
	defer apps.Close()
	started, err := apptheme.Start(apptheme.App{Program: notesapi.ClientProgram, ID: notesapi.AppID}, svc, fontPx, app.WithOpener(opener.Opener(apps.Wait, term, spawn.New())))
	if err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	defer started.Close()
	application, theme := started.App, started.Theme
	defer theme.Follow(svc.Subscribe, application.Invoke)()
	conn, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		return fmt.Errorf("notes: connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	state, ok := xdg.OS.StateDir(notesapi.ClientProgram)
	if !ok {
		return errors.New("notes: neither XDG_STATE_HOME nor HOME is an absolute path, so the window cannot remember its layout")
	}
	paper, err := apphost.Paper(os.Getenv)
	if err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	t := locale.T()
	service := notesapi.NewClient(conn)
	w := &window{app: application, theme: theme}
	w.host = &apphost.Host{App: application, Font: app.FontFallback(started.Face), Labels: apphost.Labels{
		Undo: t.Get("notes-undo"), Cancel: t.Get("notes-cancel"), Close: t.Get("notes-close"), NoSettings: t.Get("notes-settings-failed"),
	}, Open: func() error { return w.show("", func(*Client) {}) }}
	look := widgets.Metrics{Font: w.host.Font, Scale: float64(svc.Config().Styling.Scale)}
	others, err := elsewhereOn(conn, look, w.host)
	if err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	desk := editing.New(editing.Config{Metrics: look, Variants: app.FontVariantsOf(look.Font), Notes: service, Loop: w.host, Now: time.Now, ReadFile: os.ReadFile, PageTitle: pageTitle, Calendar: others.calendar, People: others.people, Cards: others.cards, Reader: quickadd.For(t.Languages()[0].String()), Log: log.Default()})
	w.small = NewSmallWindows(SmallConfig{
		Desk:  desk,
		Open:  func(cfg app.WindowConfig) (Window, error) { return w.open(cfg) },
		Sheet: theme.Sheet, KeySym: application.KeySym,
		Follow: w.follow,
		Toast:  w.host.ToastHere,
	})
	w.cfg = Config{
		Metrics: look, Host: windowHost{Host: w.host, w: w, conn: conn}, Service: service, Desk: desk, Sheet: theme.Sheet, KeySym: application.KeySym,
		Zone: time.Local, Now: time.Now, ReadFile: os.ReadFile, WriteFile: writeFile, MakeFolder: makeFolder, Paper: paper, OnPaper: theme.OnPaper, IsProgram: types.IsProgram, Emoji: emoji.Table(os.Getenv), Log: log.Default(), Memory: remember.In[Remembered](state),
	}
	w.release = application.Hold()
	defer application.QuitOnSignal()()
	if err := w.start(startOf(inv.Args), inv.Token); err != nil {
		return err
	}
	stop := follow(service, w)
	defer stop()
	release, err := clientbus.Serve(conn, asked{Client: service, w: w})
	if err != nil {
		return fmt.Errorf("notes: %w", err)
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
	return errors.Join(app.Ended(application.Run()), w.close())
}

// elsewhere are the other apps that notes link to.
type elsewhere struct {
	calendar editing.Calendar
	people   editing.People
	cards    editing.Cards
}

// elsewhereOn are those on the bus of conn, nil what is not installed, with the
// cards of people as look has them in the windows of host.
func elsewhereOn(conn *dbus.Conn, look widgets.Metrics, host *apphost.Host) (elsewhere, error) {
	ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
	defer cancel()
	names, err := dbusx.ActivatableNames(ctx, conn)
	if err != nil {
		return elsewhere{}, fmt.Errorf("look for the calendar and the contacts: %w", err)
	}
	var out elsewhere
	if slices.Contains(names, calendarapi.ServiceAddress.Name) {
		out.calendar = calendarapi.NewClient(conn)
	}
	if slices.Contains(names, contactsapi.ServiceAddress.Name) {
		people := contactsapi.NewClient(conn)
		out.people = people
		out.cards = personcard.New(personcard.Config{
			Metrics: look, Book: people, Window: contactsapi.NewApp(conn), Host: host, Life: context.Background(), Log: log.Default(),
			Write: func(who contactsapi.Mailbox) { host.OpenURI(mailTo(who)) },
		})
	}
	return out, nil
}

// mailTo is the address that begins a mail to who in the user's mail program.
func mailTo(who contactsapi.Mailbox) string {
	return urischeme.Mailto + url.PathEscape(who.Address)
}

// exportMode and exportFolderMode have what a note was exported as be read by
// whom the folder it is in lets.
const (
	exportMode       = 0o644
	exportFolderMode = 0o755
)

func writeFile(path string, data []byte) error { return atomicfile.WriteFile(path, data, exportMode) }

func makeFolder(path string) error {
	if err := os.Mkdir(path, exportFolderMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("make the folder of the pictures: %w", err)
	}
	return nil
}

// pageTitle asks a page of the web for its title.
func pageTitle(ctx context.Context, address string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()
	return pagetitle.Of(ctx, http.DefaultClient, address)
}

// window is the application's one window, opened when first asked for, and the
// small ones beside it.
type window struct {
	app    *app.Application
	theme  *apptheme.Theme
	host   *apphost.Host
	cfg    Config
	client *Client
	small  *SmallWindows
	// release lets the program end with its last window.
	release func()
}

// windowHost is the window's Host, which opens the small windows too.
type windowHost struct {
	*apphost.Host
	w    *window
	conn *dbus.Conn
}

// ShowInFiles implements Host.
func (h windowHost) ShowInFiles(path string) {
	h.Spawn(func() {
		ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
		defer cancel()
		if err := filemanager.ShowItems(ctx, h.conn, []string{path}, ""); err != nil {
			log.Printf("notes: %v", err)
		}
	})
}

// Small implements Host.
func (h windowHost) Small(id notesapi.ID) {
	h.w.small.Show(id, "", func(err error) {
		if err != nil {
			log.Printf("notes: %v", err)
			h.Toast(reason(err), nil)
		}
	})
}

func (w *window) start(s Start, token string) error {
	switch {
	case s.Wait:
		return nil
	case s.Small:
		return w.small.Write(token)
	case s.New:
		return w.show(token, func(c *Client) { c.Write("") })
	case s.Note != "":
		return w.show(token, func(c *Client) { c.goTo(notesapi.LinkTo(s.Note), "", s.At) })
	default:
		return w.show(token, func(*Client) {})
	}
}

func (w *window) open(cfg app.WindowConfig) (*app.Window, error) {
	cfg.Background = w.theme.RenderPalette().Surface
	win, err := w.app.NewWindow(cfg)
	if err != nil {
		return nil, err
	}
	w.release()
	return win, nil
}

// show has the window at the front, and do show in it what was asked for.
func (w *window) show(token string, do func(*Client)) error {
	if w.client == nil {
		c := New(w.cfg)
		win, err := w.open(app.WindowConfig{
			Title: locale.T().Get("notes-title"), AppID: notesapi.AppID, Width: windowWidth, Height: windowHeight,
			Root: c.Root(), OnKey: c.OnKey(), OnKeyboardLeft: c.Left,
			OnClosed: func() {
				c.Close()
				w.client, w.host.Win = nil, nil
			},
		})
		if err != nil {
			c.Close()
			return fmt.Errorf("notes: window: %w", err)
		}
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

// follow opens in the window what a link in a small one goes to.
func (w *window) follow(l richtext.Link, from notesapi.ID) {
	if err := w.show("", func(c *Client) { c.follow(l, from) }); err != nil {
		log.Print(err)
	}
}

// close saves what is not yet, once the loop has ended.
func (w *window) close() error {
	if w.client != nil {
		w.client.Close()
	}
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()
	if err := w.cfg.Desk.Flush(ctx); err != nil {
		return fmt.Errorf("notes: %w", err)
	}
	return nil
}

// asked is the window as others ask it over the bus.
type asked struct {
	notesapi.Client
	w *window
}

func (a asked) do(what func() error) {
	a.w.app.Invoke(func() {
		if err := what(); err != nil {
			log.Print(err)
		}
	})
}

// Open implements clientbus.Host.
func (a asked) Open(id notesapi.ID, token string) {
	a.do(func() error { return a.w.show(token, func(c *Client) { c.Open(id) }) })
}

// OpenSmall implements clientbus.Host.
func (a asked) OpenSmall(id notesapi.ID, token string) {
	a.do(func() error {
		a.w.small.Show(id, token, func(err error) {
			if err != nil {
				log.Printf("notes: %v", err)
			}
		})
		return nil
	})
}

// Search implements clientbus.Host.
func (a asked) Search(words, token string) {
	a.do(func() error { return a.w.show(token, func(c *Client) { c.Find(words) }) })
}

// Write implements clientbus.Host.
func (a asked) Write(token string) {
	a.do(func() error { return a.w.show(token, func(c *Client) { c.Write("") }) })
}

// WriteSmall implements clientbus.Host.
func (a asked) WriteSmall(token string) {
	a.do(func() error { return a.w.small.Write(token) })
}

// follow has the windows follow the notes that change in the service.
func follow(service notesapi.Client, w *window) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	reread := func() {
		if w.client != nil {
			w.client.Changed()
		}
	}
	unwatch, err := service.Watch(ctx,
		func(e notesapi.NotesEvent) {
			w.app.Invoke(func() {
				w.cfg.Desk.Changed(e)
				reread()
			})
		},
		func() {
			w.app.Invoke(func() {
				w.cfg.Desk.Reread()
				reread()
			})
		})
	if err != nil {
		log.Printf("notes: %v", err)
		return cancel
	}
	return func() {
		cancel()
		if err := unwatch(); err != nil {
			log.Printf("notes: %v", err)
		}
	}
}
