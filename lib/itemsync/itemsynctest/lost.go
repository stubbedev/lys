package itemsynctest

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/backoff"
	"github.com/stubbedev/lys/lib/itemsync"
)

// Write is a kind of change that a Remote sends.
type Write uint8

// The kinds of change.
const (
	Creation Write = iota
	Replacement
	Deletion
)

// Retry waits for next to nothing.
func Retry() backoff.Exponential { return backoff.Exponential{Initial: 1, Max: 1} }

// Engine is an engine for a store and a remote of Fields, whose clock stands
// still.
func Engine(t *testing.T, remote itemsync.Remote, store itemsync.Store) *itemsync.Engine {
	t.Helper()
	e, err := itemsync.New(itemsync.Config{
		Remote: remote, Store: store, Rules: Rules{}, Events: Quiet{}, NewID: Counter("id"),
		Now: func() time.Time { return time.Unix(0, 0) }, After: time.After, Retry: Retry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// LostAnswers makes, changes and deletes an item with a connection that
// breaks each time, before or after the server did what it was asked. It
// fails the test when the item is there twice, or not as it was last
// changed. The cut that build gives breaks the connection the next time that
// a change of a kind is sent.
func LostAnswers(t *testing.T, build func(t *testing.T) (w World, cut func(on Write, done bool))) {
	t.Helper()
	for name, done := range map[string]bool{"once it was done": true, "before it was": false} {
		t.Run(name, func(t *testing.T) {
			w, cut := build(t)
			e := Engine(t, w.Remote, w.Store)
			var id itemsync.ID
			for on, want := range []string{Creation: "one", Replacement: "two", Deletion: ""} {
				records, err := Records(t.Context(), w.Store)
				if err != nil {
					t.Fatal(err)
				}
				var now itemsync.Content
				if known, ok := records[id]; ok {
					now = *known.Shown()
				}
				switch Write(on) {
				case Creation:
					id, err = e.Create(t.Context(), Fields{UID: "item", title: want, note: ""}.Content())
				case Replacement:
					id, err = e.Edit(t.Context(), id, now, ParseFields(now).With(title, want).Content())
				case Deletion:
					err = e.Delete(t.Context(), id, now)
				}
				if err != nil {
					t.Fatal(err)
				}
				cut(Write(on), done)
				if err := e.Sync(t.Context()); err == nil {
					t.Fatal("a sync whose connection broke succeeded")
				}
				if err := errors.Join(e.Retry(t.Context()), e.Sync(t.Context())); err != nil {
					t.Fatal(err)
				}
				items := w.Server.Contents()
				if want == "" && len(items) == 0 {
					continue
				}
				if len(items) != 1 {
					t.Fatalf("the server holds %v, want one item", items)
				}
				for _, item := range items {
					if got := ParseFields(item)[title]; got != want {
						t.Fatalf("the server holds %q, want %q", got, want)
					}
				}
			}
		})
	}
}
