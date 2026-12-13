package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func TestAScrollStepAtAFractionalScaleMovesItsPixels(t *testing.T) {
	for _, num := range []int{150, 180, 210} {
		sc, _ := longScroll(t, 400)
		moves, painted := movedFrame(t, sc, 400, 300, num, func() { sc.ScrollPixels(0, 7.3) })
		if len(moves) != 1 {
			t.Fatalf("scale %d/120: moves %+v, want the step copied", num, moves)
		}
		if dy := moves[0].DY; dy*num%120 != 0 {
			t.Errorf("scale %d/120: moved %d logical px, between device pixels", num, dy)
		}
		if full := 400 * 300 * num * num / 120 / 120; painted*4 > full {
			t.Errorf("scale %d/120: repainted %d of %d device px", num, painted, full)
		}
	}
}

func TestScrollOffsetsKeepToTheDeviceGrid(t *testing.T) {
	sc, _ := longScroll(t, 400)
	SetDeviceScale(sc, render.DeviceScale{Num: 180, Denom: 120})
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: r.W, H: r.H})
	sc.Arrange(r)
	moved := 0.0
	for range 25 {
		sc.ScrollPixels(0, 1)
		moved++
		_, y := sc.Offset()
		if y%2 != 0 {
			t.Fatalf("offset %d at scale 1.5 is between device pixels", y)
		}
		if float64(y) > moved || moved-float64(y) >= 2 {
			t.Fatalf("after %v px of motion the offset is %d: the remainder must carry to the next step", moved, y)
		}
	}
	sc.SetOffset(0, 1<<20)
	_, end := sc.Offset()
	if want := sc.AxisRange(Column).Total - sc.AxisRange(Column).Page; end != want || end%2 != 0 {
		t.Errorf("scrolled to the end at %d, want the scrolled extent's end %d on the device grid", end, want)
	}
	sc.SetOffset(0, 37)
	if _, y := sc.Offset(); y != 38 && y != 36 {
		t.Errorf("SetOffset(37) at scale 1.5 landed on %d, want the nearest grid step", y)
	}
}

func TestScrollOffsetsAtAWholeScaleMoveByThePixel(t *testing.T) {
	sc, _ := longScroll(t, 400)
	SetDeviceScale(sc, render.DeviceScale{Num: 240, Denom: 120})
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: r.W, H: r.H})
	sc.Arrange(r)
	for want := 1; want <= 5; want++ {
		sc.ScrollPixels(0, 1)
		if _, y := sc.Offset(); y != want {
			t.Fatalf("offset %d at scale 2, want %d", y, want)
		}
	}
}

// offGridColumn is a scroll over a column of labels whose end falls
// between device pixels at scale 1.5 in a 400x300 view: its content
// overflows the view by an odd number of logical px.
func offGridColumn(t *testing.T) (*Scroll, *Box) {
	t.Helper()
	sc, _ := longScroll(t, 60)
	col := sc.child.(*Box)
	pad := 1
	if (col.Measure(Column, 400).Nat-300)%2 != 0 {
		pad = 2
	}
	col.Append(NewSpacer(0, pad), false)
	if (col.Measure(Column, 400).Nat-300)%2 == 0 {
		t.Fatal("the column's overflow is even, its end on the grid")
	}
	return sc, col
}

// A step that reaches the end of content ending between device pixels
// still copies its view (#538): the scrolled extent rounds up onto the
// device grid, so the end offset is a whole device step, and every
// pixel of the content, its last row too, still shows at the end.
func TestAScrollStepOntoAnOffGridEndMovesItsPixels(t *testing.T) {
	const num = 180
	sc, col := offGridColumn(t)
	SetDeviceScale(sc, render.DeviceScale{Num: num, Denom: 120})
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: r.W, H: r.H})
	sc.Arrange(r)
	sc.SetOffset(0, 1<<20)
	_, end := sc.Offset()
	sc.SetOffset(0, end-40)
	moves, painted := movedFrame(t, sc, r.W, r.H, num, func() { sc.ScrollBy(0, 1) })
	if _, y := sc.Offset(); y != end {
		t.Fatalf("the wheel step stopped at %d, want the end %d", y, end)
	}
	if len(moves) != 1 || moves[0].DY*num%120 != 0 {
		t.Fatalf("the step onto the end moved %+v, want one copy by whole device pixels", moves)
	}
	if full := r.W * r.H * num * num / 120 / 120; painted*4 > full {
		t.Errorf("the step onto the end repainted %d of %d device px", painted, full)
	}
	b, view := col.Bounds(), sc.view
	if bottom, viewEnd := b.Y+col.Measure(Column, b.W).Nat, view.Y+view.H; bottom > viewEnd || viewEnd-bottom >= 2 {
		t.Errorf("at the end the content ends at %d in a view ending at %d, want it whole and less than a grid step short", bottom, viewEnd)
	}
}

// At a whole scale the end is wherever the content ends: no grid
// rounds the extent past it.
func TestAScrollAtAWholeScaleEndsAtItsContent(t *testing.T) {
	sc, col := offGridColumn(t)
	SetDeviceScale(sc, render.DeviceScale{Num: 120, Denom: 120})
	r := render.Rect{W: 400, H: 300}
	SizeWithin(sc, Size{W: r.W, H: r.H})
	sc.Arrange(r)
	sc.SetOffset(0, 1<<20)
	sc.Arrange(r)
	if _, end := sc.Offset(); end != col.Measure(Column, 400).Nat-300 {
		t.Errorf("at scale 1 scrolled to the end at %d, want the content's overflow %d", end, col.Measure(Column, 400).Nat-300)
	}
	if b := col.Bounds(); b.Y+b.H != 300 {
		t.Errorf("at scale 1 the content ends at %d, want the view's end 300", b.Y+b.H)
	}
}

// The device grid is the least whole logical step that is whole in
// device pixels too at the tree's scale (#564): one at a whole scale and
// while the scale is unknown, two at 1.5, four at 1.25, three at 1⅓.
func TestTheDeviceGridIsTheLeastWholeStepInDevicePixels(t *testing.T) {
	if got := DeviceGrid(NewBox(Column, 0, 0)); got != 1 {
		t.Errorf("a tree of unknown scale steps %d px, want 1", got)
	}
	for _, tc := range []struct{ num, want int }{{120, 1}, {240, 1}, {180, 2}, {150, 4}, {160, 3}, {210, 4}} {
		b := NewBox(Column, 0, 0)
		SetDeviceScale(b, render.DeviceScale{Num: tc.num, Denom: 120})
		if got := DeviceGrid(b); got != tc.want {
			t.Errorf("scale %d/120 steps %d px, want %d", tc.num, got, tc.want)
		}
	}
}
