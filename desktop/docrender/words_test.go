package docrender

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/third_party/folio/html"

	"github.com/stubbedev/lys/desktop/i18n"
)

// An event's recurrence is said in the reader's language: its frequency
// and interval, its weekdays, the nth weekday or the day of its month,
// and its count or its last day in the reader's zone; a rule it cannot
// say is a custom schedule. Nothing said carries isolation marks.
func TestARecurrenceIsSaidInTheReadersLanguage(t *testing.T) {
	say := func(lang string) html.Words {
		t.Helper()
		o, err := Options(time.UTC, []i18n.LangID{i18n.MustLangID(lang)})
		if err != nil {
			t.Fatal(err)
		}
		return o.Words
	}
	tokyo := time.FixedZone("UTC+9", 9*60*60)
	for _, c := range []struct {
		lang string
		r    html.Recurrence
		want string
	}{
		{"de", html.Recurrence{Every: html.RepeatsWeekly, Interval: 2, Weekdays: []time.Weekday{time.Monday, time.Wednesday}, Until: time.Date(2026, 6, 30, 20, 0, 0, 0, time.UTC)}, "Alle 2 Wochen am Montag, Mittwoch bis 01.07.2026"},
		{"de", html.Recurrence{Every: html.RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Friday}, Nth: -1}, "Jeden Monat am letzten Freitag"},
		{"de", html.Recurrence{Every: html.RepeatsDaily, Interval: 1, Count: 5}, "Jeden Tag 5-mal"},
		{"de", html.Recurrence{Every: html.RepeatsCustom}, "Nach eigenem Zeitplan"},
		{"en-US", html.Recurrence{Every: html.RepeatsWeekly, Interval: 1, Weekdays: []time.Weekday{time.Friday}}, "Every week on Friday"},
		{"en-US", html.Recurrence{Every: html.RepeatsMonthly, Interval: 3, MonthDay: 15}, "Every 3 months on day 15"},
		{"en-US", html.Recurrence{Every: html.RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Tuesday}, Nth: 2}, "Every month on the second Tuesday"},
		{"en-US", html.Recurrence{Every: html.RepeatsYearly, Interval: 1, Until: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), UntilDay: true}, "Every year until Jan 1, 2030"},
		{"en-US", html.Recurrence{Every: html.RepeatsYearly, Interval: 1, Count: 1}, "Every year once"},
		{"en-US", html.Recurrence{Every: html.RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Tuesday}, Nth: 7}, "On a custom schedule"},
	} {
		got := say(c.lang).Repeats(c.r, tokyo)
		if got != c.want || strings.ContainsAny(got, "\u2068\u2069") {
			t.Errorf("%s says %+v as %q, want %q", c.lang, c.r, got, c.want)
		}
	}
	if got := say("fr").Label(html.LabelAttendees); got != "Participants :" {
		t.Errorf("fr labels the attendees %q", got)
	}
	nl := say("nl")
	if got := nl.Label(html.LabelMobile) + " " + nl.Place(html.PlaceWork) + " " + nl.Day(time.Date(1990, 3, 2, 0, 0, 0, 0, time.UTC)); got != "Mobiel: werk 2 mrt 1990" {
		t.Errorf("nl says a contact's mobile, work and birthday as %q", got)
	}
}
