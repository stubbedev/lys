package settingslocale

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/identity"
)

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, Assets(), "settings-bar-scale")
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

func TestMessagesResolve(t *testing.T) {
	en := load(t)
	for _, c := range []struct {
		got, want string
	}{
		{en.Get("settings-bar-scale"), "Scale"},
		{en.Attr("settings-bar-scale", "description"), "Bar-specific scale multiplier for spacing, radius, and other elements"},
		{en.Get("settings-animations-share-picker"), "Share Picker"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if got := Desktop().Get("app-name"); !strings.Contains(got, identity.Name) {
		t.Errorf("app-name = %q", got)
	}
}

func TestTheFrenchWebSearchURLKeepsItsLiteral(t *testing.T) {
	if got, want := load(t, "fr-FR").Attr("settings-launcher-search-web-url", "description"), `{query}`; !strings.Contains(got, want) {
		t.Errorf("the web search URL's description %q lost its literal %s", got, want)
	}
}

func TestEnglishIsTheEnglishMessageWhateverTheDesktopLanguage(t *testing.T) {
	t.Setenv("LANGUAGE", "fr")
	if got := English("settings-bar-scale"); got != "Scale" {
		t.Errorf("English = %q, want Scale", got)
	}
	defer func() {
		if recover() == nil {
			t.Error("a key the en-US settings lack did not panic")
		}
	}()
	English("settings-no-such-key")
}
