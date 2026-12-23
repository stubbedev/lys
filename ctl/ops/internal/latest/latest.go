// Package latest makes a watch of what a client follows with handlers.
package latest

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/lib/dbusx"
)

// Of is what follow hands its handler, until ctx ends or follow fails, a
// service that is not running included. A value that a newer one replaced
// before it was taken is left out, so a slow reader holds nothing up.
func Of[T any](ctx context.Context, follow func(ctx context.Context, handle func(T), failed func(error)) (*dbusx.Watch, error)) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var none T
		values, failures := make(chan T, 1), make(chan error, 1)
		watch, err := follow(ctx, func(v T) {
			select {
			case <-values:
			default:
			}
			values <- v
		}, func(err error) {
			select {
			case failures <- err:
			default:
			}
		})
		if err != nil {
			yield(none, err)
			return
		}
		defer func() { _ = watch.Stop() }()
		for {
			select {
			case v := <-values:
				if !yield(v, nil) {
					return
				}
			case err := <-failures:
				select {
				case v := <-values:
					if !yield(v, nil) {
						return
					}
				default:
				}
				yield(none, err)
				return
			case <-watch.Done():
				if ctx.Err() == nil {
					yield(none, watch.Stop())
				}
				return
			}
		}
	}
}
