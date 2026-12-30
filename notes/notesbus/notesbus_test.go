package notesbus_test

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/notes/notesapi"
	"github.com/stubbedev/lys/notes/notesbus"
	"github.com/stubbedev/lys/notes/notestest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

func serve(t *testing.T) (*notestest.Notes, notesapi.Client) {
	t.Helper()
	dbustest.Session(t)
	n := notestest.Serve(t, dbustest.SessionConn(t), time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC))
	return n, notesapi.NewClient(dbustest.SessionConn(t))
}

func must[T any](t *testing.T) func(T, error) T {
	t.Helper()
	return func(out T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func TestEveryQuestionIsAnsweredOverTheBus(t *testing.T) {
	n, c := serve(t)
	ctx := t.Context()
	if home := must[string](t)(c.Home(ctx)); home != n.Dir {
		t.Errorf("the notes are in %q, want %q", home, n.Dir)
	}
	must[notesapi.Token](t)(c.CreateFolder(ctx, "office"))
	must[notesapi.Token](t)(c.RenameFolder(ctx, "office", "work"))
	if _, err := c.CreateFolder(ctx, "work"); !errors.Is(err, notesapi.ErrFolderExists) {
		t.Errorf("a folder that is there is made: %v", err)
	}
	const text = "# Odd\r\n\xff #tag"
	id := must[notesapi.Created](t)(c.Create(ctx, "work", []byte(text))).ID
	if got := must[[]byte](t)(c.Read(ctx, id)); string(got) != text {
		t.Errorf("it holds %q, want it byte for byte", got)
	}
	if e := must[notesapi.Entry](t)(c.Entry(ctx, id)); e.Title != "Odd" || e.Path != filepath.Join(n.Dir, string(id)) {
		t.Errorf("its entry is %+v", e)
	}
	if l := must[[]notesapi.Entry](t)(c.List(ctx, notesapi.View{Kind: notesapi.All}, notesapi.Place{}, notesapi.MaxEntries)); len(l) != 1 || l[0].ID != id {
		t.Errorf("listed %+v", l)
	}
	if l := must[[]notesapi.Entry](t)(c.Search(ctx, "od", 10)); len(l) != 1 {
		t.Errorf("found %+v", l)
	}
	if found := must[notesapi.Found](t)(c.Find(ctx, "od", 10)); len(found.Entries) != 1 || found.Instead != "" || found.Entries[0].Path != filepath.Join(n.Dir, string(id)) {
		t.Errorf("a person finds %+v", found)
	}
	if to := must[[]notesapi.Entry](t)(c.Linked(ctx, notesapi.LinkNamed("odd"))); len(to) != 1 || to[0].ID != id {
		t.Errorf("a link leads to %+v", to)
	}
	if from := must[[]notesapi.Entry](t)(c.LinksTo(ctx, id, 10)); len(from) != 0 {
		t.Errorf("it is linked from %+v", from)
	}
	if f := must[[]notesapi.Folder](t)(c.Folders(ctx)); len(f) != 1 || f[0] != (notesapi.Folder{Path: "work", Notes: 1}) {
		t.Errorf("folders %+v", f)
	}
	if tags := must[[]notesapi.Tag](t)(c.Tags(ctx)); len(tags) != 1 || tags[0] != (notesapi.Tag{Name: "tag", Notes: 1}) {
		t.Errorf("tags %+v", tags)
	}
	if w := must[notesapi.Written](t)(c.Write(ctx, id, []byte(text), []byte("new"))); w.ID != id || string(w.Text) != "new" || w.Beside != "" {
		t.Errorf("written %+v", w)
	}
	kept := must[[]notesapi.Version](t)(c.Versions(ctx, id))
	if len(kept) != 1 || string(must[[]byte](t)(c.VersionText(ctx, id, kept[0].ID))) != text {
		t.Errorf("versions %+v", kept)
	}
	must[notesapi.Token](t)(c.Pin(ctx, []notesapi.ID{id}, true))
	if name := must[string](t)(c.Attach(ctx, id, "a b.png", []byte("png"))); name != "a%20b.png" {
		t.Errorf("a picture is kept as %q", name)
	}
	moved := must[notesapi.Moved](t)(c.Move(ctx, []notesapi.ID{id}, ""))
	if len(moved.Notes) != 1 || moved.Notes[0].From != id || moved.Notes[0].To.Folder() != "" {
		t.Errorf("moved %+v", moved)
	}
	id = moved.Notes[0].To
	back := must[notesapi.Token](t)(c.Delete(ctx, []notesapi.ID{id}))
	if _, err := c.Read(ctx, id); !errors.Is(err, notesapi.ErrNoSuchNote) {
		t.Errorf("a deleted note is read: %v", err)
	}
	must[notesapi.Token](t)(c.Undo(ctx, back))
	must[[]byte](t)(c.Read(ctx, id))
	must[notesapi.Token](t)(c.DeleteFolder(ctx, "work"))
	if _, err := c.DeleteFolder(ctx, "work"); !errors.Is(err, notesapi.ErrNoSuchFolder) {
		t.Errorf("a folder that is gone is deleted: %v", err)
	}
}

func TestChangesAreToldOverTheBus(t *testing.T) {
	n, c := serve(t)
	told := make(chan notesapi.NotesEvent, 1)
	stop, err := c.Watch(t.Context(), func(e notesapi.NotesEvent) { told <- e }, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stop() }()
	ticks, end, err := c.Changes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = end() }()
	n.Put("a.md", "a")
	if e := <-told; len(e.Notes) != 1 || e.Notes[0] != "a.md" {
		t.Errorf("told %+v", e)
	}
	<-ticks
}

func TestOneServiceAtATimeAnswers(t *testing.T) {
	n, _ := serve(t)
	if _, err := notesbus.Serve(dbustest.SessionConn(t), n.Service); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Errorf("a second service: %v, want the name taken", err)
	}
}
