package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
)

var noteClock = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

func newNoteStore(t *testing.T) *notestest.Notes {
	t.Helper()
	return notestest.New(t, noteClock, notestest.Silent{})
}

// noteStored is the only note of store.
func noteStored(t *testing.T, store NoteStore) (notesapi.Entry, string) {
	t.Helper()
	list, err := store.List(t.Context(), notesapi.View{Kind: notesapi.All}, notesapi.Place{}, notesapi.MaxEntries)
	if err != nil || len(list) != 1 {
		t.Fatalf("the notes are %+v, %v, want one", list, err)
	}
	text, err := store.Read(t.Context(), list[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	return list[0], string(text)
}

func TestNoteSavesWhatFollowsTheWord(t *testing.T) {
	store := newNoteStore(t)
	var offers undoingtest.Offers
	a := NewNoteAnswer(store, offers.Offer)
	rows := a.Answer("note call the bank about the card")
	if len(rows) != 1 || rows[0].Subtitle != "call the bank about the card" {
		t.Fatalf("rows %+v", rows)
	}
	closes(t, a.Actions(rows[0])[0].Run(context.Background()))
	if _, text := noteStored(t, store); text != "call the bank about the card\n" {
		t.Fatalf("saved %q", text)
	}
	if got, want := offers.Said(), []string{shelllocale.T("undo-note-saved")}; !slices.Equal(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
	if err := offers.Undo(t); err != nil {
		t.Fatal(err)
	}
	if left, err := store.List(t.Context(), notesapi.View{Kind: notesapi.All}, notesapi.Place{}, notesapi.MaxEntries); err != nil || len(left) != 0 {
		t.Errorf("the undo left %+v, %v", left, err)
	}
}

func TestWhatIsNoNoteSavesNothing(t *testing.T) {
	a := NewNoteAnswer(newNoteStore(t), nil)
	for _, q := range []string{"note", "note   ", "notes groceries", "notebook", "remind 9:00 note"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestNotesListNewNoteThenEachNoteLaidOutInThePreview(t *testing.T) {
	store := newNoteStore(t)
	store.Put("Groceries.md", "# Groceries\n- milk\n- bread #shop")
	saved, text := noteStored(t, store)
	p := NewNotes(store, Env{}, nil, nil)
	rows := loaded(t, p)
	if got, want := answerTitles(rows), []string{shelllocale.T("launcher-note-new"), "Groceries"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if rows[1].Preview.Path != saved.Path || !strings.Contains(rows[1].Keywords, "bread") {
		t.Errorf("a note's row previews %q and is found by %q, want its file and its text", rows[1].Preview.Path, rows[1].Keywords)
	}
	if o, ok := actionTitled(t, p.Actions(rows[1]), shelllocale.T("launcher-action-copy-text")).Run(context.Background()).(Copy); !ok || o.Text != text {
		t.Errorf("Copy Text gave %#v", o)
	}
}

// pagedNotes gives n notes, never more at once than are asked for.
type pagedNotes struct {
	NoteStore
	n int
}

func (p pagedNotes) List(_ context.Context, _ notesapi.View, after notesapi.Place, limit uint32) ([]notesapi.Entry, error) {
	first := p.n
	if after.ID != "" {
		first = int(after.Modified) - 1
	}
	var page []notesapi.Entry
	for i := first; i > 0 && len(page) < int(limit); i-- {
		page = append(page, notesapi.Entry{ID: notesapi.ID(strconv.Itoa(i)), Path: strconv.Itoa(i), Modified: int64(i)})
	}
	return page, nil
}

func TestEveryNoteIsListedHoweverManyThereAre(t *testing.T) {
	for _, n := range []int{0, 1, notesapi.MaxEntries, 2*notesapi.MaxEntries + 1} {
		if rows := loaded(t, NewNotes(pagedNotes{n: n}, Env{}, nil, nil)); len(rows) != n+1 {
			t.Errorf("%d rows of %d notes, want them and New Note", len(rows), n)
		}
	}
}

func TestNewNoteTakesTheTextTypedAndSavesItOnEnter(t *testing.T) {
	store := newNoteStore(t)
	p := NewNotes(store, Env{Undo: new(undoingtest.Offers).Offer}, nil, nil)
	push, ok := p.Actions(loaded(t, p)[0])[0].Run(context.Background()).(Push)
	if !ok || push.Level.Submit == nil {
		t.Fatalf("New Note gave %#v, want a level taking the text", push)
	}
	closes(t, push.Level.Submit(context.Background(), "buy milk"))
	if saved, _ := noteStored(t, store); saved.Title != "buy milk" {
		t.Errorf("saved %+v", saved)
	}
	if _, ok := push.Level.Submit(context.Background(), "   ").(Failed); !ok {
		t.Error("an empty note closed the panel")
	}
}

func TestANoteGoneSinceItWasListedIsSaidSo(t *testing.T) {
	store := newNoteStore(t)
	store.Put("note.md", "gone soon")
	windows := &fakeNoteWindows{store: store}
	p := NewNotes(store, Env{Open: func(string) error { t.Error("a note gone was opened"); return nil }}, windows, nil)
	row := loaded(t, p)[1]
	if err := os.Remove(filepath.Join(store.Dir, "note.md")); err != nil {
		t.Fatal(err)
	}
	want := shelllocale.T("launcher-note-gone", i18n.Str("note", "gone soon"))
	for _, a := range p.Actions(row) {
		if o, ok := a.Run(context.Background()).(Failed); !ok || o.Summary != want || !errors.Is(o.Err, notesapi.ErrNoSuchNote) {
			t.Errorf("%s on a note gone gave %#v, want %q", a.Title, o, want)
		}
	}
	if len(windows.shown) != 0 {
		t.Errorf("a note gone was shown in a window: %q", windows.shown)
	}
}

// fakeNoteWindows shows the notes of store, recording each one shown;
// err fails every show.
type fakeNoteWindows struct {
	store NoteStore
	shown []notesapi.ID
	err   error
}

func (f *fakeNoteWindows) Show(ctx context.Context, id notesapi.ID) error {
	if f.err != nil {
		return f.err
	}
	if _, err := f.store.Read(ctx, id); err != nil {
		return err
	}
	f.shown = append(f.shown, id)
	return nil
}

func TestOpenNoteWindowShowsTheNoteInAWindowOfItsOwnAndClosesThePanel(t *testing.T) {
	store := newNoteStore(t)
	store.Put("note.md", "# Groceries")
	windows := &fakeNoteWindows{store: store}
	p := NewNotes(store, Env{}, windows, nil)
	actions := p.Actions(loaded(t, p)[1])
	if actions[0].Title != shelllocale.T("launcher-action-open-note-window") {
		t.Fatalf("the first action is %q, want Open Note Window", actions[0].Title)
	}
	closes(t, actions[0].Run(context.Background()))
	if !slices.Equal(windows.shown, []notesapi.ID{"note.md"}) {
		t.Errorf("shown %q, want the note", windows.shown)
	}
	windows.err = errors.New("the compositor went away")
	if o, ok := actions[0].Run(context.Background()).(Failed); !ok || o.Summary != shelllocale.T("launcher-failed", i18n.Str("what", "Groceries")) || !errors.Is(o.Err, windows.err) {
		t.Errorf("a window that did not open gave %#v, want it said that it failed", o)
	}
}

func TestWithoutNoteWindowsNoRowOffersOpenNoteWindow(t *testing.T) {
	store := newNoteStore(t)
	store.Put("note.md", "plain")
	p := NewNotes(store, Env{}, nil, nil)
	for _, a := range p.Actions(loaded(t, p)[1]) {
		if a.Title == shelllocale.T("launcher-action-open-note-window") {
			t.Error("a shell without note windows offered Open Note Window")
		}
	}
}

func TestDeletePutsTheNoteInTheTrashAndReloads(t *testing.T) {
	store := newNoteStore(t)
	store.Put("note.md", "old")
	var offers undoingtest.Offers
	p := NewNotes(store, Env{Undo: offers.Offer}, nil, nil)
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
	if text, err := os.ReadFile(filepath.Join(store.Trash, "note.md")); err != nil || string(text) != "old" {
		t.Errorf("the trash has %q, %v, want the note", text, err)
	}
	if got, want := offers.Said(), []string{shelllocale.T("undo-deleted", i18n.Str("what", "old"))}; !slices.Equal(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
	if err := offers.Undo(t); err != nil {
		t.Fatal(err)
	}
	if _, text := noteStored(t, store); text != "old" {
		t.Errorf("the undo put back %q", text)
	}
}

// noNotes is a service that does not answer.
type noNotes struct{ NoteStore }

func (noNotes) List(context.Context, notesapi.View, notesapi.Place, uint32) ([]notesapi.Entry, error) {
	return nil, errors.New("no such service")
}

func TestNotesThatCannotBeReadOfferOnlyNewNote(t *testing.T) {
	rows := loaded(t, NewNotes(noNotes{}, Env{}, nil, nil))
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
