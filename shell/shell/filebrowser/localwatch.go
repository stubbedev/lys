package filebrowser

import (
	"errors"
	"log"
	"sync"

	"github.com/stubbedev/fsd"
)

// watchBatch is one burst of folder changes, or a rescan when events
// were lost.
type watchBatch struct {
	Events []fsd.Event
	Rescan bool
}

type fsdWatch struct {
	w       *fsd.Watcher
	mu      sync.Mutex
	pending []fsd.Event
	rescan  bool
	ticks   chan struct{}
	done    chan struct{}
}

func watchDir(dir string) (*fsdWatch, error) {
	w, err := fsd.New(fsd.WithBaseDir(dir), fsd.WithPaths("*"))
	if err != nil {
		return nil, err
	}
	fw := &fsdWatch{w: w, ticks: make(chan struct{}, 1), done: make(chan struct{})}
	go fw.run(w.Events(), w.Errors())
	return fw, nil
}

func (w *fsdWatch) run(events <-chan fsd.Event, errs <-chan error) {
	defer close(w.done)
	defer close(w.ticks)
	for events != nil || errs != nil {
		select {
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			w.mu.Lock()
			w.pending = append(w.pending, ev)
			w.mu.Unlock()
			w.signal()
		case err, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				w.mu.Lock()
				w.pending, w.rescan = nil, true
				w.mu.Unlock()
				w.signal()
			} else {
				log.Printf("file browser: file watch: %v", err)
			}
		}
	}
}

func (w *fsdWatch) signal() {
	select {
	case w.ticks <- struct{}{}:
	default:
	}
}

func (w *fsdWatch) Changed() <-chan struct{} { return w.ticks }

func (w *fsdWatch) Take() watchBatch {
	w.mu.Lock()
	defer w.mu.Unlock()
	b := watchBatch{Events: w.pending, Rescan: w.rescan}
	w.pending, w.rescan = nil, false
	if b.Rescan {
		b.Events = nil
	}
	return b
}

func (w *fsdWatch) Close() error {
	err := w.w.Close()
	<-w.done
	return err
}
