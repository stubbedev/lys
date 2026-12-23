package resources_test

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/resources"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/gpa"
	"github.com/stubbedev/lys/lib/icons/iconconst"
	"github.com/stubbedev/lys/lib/icons/iconname"
)

// brandIcons are the bundled logos Simple Icons lacks, which lys draws
// itself.
var brandIcons = []string{symbolic.LysFastmail}

// catalog is the slug list of one release of a source, pinned in
// testdata: the release on its first line, a slug per line after.
type catalog struct {
	release string
	slugs   map[string]bool
}

func readCatalog(t *testing.T, file, pkg string) catalog {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	release, list, ok := strings.Cut(string(raw), "\n")
	if !ok || !strings.HasPrefix(release, pkg+" ") {
		t.Fatalf("%s starts with %q, want the %s release it lists", file, release, pkg)
	}
	slugs := map[string]bool{}
	for slug := range strings.FieldsSeq(list) {
		slugs[slug] = true
	}
	return catalog{release: release, slugs: slugs}
}

const (
	lucideCatalog      = "testdata/lucide-icons.txt"
	simpleIconsCatalog = "testdata/simple-icons.txt"
)

func lucideSlugs(t *testing.T) catalog { return readCatalog(t, lucideCatalog, "lucide-static") }

func simpleIconsSlugs(t *testing.T) catalog {
	return readCatalog(t, simpleIconsCatalog, "simple-icons")
}

func bundledNames(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
	}
	return names
}

func TestSymbolicNamesTheBundledIcons(t *testing.T) {
	iconconst.Require(t, "symbolic/symbolic_gen.go", iconconst.Set{
		Package:  "symbolic",
		Icons:    bundledNames(t),
		Prefixes: []iconconst.Prefix{{Icon: icons.Lucide.Prefix + "-"}, {Icon: icons.SimpleIcons.Prefix + "-", Go: "Logo"}},
	})
}

func sourceSlug(source icons.Source, name string) (string, bool) {
	plain, _ := iconname.CutSymbolic(name)
	return strings.CutPrefix(plain, source.Prefix+"-")
}

// Every bundled Lucide glyph is one Lucide publishes, so the source's
// URL serves it and installing it from Lucide succeeds: the catalog is
// the icon list of a lucide-static release, and lys's animated icons
// exist nowhere else.
func TestBundledLucideIconsResolveAtLucide(t *testing.T) {
	cat := lucideSlugs(t)
	for _, name := range bundledNames(t) {
		slug, ok := sourceSlug(icons.Lucide, name)
		if !ok || gpa.IsStateful([]byte(bundledIcon(t, name))) {
			continue
		}
		if !cat.slugs[slug] {
			t.Errorf("%s is no icon of %s, so %s serves none: re-source it, or refresh %s from https://unpkg.com/lucide-static@latest/icons/?meta if a newer Lucide has it", name, cat.release, icons.Lucide.CDNURL(slug), lucideCatalog)
		}
	}
}

// unservedBrands are the problems with the si- icons among names
// against cat, the icon list of Simple Icons' latest release: an
// unpinned slug the release lacks has no URL that serves it, and a
// pinned slug the release has is fetched from an older release for
// nothing.
func unservedBrands(names []string, cat catalog) []string {
	var problems []string
	for _, name := range names {
		slug, ok := sourceSlug(icons.SimpleIcons, name)
		if !ok {
			continue
		}
		pinned, isPinned := icons.SimpleIcons.PinnedRelease(slug)
		switch {
		case isPinned && cat.slugs[slug]:
			problems = append(problems, fmt.Sprintf("%s is pinned to simple-icons %s, yet %s has it: drop the pin", name, pinned, cat.release))
		case !isPinned && !cat.slugs[slug]:
			problems = append(problems, fmt.Sprintf("%s is no icon of %s, so %s serves none: pin it to the last release with it, or refresh %s from https://unpkg.com/simple-icons@latest/icons/?meta if a newer release has it", name, cat.release, icons.SimpleIcons.CDNURL(slug), simpleIconsCatalog))
		}
	}
	return problems
}

// Every bundled Simple Icons brand is one Simple Icons serves at the
// URL `lysctl icon install` fetches: the latest release's, or for a
// brand it dropped, the last release that had it.
func TestBundledBrandsResolveAtSimpleIcons(t *testing.T) {
	for _, problem := range unservedBrands(bundledNames(t), simpleIconsSlugs(t)) {
		t.Error(problem)
	}
}

func TestADroppedBrandMustBePinnedAndAPublishedOneMustNot(t *testing.T) {
	cat := catalog{release: "simple-icons 0.0.0", slugs: map[string]bool{"gmail": true, "slack": true}}
	names := []string{symbolic.LogoGmail, symbolic.LogoSlack, symbolic.LogoYahoo, "si-dropped-symbolic", symbolic.Mail}
	got := unservedBrands(names, cat)
	if len(got) != 2 || !strings.HasPrefix(got[0], "si-slack-symbolic is pinned") || !strings.HasPrefix(got[1], "si-dropped-symbolic is no icon") {
		t.Errorf("problems = %q, want the needless pin of slack and the unpinned dropped brand", got)
	}
}

// lys's own icons are ones no source publishes: one a source has is
// taken from that source under its prefix.
func TestLysOwnIconsAreNoSourcesIcons(t *testing.T) {
	catalogs := []struct {
		source icons.Source
		catalog
	}{{icons.Lucide, lucideSlugs(t)}, {icons.SimpleIcons, simpleIconsSlugs(t)}}
	own := 0
	for _, name := range bundledNames(t) {
		plain, _ := iconname.CutSymbolic(name)
		slug, ok := strings.CutPrefix(plain, icons.OwnPrefix+"-")
		if !ok {
			continue
		}
		own++
		for _, c := range catalogs {
			if c.slugs[slug] {
				t.Errorf("%s is lys's own, yet %s publishes it: bundle it as %s", name, c.release, c.source.InstalledName(slug))
			}
		}
	}
	if own == 0 {
		t.Fatal("the bundle holds none of lys's own icons, so the prefix is wrong")
	}
}

// The bundle is Lucide's UI glyphs, lys's own and brand logos only:
// Lucide has no brands, so those are Simple Icons' and the logos it
// lacks.
func TestBundledIconsAreLucideOrBrands(t *testing.T) {
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		if strings.HasPrefix(name, icons.Lucide.Prefix+"-") || strings.HasPrefix(name, icons.OwnPrefix+"-") || isBrand(name) {
			continue
		}
		t.Errorf("%s is neither Lucide, lys's own nor a brand logo", name)
	}
}

// Each icon set the bundle draws from ships its licence beside it, and
// no licence outlives its set.
func TestBundledLicencesMatchTheSets(t *testing.T) {
	entries, err := os.ReadDir("icons")
	if err != nil {
		t.Fatal(err)
	}
	var licences []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), "-LICENSE") {
			licences = append(licences, e.Name())
		}
	}
	if want := []string{"LUCIDE-LICENSE", "SIMPLE-ICONS-LICENSE"}; !slices.Equal(licences, want) {
		t.Errorf("licences = %v, want %v", licences, want)
	}
}

func bundledIcon(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(resources.Icons, path.Join(resources.IconsDir, name+".svg"))
	if err != nil {
		t.Fatalf("the bundle holds no %s: %v", name, err)
	}
	return string(data)
}

func formatMarker() string { return fmt.Sprintf("<?lys-format %d?>\n", icons.FormatVersion) }

func TestBundledSymbolicIconsCarryTheCurrentFormat(t *testing.T) {
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		svg := bundledIcon(t, name)
		if gpa.IsStateful([]byte(svg)) {
			continue
		}
		if !strings.HasPrefix(svg, formatMarker()) || !strings.Contains(svg, "gpa:version='1'") {
			t.Errorf("%s is no conversion in lys's format %d at gpa:version 1", name, icons.FormatVersion)
		}
	}
}

func isBrand(name string) bool {
	return strings.HasPrefix(name, icons.SimpleIcons.Prefix+"-") || slices.Contains(brandIcons, name)
}

func strokeSourced(svg string) bool {
	_, source, ok := strings.Cut(svg, "<metadata>")
	return ok && strings.Contains(source, "</metadata>") && strings.Contains(source, "stroke-width=")
}

// Lucide draws every glyph with strokes, so each of its conversions
// carries the stroke source its strokes snap from; brand logos are
// filled outlines by design and carry none.
func TestBundledLucideIconsCarryTheirStrokeSourceAndBrandsAreFillOnly(t *testing.T) {
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		svg := bundledIcon(t, name)
		if gpa.IsStateful([]byte(svg)) {
			continue
		}
		switch sourced := strokeSourced(svg); {
		case isBrand(name) && sourced:
			t.Errorf("%s is a brand logo, filled by design, yet carries a stroke source", name)
		case !isBrand(name) && !sourced:
			t.Errorf("%s is a Lucide glyph without the stroke source to snap its strokes from", name)
		}
	}
}
