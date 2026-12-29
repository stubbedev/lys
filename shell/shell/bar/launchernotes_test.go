package bar

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/notes/notesapi"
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
