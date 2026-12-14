package calendar

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/shell/internal/contentline"
)

// frequency is an RRULE's FREQ: the periods it repeats in, the
// occurrences one period holds, and the BYDAY parts it takes.
type frequency interface {
	// periodStart is the start of the nth period from start.
	periodStart(r *rule, start time.Time, n int) time.Time
	// candidates are the occurrences of the period starting at period,
	// the kth from start.
	candidates(r *rule, start, period time.Time, k int) periodDays
	// periods is how many whole periods lie between start and from.
	periods(start, from time.Time) int
	// checkByDay refuses the BYDAY parts the frequency cannot expand.
	checkByDay(byDay []weekdayNum) error
}

type (
	daily   struct{}
	weekly  struct{}
	monthly struct{}
	yearly  struct{}
)

var frequencies = map[string]frequency{"DAILY": daily{}, "WEEKLY": weekly{}, "MONTHLY": monthly{}, "YEARLY": yearly{}}

type weekdayNum struct {
	nth int
	day time.Weekday
}

type rule struct {
	freq     frequency
	interval int
	count    int
	until    time.Time
	hasUntil bool
	byDay    []weekdayNum
	wkst     time.Weekday
}

var weekdays = map[string]time.Weekday{
	"SU": time.Sunday, "MO": time.Monday, "TU": time.Tuesday, "WE": time.Wednesday,
	"TH": time.Thursday, "FR": time.Friday, "SA": time.Saturday,
}

func parseRule(value string, local *time.Location) (rule, error) {
	r := rule{interval: 1, wkst: time.Monday}
	hasFreq := false
	for part := range strings.SplitSeq(value, ";") {
		key, v, ok := strings.Cut(part, "=")
		if !ok {
			return rule{}, fmt.Errorf("part %q", part)
		}
		switch strings.ToUpper(key) {
		case "FREQ":
			f, ok := frequencies[strings.ToUpper(v)]
			if !ok {
				return rule{}, fmt.Errorf("FREQ=%s is not supported", v)
			}
			r.freq, hasFreq = f, true
		case "INTERVAL":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return rule{}, fmt.Errorf("INTERVAL=%s", v)
			}
			r.interval = n
		case "COUNT":
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 {
				return rule{}, fmt.Errorf("COUNT=%s", v)
			}
			r.count = n
		case "UNTIL":
			t, _, err := parseTime(contentline.Property{Value: v}, local)
			if err != nil {
				return rule{}, fmt.Errorf("UNTIL: %w", err)
			}
			if len(v) == 8 {
				t = t.AddDate(0, 0, 1).Add(-time.Nanosecond)
			}
			r.until, r.hasUntil = t, true
		case "BYDAY":
			r.byDay = []weekdayNum{}
			for day := range strings.SplitSeq(v, ",") {
				wd, err := parseWeekdayNum(day)
				if err != nil {
					return rule{}, err
				}
				r.byDay = append(r.byDay, wd)
			}
		case "WKST":
			wd, ok := weekdays[strings.ToUpper(v)]
			if !ok {
				return rule{}, fmt.Errorf("WKST=%s", v)
			}
			r.wkst = wd
		default:
			return rule{}, fmt.Errorf("%s is not supported", key)
		}
	}
	if !hasFreq {
		return rule{}, errors.New("no FREQ")
	}
	if r.count > 0 && r.hasUntil {
		return rule{}, errors.New("both COUNT and UNTIL")
	}
	if err := r.freq.checkByDay(r.byDay); err != nil {
		return rule{}, err
	}
	return r, nil
}

func parseWeekdayNum(s string) (weekdayNum, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if len(s) < 2 {
		return weekdayNum{}, fmt.Errorf("BYDAY %q", s)
	}
	day, ok := weekdays[s[len(s)-2:]]
	if !ok {
		return weekdayNum{}, fmt.Errorf("BYDAY %q", s)
	}
	wd := weekdayNum{day: day}
	if prefix := s[:len(s)-2]; prefix != "" {
		n, err := strconv.Atoi(prefix)
		if err != nil || n == 0 || n > 5 || n < -5 {
			return weekdayNum{}, fmt.Errorf("BYDAY %q", s)
		}
		wd.nth = n
	}
	return wd, nil
}

func atClock(day, clock time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, clock.Location())
}

func (r *rule) periodStart(start time.Time, k int) time.Time {
	return r.freq.periodStart(r, start, k*r.interval)
}

func (r *rule) candidates(start time.Time, k int) periodDays {
	return r.freq.candidates(r, start, r.periodStart(start, k), k)
}

// periodDays are the occurrences one period holds, at most a month's
// days, held by value so expanding a series allocates nothing.
type periodDays struct {
	at [31]time.Time
	n  int
}

func (d *periodDays) add(t time.Time) {
	d.at[d.n] = t
	d.n++
}

func (d *periodDays) all() []time.Time { return d.at[:d.n] }

func (daily) periodStart(_ *rule, start time.Time, n int) time.Time {
	return atClock(start.AddDate(0, 0, n), start)
}

func (weekly) periodStart(r *rule, start time.Time, n int) time.Time {
	back := (int(start.Weekday()) - int(r.wkst) + 7) % 7
	return atClock(start.AddDate(0, 0, 7*n-back), start)
}

func (monthly) periodStart(_ *rule, start time.Time, n int) time.Time {
	return time.Date(start.Year(), start.Month()+time.Month(n), 1, start.Hour(), start.Minute(), start.Second(), 0, start.Location())
}

func (yearly) periodStart(_ *rule, start time.Time, n int) time.Time {
	return time.Date(start.Year()+n, start.Month(), 1, start.Hour(), start.Minute(), start.Second(), 0, start.Location())
}

func (daily) candidates(r *rule, _, period time.Time, _ int) (out periodDays) {
	if r.byDay == nil || r.hasDay(period.Weekday()) {
		out.add(period)
	}
	return out
}

func (weekly) candidates(r *rule, start, period time.Time, k int) (out periodDays) {
	if r.byDay == nil {
		out.add(atClock(start.AddDate(0, 0, 7*k*r.interval), start))
		return out
	}
	for i := range 7 {
		day := period.AddDate(0, 0, i)
		if r.hasDay(day.Weekday()) {
			out.add(atClock(day, start))
		}
	}
	return out
}

func (monthly) candidates(r *rule, start, period time.Time, _ int) (out periodDays) {
	if r.byDay == nil {
		day := time.Date(period.Year(), period.Month(), start.Day(), start.Hour(), start.Minute(), start.Second(), 0, start.Location())
		if day.Month() == period.Month() {
			out.add(day)
		}
		return out
	}
	days := time.Date(period.Year(), period.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	for d := 1; d <= days; d++ {
		day := time.Date(period.Year(), period.Month(), d, start.Hour(), start.Minute(), start.Second(), 0, start.Location())
		if r.monthlyMatch(day, days) {
			out.add(day)
		}
	}
	return out
}

func (yearly) candidates(_ *rule, start, period time.Time, _ int) (out periodDays) {
	day := time.Date(period.Year(), start.Month(), start.Day(), start.Hour(), start.Minute(), start.Second(), 0, start.Location())
	if day.Month() == start.Month() {
		out.add(day)
	}
	return out
}

func (daily) periods(start, from time.Time) int { return int(from.Sub(start).Hours() / 24) }

func (weekly) periods(start, from time.Time) int { return int(from.Sub(start).Hours() / 24 / 7) }

func (monthly) periods(start, from time.Time) int {
	return (from.Year()-start.Year())*12 + int(from.Month()-start.Month())
}

func (yearly) periods(start, from time.Time) int { return from.Year() - start.Year() }

func (daily) checkByDay(byDay []weekdayNum) error { return plainWeekdays(byDay) }

func (weekly) checkByDay(byDay []weekdayNum) error { return plainWeekdays(byDay) }

func (monthly) checkByDay([]weekdayNum) error { return nil }

func (yearly) checkByDay(byDay []weekdayNum) error {
	if byDay != nil {
		return errors.New("BYDAY with FREQ=YEARLY is not supported")
	}
	return nil
}

// plainWeekdays refuses a numbered weekday, which only a month expands.
func plainWeekdays(byDay []weekdayNum) error {
	for _, wd := range byDay {
		if wd.nth != 0 {
			return fmt.Errorf("BYDAY=%d%v needs FREQ=MONTHLY", wd.nth, wd.day)
		}
	}
	return nil
}

func (r *rule) hasDay(d time.Weekday) bool {
	return slices.ContainsFunc(r.byDay, func(w weekdayNum) bool { return w.day == d })
}

func (r *rule) monthlyMatch(day time.Time, daysInMonth int) bool {
	for _, w := range r.byDay {
		if w.day != day.Weekday() {
			continue
		}
		switch {
		case w.nth == 0:
			return true
		case w.nth > 0 && (day.Day()-1)/7+1 == w.nth:
			return true
		case w.nth < 0 && (daysInMonth-day.Day())/7+1 == -w.nth:
			return true
		}
	}
	return false
}

func (r *rule) skipPeriods(start, from time.Time) int {
	if r.count > 0 || !from.After(start) {
		return 0
	}
	return max(r.freq.periods(start, from)/r.interval-1, 0)
}

func (e *Event) excluded(t time.Time) bool {
	return slices.ContainsFunc(e.except, func(x time.Time) bool {
		if e.AllDay {
			y1, m1, d1 := x.Date()
			y2, m2, d2 := t.Date()
			return y1 == y2 && m1 == m2 && d1 == d2
		}
		return x.Equal(t)
	})
}

func (e *Event) endOf(start time.Time) time.Time {
	if !e.AllDay {
		return start.Add(e.End.Sub(e.Start))
	}
	days := int(time.Date(e.End.Year(), e.End.Month(), e.End.Day(), 0, 0, 0, 0, time.UTC).Sub(time.Date(e.Start.Year(), e.Start.Month(), e.Start.Day(), 0, 0, 0, 0, time.UTC)).Hours() / 24)
	return start.AddDate(0, 0, days)
}

func overlaps(start, end, from, to time.Time) bool {
	if !start.Before(to) {
		return false
	}
	if end.Equal(start) {
		return !start.Before(from)
	}
	return end.After(from)
}

// occurrences calls yield with the start of every occurrence that
// overlaps [from, to), in order, until yield returns false.
func (e *Event) occurrences(from, to time.Time, yield func(start time.Time) bool) {
	if e.rule == nil {
		if overlaps(e.Start, e.End, from, to) && !e.excluded(e.Start) {
			yield(e.Start)
		}
		return
	}
	r := e.rule
	lead := e.End.Sub(e.Start) + 24*time.Hour
	seen := 0
	for k := r.skipPeriods(e.Start, from.Add(-lead)); ; k++ {
		if !r.periodStart(e.Start, k).Before(to) && r.periodStart(e.Start, k).After(e.Start) {
			return
		}
		days := r.candidates(e.Start, k)
		for _, t := range days.all() {
			if t.Before(e.Start) {
				continue
			}
			if r.hasUntil && t.After(r.until) {
				return
			}
			seen++
			if r.count > 0 && seen > r.count {
				return
			}
			if !t.Before(to) {
				return
			}
			if overlaps(t, e.endOf(t), from, to) && !e.excluded(t) && !yield(t) {
				return
			}
		}
	}
}
