package lockclient

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/login/program"
)

const quietWindow = 50 * time.Millisecond

// A "told" lock process says what a line of its stdin has it say, but ends as
// refused or dies on these; the end of its stdin ends it with exit 0.
const (
	tellRefuse = "refuse"
	tellDie    = "die"
)

// TestMain lets the test binary play `lys-login lock`: FAKE_LOCK names
// how it ends.
func TestMain(m *testing.M) {
	switch os.Getenv("FAKE_LOCK") {
	case "":
		testhome.Run(m)
	case "unlock":
		fmt.Println(LockedLine)
		os.Exit(0)
	case "ends":
		os.Exit(0)
	case "dies":
		os.Exit(2)
	case "told":
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			switch sc.Text() {
			case tellRefuse:
				os.Exit(ExitRefused)
			case tellDie:
				os.Exit(2)
			default:
				fmt.Println(sc.Text())
			}
		}
		os.Exit(0)
	case "held":
		os.Exit(ExitHeld)
	case "refused":
		os.Exit(ExitRefused)
	case "crash":
		fmt.Println(LockedLine)
		os.Exit(2)
	case "standby":
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			if sc.Text() == StandbyLockLine {
				fmt.Println(LockedLine)
				os.Exit(0)
			}
		}
		os.Exit(0)
	case "standby-dies":
		os.Exit(2)
	}
	os.Exit(99)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type rig struct {
	c        *Client
	starts   atomic.Int32
	standbys atomic.Int32
	locked   atomic.Int32
	mu       sync.Mutex
	plan     []string
	hint     bool
	// told is the stdin of each "told" lock process, in the order they started.
	told []io.WriteCloser
}

// newRig plays the lock processes plan names, one per start.
func newRig(t *testing.T, enabled bool, plan ...string) *rig {
	t.Helper()
	r := &rig{plan: plan, hint: true}
	r.c = New(spawn.New(), func() bool { return enabled }, func() { r.locked.Add(1) }, func() (bool, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.hint, nil
	})
	r.c.program = os.Args[0]
	r.c.start = r.start
	return r
}

func (r *rig) start(cmd *exec.Cmd) (io.Reader, error) {
	r.mu.Lock()
	if len(r.plan) == 0 {
		r.mu.Unlock()
		return nil, errors.New("no more planned lock processes")
	}
	mode := r.plan[0]
	r.plan = r.plan[1:]
	r.mu.Unlock()
	r.starts.Add(1)
	if slices.Contains(cmd.Args, StandbyFlag) {
		r.standbys.Add(1)
	}
	cmd.Args = []string{os.Args[0], "-test.run=^$"}
	cmd.Env = append(os.Environ(), "FAKE_LOCK="+mode)
	if mode == "told" {
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		r.mu.Lock()
		r.told = append(r.told, in)
		r.mu.Unlock()
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	return out, cmd.Start()
}

func (r *rig) running() bool {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.lock != nil
}

// begin asks for the lock without waiting for its answer.
func (r *rig) begin(t *testing.T) *attempt {
	t.Helper()
	a, err := r.c.begin()
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	return a
}

// answered waits until it is known how the lock went and wants it to be want.
func answered(t *testing.T, a *attempt, want error) {
	t.Helper()
	waittest.For(t, a.known, "the lock to be answered")
	if !errors.Is(a.err, want) {
		t.Errorf("the lock was answered with %v, want %v", a.err, want)
	}
}

// tell sends the "told" lock process that started last a line.
func (r *rig) tell(t *testing.T, line string) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := io.WriteString(r.told[len(r.told)-1], line+"\n"); err != nil {
		t.Fatal(err)
	}
}

// end ends the nth "told" lock process, if it still runs.
func (r *rig) end(t *testing.T, nth int) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.told[nth].Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		t.Fatal(err)
	}
}

// settle waits until no lock process runs.
func (r *rig) settle(t *testing.T) {
	t.Helper()
	waittest.Until(t, func() bool { return !r.running() }, "the lock process to end")
}

func (r *rig) lock(t *testing.T) {
	t.Helper()
	if err := r.c.Lock(t.Context()); err != nil {
		t.Errorf("lock: %v", err)
	}
}

func TestLockRunsTheLockProcessOnce(t *testing.T) {
	r := newRig(t, true, "told")
	first := r.begin(t)
	r.tell(t, LockedLine)
	answered(t, first, nil)
	r.lock(t)
	r.end(t, 0)
	r.settle(t)
	if n := r.starts.Load(); n != 1 {
		t.Errorf("%d lock processes for two requests while one ran", n)
	}
	if n := r.locked.Load(); n != 1 {
		t.Errorf("onLocked ran %d times, want once on the locked line", n)
	}
}

// A lock is answered when the compositor confirms it, not when its process
// starts, and everyone who asked while it was under way hears the same.
func TestALockIsAnsweredOnceForEveryoneWhenItsOutcomeIsKnown(t *testing.T) {
	for _, tc := range []struct {
		tell string
		want error
	}{
		{LockedLine, nil},
		{tellRefuse, ErrNotTaken},
	} {
		t.Run(tc.tell, func(t *testing.T) {
			r := newRig(t, true, "told")
			first, second := r.begin(t), r.begin(t)
			ended, cancel := context.WithCancel(t.Context())
			cancel()
			if err := first.wait(ended); !errors.Is(err, context.Canceled) {
				t.Errorf("a lock nothing has confirmed was answered with %v before its caller gave up", err)
			}
			r.tell(t, tc.tell)
			answered(t, first, tc.want)
			answered(t, second, tc.want)
			if n := r.starts.Load(); n != 1 {
				t.Errorf("%d lock processes for two requests", n)
			}
			if tc.want == nil {
				r.end(t, 0)
			}
			r.settle(t)
		})
	}
}

// A lock whose process ends without the locked line fails with why, except
// when another lys-login holds the session locked already.
func TestALockThatNeverTookFailsWithWhy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		plan   []string
		hint   bool
		starts int32
		want   string
	}{
		{"held by another lys-login", []string{"held"}, true, 1, ""},
		{"refused", []string{"refused"}, true, 1, ErrNotTaken.Error()},
		{"ended", []string{"ends"}, true, 1, "without locking"},
		{"died", []string{"dies"}, false, 1, "exit status 2"},
		{"died and replaced", []string{"dies", "unlock"}, true, 2, ""},
		{"died and its replacement cannot start", []string{"dies"}, true, 1, "no more planned lock processes"},
		{"died every time", []string{"dies", "dies", "dies", "dies"}, true, 1 + maxRespawns, "exit status 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, true, tc.plan...)
			r.hint = tc.hint
			err := r.c.Lock(t.Context())
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("lock: %v, want %q", err, tc.want)
			}
			r.settle(t)
			if n := r.starts.Load(); n != tc.starts {
				t.Errorf("%d lock processes, want %d", n, tc.starts)
			}
		})
	}
}

func (r *rig) pending(t *testing.T, a *attempt) {
	t.Helper()
	select {
	case <-a.known:
		t.Errorf("a lock nobody has confirmed was answered with %v", a.err)
	default:
	}
}

// startLeaving locks and has the lock process say it is being unlocked.
func (r *rig) startLeaving(t *testing.T) {
	t.Helper()
	held := r.begin(t)
	r.tell(t, LockedLine)
	answered(t, held, nil)
	r.tell(t, UnlockingLine)
	waittest.Until(t, func() bool {
		r.c.mu.Lock()
		defer r.c.mu.Unlock()
		return r.c.lock.leaving
	}, "the client to hear of the unlock")
}

// The lock is over with the unlocked line, not with its process: a lock asked
// for while the process still cleans up is a new one with an answer of its
// own, which the end of the old process does not touch.
func TestALockAskedForWhileTheUnlockedProcessCleansUpIsANewOne(t *testing.T) {
	r := newRig(t, true, "told", "told")
	var unlocks atomic.Int32
	r.c.onUnlocked = func() { unlocks.Add(1) }
	r.startLeaving(t)
	r.tell(t, UnlockedLine)
	r.settle(t)
	if n := unlocks.Load(); n != 1 {
		t.Fatalf("onUnlocked ran %d times at the unlocked line, want once", n)
	}
	second := r.begin(t)
	if n := r.starts.Load(); n != 2 {
		t.Fatalf("%d lock processes, want one for the new lock", n)
	}
	r.pending(t, second)
	r.end(t, 0)
	r.tell(t, LockedLine)
	answered(t, second, nil)
	time.Sleep(quietWindow)
	if !r.running() || unlocks.Load() != 1 || r.starts.Load() != 2 {
		t.Errorf("after the old process ended: locked %v, %d unlocks, %d lock processes; want the new lock untouched", r.running(), unlocks.Load(), r.starts.Load())
	}
	r.end(t, 1)
	r.settle(t)
}

// A lock asked for while the prompts of the last one hide waits for the
// session to be free, unless the lock turns out to stay.
func TestALockAskedForDuringTheUnlock(t *testing.T) {
	for _, tc := range []struct {
		name    string
		plan    []string
		then    []string
		starts  int32
		settled string
	}{
		{"starts once the session is unlocked", []string{"told", "told"}, []string{UnlockedLine, LockedLine}, 2, ""},
		{"is refused by the compositor", []string{"told", "told"}, []string{UnlockedLine, tellRefuse}, 2, ErrNotTaken.Error()},
		{"cannot start", []string{"told"}, []string{UnlockedLine}, 1, "no more planned lock processes"},
		{"is the lock that stays", []string{"told"}, []string{LockedLine}, 1, ""},
		{"is the one that replaces a process that died", []string{"told", "told"}, []string{tellDie, LockedLine}, 2, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRig(t, true, tc.plan...)
			r.startLeaving(t)
			next, same := r.begin(t), r.begin(t)
			if next != same {
				t.Error("two requests during one unlock are two locks")
			}
			r.pending(t, next)
			if n := r.starts.Load(); n != 1 {
				t.Fatalf("%d lock processes before the session was unlocked", n)
			}
			r.tell(t, tc.then[0])
			waittest.Until(t, func() bool { return r.starts.Load() == tc.starts }, "the lock processes to be started")
			if len(tc.then) > 1 {
				r.pending(t, next)
				waittest.Until(t, func() bool { r.mu.Lock(); defer r.mu.Unlock(); return len(r.told) == 2 }, "the new lock process to listen")
				r.tell(t, tc.then[1])
			}
			waittest.For(t, next.known, "the lock to be answered")
			if tc.settled == "" && next.err != nil || tc.settled != "" && (next.err == nil || !strings.Contains(next.err.Error(), tc.settled)) {
				t.Errorf("the lock was answered with %v, want %q", next.err, tc.settled)
			}
			for i := range r.told {
				r.end(t, i)
			}
			r.settle(t)
			if n := r.starts.Load(); n != tc.starts {
				t.Errorf("%d lock processes, want %d", n, tc.starts)
			}
		})
	}
}

// A process that unlocks before the compositor ever confirmed the lock did not
// lock.
func TestALockUnlockedBeforeItWasConfirmedFails(t *testing.T) {
	r := newRig(t, true, "told")
	a := r.begin(t)
	r.tell(t, UnlockedLine)
	answered(t, a, errNeverLocked)
	r.end(t, 0)
}

func TestAStoppedClientAnswersTheLockAskedForDuringAnUnlock(t *testing.T) {
	r := newRig(t, true, "told")
	r.startLeaving(t)
	next := r.begin(t)
	r.c.cool()
	answered(t, next, errStopped)
	r.end(t, 0)
}

func TestAStoppedClientAnswersTheLockItStillWaitsFor(t *testing.T) {
	r := newRig(t, true, "told")
	pending := r.begin(t)
	r.c.cool()
	answered(t, pending, errStopped)
	r.end(t, 0)
	r.settle(t)
}

func TestADisabledLockIsRefusedAndStartsNothing(t *testing.T) {
	r := newRig(t, false, "unlock")
	if err := r.c.Lock(t.Context()); !errors.Is(err, ErrDisabled) || !errors.Is(err, dbusx.ErrRefused) {
		t.Errorf("lock: %v, want %v, a refusal on the bus", err, ErrDisabled)
	}
	if n := r.starts.Load(); n != 0 {
		t.Errorf("a disabled lock started %d processes", n)
	}
}

func TestALockProcessThatCannotStartFailsTheLock(t *testing.T) {
	r := newRig(t, true)
	if err := r.c.Lock(t.Context()); err == nil || errors.Is(err, dbusx.ErrRefused) || !strings.Contains(err.Error(), "no more planned lock processes") {
		t.Errorf("lock: %v, want why the process did not start", err)
	}
	if r.running() {
		t.Error("a lock process that never started counts as running")
	}
}

func TestAReplacementThatCannotStartEndsTheLock(t *testing.T) {
	r := newRig(t, true, "crash")
	var unlocks atomic.Int32
	r.c.onUnlocked = func() { unlocks.Add(1) }
	r.lock(t)
	waittest.Until(t, func() bool { return unlocks.Load() == 1 }, "the lock to be given up")
	if r.running() {
		t.Error("a replacement that never started counts as running")
	}
}

// A lock process that dies with the session still locked is started
// again; one that unlocked, found the lock held, or was refused is not.
func TestADeadLockClientIsReplacedWhileLocked(t *testing.T) {
	r := newRig(t, true, "crash", "unlock")
	r.lock(t)
	waittest.Until(t, func() bool { return r.starts.Load() >= 2 }, "the crashed lock process to be replaced")
	r.settle(t)
	if n := r.starts.Load(); n != 2 {
		t.Fatalf("%d lock processes, want the crashed one replaced once", n)
	}
	for _, mode := range []string{"held", "refused", "unlock"} {
		r := newRig(t, true, mode, "unlock")
		r.begin(t)
		r.settle(t)
		time.Sleep(quietWindow)
		if n := r.starts.Load(); n != 1 {
			t.Errorf("%s: %d lock processes, want no replacement", mode, n)
		}
	}
}

// A dead lock client is not replaced once logind says the session is
// unlocked, and the replacements are bounded.
func TestReplacementsAreBounded(t *testing.T) {
	r := newRig(t, true, "crash")
	r.hint = false
	r.lock(t)
	r.settle(t)
	time.Sleep(quietWindow)
	if n := r.starts.Load(); n != 1 {
		t.Errorf("an unlocked session got %d lock processes, want no replacement", n)
	}

	r = newRig(t, true, "crash", "crash", "crash", "crash", "crash", "crash")
	r.lock(t)
	waittest.Until(t, func() bool {
		r.settle(t)
		time.Sleep(quietWindow)
		return !r.running()
	}, "the lock process to stay ended")
	if n := r.starts.Load(); n != 1+maxRespawns {
		t.Errorf("%d lock processes for a client that always dies, want 1 + %d replacements", n, maxRespawns)
	}
}

// runtimeEnv is an environment whose XDG_RUNTIME_DIR is dir.
func runtimeEnv(dir string) xdg.Env {
	return func(name string) string {
		if name == xdg.RuntimeDirEnv {
			return dir
		}
		return ""
	}
}

func TestClaimLockOnStart(t *testing.T) {
	dir := runtimeEnv(t.TempDir())
	if !claimLockOnStart(dir) {
		t.Fatal("the first start of a session must lock")
	}
	if second, third := claimLockOnStart(dir), claimLockOnStart(dir); second || third {
		t.Error("a restart within the session must not lock")
	}
	for _, none := range []string{"", "relative"} {
		for start := range 2 {
			if !claimLockOnStart(runtimeEnv(none)) {
				t.Errorf(xdg.RuntimeDirEnv+"=%q: start %d did not lock; every start must fail secure and lock", none, start+1)
			}
		}
	}
	ro := filepath.Join(t.TempDir(), "ro")
	if err := os.Mkdir(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 && !claimLockOnStart(runtimeEnv(ro)) {
		t.Error("an unwritable runtime dir must fail secure and lock")
	}
}

func TestShouldRelock(t *testing.T) {
	if !shouldRelock(true, nil) {
		t.Error("LockedHint set: the lock client died holding the lock, re-acquire")
	}
	if shouldRelock(false, nil) {
		t.Error("LockedHint clear: a restart must not lock")
	}
	if shouldRelock(true, errors.New("no logind")) {
		t.Error("probe unavailable: fail soft")
	}
}

type silentLogind struct{ answer chan struct{} }

func (s silentLogind) GetSession(string) (dbus.ObjectPath, *dbus.Error) {
	<-s.answer
	return "", dbus.MakeFailedError(errors.New("never"))
}

func TestStartReturnsWhileLogindIsSilent(t *testing.T) {
	bus := dbustest.Start(t)
	login1 := bus.Conn(t)
	silent := silentLogind{answer: make(chan struct{})}
	t.Cleanup(func() { close(silent.answer) })
	if err := login1.Export(silent, logind.ManagerPath, logind.ManagerInterface); err != nil {
		t.Fatal(err)
	}
	if _, err := login1.RequestName(logind.BusName, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.Login.Lock.LockOnStart = false
	current := func() *config.Config { return cfg }
	system := bus.Conn(t)
	_, stop := Start(system, spawn.New(), current, Events{})
	stop()
	if err := dbustest.RoundTrip(system); err != nil {
		t.Fatalf("the lock client closed the shared connection: %v", err)
	}
}

// startRig is a client that Start made, following logind, whose lock
// processes r plays.
func startRig(t *testing.T, fake *logindtest.Logind, current func() *config.Config, plan ...string) *rig {
	t.Helper()
	r := &rig{plan: plan}
	c, stop := Start(fake.Bus.Conn(t), spawn.New(), current, Events{})
	t.Cleanup(stop)
	c.mu.Lock()
	c.program = os.Args[0]
	c.start = r.start
	c.mu.Unlock()
	r.c = c
	return r
}

// signalLock has logind emit Lock until done, since the client may not be
// listening yet.
func signalLock(t *testing.T, fake *logindtest.Logind, done func() bool, what string) {
	t.Helper()
	waittest.Until(t, func() bool {
		if done() {
			return true
		}
		fake.Lock(t, "2")
		time.Sleep(20 * time.Millisecond)
		return false
	}, what)
}

func lockConfig(enabled bool) *config.Config {
	cfg := config.Defaults()
	cfg.Login.Lock.Enabled = enabled
	cfg.Login.Lock.LockOnStart = false
	return cfg
}

func TestLogindLockSignalStartsTheLock(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{Own: "2"})
	cfg := lockConfig(true)
	r := startRig(t, fake, func() *config.Config { return cfg }, "unlock")
	signalLock(t, fake, func() bool { return r.starts.Load() > 0 }, "logind's Lock signal to start the lock process")
	r.settle(t)
}

// logind's Lock signal is everyone's: with locking disabled another locker
// answers it, so the shell starts nothing and goes on listening.
func TestLogindLockSignalWithLockingDisabledIsLeftToAnotherLocker(t *testing.T) {
	fake := logindtest.Start(t, logindtest.Config{Own: "2"})
	var cfg atomic.Pointer[config.Config]
	cfg.Store(lockConfig(false))
	var reads atomic.Int32
	r := startRig(t, fake, func() *config.Config { reads.Add(1); return cfg.Load() }, "unlock")
	const readsOfStart = 1
	signalLock(t, fake, func() bool { return reads.Load() > readsOfStart }, "logind's Lock signal to reach the client")
	if n := r.starts.Load(); n != 0 {
		t.Fatalf("a disabled lock started %d processes", n)
	}
	cfg.Store(lockConfig(true))
	signalLock(t, fake, func() bool { return r.starts.Load() > 0 }, "the signal to lock once locking is enabled")
	r.settle(t)
}

func (r *rig) waits() bool {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.waiting != nil
}

// A standby that waits is the lock process of the next lock: nothing is
// started for it, and the next standby is started once it ends.
func TestALockGoesThroughTheStandbyThatWaitsAndTheNextOneIsStarted(t *testing.T) {
	r := newRig(t, true, "standby", "standby")
	t.Cleanup(r.c.cool)
	r.c.Warm()
	r.c.Warm()
	if n := r.starts.Load(); n != 1 || r.standbys.Load() != 1 || !r.waits() {
		t.Fatalf("warming twice started %d processes, %d of them standbys, want one standby that waits", n, r.standbys.Load())
	}
	if n := r.locked.Load(); n != 0 {
		t.Fatalf("a standby that was told nothing locked %d times", n)
	}
	r.lock(t)
	waittest.Until(t, func() bool { return r.locked.Load() == 1 }, "the standby to lock")
	waittest.Until(t, func() bool { return r.starts.Load() == 2 && r.waits() && !r.running() }, "the next standby to wait once the lock ended")
	if n := r.standbys.Load(); n != 2 {
		t.Errorf("%d of the 2 processes were standbys, want no lock process started beside them", n)
	}
}

// A standby made under another config is not asked to lock: it is ended
// and a lock process started under the config in force.
func TestAStandbyMadeUnderAnotherConfigIsNotAskedToLock(t *testing.T) {
	r := newRig(t, true, "standby", "unlock", "standby")
	t.Cleanup(r.c.cool)
	var stamp atomic.Int32
	r.c.stamp = func() any { return stamp.Load() }
	r.c.Warm()
	stamp.Add(1)
	r.lock(t)
	waittest.Until(t, func() bool { return r.locked.Load() == 1 }, "the lock process to lock")
	waittest.Until(t, func() bool { return r.starts.Load() == 3 && r.waits() }, "a standby under the new config to wait")
	if n := r.standbys.Load(); n != 2 {
		t.Errorf("%d standbys among the 3 processes, want the stale one, a lock process and a fresh one", n)
	}
}

// A standby that dies waiting is started again, within the budget a lock
// process that keeps dying has, and never counts as an unlock.
func TestAStandbyThatDiesIsReplacedWithinTheBudget(t *testing.T) {
	r := newRig(t, true, "standby-dies", "standby-dies", "standby-dies", "standby-dies", "standby-dies", "standby-dies")
	var unlocks atomic.Int32
	r.c.onUnlocked = func() { unlocks.Add(1) }
	r.c.Warm()
	waittest.Until(t, func() bool { return r.starts.Load() == 1+maxRespawns && !r.waits() }, "the standbys to stop being replaced")
	time.Sleep(quietWindow)
	if n := r.starts.Load(); n != 1+maxRespawns {
		t.Errorf("%d standbys for one that always dies, want 1 + %d replacements", n, maxRespawns)
	}
	if n := unlocks.Load(); n != 0 {
		t.Errorf("a standby dying counted as %d unlocks", n)
	}
}

func TestAStoppedClientStartsNoStandby(t *testing.T) {
	r := newRig(t, true, "standby")
	r.c.cool()
	r.c.Warm()
	if n := r.starts.Load(); n != 0 || r.waits() {
		t.Errorf("warming a stopped client started %d standbys", n)
	}
}

func TestStartKeepsNoStandbyUntilItsCallerWarms(t *testing.T) {
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	fdtest.WriteExecutable(t, filepath.Join(bin, program.Login), []byte("#!/bin/sh\necho \"$*\" >> "+strconv.Quote(calls)+"\nexec cat\n"))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cfg := config.Defaults()
	cfg.Login.Lock.LockOnStart = false
	c, stop := Start(nil, spawn.New(), func() *config.Config { return cfg }, Events{})
	t.Cleanup(stop)
	time.Sleep(quietWindow)
	if got, err := os.ReadFile(calls); err == nil {
		t.Fatalf("Start ran lys-login before its caller warmed: %q", got)
	}
	c.Warm()
	waittest.Until(t, func() bool {
		got, _ := os.ReadFile(calls)
		return string(got) == "lock "+StandbyFlag+"\n"
	}, "the standby once warmed")
}

func TestADisabledLockKeepsNoStandby(t *testing.T) {
	r := newRig(t, false, "standby")
	r.c.Warm()
	if n := r.starts.Load(); n != 0 {
		t.Errorf("a disabled lock started %d standbys", n)
	}
}
