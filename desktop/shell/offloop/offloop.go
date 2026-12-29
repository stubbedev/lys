// Package offloop asks services off the UI loop and comes back to it with
// their answer.
package offloop

import (
	"context"
	"time"
)

// Loop runs work beside the UI goroutine and functions on it.
type Loop interface {
	Invoke(fn func())
	Spawn(fn func())
}

// Call runs work off the loop for at most timeout and then on it with the
// answer, unless life ended first.
func Call[T any](life context.Context, loop Loop, timeout time.Duration, work func(ctx context.Context) (T, error), then func(T, error)) {
	loop.Spawn(func() {
		ctx, cancel := context.WithTimeout(life, timeout)
		defer cancel()
		v, err := work(ctx)
		if life.Err() != nil {
			return
		}
		loop.Invoke(func() { then(v, err) })
	})
}
