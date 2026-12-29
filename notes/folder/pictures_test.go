package folder

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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

func move(t *testing.T, f Folder, id, to notesapi.ID) {
	t.Helper()
	at, taken, err := f.Move(id, to)
	if at != to || err != nil {
		t.Fatalf("moved to %q, %v", at, err)
	}
	if err := f.Leave(t.Context(), taken); err != nil {
		t.Fatal(err)
	}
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
	move(t, f, "a/n.md", "b/n.md")
	there := map[string]string{
		"b/n.md": note, "b/own.png": "own", "b/both.png": "both", "b/img/deep.png": "deep", "b/m.md": "m",
		"a/other.md": "also ![](both.png)", "a/both.png": "both", "a/img/deep.png": "deep",
	}
	holds(t, f, there)
	move(t, f, "b/n.md", "a/n.md")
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
	if _, _, err := f.Move("a/n.md", "b/n.md"); !errors.Is(err, notesapi.ErrPictureThere) {
		t.Errorf("moved over another picture: %v", err)
	}
	holds(t, f, files)
	out := t.TempDir()
	if err := os.Symlink(out, filepath.Join(f.dir, "c")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.Move("a/n.md", "c/n.md"); !errors.Is(err, notesapi.ErrNoSuchFolder) {
		t.Errorf("moved out of the folder: %v", err)
	}
	if left, err := os.ReadDir(out); err != nil || len(left) > 0 {
		t.Errorf("outside there is %v, %v", left, err)
	}
}

func TestAPictureStaysWhereAnotherNoteStillHasIt(t *testing.T) {
	const pic, note = "travel/a pic.png", "![](a%20pic.png)"
	for name, c := range map[string]struct {
		id    notesapi.ID
		text  string
		stays bool
	}{
		"nobody":                    {"other.md", "no picture", false},
		"one of another folder":     {"other/n.md", "![](%61.png)", false},
		"shown from the parent":     {"root.md", "![](travel/a%20pic.png)", true},
		"shown from a subfolder":    {"travel/2026/n.md", "![](../a%20pic.png)", true},
		"shown from beside":         {"travel/n.md", "![](<a pic.png>)", true},
		"by an escaped name":        {"root.md", "![](%74ravel/%61%20%70ic.png)", true},
		"by a character of HTML":    {"travel/n.md", "![](&#97;%20pic.png)", true},
		"with a backslash":          {"travel/n.md", "![](a%20pic\\.png)", true},
		"another of that name":      {"other/n.md", "![](a%20pic.png)", false},
		"another, and spoken of":    {"other/n.md", "![](a%20pic.png) is not travel/a pic.png", true},
		"by a reference":            {"travel/n.md", "![x][1]\n\n[1]: a%20pic.png", true},
		"in a sentence":             {"root.md", "See travel/a pic.png.", true},
		"shown from where it leads": {"travel/2026/n.md", "![](a.png) ![](../../travel/%61%20pic.png)", true},
	} {
		t.Run(name, func(t *testing.T) {
			f := opened(t)
			files := map[string]string{"travel/a.md": note, pic: "pic", string(c.id): c.text, "to/m.md": "m"}
			for at, text := range files {
				put(t, f.Path(notesapi.ID(at)), text)
			}
			move(t, f, "travel/a.md", "to/a.md")
			delete(files, "travel/a.md")
			files["to/a.md"], files["to/a pic.png"] = note, "pic"
			if !c.stays {
				delete(files, pic)
			}
			holds(t, f, files)
		})
	}
}

func TestAPictureStaysThatTheNoteShowsWhereItWas(t *testing.T) {
	const note = "![](p.png) ![](../a/p.png)"
	f := opened(t)
	put(t, f.Path("a/n.md"), note)
	put(t, f.Path("a/p.png"), "p")
	put(t, f.Path("b/m.md"), "m")
	move(t, f, "a/n.md", "b/n.md")
	holds(t, f, map[string]string{"b/n.md": note, "a/p.png": "p", "b/p.png": "p", "b/m.md": "m"})
}

func TestNotesThatMoveTogetherTakeWhatTheyShare(t *testing.T) {
	f := opened(t)
	put(t, f.Path("b/m.md"), "m")
	put(t, f.Path("a/p.png"), "p")
	var all Taken
	for _, name := range []string{"1.md", "2.md"} {
		put(t, f.Path(notesapi.ID("a/"+name)), "![](p.png)")
	}
	for _, name := range []string{"1.md", "2.md"} {
		_, taken, err := f.Move(notesapi.ID("a/"+name), notesapi.ID("b/"+name))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, taken...)
	}
	if err := f.Leave(t.Context(), all); err != nil {
		t.Fatal(err)
	}
	holds(t, f, map[string]string{"b/1.md": "![](p.png)", "b/2.md": "![](p.png)", "b/m.md": "m", "b/p.png": "p"})
}

func TestAPictureStaysWhileItIsNotKnownWhoShowsIt(t *testing.T) {
	taking := func(t *testing.T) (Folder, Taken) {
		f := opened(t)
		put(t, f.Path("a/n.md"), "![](p.png)")
		put(t, f.Path("a/p.png"), "p")
		put(t, f.Path("b/m.md"), "m")
		_, taken, err := f.Move("a/n.md", "b/n.md")
		if err != nil {
			t.Fatal(err)
		}
		return f, taken
	}
	for name, c := range map[string]struct {
		meanwhile func(t *testing.T, f Folder)
		holds     string
		fails     error
	}{
		"a note cannot be read": {func(t *testing.T, f Folder) {
			put(t, f.Path("far/large.md"), "")
			if err := os.Truncate(f.Path("far/large.md"), maxNote+1); err != nil {
				t.Fatal(err)
			}
		}, "p", notesapi.ErrTooLarge},
		"it was written meanwhile": {func(t *testing.T, f Folder) { put(t, f.Path("a/p.png"), "drawn on") }, "drawn on", nil},
		"a note came to show it":   {func(t *testing.T, f Folder) { put(t, f.Path("new.md"), "![](a/p.png)") }, "p", nil},
	} {
		t.Run(name, func(t *testing.T) {
			f, taken := taking(t)
			c.meanwhile(t, f)
			if err := f.Leave(t.Context(), taken); !errors.Is(err, c.fails) {
				t.Errorf("left with %v", err)
			}
			if got, err := os.ReadFile(f.Path("a/p.png")); err != nil || string(got) != c.holds {
				t.Errorf("it holds %q, %v", got, err)
			}
		})
	}
}

// BenchmarkLeave looks through 5000 notes of 2 KiB for who shows a picture.
func BenchmarkLeave(b *testing.B) {
	f, err := Open(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	text := []byte("# Note\n\n![](other%20one.png)\n\n" + strings.Repeat("a line of a note\n", 120))
	for i := range 5000 {
		if err := os.WriteFile(f.Path(notesapi.ID(strconv.Itoa(i)+".md")), text, filePerm); err != nil {
			b.Fatal(err)
		}
	}
	taken := Taken{{from: f.Path("p.png"), to: f.Path("b/p.png"), was: "p.png", by: "b/n.md", own: true}}
	for b.Loop() {
		if err := f.Leave(b.Context(), taken); err != nil {
			b.Fatal(err)
		}
	}
}
