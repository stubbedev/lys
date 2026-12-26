// Command lys-wm-pace boots lys-wm with its frame trace on, drives every
// animation through a real client and the IPC socket, and reports how smoothly
// each one reached the screen.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

const (
	startTimeout = 15 * time.Second
	stopTimeout  = 5 * time.Second
	logTailBytes = 4096

	glibcTunables      = "GLIBC_TUNABLES"
	fixedMmapThreshold = "glibc.malloc.mmap_threshold=131072"
)

var backends = []string{"headless", "drm"}

func renderersOn(backend string) []string {
	if backend == "drm" {
		return []string{"vulkan", "lavapipe"}
	}
	return []string{"vulkan", "soft"}
}

type options struct {
	backend       string
	renderer      string
	compositor    string
	jsonPath      string
	cpuProfile    string
	only          []string
	rounds        int
	gate          bool
	writeBaseline string
	allowSoftware bool
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("lys-wm-pace", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.backend, "backend", "headless", "headless, on a simulated 60 Hz clock, or drm, which takes the display and needs a text console: "+strings.Join(backends, ", "))
	flags.StringVar(&o.renderer, "renderer", "vulkan", "vulkan or soft on the headless backend, vulkan or lavapipe on drm")
	flags.StringVar(&o.compositor, "compositor", "", "the lys-wm binary (default: next to this one, else on PATH)")
	flags.StringVar(&o.jsonPath, "json", "", "write the report with every frame to this file as JSON")
	flags.StringVar(&o.cpuProfile, "cpu-profile", "", "write a Go CPU profile of lys-wm to this file")
	flags.IntVar(&o.rounds, "rounds", 10, "how many times to play each animation")
	flags.BoolVar(&o.gate, "gate", false, "fail when a step's per-frame counts exceed the checked-in baseline")
	flags.StringVar(&o.writeBaseline, "write-baseline", "", "write limits for this renderer and class of device, derived from this run, into the baseline file at this path")
	flags.BoolVar(&o.allowSoftware, "allow-software", false, "accept a software rasteriser, for relative numbers only")
	only := flags.String("scenarios", "", "comma-separated scenarios to run (default: all): "+strings.Join(scenarioNames(), ", "))
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if !slices.Contains(backends, o.backend) {
		return options{}, fmt.Errorf("unknown backend %q (available: %s)", o.backend, strings.Join(backends, ", "))
	}
	if available := renderersOn(o.backend); !slices.Contains(available, o.renderer) {
		return options{}, fmt.Errorf("the %s backend takes no renderer %q (available: %s)", o.backend, o.renderer, strings.Join(available, ", "))
	}
	if o.rounds < 1 {
		return options{}, fmt.Errorf("-rounds %d: needs at least one round", o.rounds)
	}
	if (o.gate || o.writeBaseline != "") && o.rounds < gateRounds {
		return options{}, fmt.Errorf("-rounds %d: a limit needs at least %d rounds, for growth to repeat", o.rounds, gateRounds)
	}
	if *only != "" {
		o.only = strings.Split(*only, ",")
		for _, name := range o.only {
			if !slices.Contains(scenarioNames(), name) {
				return options{}, fmt.Errorf("unknown scenario %q (available: %s)", name, strings.Join(scenarioNames(), ", "))
			}
		}
	}
	return o, nil
}

func refuseLiveSession(getenv func(string) string) error {
	for _, name := range []string{wldisplay.Env, xdisplay.Env} {
		if v := getenv(name); v != "" {
			return fmt.Errorf("-backend drm would take the display from the session at %s=%s: run it from a text console with no compositor running", name, v)
		}
	}
	if t := getenv(logind.SessionTypeEnv); t == "wayland" || t == "x11" {
		return fmt.Errorf("-backend drm would take the display from this %s session: run it from a text console with no compositor running", t)
	}
	return nil
}

func compositorPath(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}
	if self, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(self), wmipc.Program)
		if _, err := os.Stat(sibling); err == nil {
			return sibling, nil
		}
	}
	path, err := exec.LookPath(wmipc.Program)
	if err != nil {
		return "", fmt.Errorf("find lys-wm (pass -compositor): %w", err)
	}
	return path, nil
}

func softwareRefusal(o options, h frametrace.Header) error {
	if !h.Software || o.allowSoftware {
		return nil
	}
	return fmt.Errorf("no real GPU: lys-wm -backend %s -renderer %s is rendering on %q, a software rasteriser, whose numbers say nothing about hardware. "+
		"Check that a render node in /dev/dri is present and that this user may open it, and that VK_DRIVER_FILES, __EGL_VENDOR_LIBRARY_DIRS and LIBGL_ALWAYS_SOFTWARE do not point at a software driver; "+
		"pass -allow-software for relative numbers only", h.Backend, h.Renderer, h.Device)
}

func allocsRefusal(path string, h frametrace.Header) error {
	if err := h.AllocationCounts(); err != nil {
		return fmt.Errorf("the frame trace %s: allocs_per_frame and the harness budgets need a compositor that records allocation counts with -frame-trace-allocs: %w", path, err)
	}
	return nil
}

type compositor struct {
	cmd     *exec.Cmd
	exited  chan error
	logPath string
	swipes  io.Writer
	socket  string
	display string
	trace   string
	scanout bool
}

func tail(path string) string {
	f, err := os.Open(path) //nolint:gosec // our own log, in our own temp dir
	if err != nil {
		return fmt.Sprintf("(no log: %v)", err)
	}
	defer func() { _ = f.Close() }()
	if st, err := f.Stat(); err == nil && st.Size() > logTailBytes {
		if _, err := f.Seek(-logTailBytes, io.SeekEnd); err != nil {
			return fmt.Sprintf("(log unreadable: %v)", err)
		}
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return fmt.Sprintf("(log unreadable: %v)", err)
	}
	return string(data)
}

func childEnv(environ []string, run string) []string {
	tunables := []string{fixedMmapThreshold}
	env := slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		name, value, _ := strings.Cut(kv, "=")
		if name == glibcTunables && value != "" {
			tunables = []string{value, fixedMmapThreshold}
		}
		return slices.Contains([]string{wldisplay.Env, xdisplay.Env, xdg.RuntimeDirEnv, xdg.StateHomeEnv, xdg.CacheHomeEnv, glibcTunables}, name)
	})
	return append(env, xdg.RuntimeDirEnv+"="+run, xdg.StateHomeEnv+"="+filepath.Join(run, "state"), xdg.CacheHomeEnv+"="+filepath.Join(run, "cache"), glibcTunables+"="+strings.Join(tunables, ":"))
}

func startCompositor(o options, binary, run string) (*compositor, error) {
	config := filepath.Join(run, configfile.Main)
	if err := os.WriteFile(config, []byte(paceConfig), 0o600); err != nil {
		return nil, fmt.Errorf("write the config: %w", err)
	}
	c := &compositor{logPath: filepath.Join(run, "lys-wm.log"), trace: filepath.Join(run, "trace.jsonl"), exited: make(chan error, 1)}
	logFile, err := os.Create(c.logPath)
	if err != nil {
		return nil, fmt.Errorf("create the compositor log: %w", err)
	}
	defer func() { _ = logFile.Close() }()
	args := []string{"-backend", o.backend, "-renderer", o.renderer, "-config", config, "-frame-trace", c.trace, "-frame-trace-allocs"}
	if o.backend == "headless" {
		args = append(args, "-headless-swipes")
		if !o.allowSoftware && o.renderer != "soft" {
			args, c.scanout = append(args, "-headless-scanout"), true
		}
	}
	if o.cpuProfile != "" {
		args = append(args, "-cpu-profile", o.cpuProfile)
	}
	c.cmd = exec.Command(binary, args...) //nolint:gosec // the binary is what the user asked to measure
	c.cmd.Env = childEnv(os.Environ(), run)
	c.cmd.Stdout, c.cmd.Stderr = logFile, logFile
	if o.backend == "headless" {
		if c.swipes, err = c.cmd.StdinPipe(); err != nil {
			return nil, fmt.Errorf("make the fake touchpad's pipe: %w", err)
		}
	}
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
	if err := c.cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", binary, err)
	}
	go func() { c.exited <- c.cmd.Wait() }()
	deadline := time.After(startTimeout)
	for {
		matches, err := filepath.Glob(filepath.Join(run, "wayland-*"))
		if err != nil {
			return c, fmt.Errorf("list the compositor's socket: %w", err)
		}
		if i := slices.IndexFunc(matches, func(m string) bool { return !strings.HasSuffix(m, ".lock") }); i >= 0 {
			c.display = filepath.Base(matches[i])
			if c.socket, err = ipc.SocketPath(run, c.display); err != nil {
				return c, err
			}
			if accepting(matches[i]) && accepting(c.socket) {
				return c, nil
			}
		}
		select {
		case err := <-c.exited:
			c.exited <- err
			return c, fmt.Errorf("lys-wm -backend %s -renderer %s did not start (%w). If it found no GPU, check that /dev/dri holds a render node this user may open and that a driver for it is installed. Its log:\n%s", o.backend, o.renderer, err, tail(c.logPath))
		case <-deadline:
			return c, fmt.Errorf("lys-wm -backend %s -renderer %s accepted no connection on its sockets in %v. Its log:\n%s", o.backend, o.renderer, startTimeout, tail(c.logPath))
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func accepting(socket string) bool {
	conn, err := net.DialTimeout("unix", socket, startTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func (c *compositor) exit() error {
	if c.socket == "" {
		return c.terminate()
	}
	if err := wmclient.New(c.socket).Dispatch(context.Background(), "exit"); err != nil {
		return errors.Join(fmt.Errorf("ask lys-wm to exit: %w", err), c.terminate())
	}
	return c.awaitExit()
}

func (c *compositor) terminate() error {
	err := c.cmd.Process.Signal(syscall.SIGTERM)
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.Join(fmt.Errorf("stop lys-wm: %w", err), c.awaitExit())
	}
	return c.awaitExit()
}

func (c *compositor) awaitExit() error {
	select {
	case err := <-c.exited:
		c.exited <- err
		if err != nil {
			return fmt.Errorf("lys-wm ended with %w. Its log:\n%s", err, tail(c.logPath))
		}
		return nil
	case <-time.After(stopTimeout):
	}
	if err := c.cmd.Process.Kill(); err != nil {
		return fmt.Errorf("kill lys-wm: %w", err)
	}
	err := <-c.exited
	c.exited <- err
	return fmt.Errorf("lys-wm did not exit within %v and was killed (%w). Its log:\n%s", stopTimeout, err, tail(c.logPath))
}

func rssKiB(pid int) int64 {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		panic(fatal{fmt.Errorf("read the compositor's status: %w", err)})
	}
	for line := range strings.Lines(string(data)) {
		if rest, ok := strings.CutPrefix(line, "VmRSS:"); ok {
			fields := strings.Fields(rest)
			kib, err := strconv.ParseInt(fields[0], 10, 64)
			if err != nil {
				panic(fatal{fmt.Errorf("read the compositor's resident size from %q: %w", line, err)})
			}
			return kib
		}
	}
	panic(fatal{errors.New("the compositor's status has no VmRSS")})
}

func readHeader(path string) (frametrace.Header, error) {
	f, err := os.Open(path) //nolint:gosec // our own trace, in our own temp dir
	if err != nil {
		return frametrace.Header{}, fmt.Errorf("open the frame trace: %w", err)
	}
	defer func() { _ = f.Close() }()
	var h frametrace.Header
	if err := json.NewDecoder(f).Decode(&h); err != nil {
		return frametrace.Header{}, fmt.Errorf("read the frame trace header: %w", err)
	}
	return h, nil
}

func readTrace(path string) (frametrace.Header, []frametrace.Frame, error) {
	f, err := os.Open(path) //nolint:gosec // our own trace, in our own temp dir
	if err != nil {
		return frametrace.Header{}, nil, fmt.Errorf("open the frame trace: %w", err)
	}
	defer func() { _ = f.Close() }()
	return frametrace.Read(f)
}

type fatal struct{ err error }

type tb struct {
	testing.TB
	cleanups []func()
}

func (*tb) Helper() {}

func (*tb) Fatal(args ...any) {
	panic(fatal{errors.New(fmt.Sprint(args...))})
}

func (*tb) Fatalf(format string, args ...any) {
	panic(fatal{fmt.Errorf(format, args...)})
}

func (t *tb) Cleanup(f func()) {
	t.cleanups = append(t.cleanups, f)
}

func (t *tb) cleanup() {
	for _, f := range slices.Backward(t.cleanups) {
		f()
	}
}

type measured struct {
	marks  []mark
	growth []rssGrowth
}

func drive(o options, c *compositor, run string, out io.Writer) (m measured, err error) {
	t := &tb{}
	defer t.cleanup()
	defer func() {
		if p := recover(); p != nil {
			f, ok := p.(fatal)
			if !ok {
				panic(p)
			}
			err = f.err
		}
	}()
	s := &session{client: testclient.Connect(t, filepath.Join(run, c.display)), wm: wmclient.New(c.socket), runtime: filepath.Join(run, configfile.Runtime), now: loop.Monotonic, swipes: c.swipes, rss: func() int64 { return rssKiB(c.cmd.Process.Pid) }}
	for i := range scenarios {
		sc := &scenarios[i]
		if len(o.only) > 0 && !slices.Contains(o.only, sc.name) {
			continue
		}
		if sc.scansOut && !c.scanout {
			fmt.Fprintf(out, "not measured: %s needs planes to scan out on, which -backend headless fakes only on a real GPU, without -allow-software\n", sc.name)
			continue
		}
		if sc.fakeInput && c.swipes == nil {
			fmt.Fprintf(out, "not measured: %s needs fingers on a touchpad that -backend %s cannot fake; measure it with -backend headless\n", sc.name, o.backend)
			continue
		}
		s.run(sc, o.rounds)
	}
	return measured{s.marks, s.growth}, nil
}

func measure(o options, stdout io.Writer, getenv func(string) string) error {
	if o.backend == "drm" {
		if err := refuseLiveSession(getenv); err != nil {
			return err
		}
	}
	binary, err := compositorPath(o.compositor)
	if err != nil {
		return err
	}
	run, err := os.MkdirTemp("", "lys-wm-pace-")
	if err != nil {
		return fmt.Errorf("make a runtime dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(run) }()
	c, err := startCompositor(o, binary, run)
	if err != nil {
		if c != nil {
			_ = c.terminate()
		}
		return err
	}
	h, err := readHeader(c.trace)
	if err == nil {
		err = errors.Join(softwareRefusal(o, h), allocsRefusal(c.trace, h))
	}
	if err != nil {
		_ = c.exit()
		return err
	}
	m, driveErr := drive(o, c, run, stdout)
	if driveErr != nil {
		driveErr = fmt.Errorf("drive the animations: %w. The compositor's log:\n%s", driveErr, tail(c.logPath))
	}
	if err := errors.Join(driveErr, c.exit()); err != nil {
		return err
	}
	h, frames, err := readTrace(c.trace)
	if err != nil {
		return err
	}
	if err := allocsRefusal(c.trace, h); err != nil {
		return err
	}
	r := buildReport(h, o.rounds, m, frames)
	if err := r.write(stdout); err != nil {
		return err
	}
	if o.jsonPath != "" {
		if err := r.save(o.jsonPath); err != nil {
			return err
		}
	}
	if o.writeBaseline != "" {
		if err := updateBaseline(o.writeBaseline, &r); err != nil {
			return err
		}
	}
	if !o.gate {
		return nil
	}
	return checkBaseline(checkedInBaseline, &r)
}

func main() {
	o, err := parseOptions(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		err = measure(o, os.Stdout, os.Getenv)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "lys-wm-pace:", err)
		os.Exit(1)
	}
}
