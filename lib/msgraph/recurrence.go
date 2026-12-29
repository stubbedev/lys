package msgraph

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// recurrence is how something repeats, as Microsoft Graph has it.
type recurrence struct {
	Pattern pattern `json:"pattern"`
	Range   span    `json:"range"`
}

// The types of pattern.
const (
	daily           = "daily"
	weekly          = "weekly"
	absoluteMonthly = "absoluteMonthly"
	relativeMonthly = "relativeMonthly"
	absoluteYearly  = "absoluteYearly"
	relativeYearly  = "relativeYearly"
)

type pattern struct {
	Type           string   `json:"type"`
	Interval       int      `json:"interval"`
	Month          int      `json:"month,omitempty"`
	DayOfMonth     int      `json:"dayOfMonth,omitempty"`
	DaysOfWeek     []string `json:"daysOfWeek,omitempty"`
	FirstDayOfWeek string   `json:"firstDayOfWeek,omitempty"`
	Index          string   `json:"index,omitempty"`
}

// The types of range.
const (
	untilDate = "endDate"
	forEver   = "noEnd"
	numbered  = "numbered"
)

type span struct {
	Type                string `json:"type"`
	StartDate           string `json:"startDate"`
	EndDate             string `json:"endDate,omitempty"`
	NumberOfOccurrences int    `json:"numberOfOccurrences,omitempty"`
}

// indexes are which of its weekdays in a month something is on.
var indexes = words[int]{{1, "first"}, {2, "second"}, {3, "third"}, {4, "fourth"}, {-1, "last"}}

func weekdayName(d time.Weekday) string { return strings.ToLower(d.String()) }

func weekdayOf(name string) (time.Weekday, error) {
	for d := time.Sunday; d <= time.Saturday; d++ {
		if strings.EqualFold(d.String(), name) {
			return d, nil
		}
	}
	return 0, fmt.Errorf("the weekday %q", name)
}

// errRule is a rule that Microsoft has no pattern for.
var errRule = errors.New("no way to repeat that Microsoft knows")

// recurrenceOf is the rule of e as Microsoft has it, nil for none.
func (z *zones) recurrenceOf(e ical.Entry) (*recurrence, error) {
	if len(e.Dates) > 0 {
		return nil, fmt.Errorf("%w: on dates beside a rule", errRule)
	}
	if e.Rule == nil {
		return nil, nil
	}
	start, err := z.startOf(e)
	if err != nil {
		return nil, err
	}
	p, ok := patternOf(*e.Rule, start)
	if !ok {
		return nil, fmt.Errorf("%w: %s", errRule, e.Rule)
	}
	r := &recurrence{Pattern: p, Range: span{Type: forEver, StartDate: start.Format(time.DateOnly)}}
	switch {
	case e.Rule.Count > 0:
		r.Range.Type, r.Range.NumberOfOccurrences = numbered, e.Rule.Count
	case !e.Rule.Until.IsZero():
		last := lastDay(e.Rule.Until, start)
		r.Range.Type, r.Range.EndDate = untilDate, last.Format(time.DateOnly)
		if last.Year() < start.Year() || r.Range.EndDate < r.Range.StartDate {
			return nil, fmt.Errorf("%w: until before it starts", errRule)
		}
	}
	return r, nil
}

// startOf is when the clock of the zone that e repeats in shows its first
// time.
func (z *zones) startOf(e ical.Entry) (time.Time, error) {
	first := e.Start
	switch first.Kind {
	case ical.Day:
		return first.Time, nil
	case ical.Floating:
		return first.In(z.reader), nil
	case ical.Instant:
	}
	zone, err := z.windows(first.Time.Location())
	if err != nil {
		return time.Time{}, err
	}
	if zone.name == "" {
		return time.Time{}, fmt.Errorf("%w: by the clocks of %s", errRule, first.Time.Location())
	}
	return first.Time, nil
}

// lastDay is the last day that something that starts as start does, may
// start on until until.
func lastDay(until ical.Moment, start time.Time) time.Time {
	if until.Kind == ical.Day {
		return until.Time
	}
	last := until.In(start.Location())
	if clockOf(last) < clockOf(start) {
		last = last.AddDate(0, 0, -1)
	}
	return last
}

// clockOf is what a clock shows at t, since midnight.
func clockOf(t time.Time) time.Duration {
	h, m, s := t.Clock()
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second
}

// patternOf is a rule of something that starts at start, false for one that
// there is no pattern for.
func patternOf(r ical.Rule, start time.Time) (pattern, bool) {
	if len(r.BySecond)+len(r.ByMinute)+len(r.ByHour)+len(r.ByYearDay)+len(r.ByWeekNo) > 0 || len(r.ByMonthDay) > 1 || len(r.ByMonth) > 1 {
		return pattern{}, false
	}
	p := pattern{Interval: max(1, r.Interval)}
	for _, d := range r.ByDay {
		p.DaysOfWeek = append(p.DaysOfWeek, weekdayName(d.Day))
	}
	slices.SortFunc(p.DaysOfWeek, func(a, b string) int {
		x, _ := weekdayOf(a)
		y, _ := weekdayOf(b)
		return int(x - y)
	})
	switch r.Every {
	case ical.Daily:
		if len(r.ByMonthDay)+len(r.ByMonth)+len(r.BySetPos) > 0 {
			return pattern{}, false
		}
		p.Type = daily
		if len(r.ByDay) == 0 {
			return p, true
		}
		p.Type, p.FirstDayOfWeek = weekly, weekdayName(r.WeekStart)
		return p, p.Interval == 1 && everyOne(r.ByDay)
	case ical.Weekly:
		p.Type, p.FirstDayOfWeek = weekly, weekdayName(r.WeekStart)
		if len(p.DaysOfWeek) == 0 {
			p.DaysOfWeek = []string{weekdayName(start.Weekday())}
		}
		return p, everyOne(r.ByDay) && len(r.ByMonthDay)+len(r.ByMonth)+len(r.BySetPos) == 0
	case ical.Monthly:
		if len(r.ByMonth) > 0 {
			return pattern{}, false
		}
		return p.inMonth(r, start, absoluteMonthly, relativeMonthly)
	case ical.Yearly:
		p.Month = int(start.Month())
		if len(r.ByMonth) > 0 {
			p.Month = int(r.ByMonth[0])
		} else if len(r.ByDay)+len(r.ByMonthDay) > 0 {
			return pattern{}, false
		}
		return p.inMonth(r, start, absoluteYearly, relativeYearly)
	}
	return pattern{}, false
}

// everyOne reports weekdays that are not one of a month alone.
func everyOne(days []ical.WeekdayNum) bool {
	return !slices.ContainsFunc(days, func(d ical.WeekdayNum) bool { return d.Nth != 0 })
}

// inMonth is p on the day of a month r says: of the type absolute for a
// date, and relative for a weekday.
func (p pattern) inMonth(r ical.Rule, start time.Time, absolute, relative string) (pattern, bool) {
	if len(r.ByDay) == 0 {
		p.Type, p.DayOfMonth = absolute, start.Day()
		if len(r.ByMonthDay) > 0 {
			p.DayOfMonth = r.ByMonthDay[0]
		}
		return p, p.DayOfMonth > 0 && len(r.BySetPos) == 0
	}
	nth := r.ByDay[0].Nth
	switch {
	case len(r.ByMonthDay) > 0:
		return pattern{}, false
	case len(r.BySetPos) == 1 && everyOne(r.ByDay):
		nth = r.BySetPos[0]
	case len(r.BySetPos) > 0 || len(r.ByDay) > 1:
		return pattern{}, false
	}
	index, ok := indexes.told(nth)
	p.Type, p.Index = relative, index
	return p, ok
}

// rule is r for something that starts at start.
func (r recurrence) rule(start ical.Moment) (ical.Rule, error) {
	p := r.Pattern
	out := ical.Repeat(ical.Daily)
	out.Interval = max(1, p.Interval)
	var days []ical.WeekdayNum
	for _, name := range p.DaysOfWeek {
		d, err := weekdayOf(name)
		if err != nil {
			return ical.Rule{}, fmt.Errorf("read how an item repeats: %w", err)
		}
		days = append(days, ical.WeekdayNum{Day: d})
	}
	switch p.Type {
	case daily:
	case weekly:
		out.Every, out.ByDay, out.WeekStart = ical.Weekly, days, time.Sunday
		if p.FirstDayOfWeek != "" {
			first, err := weekdayOf(p.FirstDayOfWeek)
			if err != nil {
				return ical.Rule{}, fmt.Errorf("read how an item repeats: %w", err)
			}
			out.WeekStart = first
		}
	case absoluteMonthly, relativeMonthly, absoluteYearly, relativeYearly:
		out.Every = ical.Monthly
		if p.Type == absoluteYearly || p.Type == relativeYearly {
			out.Every, out.ByMonth = ical.Yearly, []time.Month{time.Month(p.Month)}
		}
		if p.Type == absoluteMonthly || p.Type == absoluteYearly {
			out.ByMonthDay = []int{p.DayOfMonth}
			break
		}
		nth := indexes.meant(p.Index)
		if len(days) == 1 {
			days[0].Nth = nth
		} else {
			out.BySetPos = []int{nth}
		}
		out.ByDay = days
	default:
		return ical.Rule{}, fmt.Errorf("read how an item repeats: the pattern %q", p.Type)
	}
	switch r.Range.Type {
	case numbered:
		out.Count = r.Range.NumberOfOccurrences
	case untilDate:
		day, err := time.Parse(time.DateOnly, r.Range.EndDate)
		if err != nil {
			return ical.Rule{}, fmt.Errorf("read until when an item repeats: %w", err)
		}
		out.Until = onDay(start, day)
		if out.Until.Kind == ical.Instant {
			out.Until.Time = out.Until.Time.UTC()
		}
	}
	return out, nil
}

// onDay is when something that starts at start does on day: a day, or when
// its clock shows the same.
func onDay(start ical.Moment, day time.Time) ical.Moment {
	if start.Kind == ical.Day {
		return ical.DayOf(day)
	}
	y, m, d := day.Date()
	hour, minute, second := start.Time.Clock()
	return ical.At(time.Date(y, m, d, hour, minute, second, 0, start.Time.Location()))
}

func (r recurrence) equal(s recurrence) bool {
	return slices.Equal(r.Pattern.DaysOfWeek, s.Pattern.DaysOfWeek) && r.Range == s.Range && r.Pattern.Type == s.Pattern.Type &&
		r.Pattern.Interval == s.Pattern.Interval && r.Pattern.Month == s.Pattern.Month && r.Pattern.DayOfMonth == s.Pattern.DayOfMonth &&
		r.Pattern.FirstDayOfWeek == s.Pattern.FirstDayOfWeek && r.Pattern.Index == s.Pattern.Index
}
