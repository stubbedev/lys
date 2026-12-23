// Package lyswm follows the state of the running lys-wm over the watch
// stream of its IPC (docs/wm/ipc.md), which the watchers of one client
// share: each is seeded from a request once the stream is open, kept by
// the events and ticks after each. When the stream breaks and opens
// again, each is seeded anew and ticks.
package lyswm

import (
	"context"
	"errors"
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
	following *wmclient.Following
	ticks     chan struct{}
}

// Watch follows the event stream. It ticks on the given kinds, or on
// every event when none is given, and when the stream was opened anew;
// Ticks closes when the stream ends.
func Watch(ctx context.Context, wm *wmclient.Client, kinds ...wmipc.EventKind) (*Watcher, error) {
	return watch(ctx, wm, kinds, follower{})
}

// WatchTitles is Watch on the given kinds and the title events, but for those
// of the windows hidden reports; before runs ahead of every tick, while the
// event that caused it has not been read back yet. Neither may wait or call wm.
func WatchTitles(ctx context.Context, wm *wmclient.Client, hidden func(wmipc.WindowID) bool, before func(), kinds ...wmipc.EventKind) (*Watcher, error) {
	return watch(ctx, wm, append(slices.Clone(kinds), wmipc.EventTitle), follower{before: before, take: func(e wmipc.Event) (bool, error) {
		title, ok := e.(wmipc.TitleEvent)
		return !ok || !hidden(title.Window), nil
	}})
}

// follower is what a watch does with the stream, each optional: seed asks
// for the state once the stream is open and apply stores it, take has every
// followed event and reports whether the watcher ticks for it, before runs
// ahead of each tick, and ended once the stream is over. Without take every
// event ticks, and none is decoded.
type follower struct {
	seed   func(context.Context) (apply func(), err error)
	take   func(wmipc.Event) (ticks bool, err error)
	before func()
	ended  func()
}

func applied[E wmipc.Event](apply func(E)) func(wmipc.Event) (bool, error) {
	return func(e wmipc.Event) (bool, error) {
		followed, ok := e.(E)
		if ok {
			apply(followed)
		}
		return ok, nil
	}
}

func watch(ctx context.Context, wm *wmclient.Client, kinds []wmipc.EventKind, f follower) (*Watcher, error) {
	w := &Watcher{ticks: make(chan struct{}, 1)}
	tick := func() {
		if f.before != nil {
			f.before()
		}
		select {
		case w.ticks <- struct{}{}:
		default:
		}
	}
	following, err := wm.Follow(ctx, wmclient.Follower{
		Kinds: kinds,
		Seed:  f.seed,
		Take: func(a *wmclient.Arrival) error {
			if f.take != nil {
				e, err := a.Event()
				if err != nil {
					return err
				}
				if ticks, err := f.take(e); err != nil || !ticks {
					return err
				}
			}
			tick()
			return nil
		},
		Reopened: tick,
		Ended: func(why error) {
			if !ended(why) {
				log.Print(why)
			}
			if f.ended != nil {
				f.ended()
			}
			close(w.ticks)
		},
	})
	if err != nil {
		return nil, err
	}
	w.following = following
	return w, nil
}

func ended(why error) bool {
	return slices.ContainsFunc([]error{io.EOF, net.ErrClosed, context.Canceled, wmclient.ErrNotRunning}, func(end error) bool { return errors.Is(why, end) })
}

// Ticks fires after each followed event; it closes when the stream
// ends.
func (w *Watcher) Ticks() <-chan struct{} { return w.ticks }

// Close ends the watch.
func (w *Watcher) Close() { w.following.Close() }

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

// WatchState follows one State.
func WatchState[T any](ctx context.Context, wm *wmclient.Client, s State[T]) (*StateWatcher[T], error) {
	sw := &StateWatcher[T]{}
	w, err := watch(ctx, wm, []wmipc.EventKind{s.kind}, follower{
		seed: func(ctx context.Context) (func(), error) {
			value, err := s.ask(wm, ctx)
			return func() { sw.set(value) }, err
		},
		take: func(e wmipc.Event) (bool, error) {
			value, ok := s.of(e)
			if ok {
				sw.set(value)
			}
			return ok, nil
		},
	})
	if err != nil {
		return nil, err
	}
	sw.Watcher = w
	return sw, nil
}

func (s *StateWatcher[T]) set(value T) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = value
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
