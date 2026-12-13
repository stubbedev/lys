package account

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/lys/desktop/fswatch"
)

const DefaultQuiet = 200 * time.Millisecond

type Watcher struct {
	path    string
	dir     string
	fs      *fswatch.Watcher
	report  func(error)
	changed chan struct{}
	done    chan struct{}
}

func Watch(path string, quiet time.Duration, report func(error)) (*Watcher, error) {
	if quiet <= 0 {
		return nil, fmt.Errorf("watch %s: a quiet period of %v is not positive", path, quiet)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("watch %s: %w", path, err)
	}
	fw, err := fswatch.NewNamed(fswatch.Changes, fswatch.Flat)
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", path, err)
	}
	if err := fw.Add(dir); err != nil {
		_ = fw.Close()
		return nil, fmt.Errorf("watch %s: %w", path, err)
	}
	w := &Watcher{path: path, dir: dir, fs: fw, report: report, changed: make(chan struct{}, 1), done: make(chan struct{})}
	go w.run(quiet)
	return w, nil
}

func (w *Watcher) Path() string { return w.path }

func (w *Watcher) Changed() <-chan struct{} { return w.changed }

func (w *Watcher) Close() error {
	err := w.fs.Close()
	<-w.done
	if err != nil {
		return fmt.Errorf("stop watching %s: %w", w.path, err)
	}
	return nil
}

func (w *Watcher) concerns(b fswatch.Batch) bool {
	if b.Rescan {
		if err := w.fs.Add(w.dir); err != nil {
			w.report(fmt.Errorf("watch %s again: %w", w.path, err))
		}
		return true
	}
	name := filepath.Base(w.path)
	for _, e := range b.Events {
		if e.Name == name {
			return true
		}
	}
	return false
}

func (w *Watcher) run(quiet time.Duration) {
	defer close(w.done)
	timer := time.NewTimer(quiet)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case _, ok := <-w.fs.Changed():
			if !ok {
				return
			}
			if w.concerns(w.fs.Take()) {
				timer.Reset(quiet)
			}
		case <-timer.C:
			select {
			case w.changed <- struct{}{}:
			default:
			}
		}
	}
}
