package feed

import "sync"

// Gather hands what producers give to a loop in one call: each value
// folds into the pending buffer, one call waits on post at a time, and
// that call trades the pending buffer for the one it showed last and
// shows what was gathered. The two buffers swap places every hand-off,
// so a hand-off allocates nothing once they have grown; show leaves the
// buffer it gets as the next fold should find it.
type Gather[V, B any] struct {
	post func(func())
	fold func(*B, V)
	show func(*B)
	run  func()

	mu      sync.Mutex
	pending B
	shown   B
	waiting bool
}

// NewGather is a Gather posting its calls with post, folding values into
// pending and showing them with show, on the loop post runs them on;
// shown is the buffer the first hand-off trades pending for.
func NewGather[V, B any](post func(func()), pending, shown B, fold func(*B, V), show func(*B)) *Gather[V, B] {
	g := &Gather[V, B]{post: post, fold: fold, show: show, pending: pending, shown: shown}
	g.run = g.take
	return g
}

// Give folds v into what the loop shows next, from any goroutine.
func (g *Gather[V, B]) Give(v V) {
	g.mu.Lock()
	g.fold(&g.pending, v)
	queue := !g.waiting
	g.waiting = true
	g.mu.Unlock()
	if queue {
		g.post(g.run)
	}
}

func (g *Gather[V, B]) take() {
	g.mu.Lock()
	g.pending, g.shown = g.shown, g.pending
	g.waiting = false
	g.mu.Unlock()
	g.show(&g.shown)
}

// Latest hands values to a loop latest-only: one call waits on post at
// a time, and it shows whatever is newest when it runs. A burst before
// the loop turns costs one call.
type Latest[T any] = Gather[T, T]

// NewLatest is a Latest posting its calls with post and showing values
// with show, on the loop post runs them on.
func NewLatest[T any](post func(func()), show func(T)) *Latest[T] {
	var zero T
	return NewGather(post, zero, zero, func(b *T, v T) { *b = v }, func(b *T) { show(*b) })
}
