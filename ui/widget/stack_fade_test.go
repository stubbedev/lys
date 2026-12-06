package widget

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// spotLeaf is a solid page with a black spot.
type spotLeaf struct {
	solidLeaf
	spot render.Rect
}

func (s *spotLeaf) Paint(cv *render.Canvas) {
	s.solidLeaf.Paint(cv)
	cv.FillRect(s.spot, render.RGB(0, 0, 0))
}

// spotStack is a cross-fading stack at (20, 20) of two gray pages, b
// with a spot at (55, 25), drawn as a window draws its frames, and the
// damage each frame drained.
func spotStack(t *testing.T, c *animClock, tr StackTransition) (s *Stack, b *spotLeaf, frame func() []render.Rect) {
	t.Helper()
	s = NewStack()
	c.host(t, s)
	gray := render.RGB(128, 128, 128)
	b = &spotLeaf{sz: Size{W: 40, H: 20}, col: gray, spot: render.Rect{X: 55, Y: 25, W: 2, H: 2}}
	s.Add("a", &spotLeaf{sz: Size{W: 40, H: 20}, col: gray})
	s.Add("b", b)
	s.SetTransition(tr, 100*time.Millisecond)
	SizeWithin(s, Size{W: 80, H: 60})
	s.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	var damage DamageCollector
	frame = func() []render.Rect {
		rects, _, _ := damage.CollectFrame(s)
		paintStack(s)
		return slices.Clone(rects)
	}
	frame()
	return s, b, frame
}

// After the first frame of a cross-fade, each step owes only the tiles
// where its pages differ, not the whole stack.
func TestACrossFadeStepOwesOnlyWhereItsPagesDiffer(t *testing.T) {
	c := pinAnimClock(t)
	s, _, frame := spotStack(t, c, StackCrossfade)
	s.Show("b")
	if got := frame(); !slices.Equal(got, []render.Rect{s.Bounds()}) {
		t.Fatalf("the first frame of the switch owes %v, want the stack %v", got, s.Bounds())
	}
	advance(c, 20*time.Millisecond)
	if got, want := frame(), []render.Rect{{X: 52, Y: 20, W: 8, H: 20}}; !slices.Equal(got, want) {
		t.Errorf("a step of the cross-fade owes %v, want the tile holding the spot, %v", got, want)
	}
}

// A page that changes mid-fade widens what the steps after owe to where
// it now differs; a slide owes the whole stack each step.
func TestASwitchStepOwesWhatItsPagesMakeItChange(t *testing.T) {
	c := pinAnimClock(t)
	s, b, frame := spotStack(t, c, StackCrossfade)
	s.Show("b")
	frame()
	advance(c, 20*time.Millisecond)
	frame()
	b.spot = render.Rect{X: 21, Y: 21, W: 2, H: 2}
	b.Invalidate()
	advance(c, 20*time.Millisecond)
	frame()
	advance(c, 20*time.Millisecond)
	if got, want := frame(), []render.Rect{{X: 20, Y: 20, W: 32, H: 20}}; !slices.Equal(got, want) {
		t.Errorf("a step after the page moved its spot owes %v, want the tile holding it now, %v", got, want)
	}

	c = pinAnimClock(t)
	s, _, frame = spotStack(t, c, StackSlideLeftRight)
	s.Show("b")
	frame()
	advance(c, 20*time.Millisecond)
	if got := frame(); !slices.Equal(got, []render.Rect{s.Bounds()}) {
		t.Errorf("a step of a slide owes %v, want the stack %v", got, s.Bounds())
	}
}

// Each step of a cross-fade writes every pixel of the stack once, one
// blend of the two kept pages, and repaints neither page; under a clip
// it writes only the clipped pixels.
func TestACrossFadeStepBlendsEachPixelOnce(t *testing.T) {
	c := pinAnimClock(t)
	s := stackAt(t, c, StackCrossfade)
	a, b := s.Page("a").(*solidLeaf), s.Page("b").(*solidLeaf)
	var damage DamageCollector
	damage.Collect(s)
	paintStack(s)
	s.Show("b")
	damage.Collect(s)
	paintStack(s)
	paints := a.paints + b.paints
	cv := render.New(make([]byte, render.Stride(80)*60), render.Stride(80), 80, 60)
	area := s.Bounds().W * s.Bounds().H
	for range 3 {
		advance(c, 20*time.Millisecond)
		damage.Collect(s)
		cv.Clear(cv.Rect(), revealBG)
		cv.ResetTouched()
		s.Paint(cv)
		if got := cv.ResetTouched(); got != area {
			t.Errorf("a cross-fade step wrote %d pixels, want each of the stack's %d once", got, area)
		}
	}
	if got := a.paints + b.paints - paints; got != 0 {
		t.Errorf("cross-fade steps painted the pages %d times, want the kept layers blended", got)
	}
	advance(c, 20*time.Millisecond)
	damage.Collect(s)
	tile := render.Rect{X: 30, Y: 25, W: 8, H: 4}
	prev := cv.PushClipDevice(tile)
	s.Paint(cv)
	cv.PopClip(prev)
	if got := cv.ResetTouched(); got != tile.W*tile.H {
		t.Errorf("a step clipped to %v wrote %d pixels, want its %d", tile, got, tile.W*tile.H)
	}
}
