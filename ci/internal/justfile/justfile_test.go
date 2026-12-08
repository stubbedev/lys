package justfile

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// A recipe's body is its indented lines, blank lines within it kept, up
// to the next recipe or unindented line; the recipes are named, the
// assignments not.
func TestRecipesAndTheirBodies(t *testing.T) {
	justfile := "go := \"go\"\n\ntest:\n    go test ./...\n\n    echo done\n# race\nrace arg=\"x\":\n    go test -race $X\nlater := 1\n"
	if got, want := RecipeBody(justfile, "race"), "    go test -race $X\n"; got != want {
		t.Errorf("race = %q, want %q", got, want)
	}
	if got, want := RecipeBody(justfile, "test"), "    go test ./...\n\n    echo done\n"; got != want {
		t.Errorf("test = %q, want %q", got, want)
	}
	if got := RecipeBody(justfile, "none"); got != "" {
		t.Errorf("a missing recipe's body is %q", got)
	}
	if got := Recipes(justfile); !slices.Equal(got, []string{"test", "race"}) {
		t.Errorf("the recipes are %q", got)
	}
}

func TestTheRecipeMatcherFindsRecipesAndSkipsAssignments(t *testing.T) {
	justfile := "set shell := [\"bash\", \"-c\"]\ntest_dir := \"/tmp/a: b\"\ntest *args:\n    go test\nrace:\n    go test -race\n[private]\nwrite-baselines args=\"\":\ninitramfs-tools image=\"ubuntu:24.04\":\n"
	if got, want := Recipes(justfile), []string{"test", "race", "write-baselines", "initramfs-tools"}; !slices.Equal(got, want) {
		t.Fatalf("recipes %v, want %v", got, want)
	}
}

func TestTheDistRecipeNamesWhatAComponentsPackagesAreBuiltFrom(t *testing.T) {
	justfile := "build:\n    go build ./...\n\n# The release binaries.\ndist:\n" +
		"    just --justfile ../packaging/justfile --working-directory \"{{ justfile_directory() }}\" go-build {{ dist }} ./cmd/lys-wm ../shell/cmd/xdg-open\n" +
		"    just --justfile ../packaging/justfile --working-directory \"{{ justfile_directory() }}\" go-build-in ../desktop/dochelper/goenv.json dist ../desktop/cmd/lys-docthumb\n" +
		"    go tool install-icons dist/icons\n" +
		"archive:\n    just --justfile ../packaging/justfile go-build dist ./cmd/elsewhere\n"
	got, err := ReadDist("wm", justfile)
	want := Dist{Packages: []string{"desktop/cmd/lys-docthumb", "shell/cmd/xdg-open", "wm/cmd/lys-wm"}, Envs: []string{"desktop/dochelper/goenv.json"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("ReadDist = %q, %v; want %q", got, err, want)
	}
}

func TestADistRecipeThatBuildsNoPackageOrBuildsOutsideIsRefused(t *testing.T) {
	for justfile, want := range map[string]string{
		"build:\n    go build ./...\n":                             "has no dist recipe",
		"dist:\n    go tool install-icons dist\n":                  "builds no Go package through go-build or go-build-in",
		"dist:\n    just go-build dist\n":                          "runs go-build with no package",
		"dist:\n    just go-build-in\n":                            "runs go-build-in with no environment file",
		"dist:\n    just go-build dist cmd/x\n":                    `builds "cmd/x", which is no path relative to wm/`,
		"dist:\n    just go-build dist ../../elsewhere/cmd/x\n":    "outside the repository",
		"dist:\n    just go-build-in /etc/env.json dist ./cmd/x\n": `builds "/etc/env.json"`,
	} {
		if _, err := ReadDist("wm", justfile); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ReadDist(%q) = %v, want an error saying %s", justfile, err, want)
		}
	}
}
