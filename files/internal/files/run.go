package files

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/mounttable"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/localcopy"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/desktop/vfs/passwords"
	"github.com/stubbedev/lys/files/internal/filemanager1"
	"github.com/stubbedev/lys/files/internal/locale"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/sshagent"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/volumename"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// Program is the file manager's executable, and its icon.
const Program = "lys-files"

const (
	windowWidth, windowHeight = 1100, 720
	fontPx                    = 14
	busTimeout                = 5 * time.Second
)

// ServiceArg is the argument the D-Bus activation file starts the file
// manager with: it serves org.freedesktop.FileManager1 and opens a
// window once asked to show something.
const ServiceArg = "--service"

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

// Run shows paths in tabs, or as a Service, waits to be asked over
// org.freedesktop.FileManager1, until the window closes. A launch while
// a file manager runs hands its paths to that one.
func Run(paths []string, mode Mode) error {
	var forwarded func(paths []string, args []string)
	inv := app.Invocation{Open: paths, Token: os.Getenv(xdg.ActivationTokenEnv), Args: mode.args()}
	ins, primary, err := app.ClaimInstance(app.InstanceConfig{
		AppID:         AppID,
		OnOpen:        func(paths []string, _ string) { forwarded(paths, nil) },
		OnCommandLine: func(args []string, _ string) { forwarded(nil, args) },
	}, inv)
	switch {
	case err != nil:
		log.Printf("files: single instance: %v", err)
	case !primary:
		return nil
	}
	bin, err := fileops.SystemBin()
	if err != nil {
		return fmt.Errorf("files: %w", err)
	}
	svc, err := config.Open(os.Getenv)
	if err != nil {
		return fmt.Errorf("files: load the desktop config: %w", err)
	}
	defer svc.Close()
	term := func() (string, error) { return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv) }
	spawner := spawn.New()
	db := mime.Load(xdg.OS.DataSearchPath())
	apps := opener.NewIndex(xdg.OS, db)
	defer apps.Close()
	started, err := apptheme.Start(Program, svc, fontPx, app.WithOpener(opener.Opener(apps.Wait, term, spawner)))
	if err != nil {
		return fmt.Errorf("files: %w", err)
	}
	defer started.Close()
	application, theme, typeface := started.App, started.Theme, started.Face
	stop := theme.Follow(svc.Subscribe, application.Invoke)
	defer stop()
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("files: find the home folder: %w", err)
	}
	system := dialSystem()
	if system != nil {
		defer func() { _ = system.Close() }()
	}
	session, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		log.Printf("files: no session bus, so no keyring for network passwords: %v", err)
	} else {
		defer func() { _ = session.Close() }()
	}
	mounts := vfs.NewMounts()
	defer func() {
		if err := mounts.Close(); err != nil {
			log.Printf("files: %v", err)
		}
	}()
	network := newNetwork(home, session)
	defer network.Close()
	h := &host{app: application, db: db, svc: svc, apps: apps, activate: application.RequestActivationToken, spawner: spawner, start: spawner.Detached, getenv: os.Getenv}
	defer h.work.Wait()
	shown := make(chan struct{})
	w := &window{app: application, theme: theme, host: h, shown: shown, presented: sync.OnceFunc(func() { close(shown) })}
	phones := devices(w.shown, mtpfs.USB)
	openMTP := openMTPDirect
	if session != nil {
		client := mtp.NewClient(session)
		phones = serviceDevices{client: client}
		openMTP = func(ctx context.Context, server vfs.Server) (vfs.Conn, error) { return client.Open(ctx, server.Host) }
	}
	w.cfg = Config{
		Host: h, Bin: bin, KeySym: application.KeySym, Sheet: theme.Sheet, FetchDir: cacheDir("network"), BrowseDir: cacheDir("archives"),
		Browser: filebrowser.Deps{
			Now:            time.Now,
			Invoke:         application.Invoke,
			Font:           app.FontFallback(typeface),
			MIME:           h.db,
			Fonts:          htmlview.DesktopFonts(func() config.GeneralConfig { return svc.Config().General }, log.Default()),
			Home:           home,
			Places:         func() []filebrowser.Place { return userPlaces(home) },
			Locations:      filebrowser.SystemLocations(home, mounttable.CurrentUser()),
			WatchLocations: mounttable.Watch,
			Drives: func() *udisks.Client {
				if system == nil {
					return nil
				}
				return udisks.New(system, volumename.Localized)
			},
			ViewFile:      stateFile("view"),
			BookmarksFile: filebrowser.BookmarksFile(xdg.OS),
			RecentFile:    filebrowser.RecentFile(),
			TrashDirs:     func() []string { return fileops.SystemDirs(home, mounttable.CurrentUser()) },
			ForgetImage:   application.ForgetImage,
			QuickLook:     quicklook.Of(application, theme.Sheet, h.output),
			Documents:     dochelper.Opener(""),
			ReadText:      dochelper.OCROpener("").Read,
			Mounts:        mounts,
			Network:       network,
			Devices:       phones,
			Copies:        copies(),
		},
		OpenMTP: openMTP,
	}
	defer w.close()

	release := func() {}
	if mode == Service && len(paths) == 0 {
		release = application.Hold()
	} else if err := w.show(func(f *Files) { f.Open(paths) }, inv.Token); err != nil {
		return err
	}
	w.release = release
	if stopBus := serveFileManager(w); stopBus != nil {
		defer stopBus()
	}
	if ins != nil {
		forwarded = func(paths, args []string) {
			if len(paths) == 0 && slices.Contains(args, ServiceArg) {
				return
			}
			if err := w.show(func(f *Files) { f.Open(paths) }, ""); err != nil {
				log.Printf("files: %v", err)
			}
		}
		ins.Bind(application)
	}
	return app.Ended(application.Run())
}

// window is the one window a run shows, mapped once asked to; shown
// closes, through presented, once its first frame reached the screen.
type window struct {
	app       *app.Application
	theme     *apptheme.Theme
	host      *host
	cfg       Config
	files     *Files
	release   func()
	shown     <-chan struct{}
	presented func()
}

// show maps the window when it is not yet, then does what it was asked
// on it and raises it with token.
func (w *window) show(do func(*Files), token string) error {
	if w.files == nil {
		f := New(w.cfg)
		win, err := w.app.NewWindow(app.WindowConfig{
			Title: locale.T().Get("files-title"), AppID: AppID, Width: windowWidth, Height: windowHeight,
			Root: f.Root(), Background: w.theme.RenderPalette().Surface,
			OnKey: f.OnKey(), OnPress: f.OnPress, OnPresented: w.presented,
		})
		if err != nil {
			return fmt.Errorf("files: window: %w", err)
		}
		win.SetCloseRequest(f.CloseRequest)
		w.host.win, w.files = win, f
		if w.release != nil {
			w.release()
		}
	}
	do(w.files)
	switch {
	case token != "":
		w.host.win.Activate(token)
	default:
		w.host.win.RequestAttention()
	}
	return nil
}

// close ends the file manager after the loop.
func (w *window) close() {
	if w.files != nil {
		w.files.Close()
	}
}

// serveFileManager serves org.freedesktop.FileManager1 on the session
// bus; without a bus, or with the name another file manager holds, it
// says so and serves nothing.
func serveFileManager(w *window) (stop func()) {
	conn, err := dbusx.DialSession(context.Background(), busTimeout)
	if err != nil {
		log.Printf("files: FileManager1: %v", err)
		return nil
	}
	release, err := filemanager1.NewDaemon(fileManager{show: func(do func(*Files), token string) {
		w.app.Invoke(func() {
			if err := w.show(do, token); err != nil {
				log.Printf("files: %v", err)
			}
		})
	}}).Export(conn)
	if err != nil {
		log.Printf("files: FileManager1: %v", err)
		_ = conn.Close()
		return nil
	}
	return func() {
		release()
		_ = conn.Close()
	}
}

// fileManager is FileManager1's host: show does each request, raising
// the window with the caller's token.
type fileManager struct {
	show func(do func(*Files), token string)
}

func (m fileManager) ShowFolders(paths []string, token string) {
	m.show(func(f *Files) { f.ShowFolders(paths) }, token)
}

func (m fileManager) ShowItems(paths []string, token string) {
	m.show(func(f *Files) { f.ShowItems(paths) }, token)
}

func (m fileManager) ShowItemProperties(paths []string, token string) {
	m.show(func(f *Files) { f.ShowItemProperties(paths) }, token)
}

// dialSystem connects to the system bus the drives are listed over;
// without one the mounts alone are.
func dialSystem() *dbus.Conn {
	conn, err := dbusx.DialSystem(context.Background(), busTimeout)
	if err != nil {
		log.Printf("files: drives: %v", err)
		return nil
	}
	return conn
}

// userPlaces are the sidebar's places, logging what could not be read.
func userPlaces(home string) []filebrowser.Place {
	places, err := filebrowser.UserPlaces(xdg.OS, home)
	if err != nil {
		log.Printf("files: places: %v", err)
	}
	return places
}

// newNetwork connects to network locations trusting the hosts in
// ~/.ssh/known_hosts, trying the SSH agent first, keeping passwords in
// the keyring over session (none without a bus) and the servers
// connected to in the state directory.
func newNetwork(home string, session *dbus.Conn) *filebrowser.Network {
	var keyring passwords.Keyring
	if session != nil {
		keyring = client.NewKeychain(session)
	}
	return filebrowser.NewSystemNetwork(home, os.Getenv(sshagent.SocketEnv), keyring, stateFile("servers"))
}

// cacheDir is the folder name in the app's cache: files on network
// locations are copied to "network" to be opened and to "copies" for
// their thumbnails and previews, archives extracted to "archives" to be
// browsed. "" without a cache directory, which keeps none of them.
func cacheDir(name string) string {
	dir, ok := xdg.OS.CacheDir(Program)
	if !ok {
		log.Printf("files: no cache directory; nothing is kept in %s", name)
		return ""
	}
	return filepath.Join(dir, name)
}

// copiesMax bounds the copies of files on network locations kept for
// their thumbnails and previews.
const copiesMax = 1 << 30

// copies keeps the copies of files on network locations thumbnails and
// previews are made from, nil without a cache directory.
func copies() *localcopy.Cache {
	dir := cacheDir("copies")
	if dir == "" {
		return nil
	}
	c, err := localcopy.NewCache(dir, copiesMax)
	if err != nil {
		log.Printf("files: files on network locations have no thumbnails or previews: %v", err)
		return nil
	}
	return c
}

// stateFile is the file name in the app's state directory: the sort and
// layout are kept across runs in "view", the servers connected to in
// "servers". "" without a state directory, which keeps neither.
func stateFile(name string) string {
	dir, ok := xdg.OS.StateDir(Program)
	if !ok {
		log.Printf("files: no state directory; nothing is kept in %s", name)
		return ""
	}
	return filepath.Join(dir, name)
}

// host is the file manager's Host over the application and its window.
type host struct {
	app *app.Application
	win *app.Window
	db  *mime.Database
	svc *config.Service
	// apps is the installed apps, indexed off the loop; activate mints
	// an activation token for a launch, handing it to done on the loop;
	// spawner starts the apps it opens files in, start a detached
	// program (spawner.Detached); getenv reads the environment the
	// terminal is found in.
	apps      *opener.Index
	selection *app.SelectionClaim
	activate  func(done func(token string, err error))
	spawner   *spawn.Spawner
	start     func(cmd *exec.Cmd, name string) error
	getenv    func(string) string
	work      sync.WaitGroup
}

func (h *host) Invoke(fn func()) { h.app.Invoke(fn) }

func (h *host) Spawn(fn func()) { h.work.Go(fn) }

func (h *host) Focus(w widget.Widget) error { return h.win.SetFocus(w) }

// output is the output the window shows on, nil before it maps.
func (h *host) output() *app.Output {
	if h.win == nil {
		return nil
	}
	return quicklook.FirstOutput(h.win.Outputs())
}

func (h *host) SetTitle(title string) { h.win.SetTitle(title) }

func (h *host) Close() { h.win.Close() }

func (h *host) HeldMods() app.Mods { return h.app.HeldMods() }

func (h *host) Clipboard() Clipboard { return h.app.Clipboard() }

// SetSelection claims the seat's primary selection with the local files
// at paths as a uri list, releasing the previous claim.
func (h *host) SetSelection(paths []string) {
	if h.selection != nil {
		h.selection.Release()
		h.selection = nil
	}
	if len(paths) == 0 {
		return
	}
	dc, err := h.app.DataControl()
	if err != nil {
		if !errors.Is(err, app.ErrDataControlUnavailable) {
			log.Printf("files: primary selection: %v", err)
		}
		return
	}
	var list strings.Builder
	for _, p := range paths {
		list.WriteString(vfs.URI(p))
		list.WriteString("\r\n")
	}
	claim, err := dc.SetSelection(app.SelectionPrimary, app.SelectionSource{
		Mimes: []string{mediatype.URIList},
		Data:  func(string) []byte { return []byte(list.String()) },
	})
	if err != nil {
		log.Printf("files: primary selection: %v", err)
		return
	}
	h.selection = claim
}

func (h *host) Ask(q Question) (dismiss func()) {
	answered := false
	d, err := h.app.NewDialog(h.win, app.DialogConfig{
		Title: q.Title, Description: q.Body, Content: q.Content, Buttons: q.Buttons,
		DefaultResponse: q.Default, CancelResponse: q.Cancel, Modal: true,
		OnResponse: func(response string) {
			answered = true
			q.Answer(response)
		},
		OnClosed: func() {
			if !answered {
				answered = true
				q.Answer(q.Cancel)
			}
		},
	})
	if err != nil {
		log.Printf("files: dialog %q: %v", q.Title, err)
		q.Answer(q.Cancel)
		return func() {}
	}
	return d.Close
}

func (h *host) Toast(text string, undo func()) {
	toast, err := h.app.ShowToast(text, app.ToastLife, &app.ToastConfig{Host: h.win, CloseOnPress: true})
	if err != nil {
		log.Printf("files: toast %q: %v", text, err)
		return
	}
	if undo != nil {
		toast.SetAction(locale.T().Get("files-undo"), undo)
	}
}

func (h *host) OpenFile(path string) {
	h.app.OpenPath(path, func(err error) {
		if err == nil {
			return
		}
		log.Printf("files: open %s: %v", path, err)
		h.Toast(locale.T().Get("files-open-failed", i18n.Str("name", filepath.Base(path))), nil)
	})
}

func (h *host) Launch(a desktopentry.App, paths []string) {
	h.activate(func(token string, err error) {
		if err != nil {
			log.Printf("files: open in %s without an activation token: %v", a.ID, err)
		}
		configured := h.svc.Config().Launcher.Terminal
		ctx := desktopentry.LaunchContext{ActivationToken: token, Terminal: func() (string, error) { return terminal.Detect(configured, h.getenv) }, Spawner: h.spawner}
		uris := make([]string, len(paths))
		for i, p := range paths {
			uris[i] = fileuri.FromPath(p)
		}
		h.Spawn(func() {
			if err := a.OpenAll(uris, ctx); err != nil {
				log.Printf("files: %v", err)
				h.Invoke(func() {
					h.Toast(locale.T().Get("files-open-with-failed", i18n.Str("app", a.DisplayName()), i18n.Int("count", int64(len(paths))), i18n.Str("name", filepath.Base(paths[0]))), nil)
				})
			}
		})
	})
}

func (h *host) OpenTerminal(dir string) {
	configured := h.svc.Config().Launcher.Terminal
	h.activate(func(token string, err error) {
		if err != nil {
			log.Printf("files: open a terminal in %s without an activation token: %v", dir, err)
		}
		h.Spawn(func() {
			if err := h.openTerminal(configured, dir, token); err != nil {
				log.Printf("files: open a terminal in %s: %v", dir, err)
				h.Invoke(func() { h.Toast(locale.T().Get("files-terminal-failed"), nil) })
			}
		})
	})
}

// openTerminal starts the terminal configured, else the one found, in
// dir, activated by token; it blocks on the start, so it runs off the
// loop.
func (h *host) openTerminal(configured, dir, token string) error {
	term, err := terminal.Detect(configured, h.getenv)
	if err != nil {
		return err
	}
	cmd := exec.Command(term) //nolint:gosec // the user's own terminal, as configured or found on $PATH
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), xdg.ActivationTokenEnv+"="+token)
	if err := h.start(cmd, term); err != nil {
		return fmt.Errorf("start %s: %w", term, err)
	}
	return nil
}

func (h *host) Apps(mimeType string) []desktopentry.App {
	r, ok := h.apps.Resolver()
	if !ok {
		return nil
	}
	return r.AppsBesides(mimeType, AppID)
}
