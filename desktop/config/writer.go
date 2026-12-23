package config

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// FlushTimeout is how long a program that ends waits for its last save.
const FlushTimeout = 5 * time.Second

type changeStore interface {
	SaveChanges(changes []Change) (refused []error, err error)
}

// Writer makes and saves changes in order on a goroutine of its own, for a
// caller that must not wait for the disk or for another process that is
// saving. What is asked during a save shares the next one.
type Writer struct {
	store changeStore

	mu      sync.Mutex
	queue   []request
	writing bool
	idle    chan struct{}
}

type request struct {
	changes []Change
	done    func(error)
}

// NewWriter writes to store, a Service.
func NewWriter(store changeStore) *Writer { return &Writer{store: store} }

// Write makes changes, which may be none, and saves them with what the
// store has unsaved. done hears, on the writer's goroutine, what refused
// them or failed to save them, or nil once they are on disk.
func (w *Writer) Write(changes []Change, done func(error)) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.queue = append(w.queue, request{changes, done})
	if !w.writing {
		w.writing = true
		w.idle = make(chan struct{})
		go w.write()
	}
}

func (w *Writer) write() {
	for asked := w.next(); len(asked) > 0; asked = w.next() {
		var changes []Change
		for _, r := range asked {
			changes = append(changes, r.changes...)
		}
		refused, err := w.store.SaveChanges(changes)
		if err != nil {
			err = fmt.Errorf("config: save: %w", err)
		}
		for _, r := range asked {
			own := refused[:len(r.changes)]
			refused = refused[len(r.changes):]
			r.done(outcome(r.changes, own, err))
		}
	}
}

// next is what was asked since, none once nothing was: the goroutine is
// then done.
func (w *Writer) next() []request {
	w.mu.Lock()
	defer w.mu.Unlock()
	asked := w.queue
	w.queue = nil
	if len(asked) == 0 {
		w.writing = false
		close(w.idle)
	}
	return asked
}

func outcome(changes []Change, refused []error, saved error) error {
	var errs []error
	for i, c := range changes {
		if refused[i] != nil {
			errs = append(errs, fmt.Errorf("config: set %s: %w", c.Path, refused[i]))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return saved
}

// Flush waits for what was asked so far to be saved, or for timeout.
func (w *Writer) Flush(timeout time.Duration) {
	w.mu.Lock()
	idle, writing := w.idle, w.writing
	w.mu.Unlock()
	if !writing {
		return
	}
	select {
	case <-idle:
	case <-time.After(timeout):
		log.Printf("config: a save did not finish in %v", timeout)
	}
}
