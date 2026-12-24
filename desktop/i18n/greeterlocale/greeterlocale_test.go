package greeterlocale

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
)

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, Assets(), "greeter-username")
}

func TestMessagesResolveInTheirLanguageOrInEnglish(t *testing.T) {
	load := func(lang string) *i18n.Loader {
		l, err := i18n.Select(Assets(), []i18n.LangID{i18n.MustLangID(lang)})
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	fr, ja := load("fr-FR"), load("ja-JP")
	for _, c := range []struct {
		got, want string
	}{
		{fr.Get("greeter-login-incorrect"), "Nom d'utilisateur ou mot de passe incorrect"},
		{fr.Get("greeter-username"), "Nom d'utilisateur"},
		{ja.Get("greeter-caps-lock"), "Caps Lock is on"},
		{ja.Get("greeter-greetd-unavailable"), "greetd unavailable"},
		{ja.Get("greeter-login-incorrect"), "Incorrect username or password"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if ja.Has("lock-nothing") {
		t.Error("the greeter carries a message of another domain")
	}
	if got := ja.Get("lock-nothing"); got == "" {
		t.Error("a missing id came back empty, want the no-localization marker")
	}
}
