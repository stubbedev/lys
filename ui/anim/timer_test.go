package anim

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
)

type timerRig struct {
	clock *Clock
	now   time.Time
	fired []time.Time
	timer Timer
}

func newTimerRig(t *testing.T) *timerRig {
	t.Helper()
	r := &timerRig{now: time.Unix(1750000000, 0)}
	r.clock = NewClock(func() time.Time { return r.now })
	r.timer.Bind(r.clock, func() { r.fired = append(r.fired, r.now) })
	return r
}

func (r *timerRig) wake() bool {
	next, ok := r.clock.Next(PaceTimer)
	if !ok {
		return false
	}
	r.now = next
	r.clock.Tick(next)
	return true
}

func (r *timerRig) settle() (wakes int) {
	for r.wake() {
		wakes++
	}
	return wakes
}

func TestTimerWakesTheClockOnceAtItsDeadline(t *testing.T) {
	r := newTimerRig(t)
	start := r.now
	r.timer.Restart(700 * time.Millisecond)
	if wakes := r.settle(); wakes != 1 {
		t.Errorf("a 700ms timer woke the clock %d times, want 1", wakes)
	}
	if len(r.fired) != 1 || r.fired[0] != start.Add(700*time.Millisecond) {
		t.Errorf("fired at %v, want once at the deadline %v", r.fired, start.Add(700*time.Millisecond))
	}
	if r.timer.Pending() {
		t.Error("a timer that fired is still pending")
	}
}

func TestTimerRestartMovesTheDeadlineAndLaunchesNothing(t *testing.T) {
	r := newTimerRig(t)
	r.timer.Restart(time.Second)
	allocs := testbuild.AllocsPerRun(100, func() {
		r.now = r.now.Add(time.Millisecond)
		r.timer.Restart(time.Second)
	})
	if allocs != 0 {
		t.Errorf("a restart allocated %v times, want 0", allocs)
	}
	last := r.now
	if wakes := r.settle(); wakes != 1 {
		t.Errorf("a moved deadline woke the clock %d times, want 1: at the new deadline alone", wakes)
	}
	if len(r.fired) != 1 || r.fired[0] != last.Add(time.Second) {
		t.Errorf("fired at %v, want once a second after the last restart %v", r.fired, last.Add(time.Second))
	}
}

func TestTimerRestartToAnEarlierDeadlineFiresAtIt(t *testing.T) {
	r := newTimerRig(t)
	start := r.now
	r.timer.Restart(700 * time.Millisecond)
	r.timer.Restart(300 * time.Millisecond)
	if wakes := r.settle(); wakes != 1 {
		t.Errorf("woke %d times, want 1", wakes)
	}
	if len(r.fired) != 1 || r.fired[0] != start.Add(300*time.Millisecond) {
		t.Errorf("fired at %v, want once at the earlier deadline", r.fired)
	}
}

func TestTimerStopDropsTheDeadline(t *testing.T) {
	r := newTimerRig(t)
	r.timer.Restart(100 * time.Millisecond)
	r.timer.Stop()
	if r.settle() != 0 || len(r.fired) != 0 || r.timer.Pending() {
		t.Errorf("a stopped timer fired %v", r.fired)
	}
}

func TestTimerZeroFiresOnTheNextTickOnce(t *testing.T) {
	r := newTimerRig(t)
	r.timer.Restart(0)
	r.timer.Restart(0)
	if len(r.fired) != 0 {
		t.Fatal("a zero timer fired inside Restart")
	}
	if wakes := r.settle(); wakes != 1 || len(r.fired) != 1 {
		t.Errorf("woke %d times and fired %d, want once each", wakes, len(r.fired))
	}
}

func TestTimerRestartBeforeBindPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("an unbound timer restarted")
		}
	}()
	var tm Timer
	tm.Restart(time.Second)
}

func TestATimerRearmedFromItsCallbackAllocatesNothing(t *testing.T) {
	r := newTimerRig(t)
	fires := 0
	r.timer.Bind(r.clock, func() {
		fires++
		r.timer.Restart(100 * time.Millisecond)
	})
	r.timer.Restart(100 * time.Millisecond)
	r.wake()
	allocs := testbuild.AllocsPerRun(100, func() {
		if !r.wake() {
			t.Fatal("the rearmed timer left the clock idle")
		}
	})
	if allocs != 0 {
		t.Errorf("a fired timer rearming allocated %v times per period, want 0", allocs)
	}
	if fires < 100 {
		t.Errorf("fired %d times, want once per period", fires)
	}
}

func TestATimerStoppedAndRestartedFiresOnceAtTheNewDeadline(t *testing.T) {
	r := newTimerRig(t)
	start := r.now
	r.timer.Restart(100 * time.Millisecond)
	r.timer.Stop()
	r.timer.Restart(300 * time.Millisecond)
	allocs := testbuild.AllocsPerRun(100, func() {
		r.timer.Stop()
		r.timer.Restart(300 * time.Millisecond)
	})
	if allocs != 0 {
		t.Errorf("a stop and restart allocated %v times, want 0", allocs)
	}
	if wakes := r.settle(); wakes != 1 || len(r.fired) != 1 || r.fired[0] != start.Add(300*time.Millisecond) {
		t.Errorf("woke %d times and fired at %v, want once at %v", wakes, r.fired, start.Add(300*time.Millisecond))
	}
}

func TestATimerStoppedByAnotherInTheSameTickDoesNotFire(t *testing.T) {
	r := newTimerRig(t)
	var other Timer
	otherFired := false
	other.Bind(r.clock, func() { otherFired = true })
	r.timer.Bind(r.clock, func() { other.Stop() })
	r.timer.Restart(100 * time.Millisecond)
	other.Restart(100 * time.Millisecond)
	r.settle()
	if otherFired {
		t.Error("a timer stopped by a callback of the same tick fired")
	}
	if other.Pending() {
		t.Error("a stopped timer is still pending")
	}
}

func TestATimerOnAStoppedClockNeverFires(t *testing.T) {
	r := newTimerRig(t)
	r.timer.Restart(100 * time.Millisecond)
	r.clock.Stop()
	r.timer.Restart(50 * time.Millisecond)
	if r.settle() != 0 || len(r.fired) != 0 {
		t.Errorf("a timer on a stopped clock fired %v", r.fired)
	}
}

func TestATimerWaitsForItsOwnersClock(t *testing.T) {
	r := newTimerRig(t)
	o := &heldOwner{}
	r.timer.Bind(o, func() { r.fired = append(r.fired, r.now) })
	r.timer.Restart(100 * time.Millisecond)
	r.timer.Stop()
	r.timer.Restart(200 * time.Millisecond)
	start := r.now
	for _, l := range o.held {
		l.Start(r.clock)
	}
	if wakes := r.settle(); wakes != 1 || len(r.fired) != 1 || r.fired[0] != start.Add(200*time.Millisecond) {
		t.Errorf("woke %d times and fired at %v, want once at %v", wakes, r.fired, start.Add(200*time.Millisecond))
	}
}

func TestATimerRestartedBeforeItsOwnerHasAClockCountsFromThatClock(t *testing.T) {
	r := newTimerRig(t)
	o := &heldOwner{}
	r.timer.Bind(o, func() { r.fired = append(r.fired, r.now) })
	r.timer.Restart(200 * time.Millisecond)
	r.now = r.now.Add(time.Second)
	attached := r.now
	for _, l := range o.held {
		l.Start(r.clock)
	}
	if !r.timer.Pending() {
		t.Fatal("the timer fired as its owner's clock took it, before its 200ms on that clock")
	}
	if wakes := r.settle(); wakes != 1 || len(r.fired) != 1 || r.fired[0] != attached.Add(200*time.Millisecond) {
		t.Errorf("woke %d times and fired at %v, want once at %v, 200ms after the clock took it", wakes, r.fired, attached.Add(200*time.Millisecond))
	}
}
