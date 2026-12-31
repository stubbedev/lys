package filebrowser

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/xdg"
)

// session is one browse's state, free of widgets: where it is, how
// the listing is filtered and sorted, and the history. The browser
// renders entries and feeds gestures in.
type session struct {
	kinds Kinds
	dir   string
	// files is the type filter a file must pass to show; nil passes
	// every file.
	files func(name string) bool

	// all is the unfiltered listing of listed, re-read only when the
	// directory changes (or changed on disk): every other repaint
	// partitions it in memory; hiddenNames are the names its .hidden
	// lists, listErr is why it could not be read, and loading is set
	// while the listing is being read.
	all         []Entry
	hiddenNames map[string]bool
	listed      string
	listErr     error
	loading     bool
	// mounts are the filesystems folders are listed on; pending are the
	// changes that came while the listing was being read, applied once
	// it lands.
	mounts  *vfs.Mounts
	pending []dirChange
	// request reads dir's listing and hands it to setListing, at once
	// or later (the host reads off the loop).
	request func(dir string)
	// recentFile is the recently-used list the Recent place reads.
	recentFile string
	// trashDirs are the trash directories the Trash place lists.
	trashDirs func() []string

	search    string
	recursive bool
	hidden    bool
	// found accumulates the streamed recursive matches for search, in
	// rank order. It starts with the rows shown that match, whose paths
	// carried holds until the walk finds them too; walking is set until
	// the walk ends.
	found   []match
	carried map[string]struct{}
	walking bool

	view view
	// cols read the Size and Kind columns the view sorts by, a file's
	// kind once per name through kindCache and a folder's item count
	// once a sort through itemsCache: a sort asks them of each entry
	// many times, and an entry found again in ordered must compare as
	// it did when it was placed.
	cols       columns
	kindCache  map[string]string
	itemsCache map[string]itemCount
	// ordered is all in the view's order, kept as changes come and sorted
	// whole only when the listing or the order changes; entries is what
	// the view shows of it (or of found), in order.
	ordered []Entry
	entries []Entry
	// moved counts the entries changes shifted in all and ordered.
	moved int

	back, forward []string
}

// browse is what a session browses: the kinds its listings hold, the
// folder it starts in (else home, else /), the type filter a file
// passes (nil passes every file), the view, and the Kind and Size
// columns' readers.
type browse struct {
	kinds        Kinds
	folder, home string
	files        func(name string) bool
	view         view
	cols         columns
	// hidden and recursive are the view toggles the browse starts with.
	hidden, recursive bool
	// recentFile is the recently-used list the Recent place reads.
	recentFile string
	// trashDirs are the trash directories the Trash place lists.
	trashDirs func() []string
	// request reads a folder's listing for the session and hands it to
	// its setListing: readAtOnce, or later off the loop.
	request func(s *session, dir string)
}

// newSession browses b on mounts. Nothing is listed until the first
// refresh.
func newSession(mounts *vfs.Mounts, b browse) *session {
	s := &session{
		mounts: mounts, kinds: b.kinds, files: b.files, view: b.view, kindCache: map[string]string{}, itemsCache: map[string]itemCount{},
		hidden: b.hidden, recursive: b.recursive, recentFile: b.recentFile, trashDirs: b.trashDirs,
	}
	s.cols = columns{kind: func(e Entry) string { return s.kindOf(e, b.cols.kind) }, items: func(e Entry) (int, bool) { return s.itemsOf(e, b.cols.items) }}
	s.request = func(dir string) { b.request(s, dir) }
	s.dir = startDir(b.folder, b.home)
	return s
}

// readAtOnce lists dir for s as it is read.
func readAtOnce(s *session, dir string) { s.setListing(dir, s.read(dir)) }

// UsableFolder is folder when it is one, else "": a stat, for off the
// loop, which a folder to start in passes first.
func UsableFolder(folder string) string {
	if folder == "" {
		return ""
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return ""
	}
	return folder
}

func startDir(folder, home string) string {
	if folder != "" {
		return folder
	}
	if home != "" {
		return home
	}
	return "/"
}

// kindOf is e's kind as kind names it, named once per name.
func (s *session) kindOf(e Entry, kind func(Entry) string) string {
	name := e.Name()
	k, ok := s.kindCache[name]
	if !ok {
		k = kind(e)
		s.kindCache[name] = k
	}
	return k
}

// itemCount is a folder's item count as columns.items reads it.
type itemCount struct {
	n     int
	known bool
}

// itemsOf is the folder e's item count as items reads it, read once
// until the listing sorts again.
func (s *session) itemsOf(e Entry, items func(Entry) (int, bool)) (int, bool) {
	c, ok := s.itemsCache[e.Path]
	if !ok {
		c.n, c.known = items(e)
		s.itemsCache[e.Path] = c
	}
	return c.n, c.known
}

// searching reports a recursive search in progress: the rows are its
// matches, labelled relative to dir.
func (s *session) searching() bool { return s.recursive && s.search != "" }

// refresh recomputes entries: the cached listing in the view's order
// (or the recursive matches, by relevance) through the hidden rules,
// the type filter (files only) and the search text. A folder not listed
// yet is requested, and shows nothing until its listing arrives.
func (s *session) refresh() {
	if !s.searching() && s.listed != s.dir {
		s.listed, s.all, s.hiddenNames, s.listErr, s.loading, s.pending = s.dir, nil, nil, nil, true, nil
		clear(s.kindCache)
		s.ordered, s.entries = s.ordered[:0], s.entries[:0]
		s.request(s.dir)
		return
	}
	s.partition()
}

// reload reads the folder shown again (it changed on disk), showing
// the listing it has until the new one arrives.
func (s *session) reload() {
	s.loading = true
	s.request(s.dir)
}

// listing is one folder read: its entries, the names its .hidden
// lists, and why it could not be read.
type listing struct {
	entries []Entry
	hidden  map[string]bool
	err     error
}

// read lists dir, or the Recent or trashed files; safe off the loop.
func (s *session) read(dir string) listing {
	switch dir {
	case recentLocation:
		entries, err := ListRecent(s.mounts, s.recentFile, s.kinds)
		return listing{entries: entries, err: err}
	case TrashLocation:
		entries, err := ListTrash(s.mounts, s.trashDirs(), s.kinds)
		return listing{entries: entries, err: err}
	}
	entries, err := listDir(s.mounts, dir, s.kinds)
	return listing{entries: entries, hidden: hiddenNames(s.mounts, dir), err: err}
}

// setListing takes dir's listing when dir is still the folder awaited;
// false for one superseded.
func (s *session) setListing(dir string, l listing) bool {
	if dir != s.listed || !s.loading {
		return false
	}
	s.all, s.hiddenNames, s.listErr, s.loading = l.entries, l.hidden, l.err, false
	pending := s.pending
	s.pending = nil
	s.sortListing()
	s.patch(pending)
	s.partition()
	return true
}

// sortListing puts the listing in the view's order whole, each folder's
// item count read again.
func (s *session) sortListing() {
	clear(s.itemsCache)
	s.ordered = append(s.ordered[:0], s.all...)
	sortEntries(s.ordered, s.view.order, s.cols)
}

// resort sorts the listing whole again and recomputes entries: the
// order changed, or the folder counts the Size column sorts by did.
func (s *session) resort() {
	s.sortListing()
	s.refresh()
}

// compare is the view's order.
func (s *session) compare(a, b Entry) int {
	return compareEntries(a, b, s.view.order, s.cols)
}

// placeOf is where the view's order has e, which is in it.
func (s *session) placeOf(e Entry) int {
	i, found := slices.BinarySearchFunc(s.ordered, e, s.compare)
	if !found {
		panic(fmt.Sprintf("filebrowser: %s is listed but not in the view's order", e.Path))
	}
	return i
}

// dirChange is one name in a listed folder as stated after it changed:
// its entry, or gone; hidden is the folder's .hidden list read again
// when the change was to that file.
type dirChange struct {
	name    string
	entry   Entry
	present bool
	hidden  map[string]bool
}

// watchedDir is a folder followed on disk: where it is, the
// filesystems it lies on, and the kinds of entry it lists.
type watchedDir struct {
	mounts *vfs.Mounts
	dir    string
	kinds  Kinds
}

// statChanges states the names of a change batch in w; safe off the
// loop.
func (w watchedDir) statChanges(names []string) []dirChange {
	changes := make([]dirChange, len(names))
	for i, name := range names {
		e, ok := statEntry(w.mounts, vfs.Join(w.dir, name), w.kinds)
		changes[i] = dirChange{name: name, entry: e, present: ok}
		if name == ".hidden" {
			changes[i].hidden = hiddenNames(w.mounts, w.dir)
		}
	}
	return changes
}

// applyChanges applies changes to dir's listing, row by row; false
// when dir is not the folder listed. Changes coming while the listing
// is read wait for it: each was stated after its event, so applied
// after the listing in order they leave every name as it last was.
func (s *session) applyChanges(dir string, changes []dirChange) bool {
	if dir != s.listed || VirtualLocation(dir) {
		return false
	}
	if s.loading {
		s.pending = append(s.pending, changes...)
		return false
	}
	s.patch(changes)
	s.refresh()
	return true
}

// patch applies changes to the listing, kept sorted by path, and to its
// view order, moving each entry of either at most twice however many
// changes there are. The last of a name's changes is the one it is left
// with.
func (s *session) patch(changes []dirChange) {
	last := make(map[string]int, len(changes))
	for i, c := range changes {
		if c.hidden != nil || c.name == ".hidden" {
			s.hiddenNames = c.hidden
		}
		last[c.name] = i
	}
	prefix := dirPrefix(s.listed)
	var listed, placed []int
	var fresh []Entry
	for i, c := range changes {
		if last[c.name] != i {
			continue
		}
		if at, found := slices.BinarySearchFunc(s.all, Entry{Path: prefix + c.name}, comparePaths); found {
			listed, placed = append(listed, at), append(placed, s.placeOf(s.all[at]))
		}
		if c.present {
			fresh = append(fresh, c.entry)
		}
	}
	s.all = s.replaced(s.all, listed, fresh, comparePaths)
	s.ordered = s.replaced(s.ordered, placed, fresh, s.compare)
}

// replaced is list, sorted by compare, without its entries at gone and
// with fresh.
func (s *session) replaced(list []Entry, gone []int, fresh []Entry, compare func(a, b Entry) int) []Entry {
	slices.Sort(gone)
	slices.SortFunc(fresh, compare)
	kept, dropped := withoutAt(list, gone)
	out, merged := mergeSorted(kept, fresh, compare)
	s.moved += dropped + merged
	return out
}

// partition filters the listing in the view's order, or the matches,
// which matched the query on the walk, in rank order, into entries.
func (s *session) partition() {
	s.entries = s.entries[:0]
	if s.searching() {
		for _, m := range s.found {
			if s.passes(m.entry) {
				s.entries = append(s.entries, m.entry)
			}
		}
		return
	}
	query := newTextFilter(s.search)
	for _, e := range s.ordered {
		if s.passes(e) && query.matches(e.Name()) {
			s.entries = append(s.entries, e)
		}
	}
}

// passes reports e passing the hidden rules and the type filter.
func (s *session) passes(e Entry) bool {
	name := e.Name()
	if !s.hidden && hiddenName(name, s.hiddenNames) {
		return false
	}
	return e.IsDir || s.files == nil || s.files(name)
}

// displayName is a row's label: the basename, or the path below dir
// for a recursive match.
func (s *session) displayName(e Entry) string {
	if s.searching() {
		if rel, err := filepath.Rel(s.dir, e.Path); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return e.Name()
}

// setSearch changes the query. A recursive one keeps the rows shown that
// match it, as its walk will find them, until the walk ends.
func (s *session) setSearch(query string) {
	shown := s.entries
	s.dropSearch()
	s.search = query
	if s.searching() {
		s.walking = true
		s.carry(shown)
	}
	s.refresh()
}

func (s *session) dropSearch() {
	s.search, s.found, s.carried, s.walking = "", nil, nil, false
}

// carry makes those of shown that a walk for the query would find the
// first matches.
func (s *session) carry(shown []Entry) {
	if VirtualLocation(s.dir) {
		return
	}
	query, prefix := newTextFilter(s.search), dirPrefix(s.dir)
	kept := make([]Entry, 0, len(shown))
	s.carried = make(map[string]struct{}, len(shown))
	for _, e := range shown {
		if query.matches(e.Name()) && (s.hidden || !hiddenBelow(strings.TrimPrefix(e.Path, prefix))) {
			kept = append(kept, e)
			s.carried[e.Path] = struct{}{}
		}
	}
	s.found = rankMatches(kept, s.dir, s.search)
}

// hiddenBelow reports a hidden name on the relative path rel.
func hiddenBelow(rel string) bool {
	return slices.ContainsFunc(strings.Split(rel, "/"), func(name string) bool { return hiddenName(name, nil) })
}

// addFound merges a batch of recursive matches for query, ranked and
// sorted by rankMatches, into those found; a batch for a superseded
// query, or after the toggle went off, is dropped.
func (s *session) addFound(query string, batch []match) bool {
	if query != s.search || !s.recursive {
		return false
	}
	s.confirm(batch)
	s.found, _ = mergeSorted(s.found, batch, compareMatches)
	s.refresh()
	return true
}

// confirm drops the carried matches batch holds, which take their place.
func (s *session) confirm(batch []match) {
	if len(s.carried) == 0 {
		return
	}
	confirmed := make(map[string]struct{}, len(batch))
	for _, m := range batch {
		if _, ok := s.carried[m.entry.Path]; ok {
			confirmed[m.entry.Path] = struct{}{}
			delete(s.carried, m.entry.Path)
		}
	}
	s.dropFound(confirmed)
}

func (s *session) dropFound(paths map[string]struct{}) {
	s.found = slices.DeleteFunc(s.found, func(m match) bool {
		_, drop := paths[m.entry.Path]
		return drop
	})
}

// endSearch ends the walk for query: a carried match it did not find is
// gone. It reports false for a superseded query, as addFound does.
func (s *session) endSearch(query string) bool {
	if query != s.search || !s.recursive {
		return false
	}
	s.dropFound(s.carried)
	s.carried, s.walking = nil, false
	s.refresh()
	return true
}

// goTo navigates to dir, recording the departure in the back history
// (a fresh navigation forks it: forward clears) and dropping the
// search so the directory lists in full.
func (s *session) goTo(dir string) {
	if dir != s.dir {
		s.back = append(s.back, s.dir)
		s.forward = nil
		s.dir = dir
	}
	s.dropSearch()
	s.refresh()
}

// goBack goes to the folder before in the history; false at its start.
func (s *session) goBack() bool { return s.walkHistory(&s.back, &s.forward) }

// goForward goes to the folder after in the history; false at its end.
func (s *session) goForward() bool { return s.walkHistory(&s.forward, &s.back) }

// walkHistory goes to the last folder of from, keeping the one shown
// on to.
func (s *session) walkHistory(from, to *[]string) bool {
	if len(*from) == 0 {
		return false
	}
	dir := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, s.dir)
	s.dir = dir
	s.dropSearch()
	s.refresh()
	return true
}

// canUp reports a parent to go up to: none at a filesystem's root, nor
// in Recent or Trash.
func (s *session) canUp() bool { return vfs.Dir(s.dir) != vfs.Clean(s.dir) && !VirtualLocation(s.dir) }

// up goes to the parent; false where there is none (canUp).
func (s *session) up() bool {
	if !s.canUp() {
		return false
	}
	s.goTo(vfs.Dir(s.dir))
	return true
}

// dropped navigates to a dropped folder, or reveals a dropped file in
// its folder.
func (s *session) dropped(path string, isDir bool) {
	if isDir {
		s.goTo(path)
		return
	}
	s.goTo(vfs.Dir(path))
}

// setFiles makes files the type filter.
func (s *session) setFiles(files func(string) bool) {
	s.files = files
	s.refresh()
}

// sortBy sorts by column, ascending, or flipping the direction when it
// already sorts by it.
func (s *session) sortBy(column SortColumn) {
	if column == s.view.order.column {
		s.setSort(sortOrder{column: column, direction: s.view.order.direction.reversed()})
		return
	}
	s.setSort(sortOrder{column: column, direction: ascending})
}

// setSort sorts in order.
func (s *session) setSort(order sortOrder) {
	s.view.order = order
	s.resort()
}

// ResolvePath resolves typed text to the location it names: a
// network location (scheme://host/path) or a file:// URI, an absolute
// path, one under ~ (home), or one relative to dir, its . and ..
// resolved; "" for no text.
func ResolvePath(text, dir, home string) string {
	switch {
	case text == "":
		return ""
	case strings.Contains(text, "://"):
		if l, err := vfs.Parse(text); err == nil {
			return l.String()
		}
		return text
	case !filepath.IsAbs(text):
		if _, ok := xdg.CutTilde(text); !ok {
			return vfs.Clean(vfs.Join(dir, text))
		}
		text = xdg.ExpandHome(text, home)
	}
	return filepath.Clean(text)
}
