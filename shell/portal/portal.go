// Package portal is lys-shell's xdg-desktop-portal backend: the
// org.freedesktop.impl.portal.* interfaces the compositor-independent
// xdg-desktop-portal frontend routes sandboxed apps' requests to,
// served as one object under the org.freedesktop.impl.portal.desktop.lys
// name that `lys-shell portal` claims. Interactive interfaces delegate their dialogs to the running
// shell over its own D-Bus services.
package portal

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/portal/permissions"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/toplevels"
	"github.com/stubbedev/lys/shell/service/screenshare"
)

// BusName is the backend's well-known name (lys-shell.portal's DBusName).
const BusName = screenshare.BusName

// ObjectPath is where every interface is mounted.
const ObjectPath = screenshare.Path

// shellName is what the portal's PipeWire client and EIS seat are
// called, and what its ScreenCast streams are named after.
const shellName = identity.Name

// screencastNode is the PipeWire node name of every ScreenCast stream.
const screencastNode = shellName + "-screencast"

// Backend is the running portal backend.
type Backend struct {
	requests
	cfg      *config.Service
	settings *settings
	sessions *sessions
	// spawn starts a program the portal hands off to (detach; a
	// recorder in tests).
	spawn      func(argv, env []string) error
	logind     *logind
	inhibitor  *inhibitor
	notifier   *notifier
	clipboard  *clipboardBridge
	shortcuts  *globalShortcuts
	screenCast *screenCast
	remote     *remoteDesktop
	input      *inputCapture
	shares     *shares
	// windows is the compositor's window list (a fake in tests).
	windows windowSource
	// dataDir is lys-shell's data directory, "" when none resolves.
	dataDir string
	// account is the user the Account portal offers (useraccount.Current;
	// a fake user database in tests).
	account func() (useraccount.Account, error)
	resolve func() opener.Resolver
	// spawner starts the apps the portal opens (a mail client's compose
	// window).
	spawner *spawn.Spawner
	// now is the clock grants age and streams pace by.
	now func() time.Time
	// getenv reads the session's environment, where a mail client's
	// terminal is looked for.
	getenv func(string) string
}

// Deps is what the backend is built over.
type Deps struct {
	// Conn is the session bus the backend serves on.
	Conn   *dbus.Conn
	Config *config.Service
	// Spawner starts the apps the portal opens.
	Spawner *spawn.Spawner
	// Now is the clock grants age and streams pace by.
	Now func() time.Time
	// Getenv reads the session's environment (os.Getenv): where a
	// terminal is looked for and the seat's keymap resolves its
	// includes.
	Getenv func(string) string
	// Resolve is the installed apps the portal opens files and mail
	// with, from the process's one app index (opener.Index.Wait).
	Resolve func() opener.Resolver
	// WM asks the session's lys-wm (wmclient.Session).
	WM *wmclient.Client
}

// New builds the backend over d.
func New(d Deps) *Backend { return newBackend(d, shellAppearBound) }

// newBackend builds the backend over d, waiting up to shellBound for the
// shell to take a dialog.
func newBackend(d Deps, shellBound time.Duration) *Backend {
	if d.Resolve == nil {
		panic("portal: Deps.Resolve is nil")
	}
	conn := d.Conn
	r := requests{conn: conn, shellBound: shellBound}
	b := &Backend{
		requests: r, cfg: d.Config, sessions: newSessions(conn), spawner: d.Spawner, now: d.Now, getenv: d.Getenv,
		settings: newSettings(d.Config, xdg.OS),
		spawn:    detach, logind: &logind{}, notifier: newNotifier(conn),
		account: useraccount.Current, resolve: d.Resolve,
	}
	b.inhibitor = newInhibitor(conn, b.sessions, b.logind)
	if dir, ok := xdg.OS.DataDir(identity.Name); ok {
		b.dataDir = dir
	}
	b.windows = &windowList{conn: conn, watch: toplevels.Watch}
	// One Wayland connection serves every interface that needs the
	// compositor, started by the first of them.
	loop := &waylandLoop{}
	wm := lysWM{d.WM}
	sr := sessionRequests{requests: r, sessions: b.sessions}
	b.screenCast = newScreenCast(sr, b.castReminder(), screenStreams{openDevice: openVulkanAllocator, now: d.Now}.start, loop.outputs, wm)
	b.remote = newRemoteDesktop(sr, b.screenCast, compositorSeat(d.Getenv))
	b.shares = newShares(conn, b.sessions, wm.windowTitles)
	b.clipboard = newClipboardBridge(conn, b.sessions, waylandClipboardStarter(loop))
	b.shortcuts = newGlobalShortcuts(sr, permissions.ShortcutsPath(), waylandShortcutsStarter(loop), d.Now)
	loop.onEnd(b.clipboard.loopEnded)
	loop.onEnd(b.shortcuts.loopEnded)
	b.input = offeredInputCapture(sr, loop, wm)
	return b
}

// interfaces is every interface the backend mounts at ObjectPath.
func (b *Backend) interfaces() []dbusx.Interface {
	ifaces := append([]dbusx.Interface{
		b.settings.iface(),
		lockdown{b.cfg}.iface(),
		background{b.requests, b.notifier, b.windows}.iface(),
		usbIface(b.requests),
		emailIface(b.requests, b.resolve, mailLaunch{spawner: b.spawner, getenv: b.getenv}),
		secretIface(b.requests, b.cfg),
		b.inhibitor.iface(),
		screenshotIface(b.requests),
		fileChooserIface(b.requests),
		printIface(b.requests),
		b.clipboard.iface(),
		b.shortcuts.iface(),
		b.screenCast.iface(),
		b.remote.iface(),
		b.shares.iface(),
		b.notifier.iface(),
		wallpaperIface(b.requests, b.cfg, b.dataDir),
	}, dialogIfaces(b.requests, b.cfg, b.account)...)
	if b.input != nil {
		ifaces = append(ifaces, b.input.iface())
	}
	return ifaces
}

// Serve has the connection answer property reads in order, mounts the
// interfaces, learns the notification daemon's capabilities and follows
// them, claims BusName (failing loudly when another backend owns it
// rather than queueing and idling forever) and starts the settings and
// lockdown watchers, the notification action forwarder and the
// follower of lys-wm's virtual outputs. The returned stop ends
// them all, runs every live session's cleanup and drops the name.
func (b *Backend) Serve() (stop func(), err error) {
	changes := dbusx.OrderPropertyChanges(b.conn, logutil.Logged("portal"))
	if _, err := dbusx.Export(b.conn, ObjectPath, b.interfaces()...); err != nil {
		return nil, fmt.Errorf("cannot register D-Bus object: %w", err)
	}
	unfollow, err := b.notifier.followCapabilities(changes)
	if err != nil {
		return nil, err
	}
	release, err := dbusx.Own(b.conn, BusName)
	if err != nil {
		unfollow()
		return nil, fmt.Errorf("cannot request D-Bus name: %w", err)
	}
	unforward, err := b.notifier.forward()
	if err != nil {
		// Buttons still show; their presses just do not reach the app.
		warnf("notification: cannot subscribe to ActionInvoked: %v", err)
		unforward = func() {}
	}
	unwatch := b.settings.watch(b.conn)
	unwatchLockdown := lockdown{b.cfg}.watch(changes)
	unfollowVirtual := b.screenCast.followVirtual(changes)
	return func() {
		b.shortcuts.close()
		unfollowVirtual()
		unwatchLockdown()
		unwatch()
		unfollow()
		unforward()
		b.sessions.clearAll()
		b.windows.close()
		b.logind.close()
		release()
	}, nil
}
