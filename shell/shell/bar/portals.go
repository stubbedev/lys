package bar

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/mounttable"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/localcopy"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/fileuri"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/sshagent"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/shell/internal/ipp"
	"github.com/stubbedev/lys/shell/service/dialogqueueipc"
	"github.com/stubbedev/lys/shell/service/dnssd"
	"github.com/stubbedev/lys/shell/service/filechooseripc"
	"github.com/stubbedev/lys/shell/service/printipc"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/volumename"
	"github.com/stubbedev/lys/shell/shell/dialogsurface"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/shell/shell/filechooser"
	"github.com/stubbedev/lys/shell/shell/portaldialogs/dialoghost"
	"github.com/stubbedev/lys/shell/shell/printdialog"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
)

// userPlaces are the file chooser's favorite places in home, logging a
// user directory or bookmarks file that could not be read.
func userPlaces(home string) []filebrowser.Place {
	places, err := filebrowser.UserPlaces(xdg.OS, home)
	if err != nil {
		log.Printf("file chooser: places: %v", err)
	}
	return places
}

// authSignal sends what the user does in an authentication dialog no
// Authenticate call waits on, logging a signal the bus refused.
func authSignal(e *portaldialogs.Emitter) func(string, portaldialogs.AuthAction) {
	return func(handle string, a portaldialogs.AuthAction) {
		if err := e.AuthAction(handle, a); err != nil {
			log.Printf("portal dialogs: %v", err)
		}
	}
}

// setDefaultTimeout bounds the permission store's answers to the app
// chooser's "always use".
const setDefaultTimeout = 5 * time.Second

// setDefault is the app chooser's "always use": SetDefaults of the
// installed apps' resolver, of one type for the app that asked, with
// the portal's choices in store.
func setDefault(resolve func() opener.Resolver, store permissions.Store) func(id, contentType, requester string) error {
	return func(id, contentType, requester string) error {
		ctx, cancel := context.WithTimeout(context.Background(), setDefaultTimeout)
		defer cancel()
		return resolve().SetDefaults(ctx, store, id, []string{contentType}, requester)
	}
}

// printerRefresh is how often the print dialog reads the selected
// printer's state again.
const printerRefresh = 3 * time.Second

// servePortalHosts hosts the shell's halves of the portal backend on
// the shell's session bus connection: dev.stubbe.lys.PortalDialogs1 (access,
// account, app chooser, dynamic launcher and the wallpaper preview),
// dev.stubbe.lys.DialogQueue1 (confirmations), dev.stubbe.lys.FileChooser1
// and dev.stubbe.lys.Print1 (spooling over CUPS' IPP). Without a bus the
// portal answers those requests "other". The file chooser is handed to
// saves once it is up. The returned stop ends the hosts once the loop has
// ended, freeing what the file chooser still holds.
func servePortalHosts(conn *dbus.Conn, ui shellUI, saves *saveDialog, focused func() (string, bool), system func() *dbus.Conn) (stop func()) {
	if conn == nil {
		log.Print("portal hosts: no session bus")
		saves.serve(nil)
		return func() {}
	}
	application, outputs, current, font, sheet := ui.app, ui.outputs, ui.config, ui.font, ui.sheet
	home, user := ui.home, mounttable.CurrentUser()
	viewFile, presetsFile := "", ""
	var device func(context.Context, string) (ipp.Printer, error)
	if dir, ok := xdg.OS.StateDir(identity.Name); ok {
		viewFile, presetsFile = filepath.Join(dir, "file-chooser-view"), filepath.Join(dir, "print-presets")
		device = ipp.DeviceAttributes(filepath.Join(dir, "printer-certificates"))
	} else {
		log.Print("print: no state directory; network printers' capabilities are not read")
	}
	var down teardown
	net := newChooserNetwork(conn, home)
	down.add(net.close)
	chooser := filechooser.New(filechooser.Deps{
		Config: current,
		Open:   dialogOpener[filechooser.Window](application),
		KeySym: application.KeySym,
		Sheet:  sheet,
		Target: func() *app.Output { return dialogOutput(outputs(), focused) },
		Browser: filebrowser.Deps{
			Now:            ui.clock.Now,
			Invoke:         application.Invoke,
			Font:           font,
			MIME:           ui.mime,
			Fonts:          ui.fonts,
			Home:           home,
			Places:         func() []filebrowser.Place { return userPlaces(home) },
			Locations:      filebrowser.SystemLocations(home, user),
			WatchLocations: mounttable.Watch,
			Drives: func() *udisks.Client {
				if conn := system(); conn != nil {
					return udisks.New(conn, volumename.Localized)
				}
				return nil
			},
			Look:          filebrowser.LoadLook(viewFile),
			BookmarksFile: filebrowser.BookmarksFile(xdg.OS),
			RecentFile:    filebrowser.RecentFile(),
			TrashDirs:     func() []string { return fileops.SystemDirs(home, user) },
			ForgetImage:   application.ForgetImage,
			OpenFile:      quicklook.Opener(application),
			QuickLook:     quicklook.Of(application, sheet, func() *app.Output { return dialogOutput(outputs(), focused) }),
			Mail:          ui.mail,
			Documents:     dochelper.Opener(""),
			ReadText:      ui.images.Read,
			Mounts:        net.mounts,
			Network:       net.network,
			Devices:       filebrowser.MTPDevices(mtpfs.USB),
			Copies:        net.cache,
		},
		Copies: net.copies,
		Tell:   net.tell,
	})
	down.add(chooser.Close)
	saves.serve(chooser)
	down.export(conn, "file chooser", filechooseripc.NewDaemon(chooser).Export)
	resolve := ui.apps.Wait
	dialogs := dialoghost.New(dialoghost.Deps{
		Config: current,
		Now:    ui.clock.Now,
		Open:   dialogOpener[dialoghost.Window](application),
		Invoke: application.Invoke,
		KeySym: application.KeySym,
		Font:   font,
		Sheet:  sheet,
		Icons:  ui.fileIcons,
		Candidates: func(choices []string, contentType string) []desktopentry.App {
			return dialoghost.CandidateApps(resolve(), choices, contentType)
		},
		SetDefault: setDefault(resolve, permissions.Store{Conn: conn}),
		PickImage:  func(chosen func(string)) { pickImage(application, chooser, chosen) },
		Describe:   opener.Describer(resolve),
		Signal:     authSignal(portaldialogs.NewEmitter(conn)),
	})
	down.export(conn, "portal dialogs", portaldialogs.NewDaemon(dialogs).Export)
	down.export(conn, "dialog queue", dialogqueueipc.NewDaemon(dialogs).Export)
	cups := ipp.NewClient(ipp.DefaultServer())
	printer := printdialog.New(printdialog.Deps{
		Config:       current,
		Open:         dialogOpener[printdialog.Window](application),
		Invoke:       application.Invoke,
		KeySym:       application.KeySym,
		Font:         font,
		Sheet:        sheet,
		CUPS:         cups,
		LPOptions:    filepath.Join(home, ".cups", "lpoptions"),
		Clock:        ui.clock,
		RefreshEvery: printerRefresh,
		PresetsFile:  presetsFile,
		DNSSD: func() *dnssd.Client {
			if conn := system(); conn != nil {
				return dnssd.New(conn)
			}
			return nil
		},
		Device:     device,
		PickOutput: func(suggested string, chosen func(string)) { pickOutput(application, chooser, suggested, chosen) },
		Home:       home,
		User:       user,
	})
	down.export(conn, "print", printipc.NewDaemon(printer).Export)
	return down.run
}

// chooserNetwork is what the file chooser reaches network locations
// with: the locations it connected, how it connects, where it keeps
// the copies thumbnails and previews are made from, where it puts the
// copies of files apps open or save there (the runtime directory, gone
// at logout like the apps' hold on them), and how it tells of a version
// saved that could not be sent.
type chooserNetwork struct {
	mounts  *vfs.Mounts
	network *filebrowser.Network
	cache   *localcopy.Cache
	copies  string
	tell    func(summary, body string)
}

// chooserCopiesMax bounds the chooser's copies for thumbnails and
// previews.
const chooserCopiesMax = 256 << 20

// notifyTimeout bounds sending a notification.
const notifyTimeout = 5 * time.Second

func newChooserNetwork(conn *dbus.Conn, home string) chooserNetwork {
	servers := ""
	if dir, ok := xdg.OS.StateDir(identity.Name); ok {
		servers = filepath.Join(dir, "network-servers")
	}
	n := chooserNetwork{
		mounts:  vfs.NewMounts(),
		network: filebrowser.NewSystemNetwork(home, os.Getenv(sshagent.SocketEnv), client.NewKeychain(conn), servers),
	}
	if dir, ok := xdg.OS.CacheDir(identity.Name); ok {
		cache, err := localcopy.NewCache(filepath.Join(dir, "network-copies"), chooserCopiesMax)
		if err != nil {
			log.Printf("file chooser: files on network locations have no thumbnails or previews: %v", err)
		}
		n.cache = cache
	}
	if dir, ok := xdg.OS.RuntimeDir(identity.Name); ok {
		n.copies = filepath.Join(dir, "network-files")
	} else {
		log.Print("file chooser: no runtime directory; files on network locations cannot be chosen")
	}
	sender := desktopnotify.NewSender(conn)
	n.tell = func(summary, body string) {
		ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
		defer cancel()
		if err := sender.Send(ctx, desktopnotify.Notice{AppName: identity.Name, Summary: summary, Body: body}); err != nil {
			log.Printf("file chooser: tell %q: %v", summary, err)
		}
	}
	return n
}

// close disconnects every location the chooser connected.
func (n chooserNetwork) close() {
	if err := n.mounts.Close(); err != nil {
		log.Printf("file chooser: %v", err)
	}
	n.network.Close()
}

// dialogOutput is the output a portal dialog maps on: the focused one,
// as the app asking is normally the one focused, else the first; nil
// with no output.
func dialogOutput(outs []*app.Output, focused func() (string, bool)) *app.Output {
	if name, ok := focused(); ok {
		for _, o := range outs {
			if o.Name == name {
				return o
			}
		}
	}
	if len(outs) == 0 {
		return nil
	}
	return outs[0]
}

// pickImage lets the user choose a picture with the file chooser, for a
// dialog that offers to change one, and hands the path to chosen on the
// loop. The chooser waits on the user, so it runs off the loop.
func pickImage(application *app.Application, chooser *filechooser.Chooser, chosen func(string)) {
	images := filechooseripc.Filter{Name: "Images", Rules: []filechooseripc.Rule{{Kind: filechooseripc.RuleMIME, Value: mediatype.AnyImage}}}
	go func() {
		uris := chooser.Open(portaldialogs.Caller{Modal: true}, filechooseripc.OpenRequest{Title: "Choose a picture", Filters: []filechooseripc.Filter{images}}).URIs
		if len(uris) == 0 {
			return
		}
		if path, ok := fileuri.Path(uris[0]); ok {
			application.Invoke(func() { chosen(path) })
		}
	}()
}

// pickOutput lets the user choose the file Print to File writes with
// the file chooser, starting from suggested, and hands the path to
// chosen on the loop.
func pickOutput(application *app.Application, chooser *filechooser.Chooser, suggested string, chosen func(string)) {
	chooseSave(application, chooser, filechooseripc.SaveRequest{
		Title: shelllocale.T("print-to-file"), CurrentName: filepath.Base(suggested), CurrentFolder: filepath.Dir(suggested),
	}, chosen)
}

// chooseSave lets the user choose where to save with chooser's save
// dialog r, and hands the path to chosen on the loop, nothing on a
// cancel. The chooser waits on the user, so it runs off the loop.
func chooseSave(application *app.Application, chooser *filechooser.Chooser, r filechooseripc.SaveRequest, chosen func(string)) {
	go func() {
		uris := chooser.Save(portaldialogs.Caller{Modal: true}, r).URIs
		if len(uris) == 0 {
			return
		}
		if path, ok := fileuri.Path(uris[0]); ok {
			application.Invoke(func() { chosen(path) })
		}
	}()
}

// saveDialog is the file chooser's save dialog for the shell's own
// surfaces, which the portal hosts serve once they are up (serve).
type saveDialog struct {
	ready   chan struct{}
	chooser *filechooser.Chooser
}

func newSaveDialog() *saveDialog { return &saveDialog{ready: make(chan struct{})} }

// serve hands over the file chooser the portal hosts serve, nil for
// none.
func (s *saveDialog) serve(chooser *filechooser.Chooser) {
	s.chooser = chooser
	close(s.ready)
}

// saveAs asks with title where to save a file named name once the
// file chooser is up, and hands the path to chosen on application's
// loop.
func (s *saveDialog) saveAs(application *app.Application) func(title, name string, chosen func(string)) {
	return func(title, name string, chosen func(string)) {
		go func() {
			<-s.ready
			if s.chooser == nil {
				log.Printf("save %q: the file chooser has no session bus to serve on", name)
				return
			}
			chooseSave(application, s.chooser, filechooseripc.SaveRequest{Title: title, CurrentName: name}, chosen)
		}()
	}
}

// dialogOpener maps a host's dialog (dialogsurface.Open) as its own Window
// type; a failure is a nil interface, never a typed nil.
func dialogOpener[W interface{ Close() }](application *app.Application) func(dialogsurface.Spec) (W, error) {
	return func(s dialogsurface.Spec) (W, error) {
		w, err := dialogsurface.Open(application, s)
		if err != nil {
			var none W
			return none, err
		}
		// Always holds: the assertions below pin every host's Window.
		win, _ := any(w).(W)
		return win, nil
	}
}

// Every host's Window is a dialog surface.
var (
	_ dialoghost.Window  = dialogsurface.Window(nil)
	_ filechooser.Window = dialogsurface.Window(nil)
	_ printdialog.Window = dialogsurface.Window(nil)
)
