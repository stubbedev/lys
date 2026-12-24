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

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/mime"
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

// sourceDirs are the directories watched: roots, each directory a
// pattern starts at, and anchored, the names in a directory a source
// path goes through that are a symlink or missing.
type sourceDirs struct {
	roots    map[string]struct{}
	anchored map[string][]string
}

// moved says whether ev means a source path may lead elsewhere: a
// watched directory itself came or went, or an anchored name did.
func (d sourceDirs) moved(ev fsd.Event) bool {
	if _, ok := d.roots[ev.Path]; ok {
		return true
	}
	return slices.Contains(d.anchored[filepath.Dir(ev.Path)], filepath.Base(ev.Path))
}

// program notes on c a program a build that asked for programs found or
// missed, whose file ev is of, and says whether it was one.
func (c *change) program(ev fsd.Event, asked desktopentry.Programs) bool {
	name := filepath.Base(ev.Path)
	marked := false
	for program, installed := range asked {
		if filepath.Base(program) == name {
			if c.programs == nil {
				c.programs = desktopentry.Programs{}
			}
			c.programs[program], marked = installed, true
		}
	}
	return marked
}

// sourceWatch follows the sources, each watch for what a build reads
// there: files, the application directories and the mimeapps.list files,
// for files written whole, created or removed; programs, the $PATH
// directories, for programs created, removed or with their permissions
// changed; anchors, the directories a source path goes through, for names
// created or removed.
type sourceWatch struct {
	files, programs, anchors *fsd.Watcher
	sourceDirs
}

func watchSources(src indexSources) (*sourceWatch, error) {
	files, err := fsd.New(fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return nil, fmt.Errorf("opener: watch the application directories and mimeapps.list: %w", err)
	}
	programs, err := fsd.New(fsd.WithKinds(fsd.Create, fsd.Delete, fsd.Attrib))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("opener: watch the $PATH directories: %w", err), files.Close())
	}
	anchors, err := fsd.New(fsd.WithKinds(fsd.Create, fsd.Delete))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("opener: watch the directories the sources go through: %w", err), files.Close(), programs.Close())
	}
	w := &sourceWatch{
		files: files, programs: programs, anchors: anchors,
		roots: map[string]struct{}{}, anchored: map[string][]string{},
	}
	if err := w.addAll(src); err != nil {
		return nil, errors.Join(err, w.close())
	}
	return w, nil
}

func (w *sourceWatch) addAll(src indexSources) error {
	for _, set := range []struct {
		dirs    []string
		watch   *fsd.Watcher
		pattern func(dir string) string
	}{
		{src.trees, w.files, fsd.Literal},
		{src.lists, w.files, func(dir string) string { return entries(dir) + desktopentry.MimeAppsList }},
		{src.programs, w.programs, entries},
	} {
		for _, dir := range set.dirs {
			real, err := w.resolve(dir)
			if err != nil {
				return err
			}
			if real == "" {
				continue
			}
			if err := w.watch(set.watch, real, set.pattern(real)); err != nil {
				return err
			}
		}
	}
	return nil
}

// entries is the pattern of the names in dir that begin with what
// follows it.
func entries(dir string) string {
	return strings.TrimSuffix(fsd.Literal(dir), "/") + "/*"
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
			if err := w.anchor(at, name); err != nil {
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

// anchor watches the names in dir for name to come or go.
func (w *sourceWatch) anchor(dir, name string) error {
	names, watched := w.anchored[dir]
	w.anchored[dir] = append(names, name)
	if watched {
		return nil
	}
	return w.watch(w.anchors, dir, entries(dir))
}

// watch has watch follow pattern, which starts at dir, unless dir went
// since it was looked at or this user cannot read it: then a build reads
// nothing there either.
func (w *sourceWatch) watch(watch *fsd.Watcher, dir, pattern string) error {
	if err := unlessGone(watch.Add(pattern)); err != nil {
		return fmt.Errorf("opener: watch %s: %w", dir, err)
	}
	w.roots[dir] = struct{}{}
	return nil
}

func unlessGone(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	return err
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
	return waitOn(stop, sourceFeeds{
		files: feedOf(w.files), programs: feedOf(w.programs), anchors: feedOf(w.anchors),
	}, w.sourceDirs, asked)
}

// feed is what one watch hands on.
type feed struct {
	events <-chan fsd.Event
	errs   <-chan error
}

func feedOf(w *fsd.Watcher) feed { return feed{events: w.Events(), errs: w.Errors()} }

// sourceFeeds are the feeds of a sourceWatch's watches.
type sourceFeeds struct {
	files, programs, anchors feed
}

func waitOn(stop <-chan struct{}, in sourceFeeds, dirs sourceDirs, asked desktopentry.Programs) (change, bool) {
	var c change
	var limit time.Time
	settled := time.NewTimer(0)
	settled.Stop()
	defer settled.Stop()
	for {
		var marked bool
		select {
		case <-stop:
			return change{}, false
		case <-settled.C:
			return c, true
		case ev := <-in.files.events:
			switch {
			case dirs.moved(ev):
				c.moved, marked = true, true
			default:
				c.read, marked = true, true
			}
		case ev := <-in.programs.events:
			switch {
			case dirs.moved(ev):
				c.moved, marked = true, true
			default:
				marked = c.program(ev, asked)
			}
		case ev := <-in.anchors.events:
			if dirs.moved(ev) {
				c.moved, marked = true, true
			}
		case err := <-in.files.errs:
			marked = c.fault(err)
		case err := <-in.programs.errs:
			marked = c.fault(err)
		case err := <-in.anchors.errs:
			marked = c.fault(err)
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

// fault notes on c an error a watch handed on, and says whether it lost
// events, which may have moved anything.
func (c *change) fault(err error) bool {
	if errors.Is(err, fsd.ErrOverflow) {
		c.moved = true
		return true
	}
	log.Printf("opener: file watch: %v", err)
	return false
}

func (w *sourceWatch) close() error {
	return errors.Join(w.files.Close(), w.programs.Close(), w.anchors.Close())
}
