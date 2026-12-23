package confined_test

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// confinedPaths are the packages only the helper links: this one, the
// colour transform of profile tables, and the 3D model readers.
var confinedPaths = []string{"github.com/stubbedev/lys/desktop/imagedecode/confined", "github.com/stubbedev/lys/lib/icc/lut", "github.com/stubbedev/lys/desktop/model"}

// Only lys-docthumb links the confined decoders, the colour transform
// of profile tables (lib/icc/lut) and the 3D model readers
// (desktop/model): the preview, the thumbnailer, dochelper and the
// programs that show pictures do not, so no long-running process parses
// these formats, a profile past a matrix and curves, or a model.
func TestOnlyTheHelperLinksTheConfinedDecoders(t *testing.T) {
	helper := testbuild.Dependencies(t, "github.com/stubbedev/lys/desktop/cmd/lys-docthumb")
	for _, confined := range confinedPaths {
		if !slices.Contains(helper, confined) {
			t.Errorf("lys-docthumb does not link %s: the check below proves nothing", confined)
		}
	}
	for _, pkg := range []string{
		"github.com/stubbedev/lys/desktop/shell/preview",
		"github.com/stubbedev/lys/desktop/thumbnail",
		"github.com/stubbedev/lys/desktop/dochelper",
		"github.com/stubbedev/lys/desktop/imagedecode",
		"github.com/stubbedev/lys/desktop/imagedecode/helped",
		"github.com/stubbedev/lys/settings/cmd/lys-settings",
		"github.com/stubbedev/lys/shell/cmd/lys-shell",
		"github.com/stubbedev/lys/viewer/cmd/lys-viewer",
		"github.com/stubbedev/lys/files/cmd/lys-files",
	} {
		linked := testbuild.Dependencies(t, pkg)
		for _, confined := range confinedPaths {
			if slices.Contains(linked, confined) {
				t.Errorf("%s links %s", pkg, confined)
			}
		}
	}
}
