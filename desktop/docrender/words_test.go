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
	for l := html.LabelFrom; l <= html.LabelNotYetValid; l++ {
		if got := say("de").Label(l); got == "" || strings.Contains(got, "No localization") {
			t.Errorf("de labels %d %q", l, got)
		}
	}
	if got := say("de").Label(html.LabelExpired); got != "Abgelaufen" {
		t.Errorf("de says an expired certificate %q", got)
	}
	if got := say("pt").Label(html.LabelProtected); got != "Protegido por palavra-passe" {
		t.Errorf("pt says a protected part %q", got)
	}
	nl := say("nl")
	if got := nl.Label(html.LabelMobile) + " " + nl.Place(html.PlaceWork) + " " + nl.Day(time.Date(1990, 3, 2, 0, 0, 0, 0, time.UTC)); got != "Mobiel: werk 2 mrt 1990" {
		t.Errorf("nl says a contact's mobile, work and birthday as %q", got)
	}
}

// A localized value is chosen for the first of the reader's languages
// that has one, its language and region before its language alone, and
// is the plain value for none.
func TestALocalizedValueIsTheReadersLanguages(t *testing.T) {
	variants := map[string]string{"Name": "Site", "Name[de]": "Seite", "Name[de_AT]": "Seite in Wien", "Name[fr]": "Page"}
	for _, c := range []struct {
		langs []string
		want  string
	}{
		{[]string{"de-AT"}, "Seite in Wien"},
		{[]string{"de-CH"}, "Seite"},
		{[]string{"it", "fr"}, "Page"},
		{[]string{"nl"}, "Site"},
		{nil, "Site"},
	} {
		langs := make([]i18n.LangID, len(c.langs))
		for i, l := range c.langs {
			langs[i] = i18n.MustLangID(l)
		}
		o, err := Options(time.UTC, langs)
		if err != nil {
			t.Fatal(err)
		}
		if got := o.Words.Localized("Name", variants); got != c.want {
			t.Errorf("for %v the value is %q, want %q", c.langs, got, c.want)
		}
	}
}
