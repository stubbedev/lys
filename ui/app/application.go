// Application runs many windows — toplevels and layer surfaces — on one
// session and one parked event loop. It is lys-ui's counterpart of
// relm4's Application/Window model (see docs/application-model.md): the
// process owns one connection, windows are created declaratively, and
// every window joins the same parked loop with its own dirty state,
// frame pacing, and tooltip bookkeeping.
package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/portalsettings"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/gtksettings"
	"github.com/stubbedev/lys/ui/internal/animclock"
	"github.com/stubbedev/lys/ui/internal/clipboard"
	"github.com/stubbedev/lys/ui/internal/datacontrol"
	"github.com/stubbedev/lys/ui/internal/dragdrop"
	"github.com/stubbedev/lys/ui/internal/inspect"
	"github.com/stubbedev/lys/ui/internal/layersurface"
	"github.com/stubbedev/lys/ui/internal/notify"
	"github.com/stubbedev/lys/ui/internal/recentfiles"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/sysfont"
	"github.com/stubbedev/lys/ui/internal/window"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// Application is a set of windows sharing one session.
type Application struct {
	sess *wlsession.Session
	// gpu is the windows' GPU renderer (renderer), nil drawing on the
	// CPU; gpuTried marks the one attempt to open it, gpuErr its
	// failure under LYS_UI_RENDERER=gpu.
	gpu        *gpuRenderer
	gpuTried   bool
	gpuErr     error
	gpuOpening sync.WaitGroup
	gpuLanding atomic.Pointer[gpuRenderer]
	gpuOpen    func(rendererPlan) (*gpuRenderer, error)
	// gpuPending marks a renderer opening on a worker, and gpuWaiting
	// the wakes of the Videos waiting for it to decode on (videotexture.go)
	// and of WhenRendererSettled.
	gpuPending bool
	gpuWaiting []gpuWaiter
	// videoMemory allocates a Video surface's buffers (video.go).
	videoMemory func(size int) (videoMemory, error)
	// warmFonts scans the system fonts off the loop at start, stopped
	// with the application (fontwarm.go).
	warmFonts   func(context.Context)
	gpuLosses   gpu.Losses
	tooltipFace *render.Typeface
	// tooltipOpts tunes tooltips (SetTooltipOptions).
	tooltipOpts TooltipOptions
	// toastHost is the default toast window (SetToastHost).
	toastHost Host
	onKey     func(r *widget.Router, keycode uint32, mods wlsession.Mods)
	// onDisconnect is the compositor-disconnect policy hook; see
	// app/disconnect.go. disconnectOnce makes it fire exactly once, and
	// step is the dispatch seam (sess.Step in production) tests drive
	// without a compositor.
	onDisconnect     func(DisconnectedEvent)
	disconnectOnce   atomic.Bool
	step             func() error
	inhibitShortcuts func(*hostWindow) (inhibitor, error)
	// accels is the accelerator table: named actions plus keysym+mods
	// bindings, consulted by routeKey before text routing.
	accels     *accelTable
	ime        *imeController
	stalled    bool
	frameClock animclock.FrameClock
	anim       *anim.Clock
	// env is the environment of the session the application was built
	// on, the one place its LYS_UI_* switches and XDG paths come from;
	// stdout takes the startup doctor block.
	env        xdg.Env
	stdout     io.Writer
	noAnim     bool
	ownReduced bool
	surfaces   surfx.Profile
	// clip is the seat's clipboard: ctrl+c/x/v via routeKey and the
	// text menu reach it through editClip, and primary carries the
	// primary-selection behavior (middle-click paste, copy-on-select).
	clip     *clipboard.Clipboard
	editClip *editClipboard
	primary  *primarySelection
	// dnd drives drag-and-drop for every window on this application;
	// inert when the compositor lacks a data device.
	dnd *dragdrop.Controller
	// onTransferError hears failed pastes and drops
	// (SetTransferErrorHandler).
	onTransferError func(error)
	// onPopupError hears widget popups that could not open
	// (SetPopupErrorHandler).
	onPopupError func(error)
	// dataControl is the lazily bound data-control device
	// (datacontrol.go); nil until DataControl first succeeds.
	dataControl *datacontrol.Device

	// inspector state: armed enables the chords (ctrl+shift+i/d), on
	// paints the widget-tree overlay. Armed by LYS_UI_INSPECT=1 or an
	// explicit SetInspect/ToggleInspect; see inspect.go.
	inspectArmed bool
	inspectOn    bool

	// stopTrim cancels the buffer trim timer; nil while no window
	// holds a spare buffer (armTrim).
	stopTrim func()

	windows []*hostWindow
	// probes follow the usable areas WatchUsable watches.
	probes   []*usableProbe
	dialogs  []*Dialog
	popovers popoverRegistry
	// openPopovers are the popovers the loop drives, oldest first.
	openPopovers []*openPopover
	// toasts tracks each window's toast stack (see toast.go).
	toasts toastRegistry
	portal *portalsettings.Monitor
	// gtkIni is settings.ini, read on first use (gtkSettings).
	gtkIniOnce       sync.Once
	gtkIni           gtksettings.Settings
	stopMotionFollow func()
	widgetHooks      []func()
	lockWatchers     watchers[Locks]
	layoutWatchers   watchers[KeyboardLayout]
	toplevelWatchers []*func()
	stopIconFollow   func()
	stopWeightFollow func()
	stopIconReset    func()
	// windowIcons (windowicon.go): per-window overrides and the app
	// default posted through xdg-toplevel-icon-v1, plus the icons
	// currently applied to live host windows.
	windowIcons  map[*Window]*postedIcon
	appliedIcons map[*hostWindow]*postedIcon
	defaultIcon  *postedIcon
	// defaultIconSrc and windowIconSrc are the images behind them, what
	// a reconnect posts again.
	defaultIconSrc image.Image
	windowIconSrc  map[*Window]image.Image
	// a11y runs the AT-SPI bridge; a11yMode is SetAccessibility's choice.
	a11y     a11yRunner
	a11yMode A11yMode
	// sessionBus is WithSessionBus's connection, nil to dial our own.
	sessionBus *dbus.Conn
	// reconnect is SetReconnect's policy (nil: clean exit);
	// rebuildPlan holds the windows a disconnect planned to rebuild;
	// sleep is how redial waits between attempts.
	reconnect   *ReconnectOptions
	rebuildPlan []*hostWindow
	sleep       func(time.Duration)
	// carriedToasts are the planned windows' toasts, set aside for the
	// rebuilt windows.
	carriedToasts map[*hostWindow]movedToasts
	quit          bool
	// recentFiles (filedialog.go) lazily owns the desktop's shared
	// recently-used list; nil until a file dialog with Recents runs.
	recentFiles *recentfiles.Manager
	// palette (dialog.go) is this application's color-chooser picks,
	// scoped per process instead of a process global (#84).
	palette appPalette
	// eyedrop (eyedropper.go): the once-checked screencopy
	// availability for the color chooser's pick-from-screen button.
	eyedropChecked bool
	eyedropOK      bool
	// notify (notification.go): the once-started desktop notifier and
	// the per-notification callback table; the connection dies with
	// the loop.
	notifyOnce  sync.Once
	notifyMu    sync.Mutex
	notifyStore *notify.Notifier
	notifyOpts  notifyLedger
	// launcher (launcher.go): the OpenURL/OpenPath transport state.
	launchState launcher
	// shortcuts (globalshortcuts_portal.go): the lazily created portal
	// GlobalShortcuts session, the fallback transport.
	shortcuts portalShortcuts
	// portals is the Inhibit/Background portal client, created on
	// first use (portals.go).
	portals     *desktopPortals
	portalsOnce sync.Once
	// sessionLock is the lock this application holds (sessionlock.go);
	// while it exists the loop runs on with no window mapped.
	sessionLock *SessionLock
	// holds counts unreleased Holds; while any is held the loop runs on
	// with no window mapped.
	holds int
	rep   *keyRepeater
	arm   func(time.Time)
	// queues is the Invoke/Every plumbing and wake the loop-kick call;
	// wake is a field so tests can drive Invoke without a session.
	queues loopQueues
	wake   func(time.Duration)
	// watchers are the loop-owned stoppables: the WatchFD and WatchFiles
	// pollers and the typed messengers of message.go, all stopped with
	// the loop; ended closes when the loop ends, releasing a poller
	// waiting on a dropped invoke.
	watchers  stopSet
	closeOnce sync.Once
	endedOnce sync.Once
	ended     chan struct{}
	endedMu   sync.Mutex
}

// IdleInhibitAvailable reports whether the compositor supports the
// idle-inhibit protocol; false on compositors without it.
func (a *Application) IdleInhibitAvailable() bool { return a.sess.IdleInhibitAvailable() }

// InhibitIdle holds the compositor's idle and suspend for as long as
// the returned release function goes uncalled: while a media player
// runs or a download is in flight, the screen stays on. The inhibitor
// binds to the host's surface. Fails when the protocol is
// unavailable.
func (a *Application) InhibitIdle(host Host) (func(), error) {
	inhibitor, err := a.sess.InhibitIdle(host.HostSurface())
	if err != nil {
		return nil, err
	}
	return inhibitor.Destroy, nil
}

// Option configures an Application at NewApplication.
type Option func(*Application)

// WithSessionBus has the application read the desktop's settings and
// accessibility switch over conn, a session bus connection the caller
// already holds and keeps: the application opens no session bus
// connection of its own for them, and never closes conn.
func WithSessionBus(conn *dbus.Conn) Option {
	return func(a *Application) { a.sessionBus = conn }
}

// WithoutMotion runs the application under anim.MotionNone whatever the
// desktop asks, as LYS_UI_NO_ANIM=1 does: for a host that screenshots
// or tests what it shows settled.
func WithoutMotion() Option {
	return func(a *Application) { a.noAnim = true }
}

// NewApplication binds an application to a connected session and starts
// opening its GPU renderer, so that the device is there, or nearly, by
// the first window.
func NewApplication(sess *wlsession.Session, opts ...Option) *Application {
	a := &Application{
		sess:         sess,
		anim:         anim.NewClock(time.Now),
		sleep:        time.Sleep,
		env:          sess.Getenv,
		stdout:       os.Stdout,
		primary:      &primarySelection{},
		ime:          newIMEController(sess),
		wake:         sess.WakeAfter,
		arm:          sess.SetDeadline,
		step:         sess.Step,
		windowIcons:  make(map[*Window]*postedIcon),
		appliedIcons: make(map[*hostWindow]*postedIcon),
		videoMemory:  newUdmabufMemory,
		warmFonts:    sysfont.Warm,
	}
	a.inhibitShortcuts = a.sessionInhibitShortcuts
	a.launchState = launcher{openURI: a.portalOpenURI}
	a.dnd = dragdrop.New(sess, a.Invoke)
	a.OnStop(func() { a.dnd.Stop() })
	a.installClipboard(sess)
	a.widgetHooks = append(a.bindLoopHooks(),
		// Stylesheet files hot-reload through an inotify watch on the loop:
		// the widget package cannot reach it, so the app lends it one, and
		// nothing polls.
		widget.SetStylesheetWatcher(func(dirs []string, changed func()) (func(), error) {
			return a.WatchFiles(dirs, changed)
		}),
	)
	// Icon lookups start on settings.ini's gtk-icon-theme-name, for a
	// session without a settings portal, and follow the portal's live
	// icon-theme setting: a switch swaps the resolution theme (an empty
	// name keeps the previous one, Warn) and the cache generation
	// moves, so live themed icons re-resolve. Any cache reset (that switch, new search
	// paths, a refresh) is bridged into the loop as the repaint that
	// walks the damage and picks the change up.
	for _, opt := range opts {
		opt(a)
	}
	if a.env("LYS_UI_NO_ANIM") == "1" {
		a.noAnim = true
	}
	a.accels = newAccelTable(a.anim.Now)
	a.rep = newKeyRepeater(a.anim.Now, sess.RepeatInfo, sess.KeyRepeats, sess.AfterSync)
	a.OnStop(startFontWarm(a.warmFonts))
	if a.sessionBus != nil {
		a.portal = portalsettings.NewOn(a.sessionBus)
	} else {
		a.portal = portalsettings.New()
	}
	if name := a.gtkSettings().IconThemeName; name != "" {
		icons.Default().ApplyIconTheme(name)
	}
	a.stopIconFollow = a.portal.OnIconThemeChange(icons.Default().ApplyIconTheme)
	a.followIconWeight(icons.Default())
	a.repaintOnIconReset(icons.Default())
	a.followReducedMotion()
	if inspect.Requested(a.env) {
		a.setInspect(true)
	}
	if inspect.DoctorRequested(a.env) {
		fmt.Fprint(a.stdout, inspect.Doctor(sess, inspect.DoctorOptions{}))
	}
	a.startRendering()
	return a
}

func (a *Application) bindLoopHooks() []func() {
	return []func(){
		// What the widgets ask for off the loop (images, icons, stylesheet
		// files) answers through the loop queue, the only sanctioned bridge
		// (docs/threading.md).
		widget.SetInvoker(a.Invoke),
		// Rejected input (a key into a read-only field, a value that does
		// not parse) rings the system bell for the widget's window.
		widget.SetErrorBell(a.ringFor),
		widget.SetSurfaceFade(a.fadeSurface),
		// A GPUArea arranged on screen asks for its presentation surface: a
		// subsurface of its window (gpuarea.go).
		widget.SetGPUHost(a.gpuSurfaceFor),
		// A Video of a YUV stream arranged on screen asks for a subsurface of
		// its window its frames go to as YUV dmabufs (video.go).
		widget.SetVideoHost(a.videoSurfaceFor),
		// A Video of a stream decoding on the GPU asks for a subsurface its
		// frames are drawn onto, on the renderer's device (videotexture.go).
		widget.SetTextureHost(a.textureSurfaceFor),
		widget.SetSurfaceOriginResolver(a.surfaceOrigin),
		// Tree mutations (Box.Remove/RemoveAt/Clear/InsertAt, Stack.Remove,
		// Scroll.SetChild, ...) must not leave a window's router pointing at
		// a detached widget: the hook drops hover, press, focus, and
		// drop-target state for the removed subtree, so no KeyAction reaches
		// a dead widget — and, through router.Hovered(), no tooltip dwells
		// on a ghost (tooltipCtl opens and closes on the router's hover).
		// It covers the window routers — popups run transient routers over
		// short-lived trees.
		widget.SetRemovedHook(func(w widget.Widget) {
			for _, win := range a.windows {
				win.router.Forget(w)
			}
		}),
	}
}

// Clipboard returns the seat's clipboard. Its methods touch the
// Wayland connection: call them on the loop goroutine (inside Invoke
// from elsewhere).
func (a *Application) Clipboard() *Clipboard { return a.clip }

// installClipboard wires the session's clipboard to every window's
// ctrl+c/x/v and text menu, plus the primary-selection behavior
// (middle-click paste, and copy-on-select once SetCopyOnSelect turns it
// on), and gives it the application's loop: its reads deliver there, it
// expires claims there (Clipboard.WriteExpiring), and its transfers end
// with it.
func (a *Application) installClipboard(sess *wlsession.Session) {
	c := clipboard.New(sess)
	a.clip = c
	a.primary.src = c
	a.editClip = &editClipboard{clip: c, report: a.reportTransfer}
	c.SetScheduler(func(d time.Duration, fn func()) { time.AfterFunc(d, func() { a.Invoke(fn) }) }, a.Invoke)
	a.OnStop(c.Stop)
}

// SetCopyOnSelect turns X11-style copy-on-select on or off; a finished
// selection claims the primary selection, so a middle click pastes it.
// Default off.
func (a *Application) SetCopyOnSelect(on bool) { a.primary.copyOnSelect = on }

// SetTooltipFace sets the face hover tooltips render with; nil is the
// system UI face.
func (a *Application) SetTooltipFace(f *render.Typeface) { a.tooltipFace = f }

// OnKey observes every key press on the focused window, after widget
// routing and accelerators, for app-level keybindings. It still sees
// keys an accelerator consumed; accelerators only suppress text
// routing and widget actions.
func (a *Application) OnKey(fn func(r *widget.Router, keycode uint32, mods wlsession.Mods)) {
	a.onKey = fn
	for _, w := range a.windows {
		w.keyChain = a.combineOnKey(w.cfg.onKey)
	}
}

// combineOnKey chains one window's OnKey hook with the app-wide one:
// whichever is set, else both window-first. Precomputed at window
// creation and on every OnKey install, so a key press never builds
// the pair.
func (a *Application) combineOnKey(window func(r *widget.Router, keycode uint32, mods wlsession.Mods)) func(r *widget.Router, keycode uint32, mods wlsession.Mods) {
	if window == nil {
		return a.onKey
	}
	if a.onKey == nil {
		return window
	}
	windowKey, appKey := window, a.onKey
	return func(r *widget.Router, code uint32, m wlsession.Mods) {
		windowKey(r, code, m)
		appKey(r, code, m)
	}
}

// Quit ends Run at the next loop check, regardless of open windows.
func (a *Application) Quit() { a.quit = true }

// done reports whether Run should return: Quit was called, or every
// window closed with no session lock and no Hold held. A held lock
// keeps the loop alive with nothing mapped — its last output may be
// unplugged, and only this process can unlock the session.
func (a *Application) done() bool {
	return a.quit || (len(a.windows) == 0 && a.sessionLock == nil && a.holds == 0)
}

// Hold keeps Run going with no window mapped, for an application whose
// work is not on screen: a portal serving the clipboard over the
// data-control device, a daemon that maps surfaces only on request.
// The returned release ends the hold (once; later calls do nothing),
// and Run returns at its next check when nothing else keeps it alive.
// Call both on the loop goroutine, or before Run.
func (a *Application) Hold() (release func()) {
	a.holds++
	released := false
	return func() {
		if released {
			return
		}
		released = true
		a.holds--
	}
}

// WindowConfig declares a toplevel window.
type WindowConfig struct {
	// Title and AppID identify the window to the compositor.
	Title, AppID string
	// Width and Height request the initial size in logical pixels
	// (surface coordinates; the device scale is applied once at the
	// buffer boundary). A zero axis defaults to Root's natural size, as
	// GTK's default size does: what the window takes when the
	// compositor leaves the size to the client (a zero configure).
	Width, Height uint32
	// MinWidth and MinHeight constrain how far the compositor may
	// resize the window down; zero axes are unconstrained. Layout clamps
	// to the same limits client-side. The minimum sent as set_min_size
	// is GTK's, never below Root's least size (its minimum width, and
	// its minimum height at the window's width), re-measured every
	// frame: a floating window grows when its content outgrows it, and
	// content that scrolls keeps it shrinkable.
	MinWidth, MinHeight uint32
	// MaxWidth and MaxHeight constrain how far the compositor may
	// resize the window up (set_max_size), and cap the minimum Root's
	// least size raises; zero axes are unconstrained, in logical pixels
	// like every size in the toolkit.
	MaxWidth, MaxHeight uint32
	// Scale is the initial integer output scale the surface renders at;
	// zero means 1. With the fractional-scale protocol the compositor's
	// preferred scale (1.25 and friends) overrides this live.
	Scale int
	// Root is the window's widget tree.
	Root widget.Widget
	// Background fills the frame before the tree paints. An alpha of
	// 255 sets wl_surface.set_opaque_region automatically; an alpha
	// below 255 leaves the surface translucent for compositor blur
	// (panels: alpha 200-235 - docs/ui/architecture.md, rule 13).
	Background render.Color
	// Opaque forces the opaque region even though Background is
	// translucent; see app.Config.Opaque.
	Opaque bool
	// ContentType hints what the window shows (a photo viewer, a video
	// player, a game) so the compositor may tune for it; ignored where
	// the compositor lacks wp_content_type_v1.
	ContentType ContentType
	// BackgroundBlur asks the compositor to blur what is behind the
	// window, in Root's rounded shape, through ext_background_effect_v1
	// - pair it with a translucent Background and a translucent root
	// (the .glass class). Where no blur is in effect the root carries
	// the blur-unavailable class, which turns .glass opaque.
	BackgroundBlur bool
	// Parent, when set, makes the window transient for it from the
	// first commit (SetTransientFor): a toolbox above its owner.
	Parent *Window
	// ForeignParent, when set, makes the window transient for another
	// client's toplevel from the first commit, named by the xdg-foreign
	// handle that client exported it as (a portal request's
	// "wayland:<handle>" without the prefix): the compositor keeps the
	// window above it, on its workspace. It excludes Parent, and the
	// window fails to open on a compositor that cannot import a handle
	// (ErrForeignParentUnsupported).
	ForeignParent string
	// OnParentLost runs on the loop goroutine, once, when the foreign
	// parent goes away or the handle names no toplevel; the window stays
	// mapped, without a parent.
	OnParentLost func()
	// Modal hints the compositor (xdg_dialog_v1) that the window is a
	// modal dialog of its parent, so it blocks input to that window
	// only; ignored where the compositor lacks the protocol.
	Modal bool

	margin uint32

	// OnPress fires after the router recorded a press (chrome drag,
	// context menus).
	OnPress func(button uint32, over widget.Widget)
	// OnPointerMove receives raw pointer positions in surface pixels.
	OnPointerMove func(x, y float64)
	// OnResize runs on the loop goroutine whenever the window's logical
	// size changes, the first configured size included, before that
	// frame lays out.
	OnResize func(width, height int)
	// OnKey receives every key press routed to this window, after
	// widget routing, for app-level keybindings.
	OnKey func(r *widget.Router, keycode uint32, mods wlsession.Mods)
	// KeyCapture sees every key press routed to this window (repeats
	// included) before anything else does: built-in widget handling,
	// accelerators, text routing, and OnKey. Returning true consumes
	// the press. It is GTK's capture phase - a launcher's bound keys
	// (Return, Tab, Up) act on its list while every other key still
	// types into the focused entry. The Accel carries the keysym
	// normalized as accelerators are and the held modifiers with caps
	// lock masked out, so it compares equal to ParseAccel of a
	// binding's name.
	KeyCapture func(Accel) bool
	// OnPresented runs on the loop goroutine once the compositor
	// reports the window's first buffer presented through
	// wp_presentation, retrying with the next commit when one is
	// discarded; without wp_presentation, at the first frame callback
	// after the first commit. That is the moment a replacement can
	// take over from the surface it replaces. A reconnect rebuilds the
	// window, and it runs again for the new one.
	OnPresented func()
	// OnOutputs runs on the loop goroutine whenever the outputs the
	// window is on (Window.Outputs) change.
	OnOutputs func()
	// OnClosed runs when the window closed (compositor request accepted,
	// client Close, or output gone).
	OnClosed func()
}

// LayerConfig declares a layer surface: the bar/panel/launcher shape.
// Anchors, margins, exclusive zone, and keyboard interactivity are
// declarative — set once at creation, per gtk4-layer-shell's model.
type LayerConfig struct {
	// Output pins the surface to one output; nil lets the compositor
	// choose.
	Output *wlsession.Output
	// Layer selects the stack layer (background through overlay).
	Layer layersurface.Layer
	// Anchor selects the anchored edges.
	Anchor layersurface.Anchor
	// Margin distances the surface from the anchored edges. A surface
	// sized to its content on both axes with no exclusive zone, playing
	// the toolkit's motion, grows past the content by what the content
	// paints outside itself through every frame of its motion, and its
	// margins shrink by as much: the content keeps Margin, and its
	// shadow and transitions are never clipped.
	Margin layersurface.Margins
	// Width and Height: the surface size in logical pixels (the device
	// scale is applied once at the buffer boundary). A zero axis is
	// automatic, as in gtk4-layer-shell: anchored on both of its edges
	// it stretches across the output, otherwise it takes Root's natural
	// size and follows it as the content changes.
	Width, Height uint32
	// ExclusiveZone reserves space along anchored edges; negative
	// values distance instead.
	ExclusiveZone int32
	// Keyboard selects keyboard interactivity (none, exclusive,
	// on-demand) — a launcher overlay grabs with exclusive.
	Keyboard layersurface.KeyboardMode
	// Namespace tags the surface for compositor-side rules.
	Namespace string
	// Scale is the initial integer output scale; zero derives it from
	// Output, then 1. With the fractional-scale protocol the
	// compositor's preferred scale overrides this live.
	Scale int
	// Root is the window's widget tree.
	Root widget.Widget
	// Background fills the frame before the tree paints. An alpha of
	// 255 sets wl_surface.set_opaque_region automatically; an alpha
	// below 255 leaves the surface translucent for compositor blur
	// (panels: alpha 200-235 - docs/ui/architecture.md, rule 13).
	Background render.Color
	// Opaque forces the opaque region even though Background is
	// translucent; see app.Config.Opaque.
	Opaque bool
	// ContentType and BackgroundBlur mirror WindowConfig.
	ContentType    ContentType
	BackgroundBlur bool
	// OnPress, OnPointerMove, OnResize, OnKey, KeyCapture mirror
	// WindowConfig.
	OnPress       func(button uint32, over widget.Widget)
	OnPointerMove func(x, y float64)
	OnResize      func(width, height int)
	OnKey         func(r *widget.Router, keycode uint32, mods wlsession.Mods)
	KeyCapture    func(Accel) bool
	// OnPresented mirrors WindowConfig.OnPresented.
	OnPresented func()
	// Prepare runs on the loop before each frame and reports whether what
	// the frame paints is there. While it is not, the surface keeps the
	// frame it shows and the new one stays owed: whoever brings what is
	// missing does it through Invoke, which draws again. Nil is always
	// ready.
	Prepare func() bool
	// OwnMotion is a surface that plays its own enter and exit, so the
	// toolkit adds none: it would scale the whole buffer in software on
	// every frame, far too dear for one that covers an output, and Close
	// then closes at once.
	OwnMotion bool
	// OnClosed runs when the surface closed or its output went away.
	OnClosed func()
}

// layerMotion is a layer surface's animation profile.
func layerMotion(cfg LayerConfig) surfx.Kind {
	if cfg.OwnMotion {
		return surfx.KindStill
	}
	return surfx.KindOverlay
}

// NewWindow creates a toplevel window from a declarative config and
// adds it to the application. The window joins the loop on the next
// Run iteration (or immediately when Run is already running).
func (a *Application) NewWindow(cfg WindowConfig) (*Window, error) {
	return a.newWindowWindow(cfg, surfx.KindStill)
}

// newWindowWindow creates the toplevel and its loop state. animKind
// is the surface-animation profile: KindStill for plain toplevels,
// which open and close instantly.
func (a *Application) newWindowWindow(cfg WindowConfig, animKind surfx.Kind) (*Window, error) {
	w := &Window{app: a, cfg: cfg, kind: animKind}
	if _, err := a.openWindow(w, cfg); err != nil {
		return nil, err
	}
	return w, nil
}

// openWindow gives handle w a toplevel on the current session, built
// from cfg, with its loop state - the first open, and the rebuild on a
// new connection, which keeps every *Window an app holds valid.
func (a *Application) openWindow(w *Window, cfg WindowConfig) (*hostWindow, error) {
	if a.sess.WmBase() == nil {
		return nil, errors.New("app: compositor has no xdg_wm_base; windows unsupported")
	}
	if err := cfg.parentErr(a.sess.Importer() != nil); err != nil {
		return nil, err
	}
	surf, err := a.sess.Compositor().CreateSurface()
	if err != nil {
		return nil, fmt.Errorf("app: create surface: %w", err)
	}
	w.trackOutputs(surf, cfg.OnOutputs)
	width, height := defaultSize(cfg.Root, cfg.Width, cfg.Height, a.sess.Outputs())
	win, err := window.New(a.sess.WmBase(), surf, window.Config{
		Title: cfg.Title, AppID: cfg.AppID, Width: width, Height: height,
		MinWidth: cfg.MinWidth, MinHeight: cfg.MinHeight,
		MaxWidth: cfg.MaxWidth, MaxHeight: cfg.MaxHeight,
		Margin: cfg.margin,
	})
	if err != nil {
		return nil, err
	}
	if err := win.Export(a.sess.Exporter()); err != nil {
		return nil, fmt.Errorf("app: %w", err)
	}
	w.win = win
	hw, err := a.newWindow(win, max(cfg.Scale, 1), cfg.Root, windowHooks{
		background:  cfg.Background,
		opaque:      opaqueFor(cfg.Background, cfg.Opaque),
		onPress:     cfg.OnPress,
		onMove:      cfg.OnPointerMove,
		onResize:    cfg.OnResize,
		onKey:       cfg.OnKey,
		keyCapture:  cfg.KeyCapture,
		blur:        cfg.BackgroundBlur,
		onPresented: cfg.OnPresented,
		onClosed:    cfg.OnClosed,
	}, w.kind)
	if err != nil {
		return nil, err
	}
	hw.win = w
	if cfg.Parent != nil {
		w.SetTransientFor(cfg.Parent)
	}
	if err := win.SetForeignParent(a.sess.Importer(), cfg.ForeignParent, w.parentLost); err != nil {
		return nil, fmt.Errorf("app: %w", err)
	}
	if w.kind == surfx.KindDialog {
		if err := win.MarkDialog(a.sess.DialogManager()); err != nil {
			return nil, fmt.Errorf("app: %w", err)
		}
	}
	if cfg.Modal {
		if err := win.MarkModal(a.sess.DialogManager()); err != nil {
			return nil, fmt.Errorf("app: %w", err)
		}
	}
	a.initialHints(surf, cfg.ContentType)
	if err := surf.Commit(); err != nil {
		return nil, fmt.Errorf("app: initial commit: %w", err)
	}
	return hw, nil
}

// ErrForeignParentUnsupported reports a window given a foreign parent
// on a compositor that cannot import an xdg-foreign handle: the caller
// shows its surface some other way.
var ErrForeignParentUnsupported = errors.New("app: the compositor cannot import a foreign parent (no zxdg_importer_v2)")

// parentErr is why cfg's parents cannot be set up, nil when they can;
// canImport says whether the compositor imports xdg-foreign handles.
func (cfg WindowConfig) parentErr(canImport bool) error {
	switch {
	case cfg.Parent != nil && cfg.ForeignParent != "":
		return errors.New("app: a window takes Parent or ForeignParent, not both")
	case cfg.ForeignParent != "" && !canImport:
		return ErrForeignParentUnsupported
	}
	return nil
}

// ErrLayerShellUnavailable reports a compositor without
// zwlr_layer_shell_v1, such as a kiosk: NewLayer and NewBar fail with it,
// and toplevels keep working.
var ErrLayerShellUnavailable = layersurface.ErrUnavailable

// NewLayer creates a layer surface from a declarative config — the
// bar/panel/launcher shape: anchors, margins, exclusive zone, and
// keyboard interactivity declared up front. It fails with
// ErrLayerShellUnavailable on a compositor without layer shell.
func (a *Application) NewLayer(cfg LayerConfig) (*LayerWindow, error) {
	l := &LayerWindow{app: a, cfg: cfg}
	if _, err := a.openLayer(l, cfg); err != nil {
		return nil, err
	}
	return l, nil
}

// openLayer gives handle l a layer surface on the current session,
// built from cfg - the first open and the rebuild, like openWindow.
func (a *Application) openLayer(l *LayerWindow, cfg LayerConfig) (*hostWindow, error) {
	if a.sess.LayerShell() == nil {
		return nil, ErrLayerShellUnavailable
	}
	surf, err := a.sess.Compositor().CreateSurface()
	if err != nil {
		return nil, fmt.Errorf("app: create surface: %w", err)
	}
	scale := cfg.Scale
	if scale == 0 && cfg.Output != nil {
		scale = cfg.Output.Scale
	}
	l.req = [2]uint32{cfg.Width, cfg.Height}
	l.fit = contentAxes(cfg.Width, cfg.Height, cfg.Anchor)
	l.gutter = 0
	width, height := cfg.Width, cfg.Height
	if l.fit.any() {
		widget.SetStyleRoot(cfg.Root)
		w, h, gutter := fitLayer(cfg.Root, fitRequest{
			axes:    l.fit,
			size:    l.req,
			bounds:  fitBounds(cfg.Output, a.sess.Outputs()),
			measure: naturalSize,
			motion:  &a.surfaces,
		}, 0, cfg)
		width, height, l.gutter = w, h, gutter
	}
	ls, err := layersurface.New(a.sess, surf, outputWire(cfg.Output), layersurface.Config{
		Layer:         cfg.Layer,
		Anchor:        cfg.Anchor,
		Width:         width,
		Height:        height,
		Margin:        l.shiftedMargin(),
		ExclusiveZone: cfg.ExclusiveZone,
		Keyboard:      cfg.Keyboard,
		Namespace:     cfg.Namespace,
	})
	if err != nil {
		return nil, err
	}
	l.ls = ls
	hw, err := a.newWindow(&layerHost{ls: ls, out: cfg.Output}, max(scale, 1), cfg.Root, windowHooks{
		background:  cfg.Background,
		opaque:      opaqueFor(cfg.Background, cfg.Opaque),
		onPress:     cfg.OnPress,
		onMove:      cfg.OnPointerMove,
		onResize:    cfg.OnResize,
		onKey:       cfg.OnKey,
		keyCapture:  cfg.KeyCapture,
		blur:        cfg.BackgroundBlur,
		prepare:     cfg.Prepare,
		onPresented: cfg.OnPresented,
		onClosed:    cfg.OnClosed,
	}, layerMotion(cfg))
	if err != nil {
		return nil, err
	}
	hw.layer = l
	setGutter(hw.morph, l.gutter)
	// A rotated output's transform must be published before the first
	// commit so the compositor maps the buffers correctly.
	if cfg.Output != nil && cfg.Output.Transform != 0 && hw.sc != nil {
		_ = hw.sc.SetTransform(cfg.Output.Transform)
	}
	a.initialHints(surf, cfg.ContentType)
	if err := surf.Commit(); err != nil {
		return nil, fmt.Errorf("app: initial commit: %w", err)
	}
	return hw, nil
}

// layerHost adapts a layer surface to Host: for automatic (zero) axes
// it falls back to the output mode, which is what anchoring both edges
// of an axis means on the wire.
type layerHost struct {
	ls  *layersurface.Surface
	out *wlsession.Output
}

func (h *layerHost) EnsureUsable() error      { return h.ls.EnsureUsable() }
func (h *layerHost) Closed() bool             { return h.ls.Closed() }
func (h *layerHost) HostSurface() *wl.Surface { return h.ls.HostSurface() }
func (h *layerHost) Close()                   { h.ls.Close() }
func (h *layerHost) DestroySurface()          { h.ls.DestroySurface() }

// LayerPopupSurface implements LayerSurfacer: the window's popups and
// tooltips hang from its layer surface.
func (h *layerHost) LayerPopupSurface() *wlr.ZwlrLayerSurfaceV1 { return h.ls.LayerPopupSurface() }

// Size returns the configured size, substituting the output mode for
// automatic axes so the buffer is never zero-sized.
func (h *layerHost) Size() (int, int) {
	w, ht := h.ls.Size()
	if w == 0 && h.out != nil {
		w = h.out.ModeW
	}
	if ht == 0 && h.out != nil {
		ht = h.out.ModeH
	}
	return w, ht
}

// newWindow builds the loop state for one created host and joins it to
// the application. animKind picks the surface-animation profile:
// surfx.KindStill means no window-level animation — plain
// toplevels open and close instantly — while KindOverlay (layer
// surfaces) and KindDialog get enter/exit tweens whose exit keeps the
// loop alive until it lands.
func (a *Application) newWindow(host surfaceOwner, scale int, root widget.Widget, hooks windowHooks, animKind surfx.Kind) (*hostWindow, error) {
	ov := windowRoot(root)
	ov.SetOn(a.inspectOn)
	w, err := a.newHostWindow(host, scale, ov, hooks, animKind)
	if err != nil {
		return nil, err
	}
	w.styleRoot = root
	// A renderer that failed draws nothing: Run reports the failure
	// before the loop's first draw.
	if r, err := a.renderer(); err == nil {
		w.renderer = r
	}
	w.keyChain = a.combineOnKey(hooks.onKey)
	if w.input != nil {
		w.input.transferError = a.reportTransfer
		w.input.dismissPopover = func() bool { return a.dismissAutohide(host) }
	}
	ov.SetRouter(w.router)
	widget.SetSurfaceHost(ov, surfaceHost{a: a, host: host, router: w.router})
	w.inspector = ov
	a.windows = append(a.windows, w)
	widget.MarkA11yChanged()
	// Wake the parked loop so a new window paints promptly.
	a.sess.WakeAfter(0)
	return w, nil
}

// WindowRoot is root as every window hosts it, for a harness that draws
// a tree headless the way a window draws it.
func WindowRoot(root widget.Widget) widget.Widget { return windowRoot(root) }

// windowRoot puts root behind the inspector overlay, which is pure
// passthrough while off (measure, arrange, hit test, damage and scroll
// moves), so toggling it on never changes layout or which widget input
// lands on. The tree styles as its own root: the overlay and the morph
// above it are layout plumbing, never a style ancestor.
func windowRoot(root widget.Widget) *inspect.Overlay {
	widget.SetStyleRoot(root)
	return inspect.NewOverlay(root)
}

// outputWire maps an application-level output to its wl_output; nil
// lets the compositor choose.
func outputWire(o *wlsession.Output) *wl.Output {
	if o == nil {
		return nil
	}
	return o.WL
}

// Close stops everything the application started: the queued invokes
// and timers, the animations, the watchers and OnStop hooks, the font
// warm-up, the AT-SPI bridge, the desktop settings monitor with its
// session bus connection, the notifier, the portal sessions and the GPU
// renderer.
// The hooks NewApplication installed for the widgets go too, those
// another application has replaced since left alone.
// Run closes the application when it returns, whatever ended the loop,
// a dead connection included; a program that builds an application and
// never runs it closes it itself. Closing again does nothing.
func (a *Application) Close() { a.closeOnce.Do(a.teardown) }

func (a *Application) teardown() {
	a.queues.shutdown()
	a.watchers.shutdown()
	a.endLoop()
	a.stopAccessibility()
	if a.stopMotionFollow != nil {
		a.stopMotionFollow()
	}
	if a.stopIconFollow != nil {
		a.stopIconFollow()
	}
	if a.stopWeightFollow != nil {
		a.stopWeightFollow()
	}
	if a.stopIconReset != nil {
		a.stopIconReset()
	}
	if a.portal != nil {
		a.portal.Close()
	}
	a.closeNotifier()
	a.shortcuts.shutdown()
	if a.portals != nil {
		a.portals.close()
	}
	a.closeRenderer()
}

// Run drives every window until the application quits (Quit) or every
// window has closed with no session lock held (a lock keeps the loop
// alive with nothing mapped). It returns ErrClosed in both cases. Run's
// goroutine is the event-loop goroutine of the threading contract
// (docs/threading.md): widget and callback work happens here, and
// other goroutines reach it only through Invoke and Every. Run marks
// the goroutine for the off-loop debug hook, binds the application's
// widget hooks to it (bindLoopHooks), pumps the queued work at
// the top of every pass, and folds the periodic-timer deadlines into
// the wake computation, so a pending poller wakes the park exactly
// once per tick. Run closes the application (Close) when it returns.
// Run pins its goroutine to one thread at nice -10 for as long as it
// runs, a raise its children do not inherit, and gives the thread back
// its scheduling when it returns.
func (a *Application) Run() error {
	defer raiseLoopThread()()
	unmark := widget.MarkLoop()
	unbind := a.bindLoopHooks()
	defer func() {
		for _, remove := range unbind {
			remove()
		}
		unmark()
		a.Close()
	}()
	if _, err := a.renderer(); err != nil {
		return err
	}
	a.startAccessibility()
	a.wireSession()
	err := a.loop()
	// Every return but a dead connection settles the wire: requests the
	// loop's last pass made (an unlock, a destroy) must reach the
	// compositor before the process can exit. A panic skips it, since
	// the wire may be what panicked, holding its send lock.
	if !a.disconnectOnce.Load() {
		a.settleWire()
	}
	return err
}

// loop is Run's event loop proper: it returns ErrClosed when the
// application is done, or the error that ended the session.
func (a *Application) loop() error {
	for {
		if a.done() {
			return ErrClosed
		}
		if err := a.tick(a.stepFn(), a.anim.Now()); err != nil {
			// A planned reconnect (SetReconnect) rebuilds on a new
			// session and the loop goes on.
			if a.reconnectAfter(err) {
				continue
			}
			return err
		}
	}
}

// settleWire round-trips the display once as Run ends, so the
// compositor has processed every request the application made before
// the process can exit: libwayland-server destroys a client that hangs
// up without reading what is still in its socket, and an unlock that
// ended the loop (the last lock, no window left) would otherwise be
// lost - leaving the session locked for good, as the protocol demands
// of a lock client that vanished. A closed session has nothing to
// settle.
func (a *Application) settleWire() {
	if a.sess == nil || a.sess.Display == nil || a.sess.Closed() {
		return
	}
	if err := a.sess.Roundtrip(); err != nil {
		debug.Log("wire", "app: final roundtrip: %v", err)
		return
	}
	debug.Log("wire", "app: final roundtrip done")
}

// wireSession installs the application's hooks on its session - at
// Run, and again on each session a reconnect adopts.
func (a *Application) wireSession() {
	a.sess.OnKey = a.routeKey
	a.sess.OnKeyUp = func(keycode uint32) { a.keyUp(a.sess, keycode) }
	a.sess.OnKeyboardFocus = a.keyboardFocusMoved
	a.sess.OnIME = a.imeEvent
	a.sess.OnIMEFocus = a.ime.reset
	a.sess.OnLocks = a.locksChanged
	a.sess.OnKeyboardLayout = a.layoutChanged
	a.sess.OnToplevelAdded = a.toplevelsChanged
	a.sess.OnToplevelRemoved = a.toplevelsChanged
	a.sess.OnToplevelUpdated = a.toplevelsChanged
}

// stepFn is the dispatch step: the test seam when set, else the
// current session's.
func (a *Application) stepFn() func() error {
	if a.step != nil {
		return a.step
	}
	return a.sess.Step
}

// markDirtyIfDamaged owes every window a draw when a widget was
// invalidated since the damage generation gen: work that changed no
// widget leaves windows parked, without a layout pass.
func (a *Application) markDirtyIfDamaged(gen uint64) {
	if widget.DamageGeneration() == gen {
		return
	}
	for _, w := range a.windows {
		w.dirty = true
	}
}

// tick runs one loop pass: queued work, repeats, IME sync, animation
// ticks, tooltip state, window draws (paced), wake computation, and
// one dispatch. A non-nil error ends the loop; ErrClosed comes back
// when the application quit or its last window closed mid-pass.
func (a *Application) tick(step func() error, now time.Time) error {
	// Off-loop work queued since the last pass: Invoke fns first,
	// then the periodic timers (pollers) that came due. Everything
	// here runs on this goroutine, the loop goroutine. Work that
	// changed a widget owes every surface a damage check; work that
	// touched none (a poll that found nothing) wakes no window.
	gen := widget.DamageGeneration()
	if a.pump(now) {
		a.markDirtyIfDamaged(gen)
	}

	code, mods, repeat, err := a.rep.tick()
	if err != nil {
		return a.loopError(err)
	}
	if repeat && !a.sess.KeymapPending() {
		a.deliverKey(a.sess, code, mods)
	}
	// Push the focused widget's text-input state; this is what
	// enables the input method on an editable focus, updates the
	// surrounding text and caret as it types, and disables on
	// focus moving elsewhere. The previous dispatch's changes are
	// picked up here, one event later.
	if r := a.keyboardRouter(); r != nil {
		a.ime.sync(r, true)
	}
	stalled, err := a.sess.Stalled()
	if err != nil {
		return a.loopError(err)
	}
	a.stalled = stalled
	a.tickAnimations(now)
	a.updateTips(now)

	var closed []*hostWindow
	a.windows = slices.DeleteFunc(a.windows, func(w *hostWindow) bool {
		// A tween frame's kick marks the window for repaint.
		if w.kick.Swap(false) {
			w.dirty = true
		}
		if !w.host.Closed() {
			return false
		}
		closed = append(closed, w)
		return true
	})
	var moved []movedToasts
	if len(closed) > 0 {
		widget.MarkA11yChanged()
	}
	for _, w := range closed {
		// Its live toasts move to the next toast window once the list
		// is settled; the surface they painted on goes.
		if m, ok := a.toasts.takeHost(w.host); ok {
			moved = append(moved, m)
		}
		w.release(a.purgeArenas)
		if w.cfg.onClosed != nil {
			w.cfg.onClosed()
		}
	}
	a.rehostToasts(moved)
	a.reapWindowIcons()
	if a.done() {
		return ErrClosed
	}
	a.syncShortcutsInhibit()

	for _, w := range a.windows {
		w.takeFrame()
		offerGPUFrames(w, now)
		if a.stalled {
			continue
		}
		// Pick up a configure-driven size change even when nothing
		// else is dirty: syncSize resizes the pool and schedules the
		// repaint, so the frame below already runs at the new size.
		w.syncSize()
		if w.host.EnsureUsable() != nil {
			// Not configured yet; the configure event wakes the park.
			continue
		}
		if w.holdsFirstFrame(now) {
			continue
		}
		// Start the enter tween on the first usable pass, before the
		// first draw, so the window's first frame sits at reveal 0.
		w.enterIfDue()
		// Draw when something changed: a configure-driven resize
		// repaint always goes out (a pacing-gated one deadlocks,
		// see shouldDraw), otherwise the previous frame's callback
		// must have returned and the pacer's start come.
		if shouldDraw(w, now) {
			w.dirty = false
			if !w.draw() {
				// A wire failure mid-frame (attach/commit on a dead
				// socket) classifies exactly like a dispatch one.
				return a.loopError(w.drawErr)
			}
			w.shown = true
		}
		if err := w.readySpare(); err != nil {
			return a.loopError(err)
		}
	}
	a.armTrim()
	if err := a.drivePopovers(now); err != nil {
		return a.loopError(err)
	}
	widget.AttachAnimations(a.anim)
	if a.quit {
		return ErrClosed
	}

	var windowNext, repNext, animFrame time.Time
	consider := func(t time.Time, ok bool) {
		if ok && (windowNext.IsZero() || t.Before(windowNext)) {
			windowNext = t
		}
	}
	for _, w := range a.windows {
		consider(w.tip.next())
		consider(w.firstFrameDeadline())
		consider(paceDeadline(w))
		if w.tip.painter != nil {
			consider(w.tip.painter.Deadline())
		}
	}
	for _, op := range a.openPopovers {
		consider(op.tip.next())
		consider(op.firstFrameDeadline())
		consider(op.painter.Deadline())
		if op.tip.painter != nil {
			consider(op.tip.painter.Deadline())
		}
	}
	if t, ok := a.rep.nextDeadline(); ok {
		repNext = t
	}
	pace, _, _ := a.framePacing()
	if t, ok := a.anim.Next(pace); ok {
		animFrame = t
	}
	wakeAt, _ := nextWake(repNext, animFrame, windowNext, a.queues.nextDeadline(), now)
	a.arm(wakeAt)
	if err := step(); err != nil {
		// A dead connection (compositor restart, protocol verdict)
		// runs the disconnect policy here; other dispatch failures
		// come back as they are.
		return a.loopError(fmt.Errorf("app: dispatch: %w", err))
	}
	return nil
}

// ScheduleAnimation starts l on the application's clock, unless the
// application has closed: anim.Owner, for an animation that belongs to
// the application rather than to one of its widgets.
func (a *Application) ScheduleAnimation(l *anim.Launch) { a.anim.ScheduleAnimation(l) }

// AnimationClock is the application's clock: anim.Owner.
func (a *Application) AnimationClock() *anim.Clock { return a.anim }

// Animating reports whether any animation on the application's clock is
// still running or scheduled: a tween, a timeline holding in a delay, a
// spring or a spinner of a widget its windows show, a surface fade, or
// one the application owns itself. A test waits for it to turn false,
// polling on the loop, before it reads a settled frame, as
// widget.WaitAssetLoads lets it wait for assets. It is safe from any
// goroutine, and false once the application has closed.
func (a *Application) Animating() bool { return a.anim.Active() }

func (a *Application) tickAnimations(now time.Time) {
	if !a.anim.Active() {
		return
	}
	pace, arrived, ms := a.framePacing()
	switch {
	case arrived && !a.stalled:
		now = a.frameClock.Instant(ms, now)
	case !a.anim.Due(now, pace):
		return
	}
	gen := widget.DamageGeneration()
	if a.anim.Tick(now) {
		a.markDirtyIfDamaged(gen)
	}
}

func (a *Application) framePacing() (pace anim.Pace, arrived bool, ms uint32) {
	if a.stalled || len(a.windows) == 0 {
		pace = anim.PaceFallback
	}
	for _, w := range a.windows {
		switch {
		case w.frame.Ready:
			arrived, ms = true, w.frame.MS
		case w.framePending:
			pace = anim.PaceFallback
		}
		if w.tip.painter != nil {
			if got, ok, pending := w.tip.painter.TakeFrame(); ok {
				arrived, ms = true, got
			} else if pending {
				pace = anim.PaceFallback
			}
		}
	}
	for _, op := range a.openPopovers {
		if got, ok, pending := op.painter.TakeFrame(); ok {
			arrived, ms = true, got
		} else if pending {
			pace = anim.PaceFallback
		}
		if op.tip.painter == nil {
			continue
		}
		if got, ok, pending := op.tip.painter.TakeFrame(); ok {
			arrived, ms = true, got
		} else if pending {
			pace = anim.PaceFallback
		}
	}
	return pace, arrived, ms
}

// bufferTrimInterval is how long a spare buffer may sit unused before
// its window frees it. It is well above the period a slowly updating
// window alternates its buffers at (a 1 Hz clock bar takes each of two
// every 2 s), so a steady frame rate never frees and reallocates.
const bufferTrimInterval = 5 * time.Second

// armTrim starts the buffer trim timer once a window holds a spare or
// the GPU drew.
func (a *Application) armTrim() {
	if a.stopTrim != nil {
		return
	}
	if !slices.ContainsFunc(a.windows, func(w *hostWindow) bool { return w.pool.Spares(w.reserve()) }) && (a.gpu == nil || !a.gpu.drawn && a.gpu.dmabufs.Kept() == 0) && !a.sess.Arena().Reclaimable() {
		return
	}
	a.stopTrim = a.Every(bufferTrimInterval, a.trimBuffers)
}

// trimBuffers frees the spare buffers no frame took since the last
// trim (buffer.Pool.Trim): a wallpaper drawn once keeps one 4K buffer
// instead of three. A GPU device that drew nothing for a whole interval
// gives back its scratch canvases and staging too (trimIdle). The timer
// stops once no window holds a spare and the device is trimmed, freeing
// the pooled CPU layers as it does, so an idle application parks
// without waking for it.
func (a *Application) trimBuffers() {
	spares := false
	for _, w := range a.windows {
		w.trimPool()
		w.noteFootprint()
		spares = spares || w.pool.Spares(w.reserve())
	}
	if !a.anyActive() {
		a.sess.Arena().Trim()
	}
	spares = spares || a.sess.Arena().Reclaimable()
	if a.gpu != nil {
		a.gpu.dmabufs.Expire(a.anim.Now())
		spares = spares || a.gpu.dmabufs.Kept() > 0
		if a.gpu.trimIdle() {
			spares = true
		}
	}
	if !spares {
		// Idle: the pooled CPU layers, a whole canvas each, go too.
		if err := render.TrimLayers(); err != nil {
			logutil.L().Error("app: trim the CPU layers", "err", err)
		}
		a.stopTrim()
		a.stopTrim = nil
	}
}

// purgeArenas gives the session arena's free pages back at once after
// a window closed, unless another window resized or animated within
// spareKeep and a drag may take them back.
func (a *Application) purgeArenas() {
	if a.anyActive() {
		return
	}
	a.sess.Arena().Purge()
}

func (a *Application) anyActive() bool {
	return slices.ContainsFunc(a.windows, (*hostWindow).active)
}

// updateTips advances the tooltip state machine of every window and
// of every popover still taking input. A window a modal dialog blocks
// takes no pointer input, so it shows no tooltip either: its hover is
// stale, and the dialog opening must not reopen the tooltip of the
// button that opened it.
func (a *Application) updateTips(now time.Time) {
	for _, w := range a.windows {
		if w.blocked {
			w.tip.close()
			continue
		}
		a.updateTip(w.tip, w.router, now, func() (tooltipParent, bool) { return hostTooltipParent(w.host) }, w.frac120, func() widget.Point {
			return widget.Point{X: int(w.input.x), Y: int(w.input.y)}
		})
	}
	for _, op := range a.openPopovers {
		if op.pop.Dismissed() {
			op.tip.close()
			continue
		}
		a.updateTip(&op.tip, op.router, now, op.tooltipParent, op.frac, op.pointer)
	}
}

func (a *Application) updateTip(tip *tooltipCtl, router *widget.Router, now time.Time, parent func() (tooltipParent, bool), frac120 uint32, pointer func() widget.Point) {
	tip.delay = a.tooltipOpts.Delay
	tip.stalled = a.stalled
	tip.update(router, now, func(h widget.Widget, text string) (tooltipWindow, tooltipPainter) {
		p, ok := parent()
		if !ok {
			return nil, nil
		}
		// A nil *popup.Popup must not be wrapped: the interface
		// would carry a typed nil that the nil checks below let
		// through to a dereference.
		tp, pc := a.openTooltip(p, frac120, pointer(), h, text)
		if tp == nil {
			return nil, nil
		}
		return tp, pc
	})
}

// routeKey dispatches one key press to the window holding keyboard
// focus, falling back to the first window.
func (a *Application) routeKey(keycode uint32, mods wlsession.Mods) {
	a.rep.press(keycode, mods)
	a.deliverKey(a.sess, keycode, mods)
	for _, w := range a.windows {
		w.dirty = true
	}
}

// deliverKey routes one key press through the focused window's
// router, then its bindings: the window's own OnKey hook (per-window
// bindings such as Escape closes this window) runs before the
// application-wide one. The hook chain must hang off the FOCUSED
// window - consulting only the app-level hook silently dropped every
// Config.OnKey a client passed to Run, so Escape-to-close never fired.
// A press that moved the focus on its own - an activation handing the
// keyboard to the field it opened - ends the held key's repeat
// (settlePress).
func (a *Application) deliverKey(tr keyTranslator, keycode uint32, mods wlsession.Mods) {
	for _, w := range a.windows {
		w.input.flushMotion()
	}
	sym := tr.KeySym(keycode)
	if a.cancelDragKey(sym) {
		return
	}
	if recordKey(a.keyboardRouter(), sym, mods) {
		return
	}
	if op := a.keyPopover(); op != nil {
		settle := a.settlePress(op.router)
		defer settle()
		a.deliverPopoverKey(tr, op, keycode, mods)
		return
	}
	target := a.focused()
	if target == nil {
		return
	}
	extra := target.keyChain
	if extra == nil {
		extra = a.combineOnKey(target.cfg.onKey)
	}
	// The inspector's chords run before everything else - widget
	// routing, accelerators, and text - but only while it is armed,
	// so unarmed apps never lose their ctrl+shift bindings.
	if a.inspectArmed {
		if act, ok := inspectKey(sym, mods); ok {
			switch act {
			case inspectToggle:
				a.ToggleInspect()
			case inspectDump:
				a.dumpTree(target)
			}
			return
		}
	}
	if captureKey(tr, target.cfg.keyCapture, keycode, mods) {
		return
	}
	settle := a.settlePress(target.router)
	defer settle()
	routeKey(tr, target.router, keyPress{code: keycode, mods: mods}, keyBindings{clip: a.editClip, accels: a.accels, extra: extra})
}

// settlePress reports the check to run after a press is routed through
// router: a press that moved the focus without traversal moved it into
// a widget of its own doing - a field whose activation handed it the
// keyboard - and its repeat does not carry in there. The key must come
// up and be pressed again, so a held Enter activates a login form's
// username once instead of submitting the password its activation
// focused (#830). Tab moves the focus by the app's own binding and
// keeps repeating, so a held Tab still walks the fields.
func (a *Application) settlePress(router *widget.Router) func() {
	moves, steps := router.FocusMark()
	return func() {
		if m, s := router.FocusMark(); m != moves && s == steps {
			a.rep.stop()
		}
	}
}

// recordKey hands a press to the focused widget of router while it
// records a shortcut (a widget.KeyRecorder), normalized as captureKey
// normalizes, and reports whether it took the press.
func recordKey(router *widget.Router, sym xkb.Keysym, mods wlsession.Mods) bool {
	rec, ok := focusedRecorder(router)
	if !ok {
		return false
	}
	rec.RecordPress(widget.AccelKeysym(sym), widget.Mods(mods&^wlsession.ModCapsLock))
	return true
}

// focusedRecorder is router's focused widget while it records a
// shortcut.
func focusedRecorder(router *widget.Router) (widget.KeyRecorder, bool) {
	if router == nil {
		return nil, false
	}
	rec, ok := router.Focused().(widget.KeyRecorder)
	return rec, ok && rec.Recording()
}

// keyUp ends a key's repeat and hands the release to a recording
// widget, so a released modifier leaves its live preview.
func (a *Application) keyUp(tr keyTranslator, keycode uint32) {
	a.rep.release(keycode)
	rec, ok := focusedRecorder(a.keyboardRouter())
	if !ok {
		return
	}
	rec.RecordRelease(widget.AccelKeysym(tr.KeySym(keycode)))
	if op := a.keyPopover(); op != nil {
		op.pop.MarkFrame()
	}
	for _, w := range a.windows {
		w.dirty = true
	}
}

// captureKey offers one press to a window's KeyCapture hook and
// reports whether the hook consumed it. The hook sees the keysym
// normalized the way accelerators are (letters folded to lowercase)
// and the modifiers without caps lock, which is a latched state rather
// than part of a chord.
func captureKey(sess keyTranslator, capture func(Accel) bool, keycode uint32, mods wlsession.Mods) bool {
	if capture == nil {
		return false
	}
	return capture(newAccel(sess.KeySym(keycode), mods&^wlsession.ModCapsLock))
}

// imeEvent applies one input-method batch into the focused widget of
// whatever holds the keyboard and repaints it; the controller re-pushes
// state when the batch was current.
func (a *Application) imeEvent(ev wlsession.IMEEvent) {
	r := a.keyboardRouter()
	if r == nil {
		return
	}
	a.ime.deliver(r, ev)
	if op := a.keyPopover(); op != nil {
		op.pop.MarkFrame()
		return
	}
	for _, w := range a.windows {
		w.dirty = true
	}
}

// keyboardRouter is the router keyboard input lands in: the topmost open popover's while one holds the seat
// keyboard (its xdg_popup grab, the same rule deliverKey follows),
// else the focused window's. The input method follows it, so a
// popover Entry (a menu search, a dropdown entry) gets preedit and
// commit like a window's.
func (a *Application) keyboardRouter() *widget.Router {
	if op := a.keyPopover(); op != nil {
		return op.router
	}
	if w := a.focused(); w != nil {
		return w.router
	}
	return nil
}

// focused picks the window that should receive keyboard input: the one
// under the compositor's keyboard focus, else the first window.
func (a *Application) focused() *hostWindow {
	focus := a.sess.KeyboardFocus()
	if focus != nil {
		for _, w := range a.windows {
			if w.host.HostSurface() == focus {
				return w
			}
		}
	}
	if len(a.windows) > 0 {
		return a.windows[0]
	}
	return nil
}

func (a *Application) keyboardFocusMoved() {
	a.rep.stop()
	widget.MarkA11yChanged()
	focus := a.sess.KeyboardFocus()
	if focus == nil {
		return
	}
	for _, w := range a.windows {
		if w.host.HostSurface() == focus {
			w.oweSpare()
		}
	}
}

// windowOf returns the window whose tree holds w, nil when none does
// (a popover's content, a detached widget).
func (a *Application) windowOf(w widget.Widget) *hostWindow {
	root := widget.RootOf(w)
	for _, hw := range a.windows {
		if hw.router != nil && hw.router.Root == root {
			return hw
		}
	}
	return nil
}

func (a *Application) hostWindowOf(h Host) *hostWindow {
	for _, w := range a.windows {
		if w.hosts(h) {
			return w
		}
	}
	return nil
}

func (w *hostWindow) hosts(h Host) bool {
	switch {
	case h == nil:
		return false
	case w.host == h:
		return true
	case w.win != nil && Host(w.win) == h:
		return true
	}
	return w.layer != nil && Host(w.layer) == h
}

// Window is the application's handle on one toplevel window.
type Window struct {
	app    *Application
	win    *window.Window
	closed bool
	// cfg and kind are what the window was opened from, the base a
	// rebuild on a new connection starts from (reconnect.go); opacity is
	// the compositor opacity in effect.
	cfg     WindowConfig
	kind    surfx.Kind
	opacity surfaceOpacity
	outputs *surfaceOutputs
}

// Close closes the window from the client side; the close-request veto
// does not apply to explicit closes. Animated kinds (dialogs) run the
// exit tween first: Closed flips immediately, input seals, and the
// real destroy waits for the tween to land. Plain toplevels close on
// the spot as before.
func (w *Window) Close() {
	if w.closed {
		return
	}
	if hw := w.app.hostWindowOf(w); hw != nil && hw.beginExit() {
		w.closed = true
		return
	}
	if w.win != nil {
		w.win.Close()
	}
	w.closed = true
}

// Closed reports whether the window closed.
func (w *Window) Closed() bool {
	return w.closed || (w.win != nil && w.win.Closed())
}

// SetCloseRequest installs a veto: return false to keep the window
// open when the compositor asks it to close.
func (w *Window) SetCloseRequest(veto func() bool) {
	if w.win != nil {
		w.win.SetCloseRequest(veto)
	}
}

// SetMinSize constrains how far the compositor may resize the window
// down; zero axes are unconstrained. The limits also clamp layout
// client-side. What goes out as set_min_size is never below the root's
// least size, as WindowConfig.MinWidth says.
func (w *Window) SetMinSize(width, height uint32) {
	if w.win == nil {
		return
	}
	// A failed request means the connection is dying; the next
	// frame fails with the same cause.
	_ = w.win.SetMinSize(width, height)
	if hw := w.app.hostWindowOf(w); hw != nil {
		hw.minSent = widget.Size{W: intconv.Clamp[int](width), H: intconv.Clamp[int](height)}
		hw.dirty = true
	}
}

// SetMaxSize constrains how far the compositor may resize the window
// up (set_max_size), the root's least size included; zero axes are
// unconstrained.
func (w *Window) SetMaxSize(width, height uint32) {
	if w.win == nil {
		return
	}
	_ = w.win.SetMaxSize(width, height)
	if hw := w.app.hostWindowOf(w); hw != nil {
		hw.dirty = true
	}
}

// SetSize makes the window width by height logical pixels, the size
// the client picks for itself rather than one a configure gave it: the
// next frame lays out and commits at that size, and a compositor that
// leaves a floating window its own size (lys-wm) follows it, keeping
// the window's centre where it is. A compositor that sizes windows
// itself configures the window back to its own size.
func (w *Window) SetSize(width, height int) {
	if w.win == nil || w.closed || width <= 0 || height <= 0 {
		return
	}
	w.win.SetContentSize(width, height)
	// A rebuild on a new connection starts from cfg: it opens at the
	// size the window last took.
	w.cfg.Width, w.cfg.Height = intconv.Clamp[uint32](width), intconv.Clamp[uint32](height)
	if hw := w.app.hostWindowOf(w); hw != nil {
		hw.dirty = true
	}
}

// Maximize asks the compositor to maximize the window. Like every
// state request it is a hint: the compositor may refuse it, and the
// visible truth is whatever a later configure confirms - read that
// through State, never assume the request landed. The confirmed
// maximize usually arrives as an output-sized configure, which rides
// the same relayout path as any other resize.
func (w *Window) Maximize() {
	if w.win != nil {
		// A failed request means the connection is dying; the next
		// frame fails with the same cause.
		_ = w.win.Maximize()
	}
}

// Unmaximize asks the compositor to restore the window. See Maximize.
func (w *Window) Unmaximize() {
	if w.win != nil {
		_ = w.win.Unmaximize()
	}
}

// Fullscreen asks the compositor to show the window fullscreen; the
// compositor picks the output (FullscreenOn names one). See Maximize.
func (w *Window) Fullscreen() { w.FullscreenOn(nil) }

// Unfullscreen asks the compositor to leave fullscreen. See Maximize.
func (w *Window) Unfullscreen() {
	if w.win != nil {
		_ = w.win.Unfullscreen()
	}
}

// SetMinimized asks the compositor to minimize the window. The
// protocol reports no state for a minimized window, so State keeps
// what was confirmed before; treat the window as invisible from here
// on.
func (w *Window) SetMinimized() {
	if w.win != nil {
		_ = w.win.SetMinimized()
	}
}

// State returns the compositor-confirmed window state: the state array
// of the last configure, not the set of requests the client sent. A
// refused request never shows up here.
func (w *Window) State() WindowState {
	if w.win == nil {
		return window.State{}
	}
	return w.win.State()
}

// SetFocus moves the window's keyboard focus to target, a widget of its
// tree; it fails as widget.Router.SetFocus does, and with ErrClosed
// once the window is gone.
func (w *Window) SetFocus(target widget.Widget) error {
	return w.app.focusIn(w, target)
}

// LayerWindow is the application's handle on one layer surface.
type LayerWindow struct {
	app *Application
	ls  *layersurface.Surface
	// cfg is what the surface was opened from (reconnect.go); opacity is
	// the compositor opacity in effect.
	cfg     LayerConfig
	opacity surfaceOpacity
	// req is the size the app asked for (zero axes automatic); fit is
	// which of its axes follow the content.
	req [2]uint32
	fit fitAxes
	// gutter is the room around the content for what it paints outside
	// itself (paintGutter): the surface is that much larger on every
	// side and its margins that much smaller.
	gutter int
	// gutterHeld is a gutter larger than the content needs, kept while
	// an animation ran so its refits do not move the content inside the
	// surface; the first refit once the animations settle shrinks it.
	gutterHeld bool
	// fitted is the surface size the content wants, gutter included,
	// along its content-sized axes: the size asked for, unless a size
	// transition in the content holds the surface larger (refit).
	fitted [2]int
}

// Close closes the layer surface from the client side: the exit tween
// runs first — the launcher/panel-reveal fade-out — with the loop kept
// alive and event-driven until it lands, then the real destroy.
func (l *LayerWindow) Close() {
	if hw := l.app.hostWindowOf(l); hw != nil && hw.beginExit() {
		return
	}
	l.ls.Close()
}

// SetFocus moves the surface's keyboard focus to w, a widget of its
// tree; it fails as widget.Router.SetFocus does, and with ErrClosed
// once the surface is gone. The compositor still decides whether the
// surface itself holds the keyboard.
func (l *LayerWindow) SetFocus(w widget.Widget) error {
	return l.app.focusIn(l, w)
}

// focusIn moves the focus of h's surface to w and repaints it.
func (a *Application) focusIn(h Host, w widget.Widget) error {
	hw := a.hostWindowOf(h)
	if hw == nil {
		return fmt.Errorf("app: focus %T: %w", w, ErrClosed)
	}
	if err := hw.router.SetFocus(w); err != nil {
		return err
	}
	hw.dirty = true
	return nil
}

// SetSize requests a new surface size in logical pixels. A zero axis
// is automatic, as at creation (LayerConfig.Width): stretched when
// anchored on both edges, the content's natural size otherwise. The
// size applies with the next commit, and the compositor's configure
// answer resizes the buffers.
func (l *LayerWindow) SetSize(width, height uint32) error {
	return l.reshape(l.ls.Config().Anchor, [2]uint32{width, height})
}

// SetAnchor re-anchors the surface (a bar moving edges); an automatic
// axis re-resolves against the new anchors. Lands with the next commit.
func (l *LayerWindow) SetAnchor(a layersurface.Anchor) error { return l.reshape(a, l.req) }

// reshape applies an anchor and a requested size, resolving the
// automatic axes the pair leaves to the content.
func (l *LayerWindow) reshape(a layersurface.Anchor, req [2]uint32) error {
	fit := contentAxes(req[0], req[1], a)
	width, height := req[0], req[1]
	gutter := 0
	if fit.any() {
		root := l.cfg.Root
		if hw := l.app.hostWindowOf(l); hw != nil && hw.styleRoot != nil {
			root = hw.styleRoot
		}
		width, height, gutter = l.contentFit(root, fit, req, measureOnly)
	}
	reshaped, err := l.ls.Reshape(a, width, height)
	if err != nil {
		return err
	}
	l.req, l.fit = req, fit
	if gutter == l.gutter {
		return l.commit(reshaped, nil)
	}
	l.gutter = gutter
	if hw := l.app.hostWindowOf(l); hw != nil {
		setGutter(hw.morph, gutter)
	}
	moved, err := l.ls.SetMargin(l.shiftedMargin())
	return l.commit(reshaped || moved, err)
}

// SetMargin changes the distances from the anchored edges.
func (l *LayerWindow) SetMargin(m layersurface.Margins) error {
	l.cfg.Margin = m
	return l.commit(l.ls.SetMargin(l.shiftedMargin()))
}

// SetExclusiveZone changes the reserved space along the anchored edge
// - an auto-hiding bar handing its zone back.
func (l *LayerWindow) SetExclusiveZone(zone int32) error {
	return l.commit(l.ls.SetExclusiveZone(zone))
}

// SetLayer moves the surface to another stack layer (a panel rising to
// overlay while shown); needs layer shell v2.
func (l *LayerWindow) SetLayer(layer layersurface.Layer) error { return l.commit(l.ls.SetLayer(layer)) }

// commit marks the surface for the commit that applies a change sent
// to the compositor; one that sent nothing needs no frame, and a
// refused one returns its error untouched.
func (l *LayerWindow) commit(sent layersurface.Sent, err error) error {
	if err != nil {
		return err
	}
	if sent {
		l.requestFrame()
	}
	return nil
}

// KeyboardMode is the surface's keyboard interactivity.
func (l *LayerWindow) KeyboardMode() KeyboardMode { return l.ls.KeyboardMode() }

// SetKeyboardMode changes the keyboard interactivity: None, Exclusive,
// or OnDemand. Popovers opened on a None surface switch it to OnDemand
// while they are open, so their grab can take the keyboard.
func (l *LayerWindow) SetKeyboardMode(mode KeyboardMode) error {
	if err := l.ls.SetKeyboardMode(mode); err != nil {
		return err
	}
	l.cfg.Keyboard = mode
	return nil
}

// holdKeyboard implements keyboardModer: a popover's temporary mode.
func (l *LayerWindow) holdKeyboard(mode KeyboardMode) error { return l.ls.SetKeyboardMode(mode) }

// Closed reports whether the compositor or client closed the surface.
// A surface running its exit tween reads closed here (the logical
// state flipped at Close) while its last frames still paint.
func (l *LayerWindow) Closed() bool {
	if hw := l.app.hostWindowOf(l); hw != nil && hw.exiting {
		return true
	}
	return l.ls.Closed()
}

// Locks returns which lock keys are on.
func (a *Application) Locks() Locks { return a.sess.Locks() }

// OnLocks calls fn with the lock keys' state now and on the loop at each
// change, so a Caps Lock warning needs no timer and shows for a Caps Lock
// already on at startup, which arrives with the first keyboard focus. The
// returned stop ends the calls.
func (a *Application) OnLocks(fn func(Locks)) (stop func()) {
	return a.lockWatchers.add(fn, a.Locks())
}

func (a *Application) locksChanged(l Locks) { notifyWatchers(a, &a.lockWatchers, l) }

// KeyboardLayout returns the keymap's layouts and the one keys type in.
func (a *Application) KeyboardLayout() KeyboardLayout { return a.sess.KeyboardLayout() }

// OnKeyboardLayout calls fn with the keyboard layouts now and on the loop
// whenever a keymap brings others or keys move to another layout. The
// returned stop ends the calls.
func (a *Application) OnKeyboardLayout(fn func(KeyboardLayout)) (stop func()) {
	return a.layoutWatchers.add(fn, a.KeyboardLayout())
}

func (a *Application) layoutChanged(l KeyboardLayout) { notifyWatchers(a, &a.layoutWatchers, l) }

type watchers[T any] struct {
	fns []*func(T)
}

func (w *watchers[T]) add(fn func(T), now T) (stop func()) {
	p := &fn
	w.fns = append(w.fns, p)
	fn(now)
	return func() {
		w.fns = slices.DeleteFunc(w.fns, func(o *func(T)) bool { return o == p })
	}
}

func notifyWatchers[T any](a *Application, w *watchers[T], v T) {
	gen := widget.DamageGeneration()
	for _, fn := range slices.Clone(w.fns) {
		(*fn)(v)
	}
	a.markDirtyIfDamaged(gen)
}

// HeldMods is the modifiers held right now (shift, ctrl, alt): what a
// pointer binding reads, since pointer events carry no modifier state
// of their own (a launcher's Ctrl+double-click).
func (a *Application) HeldMods() Mods { return a.sess.Mods() }

// repaintOnIconReset bridges every reset of c into the loop as a
// repaint of every window, so live themed icons re-resolve, until the
// application closes. A reset already running then may still call the
// bridge once: its Invoke is dropped like any after Close.
func (a *Application) repaintOnIconReset(c *icons.Cache) {
	a.stopIconReset = c.OnReset(func() {
		a.Invoke(func() {
			for _, w := range a.windows {
				w.dirty = true
			}
		})
	})
}

// SetSurfaceMotion turns lys-ui's own surface tweens on or off app-wide:
// the fade and slide every layer surface, dialog, popover and tooltip
// plays as it maps and closes. An application that animates its
// surfaces' content itself (through a widget.Revealer) turns them off
// so the two do not stack; surfaces then map and close at once, with
// the same callbacks in the same order.
func (a *Application) SetSurfaceMotion(on bool) { a.surfaces.SetEnabled(on) }

// PopoverMotion is how every popover - menus, dropdown lists, context
// menus - enters and exits. A zero duration opens or closes it in the
// frame it is asked to; a longer one starts already showing, faded in
// part, so its first frame is readable and takes input. Each
// direction has its visual: a fade, a growth out of the anchor (back
// into it on the way out), or a lift.
type PopoverMotion struct {
	Enter, Exit             time.Duration
	EnterVisual, ExitVisual anim.Visual
}

// popoverMotionFrom is the reveal a timed popover enter starts at.
const popoverMotionFrom = 0.4

// SetPopoverMotion sets how popovers enter and exit from now on, in
// place of lys-ui's default spring: the app's own choice, which holds
// with SetSurfaceMotion off. Reduced motion keeps the durations and
// fades; LYS_UI_NO_ANIM makes popovers instant. A popover
// with OwnMotion is never affected.
func (a *Application) SetPopoverMotion(m PopoverMotion) {
	a.surfaces.SetStyle(surfx.KindMenu, surfx.Style{
		Enter: surfx.Spec{Duration: max(m.Enter, 0), Easing: anim.EmphasizedDecelerate, Visual: m.EnterVisual},
		Exit:  surfx.Spec{Duration: max(m.Exit, 0), Easing: anim.EmphasizedAccelerate, Visual: m.ExitVisual},
		From:  popoverMotionFrom,
	})
}

// IdleNotifyAvailable reports whether the compositor can tell the
// application when the user goes idle (ext-idle-notify-v1).
func (a *Application) IdleNotifyAvailable() bool { return a.sess.IdleNotifyAvailable() }

// OnIdle watches for timeout of user inactivity: idle runs once the
// user has been idle that long, resume when they are active again,
// both on the loop goroutine, until the returned stop. Idle inhibitors
// (a video playing) hold the timer like they hold the compositor's
// own. Fails when the protocol is unavailable - an absent protocol
// leaves the application with no idle signal rather than a guess.
func (a *Application) OnIdle(timeout time.Duration, idle, resume func()) (stop func(), err error) {
	n, err := a.sess.IdleNotify(timeout)
	if err != nil {
		return nil, err
	}
	n.OnIdle, n.OnResume = idle, resume
	return n.Destroy, nil
}
