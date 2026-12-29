package widget

import (
	"cmp"
	"slices"
	"time"
)

const (
	hourMinutes = 60
	dayMinutes  = 24 * hourMinutes
	weekDays    = 7
)

// dayStart is the first instant of d in zone: midnight, or where a clock
// change skips it the instant after the gap, and where one repeats it the
// first of the two.
func dayStart(d Date, zone *time.Location) time.Time {
	noon := time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, zone)
	changed, next := noon.ZoneBounds()
	switch DateOf(noon).Compare(d) {
	case 1:
		return changed
	case -1:
		return next
	}
	midnight := noon.Add(-12 * time.Hour)
	if changed.IsZero() || midnight.After(changed) {
		return midnight
	}
	_, offset := changed.Add(-time.Nanosecond).Zone()
	before := d.Time().Add(-time.Duration(offset) * time.Second).In(zone)
	if before.Before(changed) {
		return before
	}
	return changed
}

// instantAt is the instant the clock in zone shows minute minutes past
// midnight on d, any number of days over it: the first of two where the
// clock repeats, the end of the gap where it skips.
func instantAt(d Date, minute int, zone *time.Location) time.Time {
	days := floorDiv(minute, dayMinutes)
	d, minute = d.AddDays(days), minute-days*dayMinutes
	if minute == 0 {
		return dayStart(d, zone)
	}
	at := time.Date(d.Year, d.Month, d.Day, 0, minute, 0, 0, zone)
	changed, next := at.ZoneBounds()
	switch got := (slotTime{DateOf(at), clockMinute(at)}); {
	case got.before(slotTime{d, minute}):
		return next
	case got != slotTime{d, minute}:
		return changed
	}
	if !changed.IsZero() {
		_, was := changed.Add(-time.Nanosecond).Zone()
		_, is := at.Zone()
		if first := at.Add(time.Duration(is-was) * time.Second); first.Before(changed) {
			return first
		}
	}
	return at
}

func clockMinute(t time.Time) int { return t.Hour()*hourMinutes + t.Minute() }

// daysBetween is how many days b is after a.
func daysBetween(a, b Date) int { return int(b.Time().Sub(a.Time()) / (24 * time.Hour)) }

// dateSpan is a run of days, both ends part of it.
type dateSpan struct{ first, last Date }

func (s dateSpan) meets(o dateSpan) bool { return !o.last.Before(s.first) && !s.last.Before(o.first) }

// within is the days of s that are of o too, which it meets.
func (s dateSpan) within(o dateSpan) dateSpan {
	return dateSpan{maxDate(s.first, o.first), minDate(s.last, o.last)}
}

// eventDays is the days when covers in zone. A span ending at midnight
// does not reach the day beginning there.
func eventDays(when EventWhen, zone *time.Location) dateSpan {
	switch w := when.(type) {
	case EventDays:
		return dateSpan{w.First, maxDate(w.First, w.Last)}
	case EventTimes:
		start := w.Start.In(zone)
		end := start
		if w.End.After(start) {
			end = w.End.Add(-time.Nanosecond).In(zone)
		}
		return dateSpan{DateOf(start), DateOf(end)}
	}
	panic("widget: event without a time")
}

func maxDate(a, b Date) Date {
	if a.Before(b) {
		return b
	}
	return a
}

func minDate(a, b Date) Date {
	if b.Before(a) {
		return b
	}
	return a
}

// fillsDays reports whether an event belongs in the all-day lane: one of
// whole days, or one that lasts a day or more.
func fillsDays(when EventWhen) bool {
	w, timed := when.(EventTimes)
	return !timed || w.End.Sub(w.Start) >= 24*time.Hour
}

// clockSpan is a span of one day's clock, in minutes past midnight.
type clockSpan struct{ from, to int }

// clockSpanOn is the part of w the clock of day d shows in zone, false
// when it does not reach d. An hour the clock repeats is one place in the
// day, so a span ending on it earlier than it began shows its length.
func clockSpanOn(w EventTimes, d Date, zone *time.Location) (clockSpan, bool) {
	start, end := dayStart(d, zone), dayStart(d.AddDays(1), zone)
	last := maxTime(w.End, w.Start)
	if !w.Start.Before(end) || last.Before(start) || last.Equal(start) && w.Start.Before(start) {
		return clockSpan{}, false
	}
	s := clockSpan{0, dayMinutes}
	if w.Start.After(start) {
		s.from = clockMinute(w.Start.In(zone))
	}
	if last.Before(end) {
		s.to = clockMinute(last.In(zone))
	}
	if s.to < s.from {
		s.to = min(dayMinutes, s.from+int(last.Sub(w.Start)/time.Minute))
	}
	return s, true
}

func maxTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return b
	}
	return a
}

// columnPlace is where an event stands among those it overlaps: its
// column, how many it is wide, and of how many.
type columnPlace struct{ col, span, of int }

// packColumns places spans, ordered by compareSpans, beside those they
// overlap: each in the first column free where it starts, grown over the
// columns to its right that stay free as long as it lasts.
func packColumns(spans []clockSpan) []columnPlace {
	places := make([]columnPlace, len(spans))
	var ends []int
	first, reach := 0, 0
	settle := func(to int) {
		for i := first; i < to; i++ {
			places[i].of = len(ends)
			places[i].span = freeColumns(spans[first:to], places[first:to], i-first, len(ends))
		}
	}
	for i, s := range spans {
		if s.from >= reach {
			settle(i)
			first, ends = i, ends[:0]
		}
		col := slices.IndexFunc(ends, func(end int) bool { return end <= s.from })
		if col < 0 {
			col, ends = len(ends), append(ends, 0)
		}
		ends[col] = s.to
		places[i].col = col
		reach = max(reach, s.to)
	}
	settle(len(spans))
	return places
}

func freeColumns(spans []clockSpan, places []columnPlace, i, of int) int {
	limit := of
	for j, s := range spans {
		if places[j].col > places[i].col && s.from < spans[i].to && spans[i].from < s.to {
			limit = min(limit, places[j].col)
		}
	}
	return limit - places[i].col
}

// compareSpans orders spans the way they pack: by start, the longer
// first.
func compareSpans(a, b clockSpan) int {
	return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(b.to, a.to))
}

// horizontal is a stretch across a day's column, from its left edge.
type horizontal struct{ x, w int }

// across is where the place stands in a column width wide: a share of it
// while every share is least or wider, else inset over the ones before it
// by at most step, reaching to the right edge.
func (p columnPlace) across(width, least, step int) horizontal {
	if share := width / p.of; share >= least || p.of == 1 {
		x := p.col * width / p.of
		return horizontal{x, (p.col+p.span)*width/p.of - x}
	}
	step = min(step, max(0, width-least)/(p.of-1))
	return horizontal{p.col * step, width - p.col*step}
}

// calendarFirst and calendarLast bound the views that scroll without end:
// far past any calendar.
var (
	calendarFirst = Date{1900, time.January, 1}
	calendarLast  = Date{2199, time.December, 31}
)

// inCalendar is the day nearest to day the views reach.
func inCalendar(day Date) Date { return minDate(maxDate(day, calendarFirst), calendarLast) }

// packRows places day spans, ordered by compareDates, in rows: each in
// the first free for all of its days.
func packRows(spans []dateSpan) []int {
	rows := make([]int, len(spans))
	var ends []Date
	for i, s := range spans {
		row := slices.IndexFunc(ends, func(end Date) bool { return end.Before(s.first) })
		if row < 0 {
			row, ends = len(ends), append(ends, Date{})
		}
		ends[row] = s.last
		rows[i] = row
	}
	return rows
}

// compareDates orders day spans the way they pack: by first day, the
// longer first.
func compareDates(a, b dateSpan) int {
	return cmp.Or(a.first.Compare(b.first), b.last.Compare(a.last))
}

// shownRun is a run of the days of span at in a list of them, shown in row.
type shownRun struct {
	at   int
	days dateSpan
	row  int
}

// foldRows says what of spans, in the rows packRows gave them, shows in
// room rows over days days from first on, in order, and how many each day
// leaves out. A day leaving out more than one gives its last row to saying
// so; the only one a day has no row for takes that row there itself.
func foldRows(spans []dateSpan, rows []int, first Date, days, room int) (shown []shownRun, more []int) {
	more = make([]int, days)
	daysOf := func(s dateSpan) (from, to int) {
		return max(0, daysBetween(first, s.first)), min(days-1, daysBetween(first, s.last))
	}
	crowded := make([]bool, days)
	for i, s := range spans {
		for from, to := daysOf(s); rows[i] >= room && from <= to; from++ {
			crowded[from] = true
		}
	}
	whole := make([]bool, len(spans))
	for i, s := range spans {
		from, to := daysOf(s)
		whole[i] = rows[i] < room && (rows[i] < room-1 || !slices.Contains(crowded[from:to+1], true))
		for ; !whole[i] && from <= to; from++ {
			more[from]++
		}
	}
	for i, s := range spans {
		if whole[i] {
			shown = append(shown, shownRun{i, s, rows[i]})
			continue
		}
		open := false
		for from, to := daysOf(s); room > 0 && from <= to; from++ {
			day := first.AddDays(from)
			switch {
			case more[from] > 1:
				open = false
			case open:
				shown[len(shown)-1].days.last = day
			default:
				open = true
				shown = append(shown, shownRun{i, dateSpan{day, day}, room - 1})
			}
		}
	}
	for day, n := range more {
		if n == 1 && room > 0 {
			more[day] = 0
		}
	}
	return shown, more
}

// snapNear, snapDown and snapUp are v on a multiple of step: the nearest,
// the one at or before, and the one at or after it.
func snapNear(v, step int) int { return snapDown(v+step/2, step) }
func snapDown(v, step int) int { return floorDiv(v, step) * step }
func snapUp(v, step int) int   { return -snapDown(-v, step) }

// slotTime is a place in a view of days: minute minutes past midnight on
// a day.
type slotTime struct {
	day    Date
	minute int
}

func (s slotTime) in(zone *time.Location) time.Time { return instantAt(s.day, s.minute, zone) }

func (s slotTime) before(o slotTime) bool {
	return cmp.Or(s.day.Compare(o.day), cmp.Compare(s.minute, o.minute)) < 0
}

func slotOf(t time.Time, zone *time.Location) slotTime {
	t = t.In(zone)
	return slotTime{DateOf(t), clockMinute(t)}
}

// movedTo is w starting at to, lasting as long as it did.
func movedTo(w EventTimes, to slotTime, zone *time.Location) EventTimes {
	start := to.in(zone)
	return EventTimes{start, start.Add(w.End.Sub(w.Start))}
}

// movedDays is when moved by days, at the same time of day in zone.
func movedDays(when EventWhen, days int, zone *time.Location) EventWhen {
	switch w := when.(type) {
	case EventDays:
		return EventDays{w.First.AddDays(days), w.Last.AddDays(days)}
	case EventTimes:
		at := slotOf(w.Start, zone)
		return movedTo(w, slotTime{at.day.AddDays(days), at.minute}, zone)
	}
	panic("widget: event without a time")
}

// spanning is the times between two places of a drag, in either order,
// at least step apart.
func spanning(a, b slotTime, step int, zone *time.Location) EventTimes {
	if b.before(a) {
		a, b = b, a
	}
	if a == b {
		b.minute += step
	}
	return EventTimes{a.in(zone), b.in(zone)}
}

// eventEdge is an end of an event a drag resizes it by.
type eventEdge uint8

const (
	edgeStart eventEdge = iota
	edgeEnd
)

// resizedTo is w with edge at to, kept step or more from the other.
func resizedTo(w EventTimes, edge eventEdge, to slotTime, step int, zone *time.Location) EventTimes {
	at, least := to.in(zone), time.Duration(step)*time.Minute
	if edge == edgeStart {
		if latest := w.End.Add(-least); at.After(latest) {
			at = latest
		}
		return EventTimes{at, w.End}
	}
	return EventTimes{w.Start, maxTime(at, w.Start.Add(least))}
}

// resizedDays is when with edge on day, kept a day long or more; a timed
// span keeps its times of day.
func resizedDays(when EventWhen, edge eventEdge, day Date, zone *time.Location) EventWhen {
	switch w := when.(type) {
	case EventDays:
		if edge == edgeStart {
			return EventDays{minDate(day, w.Last), w.Last}
		}
		return EventDays{w.First, maxDate(day, w.First)}
	case EventTimes:
		days := eventDays(w, zone)
		if edge == edgeStart {
			at := slotOf(w.Start, zone)
			at.day = minDate(day, days.last.AddDays(-1))
			return EventTimes{at.in(zone), w.End}
		}
		at := slotOf(w.End, zone)
		at.day = at.day.AddDays(daysBetween(days.last, maxDate(day, days.first.AddDays(1))))
		return EventTimes{w.Start, at.in(zone)}
	}
	panic("widget: event without a time")
}

// compareEvents orders events as they are read: by day, whole days
// before times, then by start, the longer first, and by title and ID so
// that the order never varies.
func compareEvents(a, b Event, zone *time.Location) int {
	da, db := eventDays(a.When, zone), eventDays(b.When, zone)
	if c := da.first.Compare(db.first); c != 0 {
		return c
	}
	wa, ta := a.When.(EventTimes)
	wb, tb := b.When.(EventTimes)
	c := 0
	switch {
	case ta && tb:
		c = cmp.Or(wa.Start.Compare(wb.Start), wb.End.Compare(wa.End))
	case ta:
		return 1
	case tb:
		return -1
	default:
		c = db.last.Compare(da.last)
	}
	return cmp.Or(c, cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
}
