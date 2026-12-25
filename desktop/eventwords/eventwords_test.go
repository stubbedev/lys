package eventwords

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/ical"
)

// An event's recurrence is said in the reader's language: its frequency
// and interval, its weekdays, the nth weekday or the day of its month,
// and its count or its last day in the reader's zone; a rule it cannot
// say is a custom schedule. Nothing said carries isolation marks.
func TestARecurrenceIsSaidInTheReadersLanguage(t *testing.T) {
	say := func(lang string) Words {
		t.Helper()
		l, err := i18n.Select(shelllocale.Assets(), []i18n.LangID{i18n.MustLangID(lang)})
		if err != nil {
			t.Fatal(err)
		}
		return In(l)
	}
	tokyo := time.FixedZone("UTC+9", 9*60*60)
	for _, c := range []struct {
		lang string
		r    ical.Recurrence
		want string
	}{
		{"de", ical.Recurrence{Every: ical.RepeatsWeekly, Interval: 2, Weekdays: []time.Weekday{time.Monday, time.Wednesday}, Until: time.Date(2026, 6, 30, 20, 0, 0, 0, time.UTC)}, "Alle 2 Wochen am Montag, Mittwoch bis 01.07.2026"},
		{"de", ical.Recurrence{Every: ical.RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Friday}, Nth: -1}, "Jeden Monat am letzten Freitag"},
		{"de", ical.Recurrence{Every: ical.RepeatsDaily, Interval: 1, Count: 5}, "Jeden Tag 5-mal"},
		{"de", ical.Recurrence{Every: ical.RepeatsCustom}, "Nach eigenem Zeitplan"},
		{"en-US", ical.Recurrence{Every: ical.RepeatsWeekly, Interval: 1, Weekdays: []time.Weekday{time.Friday}}, "Every week on Friday"},
		{"en-US", ical.Recurrence{Every: ical.RepeatsMonthly, Interval: 3, MonthDay: 15}, "Every 3 months on day 15"},
		{"en-US", ical.Recurrence{Every: ical.RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Tuesday}, Nth: 2}, "Every month on the second Tuesday"},
		{"en-US", ical.Recurrence{Every: ical.RepeatsYearly, Interval: 1, Until: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), UntilDay: true}, "Every year until Jan 1, 2030"},
		{"en-US", ical.Recurrence{Every: ical.RepeatsYearly, Interval: 1, Count: 1}, "Every year once"},
		{"en-US", ical.Recurrence{Every: ical.RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Tuesday}, Nth: 7}, "On a custom schedule"},
	} {
		got := say(c.lang).Repeats(c.r, tokyo)
		if got != c.want || strings.ContainsAny(got, "\u2068\u2069") {
			t.Errorf("%s says %+v as %q, want %q", c.lang, c.r, got, c.want)
		}
	}
}
