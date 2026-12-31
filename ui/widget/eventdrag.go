package widget

import (
	"cmp"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/anim"
)

// The minutes a drag snaps to, without and with Shift.
const (
	snapCoarse = 15
	snapFine   = 5
)

// The lengths a drag goes by, at scale 1: how far the pointer moves
// before a press drags, and how deep an edge that resizes is.
const (
	dragSlop = 4
	dragEdge = 6
)

// dragKind is what a drag over an event view does.
type dragKind uint8

const (
	dragNone dragKind = iota
	dragCreate
	dragMove
	dragResize
)

// eventDrag is a press on an event view and the drag it becomes once the
// pointer leaves where it landed.
type eventDrag struct {
	kind  dragKind
	event Event
	edge  eventEdge
	// lane is whether the press landed where events take whole days.
	lane bool
	from Point
	at   Point
	// slot is the time pressed.
	slot slotTime
	mods Mods
	// moved is whether the pointer left where it pressed, and spent that
	// the drag was called off with the button still held.
	moved, spent bool
	// when is when the event would be were it dropped now.
	when EventWhen
}

func (d *eventDrag) step() int {
	if d.mods&ModShift != 0 {
		return snapFine
	}
	return snapCoarse
}

func (d *eventDrag) copies() bool { return d.kind == dragMove && d.mods&ModAlt != 0 }

// eventGhost is a piece of the event a drag draws where it would drop.
type eventGhost struct {
	view *eventView
	form eventForm
	// day and span place it by the clock, days and row in a line of days.
	day  int
	span clockSpan
	days dateSpan
	row  int
}

// glide is a ghost on its way back to where its event stands: from to,
// both from the corner the ghosts scroll with, at t.
type glide struct {
	on       bool
	from, to render.Rect
	t        float64
	cancel   anim.Cancel
}

// over is where a ghost at rest at r stands while it glides, origin the
// corner it scrolls with.
func (g *glide) over(r render.Rect, origin Point) render.Rect {
	if !g.on {
		return r
	}
	at := func(a, b int) int { return a + int(float64(float64(b-a)*g.t)+0.5) }
	return render.Rect{X: at(g.from.X, g.to.X), Y: at(g.from.Y, g.to.Y), W: at(g.from.W, g.to.W), H: at(g.from.H, g.to.H)}.Shifted(origin.X, origin.Y)
}

// dragDeck is an eventDeck whose events the pointer creates, moves,
// copies and resizes. A view embeds it.
type dragDeck struct {
	eventDeck
	EventEdits
	site dragSite

	// cursor is the time the keyboard is at, anchor where the range it
	// draws began, and draft the range drawn, nil for none.
	cursor, anchor slotTime
	draft          EventWhen

	drag    eventDrag
	ghosts  []eventGhost
	glide   glide
	pointer Point
	hovered *eventView
	edge    EdgeScroll
}

// dragSite is the view a dragDeck belongs to: what lies where in it.
type dragSite interface {
	deckHost
	// grab is what a press at p on no event takes hold of, its slot that
	// of any press.
	grab(p Point) eventDrag
	pieceAt(p Point) *eventView
	// dropAt is when the event would be were the drag dropped now.
	dropAt(d *eventDrag) EventWhen
	// ghostsAt is the pieces e shows as at when, without their views.
	ghostsAt(e Event, when EventWhen) []eventGhost
	rearrangeGhosts()
	// ghostOrigin is the corner the ghosts scroll with.
	ghostOrigin() Point
	scrollEdge(p Point)
}

func (d *dragDeck) init(caller string, tf TextFace, src EventSource, site dragSite) {
	d.eventDeck.init(caller, tf, src, site)
	d.site = site
}

// HoldMods implements ModsFollower: Shift and Alt change what a drag does
// while it lasts.
func (d *dragDeck) HoldMods(mods Mods) {
	d.drag.mods = mods
	if d.drag.moved {
		d.followDrag()
	}
}

// PressAt implements PressAter: it takes hold of what is under p.
func (d *dragDeck) PressAt(p Point) {
	d.landGlide()
	d.SetDraft(EventDraft{})
	mods := d.drag.mods
	d.pointer = p
	d.drag = d.site.grab(p)
	d.drag.from, d.drag.at, d.drag.mods = p, p, mods
	v := d.site.pieceAt(p)
	if v == nil {
		return
	}
	d.drag.event = v.event
	switch edge, ok := v.edgeAt(p); {
	case v.event.Fixed || v.checkHit(p):
		d.drag.kind = dragNone
	case ok:
		d.drag.kind, d.drag.edge = dragResize, edge
	default:
		d.drag.kind = dragMove
	}
}

// DragMove implements DragMover.
func (d *dragDeck) DragMove(p Point) {
	g := &d.drag
	d.pointer, g.at = p, p
	if g.kind == dragNone || g.spent {
		return
	}
	if !g.moved {
		slop := atScale(dragSlop)
		if max(p.X-g.from.X, g.from.X-p.X) < slop && max(p.Y-g.from.Y, g.from.Y-p.Y) < slop {
			return
		}
		g.moved = true
		hoverOn(&d.hovered, nil)
		d.Select(g.event.ID)
	}
	d.followDrag()
	d.site.scrollEdge(p)
}

// PressEnd implements PressEnder: the drag drops where it is.
func (d *dragDeck) PressEnd() {
	g := d.drag
	d.edge.Stop()
	d.drag = eventDrag{mods: g.mods}
	if !g.moved || g.spent {
		return
	}
	d.dropGhosts()
	switch g.kind {
	case dragCreate:
		d.ask(g.when)
	case dragMove:
		d.moveEvent(g.event, g.when, g.copies())
	case dragResize:
		d.resizeEvent(g.event, g.when)
	}
}

// stopDrag forgets a drag whose event the model may no longer have.
func (d *dragDeck) stopDrag() {
	d.edge.Stop()
	d.landGlide()
	d.drag.spent = d.drag.kind != dragNone
	d.drag.moved = false
	d.draft = nil
	d.dropGhosts()
}

// cancelDrag puts a dragged event back, gliding where motion travels, and
// reports whether there was one.
func (d *dragDeck) cancelDrag() bool {
	if !d.drag.moved || d.drag.spent {
		return false
	}
	event, kind := d.drag.event, d.drag.kind
	d.edge.Stop()
	d.drag.spent, d.drag.moved = true, false
	if kind == dragCreate || !d.glideBack(event.ID) {
		d.dropGhosts()
	}
	return true
}

func (d *dragDeck) glideBack(id EventID) bool {
	if len(d.ghosts) != 1 || !ThemedMotion(d.site).Travels() {
		return false
	}
	ghost := d.ghosts[0]
	pieces := d.site.pieces()
	i := slices.IndexFunc(pieces, func(v *eventView) bool { return v.event.ID == id && v.form == ghost.form })
	if i < 0 {
		return false
	}
	at := d.site.ghostOrigin()
	d.glide = glide{on: true, from: ghost.view.Bounds().Shifted(-at.X, -at.Y), to: pieces[i].Bounds().Shifted(-at.X, -at.Y)}
	_, medium, _ := Current().MotionDurations()
	d.glide.cancel = anim.Play(d.site, anim.Animate(medium, func(t float64) {
		if t >= 1 {
			d.glide = glide{}
			d.dropGhosts()
			return
		}
		d.glide.t = t
		d.site.rearrangeGhosts()
	}))
	return true
}

func (d *dragDeck) landGlide() {
	if d.glide.on {
		d.glide.cancel()
		d.glide = glide{}
		d.dropGhosts()
	}
}

// followDrag puts the ghost where the drag would drop now.
func (d *dragDeck) followDrag() {
	g := &d.drag
	if g.spent {
		return
	}
	g.when = d.site.dropAt(g)
	if g.kind == dragCreate {
		d.showGhosts(EventDraft{}.event(), g.when)
		return
	}
	d.showGhosts(g.event, g.when)
	d.lift(g.event.ID, !g.copies())
}

// EventDraft is an event that is none yet: a range drawn, and what it is to be
// called, "" for nothing so far.
type EventDraft struct {
	Title string
	When  EventWhen
}

func (d EventDraft) event() Event {
	return Event{Title: cmp.Or(d.Title, Tr("New event")), Color: Current().Accent}
}

// ask draws when and asks for an event there.
func (d *dragDeck) ask(when EventWhen) {
	d.SetDraft(EventDraft{When: when})
	d.create(when)
}

// SetDraft shows an event drawn but not created yet, or none for the zero
// value: what OnCreate asked for stays until Refresh, so that the owner can ask
// what it is to be, and draw it as that is said.
func (d *dragDeck) SetDraft(draft EventDraft) {
	d.draft = draft.When
	if draft.When == nil {
		d.dropGhosts()
		return
	}
	d.showGhosts(draft.event(), draft.When)
}

// DraftBounds is where the range drawn is, in the tree's coordinates.
func (d *dragDeck) DraftBounds() (render.Rect, bool) {
	if d.draft == nil || len(d.ghosts) == 0 {
		return render.Rect{}, false
	}
	return d.ghosts[0].view.Bounds(), true
}

// showGhosts draws event at when, with the views of the pieces it is
// drawn as already.
func (d *dragDeck) showGhosts(event Event, when EventWhen) {
	old, ghosts := d.ghosts, d.site.ghostsAt(event, when)
	d.ghosts = ghosts
	same := len(ghosts) == len(old)
	for i := range ghosts {
		if i < len(old) && old[i].form == ghosts[i].form && old[i].view.event.ID == event.ID {
			ghosts[i].view = old[i].view
			if ghosts[i].view.event != event {
				ghosts[i].view.show(event, ghosts[i].form)
			}
		} else {
			same = false
			ghosts[i].view = newEventView(&d.eventDeck, event, ghosts[i].form)
			ghosts[i].view.AddClass("dragging")
		}
		ghosts[i].view.say(when)
	}
	if !same {
		clearDropped(old, ghosts)
		d.site.Invalidate()
	}
	if !slices.Equal(old, ghosts) {
		d.site.rearrangeGhosts()
	}
}

func clearDropped(old, kept []eventGhost) {
	for _, gh := range old {
		if !slices.ContainsFunc(kept, func(k eventGhost) bool { return k.view == gh.view }) {
			clearParents(gh.view)
		}
	}
}

func (d *dragDeck) dropGhosts() {
	d.lift("", false)
	if len(d.ghosts) == 0 {
		return
	}
	clearDropped(d.ghosts, nil)
	d.ghosts = nil
	d.site.rearrangeGhosts()
	d.site.Invalidate()
}

// lift dims the pieces of the event being dragged away, and none else.
func (d *dragDeck) lift(id EventID, on bool) {
	for _, v := range d.site.pieces() {
		v.SetClass(lifted, on && v.event.ID == id)
	}
}

// HoverMove implements HoverMover.
func (d *dragDeck) HoverMove(p Point) {
	d.pointer = p
	if !d.drag.moved {
		hoverOn(&d.hovered, d.site.pieceAt(p))
	}
}

// SetHovered implements HoverSetter.
func (d *dragDeck) SetHovered(on bool) {
	if !on {
		hoverOn(&d.hovered, nil)
	}
}

// ConsumeEscape implements EscapeConsumer: it puts a dragged event back,
// else lets go of the range drawn, else of the selection.
func (d *dragDeck) ConsumeEscape() bool {
	switch {
	case d.cancelDrag():
	case d.draft != nil:
		d.SetDraft(EventDraft{})
	case d.selected != "":
		d.Select("")
	default:
		return false
	}
	return true
}

// walkKey walks the events in reading order, from at while none is
// selected.
func (d *dragDeck) walkKey(a KeyAction, at EventWhen) {
	step := 0
	switch a {
	case KeyLeft, KeyUp:
		step = -1
	case KeyRight, KeyDown:
		step = 1
	default:
		return
	}
	d.SetDraft(EventDraft{})
	d.walkEvent(step, at)
}

// dragCursor is the pointer's shape while it drags or could.
func (d *dragDeck) dragCursor() string {
	resizing := func(across bool) string {
		if across {
			return xcursor.ShapeEwResize
		}
		return xcursor.ShapeNsResize
	}
	switch {
	case d.drag.moved && d.drag.kind == dragMove:
		return xcursor.ShapeGrabbing
	case d.drag.moved && d.drag.kind == dragResize:
		return resizing(d.drag.lane)
	case d.hovered != nil:
		if _, ok := d.hovered.edgeAt(d.pointer); ok {
			return resizing(d.hovered.form == eventBar)
		}
		return xcursor.ShapePointer
	}
	return ""
}

func (d *dragDeck) create(when EventWhen) {
	if d.OnCreate != nil {
		d.OnCreate(when)
	}
}

// moveEvent applies a move, or a copy, that changes when e is.
func (d *dragDeck) moveEvent(e Event, when EventWhen, copies bool) {
	apply := d.OnMove
	if copies {
		apply = d.OnCopy
	}
	if apply != nil && !sameTime(e.When, when) {
		apply(e.ID, when)
	}
}

func (d *dragDeck) resizeEvent(e Event, when EventWhen) {
	if d.OnResize != nil && !sameTime(e.When, when) {
		d.OnResize(e.ID, when)
	}
}
