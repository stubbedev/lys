package opener

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stubbedev/fsd"
	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
	"github.com/stubbedev/lys/lib/inotify"
	"github.com/stubbedev/lys/lib/xdg"
)

// Index is the system's Resolver kept current off the caller's
// goroutine, for a caller that must not wait on a scan of every
// application directory and $PATH (a UI loop): it is built once in the
// background, and again after anything a build reads changes. Its
// lookups only read the last build.
type Index struct {
	mu       sync.Mutex
	resolver Resolver
	ready    bool
	stop     chan struct{}
	done     chan struct{}
	first    chan struct{}
	// landed ticks after each build lands.
	landed chan struct{}
}

// NewIndex is the index of env's resolver, over db, of the application
// directories, the mimeapps.list directories and $PATH as they stand
// and as they change, building from now on. A process builds one at its
// edge and hands it to every lookup of an installed app, so the process
// scans once, and never on the goroutine asking; Close stops it.
func NewIndex(env xdg.Env, db *mime.Database) *Index {
	return watchIndex(func() indexSources { return sourcesOf(env) }, func() built { return scan(env, db) })
}

// Resolver is the resolver the last build made; false before the first
// build landed. It never waits, for a UI loop.
func (ix *Index) Resolver() (Resolver, bool) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return ix.resolver, ix.ready
}

// Wait is the resolver the last build made, waiting for the first
// build to land; never on a UI loop.
func (ix *Index) Wait() Resolver {
	<-ix.first
	r, _ := ix.Resolver()
	return r
}

// Close stops following changes and waits for a build running to end.
func (ix *Index) Close() {
	close(ix.stop)
	<-ix.done
}

func watchIndex(sources func() indexSources, build func() built) *Index {
	ix := &Index{stop: make(chan struct{}), done: make(chan struct{}), first: make(chan struct{}), landed: make(chan struct{}, 1)}
	go ix.run(sources, build)
	return ix
}

// run watches what a build reads, then builds, so a change while it
// builds is never missed, and builds again after every change that can
// change a build. The watches stay for as long as the source paths lead
// where they led. An index that cannot watch keeps its last build.
func (ix *Index) run(sources func() indexSources, build func() built) {
	defer close(ix.done)
	for {
		w, err := watchSources(sources())
		if err != nil {
			log.Printf("opener: the installed apps stop following changes: %v", err)
			ix.land(build().resolver)
			<-ix.stop
			return
		}
		moved := ix.follow(w, build)
		if err := w.close(); err != nil {
			log.Printf("opener: %v", err)
		}
		if !moved {
			return
		}
	}
}

// follow builds, and again as w says, until a source path leads
// elsewhere, true, or the index is closed, false.
func (ix *Index) follow(w *sourceWatch, build func() built) (moved bool) {
	b := build()
	ix.land(b.resolver)
	for {
		c, ok := w.wait(ix.stop, b.programs)
		switch {
		case !ok:
			return false
		case c.moved:
			return true
		case c.read || c.turned():
			b = build()
			ix.land(b.resolver)
		}
	}
}

func (ix *Index) land(r Resolver) {
	ix.mu.Lock()
	ix.resolver = r
	if !ix.ready {
		ix.ready = true
		close(ix.first)
	}
	ix.mu.Unlock()
	select {
	case ix.landed <- struct{}{}:
	default:
	}
}

// indexSources are what a build reads: trees, the application
// directories, whole; programs, the $PATH directories, by the programs
// it asks for; lists, the mimeapps.list directories, by those lists'
// names.
type indexSources struct {
	trees, programs, lists []string
}

func sourcesOf(env xdg.Env) indexSources {
	return indexSources{
		trees:    desktopentry.ApplicationDirs(env),
		programs: filepath.SplitList(env("PATH")),
		lists:    env.ConfigSearchPath(),
	}
}

// change is what some events mean to an index.
type change struct {
	// moved: a source path may lead elsewhere, or events were lost.
	moved bool
	// read: a file a build reads whole changed.
	read bool
	// programs are the ones a build asked for whose file in a $PATH
	// directory came, went or changed its permissions.
	programs desktopentry.Programs
}

// turned says whether a program is installed now that a build did not
// find, or the other way around: one written over is as installed as
// before.
func (c change) turned() bool {
	for program, was := range c.programs {
		if desktopentry.ProgramInstalled(program) != was {
			return true
		}
	}
	return false
}

// watchedDir is why a directory is watched: for the programs in it, the
// mimeapps.list files in it, or the names in it a source path goes
// through that are a symlink or missing.
type watchedDir struct {
	programs, lists bool
	anchors         []string
}

const (
	entryMoved = unix.IN_CREATE | unix.IN_DELETE | unix.IN_MOVED_FROM | unix.IN_MOVED_TO
	dirGone    = unix.IN_MOVE_SELF | unix.IN_IGNORED

	watchAnchors  = entryMoved | unix.IN_MOVE_SELF
	watchPrograms = watchAnchors | unix.IN_ATTRIB
	watchLists    = watchAnchors | unix.IN_CLOSE_WRITE
	watchRoot     = unix.IN_MOVE_SELF
)

// entryChange is one name in a watched directory something happened to.
type entryChange struct {
	dir  *watchedDir
	name string
	// gone: it was the directory itself that went, or events were lost.
	gone bool
}

// mark notes on c what the entry means to an index whose last build
// asked for programs, and says whether it means anything.
func (e entryChange) mark(c *change, asked desktopentry.Programs) bool {
	if e.gone || slices.Contains(e.dir.anchors, e.name) {
		c.moved = true
		return true
	}
	marked := false
	if e.dir.lists && strings.HasSuffix(e.name, desktopentry.MimeAppsList) {
		c.read, marked = true, true
	}
	if !e.dir.programs {
		return marked
	}
	for program, installed := range asked {
		if filepath.Base(program) == e.name {
			if c.programs == nil {
				c.programs = desktopentry.Programs{}
			}
			c.programs[program], marked = installed, true
		}
	}
	return marked
}

// sourceWatch follows the sources: the trees whole, every other
// directory by its entries.
type sourceWatch struct {
	trees   *fsd.Watcher
	flat    *inotify.Watch
	dirs    map[inotify.Descriptor]*watchedDir
	entries chan entryChange
	closing chan struct{}
	reading sync.WaitGroup
}

func watchSources(src indexSources) (*sourceWatch, error) {
	trees, err := fsd.New()
	if err != nil {
		return nil, fmt.Errorf("opener: watch the application directories: %w", err)
	}
	flat, err := inotify.New()
	if err != nil {
		return nil, errors.Join(fmt.Errorf("opener: watch the mimeapps.list and $PATH directories: %w", err), trees.Close())
	}
	w := &sourceWatch{trees: trees, flat: flat, dirs: map[inotify.Descriptor]*watchedDir{}, entries: make(chan entryChange), closing: make(chan struct{})}
	if err := w.addAll(src); err != nil {
		return nil, errors.Join(err, trees.Close(), flat.Close())
	}
	w.reading.Go(w.read)
	return w, nil
}

func (w *sourceWatch) addAll(src indexSources) error {
	for _, dir := range src.trees {
		root, err := w.resolve(dir)
		if err != nil {
			return err
		}
		if root == "" {
			continue
		}
		if err := unlessGone(w.trees.Add(fsd.Literal(root))); err != nil {
			return fmt.Errorf("opener: watch %s: %w", root, err)
		}
		if err := w.watchDir(root, watchRoot, func(*watchedDir) {}); err != nil {
			return err
		}
	}
	for _, flat := range []struct {
		dirs []string
		mask uint32
		as   func(*watchedDir)
	}{
		{src.programs, watchPrograms, func(d *watchedDir) { d.programs = true }},
		{src.lists, watchLists, func(d *watchedDir) { d.lists = true }},
	} {
		for _, dir := range flat.dirs {
			real, err := w.resolve(dir)
			if err != nil {
				return err
			}
			if real == "" {
				continue
			}
			if err := w.watchDir(real, flat.mask, flat.as); err != nil {
				return err
			}
		}
	}
	return nil
}

// resolve is dir through the symlinks on the way, which a recursive walk
// would not enter, "" when it is not there or this user cannot look into
// it: then it holds nothing a build reads. Each symlink and the first
// part missing is anchored, so its change sets the watches up anew.
func (w *sourceWatch) resolve(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", nil
	}
	dir = filepath.Clean(dir)
	for at := string(filepath.Separator); at != dir; {
		rest := strings.TrimPrefix(strings.TrimPrefix(dir, at), string(filepath.Separator))
		name, _, _ := strings.Cut(rest, string(filepath.Separator))
		next := filepath.Join(at, name)
		info, err := os.Lstat(next)
		missing := errors.Is(err, fs.ErrNotExist)
		if err != nil && !missing {
			return "", nil //nolint:nilerr // a path this user cannot look into holds nothing a build reads
		}
		if missing || info.Mode()&fs.ModeSymlink != 0 {
			if err := w.watchDir(at, watchAnchors, func(d *watchedDir) { d.anchors = append(d.anchors, name) }); err != nil {
				return "", err
			}
		}
		if missing {
			return "", nil
		}
		at = next
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", nil //nolint:nilerr // a directory gone since it was looked at holds nothing a build reads, and its anchor brings it back
	}
	return real, nil
}

// watchDir watches dir for the events of mask and notes why, unless it
// went since it was looked at or this user cannot read it: then a build
// reads nothing there either.
func (w *sourceWatch) watchDir(dir string, mask uint32, note func(*watchedDir)) error {
	at, err := w.flat.Add(dir, mask|unix.IN_ONLYDIR)
	if err != nil {
		return unlessGone(err)
	}
	if w.dirs[at] == nil {
		w.dirs[at] = &watchedDir{}
	}
	note(w.dirs[at])
	return nil
}

func unlessGone(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	return err
}

// read hands on what happens in the flat directories until the watch is
// closed.
func (w *sourceWatch) read() {
	for {
		events, err := w.flat.Read()
		if err != nil {
			if !errors.Is(err, os.ErrClosed) {
				log.Printf("opener: the installed apps stop following $PATH and mimeapps.list: %v", err)
			}
			return
		}
		for e := range events {
			select {
			case w.entries <- entryChange{dir: w.dirs[e.Watch], name: string(e.Name), gone: e.Lost() || e.Mask&dirGone != 0}:
			case <-w.closing:
				return
			}
		}
	}
}

// A burst of changes, a package installing or a program being copied
// into place, is one: it is over once nothing has changed for
// changesSettle, and is not waited for longer than changesLimit.
const (
	changesSettle = 200 * time.Millisecond
	changesLimit  = 2 * time.Second
)

// wait waits for a change that can change a build that asked for
// programs, and for the burst it is part of to be over; false when stop
// ends it.
func (w *sourceWatch) wait(stop <-chan struct{}, asked desktopentry.Programs) (change, bool) {
	return waitOn(stop, w.trees.Events(), w.trees.Errors(), w.entries, asked)
}

func waitOn(stop <-chan struct{}, trees <-chan fsd.Event, treeErrs <-chan error, entries <-chan entryChange, asked desktopentry.Programs) (change, bool) {
	var c change
	var limit time.Time
	settled := time.NewTimer(0)
	settled.Stop()
	defer settled.Stop()
	for {
		marked := false
		select {
		case <-stop:
			return change{}, false
		case <-settled.C:
			return c, true
		case _, ok := <-trees:
			if !ok {
				trees = nil
				continue
			}
			c.read, marked = true, true
		case err, ok := <-treeErrs:
			switch {
			case !ok:
				treeErrs = nil
			case errors.Is(err, fsd.ErrOverflow):
				c.moved, marked = true, true
			default:
				log.Printf("opener: file watch: %v", err)
			}
		case e := <-entries:
			marked = e.mark(&c, asked)
		}
		if !marked {
			continue
		}
		if limit.IsZero() {
			limit = time.Now().Add(changesLimit)
		}
		settled.Reset(min(changesSettle, time.Until(limit)))
	}
}

func (w *sourceWatch) close() error {
	close(w.closing)
	err := errors.Join(w.trees.Close(), w.flat.Close())
	w.reading.Wait()
	return err
}
