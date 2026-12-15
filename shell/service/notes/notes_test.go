package notes

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var made = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

func newStore(t *testing.T) *Store {
	t.Helper()
	return New(filepath.Join(t.TempDir(), "notes"), func() time.Time { return made })
}

func TestANoteIsSavedAsAMarkdownFileNamedByWhenItWasMade(t *testing.T) {
	s := newStore(t)
	n, err := s.Create("  # Groceries\n- milk  ")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(s.Dir(), "20261215-093000.md"); n.Path != want {
		t.Errorf("saved at %s, want %s", n.Path, want)
	}
	data, err := os.ReadFile(n.Path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# Groceries\n- milk\n" {
		t.Errorf("file holds %q", data)
	}
	if n.Title != "Groceries" {
		t.Errorf("title %q", n.Title)
	}
	again, err := s.Create("second")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(s.Dir(), "20261215-093000-1.md"); again.Path != want {
		t.Errorf("a second note in the same second saved at %s, want %s beside the first", again.Path, want)
	}
}

func TestAnEmptyNoteIsRefusedAndNothingIsWritten(t *testing.T) {
	s := newStore(t)
	if _, err := s.Create(" \n\t "); !errors.Is(err, ErrEmpty) {
		t.Fatalf("an empty note: %v, want ErrEmpty", err)
	}
	if _, err := os.Stat(s.Dir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("an empty note made the directory: %v", err)
	}
}

func TestListReadsTheNotesChangedLastFirstAndSkipsOtherFiles(t *testing.T) {
	s := newStore(t)
	if got, err := s.List(); err != nil || len(got) != 0 {
		t.Fatalf("no directory yet listed %v, %v, want no notes and no error", got, err)
	}
	old, err := s.Create("old")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(old.Path, time.Now(), time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	fresh, err := s.Create("fresh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "todo.txt"), []byte("not a note"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(s.Dir(), "sub.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, len(got))
	for i, n := range got {
		paths[i] = n.Path
	}
	if want := []string{fresh.Path, old.Path}; !slices.Equal(paths, want) {
		t.Errorf("listed %q, want %q", paths, want)
	}
}

func TestANoteGoneIsSaidSo(t *testing.T) {
	s := newStore(t)
	n, err := s.Create("gone soon")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(n.Path); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(n.Path); !errors.Is(err, ErrGone) {
		t.Errorf("deleting it twice: %v, want ErrGone", err)
	}
	if _, err := s.Read(n.Path); !errors.Is(err, ErrGone) {
		t.Errorf("reading it: %v, want ErrGone", err)
	}
	if err := s.Write(n.Path, "back again"); !errors.Is(err, ErrGone) {
		t.Errorf("writing it: %v, want ErrGone", err)
	}
	if _, err := os.Stat(n.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("writing a note gone made it again: %v", err)
	}
}

func TestWriteReplacesTheNotesTextInPlace(t *testing.T) {
	s := newStore(t)
	n, err := s.Create("first")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(n.Path, "# Second\n\n- [ ] item"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Read(n.Path)
	if err != nil || got.Text != "# Second\n\n- [ ] item" || got.Title != "Second" {
		t.Errorf("after Write read %+v, %v", got, err)
	}
	if err := s.Write(n.Path, ""); err != nil {
		t.Errorf("emptying the note: %v", err)
	}
	if list, err := s.List(); err != nil || len(list) != 1 || list[0].Text != "" {
		t.Errorf("after emptying it the notes are %+v, %v", list, err)
	}
	entries, err := os.ReadDir(s.Dir())
	if err != nil || len(entries) != 1 {
		t.Errorf("the directory holds %v, %v; a write leaves no file behind", entries, err)
	}
}

func TestAPathOutsideTheNotesIsRefused(t *testing.T) {
	s := newStore(t)
	if _, err := s.Create("kept"); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(s.Dir()), "secret.md")
	if err := os.WriteFile(outside, []byte("not a note"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{outside, filepath.Join(s.Dir(), "..", "secret.md"), filepath.Join(s.Dir(), "todo.txt")} {
		if _, err := s.Read(path); !errors.Is(err, ErrNotANote) {
			t.Errorf("reading %s: %v, want ErrNotANote", path, err)
		}
		if err := s.Delete(path); !errors.Is(err, ErrNotANote) {
			t.Errorf("deleting %s: %v, want ErrNotANote", path, err)
		}
		if err := s.Write(path, "overwritten"); !errors.Is(err, ErrNotANote) {
			t.Errorf("writing %s: %v, want ErrNotANote", path, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("the file outside is gone: %v", err)
	}
}

func TestTitleIsTheFirstLineWithText(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{"\n\n## Plan\nbody", "Plan"},
		{"- [ ] buy milk", "[ ] buy milk"},
		{"> quoted", "quoted"},
		{"plain", "plain"},
		{"  \n ", ""},
	} {
		if got := Title(tc.text); got != tc.want {
			t.Errorf("Title(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
