package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/anim"
)

// resizeTree is a flat column holding a fixed 40x20 box at its top left,
// arranged at w x h and drained.
func resizeTree(t *testing.T, w, h int) *Box {
	t.Helper()
	root := NewBox(Column, 0, 0)
	root.AppendAligned(newStub(40, 20), false, AlignStart)
	arrangeTree(t, root, w, h)
	CollectDamage(root)
	return root
}

// A container that paints only its CSS box and its children owes, when
// its origin stays and its size changes, the bands between its old and
// new right and bottom edges, not its whole ink: what it holds that kept
// its place stays as it was.
func TestAContainerResizedInPlaceOwesTheBandsItsEdgesCrossed(t *testing.T) {
	root := resizeTree(t, 300, 200)
	root.Arrange(render.Rect{W: 260, H: 230})
	rects, _ := CollectDamage(root)
	right, bottom := render.Rect{X: 260, W: 40, H: 230}, render.Rect{Y: 200, W: 300, H: 30}
	for _, r := range rects {
		if r.Intersect(render.Rect{W: 40, H: 20}) != (render.Rect{}) {
			t.Errorf("the resize owes %v over the child that kept its place", r)
		}
		if !holds(right, r) && !holds(bottom, r) {
			t.Errorf("the resize owes %v, outside the bands %v and %v", r, right, bottom)
		}
	}
	if !covered(rects, render.Rect{X: 260, W: 40, H: 200}) || !covered(rects, render.Rect{Y: 200, W: 260, H: 30}) {
		t.Errorf("the resize owes %v, short of the bands its edges crossed", rects)
	}
}

// A container that moves owes its whole ink, old and new.
func TestAContainerMovedOwesItsWholeInk(t *testing.T) {
	root := resizeTree(t, 300, 200)
	root.Arrange(render.Rect{X: 10, W: 300, H: 200})
	rects, _ := CollectDamage(root)
	if !covered(rects, render.Rect{W: 310, H: 200}) {
		t.Errorf("a moved container owes %v, want its old and new rects", rects)
	}
}

// Past the rect cap, the rects a moved container's descendants owe
// inside its own are dropped rather than the whole list collapsing into
// its bounding box with a band far from them.
func TestCoveredRectsDropBeforeTheCapCollapses(t *testing.T) {
	var c DamageCollector
	c.rects = append(c.rects, render.Rect{X: 100, W: 200, H: 400}, render.Rect{X: 990, W: 10, H: 800})
	for i := range maxDamageRects {
		c.rects = append(c.rects, render.Rect{X: 110, Y: 10 * i, W: 50, H: 8})
	}
	if !c.dropCovered() {
		t.Fatal("rects held by one another did not fit the cap once dropped")
	}
	if len(c.rects) != 2 {
		t.Errorf("%d rects left, want the container's and the band", len(c.rects))
	}
}

func holds(r, o render.Rect) bool { return r.Intersect(o) == o }

// covered reports whether the rects together hold every pixel of r.
func covered(rects []render.Rect, r render.Rect) bool {
	left := []render.Rect{r}
	for _, d := range rects {
		var next []render.Rect
		for _, l := range left {
			next = append(next, l.Subtract(d)...)
		}
		left = next
	}
	return len(left) == 0
}

// A clamp resized in place keeps its child's inset on the device pixel
// grid, so its child moves by whole device pixels: without laying out
// again, its pixels move with it (a move the frame copies) and the clamp
// owes the strip the child left.
func TestAClampResizedInPlaceMovesItsChildByWholeDevicePixels(t *testing.T) {
	root := NewBox(Column, 0, 0)
	inner := NewBox(Column, 0, 0)
	inner.Append(newStub(100, 40), false)
	clamp := NewClamp(100, inner)
	root.Append(clamp, true)
	SetDeviceScale(root, render.DeviceScale{Num: 180, Denom: 120})
	arrangeTree(t, root, 301, 200)
	var c DamageCollector
	c.CollectFrame(root)
	for _, w := range []int{291, 280, 300} {
		root.Arrange(render.Rect{W: w, H: 200})
		_, moves, _ := c.CollectFrame(root)
		if x := inner.Bounds().X; x%2 != 0 || x != (w-100)/2/2*2 {
			t.Errorf("at %d the child stands at x %d, want its inset on the 2 px grid of scale 1.5", w, x)
		}
		if len(moves) != 1 || moves[0].DX%2 != 0 || moves[0].DY != 0 {
			t.Errorf("at %d the clamp moved its child by %v, want one move by whole device pixels", w, moves)
		}
	}
}

// morphResizeTree is resizeTree's column inside a Morph at reveal and
// visual, the morph arranged at 300x200 and drained.
func morphResizeTree(t *testing.T, reveal float64, visual anim.Visual) *Morph {
	t.Helper()
	content := NewBox(Column, 0, 0)
	content.AppendAligned(newStub(40, 20), false, AlignStart)
	m := NewMorph(content)
	m.SetReveal(reveal, visual)
	arrangeTree(t, m, 300, 200)
	CollectDamage(m)
	return m
}

// A surface's morph at rest paints only its content, so resized in
// place it owes the bands its edges crossed, as the content does, not
// its whole surface.
func TestAMorphAtRestResizedInPlaceOwesTheBandsItsEdgesCrossed(t *testing.T) {
	for _, visual := range []anim.Visual{anim.VisualGrow, anim.VisualFade} {
		m := morphResizeTree(t, 1, visual)
		m.Arrange(render.Rect{W: 260, H: 230})
		rects, _ := CollectDamage(m)
		right, bottom := render.Rect{X: 260, W: 40, H: 230}, render.Rect{Y: 200, W: 300, H: 30}
		for _, r := range rects {
			if !holds(right, r) && !holds(bottom, r) {
				t.Errorf("visual %v: the resize owes %v, outside the bands %v and %v", visual, r, right, bottom)
			}
		}
		if !covered(rects, render.Rect{X: 260, W: 40, H: 200}) || !covered(rects, render.Rect{Y: 200, W: 260, H: 30}) {
			t.Errorf("visual %v: the resize owes %v, short of the bands its edges crossed", visual, rects)
		}
	}
}

// A morph mid-motion scales its content about a point of its bounds, and
// one with a plate paints that plate for its content: resized, either
// repaints everything it covers.
func TestAMorphThatDrawsMoreThanItsContentResizedOwesItsWholeInk(t *testing.T) {
	for _, c := range []struct {
		reveal float64
		visual anim.Visual
	}{{0.5, anim.VisualGrow}, {1.05, anim.VisualGrow}, {0.5, anim.VisualLift}} {
		m := morphResizeTree(t, c.reveal, c.visual)
		m.Arrange(render.Rect{W: 300, H: 230})
		if rects, _ := CollectDamage(m); !covered(rects, render.Rect{W: 300, H: 230}) {
			t.Errorf("reveal %v visual %v: the resize owes %v, want the whole morph", c.reveal, c.visual, rects)
		}
	}
	m := morphResizeTree(t, 1, anim.VisualGrow)
	m.SetPlate(0, func(cv *render.Canvas, r render.Rect) { cv.FillRect(r, 0xff000000) })
	CollectDamage(m)
	m.Arrange(render.Rect{W: 300, H: 230})
	if rects, _ := CollectDamage(m); !covered(rects, render.Rect{W: 300, H: 230}) {
		t.Errorf("plated: the resize owes %v, want the whole morph", rects)
	}
}
