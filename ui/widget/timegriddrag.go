package widget

import (
	"slices"
)

// drawn is the range a drag over empty time draws.
func (g *TimeGrid) drawn(d *eventDrag) EventWhen {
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
func (g *TimeGrid) movedBy(d *eventDrag) EventWhen {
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

func (g *TimeGrid) resizedBy(d *eventDrag) EventWhen {
	to := g.slotAt(d.at)
	w, timed := d.event.When.(EventTimes)
	if d.lane || !timed {
		return resizedDays(d.event.When, d.edge, to.day, g.zone)
	}
	to.minute = snapNear(to.minute, d.step())
	return resizedTo(w, d.edge, to, d.step(), g.zone)
}

// dropAt implements dragSite.
func (g *TimeGrid) dropAt(d *eventDrag) EventWhen {
	switch d.kind {
	case dragMove:
		return g.movedBy(d)
	case dragResize:
		return g.resizedBy(d)
	}
	return g.drawn(d)
}

// grab implements dragSite.
func (g *TimeGrid) grab(p Point) eventDrag {
	d := eventDrag{kind: dragCreate, lane: g.overLane(p), slot: g.slotAt(p)}
	if g.overHead(p) {
		d.kind = dragNone
	}
	return d
}

// scrollEdge implements dragSite: the hours scroll, unless the drag is
// over the lane, or keeps to it.
func (g *TimeGrid) scrollEdge(p Point) {
	d := &g.drag
	if d.lane && d.kind != dragMove || g.overLane(p) && d.kind == dragMove {
		g.edge.Stop()
		return
	}
	g.edge.Drag(g.body, p)
}

// ghostsAt implements dragSite.
func (g *TimeGrid) ghostsAt(e Event, when EventWhen) []eventGhost {
	shown, days := g.span(), eventDays(when, g.zone)
	if !shown.meets(days) {
		return nil
	}
	if fillsDays(when) {
		row := 0
		if i := slices.IndexFunc(g.lane, func(l laneEvent) bool { return l.view.event.ID == e.ID && l.view.Visible() }); i >= 0 {
			row = g.lane[i].row
		}
		return []eventGhost{{form: eventBar, days: days.within(shown), row: row}}
	}
	var out []eventGhost
	w, _ := when.(EventTimes)
	for day := range g.days {
		if span, ok := clockSpanOn(w, g.first.AddDays(day), g.zone); ok {
			out = append(out, eventGhost{form: eventBlock, day: day, span: seenSpan(span)})
		}
	}
	return out
}

func (g *TimeGrid) rearrangeGhosts() {
	g.body.rearrange()
	g.rearrange()
}

func (g *TimeGrid) ghostOrigin() Point { return Point{X: g.body.bounds.X, Y: g.body.bounds.Y} }

func (g *TimeGrid) arrangeGhosts() {
	for _, gh := range g.ghosts {
		if gh.view.form == eventBar {
			setParents(g, gh.view)
			ArrangeOwn(gh.view, g.glide.over(g.laneRect(gh.days, gh.row), g.ghostOrigin()))
		}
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
	if v := g.pieceAt(p); v != nil {
		v.click(p)
		return
	}
	g.Select("")
	g.moveCursor(slotTime{g.dayAt(p.X), snapDown(g.minuteAt(p.Y), keyStep)})
}

// DoubleClickAt implements DoubleClicker: it opens the event under p, or
// asks for one there.
func (g *TimeGrid) DoubleClickAt(p Point) {
	if g.drag.moved || g.drag.spent || g.overHead(p) {
		return
	}
	switch v := g.pieceAt(p); {
	case v != nil:
		v.doubleClick(p)
	case g.overLane(p):
		day := g.dayAt(p.X)
		g.ask(EventDays{day, day})
	default:
		g.ask(g.hourFrom(slotTime{g.dayAt(p.X), snapDown(g.minuteAt(p.Y), keyStep)}))
	}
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
