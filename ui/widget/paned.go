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

// divider is the pointer's hold on a resizable edge, and the look and
// the hit zone every one has: a Paned's between its panes, a Sidebar's
// along its docked panel.
type divider struct {
	hovered, pressed bool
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

// paint draws the divider over rect: the box layers sv declares, over
// the theme's shade where it declares no background, its ends rounded
// where it declares no radius.
func (d divider) paint(cv *render.Canvas, sv *style.Values, rect render.Rect, enabled bool) {
	radii := radiusOr(sv, min(rect.W, rect.H)/2)
	fx := pushEffects(cv, sv, rect, radii)
	cv = fx.cv
	defer fx.pop()
	paintBoxBehind(cv, sv, rect, radii, borderOf(sv), pickc(0, sv, style.PropBackgroundColor, d.shade(enabled)))
	paintOutline(cv, sv, rect, radii)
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

// Paned is a two-pane container with a draggable divider: children are
// arranged along the axis (Row side by side, Column stacked), the
// divider position is pixels from the start edge, and dragging,
// keyboard nudges, or SetPosition move it — the children relayout
// live, one frame per position change.
//
// The position is a request the arrangement clamps: each pane holds at
// least its minimum, so the
// divider never starves a pane past what it declared it needs. A
// resize never changes the request: a window laid out too small for it
// clamps the divider, and the request returns once the window has room
// again. A drag, a keyboard nudge or SetPosition changes it, to where
// the divider then stands. Position reports the arranged position;
// SetPosition only asks.
//
// The handle owns a generous hit zone around the divider (the slop
// overlaps the panes' edges); presses there drag, and the Paned is
// keyboard-focusable: arrows nudge along the axis (by a twentieth of
// the span, one pixel minimum), Home and End pin to the extremes.
// The pane children keep their own input: hits outside the handle zone
// reach them, and they join focus traversal through Children.
type Paned struct {
	node
	last     arrangement
	axis     Axis
	start    Widget
	end      Widget
	position int
	// positionSet records that a position was requested — SetPosition,
	// a drag, or a keyboard nudge. Until one arrives, the arrangement
	// opens at the start pane's natural size (GTK's default split).
	positionSet bool
	// fromEnd makes position the end pane's size (SetEndSize).
	fromEnd     bool
	arranged    int
	arrangedSet bool
	// moved is whether the drag under way moved the divider.
	moved bool
	// maxPos caps the position (SetMaxPosition); zero is no cap.
	maxPos int
	// sep is the divider between the panes.
	sep panedSeparator

	// OnPositionChanged fires after every applied position change —
	// drag, keyboard, SetPosition, or a resize that clamped or freed
	// the divider — with the arranged position.
	OnPositionChanged func(position int)
	// OnMoved fires once the user moved the divider: as the drag that
	// did ends, or after a key. It is when to remember where it stands.
	OnMoved func()
}

// panedSeparator is the divider's `separator` node (`paned >
// separator`), :hover and :active as the divider is: its min size slots
// the divider and its margin shifts it inside the slot; its box layers
// paint it.
type panedSeparator struct {
	stylePart
	held divider
}

func (s *panedSeparator) hoverState() style.State { return s.held.hoverState() }

// NewPaned returns a paned along axis with the two children; either
// may be nil, or hidden (SetVisible false), in which case the other
// takes the whole rect and no divider is drawn, GTK's paned with a
// hidden child. The request stands while a pane is hidden, so the
// divider returns where it was when the pane shows again.
func NewPaned(axis Axis, start, end Widget) *Paned {
	p := &Paned{axis: axis, start: start, end: end}
	p.sep.SetElement("separator")
	setParents(p, &p.sep)
	return p
}

// shown is the panes the arrangement divides: a missing or hidden
// pane is nil.
func (p *Paned) shown() (start, end Widget) {
	if p.start != nil && ownVisible(p.start) {
		start = p.start
	}
	if p.end != nil && ownVisible(p.end) {
		end = p.end
	}
	return start, end
}

// appendStyleKids is the separator and the two panes (styleKids).
func (p *Paned) appendStyleKids(buf []Widget) []Widget {
	buf = append(buf, &p.sep)
	for _, pane := range [2]Widget{p.start, p.end} {
		if pane != nil {
			buf = append(buf, pane)
		}
	}
	return buf
}

// sepSlot is the divider's slot along the axis: the separator's min
// size plus its margins, at least 0 (negative margins can shrink the
// slot to nothing — a divider painted over the pane edge).
func (p *Paned) sepSlot() int {
	sv := p.sep.style(&p.sep)
	prop := style.PropMinWidth
	if p.axis == Column {
		prop = style.PropMinHeight
	}
	m := marginOf(sv)
	slot := picki(sv, prop, atScale(panedHandleW))
	if p.axis == Column {
		slot += m.Top + m.Bottom
	} else {
		slot += m.Left + m.Right
	}
	return max(0, slot)
}

// Position returns the divider's arranged position in pixels from the
// start edge — the clamped truth, never the unarranged request. Before
// the first arrangement it is zero.
func (p *Paned) Position() int { return p.arranged }

// SetPosition asks for a divider position in pixels from the start
// edge; the next arrangement clamps it between the panes' minimums
// and under SetMaxPosition, and fires
// OnPositionChanged when the arranged position moved.
func (p *Paned) SetPosition(pos int) {
	p.request(pos, false)
}

// SetEndSize asks for an end pane px pixels along the axis, which it
// keeps as the paned resizes, the start pane taking the rest: a side pane
// at the end edge. The arrangement clamps it as it does a position.
func (p *Paned) SetEndSize(px int) {
	p.request(px, true)
}

// request asks for px pixels of the start pane, or of the end one. A move by
// the user replaces the request, so what was asked for before it counts anew.
func (p *Paned) request(px int, fromEnd bool) {
	if p.positionSet && p.position == px && p.fromEnd == fromEnd {
		return
	}
	p.position, p.positionSet, p.fromEnd = px, true, fromEnd
	p.rearrange()
}

// EndSize is the end pane's arranged size along the axis.
func (p *Paned) EndSize() int { return p.availMain(p.bounds) - p.arranged }

// SetMaxPosition caps the divider at pos pixels from the start edge
// (the start pane's largest extent), above the start pane's floor;
// zero removes the cap. Drags, keys and SetPosition all stop there.
func (p *Paned) SetMaxPosition(pos int) {
	if p.maxPos == pos {
		return
	}
	p.maxPos = max(pos, 0)
	p.InvalidateLayout()
}

// availMain is the dividable extent inside r: the main size minus the
// divider slot.
func (p *Paned) availMain(r render.Rect) int {
	return max(0, Size{W: r.W, H: r.H}.Along(p.axis)-p.sepSlot())
}

// clampPos clamps a requested position between the panes' minimums
// inside r.
func (p *Paned) clampPos(pos int, r render.Rect) int {
	avail := p.availMain(r)
	start, end := p.shown()
	lo := 0
	if start != nil {
		lo = min(p.paneRequest(start).Min, avail)
	}
	hi := avail
	if end != nil {
		hi = max(lo, avail-min(p.paneRequest(end).Min, avail))
	}
	if p.maxPos > 0 {
		hi = max(lo, min(hi, p.maxPos))
	}
	return min(max(pos, lo), hi)
}

// move is the user moving the divider: the request becomes where it
// stands, clamped in r.
func (p *Paned) move(pos int, r render.Rect) {
	if !p.divided() {
		return
	}
	pos = p.clampPos(pos, r)
	if pos == p.arranged {
		return
	}
	p.position, p.positionSet, p.moved = pos, true, true
	if p.fromEnd {
		p.position = p.availMain(r) - pos
	}
	p.applyPos(pos, r)
}

// settleMove reports a move of the divider the user finished.
func (p *Paned) settleMove() {
	if !p.moved {
		return
	}
	p.moved = false
	if p.OnMoved != nil {
		p.OnMoved()
	}
}

// divided reports whether both panes show, so there is a divider.
func (p *Paned) divided() bool {
	start, end := p.shown()
	return start != nil && end != nil
}

// applyPos arranges the divider at pos clamped in r, leaving the
// request alone, and fires the hook on change. A missing or hidden
// pane means there is no divider: the position rests at zero and
// nothing fires.
func (p *Paned) applyPos(pos int, r render.Rect) {
	if !p.divided() {
		p.arranged, p.arrangedSet = 0, true
		return
	}
	pos = p.clampPos(pos, r)
	if p.arrangedSet && p.arranged == pos {
		return
	}
	p.arranged, p.arrangedSet = pos, true
	p.Invalidate()
	p.placePanes()
	if p.OnPositionChanged != nil {
		p.OnPositionChanged(pos)
	}
}

// Measure wants the two panes' requests plus the handle along the
// axis, so a Paned nested in a squeezing container (a Grid) keeps both
// panes alive; across, the larger pane's request at its natural extent
// along.
func (p *Paned) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := p.measureHit(axis, forSize); ok {
		return sz
	}
	var req Sizes
	start, end := p.shown()
	for _, pane := range [2]Widget{start, end} {
		switch {
		case pane == nil:
		case axis == p.axis:
			req = req.plus(p.paneRequest(pane))
		default:
			req = req.widest(measureChild(p, pane, axis, Unknown))
		}
	}
	if axis == p.axis && start != nil && end != nil {
		req = req.grow(p.sepSlot())
	}
	return p.measureStore(axis, forSize, req)
}

// paneRequest is a pane's request along the axis.
func (p *Paned) paneRequest(pane Widget) Sizes { return measureChild(p, pane, p.axis, Unknown) }

// Arrange clamps the requested position, lays the panes around it, and
// keeps the parent links current for the walks.
func (p *Paned) Arrange(r render.Rect) {
	if p.last.holds(p, r) {
		return
	}
	defer p.last.begin(&p.node, r).end()
	p.node.Arrange(r)
	req := p.position
	if p.fromEnd {
		req = p.availMain(r) - p.position
	}
	if start, _ := p.shown(); !p.positionSet && start != nil {
		// No request yet: open at the start pane's natural size, GTK's
		// default split.
		req = p.paneRequest(start).Nat
	}
	p.applyPos(req, r)
	p.placePanes()
}

// placePanes lays the panes around the arranged position: the whole
// rect to whoever shows alone, a split with the handle between them
// otherwise. Runs from Arrange and from every applied position change
// (a drag, a nudge), so the panes resize live, one layout per change
// rather than one per frame.
func (p *Paned) placePanes() {
	r := p.bounds
	start, end := p.shown()
	switch {
	case start == nil && end == nil:
		setParents(p, p.start, p.end)
		return
	case start == nil:
		arrangeChild(end, r)
		setParents(p, p.start, p.end)
		return
	case end == nil:
		arrangeChild(start, r)
		setParents(p, p.start, p.end)
		return
	}
	if p.axis == Column {
		slot := p.sepSlot()
		arrangeChild(p.start, render.Rect{X: r.X, Y: r.Y, W: r.W, H: p.arranged})
		arrangeChild(p.end, render.Rect{X: r.X, Y: r.Y + p.arranged + slot, W: r.W, H: max(0, r.H-p.arranged-slot)})
	} else {
		slot := p.sepSlot()
		arrangeChild(p.start, render.Rect{X: r.X, Y: r.Y, W: p.arranged, H: r.H})
		arrangeChild(p.end, render.Rect{X: r.X + p.arranged + slot, Y: r.Y, W: max(0, r.W-p.arranged-slot), H: r.H})
	}
	setParents(p, p.start, p.end)
}

// Paint draws the panes, then the divider between them through its
// `separator` node: the box layers it resolves, the theme's handle
// looks as the fallback per state, and no divider when a pane is
// missing (the other still paints).
func (p *Paned) Paint(cv *render.Canvas) {
	for _, pane := range [2]Widget{p.start, p.end} {
		if pane != nil && ownVisible(pane) {
			PaintChild(cv, pane)
		}
	}
	if !p.divided() {
		return
	}
	rect := p.sepRect()
	ArrangeOwn(&p.sep, rect)
	p.sep.held.paint(cv, p.sep.style(&p.sep), rect, IsEnabled(p))
}

// sepRect is the divider's painted box: the separator's min size
// inside the slot, shifted by its start margin.
func (p *Paned) sepRect() render.Rect {
	sv := p.sep.style(&p.sep)
	m := marginOf(sv)
	if p.axis == Column {
		return render.Rect{X: p.bounds.X, Y: p.bounds.Y + p.arranged + m.Top, W: p.bounds.W, H: picki(sv, style.PropMinHeight, atScale(panedHandleW))}
	}
	return render.Rect{X: p.bounds.X + p.arranged + m.Left, Y: p.bounds.Y, W: picki(sv, style.PropMinWidth, atScale(panedHandleW)), H: p.bounds.H}
}

// handleRect is the divider's hit zone: the whole slot.
func (p *Paned) handleRect() render.Rect {
	slot := p.sepSlot()
	if p.axis == Column {
		return render.Rect{X: p.bounds.X, Y: p.bounds.Y + p.arranged, W: p.bounds.W, H: slot}
	}
	return render.Rect{X: p.bounds.X + p.arranged, Y: p.bounds.Y, W: slot, H: p.bounds.H}
}

// inHandle reports whether p sits inside the handle's hit zone.
func (p *Paned) inHandle(pt Point) bool { return dividerGrabs(p.handleRect(), p.axis, pt) }

// Role implements Roleer.
func (p *Paned) Role() Role { return RoleSplitter }

// HitTest returns the Paned inside the handle's hit zone — the handle
// owns the press even where the slop overlaps a pane — then whatever
// pane is under p, else nil: the paned's own chrome swallows nothing.
func (p *Paned) HitTest(pt Point) Widget {
	if p.divided() && p.inHandle(pt) {
		return p
	}
	start, end := p.shown()
	for _, pane := range [2]Widget{start, end} {
		if pane == nil {
			continue
		}
		if hit := pane.HitTest(pt); hit != nil {
			return hit
		}
	}
	return nil
}

// Children exposes the panes for focus traversal and the damage walk.
func (p *Paned) Children() []Widget {
	var out []Widget
	if p.start != nil {
		out = append(out, p.start)
	}
	if p.end != nil {
		out = append(out, p.end)
	}
	return out
}

// AppendChildren appends the panes, matching Children.
func (p *Paned) AppendChildren(buf []Widget) []Widget {
	if p.start != nil {
		buf = append(buf, p.start)
	}
	if p.end != nil {
		buf = append(buf, p.end)
	}
	return buf
}

// SetHovered tracks the handle's hover shade.
func (p *Paned) SetHovered(on bool) {
	if p.sep.held.hover(on) {
		p.invalidateDivider(style.Hover)
	}
}

// SetPressed tracks the drag's pressed shade and reports the press the
// divider follows.
func (p *Paned) SetPressed(on bool) {
	if p.sep.held.press(on) {
		p.invalidateDivider(style.Active)
	}
}

// invalidateDivider restyles the paned and its separator, which hold the
// divider's state alike.
func (p *Paned) invalidateDivider(changed style.State) {
	p.invalidateState(changed)
	p.sep.invalidateState(changed)
}

// PressEnd implements PressEnder: the drag moving the divider is over.
func (p *Paned) PressEnd() { p.settleMove() }

// DragMove drags the divider to the pointer: the position is where the
// pointer sits minus half the handle, clamped by the arrangement.
// Disabled panes do not drag.
func (p *Paned) DragMove(pt Point) {
	if !IsEnabled(p) {
		return
	}
	var main int
	if p.axis == Column {
		main = pt.Y - p.bounds.Y
	} else {
		main = pt.X - p.bounds.X
	}
	p.move(main-atScale(panedHandleW)/2, p.bounds)
}

// KeyAction implements KeyActionHandler: arrows nudge the divider
// along the axis by a twentieth of the span (one pixel at least),
// Home and End pin it to the extremes; the cross-axis arrows and every
// other action are not the handle's. Disabled panes ignore keys.
func (p *Paned) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(p) {
		return
	}
	var forward, back, home, end bool
	if p.axis == Column {
		forward, back, home, end = a == KeyDown, a == KeyUp, a == KeyHome, a == KeyEnd
	} else {
		forward, back, home, end = a == KeyRight, a == KeyLeft, a == KeyHome, a == KeyEnd
	}
	step := max(1, p.availMain(p.bounds)/20)
	switch {
	case forward:
		p.move(p.arranged+step, p.bounds)
	case back:
		p.move(p.arranged-step, p.bounds)
	case home:
		p.move(0, p.bounds)
	case end:
		p.move(p.availMain(p.bounds), p.bounds)
	}
	p.settleMove()
}

// CursorName returns the resize cursor for the axis while the handle
// is the hovered widget (HitTest returns the Paned only inside the
// handle's hit zone, so being hovered is being on the handle).
func (p *Paned) CursorName() string {
	if p.axis == Column {
		return xcursor.ShapeRowResize
	}
	return xcursor.ShapeColResize
}

func (p *Paned) hoverState() style.State { return p.sep.held.hoverState() }

func (p *Paned) elementName() (Widget, string) { return p, "paned" }
