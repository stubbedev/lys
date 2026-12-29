package mime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestIsProgram(t *testing.T) {
	db := writeDB(t, map[string]string{
		"globs2":     "50:" + mediatype.PDF + ":*.pdf\n50:text/x-python:*.py\n50:application/vnd.microsoft.portable-executable:*.exe\n",
		"subclasses": "text/x-python " + mediatype.Executable + "\n",
	})
	dir := t.TempDir()
	for name, want := range map[string]bool{"a.pdf": false, "a.py": true, "a.exe": true, "a.desktop": true, "A.DESKTOP": true} {
		if got, err := db.IsProgram(writeFile(t, dir, name, "x")); err != nil || got != want {
			t.Errorf("%s: %t, %v, want %t", name, got, err, want)
		}
	}
	marked := writeFile(t, dir, "b.pdf", "x")
	if err := os.Chmod(marked, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "c.pdf")
	if err := os.Symlink(marked, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{marked, link} {
		if got, err := db.IsProgram(path); err != nil || !got {
			t.Errorf("a file that may run: %t, %v", got, err)
		}
	}
	if got, err := db.IsProgram(dir); err != nil || got {
		t.Errorf("a folder: %t, %v", got, err)
	}
	if _, err := db.IsProgram(filepath.Join(dir, "none")); err == nil {
		t.Error("a file that is not there has no error")
	}
}
