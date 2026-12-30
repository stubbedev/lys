// Package wallnotetest has notes for the tests of what follows the one on the
// wallpaper.
package wallnotetest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
	"github.com/stubbedev/lys/shell/service/wallnote"
)

// Notes are the notes of a test, which tell who watches of their changes.
type Notes struct {
	*notestest.Notes

	mu      sync.Mutex
	changed func(notesapi.NotesEvent)
	watches int
}

// New has no notes.
func New(t testing.TB) *Notes {
	n := &Notes{}
	n.Notes = notestest.New(t, time.Date(2027, time.March, 10, 9, 0, 0, 0, time.UTC), teller{n})
	return n
}

type teller struct{ notes *Notes }

// Notes implements service.Signals.
func (t teller) Notes(e notesapi.NotesEvent) {
	t.notes.mu.Lock()
	changed := t.notes.changed
	t.notes.mu.Unlock()
	if changed != nil {
		changed(e)
	}
}

// Watch implements wallnote.Notes.
func (n *Notes) Watch(_ context.Context, changed func(notesapi.NotesEvent), _ func()) (func() error, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.changed = changed
	n.watches++
	return func() error {
		n.mu.Lock()
		defer n.mu.Unlock()
		n.changed = nil
		n.watches--
		return nil
	}, nil
}

// Watches is how many watch the notes.
func (n *Notes) Watches() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.watches
}

// Follow is a board of the notes until the test ends, that hands moved the new
// names.
func (n *Notes) Follow(t testing.TB, moved func(notesapi.Renamed)) *wallnote.Board {
	t.Helper()
	b := wallnote.Follow(n, moved, func(err error) { t.Errorf("the note on the wallpaper: %v", err) })
	t.Cleanup(b.Close)
	return b
}

// Await waits for the note on b to be in state, and is that note.
func Await(t testing.TB, b *wallnote.Board, state wallnote.State) wallnote.Note {
	t.Helper()
	waittest.Until(t, func() bool { return b.Note().State == state }, "the note on the wallpaper to be read")
	return b.Note()
}
