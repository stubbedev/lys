package iconscheck_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
	"github.com/stubbedev/lys/lib/srcroot"
)

// filesBelow are the files of a kind below root, vendored third-party code
// aside.
func filesBelow(t *testing.T, root, ext string) []string {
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
		if filepath.Ext(p) == ext {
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
	named := symbolictest.Named(t, append(filesBelow(t, filepath.Join(root, "shell"), ".go"), filesBelow(t, filepath.Join(root, "desktop"), ".go")...)...)
	if len(named) < 100 {
		t.Fatalf("found only %d icon names in the module; the scan is broken", len(named))
	}
	for _, icon := range slices.Sorted(maps.Keys(named)) {
		if !icons.Bundled(icon) {
			t.Errorf("not bundled: %s at %s", icon, named[icon])
		}
	}
}

// Every icon that the manual names out of the sets lys bundles from is
// bundled, so an example works as it is copied.
func TestEveryIconTheManualNamesIsBundled(t *testing.T) {
	root, _, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	pages := filesBelow(t, filepath.Join(root, "docs"), ".md")
	if len(pages) < 100 {
		t.Fatalf("found only %d pages", len(pages))
	}
	for _, page := range pages {
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, icon := range symbolictest.Unbundled(string(text)) {
			t.Errorf("%s names %s, which is not bundled", page, icon)
		}
	}
}
