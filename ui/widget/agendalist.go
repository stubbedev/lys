package widget

import (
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

// AgendaList shows the events of a span of days as rows under the days
// they are on, the name of the day at the top staying there while its
// events scroll under it. An event of more days shows on each; a day
// without any shows only when it is today.
//
// Pointer: a click selects, a double click opens, the circle of a task
// checks it off and a day's name opens the day (OnOpenDay).
//
// Keyboard: Up and Down walk the events, PageUp and PageDown a view of
// them, Home and End go to the first and last. Enter opens, Space checks a
// task off, Delete deletes and Escape lets go.
type AgendaList struct {
	node
	eventDeck
	parts eventParts
	list  *List

	first  Date
	days   int
	events []Event
	items  []agendaItem
	// heads are where in items the days start.
	heads []int
	// stuck is the name of the day at the top of the view.
	stuck *agendaDay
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

// NewAgendaList returns a list of the events of days days from first on,
// set in tf, today's at its top where it is one of them.
func NewAgendaList(tf TextFace, src EventSource, first Date, days int) *AgendaList {
	a := &AgendaList{first: first, days: max(1, days)}
	a.init("widget.NewAgendaList", tf, src, a)
	a.parts.init(a)
	a.stuck = newAgendaDay(a, first)
	a.stuck.AddClass("stuck")
	a.list = NewList[Widget](a, atScale(agendaRowH))
	a.list.SetSelectionMode(SelectionNone)
	a.list.SetVariedHeights(true)
	a.list.WatchRange(a.stick)
	a.reload()
	if today := a.shownDay(); a.span().meets(dateSpan{today, today}) {
		a.showing = today
	}
	return a
}

func (a *AgendaList) span() dateSpan { return dateSpan{a.first, a.first.AddDays(a.days - 1)} }

// Days is the first day listed and how many are.
func (a *AgendaList) Days() (first Date, days int) { return a.first, a.days }

// SetDays lists the events of days days from first on. The day at the top
// stays there where it is still one of them.
func (a *AgendaList) SetDays(first Date, days int) {
	days = max(1, days)
	if first == a.first && days == a.days {
		return
	}
	a.first, a.days = first, days
	a.reload()
}

// ShowDay scrolls the first day with events from day on to the top.
func (a *AgendaList) ShowDay(day Date) {
	a.showing = day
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

// reload implements deckHost.
func (a *AgendaList) reload() {
	top, into := a.top()
	a.hovered = nil
	shown := a.span()
	a.events = a.load(shown.first, shown.last)
	a.keepSelected()
	a.items, a.heads = a.items[:0], a.heads[:0]
	byDay := make([][]Event, a.days)
	for _, e := range a.events {
		on := eventDays(e.When, a.zone).within(shown)
		for i := daysBetween(a.first, on.first); i <= daysBetween(a.first, on.last); i++ {
			byDay[i] = append(byDay[i], e)
		}
	}
	for i, events := range byDay {
		day := a.first.AddDays(i)
		if len(events) == 0 && day != a.shownDay() {
			continue
		}
		slices.SortStableFunc(events, a.compareOnDay)
		a.heads = append(a.heads, len(a.items))
		a.items = append(a.items, agendaItem{day: day, head: true})
		for _, e := range events {
			a.items = append(a.items, agendaItem{day: day, event: e})
		}
	}
	a.list.Refresh()
	if !top.IsZero() {
		a.list.place(a.headFrom(top), -into)
	}
	a.stuck.write(a.stuck.day)
	a.stick()
	a.Invalidate()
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
	if !a.showing.IsZero() && inner.H > 0 && len(a.items) > 0 {
		a.list.place(a.headFrom(a.showing), 0)
		a.showing = Date{}
	}
	a.stick()
	a.syncTick()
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

func (a *AgendaList) a11yName() string { return a.spokenDays(a.span()) }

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
		if a.OnOpenDay != nil {
			a.OnOpenDay(day)
		}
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
		a.walkEvent(-1, EventDays{top, a.span().last})
	case KeyDown:
		a.walkEvent(1, EventDays{top, a.span().last})
	case KeyPriorPage:
		a.page(-1)
	case KeyNextPage:
		a.page(1)
	case KeyHome:
		a.selectAt(0)
	case KeyEnd:
		a.selectAt(len(a.events) - 1)
	}
}

func (a *AgendaList) selectAt(i int) {
	if i >= 0 && i < len(a.events) {
		a.Select(a.events[i].ID)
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
	d.Invalidate()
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
	paintBoxBehind(cv, v, d.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, th.Bg))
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
