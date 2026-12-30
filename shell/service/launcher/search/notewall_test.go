package search

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

type fakeWall struct {
	shown notesapi.ID
	err   error
}

func (w *fakeWall) Shown() notesapi.ID { return w.shown }

func (w *fakeWall) Put(_ context.Context, id notesapi.ID) error {
	if w.err == nil {
		w.shown = id
	}
	return w.err
}

func (w *fakeWall) TakeOff(ctx context.Context) error { return w.Put(ctx, "") }

func TestANoteIsPutOnTheWallpaperAndTakenOff(t *testing.T) {
	store, wall := newNoteStore(t), &fakeWall{}
	store.Put("Cabin.md", "# Cabin")
	notes := NewNotes(store, Env{}, nil, wall)
	rows := loaded(t, notes)
	cabin := rows[len(rows)-1]
	on, off := shelllocale.T("launcher-action-note-on-wallpaper"), shelllocale.T("launcher-action-note-off-wallpaper")
	if _, closed := actionTitled(t, notes.Actions(cabin), on).Run(t.Context()).(Close); !closed || wall.shown != "Cabin.md" {
		t.Fatalf("the wallpaper has %q", wall.shown)
	}
	if slices.Contains(actionTitles(notes.Actions(cabin)), on) {
		t.Error("the note on the wallpaper is offered to it again")
	}
	if _, closed := actionTitled(t, notes.Actions(cabin), off).Run(t.Context()).(Close); !closed || wall.shown != "" {
		t.Errorf("after it was taken off the wallpaper has %q", wall.shown)
	}
	wall.err = errors.New("the config is read-only")
	if o, ok := actionTitled(t, notes.Actions(cabin), on).Run(t.Context()).(Failed); !ok || !errors.Is(o.Err, wall.err) {
		t.Errorf("a config that refuses gave %#v", o)
	}
}

func TestTheNoteOfTheWallpaperIsChosenFromAll(t *testing.T) {
	store, wall := newNoteStore(t), &fakeWall{}
	store.Put("Cabin.md", "# Cabin")
	store.Put("Skis.md", "# Skis")
	notes := NewNotes(store, Env{}, nil, wall)
	rows := loaded(t, notes)
	at := slices.IndexFunc(rows, func(e Entry) bool { return e.ID == rowid.NoteOnWallpaper })
	if at < 0 {
		t.Fatalf("the rows are %q", answerTitles(rows))
	}
	push, ok := notes.Actions(rows[at])[0].Run(t.Context()).(Push)
	if !ok || len(push.Level.Providers) != 1 {
		t.Fatalf("choosing opens %#v", push)
	}
	list := push.Level.Providers[0]
	found := loaded(t, list.(Loader))
	if len(found) != 2 {
		t.Fatalf("to choose from are %q", answerTitles(found))
	}
	skis := found[slices.Index(answerTitles(found), "Skis")]
	actions := list.Actions(skis)
	if len(actions) != 1 {
		t.Fatalf("a note to choose offers %q", actionTitles(actions))
	}
	actions[0].Run(t.Context())
	if wall.shown != "Skis.md" {
		t.Errorf("the wallpaper has %q", wall.shown)
	}
	if _, err := store.Delete(t.Context(), []notesapi.ID{"Cabin.md"}); err != nil {
		t.Fatal(err)
	}
	cabin := found[slices.Index(answerTitles(found), "Cabin")]
	if o, ok := list.Actions(cabin)[0].Run(t.Context()).(Failed); !ok || wall.shown != "Skis.md" {
		t.Errorf("a note that is gone gave %#v, and the wallpaper has %q", o, wall.shown)
	}
}

func TestWithoutAWallpaperNoNoteIsOfferedToIt(t *testing.T) {
	store := newNoteStore(t)
	store.Put("Cabin.md", "# Cabin")
	notes := NewNotes(store, Env{}, nil, nil)
	rows := loaded(t, notes)
	if len(rows) != 2 || slices.Contains(actionTitles(notes.Actions(rows[1])), shelllocale.T("launcher-action-note-on-wallpaper")) {
		t.Errorf("without a wallpaper the rows are %q", answerTitles(rows))
	}
}
