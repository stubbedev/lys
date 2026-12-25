package ical

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

// Frequency is how often an event repeats, before its interval.
type Frequency int

// The frequencies an event repeats at, and RepeatsCustom for a rule
// Recurrence says no more of than that it repeats.
const (
	RepeatsCustom Frequency = iota
	RepeatsDaily
	RepeatsWeekly
	RepeatsMonthly
	RepeatsYearly
)

// Recurrence is how an event repeats, as its rule (RRULE) says: every
// Interval days, weeks, months or years (Every), on Weekdays of the
// week, or, monthly, on the Nth (-1 the last) of its one weekday or on
// day MonthDay; Count times, or until Until, a day where UntilDay. Rule
// is the rule as written.
type Recurrence struct {
	Rule     string
	Every    Frequency
	Interval int
	Weekdays []time.Weekday
	Nth      int
	MonthDay int
	Count    int
	Until    time.Time
	UntilDay bool
}

// recurrence reads an event's rule (RRULE): what Recurrence says of
// it, RepeatsCustom for a rule that says more.
func (c times) recurrence(rule string) Recurrence {
	r := Recurrence{Rule: rule, Interval: 1}
	parts := ruleParts(rule)
	every := map[string]Frequency{"DAILY": RepeatsDaily, "WEEKLY": RepeatsWeekly, "MONTHLY": RepeatsMonthly, "YEARLY": RepeatsYearly}[parts["FREQ"]]
	custom := func() Recurrence { return Recurrence{Rule: rule, Every: RepeatsCustom} }
	if every == RepeatsCustom {
		return custom()
	}
	r.Every = every
	for k, v := range parts {
		var err error
		switch k {
		case "FREQ", "WKST":
		case "INTERVAL":
			if r.Interval, err = strconv.Atoi(v); err != nil || r.Interval < 1 {
				return custom()
			}
		case "COUNT":
			if r.Count, err = strconv.Atoi(v); err != nil || r.Count < 1 {
				return custom()
			}
		case "UNTIL":
			m, ok := c.moment(contentline.Line{Value: v})
			if !ok {
				return custom()
			}
			r.Until, r.UntilDay = m.Time, m.Day
		case "BYDAY":
			for d := range strings.SplitSeq(v, ",") {
				nth, wd, ok := nthDay(d)
				if !ok {
					return custom()
				}
				r.Weekdays = append(r.Weekdays, wd)
				r.Nth = nth
			}
			if every == RepeatsWeekly && r.Nth != 0 || every == RepeatsMonthly && (len(r.Weekdays) != 1 || r.Nth == 0) || every == RepeatsDaily || every == RepeatsYearly {
				return custom()
			}
		case "BYMONTHDAY":
			if every != RepeatsMonthly {
				return custom()
			}
			if r.MonthDay, err = strconv.Atoi(v); err != nil || r.MonthDay < 1 || r.MonthDay > 31 {
				return custom()
			}
		case "BYMONTH":
			if every != RepeatsYearly || strings.Contains(v, ",") {
				return custom()
			}
		default:
			return custom()
		}
	}
	if r.Count > 0 && !r.Until.IsZero() || r.MonthDay != 0 && len(r.Weekdays) > 0 {
		return custom()
	}
	slices.Sort(r.Weekdays)
	return r
}
