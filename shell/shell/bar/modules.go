package bar

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/region"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/desktop/service/hyprland"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/powersupply"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/agents"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/focus"
	"github.com/stubbedev/lys/shell/service/idle"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	"github.com/stubbedev/lys/shell/service/kbdlight"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/lyrics"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/sleepreport"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/shell/service/treeman"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/undoing"
	"github.com/stubbedev/lys/shell/service/userunits"
	"github.com/stubbedev/lys/shell/service/wallnote"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/shell/shell/powermenu"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// ModuleContext carries what a module needs at construction time: the
// resolved bar style, the config, and the loop it schedules timers on.
// App is nil only in headless construction (tests): the module then
// builds its tree without scheduling updates. Hyprland is nil when the
// compositor is not Hyprland; Hyprland-only modules error in that case.
type ModuleContext struct {
	Config   *config.Config
	App      *app.Application
	Font     render.Font
	Style    *barStyle
	Hyprland *hyprland.Connection
	// Compositor is the session's compositor as its environment
	// advertises it.
	Compositor compositor.Kind
	// WM asks the session's lys-wm.
	WM         *wmclient.Client
	Battery    powersupply.Source
	Brightness brightness.Source
	// OutputBrightness is the brightness of each output, which `lys-shell
	// brightness` sets too; nil in headless construction.
	OutputBrightness *brightness.Outputs
	// KeyboardLight owns the keyboard backlights; nil without the idle
	// policy or logind.
	KeyboardLight *kbdlight.Light
	Pulse         pulse.Source
	Media         mpris.Source
	Clock         timeclock.Changing
	// Kernel is where the cpu, ram, storage and netstat modules and the
	// dashboard read the kernel's counters.
	Kernel sysinfo.Kernel
	// Account reads the user the dashboard's session row shows.
	Account func() (useraccount.Account, error)
	// distro reads the os-release the dashboard's icon follows.
	distro func() (distroInfo, bool)
	// CameraChoices lists the cameras the recorder dropdown offers.
	CameraChoices func() ([]devicechoice.DeviceChoice, error)
	// DesktopIcons looks up the desktop entries' icons the media module
	// shows, once a session per entry.
	DesktopIcons *desktopIconMemo
	// FileIcons decodes the shell's icon files; a module shows them
	// through fileIcons.
	FileIcons *widgets.FileIcons
	// Spawner starts the apps, commands and processes the shell runs.
	Spawner *spawn.Spawner
	// Apps is the shell's index of installed apps, which every lookup of
	// a default or installed app reads.
	Apps *opener.Index
	// MIME is the mimetype database the shell types files by.
	MIME *mime.Database
	// Getenv reads the session's environment (os.Getenv): where the
	// terminal is looked for.
	Getenv func(string) string
	// RunShell runs a user's shell command line, detached and quiet
	// (Spawner.Quiet; a test records it instead).
	RunShell func(line string)
	// OpenTarget hands a path or a URI to its default app, raised with
	// token; a test records it instead.
	OpenTarget func(target, token string) error
	// CopyText copies text on the loop, through the clipboard history
	// when the shell keeps one; a test records it instead.
	CopyText func(text string) error
	// Region is the session locale's units and clock, which settings
	// left to follow the region take.
	Region region.Prefs
	// Calendar is the events the calendar dropdown and the clock show; nil
	// without a session bus.
	Calendar *agenda.Agenda
	// CalendarWindow shows what is in the calendars; nil without a session
	// bus.
	CalendarWindow calendarWindow
	// CalendarTodos adds todos and checks them off; nil without a session bus.
	CalendarTodos calendarTodos
	// Agents are the sessions of the agents; nil without a session bus.
	Agents *agents.Agents
	// AgentsWindow is the window of Agents; nil without a session bus.
	AgentsWindow agentsWindow
	// AgentsService begins and stops sessions of the agents; nil without a
	// session bus.
	AgentsService search.AgentService
	// UserUnits is the session's systemd user manager, nil without a
	// session bus.
	UserUnits *userunits.Client
	// Lyrics looks up the media dropdown's lyrics; nil when the cache
	// directory is unknown.
	Lyrics    *lyrics.Service
	Bluetooth bluetooth.Source
	// Drives is UDisks2 on the system bus, which the launcher's drives
	// source mounts and ejects through; nil without a system bus.
	Drives *udisks.Client
	MTP    *mtp.Client
	// btShown counts the open bluetooth dropdowns, which the pairing
	// notifier stays quiet for.
	btShown       *btShown
	Network       network.Source
	Networking    *network.Service // secret agent, VPNs, wifi; nil without NM
	PowerProfiles powerprofiles.Source
	IdleInhibit   *idleinhibit.State
	// ScreenShares follows the portal's screen shares on the shell's
	// session bus; nil without one.
	ScreenShares shareSource
	// Cameras follows the processes holding a camera open; nil when the
	// video devices cannot be watched.
	Cameras cameraSource
	// Idle is the built-in idle policy, nil when it does not run.
	Idle          *idle.Service
	Treeman       treeman.Source
	Notifications *notifications.Service
	// Focus runs the Focus sessions; nil without a notification service.
	Focus    *focus.Service
	Recorder *recorder.State
	Mail     *mail.Service
	// Contacts is lys-contacts, which the launcher searches and new-mail
	// notifications name senders from; nil without a session bus.
	Contacts *contactsapi.Client
	// Mailbox is lys-mail and lys-mail-client for the launcher and Quick
	// Look, nil without a session bus or a runtime directory.
	Mailbox *mailbox
	// BackgroundApps is the portal's background apps, nil without a
	// session bus.
	BackgroundApps backgroundAppSource
	// AutoBrightness is lys-power's automatic brightness, nil without
	// a session bus.
	AutoBrightness autoBrightnessSource
	AppEnergy      appEnergySource
	// PausedUnits is what lys-power pauses on battery, nil without a
	// system bus.
	PausedUnits pausedUnitsSource
	// Charge is lys-power's charge policy, nil without a system bus.
	Charge chargeSource
	// SleepReports are lys-power's reports on each sleep, nil without a
	// system and a session bus.
	SleepReports *sleepreport.Monitor
	Nightlight   *nightlightService
	// NightlightBus announces the night light on the session bus, nil
	// without one.
	NightlightBus *nightlightipc.Daemon
	Bitwarden     *bitwardenHost
	SNI           *sni.Store
	Weather       *weather.Service
	// Forecasts is where the weather service fetches, which the
	// launcher's Weather answer asks too.
	Forecasts *weather.Providers
	// Tasks is the window list the minimized-windows modules and the docks
	// share; nil when the compositor offers no foreign-toplevel list.
	Tasks *taskHub
	// WallNote is the note on the wallpaper, nil without the session bus, and
	// NoteWindow opens it.
	WallNote   *wallnote.Board
	NoteWindow smallWindows
	// RunRow runs a row of the launcher, on the loop.
	RunRow func(rowid.ID)
	// WriteConfig changes runtime overrides; nil without a config service.
	// Modules write through changeConfig, which brings done back onto the
	// loop.
	WriteConfig configWrite
	// Themes are the theme presets to choose from, the built-ins and the
	// config directory's; nil without a config service.
	Themes func() []config.ThemeEntry
	// Toast shows an OSD toast; nil without an OSD.
	Toast func(label, icon string)
	// Undo says what was done, and offers to undo it.
	Undo undoing.Offer
	// NotificationLook previews a notification's attachment in Quick
	// Look, the popups' and the dropdown's one; nil in headless
	// construction.
	NotificationLook func(path string, closed func()) error
	// MailLook shows messages in Quick Look at the one at, the arrows
	// stepping through them; nil in headless construction.
	MailLook func(messages []quicklook.Message, at int)
	// Clipboard is the session clipboard history, nil when the
	// compositor has no data-control protocol (the launcher's
	// clipboard mode reads it).
	Clipboard *clipboard.Clipboard
	// Tray drives the tray items and their menus; nil without a host.
	Tray          TrayService
	CustomUpdates *customUpdates
	// PowerMenu is the native power menu the power module's :menu
	// opens and the dashboard's session buttons request; nil without
	// one, and then the dashboard has no session card.
	PowerMenu *powermenu.Menu
	// RunPower runs a built-in session action, as the power menu's
	// buttons do; nil in headless construction.
	RunPower func(context.Context, config.PowerBuiltin) error
	// Dropdowns opens the dropdown:<name> popovers; RunWith owns one
	// registry across outputs.
	Dropdowns *dropdownRegistry
	// Attachers collects modules that need the live layer surface
	// (idle-inhibit binds its inhibitor to it); RunWith calls Attach
	// on each once the layer exists.
	Attachers *[]interface{ Attach(app.Host) }
	// Late keeps the places of the bar's modules whose service can
	// start after the shell; nil outside a bar.
	Late *lateModules
	// gen is the mount generation the module belongs to; a config
	// reload retires it, so the old modules' scheduled work stops.
	gen *mountGen
	// loop runs the modules' work: the application, or a headlessLoop
	// in headless construction.
	loop eventLoop
	// factories builds the modules a layout names
	// (builtinFactories).
	factories map[config.BarModule]Factory
	// Connector is the output this bar instance sits on; per-output
	// modules (workspaces) key their state on it.
	Connector string
	// Polls shares each config key's sampling across the bars and holds it
	// back while the session is idle or locked; nil samples alone, unpaused.
	Polls *pollHub
	// Screenshot starts a capture on the in-process screenshot host
	// (the `lysctl capture ...` builtin); nil before the host is up.
	Screenshot func(mode config.ScreenshotMode, target string)
	// ReadScreen reads a dragged region's text or QR code (the `lys-shell
	// screenshot text|qr` builtin); nil before the host is up.
	ReadScreen func(kind config.ScreenReading)
	// PickColor picks a pixel of the screen and copies its color; nil
	// before the host is up.
	PickColor func()
	// Theme is the bar stylesheet every bar root attaches; nil in
	// headless construction, where the tree builds unstyled.
	Theme *apptheme.Theme
	// Alert replaces showAlert's modal dialog (tests answer it); nil
	// asks through the application.
	Alert func(spec alertSpec, answer func(accepted bool))
}

// eventLoop runs work on the goroutine that owns the widget trees: the
// application, or a headlessLoop.
type eventLoop interface{ Invoke(fn func()) }

// headlessLoop stands in for the loop goroutine of a headless context
// (tests): work runs inline under its lock, so widget state is touched
// by one goroutine at a time either way.
type headlessLoop struct{ sync.Mutex }

func newHeadlessLoop() *headlessLoop { return &headlessLoop{} }

// Invoke runs fn inline under the loop's lock.
func (l *headlessLoop) Invoke(fn func()) {
	l.Lock()
	defer l.Unlock()
	fn()
}

// sliderLoop is the loop a slider's work runs on: Invoke, and the
// context's clock.
func (c ModuleContext) sliderLoop() widgets.Loop {
	return widgets.Loop{Invoke: c.Invoke, Clock: c.Clock}
}

// Invoke marshals fn onto the context's loop. A retired generation's
// work is dropped.
func (c ModuleContext) Invoke(fn func()) {
	c.onLoop(func() {
		if !c.gen.retiredNow() {
			fn()
		}
	})
}

// fileIcons shows icon files through Invoke, so a retired generation's
// land nowhere.
func (c ModuleContext) fileIcons() *widgets.FileIcons { return c.FileIcons.Through(c.Invoke) }

// onLoop marshals fn onto the context's loop, whether or not the
// context's generation has retired since.
func (c ModuleContext) onLoop(fn func()) { c.loop.Invoke(fn) }

// configKey names what a snapshot's module samples: bars of one snapshot share
// it, and a reload starts afresh.
func configKey(module config.BarModule, cfg *config.Config) string {
	return fmt.Sprintf("%s/%p", module, cfg)
}

// mountGen is one generation of mounted bars. A config reload retires
// it before mounting the next: the old modules' Invoke work
// stops touching their (closed) trees, and their followed
// subscriptions end.
type mountGen struct {
	retired atomic.Bool
	once    sync.Once
	done    chan struct{}
	life    context.Context
	cancel  context.CancelFunc
	// releases run when the generation retires, before retire returns.
	releases []func()
	work     *sync.WaitGroup
}

func newMountGen() *mountGen { return newMountGenIn(&sync.WaitGroup{}) }

func newMountGenIn(work *sync.WaitGroup) *mountGen {
	life, cancel := context.WithCancel(context.Background())
	return &mountGen{done: make(chan struct{}), life: life, cancel: cancel, work: work}
}

func (g *mountGen) next() *mountGen { return newMountGenIn(g.work) }

// Life is the module's lifetime: canceled when its generation
// retires (a config reload), never for a context outside one. Module
// loops and subscriptions run under it.
func (c ModuleContext) Life() context.Context {
	if c.gen == nil {
		return context.Background()
	}
	return c.gen.life
}

// Go runs fn on a goroutine of the module's generation, which must end
// once the generation retires. The generations a runtime mounts share
// what they run, which waitWork waits for.
func (c ModuleContext) Go(fn func()) { c.gen.work.Go(fn) }

func (g *mountGen) waitWork() { g.work.Wait() }

func (g *mountGen) retiredNow() bool { return g != nil && g.retired.Load() }

// retire ends the generation.
func (g *mountGen) retire() {
	g.once.Do(func() {
		g.retired.Store(true)
		close(g.done)
		g.cancel()
		for _, release := range g.releases {
			release()
		}
	})
}

// OnRetire runs release as the module's generation retires, before retire
// returns and so before the next generation mounts: for what only one
// holder can have, which the next generation's module would be refused.
// Call it on the loop, as mounting does. Outside a generation nothing retires.
func (c ModuleContext) OnRetire(release func()) {
	if c.gen != nil {
		c.gen.releases = append(c.gen.releases, release)
	}
}

// ended is closed once the generation retires; nil (never) for a
// context outside any generation.
func (g *mountGen) ended() <-chan struct{} {
	if g == nil {
		return nil
	}
	return g.done
}

func drain[T any](ctx ModuleContext, ch <-chan T, stop func(), fn func(T)) {
	ctx.Go(func() {
		if stop != nil {
			defer stop()
		}
		for {
			select {
			case <-ctx.gen.ended():
				return
			case v, ok := <-ch:
				if !ok {
					return
				}
				fn(v)
			}
		}
	})
}

// follow runs fn through Invoke with the values from ch until the module's
// generation retires or ch closes, then stops the subscription. One call waits
// on the loop at a time, with the latest value: values a stalled loop did not
// get to coalesce, so no feed follows it may need every value.
func follow[T any](ctx ModuleContext, ch <-chan T, stop func(), fn func(T)) {
	drain(ctx, ch, stop, feed.NewLatest(ctx.Invoke, fn).Give)
}

// Module is one bar module: a live widget tree plus whatever timers
// keep it current. The interface grows update/message plumbing as
// services land.
type Module interface {
	Root() widget.Widget
}

// Factory builds one module instance.
type Factory func(ctx ModuleContext) (Module, error)

// builtinFactories are the modules the shell ships, by layout name.
func builtinFactories() map[config.BarModule]Factory {
	return map[config.BarModule]Factory{
		config.ModuleAudio:            newAudio,
		config.ModuleBattery:          newBattery,
		config.ModuleBrightness:       newBrightness,
		config.ModuleKeyboardInput:    newKeyboardLayout,
		config.ModuleMedia:            newMedia,
		config.ModuleMicrophone:       newMicrophone,
		config.ModuleMinimizedWindows: newMinimizedWindows,
		config.ModuleBluetooth:        newBluetooth,
		config.ModuleNetwork:          newNetwork,
		config.ModuleWindowTitle:      newWindowTitle,
		config.ModuleCPU:              newCpu,
		config.ModuleRAM:              newRam,
		config.ModuleStorage:          newStorage,
		config.ModuleWeather:          newWeather,
		config.ModuleWorldClock:       newWorldClock,
		config.ModuleNetstat:          newNetstat,
		config.ModuleMail:             newMail,
		config.ModuleBitwarden:        newBitwarden,
		config.ModulePower:            newPower,
		config.ModuleDashboard:        newDashboard,
		config.ModuleKeybindMode:      newKeybindMode,
		config.ModuleFocus:            newFocusModule,
		config.ModulePowerProfiles:    newPowerProfiles,
		config.ModuleNightlight:       newNightlight,
		config.ModuleIdleInhibit:      newIdleInhibit,
		config.ModuleAgents:           newAgents,
		config.ModuleTodos:            newTodos,
		config.ModuleTreeman:          newTreeman,
		config.ModuleNotifications:    newNotification,
		config.ModuleRecorder:         newRecorder,
		config.ModuleSystray:          newSystray,
		config.ModuleClock:            newClock,
		config.ModuleControlCenter:    newControlCenterModule,
		config.ModuleCava:             newCava,
		config.ModuleWorkspaces:       newWorkspaces,
		config.ModuleBackgroundApps:   newBackgroundApps,
		config.ModuleScreenshot:       newScreenshot,
		config.ModuleSeparator:        newSeparator,
	}
}

// create builds the module named by a layout entry. Custom modules
// (custom-*) resolve through the [modules.custom] definitions; a name
// outside both and the context's factories is an error, logged by the
// caller while the rest of the bar builds.
func (c ModuleContext) create(name config.BarModule) (Module, error) {
	if def, ok := barview.CustomDefinition(name, c.Config); ok {
		return newCustomByID(c, def.Id)
	}
	factory, ok := c.factories[name]
	if !ok {
		return nil, fmt.Errorf("bar: unknown module %q", name)
	}
	return factory(c)
}

// appendItems builds every item of one layout section into a bar zone
// (barview.FillZone). A module that cannot be built (its service is
// unavailable on this system, its compositor is not running) is logged
// and left out: one missing daemon never takes the bar down.
func appendItems(zone *widget.Box, items []config.BarItem, ctx ModuleContext) {
	barview.FillZone(zone, ctx.Config, items, moduleAppender(ctx))
}

func moduleAppender(ctx ModuleContext) barview.ModuleAppender {
	return func(row *widget.Box, item config.BarItem) {
		if ctx.Late != nil && servedLate(item.Module) {
			ctx.Late.add(row, item, ctx)
			return
		}
		appendOrLog(row, item, ctx)
	}
}

func appendOrLog(row *widget.Box, item config.BarItem, ctx ModuleContext) {
	if err := appendModule(row, item, ctx); err != nil {
		log.Printf("bar: module %q will not appear: %v", item.Module, err)
	}
}

func appendModule(row *widget.Box, item config.BarItem, ctx ModuleContext) error {
	module, err := ctx.create(item.Module)
	if err != nil {
		return err
	}
	return mountModule(row, item, module, ctx)
}

// mountModule puts module into row: one with chrome of its own as it
// is, any other as the bar button it is.
func mountModule(row *widget.Box, item config.BarItem, module Module, ctx ModuleContext) error {
	root := module.Root()
	_, ownsChrome := module.(interface{ ownsChrome() })
	button, isButton := module.(interface{ button() *barButton })
	if !ownsChrome && !isButton {
		return fmt.Errorf("bar: module %q is neither a bar button nor has chrome of its own", item.Module)
	}
	if a, ok := module.(interface{ Attach(app.Host) }); ok && ctx.Attachers != nil {
		*ctx.Attachers = append(*ctx.Attachers, a)
	}
	// Components that are not bar buttons (the workspace rows) carry
	// their own chrome and input handling.
	if ownsChrome {
		barview.OwnChrome(root, item, ctx.Config)
		row.Append(root, false)
		if c, ok := root.(moduleChrome); ok {
			giveChrome(module, c, row)
		}
		syncItemVisible(row)
		return nil
	}
	btn := button.button()
	var own []string
	if t, ok := module.(interface{ typeClass() string }); ok {
		own = append(own, t.typeClass())
	}
	wrap := barview.ModuleBox(item, own...)
	row.Append(wrap, false)
	chrome := giveChrome(module, wrap, row)
	var handler interface {
		RunAction(config.ClickAction)
	}
	if h, ok := module.(interface {
		RunAction(config.ClickAction)
	}); ok {
		handler = h
	}
	btn.onHold = chrome.heldOpen
	if h, ok := module.(interface{ heldOpen(open bool) }); ok {
		btn.onHold = func(open bool) {
			chrome.heldOpen(open)
			h.heldOpen(open)
		}
	}
	if ctx.Dropdowns != nil {
		ctx.Dropdowns.setAnchor(item.Module, ctx.Connector, btn)
	}
	follower, _ := module.(interface {
		followAction(action config.ClickAction, input bindingInput)
	})
	btn.configure(barview.ModuleTitle(item.Module, ctx.Config), barview.ModuleButton(item.Module, ctx.Config), moduleBinding(item.Module, ctx.Config), func(action config.ClickAction, input bindingInput) {
		switch {
		case action.Kind == config.ClickDropdown && ctx.Dropdowns != nil:
			// Dropdown bindings anchor to this module's own button; the
			// registry toggles the popover on the connector's host.
			if err := ctx.Dropdowns.open(ctx.Connector, action.Dropdown, btn, openedByAnchor); err != nil {
				log.Printf("bar: %s: dropdown %q: %v", item.Module, action.Dropdown, err)
			}
		case handler != nil:
			handler.RunAction(action)
		default:
			runClickAction(ctx, action)
		}
		// A module that reacts after the binding (the custom module's
		// on-action) hears every one.
		if follower != nil {
			follower.followAction(action, input)
		}
	})
	wrap.Append(btn, false)
	if m, ok := module.(interface{ beside() widget.Widget }); ok {
		wrap.Append(m.beside(), false)
	}
	syncItemVisible(row)
	return nil
}

// itemChrome is a module's chrome inside its layout item: hiding the
// module hides the item box too once nothing in it shows, so the zone
// spaces no empty item. A module whose dropdown is open stays until that
// closes: the dropdown stands under it.
type itemChrome struct {
	moduleChrome
	item *widget.Box
	// open is the module's dropdown being open, and leaving the module
	// having hidden itself meanwhile.
	open, leaving bool
}

func (c *itemChrome) SetVisible(on bool) {
	c.leaving = c.open && !on
	if c.leaving {
		return
	}
	c.moduleChrome.SetVisible(on)
	syncItemVisible(c.item)
}

func (c *itemChrome) heldOpen(open bool) {
	c.open = open
	if c.leaving {
		c.SetVisible(false)
	}
}

// giveChrome wraps a module's chrome in item, and hands it to a module that
// hides itself.
func giveChrome(module Module, chrome moduleChrome, item *widget.Box) *itemChrome {
	wrapped := &itemChrome{moduleChrome: chrome, item: item}
	if c, ok := module.(interface{ setChrome(moduleChrome) }); ok {
		c.setChrome(wrapped)
	}
	return wrapped
}

// syncItemVisible shows a layout item box while any of its modules
// shows.
func syncItemVisible(item *widget.Box) {
	item.SetVisible(slices.ContainsFunc(item.Children(), func(w widget.Widget) bool {
		v, ok := w.(interface{ Visible() bool })
		return !ok || v.Visible()
	}))
}

// moduleBinding is the module's click and scroll bindings.
func moduleBinding(module config.BarModule, cfg *config.Config) config.ClickConfig {
	if clicks, ok := cfg.ModuleClicks(module); ok {
		return clicks
	}
	if def, ok := barview.CustomDefinition(module, cfg); ok {
		return def.Clicks()
	}
	return config.ClickConfig{}
}
