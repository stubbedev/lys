package preview

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lysinter "github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xkb"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/docrender"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// longPages is how many pages the frame cost document has.
const longPages = 24

// longPDF is a PDF of n letter pages, each a heading and a column of
// lines of text in Helvetica.
func longPDF(n int) []byte {
	var b bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	kids := make([]string, n)
	for i := range n {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := range n {
		var s strings.Builder
		fmt.Fprintf(&s, "BT /F1 24 Tf 72 720 Td (Page %d) Tj ET\n", i+1)
		for l := range 40 {
			fmt.Fprintf(&s, "BT /F1 11 Tf 72 %d Td (Line %d of page %d, set in a column of running text.) Tj ET\n", 690-15*l, l+1, i+1)
		}
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", s.Len(), s.String()))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

// longMarkdown is a Markdown document of the TextBytes a preview reads:
// sections of a heading, a paragraph and a list.
func longMarkdown() []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < TextBytes; i++ {
		fmt.Fprintf(&b, "## Section %d\n\nA paragraph of running text in section %d, long enough to wrap over the width the preview gives it, with *some emphasis* and **some strength**.\n\n- the first point\n- the second point\n\n", i+1, i+1)
	}
	return b.Bytes()
}

// frameLook is lys-files' Quick Look card, bare and showing a
// document's pages, sized for a window of size, the shell's stylesheet
// on it and its documents read through the docrender helper, hosted in
// a frame driver at its natural size and showing path. What it spawns
// off the loop runs between frames (idle), so a frame counts the loop's
// work alone.
type frameLook struct {
	h       *harness
	v       *View
	d       *treetest.Frames
	root    *widget.Box
	spawned []func()
	// opened are the links out of a document the card opened.
	opened []string
}

// idle runs what the view spawned and what that invoked on the loop,
// until nothing is left: the work off the loop done between two frames.
func (f *frameLook) idle() {
	for {
		f.h.drain()
		if len(f.spawned) == 0 {
			return
		}
		run := f.spawned
		f.spawned = nil
		for _, fn := range run {
			fn()
		}
	}
}

func newFrameLook(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, path string, edits ...func(*Config)) *frameLook {
	t.Helper()
	f := openFrameLook(t, mode, size, path, edits...)
	f.settle(t)
	return f
}

// openFrameLook is newFrameLook up to its first frame, not drawn yet;
// edits change the card's configuration after the frame look's own.
func openFrameLook(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, path string, edits ...func(*Config)) *frameLook {
	t.Helper()
	h := newHarness(t)
	h.src.Documents = dochelper.Opener(dochelpertest.Installed(t))
	box := image.Pt(size.W*85/100, size.H*85/100-56)
	f := &frameLook{h: h, d: treetest.NewFrames(mode)}
	f.v = h.view(func(c *Config) {
		c.Bare, c.Pages, c.Image, c.Text = true, true, box, image.Pt(min(box.X, 720), box.Y)
		c.Spawn = func(fn func()) { f.spawned = append(f.spawned, fn) }
		c.OpenURI = func(uri string) { f.opened = append(f.opened, uri) }
		for _, edit := range edits {
			edit(c)
		}
	})
	root := widget.NewBox(widget.Column, 0, 0)
	f.root = root
	root.AttachStylesheet(apptheme.New(config.Defaults()).Sheet)
	root.Append(f.v.Root(), true)
	f.v.Show(path)
	f.idle()
	if f.v.Renderer() == Loading {
		t.Fatalf("Quick Look still loads %s", path)
	}
	natural := widget.SizeWithinAsChild(root, widget.Size{W: size.W, H: size.H})
	f.d.Start(t, root, natural.W, natural.H, size.Num, render.Color(0xff1e1e2e))
	return f
}

// settle draws frames, letting the pages that scrolled near draw, until
// nothing is drawing or owed.
func (f *frameLook) settle(t *testing.T) {
	t.Helper()
	for range 600 {
		f.idle()
		if st := f.d.Frame(t); st.Painted == 0 && !f.d.Busy() && len(f.spawned) == 0 {
			return
		}
	}
	t.Fatal("Quick Look still paints after 600 frames")
}

// scroller is the scroll the card's content moves in.
func (f *frameLook) scroller(t *testing.T) *widget.Scroll {
	t.Helper()
	switch f.v.Renderer() {
	case Document, Font:
		return f.v.pages.scroll
	case Markdown:
		return f.v.markdown.Scroll()
	}
	t.Fatalf("Quick Look shows %v, which does not scroll", f.v.Renderer())
	return nil
}

// scrolling steps the card's scroll n times, a step every interval
// frames, and draws every frame, the pages it brings near drawing
// between frames.
func (f *frameLook) scrolling(t *testing.T, name string, n, interval int, step func(*widget.Scroll)) treetest.Scenario {
	t.Helper()
	s := f.scroller(t)
	return f.d.Run(t, name, n*interval, func(i int) {
		f.idle()
		if i%interval == 0 {
			step(s)
		}
	})
}

func wheelStep(s *widget.Scroll)    { s.ScrollBy(0, 1) }
func touchpadStep(s *widget.Scroll) { s.ScrollPixels(0, 7.3) }

// TestQuicklookScrollFrameCostReport measures scrolling lys-files'
// Quick Look through a long PDF and a long Markdown file with the wheel
// and a touchpad, at the owner's laptop size and at 1920x1080, on the
// CPU and on Vulkan when LYS_TEST_GPU names a device. It runs only when
// LYS_FRAMECOST is set: the times are for reading, not for gating.
func TestQuicklookScrollFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	dir := t.TempDir()
	files := map[string][]byte{"long.pdf": longPDF(longPages), "long.md": longMarkdown()}
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for _, name := range []string{"long.pdf", "long.md"} {
				f := newFrameLook(t, mode, size, writeFile(t, filepath.Join(dir, name), files[name]))
				tag := size.Tag(mode) + " " + name
				t.Log(tag, f.scrolling(t, "wheel, a step every 2 frames", 20, 2, wheelStep))
				t.Log(tag, f.scrolling(t, "touchpad 7.3 px", 60, 1, touchpadStep))
			}
		}
	}
}

// TestAScrolledDocumentShowsEachPageOnePixelForOne is the gate for
// Quick Look's pages at the owner's laptop size (1920x1080 under the
// race detector, which needs the code paths, not the pixels), through
// the GPU path's recording: scrolled through a long PDF, every page
// drawn is drawn at its slot's width in device pixels and no taller
// than it, so it shows one pixel for one; and no frame scrolling it
// allocates a page's raster. The pages were drawn for the scroll's
// width while its bar's gutter narrowed them by 8 px, so each page that
// landed was resampled on the loop at its first paint, up to 90 ms and
// 6 MB a page. It counts work, never time.
func TestAScrolledDocumentShowsEachPageOnePixelForOne(t *testing.T) {
	size := treetest.ReportSizes[0]
	if testbuild.Race {
		size = treetest.ReportSizes[1]
	}
	f := newFrameLook(t, treetest.DrawRecorded, size, writeFile(t, filepath.Join(t.TempDir(), "long.pdf"), longPDF(longPages)))
	s := f.scrolling(t, "touchpad 7.3 px", 400, 1, touchpadStep)
	f.settle(t)
	p := f.v.pages
	num, denom := widget.DeviceScaleOf(p.scroll)
	checked := 0
	for i, slot := range p.slots {
		if !p.drawn[i] {
			continue
		}
		checked++
		box, got := render.MapRect(slot.Bounds(), render.DeviceScale{Num: num, Denom: denom}), p.tile(i).Rect.Size()
		if got.X != box.W || got.Y > box.H {
			t.Errorf("page %d draws at %v, want its slot's %dx%d device px, as wide and no taller", i+1, got, box.W, box.H)
		}
	}
	if checked < 2 {
		t.Fatalf("%d pages drawn after scrolling, want those near the view", checked)
	}
	if got := treetest.Max(s, func(fr treetest.FrameStat) uint64 { return fr.Bytes }); testbuild.AllocBudgetsHold && got > 1<<20 {
		t.Errorf("a scrolling frame allocates up to %d bytes, budget 1 MiB: no page's raster", got)
	}
}

// longSource is Go source of n short lines: past TextBytes at 5,000.
func longSource(n int) []byte {
	var b bytes.Buffer
	for i := range n {
		fmt.Fprintf(&b, "x := %d // line\n", i)
	}
	return b.Bytes()
}

// shows reports whether a label in the view reads text.
func shows(v *View, text string) bool {
	for _, l := range treetest.All[*widget.Label](v.Root()) {
		if l.Text() == text {
			return true
		}
	}
	return false
}

// TestQuicklookScrollsALongTextFile is the gate for a text file in Quick
// Look at the owner's laptop size: a 5,000-line file scrolls with the
// wheel and with Page Down, each step moving the pixels on show and
// painting no more than a quarter of the view, and paged to its end it
// says only the first TextBytes of it show. A file read whole says
// nothing of the kind. It counts work, never time.
func TestQuicklookScrollsALongTextFile(t *testing.T) {
	dir := t.TempDir()
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, "long.go"), longSource(5000)))
	if got := f.v.Renderer(); got != Text {
		t.Fatalf("a long Go file shows as %v", got)
	}
	view := f.d.DeviceRect(f.v.code.Bounds())
	check := func(name string, i int, st treetest.FrameStat) {
		t.Helper()
		if st.Moves != 1 || st.Copied != 1 || st.Painted == 0 || st.Painted > view.W*view.H/4 {
			t.Errorf("%s step %d copied %d of %d moves and painted %d device px, want the move copied and at most a quarter of the %v view painted", name, i, st.Copied, st.Moves, st.Painted, view)
		}
	}
	for i, st := range f.d.Run(t, "wheel", 20, func(int) { f.v.code.ScrollBy(0, 1) }).Frames {
		check("wheel", i, st)
	}
	more := i18n.T("preview-text-more", i18n.Str("size", ByteSize(TextBytes)))
	for i := range 200 {
		if shows(f.v, more) {
			break
		}
		if !f.v.Key(xkb.KeyPageDown) {
			t.Fatal("Page Down is not the text's")
		}
		st := f.d.Frame(t)
		if st.Moves != 1 || st.Copied != 1 {
			t.Errorf("page %d copied %d of %d moves, want the move copied", i, st.Copied, st.Moves)
		}
	}
	if !shows(f.v, more) {
		t.Fatalf("paged to its end, the file cut at %d bytes does not say %q", TextBytes, more)
	}
	f.d.CheckWhole(t)

	whole := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, "short.go"), longSource(200)))
	for range 20 {
		whole.v.Key(xkb.KeyPageDown)
		whole.d.Frame(t)
	}
	if shows(whole.v, more) {
		t.Errorf("a file read whole says %q", more)
	}
}

// codeMarkdown is Markdown of a heading over one Go block of n lines.
func codeMarkdown(n int) []byte {
	var b bytes.Buffer
	b.WriteString("# Code\n\n```go\n")
	for i := range n {
		fmt.Fprintf(&b, "x%d := \"line\" // %d\n", i, i)
	}
	b.WriteString("```\n")
	return b.Bytes()
}

// codeHeavyMarkdown is a Markdown document of the TextBytes a preview
// reads, of sections of a heading, a line of text and a Go block.
func codeHeavyMarkdown() []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < TextBytes; i++ {
		fmt.Fprintf(&b, "## Section %d\n\nThe code of section %d:\n\n```go\nfunc section%d() {\n", i+1, i+1, i+1)
		for l := range 24 {
			fmt.Fprintf(&b, "\tx := %d // a line of the block\n", l)
		}
		b.WriteString("}\n```\n\n")
	}
	return b.Bytes()
}

// TestQuicklookShowsAMarkdownFileAtTheViewsCost is the gate for a
// Markdown file in Quick Look at the owner's laptop size: showing the 64
// KiB document lays out as many rows as showing its first tenth, the
// rows its view reaches and a small part of the file, and its first
// frame allocates within a fixed budget either way, so no part of it
// follows the file's length. It counts work, never time.
func TestQuicklookShowsAMarkdownFileAtTheViewsCost(t *testing.T) {
	dir := t.TempDir()
	long := longMarkdown()
	tenth := long[:len(long)/10+bytes.Index(long[len(long)/10:], []byte("## "))]
	// The first frame of the first document a process shows pays the
	// stylesheet's and the font's own setup, which both files would
	// otherwise be measured with: one document's is drawn and forgotten
	// first.
	warm := openFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, "warm.md"), long[:300]))
	warm.d.Frame(t)
	type opened struct {
		laid, rows int
		first      treetest.FrameStat
	}
	open := func(name string, data []byte) opened {
		f := openFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, name), data))
		first := f.d.Frame(t)
		f.settle(t)
		return opened{laid: f.v.markdown.Laid(), rows: f.v.markdown.Document().Rows(), first: first}
	}
	big, small := open("long.md", long), open("tenth.md", tenth)
	if big.laid != small.laid || big.laid == 0 || big.laid > big.rows/4 {
		t.Errorf("showing %d rows laid out %d and its tenth of %d rows laid out %d, want as many, at most a quarter of the file's", big.rows, big.laid, small.rows, small.laid)
	}
	for _, o := range []struct {
		name string
		doc  opened
	}{{"the 64 KiB file", big}, {"its tenth", small}} {
		if testbuild.AllocBudgetsHold && o.doc.first.Bytes > firstFrameBudget {
			t.Errorf("%s's first frame allocates %d bytes over a budget of %d", o.name, o.doc.first.Bytes, firstFrameBudget)
		}
	}
}

// firstFrameBudget is the most the first frame of a Markdown document's
// head may allocate, whatever the head's length.
const firstFrameBudget = 4 << 20

// TestQuicklookScrollsALongMarkdownFile is the gate for scrolling a long
// Markdown file, text or code heavy, in Quick Look at the owner's laptop
// size: every wheel step moves the view, and a step that lays no row out
// copies the pixels on show and paints but a fraction of the view, while
// one that lays the next rows out paints no more than the view; over the
// twenty steps the two together paint a fraction of the twenty views a
// repaint each would. Paged to its end it has shown every row of the
// head it holds and says, after the last, that only that head shows. It
// counts work, never time.
func TestQuicklookScrollsALongMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	more := i18n.T("preview-text-more", i18n.Str("size", ByteSize(TextBytes)))
	for name, data := range map[string][]byte{"long.md": longMarkdown(), "code.md": codeHeavyMarkdown()} {
		f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, name), data))
		if got := f.v.Renderer(); got != Markdown {
			t.Fatalf("%s shows as %v", name, got)
		}
		rows := f.v.markdown.Document().Rows()
		seen := make([]bool, rows)
		mark := func() {
			from, to := f.v.markdown.Shown()
			for i := from; i < to; i++ {
				seen[i] = true
			}
		}
		mark()
		view := f.d.DeviceRect(f.v.markdown.Scroll().Bounds())
		area := view.W * view.H
		painted := 0
		s := f.v.markdown.Scroll()
		for i := range 20 {
			_, before := s.Offset()
			s.ScrollBy(0, 1)
			st := f.d.Frame(t)
			if _, after := s.Offset(); after == before {
				t.Errorf("%s: wheel step %d does not move the view", name, i)
			}
			if st.Painted > area {
				t.Errorf("%s: wheel step %d painted %d device px, more than the %v view", name, i, st.Painted, view)
			}
			// A step copies the pixels on show when the rows the last one
			// laid out left its next frame free to; either way it paints
			// but the strip it exposed, and a copied move always does.
			if st.Copied == 1 && (st.Painted == 0 || st.Painted > area/5) {
				t.Errorf("%s: wheel step %d copied its move and painted %d device px, want under a fifth of the %v view", name, i, st.Painted, view)
			}
			if painted += st.Painted; painted > 12*area {
				t.Errorf("%s: 20 wheel steps painted %d device px, over the 12 %v views a repaint each would have", name, painted, view)
				break
			}
			mark()
		}
		for range 2000 {
			mark()
			if !f.v.Key(xkb.KeyPageDown) {
				break
			}
			f.d.Frame(t)
		}
		f.settle(t)
		mark()
		for i, ok := range seen {
			if !ok {
				t.Errorf("%s: paged to its end, row %d of %d never showed", name, i, rows)
				break
			}
		}
		_, to := f.v.markdown.Shown()
		blocks := f.v.markdown.Document().Blocks()
		r := f.v.markdown.Scroll().AxisRange(widget.Column)
		if note, ok := blocks[len(blocks)-1].(uidoc.Note); !ok || note.Text != more || to != rows || r.Offset != r.Total-r.Page {
			t.Errorf("%s: paged to its end it shows rows to %d of %d from %d of %d, its last block %#v, want the note %q", name, to, rows, r.Offset, r.Total-r.Page, blocks[len(blocks)-1], more)
		}
	}
}

// TestQuicklookShowsALongCodeBlockAtTheViewsCost is the gate for a code
// block in a Markdown file: its first frame shapes the lines in view, as
// many for 2,000 lines as for 200, and paging through it shapes each
// line once and hands its highlighter each line about once, not every
// line above on each frame. It counts work, never time.
func TestQuicklookShowsALongCodeBlockAtTheViewsCost(t *testing.T) {
	dir := t.TempDir()
	open := func(n int) *frameLook {
		return newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, fmt.Sprintf("code%d.md", n)), codeMarkdown(n)))
	}
	short, long := open(200), open(2000)
	shortShaped, _ := short.v.markdown.CodeWork()
	shaped, lexed := long.v.markdown.CodeWork()
	if shaped != shortShaped || shaped == 0 || shaped >= 200 || lexed > shaped {
		t.Errorf("2,000 lines shaped %d and lexed %d, 200 lines shaped %d; want as many shaped, the lines in view", shaped, lexed, shortShaped)
	}
	for range 200 {
		if !long.v.Key(xkb.KeyPageDown) {
			break
		}
		long.d.Frame(t)
	}
	long.settle(t)
	shaped, lexed = long.v.markdown.CodeWork()
	if shaped < 1900 || shaped > 2100 || lexed > shaped+64 {
		t.Errorf("paging through 2,000 lines shaped %d and lexed %d, want each line shaped and lexed about once", shaped, lexed)
	}
}

// longCSV is a CSV of the TextBytes a preview reads: a header over rows
// of two numbers.
func longCSV() []byte {
	var b bytes.Buffer
	b.WriteString("name,size\n")
	for i := 0; b.Len() < TextBytes; i++ {
		fmt.Fprintf(&b, "row-%d,%d\n", i, i*7)
	}
	return b.Bytes()
}

// TestQuicklookShowsATableAtTheViewsCost is the gate for a table in
// Quick Look at the owner's laptop size: showing the 64 KiB table builds
// as many row widgets as showing its first tenth, the rows its view
// reaches and a small part of the file, so the count does not follow the
// file, and its first frame allocates within a fixed budget either way.
// It counts work, never time.
func TestQuicklookShowsATableAtTheViewsCost(t *testing.T) {
	dir := t.TempDir()
	long := longCSV()
	tenth := long[:bytes.LastIndexByte(long[:len(long)/10], '\n')+1]
	warm := openFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, "warm.csv"), []byte("a,b\n1,2\n")))
	warm.d.Frame(t)
	type opened struct {
		built, rows int
		first       treetest.FrameStat
	}
	open := func(name string, data []byte) opened {
		f := openFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(dir, name), data))
		first := f.d.Frame(t)
		f.settle(t)
		return opened{built: len(treetest.All[widget.Widget](f.v.table)), rows: f.v.table.Rows(), first: first}
	}
	big, small := open("long.csv", long), open("tenth.csv", tenth)
	if big.built != small.built || big.built == 0 || big.built > big.rows/4 {
		t.Errorf("showing %d rows built %d widgets and its tenth of %d rows built %d, want as many, at most a quarter of the file's", big.rows, big.built, small.rows, small.built)
	}
	for _, o := range []struct {
		name string
		doc  opened
	}{{"the 64 KiB table", big}, {"its tenth", small}} {
		if testbuild.AllocBudgetsHold && o.doc.first.Bytes > firstFrameBudget {
			t.Errorf("%s's first frame allocates %d bytes over a budget of %d", o.name, o.doc.first.Bytes, firstFrameBudget)
		}
	}
}

// TestQuicklookScrollsThroughALongTable is the gate for a table in Quick
// Look: scrolled a page at a time, every frame builds but the rows that
// came into view, the widgets on the table never grow past the rows the
// view and its margin show, and paged to its end the last row the head
// holds shows. It counts work, never time.
func TestQuicklookScrollsThroughALongTable(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[0], writeFile(t, filepath.Join(t.TempDir(), "long.csv"), longCSV()))
	if got := f.v.Renderer(); got != Table {
		t.Fatalf("a long CSV shows as %v", got)
	}
	rows := f.v.table.Rows()
	if rows < 1000 {
		t.Fatalf("the table holds %d rows, too few to gate a scroll", rows)
	}
	last := f.v.table.Row(rows - 1)
	showsLast := func() bool {
		shown := map[string]bool{}
		for _, l := range treetest.All[*widget.Label](f.v.table) {
			shown[l.Text()] = true
		}
		for _, cell := range last {
			if cell != "" && !shown[cell] {
				return false
			}
		}
		return true
	}
	budget := len(treetest.All[widget.Widget](f.v.table))
	list := f.v.table.List()
	for range rows {
		if showsLast() {
			break
		}
		list.ScrollBy(0, 40)
		f.d.Frame(t)
		if n := len(treetest.All[widget.Widget](f.v.table)); n > 2*budget {
			t.Fatalf("a page down builds %d widgets against the %d the table showed: the table follows its rows, not the view", n-budget, budget)
		}
	}
	if !showsLast() {
		t.Errorf("paged to its end, the table's last row %q does not show", last)
	}
}

// TestQuicklookShowsASpecimenAtTheViewsCost is the gate for a font's
// specimen in Quick Look: its one page, which the helper lays out and
// draws, draws at its slot's width in device pixels, so it shows one
// pixel for one. It counts work, never time.
func TestQuicklookShowsASpecimenAtTheViewsCost(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "Inter.ttf"), lysinter.Regular))
	if f.v.Renderer() != Font || f.v.Pages() != 1 || !f.v.PageDrawn(0) {
		t.Fatalf("a font shows as %v of %d pages, drawn %v, want its one page drawn", f.v.Renderer(), f.v.Pages(), f.v.PageDrawn(0))
	}
	p := f.v.pages
	num, denom := widget.DeviceScaleOf(p.scroll)
	if box, got := render.MapRect(p.slots[0].Bounds(), render.DeviceScale{Num: num, Denom: denom}), p.tile(0).Rect.Size(); got.X != box.W || got.Y > box.H {
		t.Errorf("the specimen draws at %v, want its slot's %dx%d device px", got, box.W, box.H)
	}
}

// TestQuicklookShowsACollectionsSpecimenAtTheViewsCost is the gate for
// a font of many styles: the helper draws the pages of the styles near
// the view, not every one of its FontStyles, and scrolling through
// them no frame allocates a page's raster. It counts work, never time.
func TestQuicklookShowsACollectionsSpecimenAtTheViewsCost(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "Many.ttc"), manyStyles(t)))
	if f.v.Renderer() != Font || f.v.Pages() != docrender.FontStyles {
		t.Fatalf("a collection shows as %v of %d pages, want %d", f.v.Renderer(), f.v.Pages(), docrender.FontStyles)
	}
	f.checkDrawnNear(t, "opened")
	drawn := 0
	for i := range f.v.Pages() {
		if f.v.PageDrawn(i) {
			drawn++
		}
	}
	if drawn == 0 || drawn*4 >= docrender.FontStyles {
		t.Fatalf("the specimen's first frames drew %d of its %d pages, want those near the view", drawn, docrender.FontStyles)
	}
	s := f.scrolling(t, "touchpad 7.3 px", 200, 1, touchpadStep)
	f.settle(t)
	f.checkDrawnNear(t, "scrolled")
	if got := treetest.Max(s, func(fr treetest.FrameStat) uint64 { return fr.Bytes }); testbuild.AllocBudgetsHold && got > 1<<20 {
		t.Errorf("a scrolling frame allocates up to %d bytes, budget 1 MiB: no page's raster", got)
	}
}

// solidPicture is a 300x200 PNG of one color.
func solidPicture(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return pngData(t, img)
}

// middle is the color the window shows at the middle of w.
func (f *frameLook) middle(t *testing.T, w interface{ Bounds() render.Rect }) color.RGBA {
	t.Helper()
	b := w.Bounds()
	at := render.Rect{X: b.X + b.W/2, Y: b.Y + b.H/2, W: 1, H: 1}
	img := f.d.Shown(t, at)
	return img.RGBAAt(img.Bounds().Min.X, img.Bounds().Min.Y)
}

// Stepping from one picture to the next holds the first while the next
// loads, no frame showing the next one's icon, then dissolves it into
// the next: the frames of the fade mix the two, and the fade ends on
// the next alone. A load that lands before the frame that keeps what
// showed waits for it, and dissolves in too.
func TestQuicklookDissolvesFromOnePictureIntoTheNext(t *testing.T) {
	for _, mode := range treetest.ReportModes() {
		t.Run(mode.String(), func(t *testing.T) {
			dir := t.TempDir()
			red := writeFile(t, filepath.Join(dir, "red.png"), solidPicture(t, color.NRGBA{R: 220, A: 255}))
			blue := writeFile(t, filepath.Join(dir, "blue.png"), solidPicture(t, color.NRGBA{B: 220, A: 255}))
			f := newFrameLook(t, mode, treetest.ReportSizes[1], red)
			if got := f.middle(t, f.v.picture); got.R != 220 || got.B != 0 {
				t.Fatalf("red.png shows %v at its middle", got)
			}
			f.v.Show(blue)
			f.d.Frame(t)
			if got := f.middle(t, f.v.picture); got.R != 220 || got.B != 0 || len(treetest.All[*widget.Icon](f.v.visual)) != 0 {
				t.Errorf("while blue.png loads the window shows %v, want red.png held and no icon", got)
			}
			f.idle()
			if f.v.Renderer() != Image || !f.v.fade.Fading() {
				t.Fatalf("blue.png shows as %v, fading %v; want a picture dissolving in", f.v.Renderer(), f.v.fade.Fading())
			}
			mixed := false
			for range 2 * int(crossfade/(time.Second/120)) {
				f.d.Frame(t)
				got := f.middle(t, f.v.picture)
				mixed = mixed || got.R > 0 && got.B > 0
				if !f.v.fade.Fading() {
					break
				}
			}
			if !mixed {
				t.Error("no frame of the fade mixed red.png and blue.png")
			}
			f.settle(t)
			if got := f.middle(t, f.v.picture); got.R != 0 || got.B != 220 || f.v.fade.Fading() {
				t.Errorf("after the fade the window shows %v, fading %v; want blue.png alone", got, f.v.fade.Fading())
			}

			f.v.Show(red)
			f.idle()
			if f.v.Renderer() != Loading {
				t.Fatalf("red.png landed before a frame kept blue.png showing: it shows as %v", f.v.Renderer())
			}
			f.d.Frame(t)
			f.d.Frame(t)
			if f.v.Renderer() != Image || !f.v.fade.Fading() {
				t.Errorf("red.png landed fast shows as %v, fading %v; want it dissolving in once blue.png was kept", f.v.Renderer(), f.v.fade.Fading())
			}
			f.settle(t)
			if got := f.middle(t, f.v.picture); got.R != 220 || got.B != 0 {
				t.Errorf("after the second fade the window shows %v, want red.png alone", got)
			}
		})
	}
}

// A load that takes past holding gives way to the next file's icon, and
// what showed lets its pixels go; a view showing nothing shows a file's
// icon while it first loads.
func TestQuicklookShowsTheIconOfAFileStillLoadingOnceHoldingRunsOut(t *testing.T) {
	dir := t.TempDir()
	red := writeFile(t, filepath.Join(dir, "red.png"), solidPicture(t, color.NRGBA{R: 220, A: 255}))
	note := writeFile(t, filepath.Join(dir, "note.txt"), []byte("note"))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], red)
	f.v.Show(note)
	frames := int(holding / (time.Second / 120))
	for range frames - 2 {
		f.d.Frame(t)
	}
	if n := len(treetest.All[*widget.Icon](f.v.visual)); n != 0 || f.h.src.Pictures.Held() == 0 {
		t.Fatalf("before holding ran out the view shows %d icons, its picture holding %d bytes; want red.png held", n, f.h.src.Pictures.Held())
	}
	f.d.Settle(t, 4)
	if n := len(treetest.All[*widget.Icon](f.v.visual)); n != 1 || len(treetest.All[*widget.ImageView](f.v.visual)) != 0 {
		t.Errorf("once holding ran out the view shows %d icons and its picture, want note.txt's icon alone", n)
	}
	if held := f.h.src.Pictures.Held(); held != 0 {
		t.Errorf("once holding ran out red.png holds %d bytes", held)
	}
	f.idle()
	if f.v.Renderer() != Text {
		t.Errorf("note.txt shows as %v, want text", f.v.Renderer())
	}

	f.v.Close()
	f.v.Show(red)
	if n := len(treetest.All[*widget.Icon](f.v.visual)); n != 1 {
		t.Errorf("a closed view loading red.png shows %d icons, want its icon", n)
	}
}
