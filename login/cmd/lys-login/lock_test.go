package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/lockclient"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/vinput/vinputtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/ui/atspitest"
)

// TestMain lets the test binary be lys-login: the tests re-exec it with
// LYS_LOGIN_TEST_MAIN set, against a scratch home either way.
func TestMain(m *testing.M) {
	if os.Getenv("LYS_LOGIN_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

const displaySession logind.SessionID = "1"

type lockProcess struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	// hangUp closes the end of its stdout that the shell reads.
	hangUp func() error
	stderr syncBuffer
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startLock runs `lys-login lock args...` the way lys-shell's lockclient
// does: its stdout is the contract, its stderr only a log.
func startLock(t *testing.T, args ...string) *lockProcess {
	t.Helper()
	cmd := exec.Command(os.Args[0], append([]string{"lock"}, args...)...)
	cmd.Env = append(os.Environ(), "LYS_LOGIN_TEST_MAIN=1")
	p := &lockProcess{cmd: cmd}
	cmd.Stderr = &p.stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.stdout, p.hangUp = bufio.NewReader(out), out.Close
	if p.stdin, err = cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("lys-login lock %q stderr:\n%s", args, p.stderr.String())
		}
	})
	return p
}

// exit waits for the process and returns its exit status.
func (p *lockProcess) exit(t *testing.T) int {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		_, _ = io.Copy(io.Discard, p.stdout)
		done <- p.cmd.Wait()
	}()
	var exit *exec.ExitError
	if err := waittest.ForSlow(t, done, "lys-login lock to exit"); err != nil && !errors.As(err, &exit) {
		t.Fatalf("wait for lys-login lock: %v", err)
	}
	return p.cmd.ProcessState.ExitCode()
}

// lockedLine waits for the line lys-login prints once the compositor
// confirms the lock.
func (p *lockProcess) lockedLine(t *testing.T) {
	t.Helper()
	p.says(t, lockclient.LockedLine)
}

// says waits for the next line lys-login prints, which has to be want.
func (p *lockProcess) says(t *testing.T, want string) {
	t.Helper()
	lines := make(chan string, 1)
	go func() {
		line, _ := p.stdout.ReadString('\n')
		lines <- line
	}()
	if line := waittest.ForSlow(t, lines, "lys-login lock to say "+want); strings.TrimSpace(line) != want {
		t.Fatalf("stdout = %q, want %q", line, want)
	}
}

// `lys-login lock` takes no arguments: anything else is a usage error,
// not a lock.
func TestLockRefusesArguments(t *testing.T) {
	p := startLock(t, "now")
	if code := p.exit(t); code != 2 {
		t.Errorf("exit = %d, want 2", code)
	}
	if !strings.Contains(p.stderr.String(), `unexpected argument "now"`) {
		t.Errorf("stderr = %q, want the unexpected argument named", p.stderr.String())
	}
}

// Without a compositor to lock, lys-login fails without printing the
// locked line, and the status is the generic failure, neither held nor
// refused.
func TestLockWithoutACompositorFails(t *testing.T) {
	t.Setenv(wldisplay.Env, "lys-login-test-no-such-display")
	p := startLock(t)
	if code := p.exit(t); code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
}

// The contract lys-shell's lockclient follows: the locked line once the
// compositor confirms the lock, a second lys-login on the session
// refused as held while the first holds it, and exit 0 once the session
// unlocks (here by logind's Unlock signal).
func TestLockReportsTheLockHoldsTheSessionAndExitsOnUnlock(t *testing.T) {
	swaytest.Start(t)
	fake := logindtest.StartUnit(t, logindtest.Config{Display: displaySession})
	first := startLock(t)
	first.lockedLine(t)

	second := startLock(t)
	if code := second.exit(t); code != lockclient.ExitHeld {
		t.Errorf("a second lock = exit %d, want %d (held)", code, lockclient.ExitHeld)
	}
	if first.cmd.ProcessState != nil {
		t.Fatal("the first lock exited while the session stayed locked")
	}

	defer unlockUntil(t, fake)()
	if code := first.exit(t); code != 0 {
		t.Errorf("after logind's Unlock = exit %d, want 0", code)
	}
}

// A screen reader is told that it is in the lock screen, by name: it leaves out
// the focus in a window that does not say that it is active.
func TestAScreenReaderIsInTheLockScreen(t *testing.T) {
	swaytest.Start(t)
	core := atspitest.Start(t)
	core.Enable(t)
	fake := logindtest.StartUnit(t, logindtest.Config{Display: displaySession})
	seat, err := vinputtest.Dial(os.Getenv(wldisplay.Env))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(seat.Close)
	p := startLock(t)
	p.lockedLine(t)
	var read []string
	waittest.UntilShowingSlow(t, func() bool {
		app, there, err := core.ApplicationOf(t.Context(), p.cmd.Process.Pid)
		if err != nil || !there {
			return false
		}
		frames, err := app.Children()
		if err != nil {
			return false
		}
		read = nil
		for _, frame := range frames {
			role, roleErr := frame.Role()
			name, nameErr := frame.Name()
			active, stateErr := frame.Active()
			if errors.Join(roleErr, nameErr, stateErr) != nil {
				return false
			}
			read = append(read, fmt.Sprintf("%s %q active %t", role, name, active))
		}
		return slices.Equal(read, []string{fmt.Sprintf("frame %q active true", shelllocale.T("lock-screen"))})
	}, "the lock screen to be the active frame", func() string { return fmt.Sprintf("a screen reader finds %q", read) })
	defer unlockUntil(t, fake)()
	if code := p.exit(t); code != 0 {
		t.Errorf("after logind's Unlock = exit %d, want 0", code)
	}
}

// The unlocked line is when the session is free: a lock started on it is
// granted, however far the process that wrote it has come with its end, and
// its LockedHint stands even when it is cleared late.
func TestALockStartedOnTheUnlockedLineLocks(t *testing.T) {
	swaytest.Start(t)
	fake := logindtest.StartUnit(t, logindtest.Config{Display: displaySession})
	first := startLock(t)
	first.lockedLine(t)
	stop := unlockUntil(t, fake)
	first.says(t, lockclient.UnlockingLine)
	stop()
	first.says(t, lockclient.UnlockedLine)

	second := startLock(t)
	second.lockedLine(t)
	if code := first.exit(t); code != 0 {
		t.Errorf("the first lock = exit %d, want 0", code)
	}
	hint := func() []bool {
		var set []bool
		for _, c := range fake.CallsTo("Session.SetLockedHint") {
			set = append(set, c.Args[0].(bool))
		}
		return set
	}
	waittest.Until(t, func() bool { return slices.Equal(hint(), []bool{true, false, true}) }, "the second lock to set LockedHint")
	fake.SetLockedHint(t, displaySession, false)
	waittest.Until(t, func() bool { return slices.Equal(hint(), []bool{true, false, true, true}) }, "the second lock to set LockedHint again")
	defer unlockUntil(t, fake)()
	if code := second.exit(t); code != 0 {
		t.Errorf("the second lock = exit %d, want 0", code)
	}
}

// A shell that restarted under the lock reads no line of it any more, and the
// lock still unlocks.
func TestALockWhoseShellIsGoneStillUnlocks(t *testing.T) {
	swaytest.Start(t)
	fake := logindtest.StartUnit(t, logindtest.Config{Display: displaySession})
	p := startLock(t)
	p.lockedLine(t)
	if err := p.hangUp(); err != nil {
		t.Fatal(err)
	}
	defer unlockUntil(t, fake)()
	if code := p.exit(t); code != 0 || !strings.Contains(p.stderr.String(), "lock: session unlocked") {
		t.Errorf("exit = %d, want 0 with the session unlocked", code)
	}
}

// unlockUntil sends logind's Unlock again and again until the returned
// stop, since a signal sent before the lock follows logind is lost.
func unlockUntil(t *testing.T, fake *logindtest.Logind) (stop func()) {
	t.Helper()
	ask := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			fake.Unlock(t, displaySession)
			select {
			case <-ask:
				return
			case <-time.After(200 * time.Millisecond):
			}
		}
	}()
	return func() {
		close(ask)
		<-stopped
	}
}

// A standby makes the lock and waits: it locks nothing, and logind's
// Unlock does not end it, until the line that asks for the lock comes on
// its stdin. From then on it is the lock: it reports the lock and exits 0
// on the unlock, with its stdin closed behind it.
func TestAStandbyLocksOnlyWhenItIsToldTo(t *testing.T) {
	swaytest.Start(t)
	fake := logindtest.StartUnit(t, logindtest.Config{Display: displaySession})
	p := startLock(t, lockclient.StandbyFlag)
	waittest.UntilSlow(t, func() bool { return strings.Contains(p.stderr.String(), "lock: standing by") }, "the standby to be ready")
	stop := unlockUntil(t, fake)
	time.Sleep(time.Second)
	stop()
	if p.cmd.ProcessState != nil || strings.Contains(p.stderr.String(), "session locked") {
		t.Fatalf("a standby that was told nothing locked, or ended on logind's Unlock:\n%s", p.stderr.String())
	}
	other := startLock(t)
	other.lockedLine(t)
	stop = unlockUntil(t, fake)
	if code := other.exit(t); code != 0 {
		t.Fatalf("a lock beside a standby = exit %d, want 0: a standby holds no session", code)
	}
	stop()
	if _, err := io.WriteString(p.stdin, lockclient.StandbyLockLine+"\n"); err != nil {
		t.Fatal(err)
	}
	p.lockedLine(t)
	if err := p.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if p.cmd.ProcessState != nil {
		t.Fatal("the lock ended when the shell that asked for it closed its stdin")
	}
	defer unlockUntil(t, fake)()
	if code := p.exit(t); code != 0 {
		t.Errorf("after logind's Unlock = exit %d, want 0", code)
	}
}

// A standby whose stdin ends before it was told to lock ends unlocked,
// with exit 0 and no locked line.
func TestAStandbyNobodyAsksToLockEndsUnlocked(t *testing.T) {
	swaytest.Start(t)
	logindtest.StartUnit(t, logindtest.Config{Display: displaySession})
	p := startLock(t, lockclient.StandbyFlag)
	waittest.UntilSlow(t, func() bool { return strings.Contains(p.stderr.String(), "lock: standing by") }, "the standby to be ready")
	if err := p.stdin.Close(); err != nil {
		t.Fatal(err)
	}
	line, _ := p.stdout.ReadString('\n')
	if code := p.exit(t); code != 0 || line != "" {
		t.Errorf("exit = %d with %q on stdout, want 0 and nothing", code, line)
	}
}
