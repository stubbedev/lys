package folder

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/notes/notesapi"
)

func TestAFolderIsMadeAndRenamed(t *testing.T) {
	f := opened(t)
	for _, name := range []string{"work", "work/2026", "Pläne & Ideen"} {
		if err := f.CreateFolder(name); err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(f.dir, "work", "2026", "a.md"), "a")
	put(t, filepath.Join(f.dir, "work", ".sync"), "kept")
	if err := f.RenameFolder("work", "Pläne & Ideen/office"); err != nil {
		t.Fatal(err)
	}
	if err := f.RenameFolder("Pläne & Ideen", "Pläne & Ideen"); err != nil {
		t.Errorf("a folder named as it was: %v", err)
	}
	holds(t, f, map[string]string{"Pläne & Ideen/office/2026/a.md": "a", "Pläne & Ideen/office/.sync": "kept"})
}

func TestFoldersThatCannotBeAreRefusedWithTheReason(t *testing.T) {
	f := opened(t)
	put(t, filepath.Join(f.dir, "taken", "a.md"), "a")
	put(t, filepath.Join(f.dir, "note.md"), "b")
	put(t, filepath.Join(f.dir, "work", "c.md"), "c")
	if err := os.Symlink(t.TempDir(), filepath.Join(f.dir, "out")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]error{
		"":                       notesapi.ErrNotAFolder,
		".":                      notesapi.ErrNotAFolder,
		"..":                     notesapi.ErrNotAFolder,
		"/tmp/x":                 notesapi.ErrNotAFolder,
		"a/":                     notesapi.ErrNotAFolder,
		"a//b":                   notesapi.ErrNotAFolder,
		"work/../x":              notesapi.ErrNotAFolder,
		"a\x00b":                 notesapi.ErrNotAFolder,
		"a\xffb":                 notesapi.ErrNotAFolder,
		".hidden":                notesapi.ErrHiddenFolder,
		"work/.hidden":           notesapi.ErrHiddenFolder,
		strings.Repeat("ä", 200): notesapi.ErrNameTooLong,
		"taken":                  notesapi.ErrFolderExists,
		"note.md":                notesapi.ErrFolderExists,
		"gone/x":                 notesapi.ErrNoSuchFolder,
		"out/x":                  notesapi.ErrNoSuchFolder,
	} {
		if err := f.CreateFolder(name); !errors.Is(err, want) {
			t.Errorf("CreateFolder(%q): %v, want %v", name, err, want)
		}
		if err := f.RenameFolder("work", name); !errors.Is(err, want) {
			t.Errorf("RenameFolder(work, %q): %v, want %v", name, err, want)
		}
	}
	if err := f.RenameFolder("work", "work/in"); !errors.Is(err, notesapi.ErrFolderInItself) {
		t.Errorf("a folder in itself: %v", err)
	}
	for _, from := range []string{"", "gone", "out", "note.md/x", "../x"} {
		if err := f.RenameFolder(from, "new"); !errors.Is(err, notesapi.ErrNoSuchFolder) {
			t.Errorf("RenameFolder(%q): %v", from, err)
		}
	}
	if err := os.Remove(filepath.Join(f.dir, "out")); err != nil {
		t.Fatal(err)
	}
	holds(t, f, map[string]string{"taken/a.md": "a", "note.md": "b", "work/c.md": "c"})
}
