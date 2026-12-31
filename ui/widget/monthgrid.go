package widget

import (
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// The lengths a MonthGrid lays out by, at scale 1.
const (
	monthTitleH = 44
	monthNamesH = 24
	monthDayH   = 26
	monthColMin = 40
	monthGap    = 2
)

const (
	// monthWeeks is how many weeks a MonthGrid shows at once.
	monthWeeks = 6
	// monthAround is how many weeks before and after those shown are
	// asked for with them, so that scrolling on asks for none.
	monthAround = 26
	// monthTitle is the size of the month's name to the grid's text.
	monthTitle = 1.45
)

// MonthGrid shows weeks as rows of days with their events, which span the
// days they take; a day with more than it has room for says how many are
// left out. The weeks scroll without end, the header naming the month
// they are in.
//
// Pointer: a drag over days asks for an event of them (OnCreate), a drag
// of an event moves it to another day, and of the end of a bar resizes
// it; Alt copies and Escape puts it back, and the weeks scroll while a
// drag rests at their edge. A click selects, a double click opens or
// creates, and a day's number and what it leaves out open the day
// (OnOpenDay).
//
// Keyboard: the arrows walk the days and weeks, with Shift drawing a range
// Enter creates; with Ctrl they walk the events, and with Alt they move
// the selected one, Shift resizing it. Enter opens an event or creates
// one, Space opens the day or checks a task off, Delete deletes and Escape
// lets go. PageUp and PageDown go by month, Home and End to the ends of
// the week.
type MonthGrid struct {
	node
	dragDeck
	parts eventParts
	list  *List

	// month is the first of the month the header names, before the one it
	// named, which it turns from at turned, 0 to 1; title and titled are
	// their names.
	month, before Date
	untitled      bool
	weekNumbers   bool
	title, titled string
	turned        float64
	cancelTurn    anim.Cancel

	// events are those of the weeks asked, by the week they show in.
	events []Event
	weeks  map[int][]*Event
	asked  dateSpan
	// written is the writing (eventDeck.said) of the weeks on show.
	written uint64
	// showing is a week to scroll to the top once there is a view, -1 for
	// none.
	showing int
	last    arrangement

	// OnMonth hears the month the header names change.
	OnMonth func(first Date)
}

// NewMonthGrid returns a grid showing the month of day, set in tf.
func NewMonthGrid(tf TextFace, src EventSource, day Date) *MonthGrid {
	g := &MonthGrid{turned: 1, month: day.FirstOfMonth()}
	g.init("widget.NewMonthGrid", tf, src, g)
	g.parts.init(g)
	g.title = g.monthTitle(g.month)
	g.list = NewList[*monthWeek](g, 1)
	g.list.SetSelectionMode(SelectionNone)
	g.list.AddClass("weeks")
	g.list.WatchRange(g.scrolled)
	g.cursor.day = day
	if today := g.shownDay(); today.FirstOfMonth() == g.month {
		g.cursor.day = today
	}
	g.showing = g.weekOf(g.month)
	return g
}

func (g *MonthGrid) origin() Date { return calendarFirst.WeekStart(g.names.FirstWeekday()) }

// weekOf is the index of the week day is in, weekAt the first day of one.
func (g *MonthGrid) weekOf(day Date) int { return floorDiv(daysBetween(g.origin(), day), weekDays) }

func (g *MonthGrid) weekAt(i int) Date { return g.origin().AddDays(i * weekDays) }

func (g *MonthGrid) weekSpan(i int) dateSpan {
	first := g.weekAt(i)
	return dateSpan{first, first.AddDays(weekDays - 1)}
}

// Len implements ListModel: the weeks from calendarFirst to calendarLast.
func (g *MonthGrid) Len() int { return g.weekOf(calendarLast) + 1 }

// Row implements ListModel.
func (g *MonthGrid) Row(i int) *monthWeek {
	g.asks(i)
	return newMonthWeek(g, i)
}

// Month is the first of the month the header names.
func (g *MonthGrid) Month() Date { return g.month }

// SetTitled shows the month's name over the weeks, or leaves it to who
// hears OnMonth.
func (g *MonthGrid) SetTitled(on bool) {
	if on != g.untitled {
		return
	}
	g.untitled = !on
	g.InvalidateLayout()
}

// SetWeekNumbers shows the number of each week in its first day's corner.
func (g *MonthGrid) SetWeekNumbers(on bool) {
	if on == g.weekNumbers {
		return
	}
	g.weekNumbers = on
	g.Invalidate()
}

// ShowDay scrolls to the month of day and puts the keyboard on it.
func (g *MonthGrid) ShowDay(day Date) {
	day = inCalendar(day)
	g.setCursor(day)
	g.showMonth(day)
}

func (g *MonthGrid) showMonth(day Date) {
	g.showing = g.weekOf(day.FirstOfMonth())
	g.list.kin.stop()
	g.rearrange()
	g.Invalidate()
}

// asks loads the weeks around week i, unless they are.
func (g *MonthGrid) asks(i int) {
	if g.weeks != nil && g.asked.meets(g.weekSpan(i)) {
		return
	}
	from, to := i-monthAround, i+monthAround
	g.asked = dateSpan{g.weekAt(from), g.weekSpan(to).last}
	g.events = g.load(g.asked.first, g.asked.last)
	g.weeks = make(map[int][]*Event)
	for i := range g.events {
		e := &g.events[i]
		days := eventDays(e.When, g.zone)
		for w := max(from, g.weekOf(days.first)); w <= min(to, g.weekOf(days.last)); w++ {
			g.weeks[w] = append(g.weeks[w], e)
		}
	}
}

// reload implements deckHost: only the weeks whose events changed show again.
func (g *MonthGrid) reload() {
	g.stopDrag()
	g.weeks = nil
	first, last := g.shownWeeks()
	if last > first {
		g.asks(first)
		g.keepSelected()
	}
	if g.written != g.said {
		g.written = g.said
		g.hovered = nil
		g.title = g.monthTitle(g.month)
		g.list.Refresh()
		g.InvalidateLayout()
		return
	}
	g.eachWeek(func(w *monthWeek) { w.follow(g.weeks[w.index]) })
	maps.DeleteFunc(g.list.parked, func(i int, r *listRow) bool {
		w, ok := r.row.(*monthWeek)
		return !ok || !w.has(g.weeks[i])
	})
}

// shownWeeks are the weeks in view, last past them.
func (g *MonthGrid) shownWeeks() (first, last int) {
	rows := g.list.realized()
	if len(rows) == 0 {
		return 0, 0
	}
	return rows[0].idx, rows[len(rows)-1].idx + 1
}

func (g *MonthGrid) eachWeek(visit func(w *monthWeek)) {
	for _, r := range g.list.realized() {
		if w, ok := r.row.(*monthWeek); ok {
			visit(w)
		}
	}
}

// pieces implements deckHost.
func (g *MonthGrid) pieces() []*eventView {
	var out []*eventView
	g.eachWeek(func(w *monthWeek) {
		for _, p := range w.pieces {
			out = append(out, p.view)
		}
	})
	return out
}

// loaded implements deckHost.
func (g *MonthGrid) loaded() []Event { return g.events }

// revealEvent implements deckHost: the keyboard goes on from the event.
func (g *MonthGrid) revealEvent(e Event) {
	days := eventDays(e.When, g.zone)
	if !days.meets(dateSpan{g.cursor.day, g.cursor.day}) {
		g.setCursor(inCalendar(days.first))
	}
	g.revealWeek(g.weekOf(g.cursor.day))
}

func (g *MonthGrid) revealWeek(i int) {
	if g.list.view.H > 0 && g.showing < 0 {
		g.list.kin.stop()
		g.list.scrollTo(i)
	}
}

// showNow implements deckHost.
func (g *MonthGrid) showNow() {
	if g.passNow() {
		g.Invalidate()
	}
}

// scrolled follows the weeks moving: the header names the month most of
// them are of, and what a drag draws moves with them.
func (g *MonthGrid) scrolled() {
	if len(g.ghosts) > 0 {
		g.rearrange()
	}
	if g.list.view.H <= 0 {
		return
	}
	mid := g.list.offY + g.list.view.H/2
	g.nameMonth(g.weekAt(g.list.lines.at(mid)).AddDays(weekDays / 2).FirstOfMonth())
}

func (g *MonthGrid) nameMonth(month Date) {
	if month == g.month {
		return
	}
	g.before, g.month = g.month, month
	g.titled, g.title = g.title, g.monthTitle(month)
	if g.cancelTurn != nil {
		g.cancelTurn()
		g.cancelTurn = nil
	}
	g.turned = 1
	if !g.untitled && g.arranges > 1 && ThemedMotion(g).Travels() {
		g.turned = 0
		_, medium, _ := Current().MotionDurations()
		g.cancelTurn = anim.Play(g, anim.Animate(medium, func(t float64) {
			g.turned = t
			g.InvalidateRect(g.titleRect())
		}))
	}
	g.InvalidateRect(g.titleRect())
	g.eachWeek(func(w *monthWeek) { w.Invalidate() })
	MarkA11yChanged()
	if g.OnMonth != nil {
		g.OnMonth(month)
	}
}

func (g *MonthGrid) titleRect() render.Rect {
	return render.Rect{X: g.bounds.X, Y: g.bounds.Y, W: g.bounds.W, H: g.titleH()}
}

func (g *MonthGrid) titleH() int {
	if g.untitled {
		return 0
	}
	return atScale(monthTitleH)
}

func (g *MonthGrid) headH() int { return g.titleH() + atScale(monthNamesH) }

// Measure implements Widget.
func (g *MonthGrid) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := g.measureHit(axis, forSize); ok {
		return sz
	}
	v := g.style(g)
	return g.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, _ int) Sizes {
		if axis == Row {
			return Sizes{Min: weekDays * atScale(monthColMin), Nat: 2 * weekDays * atScale(monthColMin)}
		}
		row := atScale(monthDayH) + g.lineH()
		return Sizes{Min: g.headH() + 2*row, Nat: g.headH() + monthWeeks*(row+g.lineH())}
	}))
}

// lineH is the height of a line of an event, the gap below it with it.
func (g *MonthGrid) lineH() int {
	face := g.detailText()
	return face.Font.Shape("lg", face.Px).LineHeight() + 2*atScale(monthGap) + atScale(monthGap)
}

// Arrange implements Widget: a view of another height shows as many weeks,
// from the same one on.
func (g *MonthGrid) Arrange(r render.Rect) {
	if g.last.holds(g, r) {
		return
	}
	defer g.last.begin(&g.node, r).end()
	g.node.Arrange(r)
	setParents(g, g.list)
	grid := DeviceGrid(g)
	row := max(1, (r.H-g.headH())/monthWeeks/grid*grid)
	view := render.Rect{X: r.X, Y: r.Y + g.headH(), W: r.W, H: row * monthWeeks}
	if row != g.list.even.rowH {
		top := g.list.lines.at(g.list.offY)
		g.list.even.rowH = row
		if g.showing < 0 {
			g.showing = top
		}
		g.list.InvalidateLayout()
	}
	if g.showing >= 0 && view.H > 0 {
		g.asks(g.showing)
		g.list.countLines()
		g.list.offY = g.list.lines.top(g.showing)
		g.list.rearrange()
		g.showing = -1
	}
	ArrangeOwn(g.list, view)
	if g.drag.moved {
		g.followDrag()
	}
	for _, gh := range g.ghosts {
		setParents(g, gh.view)
		ArrangeOwn(gh.view, g.glide.over(g.lineRect(gh.days, gh.row), g.ghostOrigin()))
	}
	g.syncTick()
}

// lineRect is where days of one week stand in row of their lines.
func (g *MonthGrid) lineRect(days dateSpan, row int) render.Rect {
	i := g.weekOf(days.first)
	return lineRectIn(g.list.cellRect(i), days, g.weekAt(i), row, g.lineH())
}

func lineRectIn(week render.Rect, days dateSpan, first Date, row, lineH int) render.Rect {
	from, to := columnOf(week, daysBetween(first, days.first)), columnOf(week, daysBetween(first, days.last))
	gap := atScale(monthGap)
	return render.Rect{X: from.x + gap, Y: week.Y + atScale(monthDayH) + row*lineH, W: max(1, to.x+to.w-from.x-2*gap), H: lineH - gap}
}

// columnOf is the column of a week's day across r.
func columnOf(r render.Rect, day int) horizontal {
	x := r.X + day*r.W/weekDays
	return horizontal{x, r.X + (day+1)*r.W/weekDays - x}
}

// Children implements the child walk.
func (g *MonthGrid) Children() []Widget { return g.AppendChildren(nil) }

// AppendChildren appends Children onto buf.
func (g *MonthGrid) AppendChildren(buf []Widget) []Widget {
	buf = append(buf, g.list)
	for _, gh := range g.ghosts {
		buf = append(buf, gh.view)
	}
	return buf
}

func (g *MonthGrid) appendStyleKids(buf []Widget) []Widget {
	return g.parts.kids(g.AppendChildren(buf))
}

// AppendAccessibleChildren implements AccessibleParent: the events in
// view and what the days leave out, rather than the rows they lie in.
func (g *MonthGrid) AppendAccessibleChildren(buf []Widget) []Widget {
	g.eachWeek(func(w *monthWeek) { buf = w.AppendChildren(buf) })
	return buf
}

// AccessibleFocus implements AccessibleFocuser.
func (g *MonthGrid) AccessibleFocus() Widget { return g.accessibleFocus() }

// Role implements Roleer.
func (*MonthGrid) Role() Role { return RoleCalendar }

func (g *MonthGrid) a11yName() string { return g.title }

func (g *MonthGrid) a11yDescription() string { return g.spokenDay() }

// spokenDay says the day the keyboard is on and how many events it has.
func (g *MonthGrid) spokenDay() string {
	day, n := g.cursor.day, 0
	for _, e := range g.weeks[g.weekOf(day)] {
		if eventDays(e.When, g.zone).meets(dateSpan{day, day}) {
			n++
		}
	}
	return g.longDate(day) + ", " + eventCount(n)
}

func (g *MonthGrid) elementName() (Widget, string) { return g, "monthgrid" }

func (g *MonthGrid) ownInk() (Widget, render.Insets, bool) { return g, render.Insets{}, true }

func (g *MonthGrid) damageClip() (render.Rect, bool, bool) { return g.list.view, true, false }

// clearOver lets the weeks move their pixels: only what a drag draws
// covers them.
func (g *MonthGrid) clearOver(*DamageCollector, Widget, render.Rect) bool { return len(g.ghosts) == 0 }

// FocusRing implements FocusRinger: the ring goes around the selected
// event or the day the keyboard is on, which the grid paints with them.
func (*MonthGrid) FocusRing() (render.Rect, render.Corners) { return render.Rect{}, render.Corners{} }

// HitTest implements Widget: the grid takes the pointer for its events.
func (g *MonthGrid) HitTest(p Point) Widget { return g.HitLeaf(g, p) }

// focusGroup implements focusGroup: the grid is one Tab stop.
func (*MonthGrid) focusGroup() {}

// Paint implements Widget.
func (g *MonthGrid) Paint(cv *render.Canvas) {
	v := g.style(g)
	paintBoxBehind(cv, v, g.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, 0))
	if !g.untitled {
		g.paintTitle(cv)
	}
	face := g.detailText()
	names := render.Rect{X: g.bounds.X, Y: g.bounds.Y + g.titleH(), W: g.bounds.W, H: atScale(monthNamesH)}
	first := g.names.FirstWeekday()
	for i := range weekDays {
		c := columnOf(names, i)
		name := g.names.WeekdayName((first + time.Weekday(i)) % weekDays)
		box := render.Rect{X: c.x, Y: names.Y, W: c.w - atScale(eventPadX), H: names.H}
		face.Font.DrawAligned(cv, name, box, face.Px, g.parts.heading.foreground(Current().TextMuted), render.AlignEnd)
	}
	PaintChild(cv, g.list)
	prev := cv.PushClip(g.list.view)
	for _, gh := range g.ghosts {
		PaintChild(cv, gh.view)
	}
	cv.PopClip(prev)
}

// paintTitle paints the month's name, rising into place over the last
// one's as the weeks turn to a later month and sinking to an earlier.
func (g *MonthGrid) paintTitle(cv *render.Canvas) {
	r := g.titleRect()
	face := g.parts.title.textFace(TextFace{Font: g.text.Font, Px: g.text.Px * monthTitle})
	col := g.parts.title.foreground(Current().Text)
	r.X += atScale(eventPadX)
	draw := func(title string, off int, alpha float64) {
		at := r
		at.Y += off
		face.Font.DrawAligned(cv, title, at, face.Px, scaleAlpha(col, alpha), render.AlignStart)
	}
	if g.turned >= 1 {
		draw(g.title, 0, 1)
		return
	}
	way := r.H / 3
	if g.month.Before(g.before) {
		way = -way
	}
	prev := cv.PushClip(r)
	draw(g.titled, -int(float64(way)*g.turned), 1-g.turned)
	draw(g.title, way-int(float64(way)*g.turned), g.turned)
	cv.PopClip(prev)
}

// ScrollBy implements ScrollHandler.
func (g *MonthGrid) ScrollBy(dx, dy int) { g.list.ScrollBy(dx, dy) }

// ScrollPixels implements PixelScroller.
func (g *MonthGrid) ScrollPixels(dx, dy float64) { g.list.ScrollPixels(dx, dy) }

// ScrollEnd implements ScrollEnder.
func (g *MonthGrid) ScrollEnd() { g.list.ScrollEnd() }

func (g *MonthGrid) weekUnder(p Point) *monthWeek {
	if !g.list.view.Contains(p.X, p.Y) {
		return nil
	}
	r, ok := g.list.rows[g.list.rowAt(p)]
	if !ok {
		return nil
	}
	w, _ := r.row.(*monthWeek)
	return w
}

// dayAt is the day nearest p.
func (g *MonthGrid) dayAt(p Point) Date {
	i := min(max(0, (p.X-g.bounds.X)*weekDays/max(1, g.bounds.W)), weekDays-1)
	return g.weekAt(g.list.rowAt(p)).AddDays(i)
}

// pieceAt implements dragSite.
func (g *MonthGrid) pieceAt(p Point) *eventView {
	w := g.weekUnder(p)
	if w == nil {
		return nil
	}
	for _, piece := range w.pieces {
		if piece.view.Bounds().Contains(p.X, p.Y) {
			return piece.view
		}
	}
	return nil
}

// opensDayAt is the day whose number or whose events left out are at p.
func (g *MonthGrid) opensDayAt(p Point) (Date, bool) {
	w := g.weekUnder(p)
	if w == nil || g.OnOpenDay == nil {
		return Date{}, false
	}
	day := g.dayAt(p)
	i := daysBetween(w.first, day)
	return day, w.numberRect(i).Contains(p.X, p.Y) || moreAt(w.more, p) != nil
}

// grab implements dragSite.
func (g *MonthGrid) grab(p Point) eventDrag {
	d := eventDrag{kind: dragCreate, lane: true, slot: slotTime{day: g.dayAt(p)}}
	if _, opens := g.opensDayAt(p); opens || !g.list.view.Contains(p.X, p.Y) {
		d.kind = dragNone
	}
	return d
}

// dropAt implements dragSite.
func (g *MonthGrid) dropAt(d *eventDrag) EventWhen {
	to := g.dayAt(d.at)
	switch d.kind {
	case dragMove:
		return movedDays(d.event.When, daysBetween(d.slot.day, to), g.zone)
	case dragResize:
		return resizedDays(d.event.When, d.edge, to, g.zone)
	}
	return EventDays{minDate(d.slot.day, to), maxDate(d.slot.day, to)}
}

// ghostsAt implements dragSite: a bar in each week in view, in the row the
// event has there, else over the first.
func (g *MonthGrid) ghostsAt(e Event, when EventWhen) []eventGhost {
	var out []eventGhost
	days := eventDays(when, g.zone)
	g.eachWeek(func(w *monthWeek) {
		week := g.weekSpan(w.index)
		if !week.meets(days) {
			return
		}
		gh := eventGhost{form: eventBar, days: days.within(week)}
		if i := slices.IndexFunc(w.pieces, func(p weekPiece) bool { return p.view.event.ID == e.ID }); i >= 0 {
			gh.row = w.pieces[i].row
		}
		out = append(out, gh)
	})
	return out
}

func (g *MonthGrid) rearrangeGhosts() { g.rearrange() }

func (g *MonthGrid) ghostOrigin() Point {
	return Point{X: g.list.view.X, Y: g.list.view.Y - g.list.offY}
}

func (g *MonthGrid) scrollEdge(p Point) { g.edge.over(g.list, p) }

// ClickAt implements Clicker: it selects the event under p, checks a task
// off by its circle, and opens a day by its number or what it leaves out.
func (g *MonthGrid) ClickAt(p Point) {
	if g.drag.moved || g.drag.spent {
		return
	}
	if day, ok := g.opensDayAt(p); ok {
		g.openDay(day)
		return
	}
	if v := g.pieceAt(p); v != nil {
		v.click(p)
		return
	}
	g.Select("")
	if g.list.view.Contains(p.X, p.Y) {
		g.setCursor(g.dayAt(p))
	}
}

// DoubleClickAt implements DoubleClicker: it opens the event under p, or
// asks for one that day.
func (g *MonthGrid) DoubleClickAt(p Point) {
	if g.drag.moved || g.drag.spent || !g.list.view.Contains(p.X, p.Y) {
		return
	}
	if v := g.pieceAt(p); v != nil {
		v.doubleClick(p)
		return
	}
	if _, opens := g.opensDayAt(p); !opens {
		g.ask(g.WhenAt(p))
	}
}

// WhenAt is the day at p, in root coordinates, as an event asked for there
// gets it.
func (g *MonthGrid) WhenAt(p Point) EventWhen {
	day := g.dayAt(p)
	return EventDays{day, day}
}

// CursorName implements CursorNamer.
func (g *MonthGrid) CursorName() string {
	if shape := g.dragCursor(); shape != "" {
		return shape
	}
	if _, opens := g.opensDayAt(g.pointer); opens {
		return xcursor.ShapePointer
	}
	return ""
}

// TooltipText is the title of the event under the pointer where it did
// not fit, else the grid's own.
func (g *MonthGrid) TooltipText() string { return hoverTitle(g.hovered, g.tooltip) }

// TooltipAnchor implements TooltipAnchorer.
func (g *MonthGrid) TooltipAnchor() render.Rect { return hoverAnchor(g.hovered, g.bounds) }

func (g *MonthGrid) detach() {
	g.stopDrag()
	g.tick.Stop()
}

// KeyAction implements KeyActionHandler; see MonthGrid.
func (g *MonthGrid) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(g) {
		return
	}
	switch {
	case a == KeyDismiss:
		g.ConsumeEscape()
	case mods&ModAlt != 0:
		g.moveKey(a, mods&ModShift != 0)
	case mods&ModCtrl != 0:
		g.walkKey(a, EventDays{g.cursor.day, calendarLast})
	case g.selectedKey(a):
	case a == KeyEnter && g.draft != nil:
		g.create(g.draft)
	case a == KeyEnter:
		g.ask(EventDays{g.cursor.day, g.cursor.day})
	case a == KeySpace:
		g.openDay(g.cursor.day)
	default:
		g.dayKey(a, mods&ModShift != 0)
	}
}

// moveKey moves the selected event by days, or its last day.
func (g *MonthGrid) moveKey(a KeyAction, resizes bool) {
	e, ok := g.find(g.selected)
	days, walks := walkedDays(a)
	if !ok || e.Fixed || !walks {
		return
	}
	if resizes {
		g.resizeEvent(e, resizedDays(e.When, edgeEnd, eventDays(e.When, g.zone).last.AddDays(days), g.zone))
		return
	}
	g.moveEvent(e, movedDays(e.When, days, g.zone), false)
}

// walkedDays is how many days an arrow walks a month.
func walkedDays(a KeyAction) (days int, ok bool) {
	switch a {
	case KeyLeft:
		return -1, true
	case KeyRight:
		return 1, true
	case KeyUp:
		return -weekDays, true
	case KeyDown:
		return weekDays, true
	}
	return 0, false
}

// dayKey walks the days, drawing a range from where it began with extends.
func (g *MonthGrid) dayKey(a KeyAction, extends bool) {
	at := g.cursor.day
	days, arrow := walkedDays(a)
	to := at.AddDays(days)
	switch {
	case arrow:
	case a == KeyHome:
		to = at.WeekStart(g.names.FirstWeekday())
	case a == KeyEnd:
		to = at.WeekStart(g.names.FirstWeekday()).AddDays(weekDays - 1)
	case a == KeyPriorPage:
		to = at.AddMonths(-1)
	case a == KeyNextPage:
		to = at.AddMonths(1)
	default:
		return
	}
	to = inCalendar(to)
	if a == KeyPriorPage || a == KeyNextPage {
		g.showMonth(to)
	}
	if extends && g.draft == nil {
		g.anchor.day = at
	}
	g.Select("")
	g.setCursor(to)
	g.revealWeek(g.weekOf(to))
	if !extends {
		g.SetDraft(EventDraft{})
		Announce(g, g.spokenDay(), Polite)
		return
	}
	g.SetDraft(EventDraft{When: EventDays{minDate(g.anchor.day, to), maxDate(g.anchor.day, to)}})
	Announce(g, g.spokenTime(g.draft), Polite)
}

// setCursor puts the keyboard on day.
func (g *MonthGrid) setCursor(day Date) {
	was := g.cursor.day
	g.cursor.day = day
	g.eachWeek(func(w *monthWeek) {
		if span := g.weekSpan(w.index); span.meets(dateSpan{was, was}) || span.meets(dateSpan{day, day}) {
			w.Invalidate()
		}
	})
}

// monthWeek is a row of a MonthGrid: seven days and their events.
type monthWeek struct {
	node
	grid  *MonthGrid
	index int
	first Date
	// events are the week's in the order they pack, days those of it they
	// cover and rows their lines were there room for all.
	events []*Event
	// given are the events as the grid had them.
	given  []*Event
	days   []dateSpan
	rows   []int
	pieces []weekPiece
	// numbers are the days' numbers, the first of a month with its name.
	numbers [weekDays]string
	// room is how many lines pieces and more were laid out for.
	room int
	more []*eventMore
	last arrangement
}

// weekPiece is a piece of an event on show in a week: its days and line.
type weekPiece struct {
	view *eventView
	days dateSpan
	row  int
}

func newMonthWeek(g *MonthGrid, index int) *monthWeek {
	w := &monthWeek{grid: g, index: index, first: g.weekAt(index), room: -1}
	for i := range w.numbers {
		day := w.first.AddDays(i)
		w.numbers[i] = dayNumber(day.Day)
		if day.Day == 1 {
			w.numbers[i] = g.names.ShortMonthName(day.Month) + " " + w.numbers[i]
		}
	}
	w.pack(g.weeks[index])
	return w
}

// pack gives the week events, each a line of its own.
func (w *monthWeek) pack(events []*Event) {
	g, week := w.grid, w.grid.weekSpan(w.index)
	w.given, w.events = events, slices.Clone(events)
	spanOf := func(e *Event) dateSpan { return eventDays(e.When, g.zone).within(week) }
	slices.SortStableFunc(w.events, func(a, b *Event) int { return compareDates(spanOf(a), spanOf(b)) })
	w.days = make([]dateSpan, len(w.events))
	for i, e := range w.events {
		w.days[i] = spanOf(e)
	}
	w.rows = packRows(w.days)
}

// has reports that events are those the week shows, as they are.
func (w *monthWeek) has(events []*Event) bool {
	return slices.EqualFunc(w.given, events, func(a, b *Event) bool { return a.same(*b) })
}

// follow has the week show events in place of those it has.
func (w *monthWeek) follow(events []*Event) {
	if w.has(events) {
		return
	}
	w.pack(events)
	if w.room >= 0 {
		w.lay()
		w.rearrange()
	}
}

// Measure implements Widget: the list gives every week its height.
func (w *monthWeek) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := w.measureHit(axis, forSize); ok {
		return sz
	}
	return w.measureStore(axis, forSize, FixedSizes(0))
}

// Arrange implements Widget.
func (w *monthWeek) Arrange(r render.Rect) {
	if w.last.holds(w, r) {
		return
	}
	defer w.last.begin(&w.node, r).end()
	w.node.Arrange(r)
	lineH := w.grid.lineH()
	w.fold(max(1, (r.H-atScale(monthDayH))/lineH))
	for _, p := range w.pieces {
		setParents(w, p.view)
		ArrangeOwn(p.view, lineRectIn(r, p.days, w.first, p.row, lineH))
	}
	for _, m := range w.more {
		setParents(w, m)
		ArrangeOwn(m, lineRectIn(r, dateSpan{m.day, m.day}, w.first, w.room-1, lineH))
	}
}

// fold shows the events room lines hold.
func (w *monthWeek) fold(room int) {
	if room == w.room {
		return
	}
	w.room = room
	w.lay()
}

// lay places the events in the lines there are, each in the view it has.
func (w *monthWeek) lay() {
	g := w.grid
	pieces, mores := w.pieces, w.more
	held := make(map[eventPiece]*eventView, len(pieces))
	key := func(e Event, days dateSpan, form eventForm) eventPiece {
		return eventPiece{id: e.ID, day: days.first, form: form}
	}
	for _, p := range pieces {
		held[key(p.view.event, p.days, p.view.form)] = p.view
	}
	shown, more := foldRows(w.days, w.rows, w.first, weekDays, w.room)
	w.pieces = make([]weekPiece, 0, len(shown))
	for _, run := range shown {
		e, form := *w.events[run.at], eventBar
		if days := eventDays(e.When, g.zone); !fillsDays(e.When) && days.first == days.last {
			form = eventDot
		}
		at := key(e, run.days, form)
		v, ok := held[at]
		if ok {
			delete(held, at)
			v.show(e, form)
		} else {
			v = newEventView(&g.eventDeck, e, form)
		}
		v.goesOn(run.days, g.zone)
		w.pieces = append(w.pieces, weekPiece{v, run.days, run.row})
	}
	for _, v := range held {
		if v == g.hovered {
			g.hovered = nil
		}
		clearParents(v)
	}
	w.more = keepMores(mores, newEventMores(&g.eventDeck, w.first, more, g.openDay))
	if slices.Equal(pieces, w.pieces) && slices.Equal(mores, w.more) {
		return
	}
	restyleChildren(w)
	MarkA11yChanged()
	w.Invalidate()
}

// Children implements the child walk.
func (w *monthWeek) Children() []Widget { return w.AppendChildren(nil) }

// AppendChildren appends Children onto buf.
func (w *monthWeek) AppendChildren(buf []Widget) []Widget {
	for _, p := range w.pieces {
		buf = append(buf, p.view)
	}
	for _, m := range w.more {
		buf = append(buf, m)
	}
	return buf
}

func (w *monthWeek) elementName() (Widget, string) { return w, "week" }

func (w *monthWeek) ownInk() (Widget, render.Insets, bool) { return w, render.Insets{}, true }

// HitTest implements Widget: the grid takes the pointer.
func (*monthWeek) HitTest(Point) Widget { return nil }

// numberRect is the target of a day's number.
func (w *monthWeek) numberRect(day int) render.Rect {
	c, side := columnOf(w.bounds, day), atScale(monthDayH)
	return render.Rect{X: c.x + c.w - side, Y: w.bounds.Y, W: side, H: side}
}

// Paint implements Widget.
func (w *monthWeek) Paint(cv *render.Canvas) {
	g, th := w.grid, Current()
	hair := max(1, atScale(1))
	for i := range weekDays {
		c, day := columnOf(w.bounds, i), w.first.AddDays(i)
		g.parts.paintWeekend(cv, day, render.Rect{X: c.x, Y: w.bounds.Y, W: c.w, H: w.bounds.H})
		if i > 0 {
			cv.FillRect(render.Rect{X: c.x, Y: w.bounds.Y, W: hair, H: w.bounds.H}, w.grid.parts.line())
		}
	}
	cv.FillRect(render.Rect{X: w.bounds.X, Y: w.bounds.Y, W: w.bounds.W, H: hair}, w.grid.parts.line())
	for i := range weekDays {
		w.paintNumber(cv, i)
	}
	if g.weekNumbers {
		w.paintWeekNumber(cv)
	}
	for _, p := range w.pieces {
		PaintChild(cv, p.view)
	}
	for _, m := range w.more {
		PaintChild(cv, m)
	}
	if i := daysBetween(w.first, g.cursor.day); g.keyed() && g.selected == "" && len(g.ghosts) == 0 && i >= 0 && i < weekDays {
		c := columnOf(w.bounds, i)
		at := render.UniformInsets(hair).Shrink(render.Rect{X: c.x + hair, Y: w.bounds.Y + hair, W: c.w - hair, H: w.bounds.H - hair})
		cv.RoundedBorder(at, render.UniformCorners(atScale(cssEventRadius)), render.UniformInsets(atScale(eventRing)), th.RingColor())
	}
}

// paintWeekNumber paints the number of the week across from its first day's.
func (w *monthWeek) paintWeekNumber(cv *render.Canvas) {
	face, box := w.grid.detailText(), columnOf(w.bounds, 0)
	r := render.Rect{X: box.x + atScale(eventPadX), Y: w.bounds.Y, W: box.w, H: atScale(monthDayH)}
	face.Font.DrawAligned(cv, strconv.Itoa(w.first.WeekNumber()), r, face.Px, w.grid.parts.hours.foreground(Current().TextMuted), render.AlignStart)
}

// paintNumber paints a day's number, today's in a disc, and those of the
// months around the one named quieter.
func (w *monthWeek) paintNumber(cv *render.Canvas, i int) {
	g, day := w.grid, w.first.AddDays(i)
	box := w.numberRect(i)
	ink := Current().Text
	if day.FirstOfMonth() != g.month {
		ink = Current().TextMuted
	}
	px := g.text.Px
	if day == g.shownDay() {
		disc := render.UniformInsets(atScale(monthGap)).Shrink(box)
		g.parts.paintDay(cv, true, disc, g.text.Font.Shape(dayNumber(day.Day), px), ink)
		return
	}
	c := columnOf(w.bounds, i)
	box.X, box.W = c.x, c.w-atScale(eventPadX)
	g.text.Font.DrawAligned(cv, w.numbers[i], box, px, ink, render.AlignEnd)
}
