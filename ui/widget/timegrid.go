package widget

import (
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// The lengths a TimeGrid lays out by, at scale 1.
const (
	timeGridHour    = 48
	timeGridHourMin = 24
	timeGridHourMax = 192
	timeGridHead    = 40
	timeGridGutter  = 16
	timeGridColMin  = 48
	timeGridGap     = 2
	// timeGridShare is the least width events beside each other share a
	// day down to; narrower, the later stand timeGridInset in over the
	// earlier.
	timeGridShare = 56
	timeGridInset = 14
	// timeGridLane is how many rows of whole days show folded.
	timeGridLane = 3
)

const (
	// timeGridZoom is how much a wheel step held with Ctrl zooms.
	timeGridZoom = 1.15
	// keyStep is the minutes an arrow key walks.
	keyStep = 30
	// leastEvent is the least time an event takes on the grid, however
	// short it is.
	leastEvent = 20
	// morning is where a day opens that is not today.
	morning = 8 * hourMinutes
)

// TimeGrid shows days as columns by the clock: the day names, a lane of
// whole days that folds, and the hours, which scroll and zoom, with a
// line where it is now. Events that overlap share their day's width.
//
// Pointer: a drag over empty time draws a range (OnCreate), a drag of an
// event moves it, over days and to the lane of whole days or out of it,
// and of its edge resizes it; Alt copies, Shift snaps to 5 minutes rather
// than 15, Escape puts it back, and the hours scroll while a drag rests
// at their edge. A click selects, a double click opens or creates, the
// circle of a task checks it off. Ctrl and the wheel, or a pinch, zoom,
// and two fingers across swipe to the days before or after.
//
// Keyboard: the arrows walk the time and the days, with Shift drawing a
// range Enter creates; with Ctrl they walk the events, and with Alt they
// move the selected one, Shift resizing it, PageUp to the lane of whole
// days and PageDown out of it. Enter opens, Space checks a task off,
// Delete deletes and Escape lets go. PageUp and PageDown scroll, Home and
// End go to the ends of the day, and past the first or last day the grid
// moves on.
type TimeGrid struct {
	node
	dragDeck
	parts eventParts

	first Date
	days  int
	// stride is how many days a page is from the next, where that is more
	// than it shows.
	stride int
	// second is the zone of a second column of hours, nil for none.
	second *time.Location
	// work are the minutes of the day that work is within, all of them for
	// none.
	work clockSpan
	// hour is an hour's height at scale 1.
	hour float64

	// asked is what events were loaded for.
	asked  timeGridAsk
	events []Event
	lane   []laneEvent
	rows   pageRows
	more   []*eventMore
	views  map[eventPiece]*eventView

	scroll   *Scroll
	body     *timeBody
	fold     *Button
	unfolded bool
	// opened is how far the lane has opened past its folded height, 0 to
	// 1.
	opened     float64
	cancelFold anim.Cancel

	// gutter is the width of the hours' labels, zones that of each zone's.
	gutter   int
	zoneW    int
	headH    int
	laneH    int
	revealed int
	// fits are the hours to fill the view with once it is laid out, none for
	// two that are equal.
	fits [2]int

	last  arrangement
	pinch float64
	swipe gridSwipe

	// OnDays hears the grid move on to other days by the keyboard or a
	// swipe.
	OnDays func(first Date)
	// OnZoom hears an hour's new height.
	OnZoom func(hour float64)
}

// timeGridAsk is what a TimeGrid shows events of, and how.
type timeGridAsk struct {
	days   dateSpan
	stride int
	around bool
	said   uint64
	today  Date
}

// laneEvent is an event of the lane of whole days: the days shown it
// covers and its row.
type laneEvent struct {
	view *eventView
	span dateSpan
	row  int
	// shows is when it does.
	shows laneShows
}

// pageRows is how many rows of whole days a page has: the one shown, the
// next and, last, the one before.
type pageRows [3]int

func (p *pageRows) of(page int) *int { return &p[(page+len(p))%len(p)] }

// laneShows is when an event of the lane shows as it folds.
type laneShows uint8

const (
	laneAlways laneShows = iota
	laneOpen
	laneFolded
)

// NewTimeGrid returns a grid of the days from first on, set in tf.
func NewTimeGrid(tf TextFace, src EventSource, first Date, days int) *TimeGrid {
	g := &TimeGrid{first: first, days: max(1, days), work: clockSpan{to: dayMinutes}, hour: timeGridHour, views: map[eventPiece]*eventView{}, revealed: -1}
	g.init("widget.NewTimeGrid", tf, src, g)
	g.parts.init(g)
	g.body = &timeBody{grid: g}
	g.scroll = NewScroll(g.body)
	g.scroll.VerticalOnly, g.scroll.FillX, g.scroll.ShowBars, g.scroll.Overlay = true, true, true, true
	g.fold = NewButton(NewSymbol(SymbolChevronDown, atScale(eventCheck)), 0, 0)
	g.fold.AddClass("fold")
	g.fold.OnClick = func() { g.SetLaneOpen(!g.unfolded) }
	g.cursor = slotTime{first, morning}
	if today := g.shownDay(); g.span().meets(dateSpan{today, today}) {
		g.cursor = slotTime{today, snapDown(clockMinute(g.shown.In(g.zone)), hourMinutes)}
	}
	g.revealed = max(0, g.cursor.minute-hourMinutes)
	g.reload()
	return g
}

func (g *TimeGrid) span() dateSpan { return dateSpan{g.first, g.first.AddDays(g.days - 1)} }

// Days is the first day shown and how many are.
func (g *TimeGrid) Days() (first Date, days int) { return g.first, g.days }

// SetDays shows days days from first on. The time of day in view stays.
func (g *TimeGrid) SetDays(first Date, days int) {
	days = max(1, days)
	if first == g.first && days == g.days {
		return
	}
	g.dropSwipe()
	at := min(max(0, daysBetween(g.first, g.cursor.day)), days-1)
	g.first, g.days = first, days
	g.cursor.day = first.AddDays(at)
	g.reload()
}

// SetStride puts the pages days apart where they show fewer, as weeks
// without their weekends are; 0 has them follow each other.
func (g *TimeGrid) SetStride(days int) {
	if days != g.stride {
		g.stride = days
		g.dropSwipe()
		g.reload()
	}
}

// SetSecondZone adds a column of the hours of another zone, or takes it
// away for nil.
func (g *TimeGrid) SetSecondZone(zone *time.Location) {
	if zone == g.second {
		return
	}
	g.second = zone
	g.settleGutter()
	g.InvalidateLayout()
	g.body.InvalidateLayout()
}

// SetWorkHours tints the hours before from and after to, in minutes past
// midnight, and the days of the weekend with them; from 0 to the end of the
// day tints the weekend alone.
func (g *TimeGrid) SetWorkHours(from, to int) {
	work := clockSpan{from: min(max(0, from), dayMinutes), to: min(max(from, to), dayMinutes)}
	if work == g.work {
		return
	}
	g.work = work
	g.body.Invalidate()
}

// HourHeight is an hour's height at scale 1.
func (g *TimeGrid) HourHeight() float64 { return g.hour }

// SetHourHeight zooms to an hour h high at scale 1, within what stays
// readable, keeping the time in the middle of the view.
func (g *TimeGrid) SetHourHeight(h float64) { g.zoomTo(h, g.scroll.view.Y+g.scroll.viewH/2) }

// zoomTo zooms keeping the time at y, in the tree's coordinates, there.
func (g *TimeGrid) zoomTo(h float64, y int) {
	h = min(max(h, timeGridHourMin), timeGridHourMax)
	if h == g.hour {
		return
	}
	minute := g.minuteAt(y)
	g.hour = h
	g.scroll.kin.stop()
	g.scroll.stopSmooth()
	grid := DeviceGrid(g)
	g.scroll.offY = onGrid(max(0, g.offsetOf(minute)-(y-g.scroll.view.Y)), grid, max(0, g.dayH()-g.scroll.viewH))
	g.body.InvalidateLayout()
	if g.OnZoom != nil {
		g.OnZoom(h)
	}
}

// ShowTime scrolls minute, minutes past midnight, to the top of the view.
func (g *TimeGrid) ShowTime(minute int) {
	g.revealed = min(max(0, minute), dayMinutes)
	g.rearrange()
}

// ShowHours fills the view with the hours from to to of the day, as its height
// allows, each as high as fits then with room for the first one's label.
func (g *TimeGrid) ShowHours(from, to int) {
	g.fits = [2]int{min(max(0, from), 23), min(max(from+1, to), 24)}
	g.rearrange()
}

// SetLaneOpen shows every row of the lane of whole days, up to half of
// the grid, or folds it.
func (g *TimeGrid) SetLaneOpen(open bool) {
	if open == g.unfolded {
		return
	}
	g.unfolded = open
	g.settleFold()
	if g.cancelFold != nil {
		g.cancelFold()
		g.cancelFold = nil
	}
	from, to := g.opened, 0.0
	if open {
		to = 1
	}
	step := func(t float64) {
		g.opened = from + float64((to-from)*t)
		g.rearrange()
		g.Invalidate()
	}
	_, medium, _ := Current().MotionDurations()
	if g.arranges == 0 || !ThemedMotion(g).Travels() {
		step(1)
		return
	}
	g.cancelFold = anim.Play(g, anim.Animate(medium, step))
}

// LaneOpen reports whether every row of the lane of whole days shows.
func (g *TimeGrid) LaneOpen() bool { return g.unfolded }

func (g *TimeGrid) settleFold() {
	kind, name := SymbolChevronDown, Tr("Show all all-day events")
	if g.unfolded {
		kind, name = SymbolChevronUp, Tr("Show fewer all-day events")
	}
	if s, ok := g.fold.child.(*Symbol); ok {
		s.SetKind(kind)
	}
	g.fold.SetAccessibleName(name)
	g.fold.SetAccessibleExpansion(ExpansionOf(g.unfolded))
	g.fold.SetVisible(*g.rows.of(0) > timeGridLane)
}

// reload implements deckHost: only the pieces of events that changed show
// again where none comes, goes or moves.
func (g *TimeGrid) reload() {
	g.stopDrag()
	days := g.loadedDays()
	events := g.load(days.first, days.last)
	ask := timeGridAsk{g.span(), g.stride, g.swipe.around, g.said, g.shownDay()}
	again := ask == g.asked
	if again && slices.EqualFunc(events, g.events, Event.same) {
		return
	}
	g.asked, g.events = ask, events
	g.keepSelected()
	stale := g.views
	g.views = make(map[eventPiece]*eventView, len(stale))
	view := func(e Event, key eventPiece) *eventView {
		v, held := stale[key]
		if held {
			delete(stale, key)
			v.show(e, key.form)
		} else {
			v = newEventView(&g.eventDeck, e, key.form)
		}
		g.views[key] = v
		return v
	}
	lane, placed, rows, more := slices.Clone(g.lane), slices.Clone(g.body.placed), g.rows, g.more
	g.lane, g.more, g.body.placed = g.lane[:0], nil, g.body.placed[:0]
	for _, page := range g.swipe.pages() {
		g.loadLane(page, view)
		g.body.load(page, view)
	}
	for _, v := range stale {
		if v == g.hovered {
			g.hovered = nil
		}
		clearParents(v)
	}
	g.more = keepMores(more, g.more)
	if again && g.rows == rows && slices.Equal(lane, g.lane) && slices.Equal(placed, g.body.placed) && slices.Equal(more, g.more) {
		return
	}
	g.settleGutter()
	g.settleFold()
	restyleChildren(g)
	g.InvalidateLayout()
	g.body.InvalidateLayout()
	g.Invalidate()
}

// loadLane places the whole days of a page in rows of their own.
func (g *TimeGrid) loadLane(page int, view func(Event, eventPiece) *eventView) {
	from, shown := len(g.lane), g.page(page)
	piece := func(e Event, days dateSpan, row int, shows laneShows) laneEvent {
		v := view(e, eventPiece{e.ID, days.first, eventBar, shows == laneFolded})
		v.goesOn(days, g.zone)
		return laneEvent{view: v, span: days, row: row, shows: shows}
	}
	for _, e := range g.events {
		if days := eventDays(e.When, g.zone); g.inLaneOf(e) && days.meets(shown) {
			g.lane = append(g.lane, piece(e, days.within(shown), 0, laneOpen))
		}
	}
	lane := g.lane[from:]
	slices.SortStableFunc(lane, func(a, b laneEvent) int { return compareDates(a.span, b.span) })
	spans := make([]dateSpan, len(lane))
	for i, l := range lane {
		spans[i] = l.span
	}
	rows := packRows(spans)
	high := 0
	for i, row := range rows {
		lane[i].row = row
		high = max(high, row+1)
	}
	*g.rows.of(page) = high
	folded, more := foldRows(spans, rows, shown.first, g.days, timeGridLane)
	for _, run := range folded {
		if whole := &g.lane[from+run.at]; run.days == whole.span && run.row == whole.row {
			whole.shows = laneAlways
			continue
		}
		g.lane = append(g.lane, piece(lane[run.at].view.event, run.days, run.row, laneFolded))
	}
	g.more = append(g.more, newEventMores(&g.eventDeck, shown.first, more, g.showMore)...)
}

// inLaneOf reports whether e stands in the lane of whole days.
func (g *TimeGrid) inLaneOf(e Event) bool { return fillsDays(e.When) }

// settleGutter fits the hours' labels.
func (g *TimeGrid) settleGutter() {
	face := g.detailText()
	widest := 0.0
	for _, zone := range g.zones() {
		widest = max(widest, face.Font.Shape(g.zoneName(zone), face.Px).Advance())
	}
	for h := range 24 {
		widest = max(widest, face.Font.Shape(g.names.FormatTime(h, 0), face.Px).Advance())
	}
	g.zoneW = int(widest+0.999) + atScale(timeGridGutter)
	g.gutter = g.zoneW * len(g.zones())
	g.body.label()
}

// zones are those with a column of hours, the grid's own last, beside the
// days.
func (g *TimeGrid) zones() []*time.Location {
	if g.second == nil {
		return []*time.Location{g.zone}
	}
	return []*time.Location{g.second, g.zone}
}

// rulerDay is the day whose clock changes the second zone's hours follow:
// today where it shows, else the first.
func (g *TimeGrid) rulerDay() Date {
	if today := g.shownDay(); g.span().meets(dateSpan{today, today}) {
		return today
	}
	return g.first
}

func (g *TimeGrid) zoneName(zone *time.Location) string {
	name, _ := instantAt(g.rulerDay(), 12*hourMinutes, g.zone).In(zone).Zone()
	return name
}

// pieces implements deckHost.
func (g *TimeGrid) pieces() []*eventView {
	out := make([]*eventView, 0, len(g.lane)+len(g.body.placed))
	for _, l := range g.lane {
		out = append(out, l.view)
	}
	for _, p := range g.body.placed {
		out = append(out, p.view)
	}
	return out
}

// loaded implements deckHost.
func (g *TimeGrid) loaded() []Event { return g.events }

// revealEvent implements deckHost: the keyboard goes on from the event.
func (g *TimeGrid) revealEvent(e Event) {
	day := maxDate(g.first, eventDays(e.When, g.zone).first)
	w, timed := e.When.(EventTimes)
	if !timed || g.inLaneOf(e) {
		g.cursor.day = day
		if i := slices.IndexFunc(g.lane, func(l laneEvent) bool { return l.view.event.ID == e.ID }); i >= 0 && g.lane[i].shows == laneOpen {
			g.SetLaneOpen(true)
		}
		return
	}
	span, _ := clockSpanOn(w, day, g.zone)
	g.cursor = slotTime{day, span.from}
	g.revealSpan(span)
}

// revealSpan scrolls the least that shows span, its start before its end.
func (g *TimeGrid) revealSpan(span clockSpan) {
	if g.scroll.viewH <= 0 {
		return
	}
	pad := atScale(dragEdge)
	top, bottom := g.offsetOf(span.from)-pad, g.offsetOf(span.to)+pad
	_, y := g.scroll.Offset()
	y = max(y, bottom-g.scroll.viewH)
	y = min(y, top)
	x, _ := g.scroll.Offset()
	g.scroll.scrollTo(x, y)
}

// dayH is the height of a day's hours.
func (g *TimeGrid) dayH() int { return g.offsetOf(dayMinutes) }

// offsetOf is how far down the day minute stands.
func (g *TimeGrid) offsetOf(minute int) int { return minutesHigh(g.hour, minute) }

// minutesHigh is how high minutes are where an hour is hour high at scale 1.
func minutesHigh(hour float64, minutes int) int {
	return int(float64(lengths().PxF(hour)*float64(minutes))/hourMinutes + 0.5)
}

// minuteAt is the time of day at y in the tree's coordinates, not
// snapped, within the day.
func (g *TimeGrid) minuteAt(y int) int {
	_, off := g.scroll.Offset()
	at := float64(y-g.scroll.view.Y+off) * hourMinutes / lengths().PxF(g.hour)
	return min(max(0, int(at+0.5)), dayMinutes)
}

// column is day i's column across, in the tree's coordinates.
func (g *TimeGrid) column(i int) horizontal {
	x0, w := g.bounds.X+g.gutter-int(g.swipe.off), g.daysW()
	x := x0 + floorDiv(i*w, g.days)
	return horizontal{x, x0 + floorDiv((i+1)*w, g.days) - x}
}

// dayAt is the shown day nearest x.
func (g *TimeGrid) dayAt(x int) Date {
	w := max(1, g.daysW())
	i := (x - g.bounds.X - g.gutter) * g.days / w
	return g.first.AddDays(min(max(0, i), g.days-1))
}

func (g *TimeGrid) slotAt(p Point) slotTime { return slotTime{g.dayAt(p.X), g.minuteAt(p.Y)} }

// laneRow is a row's height in the lane, the gap below it with it.
func (g *TimeGrid) laneRow() int {
	face := g.detailText()
	return face.Font.Shape("lg", face.Px).LineHeight() + 2*atScale(eventPadY) + atScale(timeGridGap)
}

// laneRoom is how many of rows the open lane shows in a grid h high.
func (g *TimeGrid) laneRoom(rows, h int) int {
	return min(max(1, rows), max(timeGridLane, h/2/g.laneRow()))
}

// laneHeight is the height of the lane in a grid h high: that of the page
// shown, on its way to that of the page a swipe brings in.
func (g *TimeGrid) laneHeight(h int) int {
	high := func(page int) float64 {
		rows := *g.rows.of(page)
		folded, open := min(max(1, rows), timeGridLane), g.laneRoom(rows, h)
		return float64(folded) + float64(float64(open-folded)*g.opened)
	}
	part, page := g.swiped()
	rows := high(0) + float64((high(page)-high(0))*part)
	return int(float64(rows*float64(g.laneRow()))+0.5) + 2*atScale(timeGridGap)
}

// Measure implements Widget: a day needs a narrow column, and the hours
// a view of some of them, as they scroll. It is the same at every zoom, which
// Arrange may change.
func (g *TimeGrid) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := g.measureHit(axis, forSize); ok {
		return sz
	}
	v := g.style(g)
	return g.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, _ int) Sizes {
		if axis == Row {
			return Sizes{Min: g.gutter + g.days*atScale(timeGridColMin)/2, Nat: g.gutter + g.days*2*atScale(timeGridColMin)}
		}
		least := atScale(timeGridHead) + g.laneRow()
		return Sizes{Min: least + minutesHigh(timeGridHour, 2*hourMinutes), Nat: least + minutesHigh(timeGridHour, 9*hourMinutes)}
	}))
}

// Arrange implements Widget.
func (g *TimeGrid) Arrange(r render.Rect) {
	if g.last.holds(g, r) {
		return
	}
	defer g.last.begin(&g.node, r).end()
	g.node.Arrange(r)
	g.headH = atScale(timeGridHead)
	row := g.laneRow()
	g.laneH = g.laneHeight(r.H)
	top := r.Y + g.headH + g.laneH
	setParents(g, g.scroll, g.fold)
	g.arrangeLane(g.laneRoom(slices.Max(g.rows[:]), r.H))
	side := row
	ArrangeOwn(g.fold, render.Rect{X: r.X + g.gutter - side - atScale(timeGridGap), Y: top - side - atScale(timeGridGap), W: side, H: side})
	view := render.Rect{X: r.X, Y: top, W: r.W, H: max(0, r.Y+r.H-top)}
	if from, to := g.fits[0], g.fits[1]; from < to && view.H > 0 {
		margin := atScale(timeGridGutter)
		g.hour = min(max(float64(view.H-2*margin)/float64(lengths().PxF(1)*float64(to-from)), timeGridHourMin), timeGridHourMax)
		g.scroll.offY = onGrid(max(0, g.offsetOf(from*hourMinutes)-margin), DeviceGrid(g), max(0, g.dayH()-view.H))
		g.body.InvalidateLayout()
		g.scroll.rearrange()
		g.fits, g.revealed = [2]int{}, -1
	}
	if g.revealed >= 0 && view.H > 0 {
		g.scroll.offY = onGrid(max(0, g.offsetOf(g.revealed)-atScale(timeGridGutter)), DeviceGrid(g), max(0, g.dayH()))
		g.scroll.rearrange()
		g.revealed = -1
	}
	ArrangeOwn(g.scroll, view)
	g.arrangeGhosts()
	g.syncTick()
}

func (g *TimeGrid) arrangeLane(open int) {
	folded := g.opened <= 0
	for _, m := range g.more {
		setParents(g, m)
		m.SetVisible(folded)
		if folded {
			ArrangeOwn(m, g.laneRect(dateSpan{m.day, m.day}, timeGridLane-1))
		}
	}
	for _, l := range g.lane {
		setParents(g, l.view)
		shows := folded && l.shows != laneOpen || !folded && l.shows != laneFolded && l.row < open
		l.view.SetVisible(shows)
		if shows {
			ArrangeOwn(l.view, g.laneRect(l.span, l.row))
		}
	}
}

// laneRect is where the days of span stand in row of the lane.
func (g *TimeGrid) laneRect(span dateSpan, row int) render.Rect {
	from, to := g.column(g.indexOf(span.first)), g.column(g.indexOf(span.last))
	h, gap := g.laneRow(), atScale(timeGridGap)
	return render.Rect{X: from.x + gap, Y: g.laneTop() + row*h, W: max(1, to.x+to.w-from.x-2*gap), H: h - gap}
}

func (g *TimeGrid) laneTop() int { return g.bounds.Y + g.headH + atScale(timeGridGap) }

// Children implements the child walk.
func (g *TimeGrid) Children() []Widget { return g.AppendChildren(nil) }

// AppendChildren appends Children onto buf.
func (g *TimeGrid) AppendChildren(buf []Widget) []Widget {
	for _, l := range g.lane {
		buf = append(buf, l.view)
	}
	for _, m := range g.more {
		buf = append(buf, m)
	}
	buf = append(buf, g.fold, g.scroll)
	for _, gh := range g.ghosts {
		if gh.view.form == eventBar {
			buf = append(buf, gh.view)
		}
	}
	return buf
}

func (g *TimeGrid) appendStyleKids(buf []Widget) []Widget {
	return g.parts.kids(g.AppendChildren(buf))
}

// AppendAccessibleChildren implements AccessibleParent: the events in
// reading order, rather than the parts they lie in.
func (g *TimeGrid) AppendAccessibleChildren(buf []Widget) []Widget {
	if g.fold.Visible() {
		buf = append(buf, g.fold)
	}
	for _, v := range g.pieces() {
		if v.Visible() {
			buf = append(buf, v)
		}
	}
	for _, m := range g.more {
		if m.Visible() {
			buf = append(buf, m)
		}
	}
	return buf
}

// AccessibleFocus implements AccessibleFocuser.
func (g *TimeGrid) AccessibleFocus() Widget { return g.accessibleFocus() }

// Role implements Roleer.
func (*TimeGrid) Role() Role { return RoleCalendar }

func (g *TimeGrid) a11yName() string { return g.spokenDays(g.span()) }

func (g *TimeGrid) a11yDescription() string { return g.spokenSlot() }

func (g *TimeGrid) spokenSlot() string {
	return g.longDate(g.cursor.day) + ", " + g.names.FormatTime(g.cursor.minute/hourMinutes%24, g.cursor.minute%hourMinutes)
}

func (g *TimeGrid) elementName() (Widget, string) { return g, "timegrid" }

func (g *TimeGrid) ownInk() (Widget, render.Insets, bool) { return g, render.Insets{}, true }

func (g *TimeGrid) damageClip() (render.Rect, bool, bool) { return g.bounds, true, false }

// clearOver lets the hours move their pixels: the lane stands beside
// them, and nothing covers them.
func (*TimeGrid) clearOver(*DamageCollector, Widget, render.Rect) bool { return true }

// FocusRing implements FocusRinger: the ring goes around the selected
// event or the time the keyboard is at, which the grid paints with them.
func (*TimeGrid) FocusRing() (render.Rect, render.Corners) { return render.Rect{}, render.Corners{} }

// HitTest implements Widget: the grid takes the pointer for its events,
// the scrollbar and the fold button their own.
func (g *TimeGrid) HitTest(p Point) Widget {
	if g.HitLeaf(g, p) == nil {
		return nil
	}
	if hit := HitChild(g.fold, p); hit != nil {
		return hit
	}
	if g.scroll.view.Contains(p.X, p.Y) && HitChild(g.scroll, p) == Widget(g.scroll) {
		return g.scroll
	}
	return g
}

// Paint implements Widget: the day names and the lane, over which the
// hours scroll.
func (g *TimeGrid) Paint(cv *render.Canvas) {
	v := g.style(g)
	paintBoxBehind(cv, v, g.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, 0))
	hair := max(1, atScale(1))
	top := g.bounds.Y + g.headH + g.laneH
	prev := cv.PushClip(g.daysRect(g.bounds))
	for i, to := g.daysInView(); i < to; i++ {
		c := g.column(i)
		g.paintHead(cv, g.dayOf(i), render.Rect{X: c.x, Y: g.bounds.Y, W: c.w, H: g.headH})
		cv.FillRect(render.Rect{X: c.x, Y: g.bounds.Y + g.headH, W: hair, H: g.laneH}, g.parts.line())
	}
	cv.PopClip(prev)
	g.paintGutter(cv)
	prev = cv.PushClip(g.daysRect(render.Rect{Y: g.bounds.Y + g.headH, H: g.laneH}))
	for _, l := range g.lane {
		PaintChild(cv, l.view)
	}
	for _, m := range g.more {
		PaintChild(cv, m)
	}
	for _, gh := range g.ghosts {
		if gh.view.form == eventBar {
			PaintChild(cv, gh.view)
		}
	}
	cv.PopClip(prev)
	PaintChild(cv, g.fold)
	PaintChild(cv, g.scroll)
	cv.FillRect(render.Rect{X: g.bounds.X, Y: top - hair, W: g.bounds.W, H: hair}, g.parts.line())
}

// paintHead paints a day's name and number, today's in a disc.
func (g *TimeGrid) paintHead(cv *render.Canvas, day Date, r render.Rect) {
	small, big := g.detailText(), TextFace{Font: g.text.Font, Px: g.text.Px * titleStep}
	name := small.Font.Shape(g.names.WeekdayName(day.Weekday()), small.Px)
	number := big.Font.Shape(dayNumber(day.Day), big.Px)
	side := atScale(28)
	gap := atScale(4)
	nameW := int(name.Advance() + 0.999)
	x := r.X + max(0, (r.W-nameW-gap-side)/2)
	disc := render.Rect{X: x + nameW + gap, Y: r.Y + (r.H-side)/2, W: side, H: side}
	g.parts.paintDay(cv, day == g.shownDay(), disc, number, lengths().Text)
	base := disc.Y + (side-number.LineHeight())/2 + int(number.Ascent()+0.5)
	name.Draw(cv, x, base, g.parts.heading.foreground(Current().TextMuted))
}

// paintGutter says what the lane is and which zones the hours are of.
func (g *TimeGrid) paintGutter(cv *render.Canvas) {
	face, col := g.detailText(), g.parts.hours.foreground(Current().TextMuted)
	pad := atScale(timeGridGutter) / 2
	if g.second != nil {
		for i, zone := range g.zones() {
			box := render.Rect{X: g.bounds.X + i*g.zoneW, Y: g.bounds.Y, W: g.zoneW - pad, H: g.headH}
			face.Font.DrawAligned(cv, g.zoneName(zone), box, face.Px, col, render.AlignEnd)
		}
	}
	box := render.Rect{X: g.bounds.X, Y: g.laneTop(), W: g.gutter - pad, H: g.laneRow() - atScale(timeGridGap)}
	text := render.EllipsizeText(face.Font, Tr("All day"), EllipsizeEnd, float64(box.W), face.Px)
	face.Font.DrawAligned(cv, text, box, face.Px, col, render.AlignEnd)
}

// showMore shows the events the folded lane leaves out of day: the lane
// opens, or the day does where it has not room for them all.
func (g *TimeGrid) showMore(day Date) {
	if rows := *g.rows.of(0); g.laneRoom(rows, g.bounds.H) < rows && g.OnOpenDay != nil {
		g.OnOpenDay(day)
		return
	}
	g.SetLaneOpen(true)
}

// overLane reports whether p is over the day names or the lane, which a
// drag to makes an event take whole days.
func (g *TimeGrid) overLane(p Point) bool { return p.Y < g.scroll.view.Y }

func (g *TimeGrid) overHead(p Point) bool {
	return p.Y < g.bounds.Y+g.headH && p.X >= g.bounds.X+g.gutter
}

// pieceAt is the event under p.
func (g *TimeGrid) pieceAt(p Point) *eventView {
	if g.overLane(p) {
		for _, l := range g.lane {
			if l.view.Visible() && l.view.Bounds().Contains(p.X, p.Y) {
				return l.view
			}
		}
		return nil
	}
	return g.body.pieceAt(p)
}

// ScrollBy implements ScrollHandler.
func (g *TimeGrid) ScrollBy(dx, dy int) { g.scroll.ScrollBy(dx, dy) }

// ScrollPixels implements PixelScroller: fingers across swipe to other
// days, and along scroll the hours.
func (g *TimeGrid) ScrollPixels(dx, dy float64) {
	if !g.swipeBy(dx, dy) {
		g.scroll.ScrollPixels(dx, dy)
	}
}

// ScrollEnd implements ScrollEnder.
func (g *TimeGrid) ScrollEnd() {
	if !g.swipeEnd() {
		g.scroll.ScrollEnd()
	}
}

func (g *TimeGrid) listensScroll() bool { return true }

func (g *TimeGrid) claimScroll(e ScrollEvent) bool {
	if g.node.claimScroll(e) {
		return true
	}
	if e.Mods&ModCtrl == 0 || e.DY == 0 {
		return false
	}
	h := g.hour
	for range max(e.DY, -e.DY) {
		if e.DY < 0 {
			h *= timeGridZoom
		} else {
			h /= timeGridZoom
		}
	}
	g.zoomTo(h, e.At.Y)
	return true
}

// Gesture implements GestureHandler: a pinch zooms about its middle.
func (g *TimeGrid) Gesture(e Gesture) bool {
	if e.Kind != GesturePinch {
		return false
	}
	switch e.Phase {
	case GestureBegin:
		g.pinch = g.hour
	case GestureUpdate:
		g.zoomTo(float64(g.pinch*e.Scale), e.At.Y)
	case GestureCancel:
		g.zoomTo(g.pinch, e.At.Y)
	}
	return true
}

// showNow implements deckHost: the line of now moves on, and with it the
// zones' hours on another day.
func (g *TimeGrid) showNow() {
	g.body.oweNow()
	if g.passNow() {
		g.body.label()
		g.Invalidate()
		return
	}
	g.body.labelNow()
	g.body.oweNow()
}

// CursorName implements CursorNamer.
func (g *TimeGrid) CursorName() string {
	if shape := g.dragCursor(); shape != "" || g.OnOpenDay == nil || !g.overHead(g.pointer) {
		return shape
	}
	return xcursor.ShapePointer
}

// TooltipText is the title of the event under the pointer where it did
// not fit, else the grid's own.
func (g *TimeGrid) TooltipText() string { return hoverTitle(g.hovered, g.tooltip) }

// TooltipAnchor implements TooltipAnchorer.
func (g *TimeGrid) TooltipAnchor() render.Rect { return hoverAnchor(g.hovered, g.bounds) }

func (g *TimeGrid) detach() {
	g.landSwipe()
	g.stopDrag()
	g.tick.Stop()
}
