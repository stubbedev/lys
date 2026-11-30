package main

import (
	"go/build"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/srcroot"
)

// linked is every package of the module that the package in dir links,
// directly or not, by its path under the module root, as the build of
// this system selects its files.
func linked(t *testing.T, root, module, dir string) []string {
	t.Helper()
	seen := map[string]bool{}
	var walk func(rel string)
	walk = func(rel string) {
		if seen[rel] {
			return
		}
		seen[rel] = true
		pkg, err := build.Default.ImportDir(filepath.Join(root, rel), 0)
		if err != nil {
			t.Fatalf("read the package in %s: %v", rel, err)
		}
		for _, imp := range pkg.Imports {
			if dep, ok := strings.CutPrefix(imp, module+"/"); ok {
				walk(dep)
			}
		}
	}
	walk(dir)
	return slices.Sorted(func(yield func(string) bool) {
		for rel := range seen {
			if !yield(rel) {
				return
			}
		}
	})
}

// xdg-open runs for every file a session opens, so it links what opening
// needs and none of the shell or the UI toolkit: the launcher's terminal
// lookup alone once made it four times its size.
func TestXdgOpenLinksNeitherTheShellNorTheToolkit(t *testing.T) {
	root, module, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	const self = "shell/cmd/xdg-open"
	deps := linked(t, root, module, self)
	for _, want := range []string{self, "desktop/opener", "desktop/terminal", "desktop/spawn", "lib/portalrequest"} {
		if !slices.Contains(deps, want) {
			t.Errorf("xdg-open links %q, which lacks %s: the walk missed it", deps, want)
		}
	}
	for _, dep := range deps {
		if dep != self && (strings.HasPrefix(dep, "shell/") || strings.HasPrefix(dep, "ui/") || strings.HasPrefix(dep, "desktop/shell/")) {
			t.Errorf("xdg-open links %s", dep)
		}
	}
}

func TestTheImportWalkFindsTheLauncherWhereItIsLinked(t *testing.T) {
	root, module, err := srcroot.Module(".")
	if err != nil {
		t.Fatal(err)
	}
	if deps := linked(t, root, module, "shell/service/launcher/search"); !slices.Contains(deps, "shell/service/launcher") {
		t.Errorf("the launcher's search links %q, which lacks the launcher", deps)
	}
}
