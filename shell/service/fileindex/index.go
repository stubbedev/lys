package fileindex

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/fsd"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/gitignore"
)

// DefaultMax is how many entries an index holds unless told otherwise:
// past it, what lies deepest under the roots is left out.
const DefaultMax = 50_000

// RecentMax is how many recently used files an index keeps.
const RecentMax = 200

// settle is how long a burst of changes is let run before the index
// reads what changed, so a build writing thousands of files is one
// update.
const settle = 150 * time.Millisecond

// changeBatch is what one update of an index applies: the directories
// that changed, or everything after events were lost.
type changeBatch struct {
	Dirs   []string
	Rescan bool
}

// Config is what an index covers.
type Config struct {
	// Roots are walked breadth first, each on its own filesystem.
	Roots []string
	Rules Rules
	// RecentPath is the desktop's recently-used.xbel; empty reads none.
	RecentPath string
	// Max caps the entries; 0 is DefaultMax.
	Max int
	// Touched, when set, hears on the index's goroutine what each update
	// read after its Snapshot was published, a file written in place
	// counting as a change of its directory: the whole tree after the
	// first walk and after events were lost, else the directories that
	// changed. It must not block.
	Touched func(Touched)
}

// Touched is what one update of the index read: every directory (All),
// or Dirs.
type Touched struct {
	Dirs []string
	All  bool
}

// kinds are the events the index watches for: names changing, and with
// Touched files written in place, once their writer closed them, so a
// file is read whole and once however many writes made it.
func (c Config) kinds() []fsd.EventKind {
	if c.Touched == nil {
		return []fsd.EventKind{fsd.Create, fsd.Delete}
	}
	return []fsd.EventKind{fsd.Create, fsd.CloseWrite, fsd.Delete}
}

// checked is c with its defaults, an error when it covers nothing.
func (c Config) checked() (Config, error) {
	if len(c.Roots) == 0 {
		return Config{}, errors.New("fileindex: no roots to index")
	}
	if c.Max <= 0 {
		c.Max = DefaultMax
	}
	return c, nil
}

// recentDir is the directory of the recent files' list, where a new one
// replaces it.
func (c Config) recentDir() string { return filepath.Dir(c.RecentPath) }

// touched tells Touched, when set, of what an update read.
func (c Config) touched(t Touched) {
	if c.Touched != nil {
		c.Touched(t)
	}
}

// File is one indexed name.
type File struct {
	// Folder is the folder's path, shared by every file in it.
	Folder string
	Child
}

// Path is the file's full path.
func (f File) Path() string { return join(f.Folder, f.Name) }

// AppendPath appends the file's full path to dst.
func (f File) AppendPath(dst []byte) []byte { return appendJoin(dst, f.Folder, f.Name) }

// Folder is one indexed directory and the children it kept. It is never
// written again, and the snapshots of an index share those that did not
// change between them.
type Folder struct {
	Path string
	Names
}

// Snapshot is the index at one moment. It is never written again.
type Snapshot struct {
	// Folders are breadth first from the roots, so a cut index keeps the
	// shallowest.
	Folders []*Folder
	// Repositories are the directories among Files that hold a git
	// repository, a worktree or a submodule, in the order of Files.
	Repositories []File
	// Recent are the recently used files that exist, newest first.
	Recent []string
	// Ready is false until the first walk has finished; until then the
	// recent files may already be read and Folders empty.
	Ready bool
	// Full reports that the index holds Max entries and leaves the rest
	// out until something is deleted.
	Full bool
}

// Files are the names of every folder in their order.
func (s *Snapshot) Files() iter.Seq[File] {
	return func(yield func(File) bool) {
		for _, f := range s.Folders {
			for _, c := range f.All() {
				if !yield(File{Folder: f.Path, Child: c}) {
					return
				}
			}
		}
	}
}

// Index follows the files under its roots for as long as it is open.
// Its walk and every update run on its own goroutine; Snapshot is safe
// from any.
type Index struct {
	snap    atomic.Pointer[Snapshot]
	changes *feed.Tick
	watcher *fsd.Watcher
	cancel  context.CancelFunc
	done    chan struct{}
	once    sync.Once
}

// Open starts an index: the walk runs behind it, and Snapshot is empty
// and not Ready until it has.
func Open(cfg Config) (*Index, error) {
	return open(cfg, diskOf(cfg.Rules))
}

// Read walks what cfg covers once and follows nothing, for a single
// search.
func Read(ctx context.Context, cfg Config) (*Snapshot, error) {
	cfg, err := cfg.checked()
	if err != nil {
		return nil, err
	}
	t := &tree{cfg: cfg, dirs: map[string]*node{}, watches: unwatched{}, disk: diskOf(cfg.Rules)}
	t.update(ctx, changeBatch{})
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("fileindex: walk %v: %w", cfg.Roots, err)
	}
	return t.snapshot(), nil
}

// disk is how an index reads its directories.
type disk struct {
	list  func(string) (Listing, error)
	mtime func(string) (int64, error)
	// repository reports a git repository in a directory not listed.
	repository func(string) bool
}

func diskOf(r Rules) disk { return disk{list: r.List, mtime: dirMtime, repository: dirRepository} }

func dirRepository(p string) bool {
	var st unix.Stat_t
	return unix.Lstat(join(p, gitignore.Dir), &st) == nil
}

func dirMtime(p string) (int64, error) {
	var st unix.Stat_t
	if err := unix.Stat(p, &st); err != nil {
		return 0, fmt.Errorf("stat %s: %w", p, err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		return 0, fmt.Errorf("%s is no longer a directory", p)
	}
	return st.Mtim.Nano(), nil
}

// watches are the directories whose names an index hears change.
type watches interface {
	add(dir string) error
	// remove ends the watches of dirs; one that has none is left at that.
	remove(dirs []string) error
}

// namesIn watches the names in directories through a watcher.
type namesIn struct{ watcher *fsd.Watcher }

func (n namesIn) pattern(dir string) string { return fsd.Literal(dir) + "/*" }

func (n namesIn) add(dir string) error {
	if err := n.watcher.Add(n.pattern(dir)); err != nil {
		return fmt.Errorf("watch %s: %w", dir, err)
	}
	return nil
}

func (n namesIn) remove(dirs []string) error {
	patterns := make([]string, len(dirs))
	for i, dir := range dirs {
		patterns[i] = n.pattern(dir)
	}
	if err := n.watcher.Remove(patterns...); err != nil {
		return fmt.Errorf("stop watching %d directories, %s first: %w", len(dirs), dirs[0], err)
	}
	return nil
}

// unwatched are the watches of a single read, which hears no change.
type unwatched struct{}

func (unwatched) add(string) error      { return nil }
func (unwatched) remove([]string) error { return nil }

// open is Open reading its directories through d.
func open(cfg Config, d disk) (*Index, error) {
	cfg, err := cfg.checked()
	if err != nil {
		return nil, err
	}
	w, err := fsd.New(fsd.WithKinds(cfg.kinds()...))
	if err != nil {
		return nil, fmt.Errorf("fileindex: watch %v: %w", cfg.Roots, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ix := &Index{changes: feed.NewTick(), watcher: w, cancel: cancel, done: make(chan struct{})}
	ix.snap.Store(&Snapshot{})
	t := &tree{cfg: cfg, dirs: map[string]*node{}, watches: namesIn{w}, disk: d}
	go ix.run(ctx, t, w.Events(), w.Errors())
	return ix, nil
}

// Snapshot is the index as it stands.
func (ix *Index) Snapshot() *Snapshot { return ix.snap.Load() }

// Changes ticks after each new Snapshot, coalesced, until stop or
// Close closes it. A reader subscribes before it reads the Snapshot, so
// none published between the two is missed.
func (ix *Index) Changes() (ticks <-chan struct{}, stop func()) { return ix.changes.Subscribe() }

func (ix *Index) publish(s *Snapshot) {
	ix.snap.Store(s)
	feed.Notify(ix.changes)
}

// Close stops following the files and waits for the goroutine to end.
func (ix *Index) Close() {
	ix.once.Do(func() {
		ix.cancel()
		_ = ix.watcher.Close()
		<-ix.done
		ix.changes.Close()
	})
}

func (ix *Index) run(ctx context.Context, t *tree, events <-chan fsd.Event, errs <-chan error) {
	defer close(ix.done)
	if t.followRecent(false, false) {
		ix.publish(&Snapshot{Recent: t.recent})
	}
	t.update(ctx, changeBatch{})
	if ctx.Err() != nil {
		return
	}
	ix.publish(t.snapshot())
	t.cfg.touched(Touched{All: true})
	timer := time.NewTimer(0)
	<-timer.C
	pending := false
	var dirs []string
	seen := map[string]struct{}{}
	rescan := false
	for {
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			dir := filepath.Dir(ev.Path)
			if _, ok := seen[dir]; !ok {
				seen[dir] = struct{}{}
				dirs = append(dirs, dir)
			}
			if !pending {
				pending = true
				timer.Reset(settle)
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				rescan = true
				if !pending {
					pending = true
					timer.Reset(settle)
				}
			} else {
				log.Printf("fileindex: %v", err)
			}
		case <-timer.C:
			pending = false
			b := changeBatch{Dirs: dirs, Rescan: rescan}
			dirs, rescan = nil, false
			clear(seen)
			if t.update(ctx, b) {
				ix.publish(t.snapshot())
			}
			t.cfg.touched(Touched{Dirs: b.Dirs, All: b.Rescan})
		}
	}
}

// node is one indexed directory: the folder snapshots hold, replaced
// whole when it changes, the inode its parent listed it with, and the
// last snapshot it is in. A repository the walk did not list has a node
// without a folder.
type node struct {
	folder     *Folder
	repository bool
	depth      int
	dev        uint64
	ino        uint64
	mtime      int64
	round      uint64
}

// tree is the index's own state, touched only by its goroutine.
type tree struct {
	cfg     Config
	dirs    map[string]*node
	count   int
	watches watches
	disk    disk
	// unsettled are the directories watched or dropped since the last
	// update settled which watches to keep.
	unsettled []string
	// watchFailed has logged that a directory could not be watched, and
	// unwatchFailed that watches could not be removed.
	watchFailed, unwatchFailed bool
	loggedFull                 bool
	recentMtime                int64
	recent                     []string
	recentListed               []string
	// round numbers the snapshots, path is where a child's path is put
	// together to look it up, and kept a folder's names listed again.
	round uint64
	path  []byte
	kept  packer
}

// child is the indexed directory name of dir, nil for none.
func (t *tree) child(dir, name string) *node {
	t.path = appendJoin(t.path[:0], dir, name)
	return t.dirs[string(t.path)]
}

// update applies what the watch saw to the tree, then reads the list of
// recent files again when the watch saw its directory change or its
// modification time moved. The time alone does not tell: the kernel
// stamps a rewrite with a coarse clock, so one soon after the last read
// can keep the old time. When an indexed directory changed, it looks
// which of the listed files exist, since one deleted leaves them. It
// reports whether anything changed.
func (t *tree) update(ctx context.Context, b changeBatch) bool {
	changed := t.updateTree(ctx, b)
	if ctx.Err() != nil {
		return changed
	}
	t.unwatchGone()
	return t.followRecent(t.recentReported(b), changed) || changed
}

// recentReported reports whether b names the recent list's directory,
// or asks for everything to be read again.
func (t *tree) recentReported(b changeBatch) bool {
	return t.cfg.RecentPath != "" && (b.Rescan || slices.Contains(b.Dirs, t.cfg.recentDir()))
}

// updateTree walks the roots not indexed yet and lists again the
// directories b names, or with a rescan every one whose modification
// time moved. It reports whether the tree changed.
func (t *tree) updateTree(ctx context.Context, b changeBatch) bool {
	if b.Rescan {
		return t.sweep(ctx)
	}
	changed := t.walkMissingRoots(ctx)
	for _, p := range b.Dirs {
		if ctx.Err() != nil {
			return changed
		}
		if n, ok := t.dirs[p]; ok && n.folder != nil {
			changed = t.relist(ctx, p, n) || changed
		}
	}
	return changed
}

// sweep brings the whole tree up to the disk: roots not indexed yet are
// walked, directories whose modification time moved are listed again
// and what they gained or lost applied. It reports whether anything did.
func (t *tree) sweep(ctx context.Context) bool {
	changed := t.walkMissingRoots(ctx)
	paths := make([]string, 0, len(t.dirs))
	for p := range t.dirs {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		if ctx.Err() != nil {
			return changed
		}
		n, ok := t.dirs[p]
		if !ok {
			continue
		}
		if n.folder == nil {
			changed = t.note(start{path: p, depth: n.depth, dev: n.dev, ino: n.ino}) || changed
			continue
		}
		mtime, err := t.disk.mtime(p)
		if err != nil {
			t.drop(p)
			changed = true
			continue
		}
		if mtime == n.mtime {
			continue
		}
		changed = t.relist(ctx, p, n) || changed
	}
	return changed
}

func (t *tree) walkMissingRoots(ctx context.Context) bool {
	changed := false
	for _, r := range t.cfg.Roots {
		if n, ok := t.dirs[r]; !ok || n.folder == nil {
			changed = t.walkFrom(ctx, []start{{path: r}}) || changed
		}
	}
	return changed
}

// followRecent brings the recent files up to their list, read again when a
// change beside it was reported or it moved, and to the files that exist,
// looked at again when the tree changed. It reports whether they changed.
func (t *tree) followRecent(reported, changed bool) bool {
	mtime, followed := t.recentListMtime()
	switch {
	case !followed:
		return false
	case reported, mtime != t.recentMtime, t.recent == nil:
		return t.readRecent(mtime)
	case changed:
		return t.settleRecent()
	}
	return false
}

func (t *tree) recentListMtime() (mtime int64, followed bool) {
	if t.cfg.RecentPath == "" {
		return 0, false
	}
	var st unix.Stat_t
	if err := unix.Stat(t.cfg.RecentPath, &st); err != nil {
		return 0, true
	}
	return st.Mtim.Nano(), true
}

func (t *tree) readRecent(mtime int64) bool {
	if t.recent == nil {
		t.watchDir(t.cfg.recentDir())
	}
	t.recentMtime = mtime
	listed, err := listedRecent(t.cfg.RecentPath)
	if err != nil {
		log.Printf("fileindex: recent files: %v", err)
	}
	t.recentListed = listed
	return t.settleRecent()
}

// settleRecent takes the files of the list that exist and reports whether
// they are others than before.
func (t *tree) settleRecent() bool {
	recent := existing(t.recentListed, RecentMax)
	if slices.Equal(recent, t.recent) && t.recent != nil {
		return false
	}
	t.recent = recent
	return true
}

// walkFrom indexes the trees at starts within what the cap leaves. Each
// directory is watched before it is read, so what changes in it meanwhile
// is either read or reported.
func (t *tree) walkFrom(ctx context.Context, starts []start) bool {
	left := t.cfg.Max - t.count
	if left <= 0 {
		t.noteFull()
		for _, s := range starts {
			t.note(s)
		}
		return false
	}
	added := false
	watched := func(dir string) (Listing, error) {
		t.watchDir(dir)
		t.unsettled = append(t.unsettled, dir)
		return t.disk.list(dir)
	}
	end := walker{list: watched, limit: left, visit: func(d Dir) {
		t.drop(d.Path)
		t.dirs[d.Path] = &node{folder: &Folder{Path: d.Path, Names: d.Names}, repository: d.repository, depth: d.Depth, dev: d.Dev, ino: d.ino, mtime: d.Mtime}
		t.count += d.Len()
		added = true
	}, passed: func(s start) { t.note(s) }}.walk(ctx, starts)
	if end == Full {
		t.noteFull()
	}
	return added
}

// note keeps a directory the walk did not list only while it holds a
// repository, and reports whether that changed. One listed as a root of
// its own stays as it is.
func (t *tree) note(s start) bool {
	n, held := t.dirs[s.path]
	if held && n.folder != nil {
		return false
	}
	if !t.disk.repository(s.path) {
		t.drop(s.path)
		return held
	}
	t.dirs[s.path] = &node{repository: true, depth: s.depth, dev: s.dev, ino: s.ino}
	return !held
}

// relist reads p again and applies the difference to the tree.
func (t *tree) relist(ctx context.Context, p string, n *node) bool {
	l, err := t.disk.list(p)
	if err != nil {
		t.drop(p)
		return true
	}
	n.mtime = l.Mtime
	places := make(map[string]int, l.Len())
	for i, c := range l.All() {
		places[c.Name] = i
	}
	held := make([]bool, l.Len())
	kept := &t.kept
	kept.reset()
	changed := l.repository != n.repository
	n.repository = l.repository
	for _, c := range n.folder.All() {
		if i, ok := places[c.Name]; ok && l.At(i).Dir == c.Dir && !t.replaced(p, c, l.inos[i]) {
			held[i] = true
			if c.Dir && !t.listed(p, c.Name) {
				changed = t.note(n.below(p, c.Name, l.inos[i])) || changed
			}
			continue
		}
		changed = true
		t.count--
		if c.Dir {
			t.drop(join(p, c.Name))
		}
	}
	var fresh []start
	for i, c := range l.All() {
		if held[i] {
			kept.add(c.Name, c.Dir)
			continue
		}
		if t.count >= t.cfg.Max {
			t.noteFull()
			continue
		}
		kept.add(c.Name, c.Dir)
		t.count++
		changed = true
		if c.Dir {
			fresh = append(fresh, n.below(p, c.Name, l.inos[i]))
		}
	}
	if changed {
		n.folder = &Folder{Path: n.folder.Path, Names: kept.names()}
	}
	if len(fresh) > 0 {
		t.walkFrom(ctx, fresh)
	}
	return changed
}

// below is where a walk of n's child name, with the inode ino, starts;
// dir is n's own path.
func (n *node) below(dir, name string, ino uint64) start {
	return start{path: join(dir, name), depth: n.depth + 1, dev: n.dev, ino: ino}
}

// listed reports that dir's child name is a directory the walk listed.
func (t *tree) listed(dir, name string) bool {
	n := t.child(dir, name)
	return n != nil && n.folder != nil
}

// replaced reports a child of dir indexed as another directory than the
// one its name now is, with the inode ino: one moved into the place of
// one moved away.
func (t *tree) replaced(dir string, c Child, ino uint64) bool {
	if !c.Dir {
		return false
	}
	n := t.child(dir, c.Name)
	return n != nil && n.ino != ino
}

// drop forgets p and everything indexed below it.
func (t *tree) drop(p string) {
	n, ok := t.dirs[p]
	if !ok {
		return
	}
	delete(t.dirs, p)
	if n.folder == nil {
		return
	}
	t.unsettled = append(t.unsettled, p)
	t.count -= n.folder.Len()
	for _, c := range n.folder.All() {
		if c.Dir {
			t.drop(join(p, c.Name))
		}
	}
}

func (t *tree) watchDir(p string) {
	if err := t.watches.add(p); err != nil && !t.watchFailed {
		t.watchFailed = true
		log.Printf("fileindex: %v; changes there and in other directories that fail the same way stay unseen", err)
	}
}

// unwatchGone removes the watches of the directories that left the index,
// or that the walk watched and could not take into it. What waits for a
// name to appear keeps its watch: a root that is gone, and the recent
// list's directory.
func (t *tree) unwatchGone() {
	gone := slices.DeleteFunc(t.unsettled, t.needsWatch)
	t.unsettled = nil
	if len(gone) == 0 {
		return
	}
	if err := t.watches.remove(gone); err != nil {
		t.unsettled = gone
		if !t.unwatchFailed {
			t.unwatchFailed = true
			log.Printf("fileindex: %v; trying again with each update", err)
		}
	}
}

func (t *tree) needsWatch(dir string) bool {
	n, ok := t.dirs[dir]
	return ok && n.folder != nil || slices.Contains(t.cfg.Roots, dir) ||
		t.cfg.RecentPath != "" && dir == t.cfg.recentDir()
}

func (t *tree) noteFull() {
	if !t.loggedFull {
		t.loggedFull = true
		log.Printf("fileindex: holding its cap of %d entries; deeper files are left out", t.cfg.Max)
	}
}

// snapshot is the tree breadth first from the roots, a folder under two
// of them once.
func (t *tree) snapshot() *Snapshot {
	t.round++
	s := &Snapshot{Folders: make([]*Folder, 0, len(t.dirs)), Recent: t.recent, Ready: true, Full: t.count >= t.cfg.Max}
	take := func(n *node) {
		if n != nil && n.folder != nil && n.round != t.round {
			n.round = t.round
			s.Folders = append(s.Folders, n.folder)
		}
	}
	for _, r := range t.cfg.Roots {
		take(t.dirs[r])
	}
	for i := 0; i < len(s.Folders); i++ { //nolint:intrange // take adds folders to it
		f := s.Folders[i]
		for _, c := range f.All() {
			if !c.Dir {
				continue
			}
			n := t.child(f.Path, c.Name)
			if n != nil && n.repository {
				s.Repositories = append(s.Repositories, File{Folder: f.Path, Child: c})
			}
			take(n)
		}
	}
	return s
}
