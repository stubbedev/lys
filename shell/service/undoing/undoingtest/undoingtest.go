// Package undoingtest records the undos that are offered.
package undoingtest

import (
	"context"
	"sync"
	"testing"

	"github.com/stubbedev/lys/shell/service/undoing"
)

// Offers are the undos that were offered; the zero value has none.
type Offers struct {
	mu    sync.Mutex
	said  []string
	undos []undoing.Undo
}

// Offer is an undoing.Offer.
func (o *Offers) Offer(done string, undo undoing.Undo) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.said, o.undos = append(o.said, done), append(o.undos, undo)
}

// Said is what was said to be done, the first first.
func (o *Offers) Said() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.said...)
}

// Undo undoes what was done last, once.
func (o *Offers) Undo(t testing.TB) error {
	t.Helper()
	o.mu.Lock()
	last := len(o.undos) - 1
	if last < 0 {
		o.mu.Unlock()
		t.Fatal("no undo is offered")
	}
	undo := o.undos[last]
	o.undos = o.undos[:last]
	o.mu.Unlock()
	return undo(context.Background())
}
