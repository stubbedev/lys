// Command lys-wm is a pure-Go tiling Wayland compositor.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/gcpolicy"
	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/dbusx"
	kdrm "github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/inter"
	gtext "github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/backend/nested"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/config"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/gpu"
	"github.com/stubbedev/lys/wm/internal/handover"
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
	"github.com/stubbedev/lys/wm/internal/wlclient"
	"github.com/stubbedev/lys/wm/internal/wm"
	"github.com/stubbedev/lys/wm/internal/xkb"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

func main() {
	if holds(os.Args[1:], os.Getenv) {
		status, err := runHolder(os.Args[1:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "lys-wm:", err)
			if status == 0 {
				status = 1
			}
		}
		os.Exit(status)
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "lys-wm:", err)
		os.Exit(1)
	}
}

type debug struct {
	wire bool
}

func parseDebug(s string) (debug, error) {
	var d debug
	for category := range strings.SplitSeq(s, ",") {
		switch strings.TrimSpace(category) {
		case "":
		case "wire":
			d.wire = true
		default:
			return debug{}, fmt.Errorf("LYS_WM_DEBUG: unknown category %q (known: wire)", category)
		}
	}
	return d, nil
}

var headlessMode = backend.Mode{Size: image.Pt(1920, 1080), RefreshMHz: backend.DefaultRefreshMHz, Preferred: true}

type backendKind uint8

const (
	nestedBackend backendKind = iota + 1
	headlessBackend
	drmBackend
)

var backendNames = map[string]backendKind{"nested": nestedBackend, "headless": headlessBackend, "drm": drmBackend}

func (k backendKind) String() string {
	for name, kind := range backendNames {
		if kind == k {
			return name
		}
	}
	return fmt.Sprintf("backend%d", k)
}

func chooseBackend(requested, waylandDisplay string) (backendKind, error) {
	if requested == "" {
		if waylandDisplay != "" {
			return nestedBackend, nil
		}
		return drmBackend, nil
	}
	if k, ok := backendNames[requested]; ok {
		return k, nil
	}
	return 0, fmt.Errorf("unknown backend %q (available: drm, nested, headless)", requested)
}

type rendererKind uint8

const (
	softRenderer rendererKind = iota + 1
	vulkanRenderer
	lavapipeRenderer
)

var rendererNames = []struct {
	name string
	kind rendererKind
}{{"soft", softRenderer}, {"vulkan", vulkanRenderer}, {"lavapipe", lavapipeRenderer}}

func (k rendererKind) String() string {
	for _, r := range rendererNames {
		if r.kind == k {
			return r.name
		}
	}
	return fmt.Sprintf("renderer%d", k)
}

func renderersOn(kind backendKind) []rendererKind {
	switch kind {
	case drmBackend:
		return []rendererKind{vulkanRenderer, lavapipeRenderer}
	case nestedBackend:
		return []rendererKind{vulkanRenderer, softRenderer}
	}
	return []rendererKind{softRenderer, vulkanRenderer}
}

var errUnavailableRenderer = errors.New("renderer unavailable")

const rendererEnv = "LYS_WM_RENDERER"

func rendererFor(flag string, getenv func(string) string, kind backendKind) (rendererKind, error) {
	if flag != "" {
		return chooseRenderer(flag, kind)
	}
	r, err := chooseRenderer(getenv(rendererEnv), kind)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", rendererEnv, err)
	}
	return r, nil
}

func chooseRenderer(requested string, kind backendKind) (rendererKind, error) {
	available := renderersOn(kind)
	if requested == "" {
		return available[0], nil
	}
	for _, k := range available {
		if k.String() == requested {
			return k, nil
		}
	}
	names := make([]string, len(available))
	for i, k := range available {
		names[i] = k.String()
	}
	return 0, fmt.Errorf("%w: the %s backend takes no renderer %q (available: %s)", errUnavailableRenderer, kind, requested, strings.Join(names, ", "))
}

func openHeadless(l *loop.Loop, renderer rendererKind, report func(error)) (*headless.Backend, error) {
	if renderer == vulkanRenderer {
		return headless.NewVulkan(l, report)
	}
	return headless.New(l, report), nil
}

type opened struct {
	backend.Backend
	switchVT       func(vt uint32) error
	configureInput func(session.InputConfig) error
	lid            compositor.LidPolicy
	lidClosed      bool
	onPower        func(changed func())
	native         *native
}

func hostInput(session.InputConfig) error { return nil }

func openBackend(kind backendKind, renderer rendererKind, l *loop.Loop, opts nativeOptions, report func(error)) (opened, error) {
	if kind == drmBackend {
		opts.renderer = drmRenderer(renderer)
		n, err := openNative(l, os.Getenv, opts, report)
		if err != nil {
			return opened{}, err
		}
		return opened{Backend: n, switchVT: n.switchVT, configureInput: n.input.Reconfigure, lid: n.lidPolicy(), lidClosed: n.lidClosed, onPower: n.onPower, native: n}, nil
	}
	b, err := openOther(kind, renderer, l, report)
	return opened{Backend: b, configureInput: hostInput}, err
}

func openOther(kind backendKind, renderer rendererKind, l *loop.Loop, report func(error)) (backend.Backend, error) {
	hint := func(err error) error {
		if err != nil && renderer != softRenderer {
			return fmt.Errorf("%w (run with --renderer soft to render in software)", err)
		}
		return err
	}
	if kind == nestedBackend {
		host, err := wlclient.SocketPath(os.Getenv)
		if err != nil {
			return nil, err
		}
		opts := nested.Options{Renderer: nested.Soft}
		if renderer == vulkanRenderer {
			opts.Renderer = nested.Vulkan
		}
		b, err := nested.New(l, host, opts)
		return b, hint(err)
	}
	b, err := openHeadless(l, renderer, report)
	if err != nil {
		return nil, hint(err)
	}
	if _, err := b.AddOutput(headlessMode); err != nil {
		return nil, errors.Join(err, b.Close())
	}
	return b, nil
}

func tabFont(configured string) (*gtext.Typeface, error) {
	if configured == "" {
		f, err := gtext.LoadFont(inter.Regular)
		if err != nil {
			return nil, fmt.Errorf("load the built-in tab font: %w", err)
		}
		return f, nil
	}
	data, err := os.ReadFile(configured) //nolint:gosec // the font path tabs.font names
	if err != nil {
		return nil, fmt.Errorf("read the tab font tabs.font names: %w", err)
	}
	f, err := gtext.LoadFont(data)
	if err != nil {
		return nil, fmt.Errorf("load the tab font %s that tabs.font names: %w", configured, err)
	}
	return f, nil
}

func configPath(getenv func(string) string) (string, error) {
	dir, ok := xdg.Env(getenv).ConfigDir("lys-wm")
	if !ok {
		return "", errors.New("neither XDG_CONFIG_HOME nor HOME is an absolute path; pass --config")
	}
	return filepath.Join(dir, "config.yaml"), nil
}

type source struct {
	path            string
	explicit        bool
	runtime         string
	runtimeExplicit bool
	keymaps         *xkb.Compiler
	getenv          func(string) string
	notices         io.Writer
	report          func(error)
}

func newSource(path, runtime string, getenv func(string) string, notices io.Writer, report func(error)) (source, error) {
	s := source{path: path, explicit: path != "", runtime: runtime, runtimeExplicit: runtime != "", keymaps: xkb.NewCompiler(getenv), getenv: getenv, notices: notices, report: report}
	if !s.explicit {
		var err error
		if s.path, err = configPath(getenv); err != nil {
			return source{}, err
		}
	}
	if !s.runtimeExplicit {
		s.runtime = filepath.Join(filepath.Dir(s.path), config.RuntimeFile)
	}
	return s, nil
}

func (s source) read() ([]config.Layer, error) {
	base := config.Layer{Source: config.SourceConfig, File: s.path}
	data, err := os.ReadFile(s.path)
	switch {
	case err == nil:
		base.Data = data
	case errors.Is(err, fs.ErrNotExist) && !s.explicit:
		fmt.Fprintf(s.notices, "lys-wm: no config at %s; using the built-in one\n", s.path)
		base = config.Layer{Source: config.SourceBuiltIn, File: "built-in config", Data: config.Default}
	default:
		return nil, fmt.Errorf("read the config: %w", err)
	}
	layers := []config.Layer{base}
	data, err = os.ReadFile(s.runtime)
	switch {
	case err == nil:
		layers = append(layers, config.Layer{Source: config.SourceRuntime, File: s.runtime, Data: data})
	case !errors.Is(err, fs.ErrNotExist) || s.runtimeExplicit:
		return nil, fmt.Errorf("read the runtime overrides: %w", err)
	}
	return layers, nil
}

type loaded struct {
	cfg       compositor.Config
	keymaps   xkb.Keymaps
	env       [][2]string
	autostart []string
	xwayland  bool
	zero      bool
	native    nativeOptions
	warnings  []error
}

func (s source) load(accent render.Straight) (loaded, error) {
	layers, err := s.read()
	if err != nil {
		return loaded{}, err
	}
	file, err := config.ParseLayers(accent, config.Host{ReadFile: os.ReadFile, Home: s.getenv("HOME")}, layers...)
	if err != nil {
		return loaded{}, err
	}
	font, err := tabFont(file.Font)
	if err != nil {
		return loaded{}, err
	}
	names := file.Keyboard
	if names == (xkb.Names{}) {
		names = xkb.NamesFromEnv(s.getenv)
	}
	keymaps, err := s.keymaps.CompileSet(names, file.DeviceKeyboards)
	if err != nil {
		return loaded{}, err
	}
	cfg, err := file.Compositor(keymaps, font, s.report)
	if err != nil {
		return loaded{}, errors.Join(err, keymaps.Close())
	}
	return loaded{cfg: cfg, keymaps: keymaps, env: file.Env, autostart: file.Autostart, xwayland: file.Xwayland, zero: file.ZeroScaling, native: nativeOptions{input: file.Input, gpu: file.GPU, lid: file.Lid}, warnings: file.Warnings}, nil
}

func printHandoverInfo(path, runtime string, getenv func(string) string, out io.Writer) error {
	info := preflightInfo{Format: handover.Format, Holder: session.HolderProtocol}
	s, err := newSource(path, runtime, getenv, os.Stderr, report.Now(os.Stderr))
	if err != nil {
		return err
	}
	l, err := s.load(compositor.DefaultAccent)
	if err != nil {
		info.Config = err.Error()
	} else {
		for _, w := range l.warnings {
			info.Warnings = append(info.Warnings, w.Error())
		}
		if err := l.keymaps.Close(); err != nil {
			return err
		}
	}
	return json.NewEncoder(out).Encode(info)
}

func checkConfigFile(path, runtime string, getenv func(string) string) error {
	s, err := newSource(path, runtime, getenv, io.Discard, report.Now(os.Stderr))
	if err != nil {
		return err
	}
	l, err := s.load(compositor.DefaultAccent)
	if err != nil {
		return err
	}
	return errors.Join(errors.Join(l.warnings...), l.keymaps.Close())
}

type effectiveLayer struct {
	Source string `json:"source"`
	File   string `json:"file"`
}

type effectiveConfig struct {
	Layers []effectiveLayer   `json:"layers"`
	Keys   []config.KeySource `json:"keys"`
}

func printEffectiveConfig(path, runtime string, getenv func(string) string, out io.Writer) error {
	s, err := newSource(path, runtime, getenv, os.Stderr, report.Now(os.Stderr))
	if err != nil {
		return err
	}
	layers, err := s.read()
	if err != nil {
		return err
	}
	keys, err := config.Sources(layers...)
	if err != nil {
		return err
	}
	info := effectiveConfig{Keys: keys}
	for _, l := range layers {
		info.Layers = append(info.Layers, effectiveLayer{Source: l.Source, File: l.File})
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(info)
}

func exports(wayland, socket, xDisplay string) systemd.Environment {
	set := [][2]string{{"WAYLAND_DISPLAY", wayland}, {wmipc.SocketEnv, socket}}
	if xDisplay == "" {
		return systemd.Environment{Set: set, Unset: []string{"DISPLAY"}}
	}
	return systemd.Environment{Set: append(set, [2]string{"DISPLAY", xDisplay})}
}

func sessionVars(config [][2]string, exported systemd.Environment, getenv func(string) string) systemd.Environment {
	set := slices.Concat(config, exported.Set)
	if path := getenv("PATH"); path != "" && !slices.ContainsFunc(set, func(kv [2]string) bool { return kv[0] == "PATH" }) {
		set = append(set, [2]string{"PATH", path})
	}
	return systemd.Environment{Set: set, Unset: exported.Unset}
}

type reloader struct {
	source
	loading        sync.Mutex
	accent         render.Straight
	cursor         compositor.CursorConfig
	comp           *compositor.Compositor
	exit           func() error
	keymaps        xkb.Keymaps
	configureInput func(session.InputConfig) error
}

func (s *reloader) reload() func() error {
	s.loading.Lock()
	next, err := s.load(s.accent)
	s.loading.Unlock()
	return func() error { return s.apply(next, err) }
}

func (s *reloader) follow(accent render.Straight) bool {
	s.loading.Lock()
	defer s.loading.Unlock()
	if s.accent == accent {
		return false
	}
	s.accent = accent
	return true
}

func (s *reloader) apply(next loaded, err error) error {
	if err != nil {
		s.comp.ShowConfigProblems(compositor.ConfigProblems{Rejected: true, Messages: errorLines(err)})
		return err
	}
	next.cfg.Cursor = s.cursor
	if err := s.comp.Reconfigure(next.cfg); err != nil {
		err = errors.Join(err, next.keymaps.Close())
		s.comp.ShowConfigProblems(compositor.ConfigProblems{Rejected: true, Messages: errorLines(err)})
		return err
	}
	old := s.keymaps
	s.keymaps = next.keymaps
	err = errors.Join(old.Close(), s.configureInput(next.native.input))
	s.comp.ShowConfigProblems(compositor.ConfigProblems{Messages: errorLines(errors.Join(errors.Join(next.warnings...), err))})
	return err
}

func errorLines(err error) []string {
	if err == nil {
		return nil
	}
	return strings.Split(err.Error(), "\n")
}

func withEnv(env [][2]string, getenv func(string) string) func(string) string {
	return func(name string) string {
		if i := slices.IndexFunc(env, func(kv [2]string) bool { return kv[0] == name }); i >= 0 {
			return env[i][1]
		}
		return getenv(name)
	}
}

func cursorConfig(getenv func(string) string) (compositor.CursorConfig, error) {
	cfg := compositor.CursorConfig{Size: compositor.DefaultCursorSize}
	if v := getenv("XCURSOR_SIZE"); v != "" {
		size, err := strconv.Atoi(v)
		if err != nil || size <= 0 {
			return cfg, fmt.Errorf("XCURSOR_SIZE %q is not a positive integer", v)
		}
		cfg.Size = size
	}
	name := getenv("XCURSOR_THEME")
	if name == "" {
		name = "default"
	}
	theme, err := xcursor.Open(name, xcursor.SearchPath(getenv))
	if err != nil {
		fmt.Fprintf(os.Stderr, "lys-wm: %v; drawing the built-in arrow\n", err)
		return cfg, nil
	}
	cfg.Theme = theme
	return cfg, nil
}

func startCPUProfile(path string) (func() error, error) {
	if path == "" {
		return func() error { return nil }, nil
	}
	f, err := os.Create(path) //nolint:gosec // the path comes from the command line
	if err != nil {
		return nil, fmt.Errorf("create the CPU profile: %w", err)
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		return nil, errors.Join(fmt.Errorf("start the CPU profile: %w", err), f.Close())
	}
	return func() error {
		pprof.StopCPUProfile()
		return f.Close()
	}, nil
}

func openFrameTrace(path string, kind backendKind, renderer rendererKind, b backend.Backend, allocs bool, now func() time.Duration, report func(error)) (*frametrace.Recorder, error) {
	if path == "" {
		return nil, nil
	}
	r := b.Renderer()
	named, ok := r.(render.NamedDevice)
	if !ok {
		return nil, fmt.Errorf("frame trace: the %s renderer does not name its device", renderer)
	}
	h := frametrace.Header{Backend: kind.String(), Renderer: renderer.String(), Device: named.DeviceName(), Software: render.SoftwareDevice(named.DeviceName()), Vsync: kind == drmBackend, Allocs: allocs}
	sync, _ := r.(frametrace.Sync)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // the path comes from the command line
	if err != nil {
		return nil, fmt.Errorf("frame trace: create %s: %w", path, err)
	}
	return frametrace.Create(out, h, sync, frametrace.Clock{Now: now, Signal: kdrm.SyncFileSignalTime}, report)
}

func run(args []string) (err error) {
	var incoming *adoption
	committed := false
	leave := func(release func() error) {
		if incoming != nil && !committed {
			fmt.Fprintln(os.Stderr, "lys-wm:", err)
			os.Exit(1)
		}
		err = errors.Join(err, release())
	}
	flags := flag.NewFlagSet("lys-wm", flag.ContinueOnError)
	path := flags.String("config", "", "config file (default: $XDG_CONFIG_HOME/lys-wm/config.yaml)")
	runtime := flags.String("runtime", "", "runtime overrides merged over the config, which must exist when given (default: "+config.RuntimeFile+" beside the config file, when it exists)")
	withSystemd := flags.Bool("systemd", false, "export the session environment to D-Bus activation and the systemd user manager, and run "+systemd.Target+" while lys-wm runs")
	rendererName := flags.String("renderer", "", "vulkan, lavapipe or soft (default: $LYS_WM_RENDERER, else vulkan for the drm and nested backends, soft for headless; drm takes vulkan or lavapipe (Vulkan on the CPU, into buffers the card allocates, for a card without a Vulkan driver), nested and headless take vulkan or soft)")
	requested := flags.String("backend", "", "output and input backend: drm, nested or headless (default: nested when WAYLAND_DISPLAY is set, else drm)")
	framesPath := flags.String("frame-trace", "", "record every frame's timing to this file as JSON lines; see https://stubbedev.github.io/lys/wm/frame-pacing")
	frameAllocs := flags.Bool("frame-trace-allocs", false, "also record each frame's heap allocations in the frame trace, which stops the world twice per frame; see https://stubbedev.github.io/lys/wm/frame-pacing")
	cpuProfile := flags.String("cpu-profile", "", "write a Go CPU profile to this file while lys-wm runs")
	flags.Bool("holder", false, "run the compositor under a small process that holds the session, so that lys-wmctl upgrade can replace the compositor; see https://stubbedev.github.io/lys/wm/guide/upgrade")
	handoverFD := flags.Int("handover-fd", -1, "take over a running session from the lys-wm that started this process and passed this descriptor")
	handoverInfo := flags.Bool("handover-info", false, "print what this binary needs to take over a running session, the config's problems included, as JSON, and exit")
	swipes := flags.Bool("headless-swipes", false, "feed the headless backend's fake touchpad from stdin: lines of begin, swipe <dx> <dy>, end and move <dx> <dy>, for lys-wm-pace")
	headlessScanout := flags.Bool("headless-scanout", false, "let the headless backend scan out dmabufs it can import, on a primary plane when fullscreen and on overlay planes when windowed, for lys-wm-pace")
	checkConfig := flags.Bool("check-config", false, "load the config and its runtime overrides as a reload would, and exit without starting: nothing printed and status 0 when it would be accepted")
	effective := flags.Bool("effective-config", false, "print every key the config and its runtime overrides set, with the layer, file and line its value comes from, as JSON, and exit")
	defaultConfig := flags.Bool("default-config", false, "print the built-in config and exit")
	configSchema := flags.Bool("config-schema", false, "print the config's JSON schema and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	switch {
	case *defaultConfig:
		_, err := os.Stdout.Write(config.Default)
		return err
	case *configSchema:
		_, err := os.Stdout.Write(config.Schema())
		return err
	case *checkConfig:
		return checkConfigFile(*path, *runtime, os.Getenv)
	case *effective:
		return printEffectiveConfig(*path, *runtime, os.Getenv, os.Stdout)
	}
	if *handoverInfo {
		return printHandoverInfo(*path, *runtime, os.Getenv, os.Stdout)
	}
	spawner, err := spawn.Start()
	if err != nil {
		return err
	}
	defer leave(spawner.Close)
	stopProfile, err := startCPUProfile(*cpuProfile)
	if err != nil {
		return err
	}
	defer leave(func() error { return stopProfile() })
	kind, err := chooseBackend(*requested, os.Getenv("WAYLAND_DISPLAY"))
	if err != nil {
		return err
	}
	renderer, err := rendererFor(*rendererName, os.Getenv, kind)
	if err != nil {
		return err
	}
	dbg, err := parseDebug(os.Getenv("LYS_WM_DEBUG"))
	if err != nil {
		return err
	}
	var trace io.Writer
	if dbg.wire {
		trace = os.Stderr
	}
	started := time.Now()
	reports := report.Start(os.Stderr, func() time.Duration { return time.Since(started) })
	defer leave(reports.Close)
	src, err := newSource(*path, *runtime, os.Getenv, os.Stderr, reports.Report)
	if err != nil {
		return err
	}
	s := &reloader{source: src, accent: compositor.DefaultAccent}
	if *handoverFD >= 0 {
		unix.CloseOnExec(*handoverFD)
		if incoming, err = receiveHandover(*handoverFD); err != nil {
			return err
		}
	}
	first, err := s.load(s.accent)
	if err != nil {
		return err
	}
	s.keymaps = first.keymaps
	defer leave(func() error { return s.keymaps.Close() })
	if s.cursor, err = cursorConfig(withEnv(first.env, os.Getenv)); err != nil {
		return err
	}
	cfg := first.cfg
	cfg.Cursor = s.cursor
	cfg.Hooks.Reload = s.reload
	cfg.Hooks.ParseProp = config.ParseProp
	cfg.Hooks.Spawner = spawner
	cfg.Hooks.Notify = notify
	if incoming == nil {
		cfg.Splash = func() *splashframe.GreeterFrame {
			return greeterFrame(splashframe.GreeterFramePath, started, cfg.Report)
		}
	}
	for _, kv := range first.env {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return fmt.Errorf("set %s from the config: %w", kv[0], err)
		}
	}
	l, err := loop.New()
	if err != nil {
		return err
	}
	defer leave(func() error { return l.Close() })
	s.exit = func() error {
		l.Stop()
		return nil
	}
	hold, err := dialHolder(l)
	if err != nil {
		return err
	}
	cfg.Hooks.Exit = s.exit
	if _, err := l.AddSignals(func(sig os.Signal) error {
		if sig != syscall.SIGHUP {
			l.Stop()
			return nil
		}
		s.comp.ReloadConfig()
		return nil
	}, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP); err != nil {
		return err
	}
	first.native.holder = hold
	b, err := openBackend(kind, renderer, l, first.native, cfg.Report)
	if err != nil {
		return err
	}
	cfg.Hooks.SwitchVT, cfg.Hooks.Lid, s.configureInput = b.switchVT, b.lid, b.configureInput
	cfg.LidClosedAtStart = b.lidClosed
	cfg.Hooks.OpenFrameTrace = func(path string, now func() time.Duration) (*frametrace.Recorder, error) {
		return openFrameTrace(path, kind, renderer, b, *frameAllocs, now, cfg.Report)
	}
	defer leave(func() error { return b.Close() })
	frames, err := openFrameTrace(*framesPath, kind, renderer, b, *frameAllocs, l.Now, cfg.Report)
	if err != nil {
		return err
	}
	defer leave(func() error { return frames.Close() })
	var display *server.Display
	if incoming != nil {
		display, err = server.Adopt(l, server.Options{Now: time.Now, Trace: trace, Report: cfg.Report}, incoming.state.Compositor.Display, incoming.fds)
	} else {
		display, err = server.New(l, server.Options{Now: time.Now, RuntimeDir: os.Getenv("XDG_RUNTIME_DIR"), Trace: trace, Report: cfg.Report})
	}
	if err != nil {
		return err
	}
	if hold != nil {
		display.KeepHandoverJournal()
	}
	defer leave(func() error {
		if s.comp == nil {
			return display.Close()
		}
		s.comp.Leave()
		return errors.Join(display.Close(), s.comp.Close())
	})
	if b.native != nil {
		saver, err := powerprofile.Read(dbusx.SystemBusAddress(os.Getenv))
		if err != nil {
			cfg.Report(fmt.Errorf("%w; the outputs light as if no power saver were on until the profile is read", err))
		}
		cfg.PowerSaverAtStart = saver
	}
	if s.comp, err = compositor.New(l, display, b, cfg); err != nil {
		return err
	}
	s.comp.TraceFrames(frames)
	s.comp.ShowConfigProblems(compositor.ConfigProblems{Messages: errorLines(errors.Join(first.warnings...))})
	if *swipes {
		if err := readSwipes(l, b.Backend, os.Stdin); err != nil {
			return err
		}
	}
	if *headlessScanout {
		if err := allowHeadlessScanout(b.Backend); err != nil {
			return err
		}
	}
	socket, err := ipc.SocketPath(os.Getenv("XDG_RUNTIME_DIR"), display.Name())
	if err != nil {
		return err
	}
	var srv *ipc.Server
	if incoming != nil {
		var ln *os.File
		if ln, err = incoming.file(incoming.state.IPC, "ipc"); err == nil {
			srv, err = ipc.Adopt(l, ln, s.comp, cfg.Report)
		}
	} else {
		srv, err = ipc.Listen(l, socket, s.comp, cfg.Report)
	}
	if err != nil {
		return err
	}
	defer leave(func() error { return srv.Close() })
	s.comp.OnIPCEvents(srv)
	s.comp.OnStateChange(srv.Changed)
	if b.onPower != nil {
		b.onPower(s.comp.PowerChanged)
	}
	if b.native != nil {
		profiles, err := powerprofile.Watch(l, dbusx.SystemBusAddress(os.Getenv), s.comp.SetPowerSaver, cfg.Report)
		if err != nil {
			return err
		}
		defer leave(profiles.Close)
	}
	var xw *xwayland.Server
	if first.xwayland {
		opts := xwayland.Options{Binary: xwayland.Path(os.Getenv), Dir: "/tmp", Env: os.Environ(), Log: os.Stderr, Report: cfg.Report, Listener: s.comp, TransferTimeout: 30 * time.Second, IdleGrace: xwayland.IdleGrace, Spawner: spawner}
		opts.Tray = traysni.New(func(err error) { l.Hand("a tray icon's error", func() error { cfg.Report(err); return nil }) })
		if incoming != nil && incoming.state.X != nil {
			if xw, err = xwayland.Adopt(l, display, opts, *incoming.state.X, incoming.fds); err != nil {
				return fmt.Errorf("%w (or turn it off with xwayland.enabled: false)", err)
			}
		} else if started, listenErr := xwayland.Listen(l, display, opts); listenErr != nil {
			cfg.Report(fmt.Errorf("%w; running without X11 clients (or turn it off with xwayland.enabled: false)", listenErr))
		} else {
			xw = started
		}
	}
	if xw != nil {
		defer leave(func() error { return xw.Close() })
		s.comp.WatchSelection(xw.SelectionChanged)
		s.comp.SetDropTarget(xw)
		s.comp.WatchWorkArea(xw.WorkAreaChanged)
		if first.zero {
			if err := s.comp.ScaleXwayland(xw.IsClient); err != nil {
				return err
			}
		}
	}
	xDisplay := ""
	if xw != nil {
		xDisplay = xw.Display()
	}
	exported := exports(display.Name(), socket, xDisplay)
	for _, kv := range exported.Set {
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return fmt.Errorf("export %s: %w", kv[0], err)
		}
	}
	for _, name := range exported.Unset {
		if err := os.Unsetenv(name); err != nil {
			return fmt.Errorf("unset %s: %w", name, err)
		}
	}
	if *withSystemd {
		sess, startErr := systemd.Start(os.Getenv("DBUS_SESSION_BUS_ADDRESS"), sessionVars(first.env, exported, os.Getenv))
		if startErr != nil {
			cfg.Report(fmt.Errorf("start %s: %w", systemd.Target, startErr))
		} else {
			defer leave(func() error { return sess.Close() })
			s.comp.ScopeCommands(sess.Scope)
		}
	}
	listen := desktopListeners{accent: func(accent render.Straight) {
		if !s.follow(accent) {
			return
		}
		l.Hand("the desktop accent", func() error {
			s.comp.ReloadConfig()
			return nil
		})
	}}
	if b.native != nil {
		listen.sleep = b.native.desktop.follow
	}
	desktop := followDesktop(listen)
	defer leave(func() error {
		desktop.Close()
		return nil
	})
	u := &upgrader{loop: l, comp: s.comp, display: display, srv: srv, xw: xw, args: slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--handover-fd" || a == strconv.Itoa(*handoverFD) }), path: s.path, runtime: *runtime, holder: hold, spawner: spawner, opened: b}
	srv.OnUpgrade(u.start)
	if incoming == nil {
		for _, command := range first.autostart {
			if err := s.comp.Dispatch(wm.ExecAction{Command: command}); err != nil {
				cfg.Report(fmt.Errorf("autostart: %w", err))
			}
		}
	} else {
		a := &adopted{a: incoming, loop: l, comp: s.comp, xw: xw, srv: srv, holder: hold, binary: os.Args[0], committed: &committed, stop: func(cause error) {
			fmt.Fprintln(os.Stderr, "lys-wm:", cause)
			os.Exit(1)
		}}
		if err := a.begin(); err != nil {
			return fmt.Errorf("take over the session: %w", err)
		}
	}
	listening := display.Name()
	if xDisplay != "" {
		listening += " and X display " + xDisplay
	}
	fmt.Fprintf(os.Stderr, "lys-wm: listening on %s with the %s backend\n", listening, kind)
	gcpolicy.Apply(gcpolicy.Compositor)
	defer gpu.PinThread()()
	raised := raise(compositorThread, dbusx.SystemBusAddress(os.Getenv), l.Hand)
	restore := raised.Restore
	if err := gpu.CompileThrough(raised.Yield); err != nil {
		return errors.Join(err, restore())
	}
	if err := s.comp.BuildOffThread(); err != nil {
		return errors.Join(err, restore())
	}
	ran := l.Run()
	if errors.Is(ran, nested.ErrClosed) {
		ran = nil
	}
	return errors.Join(ran, restore())
}
