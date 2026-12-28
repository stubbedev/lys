// Package eventwords says what a calendar's event holds (lib/ical) in a reader's
// language, by the shell's catalogues.
package eventwords

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/ical"
)

// The messages that label an event's lines, and Cancelled, that says it is
// called off.
const (
	When      = "preview-event-when"
	Location  = "preview-event-location"
	Repeats   = "preview-event-repeats"
	Organizer = "preview-event-organizer"
	Attendees = "preview-event-attendees"
	Cancelled = "preview-event-cancelled"
)

// Words are an event's words in the language of a loader of the shell's
// catalogues. What isolates a text put into a message is left out: a page lays
// its text out as it is, and it is searched as written.
type Words struct{ from *i18n.Loader }

// In are the words of from.
func In(from *i18n.Loader) Words { return Words{from} }

// Say is the message id with args.
func (w Words) Say(id string, args ...i18n.Arg) string {
	return i18n.Unisolated(w.from.Get(id, args...))
}

// DateTime is ical.Dates' DateTime.
func (w Words) DateTime(t time.Time) string { return w.from.WeekdayDateTime(t) }

// Date is ical.Dates' Date.
func (w Words) Date(t time.Time) string { return w.from.WeekdayDate(t) }

// Time is ical.Dates' Time.
func (w Words) Time(t time.Time) string { return w.from.Time(t) }

// everyMessages are the messages of each frequency an event repeats at.
var everyMessages = map[ical.Frequency]string{
	ical.Daily:   "preview-repeat-daily",
	ical.Weekly:  "preview-repeat-weekly",
	ical.Monthly: "preview-repeat-monthly",
	ical.Yearly:  "preview-repeat-yearly",
}

// nthKeys are the keys of preview-repeat-on-nth for the first to the
// fifth weekday of a month, and the last.
var nthKeys = map[int]string{1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", -1: "last"}

// aWeek are a day of each weekday, Sunday first.
var aWeek = time.Date(2026, time.January, 4, 12, 0, 0, 0, time.UTC)

func (w Words) weekday(d time.Weekday) string { return w.from.Weekday(aWeek.AddDate(0, 0, int(d))) }

// spoken is a rule as words say it: on weekdays of a week, the nth of its one
// weekday or a day of a month, each none where zero.
type spoken struct {
	weekdays      []time.Weekday
	nth, monthDay int
}

// spokenOf is what words say of r, false for a rule that says more.
func spokenOf(r ical.Rule) (spoken, bool) {
	var s spoken
	if len(r.BySecond)+len(r.ByMinute)+len(r.ByHour)+len(r.ByYearDay)+len(r.ByWeekNo)+len(r.BySetPos) > 0 {
		return s, false
	}
	for _, d := range r.ByDay {
		s.weekdays, s.nth = append(s.weekdays, d.Day), d.Nth
	}
	slices.Sort(s.weekdays)
	if len(r.ByMonthDay) > 0 {
		s.monthDay = r.ByMonthDay[0]
	}
	onDays, onDates := len(r.ByDay) > 0, len(r.ByMonthDay) > 0
	switch r.Every {
	case ical.Daily:
		return s, !onDays && !onDates && len(r.ByMonth) == 0
	case ical.Weekly:
		return s, len(r.ByMonth) == 0
	case ical.Monthly:
		return s, len(r.ByMonth) == 0 && (!onDays || !onDates && len(r.ByDay) == 1 && s.nth != 0) && (!onDates || len(r.ByMonthDay) == 1 && s.monthDay > 0)
	case ical.Yearly:
		return s, !onDays && !onDates && len(r.ByMonth) <= 1
	default:
		return s, false
	}
}

// Repeats says how an event repeats: every so many days, weeks, months
// or years, on which weekdays or which day of the month, how many times
// or until when, its last day in zone; a rule it cannot say is a custom
// schedule.
func (w Words) Repeats(r ical.Rule, zone *time.Location) string {
	on, ok := spokenOf(r)
	if !ok {
		return w.Say("preview-repeat-custom")
	}
	parts := []string{w.Say(everyMessages[r.Every], i18n.Int("interval", int64(r.Interval)))}
	switch {
	case on.nth != 0:
		key, ok := nthKeys[on.nth]
		if !ok {
			return w.Say("preview-repeat-custom")
		}
		parts = append(parts, w.Say("preview-repeat-on-nth", i18n.Str("nth", key), i18n.Str("weekday", w.weekday(on.weekdays[0]))))
	case len(on.weekdays) > 0:
		days := make([]string, len(on.weekdays))
		for i, d := range on.weekdays {
			days[i] = w.weekday(d)
		}
		parts = append(parts, w.Say("preview-repeat-on-days", i18n.Str("days", strings.Join(days, ", "))))
	case on.monthDay > 0:
		parts = append(parts, w.Say("preview-repeat-on-day", i18n.Int("day", int64(on.monthDay))))
	}
	switch {
	case r.Count > 0:
		parts = append(parts, w.Say("preview-repeat-times", i18n.Int("count", int64(r.Count))))
	case !r.Until.IsZero():
		parts = append(parts, w.Say("preview-repeat-until", i18n.Str("date", w.from.Date(r.Until.In(zone)))))
	}
	return strings.Join(parts, " ")
}
