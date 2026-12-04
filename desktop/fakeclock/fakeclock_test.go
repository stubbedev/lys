package fakeclock

import (
	"slices"
	"testing"
	"time"
)

// Timers fire only inside Advance, in due order with Now at their due
// instant; a stopped or not-yet-due timer does not fire, and one armed
// by a callback fires in the same Advance when it falls due.
func TestAdvanceFiresDueTimersInOrder(t *testing.T) {
	c := New()
	start := c.Now()
	var fired []string
	at := func(name string) func() {
		return func() { fired = append(fired, name+"@"+c.Now().Sub(start).String()) }
	}
	c.AfterFunc(30*time.Millisecond, at("b"))
	c.AfterFunc(10*time.Millisecond, func() {
		at("a")()
		c.AfterFunc(5*time.Millisecond, at("chained"))
	})
	stop := c.AfterFunc(20*time.Millisecond, at("stopped"))
	c.AfterFunc(time.Second, at("late"))
	if !stop() || stop() {
		t.Error("stop reports armed once, then disarmed")
	}
	if len(fired) != 0 {
		t.Fatalf("fired before Advance: %v", fired)
	}
	c.Advance(30 * time.Millisecond)
	if want := []string{"a@10ms", "chained@15ms", "b@30ms"}; !slices.Equal(fired, want) {
		t.Errorf("fired %v, want %v", fired, want)
	}
	if got := c.Now().Sub(start); got != 30*time.Millisecond {
		t.Errorf("now = start+%v after Advance(30ms)", got)
	}
}

func TestAClockStandsWhereItIsStarted(t *testing.T) {
	at := time.Date(2026, time.November, 19, 14, 5, 0, 0, time.UTC)
	c := At(at)
	if !c.Now().Equal(at) {
		t.Fatalf("a clock started at %v stands at %v", at, c.Now())
	}
	fired := false
	c.AfterFunc(time.Minute, func() { fired = true })
	c.Advance(time.Minute - time.Nanosecond)
	if fired {
		t.Fatal("a timer fired before its minute had passed")
	}
	c.Advance(time.Nanosecond)
	if !fired || !c.Now().Equal(at.Add(time.Minute)) {
		t.Errorf("after a minute: fired %v, now %v", fired, c.Now())
	}
}

// A timer armed at an instant fires when an Advance reaches that
// instant and not a nanosecond earlier; one armed at an instant an
// Advance already passed, as when the clock moves between a caller's
// read of it and the arming, fires at once without waiting for another
// Advance, and a stopped one never fires.
func TestATimerArmedAtAnInstantFiresWhenTheClockReachesIt(t *testing.T) {
	c := New()
	due := c.Now().Add(time.Hour)
	c.Advance(time.Hour)
	reached := make(chan struct{})
	stop := c.At(due, func() { close(reached) })
	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("a timer armed at an instant the clock already reached did not fire without an Advance")
	}
	if stop() {
		t.Error("stop reports a timer that already fired as armed")
	}

	later := c.Now().Add(time.Minute)
	fired := false
	c.At(later, func() { fired = true })
	c.Advance(time.Minute - time.Nanosecond)
	if fired {
		t.Fatal("a timer armed at an instant fired before the clock reached it")
	}
	c.Advance(time.Nanosecond)
	if !fired {
		t.Error("a timer armed at an instant did not fire when the clock reached it")
	}

	stopped := false
	if !c.At(c.Now().Add(time.Second), func() { stopped = true })() {
		t.Error("stop reports a timer not yet due as disarmed")
	}
	c.Advance(time.Second)
	if stopped {
		t.Error("a stopped timer fired")
	}
}
