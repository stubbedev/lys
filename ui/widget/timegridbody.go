package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
)

// timeBody is what a TimeGrid scrolls: the hours, the events at their
// times and the line of now.
type timeBody struct {
	node
	grid   *TimeGrid
	placed []placedEvent
	last   arrangement
	// labels are the hours as each zone of the grid writes them.
	labels [][24]*render.ShapedText
	// now is the time shown as now, written.
	now *render.ShapedText
}

// placedEvent is the part of an event one day's clock shows, and its place
// beside those it overlaps.
type placedEvent struct {
	view  *eventView
	day   int
	span  clockSpan
	place columnPlace
}

// load places the events of a page by the clock.
func (b *timeBody) load(page int, view func(Event, eventPiece) *eventView) {
	for day := range b.grid.days {
		b.loadDay(page*b.grid.days+day, view)
	}
}

func (b *timeBody) loadDay(day int, view func(Event, eventPiece) *eventView) {
	date, first := b.grid.dayOf(day), len(b.placed)
	for _, e := range b.grid.events {
		w, timed := e.When.(EventTimes)
		if !timed || b.grid.inLaneOf(e) {
			continue
		}
		span, ok := clockSpanOn(w, date, b.grid.zone)
		if !ok {
			continue
		}
		v := view(e, eventPiece{id: e.ID, day: date, form: eventBlock})
		v.under = b.paintNowIn
		v.goesOn(dateSpan{date, date}, b.grid.zone)
		b.placed = append(b.placed, placedEvent{view: v, day: day, span: seenSpan(span)})
	}
	today := b.placed[first:]
	slices.SortStableFunc(today, func(a, b placedEvent) int { return compareSpans(a.span, b.span) })
	spans := make([]clockSpan, len(today))
	for i, p := range today {
		spans[i] = p.span
	}
	for i, place := range packColumns(spans) {
		today[i].place = place
	}
}

// seenSpan is span grown to the least an event shows as, up into the day
// from its end.
func seenSpan(span clockSpan) clockSpan {
	if span.to-span.from < leastEvent {
		span.to = min(dayMinutes, span.from+leastEvent)
		span.from = min(span.from, span.to-leastEvent)
	}
	return span
}

func (b *timeBody) label() {
	g := b.grid
	face, day := g.detailText(), g.rulerDay()
	b.labelNow()
	b.labels = make([][24]*render.ShapedText, len(g.zones()))
	for z, zone := range g.zones() {
		for h := range 24 {
			at := instantAt(day, h*hourMinutes, g.zone).In(zone)
			b.labels[z][h] = face.Font.Shape(g.names.FormatTime(at.Hour(), at.Minute()), face.Px)
		}
	}
}

func (b *timeBody) labelNow() {
	face := b.grid.detailText()
	b.now = face.Font.Shape(b.grid.clockText(b.grid.shown), face.Px)
}

// Measure implements Widget: the day's hours at their zoom.
func (b *timeBody) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := b.measureHit(axis, forSize); ok {
		return sz
	}
	return b.measureStore(axis, forSize, FixedSizes(Size{W: 0, H: b.grid.dayH()}.Along(axis)))
}

// canShift lets a scroll move the hours' pixels, but while a drag draws
// over them, which follows the pointer rather than the hours, or a swipe
// moves the days.
func (b *timeBody) canShift() bool {
	return !b.arrangeStale && len(b.grid.ghosts) == 0 && !b.grid.swipe.around && b.last.movesWhole()
}

// laysOutAlone keeps an event coming or going from laying the grid out
// again: the hours take the same room whatever is on them.
func (*timeBody) laysOutAlone(Widget) bool { return true }

// Arrange implements Widget.
func (b *timeBody) Arrange(r render.Rect) {
	if b.last.holds(b, r) {
		return
	}
	defer b.last.begin(&b.node, r).end()
	b.node.Arrange(r)
	if b.grid.drag.moved && !b.scratch().shift.shifted {
		b.grid.followDrag()
	}
	for _, p := range b.placed {
		setParents(b, p.view)
		rect, over := b.placeOf(p.day, p.span, p.place)
		p.view.overlaid = over
		ArrangeOwn(p.view, rect)
	}
	for _, gh := range b.grid.ghosts {
		if gh.view.form != eventBlock {
			continue
		}
		setParents(b, gh.view)
		rect, _ := b.placeOf(gh.day, gh.span, columnPlace{span: 1, of: 1})
		ArrangeOwn(gh.view, b.grid.glide.over(rect, b.grid.ghostOrigin()))
	}
}

// placeOf is where an event at span on day stands at place, and whether
// it lies inset over another.
func (b *timeBody) placeOf(day int, span clockSpan, place columnPlace) (render.Rect, bool) {
	g := b.grid
	gap := atScale(timeGridGap)
	col := g.column(day)
	col.x, col.w = col.x+gap, max(1, col.w-3*gap)
	at := place.across(col.w, atScale(timeGridShare), atScale(timeGridInset))
	over := place.col > 0 && at.x+at.w == col.w && at.x < place.col*col.w/place.of
	w := at.w
	if at.x+at.w < col.w {
		w -= gap
	}
	top, bottom := g.offsetOf(span.from), g.offsetOf(span.to)
	return render.Rect{X: col.x + at.x, Y: b.bounds.Y + top + 1, W: max(1, w), H: max(1, bottom-top-gap)}, over
}

// Children implements the child walk.
func (b *timeBody) Children() []Widget { return b.AppendChildren(nil) }

// AppendChildren appends Children onto buf.
func (b *timeBody) AppendChildren(buf []Widget) []Widget {
	for _, p := range b.placed {
		buf = append(buf, p.view)
	}
	for _, gh := range b.grid.ghosts {
		if gh.view.form == eventBlock {
			buf = append(buf, gh.view)
		}
	}
	return buf
}

func (b *timeBody) elementName() (Widget, string) { return b, "hours" }

func (b *timeBody) ownInk() (Widget, render.Insets, bool) {
	return b, render.UniformInsets(atScale(timeGridHead)), true
}

func (b *timeBody) damageClip() (render.Rect, bool, bool) {
	return b.grid.daysRect(b.bounds), b.grid.swipe.around, false
}

func (*timeBody) clearOver(*DamageCollector, Widget, render.Rect) bool { return true }

// HitTest implements Widget: the grid takes the pointer.
func (b *timeBody) HitTest(p Point) Widget { return b.HitLeaf(b, p) }

func (b *timeBody) pieceAt(p Point) *eventView {
	for _, e := range slices.Backward(b.placed) {
		if e.view.Bounds().Contains(p.X, p.Y) {
			return e.view
		}
	}
	return nil
}

// nowAt is the day the line of now crosses and where, false while it is
// not one shown.
func (b *timeBody) nowAt() (day, y int, ok bool) {
	at := slotOf(b.grid.shown, b.grid.zone)
	day = b.grid.indexOf(at.day)
	from, to := b.grid.daysInView()
	return day, b.bounds.Y + b.grid.offsetOf(at.minute), day >= from && day < to
}

// oweNow owes the line of now and its time a repaint.
func (b *timeBody) oweNow() {
	if _, y, ok := b.nowAt(); ok {
		reach := atScale(timeGridGutter)
		b.InvalidateRect(render.Rect{X: b.bounds.X, Y: y - reach, W: b.bounds.W, H: 2 * reach})
	}
}

// Paint implements Widget.
func (b *timeBody) Paint(cv *render.Canvas) {
	g := b.grid
	hair := max(1, atScale(1))
	prev := b.clipDays(cv)
	for i, to := g.daysInView(); i < to; i++ {
		c := g.column(i)
		b.paintOffHours(cv, g.dayOf(i), render.Rect{X: c.x, Y: b.bounds.Y, W: c.w, H: b.bounds.H})
		cv.FillRect(render.Rect{X: c.x, Y: b.bounds.Y, W: hair, H: b.bounds.H}, g.parts.line())
	}
	cv.PopClip(prev)
	b.paintHours(cv)
	prev = b.clipDays(cv)
	b.paintNowLine(cv)
	for _, p := range b.placed {
		PaintChild(cv, p.view)
	}
	b.paintCursor(cv)
	b.paintNowMark(cv)
	for _, gh := range g.ghosts {
		if gh.view.form == eventBlock {
			PaintChild(cv, gh.view)
		}
	}
	cv.PopClip(prev)
}

// paintOffHours tints what is no work of day's column at r, or its weekend
// where the grid has no hours of work.
func (b *timeBody) paintOffHours(cv *render.Canvas, day Date, r render.Rect) {
	g := b.grid
	switch {
	case g.work == (clockSpan{to: dayMinutes}):
		g.parts.paintWeekend(cv, day, r)
	case day.IsWeekend():
		g.parts.off.tint(cv, r)
	default:
		begins, ends := g.offsetOf(g.work.from), g.offsetOf(g.work.to)
		g.parts.off.tint(cv, render.Rect{X: r.X, Y: r.Y, W: r.W, H: begins})
		g.parts.off.tint(cv, render.Rect{X: r.X, Y: r.Y + ends, W: r.W, H: r.H - ends})
	}
}

// clipDays keeps the days off the hours beside them while a swipe moves
// them.
func (b *timeBody) clipDays(cv *render.Canvas) render.Rect {
	if !b.grid.swipe.around {
		return cv.PushClip(b.bounds)
	}
	return cv.PushClip(b.grid.daysRect(b.bounds))
}

// halfHours is how high an hour is at scale 1 from which its half has a
// line of its own.
const halfHours = 72

// nowLabelGap is the least room between the time of now and an hour, which
// gives way to it.
const nowLabelGap = 4

func (b *timeBody) paintHours(cv *render.Canvas) {
	g, th := b.grid, Current()
	hair := max(1, atScale(1))
	x := b.bounds.X + g.gutter
	col := g.parts.hours.foreground(th.TextMuted)
	day, now, today := b.nowAt()
	today = today && floorDiv(day, g.days) == g.nearPage()
	for h := range 24 {
		y := b.bounds.Y + g.offsetOf(h*hourMinutes)
		if h > 0 {
			cv.FillRect(render.Rect{X: x, Y: y, W: b.bounds.W - g.gutter, H: hair}, g.parts.line())
		}
		if g.hour >= halfHours {
			half := b.bounds.Y + g.offsetOf(h*hourMinutes+hourMinutes/2)
			cv.FillRect(render.Rect{X: x, Y: half, W: b.bounds.W - g.gutter, H: hair}, scaleAlpha(g.parts.line(), 0.5))
		}
		if h == 0 {
			continue
		}
		for z := range b.labels {
			label := b.labels[z][h]
			if today && z == len(b.labels)-1 && b.nowCovers(y, now) {
				continue
			}
			b.paintLabel(cv, label, z, y, col)
		}
	}
	if today {
		b.paintLabel(cv, b.now, len(b.labels)-1, now, b.nowInk())
	}
}

// nowCovers is whether the time of now, in the middle of now, leaves an hour
// in the middle of y no line of its own.
func (b *timeBody) nowCovers(y, now int) bool {
	return max(now-y, y-now) < b.now.LineHeight()+atScale(nowLabelGap)
}

// paintLabel writes a time beside the hours, in the middle of y.
func (b *timeBody) paintLabel(cv *render.Canvas, label *render.ShapedText, zone, y int, col render.Color) {
	right := b.bounds.X + (zone+1)*b.grid.zoneW - atScale(timeGridGutter)/2
	label.Draw(cv, right-int(label.Advance()+0.999), y-label.LineHeight()/2+int(label.Ascent()+0.5), col)
}

func (b *timeBody) nowInk() render.Color {
	return b.grid.parts.now.foreground(Current().DestructiveColor())
}

// nowLine is the line of now over today.
func (b *timeBody) nowLine() (render.Rect, bool) {
	day, y, ok := b.nowAt()
	c, hair := b.grid.column(day), max(1, atScale(1))
	return render.Rect{X: c.x, Y: y - hair/2, W: c.w, H: 2 * hair}, ok
}

// paintNowLine draws the line of now over today, and thinner over the
// other days. The events lie over it, and today's draw it on.
func (b *timeBody) paintNowLine(cv *render.Canvas) {
	line, ok := b.nowLine()
	if !ok {
		return
	}
	g, col := b.grid, b.nowInk()
	day, _, _ := b.nowAt()
	x := g.column(floorDiv(day, g.days) * g.days).x
	cv.FillRect(render.Rect{X: x, Y: line.Y + line.H/4, W: g.daysW(), H: line.H / 2}, scaleAlpha(col, 0.4))
	cv.FillRect(line, col)
}

// paintNowIn draws the line of now on over the event v shows, around its
// text.
func (b *timeBody) paintNowIn(cv *render.Canvas, v *eventView) {
	line, ok := b.nowLine()
	if line = line.Intersect(v.bounds); !ok || line.Empty() {
		return
	}
	v.paintAroundText(cv, line, b.nowInk())
}

// paintNowMark draws the dot the line of now starts from.
func (b *timeBody) paintNowMark(cv *render.Canvas) {
	line, ok := b.nowLine()
	if !ok {
		return
	}
	dot, mid := atScale(eventDotSize), line.Y+line.H/2
	cv.RoundedRect(render.Rect{X: line.X - dot/2, Y: mid - dot/2, W: dot, H: dot}, dot/2, b.nowInk())
}

// paintCursor rings the time the keyboard is at while it acts on no event
// and draws no range.
func (b *timeBody) paintCursor(cv *render.Canvas) {
	g := b.grid
	if !g.keyed() || g.selected != "" || len(g.ghosts) > 0 {
		return
	}
	span := clockSpan{g.cursor.minute, min(dayMinutes, g.cursor.minute+keyStep)}
	r, _ := b.placeOf(g.indexOf(g.cursor.day), span, columnPlace{span: 1, of: 1})
	cv.RoundedBorder(r, render.UniformCorners(atScale(cssEventRadius)), render.UniformInsets(atScale(eventRing)), Current().RingColor())
}
