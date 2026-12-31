package widget

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/internal/style"
)

// The lengths an AgendaList lays out by, at scale 1.
const (
	agendaRowH  = 48
	agendaDayY  = 8
	agendaListW = 280
	agendaListH = 240
)

const (
	// agendaAsk is how many days are asked for at a time, before or after
	// those listed.
	agendaAsk = 8 * weekDays
	// agendaAhead is how many views of rows are kept listed past either
	// end of the one shown.
	agendaAhead = 2
	// agendaKept is the most rows a change of the events is asked for with
	// all of; of more, only those around the view stay listed.
	agendaKept = 512
)

// agendaEnd is an end of the days an AgendaList has asked for.
type agendaEnd uint8

const (
	agendaBefore agendaEnd = iota
	agendaAfter
)

// AgendaList shows events as rows under the days they are on, the name of
// the day at the top staying there while its events scroll under it. It
// scrolls on without end, asking for more days as they come near. An
// event of more days shows on each; a day without any shows only when it
// is today.
//
// Pointer: a click selects, a double click opens, the circle of a task
// checks it off and a day's name opens the day (OnOpenDay).
//
// Keyboard: Up and Down walk the events, PageUp and PageDown a view of
// them, and Home goes to today. Enter opens, Space checks a task off,
// Delete deletes and Escape lets go.
type AgendaList struct {
	node
	eventDeck
	parts eventParts
	list  *List

	// asked are the days the events listed are of, and barren how many
	// times in a row there were none past either end of them.
	asked  dateSpan
	barren [2]int
	events []Event
	items  []agendaItem
	// heads are where in items the days start.
	heads []int
	// stuck is the name of the day at the top of the view.
	stuck *agendaDay
	// written is how the rows on show are written.
	written agendaWriting
	// showing is a day to scroll to once there is a view, zero for none.
	showing Date

	pointer Point
	hovered *eventView
}

// agendaItem is a row of an AgendaList: an event on a day, or the day's
// name.
type agendaItem struct {
	day   Date
	event Event
	head  bool
}

// names reports that i and o are one row, whatever it says.
func (i agendaItem) names(o agendaItem) bool {
	return i.day == o.day && i.head == o.head && i.event.ID == o.event.ID
}

// agendaWriting is what the text of the rows depends on beside their events.
type agendaWriting struct {
	said  uint64
	today Date
}

// NewAgendaList returns a list of events set in tf, the first day with any
// from day on at its top.
func NewAgendaList(tf TextFace, src EventSource, day Date) *AgendaList {
	a := &AgendaList{showing: inCalendar(day)}
	a.init("widget.NewAgendaList", tf, src, a)
	a.parts.init(a)
	a.stuck = newAgendaDay(a, a.showing)
	a.stuck.AddClass("stuck")
	a.list = NewList[Widget](a, atScale(agendaRowH))
	a.list.SetSelectionMode(SelectionNone)
	a.list.SetVariedHeights(true)
	a.list.WatchRange(a.scrolled)
	a.reload()
	return a
}

// ShowDay scrolls the first day with events from day on to the top.
func (a *AgendaList) ShowDay(day Date) {
	a.showing = inCalendar(day)
	a.list.kin.stop()
	a.rearrange()
}

// Len implements ListModel.
func (a *AgendaList) Len() int { return len(a.items) }

// Row implements ListModel.
func (a *AgendaList) Row(i int) Widget {
	item := a.items[i]
	if item.head {
		return newAgendaDay(a, item.day)
	}
	return newEventView(&a.eventDeck, item.event, eventRow)
}

// reload implements deckHost: it asks for the days listed again, or, of many,
// for those around the view, and only the rows that changed show again.
func (a *AgendaList) reload() {
	top, into := a.top()
	writing := agendaWriting{a.said, a.shownDay()}
	again := writing == a.written
	a.written = writing
	if !again || len(a.items) > agendaKept {
		around := dateSpan{a.showing, a.showing}
		if !top.IsZero() {
			around = a.shownDays()
		}
		a.reach(around)
	}
	items := a.listed()
	a.keepSelected()
	if !again {
		a.hovered = nil
		a.items = items
		a.markHeads()
		a.list.Refresh()
	} else if !a.follow(items) {
		return
	}
	if !top.IsZero() && len(a.items) > 0 {
		a.list.place(a.headFrom(top), -into)
	}
	a.stuck.write(a.stuck.day)
	a.stick()
	a.rearrange()
}

// ask lists the events of the days around and of agendaAsk to each side,
// and no others.
func (a *AgendaList) ask(around dateSpan) {
	a.reach(around)
	a.items = a.listed()
	a.markHeads()
	a.list.Refresh()
}

// reach has the days listed be those around and agendaAsk to each side.
func (a *AgendaList) reach(around dateSpan) {
	a.asked = dateSpan{inCalendar(around.first.AddDays(-agendaAsk)), inCalendar(around.last.AddDays(agendaAsk))}
	a.barren = [2]int{}
}

// listed loads the events of the days asked for, and is their rows.
func (a *AgendaList) listed() []agendaItem {
	a.events = a.load(a.asked.first, a.asked.last)
	return a.itemsOf(a.asked, a.events)
}

// follow has the rows be items, the list told of those that came and went and
// what stayed showing its event as it is now. It reports whether anything
// changed.
func (a *AgendaList) follow(items []agendaItem) bool {
	edits := agendaEdits(a.items, items)
	if len(edits) == 0 && slices.EqualFunc(a.items, items, func(x, y agendaItem) bool { return x.event.same(y.event) }) {
		return false
	}
	for _, e := range slices.Backward(edits) {
		if e.gone > 0 {
			a.items = slices.Delete(a.items, e.at, e.at+e.gone)
			a.markHeads()
			a.list.RowsRemoved(e.at, e.gone)
		}
		if come := items[e.from:e.to]; len(come) > 0 {
			a.items = slices.Insert(a.items, e.at, come...)
			a.markHeads()
			a.list.RowsInserted(e.at, len(come))
		}
	}
	a.items = items
	for _, r := range a.list.realized() {
		a.write(r.row, items[r.idx])
	}
	for i, r := range a.list.parked {
		a.write(r.row, items[i])
	}
	if a.hovered != nil && !slices.Contains(a.pieces(), a.hovered) {
		a.hovered = nil
	}
	return true
}

// write has a row's widget show item.
func (a *AgendaList) write(row Widget, item agendaItem) {
	switch v := row.(type) {
	case *agendaDay:
		v.write(item.day)
	case *eventView:
		v.show(item.event, eventRow)
	}
}

// agendaEdit is a run of gone rows from at on and those that come in their
// place, from up to to of the new ones.
type agendaEdit struct{ at, gone, from, to int }

// agendaEdits make now of was, both in the order of their days.
func agendaEdits(was, now []agendaItem) []agendaEdit {
	var edits []agendaEdit
	for i, j := 0, 0; i < len(was) || j < len(now); {
		day := calendarLast
		if i < len(was) {
			day = was[i].day
		}
		if j < len(now) {
			day = minDate(day, now[j].day)
		}
		old, new := agendaRowsOn(was[i:], day), agendaRowsOn(now[j:], day)
		e := agendaEdit{i, len(old), j, j + len(new)}
		for e.gone > 0 && e.from < e.to && was[e.at].names(now[e.from]) {
			e.at, e.gone, e.from = e.at+1, e.gone-1, e.from+1
		}
		for e.gone > 0 && e.from < e.to && was[e.at+e.gone-1].names(now[e.to-1]) {
			e.gone, e.to = e.gone-1, e.to-1
		}
		i, j = i+len(old), j+len(new)
		if e.gone == 0 && e.from == e.to {
			continue
		}
		if n := len(edits); n > 0 && edits[n-1].at+edits[n-1].gone == e.at && edits[n-1].to == e.from {
			edits[n-1].gone += e.gone
			edits[n-1].to = e.to
			continue
		}
		edits = append(edits, e)
	}
	return edits
}

// agendaRowsOn are the first of items, those of day.
func agendaRowsOn(items []agendaItem, day Date) []agendaItem {
	n := slices.IndexFunc(items, func(item agendaItem) bool { return item.day != day })
	if n < 0 {
		return items
	}
	return items[:n]
}

// itemsOf are the rows of the days of span, whose events are events.
func (a *AgendaList) itemsOf(span dateSpan, events []Event) []agendaItem {
	byDay := make(map[Date][]Event)
	if today := a.shownDay(); span.meets(dateSpan{today, today}) {
		byDay[today] = nil
	}
	for _, e := range events {
		on := eventDays(e.When, a.zone).within(span)
		for day := on.first; !on.last.Before(day); day = day.AddDays(1) {
			byDay[day] = append(byDay[day], e)
		}
	}
	var items []agendaItem
	for _, day := range slices.SortedFunc(maps.Keys(byDay), Date.Compare) {
		on := byDay[day]
		slices.SortStableFunc(on, a.compareOnDay)
		items = append(items, agendaItem{day: day, head: true})
		for _, e := range on {
			items = append(items, agendaItem{day: day, event: e})
		}
	}
	return items
}

func (a *AgendaList) markHeads() {
	a.heads = a.heads[:0]
	for i, item := range a.items {
		if item.head {
			a.heads = append(a.heads, i)
		}
	}
}

// askPast asks for the days past end of those asked for and lists their
// events with the others, which stay where they are in view. Where days
// had none it asks for four times as many. It reports whether there were any
// left to ask for.
func (a *AgendaList) askPast(end agendaEnd) bool {
	days := agendaAsk << (2 * a.barren[end])
	var past dateSpan
	if end == agendaBefore {
		past = dateSpan{inCalendar(a.asked.first.AddDays(-days)), a.asked.first.AddDays(-1)}
	} else {
		past = dateSpan{a.asked.last.AddDays(1), inCalendar(a.asked.last.AddDays(days))}
	}
	if past.last.Before(past.first) {
		return false
	}
	events := a.load(past.first, past.last)
	items := a.itemsOf(past, events)
	if len(items) == 0 {
		a.barren[end]++
	} else {
		a.barren[end] = 0
	}
	listed := a.asked
	a.asked = dateSpan{minDate(listed.first, past.first), maxDate(listed.last, past.last)}
	for _, e := range events {
		if !eventDays(e.When, a.zone).meets(listed) {
			a.events = append(a.events, e)
		}
	}
	slices.SortStableFunc(a.events, func(x, y Event) int { return compareEvents(x, y, a.zone) })
	at := len(a.items)
	if end == agendaBefore {
		at = 0
	}
	a.items = slices.Insert(a.items, at, items...)
	a.markHeads()
	if len(items) == 0 {
		return true
	}
	atTop := at == 0 && a.list.offY == 0
	a.list.RowsInserted(at, len(items))
	if atTop {
		a.list.place(len(items), 0)
	}
	return true
}

// runsShort reports whether fewer rows than agendaAhead views are listed
// past end of the view, with days left to ask for there.
func (a *AgendaList) runsShort(end agendaEnd) bool {
	l := a.list
	if end == agendaBefore {
		return l.offY < agendaAhead*l.view.H && calendarFirst.Before(a.asked.first)
	}
	return l.lines.extent()-l.offY-l.view.H < agendaAhead*l.view.H && a.asked.last.Before(calendarLast)
}

// askAhead asks for days until enough are listed around the view, and
// reports whether it asked.
func (a *AgendaList) askAhead() (asked bool) {
	for _, end := range [...]agendaEnd{agendaAfter, agendaBefore} {
		for a.runsShort(end) && a.askPast(end) {
			asked = true
		}
	}
	return asked
}

// shownDays are the days of the rows in view, that waited for without any.
func (a *AgendaList) shownDays() dateSpan {
	rows := a.list.realized()
	if len(rows) == 0 || rows[len(rows)-1].idx >= len(a.items) {
		return dateSpan{a.stuck.day, a.stuck.day}
	}
	return dateSpan{a.items[rows[0].idx].day, a.items[rows[len(rows)-1].idx].day}
}

// compareOnDay sorts whole days before times on each day an event of more
// days shows, which reading order does by its first.
func (a *AgendaList) compareOnDay(x, y Event) int {
	whole := func(e Event) int {
		if fillsDays(e.When) {
			return 0
		}
		return 1
	}
	return whole(x) - whole(y)
}

// isEmpty reports whether day is listed without events.
func (a *AgendaList) isEmpty(day Date) bool {
	if len(a.items) == 0 {
		return false
	}
	i := a.headFrom(day)
	return a.items[i].day == day && (i+1 == len(a.items) || a.items[i+1].head)
}

// top is the day at the top of the view and how far into its rows the view
// starts, zero without a view.
func (a *AgendaList) top() (day Date, into int) {
	if a.list.view.H <= 0 || len(a.items) == 0 {
		return Date{}, 0
	}
	at := a.headAbove(a.list.lines.at(a.list.offY))
	return a.items[a.heads[at]].day, a.list.offY - a.list.lines.top(a.heads[at])
}

// headAbove is the place in heads of the day row i is under.
func (a *AgendaList) headAbove(i int) int {
	at, exact := slices.BinarySearch(a.heads, i)
	if exact {
		return at
	}
	return at - 1
}

// headFrom is the row of the first day listed from day on, the last day's
// where none is.
func (a *AgendaList) headFrom(day Date) int {
	at, _ := slices.BinarySearchFunc(a.heads, day, func(i int, day Date) int { return a.items[i].day.Compare(day) })
	if at == len(a.heads) {
		at--
	}
	if at < 0 {
		return 0
	}
	return a.heads[at]
}

// scrolled follows the rows moving.
func (a *AgendaList) scrolled() {
	a.stick()
	if a.list.view.H > 0 && (a.runsShort(agendaBefore) || a.runsShort(agendaAfter)) {
		a.rearrange()
	}
}

// stick puts the name of the day at the top of the view there, pushed up
// by the next day's as that comes.
func (a *AgendaList) stick() {
	view := a.list.view
	a.stuck.SetVisible(len(a.items) > 0)
	if view.H <= 0 || len(a.items) == 0 {
		return
	}
	at := a.headAbove(a.list.lines.at(a.list.offY))
	a.stuck.show(a.items[a.heads[at]].day)
	h := a.stuckH()
	y := view.Y
	if at+1 < len(a.heads) {
		y = min(y, view.Y+a.list.lines.top(a.heads[at+1])-a.list.offY-h)
	}
	setParents(a, a.stuck)
	ArrangeOwn(a.stuck, render.Rect{X: view.X, Y: y, W: view.W, H: h})
}

func (a *AgendaList) stuckH() int { return a.stuck.Measure(Column, a.list.view.W).Nat }

// pieces implements deckHost.
func (a *AgendaList) pieces() []*eventView {
	var out []*eventView
	for _, r := range a.list.realized() {
		if v, ok := r.row.(*eventView); ok {
			out = append(out, v)
		}
	}
	return out
}

// loaded implements deckHost.
func (a *AgendaList) loaded() []Event { return a.events }

// revealEvent implements deckHost: the least scroll that shows a row of
// the event, clear of the day's name.
func (a *AgendaList) revealEvent(e Event) {
	if a.list.view.H <= 0 || slices.ContainsFunc(a.pieces(), func(v *eventView) bool { return v.event.ID == e.ID && a.clear(v) }) {
		return
	}
	i := slices.IndexFunc(a.items, func(item agendaItem) bool { return !item.head && item.event.ID == e.ID })
	if i < 0 {
		return
	}
	a.list.kin.stop()
	a.list.scrollTo(i)
	if h := a.stuckH(); a.list.lines.top(i)-a.list.offY < h {
		a.list.place(i, h)
	}
}

// clear reports whether all of v is in view under the day's name.
func (a *AgendaList) clear(v *eventView) bool {
	view, r := a.list.view, v.Bounds()
	return r.Y >= view.Y+a.stuckH() && r.Y+r.H <= view.Y+view.H
}

// showNow implements deckHost: another day is today.
func (a *AgendaList) showNow() {
	if a.passNow() {
		a.reload()
	}
}

// Measure implements Widget.
func (a *AgendaList) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := a.measureHit(axis, forSize); ok {
		return sz
	}
	v := a.style(a)
	return a.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, _ int) Sizes {
		if axis == Row {
			return Sizes{Min: atScale(agendaListW), Nat: atScale(agendaListW)}
		}
		return Sizes{Min: 2 * atScale(agendaRowH), Nat: atScale(agendaListH)}
	}))
}

// Arrange implements Widget.
func (a *AgendaList) Arrange(r render.Rect) {
	border, inner := boxRects(boxOf(a.style(a), render.Insets{}), r)
	a.node.Arrange(border)
	setParents(a, a.list)
	ArrangeOwn(a.list, inner)
	if inner.H > 0 {
		a.show()
		if a.askAhead() {
			ArrangeOwn(a.list, inner)
		}
	}
	a.stick()
	a.syncTick()
}

// show scrolls to the day waited for, asking for days until one from it on
// is listed.
func (a *AgendaList) show() {
	day := a.showing
	if day.IsZero() {
		return
	}
	if !a.asked.meets(dateSpan{day, day}) {
		a.ask(dateSpan{day, day})
		a.keepSelected()
	}
	for (len(a.items) == 0 || a.items[a.headFrom(day)].day.Before(day) || a.runsShort(agendaAfter)) && a.askPast(agendaAfter) {
	}
	if len(a.items) > 0 {
		a.list.place(a.headFrom(day), 0)
	}
	a.showing = Date{}
}

// Children implements the child walk.
func (a *AgendaList) Children() []Widget { return a.AppendChildren(nil) }

// AppendChildren appends Children onto buf.
func (a *AgendaList) AppendChildren(buf []Widget) []Widget { return append(buf, a.list, a.stuck) }

func (a *AgendaList) appendStyleKids(buf []Widget) []Widget {
	return a.parts.kids(a.AppendChildren(buf))
}

// AppendAccessibleChildren implements AccessibleParent: the days and the
// events in view, rather than the rows they lie in.
func (a *AgendaList) AppendAccessibleChildren(buf []Widget) []Widget {
	for _, r := range a.list.realized() {
		buf = append(buf, r.row)
	}
	return buf
}

// AccessibleFocus implements AccessibleFocuser.
func (a *AgendaList) AccessibleFocus() Widget { return a.accessibleFocus() }

// Role implements Roleer.
func (*AgendaList) Role() Role { return RoleList }

func (a *AgendaList) a11yName() string { return a.spokenDays(a.shownDays()) }

func (a *AgendaList) elementName() (Widget, string) { return a, "agendalist" }

func (a *AgendaList) ownInk() (Widget, render.Insets, bool) { return a, render.Insets{}, true }

func (a *AgendaList) damageClip() (render.Rect, bool, bool) { return a.list.view, true, false }

// clearOver lets the rows move their pixels under the day's name, which
// alone is painted again.
func (a *AgendaList) clearOver(c *DamageCollector, _ Widget, area render.Rect) bool {
	return coverSibling(c, a.stuck, area)
}

// FocusRing implements FocusRinger: the ring goes around the selected
// event, which the list paints with it, else around the list.
func (a *AgendaList) FocusRing() (render.Rect, render.Corners) {
	if a.selected != "" {
		return render.Rect{}, render.Corners{}
	}
	return a.bounds, radiusOr(a.style(a), 0)
}

// focusGroup implements focusGroup: the list is one Tab stop.
func (*AgendaList) focusGroup() {}

// HitTest implements Widget: the list takes the pointer for its events.
func (a *AgendaList) HitTest(p Point) Widget { return a.HitLeaf(a, p) }

// Paint implements Widget.
func (a *AgendaList) Paint(cv *render.Canvas) {
	v := a.style(a)
	paintBoxBehind(cv, v, a.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, 0))
	PaintChild(cv, a.list)
	prev := cv.PushClip(a.list.view)
	PaintChild(cv, a.stuck)
	cv.PopClip(prev)
}

// ScrollBy implements ScrollHandler.
func (a *AgendaList) ScrollBy(dx, dy int) { a.list.ScrollBy(dx, dy) }

// ScrollPixels implements PixelScroller.
func (a *AgendaList) ScrollPixels(dx, dy float64) { a.list.ScrollPixels(dx, dy) }

// ScrollEnd implements ScrollEnder.
func (a *AgendaList) ScrollEnd() { a.list.ScrollEnd() }

// pieceAt is the event under p, the day's name over it covering it.
func (a *AgendaList) pieceAt(p Point) *eventView {
	if _, named := a.dayAt(p); named || !a.list.view.Contains(p.X, p.Y) {
		return nil
	}
	for _, v := range a.pieces() {
		if v.Bounds().Contains(p.X, p.Y) {
			return v
		}
	}
	return nil
}

// dayAt is the day whose name is at p.
func (a *AgendaList) dayAt(p Point) (Date, bool) {
	if !a.list.view.Contains(p.X, p.Y) {
		return Date{}, false
	}
	if a.stuck.Visible() && a.stuck.Bounds().Contains(p.X, p.Y) {
		return a.stuck.day, true
	}
	for _, r := range a.list.realized() {
		if d, ok := r.row.(*agendaDay); ok && d.Bounds().Contains(p.X, p.Y) {
			return d.day, true
		}
	}
	return Date{}, false
}

// ClickAt implements Clicker.
func (a *AgendaList) ClickAt(p Point) {
	if day, ok := a.dayAt(p); ok {
		a.openDay(day)
		return
	}
	if v := a.pieceAt(p); v != nil {
		v.click(p)
		return
	}
	a.Select("")
}

// DoubleClickAt implements DoubleClicker.
func (a *AgendaList) DoubleClickAt(p Point) {
	if v := a.pieceAt(p); v != nil {
		v.doubleClick(p)
	}
}

// HoverMove implements HoverMover.
func (a *AgendaList) HoverMove(p Point) {
	a.pointer = p
	hoverOn(&a.hovered, a.pieceAt(p))
}

// SetHovered implements HoverSetter.
func (a *AgendaList) SetHovered(on bool) {
	if !on {
		hoverOn(&a.hovered, nil)
	}
}

// CursorName implements CursorNamer.
func (a *AgendaList) CursorName() string {
	if _, named := a.dayAt(a.pointer); a.hovered != nil || named && a.OnOpenDay != nil {
		return xcursor.ShapePointer
	}
	return ""
}

// TooltipText is the title of the event under the pointer where it did
// not fit, else the list's own.
func (a *AgendaList) TooltipText() string { return hoverTitle(a.hovered, a.tooltip) }

// TooltipAnchor implements TooltipAnchorer.
func (a *AgendaList) TooltipAnchor() render.Rect { return hoverAnchor(a.hovered, a.bounds) }

func (a *AgendaList) detach() { a.tick.Stop() }

// ConsumeEscape implements EscapeConsumer: it lets go of the selection.
func (a *AgendaList) ConsumeEscape() bool {
	if a.selected == "" {
		return false
	}
	a.Select("")
	return true
}

// KeyAction implements KeyActionHandler; see AgendaList.
func (a *AgendaList) KeyAction(k KeyAction, _ Mods) {
	if !IsEnabled(a) || a.selectedKey(k) {
		return
	}
	top := Date{}
	if len(a.items) > 0 {
		top, _ = a.top()
	}
	switch k {
	case KeyDismiss:
		a.ConsumeEscape()
	case KeyUp:
		a.walkEvent(-1, EventDays{top, calendarLast})
	case KeyDown:
		a.walkEvent(1, EventDays{top, calendarLast})
	case KeyPriorPage:
		a.page(-1)
	case KeyNextPage:
		a.page(1)
	case KeyHome:
		a.Select("")
		a.ShowDay(a.shownDay())
	}
}

// page goes a view of rows on, or back, to an event there.
func (a *AgendaList) page(dir int) {
	if len(a.items) == 0 {
		return
	}
	a.list.kin.stop()
	a.list.setOffset(a.list.offY + dir*max(1, a.list.view.H-a.stuckH()))
	pieces := a.pieces()
	if dir > 0 {
		slices.Reverse(pieces)
	}
	if i := slices.IndexFunc(pieces, a.clear); i >= 0 {
		a.Select(pieces[i].event.ID)
	}
}

// agendaDay is a day's name over its events: the weekday, or that it is
// today, and the date.
type agendaDay struct {
	node
	agenda *AgendaList
	day    Date
	name   string
	date   string
	// empty is whether the day has no events, which it then says.
	empty bool
}

func newAgendaDay(a *AgendaList, day Date) *agendaDay {
	d := &agendaDay{agenda: a}
	d.write(day)
	return d
}

// show makes the name that of day.
func (d *agendaDay) show(day Date) {
	if day != d.day {
		d.write(day)
	}
}

// write spells the name of day out.
func (d *agendaDay) write(day Date) {
	a := d.agenda
	was := [...]string{d.name, d.date}
	empty := d.empty
	d.day, d.date, d.empty = day, a.names.FormatDate(day), a.isEmpty(day)
	switch daysBetween(a.shownDay(), day) {
	case 0:
		d.name = Tr("Today")
	case 1:
		d.name = Tr("Tomorrow")
	case -1:
		d.name = Tr("Yesterday")
	default:
		d.name = a.names.LongWeekdayName(day.Weekday())
	}
	if d.empty != empty || was != [...]string{d.name, d.date} {
		MarkA11yChanged()
		d.Invalidate()
	}
}

// Measure implements Widget.
func (d *agendaDay) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := d.measureHit(axis, forSize); ok {
		return sz
	}
	face := d.agenda.parts.title.textFace(d.agenda.text)
	h := face.Font.Shape("lg", face.Px).LineHeight() + 2*atScale(agendaDayY)
	return d.measureStore(axis, forSize, FixedSizes(Size{H: h}.Along(axis)))
}

// Paint implements Widget: over the rows under it, which it hides.
func (d *agendaDay) Paint(cv *render.Canvas) {
	a, th := d.agenda, Current()
	v := d.style(d)
	paintBoxBehind(cv, v, d.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, a.ground()))
	hair := max(1, atScale(1))
	cv.FillRect(render.Rect{X: d.bounds.X, Y: d.bounds.Y + d.bounds.H - hair, W: d.bounds.W, H: hair}, th.Border)
	pad := atScale(rowPadX)
	box := render.Rect{X: d.bounds.X + pad, Y: d.bounds.Y, W: d.bounds.W - 2*pad, H: d.bounds.H}
	face := a.parts.title.textFace(a.text)
	name := face.Font.Shape(d.name, face.Px)
	baseline := box.Y + (box.H-name.LineHeight())/2 + int(name.Ascent()+0.5)
	name.Draw(cv, box.X, baseline, a.parts.title.foreground(th.Text))
	small, quiet := a.detailText(), a.parts.heading.foreground(th.TextMuted)
	small.Font.Shape(d.date, small.Px).Draw(cv, box.X+int(name.Advance()+0.5)+pad, baseline, quiet)
	if d.empty {
		small.Font.DrawAligned(cv, eventCount(0), box, small.Px, quiet, render.AlignEnd)
	}
}

func (d *agendaDay) ownInk() (Widget, render.Insets, bool) { return d, render.Insets{}, true }

// HitTest implements Widget: the list takes the pointer.
func (*agendaDay) HitTest(Point) Widget { return nil }

func (d *agendaDay) elementName() (Widget, string) { return d, "header" }

// Role implements Roleer.
func (*agendaDay) Role() Role { return RoleHeading }

// AccessibleLevel implements AccessibleLeveler.
func (*agendaDay) AccessibleLevel() int { return 2 }

func (d *agendaDay) a11yName() string {
	if d.empty {
		return d.name + ", " + d.date + ", " + eventCount(0)
	}
	return d.name + ", " + d.date
}
