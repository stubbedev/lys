package config

import (
	"errors"
	"log"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/nixstore"
)

// Hot reload over file watches: the config directory is watched
// recursively, plus the real parent of a symlinked main config (never
// the /nix/store root) on its own, for files made, removed, or closed
// after writing, so a file is read once its writer is done with it.
// Events debounce for 100ms, capped at 2s after the first pending one
// so a continuous stream still flushes; a flush reloads what changed:
// .env files, themes/, runtime.yaml alone, or everything, which is also
// what a batch the kernel lost events from reloads.

const (
	debounceDelay    = 100 * time.Millisecond
	maxDebounceDelay = 2 * time.Second
)

type watcher struct {
	svc    *Service
	tree   *fsd.Watcher
	parent *fsd.Watcher
	done   chan struct{}
	wg     sync.WaitGroup
}

func (s *Service) startWatcher(getenv func(string) string) error {
	tree, err := fsd.New(fsd.WithPaths(fsd.Literal(s.dir)), changeKinds())
	if err != nil {
		return &LoadError{msg: "cannot initialize file watcher", err: err}
	}
	w := &watcher{svc: s, tree: tree, done: make(chan struct{})}
	if canonical, err := filepath.EvalSymlinks(s.MainPath()); err == nil {
		if parent := filepath.Dir(canonical); parent != s.dir && !isImmutableStore(parent, getenv) {
			w.parent = watchParent(parent)
		}
	}
	s.watcher = w
	var parentEvents <-chan fsd.Event
	var parentErrs <-chan error
	if w.parent != nil {
		parentEvents, parentErrs = w.parent.Events(), w.parent.Errors()
	}
	w.wg.Add(1)
	go w.debounce(tree.Events(), tree.Errors(), parentEvents, parentErrs)
	return nil
}

// changeKinds are the changes a watch reports.
func changeKinds() fsd.Option { return fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite) }

// watchParent watches the real directory of a symlinked main config on
// its own, not the tree below it; nil (logged) when it cannot.
func watchParent(dir string) *fsd.Watcher {
	w, err := fsd.New(fsd.WithBaseDir(dir), fsd.WithPaths("*"), changeKinds())
	if err != nil {
		log.Printf("config: failed to watch canonical config folder %s: %v", dir, err)
		return nil
	}
	return w
}

// isImmutableStore reports whether dir is the Nix store root: a Home
// Manager symlink resolves there, and watching it floods the watcher
// with every build on the machine for nothing. $NIX_STORE_DIR, read
// through getenv, names another store.
func isImmutableStore(dir string, getenv func(string) string) bool {
	store := getenv("NIX_STORE_DIR")
	if store == "" {
		store = nixstore.Dir
	}
	return dir == store
}

// changes are the flushed paths of one debounce, or everything when a
// batch lost events.
type changes struct {
	paths map[string]bool
	all   bool
}

func (c *changes) add(ev fsd.Event) {
	c.paths[ev.Path] = true
}

// debounce batches changes and flushes them after the quiet period.
func (w *watcher) debounce(treeEvents <-chan fsd.Event, treeErrs <-chan error, parentEvents <-chan fsd.Event, parentErrs <-chan error) {
	defer w.wg.Done()
	pending := changes{paths: map[string]bool{}}
	var timer *time.Timer
	var fire <-chan time.Time
	var ceiling time.Time
	for {
		select {
		case ev, ok := <-treeEvents:
			if !ok {
				return
			}
			pending.add(ev)
		case err, ok := <-treeErrs:
			if !ok {
				treeErrs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				pending.all = true
			} else {
				log.Printf("config: file watch: %v", err)
				continue
			}
		case ev, ok := <-parentEvents:
			if !ok {
				parentEvents = nil
				continue
			}
			pending.add(ev)
		case err, ok := <-parentErrs:
			if !ok {
				parentErrs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				pending.all = true
			} else {
				log.Printf("config: file watch: %v", err)
				continue
			}
		case <-fire:
			batch := pending
			pending = changes{paths: map[string]bool{}}
			ceiling = time.Time{}
			fire = nil
			if err := w.svc.reloadChanges(batch); err != nil {
				log.Printf("config: config reload failed:\n%v", err)
			}
			continue
		case <-w.done:
			return
		}
		now := time.Now()
		if ceiling.IsZero() {
			ceiling = now.Add(maxDebounceDelay)
		}
		deadline := nextDeadline(now, ceiling)
		if timer == nil {
			timer = time.NewTimer(time.Until(deadline))
		} else {
			timer.Reset(time.Until(deadline))
		}
		fire = timer.C
	}
}

// nextDeadline is the debounce deadline for an event at now, never
// past the batch ceiling.
func nextDeadline(now, ceiling time.Time) time.Time {
	deadline := now.Add(debounceDelay)
	if deadline.After(ceiling) {
		return ceiling
	}
	return deadline
}

func (w *watcher) close() {
	close(w.done)
	w.wg.Wait()
	_ = w.tree.Close()
	if w.parent != nil {
		_ = w.parent.Close()
	}
}

// reloadChanges applies one flushed batch (reload_and_sync): what its
// paths name, or everything when it lost events.
func (s *Service) reloadChanges(c changes) error {
	themes := filepath.Join(s.dir, "themes")
	runtime := s.RuntimePath()
	env, theme, main := c.all, c.all, c.all
	var runtimeOnly bool
	for p := range c.paths {
		switch {
		case isEnvFile(p):
			env = true
		case p == themes || strings.HasPrefix(p, themes+string(filepath.Separator)):
			theme = true
		case p == runtime || atomicfile.IsTemporary(runtime, p):
			runtimeOnly = true
		case p == atomicfile.LockPath(runtime):
		default:
			main = true
		}
	}
	if env {
		ReloadEnvFiles(s.dir)
		s.signal(s.secretsSubs)
	}
	if theme {
		s.signal(s.themeSubs)
	}
	switch {
	case main:
		return s.reloadMain()
	case runtimeOnly:
		return s.reloadRuntime()
	}
	return nil
}
