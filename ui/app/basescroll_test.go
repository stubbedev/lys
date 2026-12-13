package app

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget"
)

// offsetRows is a scrolled view defined outside the kit, as an app
// writes one: rows rowH tall at a pixel offset, laid out through the
// Base's ScrollShift so a step moves its pixels.
type offsetRows struct {
	widget.Base
	rows   []*widget.Label
	rowH   int
	offset int
	// view is whether it opts in as a scrolled view.
	view bool
	// painted are the device clips its paints ran in since the last
	// frame began: the regions the frame repainted over it.
	painted []render.Rect
}

func (o *offsetRows) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

func (o *offsetRows) Arrange(r render.Rect) {
	o.ArrangeSelf(r)
	if o.view {
		o.SetScrollView(r)
	}
	o.layout()
}

func (o *offsetRows) layout() {
	r := o.Bounds()
	widget.SetParents(o, o.Children()...)
	for i, l := range o.rows {
		widget.MeasureAsChild(l, widget.Column, r.W)
		l.Arrange(render.Rect{X: r.X, Y: r.Y + i*o.rowH - o.offset, W: r.W, H: o.rowH})
	}
}

func (o *offsetRows) scrollTo(y int) {
	dy := o.offset - y
	o.offset = y
	o.ScrollShift(0, dy, o.layout)
}

func (o *offsetRows) Paint(cv *render.Canvas) {
	clip := cv.PushClipDevice(cv.Rect())
	cv.PopClip(clip)
	o.painted = append(o.painted, clip)
	o.PaintView(cv, func(cv *render.Canvas) {
		for _, l := range o.Children() {
			widget.PaintChild(cv, l)
		}
	})
}

func (o *offsetRows) Children() []widget.Widget {
	r := o.Bounds()
	out := make([]widget.Widget, 0, len(o.rows))
	for i, l := range o.rows {
		if y := i*o.rowH - o.offset; y+o.rowH > 0 && y < r.H {
			out = append(out, l)
		}
	}
	return out
}

// A scrolled view defined outside the kit moves its pixels on a step
// through Base.ScrollShift: the frame copies the view, paints the strip
// the step exposed and the rows that came into it, and shows what a
// whole paint shows; one that does
// not opt in repaints its view on every step. It counts work, never
// time.
func TestABaseScrollViewCopiesItsStep(t *testing.T) {
	face, err := Font("sans", 14)
	if err != nil {
		t.Skip(err)
	}
	for _, opted := range []bool{true, false} {
		t.Run(fmt.Sprintf("scroll view %t", opted), func(t *testing.T) {
			view := &offsetRows{rowH: 20, view: opted}
			for i := range 200 {
				view.rows = append(view.rows, widget.NewLabel(widget.TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d of the long list", i), 0))
			}
			host := &paintsChildren{kid: view}
			host.SetPaintsOnlyChildren(true)
			h := newPaintHarness(host, 400, 300)
			h.frame()
			y := 0
			for step, d := range []int{10, 20, 4, -6, 40, -30} {
				y += d
				view.scrollTo(y)
				view.painted = view.painted[:0]
				h.frame()
				painted := repaintedArea(t, view.painted)
				strip := 400 * max(d, -d)
				switch {
				case opted && painted != strip:
					t.Errorf("step %d of %d px repainted %d px, want the strip it exposed, %d", step, d, painted, strip)
				case !opted && painted != 400*300:
					t.Errorf("step %d of a view that did not opt in repainted %d px, want the whole view, %d", step, painted, 400*300)
				}
				assertShowsWholePaint(t, h, step)
			}
		})
	}
}

// repaintedArea is the device pixels regions cover, failing t when two
// of them overlap: a frame paints no pixel twice.
func repaintedArea(t *testing.T, regions []render.Rect) int {
	t.Helper()
	area := 0
	for i, r := range regions {
		for _, o := range regions[:i] {
			if x := r.Intersect(o); !x.Empty() {
				t.Errorf("the frame repainted %+v twice, in %+v and %+v", x, o, r)
			}
		}
		area += r.W * r.H
	}
	return area
}

// paintsChildren is a root defined outside the kit that paints only its
// one child.
type paintsChildren struct {
	widget.Base
	kid widget.Widget
}

func (p *paintsChildren) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }
func (p *paintsChildren) Arrange(r render.Rect) {
	p.ArrangeSelf(r)
	widget.SetParents(p, p.kid)
	p.kid.Arrange(r)
}
func (p *paintsChildren) Paint(cv *render.Canvas)   { widget.PaintChild(cv, p.kid) }
func (p *paintsChildren) Children() []widget.Widget { return []widget.Widget{p.kid} }

func (o *offsetRows) HitTest(p widget.Point) widget.Widget     { return o.HitLeaf(o, p) }
func (p *paintsChildren) HitTest(q widget.Point) widget.Widget { return p.HitLeaf(p, q) }
