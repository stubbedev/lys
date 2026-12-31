package bar

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/colors"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/logging"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/desktop/opener"
	"github.com/stubbedev/lys/desktop/region"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/desktop/service/bluetooth"
	"github.com/stubbedev/lys/desktop/service/clipboard"
	"github.com/stubbedev/lys/desktop/service/hyprland"
	"github.com/stubbedev/lys/desktop/service/lyswm"
	"github.com/stubbedev/lys/desktop/service/mpris"
	"github.com/stubbedev/lys/desktop/service/network"
	"github.com/stubbedev/lys/desktop/service/network/openconnect"
	"github.com/stubbedev/lys/desktop/service/powerprofiles"
	"github.com/stubbedev/lys/desktop/service/pulse"
	"github.com/stubbedev/lys/desktop/service/recorder/devicechoice"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/shell/dockview"
	"github.com/stubbedev/lys/desktop/shell/layers"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/desktop/shell/osdview"
	"github.com/stubbedev/lys/desktop/shell/reveal"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/terminal"
	"github.com/stubbedev/lys/desktop/useraccount"
	"github.com/stubbedev/lys/lib/compositor"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/glibclocale"
	libi18n "github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/networkmanager"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wallclock"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/notes/notesapi"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/baripc"
	"github.com/stubbedev/lys/shell/service/batterysource"
	"github.com/stubbedev/lys/shell/service/brightness"
	"github.com/stubbedev/lys/shell/service/brightnessipc"
	"github.com/stubbedev/lys/shell/service/focusipc"
	"github.com/stubbedev/lys/shell/service/idleinhibit"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/shell/service/lyrics"
	"github.com/stubbedev/lys/shell/service/nightlightipc"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/privacy"
	"github.com/stubbedev/lys/shell/service/recorder"
	"github.com/stubbedev/lys/shell/service/screenshare"
	"github.com/stubbedev/lys/shell/service/sessionctl"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
	"github.com/stubbedev/lys/shell/service/shellipc"
	"github.com/stubbedev/lys/shell/service/sni"
	"github.com/stubbedev/lys/shell/service/sounds"
	"github.com/stubbedev/lys/shell/service/sysinfo"
	"github.com/stubbedev/lys/shell/service/treeman"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/volumename"
	"github.com/stubbedev/lys/shell/service/userunits"
	"github.com/stubbedev/lys/shell/service/vpnipc"
	"github.com/stubbedev/lys/shell/service/weather"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/shell/shell/launcher"
	"github.com/stubbedev/lys/shell/shell/layering"
	"github.com/stubbedev/lys/shell/shell/osd"
	"github.com/stubbedev/lys/shell/shell/popups"
	"github.com/stubbedev/lys/shell/shell/powermenu"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/shell/shell/screenshot"
	wallpapershell "github.com/stubbedev/lys/shell/shell/wallpaper"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// Run hands the session's cursor to lys-login's display manager in
// the background, loads the user config and shows the bar. A config
// failure logs and falls back to defaults — the Rust shell's behavior —
// rather than refusing to start; a failed cursor record only logs, as
// the greeter then keeps its own cursor.
func Run(session *dbus.Conn) error {
	go func() {
		if err := recordCursor(context.Background()); err != nil {
			log.Printf("lys-shell: %v", err)
		}
	}()
	svc, err := config.Open(os.Getenv)
	if err != nil {
		log.Printf("lys-shell: config: %v", err)
	}
	if svc == nil {
		return RunWith(config.Defaults(), session)
	}
	defer svc.Close()
	return run(svc.Config(), svc, session)
}

// followMotion sets the application's motion up and keeps it following
// the config. Surfaces animate their content through [animations]
// (shell/reveal), as the Rust shell's revealers do, so lys-ui's own
// surface motion, which would stack on top of them, stays off;
// popovers move as animations.menu says. The application's motion is
// reduced while the desktop or the shell's config asks for it: the
// application follows the desktop itself, and the config's key is its
// own request (SetReducedMotion). Under lys-wm the compositor's setting
// replaces the key's here. Stopping withdraws the request.
func followMotion(application *app.Application, cfg *config.Config, svc *config.Service, wm *wmclient.Client) (stop func()) {
	restore := func() { application.SetReducedMotion(false) }
	application.SetSurfaceMotion(false)
	apply := func(c *config.Config) {
		application.SetReducedMotion(c.Animations.Reduced())
		application.SetPopoverMotion(reveal.PopoverMotion(c.Animations))
	}
	apply(cfg)
	if svc == nil {
		return restore
	}
	offConfig := svc.Subscribe(cfg, func(next *config.Config) {
		application.Invoke(func() { apply(next) })
	})
	stopFollow, err := lyswm.FollowReducedMotion(context.Background(), wm, svc.SetSessionReducedMotion, svc.ClearSessionReducedMotion)
	if err != nil {
		log.Printf("lys-shell: lys-wm reduced motion: %v", err)
		stopFollow = func() {}
	}
	return func() {
		stopFollow()
		offConfig()
		restore()
	}
}

// RunWith shows the bar from a prepared config: one layer surface per
// output the layout gives a visible bar, then the lys-ui loop.
func RunWith(cfg *config.Config, session *dbus.Conn) error { return run(cfg, nil, session) }

// run shows the bar; with a service it follows config reloads.
func run(cfg *config.Config, svc *config.Service, session *dbus.Conn) error {
	app.SetLogger(logging.Library())
	sess, err := app.Connect()
	if err != nil {
		return fmt.Errorf("bar: connect: %w", err)
	}
	defer sess.Close()

	term := func() (string, error) {
		if svc != nil {
			return terminal.Detect(svc.Config().Launcher.Terminal, os.Getenv)
		}
		return terminal.Detect(cfg.Launcher.Terminal, os.Getenv)
	}
	spawner := spawn.New()
	db := mime.Load(xdg.OS.DataSearchPath())
	apps := opener.NewIndex(xdg.OS, db)
	defer apps.Close()
	opts := []app.Option{app.WithOpener(opener.Opener(apps.Wait, term, spawner))}
	if session != nil {
		opts = append(opts, app.WithSessionBus(session))
		spawner.MoveScopesOn(session)
	}
	application := app.NewApplication(sess, opts...)
	// lys-ui's Run serves the tree on the accessibility bus while the
	// desktop asks for assistive technologies (LYS_UI_A11Y=atspi forces it,
	// as GTK_A11Y does for the Rust shell).
	wm := wmclient.Session(os.Getenv)
	defer followMotion(application, cfg, svc, wm)()
	application.Hold()
	defer application.QuitOnSignal()()
	defer logOutputWait(sess)()
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("bar: %w", err)
	}
	clk, err := timeclock.NewWall(wallclock.LocaltimePath)
	if err != nil {
		return fmt.Errorf("bar: %w", err)
	}
	defer func() {
		if err := clk.Close(); err != nil {
			log.Printf("bar: %v", err)
		}
	}()
	s := newShellStart(application, sess, cfg, svc, session, clk, wm, launches{spawner: spawner, apps: apps, mime: db})
	s.home = home
	defer s.down.run()
	wall, stopWallpaper := wallpapershell.Launch(application, sess.Outputs(), cfg, session, sess)
	defer stopWallpaper()
	s.wall = wall
	servicesUp := make(chan struct{})
	go func() {
		defer close(servicesUp)
		system, err := dbusx.DialSystem(context.Background(), systemDialTimeout)
		if err != nil {
			log.Printf("bar: system bus: %v", err)
		}
		s.startServices(system)
		application.Invoke(s.mount)
	}()
	err = application.Run()
	<-servicesUp
	if s.err != nil {
		return s.err
	}
	return app.Ended(err)
}

const (
	// systemDialTimeout bounds the connect to the system bus, which the
	// bar's first frame waits for.
	systemDialTimeout = 5 * time.Second
	// serviceStartTimeout bounds the calls a client's start makes, off
	// the bars' first frame.
	serviceStartTimeout      = 5 * time.Second
	notificationFlushTimeout = 5 * time.Second
	pollIdleAfter            = 5 * time.Minute
)

type teardown []func()

func (t *teardown) add(fn func()) { *t = append(*t, fn) }

// addAsync runs start off this goroutine; the returned channel closes once
// it has returned.
func (t *teardown) addAsync(start func() (stop func())) (started <-chan struct{}) {
	up := make(chan struct{})
	stop := func() {}
	go func() {
		defer close(up)
		stop = start()
	}()
	t.add(func() {
		<-up
		stop()
	})
	return up
}

// export serves one of the shell's interfaces on conn until the teardown.
// One that cannot be served is logged: its clients are told that the
// running shell does not have it.
func (t *teardown) export(conn *dbus.Conn, what string, export func(*dbus.Conn) (func(), error)) {
	unexport, err := export(conn)
	if err != nil {
		log.Printf("%s: daemon: %v", what, err)
		return
	}
	t.add(unexport)
}

func (t *teardown) run() {
	for _, fn := range slices.Backward(*t) {
		fn()
	}
}

type shellSession interface {
	Outputs() []*app.Output
	GlobalShortcutsManager() *wlr.GlobalShortcutsManagerV1
	wallpapershell.OutputWatcher
}

type shellStart struct {
	application *app.Application
	sess        shellSession
	cfg         *config.Config
	svc         *config.Service
	session     *dbus.Conn
	system      *dbus.Conn
	// systemUp is the system bus once it is up, which the portal hosts
	// reach UDisks2 and Avahi on.
	systemUp atomic.Pointer[dbus.Conn]
	landed   lateLanded
	// current is the live config snapshot the long-lived services read.
	current *atomic.Pointer[config.Config]
	// osdRef is the OSD once it exists; the recorder toasts through it.
	osdRef *atomic.Pointer[osd.Osd]
	// napReloads ticks App Nap when a reload may have changed the nap
	// levels.
	napReloads chan struct{}
	ctx        ModuleContext
	// lateStarts are the clients that could not start without their
	// service; each starts when the service appears.
	lateStarts   map[string]lateStart
	backlights   *brightness.System
	inhibitState *idleinhibit.State
	// configureMeetings takes another configuration for the Focus sessions
	// during meetings.
	configureMeetings func(*config.Config)
	idle              *idlePolicy
	forecasts         *weather.Providers
	pairing           btPairingNotifiers
	weatherSvc        *weather.Service
	notifSvc          *notifications.Service
	media             *mpris.Service
	// home is the user's home directory.
	home      string
	sounds    *sounds.Announcer
	customUpd *customUpdates
	wall      *wallpapershell.Shell
	polls     *pollHub
	// vpnSignIn runs the native VPN sign-ins: the network service's
	// agent signs in through it, and the shell's IPC hands it the browser
	// callbacks.
	vpnSignIn *openconnect.Signer
	starting  startup
	down      teardown
	err       error
}

// shellUI is what the shell's own surfaces are drawn with and from:
// the application and its outputs, the live config, the shell's font
// and stylesheet, the wall clock, and the user's home directory.
type shellUI struct {
	apps    *opener.Index
	mime    *mime.Database
	app     *app.Application
	outputs func() []*app.Output
	config  func() *config.Config
	font    render.Font
	sheet   *widget.Stylesheet
	clock   timeclock.Changing
	home    string
	// fileIcons shows the launcher's and the portal dialogs' icon files.
	fileIcons *widgets.FileIcons
	// mail is what Quick Look shows lys-mail's messages and sends files
	// by mail through; the zero MailDeps offers no mail.
	mail quicklook.MailDeps
	// fonts lay out the message files and messages Quick Look shows.
	fonts *htmlview.Fonts
	// images reads the text in pictures as the user asks: a screen
	// capture's copied text and the pictures Quick Look shows.
	images *dochelper.OCRClient
}

// launches is how the shell starts apps and finds them: its spawner,
// its index of the installed ones, and the mimetype database it types
// files by.
type launches struct {
	spawner *spawn.Spawner
	apps    *opener.Index
	mime    *mime.Database
}

// openTarget opens target in its default app, raised with token.
func (l launches) openTarget(target, token string) error {
	return l.apps.Wait().Open(target, engine.AppContext(l.spawner, engine.FindTerminal("", os.Getenv), token))
}

func newShellStart(application *app.Application, sess shellSession, cfg *config.Config, svc *config.Service, session *dbus.Conn, clk *timeclock.Wall, wm *wmclient.Client, l launches) *shellStart {
	shown := newBtShown()
	s := &shellStart{
		application: application, sess: sess, cfg: cfg, svc: svc, session: session,
		current:    &atomic.Pointer[config.Config]{},
		osdRef:     &atomic.Pointer[osd.Osd]{},
		napReloads: make(chan struct{}, 1),
		ctx: ModuleContext{
			Config: cfg, App: application, loop: application, Clock: clk, Region: sessionRegion(), Compositor: compositor.Detect(os.Getenv), WM: wm, gen: newMountGen(), factories: builtinFactories(), Getenv: os.Getenv,
			Kernel: sysinfo.Linux(), Account: useraccount.Current, distro: detectDistro, CameraChoices: devicechoice.Cameras, DesktopIcons: systemDesktopIcons(libi18n.LocalesOf(libi18n.Languages(os.Getenv))), FileIcons: widgets.NewFileIcons(application.Invoke),
			Spawner: l.spawner, RunShell: l.spawner.Quiet, OpenTarget: l.openTarget, Apps: l.apps, MIME: l.mime, btShown: shown,
		},
		pairing:   btPairingNotifiers{shown: shown},
		forecasts: weather.Public(),
		vpnSignIn: openconnect.New(xdg.OS, l.apps.Wait, l.spawner),
	}
	s.current.Store(cfg)
	s.down.add(s.ctx.gen.retire)
	return s
}

func sessionRegion() region.Prefs {
	p, err := region.Read(glibclocale.System(os.Getenv), os.Getenv)
	if err != nil {
		log.Printf("bar: units and clocks that follow the region follow the C locale: %v", err)
	}
	return p
}

func (s *shellStart) fail(err error) {
	s.err = err
	s.application.Quit()
}

// startServices starts the clients and exports, the system ones over
// system, which it closes with the shell; nil leaves them out.
func (s *shellStart) startServices(system *dbus.Conn) {
	if system != nil {
		s.system = system
		s.down.add(func() { _ = system.Close() })
		s.systemUp.Store(system)
	}
	s.lateStarts = map[string]lateStart{}
	bwLife, stopBitwarden := context.WithCancel(context.Background())
	s.down.add(stopBitwarden)
	s.ctx.Bitwarden = newBitwardenHost(bwLife, s.application, s.current.Load, s.session)
	networkVault := s.ctx.Bitwarden.networkVault()
	var (
		starts   sync.WaitGroup
		hypr     *hyprland.Connection
		audio    *pulse.Service
		media    *mpris.Service
		mediaErr error
		notifs   *notifications.Service
	)
	if s.ctx.Compositor == compositor.Hyprland {
		starts.Go(func() {
			conn, err := hyprland.Connect()
			if err != nil {
				log.Printf("bar: Hyprland modules will not appear: %v", err)
				return
			}
			hypr = conn
		})
	}
	backlights := brightness.NewSystem(backlight.System, s.system, s.cfg.Brightness.EnableExternal)
	starts.Go(func() { audio = pulse.Start("") })
	starts.Go(func() { media, mediaErr = startMedia(s.session, s.cfg.Media) })
	starts.Go(func() { notifs = startNotifications(s.cfg.Notification, s.ctx.Clock) })
	starts.Wait()

	s.ctx.Battery = batterysource.New(s.system)
	var dimWallpaper func(bool)
	if s.wall != nil {
		dimWallpaper = s.wall.SetOnBattery
	}
	s.down.add(followPowerSourceForWallpaper(newOnBattery(s.system), dimWallpaper, s.application.Invoke))
	s.ctx.Hyprland = hypr
	if s.system != nil {
		s.ctx.Network = network.NewOn(s.system)
		s.ctx.Drives = udisks.New(s.system, volumename.Localized)
		s.ctx.PowerProfiles = powerprofiles.NewOn(s.system)
	}
	s.backlights = backlights
	s.down.add(func() { _ = backlights.Close() })
	idlePolicy, stopIdle := startIdlePolicy(s.system, s.session, backlights, s.ctx.Clock, s.cfg)
	s.idle = idlePolicy
	s.down.add(stopIdle)
	if idlePolicy != nil {
		s.ctx.Idle = idlePolicy.svc
	}
	s.ctx.Brightness = backlights
	s.ctx.OutputBrightness = brightness.NewOutputs(backlights, screenshot.CompositorFocus{Hyprland: s.ctx.Hyprland, WM: s.ctx.WM}.FocusedOutput,
		func() float64 { return float64(s.current.Load().Brightness.MinBrightness) })
	s.ctx.KeyboardLight = idlePolicy.keyboardLight()
	s.down.add(func() { _ = audio.Close() })
	s.ctx.Pulse = audio
	s.lateStarts[bluetooth.BusName] = func(ctx context.Context) (func(*ModuleContext), func(), error) {
		bt, err := startBluetooth(ctx, s.system)
		if err != nil {
			return nil, nil, err
		}
		return func(c *ModuleContext) {
			c.Bluetooth = bt
			s.pairing.start(bt, s.session)
		}, func() { _ = bt.Close() }, nil
	}
	s.lateStarts[networkmanager.BusName] = func(ctx context.Context) (func(*ModuleContext), func(), error) {
		svc, stop, err := startNetworkService(ctx, s.system, networkVault, s.vpnSignIn)
		if err != nil {
			return nil, nil, err
		}
		return func(c *ModuleContext) { c.Networking = svc }, stop, nil
	}
	if mediaErr == nil {
		s.down.add(func() { _ = media.Close() })
		s.media = media
		s.ctx.Media = media
	} else {
		log.Printf("media: %v", mediaErr)
	}
	events, stopEvents := startAgenda(s.session, s.ctx.Clock)
	s.ctx.Calendar = events
	if s.session != nil {
		s.ctx.CalendarWindow, s.ctx.CalendarTodos = calendarapi.NewApp(s.session), calendarapi.NewClient(s.session)
	}
	s.down.add(stopEvents)
	s.down.add(startAgents(&s.ctx, s.session))
	if found, err := lyrics.Open(xdg.OS); err == nil {
		s.ctx.Lyrics = found
		s.down.add(found.Close)
	} else {
		log.Print(err)
	}
	// The idle-inhibit service owns its state here and serves it on the
	// session bus for `lysctl idle`.
	s.inhibitState = idleinhibit.NewState(s.ctx.Clock, s.cfg.IdleInhibit.StartupDuration.Duration())
	s.ctx.IdleInhibit = s.inhibitState
	s.ctx.Treeman = treeman.New("treeman", xdg.OS)
	s.weatherSvc = weather.New(weatherSettings(s.cfg.Weather), s.forecasts)
	s.down.add(s.weatherSvc.Close)
	s.ctx.Weather = s.weatherSvc
	s.ctx.Forecasts = s.forecasts
	// The notification service owns the well-known name on the session
	// bus; other senders deliver through it.
	s.notifSvc = notifs
	s.ctx.Notifications = s.notifSvc
	s.ctx.Focus = newFocus(s.application, s.notifSvc, s.ctx.Clock, xdg.OS)
	configureMeetings, stopMeetings := followMeetings(s.ctx.Focus, events, s.cfg)
	s.configureMeetings = configureMeetings
	s.down.add(stopMeetings)
	if svc := s.notifSvc; svc != nil {
		s.down.add(func() {
			if err := svc.Shutdown(notificationFlushTimeout); err != nil {
				log.Print(err)
			}
		})
		announcer, stopSounds := startSounds(xdg.OS, svc, audio, s.cfg.Notification)
		s.sounds = announcer
		s.down.add(stopSounds)
	}
	if cams, err := privacy.WatchCameras(kernfs.Dev, kernfs.Proc, os.Getuid(), opener.Describer(s.ctx.Apps.Wait)); err == nil {
		s.ctx.Cameras = cams
		s.down.add(func() { _ = cams.Close() })
	} else {
		log.Printf("cameras: %v; the audio module shows no camera", err)
	}
	sniStore := sni.NewStore()
	s.ctx.SNI = sniStore
	if conn := s.session; conn != nil {
		if shares, err := screenshare.Follow(conn); err == nil {
			s.ctx.ScreenShares = shares
			s.down.add(shares.Close)
		} else {
			log.Printf("screen shares: %v; the audio module shows no screen share and do-not-disturb while sharing is off", err)
		}
		if s.notifSvc != nil {
			server, err := notifications.Serve(conn, s.notifSvc)
			if err != nil {
				log.Printf("notifications: daemon: %v", err)
			} else {
				s.down.add(server.Release)
			}
		}
		if s.ctx.Battery != nil {
			s.down.add(startBatteryAlerts(s.ctx.Battery, s.ctx.PowerProfiles, conn, s.current.Load))
		}
		if s.system != nil {
			s.down.add(s.startAutomount(s.system, conn))
		}
		// The recorder asks the share picker on this bus for an output or
		// a region, records it on the GPU with audio from the audio service,
		// and reports through the OSD and desktop notifications.
		stateDir, ok := xdg.OS.StateDir(identity.Name)
		if !ok {
			log.Print("recorder: no state directory: neither XDG_STATE_HOME nor HOME is an absolute path; a picked source is not remembered")
		}
		focus := screenshot.CompositorFocus{Hyprland: s.ctx.Hyprland, WM: s.ctx.WM}
		videos, err := recorder.VideosDir(s.ctx.Getenv)
		if err != nil {
			log.Printf("%v; a recording without one fails", err)
		}
		recState := recorder.NewState(recorder.NewGPUEngine(recorder.GPUEngineDeps{
			Picker: sharepickeripc.NewClient(conn), Audio: audio, Logical: logicalOutputSize(s.application, s.sess.Outputs),
			Focused: focus.FocusedOutput, StateDir: stateDir,
		}),
			func() config.RecorderConfig { return recorder.WithVideosDir(s.current.Load().Recorder, videos) },
			recorder.Hooks{Toast: func(label, icon string, ms uint32) {
				if o := s.osdRef.Load(); o != nil {
					o.Show(osdview.Toast(label, icon).WithDuration(ms))
				}
			}, Notify: desktopnotify.Notify, Saved: func(summary, path, icon string) {
				announceRecording(s.openRecording, summary, path, icon)
			}}, s.ctx.Clock.Now)
		s.ctx.Recorder = recState
		recState.ConfigureReplay(s.current.Load().Recorder.Replay.Enable)
		s.down.export(conn, "recorder", recorder.NewDaemon(recState).Export)
		s.down.export(conn, "audio", pulse.NewDaemon(audio).Export)
	}
	if s.session != nil {
		client := contactsapi.NewClient(s.session)
		s.ctx.Contacts = &client
	}
	s.down.add(startMail(&s.ctx, s.session))
	s.down.add(startBackgroundApps(&s.ctx, s.session))
	s.down.add(startAutoBrightness(&s.ctx, s.session, s.idle.keyboardLight()))
	s.down.add(startAppEnergy(&s.ctx, s.system, s.session))
	s.down.add(startPausedUnits(&s.ctx, s.system, s.session))
	if s.session != nil {
		s.ctx.UserUnits = userunits.New(s.session)
	}
	s.down.add(startCharge(&s.ctx, s.system))
	s.down.add(startSleepReports(&s.ctx, s.system, s.session))
	s.down.add(startAppNap(appNapDeps{session: s.session, system: s.system, audio: audio, inhibit: s.inhibitState, config: s.current.Load, reloads: s.napReloads, compositor: s.ctx.Compositor, wm: s.ctx.WM}))
	sniHost, err := startTrayHost(s.session, sniStore)
	if err == nil {
		s.down.add(func() { _ = sniHost.Close() })
		s.ctx.Tray = NewTrayService(sniHost)
		go func() {
			<-sniHost.Synced()
			s.application.Invoke(func() { s.starting.done(startupTray) })
		}()
	} else {
		log.Printf("systray: host: %v", err)
	}
	s.down.add(serveCLIDaemons(s.session, s.ctx, s.media, sniHost))
	stopMTP, mtpClient := startMTP(s.session)
	s.down.add(stopMTP)
	s.ctx.MTP = mtpClient
	s.customUpd = newCustomUpdates()
	s.ctx.CustomUpdates = s.customUpd
	s.ctx.Attachers = &[]interface{ Attach(app.Host) }{}
	if conn := s.session; conn != nil {
		s.down.export(conn, "idle-inhibit", idleinhibit.NewDaemon(s.inhibitState).Export)
	}
	s.watchLateServices()
}

func (s *shellStart) watchLateServices() {
	if s.system == nil {
		log.Print("bar: no system bus; modules of services that start later will not appear")
		return
	}
	late := &lateServices{}
	s.down.add(late.stop)
	lateCtx, stopLate := context.WithCancel(context.Background())
	s.down.add(stopLate)
	if err := late.watch(lateCtx, s.system, s.lateStarts, func(service lateService, apply func(*ModuleContext)) {
		s.application.Invoke(func() { s.lateAppeared(service, apply) })
	}); err != nil {
		log.Printf("bar: %v; modules of services that start later will not appear", err)
	}
}

func (s *shellStart) lateAppeared(service lateService, apply func(*ModuleContext)) {
	if s.landed == nil {
		if apply != nil {
			apply(&s.ctx)
		}
		return
	}
	s.landed(service, apply)
}

func (s *shellStart) mount() {
	application, sess, cfg, svc := s.application, s.sess, s.cfg, s.svc
	current, osdRef := s.current, s.osdRef
	// The bars load the stylesheet bundle; the surfaces it does not
	// reach (OSD, popups, dropdowns) paint from the same resolved
	// palette. The shell gives the user a starter stylesheet to edit.
	styles, err := config.Dir(s.ctx.Getenv)
	if err != nil {
		log.Printf("bar: user styles disabled: %v", err)
	} else {
		styling.EnsureUserStylesScaffold(styles)
	}
	theme := apptheme.NewWithUserStyles(cfg, styles)
	theme.WatchUserStyles(application)
	s.down.add(apptheme.Setup(application))
	apptheme.ReportMissingIcons(cfg, config.StderrDiagnostics)
	// rt is what the bars are built from; a config reload or a new
	// palette re-derives it and rebuilds them.
	rt := &barRuntime{theme: theme, palette: new(colors.Palette)}
	if err := rt.derive(cfg); err != nil {
		s.fail(err)
		return
	}
	font := rt.font
	baseCtx := s.ctx
	baseCtx.Font, baseCtx.Style, baseCtx.Theme, baseCtx.gen = font, &rt.moduleStyle, theme, s.ctx.gen.next()
	polls := newPollHub()
	s.polls = polls
	baseCtx.Polls = polls
	if s.ctx.PowerProfiles != nil {
		s.down.add(followLowPower(s.ctx.PowerProfiles, polls.setLowPower, s.weatherSvc.SetLowPower))
	}
	if application.IdleNotifyAvailable() {
		stopIdle, err := application.OnIdle(pollIdleAfter, func() { polls.setIdle(true) }, func() { polls.setIdle(false) })
		if err != nil {
			log.Printf("bar: polls run through idle: %v", err)
		} else {
			s.down.add(stopIdle)
		}
	}
	if svc != nil {
		writer := config.NewWriter(svc)
		s.down.add(func() { writer.Flush(config.FlushTimeout) })
		baseCtx.WriteConfig = writer.Write
		baseCtx.Themes = func() []config.ThemeEntry {
			themes, skipped := config.LoadThemes(config.ThemesDir(svc.Dir()))
			for _, err := range skipped {
				log.Printf("theme: %v", err)
			}
			return themes
		}
	}
	s.down.add(startWallNote(&baseCtx, s.session))
	chooseWallNote := func(cfg *config.Config) {
		if baseCtx.WallNote != nil {
			baseCtx.WallNote.Choose(notesapi.ID(cfg.Wallpaper.Widgets.NoteShown()))
		}
	}
	chooseWallNote(cfg)
	var launcherHost launcherHost
	baseCtx.RunRow = func(id rowid.ID) { launcherHost.run(id) }
	baseCtx.Toast = func(label, icon string) {
		if o := osdRef.Load(); o != nil {
			o.Show(osdview.Toast(label, icon))
		}
	}
	baseCtx.Undo = undoOffer(baseCtx, func(ev osdview.Event) {
		if o := osdRef.Load(); o != nil {
			o.Show(ev)
		}
	})
	power := powerRunner{session: sessionctl.Session{System: sessionctl.On(s.system), WM: baseCtx.WM}, sleep: func() config.SleepAction { return current.Load().Idle.SuspendAction }, invoke: application.Invoke, toast: baseCtx.Toast, runShell: baseCtx.RunShell}
	baseCtx.RunPower = power.builtin
	baseCtx.PowerMenu = powermenu.New(powermenu.Deps{
		Config: current.Load,
		Open: func(cfg app.LayerConfig) (powermenu.Window, error) {
			w, err := application.NewLayer(cfg)
			if err != nil {
				return nil, err
			}
			return w, nil
		},
		Run:   power.run,
		Font:  font,
		Sheet: theme.Sheet,
	})
	// The clipboard history starts with the shell rather than when the
	// launcher first opens, so it covers the session; a compositor
	// without data-control simply has none (bootstrap/mod.rs).
	history, err := clipboard.DefaultHistory(cfg.Clipboard.HistoryMiB.Budget(), cfg.Clipboard.PinnedMiB.Budget())
	if err != nil {
		s.fail(fmt.Errorf("bar: clipboard history: %w", err))
		return
	}
	if clip, err := clipboard.Start(application, history, clipboardStores(cfg.Clipboard)); err == nil {
		baseCtx.Clipboard = clip
		s.down.add(clip.Close)
	} else {
		history.Close()
		if !errors.Is(err, clipboard.ErrNoDataControl) {
			log.Printf("bar: clipboard history: %v", err)
		}
	}
	clip := baseCtx.Clipboard
	baseCtx.CopyText = func(text string) error {
		_, err := putOnClipboard(application, clip, transfer.Text(text))
		return err
	}
	// One inhibitor, held on a bar surface while the user's toggle or an
	// app's portal hold asks for it.
	var holder *idleHolder
	if application.IdleInhibitAvailable() {
		holder = &idleHolder{state: s.inhibitState, inhibit: application.InhibitIdle}
		changes, stop := s.inhibitState.Changes()
		s.down.add(stop)
		s.ctx.Go(func() {
			for range changes {
				application.Invoke(holder.sync)
			}
		})
	}
	outputs := &wmOutputs{wm: s.ctx.WM}
	if s.ctx.Compositor == compositor.LysWM {
		s.down.addAsync(func() func() { return outputs.follow(s.tellWallpaperOLED) })
	}
	primaryFirst := outputs.first(sess.Outputs)
	osdSrv := osd.New(osd.Deps{
		Open: func(lc app.LayerConfig) (osd.Window, error) {
			w, err := application.NewLayer(lc)
			if err != nil {
				return nil, err
			}
			return w, nil
		},
		Outputs: primaryFirst,
		Invoke:  application.Invoke,
		After:   loopAfter(application),
		Sheet:   theme.Sheet,
		Font:    font,
	}, cfg)
	osdRef.Store(osdSrv)
	saves := newSaveDialog()
	ui := shellUI{
		apps: baseCtx.Apps, mime: baseCtx.MIME, app: application, outputs: sess.Outputs, config: current.Load, font: font, sheet: theme.Sheet, clock: baseCtx.Clock, home: s.home, fileIcons: baseCtx.FileIcons, mail: quickLookMail(application, baseCtx.Mailbox, baseCtx.Mail, current.Load, saves),
		fonts:  htmlview.DesktopFonts(func() config.GeneralConfig { return current.Load().General }, log.Default()),
		images: dochelper.OCROpener(""),
	}
	captureSvc := newCaptureServices(ui, screenshot.CompositorFocus{Hyprland: baseCtx.Hyprland, WM: baseCtx.WM}, baseCtx.Clipboard, baseCtx.Toast)
	s.down.add(captureSvc.close)
	s.down.add(captureSvc.serve(s.session))
	s.down.add(serveClipboard(s.session, copyTextOffLoop(application, baseCtx.Clipboard), baseCtx.Clipboard))
	focused := screenshot.CompositorFocus{Hyprland: baseCtx.Hyprland, WM: baseCtx.WM}.FocusedOutput
	portalHostsUp := s.down.addAsync(func() func() {
		return servePortalHosts(s.session, ui, saves, focused, s.systemUp.Load)
	})
	baseCtx.Screenshot = captureSvc.trigger
	baseCtx.ReadScreen = captureSvc.read
	baseCtx.PickColor = func() {
		captureSvc.pickColor(func(text string) {
			application.Invoke(func() {
				baseCtx.Toast(shelllocale.T("launcher-control-color-copied", i18n.Str("color", text)), symbolic.Palette)
			})
		})
	}
	if application.ToplevelsAvailable() {
		tasks := newTaskHub(appToplevels{application}, application.Invoke, libi18n.LocalesOf(libi18n.Languages(baseCtx.Getenv)))
		s.down.add(tasks.close)
		baseCtx.Tasks = tasks
		if s.ctx.Compositor == compositor.LysWM {
			s.down.addAsync(func() func() {
				geometry, err := lyswm.WatchWindows(context.Background(), s.ctx.WM, geometryChanges...)
				if err != nil {
					log.Printf("dock: lys-wm window geometry: %v; an auto-hiding dock hides whenever the pointer leaves it", err)
					return func() {}
				}
				application.Invoke(func() { tasks.followGeometry(geometry, geometry.Ticks(), application.Invoke) })
				return geometry.Close
			})
		}
	}
	if s.session != nil {
		bus := nightlightipc.NewDaemon(nightlightControl{loop: application, current: func() *nightlightService { return rt.ctx.Nightlight }})
		baseCtx.NightlightBus = bus
		s.down.export(s.session, "nightlight", bus.Export)
	}
	lookDeps := quicklook.Deps{Font: font, MIME: s.ctx.MIME, Fonts: ui.fonts, Scale: func() float64 { return float64(current.Load().Styling.Scale) }, Mail: ui.mail, ReadText: ui.images.Read}
	notifyLook := quicklook.ForApp(application, theme.Sheet, lookDeps)
	baseCtx.NotificationLook = notifyLook.Look
	if ui.mail.Box != nil {
		baseCtx.MailLook = notifyLook.LookMessages
		baseCtx.Mail.LookWith(func(burst []mailapi.Summary, at int) {
			application.Invoke(func() { notifyLook.LookMessages(quicklookMessages(burst), at) })
		})
	}
	rt.ctx = baseCtx
	rt.mount(application, cfg)
	rt.ctx.Dropdowns.whenBuilt(func() { s.starting.done(startupDropdowns) })
	prompts := &netPrompts{
		reg: rt.ctx.Dropdowns, ctx: func() ModuleContext { return rt.ctx },
		locked: polls.sessionLocked, focused: focused,
		fullscreen: func() bool {
			return application.ToplevelsAvailable() && fullscreenFocused(application.Toplevels())
		},
		invoke: application.Invoke, life: s.ctx.Life(),
	}
	if s.session != nil {
		prompts.notifier = desktopnotify.NewSender(s.session)
	}
	prompts.follow(rt.ctx.Networking)
	// Notification popups render on one monitor, bar or not.
	var popupHost *popups.Popups
	if s.notifSvc != nil {
		popupHost = popups.New(popups.Deps{
			App: application, Notifications: s.notifSvc, Config: cfg, Font: font, Sheet: theme.Sheet,
			Outputs: primaryFirst, Look: notifyLook.Look, Open: s.ctx.OpenTarget, Now: s.ctx.Clock.Now, FileIcons: s.ctx.FileIcons,
		})
		s.ctx.Go(func() { popupHost.Run(s.ctx.Life()) })
		s.down.add(followClockJumps(s.ctx.Clock, s.notifSvc))
		s.down.add(followSharing(s.notifSvc, s.ctx.ScreenShares, s.ctx.Recorder))
		s.down.add(followFullscreen(application, s.notifSvc))
	}
	host := &barHost{app: application, rt: rt, holder: holder, presented: func(connector string) {
		rt.ctx.Dropdowns.barPresented()
		s.starting.done(startupBar(connector))
	}}
	awaitWallpaper := awaitFirstFrame(noWallpaper)
	if s.wall != nil {
		awaitWallpaper = s.wall.AwaitFirstFrame
	}
	s.down.add(followConnectors(sess, s.ctx.OutputBrightness.SetConnected))
	if s.session != nil {
		s.down.export(s.session, "brightness", brightnessipc.NewDaemon(s.ctx.OutputBrightness).Export)
	}
	bars := newSurfaceSet(host.open, awaitWallpaper)
	barDaemon := baripc.NewDaemon(barControl{app: application, bars: bars, rt: rt, focused: focused})
	bars.publishTo(barDaemon.SetOutputs)
	docks := newSurfaceSet((&dockHost{app: application, rt: rt, after: loopAfter(application)}).open, awaitWallpaper)
	onWallpaper := newSurfaceSet((&dayWidgetsHost{app: application, rt: rt}).open, awaitWallpaper)
	s.down.add(func() {
		bars.close()
		docks.close()
		onWallpaper.close()
		rt.ctx.Dropdowns.release()
		rt.ctx.gen.retire()
	})
	// A bar that cannot open is logged, not fatal.
	s.down.add(bars.followOutputs(sess, func(connector string) (config.BarLayout, bool) {
		return barview.LayoutFor(current.Load(), connector)
	}, func(output *app.Output) {
		osdSrv.DetachOutput(output.Name)
		if popupHost != nil {
			popupHost.DetachOutput(output.Name)
		}
		rt.ctx.Dropdowns.detachHost(output.Name)
	}))
	// The lock triggers (logind, lock-on-start, and `lysctl session lock`
	// through Shell1) start `lys-login lock`, the login screen in its
	// lock mode, as a process of its own.
	locker, stopLock := lockclient.Start(s.system, s.ctx.Spawner, current.Load, lockclient.Events{
		Locked: func() {
			polls.setLocked(true)
			if current.Load().Bitwarden.LockWithSession {
				baseCtx.Bitwarden.lockVault()
			}
		},
		Unlocked: func() {
			polls.setLocked(false)
			application.Invoke(prompts.unlocked)
		},
	})
	s.down.add(stopLock)
	shellDaemon := shellipc.NewDaemon(shellControl{app: application, locker: locker})
	s.starting.await(startupParts(bars.connectors(), s.ctx.Tray != nil), func() {
		shellDaemon.SetStarted()
		s.ctx.Go(locker.Warm)
	})
	s.down.add(docks.followOutputs(sess, func(connector string) (config.DockConfig, bool) {
		return dockFor(current.Load(), connector)
	}, func(*app.Output) {}))
	s.down.add(onWallpaper.followOutputs(sess, func(connector string) (config.WallpaperWidgetsConfig, bool) {
		return dayWidgetsFor(current.Load(), connector)
	}, func(*app.Output) {}))
	// rebuildBars re-derives the palette, styles, and font from cfg and
	// rebuilds the bars from them.
	rebuildBars := func(cfg *config.Config) {
		if err := rt.derive(cfg); err != nil {
			log.Printf("%v; keeping the previous font", err)
		}
		rt.mount(application, cfg)
		bars.reload(func(connector string) (config.BarLayout, bool) { return barview.LayoutFor(cfg, connector) })
	}
	rebuildDocks := func(cfg *config.Config) {
		docks.reload(func(connector string) (config.DockConfig, bool) { return dockFor(cfg, connector) })
	}
	rebuildDayWidgets := func(cfg *config.Config) {
		onWallpaper.reload(func(connector string) (config.WallpaperWidgetsConfig, bool) { return dayWidgetsFor(cfg, connector) })
	}
	restyle := func(cfg *config.Config) {
		rebuildBars(cfg)
		rebuildDocks(cfg)
		rebuildDayWidgets(cfg)
	}
	// A service that starts after the shell (or restarts) brings its
	// modules back: its client starts if it could not before, and only
	// what is built from it is built again.
	s.landed = func(service lateService, apply func(*ModuleContext)) {
		if apply != nil {
			apply(&rt.ctx)
			rt.ctx.Dropdowns.renew(rt.ctx, service.dropdowns)
			prompts.follow(rt.ctx.Networking)
		}
		bars.renew(service.modules)
	}
	if svc != nil {
		// A reload recompiles the stylesheet for the new snapshot,
		// rebuilds the surfaces built from what changed, and hands the
		// OSD and popups their new sections. Snapshots published faster
		// than the loop applies them apply once, as the latest.
		reloads := newReloadQueue(cfg, svc, application.Invoke, func(next *config.Config, changed config.Changes) {
			current.Store(next)
			select {
			case s.napReloads <- struct{}{}:
			default:
			}
			theme.SetConfig(next)
			if barSettings().touchedBy(changed) {
				rt.ctx.Dropdowns.release()
				rebuildBars(next)
			} else {
				// The open bars stay; dropdowns opened from now on
				// read the new snapshot, and a change of high contrast
				// or transparency restyles the bars in place.
				rt.ctx.Config = next
				restyled := accessibilitySettings.touchedBy(changed)
				if restyled {
					rt.rederive(next)
				}
				rt.ctx.Dropdowns.setConfig(next)
				rt.ctx.Nightlight.reconfigure(next.Nightlight)
				if restyled {
					bars.restyle(next)
				}
			}
			if dockSettings.touchedBy(changed) {
				rebuildDocks(next)
			}
			if dayWidgetsSettings.touchedBy(changed) {
				rebuildDayWidgets(next)
			}
			osdSrv.SetConfig(next)
			s.backlights.SetExternal(next.Brightness.EnableExternal)
			if s.idle != nil {
				s.idle.configure(next.Idle, next.Login.Lock)
			}
			applyNotificationConfig(s.notifSvc, next.Notification)
			if s.sounds != nil {
				s.sounds.SetPolicy(next.Notification.SoundPolicy())
			}
			s.weatherSvc.Configure(weatherSettings(next.Weather))
			s.configureMeetings(next)
			chooseWallNote(next)
			if s.wall != nil {
				s.wall.SetConfig(next)
			}
			if popupHost != nil {
				popupHost.SetConfig(next, changed)
			}
			if baseCtx.Recorder != nil {
				baseCtx.Recorder.ConfigureReplay(next.Recorder.Replay.Enable)
			}
			if baseCtx.Clipboard != nil {
				reconfigureClipboard(baseCtx.Clipboard, next.Clipboard)
			}
		})
		s.down.add(svc.Subscribe(cfg, func(next *config.Config) {
			apptheme.ReportMissingIcons(next, config.StderrDiagnostics)
			theme.Precompile(next)
			reloads.push()
		}))
		// A secrets reload re-resolves the weather API keys
		// (spawn_secrets_reload_watcher).
		s.down.add(svc.SubscribeSecrets(func() { s.weatherSvc.Configure(weatherSettings(current.Load().Weather)) }))
	}
	// A fresh color extraction re-resolves the provider palette and
	// recompiles the bundle, the Rust shell's theme hot-apply.
	if s.wall != nil {
		ticks, stopTicks := s.wall.Service().Extracted()
		s.down.add(stopTicks)
		s.ctx.Go(func() {
			for range ticks {
				compiled := theme.Compile(current.Load())
				application.Invoke(func() {
					// The bars rebuild only for a new palette, so an
					// extraction that changed nothing (a monitor plugged in)
					// leaves them open.
					theme.Apply(compiled)
					if rt.paletteStale() {
						restyle(current.Load())
					}
				})
			}
		})
	}
	// The level and layout watchers run whether or not the OSD is enabled:
	// the OSD drops their events while disabled, so a reload can turn it on
	// or off (the Rust OsdEnabledChanged). The lock-key source, which opens
	// input devices, follows the setting instead.
	osdCtx, stopOsd := context.WithCancel(s.ctx.Life())
	s.down.add(stopOsd)
	s.ctx.Go(func() {
		var layouts osd.Layouts
		if source, err := keyboardLayoutSource(baseCtx); err == nil {
			defer source.close()
			layouts = source
		} else {
			log.Printf("osd: keyboard layout: %v", err)
		}
		var tracks osd.Tracks
		if s.media != nil {
			tracks = s.media
		}
		osdSrv.Watch(osdCtx, osd.Sources{Audio: baseCtx.Pulse, Brightness: baseCtx.Brightness, Layouts: layouts, Tracks: tracks, LockKeys: lockKeySource(baseCtx.Compositor, baseCtx.WM)})
	})
	announced := current.Load()
	widgetDaemon := widgetipc.NewDaemon(widgetControl{updates: s.customUpd, osd: osdSrv, config: current.Load}, widgetsConfigured(announced))
	var focusDaemon *focusipc.Daemon
	if baseCtx.Focus != nil {
		focusDaemon = focusipc.NewDaemon(focusControl{sessions: baseCtx.Focus, config: current.Load}, focusProfileNames(announced))
	}
	if svc != nil {
		s.down.add(svc.Subscribe(announced, func(next *config.Config) {
			widgetDaemon.SetConfigured(widgetsConfigured(next))
			if focusDaemon != nil {
				focusDaemon.SetProfiles(focusProfileNames(next))
			}
		}))
	}
	if conn := s.session; conn != nil {
		s.down.export(conn, "shell", shellDaemon.Export)
		s.down.export(conn, "bars", barDaemon.Export)
		s.down.export(conn, "widgets", widgetDaemon.Export)
		s.down.export(conn, "vpn sign-in", vpnipc.NewDaemon(s.vpnSignIn.DeliverSSOCallback).Export)
		if focusDaemon != nil {
			s.down.export(conn, "focus", focusDaemon.Export)
		}
	}
	// The launcher surface serves `lysctl launcher` sessions.
	var walls launcher.Wallpapers
	if s.wall != nil && baseCtx.WriteConfig != nil {
		walls = s.wall.NewPicker(current.Load, savedOnLoop(baseCtx.WriteConfig, application.Invoke), baseCtx.MIME)
	}
	launcherHost = startLauncher(ui, func() ModuleContext { return rt.ctx }, launcherShell{wallpapers: walls, focused: focused, session: s.session, system: s.system, rules: chatRules(svc)})
	s.down.add(launcherHost.stop)
	if conn := s.session; conn != nil {
		s.down.export(conn, "launcher", func(conn *dbus.Conn) (func(), error) { return launcherbus.Export(conn, launcherHost.served) })
	}
	if sess.GlobalShortcutsManager() != nil {
		s.down.add(registerShellShortcuts(application.RegisterGlobalShortcut, shellShortcuts(launcherHost.open, func() {
			s.ctx.Go(func() {
				if err := toggleDashboardOnLoop(application, rt, "", focused); err != nil {
					log.Printf("dashboard: %v", err)
				}
			})
		}, bars)))
		hotkeys := newLauncherHotkeys(application.RegisterGlobalShortcut, launcherHost.run)
		bound := current.Load()
		hotkeys.configure(bound.Launcher.Search.Hotkeys)
		s.down.add(hotkeys.stop)
		if svc != nil {
			s.down.add(svc.Subscribe(bound, func(next *config.Config) {
				application.Invoke(func() { hotkeys.configure(next.Launcher.Search.Hotkeys) })
			}))
		}
	}
	if s.session != nil {
		s.down.addAsync(func() func() {
			<-portalHostsUp
			return ownShellName(s.session)
		})
	}
}

// ownShellName puts every interface exported on conn on the session bus.
// It is the last step of the start, so a caller that waited for the name,
// or whose call the bus kept while it started the shell, meets them all.
func ownShellName(conn *dbus.Conn) (release func()) {
	release, err := dbusx.Own(conn, shellbus.Name)
	if err != nil {
		log.Printf("bar: %v; other programs cannot reach this shell", err)
		return func() {}
	}
	return release
}

// barConfigFor shows one output's bar on lys-ui's bar window: anchored
// to the configured edge and stretched along it, as thick as the bar's
// content, reserving that thickness when the bar is exclusive. The
// window keeps no layer margins: the bar's CSS margins (the insets and
// the shadow margin) sit inside it, as GTK sizes a layer window by its
// margin box.
func barConfigFor(ctx ModuleContext, layout config.BarLayout, output *app.Output) app.BarConfig {
	return app.BarConfig{
		Output:    output,
		Bar:       buildRoot(ctx, layout, output.Name),
		Layer:     layering.For(ctx.Config.General, ctx.Config.Bar.Layer),
		Exclusive: barExclusive(ctx.Config.Bar, layout),
		Namespace: layers.Bar.On(output.Name),
		Title:     layers.Bar.Title(),
	}
}

// buildRoot assembles one bar (barview.NewBar) styled by the bar
// theme when the context has one.
func buildRoot(ctx ModuleContext, layout config.BarLayout, connector string) *widget.Bar {
	bar := barview.NewBar(ctx.Config, layout, connector, moduleAppender(ctx))
	if ctx.Theme != nil {
		ctx.Theme.Attach(bar)
	}
	return bar
}

// fillBar refills bar from layout (barview.Fill), its module buttons
// replacing the old ones as the connector's anchors.
func fillBar(bar *widget.Bar, ctx ModuleContext, layout config.BarLayout) {
	if ctx.Dropdowns != nil {
		ctx.Dropdowns.forgetAnchors(ctx.Connector)
	}
	barview.Fill(bar, ctx.Config, layout, moduleAppender(ctx))
}

// logicalSize converts an output's current mode to logical pixels at
// the output's scale; the compositor's fractional-scale preference
// overrides this live once the surface exists. Bar scale is a UI scale
// for sizes, not a device scale, and never divides here.
func logicalSize(output *app.Output) widget.Size {
	scale := max(output.Scale, 1)
	return widget.Size{W: output.ModeW / scale, H: output.ModeH / scale}
}

// barRuntime is the state a mount generation of bars is built from:
// the module context (with its dropdown registry), the theme, and what
// derive resolves from a config snapshot.
type barRuntime struct {
	ctx   ModuleContext
	theme *apptheme.Theme
	// palette is the one resolved palette every Go-painted surface
	// (OSD, popups, lock, capture) holds; derive updates it in place,
	// on the loop.
	palette *colors.Palette
	// style is the dropdowns'; moduleStyle is the modules', which
	// leave their normal ink to the stylesheet (--bar-btn-label-color):
	// a zero fg is "unset" to lys-ui, so only a module's deliberate state
	// color stays programmatic.
	style, moduleStyle barStyle
	font               render.Font
	nightlightOwner    serialWorker
}

// derive resolves the palette, styles, and font for cfg from the
// theme's compiled palette. A font that does not load is an error and
// leaves the previous font in place.
func (r *barRuntime) derive(cfg *config.Config) error {
	*r.palette = *r.theme.RenderPalette()
	r.style = computeStyle(cfg, r.palette)
	r.moduleStyle = r.style.forModules()
	font, err := barview.Font(cfg)
	if err != nil {
		return err
	}
	r.font = font
	return nil
}

// paletteStale reports whether the theme's compiled palette differs
// from the one derive last resolved.
func (r *barRuntime) paletteStale() bool { return *r.theme.RenderPalette() != *r.palette }

// mount starts a generation for cfg: the previous one is retired and the
// context carries the new snapshot. The dropdown registry made by the
// first mount is remounted by every later one.
func (r *barRuntime) mount(application *app.Application, cfg *config.Config) {
	if r.ctx.gen == nil {
		r.ctx.gen = newMountGen()
	} else {
		r.ctx.gen.retire()
		r.ctx.gen = r.ctx.gen.next()
	}
	r.ctx.Config = cfg
	r.ctx.Font = r.font
	r.ctx.Style = &r.moduleStyle
	r.ctx.Nightlight = startNightlight(r.ctx, &r.nightlightOwner)
	if r.ctx.Dropdowns != nil {
		r.ctx.Dropdowns.remount(r.ctx)
		return
	}
	r.ctx.Dropdowns = newDropdownRegistry(application, r.ctx, &r.style)
	r.ctx.Dropdowns.buildAhead()
}

// on is the module context of a surface on output, a generation of its own:
// what it runs ends with the surface, whatever else is rebuilt.
func (r *barRuntime) on(output *app.Output) ModuleContext { return r.in(output, r.ctx.gen.next()) }

// in is the module context of a surface on output, in the surface's
// generation gen.
func (r *barRuntime) in(output *app.Output, gen *mountGen) ModuleContext {
	ctx := r.ctx
	ctx.Connector, ctx.gen = output.Name, gen
	return ctx
}

// barHost opens the bars of the shell's mount generation; `lys-shell
// panel show` and a reload open bars through it.
type barHost struct {
	app       *app.Application
	rt        *barRuntime
	holder    *idleHolder
	presented func(connector string)
}

// context is the module context of output's bar: each bar is its own
// generation, so closing or rebuilding it (panel hide, a reload) ends
// its modules.
func (h *barHost) context(output *app.Output) ModuleContext {
	ctx := h.rt.on(output)
	ctx.Attachers = &[]interface{ Attach(app.Host) }{}
	ctx.Late = &lateModules{}
	return ctx
}

// open shows one output's bar.
func (h *barHost) open(output *app.Output, layout config.BarLayout) (surfaceLayer[config.BarLayout], error) {
	ctx := h.context(output)
	bc := barConfigFor(ctx, layout, output)
	w := &barWindow{host: h, output: output, bar: bc.Bar, gen: ctx.gen, late: ctx.Late, layerKind: bc.Layer}
	bc.OnPresented = w.presented
	window, err := h.app.NewBar(bc)
	if err != nil {
		ctx.gen.retire()
		return nil, err
	}
	window.SetBackgroundBlur(barBlur(ctx.Config))
	w.layer = window
	w.startAutoHide(ctx, layout, loopAfter(h.app))
	w.attach(ctx)
	if h.holder != nil {
		h.holder.add(window)
	}
	return w, nil
}

// barWindow is an open bar: closing it closes the layer and ends the
// generation its modules run in.
type barWindow struct {
	host      *barHost
	output    *app.Output
	layer     *app.BarWindow
	bar       *widget.Bar
	gen       *mountGen
	late      *lateModules
	layerKind app.Layer
	// hide is the bar's reveal controller, the dock's too, and slide
	// how it moves; stopGeom ends its following of the windows.
	hide     *autoHide
	slide    *edgeSlide
	stopGeom func()
	// thickness is the bar's size across its edge while it last showed,
	// which a hidden bar keeps for what would cover it.
	thickness int
	closed    bool
}

func (w *barWindow) presented() {
	if !w.closed {
		w.host.presented(w.output.Name)
	}
}

// attach hands the window to what ctx's modules and the dropdowns
// need it for.
func (w *barWindow) attach(ctx ModuleContext) {
	w.attachModules(ctx)
	w.host.rt.ctx.Dropdowns.attachHost(w.output.Name, w.layer, logicalSize(w.output))
	w.host.rt.ctx.Dropdowns.setRevealHold(w.output.Name, w.hide.hold)
}

func (w *barWindow) attachModules(ctx ModuleContext) {
	for _, a := range *ctx.Attachers {
		a.Attach(w.layer)
	}
}

// Renew builds the modules named again, each in its place, from the
// current mount generation; the rest of the bar stays as it is.
func (w *barWindow) Renew(modules []config.BarModule) {
	ctx := w.host.rt.in(w.output, w.gen)
	ctx.Attachers = &[]interface{ Attach(app.Host) }{}
	w.late.rebuild(ctx, modules)
	w.attachModules(ctx)
}

// Rebuild refills the bar from the current mount generation on its own
// surface: its modules restart, the stack layer, the edge and the
// exclusive zone move in place, and the surface refits to the new
// content on the next frame. A refused change leaves the old modules
// running.
func (w *barWindow) Rebuild(layout config.BarLayout) error {
	cfg := w.host.rt.ctx.Config
	if kind := layering.For(cfg.General, cfg.Bar.Layer); kind != w.layerKind {
		if err := w.layer.SetLayer(kind); err != nil {
			return fmt.Errorf("move to layer %v: %w", kind, err)
		}
		w.layerKind = kind
	}
	if edge := barview.Edge(cfg.Bar.Location); edge != w.bar.Edge() {
		if err := w.layer.SetEdge(edge); err != nil {
			return fmt.Errorf("move to %s: %w", cfg.Bar.Location, err)
		}
	}
	w.layer.SetBackgroundBlur(barBlur(cfg))
	exclusive := barExclusive(cfg.Bar, layout)
	if err := w.layer.SetExclusive(exclusive); err != nil {
		return fmt.Errorf("set exclusive %v: %w", exclusive, err)
	}
	w.slide.setDuration(dockview.Motion(cfg))
	w.hide.setMode(cfg.Bar.AutoHideOn(layout), autoHideDelay(cfg.Bar.AutoHideDelayMs))
	ctx := w.host.context(w.output)
	w.gen.retire()
	w.gen, w.late = ctx.gen, ctx.Late
	fillBar(w.bar, ctx, layout)
	w.attach(ctx)
	return nil
}

func (w *barWindow) Close() {
	w.hide.close()
	if w.stopGeom != nil {
		w.stopGeom()
	}
	w.host.rt.ctx.Dropdowns.setRevealHold(w.output.Name, nil)
	w.host.rt.ctx.Dropdowns.forgetAnchors(w.output.Name)
	if w.host.holder != nil {
		w.host.holder.remove(w.layer)
	}
	w.layer.Close()
	w.gen.retire()
	w.closed = true
}

func startBluetooth(ctx context.Context, system *dbus.Conn) (*bluetooth.Service, error) {
	ctx, cancel := context.WithTimeout(ctx, serviceStartTimeout)
	defer cancel()
	return bluetooth.New(ctx, system, bluetooth.DefaultAgent)
}

func startMedia(session *dbus.Conn, cfg config.MediaConfig) (*mpris.Service, error) {
	if session == nil {
		return nil, errors.New("no session bus")
	}
	return mpris.New(session, cfg.PlayersIgnored, cfg.PlayerPriority)
}

func startTrayHost(session *dbus.Conn, store *sni.Store) (*sni.Host, error) {
	if session == nil {
		return nil, errors.New("no session bus")
	}
	return sni.NewHostOn(session, store)
}

// barBlur reports whether a bar asks the compositor to blur behind it:
// its background shows through, as the styling lets it.
func barBlur(cfg *config.Config) bool {
	return cfg.Styling.SurfaceOpacity(cfg.Bar.BackgroundOpacity) < 100
}

// rederive takes the theme's new palette into the style the modules
// read, keeping the mounted modules.
func (r *barRuntime) rederive(cfg *config.Config) {
	*r.palette = *r.theme.RenderPalette()
	r.style = computeStyle(cfg, r.palette)
	r.moduleStyle = r.style.forModules()
}

// Restyle gives the open bar and its buttons cfg's variables and blur in
// place: its modules stay, the stylesheet restyles them on the next frame.
func (w *barWindow) Restyle(cfg *config.Config) {
	w.bar.SetInlineStyle(barview.InlineDecls(styling.BarCSS(cfg.Bar, cfg.Styling)))
	barview.Restyle(w.bar, cfg)
	w.layer.SetBackgroundBlur(barBlur(cfg))
}
