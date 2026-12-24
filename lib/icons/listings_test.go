package icons

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xdg"
)

// listingsTree is one base directory holding theme "kept" with one
// fixed-size directory and an icon in it, and returns the base and that
// directory.
func listingsTree(t *testing.T, base string) string {
	t.Helper()
	apps := filepath.Join(base, "kept", "16x16", "apps")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	index := "[Icon Theme]\nName=Kept\nDirectories=16x16/apps\n\n[16x16/apps]\nSize=16\nType=Fixed\n"
	if err := os.WriteFile(filepath.Join(base, "kept", "index.theme"), []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(apps, "first.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return apps
}

// launch is one process's icon cache over base, keeping its listings
// in file and calling a base stable as stable says, counting what it
// reads from the disk.
func launch(base, file string, stable func(string) bool) (*Cache, *countingFS) {
	fsys := &countingFS{}
	c := newCache(xdg.OS, "kept", maxEntries, fsys)
	c.SetSearchPaths([]string{base})
	c.listings = newListings(file, stable)
	return c, fsys
}

// clutter adds n files that are no icons to dir.
func clutter(t *testing.T, dir string, n int) {
	t.Helper()
	for i := range n {
		if err := os.WriteFile(filepath.Join(dir, "clutter"+strconv.Itoa(i)+".txt"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestALookupHoldsTheIndexAndNotTheListingsItIsBuiltFrom(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const files = 2000
	base, kept := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
	clutter(t, listingsTree(t, base), files)
	keeping, _ := launch(base, kept, always)
	lookupOK(t, keeping, "first")
	for start, file := range map[string]func() string{
		"listed from the disk":    func() string { return filepath.Join(t.TempDir(), "listings.bin") },
		"read from the kept file": func() string { return kept },
	} {
		held := testbuild.Held(func() *Cache {
			c, _ := launch(base, file(), always)
			lookupOK(t, c, "first")
			return c
		})
		if held.Mallocs > files/10 || held.Bytes > files*10 {
			t.Errorf("%s: %d objects of %d B held over %d files the index has no use for", start, held.Mallocs, held.Bytes, files)
		}
	}
}

func TestKeptListingsAreReadWithoutAnAllocationPerFile(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const files = 2000
	base, file := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
	clutter(t, listingsTree(t, base), files)
	c, _ := launch(base, file, always)
	lookupOK(t, c, "first")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	l := newListings(file, always)
	if n := testbuild.Mallocs(func() { err = l.decode(data) }); err != nil || n > files/10 {
		t.Errorf("%d allocations for %d files, error %v; want a few per directory", n, files, err)
	}
}

func TestAResetInOneProcessListsNoStableDirectoryAgain(t *testing.T) {
	base, file := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
	listingsTree(t, base)
	c, fsys := launch(base, file, always)
	lookupOK(t, c, "first")
	listed := listedDirs(fsys)
	c.SetTheme("")
	c.SetTheme("kept")
	lookupOK(t, c, "first")
	if got := listedDirs(fsys) - listed; got != 0 {
		t.Errorf("a reset listed %d directories of a stable base, want none", got)
	}
}

func never(string) bool  { return false }
func always(string) bool { return true }

func lookupOK(t *testing.T, c *Cache, name string) {
	t.Helper()
	if _, err := c.Lookup(name, 16, 120); err != nil {
		t.Fatalf("look up %s: %v", name, err)
	}
}

// A launch after the first lists no directory of a base in the store:
// the kept listings answer, and the icon is found as before.
func TestAStableBaseIsListedOnceAcrossLaunches(t *testing.T) {
	base, file := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
	listingsTree(t, base)
	first, fsys := launch(base, file, always)
	lookupOK(t, first, "first")
	if fsys.n() == 0 {
		t.Fatal("the first launch read nothing: the counter does not see the index's reads")
	}
	second, again := launch(base, file, always)
	lookupOK(t, second, "first")
	if got := listedDirs(again); got != 0 {
		t.Errorf("the second launch listed %d directories of a stable base, want none", got)
	}
}

// An icon added to a directory outside the store is found on the next
// launch: the directory moved, so its kept listing is not trusted.
func TestAnIconAddedOutsideTheStoreIsFoundOnTheNextLaunch(t *testing.T) {
	base, file := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
	apps := listingsTree(t, base)
	first, _ := launch(base, file, never)
	lookupOK(t, first, "first")
	if _, err := first.Lookup("added", 16, 120); err == nil {
		t.Fatal("an icon not yet added was found")
	}
	if err := os.WriteFile(filepath.Join(apps, "added.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(apps, later, later); err != nil {
		t.Fatal(err)
	}
	second, fsys := launch(base, file, never)
	lookupOK(t, second, "added")
	if got := listedDirs(fsys); got != 1 {
		t.Errorf("the next launch listed %d directories, want the one that changed", got)
	}
}

// A base whose real path moved (a new system generation) is listed
// again, even where the store would let it be trusted.
func TestABaseThatMovedIsListedAgain(t *testing.T) {
	root, file := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
	old, next, base := filepath.Join(root, "old"), filepath.Join(root, "next"), filepath.Join(root, "base")
	listingsTree(t, old)
	apps := listingsTree(t, next)
	if err := os.WriteFile(filepath.Join(apps, "upgraded.png"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(old, base); err != nil {
		t.Fatal(err)
	}
	first, _ := launch(base, file, always)
	lookupOK(t, first, "first")
	if err := os.Remove(base); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(next, base); err != nil {
		t.Fatal(err)
	}
	second, _ := launch(base, file, always)
	lookupOK(t, second, "upgraded")
}

// A listings file cut short, altered or of another format is never
// trusted: the directories are listed again and the file rewritten
// whole.
func TestADamagedListingsFileIsRebuilt(t *testing.T) {
	for _, damage := range []struct {
		name string
		do   func([]byte) []byte
	}{
		{"truncated", func(b []byte) []byte { return b[:len(b)-3] }},
		{"flipped", func(b []byte) []byte { b[len(b)-2] ^= 0xff; return b }},
		{"extended", func(b []byte) []byte { return append(b, 0) }},
		{"foreign", func(b []byte) []byte { return append([]byte("not icons\n"), b...) }},
		{"empty", func([]byte) []byte { return nil }},
	} {
		t.Run(damage.name, func(t *testing.T) {
			base, file := t.TempDir(), filepath.Join(t.TempDir(), "listings.bin")
			listingsTree(t, base)
			first, _ := launch(base, file, always)
			lookupOK(t, first, "first")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, damage.do(data), 0o600); err != nil {
				t.Fatal(err)
			}
			second, fsys := launch(base, file, always)
			lookupOK(t, second, "first")
			if listedDirs(fsys) == 0 {
				t.Error("a damaged listings file was trusted: nothing was listed again")
			}
			rewritten, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := newListings(file, always).decode(rewritten); err != nil {
				t.Errorf("the rewritten listings file does not read back: %v", err)
			}
		})
	}
}

// listedDirs is how many directories fsys listed.
func listedDirs(fsys *countingFS) int {
	fsys.mu.Lock()
	defer fsys.mu.Unlock()
	return fsys.dirs
}
