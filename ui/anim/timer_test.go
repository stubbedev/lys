package anim

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/ui/internal/animclock"
)

type timerRig struct {
	clock Clock
	now   time.Time
	fired []time.Time
	timer Timer
}

func newTimerRig(t *testing.T) *timerRig {
	t.Helper()
	r := &timerRig{now: time.Unix(1750000000, 0)}
	t.Cleanup(animclock.SetClock(func() time.Time { return r.now }))
	r.timer.Bind(&r.clock, func() { r.fired = append(r.fired, r.now) })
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
	allocs := testing.AllocsPerRun(100, func() {
		r.now = r.now.Add(time.Millisecond)
		r.timer.Restart(time.Second)
	})
	if allocs != 0 {
		t.Errorf("a restart allocated %v times, want 0", allocs)
	}
	last := r.now
	if wakes := r.settle(); wakes != 2 {
		t.Errorf("a moved deadline woke the clock %d times, want 2: the old deadline and the new", wakes)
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
