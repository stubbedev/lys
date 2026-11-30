package resources_test

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/resources"
)

// brandIcons are the bundled logos that are no Lucide glyph: Simple
// Icons' brands, and the distro logos Simple Icons lacks.
var brandIcons = []string{"cm-cachyos-symbolic", "cm-nobara-symbolic"}

// composedIcons are the bundled ld- glyphs lys composed from Lucide's
// parts, which Lucide does not publish.
var composedIcons = []string{"ld-circle-skip-forward-symbolic"}

const lucideCatalog = "testdata/lucide-icons.txt"

func lucideSlugs(t *testing.T) (string, map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile(lucideCatalog)
	if err != nil {
		t.Fatal(err)
	}
	release, list, ok := strings.Cut(string(raw), "\n")
	if !ok || !strings.HasPrefix(release, "lucide-static ") {
		t.Fatalf("%s starts with %q, want the lucide-static release it lists", lucideCatalog, release)
	}
	slugs := map[string]bool{}
	for slug := range strings.FieldsSeq(list) {
		slugs[slug] = true
	}
	return release, slugs
}

// Every bundled Lucide glyph is one Lucide publishes, so the source's
// URL serves it and installing it from Lucide succeeds: the catalog is
// the icon list of a lucide-static release, and lys's animated icons and
// its composed glyphs exist nowhere else.
func TestBundledLucideIconsResolveAtLucide(t *testing.T) {
	release, slugs := lucideSlugs(t)
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		slug, ok := strings.CutPrefix(strings.TrimSuffix(name, "-symbolic"), icons.Lucide.Prefix+"-")
		if !ok || slices.Contains(composedIcons, name) || render.IsStatefulSVG([]byte(bundledIcon(t, name))) {
			continue
		}
		if !slugs[slug] {
			t.Errorf("%s is no icon of %s, so %s serves none: re-source it, or refresh %s from https://unpkg.com/lucide-static@latest/icons/?meta if a newer Lucide has it", name, release, icons.Lucide.CDNURL(slug), lucideCatalog)
		}
	}
	for _, name := range composedIcons {
		slug := strings.TrimSuffix(strings.TrimPrefix(name, icons.Lucide.Prefix+"-"), "-symbolic")
		if slugs[slug] {
			t.Errorf("%s is listed as composed by lys, yet %s publishes it", name, release)
		}
		bundledIcon(t, name)
	}
}

// The bundle is Lucide's UI glyphs and brand logos only: Lucide has no
// brands, so those are Simple Icons' and the distro logos it lacks.
func TestBundledIconsAreLucideOrBrands(t *testing.T) {
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		if strings.HasPrefix(name, "ld-") || isBrand(name) {
			continue
		}
		t.Errorf("%s is neither Lucide nor a brand logo", name)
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
		if render.IsStatefulSVG([]byte(svg)) {
			continue
		}
		if !strings.HasPrefix(svg, formatMarker()) || !strings.Contains(svg, "gpa:version='1'") {
			t.Errorf("%s is no conversion in lys's format %d at gpa:version 1", name, icons.FormatVersion)
		}
	}
}

func isBrand(name string) bool {
	return strings.HasPrefix(name, "si-") || slices.Contains(brandIcons, name)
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
		if render.IsStatefulSVG([]byte(svg)) {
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
