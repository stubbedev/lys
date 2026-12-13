package confined_test

import (
	"bytes"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// confinedPaths are the packages only the helper links: this one, the
// colour transform of profile tables, and the 3D model readers.
var confinedPaths = []string{"github.com/stubbedev/lys/desktop/imagedecode/confined", "github.com/stubbedev/lys/lib/icc/lut", "github.com/stubbedev/lys/desktop/model"}

// deps are the packages pkg links.
func deps(t *testing.T, pkg string) []string {
	t.Helper()
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("the go tool is needed to list the import graph: %v", err)
	}
	list := exec.Command(gobin, "list", "-deps", pkg)
	var stderr bytes.Buffer
	list.Stderr = &stderr
	out, err := list.Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v: %s", pkg, err, stderr.Bytes())
	}
	return strings.Fields(string(out))
}

// Only lys-docthumb links the confined decoders, the colour transform
// of profile tables (lib/icc/lut) and the 3D model readers
// (desktop/model): the preview, the thumbnailer, dochelper and the
// programs that show pictures do not, so no long-running process parses
// these formats, a profile past a matrix and curves, or a model.
func TestOnlyTheHelperLinksTheConfinedDecoders(t *testing.T) {
	helper := deps(t, "github.com/stubbedev/lys/desktop/cmd/lys-docthumb")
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
		linked := deps(t, pkg)
		for _, confined := range confinedPaths {
			if slices.Contains(linked, confined) {
				t.Errorf("%s links %s", pkg, confined)
			}
		}
	}
}
