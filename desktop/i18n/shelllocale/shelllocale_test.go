package shelllocale

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
)

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, Assets(), "osd-brightness", "weather-stale")
}

func load(t *testing.T, requested ...string) *i18n.Loader {
	t.Helper()
	var langs []i18n.LangID
	for _, r := range requested {
		langs = append(langs, i18n.MustLangID(r))
	}
	l, err := i18n.Select(Assets(), langs)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func iso(s string) string { return "\u2068" + s + "\u2069" }

func TestMessagesResolveInTheirLanguage(t *testing.T) {
	en, de, es, fr, it := load(t, "en-US"), load(t, "de"), load(t, "es"), load(t, "fr-FR"), load(t, "it")
	for _, c := range []struct {
		got, want string
	}{
		{en.Get("osd-brightness"), "Brightness"},
		{en.Get("bar-bluetooth-connected-count", i18n.Int("count", 3)), iso("3") + " Connected"},
		{en.Get("osd-toggle-on", i18n.Str("label", "Caps Lock")), iso("Caps Lock") + " On"},
		{fr.Get("osd-toggle-on", i18n.Str("label", "Verr. Maj")), iso("Verr. Maj") + " activé"},
		{fr.Get("bar-bluetooth-disabled"), "Désactivé"},
		{en.Get("lock-failed-attempts", i18n.Int("count", 1)), "Incorrect password — " + iso("1") + " failed attempt"},
		{en.Get("lock-failed-attempts", i18n.Int("count", 3)), "Incorrect password — " + iso("3") + " failed attempts"},
		{de.Get("lock-failed-attempts", i18n.Int("count", 1)), "Falsches Passwort – " + iso("1") + " Fehlversuch"},
		{es.Get("lock-failed-attempts", i18n.Int("count", 1000000)), "Contraseña incorrecta — " + iso("1000000") + " de intentos fallidos"},
		{en.Get("dropdown-bitwarden-generator-passphrase-caption", i18n.Int("words", 1)), iso("1") + " word"},
		{en.Get("dropdown-bitwarden-generator-password-caption", i18n.Int("length", 1), i18n.Str("charsets", "a-z")), iso("1") + " character: " + iso("a-z")},
		{en.Get("dropdown-bitwarden-more", i18n.Int("shown", 50), i18n.Int("total", 51)), "Showing " + iso("50") + " of " + iso("51") + " items. Search to narrow them down."},
		{en.Get("dropdown-bitwarden-send-accesses-of", i18n.Int("opened", 0), i18n.Int("max", 1)), "opened " + iso("0") + " of " + iso("1") + " time"},
		{en.Get("dropdown-bluetooth-pairing-entering", i18n.Int("entered", 0), i18n.Int("total", 1)), iso("0") + " of " + iso("1") + " digit entered"},
		{it.Get("notification-dropdown-group-more", i18n.Int("count", 1)), "Ancora " + iso("1")},
		{it.Get("notification-dropdown-group-more", i18n.Int("count", 2)), "Altre " + iso("2")},
		{de.Get("mail-notification-arrived", i18n.Int("new", 1), i18n.Int("count", 1)), iso(iso("1")+" neue Nachricht") + " (" + iso(iso("1")+" ungelesen") + ")"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if got, other := en.Get("lock-failed-attempts", i18n.Str("count", "1")), en.Get("lock-failed-attempts", i18n.Int("count", 1)); got == other {
		t.Errorf("a count passed as text %q selects like a number", got)
	}
}

func TestTheFrenchLauncherElidesBeforeAVowel(t *testing.T) {
	if failed := load(t, "fr-FR").Get("launcher-failed", i18n.Str("what", "Alacritty")); strings.Contains(failed, "de Alacritty") {
		t.Errorf("launcher-failed does not elide before a vowel: %q", failed)
	}
}

func TestTFormatsADesktopMessage(t *testing.T) {
	if got := T("osd-toggle-on", i18n.Str("label", "x")); !strings.Contains(got, iso("x")) {
		t.Errorf("T = %q, want the label isolated in it", got)
	}
	if got := T("no-such-message"); !strings.HasPrefix(got, "No localization") {
		t.Errorf("a missing message reads %q, want the no-localization marker", got)
	}
}
