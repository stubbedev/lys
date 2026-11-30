package preview

import (
	"bytes"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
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
	spawned []func()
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

func newFrameLook(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, path string) *frameLook {
	t.Helper()
	treetest.PinFrameClock(t)
	h := newHarness(t)
	h.src.Documents = dochelper.Opener(dochelpertest.Installed(t))
	box := image.Pt(size.W*85/100, size.H*85/100-56)
	f := &frameLook{h: h, d: treetest.NewFrames(mode)}
	f.v = h.view(func(c *Config) {
		c.Bare, c.Pages, c.Image, c.Text = true, true, box, image.Pt(min(box.X, 720), box.Y)
		c.Spawn = func(fn func()) { f.spawned = append(f.spawned, fn) }
	})
	root := widget.NewBox(widget.Column, 0, 0)
	root.AttachStylesheet(apptheme.New(config.Defaults()).Sheet)
	root.Append(f.v.Root(), true)
	f.v.Show(path)
	f.idle()
	if f.v.Renderer() == Loading {
		t.Fatalf("Quick Look still loads %s", path)
	}
	natural := widget.SizeWithinAsChild(root, widget.Size{W: size.W, H: size.H})
	f.d.Start(t, root, natural.W, natural.H, size.Num, render.Color(0xff1e1e2e))
	f.settle(t)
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
	case Document:
		return f.v.pages.scroll
	case Markdown:
		return f.v.markdown.scroll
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
		box, got := render.MapRect(slot.Bounds(), num, denom), p.tile(i).Rect.Size()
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
