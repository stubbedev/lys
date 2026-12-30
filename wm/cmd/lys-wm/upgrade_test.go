package main

import (
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/wm/internal/handover"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/looptest"
	cel "github.com/stubbedev/lys/wm/internal/protocol/client/extforeigntoplevellist"
	csl "github.com/stubbedev/lys/wm/internal/protocol/client/extsessionlock"
	csc "github.com/stubbedev/lys/wm/internal/protocol/client/securitycontext"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	cxdg "github.com/stubbedev/lys/wm/internal/protocol/client/xdgshell"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/session"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

func buildLysWM(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), wmipc.Program)
	goBuild(t, "-o", out, ".")
	return out
}

func goBuild(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("go", append([]string{"build"}, args...)...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build lys-wm: %v\n%s", err, b)
	}
}

type running struct {
	t           *testing.T
	cmd         *exec.Cmd
	binary      string
	runtime     string
	socket      string
	waylandPath string
	logs        *os.File
	exited      chan error
}

func startProcess(t *testing.T, binary, config string, extra ...string) *running {
	t.Helper()
	return startBare(t, binary, config, append([]string{"--holder"}, extra...)...)
}

func startBare(t *testing.T, binary, config string, extra ...string) *running {
	t.Helper()
	return launch(t, binary, noXwayland+config, extra...)
}

func startWithXwayland(t *testing.T, binary, config string) *running {
	t.Helper()
	testenv.Require(t, xwayland.Path(os.Getenv))
	return launch(t, binary, config, "--holder")
}

func launch(t *testing.T, binary, config string, extra ...string) *running {
	t.Helper()
	wltest.Headless(t)
	testenv.XKBCompiler(t)
	dir := testenv.SocketDir(t)
	runtime := filepath.Join(dir, "runtime")
	if err := os.Mkdir(runtime, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	logs, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, append([]string{"--backend", "headless", "--config", path}, extra...)...)
	cmd.Stderr, cmd.Stdout = logs, logs
	env := os.Environ()
	cmd.Env = append(slicesWithout(env, wldisplay.Env, wmipc.SocketEnv, xdg.RuntimeDirEnv), xdg.RuntimeDirEnv+"="+runtime)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &running{t: t, cmd: cmd, binary: binary, runtime: runtime, logs: logs, exited: make(chan error, 1)}
	go func() { s.exited <- cmd.Wait() }()
	t.Cleanup(func() {
		defer func() { _ = logs.Close() }()
		defer func() {
			if t.Failed() {
				t.Log(s.log())
			}
		}()
		if err := unix.Kill(-cmd.Process.Pid, unix.SIGKILL); err != nil && !errors.Is(err, unix.ESRCH) {
			t.Errorf("kill the process group %d: %v", cmd.Process.Pid, err)
		}
		s.reap()
	})
	waittest.UntilSlow(t, func() bool {
		socket, ok := answeringSocket(runtime)
		s.socket = socket
		return ok
	}, "lys-wm to answer on its IPC socket")
	s.waylandPath = s.waylandSocket()
	return s
}

func (s *running) reap() {
	s.t.Helper()
	var left []sessionProcess
	reaped := false
	defer func() {
		if reaped {
			return
		}
		for _, p := range left {
			_ = unix.Kill(p.pid, unix.SIGKILL)
		}
		s.t.Logf("processes of the session outlived it: %+v", left)
	}()
	var err error
	waittest.Until(s.t, func() bool {
		left, err = s.processes()
		return err != nil || len(left) == 0
	}, "the processes of the session to exit")
	reaped = true
	if err != nil {
		s.t.Error(err)
	}
}

type sessionProcess struct {
	pid    int
	parent int
	group  int
	exe    string
	args   []string
}

func (s *running) processes() ([]sessionProcess, error) {
	entries, err := os.ReadDir(kernfs.Proc)
	if err != nil {
		return nil, fmt.Errorf("list the processes: %w", err)
	}
	var out []sessionProcess
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(kernfs.Proc + "/" + e.Name() + "/stat")
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ESRCH) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read the state of process %d: %w", pid, err)
		}
		end := strings.LastIndexByte(string(stat), ')')
		if end < 0 {
			return nil, fmt.Errorf("process %d has the state %q", pid, stat)
		}
		fields := strings.Fields(string(stat[end+1:]))
		if len(fields) < 3 {
			return nil, fmt.Errorf("process %d has the state %q", pid, stat)
		}
		if fields[0] == "Z" {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("process %d has the parent %q: %w", pid, fields[1], err)
		}
		group, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, fmt.Errorf("process %d has the group %q: %w", pid, fields[2], err)
		}
		exe, err := os.Readlink(filepathProcExe(pid))
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, fmt.Errorf("read the binary of process %d: %w", pid, err)
		}
		if group != s.cmd.Process.Pid && exe != s.binary {
			continue
		}
		cmdline, err := os.ReadFile(kernfs.Proc + "/" + e.Name() + "/cmdline")
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, unix.ESRCH) {
			return nil, fmt.Errorf("read the command line of process %d: %w", pid, err)
		}
		out = append(out, sessionProcess{pid: pid, parent: parent, group: group, exe: exe, args: strings.Split(strings.TrimSuffix(string(cmdline), "\x00"), "\x00")})
	}
	return out, nil
}

func slicesWithout(env []string, names ...string) []string {
	var out []string
outer:
	for _, kv := range env {
		for _, n := range names {
			if strings.HasPrefix(kv, n+"=") {
				continue outer
			}
		}
		out = append(out, kv)
	}
	return out
}

func (s *running) log() string {
	b, err := os.ReadFile(s.logs.Name())
	if err != nil {
		return err.Error()
	}
	return string(b)
}

func (s *running) waylandSocket() string {
	matches, err := filepath.Glob(filepath.Join(s.runtime, "wayland-*"))
	if err != nil {
		s.t.Fatal(err)
	}
	for _, m := range matches {
		if !strings.HasSuffix(m, ".lock") {
			return m
		}
	}
	s.t.Fatalf("no Wayland socket in %s", s.runtime)
	return ""
}

func (s *running) client() *wmclient.Client { return wmclient.New(s.socket) }

func (s *running) windows() []wmipc.WindowDetails {
	s.t.Helper()
	windows, err := s.client().WindowDetails(s.t.Context())
	if err != nil {
		s.t.Fatalf("query the windows: %v\n%s", err, s.log())
	}
	return windows
}

func stable(ws []wmipc.WindowDetails) []wmipc.WindowDetails {
	out := make([]wmipc.WindowDetails, len(ws))
	for i, w := range ws {
		w.Icon = nil
		out[i] = w
	}
	return out
}

func TestUpgradeKeepsClientsWindowsAndLayout(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	a := c.Window("first", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the first window on screen", a.Shown)
	c.Sync()
	b := c.Window("second", testclient.Fill(0, 0xff, 0))
	c.DispatchUntil("the second window on screen", b.Shown)
	c.Sync()
	if err := s.client().Dispatch(t.Context(), "workspace 3"); err != nil {
		t.Fatal(err)
	}
	third := c.Window("third", testclient.Fill(0, 0, 0xff))
	c.DispatchUntil("the third window on screen", third.Shown)
	c.Sync()
	before := stable(s.windows())
	if len(before) != 3 {
		t.Fatalf("%d windows before the upgrade: %+v", len(before), before)
	}

	next := buildCopy(t, binary)
	result, err := s.upgrade(next)
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	if result.Binary != next || result.PID == s.cmd.Process.Pid || result.Windows != 3 || result.Clients != 1 {
		t.Fatalf("upgrade result %+v", result)
	}
	target, err := os.Readlink(filepathProcExe(result.PID))
	if err != nil {
		t.Fatal(err)
	}
	if target != next {
		t.Fatalf("the new compositor runs %s, want %s", target, next)
	}
	after := stable(s.windows())
	if len(after) != len(before) {
		t.Fatalf("windows after the upgrade: %+v; before: %+v\n%s", after, before, s.log())
	}
	for i := range before {
		if before[i].ID != after[i].ID || before[i].Workspace != after[i].Workspace || before[i].Rect != after[i].Rect || before[i].Title != after[i].Title || before[i].Focused != after[i].Focused {
			t.Errorf("window %d changed: %+v, was %+v", i, after[i], before[i])
		}
	}

	if err := third.Redraw(); err != nil {
		t.Fatal(err)
	}
	frames := third.Frames
	c.DispatchUntil("a frame from the new compositor", func() bool { return third.Frames > frames })
}

func buildCopy(t *testing.T, binary string) string {
	t.Helper()
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(t.TempDir(), "lys-wm-next")
	fdtest.WriteExecutable(t, next, data)
	return next
}

func filepathProcExe(pid int) string {
	return kernfs.Proc + "/" + strconv.Itoa(pid) + "/exe"
}

func (s *running) upgrade(binary string) (wmipc.UpgradeResult, error) {
	return s.client().Upgrade(s.t.Context(), wmipc.UpgradeParams{Binary: binary})
}

func script(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-lys-wm")
	fdtest.WriteExecutable(t, path, []byte("#!"+shellPath(t)+"\n"+body))
	return path
}

func shellPath(t *testing.T) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

func startedSpawner(t *testing.T) *spawn.Spawner {
	t.Helper()
	s, err := spawn.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func TestAPreflightThatDoesNotEndIsKilledAndSaysSo(t *testing.T) {
	const overdue = "still running after"
	spawner := startedSpawner(t)
	for _, tc := range []struct {
		name, script string
		limit        time.Duration
		status       string
		overdue      bool
	}{
		{"a binary that never answers", "exec sleep 1000", 50 * time.Millisecond, "SIGKILL", true},
		{"a binary that fails", "exit 3", time.Hour, "exit status 3", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sh := shellPath(t)
			p, err := spawner.Spawn(spawn.Command{Path: sh, Args: []string{sh, "-c", tc.script}, Env: os.Environ()})
			if err != nil {
				t.Fatal(err)
			}
			err = waitWithin(p, tc.limit)
			if err == nil || !strings.Contains(err.Error(), tc.status) || strings.Contains(err.Error(), overdue) != tc.overdue {
				t.Errorf("waitWithin = %v, want %s, overdue %t", err, tc.status, tc.overdue)
			}
		})
	}
}

func TestStderrThatCannotBeReadIsSaidWithWhatWasRead(t *testing.T) {
	for _, tc := range []struct {
		name string
		open func(t *testing.T) *os.File
		want string
	}{
		{"read to its end", func(t *testing.T) *os.File { return stderrOf(t, "no GPU\n") }, "no GPU"},
		{"unreadable", func(t *testing.T) *os.File {
			f := stderrOf(t, "no GPU\n")
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			return f
		}, os.ErrClosed.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := &tail{closed: make(chan struct{})}
			logs.follow(tc.open(t))
			if got := logs.settled(); !strings.Contains(got, tc.want) {
				t.Errorf("the tail holds %q, want %q", got, tc.want)
			}
		})
	}
}

func stderrOf(t *testing.T, content string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stderr")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestAFailedUpgradeLeavesTheSessionRunningAndSaysWhy(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	w := c.Window("kept", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()
	before := stable(s.windows())

	info := answersHandoverInfo()
	cases := map[string]struct {
		binary, want string
		refused      bool
	}{
		"no such file":            {binary: filepath.Join(t.TempDir(), "absent"), want: "does not answer"},
		"not a lys-wm":            {binary: script(t, "echo hello\n"), want: "not a handover description"},
		"another format":          {binary: script(t, `echo '{"format":999}'`+"\n"), want: "format 999", refused: true},
		"another holder protocol": {binary: script(t, fmt.Sprintf(`echo '{"format":%d,"holder_protocol":999}'`+"\n", handover.Format)), want: "holder protocol 999", refused: true},
		"rejects the config":      {binary: script(t, fmt.Sprintf(`echo '{"format":%d,"holder_protocol":%d,"config_error":"c.yaml:1: nope"}'`+"\n", handover.Format, session.HolderProtocol)), want: "c.yaml:1: nope"},
		"exits at once":           {binary: script(t, info+"echo it broke >&2\nexit 3\n"), want: "it broke"},
		"crashes mid restore":     {binary: script(t, info+"echo reading >&2\ncat <&4 >/dev/null &\nsleep 0.1\nulimit -c 0\nkill -SEGV $$\n"), want: "did not take over"},
	}
	for name, tc := range cases {
		result, err := s.upgrade(tc.binary)
		switch {
		case tc.refused && (err != nil || !strings.Contains(result.Refused, tc.want)):
			t.Errorf("%s: refused %q, %v; want a refusal saying %q", name, result.Refused, err, tc.want)
		case !tc.refused && (err == nil || result.Refused != "" || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: refused %q, %v; want a failure saying %q", name, result.Refused, err, tc.want)
		}
		after := stable(s.windows())
		if len(after) != len(before) || after[0].ID != before[0].ID || after[0].Rect != before[0].Rect {
			t.Fatalf("%s: windows %+v, were %+v\n%s", name, after, before, s.log())
		}
		frames := w.Frames
		if err := w.Redraw(); err != nil {
			t.Fatal(err)
		}
		c.DispatchUntil(name+": a frame from the old compositor", func() bool { return w.Frames > frames })
	}

	next := buildCopy(t, binary)
	if _, err := s.upgrade(next); err != nil {
		t.Fatalf("an upgrade after the failures: %v\n%s", err, s.log())
	}
}

func TestUpgradeTwiceThenTheSessionEndsCleanly(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	w := c.Window("kept", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()
	before := stable(s.windows())
	var last wmipc.UpgradeResult
	for i := range 2 {
		next := buildCopy(t, binary)
		result, err := s.upgrade(next)
		if err != nil {
			t.Fatalf("upgrade %d: %v\n%s", i, err, s.log())
		}
		if result.PID == last.PID {
			t.Fatalf("upgrade %d stayed on pid %d", i, result.PID)
		}
		last = result
		after := stable(s.windows())
		if len(after) != 1 || after[0].ID != before[0].ID || after[0].Rect != before[0].Rect {
			t.Fatalf("upgrade %d: windows %+v, were %+v\n%s", i, after, before, s.log())
		}
		frames := w.Frames
		if err := w.Redraw(); err != nil {
			t.Fatal(err)
		}
		c.DispatchUntil("a frame", func() bool { return w.Frames > frames })
	}
	s.end()
}

func (s *running) end() {
	s.t.Helper()
	if err := s.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		s.t.Fatal(err)
	}
	if err := waittest.For(s.t, s.exited, "the session to end"); err != nil {
		s.t.Fatalf("the session ended with %v\n%s", err, s.log())
	}
	if _, err := os.Stat(s.waylandPath); !errors.Is(err, os.ErrNotExist) {
		s.t.Fatalf("the Wayland socket outlived the session: %v", err)
	}
	if _, err := os.Stat(s.socket); !errors.Is(err, os.ErrNotExist) {
		s.t.Fatalf("the IPC socket outlived the session: %v", err)
	}
	left, err := s.processes()
	if err != nil {
		s.t.Fatal(err)
	}
	if len(left) != 0 {
		s.t.Fatalf("processes of the session outlived it: %+v", left)
	}
}

type listWatcher struct {
	seen   map[*cel.ExtForeignToplevelHandleV1]string
	closed int
}

func (e *listWatcher) Toplevel(_ *cel.ExtForeignToplevelListV1, h *cel.ExtForeignToplevelHandleV1) (cel.ExtForeignToplevelHandleV1Handler, error) {
	e.seen[h] = ""
	return e, nil
}
func (e *listWatcher) Finished(*cel.ExtForeignToplevelListV1) error { return nil }
func (e *listWatcher) Closed(*cel.ExtForeignToplevelHandleV1) error {
	e.closed++
	return nil
}
func (e *listWatcher) Done(*cel.ExtForeignToplevelHandleV1) error { return nil }
func (e *listWatcher) Title(h *cel.ExtForeignToplevelHandleV1, title string) error {
	e.seen[h] = title
	return nil
}
func (e *listWatcher) AppID(*cel.ExtForeignToplevelHandleV1, string) error      { return nil }
func (e *listWatcher) Identifier(*cel.ExtForeignToplevelHandleV1, string) error { return nil }

func (e *listWatcher) titles() map[string]int {
	out := map[string]int{}
	for _, t := range e.seen {
		out[t]++
	}
	return out
}

func TestUpgradeKeepsEveryRoleAClientHolds(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	seat, in := c.Seat()
	clipboard := c.Clipboard(seat)
	source := c.DataSource(map[string]string{mediatype.Text: "copied"})
	w := c.Window("main", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()
	if err := errors.Join(clipboard.Device.SetSelection(source.Data, 0), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("the clipboard on offer", func() bool { return clipboard.Selection != nil })
	bar := c.Layer(testclient.LayerSpec{Anchor: cwlr.ZwlrLayerSurfaceV1AnchorTop | cwlr.ZwlrLayerSurfaceV1AnchorLeft | cwlr.ZwlrLayerSurfaceV1AnchorRight, Size: image.Pt(0, 30), ExclusiveZone: 30}, testclient.Fill(0, 0xff, 0))
	c.DispatchUntil("the bar on screen", bar.Shown)
	c.Sync()
	menu := c.Popup(w, testclient.Placement{Size: image.Pt(40, 30), Anchor: image.Rect(10, 10, 11, 11), Edge: cxdg.XdgPositionerAnchorBottomRight, Gravity: cxdg.XdgPositionerGravityBottomRight}, nil, testclient.Fill(0x80, 0x80, 0x80))
	c.DispatchUntil("the menu on screen", menu.Shown)
	c.Sync()
	child := c.Surface()
	sub, err := c.Subcompositor.GetSubsurface(child, w.Surface)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(sub.SetPosition(5, 5), sub.SetDesync(), child.Attach(c.Buffer(image.Pt(20, 20), 0, testclient.Fill(0, 0, 0xff)), 0, 0), child.DamageBuffer(0, 0, 20, 20), child.Commit(), w.Surface.Commit(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	region, err := c.Compositor.CreateRegion()
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(region.Add(0, 0, 10, 10), w.Surface.SetOpaqueRegion(region), region.Destroy(), w.Surface.Commit()); err != nil {
		t.Fatal(err)
	}
	watcher := testclient.Connect(t, s.waylandSocket())
	list := &listWatcher{seen: map[*cel.ExtForeignToplevelHandleV1]string{}}
	manager, err := cel.NewExtForeignToplevelListV1(watcher.Display, 1, list)
	if err != nil {
		t.Fatal(err)
	}
	watcher.Bind(manager)
	watcher.DispatchUntil("the watcher to see the window", func() bool { return list.titles()["main"] == 1 })
	before := stable(s.windows())
	stream, err := s.client().Watch(t.Context(), wmipc.EventOpen)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	result, err := s.upgrade(buildCopy(t, binary))
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	if result.Clients != 2 || result.Windows != 1 {
		t.Fatalf("result %+v", result)
	}
	after := stable(s.windows())
	if len(after) != 1 || after[0].ID != before[0].ID || after[0].Rect != before[0].Rect {
		t.Fatalf("windows %+v, were %+v\n%s", after, before, s.log())
	}
	c.DispatchUntil("the menu to close", func() bool { return menu.Dismissed })
	if err := menu.Destroy(); err != nil {
		t.Fatal(err)
	}
	watcher.DispatchUntil("the watcher to see the old handle close and a new one", func() bool {
		return list.closed == 1 && list.titles()["main"] == 2
	})
	frames := w.Frames
	if err := w.Redraw(); err != nil {
		t.Fatal(err)
	}
	c.DispatchUntil("a frame", func() bool { return w.Frames > frames })
	if err := errors.Join(child.Attach(c.Buffer(image.Pt(20, 20), 0, testclient.Fill(0, 0xff, 0xff)), 0, 0), child.DamageBuffer(0, 0, 20, 20), child.Commit(), bar.Redraw(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	c.Sync()
	if slices.Contains(source.Log, "cancelled") {
		t.Fatalf("the clipboard source was cancelled by the upgrade: %v", source.Log)
	}
	if clipboard.Device == nil || in == nil {
		t.Fatal("the seat objects went away")
	}
	if err := s.client().Dispatch(t.Context(), "workspace 2"); err != nil {
		t.Fatal(err)
	}
	opened := c.Window("after", testclient.Fill(0, 0xff, 0))
	c.DispatchUntil("a new window on screen", opened.Shown)
	c.Sync()
	if ws := stable(s.windows()); len(ws) != 2 {
		t.Fatalf("after a new window: %+v", ws)
	}
	if _, err := stream.Next(); err != nil {
		t.Fatalf("the watch stream across the upgrade: %v", err)
	}
}

func TestUpgradeIsRefusedWhileASandboxListenerIsOpen(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	dir := testenv.SocketDir(t)
	listen, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(unix.Bind(listen, &unix.SockaddrUnix{Name: filepath.Join(dir, "sandbox")}), unix.Listen(listen, 1)); err != nil {
		t.Fatal(err)
	}
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	mgr, err := csc.NewWpSecurityContextManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(mgr)
	ctx, err := mgr.CreateListener(listen, pipe[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(ctx.SetAppID("sandboxed.app"), ctx.Commit(), ctx.Destroy(), c.Display.Flush()); err != nil {
		t.Fatal(err)
	}
	c.Sync()
	result, err := s.upgrade(buildCopy(t, binary))
	if err != nil || !strings.HasPrefix(result.Refused, "refused, nothing changed") || !strings.Contains(result.Refused, "sandboxed.app") {
		t.Fatalf("an upgrade with a sandbox open: refused %q, %v", result.Refused, err)
	}
}

func TestUpgradeIsRefusedWhileTheSessionIsLocked(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	mgr, err := csl.NewExtSessionLockManagerV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(mgr)
	locked := false
	if _, err := mgr.Lock(lockEvents{&locked}); err != nil {
		t.Fatal(err)
	}
	c.Sync()
	result, err := s.upgrade(buildCopy(t, binary))
	if err != nil || !strings.HasPrefix(result.Refused, "refused, nothing changed") {
		t.Fatalf("an upgrade while locked: refused %q, %v", result.Refused, err)
	}
}

type lockEvents struct{ locked *bool }

func (l lockEvents) Locked(*csl.ExtSessionLockV1) error {
	*l.locked = true
	return nil
}
func (lockEvents) Finished(*csl.ExtSessionLockV1) error { return nil }

func TestUpgradeKeepsAWindowOfDMABUFs(t *testing.T) {
	testenv.VulkanDMABUFs(t)
	binary := buildLysWM(t)
	s := startProcess(t, binary, "", "--renderer", "vulkan")
	c := testclient.Connect(t, s.waylandSocket())
	w := c.WindowWith("gpu", testclient.Fill(0xff, 0, 0), nil)
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()
	w.Stop()
	show := func(what string, b *testclient.DMABUF) {
		t.Helper()
		if err := errors.Join(w.Surface.Attach(b.WL, 0, 0), w.Surface.DamageBuffer(0, 0, int32(w.Size.X), int32(w.Size.Y)), w.Surface.Commit(), c.Display.Flush()); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		c.Sync()
	}
	first := c.DMABUF(w.Size, testclient.Fill(0xff, 0, 0))
	show("the first buffer", first)
	before := stable(s.windows())

	if _, err := s.upgrade(buildCopy(t, binary)); err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	if after := stable(s.windows()); len(after) != 1 || after[0].ID != before[0].ID || after[0].Rect != before[0].Rect {
		t.Fatalf("windows %+v, were %+v\n%s", after, before, s.log())
	}
	show("a buffer after the upgrade", c.DMABUF(w.Size, testclient.Fill(0, 0xff, 0)))
	c.DispatchUntil("the new compositor to release the buffer the old one held", func() bool { return first.Released })
}

func TestWithoutTheSwitchNoHolderRunsAndUpgradeSaysHowToTurnItOn(t *testing.T) {
	binary := buildLysWM(t)
	s := startBare(t, binary, "")
	tasks, err := filepath.Glob(kernfs.Proc + "/" + strconv.Itoa(s.cmd.Process.Pid) + "/task/*/children")
	if err != nil || len(tasks) == 0 {
		t.Fatalf("the process's tasks: %v, %v", tasks, err)
	}
	for _, task := range tasks {
		data, err := os.ReadFile(task)
		if err != nil {
			t.Fatal(err)
		}
		for child := range strings.FieldsSeq(string(data)) {
			environ, err := os.ReadFile(kernfs.Proc + "/" + child + "/environ")
			if err != nil {
				t.Fatalf("the environment of child %s: %v", child, err)
			}
			if slices.ContainsFunc(strings.Split(string(environ), "\x00"), func(kv string) bool { return strings.HasPrefix(kv, holderEnv+"=") }) {
				t.Fatalf("lys-wm without --holder started worker %s: it is a holder", child)
			}
		}
	}
	c := testclient.Connect(t, s.waylandSocket())
	w := c.Window("kept", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()
	result, err := s.upgrade(buildCopy(t, binary))
	if err != nil || !strings.HasPrefix(result.Refused, "refused, nothing changed") || !strings.Contains(result.Refused, "--holder") {
		t.Fatalf("an upgrade without a holder: refused %q, %v", result.Refused, err)
	}
	if ws := s.windows(); len(ws) != 1 {
		t.Fatalf("windows after the refusal: %+v", ws)
	}
}

func TestOnlyTheSwitchStartsAHolder(t *testing.T) {
	none := func(string) string { return "" }
	for args, want := range map[string]bool{
		"":                            false,
		"--systemd":                   false,
		"--backend headless":          false,
		"--holder":                    true,
		"--systemd --holder":          true,
		"--holder --check-config":     false,
		"--holder --handover-info":    false,
		"--holder --effective-config": false,
	} {
		if got := holds(strings.Fields(args), none); got != want {
			t.Errorf("%q: holds %t, want %t", args, got, want)
		}
	}
	inside := func(name string) string {
		if name == holderEnv {
			return "3"
		}
		return ""
	}
	if holds([]string{"--holder"}, inside) {
		t.Error("the worker a holder started became a holder too")
	}
}

func TestUpgradeKeepsWindowsWhoseObjectsAreNumberedOutOfOrder(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	spare := make([]*cw.WlRegion, 40)
	for i := range spare {
		region, err := c.Compositor.CreateRegion()
		if err != nil {
			t.Fatal(err)
		}
		spare[i] = region
	}
	first := c.WindowWith("first", testclient.Fill(0xff, 0, 0), func(w *testclient.Window) error {
		w.Stop()
		return nil
	})
	c.DispatchUntil("the first window's only frame", first.Shown)
	for _, region := range spare {
		if err := region.Destroy(); err != nil {
			t.Fatal(err)
		}
	}
	c.Sync()
	for {
		probe, err := c.Compositor.CreateRegion()
		if err != nil {
			t.Fatal(err)
		}
		if probe.Base().ID() < first.Surface.Base().ID() {
			if err := probe.Destroy(); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	c.Sync()
	second := c.Window("second", testclient.Fill(0, 0xff, 0))
	c.DispatchUntil("the second window on screen", second.Shown)
	c.Sync()
	if second.Surface.Base().ID() >= first.Surface.Base().ID() {
		t.Fatalf("the later window's surface is %d, the first's %d; the test needs them out of order", second.Surface.Base().ID(), first.Surface.Base().ID())
	}
	before := stable(s.windows())
	if _, err := s.upgrade(buildCopy(t, binary)); err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	after := stable(s.windows())
	if len(after) != len(before) {
		t.Fatalf("windows %+v, were %+v", after, before)
	}
	for i := range before {
		if before[i].ID != after[i].ID || before[i].Title != after[i].Title || before[i].Rect != after[i].Rect {
			t.Errorf("window %d is %+v, was %+v", i, after[i], before[i])
		}
	}
	opened := c.Window("third", testclient.Fill(0, 0, 0xff))
	c.DispatchUntil("a new window on screen", opened.Shown)
	c.Sync()
	for _, w := range s.windows() {
		if w.Title == "third" && w.ID <= before[len(before)-1].ID {
			t.Errorf("a new window took the used id %d", w.ID)
		}
	}
}

func TestUpgradeSurvivesAClientLeavingWhileTheNewBinaryStarts(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	stays := testclient.Connect(t, s.waylandSocket())
	kept := stays.Window("stays", testclient.Fill(0xff, 0, 0))
	stays.DispatchUntil("the kept window on screen", kept.Shown)
	stays.Sync()
	leaves := testclient.Connect(t, s.waylandSocket())
	gone := leaves.Window("leaves", testclient.Fill(0, 0xff, 0))
	leaves.DispatchUntil("the other window on screen", gone.Shown)
	leaves.Sync()
	gate := t.TempDir()
	next := buildCopy(t, binary)
	wrapper := script(t, `case "$1" in --handover-info) exec `+next+` "$@";; esac
touch `+gate+`/started
while [ ! -e `+gate+`/go ]; do sleep 0.01; done
exec `+next+` "$@"
`)
	done := make(chan error, 1)
	go func() {
		_, err := s.upgrade(wrapper)
		done <- err
	}()
	waittest.UntilSlow(t, func() bool {
		_, err := os.Stat(filepath.Join(gate, "started"))
		return err == nil
	}, "the new binary's wrapper to start")
	if err := leaves.Display.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gate, "go"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	ws := s.windows()
	if len(ws) != 1 || ws[0].Title != "stays" {
		t.Fatalf("windows %+v\n%s", ws, s.log())
	}
	frames := kept.Frames
	if err := kept.Redraw(); err != nil {
		t.Fatal(err)
	}
	stays.DispatchUntil("a frame", func() bool { return kept.Frames > frames })
}

func TestANewBinaryFailingAfterItAdoptedLeavesTheSocketsInPlace(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	w := c.Window("kept", testclient.Fill(0xff, 0, 0))
	c.DispatchUntil("the window on screen", w.Shown)
	c.Sync()
	next := buildCopy(t, binary)
	wrapper := script(t, `case "$1" in --handover-info) exec `+next+` "$@";; esac
XDG_RUNTIME_DIR= exec `+next+` "$@"
`)
	if _, err := s.upgrade(wrapper); err == nil || !strings.Contains(err.Error(), "keeps running") {
		t.Fatalf("a binary that fails after adopting the display: %v\n%s", err, s.log())
	}
	later := testclient.Connect(t, s.waylandPath)
	opened := later.Window("later", testclient.Fill(0, 0xff, 0))
	later.DispatchUntil("the window of a client that connects after the failure on screen", opened.Shown)
	later.Sync()
	if ws := s.windows(); len(ws) != 2 {
		t.Fatalf("windows %+v", ws)
	}
	if _, err := s.upgrade(next); err != nil {
		t.Fatalf("an upgrade after the failure: %v\n%s", err, s.log())
	}
}

func TestUpgradeUnderClientChurn(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	stays := testclient.Connect(t, s.waylandSocket())
	kept := stays.Window("stays", testclient.Fill(0xff, 0, 0))
	stays.DispatchUntil("the kept window on screen", kept.Shown)
	stays.Sync()
	for round := range 6 {
		churn := make([]*testclient.Client, 6)
		for i := range churn {
			churn[i] = testclient.Connect(t, s.waylandSocket())
			w := churn[i].Window("churn", testclient.Fill(0, 0xff, 0))
			churn[i].DispatchUntil("a churn window on screen", w.Shown)
		}
		done := make(chan error, 1)
		next := buildCopy(t, binary)
		go func() {
			_, err := s.upgrade(next)
			done <- err
		}()
		for i, c := range churn {
			if i%2 == 0 {
				if err := c.Display.Close(); err != nil {
					t.Fatal(err)
				}
			}
			time.Sleep(time.Duration(round*i) * time.Millisecond)
		}
		if err := <-done; err != nil && !strings.Contains(err.Error(), "keeps running") {
			t.Fatalf("round %d: %v\n%s", round, err, s.log())
		}
		frames := kept.Frames
		if err := kept.Redraw(); err != nil {
			t.Fatalf("round %d: %v\n%s", round, err, s.log())
		}
		stays.DispatchUntil("a frame", func() bool { return kept.Frames > frames })
		for i, c := range churn {
			if i%2 != 0 {
				if err := c.Display.Close(); err != nil {
					t.Fatal(err)
				}
			}
		}
		stays.Sync()
	}
}

func TestALateExitNoticeLeavesTheConnectionOnTheReusedNumberAlone(t *testing.T) {
	old, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(old[1])
	number := old[0]
	peer := &handoverPeer{fd: number}
	peer.close()
	next, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(next[1])
	if next[0] != number {
		if err := unix.Dup3(next[0], number, unix.O_CLOEXEC); err != nil {
			t.Fatal(err)
		}
		defer unix.Close(next[0])
	}
	defer unix.Close(number)
	peer.shutdown()
	if _, err := unix.Write(next[1], []byte{1}); err != nil {
		t.Fatalf("the notice shut down whatever took the number: %v", err)
	}
	if _, err := unix.Write(number, []byte{1}); err != nil {
		t.Fatalf("the notice shut down whatever took the number: %v", err)
	}
}

func TestAFailedUpgradeNeverClosesTheNextConnection(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	fake := script(t, answersHandoverInfo()+"exit 3\n")
	for i := range 10 {
		if _, err := s.upgrade(fake); err == nil {
			t.Fatal("a binary that exits at once took over")
		}
		for range 20 {
			if _, err := s.client().Windows(t.Context()); err != nil {
				t.Fatalf("round %d: the session did not answer right after the failed upgrade: %v\n%s", i, err, s.log())
			}
		}
	}
}

func TestASessionEndsCleanlyAfterAFailedUpgrade(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	if _, err := s.upgrade(script(t, answersHandoverInfo()+"exit 3\n")); err == nil {
		t.Fatal("a binary that exits at once took over")
	}
	if _, err := s.client().Windows(t.Context()); err != nil {
		t.Fatalf("the session did not answer after the failed upgrade: %v\n%s", err, s.log())
	}
	s.end()
}

func TestAFailedHandoverResumesOnlyOnceTheHolderReportsTheExit(t *testing.T) {
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	child := exec.Command(shellPath(t), "-c", "read line")
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := unix.Close(pair[1]); err != nil {
		t.Fatal(err)
	}
	var resumed []error
	end := &handoverEnd{resume: func(err error) { resumed = append(resumed, err) }}
	logs := &tail{closed: make(chan struct{})}
	close(logs.closed)
	u := &upgrader{loop: l}
	u.drive(successor{binary: "fake-lys-wm", pid: child.Process.Pid, peer: &handoverPeer{fd: pair[0]}, logs: logs, end: end}, &handoverState{}, &handover.FDs{})
	if err := child.Wait(); err == nil {
		t.Fatal("the failed handover left the new process running")
	}
	looptest.RunUntil(t, l, "the failed handover to reach the loop", func() bool { return end.failed })
	if len(resumed) != 0 {
		t.Fatalf("the session resumed before the holder reported the exit: %v", resumed)
	}
	end.exit()
	if len(resumed) != 1 || resumed[0] == nil || !strings.Contains(resumed[0].Error(), "fake-lys-wm did not take over") {
		t.Fatalf("resumed with %v, want once with why fake-lys-wm did not take over", resumed)
	}
}

type absentXListener struct{ xwayland.Listener }

func TestAFailedAckPutsTheSurvivingLysWMBackInTheXDisplayLock(t *testing.T) {
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	d, err := server.New(l, server.Options{Now: time.Now, RuntimeDir: testenv.SocketDir(t), Report: func(err error) { t.Error(err) }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := d.Close(); err != nil {
			t.Error(err)
		}
	})
	spawner := startedSpawner(t)
	dir := testenv.SocketDir(t)
	xw, err := xwayland.Listen(l, d, xwayland.Options{Binary: shellPath(t), Dir: dir, Log: io.Discard, Report: func(err error) { t.Error(err) }, Listener: absentXListener{}, TransferTimeout: time.Second, IdleGrace: xwayland.IdleGrace, Spawner: spawner})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := xw.Close(); err != nil {
			t.Error(err)
		}
	})
	lock := filepath.Join(dir, xw.Display().LockName())
	lockOf := func(pid int) string { return fmt.Sprintf("%10d\n", pid) }

	child := exec.Command(shellPath(t), "-c", "read line")
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer stdin.Close()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	adopter := make(chan error, 1)
	go func() {
		defer func() { _ = unix.Close(pair[1]) }()
		var commit string
		if _, err := handover.Receive(pair[1], &handoverState{}); err != nil {
			adopter <- fmt.Errorf("receive the state: %w", err)
			return
		}
		if err := handover.Send(pair[1], stateReady, nil); err != nil {
			adopter <- fmt.Errorf("send ready: %w", err)
			return
		}
		if _, err := handover.Receive(pair[1], &commit); err != nil || commit != stateCommit {
			adopter <- fmt.Errorf("receive the commit: %q, %w", commit, err)
			return
		}
		tmp := lock + "-adopter"
		if err := os.WriteFile(tmp, []byte(lockOf(child.Process.Pid)), 0o444); err != nil {
			adopter <- err
			return
		}
		adopter <- os.Rename(tmp, lock)
	}()

	var resumed []error
	u := &upgrader{loop: l, xw: xw}
	end := u.handoverEnd(func(err error) { resumed = append(resumed, err) })
	logs := &tail{closed: make(chan struct{})}
	close(logs.closed)
	u.drive(successor{binary: "fake-lys-wm", pid: child.Process.Pid, peer: &handoverPeer{fd: pair[0]}, logs: logs, end: end}, &handoverState{}, &handover.FDs{})
	if err := <-adopter; err != nil {
		t.Fatalf("the fake new lys-wm: %v", err)
	}
	if err := child.Wait(); err == nil {
		t.Fatal("the failed handover left the new process running")
	}
	looptest.RunUntil(t, l, "the failed handover to reach the loop", func() bool { return end.failed })
	if data, err := os.ReadFile(lock); err != nil || string(data) != lockOf(child.Process.Pid) {
		t.Fatalf("before the holder reported the exit the lock reads %q, %v, want the new lys-wm's pid left alone", data, err)
	}
	end.exit()
	if len(resumed) != 1 || resumed[0] == nil || !strings.Contains(resumed[0].Error(), "fake-lys-wm did not take over") {
		t.Fatalf("resumed with %v, want once with why fake-lys-wm did not take over", resumed)
	}
	if data, err := os.ReadFile(lock); err != nil || string(data) != lockOf(os.Getpid()) {
		t.Fatalf("after the failed handover the X display lock reads %q, %v, want this lys-wm's pid %d", data, err, os.Getpid())
	}
}

func TestAHandoverEndResumesOnceBothTheFailureAndTheExitAreIn(t *testing.T) {
	cause := errors.New("it answered nothing")
	for name, order := range map[string][]string{
		"the failure first": {"fail", "exit"},
		"the exit first":    {"exit", "fail"},
		"only the failure":  {"fail"},
		"only the exit":     {"exit"},
	} {
		t.Run(name, func(t *testing.T) {
			var resumed []error
			end := &handoverEnd{resume: func(err error) { resumed = append(resumed, err) }}
			for _, step := range order {
				if len(resumed) != 0 {
					t.Fatalf("resumed before %s", step)
				}
				if step == "fail" {
					end.fail(cause)
				} else {
					end.exit()
				}
			}
			want := 0
			if len(order) == 2 {
				want = 1
			}
			if len(resumed) != want || (want == 1 && !errors.Is(resumed[0], cause)) {
				t.Fatalf("resumed %v, want %d resume with %v", resumed, want, cause)
			}
		})
	}
}

func answersHandoverInfo() string {
	return fmt.Sprintf(`case "$1" in --handover-info) echo '{"format":%d,"holder_protocol":%d}'; exit 0;; esac`+"\n", handover.Format, session.HolderProtocol)
}

type planeHolder struct {
	owed   bool
	parked bool
}

func (c *planeHolder) Busy() string {
	if c.owed {
		return "a buffer waits for a display plane to retire it"
	}
	return ""
}

func (c *planeHolder) Park() { c.parked = true }

type flippingCard struct {
	flipping, parked bool
	parkedInFlight   bool
	retire           func()
}

func (d *flippingCard) Flipping() string {
	if d.flipping {
		return "output DP-1 has a flip on its way"
	}
	return ""
}

func (d *flippingCard) Park() error {
	d.parkedInFlight = d.parkedInFlight || d.flipping
	d.parked = true
	return nil
}

func (d *flippingCard) readEvents() {
	if d.parked || !d.flipping {
		return
	}
	d.flipping = false
	d.retire()
}

func TestAnUpgradeStartedDuringAFlipWaitsForItThenParks(t *testing.T) {
	comp := &planeHolder{owed: true}
	card := &flippingCard{flipping: true, retire: func() { comp.owed = false }}
	steps := int(quiesceLimit / quiesceStep)
	for step := range steps {
		why, err := quiet(comp, []displayDevice{card})
		if err != nil {
			t.Fatal(err)
		}
		if why == "" {
			break
		}
		if step == steps-1 {
			t.Fatalf("the handover still waits after %v: %s", quiesceLimit, why)
		}
		card.readEvents()
	}
	if !comp.parked || !card.parked || card.parkedInFlight || comp.owed {
		t.Fatalf("compositor parked %v, card parked %v, parked with a flip in flight %v, a buffer owed %v", comp.parked, card.parked, card.parkedInFlight, comp.owed)
	}
}

func TestUpgradeToTheFileTheSessionRunsChangesNothing(t *testing.T) {
	built := buildLysWM(t)
	for name, start := range map[string]func(t *testing.T, binary, config string, extra ...string) *running{
		"with a holder":    startProcess,
		"without a holder": startBare,
	} {
		binary := buildCopy(t, built)
		link := filepath.Join(t.TempDir(), wmipc.Program)
		if err := os.Symlink(binary, link); err != nil {
			t.Fatal(err)
		}
		s := start(t, binary, "")
		c := testclient.Connect(t, s.waylandSocket())
		w := c.Window("kept", testclient.Fill(0xff, 0, 0))
		c.DispatchUntil(name+": the window on screen", w.Shown)
		c.Sync()
		before := stable(s.windows())
		var pids []int
		for _, target := range []string{binary, link} {
			result, err := s.upgrade(target)
			if err != nil {
				t.Fatalf("%s: an upgrade to %s, which it runs: %v\n%s", name, target, err, s.log())
			}
			if !result.Unchanged || result.Binary != target || result.Windows != 1 || result.Clients != 1 {
				t.Fatalf("%s: an upgrade to %s, which it runs: %+v", name, target, result)
			}
			exe, err := os.Readlink(filepathProcExe(result.PID))
			if err != nil || exe != binary {
				t.Fatalf("%s: pid %d runs %q, %v; want %s", name, result.PID, exe, err, binary)
			}
			pids = append(pids, result.PID)
		}
		if pids[0] != pids[1] {
			t.Fatalf("%s: answered from pids %v", name, pids)
		}
		if after := stable(s.windows()); len(after) != 1 || after[0].ID != before[0].ID || after[0].Rect != before[0].Rect {
			t.Fatalf("%s: windows %+v, were %+v", name, after, before)
		}
		frames := w.Frames
		if err := w.Redraw(); err != nil {
			t.Fatal(err)
		}
		c.DispatchUntil(name+": a frame from the same compositor", func() bool { return w.Frames > frames })
	}
}

func (s *running) noticeUpgrade(binary string) (wmipc.UpgradeResult, error) {
	return s.client().Upgrade(s.t.Context(), wmipc.UpgradeParams{Binary: binary, Notice: true})
}

func TestAFailedUpgradeShowsOnScreenOnlyWhenAskedUntilTheSessionRunsTheBinary(t *testing.T) {
	binary := buildLysWM(t)
	s := startProcess(t, binary, "")
	c := testclient.Connect(t, s.waylandSocket())
	red := [3]byte{0xb0, 0x20, 0x20}
	top, second := image.Pt(5, 5), image.Pt(5, 30)
	shows := func(p image.Point, want bool) func() bool {
		return func() bool { return (pixelAt(t, c, p) == red) == want }
	}
	background := pixelAt(t, c, top)
	if background == red {
		t.Fatalf("the screen starts red at %v", top)
	}
	broken := script(t, answersHandoverInfo()+"echo it broke >&2\nexit 3\n")

	if _, err := s.upgrade(broken); err == nil || !strings.Contains(err.Error(), "it broke") {
		t.Fatalf("an upgrade to a binary that exits: %v", err)
	}
	c.Sync()
	if got := pixelAt(t, c, top); got != background {
		t.Fatalf("a failed upgrade without a notice changed the screen at %v to %v", top, got)
	}

	if _, err := s.noticeUpgrade(broken); err == nil || !strings.Contains(err.Error(), "it broke") {
		t.Fatalf("an upgrade with a notice to a binary that exits: %v", err)
	}
	waittest.Until(t, shows(top, true), "the notice's first line")
	waittest.Until(t, shows(second, true), "the notice's reason under it")

	if _, err := s.upgrade(binary); err != nil {
		t.Fatalf("an upgrade without a notice to the running binary: %v", err)
	}
	c.Sync()
	if pixelAt(t, c, top) != red {
		t.Fatal("an upgrade without a notice cleared the notice")
	}

	result, err := s.noticeUpgrade(binary)
	if err != nil || !result.Unchanged {
		t.Fatalf("an upgrade with a notice to the running binary: %+v, %v", result, err)
	}
	waittest.Until(t, shows(top, false), "the notice to go once the session runs the binary asked for")
}
