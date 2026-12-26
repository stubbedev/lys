package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// recordedOps is what painting root records at 40x40.
func recordedOps(root Widget) int {
	SizeWithin(root, Size{W: 40, H: 40})
	root.Arrange(render.Rect{W: 40, H: 40})
	rec := render.NewRecorder(40, 40, render.DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	PaintChild(rec, root)
	return rec.Recording().Len()
}

// A subtree at opacity 0 paints nothing: no layer of its own composited
// at no opacity, which costs a GPU render pass, and nothing in it. One
// barely seen paints through its layer as ever.
func TestASubtreeAtNoOpacityPaintsNothing(t *testing.T) {
	loadCSS(t, `.ghost { opacity: 0; background-color: #f00; } .faint { opacity: 0.1; background-color: #f00; }`)
	ghost := NewBox(Column, 0, 0)
	ghost.AddClass("ghost")
	if got := recordedOps(NewBox(Column, 0, 0).Append(ghost, true)); got != 0 {
		t.Errorf("a box at opacity 0 records %d calls, want none", got)
	}
	faint := NewBox(Column, 0, 0)
	faint.AddClass("faint")
	if got := recordedOps(NewBox(Column, 0, 0).Append(faint, true)); got == 0 {
		t.Error("a box at opacity 0.1 records nothing, want its layer and background")
	}
}
