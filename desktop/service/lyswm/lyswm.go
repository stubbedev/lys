// Package lyswm follows the state of the running lys-wm over the watch
// stream of its IPC (docs/wm/ipc.md): each watcher is seeded from a
// request once its stream is open, kept by the events and ticks after
// each.
package lyswm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"slices"
	"sync"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// Stacked is the windows an output shows, front to back on each: those
// with a stack index, by it.
func Stacked(windows []wmipc.Window) []wmipc.Window {
	shown := slices.DeleteFunc(slices.Clone(windows), func(w wmipc.Window) bool { return w.Stack == nil })
	slices.SortStableFunc(shown, func(a, b wmipc.Window) int { return *a.Stack - *b.Stack })
	return shown
}

// Watcher follows the watch stream and ticks after each event of the
// kinds it was asked for.
type Watcher struct {
	stream *wmclient.Stream
	ticks  chan struct{}
}

// Watch opens the event stream. It ticks on the given kinds, or on
// every event when none is given; Ticks closes when the stream ends.
func Watch(ctx context.Context, wm *wmclient.Client, kinds ...wmipc.EventKind) (*Watcher, error) {
	return watch(ctx, wm, kinds, follower{})
}

// WatchTitles is Watch on the given kinds and the title events, but for those
// of the windows hidden reports; before runs ahead of every tick, while the
// event that caused it has not been read back yet.
func WatchTitles(ctx context.Context, wm *wmclient.Client, hidden func(wmipc.WindowID) bool, before func(), kinds ...wmipc.EventKind) (*Watcher, error) {
	return watch(ctx, wm, append(slices.Clone(kinds), wmipc.EventTitle), follower{ticks: func(e wmipc.Event) bool {
		if title, ok := e.(wmipc.TitleEvent); ok && hidden(title.Window) {
			return false
		}
		before()
		return true
	}})
}

// follower is what a watch does with its stream, each optional: seed
// runs once the stream is open, and ticks takes every followed event and
// reports whether the watcher ticks for it. Without ticks every event
// does, and none is decoded.
type follower struct {
	seed  func() error
	ticks func(wmipc.Event) bool
}

func applied[E wmipc.Event](apply func(E)) func(wmipc.Event) bool {
	return func(e wmipc.Event) bool {
		followed, ok := e.(E)
		if ok {
			apply(followed)
		}
		return ok
	}
}

func watch(ctx context.Context, wm *wmclient.Client, kinds []wmipc.EventKind, f follower) (*Watcher, error) {
	stream, err := wm.Watch(ctx, kinds...)
	if err != nil {
		return nil, err
	}
	if f.seed != nil {
		if err := f.seed(); err != nil {
			return nil, errors.Join(fmt.Errorf("lys-wm: watch: %w", err), stream.Close())
		}
	}
	w := &Watcher{stream: stream, ticks: make(chan struct{}, 1)}
	go w.pump(f.ticks)
	return w, nil
}

func (w *Watcher) pump(ticks func(wmipc.Event) bool) {
	defer close(w.ticks)
	defer w.Close()
	for {
		tick, err := w.next(ticks)
		if err != nil {
			if !ended(err) {
				log.Print(err)
			}
			return
		}
		if !tick {
			continue
		}
		select {
		case w.ticks <- struct{}{}:
		default:
		}
	}
}

func (w *Watcher) next(ticks func(wmipc.Event) bool) (bool, error) {
	if ticks == nil {
		_, err := w.stream.NextLine()
		return err == nil, err
	}
	e, err := w.stream.Next()
	return err == nil && ticks(e), err
}

func ended(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) || errors.Is(err, context.Canceled)
}

// Ticks fires after each followed event; it closes when the stream
// ends.
func (w *Watcher) Ticks() <-chan struct{} { return w.ticks }

// Close ends the stream.
func (w *Watcher) Close() {
	if err := w.stream.Close(); err != nil {
		log.Printf("lys-wm: end a watch: %v", err)
	}
}

// State is one piece of lys-wm state a client can follow: the request
// that answers it and the event that reports its changes.
type State[T any] struct {
	kind wmipc.EventKind
	ask  func(*wmclient.Client, context.Context) (T, error)
	of   func(wmipc.Event) (T, bool)
}

func stateOf[E wmipc.Event, T any](ask func(*wmclient.Client, context.Context) (T, error), of func(E) T) State[T] {
	var none E
	return State[T]{kind: wmipc.KindOf(wmipc.Event(none)), ask: ask, of: func(e wmipc.Event) (value T, ok bool) {
		reported, ok := e.(E)
		if ok {
			value = of(reported)
		}
		return value, ok
	}}
}

// The followable states.
var (
	SubmapState = stateOf((*wmclient.Client).Submap, func(e wmipc.SubmapEvent) string { return e.Submap })
	LayoutState = stateOf((*wmclient.Client).Layout, func(e wmipc.LayoutEvent) wmipc.Layout { return e.Layout })
	LocksState  = stateOf((*wmclient.Client).Locks, func(e wmipc.LocksEvent) wmipc.Locks { return e.Locks })
	// ReducedMotionState is whether animations.reduced_motion is in force.
	ReducedMotionState = stateOf((*wmclient.Client).ReducedMotion, func(e wmipc.ReducedMotionEvent) bool { return e.ReducedMotion })
)

// StateWatcher follows one State: seeded from its request once the
// stream is open, so an event sent in between wins, then updated by its
// event, and ticking after each one.
type StateWatcher[T any] struct {
	*Watcher
	mu    sync.Mutex
	value T
}

// WatchState opens the event stream for one State.
func WatchState[T any](ctx context.Context, wm *wmclient.Client, s State[T]) (*StateWatcher[T], error) {
	sw := &StateWatcher[T]{}
	w, err := watch(ctx, wm, []wmipc.EventKind{s.kind}, follower{
		seed: func() (err error) {
			sw.value, err = s.ask(wm, ctx)
			return err
		},
		ticks: func(e wmipc.Event) bool {
			value, ok := s.of(e)
			if ok {
				sw.mu.Lock()
				defer sw.mu.Unlock()
				sw.value = value
			}
			return ok
		},
	})
	if err != nil {
		return nil, err
	}
	sw.Watcher = w
	return sw, nil
}

// Value is the state as last seeded or reported.
func (s *StateWatcher[T]) Value() T {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}

// FollowReducedMotion calls set with lys-wm's reduced motion now and at
// every change, and gone when the stream ends, by the returned stop or
// because lys-wm went away. It does nothing without a lys-wm session.
func FollowReducedMotion(ctx context.Context, wm *wmclient.Client, set func(bool), gone func()) (stop func(), err error) {
	if !wm.Found() {
		return func() {}, nil
	}
	w, err := WatchState(ctx, wm, ReducedMotionState)
	if err != nil {
		return nil, err
	}
	set(w.Value())
	go func() {
		for range w.Ticks() {
			set(w.Value())
		}
		gone()
	}()
	return w.Close, nil
}
