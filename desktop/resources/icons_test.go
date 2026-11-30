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

// The bundle is Lucide's UI glyphs and brand logos only: Lucide has no
// brands, so those are Simple Icons' and the distro logos it lacks.
func TestBundledIconsAreLucideOrBrands(t *testing.T) {
	entries, err := fs.ReadDir(resources.Icons, resources.IconsDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), path.Ext(e.Name()))
		if strings.HasPrefix(name, "ld-") || strings.HasPrefix(name, "si-") || slices.Contains(brandIcons, name) {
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

func TestTheAccessibilityIconIsAStrokeSourcedConversion(t *testing.T) {
	svg := bundledIcon(t, "ld-accessibility-symbolic")
	if !strings.HasPrefix(svg, formatMarker()) {
		t.Errorf("ld-accessibility-symbolic does not start with %q", formatMarker())
	}
	_, source, ok := strings.Cut(svg, "<metadata>")
	if !ok || !strings.Contains(source, "</metadata>") || !strings.Contains(source, "stroke-width=") {
		t.Error("ld-accessibility-symbolic carries no stroke source to snap its strokes from")
	}
}
