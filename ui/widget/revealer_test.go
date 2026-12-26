package widget

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// solidLeaf fills its rect with one color.
type solidLeaf struct {
	node
	sz     Size
	col    render.Color
	paints int
}

func (s *solidLeaf) Measure(axis Axis, forSize int) Sizes { return FixedSizes(s.sz.Along(axis)) }
func (s *solidLeaf) Arrange(r render.Rect)                { s.node.Arrange(r) }
func (s *solidLeaf) Paint(cv *render.Canvas) {
	s.paints++
	cv.FillRect(s.bounds, s.col)
}
func (s *solidLeaf) HitTest(p Point) Widget { return s.HitLeaf(s, p) }

// outsetLeaf fills its rect and a margin around it, the way a card's
// box shadow paints outside the card.
type outsetLeaf struct {
	node
	sz     Size
	outset int
}

func (o *outsetLeaf) Measure(axis Axis, forSize int) Sizes { return FixedSizes(o.sz.Along(axis)) }
func (o *outsetLeaf) Arrange(r render.Rect)                { o.node.Arrange(r) }
func (o *outsetLeaf) Paint(cv *render.Canvas) {
	cv.FillRect(render.UniformInsets(o.outset).Grow(o.bounds), revealFill)
}
func (o *outsetLeaf) HitTest(p Point) Widget   { return o.HitLeaf(o, p) }
func (o *outsetLeaf) paintExtent() render.Rect { return render.UniformInsets(o.outset).Grow(o.bounds) }

// A transformed transition records the child's whole paint, its
// elevation included: halfway through a zoom the margin the child
// paints outside its bounds still shows, rather than dropping at the
// first transformed frame.
func TestATransformKeepsTheChildsPaintOutsideItsBounds(t *testing.T) {
	c := pinAnimClock(t)
	leaf := &outsetLeaf{sz: Size{W: 40, H: 20}, outset: 6}
	r := NewRevealer(leaf)
	c.host(t, r)
	r.SetTransition(RevealZoom)
	SizeWithin(r, Size{W: 80, H: 60})
	r.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	r.motion = 0.5
	r.setProgress(0.5)
	if got := lit(paintReveal(r), render.Rect{X: 27, Y: 28, W: 2, H: 4}); got == 0 {
		t.Fatal("mid-zoom the child painted outside its bounds was dropped")
	}
}

var (
	revealBG   = render.RGB(0, 0, 0)
	revealFill = render.RGB(255, 255, 255)
)

// revealerAt hosts on c and arranges a 40x20 white child revealer at (20, 20) on an
// 80x60 canvas.
func revealerAt(t *testing.T, c *animClock, tr RevealTransition) (*Revealer, *solidLeaf) {
	t.Helper()
	leaf := &solidLeaf{sz: Size{W: 40, H: 20}, col: revealFill}
	r := NewRevealer(leaf)
	c.host(t, r)
	r.SetTransition(tr)
	r.SetDuration(100 * time.Millisecond)
	SizeWithin(r, Size{W: 80, H: 60})
	r.Arrange(render.Rect{X: 20, Y: 20, W: 40, H: 20})
	return r, leaf
}

// shot is a painted 80x60 frame.
type shot []byte

// paintReveal paints r over black.
func paintReveal(r *Revealer) shot {
	data := make([]byte, render.Stride(80)*60)
	cv := render.New(data, render.Stride(80), 80, 60)
	cv.Clear(cv.Rect(), revealBG)
	r.Paint(cv)
	return data
}

// lit counts the pixels brighter than the background inside rect.
func lit(data shot, rect render.Rect) int {
	n := 0
	stride := render.Stride(80)
	for y := rect.Y; y < rect.Y+rect.H; y++ {
		for x := rect.X; x < rect.X+rect.W; x++ {
			if data[y*stride+x*4+2] > 8 { // red channel of BGRA
				n++
			}
		}
	}
	return n
}

// redAt is the red channel at (x, y).
func redAt(data shot, x, y int) uint8 {
	return data[y*render.Stride(80)+x*4+2]
}

// advance steps the pinned clock frame by frame while the next frame
// is due within d.
func advance(c *animClock, d time.Duration) {
	until := c.now().Add(d)
	for {
		wake, ok := c.clock.Next(anim.PaceTimer)
		if !ok || wake.After(until) {
			return
		}
		c.step()
	}
}

func TestRevealerRevealsAndHides(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealFade)
	var landed []bool
	r.SetOnTransitionDone(func(v bool) { landed = append(landed, v) })

	if got := lit(paintReveal(r), render.Rect{W: 80, H: 60}); got != 0 {
		t.Fatalf("a new revealer drew %d px, want hidden", got)
	}
	if sz := SizeWithin(r, Size{W: 80, H: 60}); sz != (Size{W: 40, H: 20}) {
		t.Errorf("hidden fade measures %v, want the full child size held", sz)
	}

	r.SetRevealed(true)
	start := c.now()
	advance(c, 50*time.Millisecond)
	if p, want := r.Progress(), float64(c.now().Sub(start))/float64(100*time.Millisecond); p < want-0.01 || p > want+0.01 || p < 0.3 || p > 0.6 {
		t.Errorf("progress after %v = %v, want %v (linear in time)", c.now().Sub(start), p, want)
	}
	if red := redAt(paintReveal(r), 30, 30); red < 100 || red > 160 {
		t.Errorf("half-faded red = %d, want about half", red)
	}
	if len(landed) != 0 {
		t.Errorf("landed mid-flight: %v", landed)
	}
	c.drive()
	if r.Progress() != 1 || len(landed) != 1 || !landed[0] {
		t.Fatalf("after the enter: progress %v, landings %v", r.Progress(), landed)
	}
	if red := redAt(paintReveal(r), 30, 30); red != 255 {
		t.Errorf("revealed red = %d, want full", red)
	}

	// A reversal mid-exit starts from where it is, the full duration.
	r.SetRevealed(false)
	advance(c, 50*time.Millisecond)
	mid := r.Progress()
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	if p := r.Progress(); p <= mid || p >= 1 {
		t.Errorf("reversed from %v to %v after half the duration, want between", mid, p)
	}
	c.drive()
	if !slicesEqualBool(landed, []bool{true, true}) {
		t.Errorf("landings %v: the interrupted exit must not report", landed)
	}
	r.SetRevealed(true) // already the target
	if c.step() {
		t.Error("asking for the current target scheduled a transition")
	}
}

func slicesEqualBool(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRevealerZeroDurationSnaps(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealZoom)
	r.SetDuration(0)
	landed := 0
	r.SetOnTransitionDone(func(bool) { landed++ })
	r.SetRevealed(true)
	if r.Progress() != 1 || landed != 1 {
		t.Errorf("zero duration: progress %v, %d landings; want an instant landing", r.Progress(), landed)
	}
	if c.step() {
		t.Error("a zero-duration reveal scheduled frames")
	}
}

func TestRevealerNoneTakesNoSpaceHidden(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealNone)
	if sz := SizeWithin(r, Size{W: 80, H: 60}); sz != (Size{}) {
		t.Errorf("hidden none measures %v, want nothing", sz)
	}
	if r.HitTest(Point{X: 30, Y: 30}) != nil {
		t.Error("a hidden child took input")
	}
	r.SetRevealed(true)
	if sz := SizeWithin(r, Size{W: 80, H: 60}); sz != (Size{W: 40, H: 20}) {
		t.Errorf("shown none measures %v", sz)
	}
	if got := redAt(paintReveal(r), 30, 30); got != 255 {
		t.Errorf("none shows at once: red %d", got)
	}
	if r.HitTest(Point{X: 30, Y: 30}) == nil {
		t.Error("a shown child took no input")
	}
}

func TestRevealerSlideStaysInItsSlot(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealSlideUp)
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	cv := paintReveal(r)
	// Entering from below: the bottom of the slot shows, the top not yet.
	if redAt(cv, 30, 38) != 255 || redAt(cv, 30, 22) != 0 {
		t.Errorf("mid-slide: bottom red %d, top red %d; want the child entering from below",
			redAt(cv, 30, 38), redAt(cv, 30, 22))
	}
	if got := lit(cv, render.Rect{X: 20, Y: 40, W: 40, H: 20}); got != 0 {
		t.Errorf("%d px drawn below the slot; a slide is clipped to it", got)
	}
}

func TestRevealerTransformsAndDamage(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealZoom)
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	cv := paintReveal(r)
	if redAt(cv, 40, 30) == 0 {
		t.Error("a half zoom drew nothing at the center")
	}
	if redAt(cv, 21, 21) != 0 {
		t.Error("a half zoom reached the corner")
	}

	// A bounce overshoots its slot near the end; the damage covers it,
	// and the frame after repaints what the overshoot left behind.
	b, _ := revealerAt(t, c, RevealBounce)
	b.SetRevealed(true)
	advance(c, 85*time.Millisecond) // the last frame before landing, still overshooting
	cv = paintReveal(b)
	if got := lit(cv, render.Rect{X: 0, Y: 0, W: 80, H: 20}); got == 0 {
		t.Error("the bounce's overshoot drew nothing above the slot")
	}
	CollectDamage(b)
	c.step() // landed: the slot alone draws now
	if b.Progress() != 1 {
		t.Fatalf("progress %v after one more frame, want the landing", b.Progress())
	}
	rects, any := CollectDamage(b)
	if !any || !coversRect(rects, render.Rect{X: 20, Y: 19, W: 40, H: 1}) {
		t.Errorf("damage %v misses the overshoot above the slot", rects)
	}
}

func coversRect(rects []render.Rect, want render.Rect) bool {
	for _, r := range rects {
		if r.Intersect(want) == want {
			return true
		}
	}
	return false
}

func TestRevealerGenieCollapsesTowardItsEdge(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealGenie)
	r.SetGenieEdge(EdgeTop)
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	cv := paintReveal(r)
	if redAt(cv, 40, 20) == 0 || redAt(cv, 40, 38) != 0 {
		t.Errorf("a genie toward the top: top red %d, bottom red %d", redAt(cv, 40, 20), redAt(cv, 40, 38))
	}
}

func TestRevealerFinishLandsAtOnce(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealFade)
	var landed []bool
	r.SetOnTransitionDone(func(v bool) { landed = append(landed, v) })
	r.Finish() // nothing running
	if len(landed) != 0 {
		t.Fatalf("Finish with nothing running reported %v", landed)
	}
	r.SetRevealed(true)
	advance(c, 30*time.Millisecond)
	r.Finish()
	if r.Progress() != 1 || !slicesEqualBool(landed, []bool{true}) {
		t.Errorf("after Finish: progress %v, landings %v", r.Progress(), landed)
	}
	if c.step() {
		t.Error("the finished tween kept running")
	}
}

// collapsingAt is revealerAt with a collapsing slide, laid out like a
// box would: measured, then arranged at (20, 20) in what it measured.
func collapsingAt(t *testing.T, c *animClock, tr RevealTransition) (*Revealer, *solidLeaf) {
	t.Helper()
	r, leaf := revealerAt(t, c, tr)
	r.SetCollapse(true)
	relayout(r)
	return r, leaf
}

func relayout(r *Revealer) Size {
	sz := SizeWithin(r, Size{W: 80, H: 60})
	r.Arrange(render.Rect{X: 20, Y: 20, W: sz.W, H: sz.H})
	return sz
}

func TestRevealerCollapsingSlideGrowsWithItsProgress(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := collapsingAt(t, c, RevealSlideDown)
	if sz := relayout(r); sz != (Size{W: 40}) {
		t.Errorf("hidden collapsing slide measures %v, want no height", sz)
	}
	if !r.Collapse() {
		t.Error("Collapse does not report SetCollapse")
	}
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	sz := relayout(r)
	if sz.W != 40 || sz.H < 15 || sz.H > 19 {
		t.Fatalf("half way through the slide it measures %v, want the eased-out slot most of the child's 20px height", sz)
	}
	// The child rests at the slot's start, full size, so it records
	// once; entering from above, its bottom rides the slot's bottom in
	// paint.
	if want := (render.Rect{X: 20, Y: 20, W: 40, H: 20}); leaf.bounds != want {
		t.Errorf("child arranged at %v, want %v", leaf.bounds, want)
	}
	cv := paintReveal(r)
	if redAt(cv, 30, 20+sz.H-1) != 255 {
		t.Error("the slot's last row is not drawn")
	}
	if got := lit(cv, render.Rect{X: 20, Y: 20 + sz.H, W: 40, H: 20}); got != 0 {
		t.Errorf("%d px drawn below the slot; the child is clipped to it", got)
	}
	if got := lit(cv, render.Rect{X: 20, Y: 0, W: 40, H: 20}); got != 0 {
		t.Errorf("%d px drawn above the slot; the child is clipped to it", got)
	}
	if r.HitTest(Point{X: 30, Y: 19}) != nil {
		t.Error("the child took input outside the slot")
	}
	if r.HitTest(Point{X: 30, Y: 20}) == nil {
		t.Error("the slot took no input")
	}
	c.drive()
	if sz := relayout(r); sz != (Size{W: 40, H: 20}) {
		t.Errorf("revealed measures %v, want the child", sz)
	}
	if leaf.bounds != (render.Rect{X: 20, Y: 20, W: 40, H: 20}) {
		t.Errorf("revealed child at %v", leaf.bounds)
	}
}

// halvesLeaf is a 40x20 child whose first half along its slide is red
// and its second blue, so a slot that shows part of it shows which.
type halvesLeaf struct {
	solidLeaf
	vertical bool
}

func (h *halvesLeaf) Paint(cv *render.Canvas) {
	h.paints++
	first, second := h.bounds, h.bounds
	if h.vertical {
		first.H /= 2
		second.Y, second.H = first.Y+first.H, h.bounds.H-first.H
	} else {
		first.W /= 2
		second.X, second.W = first.X+first.W, h.bounds.W-first.W
	}
	cv.FillRect(first, render.RGB(255, 0, 0))
	cv.FillRect(second, render.RGB(0, 0, 255))
}

// A collapsing slide shows its leading edge in the growing slot: from
// above or the left the child's far half, from below or the right its
// near half, drawn from the child it recorded once, at rest in the
// slot's start, while it slides.
func TestRevealerCollapsingSlidesShowTheirLeadingEdge(t *testing.T) {
	c := pinAnimClock(t)
	for _, tc := range []struct {
		tr  RevealTransition
		red bool
	}{
		{RevealSlideUp, true},
		{RevealSlideDown, false},
		{RevealSlideLeft, true},
		{RevealSlideRight, false},
	} {
		leaf := &halvesLeaf{vertical: tc.tr == RevealSlideUp || tc.tr == RevealSlideDown}
		leaf.sz = Size{W: 40, H: 20}
		r := NewRevealer(leaf)
		c.host(t, r)
		r.SetTransition(tc.tr)
		r.SetDuration(100 * time.Millisecond)
		r.SetCollapse(true)
		relayout(r)
		r.SetRevealed(true)
		frames := 0
		for _, d := range []time.Duration{40, 20, 20} {
			advance(c, d*time.Millisecond)
			relayout(r)
			paintReveal(r)
			frames++
		}
		sz := relayout(r)
		cv := paintReveal(r)
		if leaf.bounds != (render.Rect{X: 20, Y: 20, W: 40, H: 20}) {
			t.Errorf("transition %d: child arranged at %v, want its rest in the slot", tc.tr, leaf.bounds)
		}
		mid := render.Rect{X: 20, Y: 20, W: sz.W, H: sz.H}
		x, y := mid.X+mid.W/2, mid.Y+mid.H/2
		if got := redAt(cv, x, y) == 255; got != tc.red {
			t.Errorf("transition %d: the slot %v shows red %v at its middle, want %v", tc.tr, mid, got, tc.red)
		}
		if leaf.paints != 1 {
			t.Errorf("transition %d: the child painted %d times over %d frames of its slide, want once", tc.tr, leaf.paints, frames+1)
		}
		c.drive()
	}
}

func TestRevealerCollapseLeavesOtherTransitionsTheirSlot(t *testing.T) {
	c := pinAnimClock(t)
	for _, tr := range []RevealTransition{RevealFade, RevealZoom} {
		r, leaf := collapsingAt(t, c, tr)
		if sz := relayout(r); sz != (Size{W: 40, H: 20}) {
			t.Errorf("hidden collapsing transition %d measures %v, want the child held", tr, sz)
		}
		if leaf.bounds != (render.Rect{X: 20, Y: 20, W: 40, H: 20}) {
			t.Errorf("transition %d child at %v", tr, leaf.bounds)
		}
	}
	r, _ := collapsingAt(t, c, RevealSlideDown)
	r.SetCollapse(false)
	if r.Collapse() {
		t.Error("Collapse reports true after SetCollapse(false)")
	}
	if sz := relayout(r); sz != (Size{W: 40, H: 20}) {
		t.Errorf("an uncollapsed hidden slide measures %v, want the child held", sz)
	}
}

// Tab skips a hidden revealer's content and reaches a shown one's.
func TestHiddenRevealerContentTakesNoFocus(t *testing.T) {
	face := goldenFace(t)
	before := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "before", 0), 4, 4)
	inner := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "inner", 0), 4, 4)
	after := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "after", 0), 4, 4)
	rv := NewRevealer(inner)
	root := NewBox(Column, 0, 0).Append(before, false).Append(rv, false).Append(after, false)
	arrangeStill(t, root, 200, 200)
	r := &Router{Root: root}
	r.SetFocus(before)
	r.FocusNext()
	if r.Focused() != Widget(after) {
		t.Fatal("Tab landed in a hidden revealer")
	}
	rv.SetRevealed(true)
	arrangeTree(t, root, 200, 200)
	r.SetFocus(before)
	r.FocusNext()
	if r.Focused() != Widget(inner) {
		t.Error("Tab skipped a shown revealer's content")
	}
}

func surfaceFadeFor(t *testing.T, root Widget) *[]float64 {
	t.Helper()
	alphas := new([]float64)
	SetSurfaceFade(func(w Widget, a float64) bool {
		if w != root {
			return false
		}
		*alphas = append(*alphas, a)
		return true
	})
	t.Cleanup(func() { SetSurfaceFade(nil) })
	return alphas
}

func driveFrames(c *animClock, r *Revealer) (frames int) {
	for c.step() {
		frames++
		if _, any := CollectDamage(r); any {
			paintReveal(r)
		}
	}
	return frames
}

func TestRevealerFadeAtItsSurfaceRootPaintsNoChild(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealFade)
	alphas := surfaceFadeFor(t, r)
	r.SetRevealed(true)
	r.Finish()
	if red := redAt(paintReveal(r), 30, 30); red != 255 {
		t.Fatalf("revealed red = %d, want full", red)
	}
	CollectDamage(r)
	leaf.paints = 0
	*alphas = nil

	r.SetRevealed(false)
	if frames := driveFrames(c, r); frames < 3 {
		t.Fatalf("the fade ran %d frames", frames)
	}
	if leaf.paints != 0 {
		t.Errorf("a surface fade out painted the child %d times, want 0", leaf.paints)
	}
	if n := len(*alphas); n < 3 || (*alphas)[n-1] != 0 {
		t.Errorf("surface alphas %v, want a run ending at 0", *alphas)
	}
	for i := 1; i < len(*alphas); i++ {
		if (*alphas)[i] > (*alphas)[i-1] {
			t.Fatalf("surface alphas %v rise during a fade out", *alphas)
		}
	}

	*alphas = nil
	r.SetRevealed(true)
	driveFrames(c, r)
	if leaf.paints != 0 {
		t.Errorf("a surface fade back in painted the child %d times, want 0", leaf.paints)
	}
	if n := len(*alphas); n == 0 || (*alphas)[n-1] != 1 {
		t.Errorf("surface alphas %v, want a run ending at 1", *alphas)
	}
}

// A fade the surface does not take paints through its frames from the
// child it recorded once, composited at the fade's opacity.
func TestRevealerFadeWithoutSurfaceAlphaCompositesTheChildItRecorded(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealFade)
	SetSurfaceFade(func(Widget, float64) bool { return false })
	t.Cleanup(func() { SetSurfaceFade(nil) })
	r.SetRevealed(true)
	r.Finish()
	paintReveal(r)
	CollectDamage(r)
	leaf.paints = 0

	r.SetRevealed(false)
	advance(c, 50*time.Millisecond)
	if red := redAt(paintReveal(r), 30, 30); red < 100 || red > 160 {
		t.Errorf("half-faded red = %d, want about half", red)
	}
	if frames := driveFrames(c, r); leaf.paints != 1 {
		t.Errorf("a fade without surface alpha painted the child %d times over %d frames, want once", leaf.paints, frames+1)
	}
}

func TestRevealerLeavingTheSurfaceFadeRestoresItsAlpha(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealFade)
	alphas := surfaceFadeFor(t, r)
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	r.SetTransition(RevealSlideUp)
	paintReveal(r)
	if n := len(*alphas); n == 0 || (*alphas)[n-1] != 1 {
		t.Errorf("surface alphas %v after the fade gave way to a slide, want the last at 1", *alphas)
	}
}

func stepTransform(c *animClock, r *Revealer) (frames int) {
	for c.step() && r.Progress() < 1 {
		frames++
		if _, any := CollectDamage(r); any {
			paintReveal(r)
		}
	}
	return frames
}

func TestRevealerTransformPaintsItsChildOnce(t *testing.T) {
	for _, tr := range []RevealTransition{RevealZoom, RevealFlip, RevealSlideUp} {
		c := pinAnimClock(t)
		r, leaf := revealerAt(t, c, tr)
		r.SetRevealed(true)
		if frames := stepTransform(c, r); frames < 3 {
			t.Fatalf("transition %d ran %d frames", tr, frames)
		}
		if leaf.paints != 1 {
			t.Errorf("transition %d painted the child %d times, want once", tr, leaf.paints)
		}
	}
}

func TestRevealerReusedLayerCompositesAsRepainted(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealZoom)
	r.SetRevealed(true)
	advance(c, 30*time.Millisecond)
	paintReveal(r)
	advance(c, 30*time.Millisecond)
	reused := paintReveal(r)
	if leaf.paints != 1 {
		t.Fatalf("the second frame painted the child %d times in all, want once", leaf.paints)
	}
	RepaintKeptLayers()
	repainted := paintReveal(r)
	if leaf.paints != 2 {
		t.Errorf("after RepaintKeptLayers the child painted %d times in all, want twice", leaf.paints)
	}
	if lit(reused, render.Rect{W: 80, H: 60}) == 0 || string(reused) != string(repainted) {
		t.Error("the reused layer composites differently from a repainted one")
	}
}

func TestRevealerChildDamageRecordsItsLayerAgain(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealZoom)
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	paintReveal(r)
	CollectDamage(r)
	leaf.col = render.RGB(0, 0, 255)
	leaf.Invalidate()
	advance(c, 10*time.Millisecond)
	CollectDamage(r)
	shot := paintReveal(r)
	if leaf.paints != 2 {
		t.Errorf("a damaged child painted %d times in all, want twice", leaf.paints)
	}
	if red := redAt(shot, 40, 30); red != 0 {
		t.Errorf("red = %d after the child turned blue, want the new color composited", red)
	}
}

func TestRevealerLayerIsReusedOnlyByItsOwnList(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealZoom)
	r.SetRevealed(true)
	advance(c, 30*time.Millisecond)
	a, b := render.NewRecorder(80, 60, render.DeviceScale{Num: 1, Denom: 1}), render.NewRecorder(80, 60, render.DeviceScale{Num: 1, Denom: 1})
	defer a.Recording().End()
	defer b.Recording().End()
	frame := func(rec *render.Canvas) shot {
		rec.ResetRecorder(80, 60, render.DeviceScale{Num: 1, Denom: 1})
		rec.Clear(rec.Rect(), revealBG)
		r.Paint(rec)
		data := make([]byte, render.Stride(80)*60)
		rec.Recording().Raster(render.New(data, render.Stride(80), 80, 60))
		return data
	}
	frame(a)
	advance(c, 30*time.Millisecond)
	leaf.paints = 0
	got := frame(a)
	if leaf.paints != 0 {
		t.Errorf("the List that last played the layer repainted the child %d times", leaf.paints)
	}
	want := frame(b)
	if leaf.paints != 1 {
		t.Errorf("another List painted the child %d times, want it recorded again", leaf.paints)
	}
	if lit(want, render.Rect{W: 80, H: 60}) == 0 || string(got) != string(want) {
		t.Error("a List reusing the layer composites differently from one recording it again")
	}
}

func TestRevealerFadeFromHiddenAtItsSurfaceRootPaintsNoChild(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealFade)
	alphas := surfaceFadeFor(t, r)
	paintReveal(r)
	if n := len(*alphas); n == 0 || (*alphas)[n-1] != 0 {
		t.Fatalf("surface alphas %v for a hidden revealer, want the last at 0", *alphas)
	}
	CollectDamage(r)
	leaf.paints = 0
	r.SetRevealed(true)
	if frames := driveFrames(c, r); frames < 3 {
		t.Fatalf("the fade ran %d frames", frames)
	}
	if leaf.paints != 0 {
		t.Errorf("a surface fade in from hidden painted the child %d times, want 0", leaf.paints)
	}
}

func TestRevealerFadeInStartsAtItsFadeFrom(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealFade)
	r.SetFadeFrom(0.4)
	r.SetRevealed(true)
	if p := r.Progress(); p != 0.4 {
		t.Fatalf("progress = %v as the reveal starts, want 0.4", p)
	}
	if red := redAt(paintReveal(r), 30, 30); red < 95 || red > 110 {
		t.Errorf("first frame red = %d, want about 0.4 of full", red)
	}
	advance(c, 50*time.Millisecond)
	if p := r.Progress(); p < 0.65 || p > 0.75 {
		t.Errorf("progress = %v halfway, want about 0.7: the fade runs from 0.4 over the whole duration", p)
	}
	c.drive()
	if p := r.Progress(); p != 1 {
		t.Errorf("progress = %v after the fade, want 1", p)
	}

	r.SetRevealed(false)
	advance(c, 80*time.Millisecond)
	if p := r.Progress(); p <= 0 || p >= 0.4 {
		t.Errorf("progress = %v late in a fade out, want it below the fade in's start", p)
	}
}

func TestRevealerFadeFromStartsASurfaceFade(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealFade)
	alphas := surfaceFadeFor(t, r)
	r.SetFadeFrom(0.4)
	r.SetRevealed(true)
	if len(*alphas) == 0 || (*alphas)[0] != 0.4 {
		t.Errorf("surface alphas %v, want the fade to start at 0.4", *alphas)
	}
}

func TestRevealerFadeFromLeavesTransformsAndReversalsAlone(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealZoom)
	r.SetFadeFrom(0.4)
	r.SetRevealed(true)
	if p := r.Progress(); p != 0 {
		t.Errorf("a zoom starts at progress %v, want 0", p)
	}
	c.clock.SetMotion(anim.MotionReduced)
	r.Finish()
	r.SetRevealed(false)
	advance(c, 80*time.Millisecond)
	mid := r.Progress()
	r.SetRevealed(true)
	if p := r.Progress(); p != mid {
		t.Errorf("a reversal mid fade out jumped from %v to %v", mid, p)
	}
	r.Finish()
	r.SetRevealed(false)
	r.Finish()
	r.SetRevealed(true)
	if p := r.Progress(); p != 0.4 {
		t.Errorf("a zoom under reduced motion fades in from %v, want 0.4", p)
	}
}

func TestRevealerFadeFromClamps(t *testing.T) {
	r := NewRevealer(nil)
	if r.SetFadeFrom(-1); r.FadeFrom() != 0 {
		t.Errorf("FadeFrom = %v after -1, want 0", r.FadeFrom())
	}
	if r.SetFadeFrom(2); r.FadeFrom() != 1 {
		t.Errorf("FadeFrom = %v after 2, want 1", r.FadeFrom())
	}
}

func TestRevealerTransformLandsWithoutPaintingItsChildAgain(t *testing.T) {
	for _, tr := range []RevealTransition{RevealZoom, RevealFlip, RevealSlideUp} {
		c := pinAnimClock(t)
		r, leaf := revealerAt(t, c, tr)
		r.SetRevealed(true)
		var landed shot
		for c.step() {
			if _, any := CollectDamage(r); any {
				landed = paintReveal(r)
			}
		}
		if r.Progress() != 1 {
			t.Fatalf("transition %d stopped at %v", tr, r.Progress())
		}
		if leaf.paints != 1 {
			t.Errorf("transition %d painted the child %d times through its landing, want once", tr, leaf.paints)
		}
		rest, _ := revealerAt(t, c, tr)
		rest.SetRevealed(true)
		rest.Finish()
		if want := paintReveal(rest); lit(want, render.Rect{W: 80, H: 60}) == 0 || string(landed) != string(want) {
			t.Errorf("transition %d landed differently from a revealer at rest", tr)
		}
		if r.layer != nil {
			t.Errorf("transition %d kept its layer after landing", tr)
		}
	}
}

func TestRevealerLandingInAListCompositesBeforeItsLayerIsFreed(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealZoom)
	r.SetRevealed(true)
	rec := render.NewRecorder(80, 60, render.DeviceScale{Num: 1, Denom: 1})
	var got shot
	for c.step() {
		if _, any := CollectDamage(r); !any {
			continue
		}
		rec.ResetRecorder(80, 60, render.DeviceScale{Num: 1, Denom: 1})
		rec.Clear(rec.Rect(), revealBG)
		r.Paint(rec)
		got = make([]byte, render.Stride(80)*60)
		rec.Recording().Raster(render.New(got, render.Stride(80), 80, 60))
	}
	rec.Recording().End()
	if leaf.paints != 1 {
		t.Errorf("a recorded zoom painted the child %d times through its landing, want once", leaf.paints)
	}
	rest, _ := revealerAt(t, c, RevealZoom)
	rest.SetRevealed(true)
	rest.Finish()
	if want := paintReveal(rest); string(got) != string(want) {
		t.Error("the List of the landing frame composites differently from a revealer at rest")
	}
}

func TestRevealerRootFadeInFromHiddenPaintsItsChildOnce(t *testing.T) {
	c := pinAnimClock(t)
	r, leaf := revealerAt(t, c, RevealFade)
	alphas := surfaceFadeFor(t, r)
	CollectDamage(r)
	paintReveal(r)
	r.SetRevealed(true)
	driveFrames(c, r)
	if leaf.paints != 1 {
		t.Errorf("a surface fade in from a fresh hidden revealer painted the child %d times, want once", leaf.paints)
	}
	if n := len(*alphas); n == 0 || (*alphas)[0] != 0 || (*alphas)[n-1] != 1 {
		t.Errorf("surface alphas %v, want a run from 0 to 1", *alphas)
	}
}

func TestRevealerLiftLeavesEnlargingWhileItFades(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealLift)
	r.SetDuration(0)
	r.SetRevealed(true)
	r.SetDuration(100 * time.Millisecond)
	b := r.bounds
	lastScale, lastAlpha := 0.0, 2.0
	for p := 1.0; p >= 0; p -= 0.05 {
		m, alpha, clip := transitionTransform(RevealLift, r.edge, b, p, motionCurve(RevealLift)(p))
		got := m.MapBounds(b)
		scale := float64(got.W) / float64(b.W)
		if clip || scale < lastScale || alpha > lastAlpha {
			t.Fatalf("at %v: scale %v after %v, alpha %v after %v, clip %v", p, scale, lastScale, alpha, lastAlpha, clip)
		}
		lastScale, lastAlpha = scale, alpha
	}
	if m, alpha, _ := transitionTransform(RevealLift, r.edge, b, 0, 0); m.MapBounds(b) != (render.Rect{X: 18, Y: 19, W: 44, H: 22}) || alpha != 0 {
		t.Errorf("hidden: %v at alpha %v, want LiftScale about the center, transparent", m.MapBounds(b), alpha)
	}
	if m, alpha, _ := transitionTransform(RevealLift, r.edge, b, 1, 1); m.MapBounds(b) != b || alpha != 1 {
		t.Errorf("at rest: %v at alpha %v", m.MapBounds(b), alpha)
	}

	r.SetRevealed(false)
	advance(c, 50*time.Millisecond)
	cv := paintReveal(r)
	if got := lit(cv, render.Rect{X: 0, Y: 0, W: 80, H: 20}); got == 0 {
		t.Error("a lifting exit drew nothing above its slot")
	}
	if red := redAt(cv, 40, 30); red == 0 || red == 255 {
		t.Errorf("mid-exit red %d, want part faded", red)
	}
	c.drive()
	if got := lit(paintReveal(r), render.Rect{W: 80, H: 60}); got != 0 {
		t.Errorf("a landed lift still draws %d px", got)
	}
}

func TestRevealerLiftUnderReducedMotionOnlyFades(t *testing.T) {
	c := pinAnimClock(t)
	c.clock.SetMotion(anim.MotionReduced)
	r, _ := revealerAt(t, c, RevealLift)
	r.SetDuration(0)
	r.SetRevealed(true)
	r.SetDuration(100 * time.Millisecond)
	r.SetRevealed(false)
	advance(c, 50*time.Millisecond)
	cv := paintReveal(r)
	if got := lit(cv, render.Rect{X: 0, Y: 0, W: 80, H: 20}); got != 0 {
		t.Errorf("a reduced lift drew %d px outside its slot", got)
	}
	if red := redAt(cv, 40, 30); red == 0 || red == 255 {
		t.Errorf("mid-exit red %d, want part faded", red)
	}
}

func TestRevealerLiftAtItsSurfaceRootFadesTheSurfaceAndScalesTheChild(t *testing.T) {
	c := pinAnimClock(t)
	r, _ := revealerAt(t, c, RevealLift)
	alphas := surfaceFadeFor(t, r)
	r.SetDuration(0)
	r.SetRevealed(true)
	r.SetDuration(100 * time.Millisecond)
	paintReveal(r)
	CollectDamage(r)
	*alphas = nil

	r.SetRevealed(false)
	advance(c, 50*time.Millisecond)
	cv := paintReveal(r)
	if got := lit(cv, render.Rect{X: 0, Y: 0, W: 80, H: 20}); got == 0 {
		t.Error("a lifting exit at its surface root drew nothing above its slot")
	}
	if red := redAt(cv, 40, 30); red != 255 {
		t.Errorf("mid-exit red %d, want the paint opaque with the surface carrying the fade", red)
	}
	driveFrames(c, r)
	if n := len(*alphas); n < 3 || (*alphas)[n-1] != 0 {
		t.Fatalf("surface alphas %v, want a run ending at 0", *alphas)
	}
	for i := 1; i < len(*alphas); i++ {
		if (*alphas)[i] > (*alphas)[i-1] {
			t.Fatalf("surface alphas %v rise during a lift out", *alphas)
		}
	}

	*alphas = nil
	r.SetRevealed(true)
	advance(c, 50*time.Millisecond)
	if got := lit(paintReveal(r), render.Rect{X: 0, Y: 0, W: 80, H: 20}); got == 0 {
		t.Error("a lift back in from hidden at its surface root drew nothing past its slot")
	}
	driveFrames(c, r)
	if n := len(*alphas); n == 0 || (*alphas)[n-1] != 1 {
		t.Errorf("surface alphas %v, want a run ending at 1", *alphas)
	}
}

// Halfway out, a revealer's blur shape is its child's carried where the
// frame draws it: a zoom shrinks it about its center, a genie toward the
// edge it collapses into, a flip narrows it, a slide moves it and cuts
// it to its slot, and a rotation or swing turns it, never past what it
// covers. At rest it is the child's own, hidden it is nothing.
func TestRevealerBlurShapeFollowsItsTransition(t *testing.T) {
	slot := render.Rect{X: 20, Y: 20, W: 40, H: 20}
	half := func(t *testing.T, tr RevealTransition) (*Revealer, []render.Rect) {
		t.Helper()
		c := pinAnimClock(t)
		r, _ := revealerAt(t, c, tr)
		r.SetGenieEdge(EdgeTop)
		r.SetRevealed(true)
		r.Finish()
		if got := r.BackdropRegion(); !slices.Equal(got, []render.Rect{slot}) {
			t.Fatalf("at rest the blur shape is %v, want the slot %v", got, slot)
		}
		r.SetRevealed(false)
		advance(c, 50*time.Millisecond)
		return r, r.BackdropRegion()
	}
	span := func(region []render.Rect) render.Rect {
		var b render.Rect
		for _, r := range region {
			b = b.Union(r)
		}
		return b
	}
	for _, tc := range []struct {
		tr   RevealTransition
		want func(b render.Rect) bool
	}{
		{RevealZoom, func(b render.Rect) bool { return b.W < slot.W && b.H < slot.H && b.X+b.W/2 == 40 && b.Y+b.H/2 == 30 }},
		{RevealGenie, func(b render.Rect) bool { return b.Y == slot.Y && b.H < slot.H && b.W < slot.W }},
		{RevealFlip, func(b render.Rect) bool { return b.W < slot.W && b.H == slot.H }},
		{RevealSlideUp, func(b render.Rect) bool { return b.Y > slot.Y && b.Y+b.H == slot.Y+slot.H && b.W == slot.W }},
		{RevealRotate, func(b render.Rect) bool { return !b.Empty() && b != slot }},
		{RevealSwingDown, func(b render.Rect) bool { return !b.Empty() && b != slot }},
	} {
		t.Run(fmt.Sprint(tc.tr), func(t *testing.T) {
			r, region := half(t, tc.tr)
			b := span(region)
			if !tc.want(b) {
				t.Errorf("halfway out the blur shape spans %+v (%v), not where the frame draws the child", b, region)
			}
			if tc.tr == RevealRotate || tc.tr == RevealSwingDown {
				m, _, _ := r.transform(r.bounds)
				if covers := m.MapBounds(slot); b.Intersect(covers) != b {
					t.Errorf("the turned blur shape %+v leaves what the child covers, %+v", b, covers)
				}
			}
			c := pinAnimClock(t)
			c.host(t, r)
			r.Finish()
			if got := r.BackdropRegion(); got != nil {
				t.Errorf("hidden, the blur shape is %v, want none", got)
			}
		})
	}
}

// Every transition whose opacity is its progress fades through the
// surface at a surface's root, so the compositor fades the blur behind
// it too; a slide, which never fades, does not.
func TestRevealerMovingTransitionsFadeThroughTheirSurface(t *testing.T) {
	for _, tr := range []RevealTransition{RevealZoom, RevealGenie, RevealFlip, RevealRotate, RevealSwingUp, RevealBounce, RevealSlideDown} {
		t.Run(fmt.Sprint(tr), func(t *testing.T) {
			c := pinAnimClock(t)
			r, _ := revealerAt(t, c, tr)
			alphas := surfaceFadeFor(t, r)
			r.SetRevealed(true)
			advance(c, 50*time.Millisecond)
			slide := tr == RevealSlideDown
			if got := len(*alphas) > 0; got == slide {
				t.Errorf("transition %v handed the surface %v", tr, *alphas)
			}
		})
	}
}

// nestedRevealers hosts on c a row that lays nothing out, holding a
// hidden collapsing slide it never arranges: the slide is linked to the
// row, the fade inside it is not, as a bar button's hidden label holder
// leaves its label.
func nestedRevealers(t *testing.T, c *animClock) (outer, inner *Revealer) {
	t.Helper()
	inner = NewRevealer(&solidLeaf{sz: Size{W: 40, H: 20}, col: revealFill})
	inner.SetTransition(RevealFade)
	inner.SetDuration(100 * time.Millisecond)
	outer = NewRevealer(inner)
	outer.SetTransition(RevealSlideLeft)
	outer.SetCollapse(true)
	outer.SetDuration(100 * time.Millisecond)
	outer.SetVisible(false)
	row := NewBox(Row, 0, 0)
	row.Append(outer, false)
	c.host(t, row)
	row.Arrange(render.Rect{})
	return outer, inner
}

// A revealer nested inside one that is starting with it takes its first
// step on the same frame, however hidden the two were before.
func TestANestedRevealerStepsWithTheOneAroundIt(t *testing.T) {
	c := pinAnimClock(t)
	outer, inner := nestedRevealers(t, c)
	outer.SetRevealed(true)
	inner.SetRevealed(true)
	if !c.step() {
		t.Fatal("the reveal scheduled no frame")
	}
	if outer.Progress() == 0 {
		t.Fatal("one frame in the reveal has not moved")
	}
	if inner.Progress() != outer.Progress() {
		t.Errorf("one frame in the reveal's slide is at %v and the fade inside it at %v, want the same step", outer.Progress(), inner.Progress())
	}
}

// One started a frame later trails the one that started first by exactly
// that frame.
func TestANestedRevealerStartedLaterTrailsByAFrame(t *testing.T) {
	c := pinAnimClock(t)
	outer, inner := nestedRevealers(t, c)
	outer.SetRevealed(true)
	if inner.Progress() != 0 {
		t.Fatalf("the fade inside a slide it has not started with is at %v, want hidden", inner.Progress())
	}
	if !c.step() {
		t.Fatal("the reveal scheduled no frame")
	}
	first := outer.Progress()
	inner.SetRevealed(true)
	if !c.step() {
		t.Fatal("the nested reveal scheduled no frame")
	}
	if inner.Progress() != first {
		t.Errorf("the nested reveal's first step is %v, want the %v of the frame its parent took first", inner.Progress(), first)
	}
	if outer.Progress() == first {
		t.Errorf("the parent held at %v while the nested reveal began", first)
	}
}

// A revealer shown before any layout placed it reads no style for its
// ink: it has no bounds to ink yet, and its first arrange settles that.
// Styled there, in a part built before the tree it joins, it was styled
// under no ancestors and again once its container linked it (#577).
// Laid out, it is styled once and bounded.
func TestARevealerShownBeforeItsFirstLayoutStylesNothingYet(t *testing.T) {
	face := entryFace(t)
	r := NewRevealer(NewLabel(TextFace{Font: face, Px: 14}, "shown", 0))
	part := NewBox(Row, 0, 0).Append(r, false)
	SetParents(part, r)
	r.SetDuration(0)
	r.SetRevealed(true)
	if r.Progress() != 1 {
		t.Fatalf("the revealer rests at %v, want it shown", r.Progress())
	}
	if got := RestyleCount(r); got != 0 {
		t.Errorf("showing a revealer no layout placed styled %d widgets, want none until a layout reaches it", got)
	}
	farColumn(t, part)
	if got := RestyleCount(r); got == 0 {
		t.Error("the revealer's first layout styled nothing, want it styled")
	}
	if got := RestyledAgainCount(r); got != 0 {
		t.Errorf("the revealer's first layout styled %d widgets again, want each once", got)
	}
	if !nodeOf(r).inkClosed {
		t.Error("the revealer is left unbounded after its first layout")
	}
}
