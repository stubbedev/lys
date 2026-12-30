package bar

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// openedNotes is a Notes window that has every note but gone.md.
type openedNotes []string

func (o *openedNotes) OpenSmall(_ context.Context, id notesapi.ID, token string) error {
	if id == "gone.md" {
		return notesapi.ErrNoSuchNote
	}
	*o = append(*o, string(id)+" "+token)
	return nil
}

func TestANoteOpensInASmallWindowByATokenOfThePress(t *testing.T) {
	var opened openedNotes
	n := noteWindows{window: &opened, token: awaitToken(func(then func(string)) { then("minted") })}
	if err := n.Show(t.Context(), "kept.md"); err != nil {
		t.Errorf("showing a note: %v", err)
	}
	if err := n.Show(t.Context(), "gone.md"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("showing a note that is gone: %v", err)
	}
	if len(opened) != 1 || opened[0] != "kept.md minted" {
		t.Errorf("opened %q", opened)
	}
}

func TestShowingANoteStopsWaitingWhenTheSessionEnds(t *testing.T) {
	var opened openedNotes
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (noteWindows{window: &opened, token: awaitToken(func(func(string)) {})}).Show(ctx, "kept.md"); !errors.Is(err, context.Canceled) || len(opened) != 0 {
		t.Errorf("a session that ended waiting: %v, opened %q", err, opened)
	}
}

// slowNotes makes a note once let has said so.
type slowNotes struct {
	search.NoteStore

	let  chan struct{}
	made []string
}

func (s *slowNotes) Create(ctx context.Context, _ string, text []byte) (notesapi.Created, error) {
	select {
	case <-s.let:
	case <-ctx.Done():
		return notesapi.Created{}, ctx.Err()
	}
	s.made = append(s.made, string(text))
	return notesapi.Created{ID: "made.md"}, nil
}

func TestANoteWrittenInTheLauncherIsMadeThoughItsSessionEnded(t *testing.T) {
	slow := &slowNotes{let: make(chan struct{})}
	store := &lastingNotes{NoteStore: slow}
	ctx, end := context.WithCancel(t.Context())
	end()
	if _, err := store.Create(ctx, "", []byte("call the bank")); !errors.Is(err, context.Canceled) {
		t.Errorf("a session that ended waits for its note: %v", err)
	}
	close(slow.let)
	store.making.Wait()
	if len(slow.made) != 1 || slow.made[0] != "call the bank" {
		t.Errorf("made %q", slow.made)
	}
	if made, err := store.Create(t.Context(), "", []byte("again")); err != nil || made.ID != "made.md" {
		t.Errorf("%+v, %v", made, err)
	}
}
