package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/icons"
	"github.com/stubbedev/lys/desktop/resources/symbolic/symbolictest"
)

func listedIcons(t *testing.T) []string {
	t.Helper()
	list, err := os.ReadFile(filepath.Join("..", "..", "resources", "icons.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(list))
}

func TestEveryIconTheAppNamesIsOneItShips(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	listed, named := listedIcons(t), symbolictest.Named(t, files...)
	if len(named) == 0 {
		t.Fatal("found no icon names, so the scan is broken")
	}
	for icon, place := range named {
		if !slices.Contains(listed, icon) {
			t.Errorf("%s names %s, which resources/icons.txt does not list", place, icon)
		}
		if !icons.Bundled(icon) {
			t.Errorf("%s names %s, which the bundle does not hold", place, icon)
		}
	}
}
