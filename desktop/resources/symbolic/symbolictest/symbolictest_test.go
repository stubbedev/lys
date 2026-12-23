package symbolictest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/icons/stock"
)

const source = `package p

import (
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/icons/stock"
)

const remove = symbolic.Delete

var shown = []string{remove, symbolic.Bell, stock.Folder, "tb-minus-symbolic", "ld-bell", "a ld-w-symbolic"}
`

func write(t *testing.T, name, text string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestNamedReadsConstantsAndSpelledIcons(t *testing.T) {
	file := write(t, "p.go", source)
	want := map[string]string{
		symbolic.Trash2:     file + ":8:16",
		symbolic.Bell:       file + ":10:30",
		stock.Folder:        file + ":10:45",
		"tb-minus-symbolic": file + ":10:59",
	}
	if got := Named(t, file, write(t, "p_test.go", "package p\n\nvar icon = \"ld-w-symbolic\"\n")); !maps.Equal(got, want) {
		t.Errorf("named = %v, want %v", got, want)
	}
}

func TestBundledIsWhatResourcesHolds(t *testing.T) {
	if !Bundled(symbolic.Bell) || Bundled(stock.Folder) || Bundled("") {
		t.Errorf("bundled: %t %t %t, want the bell alone", Bundled(symbolic.Bell), Bundled(stock.Folder), Bundled(""))
	}
}

type recorder struct {
	testing.TB
	errors []string
}

func (r *recorder) Errorf(format string, args ...any) {
	r.errors = append(r.errors, fmt.Sprintf(format, args...))
}

func TestRequireShippedHoldsTheListToTheSources(t *testing.T) {
	file := write(t, "p.go", source)
	list := write(t, "icons.txt", strings.Join([]string{symbolic.Trash2, stock.Folder, "tb-minus-symbolic", symbolic.Plus}, "\n"))
	got := &recorder{TB: t}
	RequireShipped(got, list, file)
	want := []string{
		file + ":10:30 names " + symbolic.Bell + ", which " + list + " does not list",
		list + " lists " + stock.Folder + ", which is not bundled",
		list + " lists tb-minus-symbolic, which is not bundled",
		list + " lists " + symbolic.Plus + ", which nothing names",
	}
	if !slices.Equal(got.errors, want) {
		t.Errorf("errors = %q, want %q", got.errors, want)
	}
}
