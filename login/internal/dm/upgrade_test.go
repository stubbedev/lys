package dm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/sockdir"
	"github.com/stubbedev/lys/lib/userdb"
	"github.com/stubbedev/lys/lib/userdb/userdbtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/login/cursorrecord"
	"github.com/stubbedev/lys/login/dmsocket"
	"github.com/stubbedev/lys/login/internal/auth"
	"github.com/stubbedev/lys/login/internal/greeteroptions"
	"github.com/stubbedev/lys/login/internal/keyboard"
	"github.com/stubbedev/lys/login/internal/keyboard/keyboardtest"
	"github.com/stubbedev/lys/login/program"
)

const (
	fakeDirEnv         = "LYS_FAKE_DIR"
	fakeRuntimeEnv     = "LYS_FAKE_RUNTIME"
	fakeGenerationEnv  = "LYS_FAKE_GENERATION"
	fakeBreakEnv       = "LYS_FAKE_BREAK_RESUME"
	fakePanicEnv       = "LYS_FAKE_PANIC_RESUME"
	fakeRootOnlyEnv    = "LYS_FAKE_ROOT_ONLY"
	fakeNoLoginEnv     = "LYS_FAKE_NO_LOGIN"
	fakeGreeterFailEnv = "LYS_FAKE_GREETER_FAILS"
	fakeGreeterSlowEnv = "LYS_FAKE_GREETER_CLOSES_AFTER_START"
	fakeLoginOrder     = "login-order"
	fakeGreeterClosed  = "greeter-closed"
	fakeUserDBEnv      = "LYS_FAKE_USERDB"
	fakeGreeterUser    = "lys-fake-greeter"
	fakeDaemonMode     = "fake-daemon"
	burstSize          = 3000
)

func runFakeMode() (int, bool) {
	if os.Getenv(fakeDirEnv) == "" || len(os.Args) < 2 {
		return 0, false
	}
	switch os.Args[1] {
	case fakeDaemonMode, ResumeMode:
		return fakeDaemon(), true
	case "worker":
		if os.Args[2] == "greeter" {
			return fakeGreeterWorker(), true
		}
		return fakeLongSessionWorker(), true
	}
	return 0, false
}

func appendLine(name, line string) {
	appendTo(filepath.Join(os.Getenv(fakeDirEnv), name), line)
}

type fileCard struct{ f *os.File }

func (c fileCard) FD() int           { return int(c.f.Fd()) }
func (c fileCard) DropMaster() error { return nil }
func (c fileCard) Close() error      { return c.f.Close() }

func (fileCard) SetClientCap(uint64, uint64) error { return nil }
func (fileCard) Planes() ([]uint32, error)         { return nil, nil }
func (fileCard) Plane(id uint32) (drm.Plane, error) {
	return drm.Plane{}, fmt.Errorf("no plane %d on a plain file", id)
}

func (fileCard) Properties(id, _ uint32) (map[string]drm.Property, error) {
	return nil, fmt.Errorf("no object %d on a plain file", id)
}

func (fileCard) PropertyInfo(id uint32) (drm.PropertyInfo, error) {
	return drm.PropertyInfo{}, fmt.Errorf("no property %d on a plain file", id)
}

func fakeConsole(dir string) console {
	return console{
		activate: func(int) error {
			appendLine("activations", "vt")
			return nil
		},
		showText: func(_ int, on bool) error {
			appendLine("console-modes", strconv.FormatBool(on))
			return nil
		},
		say: func(int, string) error {
			appendLine("console-modes", "say")
			return nil
		},
		fbcon: &framebufferConsole{
			endDeferral: func(int, func(time.Duration) <-chan time.Time) (bool, error) { return false, nil },
			unbind: func() ([]string, error) {
				appendLine("console-modes", "unbind")
				return []string{"vtcon1"}, nil
			},
			bind: func(entries []string) error {
				appendLine("console-modes", "bind "+strings.Join(entries, " "))
				return nil
			},
		},
		clearX:   func(uint32) ([]xdisplay.Number, error) { return nil, nil },
		clock:    systemClock,
		warnings: newWarningLogger(os.Stderr, os.Getenv(journalStreamEnv)),
		cards: &heldCards{
			glob: filepath.Join(dir, "card[0-9]*"),
			open: func(path string) (openCard, error) {
				appendLine("card-opens", path)
				f, err := os.Open(path)
				if err != nil {
					return nil, err
				}
				return fileCard{f}, nil
			},
			fromFD: func(fd int, path string) openCard {
				return fileCard{os.NewFile(uintptr(fd), path)}
			},
			cards: map[string]openCard{},
		},
		stop: stopWorker,
	}
}

func fakeOptions(dir, runtime string) Options {
	self, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return Options{
		Service:     program.Login,
		VT:          7,
		Self:        self,
		Login:       self,
		GreeterUser: fakeGreeterUser,
		Compositor:  []string{"sh"},
		RuntimeDir:  runtime,
		HandOverDir: filepath.Join(runtime, "handover"),
		Greeter:     greeteroptions.Options{ConfigPath: filepath.Join(dir, "etc", "config.yaml"), RuntimePath: filepath.Join(dir, program.Login, "greeter", "runtime.yaml"), StatePath: filepath.Join(dir, "last-session")},
		CursorDir:   filepath.Join(dir, "cursor"),
		Keyboard:    keyboard.Sources{Localed: keyboardtest.NoLocaled},
		Args:        []string{"fake"},
	}
}

// fakeGreeterAccount serves the fake greeter's account, the test's own
// uid and gid, until the test ends, and is its user database's socket.
func fakeGreeterAccount(t *testing.T) string {
	t.Helper()
	return userdbtest.Serve(t, userdbtest.DB{Users: []userdb.User{{Name: fakeGreeterUser, UID: userdb.UID(os.Getuid()), GID: userdb.GID(os.Getgid()), Home: os.TempDir()}}})
}

func fakeDaemon() int {
	dir, runtime := os.Getenv(fakeDirEnv), os.Getenv(fakeRuntimeEnv)
	o := fakeOptions(dir, runtime)
	o.UserDB = os.Getenv(fakeUserDBEnv)
	may := func(uint32) bool { return true }
	if os.Getenv(fakeRootOnlyEnv) != "" {
		may = rootOnly
	}
	ctx, stop := signal.NotifyContext(context.Background(), StopSignals...)
	defer stop()
	c := fakeConsole(dir)
	if os.Getenv(fakeLiveSessionEnv) != "" {
		held, err := holdSessionLock(runtime, 7)
		if err != nil {
			fmt.Fprintln(os.Stderr, "fake daemon:", err)
			return 1
		}
		release := make(chan os.Signal, 1)
		signal.Notify(release, syscall.SIGUSR1)
		go func() {
			<-release
			_ = held.Close()
		}()
	}
	var err error
	if os.Args[1] == ResumeMode {
		err = fakeResume(ctx, host{o: o, c: c, mayUpgrade: may})
	} else {
		appendLine("daemon-pid", strconv.Itoa(os.Getpid()))
		err = host{o: o, c: c, mayUpgrade: may}.run(ctx, nil, alreadyReady)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake daemon:", err)
		return 1
	}
	return 0
}

func fakeResume(ctx context.Context, dh host) error {
	if os.Getenv(fakeNoLoginEnv) != "" {
		dh.o.Login = filepath.Join(dh.o.RuntimeDir, "no-lys-login")
	}
	args := os.Args[2:]
	check := args[0] == "--"+ResumeCheckFlag
	if check {
		args = args[1:]
	}
	if args[0] != "--"+ResumeStateFlag {
		return fmt.Errorf("the arguments %q name no state", os.Args)
	}
	fd, err := strconv.Atoi(args[1])
	if err != nil {
		return err
	}
	if check {
		return CheckResume(fd, dh.o, os.Stdout)
	}
	if os.Getenv(fakeBreakEnv) != "" {
		dh.o.RuntimeDir = filepath.Join(dh.o.RuntimeDir, "elsewhere")
	}
	if os.Getenv(fakePanicEnv) != "" {
		dh.c.cards.fromFD = func(int, string) openCard { panic("the new build trips over a card") }
	}
	return dh.resume(ctx, fd)
}

func fakeGreeterWorker() int {
	if os.Getenv(fakeGreeterFailEnv) != "" {
		fmt.Fprint(os.Stderr, "xwayland: :0 is another user's: remove /tmp/.X0-lock: permission denied\nlys-login-daemon worker greeter: the greeter's compositor exited: exit status 1")
		return 1
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM)
	appendLine("greeters", fmt.Sprintf("%d %s", os.Getpid(), os.Getenv(fakeGenerationEnv)))
	orphaned := parentGone()
	select {
	case <-stop:
	case <-orphaned:
	}
	if os.Getenv(fakeGreeterSlowEnv) != "" {
		awaitLine(fakeLoginOrder, opStart, 10*time.Second)
		appendLine(fakeLoginOrder, fakeGreeterClosed)
	}
	return 0
}

// awaitLine returns once the fake's file name holds the line want, or after
// within, which stops a daemon that never sends it from hanging the test.
func awaitLine(name, want string, within time.Duration) {
	path := filepath.Join(os.Getenv(fakeDirEnv), name)
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			panic(err)
		}
		if slices.Contains(strings.Split(string(data), "\n"), want) {
			return
		}
	}
}

func parentGone() <-chan struct{} {
	gone := make(chan struct{})
	data, err := os.ReadFile(filepath.Join(os.Getenv(fakeDirEnv), "daemon-pid"))
	if err != nil {
		panic(err)
	}
	parent, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		panic(err)
	}
	go func() {
		for os.Getppid() == parent {
			time.Sleep(50 * time.Millisecond)
		}
		close(gone)
	}()
	return gone
}

func fakeLongSessionWorker() int {
	ch := newChannel(os.NewFile(3, "dm"))
	var req request
	if err := ch.recv(&req); err != nil || req.Op != opAuth {
		return 1
	}
	if err := ch.send(event{Kind: evPrompt, Prompt: &auth.Prompt{Kind: auth.PromptSecret, Text: "Password:"}}); err != nil {
		return 1
	}
	if err := ch.recv(&req); err != nil || req.Op != opAnswer || req.Answer == nil || *req.Answer != "pw" {
		_ = ch.send(event{Kind: evFailed, Text: "Authentication failure"})
		return 0
	}
	if err := ch.send(event{Kind: evAuthenticated}); err != nil {
		return 1
	}
	if err := ch.recv(&req); err != nil || req.Op != opStart || len(req.Cmd) == 0 {
		return 0
	}
	appendLine(fakeLoginOrder, opStart)
	if !recvOpen(ch, &req) {
		return 0
	}
	appendLine(fakeLoginOrder, opOpen)
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGUSR1)
	appendLine("workers", fmt.Sprintf("%d %s", os.Getpid(), os.Getenv(fakeGenerationEnv)))
	if err := ch.send(event{Kind: evStarted, UID: uint32(os.Getuid())}); err != nil {
		return 1
	}
	orphaned := parentGone()
	for running := true; running; {
		var sig os.Signal
		select {
		case sig = <-signals:
		case <-orphaned:
			return 0
		}
		if sig == syscall.SIGTERM {
			running = false
			continue
		}
		for i := range burstSize {
			if err := ch.send(event{Kind: evKeyringLocked, Text: fmt.Sprintf("burst %d", i)}); err != nil {
				return 1
			}
		}
	}
	if err := ch.send(event{Kind: evEnded, Text: "exited"}); err != nil {
		return 1
	}
	return 0
}

type fakeDM struct {
	t       *testing.T
	dir     string
	runtime string
	pid     int
	done    chan error
}

func startFakeDM(t *testing.T, env ...string) *fakeDM {
	t.Helper()
	return startFakeDMOn(t, func(string) {}, env...)
}

// startFakeDMOn starts a fake daemon on the files prepare lays out in
// its directory.
func startFakeDMOn(t *testing.T, prepare func(dir string), env ...string) *fakeDM {
	t.Helper()
	userDBPath := fakeGreeterAccount(t)
	runtime := sockdir.Dir(t)
	dir, err := os.MkdirTemp("", "lys-fake-dm-")
	if err != nil {
		t.Fatal(err)
	}
	prepare(dir)
	if err := os.WriteFile(filepath.Join(dir, "card0"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(dir, "daemon.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	attr := &os.ProcAttr{
		Env:   append(os.Environ(), fakeDirEnv+"="+dir, fakeRuntimeEnv+"="+runtime, fakeGenerationEnv+"=1", fakeUserDBEnv+"="+userDBPath),
		Files: []*os.File{nil, log, log},
	}
	attr.Env = append(attr.Env, env...)
	proc, err := os.StartProcess(self, []string{self, fakeDaemonMode}, attr)
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDM{t: t, dir: dir, runtime: runtime, pid: proc.Pid, done: make(chan error, 1)}
	go func() {
		state, err := proc.Wait()
		if err == nil && !state.Success() && state.ExitCode() != -1 {
			err = fmt.Errorf("the fake daemon exited: %s", state)
		}
		d.done <- err
	}()
	t.Cleanup(func() {
		if t.Failed() {
			d.dump()
		}
		_ = proc.Kill()
		<-d.done
		d.done <- nil
		d.remove()
	})
	return d
}

func (d *fakeDM) remove() {
	untilNil(d.t, "the removal of "+d.dir, func() error {
		for _, name := range []string{"workers", "greeters"} {
			for _, p := range d.pids(name) {
				_ = syscall.Kill(p, syscall.SIGKILL)
			}
		}
		return os.RemoveAll(d.dir)
	})
}

func (d *fakeDM) dump() {
	for _, name := range []string{"daemon.log", "greeters", "workers", "card-opens", fakeLoginOrder} {
		data, err := os.ReadFile(filepath.Join(d.dir, name))
		d.t.Logf("--- %s (%v)\n%s", name, err, tail(data))
	}
}

func tail(data []byte) []byte {
	if len(data) > 8192 {
		return data[len(data)-8192:]
	}
	return data
}

func (d *fakeDM) lines(name string) []string {
	data, err := os.ReadFile(filepath.Join(d.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		d.t.Fatal(err)
	}
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func (d *fakeDM) pids(name string) []int {
	var pids []int
	for _, line := range d.lines(name) {
		field, _, _ := strings.Cut(line, " ")
		if p, err := strconv.Atoi(field); err == nil {
			pids = append(pids, p)
		}
	}
	return pids
}

var errNotYet = errors.New("not yet")

func (d *fakeDM) await(what string, ok func() bool) {
	d.t.Helper()
	d.awaitNil(what, func() error {
		if ok() {
			return nil
		}
		return errNotYet
	})
}

func (d *fakeDM) awaitNil(what string, check func() error) {
	d.t.Helper()
	untilNil(d.t, what, func() error {
		err := check()
		if err == nil {
			return nil
		}
		select {
		case ended := <-d.done:
			d.done <- ended
			d.t.Fatalf("waiting for %s, the fake daemon ended: %v", what, ended)
		default:
		}
		return err
	})
}

func untilNil(t *testing.T, what string, check func() error) {
	t.Helper()
	var err error
	defer func() {
		if err != nil {
			t.Logf("the last check for %s: %v", what, err)
		}
	}()
	waittest.UntilSlow(t, func() bool {
		err = check()
		return err == nil
	}, what)
}

func (d *fakeDM) awaitGreeter(n int) (pid int, generation string) {
	d.t.Helper()
	d.await(fmt.Sprintf("greeter %d", n), func() bool { return len(d.lines("greeters")) >= n })
	pid, generation, ok := cutPid(d.lines("greeters")[n-1])
	if !ok {
		d.t.Fatalf("greeter line %d", n)
	}
	return pid, generation
}

func cutPid(line string) (int, string, bool) {
	field, generation, ok := strings.Cut(line, " ")
	if !ok {
		return 0, "", false
	}
	pid, err := strconv.Atoi(field)
	return pid, generation, err == nil
}

func (d *fakeDM) dial() net.Conn {
	d.t.Helper()
	var conn net.Conn
	d.await("the greeter's socket", func() bool {
		c, err := net.Dial("unix", filepath.Join(d.runtime, "greeter.sock"))
		if err != nil {
			return false
		}
		conn = c
		return true
	})
	d.t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (d *fakeDM) login() (worker int, generation string) {
	d.t.Helper()
	before := len(d.lines("workers"))
	g := auth.NewGreetd(d.dial(), auth.Start{Session: func() auth.Session {
		return auth.Session{Cmd: []string{"fake-session"}, Env: []string{logind.SessionTypeEnv + "=wayland"}}
	}})
	if err := g.Run("alice", func(auth.Prompt) (string, bool) { return "pw", true }); err != nil {
		d.t.Fatalf("login: %v", err)
	}
	d.await("the session's worker", func() bool { return len(d.lines("workers")) > before })
	d.awaitNil("the daemon tracking the session", d.track)
	pid, generation, ok := cutPid(d.lines("workers")[before])
	if !ok {
		d.t.Fatal("the worker's line")
	}
	return pid, generation
}

func (d *fakeDM) track() error {
	_, err := CursorSocket.Send(d.t.Context(), d.runtime, cursorrecord.Cursor{Theme: "x", Size: 24})
	return err
}

func (d *fakeDM) tracks() bool { return d.track() == nil }

func (d *fakeDM) upgrade(exec string) (string, error) {
	return UpgradeSocket.Send(d.t.Context(), d.runtime, UpgradeRequest{Exec: exec, Args: []string{"fake"}})
}

func (d *fakeDM) cmdline() string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", d.pid))
	if err != nil {
		d.t.Fatal(err)
	}
	return string(bytes.ReplaceAll(data, []byte{0}, []byte{' '}))
}

// fromOutside is the daemon's descriptors that name a file this test
// process also holds: ones the test binary itself inherited from whatever
// started it (a CI runner leaves some open across exec), which every
// child inherits in turn and the daemon never opened.
func (d *fakeDM) fromOutside() map[int]bool {
	d.t.Helper()
	out := map[int]bool{}
	for _, pair := range fdtest.Shared(d.t, os.Getpid(), d.pid) {
		out[pair[1]] = true
	}
	return out
}

func (d *fakeDM) handoverLeft() error {
	d.t.Helper()
	var left []error
	outside := d.fromOutside()
	dir := fmt.Sprintf("/proc/%d/fdinfo", d.pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		d.t.Fatal(err)
	}
	for _, entry := range entries {
		fd, err := strconv.Atoi(entry.Name())
		if err != nil {
			d.t.Fatalf("descriptor %q in %s: %v", entry.Name(), dir, err)
		}
		if fd < firstHandoverFD || outside[fd] {
			continue
		}
		info, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			d.t.Fatal(err)
		}
		if !closesOnExec(d.t, string(info)) {
			left = append(left, fmt.Errorf("descriptor %d stays open across an exec, as only a handed-over one does", fd))
		}
	}
	for _, pair := range fdtest.Shared(d.t, d.pid, d.pid) {
		if pair[0] >= firstHandoverFD && pair[0] < pair[1] && !outside[pair[0]] {
			left = append(left, fmt.Errorf("descriptors %d and %d hold one file", pair[0], pair[1]))
		}
	}
	if n := d.socketsOn(UpgradeSocket.Name); n != 1 {
		left = append(left, fmt.Errorf("%d sockets are on %s, want its listener alone", n, UpgradeSocket.Name))
	}
	return errors.Join(left...)
}

func closesOnExec(t *testing.T, info string) bool {
	t.Helper()
	for line := range strings.Lines(info) {
		value, ok := strings.CutPrefix(line, "flags:")
		if !ok {
			continue
		}
		flags, err := strconv.ParseUint(strings.TrimSpace(value), 8, 64)
		if err != nil {
			t.Fatalf("the flags of a descriptor, %q: %v", value, err)
		}
		return flags&syscall.O_CLOEXEC != 0
	}
	t.Fatalf("a descriptor's info names no flags: %q", info)
	return false
}

func (d *fakeDM) socketsOn(name string) int {
	d.t.Helper()
	path := filepath.Join(d.runtime, name)
	table, err := os.ReadFile(fmt.Sprintf("/proc/%d/net/unix", d.pid))
	if err != nil {
		d.t.Fatal(err)
	}
	bound := make(map[string]bool)
	for line := range strings.Lines(string(table)) {
		if fields := strings.Fields(line); len(fields) == 8 && fields[7] == path {
			bound["socket:["+fields[6]+"]"] = true
		}
	}
	dir := fmt.Sprintf("/proc/%d/fd", d.pid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		d.t.Fatal(err)
	}
	n := 0
	for _, entry := range entries {
		if target, err := os.Readlink(filepath.Join(dir, entry.Name())); err == nil && bound[target] {
			n++
		}
	}
	return n
}

func (d *fakeDM) requireNothingInherited(worker int) {
	d.t.Helper()
	outside := d.fromOutside()
	for _, pair := range fdtest.Shared(d.t, worker, d.pid) {
		if pair[0] >= firstHandoverFD && !outside[pair[1]] {
			d.t.Errorf("worker %d holds on descriptor %d the file the daemon holds on %d: the daemon leaked it into the session", worker, pair[0], pair[1])
		}
	}
}

func (d *fakeDM) logged() string {
	data, err := os.ReadFile(filepath.Join(d.dir, "daemon.log"))
	if err != nil {
		d.t.Fatal(err)
	}
	return string(data)
}

func (d *fakeDM) endSession(worker int) {
	d.t.Helper()
	if err := syscall.Kill(worker, syscall.SIGTERM); err != nil {
		d.t.Fatalf("end the session of worker %d: %v", worker, err)
	}
	d.await("the daemon reaping the worker", func() bool {
		_, err := os.Stat(fmt.Sprintf("/proc/%d", worker))
		return errors.Is(err, os.ErrNotExist)
	})
	d.await("the daemon letting go of the session", func() bool { return !d.tracks() })
}

func wrapper(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "next-lys-login")
	fdtest.WriteExecutable(t, path, []byte("#!/bin/sh\n"+body+"\n"))
	return path
}

func nextBuild(t *testing.T, env ...string) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return wrapper(t, strings.Join(env, " ")+" exec "+self+` "$@"`)
}

// A login's session is readied while the greeter stops, and its PAM session
// opens only once the greeter's worker has closed the greeter's and exited:
// two logind sessions never hold the VT, nor two compositors its devices. The
// fake greeter closes only once the session's start has reached its worker, so
// a daemon that readied the session after the greeter left fails here as
// surely as one that opened it before.
func TestTheSessionIsReadiedWhileTheGreeterStopsAndOpensAfterIt(t *testing.T) {
	d := startFakeDM(t, fakeGreeterSlowEnv+"=1")
	d.awaitGreeter(1)
	d.login()
	want := []string{opStart, fakeGreeterClosed, opOpen}
	if got := d.lines(fakeLoginOrder); !slices.Equal(got, want) {
		t.Errorf("the login went %q, want %q: readied beside the greeter's stop, opened after it", got, want)
	}
}

func TestAnUpgradeKeepsTheSessionAndTracksIt(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	worker, generation := d.login()
	if generation != "1" {
		t.Fatalf("the first worker runs generation %q", generation)
	}
	d.requireNothingInherited(worker)
	if err := syscall.Kill(worker, syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	for _, next := range []string{"2", "3", "4"} {
		path := nextBuild(t, fakeGenerationEnv+"="+next)
		if _, err := d.upgrade(path); err != nil {
			t.Fatalf("upgrade to generation %s: %v", next, err)
		}
		if got := d.cmdline(); !strings.Contains(got, ResumeMode) {
			t.Fatalf("after the upgrade pid %d runs %q", d.pid, got)
		}
		if !d.tracks() {
			t.Fatal("the upgraded daemon does not track the session")
		}
		d.awaitNil("the descriptors of an upgrade closed", d.handoverLeft)
	}
	if got := d.lines("card-opens"); len(got) != 1 {
		t.Errorf("the cards were opened %d times: %v; want held across the upgrades", len(got), got)
	}
	if got := d.lines("activations"); len(got) != 1 {
		t.Errorf("the VT was activated %d times under the session: %v", len(got), got)
	}
	d.endSession(worker)
	d.await("all of the burst", func() bool { return strings.Contains(d.logged(), fmt.Sprintf("burst %d\n", burstSize-1)) })
	assertBurstOnce(t, d.logged())
	if pid, generation := d.awaitGreeter(2); generation != "4" || pid == worker {
		t.Errorf("the next greeter is pid %d of generation %q, want the new generation", pid, generation)
	}
	next, generation := d.login()
	if generation != "4" {
		t.Errorf("the next login's worker is generation %q", generation)
	}
	d.requireNothingInherited(next)
	d.endSession(next)
}

func assertBurstOnce(t *testing.T, log string) {
	t.Helper()
	want := 0
	sc := bufio.NewScanner(strings.NewReader(log))
	for sc.Scan() {
		_, number, ok := strings.Cut(sc.Text(), "burst ")
		if !ok {
			continue
		}
		got, err := strconv.Atoi(number)
		if err != nil || got != want {
			t.Fatalf("event %d of the burst is %q, an event was lost or repeated", want, sc.Text())
		}
		want++
	}
	if want != burstSize {
		t.Fatalf("%d events of the burst of %d arrived", want, burstSize)
	}
}

func TestAPreflightRefusalLeavesTheOldDaemonAndSaysWhy(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	worker, _ := d.login()
	cmdline := d.cmdline()
	for name, tc := range map[string]struct{ body, says string }{
		"exits with its reason":      {"echo this build is broken >&2; exit 7", "this build is broken"},
		"confirms nothing":           {"exit 0", "did not confirm"},
		"does not know the handover": {"echo unknown mode daemon-resume >&2; exit 2", "unknown mode"},
	} {
		_, err := d.upgrade(wrapper(t, tc.body))
		if err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: upgrade = %v, want it to say %q", name, err, tc.says)
		}
		if got := d.cmdline(); got != cmdline {
			t.Errorf("%s: the daemon now runs %q", name, got)
		}
		if !d.tracks() {
			t.Errorf("%s: the daemon stopped tracking the session", name)
		}
	}
	if _, err := d.upgrade(filepath.Join(d.dir, "no-such-build")); err == nil || !strings.Contains(err.Error(), "no-such-build") {
		t.Errorf("a missing build: upgrade = %v, want it named", err)
	}
	if _, err := d.upgrade("relative/lys-login"); err == nil || !strings.Contains(err.Error(), "not an absolute path") {
		t.Errorf("a relative build: upgrade = %v", err)
	}
	if got := d.lines("card-opens"); len(got) != 1 {
		t.Errorf("the cards were opened %d times", len(got))
	}
	if _, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2")); err != nil {
		t.Fatalf("a good upgrade after the refusals: %v", err)
	}
	d.endSession(worker)
	if _, generation := d.awaitGreeter(2); generation != "2" {
		t.Errorf("the next greeter is generation %q", generation)
	}
}

func TestABuildWithoutItsLoginScreenIsRefusedBeforeTheUpgrade(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	cmdline := d.cmdline()
	_, err := d.upgrade(nextBuild(t, fakeNoLoginEnv+"=1"))
	if err == nil || !strings.Contains(err.Error(), "the greeter's program") || !strings.Contains(err.Error(), "no-lys-login") {
		t.Errorf("upgrade = %v, want the missing lys-login named", err)
	}
	if got := d.cmdline(); got != cmdline {
		t.Errorf("the daemon now runs %q", got)
	}
}

func TestAResumeThatFailsGoesBackToTheOldDaemon(t *testing.T) {
	for name, tc := range map[string]struct{ env, says string }{
		"refuses the handover": {fakeBreakEnv + "=1", "this daemon is to run in"},
		"panics":               {fakePanicEnv + "=1", "panicked"},
	} {
		t.Run(name, func(t *testing.T) {
			d := startFakeDM(t)
			d.awaitGreeter(1)
			worker, _ := d.login()
			if err := syscall.Kill(worker, syscall.SIGUSR1); err != nil {
				t.Fatal(err)
			}
			_, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2", tc.env))
			if err == nil || !strings.Contains(err.Error(), "could not resume") || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("upgrade = %v, want the failed resume and %q", err, tc.says)
			}
			if !d.tracks() {
				t.Fatal("the old daemon came back without the session")
			}
			if got := d.lines("card-opens"); len(got) != 1 {
				t.Errorf("the cards were opened %d times across the rollback", len(got))
			}
			if _, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=3")); err != nil {
				t.Errorf("an upgrade after the rollback: %v", err)
			}
			d.endSession(worker)
			d.await("all of the burst", func() bool { return strings.Contains(d.logged(), fmt.Sprintf("burst %d\n", burstSize-1)) })
			assertBurstOnce(t, d.logged())
			if _, generation := d.awaitGreeter(2); generation != "3" {
				t.Errorf("after the rollback and a good upgrade the greeter is generation %q", generation)
			}
		})
	}
}

func TestARollbackLeavesTheOldGeneration(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	worker, _ := d.login()
	if _, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2", fakeBreakEnv+"=1")); err == nil {
		t.Fatal("the broken build was taken")
	}
	d.endSession(worker)
	if _, generation := d.awaitGreeter(2); generation != "1" {
		t.Errorf("after the rollback the greeter is generation %q, want the old one", generation)
	}
}

func TestAnUpgradeAtTheGreeterShowsTheNewGreeter(t *testing.T) {
	d := startFakeDM(t)
	first, _ := d.awaitGreeter(1)
	if _, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2")); err != nil {
		t.Fatal(err)
	}
	second, generation := d.awaitGreeter(2)
	if generation != "2" || second == first {
		t.Errorf("the greeter after the upgrade is pid %d of generation %q", second, generation)
	}
	if _, err := os.Stat(fmt.Sprintf("/proc/%d", first)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old greeter's worker is still there: %v", err)
	}
	if got := d.lines("card-opens"); len(got) != 1 {
		t.Errorf("the cards were opened %d times, want held across the upgrade", len(got))
	}
	worker, generation := d.login()
	if generation != "2" {
		t.Errorf("the worker after the upgrade is generation %q", generation)
	}
	d.endSession(worker)
}

func TestARefusedUpgradeLeavesTheGreeterUp(t *testing.T) {
	d := startFakeDM(t)
	first, _ := d.awaitGreeter(1)
	if _, err := d.upgrade(wrapper(t, "echo broken >&2; exit 1")); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("upgrade = %v", err)
	}
	if err := syscall.Kill(first, 0); err != nil {
		t.Errorf("the greeter's worker went away: %v", err)
	}
	if got := d.lines("greeters"); len(got) != 1 {
		t.Errorf("greeters %v, want the first still up", got)
	}
	worker, _ := d.login()
	d.endSession(worker)
}

func TestALoginUnderWayFinishesBeforeTheUpgrade(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	authenticated, release := make(chan struct{}), make(chan struct{})
	g := auth.NewGreetd(d.dial(), auth.Start{
		Session: func() auth.Session {
			return auth.Session{Cmd: []string{"fake-session"}, Env: []string{logind.SessionTypeEnv + "=wayland"}}
		},
		Before: func() {
			close(authenticated)
			select {
			case <-release:
			case <-t.Context().Done():
			}
		},
	})
	logged := make(chan error, 1)
	go func() {
		logged <- g.Run("alice", func(auth.Prompt) (string, bool) { return "pw", true })
	}()
	waittest.ForSlow(t, authenticated, "the authentication")
	upgraded := make(chan error, 1)
	go func() {
		_, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2"))
		upgraded <- err
	}()
	waittest.UntilSlow(t, func() bool {
		return strings.Contains(d.logged(), "dm: an upgrade waits for the logins under way")
	}, "the upgrade to wait for the login under way")
	close(release)
	if err := waittest.ForSlow(t, logged, "the end of the login"); err != nil {
		t.Fatalf("the login under way failed: %v", err)
	}
	if err := waittest.ForSlow(t, upgraded, "the answer to the upgrade"); err != nil {
		t.Fatalf("the upgrade: %v", err)
	}
	d.await("the worker", func() bool { return len(d.lines("workers")) == 1 })
	worker := d.pids("workers")[0]
	d.awaitNil("the session tracked", d.track)
	if got := d.lines("greeters"); len(got) != 1 {
		t.Errorf("greeters = %v, want the login to have won", got)
	}
	d.endSession(worker)
	if _, generation := d.awaitGreeter(2); generation != "2" {
		t.Errorf("the next greeter is generation %q", generation)
	}
}

func TestAnUnansweredPromptIsCancelledForTheUpgrade(t *testing.T) {
	d := startFakeDM(t)
	first, _ := d.awaitGreeter(1)
	conn := d.dial()
	g := auth.NewGreetd(conn, auth.Start{})
	prompted, release := make(chan struct{}), make(chan struct{})
	logged := make(chan error, 1)
	go func() {
		logged <- g.Run("alice", func(auth.Prompt) (string, bool) {
			close(prompted)
			<-release
			return "pw", true
		})
	}()
	waittest.ForSlow(t, prompted, "the prompt")
	if _, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2")); err != nil {
		t.Fatalf("the upgrade past an unanswered prompt: %v", err)
	}
	close(release)
	if err := waittest.ForSlow(t, logged, "the end of the unanswered login"); err == nil {
		t.Error("the unanswered login went on after the upgrade")
	}
	if second, generation := d.awaitGreeter(2); second == first || generation != "2" {
		t.Errorf("the greeter is pid %d of generation %q", second, generation)
	}
	out := d.logged()
	if strings.Contains(out, "dm: an upgrade waits for the logins under way") || !strings.Contains(out, "dm: an upgrade at the greeter goes ahead: no login is under way") {
		t.Errorf("the upgrade waited on an unanswered prompt:\n%s", out)
	}
}

// formerRuntime lays out what lys-login wrote beside the greeter's
// system config before: a runtime file naming the background beside it.
func formerRuntime(t *testing.T, dir, runtime string) {
	t.Helper()
	etc := filepath.Dir(fakeOptions(dir, "").Greeter.ConfigPath)
	if err := os.MkdirAll(etc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(etc, "greeter-background.png"), []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	runtime = strings.ReplaceAll(runtime, "ETC", etc)
	if err := os.WriteFile(filepath.Join(etc, "runtime.yaml"), []byte(runtime), 0o644); err != nil {
		t.Fatal(err)
	}
}

const formerChanges = "login:\n  background-mode: image\n  background-image: ETC/greeter-background.png\n  show-clock: false\n"

// assertMoved checks the former changes are in the runtime file, the
// background beside it, and nothing is left beside the system config.
func (d *fakeDM) assertMoved() {
	d.t.Helper()
	o := fakeOptions(d.dir, "")
	cfg, err := config.LoadGreeter(o.Greeter.ConfigPath, o.Greeter.RuntimePath, func(config.Diagnostic) {})
	if err != nil {
		d.t.Fatalf("the greeter's config after the move: %v", err)
	}
	background := filepath.Join(filepath.Dir(o.Greeter.RuntimePath), "greeter-background.png")
	if cfg.Login.ShowClock || cfg.Login.Background.Image != background {
		d.t.Errorf("show-clock %v, background %q: want the moved changes, the background at %s", cfg.Login.ShowClock, cfg.Login.Background.Image, background)
	}
	if data, err := os.ReadFile(background); err != nil || string(data) != "PNGDATA" {
		d.t.Errorf("the moved background = %q, %v", data, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(o.Greeter.ConfigPath)); len(entries) != 0 {
		d.t.Errorf("left beside the system config: %v", entries)
	}
	if !strings.Contains(d.logged(), "dm: moved the login screen's changes from beside "+o.Greeter.ConfigPath+" to "+o.Greeter.RuntimePath) {
		d.t.Error("the daemon did not say it moved the login screen's changes")
	}
}

func TestADaemonMovesTheFormerLoginScreenChangesBeforeTheGreeter(t *testing.T) {
	d := startFakeDMOn(t, func(dir string) { formerRuntime(t, dir, formerChanges) })
	d.awaitGreeter(1)
	d.assertMoved()
}

// A daemon that cannot move the former changes does not start, and says
// which file and why; the file stays.
func TestADaemonThatCannotMoveTheLoginScreenChangesFailsSayingWhy(t *testing.T) {
	d := startFakeDMOn(t, func(dir string) { formerRuntime(t, dir, "login: [\n") })
	err := waittest.ForSlow(t, d.done, "the daemon to fail")
	d.done <- err
	former := filepath.Join(filepath.Dir(fakeOptions(d.dir, "").Greeter.ConfigPath), "runtime.yaml")
	if err == nil || !strings.Contains(d.logged(), "fake daemon: dm: existing "+former+" is invalid") {
		t.Errorf("the daemon ended with %v, logging:\n%s", err, d.logged())
	}
	if _, err := os.Stat(former); err != nil {
		t.Errorf("the changes it could not move: %v", err)
	}
	if got := d.lines("greeters"); len(got) != 0 {
		t.Errorf("greeters %v started", got)
	}
}

// An upgrade from a daemon that kept the changes beside the system
// config moves them: the new daemon does as it resumes.
func TestAnUpgradeMovesTheFormerLoginScreenChanges(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	formerRuntime(t, d.dir, formerChanges)
	if _, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2")); err != nil {
		t.Fatal(err)
	}
	if _, generation := d.awaitGreeter(2); generation != "2" {
		t.Errorf("the greeter after the upgrade is generation %q", generation)
	}
	d.assertMoved()
}

// An upgrade that cannot move the changes fails saying why and leaves
// the old daemon running with both files as they were.
func TestAnUpgradeThatCannotMoveTheLoginScreenChangesGoesBack(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	formerRuntime(t, d.dir, formerChanges)
	o := fakeOptions(d.dir, "")
	if err := os.MkdirAll(filepath.Dir(o.Greeter.RuntimePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(o.Greeter.RuntimePath, []byte("login:\n  show-clock: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := d.upgrade(nextBuild(t, fakeGenerationEnv+"=2"))
	if err == nil || !strings.Contains(err.Error(), "could not resume") || !strings.Contains(err.Error(), "two files") {
		t.Fatalf("upgrade = %v, want the failed move", err)
	}
	if _, generation := d.awaitGreeter(2); generation != "1" {
		t.Errorf("after the failed move the greeter is generation %q, want the old daemon's", generation)
	}
	former := filepath.Join(filepath.Dir(o.Greeter.ConfigPath), "runtime.yaml")
	if _, err := os.Stat(former); err != nil {
		t.Errorf("the changes it could not move: %v", err)
	}
	if data, _ := os.ReadFile(o.Greeter.RuntimePath); string(data) != "login:\n  show-clock: true\n" {
		t.Errorf("the failed move changed the runtime file to %q", data)
	}
}

func TestOnlyRootMayUpgrade(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may")
	}
	d := startFakeDM(t, fakeRootOnlyEnv+"=1")
	first, _ := d.awaitGreeter(1)
	if _, err := d.upgrade(nextBuild(t)); err == nil || !strings.Contains(err.Error(), "only root") {
		t.Fatalf("upgrade by uid %d = %v", os.Getuid(), err)
	}
	if err := syscall.Kill(first, 0); err != nil {
		t.Errorf("a refused upgrade took the greeter down: %v", err)
	}
}

func goodHandover() handover {
	uid := uint32(1000)
	return handover{
		Version:    handoverVersion,
		From:       "/nix/store/old/bin/lys-login",
		RuntimeDir: dmsocket.DefaultRuntimeDir,
		Client:     3,
		Listeners:  handedListeners{Apply: 4, Cursor: 5, Splash: 6, Upgrade: 7, Switch: 11},
		Cards:      []handedCard{{Path: "/dev/dri/card0", FD: 8}},
		Sessions: []handedSession{
			{WorkerPID: 42, VT: 1, User: "alice", ID: "3", Channel: 9, Protocol: workerProtocol, Unread: []byte("{\"kind\":"), UID: &uid, Cmd: []string{"niri"}},
			{WorkerPID: 43, VT: 2, User: "bob", ID: "5", Channel: 12, Protocol: workerProtocol, Cmd: []string{"sway"}},
		},
		Rollback: rollback{Exe: 10, Args: []string{"--vt", "1"}, Env: []string{"A=b"}},
	}
}

func TestHandoverRoundTrips(t *testing.T) {
	want := goodHandover()
	data, err := want.encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseHandover(data)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if !bytes.Equal(wantJSON, gotJSON) {
		t.Errorf("round trip =\n%s\nwant\n%s", gotJSON, wantJSON)
	}
	noSession := goodHandover()
	noSession.Sessions = nil
	if _, err := noSession.encode(); err != nil {
		t.Errorf("no session: %v", err)
	}
}

func TestHandoverRefusesWhatItCannotTrust(t *testing.T) {
	mutate := func(fn func(*handover)) []byte {
		h := goodHandover()
		fn(&h)
		data, err := json.Marshal(h)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	good, err := json.Marshal(goodHandover())
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		data []byte
		says string
	}{
		"not JSON":         {[]byte("nope"), "handed-over state"},
		"a later version":  {mutate(func(h *handover) { h.Version = handoverVersion + 1 }), "this build reads version"},
		"no version":       {[]byte(`{"from":"/x"}`), "version 0"},
		"an unknown field": {append(good[:len(good)-1], []byte(`,"extra":1}`)...), "extra"},
		"data after":       {append(slices.Clone(good), []byte(` {}`)...), "handed-over state"},
		"relative program": {mutate(func(h *handover) { h.From = program.Login }), "absolute"},
		"no rollback args": {mutate(func(h *handover) { h.Rollback.Args = nil }), "roll back"},
		"bad rollback env": {mutate(func(h *handover) { h.Rollback.Env = []string{"A"} }), "KEY=value"},
		"relative runtime": {mutate(func(h *handover) { h.RuntimeDir = "run" }), "runtime directory"},
		"relative card":    {mutate(func(h *handover) { h.Cards[0].Path = "card0" }), "absolute"},
		"init as worker":   {mutate(func(h *handover) { h.Sessions[0].WorkerPID = 1 }), "pid 1"},
		"other protocol":   {mutate(func(h *handover) { h.Sessions[0].Protocol = workerProtocol + 1 }), "protocol"},
		"no session cmd":   {mutate(func(h *handover) { h.Sessions[0].Cmd = nil }), "no command"},
		"stdin as client":  {mutate(func(h *handover) { h.Client = 0 }), "below 3"},
		"a shared card fd": {mutate(func(h *handover) { h.Cards[0].FD = h.Client }), "both on descriptor"},
		"missing listener": {mutate(func(h *handover) { h.Listeners.Splash = 0 }), "splash.sock"},
		"a shared channel": {mutate(func(h *handover) { h.Sessions[0].Channel = h.Listeners.Apply }), "both on descriptor"},
		"rollback exe low": {mutate(func(h *handover) { h.Rollback.Exe = 2 }), "the old program"},
		"two on one VT":    {mutate(func(h *handover) { h.Sessions[1].VT = 1 }), "another session's"},
		"a nameless user":  {mutate(func(h *handover) { h.Sessions[1].User = "" }), "names no user"},
		"no switch socket": {mutate(func(h *handover) { h.Listeners.Switch = 0 }), "switch.sock"},
		"two cards one fd": {mutate(func(h *handover) { h.Cards = append(h.Cards, handedCard{"/dev/dri/card1", 8}) }), "both on descriptor"},
	} {
		if _, err := parseHandover(tc.data); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v, want it to say %q", name, err, tc.says)
		}
	}
}

func TestChannelLosesNothingAcrossADeadline(t *testing.T) {
	a, b := net.Pipe()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	go func() {
		_, _ = a.Write([]byte("{\"kind\":\"one\"}\n{\"kind\":\"two\"}\n{\"kind\":"))
	}()
	ch := newChannel(b)
	var ev event
	if err := ch.recv(&ev); err != nil || ev.Kind != "one" {
		t.Fatalf("recv = %v, %v", ev, err)
	}
	if err := ch.recv(&ev); err != nil || ev.Kind != "two" {
		t.Fatalf("recv = %v, %v", ev, err)
	}
	reading := make(chan error, 1)
	go func() { reading <- ch.recv(&ev) }()
	time.Sleep(10 * time.Millisecond)
	if err := b.SetReadDeadline(time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := <-reading; !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("recv past the deadline = %v", err)
	}
	unread := ch.unread()
	if string(unread) != "{\"kind\":" {
		t.Fatalf("unread = %q", unread)
	}
	if err := b.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	next := resumeChannel(b, append(unread, "\"three\"}\n{\"kind\":\"four\"}\n{\"ki"...))
	if err := next.recv(&ev); err != nil || ev.Kind != "three" {
		t.Fatalf("resumed recv = %v, %v", ev, err)
	}
	again := next.unread()
	if string(again) != "{\"kind\":\"four\"}\n{\"ki" {
		t.Fatalf("a second hand-over's unread = %q", again)
	}
	go func() { _, _ = a.Write([]byte("nd\":\"five\"}\n")) }()
	if err := next.recv(&ev); err != nil || ev.Kind != "four" {
		t.Fatalf("recv = %v, %v", ev, err)
	}
	if err := next.recv(&ev); err != nil || ev.Kind != "five" {
		t.Fatalf("a line across the backlog and the socket = %v, %v", ev, err)
	}
}

func TestChannelRefusesAnOverlongLine(t *testing.T) {
	a, b := net.Pipe()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	go func() {
		_, _ = a.Write(bytes.Repeat([]byte("x"), maxLine+5000))
		_ = a.Close()
	}()
	var ev event
	if err := newChannel(b).recv(&ev); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatalf("recv = %v", err)
	}
}

func TestAWorkerThatIsNotAChildIsNotAdopted(t *testing.T) {
	_, err := adoptSession(handedSession{WorkerPID: os.Getppid(), Channel: 3, Protocol: workerProtocol, Cmd: []string{"niri"}}, func(io.Closer) {})
	if err == nil || !strings.Contains(err.Error(), "not this daemon") {
		t.Fatalf("adoptSession = %v", err)
	}
}

func TestResumeRefusesAnotherRuntimeDir(t *testing.T) {
	h := goodHandover()
	if err := h.sameRuntimeDir(Options{RuntimeDir: "/run/lys-login/"}); err != nil {
		t.Errorf("the same directory: %v", err)
	}
	if err := h.sameRuntimeDir(Options{RuntimeDir: "/run/other"}); err == nil || !strings.Contains(err.Error(), "/run/other") {
		t.Errorf("another directory: %v", err)
	}
}

func TestParentOfReadsPastACommandWithParens(t *testing.T) {
	got, err := parentOf([]byte("42 (a) b) (c) S 7 42 42 0 -1"))
	if err != nil || got != 7 {
		t.Fatalf("parentOf = %d, %v", got, err)
	}
	for _, bad := range []string{"", "42 (a", "42 (a) S", "42 (a) S x"} {
		if _, err := parentOf([]byte(bad)); err == nil {
			t.Errorf("parentOf(%q) took it", bad)
		}
	}
}

func TestForwardEnvDropsOnlyTheOldLibraryPath(t *testing.T) {
	env := []string{"A=1", "LD_LIBRARY_PATH=/nix/store/old/lib", "JOURNAL_STREAM=1:2", "LD_LIBRARY_PATH_X=y"}
	want := []string{"A=1", "JOURNAL_STREAM=1:2", "LD_LIBRARY_PATH_X=y"}
	if got := forwardEnv(env); !slices.Equal(got, want) {
		t.Errorf("forwardEnv = %q, want %q", got, want)
	}
	if env[1] != "LD_LIBRARY_PATH=/nix/store/old/lib" {
		t.Errorf("forwardEnv changed its argument: %q", env)
	}
}

func TestPreflightOutputStaysBounded(t *testing.T) {
	var out tailBuffer
	if _, err := io.Copy(&out, strings.NewReader(strings.Repeat("x", 3*preflightOutput)+"the end")); err != nil {
		t.Fatal(err)
	}
	if len(out.b) != preflightOutput || !strings.HasSuffix(string(out.b), "the end") {
		t.Errorf("kept %d bytes ending %q", len(out.b), out.b[len(out.b)-7:])
	}
}

// fakeLiveSessionEnv has a fake daemon start with a session's lock held, as a
// daemon restarted over a worker that outlived the last one does; SIGUSR1
// lets it go.
const fakeLiveSessionEnv = "LYS_LOGIN_FAKE_LIVE_SESSION"

// Stopping the daemon ends the session and then the daemon, in good time:
// systemd would otherwise wait out its timeout and orphan the session.
func TestStoppingTheDaemonEndsTheSessionFirst(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	worker, _ := d.login()
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		if err := syscall.Kill(d.pid, sig); err != nil {
			t.Fatal(err)
		}
	}
	err := waittest.ForSlow(t, d.done, "the daemon to stop with a session running")
	d.done <- err
	if err != nil {
		t.Fatalf("the daemon: %v", err)
	}
	if _, err := os.Stat(fmt.Sprintf("/proc/%d", worker)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("worker %d outlived the daemon: %v", worker, err)
	}
	if !strings.Contains(d.logged(), "stopping: ending the session") {
		t.Errorf("the daemon did not say it ended the session:\n%s", d.logged())
	}
}

// A session keeps running after an unrelated request while the daemon runs:
// only a stop ends it.
func TestTheSessionRunsOnUntilTheDaemonStops(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	worker, _ := d.login()
	time.Sleep(quietWindow)
	if err := syscall.Kill(worker, 0); err != nil {
		t.Fatalf("worker %d ended with nothing asking it to: %v", worker, err)
	}
	if !d.tracks() {
		t.Error("the daemon let go of a running session")
	}
}

// A daemon restarted over a session it did not start shows no greeter on top
// of it, and shows one once it ends.
func TestARestartLeavesALiveSessionAlone(t *testing.T) {
	d := startFakeDM(t, fakeLiveSessionEnv+"=1")
	d.await("the daemon noticing the session", func() bool { return strings.Contains(d.logged(), "the greeter waits for them to end") })
	if got := d.lines("greeters"); len(got) != 0 {
		t.Fatalf("a greeter started over the live session: %v", got)
	}
	if err := syscall.Kill(d.pid, syscall.SIGUSR1); err != nil {
		t.Fatal(err)
	}
	d.awaitGreeter(1)
}

func stoppedDaemonStops(t *testing.T, dir string) []int {
	t.Helper()
	stopped, err := stoppedDaemon(t, dir, alreadyReady)
	if err != nil {
		t.Fatal(err)
	}
	return stopped
}

func stoppedDaemon(t *testing.T, dir string, ready func() error) ([]int, error) {
	t.Helper()
	var stopped []int
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := console{
		activate: func(int) error { t.Error("a stopped daemon took the VT"); return nil },
		showText: func(int, bool) error { return nil },
		say:      func(int, string) error { t.Error("a stopped daemon wrote to the VT"); return nil },
		clearX:   func(uint32) ([]xdisplay.Number, error) { return nil, nil },
		clock:    systemClock,
		cards:    newHeldCards(),
		fbcon:    &framebufferConsole{},
		stop:     func(worker int) error { stopped = append(stopped, worker); return nil },
		warnings: newWarningLogger(os.Stderr, ""),
	}
	o := Options{UserDB: fakeGreeterAccount(t), RuntimeDir: dir, GreeterUser: fakeGreeterUser, HandOverDir: filepath.Join(dir, "handover"), Greeter: greeteroptions.Options{ConfigPath: filepath.Join(dir, "config.yaml"), RuntimePath: filepath.Join(dir, "greeter", "runtime.yaml")}}
	err := host{o: o, c: c, mayUpgrade: rootOnly}.run(ctx, nil, ready)
	return stopped, err
}

func TestADaemonReportsReadyOnceEverySocketListens(t *testing.T) {
	dir := sockdir.Dir(t)
	reports := 0
	_, err := stoppedDaemon(t, dir, func() error {
		reports++
		for _, path := range []string{ApplySocket.Path(dir), CursorSocket.Path(dir), SplashSocket.Path(dir), UpgradeSocket.Path(dir), SwitchSocket.Path(dir)} {
			conn, err := net.Dial("unix", path)
			if err != nil {
				t.Errorf("reported ready before %s listened: %v", path, err)
				continue
			}
			_ = conn.Close()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if reports != 1 {
		t.Errorf("reported ready %d times, want once", reports)
	}
}

// The greeter runs unprivileged and the frame it hands to the session is
// written where the session's own user reads it, so the daemon makes that
// directory and gives it to the greeter: without it no hand-over frame is
// ever recorded and the session cuts.
func TestTheDaemonMakesTheHandOverDirectoryForTheGreeter(t *testing.T) {
	dir := sockdir.Dir(t)
	handOver := filepath.Join(dir, "handover")
	if _, err := stoppedDaemon(t, dir, alreadyReady); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(handOver)
	if err != nil {
		t.Fatalf("the daemon made no %s: %v", handOver, err)
	}
	if !info.IsDir() {
		t.Fatalf("%s is no directory", handOver)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Errorf("%s is %04o, want 0755: the greeter writes in it and the session reads it", handOver, got)
	}
	if want := os.Getuid(); want != 0 {
		return
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Getuid() {
		t.Errorf("%s is not the test account's", handOver)
	}
}

func TestADaemonThatCannotReportReadyFails(t *testing.T) {
	unreachable := errors.New("the supervisor is gone")
	_, err := stoppedDaemon(t, sockdir.Dir(t), func() error { return unreachable })
	if !errors.Is(err, unreachable) {
		t.Errorf("the daemon ended with %v, want the failed report", err)
	}
}

func TestADaemonStoppedBeforeItLooksStillEndsTheLiveSession(t *testing.T) {
	dir := sockdir.Dir(t)
	held, err := holdSessionLock(dir, 7)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Close() }()
	if got := stoppedDaemonStops(t, dir); !slices.Equal(got, []int{os.Getpid()}) {
		t.Errorf("stopped workers %v, want the session's", got)
	}
}

func TestADaemonStoppedWithNoSessionStopsNothing(t *testing.T) {
	if got := stoppedDaemonStops(t, sockdir.Dir(t)); len(got) != 0 {
		t.Errorf("stopped workers %v with no session running", got)
	}
}

// The service sets SendSIGHUP, so a stop arrives as SIGTERM and SIGHUP: both
// must end the daemon through its context, not its default disposition.
func TestStopSignalsCoverWhatSystemdSends(t *testing.T) {
	for _, want := range []os.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		if !slices.Contains(StopSignals, want) {
			t.Errorf("%v is no stop signal", want)
		}
	}
}

// The console stays off the screen from the first greeter on: past the greeter
// a login ends, and past a session that ends. A login unbinds the framebuffer
// console before the greeter's compositor lets go of the screen, and binds it
// again once no compositor will replace the greeter's last frame: here when the
// session ends, as the fake cards scan nothing out. A stop gives the console
// back.
func TestTheConsoleStaysHiddenBetweenCompositorsAndComesBackOnAStop(t *testing.T) {
	d := startFakeDM(t)
	d.awaitGreeter(1)
	modes := func(want ...string) {
		t.Helper()
		d.await(fmt.Sprintf("console modes %v", want), func() bool { return slices.Equal(d.lines("console-modes"), want) })
	}
	modes("false")
	worker, _ := d.login()
	modes("false", "unbind", "false")
	d.endSession(worker)
	d.awaitGreeter(2)
	modes("false", "unbind", "false", "bind vtcon1", "false")
	if err := syscall.Kill(d.pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	modes("false", "unbind", "false", "bind vtcon1", "false", "true")
}
