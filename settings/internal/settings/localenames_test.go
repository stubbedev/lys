package settings

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/glibclocale"
	"github.com/stubbedev/lys/lib/posixlocale"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

func TestALocaleReadsAsItsLanguageAndCountry(t *testing.T) {
	en := display.Tags(language.English)
	for name, want := range map[string]string{
		"de_DE.UTF-8":      "German (Germany)",
		"pt_PT.utf8":       "European Portuguese",
		"de_DE.ISO-8859-1": "German (Germany) (de_DE.ISO-8859-1)",
		"not a locale":     "not a locale",
	} {
		if got := localeLabel(en, name); got != want {
			t.Errorf("%q reads %q, want %q", name, got, want)
		}
	}
}

func TestLocalesAreListedByTheirNames(t *testing.T) {
	l := labelLocales([]string{"sv_SE.UTF-8", "de_DE.UTF-8", "en_GB.UTF-8"})
	if len(l.names) != 3 || len(l.labels) != 3 {
		t.Fatalf("%q %q", l.names, l.labels)
	}
	if !slices.IsSorted(l.labels) {
		t.Errorf("labels are not in order: %q", l.labels)
	}
	for i, n := range l.names {
		if localeLabel(display.Tags(interfaceLanguage()), n) != l.labels[i] {
			t.Errorf("%s lost its label", n)
		}
	}
}

func TestALocaleIsFoundWhateverItsCodesetIsSpelledAs(t *testing.T) {
	l := labelLocales([]string{"sv_SE.UTF-8", "de_DE.UTF-8", "en_GB.UTF-8"})
	for _, name := range []string{"de_DE.UTF-8", "de_DE.utf8"} {
		if i := l.index(name); i < 0 || l.names[i] != "de_DE.UTF-8" {
			t.Errorf("%s is found at %d in %q, want de_DE.UTF-8's place", name, i, l.names)
		}
	}
	for _, name := range []string{"fr_FR.UTF-8", "", "de_DE"} {
		if i := l.index(name); i != -1 {
			t.Errorf("%q is found at %d, want -1: it is not listed", name, i)
		}
	}
}

// manyLocales are n distinct locale names whose labels the display
// tables know.
func manyLocales(n int) []string {
	langs := []string{"de", "en", "fr", "es", "it", "pt", "sv", "nl", "pl", "da", "fi", "nb", "cs", "hu", "ro", "tr", "el", "ru", "uk", "ja"}
	regions := []string{"DE", "US", "FR", "ES", "IT", "PT", "SE", "NL", "PL", "DK", "FI", "NO", "CZ", "HU", "RO", "TR", "GR", "RU", "UA", "JP"}
	names := make([]string, 0, n)
	for _, l := range langs {
		for _, r := range regions {
			if len(names) == n {
				return names
			}
			names = append(names, l+"_"+r+".UTF-8")
		}
	}
	return names
}

func TestLabellingLocalesCostsAFewAllocationsEach(t *testing.T) {
	names := manyLocales(400)
	labelLocales(names[:10])
	allocs := testbuild.Mallocs(func() { labelLocales(names) })
	if limit := uint64(13 * len(names)); testbuild.AllocBudgetsHold && allocs > limit {
		t.Errorf("labelling %d locales allocates %d times, budget %d", len(names), allocs, limit)
	}
}

// localeDirs is a locale directory holding the locales names, each with
// just the file that lists it.
func localeDirs(t *testing.T, names []string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n, posixlocale.Identification), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTheRegionPageLabelsItsLocalesOffTheWindowsThread(t *testing.T) {
	names := manyLocales(400)
	k := testKit(t, "")
	k.host.locales = glibclocale.NewSource("", localeDirs(t, names))
	var background, window []func()
	k.background = func(fn func()) { background = append(background, fn) }
	k.invoke = func(fn func()) { window = append(window, fn) }
	spec, ok := pageByID(layout(k.store.svc.Config(), k.parts), regionID)
	if !ok {
		t.Fatal("no region page")
	}
	p := buildPage(k, spec)
	defer p.close()
	for len(background) > 0 {
		work := background[0]
		background = background[1:]
		work()
	}
	if len(window) == 0 {
		t.Fatal("the region page's listings handed the window nothing to show")
	}
	allocs := testbuild.Mallocs(func() {
		for _, show := range window {
			show()
		}
	})
	if limit := uint64(2000); testbuild.AllocBudgetsHold && allocs > limit {
		t.Errorf("showing %d locales allocates %d times on the window's thread, budget %d", len(names), allocs, limit)
	}
	layOutAt(p, 900)
	dropdowns := treetest.All[*widget.Dropdown](p)
	if len(dropdowns) != len(userFormats) {
		t.Fatalf("the region page shows %d dropdowns, want one per format, %d", len(dropdowns), len(userFormats))
	}
	for _, d := range dropdowns {
		if got := len(d.Items()); got != len(names)+1 {
			t.Errorf("a format lists %d choices, want the %d locales and the session's own", got, len(names))
		}
	}
}
