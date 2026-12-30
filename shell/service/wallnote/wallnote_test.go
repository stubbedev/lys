package wallnote_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/wallnote"
	"github.com/stubbedev/lys/shell/service/wallnote/wallnotetest"
)

const cabin notesapi.ID = "Cabin.md"

func nobodyMoves(t *testing.T) func(notesapi.Renamed) {
	return func(r notesapi.Renamed) { t.Errorf("the note was said to move: %+v", r) }
}

func TestWithoutANoteNothingIsAsked(t *testing.T) {
	notes := wallnotetest.New(t)
	notes.Put(cabin, "# Cabin\nWax the skis")
	b := notes.Follow(t, nobodyMoves(t))
	if n := b.Note(); n != (wallnote.Note{}) || notes.Watches() != 0 {
		t.Errorf("before one is chosen the board has %+v, with %d watching", n, notes.Watches())
	}
	b.Choose(cabin)
	wallnotetest.Await(t, b, wallnote.There)
	b.Choose("")
	waittest.Until(t, func() bool { return notes.Watches() == 0 }, "the board to leave the notes")
	if n := b.Note(); n != (wallnote.Note{}) {
		t.Errorf("after the note was taken off the board has %+v", n)
	}
}

func TestTheNoteIsAsItWasWrittenLast(t *testing.T) {
	notes := wallnotetest.New(t)
	notes.Put(cabin, "# Cabin\nWax the skis")
	b := notes.Follow(t, nobodyMoves(t))
	b.Choose(cabin)
	if got, want := wallnotetest.Await(t, b, wallnote.There), (wallnote.Note{ID: cabin, State: wallnote.There, Title: "Cabin", Text: "Wax the skis"}); got != want {
		t.Errorf("the note is %+v, want %+v", got, want)
	}
	ticks, stop := b.Changes()
	defer stop()
	notes.Put("Other.md", "# Other")
	notes.Put(cabin, "# Cabin\nPack the stove")
	waittest.For(t, ticks, "the board to tell of the change")
	if got := b.Note().Text; got != "Pack the stove" {
		t.Errorf("after the change the note says %q", got)
	}
}

func TestADeletedNoteComesBackWithItsUndo(t *testing.T) {
	notes := wallnotetest.New(t)
	notes.Put(cabin, "# Cabin\nWax the skis")
	b := notes.Follow(t, nobodyMoves(t))
	b.Choose(cabin)
	wallnotetest.Await(t, b, wallnote.There)
	undo, err := notes.Delete(t.Context(), []notesapi.ID{cabin})
	if err != nil {
		t.Fatal(err)
	}
	if n := wallnotetest.Await(t, b, wallnote.Deleted); n.Text != "" || n.ID != cabin {
		t.Errorf("a deleted note is %+v", n)
	}
	if _, err := notes.Undo(t.Context(), undo); err != nil {
		t.Fatal(err)
	}
	if n := wallnotetest.Await(t, b, wallnote.There); n.Text != "Wax the skis" {
		t.Errorf("a note that is back says %q", n.Text)
	}
}

func TestANoteThatMovesStaysOnTheWallpaper(t *testing.T) {
	notes := wallnotetest.New(t)
	notes.Put(cabin, "# Cabin\nWax the skis")
	moved := make(chan notesapi.Renamed, 1)
	b := notes.Follow(t, func(r notesapi.Renamed) { moved <- r })
	b.Choose(cabin)
	wallnotetest.Await(t, b, wallnote.There)
	if _, err := notes.CreateFolder(t.Context(), "Trips"); err != nil {
		t.Fatal(err)
	}
	if _, err := notes.Move(t.Context(), []notesapi.ID{cabin}, "Trips"); err != nil {
		t.Fatal(err)
	}
	if got, want := waittest.For(t, moved, "the new name"), (notesapi.Renamed{From: cabin, To: "Trips/Cabin.md"}); got != want {
		t.Errorf("the note moved %+v, want %+v", got, want)
	}
	waittest.Until(t, func() bool { return b.Note().ID == "Trips/Cabin.md" && b.Note().State == wallnote.There }, "the note under its new name")
}

type unreadable struct{ *wallnotetest.Notes }

var errUnreadable = errors.New("the disk is gone")

func (unreadable) Read(context.Context, notesapi.ID) ([]byte, error) { return nil, errUnreadable }

func TestANoteThatCannotBeReadIsNotOneThatWasDeleted(t *testing.T) {
	notes := wallnotetest.New(t)
	notes.Put(cabin, "# Cabin")
	failed := make(chan error, 1)
	b := wallnote.Follow(unreadable{notes}, nobodyMoves(t), func(err error) { failed <- err })
	defer b.Close()
	b.Choose(cabin)
	if err := waittest.For(t, failed, "what went wrong"); !errors.Is(err, errUnreadable) {
		t.Errorf("reading failed with %v", err)
	}
	wallnotetest.Await(t, b, wallnote.Unreadable)
}
