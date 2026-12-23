package bar

import (
	"sync"

	"github.com/stubbedev/lys/desktop/config"
)

// reloadQueue hands config snapshots to the loop, coalescing the ones
// published before the loop got to them into one apply: from the
// snapshot applied last to the latest.
type reloadQueue struct {
	invoke func(func())
	apply  func(old, next *config.Config)

	applied *config.Config // only on the loop

	mu   sync.Mutex
	next *config.Config
}

func newReloadQueue(applied *config.Config, invoke func(func()), apply func(old, next *config.Config)) *reloadQueue {
	return &reloadQueue{applied: applied, invoke: invoke, apply: apply}
}

// push queues one published snapshot; it is a config.Service subscriber
// and runs on any goroutine.
func (q *reloadQueue) push(next *config.Config) {
	q.mu.Lock()
	defer q.mu.Unlock()
	queued := q.next != nil
	q.next = next
	if !queued {
		q.invoke(q.flush)
	}
}

// flush applies the queued change on the loop.
func (q *reloadQueue) flush() {
	q.mu.Lock()
	next := q.next
	q.next = nil
	q.mu.Unlock()
	old := q.applied
	q.applied = next
	q.apply(old, next)
}
