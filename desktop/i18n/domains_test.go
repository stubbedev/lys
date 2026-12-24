package i18n_test

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/greeterlocale"
	"github.com/stubbedev/lys/desktop/i18n/i18ntest"
	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

func TestNoIDIsDefinedInTwoDomains(t *testing.T) {
	defined := map[string]string{}
	for _, domain := range []struct {
		name   string
		assets i18n.Assets
	}{
		{"greeter", greeterlocale.Assets()},
		{"settings", settingslocale.Assets()},
		{"shell", shelllocale.Assets()},
	} {
		src, err := domain.assets.Source(i18n.Fallback.String())
		if err != nil {
			t.Fatalf("%s: %v", domain.name, err)
		}
		ids := i18ntest.IDs(src)
		if len(ids) == 0 {
			t.Errorf("the %s domain defines nothing", domain.name)
		}
		for _, id := range ids {
			if first, dup := defined[id]; dup {
				t.Errorf("%s is defined in both the %s and the %s domain", id, first, domain.name)
				continue
			}
			defined[id] = domain.name
		}
	}
}
