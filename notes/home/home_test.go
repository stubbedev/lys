package home

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/notes/folder"
	"github.com/stubbedev/lys/notes/notesapi"
)

func put(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		at := filepath.Join(root, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o700), os.WriteFile(at, []byte(name), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAChoiceNamesAFolder(t *testing.T) {
	user := t.TempDir()
	usual := filepath.Join(user, "usual")
	c := Chosen{Usual: usual, User: user}
	put(t, user, "Notes/a.md", "usual/b.md", "file")
	if err := os.Symlink(usual, filepath.Join(user, "link")); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		choice, name, at string
		bad              bool
	}{
		{"", Usual, usual, false},
		{usual, Usual, usual, false},
		{"~/link", Usual, usual, false},
		{"~/Notes", filepath.Join(user, "Notes"), filepath.Join(user, "Notes"), false},
		{"~/Notes/", filepath.Join(user, "Notes"), filepath.Join(user, "Notes"), false},
		{"~/gone", "", "", true},
		{"~/file", "", "", true},
		{"Notes", "", "", true},
	} {
		h, err := c.Open(tt.choice)
		if (err != nil) != tt.bad {
			t.Errorf("%q: %v", tt.choice, err)
		}
		if err == nil && (h.Name != tt.name || h.Path("") != tt.at) {
			t.Errorf("%q is %q at %s, want %q at %s", tt.choice, h.Name, h.Path(""), tt.name, tt.at)
		}
	}
	if _, err := os.Lstat(filepath.Join(user, "gone")); err == nil {
		t.Error("a folder that was chosen was made")
	}
}

func TestAGivenFolderIsNeverAnother(t *testing.T) {
	g := Given{t.TempDir()}
	if h, err := g.Open(Usual); err != nil || h.Path("") != g.Dir {
		t.Errorf("it opens %s, %v", h.Path(""), err)
	}
	if _, err := g.Open(t.TempDir()); !errors.Is(err, notesapi.ErrFolderGiven) {
		t.Errorf("another opens: %v", err)
	}
	if err := g.Keep(Usual); !errors.Is(err, notesapi.ErrFolderGiven) {
		t.Errorf("a choice is kept: %v", err)
	}
}

func TestACopyIsWholeAndLeavesTheSource(t *testing.T) {
	root := t.TempDir()
	from, to := filepath.Join(root, "from"), filepath.Join(root, "to")
	put(t, root, "outside.md")
	put(t, from, "a.md", ".hidden/x", "work/b.md")
	at := time.Unix(1_700_000_000, 5)
	for name, leads := range map[string]string{"out.md": "../outside.md", "work/in.md": "../a.md"} {
		if err := os.Symlink(leads, filepath.Join(from, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(os.Chtimes(filepath.Join(from, "a.md"), at, at), os.Mkdir(to, 0o700)); err != nil {
		t.Fatal(err)
	}
	disk := SystemDisk()
	disk.One = func(string, string) (bool, error) { return false, nil }
	disk.Link = func(string, string) error { return syscall.EXDEV }
	open := func(dir string) Home {
		f, err := folder.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		return Home{Folder: f}
	}
	copied, err := Copy(t.Context(), disk, open(from), open(to))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.md": "a.md", ".hidden/x": ".hidden/x", "work/b.md": "work/b.md", "out.md": "outside.md", "work/in.md": "a.md"} {
		for _, dir := range []string{from, to} {
			if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
				t.Errorf("%s in %s holds %q, %v", name, dir, got, err)
			}
		}
	}
	if info, err := os.Stat(filepath.Join(to, "a.md")); err != nil || !info.ModTime().Equal(at) {
		t.Errorf("the copy was changed %v, %v", info.ModTime(), err)
	}
	if err := copied.Undo(); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadDir(to); err != nil || len(left) != 0 {
		t.Errorf("undone, there is %v, %v", left, err)
	}
}
