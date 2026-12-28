package ical

import (
	"math"
	"math/bits"
	"slices"
	"time"
)

// bitset is a set of small numbers.
type bitset uint64

func bitsOf[T ~int](list []T) bitset {
	var out bitset
	for _, i := range list {
		if i >= 0 {
			out |= 1 << i
		}
	}
	return out
}

func (b bitset) has(i int) bool { return b>>i&1 != 0 }

// from is the set's first number of at least i, -1 for none.
func (b bitset) from(i int) int {
	if i > 63 || b>>i == 0 {
		return -1
	}
	return i + bits.TrailingZeros64(uint64(b>>i))
}

func (b bitset) list() []int {
	out := make([]int, 0, bits.OnesCount64(uint64(b)))
	for i := b.from(0); i >= 0; i = b.from(i + 1) {
		out = append(out, i)
	}
	return out
}

// plan is a rule from its start, made ready to walk: which days it takes, by
// the lists that leave days out, and at which times of each. All its times are
// what a clock in the start's zone shows.
type plan struct {
	every    Frequency
	interval int64
	start    int64
	zone     *time.Location
	count    int
	// ended is when the rule's end is past.
	ended int64

	months             bitset
	monthDays, fromEnd bitset
	weekdays           bitset
	numbered           []WeekdayNum
	numberedInYear     bool
	yearDays, weekNos  []int
	weekStart          time.Weekday
	// hours, mins and secs leave out periods of a day's part, and atHours,
	// atMinutes and atSeconds are the times of a longer one.
	hours, mins, secs             bitset
	atHours, atMinutes, atSeconds []int
	positions                     []int
	// perPeriod is how many times every period but the first has, 0 for not
	// known.
	perPeriod int
	// barren is a rule of a day or less whose places are none it has.
	barren bool
	// unit is how many seconds a period of a day or less is, and unitsADay how
	// many of it a day has.
	unit, unitsADay int64
}

const never = math.MaxInt64

// newPlan is r from start, a rule that check passes.
func newPlan(r Rule, start Moment) *plan {
	wall := start.wall()
	first := time.Unix(wall, 0).UTC()
	if limits := r.limits() & (limitDay | limitMonthDay | limitYearDay | limitWeekNo); limits == 0 {
		switch r.Every {
		case Yearly:
			if len(r.ByMonth) == 0 {
				r.ByMonth = []time.Month{first.Month()}
			}
			r.ByMonthDay = []int{first.Day()}
		case Monthly:
			r.ByMonthDay = []int{first.Day()}
		case Weekly:
			r.ByDay = []WeekdayNum{{Day: first.Weekday()}}
		}
	} else if limits == limitWeekNo {
		r.ByDay = []WeekdayNum{{Day: first.Weekday()}}
	}
	p := &plan{
		every: r.Every, interval: int64(r.Interval), start: wall, zone: start.Time.Location(), count: r.Count, ended: never,
		months: bitsOf(r.ByMonth), monthDays: bitsOf(r.ByMonthDay),
		yearDays: r.ByYearDay, weekNos: r.ByWeekNo, weekStart: r.WeekStart, positions: r.BySetPos,
		numberedInYear: r.Every == Yearly && len(r.ByMonth) == 0,
		hours:          bitsOf(r.ByHour), mins: bitsOf(r.ByMinute),
		secs: bitsOf(r.BySecond),
	}
	const leapSecond = 60
	if p.secs.has(leapSecond) {
		p.secs = p.secs&^(1<<leapSecond) | 1<<(leapSecond-1)
	}
	for _, d := range r.ByMonthDay {
		if d < 0 {
			p.fromEnd |= 1 << -d
		}
	}
	for _, d := range r.ByDay {
		if d.Nth == 0 {
			p.weekdays |= 1 << d.Day
		} else if !slices.Contains(p.numbered, d) {
			p.numbered = append(p.numbered, d)
		}
	}
	p.atHours, p.atMinutes, p.atSeconds = p.hours.list(), p.mins.list(), p.secs.list()
	// The clock's parts a period is shorter than are the period's own; those no
	// list gives are the start's.
	alone := []int{0}
	for _, part := range [...]struct {
		at    *[]int
		of    Frequency
		start int
	}{{&p.atHours, Hourly, first.Hour()}, {&p.atMinutes, Minutely, first.Minute()}, {&p.atSeconds, Secondly, first.Second()}} {
		if r.Every <= part.of {
			*part.at = alone
		} else if len(*part.at) == 0 {
			*part.at = []int{part.start}
		}
	}
	switch r.Every {
	case Secondly:
		p.unit = 1
	case Minutely:
		p.unit = minuteSeconds
	case Hourly:
		p.unit = hourSeconds
	default:
		p.unit = daySeconds
	}
	p.unitsADay = daySeconds / p.unit
	if !r.Until.IsZero() {
		p.ended = untilWall(r.Until, start) + 1
	}
	p.perPeriod = evenly(r, first)
	slots := len(p.atHours) * len(p.atMinutes) * len(p.atSeconds)
	p.barren = len(p.positions) > 0 && !slices.ContainsFunc(p.positions, func(i int) bool { return i >= -slots && i <= slots })
	return p
}

// untilWall is the last second of start's clock a rule until until may tell
// of.
func untilWall(until, start Moment) int64 {
	switch {
	case start.Kind == Day:
		return floorDiv(until.wall(), daySeconds) * daySeconds
	case until.Kind == Day:
		return until.wall() + daySeconds - 1
	}
	return start.wallIn(until)
}

// evenly is how many times a rule r from first tells of in every period but the
// first, 0 for one of which that is not known before it is walked.
func evenly(r Rule, first time.Time) int {
	sameEnd := func(days []int, most int) bool {
		return !slices.ContainsFunc(days, func(d int) bool { return d > most || d < -most || d < 0 != (days[0] < 0) })
	}
	const everyMonth, everyMonthsWeek = 28, 4
	has := r.limits()
	if has&(limitHour|limitMinute|limitSecond|limitSetPos|limitYearDay|limitWeekNo) != 0 {
		return 0
	}
	months := bits.OnesCount64(uint64(bitsOf(r.ByMonth)))
	days := len(slices.Compact(slices.Sorted(slices.Values(r.ByMonthDay))))
	switch {
	case r.Every == Daily && has == 0:
		return 1
	case r.Every == Weekly && has == limitDay:
		var week bitset
		for _, d := range r.ByDay {
			week |= 1 << d.Day
		}
		return bits.OnesCount64(uint64(week))
	case r.Every == Monthly && has == limitMonthDay && sameEnd(r.ByMonthDay, everyMonth):
		return days
	case r.Every == Monthly && has == limitDay && len(r.ByDay) == 1 && r.ByDay[0].Nth != 0 && r.ByDay[0].Nth >= -everyMonthsWeek && r.ByDay[0].Nth <= everyMonthsWeek:
		return 1
	case r.Every == Yearly && has == limitMonth|limitMonthDay && (sameEnd(r.ByMonthDay, everyMonth) ||
		months == 1 && days == 1 && r.ByMonth[0] == first.Month() && r.ByMonthDay[0] == first.Day() && (first.Month() != time.February || first.Day() <= everyMonth)):
		return months * days
	}
	return 0
}

// yearOf and weekOf tell a day's year, its day of it and the year's length, and
// its week, of the year that has most of it, and that year's last.
func yearOf(day time.Time) (nth, length int) {
	return day.YearDay(), time.Date(day.Year(), time.December, 31, 0, 0, 0, 0, time.UTC).YearDay()
}

func weekOf(day time.Time, weekStart time.Weekday) (nth, last int) {
	const middle = 3
	week := func(day time.Time) (time.Time, int) {
		mid := day.AddDate(0, 0, middle-(int(day.Weekday())-int(weekStart)+7)%7)
		return mid, (mid.YearDay()-1)/7 + 1
	}
	mid, nth := week(day)
	_, last = week(time.Date(mid.Year(), time.December, 28, 0, 0, 0, 0, time.UTC))
	return nth, last
}

// among reports i, or i counted from the end of n, in list.
func among(list []int, i, n int) bool {
	return slices.Contains(list, i) || slices.Contains(list, i-n-1)
}

// takes reports whether the rule tells of times on day.
func (p *plan) takes(day int64) bool {
	t := time.Unix(day*daySeconds, 0).UTC()
	if p.months != 0 && !p.months.has(int(t.Month())) {
		return false
	}
	length := daysIn(t.Year(), t.Month())
	if p.monthDays|p.fromEnd != 0 && !p.monthDays.has(t.Day()) && !p.fromEnd.has(length-t.Day()+1) {
		return false
	}
	if len(p.yearDays) > 0 {
		if nth, days := yearOf(t); !among(p.yearDays, nth, days) {
			return false
		}
	}
	if len(p.weekNos) > 0 {
		if nth, last := weekOf(t, p.weekStart); !among(p.weekNos, nth, last) {
			return false
		}
	}
	if p.weekdays == 0 && p.numbered == nil || p.weekdays.has(int(t.Weekday())) {
		return true
	}
	nth, of := t.Day(), length
	if p.numberedInYear {
		nth, of = yearOf(t)
	}
	return slices.ContainsFunc(p.numbered, func(d WeekdayNum) bool {
		return d.Day == t.Weekday() && (d.Nth == (nth-1)/7+1 || d.Nth == -((of-nth)/7+1))
	})
}

// walk goes through the times a plan tells of, in order, to limit.
type walk struct {
	*plan
	limit int64
	// period is the one the walk is in, day the next of its days, to end.
	period, day, end int64
	// today is the day told of, its times counted from base, of which slots
	// are, slot the next.
	today, base int64
	slot, slots int
	// place is the next time's in its period, of which times are; both told
	// where the plan takes some by their place.
	place, times int
	began        bool
	over         bool
	// told counts the times told of, of at most most, 0 for any number.
	told, most int
	// steps counts the days and the periods looked at.
	steps int
}

// newWalk walks p from its start to limit, a time of its clock.
func newWalk(p *plan, limit int64) walk {
	return walk{plan: p, limit: min(limit, p.ended), period: -1, most: p.count}
}

// next is the next time the plan tells of, false once there is none before the
// limit. The start is one, whether or not the rule takes it.
func (w *walk) next() (int64, bool) {
	if w.over {
		return 0, false
	}
	at := w.start
	if !w.began {
		w.began = true
	} else {
		var ok bool
		for ok = true; ok && (at <= w.start || w.leftOut(at)); {
			at, ok = w.advance()
		}
		if !ok {
			w.over = true
			return 0, false
		}
	}
	w.told++
	if at >= w.limit || w.most > 0 && w.told > w.most {
		w.over = true
		return 0, false
	}
	return at, true
}

// leftOut reports a time of a rule of hours or less that the zone's clock never
// shows, going forward: the hour it goes to is one of the rule's besides.
func (w *walk) leftOut(wall int64) bool {
	return w.every < Daily && wallOf(atWall(wall, w.zone)) != wall
}

// advance is the rule's next time, before the start or after it.
func (w *walk) advance() (int64, bool) {
	for {
		for w.slot < w.slots {
			i := w.slot
			w.slot++
			w.place++
			if len(w.positions) == 0 || among(w.positions, w.place, w.times) {
				return w.today*daySeconds + w.base + w.slotAt(i), true
			}
		}
		if !w.nextDay() && !w.nextPeriod() {
			return 0, false
		}
	}
}

func (w *walk) slotsADay() int { return len(w.atHours) * len(w.atMinutes) * len(w.atSeconds) }

// slotAt is the ith time of a day, or of the part of one a period is.
func (w *walk) slotAt(i int) int64 {
	seconds, minutes := len(w.atSeconds), len(w.atMinutes)
	return int64(w.atHours[i/(seconds*minutes)]*hourSeconds + w.atMinutes[i/seconds%minutes]*minuteSeconds + w.atSeconds[i%seconds])
}

// nextDay goes to the period's next day the rule takes, false for none.
func (w *walk) nextDay() bool {
	day, ok := w.taken(w.day, w.end)
	if !ok {
		w.day = w.end
		return false
	}
	w.day, w.today, w.base, w.slot, w.slots = day+1, day, 0, 0, w.slotsADay()
	return true
}

// taken is the first day from day on that the rule takes, false for none
// before end.
func (w *walk) taken(day, end int64) (int64, bool) {
	for ; day < end; day++ {
		if day = w.likely(day, end); day >= end {
			break
		}
		w.steps++
		if w.takes(day) {
			return day, true
		}
	}
	return end, false
}

// likely is day, or, where its month or its day of the month is none of the
// rule's, the next that is, at most end.
func (w *walk) likely(day, end int64) int64 {
	for day < end {
		t := time.Unix(day*daySeconds, 0).UTC()
		if w.months == 0 || w.months.has(int(t.Month())) {
			if w.monthDays == 0 || w.fromEnd != 0 {
				return day
			}
			if d := w.monthDays.from(t.Day()); d >= 0 && d <= daysIn(t.Year(), t.Month()) {
				return day + int64(d-t.Day())
			}
		}
		w.steps++
		day += int64(daysIn(t.Year(), t.Month()) - t.Day() + 1)
	}
	return end
}

// unitOf is the unit wall is in, which periods are intervals of: a year, a
// month, a week, a day or a part of one, each counted from its first.
func (p *plan) unitOf(wall int64) int64 {
	switch p.every {
	case Yearly:
		return int64(time.Unix(wall, 0).UTC().Year())
	case Monthly:
		t := time.Unix(wall, 0).UTC()
		return int64(t.Year())*12 + int64(t.Month()) - 1
	case Weekly:
		return floorDiv(floorDiv(wall, daySeconds)-p.firstWeek(), 7)
	default:
		return floorDiv(wall, p.unit)
	}
}

// firstWeek is a day that begins a week, the epoch's being a Thursday.
func (p *plan) firstWeek() int64 { return int64(p.weekStart) - int64(time.Thursday) }

// daysOf are the first day of a unit of whole days and the one after its last.
func (p *plan) daysOf(unit int64) (first, end int64) {
	date := func(year int64, month time.Month) int64 {
		return floorDiv(time.Date(int(year), month, 1, 0, 0, 0, 0, time.UTC).Unix(), daySeconds)
	}
	switch p.every {
	case Yearly:
		return date(unit, time.January), date(unit+1, time.January)
	case Monthly:
		year, month := floorDiv(unit, 12), time.Month(unit-floorDiv(unit, 12)*12+1)
		return date(year, month), date(year, month+1)
	default:
		first = p.firstWeek() + 7*unit
		return first, first + 7
	}
}

// periodStart is when the nth period from the start's begins.
func (p *plan) periodStart(n int64) int64 {
	unit := p.unitOf(p.start) + n*p.interval
	if p.every <= Daily {
		return unit * p.unit
	}
	first, _ := p.daysOf(unit)
	return first * daySeconds
}

// nextPeriod goes to the next period, false once the limit is before it.
func (w *walk) nextPeriod() bool {
	w.period++
	w.place = 0
	if w.every <= Daily {
		return !w.barren && w.nextPart()
	}
	w.steps++
	w.day, w.end = w.daysOf(w.unitOf(w.start) + w.period*w.interval)
	if w.day*daySeconds >= w.limit {
		return false
	}
	if len(w.positions) > 0 {
		w.times = 0
		for day, ok := w.taken(w.day, w.end); ok; day, ok = w.taken(day+1, w.end) {
			w.times += w.slotsADay()
		}
	}
	return true
}

// nextPart goes to the next period of a day or less that the rule's lists take,
// past days, hours and minutes they do not.
func (w *walk) nextPart() bool {
	first := w.unitOf(w.start)
	end := floorDiv(w.limit-1, daySeconds) + 1
	for {
		w.steps++
		unit := first + w.period*w.interval
		if unit*w.unit >= w.limit {
			return false
		}
		day := floorDiv(unit, w.unitsADay)
		within := (unit - day*w.unitsADay) * w.unit
		taken, ok := w.taken(day, end)
		if !ok {
			return false
		}
		next := taken * daySeconds
		if taken == day {
			at, later := w.within(within)
			if later && at == within {
				w.today, w.base, w.slot, w.slots = day, within, 0, w.slotsADay()
				w.times = w.slots
				return true
			}
			if next = day*daySeconds + at; !later {
				next = (day + 1) * daySeconds
			}
		}
		w.period = max(w.period+1, -floorDiv(first*w.unit-next, w.interval*w.unit))
	}
}

// within is the first time of a day from at on whose hour, minute and second
// the lists take, of those a period is no longer than; false for none.
func (w *walk) within(at int64) (int64, bool) {
	for at < daySeconds {
		hour, minute, second := int(at/hourSeconds), int(at%hourSeconds/minuteSeconds), int(at%minuteSeconds)
		switch {
		case w.every <= Hourly && w.hours != 0 && !w.hours.has(hour):
			next := w.hours.from(hour)
			if next < 0 {
				return 0, false
			}
			at = int64(next) * hourSeconds
		case w.every <= Minutely && w.mins != 0 && !w.mins.has(minute):
			next := w.mins.from(minute)
			if next < 0 {
				at = int64(hour+1) * hourSeconds
				continue
			}
			at = int64(hour)*hourSeconds + int64(next)*minuteSeconds
		case w.every == Secondly && w.secs != 0 && !w.secs.has(second):
			next := w.secs.from(second)
			if next < 0 {
				at = (at/minuteSeconds + 1) * minuteSeconds
				continue
			}
			at = at/minuteSeconds*minuteSeconds + int64(next)
		default:
			return at, true
		}
	}
	return 0, false
}

// seek goes past what is told before the period wall is in. A rule of so many
// times goes past none it cannot count without walking them.
func (w *walk) seek(wall int64) {
	periods := floorDiv(w.unitOf(wall)-w.unitOf(w.start), w.interval)
	if wall <= w.start || periods < 1 || w.most > 0 && w.perPeriod == 0 {
		return
	}
	if w.most > 0 {
		first := newWalk(w.plan, w.periodStart(1))
		first.most = 0
		for _, ok := first.next(); ok; _, ok = first.next() {
			w.told++
		}
		w.steps += first.steps
		w.told += int(periods-1) * w.perPeriod
	}
	w.began, w.period = true, periods-1
}
