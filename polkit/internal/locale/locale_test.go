package locale_test

import (
	"testing"
	"testing/fstest"

	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/polkit/internal/locale"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestEmbeddedGermanTranslatesEveryMessage(t *testing.T) {
	t.Parallel()

	c, err := locale.Load(locale.Embedded, env(map[string]string{posixlocale.LangEnv: "de_DE.UTF-8"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, m := range locale.Messages {
		if got := c.Get(m); got == "" || got == string(m) {
			t.Errorf("German %q = %q, want a translation", m, got)
		}
	}
}

func TestUnknownLocaleIsEnglish(t *testing.T) {
	t.Parallel()

	c, err := locale.Load(locale.Embedded, env(map[string]string{posixlocale.LangEnv: "xx_XX.UTF-8"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	for _, m := range locale.Messages {
		if got := c.Get(m); got != string(m) {
			t.Errorf("%q = %q, want it untranslated", m, got)
		}
	}
}

func TestBrokenCatalogFails(t *testing.T) {
	t.Parallel()

	fsys := fstest.MapFS{"de/LC_MESSAGES/" + locale.Domain + ".po": {Data: []byte("msgstr \"orphan\"\n\"dangling\n")}}
	if _, err := locale.Load(fsys, env(map[string]string{posixlocale.AllEnv: "de_DE.UTF-8"})); err == nil {
		t.Error("Load accepted a catalog that does not parse")
	}
}
