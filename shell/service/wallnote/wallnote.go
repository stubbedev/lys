// Package wallnote follows the note that lies on the wallpaper.
package wallnote

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/notesapi"
)

// askTimeout ends a question nobody answers.
const askTimeout = 30 * time.Second

// Notes is what is asked of lys-notes; a notesapi.Client answers it.
type Notes interface {
	Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error)
	Read(ctx context.Context, id notesapi.ID) ([]byte, error)
	Watch(ctx context.Context, changed func(notesapi.NotesEvent), restarted func()) (stop func() error, err error)
}

// State is what is known of the note.
type State uint8

// A note is not read yet, there, deleted, or one that cannot be read.
const (
	Unknown State = iota
	There
	Deleted
	Unreadable
)

// Note is the note on the wallpaper: ID is "" for none, and Title and Text, the
// Markdown that follows the title, are those of a note that is There.
type Note struct {
	ID          notesapi.ID
	State       State
	Title, Text string
}

// Board has the note that was chosen, read again after every change of it.
// Without one it asks lys-notes nothing.
type Board struct {
	notes   Notes
	moved   func(notesapi.Renamed)
	failed  func(error)
	changes *feed.Tick
	wake    chan struct{}
	stop    context.CancelFunc
	done    chan struct{}

	mu   sync.Mutex
	note Note
}

// Follow follows what is chosen until Close. moved hears of the note's new name
// once it has one, which the board goes on with, and failed of what went wrong.
func Follow(notes Notes, moved func(notesapi.Renamed), failed func(error)) *Board {
	life, stop := context.WithCancel(context.Background())
	b := &Board{notes: notes, moved: moved, failed: failed, changes: feed.NewTick(), wake: make(chan struct{}, 1), stop: stop, done: make(chan struct{})}
	go b.run(life)
	return b
}

// Close ends the following and every feed of Changes.
func (b *Board) Close() {
	b.stop()
	<-b.done
	b.changes.Close()
}

// Changes ticks when the note may be another than before, until stop.
func (b *Board) Changes() (ticks <-chan struct{}, stop func()) { return b.changes.Subscribe() }

// Note is the note as it was last read.
func (b *Board) Note() Note {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.note
}

// Choose has the board follow id, "" for none.
func (b *Board) Choose(id notesapi.ID) {
	b.mu.Lock()
	same := b.note.ID == id
	if !same {
		b.note = Note{ID: id}
	}
	b.mu.Unlock()
	if !same {
		feed.Notify(b.changes)
		b.nudge()
	}
}

func (b *Board) nudge() {
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

func (b *Board) run(life context.Context) {
	defer close(b.done)
	var leave func() error
	stop := func() {
		if leave == nil {
			return
		}
		if err := leave(); err != nil {
			b.failed(err)
		}
		leave = nil
	}
	defer stop()
	for {
		select {
		case <-life.Done():
			return
		case <-b.wake:
		}
		id := b.Note().ID
		if id == "" {
			stop()
			continue
		}
		if leave == nil {
			var err error
			if leave, err = b.notes.Watch(life, b.heard, b.nudge); err != nil {
				b.failed(err)
			}
		}
		b.keep(b.read(life, id))
	}
}

// heard has the note read again when e names it, under its new name if it has
// one.
func (b *Board) heard(e notesapi.NotesEvent) {
	b.mu.Lock()
	id := b.note.ID
	at := slices.IndexFunc(e.Moved, func(r notesapi.Renamed) bool { return r.From == id })
	if at >= 0 {
		b.note.ID = e.Moved[at].To
	}
	b.mu.Unlock()
	if at >= 0 {
		b.moved(e.Moved[at])
	}
	if at >= 0 || slices.Contains(e.Notes, id) {
		b.nudge()
	}
}

func (b *Board) read(life context.Context, id notesapi.ID) Note {
	ctx, cancel := context.WithTimeout(life, askTimeout)
	defer cancel()
	entry, err := b.notes.Entry(ctx, id)
	var text []byte
	if err == nil {
		text, err = b.notes.Read(ctx, id)
	}
	switch {
	case errors.Is(err, notesapi.ErrNoSuchNote):
		return Note{ID: id, State: Deleted}
	case err != nil:
		if life.Err() == nil {
			b.failed(err)
		}
		return Note{ID: id, State: Unreadable}
	}
	return Note{ID: id, State: There, Title: entry.Title, Text: digest.Following(string(text))}
}

// keep has n for the note, unless another was chosen meanwhile.
func (b *Board) keep(n Note) {
	b.mu.Lock()
	changed := b.note.ID == n.ID && b.note != n
	if changed {
		b.note = n
	}
	b.mu.Unlock()
	if changed {
		feed.Notify(b.changes)
	}
}
