package bar

import (
	"context"
	"errors"
	"testing"

	"github.com/stubbedev/lys/shell/service/notes"
)

func TestNoteWindowsShowOnTheLoopAndSayWhatItAnswered(t *testing.T) {
	var onLoop []string
	l := loopNoteWindows{
		invoke: func(fn func()) { fn() },
		show: func(path string, shown func(error)) {
			onLoop = append(onLoop, path)
			if path == "gone.md" {
				shown(notes.ErrGone)
				return
			}
			shown(nil)
		},
	}
	if err := l.Show(context.Background(), "kept.md"); err != nil {
		t.Errorf("showing a note: %v", err)
	}
	if err := l.Show(context.Background(), "gone.md"); !errors.Is(err, notes.ErrGone) {
		t.Errorf("showing a note gone: %v, want ErrGone", err)
	}
	if len(onLoop) != 2 {
		t.Errorf("the loop showed %q", onLoop)
	}
}

func TestNoteWindowsStopWaitingWhenTheSessionEnds(t *testing.T) {
	l := loopNoteWindows{invoke: func(func()) {}, show: func(string, func(error)) { t.Error("a loop that never ran showed a note") }}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := l.Show(ctx, "kept.md"); !errors.Is(err, context.Canceled) {
		t.Errorf("a session that ended waiting: %v, want its end", err)
	}
}
