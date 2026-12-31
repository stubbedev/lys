package widget

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/render"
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

// box is where the line's text stands, from its piece's corner.
func (l eventLine) box() render.Rect {
	return render.Rect{X: l.x, Y: l.y, W: int(l.shaped.Advance() + 0.999), H: l.shaped.LineHeight()}
}

// eventPiece names one of the pieces an event shows as: its days in the
// lane or a month's week, or its part of one day.
type eventPiece struct {
	id   EventID
	day  Date
	form eventForm
	// folded is whether it stands in for part of its event in the folded
	// lane alone.
	folded bool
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
	// said is the writing (eventDeck.said) its text is in.
	said uint64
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
	// alert is the mark of an event something is wrong with, likewise.
	alert render.Rect
	// under paints what crosses the piece over its box and under its
	// text, nil for nothing.
	under func(cv *render.Canvas, v *eventView)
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
	same := form == v.form && v.said == v.deck.said && v.event.same(e) && sameTime(v.when, e.When)
	v.event, v.form, v.when, v.said = e, form, e.When, v.deck.said
	v.agePast()
	v.SetClass("tentative", e.State == EventTentative)
	v.SetClass("declined", e.State == EventDeclined)
	v.SetClass("busy", e.State == EventBusy)
	v.SetClass("done", e.Todo == TodoDone)
	v.SetState(StateSelected, v.deck.isSelected(e.ID))
	if same {
		return
	}
	v.fit = eventFit{}
	MarkA11yChanged()
	v.InvalidateLayout()
}

// goesOn tells the view it is the event's piece of days, whether the event
// goes on around them.
func (v *eventView) goesOn(days dateSpan, zone *time.Location) {
	all := eventDays(v.event.When, zone)
	before, after := all.first.Before(days.first), days.last.Before(all.last)
	if before == v.before && after == v.after {
		return
	}
	v.before, v.after, v.fit = before, after, eventFit{}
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
	v.check, v.alert = render.Rect{}, render.Rect{}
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
// that says which calendar it is, whose place it takes, and past the mark of
// what is wrong.
func (v *eventView) lead(x, lineY, lineH int) int {
	x = v.leadCheck(x, lineY, lineH)
	if v.event.Alert == "" {
		return x
	}
	v.alert = markAt(x, lineY, lineH)
	return x + v.alert.W + atScale(eventPadX)
}

func (v *eventView) leadCheck(x, lineY, lineH int) int {
	if v.event.Todo == TodoNone {
		return x
	}
	v.check = markAt(x, lineY, lineH)
	return x + v.check.W + atScale(eventPadX)
}

// markAt is a mark in the middle of a line.
func markAt(x, lineY, lineH int) render.Rect {
	side := min(atScale(eventCheck), lineH)
	return render.Rect{X: x, Y: lineY + (lineH-side)/2, W: side, H: side}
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
	if v.event.Alert != "" && h >= 2*padY+2*lineH+smallH {
		x = v.leadCheck(x, y, lineH)
		h -= lineH
		defer func() { v.alert = markAt(x, y, lineH) }()
	} else {
		x = v.lead(x, y, lineH)
	}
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
	case v.form == eventDot:
		x = atScale(eventBarW) + atScale(eventDotSize) + atScale(eventBarW)
	case !v.before:
		x += atScale(eventBarW)
	}
	x = v.lead(x, (h-lineH)/2, lineH)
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

// hoverOn moves the pointer from the piece held to v, none for nil.
func hoverOn(held **eventView, v *eventView) {
	if v == *held {
		return
	}
	if *held != nil {
		(*held).setHovered(false)
	}
	*held = v
	if v != nil {
		v.setHovered(true)
	}
}

func hoverTitle(v *eventView, other string) string {
	switch {
	case v == nil:
		return other
	case v.cut && v.event.Alert != "":
		return v.title() + ": " + v.event.Alert
	case v.event.Alert != "":
		return v.event.Alert
	case v.cut:
		return v.title()
	}
	return other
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
	ink := eventInkOf(th, v.deck.ground(), v.event.Color, eventLook{v.event.State, v.past, v.picked()})
	radii := v.radii(css)
	if v.overlaid {
		gap := atScale(1)
		cv.RoundedRectCorners(render.UniformInsets(gap).Grow(v.bounds), growCorners(radii, gap), v.deck.ground())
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
	if v.under != nil {
		v.under(cv, v)
	}
	v.paintCheck(cv, ink)
	v.paintAlert(cv, th)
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

// paintAroundText fills line, which crosses the piece, with col, clear of
// its text and its check circle.
func (v *eventView) paintAroundText(cv *render.Canvas, line render.Rect, col render.Color) {
	pad, from, end := atScale(eventBarW), line.X, line.X+line.W
	stop := func(at render.Rect) {
		at = at.Shifted(v.bounds.X, v.bounds.Y)
		if at.Empty() || at.Y >= line.Y+line.H || line.Y >= at.Y+at.H {
			return
		}
		cv.FillRect(render.Rect{X: from, Y: line.Y, W: max(0, at.X-pad-from), H: line.H}, col)
		from = max(from, at.X+at.W+pad)
	}
	stop(v.check)
	stop(v.alert)
	for _, l := range v.lines {
		stop(l.box())
	}
	cv.FillRect(render.Rect{X: from, Y: line.Y, W: max(0, end-from), H: line.H}, col)
}

// bareInk is the colours of a piece without a box of its own: the text
// reads on the view, and only the pointer and the selection fill it, a
// row's as wide as the view no louder than an event of the grid.
func (v *eventView) bareInk(th *Theme, ink eventInk) (fill render.Color, bare eventInk) {
	switch {
	case v.picked() && v.form == eventRow:
		soft := eventInkOf(th, v.deck.ground(), v.event.Color, eventLook{past: v.past})
		return soft.fill, soft
	case v.picked():
		return ink.fill, ink
	}
	bare = eventInkOf(th, v.deck.ground(), v.event.Color, eventLook{EventDeclined, v.past, false})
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
	strokeCheck(cv, r.X+r.W/2, r.Y+r.H/2, r.W/4, bestOn(ink.bar))
}

// paintAlert paints the mark of an event something is wrong with, an
// exclamation mark that stands out of any calendar's colour.
func (v *eventView) paintAlert(cv *render.Canvas, th *Theme) {
	if v.alert.Empty() {
		return
	}
	r := v.alert.Shifted(v.bounds.X, v.bounds.Y)
	round, fill := render.UniformCorners(r.W/2), th.ErrorColor()
	ink := bestOn(fill)
	cv.RoundedRectCorners(r, round, fill)
	cv.RoundedBorder(r, round, render.UniformInsets(max(1, atScale(1))), ink)
	w := max(2, r.W/7)
	x, stem := r.X+(r.W-w)/2, r.H*3/10
	cv.FillRect(render.Rect{X: x, Y: r.Y + r.H/4, W: w, H: stem}, ink)
	cv.FillRect(render.Rect{X: x, Y: r.Y + r.H/4 + stem + max(1, w/2), W: w, H: w}, ink)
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
	if v.event.Alert != "" {
		out += ", " + v.event.Alert
	}
	return out
}

func (v *eventView) a11yContent(st A11yState) A11yState {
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
