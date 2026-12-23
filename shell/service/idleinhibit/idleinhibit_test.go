package idleinhibit

import (
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/desktop/service/idleinhibit/inhibitduration"
	"github.com/stubbedev/lys/shell/service/idleinhibitipc"
)

func minutes(t *testing.T, n int64) inhibitduration.Duration {
	t.Helper()
	d, err := inhibitduration.OfMinutes(n)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

var noEnd inhibitduration.Duration

// pending reports whether a change was told since the last call.
func pending(changes <-chan struct{}) bool {
	select {
	case <-changes:
		return true
	default:
		return false
	}
}

func requireStatus(t *testing.T, what string, s *State, want idleinhibitipc.Status) {
	t.Helper()
	if want.Holds == nil {
		want.Holds = []idleinhibitipc.AppHold{}
	}
	if got := s.Status(); !reflect.DeepEqual(got, want) {
		t.Errorf("%s: %+v, want %+v", what, got, want)
	}
}

func TestATimedInhibitionEndsAtItsEndAndTellsNothingBefore(t *testing.T) {
	clock := fakeclock.New()
	s := NewState(clock, minutes(t, 60))
	requireStatus(t, "a fresh state", s, idleinhibitipc.Status{Duration: minutes(t, 60)})
	changes, stop := s.Changes()
	defer stop()
	s.Enable(minutes(t, 2))
	requireStatus(t, "enabled", s, idleinhibitipc.Status{Active: true, Ends: clock.Now().Add(2 * time.Minute), Duration: minutes(t, 60)})
	if !pending(changes) || !s.Inhibiting() {
		t.Errorf("enabling told no change, or does not inhibit (%v)", s.Inhibiting())
	}
	if n := clock.Armed(); n != 1 {
		t.Errorf("%d timers armed for a timed inhibition, want its end alone", n)
	}
	clock.Advance(2*time.Minute - time.Nanosecond)
	if pending(changes) || !s.Active() {
		t.Errorf("before its end the inhibition told a change, or is over (active %v)", s.Active())
	}
	clock.Advance(time.Nanosecond)
	requireStatus(t, "at its end", s, idleinhibitipc.Status{Duration: minutes(t, 60)})
	if !pending(changes) || s.Inhibiting() {
		t.Errorf("the end told no change, or still inhibits (%v)", s.Inhibiting())
	}
}

func TestAnInhibitionWithoutAnEndRunsUntilTurnedOff(t *testing.T) {
	clock := fakeclock.New()
	s := NewState(clock, minutes(t, 5))
	s.Enable(noEnd)
	if n := clock.Armed(); n != 0 {
		t.Errorf("%d timers armed without an end, want none", n)
	}
	clock.Advance(1000 * time.Hour)
	now := s.Status()
	if !now.Active || !now.Indefinite() || now.Remaining(clock.Now()) != 0 {
		t.Errorf("without an end: %+v", now)
	}
	s.Disable()
	requireStatus(t, "turned off", s, idleinhibitipc.Status{Duration: minutes(t, 5)})
}

func TestEnablingARunningInhibitionSetsItsNewEnd(t *testing.T) {
	clock := fakeclock.New()
	start := clock.Now()
	s := NewState(clock, minutes(t, 5))
	s.Enable(minutes(t, 1))
	clock.Advance(30 * time.Second)
	s.Enable(minutes(t, 10))
	requireStatus(t, "a later end", s, idleinhibitipc.Status{Active: true, Ends: start.Add(10*time.Minute + 30*time.Second), Duration: minutes(t, 5)})
	clock.Advance(time.Minute)
	if !s.Active() {
		t.Error("the inhibition ended at the end it had before")
	}
	s.Enable(minutes(t, 1))
	if n := clock.Armed(); n != 1 {
		t.Errorf("%d timers armed, want the newest end alone", n)
	}
	clock.Advance(time.Minute)
	if s.Active() {
		t.Error("an earlier end did not end the inhibition")
	}
	s.Enable(minutes(t, 1))
	s.Enable(noEnd)
	clock.Advance(time.Hour)
	if !s.Status().Indefinite() {
		t.Error("an inhibition whose end was taken away ended")
	}
}

func TestTurningAnInhibitionOffDisarmsItsEnd(t *testing.T) {
	clock := fakeclock.New()
	s := NewState(clock, noEnd)
	s.Enable(minutes(t, 1))
	s.Disable()
	if n := clock.Armed(); n != 0 {
		t.Errorf("%d timers armed once off, want none", n)
	}
	s.Enable(noEnd)
	clock.Advance(time.Hour)
	if !s.Active() {
		t.Error("the end of an earlier inhibition ended this one")
	}
}

func TestToggleTurnsTheInhibitionOnForItsLengthAndOff(t *testing.T) {
	clock := fakeclock.New()
	s := NewState(clock, noEnd)
	s.Toggle(minutes(t, 3))
	requireStatus(t, "toggled on", s, idleinhibitipc.Status{Active: true, Ends: clock.Now().Add(3 * time.Minute)})
	s.Toggle(minutes(t, 3))
	requireStatus(t, "toggled off", s, idleinhibitipc.Status{})
}

func TestTheDurationIsKeptAndRestartsARunningInhibition(t *testing.T) {
	clock := fakeclock.New()
	s := NewState(clock, minutes(t, 60))
	s.SetDuration(minutes(t, 30))
	requireStatus(t, "while off", s, idleinhibitipc.Status{Duration: minutes(t, 30)})
	s.Enable(s.Duration())
	clock.Advance(20 * time.Minute)
	s.SetDuration(minutes(t, 15))
	requireStatus(t, "while on", s, idleinhibitipc.Status{Active: true, Ends: clock.Now().Add(15 * time.Minute), Duration: minutes(t, 15)})
	s.SetDuration(noEnd)
	if !s.Status().Indefinite() || clock.Armed() != 0 {
		t.Errorf("a duration without an end left %+v and %d timers", s.Status(), clock.Armed())
	}
}

func TestTheLongestInhibitionEndsOnItsExactSecond(t *testing.T) {
	clock := fakeclock.New()
	s := NewState(clock, noEnd)
	s.Enable(minutes(t, inhibitduration.MaxMinutes))
	if got := s.Status().Remaining(clock.Now()); got != inhibitduration.MaxSeconds*time.Second {
		t.Errorf("%v left of the longest inhibition, want %v", got, inhibitduration.MaxSeconds*time.Second)
	}
}

// A monotonic reading in the end would have Sub leave out the time the
// machine was suspended.
func TestTheEndIsWallTimeOnly(t *testing.T) {
	s := NewState(fakeclock.At(time.Now()), noEnd)
	s.Enable(minutes(t, 1))
	if ends := s.Status().Ends; ends != ends.Round(0) {
		t.Errorf("the end %v has a monotonic reading", ends)
	}
}

// An app's hold inhibits alongside the user's inhibition without changing
// it; idle stays inhibited until both are gone.
func TestHoldsInhibitAlongsideTheUsersInhibition(t *testing.T) {
	s := NewState(fakeclock.New(), noEnd)
	if s.Inhibiting() {
		t.Fatal("a fresh state inhibits")
	}
	var want []idleinhibitipc.AppHold
	for _, app := range []string{"org.c", "org.a", "org.b"} {
		id := s.AddHold(Hold{Owner: ":1.5", App: app, Reason: "playing"})
		want = append(want, idleinhibitipc.AppHold{ID: id, App: app, Reason: "playing"})
	}
	other := s.AddHold(Hold{Owner: ":1.6", App: "org.other"})
	requireStatus(t, "held", s, idleinhibitipc.Status{Holds: append(want, idleinhibitipc.AppHold{ID: other, App: "org.other"})})
	s.Enable(noEnd)
	s.Disable()
	if !s.Inhibiting() {
		t.Error("turning the user's inhibition off dropped the apps' holds")
	}
	if s.ReleaseOwnHold(":1.5", other) {
		t.Error("an owner released another's hold")
	}
	if !s.ReleaseHold(other) || s.ReleaseHold(other) {
		t.Error("a hold was released twice, or not at all")
	}
	s.ReleaseOwner(":1.5")
	requireStatus(t, "after releasing everything", s, idleinhibitipc.Status{})
	if s.Inhibiting() {
		t.Error("nothing holds, and idle is inhibited")
	}
}
