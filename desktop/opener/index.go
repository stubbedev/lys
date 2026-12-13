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

	"github.com/stubbedev/lys/lib/i18n"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/fswatch"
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

var shared = sync.OnceValue(func() *Index {
	locales := i18n.LocalesOf(i18n.Languages(xdg.OS))
	return watchIndex(systemSources, func() Resolver { return Scan(locales) })
})

// Shared is the process's one index of the system's resolver over the
// application directories, the mimeapps.list directories and $PATH as
// they stand and as they change, the apps' names read for the locales
// the process's environment asks for, started by its first caller and kept
// for the life of the process: every lookup of an installed app in a
// process reads it, so the process scans once, and never on the
// goroutine asking.
func Shared() *Index { return shared() }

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

func systemSources() indexSources {
	return indexSources{
		trees:    desktopentry.ApplicationDirs(),
		programs: filepath.SplitList(os.Getenv("PATH")),
		lists:    xdg.OS.ConfigSearchPath(),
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
	trees    *fswatch.Watcher
	flat     *fswatch.Watcher
}

func watchSources(src indexSources) (*sourceWatch, error) {
	trees, err := fswatch.New(fswatch.Changes, fswatch.Recursive)
	if err != nil {
		return nil, fmt.Errorf("opener: watch the application directories: %w", err)
	}
	flat, err := fswatch.NewNamed(fswatch.Changes, fswatch.Flat)
	if err != nil {
		_ = trees.Close()
		return nil, fmt.Errorf("opener: watch the mimeapps.list and $PATH directories: %w", err)
	}
	w := &sourceWatch{anchors: map[anchor]bool{}, programs: map[string]bool{}, lists: map[string]bool{}, trees: trees, flat: flat}
	for _, add := range []struct {
		dirs []string
		to   *fswatch.Watcher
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
		if err := watchDir(flat, a.dir); err != nil {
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
func (w *sourceWatch) add(to *fswatch.Watcher, dir string) (watched string, err error) {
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
	return real, watchDir(to, real)
}

// watchDir watches dir, unless it went since it was looked at or this
// user cannot read it: then a build reads nothing there either.
func watchDir(to *fswatch.Watcher, dir string) error {
	err := to.Add(dir)
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}
	return fmt.Errorf("opener: watch %s: %w", dir, err)
}

// wait waits for a change to what a build reads, true, or for stop,
// false.
func (w *sourceWatch) wait(stop <-chan struct{}) bool {
	for {
		select {
		case <-stop:
			return false
		case <-w.trees.Changed():
			w.trees.Take()
			return true
		case <-w.flat.Changed():
			if w.relevant(w.flat.Take()) {
				return true
			}
		}
	}
}

// relevant says whether b changes what a build reads: a program coming
// or going in a $PATH directory, a mimeapps.list changing, an anchor
// coming or going, or events lost.
func (w *sourceWatch) relevant(b fswatch.Batch) bool {
	if b.Rescan {
		return true
	}
	return slices.ContainsFunc(b.Events, func(e fswatch.Event) bool {
		return w.anchors[anchor{e.Dir, e.Name}] || w.programs[e.Dir] ||
			w.lists[e.Dir] && strings.HasSuffix(e.Name, desktopentry.MimeAppsList)
	})
}

func (w *sourceWatch) close() {
	_ = w.trees.Close()
	_ = w.flat.Close()
}
