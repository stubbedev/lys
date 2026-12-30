package service_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var now = time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)

// heard is what a service told.
type heard []notesapi.NotesEvent

func (h *heard) Notes(e notesapi.NotesEvent) { *h = append(*h, e) }

// said is what was told since it was last asked.
func (h *heard) said() string {
	said := fmt.Sprint(*h)
	*h = nil
	return said
}

func list(t *testing.T, n *notestest.Notes, v notesapi.View) string {
	t.Helper()
	all, err := n.List(t.Context(), v, notesapi.Place{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, len(all))
	for i, e := range all {
		if want := filepath.Join(n.Dir, string(e.ID)); e.Path != want {
			t.Errorf("%s is at %s, want %s", e.ID, e.Path, want)
		}
		ids[i] = string(e.ID)
	}
	return strings.Join(ids, " ")
}

var all = notesapi.View{Kind: notesapi.All}

func texts(t *testing.T, n *notestest.Notes, id notesapi.ID) []string {
	t.Helper()
	versions, err := n.Versions(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, v := range versions {
		text, err := n.VersionText(t.Context(), id, v.ID)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(text))
	}
	return out
}

func holds(t *testing.T, n *notestest.Notes, id notesapi.ID, want string) {
	t.Helper()
	if got, there := n.Text(id); !there || got != want {
		t.Errorf("%s holds %q (%v), want %q", id, got, there, want)
	}
}

func isGone(t *testing.T, n *notestest.Notes, id notesapi.ID) {
	t.Helper()
	if text, there := n.Text(id); there {
		t.Errorf("%s is there and holds %q", id, text)
	}
}

func write(t *testing.T, n *notestest.Notes, id notesapi.ID, from, to string) notesapi.Written {
	t.Helper()
	w, err := n.Write(t.Context(), id, []byte(from), []byte(to))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestWhatOtherProgramsDoIsSeen(t *testing.T) {
	var h heard
	n := notestest.New(t, now, &h)
	h.said()
	n.Put("a.md", "# One\n")
	if got, want := h.said(), "[{[a.md] []}]"; got != want {
		t.Errorf("a new file tells %s, want %s", got, want)
	}
	n.Put("in/b.md", "# Two\n")
	if got, want := h.said(), "[{[in/b.md] []}]"; got != want {
		t.Errorf("a file in a folder tells %s, want %s", got, want)
	}
	if err := os.Rename(filepath.Join(n.Dir, "a.md"), filepath.Join(n.Dir, "in", "c.md")); err != nil {
		t.Fatal(err)
	}
	if err := n.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, want := h.said(), "[{[a.md in/c.md] [{a.md in/c.md}]}]"; got != want {
		t.Errorf("a file moved tells %s, want %s", got, want)
	}
	if err := n.Refresh(t.Context()); err != nil || len(h) != 0 {
		t.Errorf("nothing changed and it tells %v, %v", h, err)
	}
	if folders, err := n.Folders(t.Context()); err != nil || !reflect.DeepEqual(folders, []notesapi.Folder{{Path: "in", Notes: 2}}) {
		t.Errorf("the folders are %v, %v", folders, err)
	}
	if found, err := n.Search(t.Context(), "tw", 5); err != nil || len(found) != 1 || found[0].ID != "in/b.md" {
		t.Errorf("found %v, %v", found, err)
	}
}

func TestADiskThatIsAwayTakesNothing(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "x")
	if err := os.Rename(n.Dir, n.Dir+"-away"); err != nil {
		t.Fatal(err)
	}
	if err := n.Refresh(t.Context()); err == nil {
		t.Error("a folder that is away was read")
	}
	if got := list(t, n, all); got != "a.md" {
		t.Errorf("the notes are %q", got)
	}
}

func TestVersionsAreOfSpells(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "as it was\n")
	write(t, n, "a.md", "as it was\n", "1\n")
	write(t, n, "a.md", "1\n", "2\n")
	n.Now = n.Now.Add(9 * time.Minute)
	write(t, n, "a.md", "2\n", "3\n")
	if got, want := texts(t, n, "a.md"), []string{"as it was\n"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the versions are %q, want %q", got, want)
	}
	n.Now = n.Now.Add(time.Minute)
	write(t, n, "a.md", "3\n", "4\n")
	write(t, n, "a.md", "4\n", "4\n")
	if got, want := texts(t, n, "a.md"), []string{"3\n", "as it was\n"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the versions are %q, want %q", got, want)
	}
	n.Put("a.md", "from elsewhere\n")
	if got, want := texts(t, n, "a.md"), []string{"4\n", "3\n", "as it was\n"}; !reflect.DeepEqual(got, want) {
		t.Errorf("once another program wrote over ours the versions are %q, want %q", got, want)
	}
	moved, err := n.Move(t.Context(), []notesapi.ID{"a.md"}, "")
	if err != nil || moved.Notes[0].To != "a.md" {
		t.Fatalf("%+v, %v", moved, err)
	}
	if err := os.Mkdir(filepath.Join(n.Dir, "in"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := n.Move(t.Context(), []notesapi.ID{"a.md"}, "in"); err != nil {
		t.Fatal(err)
	}
	if got := texts(t, n, "in/a.md"); len(got) != 3 {
		t.Errorf("moved, its versions are %q", got)
	}
}

func TestAnEditMadeElsewhereMeanwhile(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "THEIRS\nb\nc\n")
	if w := write(t, n, "a.md", "a\nb\nc\n", "a\nb\nours\n"); w.ID != "a.md" || w.Beside != "" || string(w.Text) != "THEIRS\nb\nours\n" {
		t.Errorf("merged it is %q", w)
	}
	w := write(t, n, "a.md", "a\nb\nc\n", "ours too\nb\nc\n")
	if w.ID != "a-1.md" || w.Beside != "a.md" || string(w.Text) != "ours too\nb\nc\n" {
		t.Errorf("both kept it is %q", w)
	}
	holds(t, n, "a.md", "THEIRS\nb\nours\n")
	holds(t, n, "a-1.md", "ours too\nb\nc\n")
	write(t, n, w.ID, "ours too\nb\nc\n", "ours still\nb\nc\n")
	holds(t, n, "a-1.md", "ours still\nb\nc\n")
}

func TestADeletedNoteIsInTheTrashAndComesBack(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	const text = "keep\r\n\xff"
	n.Put("a.md", text)
	n.Put("b.md", "b")
	token, err := n.Delete(t.Context(), []notesapi.ID{"a.md", "b.md", "a.md"})
	if err != nil {
		t.Fatal(err)
	}
	isGone(t, n, "a.md")
	if got := list(t, n, all); got != "" {
		t.Errorf("the notes are %q", got)
	}
	if got, err := os.ReadFile(filepath.Join(n.Trash, "a.md")); err != nil || string(got) != text {
		t.Errorf("the trash has %q, %v", got, err)
	}
	again, err := n.Undo(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", text)
	if got := list(t, n, all); got != "b.md a.md" {
		t.Errorf("the notes are %q", got)
	}
	if _, err := n.Undo(t.Context(), token); !errors.Is(err, notesapi.ErrNoUndo) {
		t.Errorf("undone twice: %v", err)
	}
	if _, err := n.Undo(t.Context(), again); err != nil {
		t.Fatal(err)
	}
	isGone(t, n, "a.md")
	if _, err := n.Delete(t.Context(), []notesapi.ID{"none.md"}); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note deleted: %v", err)
	}
	if token, err := n.Delete(t.Context(), nil); err != nil {
		t.Error(err)
	} else if _, err := n.Undo(t.Context(), token); err != nil {
		t.Error(err)
	}
}

func TestANoteThatIsMadeCanBeUndone(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	made, err := n.Create(t.Context(), "", []byte("# New\n"))
	if err != nil || made.ID != "20260602-100000.md" {
		t.Fatalf("%+v, %v", made, err)
	}
	if e, err := n.Entry(t.Context(), made.ID); err != nil || e.Title != "New" {
		t.Errorf("it is %+v, %v", e, err)
	}
	again, err := n.Undo(t.Context(), made.Undo)
	if err != nil {
		t.Fatal(err)
	}
	isGone(t, n, made.ID)
	if _, err := n.Undo(t.Context(), again); err != nil {
		t.Fatal(err)
	}
	holds(t, n, made.ID, "# New\n")
}

func TestALinkFindsANoteThatWasMoved(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("work/plan.md", "# Plan\n")
	n.Put("a.md", "[p](work/plan.md)\n")
	if _, err := n.Move(t.Context(), []notesapi.ID{"work/plan.md"}, ""); err != nil {
		t.Fatal(err)
	}
	to, err := n.Linked(t.Context(), notesapi.LinkTo("work/plan.md"))
	if err != nil || len(to) != 1 || to[0].ID != "plan.md" || to[0].Path == "" {
		t.Errorf("the link leads to %+v, %v", to, err)
	}
	if from, err := n.LinksTo(t.Context(), "plan.md", notesapi.MaxEntries); err != nil || len(from) != 1 || from[0].ID != "a.md" {
		t.Errorf("it is linked from %+v, %v", from, err)
	}
}

func TestPinPinsAllOrNone(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	pinned := notesapi.View{Kind: notesapi.Pinned}
	n.Put("a.md", "a\r\n")
	n.Put("b.md", "---\npinned: true\n---\nb")
	token, err := n.Pin(t.Context(), []notesapi.ID{"a.md", "b.md"}, true)
	if err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "---\r\npinned: true\r\n---\r\na\r\n")
	holds(t, n, "b.md", "---\npinned: true\n---\nb")
	if got := list(t, n, pinned); got != "a.md b.md" {
		t.Errorf("pinned are %q", got)
	}
	if _, err := n.Undo(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "a\r\n")
	if got := list(t, n, pinned); got != "b.md" {
		t.Errorf("pinned are %q", got)
	}
	if _, err := n.Pin(t.Context(), []notesapi.ID{"a.md", "none.md"}, true); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note pinned: %v", err)
	}
	holds(t, n, "a.md", "a\r\n")
}

func TestAnIconIsGivenAndTakenBack(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "---\npinned: true\n---\na\n")
	icon := func() string {
		t.Helper()
		e, err := n.Entry(t.Context(), "a.md")
		if err != nil {
			t.Fatal(err)
		}
		return e.Icon
	}
	token, err := n.SetIcon(t.Context(), "a.md", "rocket")
	if err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "---\nicon: \"rocket\"\npinned: true\n---\na\n")
	if got := icon(); got != "rocket" {
		t.Errorf("the icon is %q", got)
	}
	if token, err = n.Undo(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "---\npinned: true\n---\na\n")
	if _, err := n.Undo(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	if got := icon(); got != "rocket" {
		t.Errorf("done again the icon is %q", got)
	}
	if _, err := n.SetIcon(t.Context(), "none.md", "rocket"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note has one: %v", err)
	}
}

func TestMoveMovesAllOrNone(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "a")
	n.Put("in/a.md", "other")
	if _, err := n.Move(t.Context(), []notesapi.ID{"a.md", "none.md"}, "in"); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("no note moved: %v", err)
	}
	holds(t, n, "a.md", "a")
	moved, err := n.Move(t.Context(), []notesapi.ID{"a.md"}, "in")
	if err != nil || !reflect.DeepEqual(moved.Notes, []notesapi.Renamed{{From: "a.md", To: "in/a-1.md"}}) {
		t.Fatalf("%+v, %v", moved, err)
	}
	if _, err := n.Undo(t.Context(), moved.Undo); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "a")
	holds(t, n, "in/a.md", "other")
}

func TestTakingNotesOverAndLookingAtThemWritesNoneOfThem(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	was := map[notesapi.ID]string{"20250102-030405.md": "call the bank\n", "20250102-030405-1.md": "# Odd\r\n\xff *  x", "mine/todo.markdown": ""}
	old := time.Date(2025, 1, 2, 3, 4, 5, 6, time.UTC)
	for id, text := range was {
		n.Put(id, text)
		if err := os.Chtimes(filepath.Join(n.Dir, string(id)), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := n.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	found, err := n.Search(t.Context(), "bank", 10)
	if err != nil || len(found) != 1 || found[0].Modified != old.UnixNano() {
		t.Errorf("found %+v, %v", found, err)
	}
	for id, text := range was {
		if _, err := n.Read(t.Context(), id); err != nil {
			t.Error(err)
		}
		if _, err := n.Versions(t.Context(), id); err != nil {
			t.Error(err)
		}
		holds(t, n, id, text)
		info, err := os.Stat(filepath.Join(n.Dir, string(id)))
		if err != nil || !info.ModTime().Equal(old) {
			t.Errorf("%s was written: %v, %v", id, info, err)
		}
	}
}

func folders(t *testing.T, n *notestest.Notes) string {
	t.Helper()
	all, err := n.Folders(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(all)
}

func TestAFolderIsMadeRenamedAndDeletedWithItsNotes(t *testing.T) {
	var h heard
	n := notestest.New(t, now, &h)
	made, err := n.CreateFolder(t.Context(), "work")
	if err != nil {
		t.Fatal(err)
	}
	if got := folders(t, n); got != "[{work 0}]" {
		t.Errorf("the folders are %s", got)
	}
	n.Put("work/a.md", "one\n")
	n.Put("work/in/b.md", "two\n")
	write(t, n, "work/a.md", "one\n", "three\n")
	h.said()
	renamed, err := n.RenameFolder(t.Context(), "work", "office")
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 1 || len(h[0].Moved) != 2 {
		t.Errorf("a folder renamed tells %v", h)
	}
	if got := folders(t, n); got != "[{office 1} {office/in 1}]" {
		t.Errorf("the folders are %s", got)
	}
	if got := texts(t, n, "office/a.md"); !slices.Equal(got, []string{"one\n"}) {
		t.Errorf("its versions are %q", got)
	}
	if _, err := n.Undo(t.Context(), renamed); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "work/a.md", "three\n")
	deleted, err := n.DeleteFolder(t.Context(), "work")
	if err != nil {
		t.Fatal(err)
	}
	if got := folders(t, n) + list(t, n, all); got != "[]" {
		t.Errorf("a folder deleted leaves %s", got)
	}
	if got, err := os.ReadFile(filepath.Join(n.Trash, "work", "in", "b.md")); err != nil || string(got) != "two\n" {
		t.Errorf("the trash has %q, %v", got, err)
	}
	if _, err := n.Undo(t.Context(), deleted); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "work/in/b.md", "two\n")
	back, err := n.Undo(t.Context(), made)
	if err != nil {
		t.Fatal(err)
	}
	if got := folders(t, n); got != "[]" {
		t.Errorf("a folder not made leaves %s", got)
	}
	if _, err := n.Undo(t.Context(), back); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "work/a.md", "three\n")
}

func TestFoldersThatCannotBeAreRefused(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("work/a.md", "a")
	if _, err := n.CreateFolder(t.Context(), "work"); !errors.Is(err, notesapi.ErrFolderExists) {
		t.Errorf("made twice: %v", err)
	}
	if _, err := n.RenameFolder(t.Context(), "work", "work/in"); !errors.Is(err, notesapi.ErrFolderInItself) {
		t.Errorf("moved into itself: %v", err)
	}
	for _, name := range []string{"", "gone", "..", "work/a.md"} {
		if _, err := n.DeleteFolder(t.Context(), name); !errors.Is(err, notesapi.ErrNoSuchFolder) {
			t.Errorf("deleted %q: %v", name, err)
		}
	}
	holds(t, n, "work/a.md", "a")
}

func TestAnEditOfANoteThatWasMovedMeanwhileIsMadeWhereItIs(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("work/a.md", "one\n")
	for _, m := range [][2]string{{"work", "office"}, {"office", "home"}} {
		if _, err := n.RenameFolder(t.Context(), m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	if w := write(t, n, "work/a.md", "one\n", "two\n"); w.ID != "home/a.md" || w.Beside != "" {
		t.Errorf("written to %+v", w)
	}
	isGone(t, n, "work/a.md")
	holds(t, n, "home/a.md", "two\n")
	n.Put("work/a.md", "new\n")
	write(t, n, "work/a.md", "new\n", "newer\n")
	holds(t, n, "work/a.md", "newer\n")
	holds(t, n, "home/a.md", "two\n")
}

func TestAVersionTellsSinceWhenItWas(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "one\n")
	since := now.Add(-30 * time.Hour)
	if err := os.Chtimes(filepath.Join(n.Dir, "a.md"), since, since); err != nil {
		t.Fatal(err)
	}
	write(t, n, "a.md", "one\n", "two\n")
	wrote := n.Now
	n.Now = n.Now.Add(time.Hour)
	n.Put("a.md", "from elsewhere\n")
	got, err := n.Versions(t.Context(), "a.md")
	if err != nil || len(got) != 2 {
		t.Fatalf("%+v, %v", got, err)
	}
	for i, want := range []time.Time{wrote, since} {
		if at := time.Unix(0, got[i].Written); !at.Equal(want) {
			t.Errorf("version %d is of %v, want %v", i, at, want)
		}
	}
}

func TestAVersionIsRestoredAndThatUndone(t *testing.T) {
	n := notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "one\n")
	write(t, n, "a.md", "one\n", "two\n")
	was, err := n.Versions(t.Context(), "a.md")
	if err != nil || len(was) != 1 {
		t.Fatalf("%v, %v", was, err)
	}
	token, err := n.Restore(t.Context(), "a.md", was[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "one\n")
	if got, want := texts(t, n, "a.md"), []string{"two\n", "one\n"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the versions are %q, want %q", got, want)
	}
	if token, err = n.Undo(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "two\n")
	if _, err := n.Undo(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	holds(t, n, "a.md", "one\n")
	if _, err := n.Restore(t.Context(), "a.md", 99); !errors.Is(err, notesapi.ErrNoSuchVersion) {
		t.Errorf("a version that is not there: %v", err)
	}
	if _, err := n.Restore(t.Context(), "gone.md", was[0].ID); err == nil {
		t.Error("a note that is not there was restored")
	}
	holds(t, n, "a.md", "one\n")
}

func chosen(folder string) func() string { return func() string { return folder } }

func another(t *testing.T, files ...string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("# "+f+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTheNotesMoveToAnotherFolder(t *testing.T) {
	var h heard
	n := notestest.New(t, now, &h)
	n.Put("a.md", "# One\n")
	n.Put("in/b.md", "# Two\n")
	write(t, n, "a.md", "# One\n", "# Once\n")
	to := another(t, "c.md")
	h.said()
	at, err := n.MoveHome(t.Context(), to)
	if err != nil || at != to || n.Home() != to || n.Chosen != to {
		t.Fatalf("moved to %q, at %q and %q chosen: %v", at, n.Home(), n.Chosen, err)
	}
	if len(h) != 1 {
		t.Errorf("a move told %s", h.said())
	}
	n.Dir = to
	if got := strings.Fields(list(t, n, all)); len(got) != 3 {
		t.Errorf("there are %q", got)
	}
	if got := texts(t, n, "a.md"); !slices.Equal(got, []string{"# One\n"}) {
		t.Errorf("the versions are %q", got)
	}
	holds(t, n, "a.md", "# Once\n")
}

func TestAnotherFolderLeavesTheNotesThereWere(t *testing.T) {
	var h heard
	n := notestest.New(t, now, &h)
	n.Put("a.md", "# One\n")
	write(t, n, "a.md", "# One\n", "# Once\n")
	undo, err := n.Pin(t.Context(), []notesapi.ID{"a.md"}, true)
	if err != nil {
		t.Fatal(err)
	}
	was, _ := n.Text("a.md")
	to := another(t, "a.md", "c.md")
	h.said()
	if err := n.Use(t.Context(), chosen(to)); err != nil {
		t.Fatal(err)
	}
	if len(h) != 1 {
		t.Errorf("another folder told %s", h.said())
	}
	if _, err := n.Undo(t.Context(), undo); !errors.Is(err, notesapi.ErrNoUndo) {
		t.Errorf("a change in the other folder is undone: %v", err)
	}
	holds(t, n, "a.md", was)
	usual := n.Dir
	n.Dir = to
	holds(t, n, "a.md", "# a.md\n")
	if w := write(t, n, "a.md", was, was+"late\n"); w.ID != "a.md" || w.Beside != "" {
		t.Errorf("an edit that was begun before is %+v", w)
	}
	holds(t, n, "a.md", "# a.md\n")
	if late, err := os.ReadFile(filepath.Join(usual, "a.md")); err != nil || string(late) != was+"late\n" {
		t.Errorf("the note that was edited holds %q, %v", late, err)
	}
	if got := texts(t, n, "a.md"); len(got) != 0 {
		t.Errorf("a note has the versions of another: %q", got)
	}
	h.said()
	if err := n.Use(t.Context(), chosen(to)); err != nil || len(h) != 0 {
		t.Errorf("the same folder told %s, %v", h.said(), err)
	}
	if err := n.Use(t.Context(), chosen(filepath.Join(to, "gone"))); err == nil || n.Home() != to {
		t.Errorf("a folder that is not there is used: %v", err)
	}
	if err := n.Use(t.Context(), chosen("")); err != nil || n.Home() != usual {
		t.Fatalf("back in %s: %v", n.Home(), err)
	}
	n.Dir = usual
	if got := texts(t, n, "a.md"); len(got) != 1 {
		t.Errorf("back, the versions are %q", got)
	}
}

// moving is a service with notes, versions, a pin and a deleted note, and the
// folder that they are to move to.
func moving(t *testing.T) (n *notestest.Notes, to string, deleted notesapi.Token) {
	t.Helper()
	n = notestest.New(t, now, notestest.Silent{})
	n.Put("a.md", "# One\n[two](in/b.md) [[Two]]\n")
	n.Put("in/b.md", "# Two\n")
	n.Put("in/gone.md", "# Gone\n")
	write(t, n, "in/b.md", "# Two\n", "# Two\nmore\n")
	if _, err := n.Pin(t.Context(), []notesapi.ID{"in/b.md"}, true); err != nil {
		t.Fatal(err)
	}
	deleted, err := n.Delete(t.Context(), []notesapi.ID{"in/gone.md"})
	if err != nil {
		t.Fatal(err)
	}
	return n, another(t), deleted
}

// tree is what is in the files under a folder, by their paths.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(at string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(root, at)
		if err != nil {
			return err
		}
		text, err := os.ReadFile(at)
		out[name] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// ofAnotherDisk has the folders of n be on disks of their own, with room for so
// many bytes.
func ofAnotherDisk(n *notestest.Notes, room uint64) {
	n.Disk.One = func(string, string) (bool, error) { return false, nil }
	n.Disk.Link = func(string, string) error { return syscall.EXDEV }
	n.Disk.Room = func(string) (uint64, error) { return room, nil }
}

func TestAllThatIsKeptOfNotesMovesAlong(t *testing.T) {
	for name, prepare := range map[string]func(*notestest.Notes){
		"on one disk":     func(*notestest.Notes) {},
		"to another disk": func(n *notestest.Notes) { ofAnotherDisk(n, 1<<20) },
	} {
		t.Run(name, func(t *testing.T) {
			n, to, deleted := moving(t)
			prepare(n)
			from := n.Dir
			if _, err := n.MoveHome(t.Context(), to); err != nil {
				t.Fatal(err)
			}
			if left := tree(t, from); len(left) != 0 {
				t.Errorf("%q stayed", left)
			}
			n.Dir = to
			if got := list(t, n, notesapi.View{Kind: notesapi.Pinned}); got != "in/b.md" {
				t.Errorf("%q is pinned", got)
			}
			if got := texts(t, n, "in/b.md"); len(got) != 1 || got[0] != "# Two\n" {
				t.Errorf("the versions are %q", got)
			}
			if links, err := n.LinksTo(t.Context(), "in/b.md", 10); err != nil || len(links) != 1 || links[0].ID != "a.md" {
				t.Errorf("%+v links to the note, %v", links, err)
			}
			again, err := n.Undo(t.Context(), deleted)
			if err != nil {
				t.Fatal(err)
			}
			holds(t, n, "in/gone.md", "# Gone\n")
			if _, err := n.Undo(t.Context(), again); err != nil {
				t.Fatal(err)
			}
			isGone(t, n, "in/gone.md")
			if left := tree(t, from); len(left) != 0 {
				t.Errorf("%q is in the folder that was left", left)
			}
		})
	}
}

func TestAnEditDuringAMoveIsWrittenWhereTheNotesAreThen(t *testing.T) {
	n, to, _ := moving(t)
	from, link := n.Dir, n.Disk.Link
	was, _ := n.Text("a.md")
	wrote := make(chan error, 1)
	var once sync.Once
	n.Disk.Link = func(old, name string) error {
		once.Do(func() {
			go func() {
				_, err := n.Write(t.Context(), "a.md", []byte(was), []byte(was+"typed\n"))
				wrote <- err
			}()
		})
		return link(old, name)
	}
	if _, err := n.MoveHome(t.Context(), to); err != nil {
		t.Fatal(err)
	}
	if err := <-wrote; err != nil {
		t.Fatal(err)
	}
	n.Dir = to
	holds(t, n, "a.md", was+"typed\n")
	if left := tree(t, from); len(left) != 0 {
		t.Errorf("%q is in the folder that was left", left)
	}
}

func TestAMoveThatIsRefusedLeavesAllAsItWas(t *testing.T) {
	inside := func(t *testing.T, n *notestest.Notes) string {
		t.Helper()
		dir := filepath.Join(n.Dir, "in")
		return dir
	}
	for name, tt := range map[string]struct {
		to   func(t *testing.T, n *notestest.Notes) string
		want error
	}{
		"into itself":          {inside, notesapi.ErrFolderInItself},
		"to the one around it": {func(_ *testing.T, n *notestest.Notes) string { return filepath.Dir(n.Dir) }, notesapi.ErrFolderInItself},
		"to a file of the name": {func(t *testing.T, _ *notestest.Notes) string {
			t.Helper()
			return another(t, "a.md")
		}, notesapi.ErrFilesThere},
		"where nothing can be written": {func(t *testing.T, _ *notestest.Notes) string {
			t.Helper()
			if os.Geteuid() == 0 {
				t.Skip("root writes everywhere")
			}
			dir := another(t)
			if err := os.Chmod(dir, 0o500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
			return dir
		}, notesapi.ErrNotWritable},
		"without room": {func(t *testing.T, n *notestest.Notes) string {
			t.Helper()
			ofAnotherDisk(n, 3)
			return another(t)
		}, notesapi.ErrNoRoom},
		"on a disk that fills up": {func(t *testing.T, n *notestest.Notes) string {
			t.Helper()
			n.Disk.Place = func(string, string) error { return syscall.ENOSPC }
			return another(t)
		}, notesapi.ErrNoRoom},
		"to a name taken meanwhile": {func(t *testing.T, n *notestest.Notes) string {
			t.Helper()
			place := n.Disk.Place
			n.Disk.Place = func(old, name string) error {
				if filepath.Base(name) == "in" {
					return fs.ErrExist
				}
				return place(old, name)
			}
			return another(t)
		}, notesapi.ErrFilesThere},
		"to a choice that is not kept": {func(t *testing.T, n *notestest.Notes) string {
			t.Helper()
			n.KeepErr = errors.New("read-only file system")
			return another(t)
		}, notesapi.ErrNotKept},
	} {
		t.Run(name, func(t *testing.T) {
			n, _, deleted := moving(t)
			to := tt.to(t, n)
			before, there := tree(t, n.Dir), tree(t, to)
			if _, err := n.MoveHome(t.Context(), to); !errors.Is(err, tt.want) {
				t.Fatalf("it says %v, want %v", err, tt.want)
			}
			if got := tree(t, n.Dir); !maps.Equal(got, before) {
				t.Errorf("the notes are %q, want %q", got, before)
			}
			if got := tree(t, to); !maps.Equal(got, there) {
				t.Errorf("the other folder has %q, want %q", got, there)
			}
			if n.Chosen != "" || n.Home() != n.Dir {
				t.Errorf("%q is chosen and the notes are in %s", n.Chosen, n.Home())
			}
			if _, err := n.Undo(t.Context(), deleted); err != nil {
				t.Errorf("a deleted note does not come back: %v", err)
			}
		})
	}
}

// errCut is what a test has a service end by, as a power cut does.
var errCut = errors.New("the power is cut")

func TestAMoveThatIsCutOffLeavesTheNotesWholeInOneFolder(t *testing.T) {
	type steps struct{ link, place, keep, follow int }
	for name, at := range map[string]steps{
		"as the first file is copied": {link: 1},
		"as the last file is copied":  {link: 2},
		"before any is in its place":  {place: 1},
		"between two places":          {place: 2},
		"before the choice is kept":   {keep: 1},
		"right after the choice":      {follow: 1},
	} {
		t.Run(name, func(t *testing.T) {
			n, to, _ := moving(t)
			from, notes, was := n.Dir, tree(t, n.Dir), n.Disk
			falls := func(left *int) {
				if *left--; *left == 0 {
					panic(errCut)
				}
			}
			n.Disk.Link = func(old, name string) error { falls(&at.link); return was.Link(old, name) }
			n.Disk.Place = func(old, name string) error { falls(&at.place); return was.Place(old, name) }
			n.Keeping = func() { falls(&at.keep) }
			n.Following = func() { falls(&at.follow) }
			func() {
				defer func() {
					if err, _ := recover().(error); !errors.Is(err, errCut) {
						t.Fatal("the move was not cut off")
					}
				}()
				_, err := n.MoveHome(t.Context(), to)
				t.Errorf("moved: %v", err)
			}()
			n.Disk, n.Keeping, n.Following = was, func() {}, func() {}
			whole := from
			if n.Chosen != "" {
				whole = to
			}
			if got := tree(t, whole); !contains(got, notes) {
				t.Errorf("%s has %q, want all of %q", whole, got, notes)
			}
			n.Restart()
			if n.Home() != whole {
				t.Fatalf("the notes are in %s, want %s", n.Home(), whole)
			}
			if whole == from {
				if _, err := n.MoveHome(t.Context(), to); err != nil {
					t.Fatalf("the second try: %v", err)
				}
			}
			if got := tree(t, to); !maps.Equal(got, notes) {
				t.Errorf("moved, there is %q, want %q", got, notes)
			}
			if left := tree(t, from); len(left) != 0 {
				t.Errorf("%q stayed", left)
			}
			n.Dir = to
			if got := texts(t, n, "in/b.md"); len(got) != 1 {
				t.Errorf("the versions are %q", got)
			}
		})
	}
}

func contains(all, some map[string]string) bool {
	for name, text := range some {
		if got, there := all[name]; !there || got != text {
			return false
		}
	}
	return true
}

func TestAFileThatChangesAsTheNotesMoveIsNotLost(t *testing.T) {
	n, to, _ := moving(t)
	from := n.Dir
	n.Following = func() {
		if err := os.WriteFile(filepath.Join(from, "a.md"), []byte("from elsewhere"), 0o600); err != nil {
			t.Error(err)
		}
	}
	ofAnotherDisk(n, 1<<20)
	if _, err := n.MoveHome(t.Context(), to); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, from); !maps.Equal(got, map[string]string{"a.md": "from elsewhere"}) {
		t.Errorf("%q stayed", got)
	}
}

func TestAnEditCostsTheSameWhateverElseThereIs(t *testing.T) {
	const others = 400
	cost := func(files int) float64 {
		n := notestest.New(t, now, notestest.Silent{})
		n.Put("a.md", "0")
		for i := range files {
			if err := os.WriteFile(filepath.Join(n.Dir, fmt.Sprintf("n%d.md", i)), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := n.Refresh(t.Context()); err != nil {
			t.Fatal(err)
		}
		at := 0
		allocs := testbuild.AllocsPerRun(10, func() {
			write(t, n, "a.md", strconv.Itoa(at), strconv.Itoa(at+1))
			at++
		})
		if found, err := n.Search(t.Context(), strconv.Itoa(at), 5); err != nil || len(found) != 1 {
			t.Errorf("after %d edits the last is found as %v, %v", at, found, err)
		}
		return allocs
	}
	alone, among := cost(0), cost(others)
	if among > alone+others/2 {
		t.Errorf("an edit takes %v allocations alone and %v among %d notes", alone, among, others)
	}
}
