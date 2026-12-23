package mailapi_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/mail/mailapi"
)

func TestFilesAreOpenedToHandOver(t *testing.T) {
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "notes.html"), filepath.Join(dir, "README")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("in "+filepath.Base(path)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, opened, err := mailapi.OpenFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	attached := mailapi.Attached(files)
	for i, want := range []struct{ name, media string }{{"notes.html", "text/html; charset=utf-8"}, {"README", ""}} {
		if files[i].Name != want.name || files[i].Type != "" || int(files[i].Data) != int(opened[i].Fd()) {
			t.Errorf("handed over %+v, want %s with the descriptor %d", files[i], want.name, opened[i].Fd())
		}
		if attached[i].Type != want.media || attached[i].Data != files[i].Data || attached[i].ContentID != "" {
			t.Errorf("attached %+v, want the type %q", attached[i], want.media)
		}
		if text, err := io.ReadAll(opened[i]); err != nil || string(text) != "in "+want.name {
			t.Errorf("%s holds %q, %v", want.name, text, err)
		}
	}
	opened.Close()
	if _, err := opened[0].Stat(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("a file is open after Close: %v", err)
	}
}

func TestAFileThatCannotBeOpenedIsNamed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gone.pdf")
	files, opened, err := mailapi.OpenFiles([]string{os.DevNull, missing})
	var path *fs.PathError
	if files != nil || opened != nil || !errors.Is(err, fs.ErrNotExist) || !errors.As(err, &path) || path.Path != missing {
		t.Errorf("got %v, %v, %v; want nothing and an error about %s", files, opened, err, missing)
	}
}
