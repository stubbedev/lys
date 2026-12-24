package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"

	"github.com/stubbedev/fsd"
)

// Paths watched on the application loop: fsd reads the kernel's events on
// the runtime's poller, at the cost of neither a thread nor an eventfd, and
// a goroutine hands what changed to the loop through Invoke, and waits
// again only after the loop ran the callback.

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
// paths, including directories created later. A path that does not exist
// yet is watched for its creation.
func (a *Application) WatchTrees(paths []string, fn func()) (stop func(), err error) {
	return a.watch(paths, watchTree, fn)
}

// watchDepth is how far below a watched directory a watch reaches.
type watchDepth uint8

const (
	watchEntries watchDepth = iota
	watchTree
)

// pattern is what fsd watches for path at depth d, and false for a path
// that is skipped.
func (d watchDepth) pattern(path string) (string, bool, error) {
	literal := fsd.Literal(path)
	if d == watchTree {
		return literal, true, nil
	}
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("app: watch %s: %w", path, err)
	case info.IsDir():
		return literal + "/*", true, nil
	default:
		return literal, true, nil
	}
}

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
		a.follow(w, fn)
	}()
	return halt, nil
}

// follow drains w on the loop each time it has events, and calls fn there
// when any was a change, until w is closed. It waits for the next events
// only after the loop ran, so what happens until then is one call.
func (a *Application) follow(w *fileWatch, fn func()) {
	ran := make(chan struct{}, 1)
	pass := func() {
		if w.drain() {
			fn()
		}
		ran <- struct{}{}
	}
	for {
		select {
		case _, ok := <-w.events.Events():
			if !ok {
				return
			}
			w.changed = true
		case err, ok := <-w.events.Errors():
			if !ok {
				return
			}
			w.changed = lost(err)
		}
		a.Invoke(pass)
		select {
		case <-ran:
		case <-a.loopEnded():
			return
		}
	}
}

// fileWatch is the watch of some paths, and whether the pass under way met
// a change (loop-owned once handed to the loop).
type fileWatch struct {
	events  *fsd.Watcher
	changed bool
	// take is what a drain hands each event to, made once so that a drain
	// allocates nothing.
	take func(fsd.Event)
}

func newFileWatch(paths []string, depth watchDepth) (*fileWatch, error) {
	patterns := make([]string, 0, len(paths))
	for _, path := range paths {
		pattern, ok, err := depth.pattern(path)
		if err != nil {
			return nil, err
		}
		if ok {
			patterns = append(patterns, pattern)
		}
	}
	events, err := fsd.New(fsd.WithPaths(patterns...), fsd.WithKinds(fsd.Create, fsd.Modify, fsd.Delete, fsd.Attrib))
	if err != nil {
		return nil, fmt.Errorf("app: watch files: %w", err)
	}
	w := &fileWatch{events: events}
	w.take = func(fsd.Event) { w.changed = true }
	return w, nil
}

// drain takes every change recorded so far and reports whether the pass
// met any, the one that started it included. A watch that was closed
// since has none.
func (w *fileWatch) drain() bool {
	err := w.events.Flush(w.take)
	if errors.Is(err, fsd.ErrClosed) {
		w.changed = false
		return false
	}
	changed := err != nil && lost(err) || w.changed
	w.changed = false
	for {
		select {
		case err, ok := <-w.events.Errors():
			if !ok {
				return false
			}
			changed = lost(err) || changed
		default:
			return changed
		}
	}
}

// lost reports whether err says events were dropped, which counts as a
// change since anything may have changed, and logs any other error.
func lost(err error) bool {
	if errors.Is(err, fsd.ErrOverflow) {
		return true
	}
	log.Printf("app: read file changes: %v", err)
	return false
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
