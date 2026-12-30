package locale

import (
	"regexp"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
)

func TestOwnMessagesAndTheConfigsLabelsResolveTogether(t *testing.T) {
	available, err := Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range available {
		l, err := i18n.Select(Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		if !l.Has("wm-gaps-inner") {
			t.Errorf("%s: no lys-wm label", lang)
		}
		if !l.Has("app-name") {
			t.Errorf("%s: no message of lys-shell's config domain", lang)
		}
	}
}

// sentenceReasons are the messages whose $reason, $error or $err is
// always a localized sentence, never an error's own text.
var sentenceReasons = []string{"settings-sleep-detail-auto-suspends"}

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, Assets(), "settings-title", sentenceReasons...)
}

// Placeholders read as an identifier ("id", "label", "value") rather than
// as words saying what goes in the field. Every placeholder of every
// language opens with a capital, as the field's words do.
func TestEveryPlaceholderReadsAsWords(t *testing.T) {
	available, err := Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range available {
		src, err := Assets().Source(lang.String())
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(src) {
			id, text, ok := strings.Cut(strings.TrimSpace(line), " = ")
			if !ok || !strings.HasSuffix(id, "-placeholder") {
				continue
			}
			if first, _ := utf8.DecodeRuneInString(text); unicode.IsLower(first) {
				t.Errorf("%s: %s reads %q", lang, id, text)
			}
		}
	}
}

// The pages of the apps and of what they share address the user the same way in
// a language that has two.
func TestThePagesOfTheAppsAddressTheUserInOneWay(t *testing.T) {
	of := regexp.MustCompile(`^settings-(section-|link-)?(accounts|agents|calendar|contacts|notes)\b`)
	for lang, other := range map[string]*regexp.Regexp{
		"de": regexp.MustCompile(`(?i)(^|[^\pL])(du|dich|dir|dein\pL*)([^\pL]|$)`),
		"es": regexp.MustCompile(`(?i)(^|[^\pL])usted([^\pL]|$)`),
		"nl": regexp.MustCompile(`(^|[^\pL])([Uu]|[Uu]w|[Uu]zelf)([^\pL]|$)`),
	} {
		src, err := Assets().Source(lang)
		if err != nil {
			t.Fatal(err)
		}
		asked, id := 0, ""
		for line := range strings.Lines(src) {
			if key, _, ok := strings.Cut(line, " = "); ok && !strings.HasPrefix(line, " ") {
				id = key
			}
			if !of.MatchString(id) {
				continue
			}
			asked++
			if _, text, ok := strings.Cut(line, " = "); ok && other.MatchString(text) {
				t.Errorf("%s: %s reads %q", lang, id, strings.TrimSpace(text))
			}
		}
		if asked == 0 {
			t.Errorf("%s: no messages of these pages", lang)
		}
	}
}
