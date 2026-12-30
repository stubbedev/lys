package note

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notestest"
)

func TestMain(m *testing.M) {
	time.Local = time.UTC
	testhome.Run(m)
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// serve is a service with one note, on the session bus of the test.
func serve(t *testing.T) (*notestest.Notes, *dial.Connections) {
	t.Helper()
	dbustest.Session(t)
	n := notestest.Serve(t, dbustest.SessionConn(t), time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC))
	n.Put("bread.md", "# Bread\n\nflour #food\n")
	c := dial.New()
	t.Cleanup(func() { _ = c.Close() })
	return n, c
}

func TestCommands(t *testing.T) {
	n, c := serve(t)
	n.Put("work/other.md", "Meeting\n")
	const failed = "lysctl note "
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
	}{
		{[]string{"read", "bread.md"}, clitest.Outcome{Out: "# Bread\n\nflour #food\n"}},
		{[]string{"read", "BREAD"}, clitest.Outcome{Out: "# Bread\n\nflour #food\n"}},
		{[]string{"read", "flour"}, clitest.Outcome{Status: 1, Err: failed + "read: the notes service: no note is called \"flour\"\n"}},
		{[]string{"search", "butter"}, clitest.Outcome{Err: "No note has these words.\n"}},
		{[]string{"versions", "bread.md"}, clitest.Outcome{Err: "Nothing was kept of the note yet.\n"}},
		{[]string{"write", "bread", "--text", "# Bread\n"}, clitest.Outcome{Out: "Bread\tbread.md\n"}},
		{[]string{"read", "bread", "--version", "1"}, clitest.Outcome{Out: "# Bread\n\nflour #food\n"}},
		{[]string{"versions", "bread"}, clitest.Outcome{Out: "1\t2026-03-04 12:00\t21 B\n"}},
		{[]string{"restore", "bread", "1"}, clitest.Outcome{Out: "Bread\tbread.md\n"}},
		{[]string{"read", "bread"}, clitest.Outcome{Out: "# Bread\n\nflour #food\n"}},
		{[]string{"restore", "bread", "99"}, clitest.Outcome{Status: 1, Err: failed + "restore: the notes service: restore a version of a note: read version 99 of bread.md: no such version\n"}},
		{[]string{"list", "--folder", "gone"}, clitest.Outcome{Err: "There are no notes.\n"}},
		{[]string{"list", "--folder", "work", "--pinned"}, clitest.Outcome{Status: 2, Err: failed + "list: ask for one of a folder, a tag and the pinned notes\nRun 'lysctl note list --help' for how to use it.\n"}},
		{[]string{"move", "bread", "work"}, clitest.Outcome{Out: "Bread\twork/bread.md\n"}},
		{[]string{"move", "bread"}, clitest.Outcome{Out: "Bread\tbread.md\n"}},
		{[]string{"pin", "bread"}, clitest.Outcome{Out: "Bread\tbread.md\n"}},
		{[]string{"unpin", "bread"}, clitest.Outcome{Out: "Bread\tbread.md\n"}},
		{[]string{"read", "bread"}, clitest.Outcome{Out: "# Bread\n\nflour #food\n"}},
		{[]string{"folders"}, clitest.Outcome{Out: "work\t1\n"}},
		{[]string{"create-folder", "home"}, clitest.Outcome{Out: "home\n"}},
		{[]string{"create-folder", "home"}, clitest.Outcome{Status: 1, Err: failed + "create-folder: the notes service: make a folder: make the folder \"home\": there is one of that name already\n"}},
		{[]string{"create-folder", ".git"}, clitest.Outcome{Status: 1, Err: failed + "create-folder: the notes service: make a folder: make the folder \".git\": a name that starts with a dot is of a hidden folder\n"}},
		{[]string{"rename-folder", "work", "home/office"}, clitest.Outcome{Out: "home/office\n"}},
		{[]string{"read", "home/office/other.md"}, clitest.Outcome{Out: "Meeting\n"}},
		{[]string{"delete-folder", "home"}, clitest.Outcome{Out: "home\n"}},
		{[]string{"delete-folder", "home"}, clitest.Outcome{Status: 1, Err: failed + "delete-folder: the notes service: no such folder\n"}},
		{[]string{"folders"}, clitest.Outcome{Err: "There are no folders.\n"}},
		{[]string{"delete", "bread"}, clitest.Outcome{Out: "Bread\tbread.md\n"}},
		{[]string{"delete", "bread"}, clitest.Outcome{Status: 1, Err: failed + "delete: the notes service: no note is called \"bread\"\n"}},
	} {
		if got := clitest.Run(Noun(c), append([]string{"note"}, tc.args...)...); got != tc.want {
			t.Errorf("%s: got %+v\nwant %+v", tc.args, got, tc.want)
		}
	}
}

func TestListsShowWhatIsAskedFor(t *testing.T) {
	n, c := serve(t)
	n.Put("work/other.md", "---\npinned: true\n---\nMeeting\n")
	for args, want := range map[string][]string{
		"list": {"bread.md", "work/other.md"}, "list --folder work": {"work/other.md"}, "list --tag food": {"bread.md"},
		"list --pinned": {"work/other.md"}, "search flo": {"bread.md"}, "search meeting": {"work/other.md"},
	} {
		out := clitest.Run(Noun(c), append([]string{"note"}, strings.Fields(args)...)...)
		var got []string
		for _, id := range []string{"bread.md", "work/other.md"} {
			if strings.Contains(out.Out, id) {
				got = append(got, id)
			}
		}
		if out.Status != 0 || !slices.Equal(got, want) {
			t.Errorf("%s: %+v, want %q", args, out, want)
		}
	}
}

func TestANoteAddedIsInItsFolder(t *testing.T) {
	n, c := serve(t)
	if got := clitest.Run(Noun(c), "note", "create", "x", "--folder", "work"); got.Status != 1 || !strings.Contains(got.Err, "no such folder") {
		t.Errorf("added to a folder that is not there: %+v", got)
	}
	n.Put("work/other.md", "other")
	got := clitest.Run(Noun(c), "note", "create", "# Call Ana", "--folder", "work")
	title, id, _ := strings.Cut(strings.TrimSpace(got.Out), "\t")
	if got.Status != 0 || title != "Call Ana" || !strings.HasPrefix(id, "work/") {
		t.Fatalf("added %+v", got)
	}
	entries, err := onNotes1(c).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	note, err := find(t.Context(), entries, "call ana")
	if err != nil {
		t.Fatal(err)
	}
	if text, _ := n.Text(note.id()); text != "# Call Ana" {
		t.Errorf("the note holds %q", text)
	}
}

func TestNotesAreOpenedInTheirWindow(t *testing.T) {
	n, c := serve(t)
	w := notestest.ServeWindow(t, dbustest.SessionConn(t), n)
	opened := clitest.Outcome{Out: "opened in the Notes window\n"}
	for _, args := range []string{"open bread", "open bread --small", "compose", "compose --small"} {
		if got := clitest.Run(Noun(c), append([]string{"note"}, strings.Fields(args)...)...); got != opened {
			t.Errorf("%s: %+v", args, got)
		}
	}
	if got := clitest.Run(Noun(c), "note", "open", "gone"); got.Status != 1 {
		t.Errorf("a note that is not there: %+v", got)
	}
	if got, want := w.Asked(), []string{"open bread.md ", "open small bread.md ", "write ", "write small "}; !slices.Equal(got, want) {
		t.Errorf("the window was asked %q, want %q", got, want)
	}
}

func TestNotesOfOneTitleAreToldApartByTheirPaths(t *testing.T) {
	n, c := serve(t)
	n.Put("work/bread.md", "Bread\n")
	if got := clitest.Run(Noun(c), "note", "delete", "bread"); got.Status != 1 || !strings.Contains(got.Err, "by its path") {
		t.Errorf("delete: %+v", got)
	}
	if got := clitest.Run(Noun(c), "note", "delete", "work/bread.md"); got.Status != 0 {
		t.Errorf("delete by path: %+v", got)
	}
	if _, there := n.Text("bread.md"); !there {
		t.Error("the other note is gone")
	}
}

func TestTheNotesAreFollowed(t *testing.T) {
	n, c := serve(t)
	k, err := onNotes1(c).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var seen []int
	for notes, err := range follow(t.Context(), k) {
		if err != nil {
			t.Fatal(err)
		}
		if seen = append(seen, len(notes)); len(seen) == 2 {
			break
		}
		n.Put("milk.md", "milk")
	}
	if !slices.Equal(seen, []int{1, 2}) {
		t.Errorf("followed lists of %v notes", seen)
	}
}

func TestNotesPastTheLimitsAreNotThere(t *testing.T) {
	n, c := serve(t)
	n.Put("private/diary.md", "secret bread\n")
	k, err := onNotes1(c).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	l := limited{keeper: k, limits: func(_ op.Scope, path string) bool { return !strings.Contains(path, "private") }}
	found, err := l.Search(t.Context(), "bread", most)
	if err != nil || len(found) != 1 || found[0].ID != "bread.md" {
		t.Errorf("found %+v, %v", found, err)
	}
	if _, err := find(t.Context(), l, "private/diary.md"); err == nil {
		t.Error("a note past the limits is found by its path")
	}
	if _, err := find(t.Context(), l, "bread.md"); err != nil {
		t.Errorf("a note within the limits: %v", err)
	}
	if _, err := l.Create(t.Context(), "private", []byte("x")); err == nil {
		t.Error("a note was made past the limits")
	}
	if _, err := l.Move(t.Context(), []notesapi.ID{"bread.md"}, "private"); err == nil {
		t.Error("a note was moved past the limits")
	}
	if folders, err := l.Folders(t.Context()); err != nil || len(folders) != 0 {
		t.Errorf("the folders are %+v, %v", folders, err)
	}
	if _, err := l.CreateFolder(t.Context(), "private/more"); err == nil {
		t.Error("a folder was made past the limits")
	}
	if _, err := l.RenameFolder(t.Context(), "private", "public"); err == nil {
		t.Error("a folder past the limits was renamed")
	}
	if _, err := l.DeleteFolder(t.Context(), "private"); err == nil {
		t.Error("a folder past the limits was deleted")
	}
	if _, err := l.Create(t.Context(), "", []byte("x")); err != nil {
		t.Errorf("a note within the limits is not made: %v", err)
	}
}
