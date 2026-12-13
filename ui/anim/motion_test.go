package anim

import (
	"testing"
	"time"
)

func TestMotionNoneKeepsDelayedLandings(t *testing.T) {
	t0 := time.Unix(1750000000, 0)
	c := pinnedClock(t0)
	c.SetMotion(MotionNone)
	fired := 0
	cancel := Play(c, Sequence(
		Delay(50*time.Millisecond),
		Animate(time.Second, func(p float64) {
			if p >= 1 {
				fired++
			}
		}),
	))
	defer cancel()
	if fired != 0 {
		t.Fatalf("fired %d times at launch, want 0", fired)
	}
	c.Tick(t0.Add(20 * time.Millisecond))
	if fired != 0 {
		t.Fatalf("fired %d times mid-delay, want 0", fired)
	}
	for range 10 {
		wake, ok := c.Next(PaceTimer)
		if !ok {
			break
		}
		c.Tick(wake)
	}
	if fired != 1 {
		t.Errorf("fired %d times after the delay, want exactly 1", fired)
	}
	if _, ok := c.Next(PaceTimer); ok {
		t.Error("the landed step kept scheduling")
	}
}

func TestATweenLandsInsidePlayOnlyOnAClockThatRunsNoMotion(t *testing.T) {
	for _, tc := range []struct {
		motion Motion
		landed bool
	}{
		{MotionFull, false},
		{MotionReduced, false},
		{MotionNone, true},
	} {
		c := pinnedClock(time.Unix(1750000000, 0))
		c.SetMotion(tc.motion)
		var seen []float64
		Play(c, Animate(time.Second, func(p float64) { seen = append(seen, p) }))
		if landed := len(seen) == 1 && seen[0] == 1; landed != tc.landed || len(seen) > 1 {
			t.Errorf("motion %d: Play ran %v, want landed %v", tc.motion, seen, tc.landed)
		}
	}
}

func TestEachClockKeepsItsOwnMotion(t *testing.T) {
	still, moving := pinnedClock(time.Unix(1, 0)), pinnedClock(time.Unix(1, 0))
	still.SetMotion(MotionNone)
	var onStill, onMoving int
	Play(still, Animate(time.Second, func(float64) { onStill++ }))
	Play(moving, Animate(time.Second, func(float64) { onMoving++ }))
	if onStill != 1 || onMoving != 0 || !moving.Active() {
		t.Errorf("still clock ran %d, moving clock ran %d (active %v): one clock's policy leaked into the other", onStill, onMoving, moving.Active())
	}
	if MotionOf(still) != MotionNone || MotionOf(moving) != MotionFull {
		t.Errorf("MotionOf the clocks: %d and %d", MotionOf(still), MotionOf(moving))
	}
}

func TestAnOwnerWithoutAClockReadsFullMotion(t *testing.T) {
	if got := MotionOf(&heldOwner{}); got != MotionFull {
		t.Errorf("MotionOf an owner with no clock = %d, want MotionFull", got)
	}
}

func TestAWaitingTweenTakesThePolicyOfTheClockItStartsOn(t *testing.T) {
	base := time.Unix(1000, 0)
	var owner heldOwner
	c := pinnedClock(base)
	c.SetMotion(MotionNone)
	var seen []float64
	Play(&owner, Animate(time.Second, func(p float64) { seen = append(seen, p) }))
	if len(seen) != 0 {
		t.Fatalf("a launch waiting for a clock ran %v", seen)
	}
	owner.held[0].Start(c)
	c.Tick(base)
	if len(seen) != 1 || seen[0] != 1 || c.Active() {
		t.Errorf("the waiting tween ran %v on a still clock (active %v), want one landing at 1", seen, c.Active())
	}
}

func TestAWaitingSpringLandsOnAClockThatDoesNotTravel(t *testing.T) {
	var owner heldOwner
	got := 0.0
	s := NewSpring(&owner, SpringBouncy, []float64{0}, func(pos []float64) { got = pos[0] })
	s.SetTarget(42)
	if !s.Running() || got != 0 {
		t.Fatalf("a spring waiting for a clock: running %v at %v", s.Running(), got)
	}
	c := pinnedClock(time.Unix(1000, 0))
	c.SetMotion(MotionReduced)
	owner.held[0].Start(c)
	if s.Running() || got != 42 || c.Active() {
		t.Errorf("started on a reduced clock: running %v, frame %v, clock active %v", s.Running(), got, c.Active())
	}
}

func TestASpringTravelsOnAClockThatRunsFullMotion(t *testing.T) {
	c, step := fakeClock(t)
	got := 0.0
	s := NewSpring(c, SpringBouncy, []float64{0}, func(pos []float64) { got = pos[0] })
	s.SetTarget(42)
	if !s.Running() || got != 0 {
		t.Fatalf("a spring on a moving clock: running %v at %v", s.Running(), got)
	}
	step(FrameInterval)
	if got <= 0 || got >= 42 {
		t.Errorf("one frame in, the spring is at %v, want between 0 and 42", got)
	}
}
