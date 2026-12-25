package docrender

import (
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/third_party/folio/html"
)

// A line of a document composed is labelled in the reader's language.
func TestALabelIsSaidInTheReadersLanguage(t *testing.T) {
	say := func(lang string) html.Words {
		t.Helper()
		o, err := Options(time.UTC, []i18n.LangID{i18n.MustLangID(lang)})
		if err != nil {
			t.Fatal(err)
		}
		return o.Words
	}
	if got := say("fr").Label(html.LabelAttendees); got != "Participants :" {
		t.Errorf("fr labels the attendees %q", got)
	}
	for l := html.LabelWhen; l <= html.LabelNotYetValid; l++ {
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
