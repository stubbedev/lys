package files

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/desktop/fileops"
	"github.com/stubbedev/lys/lib/testbuild"
)

type trashFixture struct {
	t        *testing.T
	bin, dir string
}

func newTrashFixture(t *testing.T) trashFixture {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "Trash")
	for _, sub := range []string{"files", "info"} {
		if err := os.MkdirAll(filepath.Join(bin, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return trashFixture{t: t, bin: bin, dir: t.TempDir()}
}

func (f trashFixture) write(path, text string) {
	f.t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f trashFixture) trash(name, original string) string {
	f.t.Helper()
	it := fileops.Item{Dir: f.bin, Name: name}
	f.write(it.Path(), name)
	f.write(filepath.Join(f.bin, "info", name+".trashinfo"), "[Trash Info]\nPath="+original+"\nDeletionDate=2026-01-02T03:04:05\n")
	return it.Path()
}

func (f trashFixture) holds(path, want string) {
	f.t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		f.t.Errorf("%s holds %q, %v; want %q", path, got, err, want)
	}
}

func (f trashFixture) gone(path string) {
	f.t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		f.t.Errorf("%s is still there: %v", path, err)
	}
}

func (f trashFixture) listed() map[string]bool {
	f.t.Helper()
	items, err := fileops.List([]string{f.bin})
	if err != nil {
		f.t.Fatal(err)
	}
	names := map[string]bool{}
	for _, it := range items {
		names[it.Name] = true
	}
	return names
}

func TestRestoringNeverOverwritesOrLosesAFile(t *testing.T) {
	f := newTrashFixture(t)
	at := func(name string) string { return filepath.Join(f.dir, name) }
	f.write(at("taken"), "kept")
	paths := []string{
		f.trash("first", at("first")),
		f.trash("onto", at("taken")),
		f.trash("twin", at("twin")),
		f.trash("twin.2", at("twin")),
		filepath.Join(f.bin, "files", "nowhere"),
		f.trash("deep", at("made/again/deep")),
	}
	f.trash("unasked", at("unasked"))

	err := restoreTrashed([]string{f.bin}, paths)
	if !errors.Is(err, fs.ErrExist) {
		t.Errorf("restoring onto files that are there: %v, want fs.ErrExist", err)
	}
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok || len(joined.Unwrap()) != 3 {
		t.Errorf("the failures are %v, want three: onto, twin.2 and nowhere", err)
	}
	f.holds(at("taken"), "kept")
	f.holds(at("first"), "first")
	f.holds(at("twin"), "twin")
	f.holds(at("made/again/deep"), "deep")
	f.gone(at("unasked"))
	f.gone(paths[0])
	f.holds(paths[1], "onto")
	f.holds(paths[3], "twin.2")
	left := f.listed()
	for name, want := range map[string]bool{"first": false, "onto": true, "twin": false, "twin.2": true, "deep": false, "unasked": true} {
		if left[name] != want {
			t.Errorf("the trash lists %s: %v, want %v", name, left[name], want)
		}
	}
}

func TestRestoringAPathTwiceRestoresItOnce(t *testing.T) {
	f := newTrashFixture(t)
	original := filepath.Join(f.dir, "one")
	p := f.trash("one", original)
	if err := restoreTrashed([]string{f.bin}, []string{p, p}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the second time: %v, want fs.ErrNotExist", err)
	}
	f.holds(original, "one")
}

func TestRestoringLooksEachPathUpOnce(t *testing.T) {
	allocs := func(n int) float64 {
		f := newTrashFixture(t)
		missing := make([]string, n)
		for i := range n {
			f.trash(strconv.Itoa(i), filepath.Join(f.dir, strconv.Itoa(i)))
			missing[i] = filepath.Join(f.bin, "files", fmt.Sprint("missing", i))
		}
		return testbuild.AllocsPerRun(1, func() {
			if restoreTrashed([]string{f.bin}, missing) == nil {
				t.Fatal("paths the trash lacks were restored")
			}
		})
	}
	small, large := allocs(100), allocs(400)
	if large > 5*small {
		t.Errorf("%v allocations for 100 paths, %v for 400: more than in proportion", small, large)
	}
}
