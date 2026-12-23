package app

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/inotify"
	"github.com/stubbedev/lys/lib/intconv"
)

// File descriptors and paths watched on the application loop: a goroutine
// waits, hands what it waited for to the loop through Invoke, and waits
// again only after the loop ran the callback. For an fd it waits in poll(2)
// on the fd and an eventfd, so a level-triggered fd the callback drains
// never spins, and stopping (or the loop ending) wakes it through the
// eventfd, without a timeout. For paths it is parked on the runtime's
// poller, at the cost of neither a thread nor an eventfd.

// ErrLoopEnded refuses a watcher once the application loop is gone.
var ErrLoopEnded = errors.New("app: the application loop has ended")

// WatchFD calls fn on the loop goroutine each time fd is ready for the
// poll events (unix.POLLIN, say), with the revents seen. fn should
// consume what made the fd ready: the next wait starts only after fn
// returned. The fd stays the caller's; stop (or the loop ending) ends
// the watch, after which fn is not called again.
func (a *Application) WatchFD(fd int, events int16, fn func(revents int16)) (stop func(), err error) {
	pollFD, err := intconv.Exact[int32](fd)
	if err != nil {
		return nil, fmt.Errorf("app: watch fd %d: %w", fd, err)
	}
	wake, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		return nil, fmt.Errorf("app: watch eventfd: %w", err)
	}
	pollWake, err := intconv.Exact[int32](wake)
	if err != nil {
		_ = unix.Close(wake)
		return nil, fmt.Errorf("app: watch eventfd %d: %w", wake, err)
	}
	var once sync.Once
	var mu sync.Mutex
	stopped := false
	halt := func() {
		once.Do(func() {
			mu.Lock()
			stopped = true
			mu.Unlock()
			var one [8]byte
			one[0] = 1
			_, _ = unix.Write(wake, one[:])
		})
	}
	id, ok := a.watchers.add(halt)
	if !ok {
		_ = unix.Close(wake)
		return nil, ErrLoopEnded
	}
	go func() {
		defer func() {
			_ = unix.Close(wake)
			a.watchers.remove(id)
		}()
		pfds := []unix.PollFd{{Fd: pollFD, Events: events}, {Fd: pollWake, Events: unix.POLLIN}}
		// One ping-pong channel for the watch's life: each readiness
		// pass drains it before the loop polls again, so the buffered
		// send never blocks and never reallocates.
		ran := make(chan struct{}, 1)
		for {
			pfds[0].Revents, pfds[1].Revents = 0, 0
			if _, err := unix.Poll(pfds, -1); err != nil {
				if errors.Is(err, unix.EINTR) {
					continue
				}
				return
			}
			if pfds[1].Revents != 0 {
				return
			}
			revents := pfds[0].Revents
			if revents&unix.POLLNVAL != 0 {
				return
			}
			a.Invoke(func() {
				mu.Lock()
				live := !stopped
				mu.Unlock()
				if live {
					fn(revents)
				}
				ran <- struct{}{}
			})
			// Wait for the loop to run fn (or for the stop): a loop that
			// ended drops the invoke, and the stop then ends this wait.
			select {
			case <-ran:
			case <-a.loopEnded():
				return
			}
			if revents&(unix.POLLHUP|unix.POLLERR) != 0 {
				return
			}
		}
	}()
	return halt, nil
}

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
