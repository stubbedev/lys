package fileindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/fsd"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
)

func touch(t *testing.T, root string, paths ...string) {
	t.Helper()
	for _, p := range paths {
		full := filepath.Join(root, p)
		dir := filepath.Dir(full)
		if strings.HasSuffix(p, "/") {
			dir = full
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if dir == full {
			continue
		}
		if err := os.WriteFile(full, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func walked(t *testing.T, ctx context.Context, root string, rules Rules, limit int) ([]string, End) {
	t.Helper()
	var got []string
	end := Walk(ctx, []string{root}, Bound{Rules: rules, Limit: limit}, func(d Dir) {
		for _, c := range d.All() {
			rel, err := filepath.Rel(root, join(d.Path, c.Name))
			if err != nil {
				t.Fatal(err)
			}
			if c.Dir {
				rel += "/"
			}
			got = append(got, rel)
		}
	})
	slices.Sort(got)
	return got, end
}

func TestWalkLeavesOutHiddenSkippedAndLinkedNames(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a.txt", "Sub/b.txt", ".git/c.txt", ".cache/d.txt", "node_modules/e.txt", "build/f.txt",
		"skipme/g.txt", "secret.txt", "private/h.txt", "deep/1/2/3/4/5/6/7/8/i.txt")
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("secret.txt\nprivate\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	got, end := walked(t, context.Background(), root, Rules{Exclude: []string{"skipme"}}, 100)
	want := []string{"Sub/", "Sub/b.txt", "a.txt", "deep/", "deep/1/", "deep/1/2/", "deep/1/2/3/", "deep/1/2/3/4/", "deep/1/2/3/4/5/", "deep/1/2/3/4/5/6/", "deep/1/2/3/4/5/6/7/"}
	if end != Done || !slices.Equal(got, want) {
		t.Errorf("walk = %v (end %v), want %v and Done", got, end, want)
	}
	if got, end := walked(t, context.Background(), root, Rules{}, 2); end != Full || len(got) != 2 {
		t.Errorf("a limit of 2: %v, end %v, want two entries and Full", got, end)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, end := walked(t, ctx, root, Rules{}, 100); end != Cut || len(got) != 0 {
		t.Errorf("a cancelled walk: %v, end %v, want nothing and Cut", got, end)
	}
}

// ShowHidden keeps dot names and those .hidden lists, and still leaves
// out the skipped trees and links.
func TestShowHiddenKeepsHiddenNamesOnly(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a.txt", ".env", "secret.txt", "node_modules/e.txt")
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("secret.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	if got, _ := walked(t, context.Background(), root, Rules{ShowHidden: true}, 100); !slices.Equal(got, []string{".env", ".hidden", "a.txt", "secret.txt"}) {
		t.Errorf("walk showing hidden = %v", got)
	}
	if got, _ := walked(t, context.Background(), root, Rules{}, 100); !slices.Equal(got, []string{"a.txt"}) {
		t.Errorf("walk = %v, want only a.txt", got)
	}
}

func TestListingKeepsNamesTheirKindAndTheirInodeInByteOrder(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "secret", "plain", "Sub/", "Report.PDF", ".dot")
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := Rules{}.List(root)
	if err != nil {
		t.Fatal(err)
	}
	var children []Child
	for _, c := range l.All() {
		children = append(children, c)
	}
	if want := []Child{{Name: "Report.PDF"}, {Name: "Sub", Dir: true}, {Name: "plain"}}; !slices.Equal(children, want) {
		t.Errorf("children = %+v, want %+v", children, want)
	}
	for i, c := range l.All() {
		var st unix.Stat_t
		if err := unix.Lstat(filepath.Join(root, c.Name), &st); err != nil || l.inos[i] != st.Ino {
			t.Errorf("%s has inode %d, listed %d (%v)", c.Name, st.Ino, l.inos[i], err)
		}
		if l.At(i) != c {
			t.Errorf("child %d is %+v by its place, %+v in turn", i, l.At(i), c)
		}
	}
	if _, err := (Rules{}).List(filepath.Join(root, "missing")); err == nil {
		t.Error("listing a missing directory succeeded")
	}
}

// A name compares as strings.ToLower folds it, whatever is in it.
func TestNamesFoldAsToLowerDoes(t *testing.T) {
	for _, name := range []string{"", "plain-1.txt", "Report.PDF", "ÆRØ Ferie", "İstanbul", "ẞ日本", "bad\xffBytes\xc3"} {
		if got, want := string(appendFold(nil, name)), strings.ToLower(name); got != want {
			t.Errorf("%q folds to %q, want %q", name, got, want)
		}
	}
}

func writeXbel(t *testing.T, path string, files ...string) {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><xbel>`)
	for i, f := range files {
		fmt.Fprintf(&b, `<bookmark href="file://%s" modified="2026-01-%02dT00:00:00Z"/>`, f, i+1)
	}
	b.WriteString(`<bookmark href="https://example.org" modified="2026-12-01T00:00:00Z"/></xbel>`)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

func TestReadRecentIsNewestFirstAndOnlyWhatExists(t *testing.T) {
	dir := t.TempDir()
	older, newer := filepath.Join(dir, "older"), filepath.Join(dir, "newer")
	touch(t, dir, "older", "newer")
	xbel := filepath.Join(dir, "r.xbel")
	writeXbel(t, xbel, older, newer, filepath.Join(dir, "gone"))
	if got, err := ReadRecent(xbel, 10); err != nil || !slices.Equal(got, []string{newer, older}) {
		t.Errorf("recent = %v, %v", got, err)
	}
	if got, err := ReadRecent(xbel, 1); err != nil || !slices.Equal(got, []string{newer}) {
		t.Errorf("recent with a limit of 1 = %v, %v", got, err)
	}
	if got, err := ReadRecent(filepath.Join(dir, "none"), 10); err != nil || len(got) != 0 {
		t.Errorf("a missing list = %v, %v", got, err)
	}
	if err := os.WriteFile(xbel, []byte("<xbel"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadRecent(xbel, 10); err == nil {
		t.Errorf("a broken list read as %v without an error", got)
	}
}

func openIndex(t *testing.T, cfg Config) *Index {
	t.Helper()
	ix, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	waittest.Until(t, func() bool { return ix.Snapshot().Ready }, "the first walk")
	return ix
}

func paths(s *Snapshot) []string {
	out := []string{}
	for f := range s.Files() {
		out = append(out, f.Path())
	}
	return out
}

func holds(ix *Index, path string) bool { return slices.Contains(paths(ix.Snapshot()), path) }

func TestAnIndexFollowsFilesCreatedAndDeleted(t *testing.T) {
	for _, name := range []string{"root", "ro*ot[1]{a,b}?"} {
		t.Run(name, func(t *testing.T) { testIndexFollows(t, filepath.Join(t.TempDir(), name)) })
	}
}

func testIndexFollows(t *testing.T, root string) {
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	touch(t, root, "notes.txt", "sub/old.txt")
	ix := openIndex(t, Config{Roots: []string{root}})
	if got, want := paths(ix.Snapshot()), []string{root + "/notes.txt", root + "/sub", root + "/sub/old.txt"}; !slices.Equal(sortedCopy(got), want) {
		t.Fatalf("first walk = %v, want %v", got, want)
	}
	touch(t, root, "sub/new.txt", "fresh/inner/deep.txt", "node_modules/dep.js", ".hidden-new.txt")
	waittest.Until(t, func() bool { return holds(ix, root+"/sub/new.txt") && holds(ix, root+"/fresh/inner/deep.txt") }, "the created files")
	for _, p := range []string{root + "/node_modules", root + "/.hidden-new.txt"} {
		if holds(ix, p) {
			t.Errorf("the index took %s", p)
		}
	}
	if err := os.Remove(filepath.Join(root, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "fresh")); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return !holds(ix, root+"/notes.txt") && !holds(ix, root+"/fresh/inner/deep.txt") }, "the deleted files to leave")
	if got, want := sortedCopy(paths(ix.Snapshot())), []string{root + "/sub", root + "/sub/new.txt", root + "/sub/old.txt"}; !slices.Equal(got, want) {
		t.Errorf("after the deletions = %v, want %v", got, want)
	}
}

// Each folder of a snapshot lists its names in byte order, whatever order
// the filesystem lists them in or they were made in, and a name made later
// takes its place among them rather than coming last.
func TestASnapshotListsEachFolderInByteOrder(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "z.txt", "b/2", "b/1", "a/x", "B")
	ix := openIndex(t, Config{Roots: []string{root}})
	at := func(names ...string) []string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = root + "/" + n
		}
		return out
	}
	if got, want := paths(ix.Snapshot()), at("B", "a", "b", "z.txt", "a/x", "b/1", "b/2"); !slices.Equal(got, want) {
		t.Fatalf("first walk = %v, want %v", got, want)
	}
	touch(t, root, "A.txt", "b/0")
	want := at("A.txt", "B", "a", "b", "z.txt", "a/x", "b/0", "b/1", "b/2")
	var got []string
	waittest.Until(t, func() bool {
		got = paths(ix.Snapshot())
		return len(got) == len(want)
	}, "the names made after the walk")
	if !slices.Equal(got, want) {
		t.Errorf("after the new names = %v, want %v", got, want)
	}
}

func sortedCopy(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func TestAFullIndexKeepsTheShallowestAndTakesMoreOnceRoomFrees(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a", "b", "d/1", "d/2")
	ix := openIndex(t, Config{Roots: []string{root}, Max: 3})
	s := ix.Snapshot()
	if !s.Full || len(paths(s)) != 3 {
		t.Fatalf("a capped walk holds %v, full %v; want 3 entries and Full", paths(s), s.Full)
	}
	for f := range s.Files() {
		if f.Folder != root {
			t.Errorf("a capped walk kept %s before the root's own names", f.Path())
		}
	}
	touch(t, root, "c")
	if err := os.Remove(filepath.Join(root, "a")); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return !holds(ix, root+"/a") && holds(ix, root+"/c") }, "c to take a's place")
	if s := ix.Snapshot(); len(paths(s)) > 3 || !s.Full {
		t.Errorf("past its cap the index holds %v (full %v)", paths(s), s.Full)
	}
}

func TestAnIndexFollowsTheRecentFiles(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	touch(t, root, "one.txt", "two.txt")
	xbel := filepath.Join(data, "recently-used.xbel")
	writeXbel(t, xbel, root+"/one.txt")
	ix := openIndex(t, Config{Roots: []string{root}, RecentPath: xbel})
	if got := ix.Snapshot().Recent; !slices.Equal(got, []string{root + "/one.txt"}) {
		t.Fatalf("recent = %v", got)
	}
	writeXbel(t, xbel, root+"/one.txt", root+"/two.txt")
	waittest.Until(t, func() bool { return slices.Equal(ix.Snapshot().Recent, []string{root + "/two.txt", root + "/one.txt"}) }, "the new recent file")
	if err := os.Remove(root + "/two.txt"); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return slices.Equal(ix.Snapshot().Recent, []string{root + "/one.txt"}) }, "the deleted recent file to leave")
}

// looks counts the directories an index looks at again.
type looks struct {
	mu   sync.Mutex
	dirs []string
}

func (r *looks) saw(dir string) {
	r.mu.Lock()
	r.dirs = append(r.dirs, dir)
	r.mu.Unlock()
}

func (r *looks) disk() disk {
	return disk{
		list:       func(dir string) (Listing, error) { r.saw(dir); return Rules{}.List(dir) },
		mtime:      func(dir string) (int64, error) { r.saw(dir); return dirMtime(dir) },
		repository: func(dir string) bool { r.saw(dir); return dirRepository(dir) },
	}
}

func (r *looks) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.dirs
	r.dirs = nil
	slices.Sort(out)
	return slices.Compact(out)
}

func TestAnIndexLooksAgainOnlyAtTheDirectoriesThatChanged(t *testing.T) {
	root := t.TempDir()
	for i := range 20 {
		touch(t, root, fmt.Sprintf("d%02d/f.txt", i))
	}
	counted := &looks{}
	ix, err := open(Config{Roots: []string{root}}, counted.disk())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	waittest.Until(t, func() bool { return ix.Snapshot().Ready }, "the first walk")
	if got := counted.take(); len(got) != 21 {
		t.Fatalf("the first walk read %d directories, want the root and its 20 once each", len(got))
	}

	if err := os.WriteFile(filepath.Join(root, "d01/f.txt"), []byte("edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	touch(t, root, "d07/new.txt")
	waittest.Until(t, func() bool { return holds(ix, root+"/d07/new.txt") }, "the created file")
	if got, want := counted.take(), []string{root + "/d07"}; !slices.Equal(got, want) {
		t.Errorf("a file created looked again at %v, want only %v; an edit at nothing", got, want)
	}

	if err := os.RemoveAll(filepath.Join(root, "d03")); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return !holds(ix, root+"/d03") }, "the deleted directory to leave")
	for _, d := range counted.take() {
		if d != root && d != root+"/d03" {
			t.Errorf("deleting d03 looked again at %s", d)
		}
	}
	if got := len(paths(ix.Snapshot())); got != 39 {
		t.Errorf("after the changes the index holds %d entries, want 39", got)
	}
}

func TestARescanSweepsWhatNoDirectoryNamed(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a/old.txt")
	tr := &tree{cfg: Config{Roots: []string{root}, Max: DefaultMax}, dirs: map[string]*node{}, watches: watched{}, disk: diskOf(Rules{})}
	tr.update(context.Background(), changeBatch{})
	touch(t, root, "a/new.txt")
	if tr.update(context.Background(), changeBatch{Dirs: []string{root}}) || slices.Contains(paths(tr.snapshot()), root+"/a/new.txt") {
		t.Error("a batch naming only the root read its unchanged subdirectory again")
	}
	if !tr.update(context.Background(), changeBatch{Rescan: true}) || !slices.Contains(paths(tr.snapshot()), root+"/a/new.txt") {
		t.Errorf("a rescan missed the new file: %v", paths(tr.snapshot()))
	}
}

// A change the watch reports in the recent list's directory reads the
// list again even when its modification time did not move: the kernel
// stamps files with a coarse clock, so a rewrite soon after the last
// read can keep the old time. Without such a report the list stays as
// read.
func TestAReportedChangeReadsTheRecentFilesAgainWhateverTheirTime(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	touch(t, root, "one.txt", "two.txt")
	xbel := filepath.Join(data, "recently-used.xbel")
	writeXbel(t, xbel, root+"/one.txt")
	st, err := os.Stat(xbel)
	if err != nil {
		t.Fatal(err)
	}
	tr := &tree{cfg: Config{Roots: []string{root}, Max: DefaultMax, RecentPath: xbel}, dirs: map[string]*node{}, watches: watched{}, disk: diskOf(Rules{})}
	tr.update(context.Background(), changeBatch{})
	writeXbel(t, xbel, root+"/one.txt", root+"/two.txt")
	if err := os.Chtimes(xbel, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	if tr.update(context.Background(), changeBatch{Dirs: []string{root}}) || !slices.Equal(tr.recent, []string{root + "/one.txt"}) {
		t.Errorf("a batch naming another directory read the recent files again: %v", tr.recent)
	}
	if !tr.update(context.Background(), changeBatch{Dirs: []string{data}}) || !slices.Equal(tr.recent, []string{root + "/two.txt", root + "/one.txt"}) {
		t.Errorf("a change reported beside the recent list left it at %v", tr.recent)
	}
}

// A change in the tree looks which recent files exist and reads their list,
// which it cannot have changed, no more.
func TestATreeChangeReadsTheRecentListNoMore(t *testing.T) {
	const files, slack = 10, 200
	allocated := func(gone int) uint64 {
		root, data := t.TempDir(), t.TempDir()
		var listed []string
		for i := range gone {
			listed = append(listed, fmt.Sprintf("/nowhere/%d", i%7))
		}
		for i := range files {
			name := fmt.Sprint(i, ".txt")
			touch(t, root, name)
			listed = append(listed, filepath.Join(root, name))
		}
		xbel := filepath.Join(data, "recently-used.xbel")
		writeXbel(t, xbel, listed...)
		tr := &tree{cfg: Config{Roots: []string{root}, Max: DefaultMax, RecentPath: xbel}, dirs: map[string]*node{}, watches: watched{}, disk: diskOf(Rules{})}
		tr.update(t.Context(), changeBatch{})
		if len(tr.recent) != files {
			t.Fatalf("%d recent files, want %d", len(tr.recent), files)
		}
		if err := os.Remove(filepath.Join(root, "3.txt")); err != nil {
			t.Fatal(err)
		}
		got := testbuild.Allocated(func() { tr.update(t.Context(), changeBatch{Dirs: []string{root}}) }).Mallocs
		if len(tr.recent) != files-1 || slices.Contains(tr.recent, filepath.Join(root, "3.txt")) {
			t.Errorf("the deleted file is still among the recent ones: %v", tr.recent)
		}
		touch(t, root, "3.txt")
		if !tr.update(t.Context(), changeBatch{Dirs: []string{root}}) || len(tr.recent) != files {
			t.Errorf("the file made again is not among the recent ones: %v", tr.recent)
		}
		return got
	}
	if small, large := allocated(20), allocated(2000); large > small+slack {
		t.Errorf("a change of the tree allocates %d objects with a short recent list, %d with a long one", small, large)
	}
}

func TestAnIndexTicksAfterEachNewSnapshot(t *testing.T) {
	root := t.TempDir()
	ix := openIndex(t, Config{Roots: []string{root}})
	ticks, stop := ix.Changes()
	defer stop()
	before := ix.Snapshot()
	touch(t, root, "new.txt")
	waittest.For(t, ticks, "a tick for the new file")
	if after := ix.Snapshot(); after == before || !slices.Contains(paths(after), root+"/new.txt") {
		t.Errorf("after the tick the snapshot holds %v", paths(after))
	}
	late, lateStop := ix.Changes()
	defer lateStop()
	ix.Close()
	if _, open := <-late; open {
		t.Error("a subscription outlived Close")
	}
}

func TestTheRecentFilesComeBeforeTheFirstWalkEnds(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	touch(t, root, "one.txt")
	xbel := filepath.Join(data, "recently-used.xbel")
	writeXbel(t, xbel, root+"/one.txt")
	release := make(chan struct{})
	held := disk{list: func(dir string) (Listing, error) {
		if dir == root {
			<-release
		}
		return Rules{}.List(dir)
	}, mtime: dirMtime, repository: dirRepository}
	ix, err := open(Config{Roots: []string{root}, RecentPath: xbel}, held)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	waittest.Until(t, func() bool { return len(ix.Snapshot().Recent) == 1 }, "the recent files")
	if s := ix.Snapshot(); s.Ready || len(paths(s)) != 0 {
		t.Errorf("before the walk the snapshot is %+v, want the recent files alone and not Ready", s)
	}
	close(release)
	waittest.Until(t, func() bool { return ix.Snapshot().Ready }, "the first walk")
	if got := paths(ix.Snapshot()); !slices.Equal(got, []string{root + "/one.txt"}) {
		t.Errorf("after the walk the index holds %v", got)
	}
}

func TestOpenRefusesNoRoots(t *testing.T) {
	if _, err := Open(Config{}); err == nil {
		t.Error("an index without roots opened")
	}
}

func TestReadWalksOnceWithTheRecentFiles(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a.txt", "sub/b.txt", "skipped/c.txt", ".hidden")
	recent := filepath.Join(t.TempDir(), "recently-used.xbel")
	writeXbel(t, recent, filepath.Join(root, "a.txt"))
	snap, err := Read(t.Context(), Config{Roots: []string{root}, Rules: Rules{Exclude: []string{"skipped"}}, RecentPath: recent})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(root, "a.txt"), filepath.Join(root, "sub"), filepath.Join(root, "sub", "b.txt")}
	if got := sortedCopy(paths(snap)); !snap.Ready || !slices.Equal(got, want) {
		t.Errorf("ready %v, files %q, want %q", snap.Ready, got, want)
	}
	if !slices.Equal(snap.Recent, want[:1]) {
		t.Errorf("recent %q", snap.Recent)
	}
}

func TestReadFailsWithoutRootsOrTime(t *testing.T) {
	if _, err := Read(t.Context(), Config{}); err == nil {
		t.Error("read no roots")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Read(ctx, Config{Roots: []string{t.TempDir()}}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

func snapshotOf(names ...string) *Snapshot {
	s := &Snapshot{Ready: true}
	for _, n := range names {
		dir, name := "/home/u", n
		if sub, base, ok := strings.CutLast(n, "/"); ok {
			dir, name = "/home/u/"+sub, base
		}
		s.Folders = append(s.Folders, &Folder{Path: dir, Names: NamesOf(Child{Name: name})})
	}
	return s
}

func hitPaths(hits []Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Path
	}
	return out
}

func TestSearchRanksRecentThenTheBestNames(t *testing.T) {
	s := snapshotOf("my-budget-2026.ods", "Budget", "overbudget.txt", "budget.ods", "taxes.pdf", "deep/dir/budget.ods")
	s.Recent = []string{"/home/u/taxes.pdf", "/home/u/overbudget.txt"}
	hits, err := Search(context.Background(), s, ParseQuery("budget", '-'), 10)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/home/u/overbudget.txt", "/home/u/Budget", "/home/u/budget.ods", "/home/u/deep/dir/budget.ods", "/home/u/my-budget-2026.ods"}
	if got := hitPaths(hits); !slices.Equal(got, want) {
		t.Errorf("hits = %v, want %v", got, want)
	}
	if !hits[0].Recent || hits[1].Recent {
		t.Errorf("only the recent file is marked recent: %+v", hits[:2])
	}
	if hits, _ := Search(context.Background(), s, ParseQuery("budget", '-'), 2); len(hits) != 2 {
		t.Errorf("a limit of 2 found %v", hitPaths(hits))
	}
	if hits, _ := Search(context.Background(), s, ParseQuery("budget ods -deep", '-'), 10); !slices.Equal(hitPaths(hits), []string{"/home/u/budget.ods", "/home/u/deep/dir/budget.ods", "/home/u/my-budget-2026.ods"}) {
		t.Errorf("two words and a negated one found %v", hitPaths(hits))
	}
}

func TestAShortQueryFindsOnlyRecentFiles(t *testing.T) {
	s := snapshotOf("x.txt", "y.txt")
	s.Recent = []string{"/home/u/y.txt"}
	hits, err := Search(context.Background(), s, ParseQuery("y", 0), 10)
	if err != nil || !slices.Equal(hitPaths(hits), []string{"/home/u/y.txt"}) {
		t.Errorf("one letter found %v (%v), want only the recent file", hitPaths(hits), err)
	}
	if hits, _ := Search(context.Background(), s, ParseQuery("  ", 0), 10); hits != nil {
		t.Errorf("a blank query found %v", hitPaths(hits))
	}
}

func TestANewerQueryCancelsASearch(t *testing.T) {
	s := snapshotOf("a.txt", "b.txt")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if hits, err := Search(ctx, s, ParseQuery("txt", 0), 10); !errors.Is(err, context.Canceled) || hits != nil {
		t.Errorf("a cancelled search = %v, %v; want context.Canceled and no hits", hits, err)
	}
}

// touches collects what an index's Touched hears.
type touches struct {
	mu  sync.Mutex
	got []Touched
}

func (r *touches) hear(t Touched) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.got = append(r.got, t)
}

func (r *touches) heard(want func(Touched) bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(r.got, want)
}

func runIndex(t *testing.T, root string, errs <-chan error) (*Index, *touches, context.CancelFunc) {
	t.Helper()
	r := &touches{}
	cfg := Config{Roots: []string{root}, Max: DefaultMax, Touched: r.hear}
	tr := &tree{cfg: cfg, dirs: map[string]*node{}, watches: watched{}, disk: diskOf(Rules{})}
	ctx, cancel := context.WithCancel(t.Context())
	ix := &Index{changes: feed.NewTick(), cancel: cancel, done: make(chan struct{})}
	ix.snap.Store(&Snapshot{})
	go ix.run(ctx, tr, nil, errs)
	t.Cleanup(func() {
		cancel()
		<-ix.done
	})
	waittest.Until(t, func() bool { return r.heard(func(t Touched) bool { return t.All }) }, "the first walk")
	return ix, r, cancel
}

func TestLostEventsSweepTheIndex(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "a/old.txt")
	errs := make(chan error)
	ix, _, cancel := runIndex(t, root, errs)
	touch(t, root, "a/new.txt")
	errs <- errors.New("watch broke")
	cancel()
	waittest.For(t, ix.done, "the index to stop")
	if holds(ix, root+"/a/new.txt") {
		t.Error("a watch error that lost no events swept the index")
	}

	errs = make(chan error)
	ix, r, _ := runIndex(t, root, errs)
	touch(t, root, "a/newer.txt")
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	waittest.Until(t, func() bool { return holds(ix, root+"/a/newer.txt") }, "the sweep after lost events")
	waittest.Until(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(r.got) >= 2 && r.got[len(r.got)-1].All
	}, "every directory touched after lost events")
}

func TestTouchedHearsTheFirstWalkAndAFileWrittenInPlace(t *testing.T) {
	root := t.TempDir()
	touch(t, root, "sub/notes.txt")
	r := &touches{}
	openIndex(t, Config{Roots: []string{root}, Touched: r.hear})
	waittest.Until(t, func() bool { return r.heard(func(t Touched) bool { return t.All }) }, "the whole tree after the first walk")
	if err := os.WriteFile(filepath.Join(root, "sub", "notes.txt"), []byte("rewritten in place"), 0o600); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		return r.heard(func(t Touched) bool { return slices.Contains(t.Dirs, filepath.Join(root, "sub")) })
	}, "the directory of the file written")
}

func TestWithoutTouchedAWriteInPlaceIsNoChange(t *testing.T) {
	if got := (Config{}).kinds(); slices.Contains(got, fsd.Modify) || slices.Contains(got, fsd.CloseWrite) {
		t.Errorf("an index nothing listens to watches writes: kinds %v", got)
	}
	got := (Config{Touched: func(Touched) {}}).kinds()
	if !slices.Contains(got, fsd.CloseWrite) || !slices.Contains(got, fsd.Create) || !slices.Contains(got, fsd.Delete) {
		t.Errorf("an index Touched listens to misses writes or names: kinds %v", got)
	}
	if slices.Contains(got, fsd.Modify) {
		t.Errorf("an index Touched listens to hears each write, not the file written: kinds %v", got)
	}
}
