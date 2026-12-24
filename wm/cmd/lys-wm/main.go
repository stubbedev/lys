// Command lys-wm is a pure-Go tiling Wayland compositor.
package main

import (
	"encoding/json"
	"errors"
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
	"time"

	"github.com/stubbedev/lys/desktop/configfile"
	kdrm "github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/inter"
	gtext "github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/backend/nested"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/config"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/handover"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/report"
	"github.com/stubbedev/lys/wm/internal/session"
	"github.com/stubbedev/lys/wm/internal/systemd"
	"github.com/stubbedev/lys/wm/internal/xkb"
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

var headlessMode = backend.Mode{Size: image.Pt(1920, 1080), RefreshMHz: wmipc.DefaultRefreshMHz, Preferred: true}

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

func (r *startup) openedBackend() (opened, error) {
	if r.kind == drmBackend {
		opts := r.first.native
		opts.renderer = drmRenderer(r.renderer)
		n, err := openNative(r.l, os.Getenv, opts, r.cfg.Report)
		if err != nil {
			return opened{}, err
		}
		return opened{Backend: n, switchVT: n.switchVT, configureInput: n.input.Reconfigure, lid: n.lidPolicy(), lidClosed: n.lidClosed, onPower: n.onPower, native: n}, nil
	}
	b, err := openOther(r.kind, r.renderer, r.l, r.cfg.Report)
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
		host, err := wldisplay.Socket(os.Getenv)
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
	dir, ok := xdg.Env(getenv).ConfigDir(wmipc.Program)
	if !ok {
		return "", errors.New("neither XDG_CONFIG_HOME nor HOME is an absolute path; pass --config")
	}
	return filepath.Join(dir, configfile.Main), nil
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

type configFiles struct {
	config, runtime string
}

func newSource(files configFiles, getenv func(string) string, notices io.Writer, report func(error)) (source, error) {
	s := source{path: files.config, explicit: files.config != "", runtime: files.runtime, runtimeExplicit: files.runtime != "", keymaps: xkb.NewCompiler(getenv), getenv: getenv, notices: notices, report: report}
	if !s.explicit {
		var err error
		if s.path, err = configPath(getenv); err != nil {
			return source{}, err
		}
	}
	if !s.runtimeExplicit {
		s.runtime = filepath.Join(filepath.Dir(s.path), configfile.Runtime)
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

func printHandoverInfo(files configFiles, getenv func(string) string, out io.Writer) error {
	info := preflightInfo{Format: handover.Format, Holder: session.HolderProtocol}
	s, err := newSource(files, getenv, os.Stderr, report.Now(os.Stderr))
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

func checkConfigFile(files configFiles, getenv func(string) string) error {
	s, err := newSource(files, getenv, io.Discard, report.Now(os.Stderr))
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

func printEffectiveConfig(files configFiles, getenv func(string) string, out io.Writer) error {
	s, err := newSource(files, getenv, os.Stderr, report.Now(os.Stderr))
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
	set := [][2]string{{wldisplay.Env, wayland}, {wmipc.SocketEnv, socket}}
	if xDisplay == "" {
		return systemd.Environment{Set: set, Unset: []string{xdisplay.Env}}
	}
	return systemd.Environment{Set: append(set, [2]string{xdisplay.Env, xDisplay})}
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
	if v := getenv(xcursor.SizeEnv); v != "" {
		size, err := strconv.Atoi(v)
		if err != nil || size <= 0 {
			return cfg, fmt.Errorf("XCURSOR_SIZE %q is not a positive integer", v)
		}
		cfg.Size = size
	}
	name := getenv(xcursor.ThemeEnv)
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

func (r *startup) openFrameTrace(path string, now func() time.Duration) (*frametrace.Recorder, error) {
	if path == "" {
		return nil, nil
	}
	rend := r.b.Renderer()
	named, ok := rend.(render.NamedDevice)
	if !ok {
		return nil, fmt.Errorf("frame trace: the %s renderer does not name its device", r.renderer)
	}
	h := frametrace.Header{Backend: r.kind.String(), Renderer: r.renderer.String(), Device: named.DeviceName(), Software: render.SoftwareDevice(named.DeviceName()), Vsync: r.kind == drmBackend, Allocs: r.opts.frameAllocs}
	sync, _ := rend.(frametrace.Sync)
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600) //nolint:gosec // the path comes from the command line
	if err != nil {
		return nil, fmt.Errorf("frame trace: create %s: %w", path, err)
	}
	return frametrace.Create(out, h, frametrace.Env{Sync: sync, Clock: frametrace.Clock{Now: now, Signal: kdrm.SyncFileSignalTime}, Process: frametrace.Self(), Report: r.cfg.Report})
}
