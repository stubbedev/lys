// Package distinct leaves out the repetitions a watch meets: a service
// announces more than a command shows.
package distinct

import (
	"context"
	"iter"
	"reflect"
)

// Changes ticks whenever a service may tell something else than before, until
// stop is called or the context it was made with ends. Where the ticks end by
// themselves, stop tells why.
type Changes func(context.Context) (ticks <-chan struct{}, stop func() error, err error)

// Read is what read tells, now and whenever it is something else after a tick
// of changes, until ctx ends. The service that is lost before is a failure.
func Read[T any](ctx context.Context, changes Changes, read func(context.Context) (T, error)) iter.Seq2[T, error] {
	return Of(eachTick(ctx, changes, read), func(told T) T { return told })
}

func eachTick[T any](ctx context.Context, changes Changes, read func(context.Context) (T, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		ticks, stop, err := changes(ctx)
		if err != nil {
			var none T
			yield(none, err)
			return
		}
		defer func() { _ = stop() }()
		for {
			told, err := read(ctx)
			if ctx.Err() != nil || !yield(told, err) || err != nil {
				return
			}
			if _, more := <-ticks; !more {
				if err := stop(); err != nil && ctx.Err() == nil {
					var none T
					yield(none, err)
				}
				return
			}
		}
	}
}

// Of is what part takes from each value of states, without those that equal
// the one before. An error is passed on.
func Of[S, T any](states iter.Seq2[S, error], part func(S) T) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var last T
		told := false
		for state, err := range states {
			next := part(state)
			if err == nil && told && reflect.DeepEqual(last, next) {
				continue
			}
			last, told = next, err == nil
			if !yield(next, err) {
				return
			}
		}
	}
}
