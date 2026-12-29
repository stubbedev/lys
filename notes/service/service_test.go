package service_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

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
