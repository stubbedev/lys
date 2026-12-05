package feed

import "sync"

// Latest hands values to a loop latest-only: one call waits on post at
// a time, and it shows whatever is newest when it runs. A burst before
// the loop turns costs one call.
type Latest[T any] struct {
	post func(func())
	show func(T)

	mu      sync.Mutex
	latest  T
	waiting bool
}

// NewLatest is a Latest posting its calls with post and showing values
// with show, on the loop post runs them on.
func NewLatest[T any](post func(func()), show func(T)) *Latest[T] {
	return &Latest[T]{post: post, show: show}
}

// Give hands v to the loop, from any goroutine.
func (l *Latest[T]) Give(v T) {
	l.mu.Lock()
	l.latest = v
	queue := !l.waiting
	l.waiting = true
	l.mu.Unlock()
	if !queue {
		return
	}
	l.post(func() {
		l.mu.Lock()
		next := l.latest
		l.waiting = false
		l.mu.Unlock()
		l.show(next)
	})
}
