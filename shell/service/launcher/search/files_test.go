package search

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/fileindex/fileindextest"
)

// fakeIndex is a file index whose snapshots the test publishes.
type fakeIndex struct {
	mu    sync.Mutex
	snap  *fileindex.Snapshot
	ticks feed.Tick
	// mute moves the snapshot without ticking, as an index whose tick
	// its follower has not read yet has.
	mute bool
}

func newFakeIndex(s *fileindex.Snapshot) *fakeIndex { return &fakeIndex{snap: s} }

func (f *fakeIndex) Snapshot() *fileindex.Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *fakeIndex) Changes() (<-chan struct{}, func()) { return f.ticks.Subscribe() }

func (f *fakeIndex) publish(s *fileindex.Snapshot) {
	f.mu.Lock()
	f.snap = s
	muted := f.mute
	f.mu.Unlock()
	if !muted {
		feed.Notify(&f.ticks)
	}
}

func indexed(folder, name string, dir bool) fileindex.File {
	return fileindex.File{Folder: folder, Name: name, Dir: dir}
}

func entryTitles(entries []Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Title
	}
	return out
}

func TestFilesRowsAreTheRecentThenTheIndexedOnce(t *testing.T) {
	home := "/home/x"
	snap := &fileindex.Snapshot{Ready: true, Recent: []string{home + "/notes/plan.md"}, Folders: fileindextest.Folders(
		indexed(home+"/notes", "plan.md", false),
		indexed(home+"/notes", "drafts", true),
		indexed("/srv", "data.csv", false),
		indexed("/", "top.txt", false),
	)}
	files := NewFiles(Env{}, FilesConfig{Index: newFakeIndex(snap), Home: home})
	rows := foundEntries(files.Search(asking("", flatRowCap)))
	if got, want := entryTitles(rows), []string{"plan.md", "drafts", "data.csv", "top.txt"}; !slices.Equal(got, want) {
		t.Fatalf("rows %v, want %v: the recent file once, first", got, want)
	}
	for i, want := range []struct{ id, subtitle string }{{home + "/notes/plan.md", "~/notes"}, {home + "/notes/drafts", "~/notes"}, {"/srv/data.csv", "/srv"}, {"/top.txt", "/"}} {
		if r := rows[i]; r.ID != want.id || r.Subtitle != want.subtitle {
			t.Errorf("row %d = %q in %q, want %q in %q", i, r.ID, r.Subtitle, want.id, want.subtitle)
		}
		if found, ok := files.Find(want.id); !ok || found.Entry.ID != want.id || found.Entry.Subtitle != want.subtitle {
			t.Errorf("finding %q gave %q in %q (found %v)", want.id, found.Entry.ID, found.Entry.Subtitle, ok)
		}
	}
	for _, id := range []string{home + "/notes/gone.md", home + "/notes", "plan.md", "", "/"} {
		if found, ok := files.Find(id); ok {
			t.Errorf("finding %q gave %q", id, found.Entry.ID)
		}
	}
	if rows[1].Completion != "~/notes/drafts/" || rows[2].Completion != "" {
		t.Errorf("completions %q and %q: only a folder completes", rows[1].Completion, rows[2].Completion)
	}
}

func foundEntries(found []Found) []Entry {
	out := make([]Entry, len(found))
	for i, f := range found {
		out[i] = f.Entry
	}
	return out
}

// indexedRows is a source publishing a row for every file of the index,
// the recent ones first, versioned by the snapshot it read.
type indexedRows struct {
	fakeProvider
	index FileIndex
}

func (p *indexedRows) Stamp() any { return p.index.Snapshot() }

func (p *indexedRows) Load(ctx context.Context, publish func([]Entry)) { p.LoadStaged(ctx, publish) }

func (p *indexedRows) LoadStaged(ctx context.Context, publish func([]Entry)) bool {
	return loadIndex(ctx, p.index, func(snap *fileindex.Snapshot) {
		publish(foundEntries(NewFiles(Env{}, FilesConfig{Index: newFakeIndex(snap)}).Search(asking("", flatRowCap))))
	})
}

// keptOver is a source over idx kept by a Sources following the index:
// the provider a session loads, and whether the rows kept are there and
// current.
func keptOver(idx FileIndex) (Loader, func() (kept []string, has, fresh bool)) {
	p := NewSources(nil, time.Now).keep("files", stagedSource(&indexedRows{index: idx}), keepSpec{changes: idx.Changes})
	return p, func() ([]string, bool, bool) {
		entries, has, fresh := p.(rowsKeeper).keptRows()
		return entryTitles(entries), has, fresh
	}
}

func notReady() *fileindex.Snapshot {
	return &fileindex.Snapshot{Recent: []string{"/home/x/recent.txt"}}
}

func readyWith(names ...string) *fileindex.Snapshot {
	files := make([]fileindex.File, len(names))
	for i, n := range names {
		files[i] = indexed("/home/x", n, false)
	}
	return &fileindex.Snapshot{Ready: true, Recent: []string{"/home/x/recent.txt"}, Folders: fileindextest.Folders(files...)}
}

// Before the index's first walk ends the rows are the recent files, and
// the walk's end publishes the whole list, which is kept even when the
// session ends as it arrives.
func TestASourceOverTheIndexWaitsForTheFirstWalkAndKeepsIt(t *testing.T) {
	idx := newFakeIndex(notReady())
	p, keptRows := keptOver(idx)
	session, end := context.WithCancel(context.Background())
	defer end()
	var published [][]string
	p.Load(session, func(e []Entry) {
		published = append(published, entryTitles(e))
		switch len(published) {
		case 1:
			idx.publish(readyWith("notes.txt"))
		case 2:
			end()
		}
	})
	if want := [][]string{{"recent.txt"}, {"recent.txt", "notes.txt"}}; !slices.EqualFunc(published, want, slices.Equal) {
		t.Fatalf("published %v, want the recent files and then the walked index: %v", published, want)
	}
	if got, has, _ := keptRows(); !has || !slices.Equal(got, []string{"recent.txt", "notes.txt"}) {
		t.Errorf("kept %q (any: %v), want the whole list", got, has)
	}
}

// A session that ends before the first walk does keeps nothing: the next
// one loads again.
func TestRowsTheSessionLeftBeforeTheWalkAreNotKept(t *testing.T) {
	p, keptRows := keptOver(newFakeIndex(notReady()))
	session, end := context.WithCancel(context.Background())
	defer end()
	publishes := 0
	p.Load(session, func([]Entry) {
		if publishes++; publishes == 1 {
			end()
		}
	})
	if got, has, _ := keptRows(); has {
		t.Errorf("kept %q of an index that had not walked", got)
	}
}

// The index's own version says more than its tick: rows kept while it
// held one snapshot are stale as soon as it holds another, even when the
// tick has not reached the keeper, the next load carries the new file,
// and an index that stood still leaves them current.
func TestTheKeptRowsGoStaleOnTheIndexesVersionNotItsTick(t *testing.T) {
	idx := newFakeIndex(readyWith("a.txt"))
	p, keptRows := keptOver(idx)
	p.Load(context.Background(), func([]Entry) {})
	if _, has, fresh := keptRows(); !has || !fresh {
		t.Fatalf("after a load the rows are kept %v, current %v; want both", has, fresh)
	}
	idx.mu.Lock()
	idx.mute = true
	idx.mu.Unlock()
	idx.publish(readyWith("a.txt", "b.txt")) // no tick: the keeper's goroutine has not run
	if got, _, fresh := keptRows(); fresh {
		t.Fatalf("the rows kept as %q are current after the index moved on unheard", got)
	}
	p.Load(context.Background(), func([]Entry) {})
	if got, _, fresh := keptRows(); !fresh || !slices.Equal(got, []string{"recent.txt", "a.txt", "b.txt"}) {
		t.Errorf("the next load kept %v (current %v), want the new snapshot", got, fresh)
	}
}

func TestTheKeptRowsGoStaleWhenTheIndexPublishes(t *testing.T) {
	idx := newFakeIndex(readyWith("a.txt"))
	p, keptRows := keptOver(idx)
	p.Load(context.Background(), func([]Entry) {})
	if _, has, fresh := keptRows(); !has || !fresh {
		t.Fatalf("after a load the rows are kept %v, current %v; want both", has, fresh)
	}
	idx.publish(readyWith("a.txt", "b.txt"))
	waittest.Until(t, func() bool { _, _, fresh := keptRows(); return !fresh }, "the kept rows to go stale")
	p.Load(context.Background(), func([]Entry) {})
	if got, _, fresh := keptRows(); !fresh || !slices.Equal(got, []string{"recent.txt", "a.txt", "b.txt"}) {
		t.Errorf("the next load kept %v (current %v), want the new snapshot", got, fresh)
	}
}

// Before the index's first walk ends an open panel shows the recent files
// that match, and the walk's end adds the indexed ones with nothing typed.
func TestAnOpenPanelShowsTheFilesOnceTheFirstWalkEnds(t *testing.T) {
	idx := newFakeIndex(notReady())
	s := &sink{}
	startLevel(t, s, &Level{Providers: []Provider{NewFiles(Env{}, FilesConfig{Index: idx, Home: "/home/x"})}, Query: "txt"}, nil)
	until(t, s, "#"+SectionFiles.Title(), "recent.txt")
	idx.publish(readyWith("a.txt"))
	until(t, s, "#"+SectionFiles.Title(), "recent.txt", "a.txt")
	if !s.last().Late {
		t.Error("the walk's files came as an answer to a query, want them late")
	}
}

// A session left before the first walk ended stops waiting for it, and
// the next one finds what the walk read.
func TestASessionLeftBeforeTheWalkEndsAndTheNextFindsItsFiles(t *testing.T) {
	idx := newFakeIndex(notReady())
	panel := func() *Level {
		return &Level{Providers: []Provider{NewFiles(Env{}, FilesConfig{Index: idx, Home: "/home/x"})}, Query: "a.txt"}
	}
	first := &sink{}
	session(t, first, panel(), nil)()
	idx.publish(readyWith("a.txt"))
	second := &sink{}
	session(t, second, panel(), nil)
	if got := titles(firstFrame(t, second)); !slices.Contains(got, "a.txt") {
		t.Errorf("the second session's first frame = %q, want the walked file", got)
	}
}

// A panel shows a file the index took meanwhile, even when the tick
// announcing it is not read yet: one opened after it in its first frame,
// one open already with the next query.
func TestAPanelShowsAFileTheIndexTookMeanwhile(t *testing.T) {
	idx := newFakeIndex(readyWith("a.txt"))
	panel := func() *Level {
		return &Level{Providers: []Provider{NewFiles(Env{}, FilesConfig{Index: idx, Home: "/home/x"})}, Query: "txt"}
	}
	first := &sink{}
	e := startLevel(t, first, panel(), nil)
	until(t, first, "#"+SectionFiles.Title(), "recent.txt", "a.txt")
	idx.mu.Lock()
	idx.mute = true
	idx.mu.Unlock()
	idx.publish(readyWith("a.txt", "b.txt"))
	second := &sink{}
	startLevel(t, second, panel(), nil)
	if got, want := titles(firstFrame(t, second)), []string{"#" + SectionFiles.Title(), "recent.txt", "a.txt", "b.txt"}; !slices.Equal(got, want) {
		t.Errorf("a panel opened after the index moved shows %q, want %q", got, want)
	}
	e.SetQuery("b.txt", 1)
	until(t, first, "#"+SectionFiles.Title(), "b.txt")
	idx.publish(readyWith("a.txt"))
	e.SetQuery("txt", 2)
	until(t, first, "#"+SectionFiles.Title(), "recent.txt", "a.txt")
}

// A file created under the roots is a row as soon as the index has seen
// it, with no index age to wait out.
func TestTheFilesSourceFindsANewFileWithoutWaiting(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "old.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ix, err := fileindex.Open(fileindex.Config{Roots: []string{home}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	waittest.Until(t, func() bool { return ix.Snapshot().Ready }, "the first walk")
	files := NewFiles(Env{}, FilesConfig{Index: ix, Home: home})
	rows := func() []string { return entryTitles(foundEntries(files.Search(asking("txt", flatRowCap)))) }
	if got := rows(); !slices.Equal(got, []string{"old.txt"}) {
		t.Fatalf("the rows are %v, want the file there", got)
	}
	if err := os.WriteFile(filepath.Join(home, "new.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return slices.Equal(rows(), []string{"new.txt", "old.txt"}) }, "the created file's row")
}

// fileActionsEnv records what Reveal in Files showed and the apps Open
// With opened, offering apps for every file.
type fileActionsEnv struct {
	shown, opened []string
	apps          []string
}

func (f *fileActionsEnv) env() Env {
	return Env{
		ShowItem: func(_ context.Context, path string) error {
			f.shown = append(f.shown, path)
			return nil
		},
		FileApps: func(path string) ([]FileApp, error) {
			out := make([]FileApp, len(f.apps))
			for i, name := range f.apps {
				out[i] = FileApp{Name: name, Open: func() error {
					f.opened = append(f.opened, name+" "+path)
					return nil
				}}
			}
			return out, nil
		},
	}
}

func TestAFileRevealsInFilesAndOpensWithAnAppOfItsType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte("# plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fileActionsEnv{apps: []string{"Editor", "Viewer"}}
	files := NewFiles(f.env(), FilesConfig{})
	row := Entry{Data: &fileData{path: path}}
	if o := actionTitled(t, files.Actions(row), shelllocale.T("launcher-action-reveal")).Run(context.Background()); o != (Close{}) || !slices.Equal(f.shown, []string{path}) {
		t.Fatalf("reveal: %#v, showed %q", o, f.shown)
	}
	push, ok := actionTitled(t, files.Actions(row), shelllocale.T("launcher-action-open-with")).Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Open With pushed no level")
	}
	apps := push.Level.Providers[0].(*fixedProvider).entries
	if got := entryTitles(apps); !slices.Equal(got, []string{"Editor", "Viewer"}) {
		t.Fatalf("Open With offers %q", got)
	}
	if o := push.Level.Providers[0].Actions(apps[1])[0].Run(context.Background()); o != (Close{}) || !slices.Equal(f.opened, []string{"Viewer " + path}) {
		t.Errorf("open with Viewer: %#v, opened %q", o, f.opened)
	}
	if titles := actionTitles(files.Actions(Entry{Data: &fileData{path: filepath.Dir(path), dir: true}})); slices.Contains(titles, shelllocale.T("launcher-action-open-with")) {
		t.Errorf("a folder offers Open With: %q", titles)
	}
}

func TestAFileGoneOrOpenedByNoAppSaysSo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan.md")
	if err := os.WriteFile(path, []byte("# plan\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fileActionsEnv{}
	files := NewFiles(f.env(), FilesConfig{})
	row := Entry{Data: &fileData{path: path}}
	if o, ok := actionTitled(t, files.Actions(row), shelllocale.T("launcher-action-open-with")).Run(context.Background()).(Stay); !ok || o.Message != shelllocale.T("launcher-open-with-none", i18n.Str("name", "plan.md")) {
		t.Errorf("no app = %#v", o)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	gone := shelllocale.T("launcher-path-gone", i18n.Str("path", path))
	for _, title := range []string{shelllocale.T("launcher-action-reveal"), shelllocale.T("launcher-action-open-with")} {
		if o, ok := actionTitled(t, files.Actions(row), title).Run(context.Background()).(Failed); !ok || o.Summary != gone {
			t.Errorf("%s on a deleted file = %#v", title, o)
		}
	}
	if len(f.shown) != 0 {
		t.Errorf("revealed a deleted file: %q", f.shown)
	}
	if titles := actionTitles(NewFiles(Env{}, FilesConfig{}).Actions(row)); slices.Contains(titles, shelllocale.T("launcher-action-reveal")) || slices.Contains(titles, shelllocale.T("launcher-action-open-with")) {
		t.Errorf("without a file manager or an app index the actions are %q", titles)
	}
}
