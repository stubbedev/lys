package search

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/fileindex/fileindextest"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
)

// fixtureFiles is the tree the ranking table searches; a trailing slash
// is an empty folder.
var fixtureFiles = []string{
	"report.pdf", "Report 2025.pdf", "report-draft.txt", "old report.txt", "expenses.ods",
	"notes/plan.md", "notes/meeting report.md", "notes/2025/january.md", "notes/2025/report.pdf",
	"code/lys/readme.md", "code/lys/report.go", "code/reporter/main.go", "code/reporter/",
	"documents/invoices/invoice-01.pdf", "documents/invoices/invoice-02.pdf", "documents/invoice.pdf",
	"documents/Ærø ferie.txt", "documents/café menu.txt", "documents/cafeteria.txt", "documents/日本語.txt",
	"music/re.mp3", "music/a.mp3", "music/doing.flac", "README", "readme.txt", "x.y/same.txt", "x/same.txt",
}

// fixtureRoot is a root searching only the files of the fixture tree
// under home, its recent files and what was picked before, with an alias
// and a favourite among them.
func fixtureRoot(t *testing.T) (*Level, func() (*Frecency, error)) {
	t.Helper()
	home := t.TempDir()
	for _, p := range slices.Backward(fixtureFiles) {
		full := filepath.Join(home, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(p, "/") {
			continue
		}
		if err := os.WriteFile(full, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "report-outside.pdf")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	xbel := filepath.Join(home, ".recently-used.xbel")
	list := fmt.Sprintf(`<?xml version="1.0"?><xbel><bookmark href="file://%s/notes/plan.md" modified="2026-01-02T00:00:00Z"/><bookmark href="file://%s/notes/2025/report.pdf" modified="2026-01-01T00:00:00Z"/></xbel>`, home, home)
	if err := os.WriteFile(xbel, []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	ix, err := fileindex.Open(fileindex.Config{Roots: []string{home}, RecentPath: xbel})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	waittest.Until(t, func() bool { return ix.Snapshot().Ready }, "the first walk")
	freq := tempFrecency(t, func() time.Time { return time.Unix(1_800_000_000, 0) })
	for path, query := range map[string]string{
		"code/reporter": "repo", "documents/invoices/invoice-02.pdf": "", "documents/invoice.pdf": "bill", "notes/gone.md": "gone", "readme.txt": "read",
	} {
		if err := freq.Record(filepath.Join(home, path), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := freq.Record(filepath.Join(home, "documents/invoices/invoice-02.pdf"), ""); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchFiles}
	cfg.Aliases = []config.LauncherAlias{{Alias: "money", Row: string(rowid.New(config.SearchFiles, home+"/expenses.ods"))}}
	cfg.Favourites = []string{string(rowid.New(config.SearchFiles, home+"/code/lys/readme.md")), string(rowid.New(config.SearchFiles, home+"/readme.txt")), string(rowid.New(config.SearchFiles, home+"/gone"))}
	root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now, Files: ix, Sources: NewSources(nil, time.Now)}, home)
	return root, func() (*Frecency, error) { return freq, nil }
}

// shownRow is a row as the table writes it.
func shownRow(r Row) string {
	if r.Header != "" {
		return "#" + r.Header
	}
	out := r.Entry.Subtitle + "/" + r.Entry.Title
	if r.QuickHint() != "" {
		out += " [" + r.QuickHint() + "]"
	}
	return out
}

func shownRows(f Frame) []string {
	out := make([]string, len(f.Rows))
	for i, r := range f.Rows {
		out[i] = shownRow(r)
	}
	return out
}

// The rows each query shows over the fixture tree, in their order: what
// the matching, the recent files, what was learned, the alias and the
// favourites make of them together.
func TestTheFilesAQueryFindsAndTheirOrder(t *testing.T) {
	quick := func(row, keys string) string {
		return row + " [" + shelllocale.T("launcher-quick-key", i18n.Str("keys", keys)) + "]"
	}
	files := "#" + SectionFiles.Title()
	reporter, readme, bill := quick("~/code/reporter", "rep"), quick("~/readme.txt", "rea"), quick("~/documents/invoice.pdf", "b")
	root, open := fixtureRoot(t)
	s := &sink{}
	e := startLevel(t, s, root, open)
	for i, c := range []struct {
		query string
		want  []string
	}{
		{"", []string{"#" + SectionFavourites.Title(), "~/code/lys/readme.md", readme, "#" + SectionRecent.Title(), "~/documents/invoices/invoice-02.pdf", reporter, bill}},
		{"r", nil},
		{"re", []string{files, reporter, readme, "~/notes/2025/report.pdf", "~/README", "~/music/re.mp3", "~/code/lys/readme.md"}},
		{"rep", []string{files, reporter, "~/notes/2025/report.pdf", "~/code/lys/report.go", "~/report.pdf", "~/old report.txt", "~/Report 2025.pdf"}},
		{"repo", []string{files, reporter, "~/notes/2025/report.pdf", "~/code/lys/report.go", "~/report.pdf", "~/old report.txt", "~/Report 2025.pdf"}},
		{"report", []string{files, "~/notes/2025/report.pdf", reporter, "~/code/lys/report.go", "~/report.pdf", "~/old report.txt", "~/Report 2025.pdf"}},
		{"Rep", []string{files, "~/Report 2025.pdf"}},
		{"REA", []string{files, "~/README"}},
		{"report pdf", []string{files, "~/notes/2025/report.pdf", "~/report.pdf", "~/Report 2025.pdf", "~/report-draft.txt"}},
		{"pdf report", []string{files, "~/notes/2025/report.pdf", "~/report.pdf", "~/Report 2025.pdf", "~/report-draft.txt"}},
		{"rep 25", []string{files, "~/Report 2025.pdf", "~/notes/2025/report.pdf"}},
		{"inv", []string{files, "~/documents/invoices/invoice-02.pdf", bill, "~/documents/invoices", "~/documents/invoices/invoice-01.pdf"}},
		{"invoice 0", []string{files, "~/documents/invoices/invoice-02.pdf", "~/documents/invoices/invoice-01.pdf"}},
		{"docs inv", []string{files, "~/documents/invoices/invoice-02.pdf", bill, "~/documents/invoices", "~/documents/invoices/invoice-01.pdf"}},
		{"lysrea", []string{files, "~/code/lys/readme.md"}},
		{"doin", []string{files, "~/music/doing.flac", "~/documents/invoices/invoice-02.pdf", "~/documents/invoices/invoice-01.pdf", bill, "~/documents/invoices"}},
		{"repmain", []string{files, "~/code/reporter/main.go"}},
		{"reporter/main", []string{files, "~/code/reporter/main.go"}},
		{"code/main.go", []string{files, "~/code/reporter/main.go"}},
		{"docs/inv", []string{files, "~/documents/invoices/invoice-02.pdf", "~/documents/invoices/invoice-01.pdf", bill, "~/documents/invoices"}},
		{"epmain", nil},
		{"repain", nil},
		{"mainrep", nil},
		{"main/reporter", nil},
		{"aero", nil},
		{"Ærø", []string{files, "~/documents/Ærø ferie.txt"}},
		{"cafe", []string{files, "~/documents/cafeteria.txt", "~/documents/café menu.txt"}},
		{"café", []string{files, "~/documents/café menu.txt"}},
		{"日本", []string{files, "~/documents/日本語.txt"}},
		{"same", []string{files, "~/x.y/same.txt", "~/x/same.txt"}},
		{"txt", []string{files, readme, "~/x.y/same.txt", "~/x/same.txt", "~/documents/cafeteria.txt", "~/documents/日本語.txt", "~/documents/café menu.txt"}},
		{"zzz", nil},
		{"money", []string{files, "~/expenses.ods"}},
		{"gone", nil},
		{"~/no", []string{files, "~/notes", "~/notes/plan.md", "~/notes/2025/report.pdf", "~/notes/2025", "~/notes/2025/january.md", "~/notes/meeting report.md"}},
		{"~/documents/inv", []string{files, "~/documents/invoice.pdf", "~/documents/invoices", "~/documents/invoices/invoice-02.pdf", "~/documents/invoices/invoice-01.pdf"}},
		{"/files re", []string{reporter, readme, "~/notes/2025/report.pdf", "~/README", "~/music/re.mp3", "~/code/lys/readme.md"}},
		{"/files r", []string{reporter, readme, "~/notes/2025/report.pdf", "~/README", "~/music/re.mp3", "~/code/lys/readme.md"}},
	} {
		seq := uint64(i + 1)
		e.Widen()
		e.SetQuery(c.query, seq)
		var got []string
		waittest.Until(t, func() bool {
			f := s.last()
			got = shownRows(f)
			return f.QuerySeq == seq && slices.Equal(got, c.want)
		}, fmt.Sprintf("%q to show %q", c.query, c.want))
	}
}

// Narrowed to the files with nothing typed, the list is every file: those
// picked before by how much, then the recent ones, then the rest, each
// once.
func TestTheFilesScopeListsEveryFileThoseUsedFirst(t *testing.T) {
	root, open := fixtureRoot(t)
	s := &sink{}
	e := startLevel(t, s, root, open)
	e.SetQuery("/files ", 1)
	f := frameWhere(t, s, func(f Frame) bool { return f.Scope != "" && len(f.Rows) > 0 })
	ids := make([]string, len(f.Rows))
	for i, r := range f.Rows {
		ids[i] = r.Entry.ID
	}
	first := make([]string, 6)
	for i := range first {
		first[i] = f.Rows[i].Entry.Title
	}
	if want := []string{"invoice-02.pdf", "readme.txt", "reporter", "invoice.pdf", "plan.md", "report.pdf"}; !slices.Equal(first, want) {
		t.Errorf("the list starts %q, want %q", first, want)
	}
	slices.Sort(ids)
	if n := len(slices.Compact(ids)); n != 36 || len(f.Rows) != 36 {
		t.Errorf("%d rows of %d files, want each of the 36 once", len(f.Rows), n)
	}
}

// A hotkey finds the row of an indexed file by its path, waiting for the
// index's first walk, and a file gone is no row.
func TestAFilesRowIsFoundByItsPath(t *testing.T) {
	idx := newFakeIndex(notReady())
	root := NewRoot(config.DefaultsLauncher().Search, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now, Files: idx, Sources: NewSources(nil, time.Now)}, "/home/x")
	walked := readyWith("a.txt")
	path := "/home/x/a.txt"
	time.AfterFunc(10*time.Millisecond, func() { idx.publish(walked) })
	if row, err := FindRow(t.Context(), root, rowid.New(config.SearchFiles, path)); err != nil || row.Entry.ID != path {
		t.Errorf("finding %s gave %+v, %v", path, row.Entry, err)
	}
	if _, err := FindRow(t.Context(), root, rowid.New(config.SearchFiles, path+".gone")); !errors.Is(err, ErrRowGone) {
		t.Errorf("finding a file gone gave %v, want ErrRowGone", err)
	}
}

// everyFileRow is the row of every file of snap built whole: the recent
// ones first and once, the list a search over the index must rank as.
func everyFileRow(f *Files, snap *fileindex.Snapshot) []Entry {
	var out []Entry
	seen := map[string]bool{}
	add := func(path string, dir bool, rank int) {
		if seen[path] {
			return
		}
		seen[path] = true
		e := f.entry(&fileData{path: path, dir: dir}, fileRow{title: filepath.Base(path), shown: xdg.CollapseHome(filepath.Dir(path), f.cfg.Home)}, nil)
		e.Rank = rank
		out = append(out, e)
	}
	for _, p := range snap.Recent {
		add(p, false, recentRank)
	}
	for file := range snap.Files() {
		add(file.Path(), file.Dir, 0)
	}
	return out
}

// drawnTree is an index of folders and files with names drawn from few
// words, so many tie, some of them recent.
func drawnTree(r *rand.Rand) *fileindex.Snapshot {
	words := []string{"report", "Report", "re", "port", "a", "Ærø", "café", "cafe", "e\u0301t", "日本", "x.y", "x", "20", "İz", "draft"}
	word := func() string { return words[r.IntN(len(words))] }
	folders := []string{"/home/x", "/home/xy", "/srv", "/"}
	var files []fileindex.File
	var recent []string
	for i := 0; i < len(folders) && i < 40; i++ {
		used := map[string]bool{}
		for range 1 + r.IntN(8) {
			name := word() + []string{"", "-", " ", "_"}[r.IntN(4)] + word() + []string{"", ".txt", ".md"}[r.IntN(3)]
			if used[name] {
				continue
			}
			used[name] = true
			file := fileindex.File{Folder: folders[i], Name: name, Dir: r.IntN(3) == 0}
			files = append(files, file)
			if file.Dir {
				folders = append(folders, file.Path())
			}
			if r.IntN(12) == 0 {
				recent = append(recent, file.Path())
			}
		}
	}
	return &fileindex.Snapshot{Ready: true, Recent: append(recent, "/elsewhere/report 20.txt"), Folders: fileindextest.Folders(files...)}
}

// drawnQuery is up to three pieces of the names drawnTree draws, their
// letters skipped here and there.
func drawnQuery(r *rand.Rand, files []Entry) string {
	var words []string
	for range 1 + r.IntN(3) {
		e := files[r.IntN(len(files))]
		text := []rune(e.Title)
		if r.IntN(3) == 0 {
			text = []rune(e.Subtitle + "/" + e.Title)
		}
		if r.IntN(2) == 0 {
			text = []rune(strings.ToLower(string(text)))
		}
		var word []rune
		for i := r.IntN(len(text)); i < len(text) && len(word) < 1+r.IntN(5); i += 1 + r.IntN(2) {
			word = append(word, text[i])
		}
		words = append(words, string(word))
	}
	return strings.Join(words, " ")
}

// Whatever the tree, the query and the history, searching the index shows
// the rows, scores' order, quick keys and highlights that ranking every
// file's row does.
func TestSearchingTheIndexRanksAsEveryRowDoes(t *testing.T) {
	r := rand.New(rand.NewPCG(1046, 0))
	for tree := range 25 {
		snap := drawnTree(r)
		files := NewFiles(Env{}, FilesConfig{Index: newFakeIndex(snap), Home: "/home/x"})
		all := everyFileRow(files, snap)
		freq := tempFrecency(t, func() time.Time { return time.Unix(1_800_000_000, 0) })
		for range r.IntN(6) {
			learned := all[r.IntN(len(all))]
			if err := freq.Record(learned.Learn, drawnQuery(r, []Entry{learned})); err != nil {
				t.Fatal(err)
			}
		}
		listed := &fakeProvider{spec: files.Spec(), entries: all}
		answer := func(p Provider) func(query string, scoped bool) []Row {
			e := newEngine()
			e.learn(freq)
			st := &levelState{level: &Level{Providers: []Provider{p}}, corpora: []*corpus{newCorpus(p)}, learned: e.learned}
			if p == Provider(listed) {
				st.corpora[0].set(all)
			}
			return func(query string, scoped bool) []Row {
				st.query, st.scope = query, nil
				if scoped {
					st.scope = &Scope{Providers: []Provider{p}}
				}
				return e.compute(st, false, nil)
			}
		}
		searched, ranked := answer(files), answer(listed)
		for range 60 {
			query := drawnQuery(r, all)
			if r.IntN(10) == 0 {
				query = ""
			}
			if strings.HasPrefix(query, "/") || strings.HasPrefix(query, "~") {
				continue
			}
			scoped := r.IntN(3) == 0
			typed := launchermatch.NewFuzzyQuery(query)
			got, want := searched(query, scoped), ranked(query, scoped)
			if !slices.EqualFunc(got, want, func(a, b Row) bool {
				if a.Entry == nil || b.Entry == nil {
					return a.Header == b.Header && a.Entry == b.Entry
				}
				return a.Entry.ID == b.Entry.ID && a.Entry.Subtitle == b.Entry.Subtitle && a.Entry.Completion == b.Entry.Completion && a.Entry.Icon == b.Entry.Icon && a.QuickHint() == b.QuickHint() && slices.Equal(a.AppendHighlights(nil, typed), b.AppendHighlights(nil, typed))
			}) {
				t.Fatalf("tree %d, %q (scoped %v):\n got %q\nwant %q", tree, query, scoped, shownRows(Frame{Rows: got}), shownRows(Frame{Rows: want}))
			}
		}
	}
}

func bigSnapshot(n int) *fileindex.Snapshot {
	files := make([]fileindex.File, n)
	folder := ""
	for i := range files {
		if i%20 == 0 {
			folder = fmt.Sprintf("/home/x/git/private/project-%d/internal/pkg-%d", i/400, i/20)
		}
		name := fmt.Sprintf("report-%d.txt", i)
		files[i] = indexed(folder, name, false)
	}
	return &fileindex.Snapshot{Ready: true, Folders: fileindextest.Folders(files...)}
}

// sessionCost is what a session over root answering queries allocates,
// from its start to its stop.
func sessionCost(t *testing.T, root *Level, queries ...string) uint64 {
	t.Helper()
	return testbuild.Allocated(func() {
		s := &sink{}
		e := startLevel(t, s, root, nil)
		firstFrame(t, s)
		for i, q := range queries {
			e.SetQuery(q, uint64(i+1))
			waittest.Until(t, func() bool { return s.last().QuerySeq == uint64(i+1) && len(s.last().Rows) > 0 }, q)
		}
		stopped(t, e)
	}).Bytes
}

// sessionMax bounds what a session allocates that shows a few rows,
// whatever they were found among.
const sessionMax = 256 << 10

// Whatever the index holds, a session searching it builds only the rows
// it shows and leaves nothing behind of the files it read.
func TestASearchOfTheIndexCostsTheRowsItShows(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	sources := NewSources(nil, time.Now)
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchFiles}
	search := func(idx FileIndex) uint64 {
		root := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: noEnv, Now: time.Now, Files: idx, Sources: sources}, "/home/x")
		return sessionCost(t, root, "report", "report-1")
	}
	search(newFakeIndex(bigSnapshot(20)))
	idx := newFakeIndex(bigSnapshot(fileindex.DefaultMax))
	before := testbuild.LiveHeap()
	first := search(idx)
	kept := int64(testbuild.LiveHeap()) - int64(before)
	again := search(idx)
	t.Logf("first session %d B, kept %d B, next session %d B", first, kept, again)
	if first > sessionMax || again > sessionMax {
		t.Errorf("sessions over %d files allocated %d and %d B, want at most %d", fileindex.DefaultMax, first, again, sessionMax)
	}
	if kept > sessionMax {
		t.Errorf("a closed session keeps %d B, want at most %d", kept, sessionMax)
	}
	runtime.KeepAlive(idx)
	runtime.KeepAlive(sources)
}

// A session over rows kept from the last one prepares none of them again.
func TestASessionOverKeptRowsCostsTheRowsItShows(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	src := NewSources(nil, time.Now)
	entries := benchEntries(30_000)
	entries = append(entries, entry("Zebra quartz"))
	apps := &countingProvider{spec: Spec{Section: SectionApps}, entries: entries}
	cost := func() uint64 {
		return sessionCost(t, &Level{Providers: []Provider{src.keep("apps", wholeSource(apps), keepSpec{})}}, "zebra", "zebra quartz")
	}
	cost()
	if got := cost(); got > sessionMax || apps.loads.Load() != 1 {
		t.Errorf("a session over %d kept rows allocated %d B in load %d, want at most %d and one load", len(entries), got, apps.loads.Load(), sessionMax)
	}
}

// However well the letters lie across a folder and a name, and however often the
// file was used, one with them in its name or its folder alone comes first.
func TestAMatchAcrossFolderAndNameIsWorthLeast(t *testing.T) {
	score := func(query, folder, title string, lift int32) int32 {
		t.Helper()
		got, ok := scoreRow(launchermatch.NewFuzzyQuery(query), launchermatch.Haystack(title), launchermatch.Haystack(folder), launchermatch.FitFolder)
		if !ok {
			t.Fatalf("%q does not find %s in %s", query, title, folder)
		}
		return got.worth(lift)
	}
	across := score("documentsinvoice", "~/documents", "invoice.pdf", 10_000)
	for _, other := range []struct{ query, folder, title string }{
		{"doin", "~/music", "doing.txt"},
		{"doin", "~/music", "d-------o-------i-------n"},
		{"doin", "~/documents/invoices", "a.pdf"},
		{"d", "~/zdz", "a.pdf"},
	} {
		if got := score(other.query, other.folder, other.title, 0); got <= across {
			t.Errorf("%q finds %s in %s for %d, a match across both is worth %d", other.query, other.title, other.folder, got, across)
		}
	}
	if few, many := score("doin", "~/documents", "invoice.pdf", 0), score("doin", "~/documents", "invoice.pdf", 200); many <= few {
		t.Errorf("a file used often is worth %d across, one never used %d", many, few)
	}
}
