package ical

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Frequency is how often a rule repeats, before its interval.
type Frequency int

// The frequencies a rule repeats at; Unread is that of a rule that does not
// read.
const (
	Unread Frequency = iota
	Secondly
	Minutely
	Hourly
	Daily
	Weekly
	Monthly
	Yearly
)

// frequencyNames are the frequencies as a rule has them.
var frequencyNames = [...]string{
	Secondly: "SECONDLY", Minutely: "MINUTELY", Hourly: "HOURLY",
	Daily: "DAILY", Weekly: "WEEKLY", Monthly: "MONTHLY", Yearly: "YEARLY",
}

// weekdayNames are the weekdays as a rule has them.
var weekdayNames = [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}

// WeekdayNum is a weekday, or, of a month or a year, its Nth alone, counted
// from the last where it is below 0; 0 for every one.
type WeekdayNum struct {
	Nth int
	Day time.Weekday
}

// Rule is how something repeats (RFC 5545 section 3.3.10): every Interval
// seconds, minutes, hours, days, weeks, months or years, at the times its lists
// add or leave, the BySetPos'th of each alone where that is given, Count times
// or until Until, which may be neither. A list's negative number counts from
// the end. Weeks begin on WeekStart. Repeat makes one.
type Rule struct {
	Every      Frequency
	Interval   int
	Count      int
	Until      Moment
	BySecond   []int
	ByMinute   []int
	ByHour     []int
	ByDay      []WeekdayNum
	ByMonthDay []int
	ByYearDay  []int
	ByWeekNo   []int
	ByMonth    []time.Month
	BySetPos   []int
	WeekStart  time.Weekday
}

// Repeat is the rule that repeats once every, for ever, its weeks from Monday.
func Repeat(every Frequency) Rule {
	return Rule{Every: every, Interval: 1, WeekStart: time.Monday}
}

// Equal reports a rule written as r is.
func (r Rule) Equal(s Rule) bool {
	return r.String() == s.String()
}

// ErrRule is a rule that does not read, or that says what none may.
var ErrRule = errors.New("unreadable recurrence rule")

// rulePart is the name of a part of a rule.
type rulePart string

const (
	partFreq       rulePart = "FREQ"
	partInterval   rulePart = "INTERVAL"
	partCount      rulePart = "COUNT"
	partUntil      rulePart = "UNTIL"
	partBySecond   rulePart = "BYSECOND"
	partByMinute   rulePart = "BYMINUTE"
	partByHour     rulePart = "BYHOUR"
	partByDay      rulePart = "BYDAY"
	partByMonthDay rulePart = "BYMONTHDAY"
	partByYearDay  rulePart = "BYYEARDAY"
	partByWeekNo   rulePart = "BYWEEKNO"
	partByMonth    rulePart = "BYMONTH"
	partBySetPos   rulePart = "BYSETPOS"
	partWeekStart  rulePart = "WKST"
)

// numbers is a part that lists numbers: where a rule keeps them, and the least
// and the most of one, either way from 0 where the part counts from the end too.
type numbers struct {
	name     rulePart
	list     *[]int
	min, max int
	fromEnd  bool
}

func (r *Rule) numbers() [7]numbers {
	return [...]numbers{
		{partBySecond, &r.BySecond, 0, 60, false},
		{partByMinute, &r.ByMinute, 0, 59, false},
		{partByHour, &r.ByHour, 0, 23, false},
		{partByMonthDay, &r.ByMonthDay, 1, 31, true},
		{partByYearDay, &r.ByYearDay, 1, 366, true},
		{partByWeekNo, &r.ByWeekNo, 1, 53, true},
		{partBySetPos, &r.BySetPos, 1, 366, true},
	}
}

func (n numbers) holds(i int) bool {
	return i >= n.min && i <= n.max || n.fromEnd && -i >= n.min && -i <= n.max
}

// ParseRule reads a rule, a floating end of it in reader.
func ParseRule(value string, reader *time.Location) (Rule, error) {
	r := Repeat(Unread)
	for part := range strings.SplitSeq(strings.TrimSuffix(value, ";"), ";") {
		name, v, _ := strings.Cut(strings.ToUpper(part), "=")
		if err := r.read(rulePart(name), v, reader); err != nil {
			return Rule{}, fmt.Errorf("%w: %s: %w", ErrRule, part, err)
		}
	}
	if err := r.check(); err != nil {
		return Rule{}, fmt.Errorf("%q: %w", value, err)
	}
	return r, nil
}

func (r *Rule) read(name rulePart, v string, reader *time.Location) error {
	for _, n := range r.numbers() {
		if n.name != name {
			continue
		}
		*n.list = nil
		for text := range strings.SplitSeq(v, ",") {
			i, err := strconv.Atoi(text)
			if err != nil {
				return errValue
			}
			*n.list = append(*n.list, i)
		}
		return nil
	}
	var err error
	switch name {
	case partFreq:
		r.Every = Frequency(max(slices.Index(frequencyNames[:], v), 0))
	case partInterval:
		r.Interval, err = positive(v)
	case partCount:
		r.Count, err = positive(v)
	case partUntil:
		r.Until, err = (&zones{reader: reader}).moment(contentline.Line{Name: string(name), Value: v})
	case partByDay:
		r.ByDay = nil
		for text := range strings.SplitSeq(v, ",") {
			d, err := parseWeekday(text)
			if err != nil {
				return err
			}
			r.ByDay = append(r.ByDay, d)
		}
	case partByMonth:
		r.ByMonth = nil
		for text := range strings.SplitSeq(v, ",") {
			m, err := positive(text)
			if err != nil {
				return err
			}
			r.ByMonth = append(r.ByMonth, time.Month(m))
		}
	case partWeekStart:
		day := slices.Index(weekdayNames[:], v)
		if day < 0 {
			return errValue
		}
		r.WeekStart = time.Weekday(day)
	default:
		return errors.New("no part of a rule")
	}
	return err
}

func positive(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, errValue
	}
	return n, nil
}

func parseWeekday(v string) (WeekdayNum, error) {
	v = strings.TrimSpace(v)
	at := max(len(v)-2, 0)
	day := slices.Index(weekdayNames[:], v[at:])
	if day < 0 {
		return WeekdayNum{}, errValue
	}
	d := WeekdayNum{Day: time.Weekday(day)}
	if at > 0 {
		var err error
		if d.Nth, err = strconv.Atoi(v[:at]); err != nil || d.Nth == 0 {
			return WeekdayNum{}, errValue
		}
	}
	return d, nil
}

// limit is a set of the lists a rule has.
type limit int

const (
	limitSecond limit = 1 << iota
	limitMinute
	limitHour
	limitDay
	limitMonthDay
	limitYearDay
	limitWeekNo
	limitMonth
	limitSetPos
)

// limits are the lists the rule has.
func (r Rule) limits() limit {
	var out limit
	for _, l := range [...]struct {
		length int
		limit  limit
	}{
		{len(r.BySecond), limitSecond},
		{len(r.ByMinute), limitMinute},
		{len(r.ByHour), limitHour},
		{len(r.ByDay), limitDay},
		{len(r.ByMonthDay), limitMonthDay},
		{len(r.ByYearDay), limitYearDay},
		{len(r.ByWeekNo), limitWeekNo},
		{len(r.ByMonth), limitMonth},
		{len(r.BySetPos), limitSetPos},
	} {
		if l.length > 0 {
			out |= l.limit
		}
	}
	return out
}

// maxInterval and maxCount bound what a walk of a rule multiplies, and how many
// times within a day it may have to count.
const (
	maxInterval = 1<<31 - 1
	maxCount    = 1_000_000
)

// maxNth is the most weeks a year has, and so the most a weekday is counted to.
const maxNth = 53

// check refuses what no rule may say.
func (r Rule) check() error {
	refused := func(why string) error { return fmt.Errorf("%w: %s", ErrRule, why) }
	switch {
	case r.Every <= Unread || r.Every > Yearly:
		return refused("no frequency")
	case r.Interval < 1 || r.Interval > maxInterval:
		return refused("no interval")
	case r.Count < 0 || r.Count > 0 && !r.Until.IsZero():
		return refused("an end by count and by time")
	}
	for _, n := range r.numbers() {
		if slices.ContainsFunc(*n.list, func(i int) bool { return !n.holds(i) }) {
			return refused(string(n.name) + " out of its bounds")
		}
	}
	if slices.ContainsFunc(r.ByMonth, func(m time.Month) bool { return m < time.January || m > time.December }) {
		return refused(string(partByMonth) + " out of its bounds")
	}
	has := r.limits()
	numbered := slices.ContainsFunc(r.ByDay, func(d WeekdayNum) bool { return d.Nth != 0 })
	switch {
	case slices.ContainsFunc(r.ByDay, func(d WeekdayNum) bool { return d.Nth < -maxNth || d.Nth > maxNth }):
		return refused(string(partByDay) + " out of its bounds")
	case numbered && r.Every != Monthly && r.Every != Yearly, numbered && has&limitWeekNo != 0:
		return refused("a numbered weekday of no month or year")
	case has&limitWeekNo != 0 && r.Every != Yearly:
		return refused(string(partByWeekNo) + " of no year")
	case has&limitYearDay != 0 && r.Every >= Daily && r.Every != Yearly:
		return refused(string(partByYearDay) + " of no year")
	case has&limitMonthDay != 0 && r.Every == Weekly:
		return refused(string(partByMonthDay) + " of a week")
	case r.Count > maxCount && (r.Every < Daily || has&(limitHour|limitMinute|limitSecond) != 0):
		return refused(string(partCount) + " out of its bounds")
	case has == limitSetPos:
		return refused(string(partBySetPos) + " of nothing")
	}
	return nil
}

// String is the rule as a calendar has it.
func (r Rule) String() string {
	if r.Every <= Unread || r.Every > Yearly {
		return ""
	}
	var b strings.Builder
	part := func(name rulePart, value string) {
		if b.Len() > 0 {
			b.WriteByte(';')
		}
		b.WriteString(string(name) + "=" + value)
	}
	part(partFreq, frequencyNames[r.Every])
	if r.Interval > 1 {
		part(partInterval, strconv.Itoa(r.Interval))
	}
	if len(r.ByMonth) > 0 {
		part(partByMonth, listed(r.ByMonth, func(m time.Month) string { return strconv.Itoa(int(m)) }))
	}
	if len(r.ByDay) > 0 {
		part(partByDay, listed(r.ByDay, WeekdayNum.text))
	}
	for _, n := range r.numbers() {
		if len(*n.list) > 0 {
			part(n.name, listed(*n.list, strconv.Itoa))
		}
	}
	if r.Count > 0 {
		part(partCount, strconv.Itoa(r.Count))
	}
	if !r.Until.IsZero() {
		until := r.Until
		if until.Kind == Instant {
			until.Time = until.Time.UTC()
		}
		part(partUntil, until.text())
	}
	if r.WeekStart != time.Monday {
		part(partWeekStart, weekdayNames[r.WeekStart])
	}
	return b.String()
}

func (d WeekdayNum) text() string {
	if d.Nth == 0 {
		return weekdayNames[d.Day]
	}
	return strconv.Itoa(d.Nth) + weekdayNames[d.Day]
}

func listed[T any](list []T, text func(T) string) string {
	out := make([]string, len(list))
	for i, v := range list {
		out[i] = text(v)
	}
	return strings.Join(out, ",")
}
