// Package powerprop holds the last value of one property lys-power
// publishes on the system bus, and none while lys-power is not there or
// runs without the policy the property is of.
package powerprop

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/power/powerbus"
)

// Stream follows a property as dbusx.Follow does, which the Follow of
// each of lys-power's clients is.
type Stream[T any] func(ctx context.Context, handle func(T), failed func(error)) (*dbusx.Watch, error)

// Told is s, with arrived told of the value the service has when
// following starts and each time it comes back, and changed of every
// other one, before s is handled.
func (s Stream[T]) Told(arrived, changed func(T)) Stream[T] {
	return func(ctx context.Context, handle func(T), failed func(error)) (*dbusx.Watch, error) {
		running := false
		return s(ctx, func(v T) {
			if running {
				changed(v)
			} else {
				arrived(v)
			}
			running = true
			handle(v)
		}, func(err error) {
			if powerbus.Absent(err) {
				running = false
			}
			failed(err)
		})
	}
}

// Follower is the property as last read or announced.
type Follower[T any] struct {
	cancel  context.CancelFunc
	started chan struct{}
	watch   *dbusx.Watch
	changes feed.Feed[struct{}]

	mu      sync.Mutex
	value   T
	running bool
}

// Follow starts following s and returns at once, the value not yet
// known: the match rules are set up on a goroutine of its own. failed is
// told when following cannot start and of each value that could not be
// read.
func Follow[T any](s Stream[T], failed func(error)) *Follower[T] {
	ctx, cancel := context.WithCancel(context.Background()) //nolint:gosec // Close cancels it, from the Follower that keeps it
	f := &Follower[T]{cancel: cancel, started: make(chan struct{})}
	go func() {
		defer close(f.started)
		watch, err := s(ctx, func(v T) { f.set(v, true) }, func(err error) {
			if powerbus.Absent(err) {
				var none T
				f.set(none, false)
				return
			}
			failed(err)
		})
		if err != nil && ctx.Err() == nil {
			failed(err)
		}
		f.watch = watch
	}()
	return f
}

func (f *Follower[T]) set(v T, running bool) {
	f.mu.Lock()
	f.value, f.running = v, running
	f.mu.Unlock()
	f.changes.Publish(struct{}{})
}

// Value is the last value, and whether lys-power serves one.
func (f *Follower[T]) Value() (T, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value, f.running
}

// Subscribe ticks whenever the value changed.
func (f *Follower[T]) Subscribe() (<-chan struct{}, func()) { return f.changes.Subscribe() }

// Close stops following.
func (f *Follower[T]) Close() error {
	f.cancel()
	<-f.started
	defer f.changes.Close()
	if f.watch == nil {
		return nil
	}
	if err := f.watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
		return fmt.Errorf("stop following lys-power: %w", err)
	}
	return nil
}
