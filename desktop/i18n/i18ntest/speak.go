package i18ntest

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
)

// Messages are the assets of a package and where it takes its messages from.
type Messages struct {
	T      *func() *i18n.Loader
	Assets i18n.Assets
}

// Speak has messages be those of lang until the test ends.
func Speak(t testing.TB, lang string, messages ...Messages) {
	t.Helper()
	id, err := i18n.ParseLangID(lang)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range messages {
		l, err := i18n.Select(m.Assets, []i18n.LangID{id})
		if err != nil {
			t.Fatal(err)
		}
		own := *m.T
		t.Cleanup(func() { *m.T = own })
		*m.T = func() *i18n.Loader { return l }
	}
}
