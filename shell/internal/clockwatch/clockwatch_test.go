package clockwatch

import (
	"context"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/timerfd/timerfdtest"
	"github.com/stubbedev/lys/lib/waittest"
)

// vmEnv gates the tests that move the system clock and suspend the
// machine to the VM of tests/clockwatch-vm.nix, the one place they may run.
const vmEnv = "LYS_CLOCKWATCH_VM"

// quietWindow is how long a jump that must not come gets to come anyway
// before a test concludes it does not.
const quietWindow = 500 * time.Millisecond

// watching arms the watch, runs it until the test ends and hands back
// its jumps: every jump after watching returns is among them.
func watching(t *testing.T) <-chan struct{} {
	t.Helper()
	armed, err := Arm()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	jumps := make(chan struct{}, 16)
	done := make(chan error, 1)
	go func() { done <- armed.Watch(ctx, func() { jumps <- struct{}{} }) }()
	t.Cleanup(func() {
		cancel()
		if err := waittest.For(t, done, "Watch to return after its context ended"); err != nil {
			t.Errorf("Watch: %v", err)
		}
	})
	return jumps
}

func TestAQuietClockIsNoJumpAndCancelEndsTheWatch(t *testing.T) {
	var jumps atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- Watch(ctx, func() { jumps.Add(1) }) }()
	select {
	case err := <-done:
		t.Fatalf("Watch returned on its own: %v", err)
	case <-time.After(quietWindow):
	}
	cancel()
	if err := waittest.For(t, done, "Watch to return after its context ended"); err != nil {
		t.Errorf("Watch after cancel = %v, want nil", err)
	}
	if n := jumps.Load(); n != 0 {
		t.Errorf("a quiet clock reported %d jumps", n)
	}
}

func TestAnEndedContextReturnsAtOnce(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Watch(ctx, func() { t.Error("a jump on an ended watch") }); err != nil {
		t.Errorf("Watch = %v, want nil", err)
	}
}

func requireVM(t *testing.T) {
	t.Helper()
	if os.Getenv(vmEnv) == "" {
		t.Skipf("moves the system clock; runs in tests/clockwatch-vm.nix with %s set", vmEnv)
	}
}

func drain(jumps <-chan struct{}) {
	for {
		select {
		case <-jumps:
		case <-time.After(quietWindow):
			return
		}
	}
}

// Every step is reported, not only the first: a jump clears the timer.
func TestAStepOfTheClockIsAJump(t *testing.T) {
	requireVM(t)
	jumps := watching(t)
	for range 3 {
		now := time.Now().Add(time.Hour)
		ts := unix.NsecToTimespec(now.UnixNano())
		if err := unix.ClockSettime(unix.CLOCK_REALTIME, &ts); err != nil {
			t.Fatal(err)
		}
		waittest.ForSlow(t, jumps, "a clock step to be reported")
		drain(jumps)
	}
}

// A sleep is reported on wake, and the next sleep again, with no logind or
// any other service involved.
func TestAResumeIsAJump(t *testing.T) {
	requireVM(t)
	jumps := watching(t)
	for range 2 {
		timerfdtest.Sleep(t)
		waittest.ForSlow(t, jumps, "a resume to be reported")
		drain(jumps)
	}
}
