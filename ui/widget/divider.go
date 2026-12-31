package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/internal/style"
)

// panedHandleW is the width of a divider, the line a drag moves to
// resize what lies beside it, a one-pixel handle; panedHandleSlop is
// how far beyond it a press still grabs, so the handle is easy to hit
// without being easy to see; both at scale 1.
const (
	panedHandleW    = 1
	panedHandleSlop = 6
)

// dividerKeySteps is how many presses of an arrow move a divider across
// the extent it divides.
const dividerKeySteps = 20

// divider is the user's hold on a resizable edge, and the look, the hit
// zone, the keys and the bounds every one has: a Paned's between its
// panes, a Sidebar's along its docked panel.
type divider struct {
	hovered, pressed bool
	// moved is whether the drag or the key under way moved it.
	moved bool
}

// divided is what a divider resizes.
type divided interface {
	// dividerRoom is where the divider may stand.
	dividerRoom() dividerRoom
	// dividerAt is where it stands, in pixels from the start edge.
	dividerAt() int
	// placeDivider stands it at pos, which the room allows.
	placeDivider(pos int)
	// dividerMoved hears that the user finished a move of it.
	dividerMoved()
}

// dividerRoom is the extent a divider divides, the least it leaves what
// lies before and after it, and the most it gives what lies before it,
// zero for no cap.
type dividerRoom struct {
	extent      int
	start, end  int
	startAtMost int
}

// clamp is the position nearest pos the room allows; where it cannot
// give both sides their least, the start has its own first.
func (r dividerRoom) clamp(pos int) int {
	lo := min(r.start, r.extent)
	hi := max(lo, r.extent-min(r.end, r.extent))
	if r.startAtMost > 0 {
		hi = max(lo, min(hi, r.startAtMost))
	}
	return min(max(pos, lo), hi)
}

// move is the user moving the divider of w to pos, as far as there is
// room.
func (d *divider) move(w divided, pos int) {
	pos = w.dividerRoom().clamp(pos)
	if pos == w.dividerAt() {
		return
	}
	d.moved = true
	w.placeDivider(pos)
}

// settle reports a move of the divider of w the user finished.
func (d *divider) settle(w divided) {
	if !d.moved {
		return
	}
	d.moved = false
	w.dividerMoved()
}

// key moves the divider of w, which divides axis: the arrows along it a
// step, Home and End as far as there is room. The arrows across it and
// every other action are not the divider's.
func (d *divider) key(w divided, axis Axis, a KeyAction) {
	back, forward := KeyLeft, KeyRight
	if axis == Column {
		back, forward = KeyUp, KeyDown
	}
	extent := w.dividerRoom().extent
	step := max(1, extent/dividerKeySteps)
	switch a {
	case back:
		d.move(w, w.dividerAt()-step)
	case forward:
		d.move(w, w.dividerAt()+step)
	case KeyHome:
		d.move(w, 0)
	case KeyEnd:
		d.move(w, extent)
	}
	d.settle(w)
}

// hoverState is the :hover and :active of the node that shows the
// divider.
func (d divider) hoverState() style.State {
	return stateIf(d.hovered, style.Hover) | stateIf(d.pressed, style.Active)
}

// hover tracks the pointer on the divider, and reports a change: a
// repaint its owner owes.
func (d *divider) hover(on bool) (changed bool) {
	changed = d.hovered != on
	d.hovered = on
	return changed
}

// press tracks the press that drags the divider, as hover does the
// pointer.
func (d *divider) press(on bool) (changed bool) {
	changed = d.pressed != on
	d.pressed = on
	return changed
}

// shade is the theme's colour of the line: the border's at rest,
// brighter under the pointer, the accent while pressed, and the
// disabled text's when its owner takes no input.
func (d divider) shade(enabled bool) Color {
	th := Current()
	switch {
	case !enabled:
		return th.DisabledText()
	case d.pressed:
		return th.Accent
	case d.hovered:
		return th.TextMuted
	}
	return th.Border
}

// unstyled is the style of a divider no stylesheet has a node for.
var unstyled style.Values

// dividerRadii is the corner rounding of a divider over rect: what sv
// declares, else its ends rounded.
func dividerRadii(sv *style.Values, rect render.Rect) render.Corners {
	return radiusOr(sv, min(rect.W, rect.H)/2)
}

// paint draws the divider over rect: the box layers sv declares, over
// the theme's shade where it declares no background.
func (d divider) paint(cv *render.Canvas, sv *style.Values, rect render.Rect, enabled bool) {
	radii := dividerRadii(sv, rect)
	fx := pushEffects(cv, sv, rect, radii)
	cv = fx.cv
	defer fx.pop()
	paintBoxBehind(cv, sv, rect, radii, borderOf(sv), pickc(0, sv, style.PropBackgroundColor, d.shade(enabled)))
	paintOutline(cv, sv, rect, radii)
}

// dividerCursor is the pointer's shape over a divider that divides axis.
func dividerCursor(axis Axis) string {
	if axis == Column {
		return xcursor.ShapeRowResize
	}
	return xcursor.ShapeColResize
}

// dividerGrabs reports whether pt is in the hit zone of the divider
// whose line across axis is line: the line plus the slop either side,
// generously overlapping what lies beside it.
func dividerGrabs(line render.Rect, axis Axis, pt Point) bool {
	slop := atScale(panedHandleSlop)
	if axis == Column {
		return pt.X >= line.X && pt.X < line.X+line.W &&
			pt.Y >= line.Y-slop && pt.Y < line.Y+line.H+slop
	}
	return pt.Y >= line.Y && pt.Y < line.Y+line.H &&
		pt.X >= line.X-slop && pt.X < line.X+line.W+slop
}
