package folder

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

func opened(t *testing.T) Folder {
	t.Helper()
	f, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// holds fails unless the files under the folder are these, hidden ones too.
func holds(t *testing.T, f Folder, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(f.dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		got[strings.TrimPrefix(path, f.dir+"/")] = string(text)
		return err
	})
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("the folder holds %q, %v, want %q", got, err, want)
	}
}

func TestOpenMakesNoFolder(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(filepath.Join(dir, "away")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder that is not there: %v", err)
	}
	put(t, filepath.Join(dir, "file"), "")
	if _, err := Open(filepath.Join(dir, "file")); err == nil {
		t.Error("a file was opened as a folder")
	}
	if _, err := Make(filepath.Join(dir, "new", "notes")); err != nil {
		t.Error(err)
	}
}

func TestScan(t *testing.T) {
	f := opened(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	put(t, outside, "x")
	for _, name := range []string{"a.md", "B.MD", "in/c.markdown", "in/deep/d.md", "e.txt", ".hidden.md", ".git/f.md", "bad\xff.md", "in/.a.md123"} {
		put(t, filepath.Join(f.dir, name), "x")
	}
	for name, to := range map[string]string{"link.md": outside, "loop": f.dir, "gone.md": outside + "x"} {
		if err := os.Symlink(to, filepath.Join(f.dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(f.dir, "dir.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := f.Scan(t.Context())
	if err != nil || got.Unread != nil {
		t.Fatal(err, got.Unread)
	}
	ids := slices.Sorted(maps.Keys(got.Files))
	if want := []notesapi.ID{"B.MD", "a.md", "in/c.markdown", "in/deep/d.md", "link.md"}; !slices.Equal(ids, want) {
		t.Errorf("the notes are %q, want %q", ids, want)
	}
	if want := []string{"dir.md", "in", "in/deep"}; !slices.Equal(got.Folders, want) {
		t.Errorf("the folders are %q, want %q", got.Folders, want)
	}
	if err := os.RemoveAll(f.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Scan(t.Context()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder that went away lists as %v", err)
	}
}

func TestNamesThatAreNoNoteAreRefused(t *testing.T) {
	f := opened(t)
	other := t.TempDir()
	put(t, filepath.Join(other, "a.md"), "secret")
	if err := os.Symlink(other, filepath.Join(f.dir, "out")); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[notesapi.ID]error{
		"":                notesapi.ErrNotANote,
		"a.txt":           notesapi.ErrNotANote,
		"../a.md":         notesapi.ErrNotANote,
		"/a.md":           notesapi.ErrNotANote,
		"in/../a.md":      notesapi.ErrNotANote,
		".a.md":           notesapi.ErrNotANote,
		".trash/a.md":     notesapi.ErrNotANote,
		"a.md":            notesapi.ErrNoSuchNote,
		"in/a.md":         notesapi.ErrNoSuchNote,
		"out/a.md":        notesapi.ErrNoSuchNote,
		"\xff.md":         notesapi.ErrNotANote,
		notesapi.ID(".."): notesapi.ErrNotANote,
	} {
		if _, err := f.Read(id); !errors.Is(err, want) {
			t.Errorf("Read(%q): %v, want %v", id, err, want)
		}
		if _, err := f.Write(id, []byte("same"), []byte("same")); !errors.Is(err, want) {
			t.Errorf("Write(%q): %v, want %v", id, err, want)
		}
	}
	if _, err := f.Write("out/a.md", nil, []byte("x")); err == nil {
		t.Error("a note was written through a link out of the folder")
	}
	if got, err := os.ReadFile(filepath.Join(other, "a.md")); err != nil || string(got) != "secret" {
		t.Errorf("outside is %q, %v", got, err)
	}
}

var made = time.Date(2026, 3, 4, 6, 6, 7, 0, time.FixedZone("", 3600))

func TestCreateNamesANoteByItsTime(t *testing.T) {
	f := opened(t)
	put(t, filepath.Join(f.dir, "in", "x.md"), "")
	for i, want := range []notesapi.ID{"20260304-050607.md", "20260304-050607-1.md", "20260304-050607-2.md"} {
		if id, err := f.Create("", []byte{byte('a' + i)}, made); id != want || err != nil {
			t.Errorf("made %q, %v, want %q", id, err, want)
		}
	}
	if id, err := f.Create("in", nil, made); id != "in/20260304-050607.md" || err != nil {
		t.Errorf("made %q, %v", id, err)
	}
	if _, err := f.Create("none", nil, made); !errors.Is(err, notesapi.ErrNoSuchFolder) {
		t.Errorf("in no folder: %v", err)
	}
	if _, err := f.Create("", make([]byte, maxNote+1), made); !errors.Is(err, notesapi.ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
	holds(t, f, map[string]string{"20260304-050607.md": "a", "20260304-050607-1.md": "b", "20260304-050607-2.md": "c", "in/20260304-050607.md": "", "in/x.md": ""})
}

func TestWrite(t *testing.T) {
	for _, tc := range []struct {
		name         string
		is, from, to string
		want         Written
		files        map[string]string
	}{
		{"an edit", "a\n", "a\n", "b\n", Written{ID: "n.md", Text: []byte("b\n"), Was: []byte("a\n")}, map[string]string{"n.md": "b\n"}},
		{"no edit", "a\n", "a\n", "a\n", Written{ID: "n.md", Text: []byte("a\n"), Was: []byte("a\n")}, map[string]string{"n.md": "a\n"}},
		{"no edit of what another edited", "b\n", "a\n", "a\n", Written{ID: "n.md", Text: []byte("b\n"), Was: []byte("b\n")}, map[string]string{"n.md": "b\n"}},
		{"the same edit", "b\n", "a\n", "b\n", Written{ID: "n.md", Text: []byte("b\n"), Was: []byte("b\n")}, map[string]string{"n.md": "b\n"}},
		{"merged", "A\nb\nc\n", "a\nb\nc\n", "a\nb\nC\n", Written{ID: "n.md", Text: []byte("A\nb\nC\n"), Was: []byte("A\nb\nc\n")}, map[string]string{"n.md": "A\nb\nC\n"}},
		{"both kept", "theirs\n", "a\n", "ours\n", Written{ID: "n-1.md", Text: []byte("ours\n"), Beside: "n.md"}, map[string]string{"n.md": "theirs\n", "n-1.md": "ours\n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := opened(t)
			put(t, f.Path("n.md"), tc.is)
			got, err := f.Write("n.md", []byte(tc.from), []byte(tc.to))
			if err != nil || got.ID != tc.want.ID || got.Beside != tc.want.Beside || !bytes.Equal(got.Text, tc.want.Text) || !bytes.Equal(got.Was, tc.want.Was) {
				t.Errorf("Write = %q, %v, want %q", got, err, tc.want)
			}
			holds(t, f, tc.files)
		})
	}
}

func TestAnEditOfANoteThatIsGoneIsKept(t *testing.T) {
	f := opened(t)
	for _, id := range []notesapi.ID{"n.md", "in/deep/n.md"} {
		if got, err := f.Write(id, []byte("a"), []byte("b")); err != nil || got.ID != id || got.Was != nil {
			t.Errorf("Write = %+v, %v", got, err)
		}
	}
	holds(t, f, map[string]string{"n.md": "b", "in/deep/n.md": "b"})
	if err := os.RemoveAll(f.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write("n.md", []byte("a"), []byte("b")); err == nil {
		t.Error("a note was made in a folder whose disk is away")
	}
	if _, err := os.Lstat(f.dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder was made: %v", err)
	}
}

func TestALinkStaysOneWhenItsNoteIsWritten(t *testing.T) {
	f := opened(t)
	outside := filepath.Join(t.TempDir(), "outside.md")
	put(t, outside, "a")
	if err := os.Symlink(outside, f.Path("n.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write("n.md", []byte("a"), []byte("b")); err != nil {
		t.Fatal(err)
	}
	if to, err := os.Readlink(f.Path("n.md")); err != nil || to != outside {
		t.Errorf("the link leads to %q, %v", to, err)
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "b" {
		t.Errorf("what it leads to holds %q, %v", got, err)
	}
}

func TestMove(t *testing.T) {
	f := opened(t)
	put(t, f.Path("n.md"), "one")
	put(t, f.Path("in/n.md"), "two")
	if id, _, err := f.Move("n.md", "in/n.md"); id != "in/n-1.md" || err != nil {
		t.Errorf("moved to %q, %v", id, err)
	}
	if id, _, err := f.Move("in/n.md", "in/n.md"); id != "in/n.md" || err != nil {
		t.Errorf("moved to where it is: %q, %v", id, err)
	}
	if id, _, err := f.Move("in/n-1.md", "N.md"); id != "N.md" || err != nil {
		t.Errorf("moved to %q, %v", id, err)
	}
	if _, _, err := f.Move("none.md", "in/n.md"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note moved: %v", err)
	}
	if _, _, err := f.Move("N.md", "none/n.md"); !errors.Is(err, notesapi.ErrNoSuchFolder) {
		t.Errorf("moved to no folder: %v", err)
	}
	if _, _, err := f.Move("N.md", "n.txt"); !errors.Is(err, notesapi.ErrNotANote) {
		t.Errorf("moved to a name of no note: %v", err)
	}
	if _, _, err := f.Move("none.md", "none.md"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note stayed: %v", err)
	}
	holds(t, f, map[string]string{"N.md": "one", "in/n.md": "two"})
}

func TestWatchTellsOfNotesAndFolders(t *testing.T) {
	f := opened(t)
	ctx, stop := context.WithCancel(t.Context())
	changed, done := make(chan []notesapi.ID, 100), make(chan error, 1)
	go func() { done <- f.Watch(ctx, func(ids []notesapi.ID) { changed <- ids }) }()
	<-changed
	if err := os.Mkdir(filepath.Join(f.dir, "in"), 0o700); err != nil {
		t.Fatal(err)
	}
	<-changed
	put(t, f.Path("in/a.md"), "x")
	if ids := <-changed; !slices.Equal(ids, []notesapi.ID{"in/a.md"}) {
		t.Errorf("a note that was written is told as %q", ids)
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// odd are files that people and programs write, and that no edit made
// elsewhere in them may touch.
var odd = map[string]string{
	"nothing":                "",
	"one line break":         "\n",
	"no final line break":    "# A\n\nb",
	"many":                   "a\n\n\n\nb\n\n\n",
	"carriage returns":       "# A\r\n\r\n- x\r\n- [ ] y\r\n\r\nend\r\n",
	"both line breaks":       "a\r\nb\n\r\nc\n\nd\r\n",
	"a lone return":          "a\rb\n\nc\n",
	"front matter":           "---\ntitle:   \"A: b\"   # said\ntags: [x,  y]\nother:\n    - 1\n\n---\n\n# A\n",
	"front matter with CRLF": "---\r\nlayout: post\r\n...\r\ntext\r\n",
	"broken front matter":    "---\na: [\n---\nx\n",
	"front matter never cut": "---\na: 1\n\ntext",
	"no text":                "\xff\xfe\x00a\n\n\x80\xc3\n\n# \xf0\x28\n",
	"a byte order mark":      "\ufeff# A\n\ntext\n",
	"spaces at the ends":     "a  \nb\t\n   \n  c \n",
	"tabs":                   "-\ta\n\n\tb\n\n\t\tcode\n",
	"markers of every kind":  "* a\n+ b\n- c\n\n1) d\n7. e\n\n***\n___\n- - -\n",
	"headings":               "A\n===\n\nB\n---\n\n#C\n\n## D ##\n\n####### E\n",
	"HTML":                   "<div class=x>\n\n*a*\n\n</div>\n<!-- c\nd -->\n&nbsp;&copy;\n",
	"tables":                 "|a|b\n|-|:-:|\n| 1 |\n|1|2|3|\n",
	"fences":                 "````md\n```\nx\n```\n````\n\n~~~ go title=\"a\"\nx\n",
	"links":                  "[a]: <b c> 'd'\n\n[a][] [x](<y z> \"t\") <http://a.b> [[n|m]] ![p](q)\\\n[^1]\n\n[^1]: f\n",
	"escapes":                "\\# \\* 1\\. a\\\\ `` ` `` **a*b** __c_d__\n",
	"a quote":                "> a\nlazy\n>\n>> b\n> ```\n> c\n",
}

// Reading, listing and pinning a note, and editing a line at its end, leave
// each byte that was there.
func TestAFileSurvivesByteForByte(t *testing.T) {
	const line = "A line of ours."
	for name, was := range odd {
		t.Run(name, func(t *testing.T) {
			f := opened(t)
			put(t, f.Path("n.md"), was)
			if _, err := f.Scan(t.Context()); err != nil {
				t.Fatal(err)
			}
			read, err := f.Read("n.md")
			if err != nil || string(read) != was {
				t.Fatalf("read %q, %v", read, err)
			}
			digest.Of(read)
			shown := richtext.ReadMarkdown(string(read))
			if got := shown.Markdown(); got != was {
				t.Errorf("the editor gives it back as %q", got)
			}
			if _, err := f.Write("n.md", read, []byte(shown.Markdown())); err != nil {
				t.Fatal(err)
			}
			holds(t, f, map[string]string{"n.md": was})

			pinned := string(digest.Pin([]byte(was), true))
			if !digest.Of([]byte(pinned)).Pinned && name != "broken front matter" {
				t.Errorf("%q is not pinned", pinned)
			}
			if got := string(digest.Pin([]byte(pinned), false)); got != was {
				t.Errorf("no longer pinned it is %q", got)
			}

			typed, _ := shown.InsertText(shown.End(), shown.End(), line, richtext.Style{})
			edited := typed.Markdown()
			written, err := f.Write("n.md", read, []byte(edited))
			if err != nil || !bytes.Equal(written.Was, read) {
				t.Fatalf("wrote %+v, %v", written, err)
			}
			if !strings.Contains(edited, line) {
				t.Errorf("the edit is not in %q", edited)
			}
			last := strings.Count(shown.Block(shown.Len()-1).Text(), "\n") + 3
			if d := diff.Lines(was, edited); len(d.Changes) != 1 || d.Changes[0].Old.Len() > last || d.Changes[0].Old.To < len(d.Old)-3 {
				t.Errorf("the edit of the last block of %q gives %q, which changes more", was, edited)
			}
			holds(t, f, map[string]string{"n.md": edited})
		})
	}
}
