package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// shadowStub is a fixed-size leaf that paints reach px past its bounds on
// every side, as a shadow does.
type shadowStub struct {
	stub
	reach int
}

func newShadowStub(w, h, reach int) *shadowStub {
	return &shadowStub{nat: Size{W: w, H: h}, reach: reach}
}

func (o *shadowStub) Paint(cv *render.Canvas) {
	cv.FillRect(render.UniformInsets(o.reach).Grow(o.rect), render.RGB(255, 255, 255))
}

// overlayScroll is a vertical scroll around child as tall as it up to
// maxH, its bars over its content when overlay.
func overlayScroll(child Widget, maxH int, overlay bool) *Scroll {
	s := NewScroll(child)
	s.VerticalOnly, s.PropagateNaturalWidth, s.ShowBars, s.Overlay = true, true, true, overlay
	s.SetMaxContentHeight(maxH)
	return s
}

// arranged lays s out at its own size at (at, at) and returns that rect.
func arranged(s *Scroll, at int) render.Rect {
	sz := SizeWithin(s, Size{W: 500, H: 500})
	r := render.Rect{X: at, Y: at, W: sz.W, H: sz.H}
	s.Arrange(r)
	return r
}

// painted reports, per point, whether a paint of s onto a 200x400
// canvas covered it.
func painted(s *Scroll, pts ...Point) []bool {
	const w, h = 200, 400
	buf := make([]byte, render.Stride(w)*h)
	s.Paint(render.New(buf, render.Stride(w), w, h))
	out := make([]bool, len(pts))
	for i, p := range pts {
		out[i] = buf[p.Y*render.Stride(w)+p.X*4+3] != 0
	}
	return out
}

// An Overlay scroll whose content overflows keeps the content's width:
// its bar paints over the content's edge instead of in a gutter beside
// it, where a plain scroll grows by the gutter.
func TestAnOverlayScrollReservesNoGutter(t *testing.T) {
	s := overlayScroll(newStub(60, 200), 80, true)
	r := arranged(s, 0)
	if r.W != 60 || r.H != 80 || s.viewW != 60 {
		t.Errorf("overlay scroll %v with a %dpx viewport, want 60x80 and the content's 60", r, s.viewW)
	}
	track, _ := s.vBarGeometry()
	if track.Empty() || track.X < r.X || track.X+track.W > r.X+r.W {
		t.Errorf("overlay bar track %v, want it inside the scroll %v", track, r)
	}
	plain := overlayScroll(newStub(60, 200), 80, false)
	if pr := arranged(plain, 0); pr.W != 60+gutter || plain.viewW != 60 {
		t.Errorf("plain scroll %v with a %dpx viewport, want the gutter beside the content", pr, plain.viewW)
	}
}

// An Overlay scroll clips its content only along an axis it overflows:
// content that fits paints past the viewport on every side, as with no
// scroll around it; content taller than it is cut at its top and
// bottom yet still paints past its sides. A plain scroll always clips.
func TestAnOverlayScrollClipsOnlyWhatOverflows(t *testing.T) {
	const reach = 6
	short := overlayScroll(newShadowStub(60, 40, reach), 80, true)
	r := arranged(short, 20)
	beside := []Point{{r.X - reach/2, r.Y + r.H/2}, {r.X + r.W/2, r.Y - reach/2}, {r.X + r.W/2, r.Y + r.H + reach/2}}
	for i, on := range painted(short, beside...) {
		if !on {
			t.Errorf("content that fits does not paint at %v past the viewport %v", beside[i], r)
		}
	}

	tall := overlayScroll(newShadowStub(60, 200, reach), 80, true)
	r = arranged(tall, 20)
	got := painted(tall, Point{r.X - reach/2, r.Y + r.H/2}, Point{r.X + r.W/2, r.Y - reach/2}, Point{r.X + r.W/2, r.Y + r.H + reach/2})
	if !got[0] || got[1] || got[2] {
		t.Errorf("tall content past the side, top, bottom painted %v, want only past the side", got)
	}

	plain := overlayScroll(newShadowStub(60, 40, reach), 80, false)
	r = arranged(plain, 20)
	if got := painted(plain, Point{r.X - reach/2, r.Y + r.H/2}, Point{r.X + r.W/2, r.Y + r.H + reach/2}); got[0] || got[1] {
		t.Errorf("a plain scroll painted past its viewport: %v", got)
	}
}

// An Overlay scroll's bar takes presses only while it shows: hidden,
// the content under it gets them.
func TestHiddenOverlayBarsLeaveTheContentItsPresses(t *testing.T) {
	child := newStub(60, 200)
	s := overlayScroll(child, 80, true)
	arranged(s, 0)
	_, handle := s.vBarGeometry()
	at := Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2}
	if hit := s.HitTest(at); hit != Widget(child) {
		t.Errorf("a press on the hidden overlay bar hits %T, want the content", hit)
	}
	s.alpha = 1
	if hit := s.HitTest(at); hit != Widget(s) {
		t.Errorf("a press on the shown overlay bar hits %T, want the scroll", hit)
	}
	plain := overlayScroll(newStub(60, 200), 80, false)
	arranged(plain, 0)
	_, handle = plain.vBarGeometry()
	if hit := plain.HitTest(Point{X: handle.X + handle.W/2, Y: handle.Y + handle.H/2}); hit != Widget(plain) {
		t.Errorf("a press on a hidden bar in its gutter hits %T, want the scroll", hit)
	}
}

// RevealLaidOut reveals a widget where the next layout puts it: content
// added before it after the call still leaves it in view.
func TestRevealLaidOutRevealsWhereTheLayoutPutsIt(t *testing.T) {
	col := NewBox(Column, 0, 0)
	for range 3 {
		col.Append(newStub(60, 30), false)
	}
	last := newStub(60, 30)
	col.Append(last, false)
	s := propagating(NewScroll(col))
	s.VerticalOnly = true
	s.SetMaxContentHeight(50)
	settle := func() {
		for range 4 {
			arranged(s, 0)
			if !LayoutPending(s) {
				return
			}
		}
		t.Fatal("the layout did not settle")
	}
	settle()
	s.RevealLaidOut(last)
	col.InsertAt(0, newStub(60, 30), false)
	settle()
	view := render.Rect{W: s.viewW, H: s.viewH}
	if b := last.Bounds(); b.Intersect(view) != b {
		t.Errorf("the revealed widget lies at %v, outside the viewport %v", b, view)
	}
	if _, y := s.Offset(); y != 5*30-50 {
		t.Errorf("offset %d, want the end %d where the widget now lies", y, 5*30-50)
	}
}
