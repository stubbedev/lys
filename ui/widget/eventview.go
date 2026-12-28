package widget

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// eventForm is the shape an event paints in.
type eventForm uint8

const (
	// eventBlock is an event at its times in a TimeGrid.
	eventBlock eventForm = iota
	// eventBar is a line across the days an event covers.
	eventBar
	// eventDot is a line of a day an event only takes part of.
	eventDot
	// eventRow is a row of an AgendaList.
	eventRow
)

// The lengths an event paints by, at scale 1.
const (
	eventBarW     = 3
	eventPadX     = 6
	eventPadY     = 3
	eventCheck    = 14
	eventDotSize  = 8
	eventHatch    = 9
	eventStripe   = 4
	eventRing     = 2
	eventTimeW    = 116
	eventTimeRoom = 72
	rowPadX       = 12
	rowPadY       = 8
	// eventSmall is the size of an event's text to its view's.
	eventSmall = 0.857
)

// eventLine is one line of an event's text, placed from its box's corner.
type eventLine struct {
	shaped *render.ShapedText
	x, y   int
	detail bool
}

// eventPiece names one of the pieces an event shows as: its days in the
// lane or a month's week, or its part of one day.
type eventPiece struct {
	id   EventID
	day  Date
	form eventForm
}

// eventView is one piece of an event as a view shows it. It is the view's
// own part: the view takes the pointer and the keyboard for it.
type eventView struct {
	node
	deck  *eventDeck
	event Event
	form  eventForm
	// when is the time it says, no longer event.When while it is dragged.
	when EventWhen
	// before and after are whether the event goes on past this piece.
	before, after bool
	past          bool
	hovered       bool
	// overlaid is whether it stands inset over another.
	overlaid bool
	// cut is whether the title did not fit.
	cut bool

	lines []eventLine
	fit   eventFit
	// check is the circle a task is checked off by, from its box's corner.
	check render.Rect
}

// eventFit is what the lines of an eventView were laid out for.
type eventFit struct {
	w, h  int
	face  render.Font
	px    float64
	theme uint64
}

func newEventView(deck *eventDeck, e Event, form eventForm) *eventView {
	v := &eventView{deck: deck}
	v.show(e, form)
	return v
}

// show makes the view show e, in form.
func (v *eventView) show(e Event, form eventForm) {
	v.event, v.form, v.when = e, form, e.When
	v.past = v.deck.isPast(e)
	v.fit = eventFit{}
	v.SetClass("tentative", e.State == EventTentative)
	v.SetClass("declined", e.State == EventDeclined)
	v.SetClass("busy", e.State == EventBusy)
	v.SetClass("done", e.Todo == TodoDone)
	v.SetClass("past", v.past)
	v.SetState(StateSelected, v.deck.isSelected(e.ID))
	v.Invalidate()
}

// say makes the view say when for its time: a drag shows where it would
// drop.
func (v *eventView) say(when EventWhen) {
	if v.when == when {
		return
	}
	v.when, v.fit = when, eventFit{}
	v.rearrange()
	v.Invalidate()
}

func (v *eventView) setHovered(on bool) {
	if v.hovered == on {
		return
	}
	v.hovered = on
	v.restyleState(style.Hover)
	v.Invalidate()
}

func (v *eventView) hoverState() style.State { return stateIf(v.hovered, style.Hover) }

// agePast updates whether the event is over, reporting a change.
func (v *eventView) agePast() bool {
	past := v.deck.isPast(v.event)
	if past == v.past {
		return false
	}
	v.past = past
	v.SetClass("past", past)
	v.Invalidate()
	return true
}

// styleRestyled implements styleRestyler: text set in another face is
// laid out again.
func (v *eventView) styleRestyled(old, new style.Values) {
	of, opx := styledText(v.deck.text.Font, v.smallPx(), &old)
	if nf, npx := styledText(v.deck.text.Font, v.smallPx(), &new); of != nf || opx != npx {
		v.InvalidateLayout()
	}
}

func (v *eventView) smallPx() float64 {
	if v.form == eventRow {
		return v.deck.text.Px
	}
	return v.deck.detailText().Px
}

// Measure implements Widget: a row's height follows its lines, the other
// forms take the place their view gives them, at least a line.
func (v *eventView) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := v.measureHit(axis, forSize); ok {
		return sz
	}
	face, px := styledText(v.deck.text.Font, v.smallPx(), v.style(v))
	line := face.Shape("lg", px).LineHeight()
	size := Size{W: 0, H: line + 2*atScale(eventPadY)}
	if v.form == eventRow {
		size.H = line + 2*atScale(rowPadY)
		if small := v.deck.detailText(); v.event.Detail != "" {
			size.H += small.Font.Shape("lg", small.Px).LineHeight()
		}
	}
	return v.measureStore(axis, forSize, FixedSizes(size.Along(axis)))
}

// Arrange implements Widget: it lays the text out in the piece's box,
// which a box only moved keeps.
func (v *eventView) Arrange(r render.Rect) {
	v.node.Arrange(r)
	face, px := styledText(v.deck.text.Font, v.smallPx(), v.style(v))
	fit := eventFit{r.W, r.H, face, px, themeGen.Load()}
	if fit == v.fit {
		return
	}
	v.fit = fit
	v.lines, v.cut = v.lines[:0], false
	v.check = render.Rect{}
	switch v.form {
	case eventBlock:
		v.fitBlock()
	case eventRow:
		v.fitRow()
	default:
		v.fitLine()
	}
}

// add puts text on a line of its own at x, y in at most w pixels, and
// returns the line's height and how wide it came out.
func (v *eventView) add(tf TextFace, text string, x, y, w int, detail bool) (h, width int) {
	if w <= 0 || text == "" {
		return 0, 0
	}
	shown := render.EllipsizeText(tf.Font, text, EllipsizeEnd, float64(w), tf.Px)
	v.cut = v.cut || !detail && shown != text
	shaped := tf.Font.Shape(shown, tf.Px)
	v.lines = append(v.lines, eventLine{shaped, x, y, detail})
	return shaped.LineHeight(), int(shaped.Advance() + 0.999)
}

func (v *eventView) titleFace() TextFace { return TextFace{Font: v.fit.face, Px: v.fit.px} }

// title is the event's title, or what stands for one it keeps private or
// never had.
func (v *eventView) title() string {
	switch {
	case v.event.Title != "":
		return v.event.Title
	case v.event.State == EventBusy:
		return Tr("Busy")
	}
	return Tr("Untitled")
}

// lead is where the text starts across: past the bar or the check circle
// that says which calendar it is, whose place it takes.
func (v *eventView) lead(x, lineY, lineH int) int {
	if v.event.Todo == TodoNone {
		return x
	}
	side := min(atScale(eventCheck), lineH)
	v.check = render.Rect{X: x, Y: lineY + (lineH-side)/2, W: side, H: side}
	return x + side + atScale(eventPadX)
}

// saidIn is when the event is as far as w holds it: its start alone where
// its end does not fit.
func (v *eventView) saidIn(tf TextFace, w int) string {
	said := v.deck.timeText(v.when)
	if times, timed := v.when.(EventTimes); timed && tf.Font.Shape(said, tf.Px).Advance() > float64(w) {
		return v.deck.clockText(times.Start)
	}
	return said
}

// fitBlock lays out a timed event: the title over its time and detail
// where they fit, on one line where only one does.
func (v *eventView) fitBlock() {
	title, small := v.titleFace(), v.deck.detailText()
	w, h := v.bounds.W, v.bounds.H
	lineH := title.Font.Shape("lg", title.Px).LineHeight()
	smallH := small.Font.Shape("lg", small.Px).LineHeight()
	padX, padY := atScale(eventPadX), atScale(eventPadY)
	x := atScale(eventBarW) + padX
	said := v.saidIn(small, w-x-padX)
	if h < 2*padY+lineH+smallH {
		y := (h - lineH) / 2
		x = v.lead(x, y, lineH)
		_, used := v.add(title, v.title(), x, y, w-x-padX, false)
		x += used + padX
		room := w - x - padX
		if said = v.saidIn(small, room); float64(room) >= small.Font.Shape(said, small.Px).Advance() {
			v.add(small, said, x, (h-smallH)/2, room, true)
		}
		return
	}
	y := padY
	x = v.lead(x, y, lineH)
	room := w - x - padX
	if room <= 0 {
		return
	}
	keep := smallH
	wrapped := render.WrapText(title.Font, v.title(), float64(room), title.Px)
	fits := max(1, (h-2*padY-keep)/lineH)
	for i, line := range wrapped[:min(len(wrapped), fits)] {
		if i == fits-1 && len(wrapped) > fits {
			line = strings.Join(wrapped[i:], " ")
		}
		v.add(title, line, x, y, room, false)
		y += lineH
	}
	for _, text := range [...]string{said, v.event.Detail} {
		if y+smallH > h-padY+1 {
			return
		}
		step, _ := v.add(small, text, x, y, room, true)
		y += step
	}
}

// fitLine lays out a piece of one line: the title, and for a timed event
// its start where there is room.
func (v *eventView) fitLine() {
	title, small := v.titleFace(), v.deck.detailText()
	w, h := v.bounds.W, v.bounds.H
	lineH := title.Font.Shape("lg", title.Px).LineHeight()
	padX := atScale(eventPadX)
	x := padX
	switch {
	case v.event.Todo != TodoNone:
		x = v.lead(padX, (h-lineH)/2, lineH)
	case v.form == eventDot:
		x = atScale(eventBarW) + atScale(eventDotSize) + atScale(eventBarW)
	case !v.before:
		x += atScale(eventBarW)
	}
	end := w - padX
	if times, timed := v.when.(EventTimes); timed && !v.before {
		said := v.deck.clockText(times.Start)
		shaped := small.Font.Shape(said, small.Px)
		if took := int(shaped.Advance() + 0.999); end-took-padX-x >= atScale(eventTimeRoom) {
			v.lines = append(v.lines, eventLine{shaped, end - took, (h - shaped.LineHeight()) / 2, true})
			end -= took + padX
		}
	}
	v.add(title, v.title(), x, (h-lineH)/2, end-x, false)
}

// fitRow lays out a row: the time in a column of its own, the bar, and
// the title over the detail.
func (v *eventView) fitRow() {
	title, small := v.titleFace(), v.deck.detailText()
	padX, padY := atScale(rowPadX), atScale(rowPadY)
	lineH := title.Font.Shape("lg", title.Px).LineHeight()
	smallH := small.Font.Shape("lg", small.Px).LineHeight()
	v.add(small, v.deck.timeText(v.when), padX, padY+(lineH-smallH)/2, atScale(eventTimeW)-padX, true)
	x := v.lead(v.rowBar()+atScale(eventBarW)+padX, padY, lineH)
	v.add(title, v.title(), x, padY, v.bounds.W-x-padX, false)
	v.add(small, v.event.Detail, x, padY+lineH, v.bounds.W-x-padX, true)
}

// rowBar is where a row's bar stands across.
func (v *eventView) rowBar() int { return atScale(rowPadX) + atScale(eventTimeW) }

// checkHit reports whether p is on the circle that checks the task off,
// grown to the size of a target.
func (v *eventView) checkHit(p Point) bool {
	if v.check.Empty() {
		return false
	}
	target := render.UniformInsets(atScale(eventPadY)).Grow(v.check.Shifted(v.bounds.X, v.bounds.Y))
	return target.Contains(p.X, p.Y)
}

// edgeAt is the edge a drag from p resizes the event by.
func (v *eventView) edgeAt(p Point) (eventEdge, bool) {
	if v.event.Fixed || v.form != eventBlock && v.form != eventBar {
		return 0, false
	}
	r := v.bounds
	from, to, at := r.Y, r.Y+r.H, p.Y
	if v.form == eventBar {
		from, to, at = r.X, r.X+r.W, p.X
	}
	band := min(atScale(dragEdge), (to-from)/4)
	switch {
	case at >= to-band && !v.after:
		return edgeEnd, true
	case at < from+band && !v.before:
		return edgeStart, true
	}
	return 0, false
}

// click selects the event, or checks a task off by its circle.
func (v *eventView) click(p Point) {
	if v.checkHit(p) {
		v.deck.toggle(v.event)
		return
	}
	v.deck.Select(v.event.ID)
}

// doubleClick opens the event, but by a task's circle.
func (v *eventView) doubleClick(p Point) {
	if v.checkHit(p) {
		v.deck.toggle(v.event)
		return
	}
	v.deck.open(v.event.ID)
}

func hoverTitle(v *eventView, other string) string {
	if v == nil || !v.cut {
		return other
	}
	return v.title()
}

func hoverAnchor(v *eventView, other render.Rect) render.Rect {
	if v == nil {
		return other
	}
	return v.Bounds()
}

// lifted marks the piece an event is being dragged away from, which its
// ghost stands for meanwhile.
const lifted = "lifted"

// picked is whether the piece shows its event as selected.
func (v *eventView) picked() bool { return v.HasState(StateSelected) && !v.HasClass(lifted) }

// Paint implements Widget.
func (v *eventView) Paint(cv *render.Canvas) {
	th := Current()
	css := v.style(v)
	ink := eventInkOf(th, v.event.Color, eventLook{v.event.State, v.past, v.picked()})
	radii := v.radii(css)
	if v.overlaid {
		gap := atScale(1)
		cv.RoundedRectCorners(render.UniformInsets(gap).Grow(v.bounds), growCorners(radii, gap), th.Bg)
	}
	fill := ink.fill
	if v.form == eventDot || v.form == eventRow {
		fill, ink = v.bareInk(th, ink)
	}
	if fill != 0 && v.hovered && !v.picked() {
		fill = mix(fill, ink.bar, 0.12)
	}
	fx := pushEffects(cv, css, v.bounds, radii)
	cv = fx.cv
	paintBoxBehind(cv, css, v.bounds, radii, borderOf(css), pickc(0, css, style.PropBackgroundColor, fill))
	if v.form != eventRow && v.form != eventDot {
		v.paintHatch(cv, ink, radii)
		v.paintBar(cv, ink, radii)
	} else {
		v.paintMark(cv, ink)
	}
	v.paintCheck(cv, ink)
	struck := render.Decoration{}
	if v.event.State == EventDeclined || v.event.Todo == TodoDone {
		struck.Lines = render.LineThrough
	}
	for _, l := range v.lines {
		col := pickc(0, css, style.PropColor, ink.title)
		if l.detail {
			col = ink.detail
		}
		x, baseline := v.bounds.X+l.x, v.bounds.Y+l.y+int(l.shaped.Ascent()+0.5)
		l.shaped.Draw(cv, x, baseline, col)
		if !l.detail {
			l.shaped.DrawDecoration(cv, x, baseline, struck, col)
		}
	}
	if v.picked() && v.deck.keyed() {
		cv.RoundedBorder(v.bounds, radii, render.UniformInsets(atScale(eventRing)), th.RingColor())
	}
	paintOutline(cv, css, v.bounds, radii)
	fx.pop()
}

// bareInk is the colours of a piece without a box of its own: the text
// reads on the view, and only the pointer and the selection fill it.
func (v *eventView) bareInk(th *Theme, ink eventInk) (fill render.Color, bare eventInk) {
	if v.picked() {
		return ink.fill, ink
	}
	bare = eventInkOf(th, v.event.Color, eventLook{EventDeclined, v.past, false})
	bare.bar = ink.bar
	if v.event.State == EventConfirmed && !v.past || v.event.State == EventTentative {
		bare.title = flattened(th.Text, bare.fill)
	}
	if v.hovered {
		return th.MutedColor(), bare
	}
	return 0, bare
}

// radii is the rounding of the piece's corners, square where the event
// goes on.
func (v *eventView) radii(css *style.Values) render.Corners {
	r := radiusOr(css, atScale(cssEventRadius))
	if v.before && v.form == eventBar {
		r.TopLeft, r.BottomLeft = 0, 0
	}
	if v.after && v.form == eventBar {
		r.TopRight, r.BottomRight = 0, 0
	}
	return r
}

// cssEventRadius rounds an event where no stylesheet does, at scale 1.
const cssEventRadius = 5

func growCorners(c render.Corners, by int) render.Corners {
	return render.Corners{TopLeft: c.TopLeft + by, TopRight: c.TopRight + by, BottomRight: c.BottomRight + by, BottomLeft: c.BottomLeft + by}
}

// paintHatch stripes a tentative event and outlines it, and outlines a
// declined one, which has no fill.
func (v *eventView) paintHatch(cv *render.Canvas, ink eventInk, radii render.Corners) {
	if v.picked() || v.event.State != EventTentative && v.event.State != EventDeclined {
		return
	}
	line := mix(ink.fill, ink.bar, 0.55)
	if ink.stripe != 0 {
		inner := render.UniformInsets(atScale(2)).Shrink(v.bounds)
		prev := cv.PushClip(inner)
		step, w := atScale(eventHatch), atScale(eventStripe)
		for x := inner.X - inner.H - inner.H%step; x < inner.X+inner.W; x += step {
			cv.Line(x, inner.Y+inner.H, x+inner.H, inner.Y, w, ink.stripe)
		}
		cv.PopClip(prev)
	}
	cv.RoundedBorder(v.bounds, radii, render.UniformInsets(atScale(1)), line)
}

// paintBar paints the leading edge in the calendar's colour.
func (v *eventView) paintBar(cv *render.Canvas, ink eventInk, radii render.Corners) {
	if v.before && v.form == eventBar || v.picked() {
		return
	}
	prev := cv.PushClip(render.Rect{X: v.bounds.X, Y: v.bounds.Y, W: atScale(eventBarW), H: v.bounds.H})
	cv.RoundedRectCorners(v.bounds, radii, ink.bar)
	cv.PopClip(prev)
}

// paintMark paints what stands for the bar where the event has no box: a
// row's bar, and a line's dot, a ring for a tentative event.
func (v *eventView) paintMark(cv *render.Canvas, ink eventInk) {
	r := render.Rect{X: v.bounds.X + v.rowBar(), Y: v.bounds.Y + atScale(rowPadY), W: atScale(eventBarW), H: v.bounds.H - 2*atScale(rowPadY)}
	if v.form == eventDot {
		if v.event.Todo != TodoNone {
			return
		}
		side := atScale(eventDotSize)
		r = render.Rect{X: v.bounds.X + atScale(eventBarW), Y: v.bounds.Y + (v.bounds.H-side)/2, W: side, H: side}
	}
	round := render.UniformCorners(min(r.W, r.H) / 2)
	if v.event.State == EventTentative || v.event.State == EventDeclined {
		cv.RoundedBorder(r, round, render.UniformInsets(max(1, atScale(3)/2)), ink.bar)
		return
	}
	cv.RoundedRectCorners(r, round, ink.bar)
}

// paintCheck paints the circle a task is checked off by.
func (v *eventView) paintCheck(cv *render.Canvas, ink eventInk) {
	if v.check.Empty() {
		return
	}
	r := v.check.Shifted(v.bounds.X, v.bounds.Y)
	round := render.UniformCorners(r.W / 2)
	if v.event.Todo == TodoOpen {
		cv.RoundedBorder(r, round, render.UniformInsets(max(1, atScale(3)/2)), ink.bar)
		return
	}
	cv.RoundedRectCorners(r, round, ink.bar)
	strokeCheck(cv, r.X+r.W/2, r.Y+r.H/2, r.W/4, bestOn([2]render.Color{ink.bar, ink.bar}))
}

// ownInk reaches past the box by the gap an inset event keeps from the
// ones below it.
func (v *eventView) ownInk() (Widget, render.Insets, bool) {
	return v, render.UniformInsets(atScale(1)), true
}

func (v *eventView) clipsInk() bool { return false }

// HitTest implements Widget: the view the event stands in takes the
// pointer for it.
func (*eventView) HitTest(Point) Widget { return nil }

func (v *eventView) elementName() (Widget, string) { return v, "event" }

// Role implements Roleer: a task reads as a check box.
func (v *eventView) Role() Role {
	if v.event.Todo != TodoNone {
		return RoleCheckBox
	}
	return RoleListItem
}

func (v *eventView) a11yName() string { return v.title() }

// a11yDescription says when the event is, its detail and its state.
func (v *eventView) a11yDescription() string {
	out := v.deck.spokenTime(v.when)
	if v.event.Detail != "" {
		out += ", " + v.event.Detail
	}
	switch v.event.State {
	case EventTentative:
		out += ", " + Tr("tentative")
	case EventDeclined:
		out += ", " + Tr("declined")
	case EventBusy:
		out += ", " + Tr("busy")
	}
	return out
}

func (v *eventView) a11yContent(st A11yState) A11yState {
	st.Selected = v.HasState(StateSelected)
	st.Checked = v.event.Todo == TodoDone
	return st
}

// AccessibleActivate implements AccessibleActivator: it checks a task off
// and opens anything else.
func (v *eventView) AccessibleActivate() {
	v.deck.Select(v.event.ID)
	if v.event.Todo != TodoNone {
		v.deck.toggle(v.event)
		return
	}
	v.deck.open(v.event.ID)
}

// eventDeck is what the event views have in common: the model, how it is
// read, the selected event, and the intents on it. A view embeds it.
type eventDeck struct {
	EventIntents
	model EventModel
	names EventNames
	zone  *time.Location
	now   func() time.Time
	text  TextFace

	selected EventID
	host     deckHost

	tick anim.Timer
	// shown is the time the view shows as now.
	shown time.Time
}

// deckHost is the view a deck belongs to.
type deckHost interface {
	Widget
	anim.Owner
	// pieces are the pieces on show, in reading order.
	pieces() []*eventView
	// loaded are the events of the days on show, in reading order.
	loaded() []Event
	// revealEvent brings an event of loaded into view.
	revealEvent(e Event)
	// reload asks the model again.
	reload()
	// showNow shows the time it is now.
	showNow()
	Invalidate()
}

// EventSource is what an event view reads by: the events, the zone whose
// days and clock it shows, and the clock that says what time it is.
type EventSource struct {
	Model EventModel
	Zone  *time.Location
	Now   func() time.Time
}

func (d *eventDeck) init(caller string, tf TextFace, src EventSource, host deckHost) {
	switch {
	case src.Model == nil:
		panic(caller + ": no event model")
	case src.Zone == nil:
		panic(caller + ": no time zone")
	case src.Now == nil:
		panic(caller + ": no clock")
	}
	tf.Font = requireFace(caller, tf.Font)
	d.model, d.zone, d.now, d.text, d.names, d.host = src.Model, src.Zone, src.Now, tf, EventCatalog{}, host
	d.shown = d.now()
	d.tick.Bind(host, d.ticked)
}

func (d *eventDeck) detailText() TextFace {
	return TextFace{Font: d.text.Font, Px: d.text.Px * eventSmall}
}

// SetNames swaps how weekdays, dates and times are written; nil restores
// EventCatalog.
func (d *eventDeck) SetNames(names EventNames) {
	if names == nil {
		names = EventCatalog{}
	}
	d.names = names
	d.host.reload()
}

// SetZone shows the days and the clock of zone.
func (d *eventDeck) SetZone(zone *time.Location) {
	if zone == nil {
		panic("widget: an event view without a time zone")
	}
	d.zone = zone
	d.host.reload()
}

// Refresh asks the model for its events again: some were added, removed
// or changed. The selection stays with an event still there.
func (d *eventDeck) Refresh() { d.host.reload() }

// Selected is the selected event, empty for none.
func (d *eventDeck) Selected() EventID { return d.selected }

// Select selects an event, none for an empty id, bringing it into view.
func (d *eventDeck) Select(id EventID) {
	if id == d.selected {
		return
	}
	d.selected = id
	for _, v := range d.host.pieces() {
		v.SetState(StateSelected, d.isSelected(v.event.ID))
	}
	MarkA11yChanged()
	if e, ok := d.find(id); ok {
		d.host.revealEvent(e)
	}
	if d.OnSelect != nil {
		d.OnSelect(id)
	}
}

// EventBounds is where the event's first piece on show is, in the tree's
// coordinates: what a popover about it points at.
func (d *eventDeck) EventBounds(id EventID) (render.Rect, bool) {
	for _, v := range d.host.pieces() {
		if v.event.ID == id {
			return v.Bounds(), true
		}
	}
	return render.Rect{}, false
}

// keepSelected drops a selection the events loaded no longer have.
func (d *eventDeck) keepSelected() {
	if _, ok := d.find(d.selected); !ok {
		d.selected = ""
	}
}

func (d *eventDeck) isSelected(id EventID) bool { return id != "" && id == d.selected }

// syncTick keeps the time that is now on show while the view is.
func (d *eventDeck) syncTick() {
	if !d.tick.Pending() {
		d.tick.Restart(untilNextMinute(d.now()))
	}
}

func untilNextMinute(t time.Time) time.Duration {
	return t.Truncate(time.Minute).Add(time.Minute).Sub(t)
}

func (d *eventDeck) ticked() {
	if !onScreen(d.host) {
		nodeOf(d.host).parkUnseen()
		return
	}
	d.resumeSeen()
}

func (d *eventDeck) resumeSeen() {
	d.host.showNow()
	d.syncTick()
}

// passNow takes the time it is for now, and the events over by then for
// past, and reports whether another day began.
func (d *eventDeck) passNow() bool {
	was := d.shownDay()
	d.shown = d.now()
	for _, v := range d.host.pieces() {
		v.agePast()
	}
	return d.shownDay() != was
}

// shownDay is the day shown as today.
func (d *eventDeck) shownDay() Date { return DateOf(d.shown.In(d.zone)) }

func (d *eventDeck) isPast(e Event) bool {
	if e.Todo == TodoOpen {
		return false
	}
	switch w := e.When.(type) {
	case EventTimes:
		return !maxTime(w.Start, w.End).After(d.shown)
	case EventDays:
		return w.Last.Before(d.shownDay())
	}
	return false
}

func (d *eventDeck) find(id EventID) (Event, bool) {
	events := d.host.loaded()
	i := slices.IndexFunc(events, func(e Event) bool { return e.ID == id })
	if id == "" || i < 0 {
		return Event{}, false
	}
	return events[i], true
}

// load is the model's events of the days first to last, in reading order;
// a selection none of them holds is dropped.
func (d *eventDeck) load(first, last Date) []Event {
	events := d.model.Events(first, last)
	within := dateSpan{first, last}
	events = slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return !eventDays(e.When, d.zone).meets(within) })
	slices.SortFunc(events, func(a, b Event) int { return compareEvents(a, b, d.zone) })
	return events
}

// keyed reports whether the keyboard acts on the view and its focus
// shows.
func (d *eventDeck) keyed() bool {
	n := nodeOf(d.host)
	return n != nil && n.focused && n.focusVisible
}

func (d *eventDeck) clockText(t time.Time) string {
	t = t.In(d.zone)
	return d.names.FormatTime(t.Hour(), t.Minute())
}

// timeText writes when an event is, as short as it can be: its start and
// end, the days it takes, or that it takes the day.
func (d *eventDeck) timeText(when EventWhen) string {
	w, timed := when.(EventTimes)
	if !timed {
		return Tr("All day")
	}
	if !w.End.After(w.Start) {
		return d.clockText(w.Start)
	}
	return d.clockText(w.Start) + " – " + d.clockText(w.End)
}

// spokenTime writes when an event is in full, for assistive technology.
func (d *eventDeck) spokenTime(when EventWhen) string {
	days := eventDays(when, d.zone)
	out := d.longDate(days.first)
	if days.last != days.first {
		out += " – " + d.longDate(days.last)
	}
	return out + ", " + d.timeText(when)
}

func (d *eventDeck) longDate(day Date) string {
	return d.names.LongWeekdayName(day.Weekday()) + ", " + d.names.FormatDate(day)
}

func (d *eventDeck) monthTitle(day Date) string {
	return d.names.MonthName(day.Month) + " " + strconv.Itoa(day.Year)
}

func (d *eventDeck) open(id EventID) {
	if d.OnOpen != nil {
		d.OnOpen(id)
	}
}

func (d *eventDeck) toggle(e Event) {
	if e.Todo != TodoNone && d.OnToggle != nil {
		d.OnToggle(e.ID)
	}
}

func (d *eventDeck) create(when EventWhen) {
	if d.OnCreate != nil {
		d.OnCreate(when)
	}
}

// moveEvent applies a move, or a copy, that changes when e is.
func (d *eventDeck) moveEvent(e Event, when EventWhen, copies bool) {
	apply := d.OnMove
	if copies {
		apply = d.OnCopy
	}
	if apply != nil && !sameTime(e.When, when) {
		apply(e.ID, when)
	}
}

func (d *eventDeck) resizeEvent(e Event, when EventWhen) {
	if d.OnResize != nil && !sameTime(e.When, when) {
		d.OnResize(e.ID, when)
	}
}

func sameTime(a, b EventWhen) bool {
	ta, aTimed := a.(EventTimes)
	tb, bTimed := b.(EventTimes)
	if aTimed && bTimed {
		return ta.Start.Equal(tb.Start) && ta.End.Equal(tb.End)
	}
	return a == b
}

// selectedKey acts on the selected event for a key every event view has
// alike, reporting whether it took it.
func (d *eventDeck) selectedKey(a KeyAction) bool {
	e, ok := d.find(d.selected)
	if !ok {
		return false
	}
	switch {
	case a == KeyEnter:
		d.open(e.ID)
	case a == KeySpace && e.Todo != TodoNone:
		d.toggle(e)
	case a == KeySpace:
		d.open(e.ID)
	case a == KeyDelete || a == KeyBackspace:
		if !e.Fixed && d.OnDelete != nil {
			d.OnDelete(e.ID)
		}
	default:
		return false
	}
	return true
}

// walkEvent selects the event step after the selected one in reading
// order, or from none the nearest to at, and reports whether there was
// one.
func (d *eventDeck) walkEvent(step int, at EventWhen) bool {
	events := d.host.loaded()
	i := slices.IndexFunc(events, func(e Event) bool { return d.isSelected(e.ID) })
	switch {
	case i >= 0:
		i += step
	default:
		from := Event{When: at}
		i = slices.IndexFunc(events, func(e Event) bool { return compareEvents(from, e, d.zone) <= 0 })
		if i < 0 {
			i = len(events)
		}
		if step < 0 {
			i--
		}
	}
	if i < 0 || i >= len(events) {
		return false
	}
	d.Select(events[i].ID)
	return true
}

// accessibleFocus is the selected event's piece, else the view.
func (d *eventDeck) accessibleFocus() Widget {
	for _, v := range d.host.pieces() {
		if d.isSelected(v.event.ID) {
			return v
		}
	}
	return d.host
}
