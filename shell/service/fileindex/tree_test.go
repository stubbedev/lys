package fileindex

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
)

// watched are watches that only note which directories they cover.
type watched map[string]struct{}

func (w watched) add(dir string) error {
	w[dir] = struct{}{}
	return nil
}

func (w watched) remove(dirs []string) error {
	for _, dir := range dirs {
		delete(w, dir)
	}
	return nil
}

func (w watched) dirs() []string { return slices.Sorted(maps.Keys(w)) }

// treeOver is the tree over roots, read through d.
func treeOver(d disk, roots ...string) *tree {
	return &tree{cfg: Config{Roots: roots, Max: DefaultMax}, dirs: map[string]*node{}, watches: watched{}, disk: d}
}

// onDisk is every path below root a walk of it reads now.
func onDisk(t *testing.T, root string) []string {
	t.Helper()
	tr := treeOver(diskOf(Rules{}), root)
	tr.update(context.Background(), changeBatch{})
	return sortedCopy(paths(tr.snapshot()))
}

func rename(t *testing.T, root, from, to string) {
	t.Helper()
	if err := unix.Rename(filepath.Join(root, from), filepath.Join(root, to)); err != nil {
		t.Fatal(err)
	}
}

func swap(t *testing.T, root, a, b string) {
	t.Helper()
	if err := unix.Renameat2(unix.AT_FDCWD, filepath.Join(root, a), unix.AT_FDCWD, filepath.Join(root, b), unix.RENAME_EXCHANGE); err != nil {
		t.Fatal(err)
	}
}

// moves are changes that move names and whole directories, each over the
// tree movedTree makes, with the directories the watch names for them.
var moves = map[string]struct {
	move func(t *testing.T, root string)
	dirs []string
}{
	"a file renamed":                    {func(t *testing.T, root string) { rename(t, root, "a/one.txt", "a/uno.txt") }, []string{"a"}},
	"a file moved to another directory": {func(t *testing.T, root string) { rename(t, root, "a/one.txt", "b/one.txt") }, []string{"a", "b"}},
	"a directory renamed":               {func(t *testing.T, root string) { rename(t, root, "a", "z") }, []string{"."}},
	"a directory moved into another":    {func(t *testing.T, root string) { rename(t, root, "a", "b/a") }, []string{".", "b"}},
	"a directory moved up":              {func(t *testing.T, root string) { rename(t, root, "a/deep/er", "er") }, []string{"a/deep", "."}},
	"a directory moved over an empty one": {func(t *testing.T, root string) {
		rename(t, root, "a", "empty")
	}, []string{"."}},
	"two directories swapped": {func(t *testing.T, root string) { swap(t, root, "a", "b") }, []string{"."}},
	"two directories swapped deep in directories that stay": {func(t *testing.T, root string) {
		swap(t, root, "a/deep", "b/deep")
	}, []string{"a", "b"}},
	"a directory moved away and another into its place": {func(t *testing.T, root string) {
		rename(t, root, "a", "old")
		rename(t, root, "b", "a")
	}, []string{"."}},
	"a directory deleted and a file in its place": {func(t *testing.T, root string) {
		if err := os.RemoveAll(filepath.Join(root, "a")); err != nil {
			t.Fatal(err)
		}
		touch(t, root, "a")
	}, []string{"."}},
}

func movedTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	touch(t, root, "a/one.txt", "a/deep/er/two.txt", "b/three.txt", "b/deep/four.txt", "empty/", "five.txt")
	return root
}

func TestMovesLeaveTheTreeAsAWalkReadsIt(t *testing.T) {
	for name, m := range moves {
		for _, rescan := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, rescan %v", name, rescan), func(t *testing.T) {
				root := movedTree(t)
				tr := treeOver(diskOf(Rules{}), root)
				tr.update(context.Background(), changeBatch{})
				before := tr.snapshot()
				had := paths(before)
				m.move(t, root)
				b := changeBatch{Rescan: rescan}
				if !rescan {
					for _, d := range m.dirs {
						b.Dirs = append(b.Dirs, filepath.Join(root, d))
					}
				}
				if !tr.update(context.Background(), b) {
					t.Error("the update saw no change")
				}
				after := tr.snapshot()
				if got, want := sortedCopy(paths(after)), onDisk(t, root); !slices.Equal(got, want) {
					t.Errorf("the tree holds\n%q, want\n%q", got, want)
				}
				if tr.count != len(paths(after)) {
					t.Errorf("the tree counts %d entries of %d", tr.count, len(paths(after)))
				}
				if got := paths(before); !slices.Equal(got, had) {
					t.Errorf("the snapshot taken before reads %q now, %q then", got, had)
				}
				if tr.update(context.Background(), b) {
					t.Error("the same update again found a change")
				}
			})
		}
	}
}

// An index follows moves through its own watch, and goes on following the
// directories where they now are.
func TestAnIndexFollowsMovesAndWhatChangesAfterThem(t *testing.T) {
	for name, m := range moves {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := movedTree(t)
			ix := openIndex(t, Config{Roots: []string{root}})
			m.move(t, root)
			same := func() bool { return slices.Equal(sortedCopy(paths(ix.Snapshot())), onDisk(t, root)) }
			waittest.Until(t, same, "the index to read as the disk")
			var dirs []string
			for f := range ix.Snapshot().Files() {
				if f.Dir {
					dirs = append(dirs, f.Path())
				}
			}
			for _, d := range dirs {
				touch(t, d, "after the move.txt")
			}
			waittest.Until(t, func() bool {
				got := paths(ix.Snapshot())
				return !slices.ContainsFunc(dirs, func(d string) bool { return !slices.Contains(got, d+"/after the move.txt") })
			}, "a file created in every directory after the move")
			waittest.Until(t, same, "the index to read as the disk again")
		})
	}
}

// What changes in a directory as the first walk reads it is found: here a
// file and a directory of files appear just after the listing.
func TestAChangeDuringTheWalkIsFound(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "sub/old.txt")
	var once atomic.Bool
	d := diskOf(Rules{})
	d.list = func(dir string) (Listing, error) {
		l, err := Rules{}.List(dir)
		if dir == root+"/sub" && once.CompareAndSwap(false, true) {
			touch(t, root, "sub/new.txt", "sub/made/deep.txt")
		}
		return l, err
	}
	ix, err := open(Config{Roots: []string{root}}, d)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	waittest.Until(t, func() bool { return holds(ix, root+"/sub/new.txt") && holds(ix, root+"/sub/made/deep.txt") }, "the names that came during the walk")
}

func repositories(s *Snapshot) []string {
	out := []string{}
	for _, f := range s.Repositories {
		out = append(out, f.Path())
	}
	return out
}

// A git repository in an indexed directory is known by its marker, a
// directory or a worktree's file, and comes and goes with it: in one the
// walk listed, one too deep for it and one past the cap.
func TestRepositoriesComeAndGoWithTheirMarker(t *testing.T) {
	deep := strings.Repeat("d/", MaxDepth) + "proj"
	for name, c := range map[string]struct {
		max  int
		dir  string
		made []string
	}{
		"listed":       {max: DefaultMax, dir: "code/proj", made: []string{"code/proj/main.go"}},
		"empty":        {max: DefaultMax, dir: "code/proj", made: []string{"code/proj/"}},
		"too deep":     {max: DefaultMax, dir: strings.TrimSuffix(deep, "/proj"), made: []string{deep + "/main.go"}},
		"past the cap": {max: 2, dir: "code/proj", made: []string{"code/proj/main.go"}},
	} {
		for _, marker := range []string{".git/", ".git"} {
			t.Run(name+" "+marker, func(t *testing.T) {
				root := t.TempDir()
				touch(t, root, c.made...)
				dir := filepath.Join(root, c.dir)
				tr := treeOver(diskOf(Rules{}), root)
				tr.cfg.Max = c.max
				read := func(b changeBatch) []string {
					tr.update(context.Background(), b)
					return repositories(tr.snapshot())
				}
				if got := read(changeBatch{}); len(got) != 0 {
					t.Fatalf("without a marker the repositories are %q", got)
				}
				touch(t, dir, marker)
				b := changeBatch{Dirs: []string{dir, filepath.Dir(dir)}}
				if got := read(b); !slices.Equal(got, []string{dir}) {
					t.Errorf("with a marker the repositories are %q, want %q", got, dir)
				}
				held := tr.snapshot()
				if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
					t.Fatal(err)
				}
				if got := read(changeBatch{Rescan: true}); len(got) != 0 {
					t.Errorf("the marker gone the repositories are %q", got)
				}
				if got := repositories(held); !slices.Equal(got, []string{dir}) {
					t.Errorf("the snapshot taken before now has %q", got)
				}
				touch(t, dir, marker)
				if got := read(b); !slices.Equal(got, []string{dir}) {
					t.Errorf("with the marker back the repositories are %q, want %q", got, dir)
				}
				if err := os.RemoveAll(dir); err != nil {
					t.Fatal(err)
				}
				if got := read(b); len(got) != 0 || tr.dirs[dir] != nil {
					t.Errorf("the directory gone the repositories are %q", got)
				}
			})
		}
	}
}

// The marker of an open index's directory is followed by its watch, and a
// repository moved is one where it now is.
func TestAnIndexFollowsRepositories(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "proj/main.go", "code/", ".git/")
	ix := openIndex(t, Config{Roots: []string{root}})
	holds := func(what string, want ...string) {
		t.Helper()
		waittest.Until(t, func() bool {
			return slices.Equal(repositories(ix.Snapshot()), append([]string{}, want...))
		}, what)
	}
	holds("no repository but the root")
	touch(t, root, "proj/.git/")
	holds("the new repository", root+"/proj")
	rename(t, root, "proj", "code/moved")
	holds("the repository where it moved", root+"/code/moved")
	touch(t, root, "code/cloned/.git/", "code/cloned/main.go")
	waittest.Until(t, func() bool {
		return slices.Equal(sortedCopy(repositories(ix.Snapshot())), []string{root + "/code/cloned", root + "/code/moved"})
	}, "a repository that came with its directory")
	if err := os.RemoveAll(filepath.Join(root, "code/cloned")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "code/moved/.git")); err != nil {
		t.Fatal(err)
	}
	holds("the repositories to leave")
}

func TestARootInsideAnotherIsListedOnce(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "in/file.txt", "top.txt")
	in := filepath.Join(root, "in")
	touch(t, root, "in/.git/")
	want := []string{in, in + "/file.txt", root + "/top.txt"}
	for _, roots := range [][]string{{root, in}, {in, root}} {
		tr := treeOver(diskOf(Rules{}), roots...)
		tr.update(context.Background(), changeBatch{})
		if got := sortedCopy(paths(tr.snapshot())); !slices.Equal(got, want) || tr.count != len(want) {
			t.Errorf("roots %q hold %q, counted %d; want %q", roots, got, tr.count, want)
		}
		if got := repositories(tr.snapshot()); !slices.Equal(got, []string{in}) {
			t.Errorf("roots %q hold the repositories %q, want %q once", roots, got, in)
		}
	}
}

// madeUp is a disk of dirs directories below /r, files files in each.
func madeUp(dirs, files int) disk {
	return disk{mtime: func(string) (int64, error) { return 1, nil }, repository: func(string) bool { return false }, list: func(p string) (Listing, error) {
		var kept packer
		if p == "/r" {
			for i := range dirs {
				kept.add("project-"+strconv.Itoa(i), true)
			}
		} else {
			for i := range files {
				kept.add("report-"+filepath.Base(p)+"-"+strconv.Itoa(i)+".txt", false)
			}
		}
		return Listing{Names: kept.names(), Dev: 1, inos: make([]uint64, len(kept.ends))}, nil
	}}
}

// One file changing costs its directory listed again and a pointer to each
// directory of the index, not the index again.
func TestOneChangeCostsItsDirectoryNotTheIndex(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const dirs, files = 2400, 19
	// A child is its name, its place in the listing, and a map slot for
	// each; a directory is one pointer of the snapshot.
	const perChild, perDir, fixed = 128, 8, 4 << 10
	d := madeUp(dirs, files)
	before := testbuild.LiveHeap()
	tr := treeOver(d, "/r")
	tr.update(context.Background(), changeBatch{})
	first := tr.snapshot()
	live := int64(testbuild.LiveHeap()) - int64(before)
	had := paths(first)
	changed := "/r/project-7"
	longer, err := madeUp(dirs, files+1).list(changed)
	if err != nil {
		t.Fatal(err)
	}
	tr.disk.list = func(string) (Listing, error) { return longer, nil }
	var second *Snapshot
	cost := testbuild.Allocated(func() {
		if !tr.update(context.Background(), changeBatch{Dirs: []string{changed}}) {
			t.Error("the new file changed nothing")
		}
		second = tr.snapshot()
	})
	t.Logf("%d entries live in %d B; one new file: %d B in %d objects", len(had), live, cost.Bytes, cost.Mallocs)
	if limit := uint64(perChild*(files+1) + perDir*(dirs+1) + fixed); cost.Bytes > limit {
		t.Errorf("one new file allocated %d B, want at most %d", cost.Bytes, limit)
	}
	if limit := int64(len(had)) * 48; live > limit {
		t.Errorf("%d entries keep %d B live, want at most %d", len(had), live, limit)
	}
	if got := paths(first); !slices.Equal(got, had) {
		t.Error("the earlier snapshot no longer reads as it did")
	}
	if got := paths(second); len(got) != len(had)+1 || !slices.Contains(got, changed+"/report-project-7-"+strconv.Itoa(files)+".txt") {
		t.Errorf("the later snapshot holds %d entries, want %d with the new one", len(got), len(had)+1)
	}
	shared := 0
	for i, f := range second.Folders {
		if f == first.Folders[i] {
			shared++
		} else if f.Path != changed {
			t.Errorf("%s was made again", f.Path)
		}
	}
	if shared != dirs {
		t.Errorf("the snapshots share %d folders, want %d", shared, dirs)
	}
	runtime.KeepAlive(tr)
}

// A snapshot reads as it did whatever the index does to its directories
// afterwards, on another goroutine too.
func TestASnapshotIsReadWhileTheIndexMovesOn(t *testing.T) {
	root := t.TempDir()
	for i := range 30 {
		touch(t, root, fmt.Sprintf("d%02d/f.txt", i))
	}
	ix := openIndex(t, Config{Roots: []string{root}})
	s := ix.Snapshot()
	had := paths(s)
	stop := make(chan struct{})
	bad := make(chan string, 1)
	go func() {
		defer close(bad)
		for {
			if got := paths(s); !slices.Equal(got, had) {
				bad <- strings.Join(got, " ")
				return
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
	for i := range 30 {
		touch(t, root, fmt.Sprintf("d%02d/g.txt", i))
		if i%3 == 0 {
			if err := os.RemoveAll(filepath.Join(root, fmt.Sprintf("d%02d", i))); err != nil {
				t.Fatal(err)
			}
		}
	}
	waittest.Until(t, func() bool { return slices.Equal(sortedCopy(paths(ix.Snapshot())), onDisk(t, root)) }, "the index to read as the disk")
	close(stop)
	if got, broken := <-bad; broken {
		t.Errorf("the earlier snapshot came to read %s", got)
	}
}

func TestDirectoriesThatLeftTheIndexAreNoLongerWatched(t *testing.T) {
	for _, rescan := range []bool{false, true} {
		t.Run(fmt.Sprintf("rescan %v", rescan), func(t *testing.T) {
			root := t.TempDir()
			touch(t, root, "stays/one.txt")
			tr := treeOver(diskOf(Rules{}), root)
			w := watched{}
			tr.watches = w
			tr.update(context.Background(), changeBatch{})
			want := []string{root, root + "/stays"}
			if got := w.dirs(); !slices.Equal(got, want) {
				t.Fatalf("after the first walk %q are watched, want %q", got, want)
			}
			b := changeBatch{Dirs: []string{root}, Rescan: rescan}
			for round := range 3 {
				built := fmt.Sprintf("built%d", round)
				touch(t, root, built+"/deep/er/out.o")
				tr.update(context.Background(), b)
				if got, want := w.dirs(), []string{root, root + "/" + built, root + "/" + built + "/deep", root + "/" + built + "/deep/er", root + "/stays"}; !slices.Equal(got, want) {
					t.Fatalf("round %d: %q are watched once made, want %q", round, got, want)
				}
				if err := os.RemoveAll(filepath.Join(root, built)); err != nil {
					t.Fatal(err)
				}
				tr.update(context.Background(), b)
				if got := w.dirs(); !slices.Equal(got, want) {
					t.Fatalf("round %d: %q are watched once deleted, want %q", round, got, want)
				}
			}
		})
	}
}

func TestADirectoryReplacedStaysWatched(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a/one.txt", "b/two.txt")
	tr := treeOver(diskOf(Rules{}), root)
	w := watched{}
	tr.watches = w
	tr.update(context.Background(), changeBatch{})
	swap(t, root, "a", "b")
	tr.update(context.Background(), changeBatch{Dirs: []string{root}})
	if got, want := w.dirs(), []string{root, root + "/a", root + "/b"}; !slices.Equal(got, want) {
		t.Errorf("%q are watched after two directories swapped places, want %q", got, want)
	}
}

func TestWhatWaitsForANameKeepsItsWatch(t *testing.T) {
	dir := t.TempDir()
	root, recent := filepath.Join(dir, "root"), filepath.Join(dir, "data")
	touch(t, dir, "root/sub/one.txt", "data/")
	tr := treeOver(diskOf(Rules{}), root)
	tr.cfg.RecentPath = filepath.Join(recent, "recently-used.xbel")
	w := watched{}
	tr.watches = w
	tr.update(context.Background(), changeBatch{})
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	tr.update(context.Background(), changeBatch{Dirs: []string{root}})
	if got, want := w.dirs(), []string{recent, root}; !slices.Equal(got, want) {
		t.Errorf("%q are watched once the root is gone, want %q", got, want)
	}
	touch(t, dir, "root/back.txt")
	tr.update(context.Background(), changeBatch{Dirs: []string{root}})
	if got, want := paths(tr.snapshot()), []string{root + "/back.txt"}; !slices.Equal(got, want) {
		t.Errorf("the root back holds %q, want %q", got, want)
	}
}

func TestADirectoryThatCouldNotBeListedIsNotWatched(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "ok/one.txt", "bad/two.txt")
	d := diskOf(Rules{})
	list := d.list
	d.list = func(dir string) (Listing, error) {
		if dir == root+"/bad" {
			return Listing{}, unix.EACCES
		}
		return list(dir)
	}
	tr := treeOver(d, root)
	w := watched{}
	tr.watches = w
	tr.update(context.Background(), changeBatch{})
	if got, want := w.dirs(), []string{root, root + "/ok"}; !slices.Equal(got, want) {
		t.Errorf("%q are watched, want %q", got, want)
	}
}

func TestAnIndexFollowsADirectoryMadeAgainAndAgain(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "stays/one.txt")
	ix := openIndex(t, Config{Roots: []string{root}})
	for round := range 3 {
		touch(t, root, "built/deep/out.o")
		waittest.Until(t, func() bool { return holds(ix, root+"/built/deep/out.o") }, "the directory made")
		late := fmt.Sprintf("built/deep/late%d", round)
		touch(t, root, late)
		waittest.Until(t, func() bool { return holds(ix, root+"/"+late) }, "a file made in it later")
		if err := os.RemoveAll(filepath.Join(root, "built")); err != nil {
			t.Fatal(err)
		}
		waittest.Until(t, func() bool { return !holds(ix, root+"/built") }, "the directory deleted")
	}
	touch(t, root, "stays/two.txt")
	waittest.Until(t, func() bool { return holds(ix, root+"/stays/two.txt") }, "a file made in the directory that stayed")
}
