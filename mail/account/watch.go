package account

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/stubbedev/fsd"
)

const DefaultQuiet = 200 * time.Millisecond

type Watcher struct {
	path    string
	target  string
	fs      *fsd.Watcher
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
	target, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", path, err)
	}
	fw, err := fsd.New(fsd.WithPaths(fsd.Literal(target)), fsd.WithKinds(fsd.Create, fsd.Delete, fsd.CloseWrite))
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", path, err)
	}
	w := &Watcher{path: path, target: target, fs: fw, report: report, changed: make(chan struct{}, 1), done: make(chan struct{})}
	go w.run(fw.Events(), fw.Errors(), quiet)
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

func (w *Watcher) concerns(ev fsd.Event) bool {
	return filepath.Clean(ev.Path) == w.target
}

func (w *Watcher) run(events <-chan fsd.Event, errs <-chan error, quiet time.Duration) {
	defer close(w.done)
	timer := time.NewTimer(quiet)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return
			}
			if w.concerns(ev) {
				timer.Reset(quiet)
			}
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				timer.Reset(quiet)
				continue
			}
			if w.report != nil {
				w.report(err)
			}
		case <-timer.C:
			select {
			case w.changed <- struct{}{}:
			default:
			}
		}
	}
}
