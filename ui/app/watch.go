package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/inotify"
)

// Paths watched on the application loop: a goroutine parked on the
// runtime's poller, at the cost of neither a thread nor an eventfd, hands
// what changed to the loop through Invoke, and waits again only after the
// loop ran the callback.

// ErrLoopEnded refuses a watcher once the application loop is gone.
var ErrLoopEnded = errors.New("app: the application loop has ended")

// WatchFiles calls fn on the loop goroutine when anything at paths
// changes: a watched file written, created, removed, renamed or its
// metadata changed, or the same for the entries of a watched
// directory. A burst of changes read in one pass is one call. A path
// that does not exist yet is skipped.
func (a *Application) WatchFiles(paths []string, fn func()) (stop func(), err error) {
	return a.watch(paths, watchEntries, fn)
}

// WatchTrees is WatchFiles over the whole trees of the directories at
// paths, including directories created later.
func (a *Application) WatchTrees(paths []string, fn func()) (stop func(), err error) {
	return a.watch(paths, watchTree, fn)
}

// watchDepth is how far below a watched directory a watch reaches.
type watchDepth uint8

const (
	watchEntries watchDepth = iota
	watchTree
)

func (a *Application) watch(paths []string, depth watchDepth, fn func()) (stop func(), err error) {
	w, err := newFileWatch(paths, depth)
	if err != nil {
		return nil, err
	}
	halt := func() {
		if err := w.events.Close(); err != nil {
			log.Printf("app: stop watching files: %v", err)
		}
	}
	id, ok := a.watchers.add(halt)
	if !ok {
		halt()
		return nil, ErrLoopEnded
	}
	go func() {
		defer a.watchers.remove(id)
		if err := a.follow(w, fn); !errors.Is(err, os.ErrClosed) {
			log.Printf("app: file changes are no longer followed: %v", err)
		}
	}()
	return halt, nil
}

// follow drains w on the loop each time it has events, and calls fn there
// when any was a change, until w is closed. It waits for the next events
// only after the loop ran, so what happens until then is one call.
func (a *Application) follow(w *fileWatch, fn func()) error {
	ran := make(chan struct{}, 1)
	pass := func() {
		if w.drain() {
			fn()
		}
		ran <- struct{}{}
	}
	for {
		if err := w.events.Wait(); err != nil {
			return err
		}
		a.Invoke(pass)
		select {
		case <-ran:
		case <-a.loopEnded():
			return os.ErrClosed
		}
	}
}

// fileChanges is what counts as a change.
const fileChanges uint32 = unix.IN_CREATE | unix.IN_MODIFY | unix.IN_DELETE | unix.IN_CLOSE_WRITE |
	unix.IN_MOVED_FROM | unix.IN_MOVED_TO | unix.IN_ATTRIB | unix.IN_DELETE_SELF | unix.IN_MOVE_SELF

// fileWatch is the watches of some paths (loop-owned after start).
type fileWatch struct {
	events *inotify.Watch
	paths  []string
	depth  watchDepth
	dirs   map[inotify.Descriptor]string
	// changed is whether the drain under way met a change, and take what it
	// hands each event to, made once so that a drain allocates nothing.
	changed bool
	take    func(inotify.Event)
}

func newFileWatch(paths []string, depth watchDepth) (*fileWatch, error) {
	events, err := inotify.New()
	if err != nil {
		return nil, fmt.Errorf("app: watch files: %w", err)
	}
	w := &fileWatch{events: events, paths: slices.Clone(paths), depth: depth, dirs: map[inotify.Descriptor]string{}}
	w.take = w.event
	w.addAll()
	return w, nil
}

func (w *fileWatch) addAll() {
	for _, p := range w.paths {
		w.add(p)
	}
}

// add watches path, and its tree when the watch reaches that deep.
func (w *fileWatch) add(path string) {
	if w.depth == watchEntries {
		w.watch(path)
		return
	}
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() || p == path {
			w.watch(p)
		}
		return nil
	})
}

func (w *fileWatch) watch(path string) {
	if wd, err := w.events.Set(path, fileChanges); err == nil {
		w.dirs[wd] = path
	}
}

// drain takes every queued event and reports whether any was a change. A
// watch that was closed since has none.
func (w *fileWatch) drain() bool {
	w.changed = false
	err := w.events.Drain(w.take)
	if errors.Is(err, os.ErrClosed) {
		return false
	}
	if err != nil {
		log.Printf("app: read file changes: %v", err)
	}
	return w.changed
}

// event notes a change, watching a directory made inside a watched tree,
// and every directory again when events were lost.
func (w *fileWatch) event(e inotify.Event) {
	switch {
	case e.Lost():
		w.changed = true
		w.addAll()
	case e.Mask&unix.IN_IGNORED != 0:
		delete(w.dirs, e.Watch)
	case e.Mask&fileChanges != 0:
		w.changed = true
		if w.depth == watchTree && e.Mask&unix.IN_ISDIR != 0 && e.Mask&(unix.IN_CREATE|unix.IN_MOVED_TO) != 0 {
			if dir, ok := w.dirs[e.Watch]; ok {
				w.add(filepath.Join(dir, string(e.Name)))
			}
		}
	}
}

// loopEnded is closed once the application loop ended.
func (a *Application) loopEnded() <-chan struct{} { return a.endedChan() }

func (a *Application) endedChan() chan struct{} {
	a.endedMu.Lock()
	defer a.endedMu.Unlock()
	if a.ended == nil {
		a.ended = make(chan struct{})
	}
	return a.ended
}

func (a *Application) endLoop() {
	ch := a.endedChan()
	a.endedOnce.Do(func() { close(ch) })
	for _, remove := range a.widgetHooks {
		remove()
	}
	a.anim.Stop()
}
