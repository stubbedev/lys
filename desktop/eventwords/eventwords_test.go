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
	for _, c := range []struct{ lang, rule, want string }{
		{"de", "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO;UNTIL=20260630T200000Z", "Alle 2 Wochen am Montag, Mittwoch bis 01.07.2026"},
		{"de", "FREQ=MONTHLY;BYDAY=-1FR", "Jeden Monat am letzten Freitag"},
		{"de", "FREQ=DAILY;COUNT=5", "Jeden Tag 5-mal"},
		{"de", "FREQ=HOURLY", "Nach eigenem Zeitplan"},
		{"en-US", "FREQ=WEEKLY;BYDAY=FR;WKST=SU", "Every week on Friday"},
		{"en-US", "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=15", "Every 3 months on day 15"},
		{"en-US", "FREQ=MONTHLY;BYDAY=2TU", "Every month on the second Tuesday"},
		{"en-US", "FREQ=YEARLY;UNTIL=20300101", "Every year until Jan 1, 2030"},
		{"en-US", "FREQ=YEARLY;COUNT=1", "Every year once"},
		{"en-US", "FREQ=YEARLY;BYMONTH=3;INTERVAL=4", "Every 4 years"},
		{"en-US", "FREQ=MONTHLY;BYDAY=7TU", "On a custom schedule"},
		{"en-US", "FREQ=MONTHLY;BYDAY=MO,TU", "On a custom schedule"},
		{"en-US", "FREQ=MONTHLY;BYDAY=1MO,3MO", "On a custom schedule"},
		{"en-US", "FREQ=MONTHLY;BYDAY=1MO;BYSETPOS=1", "On a custom schedule"},
		{"en-US", "FREQ=MONTHLY;BYDAY=1MO;BYMONTHDAY=3", "On a custom schedule"},
		{"en-US", "FREQ=MONTHLY;BYMONTHDAY=-1", "On a custom schedule"},
		{"en-US", "FREQ=MONTHLY;BYMONTHDAY=1,15", "On a custom schedule"},
		{"en-US", "FREQ=YEARLY;BYMONTH=3,4", "On a custom schedule"},
		{"en-US", "FREQ=YEARLY;BYDAY=20MO", "On a custom schedule"},
		{"en-US", "FREQ=DAILY;BYDAY=MO", "On a custom schedule"},
		{"en-US", "FREQ=DAILY;BYHOUR=9", "On a custom schedule"},
		{"en-US", "", "On a custom schedule"},
	} {
		// A rule that does not read is the zero Rule.
		r, err := ical.ParseRule(c.rule, tokyo)
		if (err != nil) != (c.rule == "") {
			t.Fatal(err)
		}
		got := say(c.lang).Repeats(r, tokyo)
		if got != c.want || strings.ContainsAny(got, "\u2068\u2069") {
			t.Errorf("%s says %s as %q, want %q", c.lang, c.rule, got, c.want)
		}
	}
}
