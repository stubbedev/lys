package volumename

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	shelllocales "github.com/stubbedev/lys/desktop/i18n/locales/shell"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/shell/service/udisks"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func loaderFor(t *testing.T, locale string) *i18n.Loader {
	t.Helper()
	l, err := i18n.Select(i18n.NewAssets(shelllocales.FS), []i18n.LangID{i18n.MustLangID(locale)})
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestAnUnlabelledVolumeIsNamedBySizeInTheLocalesLanguageAndUnits(t *testing.T) {
	plain := udisks.Volume{Size: 16_000_000_000}
	locked := udisks.Volume{Size: 500_107_862_016, Locked: true}
	for _, c := range []struct {
		locale        string
		plain, locked string
	}{
		{"en-US", "16.0 GB Volume", "500.1 GB Encrypted Volume"},
		{"de", "Datenträger mit 16,0 GB", "Verschlüsselter Datenträger mit 500,1 GB"},
		{"fr", "Volume de 16,0 Go", "Volume chiffré de 500,1 Go"},
		{"nl", "Volume van 16,0 GB", "Versleuteld volume van 500,1 GB"},
	} {
		l := loaderFor(t, c.locale)
		if got := i18n.Unisolated(in(l, plain)); got != c.plain {
			t.Errorf("%s plain = %q, want %q", c.locale, got, c.plain)
		}
		if got := i18n.Unisolated(in(l, locked)); got != c.locked {
			t.Errorf("%s locked = %q, want %q", c.locale, got, c.locked)
		}
	}
}

func TestAVolumeOfUnknownSizeIsNamedWithoutOne(t *testing.T) {
	for locale, want := range map[string][2]string{
		"en-US": {"Volume", "Encrypted Volume"},
		"de":    {"Datenträger", "Verschlüsselter Datenträger"},
	} {
		l := loaderFor(t, locale)
		if got := in(l, udisks.Volume{}); got != want[0] {
			t.Errorf("%s plain = %q, want %q", locale, got, want[0])
		}
		if got := in(l, udisks.Volume{Locked: true}); got != want[1] {
			t.Errorf("%s locked = %q, want %q", locale, got, want[1])
		}
	}
}

func TestAVolumeIsSizedInDecimalNotBinaryUnits(t *testing.T) {
	got := i18n.Unisolated(in(loaderFor(t, "en-US"), udisks.Volume{Size: 1_000_000_000}))
	if got != "1.0 GB Volume" || strings.Contains(got, "GiB") {
		t.Errorf("a billion bytes = %q, want 1.0 GB, never GiB", got)
	}
}
