package timerfd_test

import (
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/timerfd"
	"github.com/stubbedev/lys/lib/timerfd/timerfdtest"
	"github.com/stubbedev/lys/lib/waittest"
)

const quietWindow = 200 * time.Millisecond

func alarm[I any](t *testing.T, clock timerfd.Clock[I]) *timerfd.Alarm[I] {
	t.Helper()
	a, err := timerfd.NewAlarm(clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

func testRings[I any](t *testing.T, clock timerfd.Clock[I], add func(I, time.Duration) I, after func(a, b I) bool) {
	t.Helper()
	a := alarm(t, clock)
	arm := func(at I) {
		t.Helper()
		if err := a.Arm(at); err != nil {
			t.Fatal(err)
		}
	}
	due := add(a.Now(), 20*time.Millisecond)
	arm(due)
	waittest.For(t, a.C(), "the alarm to ring")
	if now := a.Now(); after(due, now) {
		t.Errorf("rang at %v, before %v", now, due)
	}
	arm(add(a.Now(), -time.Minute))
	waittest.For(t, a.C(), "an alarm for the past to ring at once")
	var zero I
	arm(zero)
	waittest.For(t, a.C(), "an alarm for the first instant to ring at once")

	arm(add(a.Now(), time.Hour))
	arm(add(a.Now(), 20*time.Millisecond))
	waittest.For(t, a.C(), "the earlier deadline to replace the later one")

	arm(add(a.Now(), quietWindow/4))
	arm(add(a.Now(), time.Hour))
	select {
	case <-a.C():
		t.Error("rang for a deadline another replaced")
	case <-time.After(quietWindow):
	}
}

func TestAnAlarmRingsAtItsLastDeadline(t *testing.T) {
	t.Parallel()
	t.Run("wall clock", func(t *testing.T) {
		t.Parallel()
		testRings(t, timerfd.Realtime, time.Time.Add, time.Time.After)
	})
	t.Run("boot clock", func(t *testing.T) {
		t.Parallel()
		testRings(t, timerfd.Boottime, timerfd.Boot.Add, func(a, b timerfd.Boot) bool { return a > b })
	})
}

func TestATimerRepeatsUntilDisarmed(t *testing.T) {
	t.Parallel()
	timer, err := timerfd.New(timerfd.Realtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := timer.ArmEvery(time.Now(), 5*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := timer.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	if err := timer.Arm(time.Unix(0, math.MaxInt64)); err != nil {
		t.Fatalf("arm for the last instant there is: %v", err)
	}
	if err := timer.Disarm(); err != nil {
		t.Fatal(err)
	}
	waited := make(chan error, 1)
	go func() { waited <- timer.Wait() }()
	select {
	case err := <-waited:
		t.Fatalf("a disarmed timer: %v", err)
	case <-time.After(quietWindow):
	}
	if err := timer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, waited, "Close to end the wait"); !errors.Is(err, os.ErrClosed) {
		t.Errorf("Wait on a closed timer = %v, want os.ErrClosed", err)
	}
	if err := timer.Arm(time.Now()); err == nil {
		t.Error("a closed timer was armed")
	}
}

// vmEnv gates the test that puts the machine to sleep to the VM of
// shell/tests/clockwatch-vm.nix.
const vmEnv = "LYS_TIMERFD_VM"

func TestADeadlineThatPassesInASuspendRingsOnTheResume(t *testing.T) {
	if os.Getenv(vmEnv) == "" {
		t.Skipf("puts the machine to sleep; runs in shell/tests/clockwatch-vm.nix with %s set", vmEnv)
	}
	a := alarm(t, timerfd.Boottime)
	const ahead = time.Hour
	if err := a.Arm(a.Now().Add(ahead)); err != nil {
		t.Fatal(err)
	}
	timerfdtest.Sleep(t)
	select {
	case <-a.C():
		t.Fatal("the resume rang an alarm that is not due")
	case <-time.After(quietWindow):
	}
	const inSleep = 2 * time.Second
	due := a.Now().Add(inSleep)
	if err := a.Arm(due); err != nil {
		t.Fatal(err)
	}
	awake := time.Now()
	slept := timerfdtest.Sleep(t)
	waittest.For(t, a.C(), "the alarm to ring on the resume")
	if waited := time.Since(awake); waited >= inSleep {
		t.Errorf("rang after %v awake, having slept %v: the sleep did not count", waited, slept)
	}
}
