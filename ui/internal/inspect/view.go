package inspect

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/widget"
)

// View follows one surface: the widgets on it and what its last frame
// cost, each widget's part told apart. It is told of the surface's passes
// and reads its trees after them, so what it shows is the application's
// work alone; what a pick is over and what it selected are marks of the
// view's, which the widgets never see.
type View struct {
	name    string
	router  *widget.Router
	roots   func() []widget.Widget
	changed func()

	inspection *widget.Inspection
	widgets    []widget.Inspected
	frame      frame
	marked     marks

	pointed, selected widget.Widget
}

// frame is what the last pass that did anything came to.
type frame struct {
	// number counts the frames drawn since the view began.
	number int
	pass   repaint.Pass
	work   widget.Work
}

// marks are the widgets the surface's router points at.
type marks struct{ hovered, focused, pressed widget.Widget }

// NewView follows the surface name, whose trees roots lists anew for each
// reading, calling changed whenever the view shows something else.
func NewView(name string, router *widget.Router, roots func() []widget.Widget, changed func()) *View {
	return &View{name: name, router: router, roots: roots, changed: changed, inspection: widget.Inspect(roots()...)}
}

// End stops following the surface.
func (v *View) End() { v.inspection.End() }

// Begin takes the surface as it stands, what it cost so far left out: a
// surface already on screen when the inspector came on.
func (v *View) Begin() {
	v.marked = v.targets()
	v.keep(v.read())
	for i := range v.widgets {
		v.widgets[i].Work = widget.Work{}
	}
}

// Painting says the surface is about to paint: what an attempt before
// painted was never shown and does not count.
func (v *View) Painting() { v.inspection.Painting() }

// Pass takes in a pass of the surface and reports whether there was
// anything in it to tell: one that neither did any work nor drew leaves
// the frame before it on show.
func (v *View) Pass(p repaint.Pass) bool {
	marked := v.targets()
	moved := marked != v.marked
	v.marked = marked
	list := v.read()
	var work widget.Work
	for _, in := range list {
		work = work.Plus(in.Work)
	}
	if !p.Drawn && work == (widget.Work{}) {
		if moved {
			v.changed()
		}
		return false
	}
	v.keep(list)
	p.Damage = slices.Clone(p.Damage)
	v.frame.pass, v.frame.work = p, work
	if p.Drawn {
		v.frame.number++
	}
	v.changed()
	return true
}

func (v *View) targets() marks {
	return marks{v.router.Hovered(), v.router.Focused(), v.router.Pressed()}
}

func (v *View) read() []widget.Inspected { return v.inspection.Read(v.roots()...) }

// keep makes list what the view shows, dropping marks on widgets that
// left.
func (v *View) keep(list []widget.Inspected) {
	clear(v.widgets)
	v.widgets = append(v.widgets[:0], list...)
	if v.index(v.pointed) < 0 {
		v.pointed = nil
	}
	if v.index(v.selected) < 0 {
		v.selected = nil
	}
}

// index is where w is in the reading, -1 when it is not in it.
func (v *View) index(w widget.Widget) int {
	if w == nil {
		return -1
	}
	return slices.IndexFunc(v.widgets, func(in widget.Inspected) bool { return in.Widget == w })
}

// Uncounted runs do, a read of the surface's trees, without charging them
// for it.
func (v *View) Uncounted(do func()) { v.inspection.Uncounted(do) }

// PointAt points at the topmost widget shown at p, nothing where there is
// none.
func (v *View) PointAt(p widget.Point) {
	var w widget.Widget
	if i := widget.PickInspected(v.widgets, p); i >= 0 {
		w = v.widgets[i].Widget
	}
	v.point(w)
}

// PointAway points at nothing.
func (v *View) PointAway() { v.point(nil) }

func (v *View) point(w widget.Widget) {
	if v.pointed != w {
		v.pointed = w
		v.changed()
	}
}

// Select selects what is pointed at and reports whether there was
// anything.
func (v *View) Select() bool {
	if v.pointed == nil {
		return false
	}
	if v.selected != v.pointed {
		v.selected = v.pointed
		v.changed()
	}
	return true
}

// Deselect drops the selection.
func (v *View) Deselect() {
	if v.selected != nil {
		v.selected = nil
		v.changed()
	}
}

// Selected is the selected widget, nil without one.
func (v *View) Selected() widget.Widget { return v.selected }

// Marked is where the widgets pointed at and selected show.
func (v *View) Marked() []render.Rect {
	var rects []render.Rect
	for _, w := range []widget.Widget{v.pointed, v.selected} {
		if i := v.index(w); i >= 0 {
			rects = append(rects, v.widgets[i].Shown)
		}
	}
	return rects
}

// Step is a move of the pointed-at mark along the tree.
type Step uint8

// The steps, among the widgets shown on screen.
const (
	StepParent Step = iota
	StepChild
	StepPrevious
	StepNext
)

// Walk moves the mark a step from the widget pointed at, staying where
// there is none that way. Pointing at nothing, it starts from the
// selected widget, the focused one or the root, whichever is there first.
func (v *View) Walk(s Step) {
	at := v.index(v.pointed)
	if at < 0 {
		for _, w := range []widget.Widget{v.selected, v.router.Focused()} {
			if at = v.index(w); at >= 0 {
				break
			}
		}
		if at = max(at, 0); at < len(v.widgets) {
			v.point(v.widgets[at].Widget)
		}
		return
	}
	if to := v.step(at, s); to >= 0 {
		v.point(v.widgets[to].Widget)
	}
}

// step is the widget a step from at leads to, -1 when none.
func (v *View) step(at int, s Step) int {
	depth := v.widgets[at].Depth
	switch s {
	case StepParent:
		return v.parentIndex(at)
	case StepChild:
		return v.shownAhead(at, 1, depth+1)
	case StepPrevious:
		return v.shownAhead(at, -1, depth)
	case StepNext:
		return v.shownAhead(at, 1, depth)
	}
	return -1
}

// shownAhead is the first widget shown at depth in the direction by from
// at, before the reading leaves their common parent; -1 when none.
func (v *View) shownAhead(at, by, depth int) int {
	for i := at + by; i >= 0 && i < len(v.widgets) && v.widgets[i].Depth >= depth; i += by {
		if in := v.widgets[i]; in.Depth == depth && !in.Shown.Empty() {
			return i
		}
	}
	return -1
}

func (v *View) parentIndex(at int) int {
	for i := at - 1; i >= 0; i-- {
		if v.widgets[i].Depth < v.widgets[at].Depth {
			return i
		}
	}
	return -1
}
