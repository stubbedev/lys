package preview

import (
	"image"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// allotted lays its child over all the space it is given, telling
// given that space before the child lays out in it, so what the child
// shows is fitted to it the same pass.
type allotted struct {
	widget.Base
	kids  [1]widget.Widget
	given func(image.Point)
}

func newAllotted(child widget.Widget, given func(image.Point)) *allotted {
	a := &allotted{Base: widget.NewBase(), given: given}
	a.kids[0] = child
	a.SetHExpand(true)
	a.SetVExpand(true)
	return a
}

func (a *allotted) Measure(axis widget.Axis, forSize int) widget.Sizes {
	widget.SetParents(a, a.kids[:]...)
	return widget.MeasureAsChild(a.kids[0], axis, forSize)
}

func (a *allotted) Arrange(r render.Rect) {
	a.ArrangeSelf(r)
	widget.SetParents(a, a.kids[:]...)
	a.given(image.Pt(r.W, r.H))
	widget.ArrangeOwn(a.kids[0], r)
}

func (a *allotted) Paint(cv *render.Canvas) { widget.PaintChild(cv, a.kids[0]) }

func (a *allotted) Children() []widget.Widget { return a.kids[:] }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (a *allotted) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, a.kids[:]...)
}

func (a *allotted) HitTest(p widget.Point) widget.Widget {
	if hit := widget.HitChild(a.kids[0], p); hit != nil {
		return hit
	}
	return a.HitLeaf(a, p)
}
