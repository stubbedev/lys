package bar

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

func TestNoteWindowsShowOnTheLoopAndSayWhatItAnswered(t *testing.T) {
	var onLoop []notesapi.ID
	l := loopNoteWindows{
		invoke: func(fn func()) { fn() },
		show: func(id notesapi.ID, shown func(error)) {
			onLoop = append(onLoop, id)
			if id == "gone.md" {
				shown(notesapi.ErrNoSuchNote)
				return
			}
			shown(nil)
		},
	}
	if err := l.Show(context.Background(), "kept.md"); err != nil {
		t.Errorf("showing a note: %v", err)
	}
	if err := l.Show(context.Background(), "gone.md"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("showing a note gone: %v, want ErrNoSuchNote", err)
	}
	if len(onLoop) != 2 {
		t.Errorf("the loop showed %q", onLoop)
	}
}

func TestNoteWindowsStopWaitingWhenTheSessionEnds(t *testing.T) {
	l := loopNoteWindows{invoke: func(func()) {}, show: func(notesapi.ID, func(error)) { t.Error("a loop that never ran showed a note") }}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.Show(ctx, "kept.md"); !errors.Is(err, context.Canceled) {
		t.Errorf("a session that ended waiting: %v, want its end", err)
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
