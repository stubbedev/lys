package client

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"

	"github.com/stubbedev/lys/mail/internal/client/locale"
)

func TestTheCataloguesAreComplete(t *testing.T) {
	i18ntest.CheckAssets(t, locale.Assets(), "mail-remote-blocked")
}

func TestTheCountsTakeEveryLanguagesPluralForms(t *testing.T) {
	available, err := locale.Assets().Available()
	if err != nil {
		t.Fatal(err)
	}
	if len(available) != 7 {
		t.Fatalf("%d languages: %v", len(available), available)
	}
	for _, lang := range available {
		l, err := i18n.Select(locale.Assets(), []i18n.LangID{lang})
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"mail-unread-count", "mail-thread-count"} {
			one, many := l.Get(key, i18n.Int("count", 1)), l.Get(key, i18n.Int("count", 7))
			if one == many || !strings.Contains(many, "7") {
				t.Errorf("%s: %s reads %q for one and %q for seven", lang, key, one, many)
			}
		}
		if open := l.Get("mail-attachment-open", i18n.Str("name", "r.pdf"), i18n.Str("size", "9 B")); !strings.Contains(open, "r.pdf") || !strings.Contains(open, "9 B") {
			t.Errorf("%s: an attachment's button reads %q", lang, open)
		}
	}
}
