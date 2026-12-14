package quicklook

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/shell/filebrowser/browsertest"
)

// bands is how many documents the document tests show, each a letter
// page blank but for one black band across it, the band its own.
const bands = 5

// bandPDF is a one-page letter PDF black across the band'th of bands
// horizontal bands, counted from the top, and white elsewhere.
func bandPDF(band int) []byte {
	const w, h = 612, 792
	bh := h / bands
	content := fmt.Sprintf("0 0 0 rg 0 %d %d %d re f\n", h-(band+1)*bh, w, bh)
	var b bytes.Buffer
	var offsets []int
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Contents 4 0 R >>", w, h))
	obj(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

// documentHarness is Quick Look showing documents' pages, read through
// the test binary as lys-docthumb, as the file browser's does.
func documentHarness(t *testing.T) *harness {
	t.Helper()
	src := preview.Sources{MIME: browsertest.MIME(t), Pictures: preview.NewPictures(preview.PictureBudget), Documents: dochelper.Opener(dochelpertest.Installed(t))}
	return newHarness(t, options{pages: true, load: func(ctx context.Context, req preview.Request) preview.Content {
		return preview.Load(ctx, src, req)
	}})
}

// drawn hosts w's root in a window drawn in mode at the size Quick Look
// opened it.
func drawn(t *testing.T, w *fakeWindow, mode treetest.DrawMode) *treetest.Frames {
	t.Helper()
	d := treetest.NewFrames(mode)
	d.Start(t, w.cfg.Root, int(w.cfg.Width), int(w.cfg.Height), 120, render.Color(0xff1e1e2e))
	return d
}

// settle draws d's frames, with what Quick Look spawned and invoked run
// between them, until a frame paints nothing and nothing is left to
// run.
func (h *harness) settle(d *treetest.Frames) {
	h.t.Helper()
	for range 400 {
		h.work.Wait()
		h.mu.Lock()
		idle := len(h.queue) == 0
		h.mu.Unlock()
		h.pump()
		if st := d.Frame(h.t); idle && st.Painted == 0 && !d.Busy() {
			return
		}
	}
	h.t.Fatal("Quick Look still draws after 400 frames")
}

// checkBand fails unless the first page Quick Look shows is drawn as
// the band'th document: its band black and the others white, sampled at
// the middle of each band.
func (h *harness) checkBand(d *treetest.Frames, name string, band int) {
	h.t.Helper()
	v := h.q.View()
	if v.Renderer() != preview.Document || !v.PageDrawn(0) {
		h.t.Errorf("%s shows as %v with its first page drawn %v, want the page drawn", name, v.Renderer(), v.PageDrawn(0))
		return
	}
	slot := treetest.WithClass(v.Root(), "preview-page")[0].(widget.Boundser)
	img := d.Shown(h.t, slot.Bounds())
	b := img.Bounds()
	for i := range bands {
		at := img.RGBAAt(b.Min.X+b.Dx()/2, b.Min.Y+(2*i+1)*b.Dy()/(2*bands))
		dark := at.R < 64 && at.G < 64 && at.B < 64
		white := at.R > 240 && at.G > 240 && at.B > 240
		if i == band && !dark || i != band && !white {
			h.t.Errorf("%s's page shows %v in the middle of band %d of %d over %v, want its band %d black and the rest white", name, at, i+1, bands, b, band+1)
		}
	}
}

// Quick Look draws every document it shows: stepping through PDFs of
// one page size in one window, each shows its own page, and a PDF
// opened again after them, in a window of its own, shows its page
// again. Each page's slot laid out as the last document's did, so the
// scroll's range did not move and the page waited white for a range
// change that never came.
func TestQuicklookDrawsEachDocumentItShows(t *testing.T) {
	modes := []treetest.DrawMode{treetest.DrawRaster}
	if gputest.Enabled() {
		modes = append(modes, treetest.DrawGPU)
	}
	for _, mode := range modes {
		t.Run(mode.String(), func(t *testing.T) {
			h := documentHarness(t)
			paths := make([]string, bands)
			for i := range paths {
				paths[i] = h.write(fmt.Sprintf("band%d.pdf", i+1), bandPDF(i))
			}
			d := drawn(t, h.open(paths[0]), mode)
			h.settle(d)
			h.checkBand(d, "band1.pdf", 0)
			for i := 1; i < bands; i++ {
				h.q.Show(Item{Path: paths[i]})
				h.settle(d)
				h.checkBand(d, fmt.Sprintf("band%d.pdf stepped to", i+1), i)
			}
			h.q.Close()
			h.pump()
			d = drawn(t, h.open(paths[0]), mode)
			h.settle(d)
			h.checkBand(d, "band1.pdf opened again", 0)
		})
	}
}

// readingPDF is docrender's reading.pdf: three letter pages of text,
// the first linking to the third over its second line and out to
// https://example.org/ over its third, "needle" once on the second
// page and twice on the third.
func readingPDF(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "desktop", "docrender", "testdata", "reading.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// pagePoint is the point the middle of box, in the points of a letter
// page, shows at on slot.
func pagePoint(slot widget.Boundser, box dochelper.Box) widget.Point {
	b := slot.Bounds()
	return widget.Point{X: b.X + int((box.X0+box.X1)/2*float64(b.W)/612), Y: b.Y + int((box.Y0+box.Y1)/2*float64(b.H)/792)}
}

// A link on a document's page in Quick Look opens out of the document
// through the host, or scrolls to the page it leads to; a click off the
// links does neither.
func TestQuicklookFollowsADocumentsLinks(t *testing.T) {
	h := documentHarness(t)
	w := h.open(h.write("reading.pdf", readingPDF(t)))
	d := drawn(t, w, treetest.DrawRaster)
	h.settle(d)
	slot := treetest.WithClass(w.cfg.Root, "preview-page")[0].(widget.Boundser)
	scroll := treetest.WithClass(w.cfg.Root, "preview-pages")[0].(*widget.Scroll)
	r := w.router
	click := func(p widget.Point) {
		r.Move(p)
		r.Press(widget.BTNLeft, p, 0, widget.NoInputTime)
		r.Release(widget.BTNLeft, p, widget.NoInputTime)
		h.settle(d)
	}
	click(pagePoint(slot, dochelper.Box{X0: 72, Y0: 40, X1: 140, Y1: 60}))
	if len(h.uris) != 0 || scroll.AxisRange(widget.Column).Offset != 0 {
		t.Fatalf("a click off the links opened %q and scrolled to %d", h.uris, scroll.AxisRange(widget.Column).Offset)
	}
	click(pagePoint(slot, dochelper.Box{X0: 72, Y0: 104, X1: 300, Y1: 126}))
	if !slices.Equal(h.uris, []string{"https://example.org/"}) || !h.q.Shown() {
		t.Errorf("the link out opened %q, Quick Look shown %v", h.uris, h.q.Shown())
	}
	click(pagePoint(slot, dochelper.Box{X0: 72, Y0: 80, X1: 300, Y1: 102}))
	if off := scroll.AxisRange(widget.Column).Offset; off < 2*slot.Bounds().H || !h.q.View().PageDrawn(2) {
		t.Errorf("the link to page 3 scrolled to %d past pages %d px tall, page 3 drawn %v", off, slot.Bounds().H, h.q.View().PageDrawn(2))
	}
}

// Ctrl+F in Quick Look gives the find bar's field the keyboard, F3
// steps to the matches typed into it, and Escape ends the search before
// a second one closes Quick Look.
func TestQuicklookFindsInADocument(t *testing.T) {
	h := documentHarness(t)
	w := h.open(h.write("reading.pdf", readingPDF(t)))
	d := drawn(t, w, treetest.DrawRaster)
	h.settle(d)
	w.key('f', app.ModCtrl)
	field, ok := w.router.Focused().(*widget.Entry)
	if !ok {
		t.Fatalf("Ctrl+F gave the keyboard to %T", w.router.Focused())
	}
	for _, c := range "needle" {
		w.router.Type(c)
	}
	w.key(xkb.KeySpace, 0)
	if !h.q.Shown() || len(h.arrows) != 0 {
		t.Fatal("Space typed into the find field closed Quick Look or stepped")
	}
	for _, step := range []struct {
		sym            xkb.Keysym
		mods           app.Mods
		match, matches int64
	}{
		{xkb.KeyF3, 0, 1, 1},
		{'g', app.ModCtrl, 1, 2},
		{xkb.KeyF3, 0, 2, 2},
		{'g', app.ModCtrl | app.ModShift, 1, 2},
	} {
		want := i18n.T("preview-find-match", i18n.Int("match", step.match), i18n.Int("matches", step.matches))
		w.key(step.sym, step.mods)
		waittest.UntilShowing(t, func() bool {
			h.work.Wait()
			h.pump()
			d.Frame(t)
			return slices.Contains(treetest.Labels(w.cfg.Root), want)
		}, "the find bar reading "+want, func() string { return fmt.Sprint(treetest.Labels(w.cfg.Root)) })
	}
	if field.Text() != "needle" {
		t.Errorf("the field holds %q", field.Text())
	}
	w.key(xkb.KeyEscape, 0)
	if !h.q.Shown() || h.closed != 0 {
		t.Fatal("Escape with a search open closed Quick Look")
	}
	w.key(xkb.KeyEscape, 0)
	if h.q.Shown() || h.closed != 1 {
		t.Error("Escape with no search open left Quick Look open")
	}
}

// A click on a message's attachment in Quick Look shows the attachment
// in its place, the window titled with its name; Escape goes back to
// the message, titled with its name again, and only a second Escape
// closes Quick Look.
func TestQuicklookOpensAMessagesAttachment(t *testing.T) {
	h := documentHarness(t)
	eml := h.write("notes.eml", mailtest.Attaching("notes.txt", "text/plain", []byte("Attached notes")))
	w := h.open(eml)
	d := drawn(t, w, treetest.DrawRaster)
	h.settle(d)
	c := dochelper.NewClient(dochelper.Starter(dochelpertest.Installed(t), dochelper.Serving{Memory: dochelper.ReadingMemory}), h.q.View().Opened(), dochelper.RequestTimeout, time.Now)
	defer c.Close()
	info, err := c.Info()
	if err != nil {
		t.Fatal(err)
	}
	links, err := c.Links(0)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(links, func(l dochelper.Link) bool { return l.Attachment != "" })
	if i < 0 {
		t.Fatalf("the message links %+v, want its attachment", links)
	}
	slot := treetest.WithClass(w.cfg.Root, "preview-page")[0].(widget.Boundser)
	b, box, size := slot.Bounds(), links[i].Box, info.Sizes[0]
	at := widget.Point{X: b.X + int((box.X0+box.X1)/2*float64(b.W)/size.W), Y: b.Y + int((box.Y0+box.Y1)/2*float64(b.H)/size.H)}
	w.router.Move(at)
	w.router.Press(widget.BTNLeft, at, 0, widget.NoInputTime)
	w.router.Release(widget.BTNLeft, at, widget.NoInputTime)
	h.settle(d)
	if v := h.q.View(); v.Renderer() != preview.Text || w.title != "notes.txt" {
		t.Fatalf("the attachment shows as %v in a window titled %q, want notes.txt's text", v.Renderer(), w.title)
	}
	w.key(xkb.KeyEscape, 0)
	h.settle(d)
	if !h.q.Shown() || h.q.View().Path() != eml || w.title != "notes.eml" {
		t.Fatalf("Escape on the attachment left Quick Look shown %v on %s titled %q, want the message", h.q.Shown(), h.q.View().Path(), w.title)
	}
	w.key(xkb.KeyEscape, 0)
	if h.q.Shown() {
		t.Error("Escape on the message left Quick Look open")
	}
}
