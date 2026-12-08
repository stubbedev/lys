package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

func sizedStack() *Stack {
	return NewStack().Add("short", newStub(40, 50)).Add("tall", newStub(60, 150))
}

func measureH(s *Stack) int { return SizeWithin(s, Size{W: 500, H: 500}).H }

// TestStackSizesToItsVisiblePage pins GTK's homogeneous off: the stack
// measures its visible page, the default its largest.
func TestStackSizesToItsVisiblePage(t *testing.T) {
	s := sizedStack()
	if got := measureH(s); got != 150 {
		t.Errorf("homogeneous = %d, want the tallest page's 150", got)
	}
	s.SetHomogeneous(false)
	if got := measureH(s); got != 50 {
		t.Errorf("sized to the visible page = %d, want 50", got)
	}
	s.Show("tall")
	if got := measureH(s); got != 150 {
		t.Errorf("after switching = %d, want 150 (a switch relayouts)", got)
	}
	s.SetHomogeneous(true)
	s.Show("short")
	if got := measureH(s); got != 150 {
		t.Errorf("homogeneous again = %d, want 150", got)
	}
}

// TestStackInterpolatesItsSizeThroughASwitch pins interpolate-size: the
// size tweens between the pages on the switch's easing and lands on
// the new page; without it, it jumps at once.
func TestStackInterpolatesItsSizeThroughASwitch(t *testing.T) {
	c := pinAnimClock(t)
	s := sizedStack()
	c.host(t, s)
	s.SetHomogeneous(false)
	s.SetInterpolateSize(true)
	s.SetTransition(StackCrossfade, 200*time.Millisecond)
	measureH(s)
	s.Show("tall")
	c.step()
	c.step()
	if got := measureH(s); got <= 50 || got >= 150 {
		t.Errorf("mid-switch = %d, want between 50 and 150", got)
	}
	c.drive()
	if got := measureH(s); got != 150 {
		t.Errorf("after the switch = %d, want 150", got)
	}

	jump := sizedStack()
	jump.SetHomogeneous(false)
	jump.SetTransition(StackCrossfade, 200*time.Millisecond)
	measureH(jump)
	jump.Show("tall")
	c.step()
	if got := measureH(jump); got != 150 {
		t.Errorf("without interpolate-size = %d mid-switch, want the jump to 150", got)
	}
}

// TestStackMinimumsFollowThePages pins the minimums: a page that
// scrolls needs only the scroll's floor, a stack sized to its visible
// page needs what that page needs, and a homogeneous one what its
// neediest page needs.
func TestStackMinimumsFollowThePages(t *testing.T) {
	s := NewStack().Add("list", propagating(NewScroll(newStub(60, 400)))).Add("form", newStub(60, 150))
	s.SetHomogeneous(false)
	if got := s.Measure(Column, 500); got != (Sizes{Min: scrollFloor, Nat: 400}) {
		t.Errorf("list page requests %v, want its natural 400 down to the scroll floor %d", got, scrollFloor)
	}
	s.Show("form")
	if got := s.Measure(Column, 500); got != FixedSizes(150) {
		t.Errorf("form page requests %v, want 150", got)
	}
	homog := NewStack().Add("list", propagating(NewScroll(newStub(60, 400)))).Add("form", newStub(60, 150))
	if got := homog.Measure(Column, 500); got != (Sizes{Min: 150, Nat: 400}) {
		t.Errorf("homogeneous requests %v, want 400 down to the form's 150", got)
	}
}

// The size settings read back as set.
func TestStackSizeSettingsReadBack(t *testing.T) {
	s := sizedStack()
	if !s.Homogeneous() || s.InterpolateSize() {
		t.Errorf("defaults: homogeneous %v interpolate %v, want true/false", s.Homogeneous(), s.InterpolateSize())
	}
	s.SetHomogeneous(false)
	s.SetInterpolateSize(true)
	if s.Homogeneous() || !s.InterpolateSize() {
		t.Errorf("set: homogeneous %v interpolate %v, want false/true", s.Homogeneous(), s.InterpolateSize())
	}
}

// shownPagesFrame lays root out in a 500x500 window the way its frame
// does: measured across the window's width, then arranged in it.
func shownPagesFrame(root Widget) {
	root.Measure(Row, Unknown)
	root.Measure(Column, 500)
	root.Arrange(render.Rect{W: 500, H: 500})
}

// TestAStackSizedToItsPageMeasuresAHiddenPageAhead pins the hidden
// page's layout under homogeneous off: a page laid out hidden is
// measured as it would show, so the switch to it measures nothing anew,
// yet only the visible page sizes the stack; a page that changes while
// hidden is measured again before it shows.
func TestAStackSizedToItsPageMeasuresAHiddenPageAhead(t *testing.T) {
	wide := NewBox(Row, 0, 0).Append(newStub(400, 30), false)
	s := NewStack().Add("narrow", newStub(100, 30)).Add("wide", wide)
	s.SetHomogeneous(false)
	root := NewBox(Column, 0, 0).Append(s, true)
	arrangeTree(t, root, 500, 500)
	shownPagesFrame(root)
	if got := s.Measure(Row, Unknown).Nat; got != 100 {
		t.Errorf("the stack showing the narrow page requests %d px across, want its 100, the wide page hidden", got)
	}
	measured := MeasureCount(wide)
	if measured == 0 {
		t.Error("the hidden page was never measured")
	}
	s.Show("wide")
	shownPagesFrame(root)
	if got := s.Measure(Row, Unknown).Nat; got != 400 {
		t.Errorf("the stack showing the wide page requests %d px across, want its 400", got)
	}
	if got := MeasureCount(wide) - measured; got != 0 {
		t.Errorf("the switch to the page laid out hidden measured it %d times anew, want none", got)
	}
	s.Show("narrow")
	shownPagesFrame(root)
	measured = MeasureCount(wide)
	wide.Append(newStub(50, 30), false)
	shownPagesFrame(root)
	if MeasureCount(wide) == measured {
		t.Error("a hidden page that changed was not measured again before it shows")
	}
	if got := s.Measure(Row, Unknown).Nat; got != 100 {
		t.Errorf("the hidden page's change sized the stack to %d px across, want the narrow page's 100", got)
	}
}

// A switch that cuts an interpolating one short tweens from the size
// the stack had then, never from the full size of the page it left,
// and moves only toward the new page.
func TestAStackSwitchCutShortTweensFromItsInBetweenSize(t *testing.T) {
	c := pinAnimClock(t)
	s := sizedStack()
	c.host(t, s)
	s.SetHomogeneous(false)
	s.SetInterpolateSize(true)
	s.SetTransition(StackCrossfade, 200*time.Millisecond)
	relayoutStack(s)
	s.Show("tall")
	c.step()
	c.step()
	mid := relayoutStack(s)
	if mid <= 50 || mid >= 150 {
		t.Fatalf("mid-switch = %d, want between the pages", mid)
	}
	s.Show("short")
	last := relayoutStack(s)
	if last != mid {
		t.Errorf("the cut-short switch jumped from %d to %d", mid, last)
	}
	for c.step() {
		h := relayoutStack(s)
		if h > last || h < 50 {
			t.Fatalf("on the way back the stack went %d -> %d, want it shrinking toward 50", last, h)
		}
		last = h
	}
	if last != 50 {
		t.Errorf("the switch landed at %d, want the short page's 50", last)
	}
}

func relayoutStack(s *Stack) int {
	h := measureH(s)
	s.Arrange(render.Rect{W: 100, H: h})
	return h
}
