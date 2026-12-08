package confined_test

import (
	"bytes"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// confinedPath is this package's import path.
const confinedPath = "github.com/stubbedev/lys/desktop/imagedecode/confined"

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

// Only lys-docthumb links the confined decoders: the preview, the
// thumbnailer and the programs that show pictures do not, so no
// long-running process parses these formats.
func TestOnlyTheHelperLinksTheConfinedDecoders(t *testing.T) {
	if !slices.Contains(deps(t, "github.com/stubbedev/lys/desktop/cmd/lys-docthumb"), confinedPath) {
		t.Error("lys-docthumb does not link the confined decoders: the check below proves nothing")
	}
	for _, pkg := range []string{
		"github.com/stubbedev/lys/desktop/shell/preview",
		"github.com/stubbedev/lys/desktop/thumbnail",
		"github.com/stubbedev/lys/desktop/imagedecode",
		"github.com/stubbedev/lys/shell/cmd/lys-shell",
		"github.com/stubbedev/lys/viewer/cmd/lys-viewer",
		"github.com/stubbedev/lys/files/cmd/lys-files",
	} {
		if slices.Contains(deps(t, pkg), confinedPath) {
			t.Errorf("%s links the confined decoders", pkg)
		}
	}
}
