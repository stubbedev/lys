package itemsynctest

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/itemsync"
)

// NewEngine is an engine that keeps what remote has in a new Store.
func NewEngine(t testing.TB, remote itemsync.Remote) (*itemsync.Engine, *Store) {
	t.Helper()
	store := NewStore()
	e, err := itemsync.New(itemsync.Config{
		Remote: remote, Store: store, Rules: Rules{}, Events: Quiet{}, NewID: Counter("id"),
		Now:   func() time.Time { return time.Unix(0, 0) },
		Retry: backoff.Exponential{Initial: time.Second, Max: time.Second},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e, store
}

// Sync has e sync once, which does not fail.
func Sync(t testing.TB, e *itemsync.Engine) {
	t.Helper()
	if err := e.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// Shown are the contents of a store's items, in order, and how many of them
// wait to be sent.
func Shown(t testing.TB, store *Store) (contents []string, waiting int) {
	t.Helper()
	records, err := Records(t.Context(), store)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range records {
		if r.Edit != nil {
			waiting++
		}
		if c := r.Shown(); c != nil {
			contents = append(contents, c.Data)
		}
	}
	slices.Sort(contents)
	return contents, waiting
}
