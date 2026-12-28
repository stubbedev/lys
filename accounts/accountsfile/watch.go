package accountsfile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/stubbedev/fsd"
)

const DefaultQuiet = 200 * time.Millisecond

type Watcher struct {
	targets []string
	fs      *fsd.Watcher
	report  func(error)
	changed chan struct{}
	done    chan struct{}
}

// Watch tells of changes to the file, and to the former one while that is in
// use.
func (s Store) Watch(quiet time.Duration, report func(error)) (*Watcher, error) {
	if quiet <= 0 {
		return nil, fmt.Errorf("watch %s: a quiet period of %v is not positive", s.File, quiet)
	}
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		return nil, fmt.Errorf("watch %s: %w", s.File, err)
	}
	inUse, err := s.Path()
	if err != nil {
		return nil, err
	}
	targets := slices.Compact([]string{s.File, inUse})
	patterns := make([]string, len(targets))
	for i, target := range targets {
		patterns[i] = fsd.Literal(target)
	}
	fw, err := fsd.New(fsd.WithPaths(patterns...))
	if err != nil {
		return nil, fmt.Errorf("watch %s: %w", s.File, err)
	}
	w := &Watcher{targets: targets, fs: fw, report: report, changed: make(chan struct{}, 1), done: make(chan struct{})}
	go w.run(fw.Events(), fw.Errors(), quiet)
	return w, nil
}

func (w *Watcher) Changed() <-chan struct{} { return w.changed }

func (w *Watcher) Close() error {
	err := w.fs.Close()
	<-w.done
	if err != nil {
		return fmt.Errorf("stop watching the accounts: %w", err)
	}
	return nil
}

func (w *Watcher) concerns(ev fsd.Event) bool {
	return slices.Contains(w.targets, filepath.Clean(ev.Path))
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
			w.report(err)
		case <-timer.C:
			select {
			case w.changed <- struct{}{}:
			default:
			}
		}
	}
}
