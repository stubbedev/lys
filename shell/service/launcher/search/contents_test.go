package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/contentindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// fakeContents is a content index holding hits per kind, counting the
// searches asked of it.
type fakeContents struct {
	mu       sync.Mutex
	hits     map[contentindex.Kind][]contentindex.Hit
	instead  string
	err      error
	searches []contentindex.Kind
	lines    []launcher.PreviewLine
}

func (f *fakeContents) Search(_ context.Context, kind contentindex.Kind, _ string, _ int) (contentindex.Found, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searches = append(f.searches, kind)
	return contentindex.Found{Hits: f.hits[kind], Instead: f.instead}, f.err
}

func (f *fakeContents) Lines(context.Context, contentindex.Hit) ([]launcher.PreviewLine, error) {
	return f.lines, nil
}

func (f *fakeContents) asked() []contentindex.Kind {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.searches)
}

func TestAContentMatchIsAFileRowShowingItsMatchedLines(t *testing.T) {
	home := t.TempDir()
	report := filepath.Join(home, "Documents", "report.pdf")
	write := func(path string) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(report)
	f := &fakeContents{
		hits:  map[contentindex.Kind][]contentindex.Hit{contentindex.Files: {{ID: 7, Path: report}}},
		lines: []launcher.PreviewLine{{Number: 3, Text: "invoice due", Marks: []launcher.PreviewMark{{From: 0, To: 7}}}},
	}
	c := NewFileContents(Env{}, FilesConfig{Home: home, Previews: true}, f)
	rows := queried(c, "invoice")
	if len(rows) != 1 || rows[0].Title != "report.pdf" || rows[0].Subtitle != "~/Documents" {
		t.Fatalf("rows %+v", rows)
	}
	got, err := launcher.LoadPreview(context.Background(), rows[0].Preview)
	if err != nil || len(got.Lines) != 1 || got.Lines[0].Number != 3 {
		t.Errorf("the pane loads %+v, %v; want the matched lines", got, err)
	}
	if titles := actionTitles(c.Actions(rows[0])); len(titles) == 0 || titles[0] != shelllocale.T("launcher-action-open") {
		t.Errorf("actions %q, want the files source's", titles)
	}
	if err := os.Remove(report); err != nil {
		t.Fatal(err)
	}
	o, ok := c.Actions(rows[0])[0].Run(context.Background()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-path-gone", i18n.Str("path", report)) {
		t.Errorf("opening a file gone since: %#v", o)
	}
	if got := f.asked(); !slices.Equal(got, []contentindex.Kind{contentindex.Files}) {
		t.Errorf("searched %v, want the files' text", got)
	}
}

func TestWhatWasSearchedForInsteadIsSaidOverTheLines(t *testing.T) {
	f := &fakeContents{hits: map[contentindex.Kind][]contentindex.Hit{contentindex.Files: {{ID: 1, Path: "/d/a.md"}}}}
	for _, instead := range []string{"", "invoice"} {
		want := ""
		if f.instead = instead; instead != "" {
			want = shelllocale.InsteadOf(instead)
		}
		if rows := queried(NewFileContents(Env{}, FilesConfig{Previews: true}, f), "inovice"); len(rows) != 1 || rows[0].Preview.Note != want {
			t.Errorf("with %q instead the rows are %+v, want the note %q", instead, rows, want)
		}
	}
}

func TestScreenshotTextSearchesTheScreenshotsAlone(t *testing.T) {
	f := &fakeContents{hits: map[contentindex.Kind][]contentindex.Hit{contentindex.Shots: {{ID: 1, Path: "/shots/a.png"}}}}
	if rows := queried(NewScreenshotText(Env{}, FilesConfig{}, f), "invoice"); len(rows) != 1 || rows[0].Title != "a.png" {
		t.Errorf("rows %+v", rows)
	}
	if got := f.asked(); !slices.Equal(got, []contentindex.Kind{contentindex.Shots}) {
		t.Errorf("searched %v, want the screenshots' text", got)
	}
}

func TestAContentSearchThatFailsOrHasNoWordsShowsNothing(t *testing.T) {
	f := &fakeContents{err: errors.New("database is locked")}
	c := NewFileContents(Env{}, FilesConfig{}, f)
	if rows := queried(c, "invoice"); len(rows) != 0 {
		t.Errorf("a failing index shows %+v", rows)
	}
	if rows := queried(c, "-- !!"); len(rows) != 0 || len(f.asked()) != 1 {
		t.Errorf("punctuation alone shows %+v and asked %d times", rows, len(f.asked()))
	}
}

func TestContentSourcesAskNothingBelowThreeLettersOrWithoutAnIndex(t *testing.T) {
	f := &fakeContents{hits: map[contentindex.Kind][]contentindex.Hit{contentindex.Files: {{ID: 1, Path: "/d/report.md"}}}}
	e, s := controlRoot(t, Deps{Getenv: func(string) string { return "" }, Now: fixedNow, Contents: f}, config.SearchFileContents)
	e.SetQuery("r", 1)
	e.SetQuery("re", 2)
	until(t, s)
	if n := len(f.asked()); n != 0 {
		t.Errorf("asked the index %d times below three letters", n)
	}
	e.SetQuery("rep", 3)
	until(t, s, "#"+SectionContents.Title(), "report.md")
	level := NewRoot(config.LauncherSearchConfig{Providers: []config.LauncherSearchProvider{config.SearchFileContents, config.SearchScreenshotText}}, config.DefaultsPower(), Deps{Getenv: func(string) string { return "" }, Now: fixedNow}, t.TempDir())
	if slices.ContainsFunc(level.Providers, func(p Provider) bool { _, ok := p.(*Contents); return ok }) {
		t.Error("content sources without an index were offered")
	}
}

func TestTheContentIndexReadsWhatItsSourcesAsk(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.ContentRoots = []string{"~/Documents"}
	cfg.FileExclude = []string{"skipme"}
	c, ok := ContentConfig(cfg, []string{"/home/u/Pictures/Screenshots"}, "/home/u")
	if !ok || !slices.Equal(c.Roots, []string{"/home/u/Documents"}) || !slices.Equal(c.ShotDirs, []string{"/home/u/Pictures/Screenshots"}) || !slices.Equal(c.Rules.Exclude, cfg.FileExclude) {
		t.Errorf("config %+v, %v", c, ok)
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchScreenshotText}
	if c, ok := ContentConfig(cfg, []string{"/s"}, "/home/u"); !ok || len(c.Roots) != 0 {
		t.Errorf("without file-contents the roots are read: %+v", c)
	}
	cfg.Providers = []config.LauncherSearchProvider{config.SearchFileContents}
	cfg.ContentRoots = nil
	if c, ok := ContentConfig(cfg, []string{"/s"}, "/home/u"); ok || len(c.ShotDirs) != 0 {
		t.Errorf("with no content roots and no screenshot-text the index reads %+v", c)
	}
}
