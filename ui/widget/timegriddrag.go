package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// dragKind is what a drag over an event view does.
type dragKind uint8

const (
	dragNone dragKind = iota
	dragCreate
	dragMove
	dragResize
)

// gridDrag is a press on a TimeGrid and the drag it becomes once the
// pointer leaves where it landed.
type gridDrag struct {
	kind  dragKind
	event Event
	edge  eventEdge
	// lane is whether the press landed in the lane of whole days.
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

func (d *gridDrag) step() int {
	if d.mods&ModShift != 0 {
		return snapFine
	}
	return snapCoarse
}

func (d *gridDrag) copies() bool { return d.kind == dragMove && d.mods&ModAlt != 0 }

// gridGhost is a piece of the event a drag draws where it would drop.
type gridGhost struct {
	view *eventView
	// day and span place it by the clock, days and row in the lane.
	day  int
	span clockSpan
	days dateSpan
	row  int
}

// glide is a ghost on its way back to where its event stands: from to,
// both from the hours' corner, at t.
type glide struct {
	on       bool
	from, to render.Rect
	t        float64
	cancel   anim.Cancel
}

// over is where a ghost at rest at r stands while it glides over body.
func (g *glide) over(r, body render.Rect) render.Rect {
	if !g.on {
		return r
	}
	at := func(a, b int) int { return a + int(float64(float64(b-a)*g.t)+0.5) }
	return render.Rect{X: at(g.from.X, g.to.X), Y: at(g.from.Y, g.to.Y), W: at(g.from.W, g.to.W), H: at(g.from.H, g.to.H)}.Shifted(body.X, body.Y)
}

// HoldMods implements ModsFollower: Shift and Alt change what a drag does
// while it lasts.
func (g *TimeGrid) HoldMods(mods Mods) {
	g.drag.mods = mods
	if g.drag.moved {
		g.followDrag()
	}
}

// PressAt implements PressAter: it takes hold of what is under p.
func (g *TimeGrid) PressAt(p Point) {
	g.landGlide()
	g.SetDraft(nil)
	mods := g.drag.mods
	g.pointer = p
	g.drag = gridDrag{kind: dragCreate, from: p, at: p, lane: g.overLane(p), slot: g.slotAt(p), mods: mods}
	if g.overHead(p) {
		g.drag.kind = dragNone
		return
	}
	v := g.pieceAt(p)
	if v == nil {
		return
	}
	g.drag.event = v.event
	switch edge, ok := g.edgeAt(v, p); {
	case v.event.Fixed || v.checkHit(p):
		g.drag.kind = dragNone
	case ok:
		g.drag.kind, g.drag.edge = dragResize, edge
	default:
		g.drag.kind = dragMove
	}
}

// DragMove implements DragMover.
func (g *TimeGrid) DragMove(p Point) {
	d := &g.drag
	g.pointer, d.at = p, p
	if d.kind == dragNone || d.spent {
		return
	}
	if !d.moved {
		slop := atScale(timeGridSlop)
		if max(p.X-d.from.X, d.from.X-p.X) < slop && max(p.Y-d.from.Y, d.from.Y-p.Y) < slop {
			return
		}
		d.moved = true
		g.hover(nil)
		if d.kind == dragCreate {
			g.Select("")
		} else {
			g.Select(d.event.ID)
		}
	}
	g.followDrag()
	if d.lane && d.kind != dragMove || g.overLane(p) && d.kind == dragMove {
		g.edge.Stop()
		return
	}
	g.edge.Drag(g.body, p)
}

// PressEnd implements PressEnder: the drag drops where it is.
func (g *TimeGrid) PressEnd() {
	d := g.drag
	g.edge.Stop()
	g.drag = gridDrag{mods: d.mods}
	if !d.moved || d.spent {
		return
	}
	g.dropGhosts()
	switch d.kind {
	case dragCreate:
		g.SetDraft(d.when)
		g.create(d.when)
	case dragMove:
		g.moveEvent(d.event, d.when, d.copies())
	case dragResize:
		g.resizeEvent(d.event, d.when)
	}
}

// stopDrag forgets a drag whose event the model may no longer have.
func (g *TimeGrid) stopDrag() {
	g.edge.Stop()
	g.landGlide()
	g.drag.spent = g.drag.kind != dragNone
	g.drag.moved = false
	g.draft = nil
	g.dropGhosts()
}

// cancelDrag puts a dragged event back, gliding where motion travels, and
// reports whether there was one.
func (g *TimeGrid) cancelDrag() bool {
	if !g.drag.moved || g.drag.spent {
		return false
	}
	event, kind := g.drag.event, g.drag.kind
	g.edge.Stop()
	g.drag.spent, g.drag.moved = true, false
	if kind == dragCreate || !g.glideBack(event.ID) {
		g.dropGhosts()
	}
	return true
}

func (g *TimeGrid) glideBack(id EventID) bool {
	i := slices.IndexFunc(g.body.placed, func(p placedEvent) bool { return p.view.event.ID == id })
	if i < 0 || len(g.ghosts) != 1 || g.ghosts[0].view.form != eventBlock || !ThemedMotion(g).Travels() {
		return false
	}
	home := g.body.placed[i].view.Bounds()
	body := g.body.Bounds()
	g.glide = glide{on: true, from: g.ghosts[0].view.Bounds().Shifted(-body.X, -body.Y), to: home.Shifted(-body.X, -body.Y)}
	_, medium, _ := Current().MotionDurations()
	g.glide.cancel = anim.Play(g, anim.Animate(medium, func(t float64) {
		if t >= 1 {
			g.glide = glide{}
			g.dropGhosts()
			return
		}
		g.glide.t = t
		g.body.rearrange()
	}))
	return true
}

func (g *TimeGrid) landGlide() {
	if g.glide.on {
		g.glide.cancel()
		g.glide = glide{}
		g.dropGhosts()
	}
}

// followDrag puts the ghost where the drag would drop now.
func (g *TimeGrid) followDrag() {
	d := &g.drag
	if g.days == 0 || d.spent {
		return
	}
	event := d.event
	switch d.kind {
	case dragCreate:
		event, d.when = g.draftEvent(), g.drawn(d)
	case dragMove:
		d.when = g.movedBy(d)
	case dragResize:
		d.when = g.resizedBy(d)
	}
	g.showGhosts(event, d.when)
	g.lift(d.event.ID, d.kind != dragCreate && !d.copies())
}

// drawn is the range a drag over empty time draws.
func (g *TimeGrid) drawn(d *gridDrag) EventWhen {
	to := g.slotAt(d.at)
	if d.lane {
		return EventDays{minDate(d.slot.day, to.day), maxDate(d.slot.day, to.day)}
	}
	from := slotTime{d.slot.day, snapDown(d.slot.minute, d.step())}
	to.minute = snapNear(to.minute, d.step())
	return spanning(from, to, d.step(), g.zone)
}

// movedBy is when the dragged event would be: as far from the pointer as
// it was pressed, of whole days over the lane and by the clock over the
// hours.
func (g *TimeGrid) movedBy(d *gridDrag) EventWhen {
	to := g.slotAt(d.at)
	days := daysBetween(d.slot.day, to.day)
	if g.overLane(d.at) {
		if d.lane {
			return movedDays(d.event.When, days, g.zone)
		}
		return EventDays{to.day, to.day}
	}
	w, timed := d.event.When.(EventTimes)
	if d.lane || !timed {
		at := slotTime{to.day, min(snapNear(to.minute, d.step()), dayMinutes-hourMinutes)}
		return EventTimes{at.in(g.zone), slotTime{at.day, at.minute + hourMinutes}.in(g.zone)}
	}
	start := slotOf(w.Start, g.zone)
	return movedTo(w, slotTime{start.day.AddDays(days), snapNear(start.minute+to.minute-d.slot.minute, d.step())}, g.zone)
}

func (g *TimeGrid) resizedBy(d *gridDrag) EventWhen {
	to := g.slotAt(d.at)
	w, timed := d.event.When.(EventTimes)
	if d.lane || !timed {
		return resizedDays(d.event.When, d.edge, to.day, g.zone)
	}
	to.minute = snapNear(to.minute, d.step())
	return resizedTo(w, d.edge, to, d.step(), g.zone)
}

func (g *TimeGrid) draftEvent() Event {
	return Event{Title: Tr("New event"), Color: Current().Accent}
}

// SetDraft shows a range drawn but not created yet, or none for nil: what
// OnCreate asked for stays until Refresh, so that the owner can ask what
// it is to be.
func (g *TimeGrid) SetDraft(when EventWhen) {
	g.draft = when
	if when == nil {
		g.dropGhosts()
		return
	}
	g.showGhosts(g.draftEvent(), when)
}

// DraftBounds is where the range drawn is, in the tree's coordinates.
func (g *TimeGrid) DraftBounds() (render.Rect, bool) {
	if g.draft == nil || len(g.ghosts) == 0 {
		return render.Rect{}, false
	}
	return g.ghosts[0].view.Bounds(), true
}

// showGhosts draws event at when over the days shown.
func (g *TimeGrid) showGhosts(event Event, when EventWhen) {
	ghosts := g.ghostsAt(event, when)
	same := len(ghosts) == len(g.ghosts) && !slices.ContainsFunc(ghosts, func(gh gridGhost) bool { return gh.view == nil })
	old := g.ghosts
	g.ghosts = ghosts
	for i := range ghosts {
		if ghosts[i].view == nil {
			ghosts[i].view = newEventView(&g.eventDeck, event, ghosts[i].form())
			ghosts[i].view.AddClass("dragging")
		}
		ghosts[i].view.say(when)
	}
	if !same {
		g.dropViews(old, ghosts)
		g.Invalidate()
	}
	g.body.rearrange()
	g.rearrange()
}

func (gh gridGhost) form() eventForm {
	if gh.days != (dateSpan{}) {
		return eventBar
	}
	return eventBlock
}

// ghostsAt is the pieces event shows as at when, with the views of those
// on show already.
func (g *TimeGrid) ghostsAt(event Event, when EventWhen) []gridGhost {
	var out []gridGhost
	add := func(gh gridGhost) {
		if i := len(out); i < len(g.ghosts) && g.ghosts[i].form() == gh.form() && g.ghosts[i].view.event.ID == event.ID {
			gh.view = g.ghosts[i].view
		}
		out = append(out, gh)
	}
	shown, days := g.span(), eventDays(when, g.zone)
	if !shown.meets(days) {
		return nil
	}
	if fillsDays(when) {
		row := 0
		if i := slices.IndexFunc(g.lane, func(l laneEvent) bool { return l.view.event.ID == event.ID && l.view.Visible() }); i >= 0 {
			row = g.lane[i].row
		}
		add(gridGhost{days: dateSpan{maxDate(days.first, shown.first), minDate(days.last, shown.last)}, row: row})
		return out
	}
	w, _ := when.(EventTimes)
	for day := range g.days {
		if span, ok := clockSpanOn(w, g.first.AddDays(day), g.zone); ok {
			add(gridGhost{day: day, span: seenSpan(span)})
		}
	}
	return out
}

func (g *TimeGrid) dropViews(ghosts, kept []gridGhost) {
	for _, gh := range ghosts {
		if !slices.ContainsFunc(kept, func(k gridGhost) bool { return k.view == gh.view }) {
			clearParents(gh.view)
		}
	}
}

func (g *TimeGrid) dropGhosts() {
	g.lift("", false)
	if len(g.ghosts) == 0 {
		return
	}
	g.dropViews(g.ghosts, nil)
	g.ghosts = nil
	g.body.rearrange()
	g.Invalidate()
}

// lift dims the pieces of the event being dragged away, and none else.
func (g *TimeGrid) lift(id EventID, on bool) {
	for _, v := range g.pieces() {
		v.SetClass(lifted, on && v.event.ID == id)
	}
}

func (g *TimeGrid) arrangeGhosts() {
	for _, gh := range g.ghosts {
		if gh.view.form == eventBar {
			setParents(g, gh.view)
			ArrangeOwn(gh.view, g.laneRect(gh.days, gh.row))
		}
	}
}

// HoverMove implements HoverMover.
func (g *TimeGrid) HoverMove(p Point) {
	g.pointer = p
	if g.drag.moved {
		return
	}
	g.hover(g.pieceAt(p))
}

// SetHovered implements HoverSetter.
func (g *TimeGrid) SetHovered(on bool) {
	if !on {
		g.hover(nil)
	}
}

func (g *TimeGrid) hover(v *eventView) {
	if v == g.hovered {
		return
	}
	if g.hovered != nil {
		g.hovered.setHovered(false)
	}
	g.hovered = v
	if v != nil {
		v.setHovered(true)
	}
}

// ClickAt implements Clicker: it selects the event under p, checks a task
// off by its circle, opens a day by its name, and unfolds the lane by
// what it leaves out.
func (g *TimeGrid) ClickAt(p Point) {
	if g.drag.moved || g.drag.spent {
		return
	}
	if day, ok := g.moreAt(p); ok {
		if g.laneRoom(g.bounds.H) < g.rows && g.OnOpenDay != nil {
			g.OnOpenDay(day)
			return
		}
		g.SetLaneOpen(true)
		return
	}
	if g.overHead(p) {
		if g.OnOpenDay != nil {
			g.OnOpenDay(g.dayAt(p.X))
		}
		return
	}
	v := g.pieceAt(p)
	switch {
	case v == nil:
		g.Select("")
		g.moveCursor(slotTime{g.dayAt(p.X), snapDown(g.minuteAt(p.Y), keyStep)})
	case v.checkHit(p):
		g.toggle(v.event)
	default:
		g.Select(v.event.ID)
	}
}

// DoubleClickAt implements DoubleClicker: it opens the event under p, or
// asks for one there.
func (g *TimeGrid) DoubleClickAt(p Point) {
	if g.drag.moved || g.drag.spent || g.overHead(p) {
		return
	}
	v := g.pieceAt(p)
	switch {
	case v != nil && v.checkHit(p):
		g.toggle(v.event)
	case v != nil:
		g.open(v.event.ID)
	case g.overLane(p):
		day := g.dayAt(p.X)
		g.ask(EventDays{day, day})
	default:
		g.ask(g.hourFrom(slotTime{g.dayAt(p.X), snapDown(g.minuteAt(p.Y), keyStep)}))
	}
}

// ask draws when and asks for an event there.
func (g *TimeGrid) ask(when EventWhen) {
	g.SetDraft(when)
	g.create(when)
}

func (g *TimeGrid) hourFrom(at slotTime) EventTimes {
	at.minute = min(at.minute, dayMinutes-hourMinutes)
	return EventTimes{at.in(g.zone), slotTime{at.day, at.minute + hourMinutes}.in(g.zone)}
}

// KeyAction implements KeyActionHandler; see TimeGrid.
func (g *TimeGrid) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(g) {
		return
	}
	switch {
	case a == KeyDismiss:
		g.ConsumeEscape()
	case mods&ModAlt != 0:
		g.moveKey(a, mods&ModShift != 0)
	case mods&ModCtrl != 0:
		g.walkKey(a)
	case g.selectedKey(a):
	case mods&ModShift != 0:
		g.rangeKey(a)
	default:
		g.timeKey(a)
	}
}

// ConsumeEscape implements EscapeConsumer: it puts a dragged event back,
// else lets go of the range drawn, else of the selection.
func (g *TimeGrid) ConsumeEscape() bool {
	switch {
	case g.cancelDrag():
	case g.draft != nil:
		g.SetDraft(nil)
	case g.selected != "":
		g.Select("")
	default:
		return false
	}
	return true
}

// moveKey moves the selected event by a key, or its end.
func (g *TimeGrid) moveKey(a KeyAction, resizes bool) {
	e, ok := g.find(g.selected)
	if !ok || e.Fixed {
		return
	}
	w, timed := e.When.(EventTimes)
	timed = timed && !g.inLaneOf(e)
	days, minutes := 0, 0
	switch a {
	case KeyLeft:
		days = -1
	case KeyRight:
		days = 1
	case KeyUp:
		minutes = -snapCoarse
	case KeyDown:
		minutes = snapCoarse
	case KeyPriorPage:
		if day := eventDays(e.When, g.zone).first; timed {
			g.moveEvent(e, EventDays{day, day}, false)
		}
		return
	case KeyNextPage:
		if !timed {
			g.moveEvent(e, g.hourFrom(slotTime{eventDays(e.When, g.zone).first, morning}), false)
		}
		return
	default:
		return
	}
	switch {
	case !timed && resizes:
		g.resizeEvent(e, resizedDays(e.When, edgeEnd, eventDays(e.When, g.zone).last.AddDays(days), g.zone))
	case resizes:
		end := slotOf(w.End, g.zone)
		g.resizeEvent(e, resizedTo(w, edgeEnd, slotTime{end.day.AddDays(days), end.minute + minutes}, snapCoarse, g.zone))
	case !timed:
		g.moveEvent(e, movedDays(e.When, days, g.zone), false)
	default:
		start := slotOf(w.Start, g.zone)
		g.moveEvent(e, movedTo(w, slotTime{start.day.AddDays(days), start.minute + minutes}, g.zone), false)
	}
}

// walkKey walks the events in reading order, from the time the keyboard
// is at while none is selected.
func (g *TimeGrid) walkKey(a KeyAction) {
	step := 0
	switch a {
	case KeyLeft, KeyUp:
		step = -1
	case KeyRight, KeyDown:
		step = 1
	default:
		return
	}
	g.SetDraft(nil)
	g.walkEvent(step, func(events []Event) int {
		at := Event{When: EventTimes{g.cursor.in(g.zone), g.cursor.in(g.zone)}}
		next := slices.IndexFunc(events, func(e Event) bool { return compareEvents(at, e, g.zone) <= 0 })
		if next < 0 {
			next = len(events)
		}
		if step < 0 {
			return next - 1
		}
		return next
	})
}

// rangeKey draws a range from the time the keyboard is at.
func (g *TimeGrid) rangeKey(a KeyAction) {
	if g.draft == nil {
		g.anchor = g.cursor
	}
	to, ok := g.stepped(a, snapCoarse)
	if !ok {
		return
	}
	to.day = minDate(maxDate(to.day, g.first), g.span().last)
	g.Select("")
	g.cursor = to
	g.SetDraft(spanning(g.anchor, to, snapCoarse, g.zone))
	g.revealSpan(clockSpan{to.minute, to.minute})
	Announce(g, g.spokenTime(g.draft), Polite)
}

// timeKey walks the time, and creates where it is.
func (g *TimeGrid) timeKey(a KeyAction) {
	switch a {
	case KeyEnter, KeySpace:
		if g.draft != nil {
			g.create(g.draft)
			return
		}
		g.ask(g.hourFrom(g.cursor))
		return
	case KeyPriorPage:
		g.page(-1)
		return
	case KeyNextPage:
		g.page(1)
		return
	}
	if to, ok := g.stepped(a, keyStep); ok {
		g.SetDraft(nil)
		g.Select("")
		g.moveCursor(to)
		Announce(g, g.spokenSlot(), Polite)
	}
}

// stepped is where a key takes the cursor, minutes up or down.
func (g *TimeGrid) stepped(a KeyAction, minutes int) (slotTime, bool) {
	to, last := g.cursor, dayMinutes-minutes
	switch a {
	case KeyLeft:
		to.day = to.day.AddDays(-1)
	case KeyRight:
		to.day = to.day.AddDays(1)
	case KeyUp:
		to.minute = max(0, snapUp(to.minute, minutes)-minutes)
	case KeyDown:
		to.minute = min(last, snapDown(to.minute, minutes)+minutes)
	case KeyHome:
		to.minute = 0
	case KeyEnd:
		to.minute = last
	default:
		return to, false
	}
	return to, true
}

func (g *TimeGrid) page(dir int) {
	x, y := g.scroll.Offset()
	g.scroll.scrollTo(x, y+dir*g.scroll.viewH*3/4)
	g.cursor.minute = min(max(0, g.cursor.minute+dir*g.minutesIn(g.scroll.viewH*3/4)), dayMinutes-keyStep)
	g.body.Invalidate()
}

func (g *TimeGrid) minutesIn(px int) int {
	return snapNear(int(float64(px)*hourMinutes/lengths().PxF(g.hour)), keyStep)
}

// moveCursor puts the keyboard at to, moving on to the days it is in.
func (g *TimeGrid) moveCursor(to slotTime) {
	shown := g.span()
	if to.day.Before(shown.first) || shown.last.Before(to.day) {
		by := g.days
		if to.day.Before(shown.first) {
			by = -g.days
		}
		g.SetDays(g.first.AddDays(by), g.days)
		if g.OnDays != nil {
			g.OnDays(g.first)
		}
	}
	g.cursor = to
	g.revealSpan(clockSpan{to.minute, min(dayMinutes, to.minute+keyStep)})
	g.body.Invalidate()
}
