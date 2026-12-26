package filebrowser

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/fsd"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
)

// bigDirEntries is the folder size the listing is gated on.
const bigDirEntries = 100_000

// bigDir is a folder of bigDirEntries empty files with mixed-case
// names, a tenth of them folders.
func bigDir(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	for i := range bigDirEntries {
		path := filepath.Join(root, fmt.Sprintf("File-%06d.txt", i))
		if i%10 == 0 {
			if err := unix.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		fd, err := unix.Open(path, unix.O_CREAT|unix.O_WRONLY|unix.O_CLOEXEC, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_ = unix.Close(fd)
	}
	return root
}

// Listing 100,000 entries through the local filesystem costs a
// constant number of allocations plus the name and path chunks (the
// system calls are vfs's to count); partitioning and sorting the
// cached listing per keystroke allocate nothing.
func TestListingABigFolderIsCounted(t *testing.T) {
	root := bigDir(t)
	entries, err := listDir(testMounts, root, FilesAndFolders)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != bigDirEntries {
		t.Errorf("%d entries, want %d", len(entries), bigDirEntries)
	}
	if !slices.IsSortedFunc(entries, func(a, b Entry) int { return strings.Compare(a.Path, b.Path) }) {
		t.Error("the listing is not sorted by path")
	}
	dirs := 0
	for _, e := range entries {
		if e.IsDir {
			dirs++
		}
	}
	if dirs != bigDirEntries/10 {
		t.Errorf("%d folders listed, want %d", dirs, bigDirEntries/10)
	}
	allocs := testbuild.AllocsPerRun(3, func() {
		if _, err := listDir(testMounts, root, FilesAndFolders); err != nil {
			t.Fatal(err)
		}
	})
	if allocs > 2000 {
		t.Errorf("listing %d entries made %.0f allocations, want at most 2000", bigDirEntries, allocs)
	}
	folders, _ := listDir(testMounts, root, FoldersOnly)
	if len(folders) != bigDirEntries/10 {
		t.Errorf("a folder pick listed %d, want the %d folders", len(folders), bigDirEntries/10)
	}

	s := newSession(testMounts, browse{kinds: FilesAndFolders, folder: root, home: "/nonexistent-home", view: defaultView, cols: testColumns(t), request: readAtOnce})
	s.refresh()
	queries := []string{"f", "fi", "fil", "file-0", "file-00", "file-000", "FILE-0001"}
	i := 0
	for _, sort := range []SortColumn{SortName, SortSize, SortModified, SortKind} {
		s.view.order.column = sort
		perKey := testbuild.AllocsPerRun(len(queries), func() {
			s.setSearch(queries[i%len(queries)])
			i++
		})
		if perKey != 0 {
			t.Errorf("a keystroke sorted by %s made %.0f allocations, want none", sortNames[sort], perKey)
		}
	}
	if s.setSearch("file-00012"); len(s.entries) != 10 {
		t.Errorf("searching file-00012 found %d, want 10", len(s.entries))
	}
}

// BenchmarkListDir lists the gated folder.
func BenchmarkListDir(b *testing.B) {
	root := bigDir(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := listDir(testMounts, root, FilesAndFolders); err != nil {
			b.Fatal(err)
		}
	}
}

// applied is an update the loop already applied.
var applied = func() <-chan struct{} {
	ran := make(chan struct{})
	close(ran)
	return ran
}()

// followCount is what followDir hands over for a watched folder.
type followCount struct {
	updates chan dirUpdate
}

// follow runs followDir over a named watch of dir for the test.
func follow(t *testing.T, dir string) followCount {
	t.Helper()
	w, err := watchDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := followCount{updates: make(chan dirUpdate, 1024)}
	done := make(chan struct{})
	go func() {
		followDir(w, watchedDir{testMounts, dir, FilesAndFolders}, func(u dirUpdate) <-chan struct{} {
			f.updates <- u
			return applied
		})
		close(done)
	}()
	t.Cleanup(func() {
		_ = w.Close()
		<-done
	})
	return f
}

// until takes updates until done holds for the changes taken, counting
// rescans.
func (f followCount) until(t *testing.T, done func([]dirChange) bool) ([]dirChange, int) {
	t.Helper()
	var changes []dirChange
	rescans := 0
	for !done(changes) {
		u := waittest.For(t, f.updates, fmt.Sprintf("the next update after %d changes and %d rescans", len(changes), rescans))
		changes = append(changes, u.changes...)
		if u.rescan {
			rescans++
		}
	}
	return changes, rescans
}

// A file written 1,000 times while its folder is shown is stated at
// most once a write and never reads the folder again; a file created
// and removed changes its one row.
func TestChangesAreAppliedRowByRow(t *testing.T) {
	root := browsertest.Tree(t)
	s := open(t, FilesAndFolders, root, nil)
	f := follow(t, root)
	path := filepath.Join(root, "download.part")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for range 1000 {
		if _, err := file.WriteString("x"); err != nil {
			t.Fatal(err)
		}
	}
	_ = file.Close()
	changes, rescans := f.until(t, func(cs []dirChange) bool {
		return len(cs) > 0 && cs[len(cs)-1].entry.Size == 1000
	})
	if rescans != 0 || len(changes) > 1000 {
		t.Errorf("1000 writes made %d rescans and %d stats", rescans, len(changes))
	}
	before := slices.Clone(s.all)
	if !s.applyChanges(root, changes) {
		t.Fatal("the changes did not apply to the folder listed")
	}
	added := slices.IndexFunc(s.all, func(e Entry) bool { return e.Path == path })
	if len(s.all) != len(before)+1 || added < 0 || s.all[added].Size != 1000 {
		t.Fatalf("after the writes the listing is %v", names(s.all))
	}
	if !slices.Equal(slices.Delete(slices.Clone(s.all), added, added+1), before) {
		t.Error("rows other than the new file changed")
	}
	if !slices.Contains(names(s.entries), "download.part") {
		t.Errorf("the new file is not shown: %v", names(s.entries))
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	gone, _ := f.until(t, func(cs []dirChange) bool { return len(cs) > 0 && !cs[len(cs)-1].present })
	s.applyChanges(root, gone)
	if !slices.Equal(s.all, before) {
		t.Errorf("after the removal the listing is %v, want %v", names(s.all), names(before))
	}
	if s.applyChanges(filepath.Join(root, "docs"), gone) {
		t.Error("changes to a folder not listed applied")
	}
}

// Changes coming while the listing is read apply once it lands, and
// the .hidden list follows its file.
func TestChangesWaitForTheListing(t *testing.T) {
	root := browsertest.Tree(t)
	s := open(t, FilesAndFolders, root, nil)
	s.request = func(string) {}
	s.reload()
	browsertest.Touch(t, root, "late.txt")
	if s.applyChanges(root, watchedDir{testMounts, root, s.kinds}.statChanges([]string{"late.txt"})) {
		t.Error("a change applied while the listing was read")
	}
	if !s.setListing(root, listing{entries: slices.Clone(s.all), hidden: s.hiddenNames}) {
		t.Fatal("the listing did not land")
	}
	if !slices.Contains(names(s.entries), "late.txt") {
		t.Errorf("the waiting change was lost: %v", names(s.entries))
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("late.txt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.applyChanges(root, watchedDir{testMounts, root, s.kinds}.statChanges([]string{".hidden"}))
	if slices.Contains(names(s.entries), "late.txt") {
		t.Errorf("a name .hidden lists is shown: %v", names(s.entries))
	}
}

// fakeSource hands over the batches it is given, a tick each.
type fakeSource struct {
	ticks   chan struct{}
	batches chan watchBatch
}

func (f fakeSource) Changed() <-chan struct{} { return f.ticks }
func (f fakeSource) Take() watchBatch         { return <-f.batches }

// Lost changes read the folder again exactly once; an empty batch
// does nothing.
func TestFsdWatchRescansAfterLostEvents(t *testing.T) {
	events, errs := make(chan fsd.Event), make(chan error)
	w := &fsdWatch{ticks: make(chan struct{}, 1), done: make(chan struct{})}
	go w.run(events, errs)
	t.Cleanup(func() {
		close(events)
		close(errs)
		<-w.done
	})
	events <- fsd.Event{Path: "a.png", Kind: fsd.Create}
	errs <- errors.New("watch broke")
	events <- fsd.Event{Path: "b.png", Kind: fsd.Create}
	errs <- errors.New("watch broke again")
	waittest.For(t, w.Changed(), "a tick for the events")
	if b := w.Take(); b.Rescan || len(b.Events) != 2 {
		t.Fatalf("events around a watch error took %+v, want the events alone", b)
	}
	events <- fsd.Event{Path: "c.png", Kind: fsd.Create}
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	events <- fsd.Event{Path: "d.png", Kind: fsd.Create}
	waittest.For(t, w.Changed(), "a tick after lost events")
	if b := w.Take(); !b.Rescan || len(b.Events) != 0 {
		t.Errorf("lost events took %+v, want a rescan alone", b)
	}
}

func TestLostChangesRescanOnce(t *testing.T) {
	src := fakeSource{ticks: make(chan struct{}, 3), batches: make(chan watchBatch, 3)}
	src.batches <- watchBatch{Rescan: true}
	src.batches <- watchBatch{}
	src.batches <- watchBatch{Events: []fsd.Event{{Path: "a.png", Kind: fsd.Modify}}}
	for range 3 {
		src.ticks <- struct{}{}
	}
	close(src.ticks)
	var updates []dirUpdate
	followDir(src, watchedDir{testMounts, browsertest.Tree(t), FilesAndFolders}, func(u dirUpdate) <-chan struct{} {
		updates = append(updates, u)
		return applied
	})
	if len(updates) != 2 || !updates[0].rescan || updates[1].rescan || len(updates[1].changes) != 1 {
		t.Errorf("updates %+v, want one rescan then one change", updates)
	}
}
