package iconscheck_test

import (
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
	"github.com/stubbedev/lys/lib/srcroot"
)

// goFiles are the Go files below root, vendored third-party code aside.
func goFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "third_party", "testdata", ".git", "node_modules":
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".go") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Every icon the shell's code names, config defaults included, is one
// lys-shell bundles: none points at a set it no longer ships or at a desktop
// theme that may not be installed.
func TestEveryIconTheCodeNamesIsBundled(t *testing.T) {
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	named := symbolictest.Named(t, append(goFiles(t, filepath.Join(root, "shell")), goFiles(t, filepath.Join(root, "desktop"))...)...)
	if len(named) < 100 {
		t.Fatalf("found only %d icon names in the module; the scan is broken", len(named))
	}
	for _, icon := range slices.Sorted(maps.Keys(named)) {
		if !symbolictest.Bundled(icon) {
			t.Errorf("not bundled: %s at %s", icon, named[icon])
		}
	}
}
