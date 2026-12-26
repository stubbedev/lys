package filebrowser

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
)

// listedSession is a session over a folder whose listing is entries,
// as a browse that read it holds it.
func listedSession(t *testing.T, entries []Entry) (*session, string) {
	t.Helper()
	root := browsertest.Tree(t)
	s := open(t, FilesAndFolders, root, nil)
	s.request = func(string) {}
	s.reload()
	for i := range entries {
		entries[i].Path = dirPrefix(root) + entries[i].Path
	}
	slices.SortFunc(entries, comparePaths)
	if !s.setListing(root, listing{entries: entries}) {
		t.Fatal("the listing did not land")
	}
	return s, root
}

// randomEntry is a folder or a file named from a small alphabet in
// both cases, so names tie under case folding, with a size and time
// drawn from few values, so columns tie too.
func randomEntry(r *rand.Rand) Entry {
	letters := []byte("aAbBcC.")
	name := make([]byte, 1+r.IntN(4))
	for i := range name {
		name[i] = letters[r.IntN(len(letters))]
	}
	ext := []string{".png", ".txt", ".go", ""}[r.IntN(4)]
	return Entry{
		Path:     string(name) + ext,
		IsDir:    r.IntN(5) == 0,
		Size:     int64(r.IntN(4)),
		Modified: time.Unix(int64(r.IntN(4)), 0),
	}
}

// requireViewOrder fails unless the session's order is the listing
// sorted whole, and entries what the view shows of it.
func requireViewOrder(t *testing.T, s *session, what string) {
	t.Helper()
	want := slices.Clone(s.all)
	sortEntries(want, s.view.order, s.cols)
	if !slices.Equal(s.ordered, want) {
		t.Fatalf("%s: the view order is %v, want the listing sorted whole: %v", what, names(s.ordered), names(want))
	}
	var shown []Entry
	for _, e := range want {
		if s.passes(e) && newTextFilter(s.search).matches(e.Name()) {
			shown = append(shown, e)
		}
	}
	if !slices.Equal(s.entries, shown) {
		t.Fatalf("%s: entries are %v, want %v", what, names(s.entries), names(shown))
	}
}

// Changes keep the view order a whole sort makes, under every column
// and direction: a file appearing, going, changing size or time, and
// a rename that moves its row, as a sort-column change does too.
func TestChangesKeepTheViewOrderAWholeSortMakes(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, col := range []SortColumn{SortName, SortSize, SortModified, SortKind} {
		for _, direction := range []sortDirection{ascending, descending} {
			seen := map[string]bool{}
			var entries []Entry
			for len(entries) < 60 {
				e := randomEntry(r)
				if !seen[e.Path] {
					seen[e.Path] = true
					entries = append(entries, e)
				}
			}
			s, root := listedSession(t, entries)
			s.setSort(sortOrder{column: col, direction: direction})
			requireViewOrder(t, s, fmt.Sprintf("sorted by %s direction %d", sortNames[col], direction))
			for step := range 200 {
				var changes []dirChange
				batch := 1 + r.IntN(3)
				if step%20 == 0 {
					batch = 80
				}
				for range batch {
					e := randomEntry(r)
					name := e.Path
					e.Path = dirPrefix(root) + name
					if r.IntN(3) == 0 {
						changes = append(changes, dirChange{name: name})
						continue
					}
					changes = append(changes, dirChange{name: name, entry: e, present: true})
				}
				if !s.applyChanges(root, changes) {
					t.Fatal("the changes did not apply")
				}
				requireViewOrder(t, s, fmt.Sprintf("by %s direction %d, step %d", sortNames[col], direction, step))
			}
			s.setSearch("a")
			requireViewOrder(t, s, "filtered")
			s.setSort(sortOrder{column: (col + 1) % 4, direction: direction.reversed()})
			requireViewOrder(t, s, "sorted by another column")
		}
	}
}

// A batch of changes moves each entry a bounded number of times, however
// many files it adds or takes away.
func TestABatchOfChangesMovesEachEntryOnce(t *testing.T) {
	const perEntry = 2
	for _, n := range []int{200, 800} {
		s, root := listedSession(t, nil)
		added, gone := make([]dirChange, n), make([]dirChange, n)
		var mixed [2][]dirChange
		for i := range n {
			name := fmt.Sprintf("file-%05d", n-i)
			added[i] = dirChange{name: name, entry: Entry{Path: dirPrefix(root) + name, Size: int64(i)}, present: true}
			gone[n-1-i] = dirChange{name: name}
			mixed[i%2] = append(mixed[i%2], added[i])
		}
		half := n / 2
		for _, step := range []struct {
			what    string
			changes []dirChange
			left    int
		}{
			{"adding half", added[half:], n - half},
			{"adding the rest", added[:half], n},
			{"changing them all", added, n},
			{"taking them away", gone, 0},
			{"adding every other", mixed[0], n / 2},
			{"adding the ones between", mixed[1], n},
		} {
			s.moved = 0
			s.applyChanges(root, step.changes)
			if len(s.all) != step.left {
				t.Errorf("%s: %d entries listed, want %d", step.what, len(s.all), step.left)
			}
			requireViewOrder(t, s, step.what)
			if s.moved > 2*perEntry*n {
				t.Errorf("%s of %d files moved %d entries of the two orders, want at most %d", step.what, n, s.moved, 2*perEntry*n)
			}
		}
	}
}

// countKinds counts the Kind column reads a session's order makes:
// every comparison of two files sorted by Kind reads both.
func countKinds(s *session) *int {
	n := new(int)
	kind := s.cols.kind
	s.cols.kind = func(e Entry) string {
		*n++
		return kind(e)
	}
	return n
}

// A file appearing in a large folder is placed by a binary search,
// never by sorting the folder again, and a search keystroke filters
// the order it holds without comparing two entries.
func TestAChangeAndAKeystrokeSortNothing(t *testing.T) {
	const listed, added = 20_000, 500
	entries := make([]Entry, listed)
	for i := range entries {
		entries[i] = Entry{Path: fmt.Sprintf("file-%05d.txt", i), Size: int64(i % 97)}
	}
	s, root := listedSession(t, entries)
	s.setSort(sortOrder{column: SortKind, direction: ascending})
	reads := countKinds(s)
	for i := range added {
		name := fmt.Sprintf("new-%03d.png", i)
		e := Entry{Path: dirPrefix(root) + name}
		s.applyChanges(root, []dirChange{{name: name, entry: e, present: true}})
	}
	perPlace := 2 * 2 * 16
	if *reads > added*perPlace {
		t.Errorf("placing %d new files read %d kinds, want at most %d: a binary search each", added, *reads, added*perPlace)
	}
	requireViewOrder(t, s, "after the new files")
	*reads = 0
	s.setSearch("new-1")
	if *reads != 0 {
		t.Errorf("a search keystroke compared entries, reading %d kinds", *reads)
	}
	if len(s.entries) != 100 {
		t.Errorf("the search shows %d entries, want 100", len(s.entries))
	}
	requireViewOrder(t, s, "searching")
}

// A batch of recursive matches merges into those found in rank order,
// each ranked once off the loop: the merge allocates no more than the
// batch is long, and the order is the one a whole sort makes.
func TestAddFoundMergesARankedBatch(t *testing.T) {
	root := browsertest.Tree(t)
	s := open(t, FilesAndFolders, root, nil)
	s.recursive = true
	s.setSearch("a")
	var all []Entry
	for i := range 1000 {
		all = append(all, Entry{Path: fmt.Sprintf("%s/d%d/%s%03d.txt", root, i%7, []string{"a", "xa", "ba"}[i%3], i)})
	}
	s.found = slices.Clip(rankMatches(all[:936], root, "a"))
	batch := rankMatches(all[936:], root, "a")
	var merged bool
	allocs := testbuild.AllocsPerRun(1, func() { merged = s.addFound("a", batch) })
	if !merged {
		t.Fatal("the batch for the live query was dropped")
	}
	if allocs > float64(len(batch)) {
		t.Errorf("merging %d matches allocated %v times, want at most %d", len(batch), allocs, len(batch))
	}
	s.found = slices.Clip(rankMatches(all[:936], root, "a"))
	s.addFound("a", batch)
	want := rankMatches(all, root, "a")
	if !slices.Equal(s.found, want) {
		t.Error("the merged matches differ from the whole set ranked and sorted")
	}
}

// heldLoop stands in for the loop a follower hands updates to: what it
// is handed waits until run.
type heldLoop struct {
	mu     sync.Mutex
	queued []func()
}

func (l *heldLoop) invoke(fn func()) {
	l.mu.Lock()
	l.queued = append(l.queued, fn)
	l.mu.Unlock()
}

func (l *heldLoop) take() []func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	q := l.queued
	l.queued = nil
	return q
}

// mergingSource merges the events it is told of until Take, ticking
// once per burst as the folder watcher does.
type mergingSource struct {
	mu     sync.Mutex
	events []fsd.Event
	takes  int
	ticks  chan struct{}
}

func (m *mergingSource) Changed() <-chan struct{} { return m.ticks }

func (m *mergingSource) Take() watchBatch {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.takes++
	b := watchBatch{Events: m.events}
	m.events = nil
	return b
}

func (m *mergingSource) note(name string) {
	m.mu.Lock()
	m.events = append(m.events, fsd.Event{Path: name, Kind: fsd.Create})
	m.mu.Unlock()
	select {
	case m.ticks <- struct{}{}:
	default:
	}
}

// A follower takes the next burst only once the loop applied the one
// before: files appearing while the loop is busy merge into one update,
// never one queued apply each.
func TestFollowDirWaitsForTheLoopToApply(t *testing.T) {
	dir := browsertest.Tree(t)
	src := &mergingSource{ticks: make(chan struct{}, 1)}
	loop := &heldLoop{}
	var names int
	done := make(chan struct{})
	go func() {
		defer close(done)
		followDir(src, watchedDir{testMounts, dir, FilesAndFolders}, func(u dirUpdate) <-chan struct{} {
			ran := make(chan struct{})
			loop.invoke(func() {
				names += len(u.changes)
				close(ran)
			})
			return ran
		})
	}()
	src.note("first.txt")
	waittest.Until(t, func() bool {
		loop.mu.Lock()
		defer loop.mu.Unlock()
		return len(loop.queued) == 1
	}, "the first update to reach the loop")
	for i := range 499 {
		src.note(fmt.Sprintf("more-%03d.txt", i))
	}
	waittest.Until(t, func() bool { return len(src.ticks) == 0 }, "the follower to see the burst")
	src.mu.Lock()
	takes := src.takes
	src.mu.Unlock()
	if takes != 1 {
		t.Errorf("the follower took %d bursts before the loop applied the first, want 1", takes)
	}
	applies := 0
	for names < 500 {
		var q []func()
		waittest.Until(t, func() bool { q = loop.take(); return len(q) > 0 }, "the next update")
		for _, fn := range q {
			fn()
			applies++
		}
	}
	if applies != 2 {
		t.Errorf("500 files appearing while the loop was busy took %d applies, want 2", applies)
	}
	close(src.ticks)
	waittest.For(t, done, "the follower to end once its source closed")
}

// A follower waiting for the loop ends once its source closes, though
// the loop never ran the update, as after the loop ended.
func TestFollowDirEndsWhileTheLoopHoldsItsUpdate(t *testing.T) {
	src := &mergingSource{ticks: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		followDir(src, watchedDir{testMounts, browsertest.Tree(t), FilesAndFolders}, func(dirUpdate) <-chan struct{} { return make(chan struct{}) })
	}()
	src.note("a.txt")
	waittest.Until(t, func() bool { return len(src.ticks) == 0 }, "the follower to take the burst")
	close(src.ticks)
	waittest.For(t, done, "the follower to end")
}
