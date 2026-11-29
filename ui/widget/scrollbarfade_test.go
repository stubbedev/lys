package widget

import (
	"testing"
	"time"
)

// hostedScroll is newScrollFixture hosted on c's clock, its animations
// attached.
func hostedScroll(t *testing.T, c *animClock) *Scroll {
	t.Helper()
	s := newScrollFixture(t)
	c.host(t, s)
	AttachAnimations(&c.clock)
	return s
}

// A scroll's bars fade out barDwell after the last scroll on the
// animation clock alone: no paint of the scroll is needed to start it,
// and the clock parks through the dwell instead of running frames.
func TestScrollBarsFadeAtRestWithNoOtherPaint(t *testing.T) {
	c := pinAnimClock(t)
	s := hostedScroll(t, c)
	start := c.now()
	s.ScrollBy(0, 1)
	AttachAnimations(&c.clock)
	c.drive()
	if s.alpha != 0 {
		t.Fatalf("the bars stand at alpha %v once the clock drained, want faded out", s.alpha)
	}
	if got, least := c.now().Sub(start), barDwell+barFade; got < least {
		t.Errorf("the bars faded out %v after the scroll, want no sooner than the dwell and the fade, %v", got, least)
	}
}

// Another scroll during the dwell starts it again: the bars stay shown a
// whole dwell after the last scroll.
func TestScrollBarsDwellFromTheLastScroll(t *testing.T) {
	c := pinAnimClock(t)
	s := hostedScroll(t, c)
	s.ScrollBy(0, 1)
	AttachAnimations(&c.clock)
	c.tick(c.now().Add(barDwell - 100*time.Millisecond))
	s.ScrollBy(0, 1)
	AttachAnimations(&c.clock)
	last := c.now()
	c.tick(last.Add(barDwell - 100*time.Millisecond))
	if s.alpha != 1 {
		t.Fatalf("the bars stand at alpha %v inside the dwell after the last scroll, want shown", s.alpha)
	}
	c.drive()
	if s.alpha != 0 {
		t.Errorf("the bars stand at alpha %v after the dwell, want faded out", s.alpha)
	}
}

// Hovered bars stay however long the pointer rests, and fade a dwell
// after it leaves.
func TestHoveredScrollBarsStayUntilThePointerLeaves(t *testing.T) {
	c := pinAnimClock(t)
	s := hostedScroll(t, c)
	s.SetHovered(true)
	AttachAnimations(&c.clock)
	c.drive()
	c.tick(c.now().Add(10 * barDwell))
	if s.alpha != 1 {
		t.Fatalf("hovered bars stand at alpha %v, want shown", s.alpha)
	}
	s.SetHovered(false)
	AttachAnimations(&c.clock)
	left := c.now()
	c.drive()
	if s.alpha != 0 || c.now().Sub(left) < barDwell+barFade {
		t.Errorf("the bars stand at alpha %v %v after the pointer left, want faded out after the dwell and the fade", s.alpha, c.now().Sub(left))
	}
}
