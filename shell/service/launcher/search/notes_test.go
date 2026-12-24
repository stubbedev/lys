package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/notes"
)

var noteClock = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

func newNoteStore(t *testing.T) *notes.Store {
	t.Helper()
	return notes.New(filepath.Join(t.TempDir(), "notes"), func() time.Time { return noteClock })
}

func TestNoteSavesWhatFollowsTheWord(t *testing.T) {
	store := newNoteStore(t)
	a := NewNoteAnswer(store)
	rows := a.Answer("note call the bank about the card")
	if len(rows) != 1 || rows[0].Subtitle != "call the bank about the card" {
		t.Fatalf("rows %+v", rows)
	}
	closes(t, a.Actions(rows[0])[0].Run(context.Background()))
	list, err := store.List()
	if err != nil || len(list) != 1 || list[0].Text != "call the bank about the card\n" {
		t.Fatalf("saved %+v, %v", list, err)
	}
}

func TestWhatIsNoNoteSavesNothing(t *testing.T) {
	a := NewNoteAnswer(newNoteStore(t))
	for _, q := range []string{"note", "note   ", "notes groceries", "notebook", "remind 9:00 note"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestNotesListNewNoteThenEachNoteLaidOutInThePreview(t *testing.T) {
	store := newNoteStore(t)
	saved, err := store.Create("# Groceries\n- milk\n- bread")
	if err != nil {
		t.Fatal(err)
	}
	p := NewNotes(store, Env{}, nil)
	rows := loaded(t, p)
	if got, want := answerTitles(rows), []string{shelllocale.T("launcher-note-new"), "Groceries"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if rows[1].Preview.Path != saved.Path || !strings.Contains(rows[1].Keywords, "bread") {
		t.Errorf("a note's row previews %q and is found by %q, want its file and its text", rows[1].Preview.Path, rows[1].Keywords)
	}
	if o, ok := actionTitled(t, p.Actions(rows[1]), shelllocale.T("launcher-action-copy-text")).Run(context.Background()).(Copy); !ok || o.Text != saved.Text {
		t.Errorf("Copy Text gave %#v", o)
	}
}

func TestALongNoteIsSearchedByItsBeginningOnly(t *testing.T) {
	store := newNoteStore(t)
	if _, err := store.Create(strings.Repeat("word ", 1000) + "needle"); err != nil {
		t.Fatal(err)
	}
	if rows := loaded(t, NewNotes(store, Env{}, nil)); len(rows[1].Keywords) > noteKeywordsMax {
		t.Errorf("a long note is searched by %d bytes, want at most %d", len(rows[1].Keywords), noteKeywordsMax)
	}
}

func TestNewNoteTakesTheTextTypedAndSavesItOnEnter(t *testing.T) {
	store := newNoteStore(t)
	p := NewNotes(store, Env{}, nil)
	push, ok := p.Actions(loaded(t, p)[0])[0].Run(context.Background()).(Push)
	if !ok || push.Level.Submit == nil {
		t.Fatalf("New Note gave %#v, want a level taking the text", push)
	}
	closes(t, push.Level.Submit(context.Background(), "buy milk"))
	if list, err := store.List(); err != nil || len(list) != 1 || list[0].Title != "buy milk" {
		t.Errorf("saved %+v, %v", list, err)
	}
	if _, ok := push.Level.Submit(context.Background(), "   ").(Failed); !ok {
		t.Error("an empty note closed the panel")
	}
}

func TestANoteGoneSinceItWasListedIsSaidSo(t *testing.T) {
	store := newNoteStore(t)
	saved, err := store.Create("gone soon")
	if err != nil {
		t.Fatal(err)
	}
	windows := &fakeNoteWindows{store: store}
	p := NewNotes(store, Env{Open: func(string) error { t.Error("a note gone was opened"); return nil }}, windows)
	row := loaded(t, p)[1]
	if err := os.Remove(saved.Path); err != nil {
		t.Fatal(err)
	}
	want := shelllocale.T("launcher-note-gone", i18n.Str("note", "gone soon"))
	for _, a := range p.Actions(row) {
		if o, ok := a.Run(context.Background()).(Failed); !ok || o.Summary != want || !errors.Is(o.Err, notes.ErrGone) {
			t.Errorf("%s on a note gone gave %#v, want %q", a.Title, o, want)
		}
	}
	if len(windows.shown) != 0 {
		t.Errorf("a note gone was shown in a window: %q", windows.shown)
	}
}

// fakeNoteWindows shows the notes of store, recording each path shown;
// err fails every show.
type fakeNoteWindows struct {
	store NoteStore
	shown []string
	err   error
}

func (f *fakeNoteWindows) Show(_ context.Context, path string) error {
	if f.err != nil {
		return f.err
	}
	if _, err := f.store.Read(path); err != nil {
		return err
	}
	f.shown = append(f.shown, path)
	return nil
}

func TestOpenNoteWindowShowsTheNoteInAWindowOfItsOwnAndClosesThePanel(t *testing.T) {
	store := newNoteStore(t)
	saved, err := store.Create("# Groceries")
	if err != nil {
		t.Fatal(err)
	}
	windows := &fakeNoteWindows{store: store}
	p := NewNotes(store, Env{}, windows)
	actions := p.Actions(loaded(t, p)[1])
	if actions[0].Title != shelllocale.T("launcher-action-open-note-window") {
		t.Fatalf("the first action is %q, want Open Note Window", actions[0].Title)
	}
	closes(t, actions[0].Run(context.Background()))
	if !slices.Equal(windows.shown, []string{saved.Path}) {
		t.Errorf("shown %q, want the note", windows.shown)
	}
	windows.err = errors.New("the compositor went away")
	if o, ok := actions[0].Run(context.Background()).(Failed); !ok || o.Summary != shelllocale.T("launcher-failed", i18n.Str("what", "Groceries")) || !errors.Is(o.Err, windows.err) {
		t.Errorf("a window that did not open gave %#v, want it said that it failed", o)
	}
}

func TestWithoutNoteWindowsNoRowOffersOpenNoteWindow(t *testing.T) {
	store := newNoteStore(t)
	if _, err := store.Create("plain"); err != nil {
		t.Fatal(err)
	}
	p := NewNotes(store, Env{}, nil)
	for _, a := range p.Actions(loaded(t, p)[1]) {
		if a.Title == shelllocale.T("launcher-action-open-note-window") {
			t.Error("a shell without note windows offered Open Note Window")
		}
	}
}

func TestDeleteRemovesTheNoteAndReloads(t *testing.T) {
	store := newNoteStore(t)
	if _, err := store.Create("old"); err != nil {
		t.Fatal(err)
	}
	p := NewNotes(store, Env{}, nil)
	del := actionTitled(t, p.Actions(loaded(t, p)[1]), shelllocale.T("launcher-action-delete-note"))
	if del.Key != ActionKeyDelete {
		t.Error("Delete is not on Ctrl+Backspace")
	}
	if _, ok := del.Run(context.Background()).(Reload); !ok {
		t.Fatal("Delete did not reload the list")
	}
	if rows := loaded(t, p); len(rows) != 1 {
		t.Errorf("after Delete rows %q", answerTitles(rows))
	}
}

func TestNotesThatCannotBeReadOfferOnlyNewNote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "notes")
	if err := os.WriteFile(dir, []byte("a file where the directory goes"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows := loaded(t, NewNotes(notes.New(dir, time.Now), Env{}, nil))
	if got := answerTitles(rows); !slices.Equal(got, []string{shelllocale.T("launcher-note-new")}) {
		t.Errorf("rows %q, want New Note alone", got)
	}
}

func TestTheNotesSourceFollowsTheConfigAndItsStore(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchNotes}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now, Notes: newNoteStore(t)}, t.TempDir()).Providers); got != 2 {
		t.Errorf("providers %d with a store, want the answer and the list", got)
	}
	if got := len(NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now}, t.TempDir()).Providers); got != 0 {
		t.Errorf("providers %d without one", got)
	}
}
