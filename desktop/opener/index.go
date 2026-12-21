package opener

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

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
	// built ticks after each build lands.
	built chan struct{}
}

// NewIndex is the index of env's resolver, over db, of the application
// directories, the mimeapps.list directories and $PATH as they stand
// and as they change, building from now on. A process builds one at its
// edge and hands it to every lookup of an installed app, so the process
// scans once, and never on the goroutine asking; Close stops it.
func NewIndex(env xdg.Env, db *mime.Database) *Index {
	return watchIndex(func() indexSources { return sourcesOf(env) }, func() Resolver { return Scan(env, db) })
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

func watchIndex(sources func() indexSources, build func() Resolver) *Index {
	ix := &Index{stop: make(chan struct{}), done: make(chan struct{}), first: make(chan struct{}), built: make(chan struct{}, 1)}
	go ix.run(sources, build)
	return ix
}

// run watches what a build reads, then builds, so a change while it
// builds is never missed, then waits for a change and starts over:
// following symlinks swapped and directories created since. An index
// that cannot watch keeps its last build.
func (ix *Index) run(sources func() indexSources, build func() Resolver) {
	defer close(ix.done)
	for {
		w, err := watchSources(sources())
		ix.land(build())
		if err != nil {
			log.Printf("opener: the installed apps stop following changes: %v", err)
			<-ix.stop
			return
		}
		changed := w.wait(ix.stop)
		w.close()
		if !changed {
			return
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
	case ix.built <- struct{}{}:
	default:
	}
}

// indexSources are what a build reads: trees, the application
// directories, whole; programs, the $PATH directories, by every name;
// lists, the mimeapps.list directories, by those lists' names.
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

// anchor is a name in a directory whose coming or going changes what a
// source path resolves to: a symlink on the way to it, or the first
// part of it missing.
type anchor struct{ dir, name string }

// sourceWatch follows the sources: trees recursively, the programs' and
// lists' directories and the anchors one level deep.
type sourceWatch struct {
	anchors  map[anchor]bool
	programs map[string]bool
	lists    map[string]bool
	trees    *fsd.Watcher
	flat     *fsd.Watcher
}

func watchSources(src indexSources) (*sourceWatch, error) {
	trees, err := fsd.New()
	if err != nil {
		return nil, fmt.Errorf("opener: watch the application directories: %w", err)
	}
	flat, err := fsd.New()
	if err != nil {
		_ = trees.Close()
		return nil, fmt.Errorf("opener: watch the mimeapps.list and $PATH directories: %w", err)
	}
	w := &sourceWatch{anchors: map[anchor]bool{}, programs: map[string]bool{}, lists: map[string]bool{}, trees: trees, flat: flat}
	for _, add := range []struct {
		dirs []string
		to   *fsd.Watcher
		as   map[string]bool
	}{{src.trees, trees, nil}, {src.programs, flat, w.programs}, {src.lists, flat, w.lists}} {
		for _, dir := range add.dirs {
			watched, err := w.add(add.to, dir)
			if err != nil {
				w.close()
				return nil, err
			}
			if watched != "" && add.as != nil {
				add.as[watched] = true
			}
		}
	}
	for a := range w.anchors {
		if err := w.watchDir(flat, a.dir); err != nil {
			w.close()
			return nil, err
		}
	}
	return w, nil
}

// add watches dir on to when it is there, through the symlinks on the
// way, which a recursive walk would not enter, and anchors each of them
// and the first part of it missing. watched is the path watched, "" for
// none.
func (w *sourceWatch) add(to *fsd.Watcher, dir string) (watched string, err error) {
	if !filepath.IsAbs(dir) {
		return "", nil
	}
	dir = filepath.Clean(dir)
	for at := string(filepath.Separator); at != dir; {
		rest := strings.TrimPrefix(strings.TrimPrefix(dir, at), string(filepath.Separator))
		name, _, _ := strings.Cut(rest, string(filepath.Separator))
		next := filepath.Join(at, name)
		info, err := os.Lstat(next)
		if errors.Is(err, fs.ErrNotExist) {
			w.anchors[anchor{at, name}] = true
			return "", nil
		}
		if err != nil {
			return "", nil //nolint:nilerr // a path this user cannot look into holds nothing a build reads
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			w.anchors[anchor{at, name}] = true
		}
		at = next
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", nil //nolint:nilerr // a directory gone since it was looked at holds nothing a build reads, and its anchor brings it back
	}
	return real, w.watchDir(to, real)
}

// watchDir watches dir, unless it went since it was looked at or this
// user cannot read it: then a build reads nothing there either.
func (w *sourceWatch) watchDir(to *fsd.Watcher, dir string) error {
	pattern := fsd.Literal(dir)
	if to == w.flat {
		pattern += "/*"
	}
	err := to.Add(pattern)
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	return fmt.Errorf("opener: watch %s: %w", dir, err)
}

// wait waits for a change to what a build reads, true, or for stop,
// false.
func (w *sourceWatch) wait(stop <-chan struct{}) bool {
	return w.waitOn(stop, w.trees.Events(), w.trees.Errors(), w.flat.Events(), w.flat.Errors())
}

func (w *sourceWatch) waitOn(stop <-chan struct{}, treeEvents <-chan fsd.Event, treeErrs <-chan error, flatEvents <-chan fsd.Event, flatErrs <-chan error) bool {
	for {
		select {
		case <-stop:
			return false
		case _, ok := <-treeEvents:
			if !ok {
				treeEvents = nil
				continue
			}
			return true
		case err, ok := <-treeErrs:
			if !ok {
				treeErrs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				return true
			}
			log.Printf("opener: file watch: %v", err)
		case ev, ok := <-flatEvents:
			if !ok {
				flatEvents = nil
				continue
			}
			if w.relevant(ev) {
				return true
			}
		case err, ok := <-flatErrs:
			if !ok {
				flatErrs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				return true
			}
			log.Printf("opener: file watch: %v", err)
		}
	}
}

// relevant says whether e changes what a build reads: a program coming
// or going in a $PATH directory, a mimeapps.list changing, or an anchor
// coming or going.
func (w *sourceWatch) relevant(e fsd.Event) bool {
	dir, name := filepath.Dir(e.Path), filepath.Base(e.Path)
	return w.anchors[anchor{dir, name}] || w.programs[dir] ||
		w.lists[dir] && strings.HasSuffix(name, desktopentry.MimeAppsList)
}

func (w *sourceWatch) close() {
	_ = w.trees.Close()
	_ = w.flat.Close()
}
