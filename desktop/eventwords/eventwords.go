// Package eventwords says what a calendar's event holds (lib/ical) in a reader's
// language, by the shell's catalogues.
package eventwords

import (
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
	ical.RepeatsDaily:   "preview-repeat-daily",
	ical.RepeatsWeekly:  "preview-repeat-weekly",
	ical.RepeatsMonthly: "preview-repeat-monthly",
	ical.RepeatsYearly:  "preview-repeat-yearly",
}

// nthKeys are the keys of preview-repeat-on-nth for the first to the
// fifth weekday of a month, and the last.
var nthKeys = map[int]string{1: "first", 2: "second", 3: "third", 4: "fourth", 5: "fifth", -1: "last"}

// aWeek are a day of each weekday, Sunday first.
var aWeek = time.Date(2026, time.January, 4, 12, 0, 0, 0, time.UTC)

func (w Words) weekday(d time.Weekday) string { return w.from.Weekday(aWeek.AddDate(0, 0, int(d))) }

// Repeats says how an event repeats: every so many days, weeks, months
// or years, on which weekdays or which day of the month, how many times
// or until when, its last day in zone; a rule it cannot say is a custom
// schedule.
func (w Words) Repeats(r ical.Recurrence, zone *time.Location) string {
	id, ok := everyMessages[r.Every]
	if !ok {
		return w.Say("preview-repeat-custom")
	}
	parts := []string{w.Say(id, i18n.Int("interval", int64(r.Interval)))}
	switch {
	case len(r.Weekdays) > 0 && r.Nth != 0:
		key, ok := nthKeys[r.Nth]
		if !ok {
			return w.Say("preview-repeat-custom")
		}
		parts = append(parts, w.Say("preview-repeat-on-nth", i18n.Str("nth", key), i18n.Str("weekday", w.weekday(r.Weekdays[0]))))
	case len(r.Weekdays) > 0:
		days := make([]string, len(r.Weekdays))
		for i, d := range r.Weekdays {
			days[i] = w.weekday(d)
		}
		parts = append(parts, w.Say("preview-repeat-on-days", i18n.Str("days", strings.Join(days, ", "))))
	case r.MonthDay > 0:
		parts = append(parts, w.Say("preview-repeat-on-day", i18n.Int("day", int64(r.MonthDay))))
	}
	switch {
	case r.Count > 0:
		parts = append(parts, w.Say("preview-repeat-times", i18n.Int("count", int64(r.Count))))
	case !r.Until.IsZero():
		until := r.Until
		if !r.UntilDay {
			until = until.In(zone)
		}
		parts = append(parts, w.Say("preview-repeat-until", i18n.Str("date", w.from.Date(until))))
	}
	return strings.Join(parts, " ")
}
