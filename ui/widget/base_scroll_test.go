package widget

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// offsetRows is a scrolled view defined outside the kit: rows rowH tall
// at a pixel offset, laid out through the Base's ScrollShift, its
// children the rows meeting its view.
type offsetRows struct {
	Base
	rows   []Widget
	rowH   int
	offset int
}

func (o *offsetRows) Measure(Axis, int) Sizes { return Sizes{} }

func (o *offsetRows) Arrange(r render.Rect) {
	o.ArrangeSelf(r)
	o.SetScrollView(r)
	o.layout()
}

func (o *offsetRows) layout() {
	r := o.Bounds()
	SetParents(o, o.Children()...)
	for i, w := range o.rows {
		MeasureAsChild(w, Column, r.W)
		w.Arrange(render.Rect{X: r.X, Y: r.Y + i*o.rowH - o.offset, W: r.W, H: o.rowH})
	}
}

func (o *offsetRows) scrollBy(dy int) {
	o.offset += dy
	o.ScrollShift(0, -dy, o.layout)
}

func (o *offsetRows) Paint(cv *render.Canvas) {
	o.PaintView(cv, func(cv *render.Canvas) {
		for _, w := range o.Children() {
			PaintChild(cv, w)
		}
	})
}

func (o *offsetRows) Children() []Widget {
	var out []Widget
	for i, w := range o.rows {
		if y := i*o.rowH - o.offset; y+o.rowH > 0 && y < o.Bounds().H {
			out = append(out, w)
		}
	}
	return out
}

func (o *offsetRows) HitTest(p Point) Widget { return o.HitLeaf(o, p) }

// markedSwatch paints its bounds one color and owes a change of it as a rect
// marked where it stands then.
type markedSwatch struct {
	Base
	color render.Color
}

func (s *markedSwatch) Measure(Axis, int) Sizes { return FixedSizes(20) }

func (s *markedSwatch) Paint(cv *render.Canvas) { cv.FillRect(s.Bounds(), s.color) }

func (s *markedSwatch) HitTest(p Point) Widget { return s.HitLeaf(s, p) }

func (s *markedSwatch) recolor(c render.Color) {
	s.color = c
	s.InvalidateRect(s.Bounds())
}

// offsetLabels is an offsetRows over n labels 20 px tall, with a markedSwatch for
// its row k.
func offsetLabels(t *testing.T, n, k int) (*offsetRows, *markedSwatch) {
	t.Helper()
	face := entryFace(t)
	view := &offsetRows{rowH: 20}
	sw := &markedSwatch{color: render.RGB(0, 0, 200)}
	for i := range n {
		if i == k {
			view.rows = append(view.rows, sw)
			continue
		}
		view.rows = append(view.rows, NewLabel(TextFace{Font: face, Px: 14}, fmt.Sprintf("row %d of the long list", i), 0))
	}
	return view, sw
}

// A step of a Base scroll view paints the strip it exposed and no more
// (#567): a row the step brings in owes where it lands, which the strip
// holds, not also where it stood a step back, which the copy filled; a
// row that changed as it moved owes where it lands alone. A rect marked
// before the step is owed where the copy carried it, so the frame still
// shows what a whole paint does.
func TestABaseScrollStepPaintsTheStripItExposes(t *testing.T) {
	const w, h = 400, 300
	view, _ := offsetLabels(t, 200, -1)
	steps := []int{10, 20, 4, -6, 40, -30}
	changes := make([]func(), len(steps))
	for i, d := range steps {
		changes[i] = func() { view.scrollBy(d) }
	}
	for i, f := range movedFrames(t, view, w, h, 120, changes...) {
		d := steps[i]
		if strip := w * max(d, -d); len(f.moves) != 1 || f.painted == 0 || f.painted > strip {
			t.Errorf("step %d of %d px moved %+v and painted %d px, want one move and the strip it exposed, %d", i, d, f.moves, f.painted, strip)
		}
	}

	changed, _ := offsetLabels(t, 200, -1)
	row := changed.rows[5].(*Label)
	painted := movedFrames(t, changed, w, h, 120, func() {
		row.SetText("row 5 changed as it moved")
		changed.scrollBy(10)
	})[0].painted
	if limit := w*10 + w*changed.rowH; painted > limit {
		t.Errorf("a step moving a changed row painted %d px, want the strip and the row where it lands, at most %d", painted, limit)
	}

	marked, sw := offsetLabels(t, 200, 3)
	painted = movedFrames(t, marked, w, h, 120, func() {
		sw.recolor(render.RGB(200, 0, 0))
		marked.scrollBy(10)
	})[0].painted
	if limit := w*10 + 2*w*marked.rowH; painted > limit {
		t.Errorf("a step after a rect was marked painted %d px, want the strip and the rect where it stood and where the copy carried it, at most %d", painted, limit)
	}
}
