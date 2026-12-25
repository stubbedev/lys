package contentindex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/lib/livedb"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/fileindex"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// fakeReader reads a document as its bytes behind "doc:", and a picture
// as its bytes behind "shot:", counting each read; anything else is
// unreadable.
type fakeReader struct {
	mu    sync.Mutex
	reads map[string]int
}

func (f *fakeReader) count(path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reads == nil {
		f.reads = map[string]int{}
	}
	f.reads[path]++
}

func (f *fakeReader) readsOf(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads[path]
}

func (f *fakeReader) behind(path, lead string) (string, error) {
	f.count(path)
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text, ok := strings.CutPrefix(string(b), lead)
	if !ok {
		return "", ErrUnreadable
	}
	return text, nil
}

func (f *fakeReader) Document(_ context.Context, path string, _ int) (string, error) {
	return f.behind(path, "doc:")
}

func (f *fakeReader) Picture(_ context.Context, path string) (string, error) {
	return f.behind(path, "shot:")
}

// fakeFormat reads .txt and .md as text, .pdf as a document and .png as
// a picture.
func fakeFormat(name string) Format {
	switch filepath.Ext(name) {
	case ".txt", ".md":
		return Text
	case ".pdf":
		return Document
	case ".png":
		return Picture
	}
	return Unread
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

type testIndex struct {
	*Index
	read *fakeReader
}

func openTestIndex(t *testing.T, cfg Config) testIndex {
	t.Helper()
	read := &fakeReader{}
	cfg.Path = filepath.Join(t.TempDir(), "cache", fileName)
	cfg.Format, cfg.Read = fakeFormat, read
	ix, err := Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ix.Close)
	return testIndex{Index: ix, read: read}
}

func (ix testIndex) paths(t *testing.T, kind Kind, query string) []string {
	t.Helper()
	hits, err := ix.Search(context.Background(), kind, ParseQuery(query), 50)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Path
	}
	slices.Sort(out)
	return out
}

func (ix testIndex) until(t *testing.T, kind Kind, query string, want ...string) {
	t.Helper()
	waittest.Until(t, func() bool { return slices.Equal(ix.paths(t, kind, query), want) }, "the index to find "+strings.Join(want, ", ")+" for "+query)
}

func TestTheRootsTextIsFoundAndNothingHiddenExcludedOrElsewhere(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, "Documents")
	write(t, filepath.Join(root, "notes.md"), "# Plans\nthe invoice is due")
	write(t, filepath.Join(root, "deep", "report.pdf"), "doc:quarterly invoice summary")
	write(t, filepath.Join(root, "scan.pdf"), "not a document the reader reads")
	write(t, filepath.Join(root, ".private", "secret.md"), "invoice hidden")
	write(t, filepath.Join(root, "skipme", "kept-out.md"), "invoice excluded")
	write(t, filepath.Join(root, "photo.jpg"), "invoice in a format never read")
	write(t, filepath.Join(home, "Elsewhere", "other.md"), "invoice outside the roots")
	ix := openTestIndex(t, Config{Roots: []string{root}, Rules: fileindex.Rules{Exclude: []string{"skipme"}}})
	ix.until(t, Files, "invoice", filepath.Join(root, "deep", "report.pdf"), filepath.Join(root, "notes.md"))
	if got := ix.paths(t, Files, "quart summ"); !slices.Equal(got, []string{filepath.Join(root, "deep", "report.pdf")}) {
		t.Errorf("every word's start: %v", got)
	}
	if got := ix.paths(t, Shots, "invoice"); len(got) != 0 {
		t.Errorf("files were found as screenshots: %v", got)
	}
}

func TestAChangedFileIsReadAgainThroughTheFileIndexAndAGoneOneForgotten(t *testing.T) {
	root := t.TempDir()
	notes := filepath.Join(root, "sub", "notes.md")
	write(t, notes, "first draft")
	write(t, filepath.Join(root, "old", "gone.md"), "obsolete draft")
	ix := openTestIndex(t, Config{Roots: []string{root}})
	files, err := fileindex.Open(fileindex.Config{Roots: []string{root}, Touched: ix.Touched})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(files.Close)
	ix.until(t, Files, "draft", filepath.Join(root, "old", "gone.md"), notes)
	waittest.Until(t, func() bool { return files.Snapshot().Ready }, "the file index's first walk")
	write(t, notes, "second version")
	if err := os.RemoveAll(filepath.Join(root, "old")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "new", "inner", "fresh.md"), "fresh version")
	ix.until(t, Files, "draft")
	ix.until(t, Files, "version", filepath.Join(root, "new", "inner", "fresh.md"), notes)
}

func TestAnUnreadableFileIsKeptAndNotReadAgainUntilItChanges(t *testing.T) {
	root := t.TempDir()
	scan := filepath.Join(root, "scan.pdf")
	write(t, scan, "encrypted")
	write(t, filepath.Join(root, "marker.md"), "marker")
	ix := openTestIndex(t, Config{Roots: []string{root}})
	ix.until(t, Files, "marker", filepath.Join(root, "marker.md"))
	waittest.Until(t, func() bool { return ix.read.readsOf(scan) == 1 }, "the document read once")
	ix.Touched(fileindex.Touched{All: true})
	write(t, filepath.Join(root, "second.md"), "second")
	ix.Touched(fileindex.Touched{Dirs: []string{root}})
	ix.until(t, Files, "second", filepath.Join(root, "second.md"))
	if n := ix.read.readsOf(scan); n != 1 {
		t.Errorf("the unchanged unreadable document was read %d times", n)
	}
}

func TestScreenshotsAreReadOnceAndFoundByTheirText(t *testing.T) {
	shots := filepath.Join(t.TempDir(), "Scr*een[1]{a,b}?")
	if err := os.Mkdir(shots, 0o700); err != nil {
		t.Fatal(err)
	}
	shot := filepath.Join(shots, "Screenshot 1.png")
	write(t, shot, "shot:Invoice 2042 total")
	write(t, filepath.Join(shots, "notes.md"), "invoice in a note")
	ix := openTestIndex(t, Config{ShotDirs: []string{shots}})
	ix.until(t, Shots, "invoice", shot)
	write(t, filepath.Join(shots, "Screenshot 2.png"), "shot:another invoice")
	ix.until(t, Shots, "invoice", shot, filepath.Join(shots, "Screenshot 2.png"))
	if n := ix.read.readsOf(shot); n != 1 {
		t.Errorf("the first screenshot was read %d times, want once", n)
	}
	if err := os.Remove(shot); err != nil {
		t.Fatal(err)
	}
	ix.until(t, Shots, "invoice", filepath.Join(shots, "Screenshot 2.png"))
	if got := ix.paths(t, Files, "invoice"); len(got) != 0 {
		t.Errorf("screenshots were found as files: %v", got)
	}
}

// A screenshot is read when it is made and once its writer closed it,
// never for a write in between, though another screenshot is made then.
func TestAScreenshotIsReadAgainOnceItsWriterClosedIt(t *testing.T) {
	shots := t.TempDir()
	ix := openTestIndex(t, Config{ShotDirs: []string{shots}})
	first := filepath.Join(shots, "Screenshot 0.png")
	write(t, first, "shot:receipt")
	ix.until(t, Shots, "receipt", first)
	shot := filepath.Join(shots, "Screenshot 1.png")
	f, err := os.Create(shot)
	if err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return ix.read.readsOf(shot) == 1 }, "the made screenshot to be read")
	if _, err := f.WriteString("shot:Invoice"); err != nil {
		t.Fatal(err)
	}
	another := filepath.Join(shots, "Screenshot 2.png")
	write(t, another, "shot:ticket")
	ix.until(t, Shots, "ticket", another)
	if n := ix.read.readsOf(shot); n != 1 {
		t.Errorf("a write to a screenshot still open read it %d times, want only when it was made", n)
	}
	if _, err := f.WriteString(" 2042 total"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	ix.until(t, Shots, "total", shot)
	if n := ix.read.readsOf(shot); n != 2 {
		t.Errorf("the screenshot was read %d times, want when made and once closed", n)
	}
}

func TestLostScreenshotEventsReadTheFoldersAgain(t *testing.T) {
	ix := &Index{wake: make(chan struct{}, 1)}
	events, errs := make(chan fsd.Event), make(chan error)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ix.followShots(t.Context(), events, errs)
	}()
	errs <- errors.New("watch broke")
	errs <- fmt.Errorf("queue: %w", fsd.ErrOverflow)
	close(events)
	waittest.For(t, done, "the follow to end once its events close")
	if w := ix.take(); !w.shots {
		t.Error("lost events did not read the screenshot folders again")
	}

	ix = &Index{wake: make(chan struct{}, 1)}
	errs, done = make(chan error), make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		defer close(done)
		ix.followShots(ctx, nil, errs)
	}()
	errs <- errors.New("watch broke")
	cancel()
	waittest.For(t, done, "the follow to end with its context")
	if w := ix.take(); w.shots || len(ix.wake) != 0 {
		t.Error("a watch error that lost no events read the screenshot folders again")
	}
}

func TestTheIndexHoldsItsCap(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "a.md"), "alpha alpha")
	write(t, filepath.Join(root, "b.md"), "beta beta")
	ix := openTestIndex(t, Config{Roots: []string{root}, MaxBytes: 4})
	waittest.Until(t, func() bool { return len(ix.paths(t, Files, "alpha"))+len(ix.paths(t, Files, "beta")) == 1 }, "one file read")
	ix.Touched(fileindex.Touched{All: true})
	write(t, filepath.Join(root, "c.md"), "gamma")
	ix.Touched(fileindex.Touched{Dirs: []string{root}})
	ix.Touched(fileindex.Touched{All: true})
	if total, err := ix.store.Total(context.Background()); err != nil || total != int64(len("alpha alpha")) {
		t.Errorf("total %d (%v), want the one file past which the cap holds", total, err)
	}
}

func TestADirectoryOutsideTheRootsIsNotRead(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	write(t, filepath.Join(other, "x.md"), "outside")
	write(t, filepath.Join(root, "marker.md"), "marker")
	ix := openTestIndex(t, Config{Roots: []string{root}})
	ix.Touched(fileindex.Touched{Dirs: []string{other}})
	ix.until(t, Files, "marker", filepath.Join(root, "marker.md"))
	if got := ix.paths(t, Files, "outside"); len(got) != 0 {
		t.Errorf("a directory outside the roots was read: %v", got)
	}
}

func TestLinesMarkWhereAWordStarts(t *testing.T) {
	text := "Invoice 7\nnothing here\nthe reinvoiced line\n\nan INVOICE and an invoices run"
	got := ParseQuery("invoice").Lines(text)
	want := []launcher.PreviewLine{
		{Number: 1, Text: "Invoice 7", Marks: []launcher.PreviewMark{{From: 0, To: 7}}},
		{Number: 5, Text: "an INVOICE and an invoices run", Marks: []launcher.PreviewMark{{From: 3, To: 10}, {From: 18, To: 25}}},
	}
	if !linesEqual(got, want) {
		t.Errorf("lines %+v, want %+v", got, want)
	}
	if got := ParseQuery("absent").Lines(text); len(got) != 0 {
		t.Errorf("an absent word marks %+v", got)
	}
	if !ParseQuery(` -- "" `).Empty() {
		t.Error("punctuation alone is a query")
	}
}

func linesEqual(a, b []launcher.PreviewLine) bool {
	return slices.EqualFunc(a, b, func(x, y launcher.PreviewLine) bool {
		return x.Number == y.Number && x.Text == y.Text && slices.Equal(x.Marks, y.Marks)
	})
}

func TestALongLineIsCutAroundItsMatch(t *testing.T) {
	line := strings.Repeat("ä", 200) + " invoice" + strings.Repeat("b", 400)
	got := ParseQuery("invoice").Lines(line)
	if len(got) != 1 {
		t.Fatalf("lines %+v", got)
	}
	l := got[0]
	if len(l.Text) > maxLineBytes+2*len(cutMark) || !strings.HasPrefix(l.Text, cutMark) || !strings.HasSuffix(l.Text, cutMark) {
		t.Errorf("cut to %d bytes: %q", len(l.Text), l.Text)
	}
	if len(l.Marks) != 1 || l.Text[l.Marks[0].From:l.Marks[0].To] != "invoice" {
		t.Errorf("the mark %v no longer covers the match in %q", l.Marks, l.Text)
	}
}

func TestAQueryIsQuotedForFTS(t *testing.T) {
	if got, want := ParseQuery(`say "hi" -x`).match(), `"say"* """hi"""* "-x"*`; got != want {
		t.Errorf("match %s, want %s", got, want)
	}
}

func TestTextThatIsNotUTF8IsUnreadable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bin.txt")
	write(t, path, "ok\x00\xff")
	if _, err := readText(path); !errors.Is(err, ErrUnreadable) {
		t.Errorf("binary bytes read as text: %v", err)
	}
}

func TestAnOpenIndexIsNotReadAsText(t *testing.T) {
	path := filepath.Join(t.TempDir(), fileName)
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, path + "-wal", path + "-shm"} {
		if _, err := readText(file); !errors.Is(err, ErrUnreadable) || !errors.Is(err, livedb.ErrLive) {
			t.Errorf("reading %s: %v, want it refused as a live database", file, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := readText(path); !errors.Is(err, ErrUnreadable) || errors.Is(err, livedb.ErrLive) {
		t.Errorf("reading the closed index: %v, want it refused as no text", err)
	}
}
