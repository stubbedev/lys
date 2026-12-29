package folder

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/notes/notesapi"
)

func TestAPictureIsKeptBesideItsNote(t *testing.T) {
	f := opened(t)
	put(t, f.Path("in/n.md"), "n")
	for _, want := range []string{"a%20b.png", "a%20b-1.png"} {
		if got, err := f.Attach("in/n.md", "a b.png", []byte("png")); got != want || err != nil {
			t.Errorf("kept as %q, %v, want %q", got, err, want)
		}
	}
	for _, name := range []string{"", ".", "..", "../a.png", "x/a.png", ".a.png", "/a.png", "a\x00.png", "a.md"} {
		if got, err := f.Attach("in/n.md", name, nil); err == nil {
			t.Errorf("%q was kept as %q", name, got)
		}
	}
	if _, err := f.Attach("gone/n.md", "a.png", nil); !errors.Is(err, notesapi.ErrNoSuchFolder) {
		t.Errorf("kept in no folder: %v", err)
	}
	if _, err := f.Attach("in/n.md", "a.png", make([]byte, maxPicture+1)); !errors.Is(err, notesapi.ErrTooLarge) {
		t.Errorf("a picture too large: %v", err)
	}
	holds(t, f, map[string]string{"in/n.md": "n", "in/a b.png": "png", "in/a b-1.png": "png"})
}

func TestPicturesGoWithTheirNote(t *testing.T) {
	const note = "![](own.png) ![](both.png) ![](img/deep.png) ![](gone.png) ![](https://a.example/web.png) ![](../../out.png)"
	f := opened(t)
	outside := filepath.Join(filepath.Dir(f.dir), "out.png")
	put(t, outside, "outside")
	for name, text := range map[string]string{
		"a/n.md": note, "a/other.md": "also ![](both.png)", "a/own.png": "own", "a/both.png": "both", "a/img/deep.png": "deep",
		"b/m.md": "m",
	} {
		put(t, f.Path(notesapi.ID(name)), text)
	}
	if id, err := f.Move("a/n.md", "b/n.md"); id != "b/n.md" || err != nil {
		t.Fatalf("moved to %q, %v", id, err)
	}
	there := map[string]string{
		"b/n.md": note, "b/own.png": "own", "b/both.png": "both", "b/img/deep.png": "deep", "b/m.md": "m",
		"a/other.md": "also ![](both.png)", "a/both.png": "both", "a/img/deep.png": "deep",
	}
	holds(t, f, there)
	if _, err := f.Move("b/n.md", "a/n.md"); err != nil {
		t.Fatal(err)
	}
	holds(t, f, map[string]string{
		"a/n.md": note, "a/other.md": "also ![](both.png)", "a/own.png": "own", "a/both.png": "both", "a/img/deep.png": "deep",
		"b/m.md": "m", "b/img/deep.png": "deep",
	})
}

func TestANoteStaysWhereItsPictureCannotGo(t *testing.T) {
	f := opened(t)
	files := map[string]string{"a/n.md": "![](first.png) ![](p.png)", "a/first.png": "1", "a/p.png": "ours", "b/p.png": "theirs"}
	for name, text := range files {
		put(t, f.Path(notesapi.ID(name)), text)
	}
	if _, err := f.Move("a/n.md", "b/n.md"); !errors.Is(err, notesapi.ErrPictureThere) {
		t.Errorf("moved over another picture: %v", err)
	}
	holds(t, f, files)
	out := t.TempDir()
	if err := os.Symlink(out, filepath.Join(f.dir, "c")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Move("a/n.md", "c/n.md"); !errors.Is(err, notesapi.ErrNoSuchFolder) {
		t.Errorf("moved out of the folder: %v", err)
	}
	if left, err := os.ReadDir(out); err != nil || len(left) > 0 {
		t.Errorf("outside there is %v, %v", left, err)
	}
}
