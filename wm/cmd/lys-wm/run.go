package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/wm/internal/backend/nested"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/config"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/powerprofile"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/report"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/session"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/systemd"
	"github.com/stubbedev/lys/wm/internal/traysni"
	"github.com/stubbedev/lys/wm/internal/wm"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

type options struct {
	files           configFiles
	systemd         bool
	renderer        string
	backend         string
	framesPath      string
	frameAllocs     bool
	cpuProfile      string
	handoverFD      int
	handoverInfo    bool
	swipes          bool
	headlessScanout bool
	checkConfig     bool
	effective       bool
	defaultConfig   bool
	configSchema    bool
}

func parseOptions(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet(wmipc.Program, flag.ContinueOnError)
	flags.StringVar(&o.files.config, "config", "", "config file (default: $XDG_CONFIG_HOME/lys-wm/config.yaml)")
	flags.StringVar(&o.files.runtime, "runtime", "", "runtime overrides merged over the config, which must exist when given (default: "+configfile.Runtime+" beside the config file, when it exists)")
	flags.BoolVar(&o.systemd, "systemd", false, "export the session environment to D-Bus activation and the systemd user manager, and run "+systemd.Target+" while lys-wm runs")
	flags.StringVar(&o.renderer, "renderer", "", "vulkan, lavapipe or soft (default: $LYS_WM_RENDERER, else vulkan for the drm and nested backends, soft for headless; drm takes vulkan or lavapipe (Vulkan on the CPU, into buffers the card allocates, for a card without a Vulkan driver), nested and headless take vulkan or soft)")
	flags.StringVar(&o.backend, "backend", "", "output and input backend: drm, nested or headless (default: nested when WAYLAND_DISPLAY is set, else drm)")
	flags.StringVar(&o.framesPath, "frame-trace", "", "record every frame's timing to this file as JSON lines; see https://stubbedev.github.io/lys/wm/guide/contributing#frame-pacing")
	flags.BoolVar(&o.frameAllocs, "frame-trace-allocs", false, "also record each frame's heap allocations in the frame trace, which stops the world twice per frame; see https://stubbedev.github.io/lys/wm/guide/contributing#frame-pacing")
	flags.StringVar(&o.cpuProfile, "cpu-profile", "", "write a Go CPU profile to this file while lys-wm runs")
	flags.Bool("holder", false, "run the compositor under a small process that holds the session, so that lysctl compositor upgrade can replace the compositor; see https://stubbedev.github.io/lys/wm/guide/upgrade")
	flags.IntVar(&o.handoverFD, "handover-fd", -1, "take over a running session from the lys-wm that started this process and passed this descriptor")
	flags.BoolVar(&o.handoverInfo, "handover-info", false, "print what this binary needs to take over a running session, the config's problems included, as JSON, and exit")
	flags.BoolVar(&o.swipes, "headless-swipes", false, "feed the headless backend's fake touchpad from stdin: lines of begin, swipe <dx> <dy>, end and move <dx> <dy>, for lys-wm-pace")
	flags.BoolVar(&o.headlessScanout, "headless-scanout", false, "let the headless backend scan out dmabufs it can import, on a primary plane when fullscreen and on overlay planes when windowed, for lys-wm-pace")
	flags.BoolVar(&o.checkConfig, "check-config", false, "load the config and its runtime overrides as a reload would, and exit without starting: nothing printed and status 0 when it would be accepted")
	flags.BoolVar(&o.effective, "effective-config", false, "print every key the config and its runtime overrides set, with the layer, file and line its value comes from, as JSON, and exit")
	flags.BoolVar(&o.defaultConfig, "default-config", false, "print the built-in config and exit")
	flags.BoolVar(&o.configSchema, "config-schema", false, "print the config's JSON schema and exit")
	return o, flags.Parse(args)
}

func (o options) answer(stdout io.Writer) (bool, error) {
	switch {
	case o.defaultConfig:
		_, err := stdout.Write(config.Default)
		return true, err
	case o.configSchema:
		_, err := stdout.Write(config.Schema())
		return true, err
	case o.checkConfig:
		return true, checkConfigFile(o.files, os.Getenv)
	case o.effective:
		return true, printEffectiveConfig(o.files, os.Getenv, stdout)
	case o.handoverInfo:
		return true, printHandoverInfo(o.files, os.Getenv, stdout)
	}
	return false, nil
}

func run(args []string) (err error) {
	opts, err := parseOptions(args)
	if err != nil {
		return err
	}
	if answered, err := opts.answer(os.Stdout); answered {
		return err
	}
	r := &startup{opts: opts, args: args}
	defer func() { err = r.release(err) }()
	for _, step := range []func() error{r.prepare, r.openLoop, r.openBackend, r.openDisplay, r.startCompositor, r.serveIPC, r.startXwayland, r.exportSession, r.beginSession} {
		if err := step(); err != nil {
			return err
		}
	}
	return r.loop()
}

type startup struct {
	opts      options
	args      []string
	releases  []func() error
	incoming  *adoption
	committed bool
	started   time.Time
	trace     io.Writer
	spawner   *spawn.Spawner
	kind      backendKind
	renderer  rendererKind
	s         *reloader
	first     loaded
	cfg       compositor.Config
	l         *loop.Loop
	hold      *session.Holder
	b         opened
	frames    *frametrace.Recorder
	display   *server.Display
	socket    string
	srv       *ipc.Server
	xw        *xwayland.Server
	exported  systemd.Environment
}

func (r *startup) held(release func() error) {
	r.releases = append(r.releases, release)
}

func (r *startup) release(cause error) error {
	if len(r.releases) == 0 {
		return cause
	}
	if r.incoming != nil && !r.committed {
		fmt.Fprintln(os.Stderr, "lys-wm:", cause)
		os.Exit(1)
	}
	errs := []error{cause}
	for _, release := range slices.Backward(r.releases) {
		errs = append(errs, release())
	}
	return errors.Join(errs...)
}

func (r *startup) prepare() error {
	var err error
	if r.spawner, err = spawn.Start(); err != nil {
		return err
	}
	r.held(r.spawner.Close)
	stopProfile, err := startCPUProfile(r.opts.cpuProfile)
	if err != nil {
		return err
	}
	r.held(func() error { return stopProfile() })
	if r.kind, err = chooseBackend(r.opts.backend, os.Getenv(wldisplay.Env)); err != nil {
		return err
	}
	if r.renderer, err = rendererFor(r.opts.renderer, os.Getenv, r.kind); err != nil {
		return err
	}
	dbg, err := parseDebug(os.Getenv("LYS_WM_DEBUG"))
	if err != nil {
		return err
	}
	if dbg.wire {
		r.trace = os.Stderr
	}
	r.started = time.Now()
	reports := report.Start(os.Stderr, func() time.Duration { return time.Since(r.started) })
	r.held(reports.Close)
	src, err := newSource(r.opts.files, os.Getenv, os.Stderr, reports.Report)
	if err != nil {
		return err
	}
	r.s = &reloader{source: src, accent: compositor.DefaultAccent}
	if r.opts.handoverFD >= 0 {
		unix.CloseOnExec(r.opts.handoverFD)
		if r.incoming, err = receiveHandover(r.opts.handoverFD); err != nil {
			return err
		}
	}
	if r.first, err = r.s.load(r.s.accent); err != nil {
		return err
	}
	r.s.keymaps = r.first.keymaps
	r.held(func() error { return r.s.keymaps.Close() })
	if r.s.cursor, err = cursorConfig(withEnv(r.first.env, os.Getenv)); err != nil {
		return err
	}
	r.cfg = r.first.cfg
	r.cfg.Cursor = r.s.cursor
	r.cfg.Hooks.Reload = r.s.reload
	r.cfg.Hooks.ParseProp = config.ParseProp
	r.cfg.Hooks.Spawner = r.spawner
	r.cfg.Hooks.Notify = notify
	if r.incoming == nil && r.kind == drmBackend {
		r.cfg.Splash = func() (splashframe.GreeterFrame, error) {
			return splashframe.LoadGreeterFrame(splashframe.GreeterFramePath, r.started)
		}
	}
	for _, kv := range r.first.env {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return fmt.Errorf("set %s from the config: %w", kv[0], err)
		}
	}
	return nil
}

func (r *startup) openLoop() error {
	var err error
	if r.l, err = loop.New(); err != nil {
		return err
	}
	r.held(func() error { return r.l.Close() })
	r.s.exit = func() error {
		r.l.Stop()
		return nil
	}
	if r.hold, err = dialHolder(r.l); err != nil {
		return err
	}
	r.cfg.Hooks.Exit = r.s.exit
	return r.l.AddSignals(func(sig os.Signal) error {
		if sig != syscall.SIGHUP {
			r.l.Stop()
			return nil
		}
		r.s.comp.ReloadConfig()
		return nil
	}, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
}

func (r *startup) openBackend() error {
	r.first.native.holder = r.hold
	b, err := r.openedBackend()
	if err != nil {
		return err
	}
	r.b = b
	r.cfg.Hooks.SwitchVT, r.cfg.Hooks.Lid, r.s.configureInput = b.switchVT, b.lid, b.configureInput
	r.cfg.LidClosedAtStart = b.lidClosed
	r.cfg.Hooks.OpenFrameTrace = r.openFrameTrace
	r.held(func() error { return b.Close() })
	if r.frames, err = r.openFrameTrace(r.opts.framesPath, r.l.Now); err != nil {
		return err
	}
	r.held(func() error { return r.frames.Close() })
	return nil
}

func (r *startup) openDisplay() error {
	var err error
	if r.incoming != nil {
		r.display, err = server.Adopt(r.l, server.Options{Now: time.Now, Trace: r.trace, Report: r.cfg.Report}, r.incoming.state.Compositor.Display, r.incoming.fds)
	} else {
		r.display, err = server.New(r.l, server.Options{Now: time.Now, RuntimeDir: os.Getenv(xdg.RuntimeDirEnv), Trace: r.trace, Report: r.cfg.Report})
	}
	if err != nil {
		return err
	}
	if r.hold != nil {
		r.display.KeepHandoverJournal()
	}
	r.held(func() error {
		if r.s.comp == nil {
			return r.display.Close()
		}
		r.s.comp.Leave()
		return errors.Join(r.display.Close(), r.s.comp.Close())
	})
	return nil
}

func (r *startup) startCompositor() error {
	if r.b.native != nil {
		saver, err := powerprofile.Read(dbusx.SystemBusAddress(os.Getenv))
		if err != nil {
			r.cfg.Report(fmt.Errorf("%w; the outputs light as if no power saver were on until the profile is read", err))
		}
		r.cfg.PowerSaverAtStart = saver
	}
	var err error
	if r.s.comp, err = compositor.New(r.l, r.display, r.b, r.cfg); err != nil {
		return err
	}
	r.s.comp.TraceFrames(r.frames)
	r.s.comp.ShowConfigProblems(compositor.ConfigProblems{Messages: errorLines(errors.Join(r.first.warnings...))})
	if r.opts.swipes {
		if err := readSwipes(r.l, r.b.Backend, os.Stdin); err != nil {
			return err
		}
	}
	if r.opts.headlessScanout {
		return allowHeadlessScanout(r.b.Backend)
	}
	return nil
}

func (r *startup) serveIPC() error {
	var err error
	if r.socket, err = ipc.SocketPath(os.Getenv(xdg.RuntimeDirEnv), r.display.Name()); err != nil {
		return err
	}
	if r.incoming != nil {
		var ln *os.File
		if ln, err = r.incoming.file(r.incoming.state.IPC, "ipc"); err == nil {
			r.srv, err = ipc.Adopt(r.l, ln, r.s.comp, r.cfg.Report)
		}
	} else {
		r.srv, err = ipc.Listen(r.l, r.socket, r.s.comp, r.cfg.Report)
	}
	if err != nil {
		return err
	}
	r.held(func() error { return r.srv.Close() })
	r.srv.OnWatch(r.s.comp)
	r.s.comp.OnIPCEvents(r.srv)
	r.s.comp.OnStateChange(r.srv.Changed)
	if r.b.onPower != nil {
		r.b.onPower(r.s.comp.PowerChanged)
	}
	if r.b.native == nil {
		return nil
	}
	profiles, err := powerprofile.Watch(r.l, dbusx.SystemBusAddress(os.Getenv), r.s.comp.SetPowerSaver, r.cfg.Report)
	if err != nil {
		return err
	}
	r.held(profiles.Close)
	return nil
}

func (r *startup) startXwayland() error {
	if !r.first.xwayland {
		return nil
	}
	opts := xwayland.Options{Binary: xwayland.Path(os.Getenv), Dir: xdisplay.Root(), Env: os.Environ(), Log: os.Stderr, Report: r.cfg.Report, Listener: r.s.comp, TransferTimeout: 30 * time.Second, IdleGrace: xwayland.IdleGrace, Spawner: r.spawner}
	opts.Tray = traysni.New(func(err error) { r.l.Hand("a tray icon's error", func() error { r.cfg.Report(err); return nil }) })
	if r.incoming != nil && r.incoming.state.X != nil {
		xw, err := xwayland.Adopt(r.l, r.display, opts, *r.incoming.state.X, r.incoming.fds)
		if err != nil {
			return fmt.Errorf("%w (or turn it off with xwayland.enabled: false)", err)
		}
		return r.usingX(xw)
	}
	xw, err := xwayland.Listen(r.l, r.display, opts)
	if err != nil {
		r.cfg.Report(fmt.Errorf("%w; running without X11 clients (or turn it off with xwayland.enabled: false)", err))
		return nil
	}
	return r.usingX(xw)
}

func (r *startup) usingX(xw *xwayland.Server) error {
	r.xw = xw
	r.held(func() error { return xw.Close() })
	r.s.comp.WatchSelection(xw.SelectionChanged)
	r.s.comp.SetDropTarget(xw)
	r.s.comp.WatchWorkArea(xw.WorkAreaChanged)
	if r.first.zero {
		return r.s.comp.ScaleXwayland(xw.IsClient)
	}
	return nil
}

func (r *startup) xDisplay() string {
	if r.xw == nil {
		return ""
	}
	return r.xw.Display().String()
}

func (r *startup) exportSession() error {
	r.exported = exports(r.display.Name(), r.socket, r.xDisplay())
	for _, kv := range r.exported.Set {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return fmt.Errorf("export %s: %w", kv[0], err)
		}
	}
	for _, name := range r.exported.Unset {
		if err := os.Unsetenv(name); err != nil {
			return fmt.Errorf("unset %s: %w", name, err)
		}
	}
	if !r.opts.systemd {
		return nil
	}
	sess, err := systemd.Start(os.Getenv(dbusx.SessionBusEnv), sessionVars(r.first.env, r.exported, os.Getenv))
	if err != nil {
		r.cfg.Report(fmt.Errorf("start %s: %w", systemd.Target, err))
		return nil
	}
	r.held(func() error { return sess.Close() })
	r.s.comp.ScopeCommands(sess.Scope)
	return nil
}

func (r *startup) beginSession() error {
	listen := desktopListeners{accent: func(accent render.Straight) {
		if !r.s.follow(accent) {
			return
		}
		r.l.Hand("the desktop accent", func() error {
			r.s.comp.ReloadConfig()
			return nil
		})
	}}
	if r.b.native != nil {
		listen.sleep = r.b.native.desktop.follow
	}
	desktop := followDesktop(listen)
	r.held(func() error {
		desktop.Close()
		return nil
	})
	args := slices.DeleteFunc(slices.Clone(r.args), func(a string) bool { return a == "--handover-fd" || a == strconv.Itoa(r.opts.handoverFD) })
	u := &upgrader{loop: r.l, comp: r.s.comp, display: r.display, srv: r.srv, xw: r.xw, args: args, path: r.s.path, runtime: r.opts.files.runtime, holder: r.hold, spawner: r.spawner, opened: r.b}
	r.srv.OnUpgrade(u.start)
	if r.incoming == nil {
		for _, command := range r.first.autostart {
			if err := r.s.comp.Dispatch(wm.ExecAction{Command: command}); err != nil {
				r.cfg.Report(fmt.Errorf("autostart: %w", err))
			}
		}
		return nil
	}
	gate, err := takeoverGate(r.l)
	if err != nil {
		return err
	}
	a := &adopted{a: r.incoming, loop: r.l, comp: r.s.comp, xw: r.xw, srv: r.srv, holder: r.hold, binary: os.Args[0], committed: &r.committed, gate: gate, stop: func(cause error) {
		fmt.Fprintln(os.Stderr, "lys-wm:", cause)
		os.Exit(1)
	}}
	if err := a.begin(); err != nil {
		return fmt.Errorf("take over the session: %w", err)
	}
	return nil
}

func (r *startup) loop() error {
	listening := r.display.Name()
	if x := r.xDisplay(); x != "" {
		listening += " and X display " + x
	}
	fmt.Fprintf(os.Stderr, "lys-wm: listening on %s with the %s backend\n", listening, r.kind)
	gcpolicy.Apply(gcpolicy.Compositor)
	defer gpu.PinThread()()
	raised := raise(compositorThread, dbusx.SystemBusAddress(os.Getenv), r.l.Hand)
	restore := raised.Restore
	if err := gpu.CompileThrough(raised.Yield); err != nil {
		return errors.Join(err, restore())
	}
	if err := r.s.comp.BuildOffThread(); err != nil {
		return errors.Join(err, restore())
	}
	ran := r.l.Run()
	if errors.Is(ran, nested.ErrClosed) {
		ran = nil
	}
	return errors.Join(ran, restore())
}
