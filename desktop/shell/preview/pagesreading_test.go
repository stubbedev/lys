package preview

import (
	"errors"
	"image"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/iwa/iwatest"
	"github.com/stubbedev/lys/lib/metafile/metafiletest"
	"github.com/stubbedev/lys/lib/plist/plisttest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/folio/doc/epstest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/certtest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/icstest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/mailtest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/odptest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/odstest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/odttest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/ppttest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/rtftest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/vcftest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/webarchivetest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/wordtest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/xlsbtest"
	"github.com/stubbedev/lys/lib/third_party/folio/html/xlstest"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// readingLook is a frame look showing docrender's reading.pdf: three
// pages of text, the first linking to the third and out to
// https://example.org/, "needle" once on the second and twice on the
// third.
func readingLook(t *testing.T, edits ...func(*Config)) *frameLook {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docrender", "testdata", "reading.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "reading.pdf"), data), edits...)
}

// pointer is a router over the card, the real input path.
func (f *frameLook) pointer() *widget.Router { return &widget.Router{Root: f.root} }

// at is the logical point the middle of box on page shows at.
func (f *frameLook) at(page int, box dochelper.Box) widget.Point {
	x, y := f.v.pages.slots[page].viewAt((box.X0+box.X1)/2, (box.Y0+box.Y1)/2)
	return widget.Point{X: int(x), Y: int(y)}
}

// click presses and releases the pointer at p.
func click(r *widget.Router, p widget.Point) {
	r.Move(p)
	r.Press(widget.BTNLeft, p, 0, widget.NoInputTime)
	r.Release(widget.BTNLeft, p, widget.NoInputTime)
}

// marked is how many character boxes page marks.
func (f *frameLook) marked(page int) int {
	n := 0
	f.v.pages.marks(page).Each(f.v.pages.read[page].text, widget.Current().Accent, func(dochelper.Box, render.Color) { n++ })
	return n
}

// A page drawn has its text and its links read with it; a page too far
// from the viewport to draw has neither.
func TestAPageDrawnHasItsTextAndLinksRead(t *testing.T) {
	f := readingLook(t)
	p := f.v.pages
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the first page drew without its text")
	}
	if got := first.text.Text(first.text.Find("Reading test, page one")[0]); got != "Reading test, page one" {
		t.Errorf("the first page reads %q", got)
	}
	if len(first.links) != 2 || first.links[0].Page != 2 || first.links[1].URI != "https://example.org/" {
		t.Errorf("the first page leads %+v, want to page 3 and to https://example.org/", first.links)
	}
	for i := range p.Pages() {
		if _, read := p.read[i]; read != p.Drawn(i) {
			t.Errorf("page %d drawn %v has its text read %v", i+1, p.Drawn(i), read)
		}
	}
}

// A drag over a page's text selects it, marks it and is the selection
// the window copies from the page pressed; a click lets it go.
func TestADragSelectsAPagesTextForTheWindowToCopy(t *testing.T) {
	f := readingLook(t)
	text := f.v.pages.read[0].text
	r := f.pointer()
	from, to := f.at(0, text.Char(0).Box), f.at(0, text.Char(len("Reading test")-1).Box)
	r.Move(from)
	r.Press(widget.BTNLeft, from, 0, widget.NoInputTime)
	r.Move(to)
	r.Release(widget.BTNLeft, to, widget.NoInputTime)
	sel, ok := r.Focused().(widget.SelectedTexter)
	if !ok {
		t.Fatalf("the press focused %T, which has no selection to copy", r.Focused())
	}
	if got, ok := sel.SelectedText(); !ok || got != "Reading test" {
		t.Fatalf("the drag selected %q, %v", got, ok)
	}
	if n := f.marked(0); n != len("Reading test") {
		t.Errorf("the selection marks %d boxes", n)
	}
	if len(f.opened) != 0 {
		t.Errorf("a drag opened %q", f.opened)
	}
	click(r, from)
	if got, ok := sel.SelectedText(); ok || got != "" || f.marked(0) != 0 {
		t.Errorf("a click keeps %q selected, %d boxes marked", got, f.marked(0))
	}
	r.Move(from)
	r.Press(widget.BTNLeft, from, 0, widget.NoInputTime)
	r.Move(widget.Point{X: from.X + 2, Y: from.Y})
	r.Release(widget.BTNLeft, from, widget.NoInputTime)
	if got, ok := sel.SelectedText(); ok {
		t.Errorf("a press moving within the slop selected %q", got)
	}
}

// A link on a page shows the hand and where it leads, and a click on it
// opens it out of the document or scrolls to its page; a click off the
// links goes nowhere.
func TestALinkOnAPageLeadsToItsPageOrOutOfTheDocument(t *testing.T) {
	f := readingLook(t)
	p := f.v.pages
	links := p.read[0].links
	r := f.pointer()
	click(r, f.at(0, p.read[0].text.Char(0).Box))
	if len(f.opened) != 0 || p.scroll.AxisRange(widget.Column).Offset != 0 {
		t.Fatalf("a click off the links opened %q and scrolled to %d", f.opened, p.scroll.AxisRange(widget.Column).Offset)
	}
	slot := p.slots[0]
	r.Move(f.at(0, links[1].Box))
	if slot.CursorName() != "pointer" || slot.TooltipText() != "https://example.org/" {
		t.Errorf("over the link out the cursor is %q and the tooltip %q", slot.CursorName(), slot.TooltipText())
	}
	if a := slot.TooltipAnchor(); a.H > 30 || a.W < 200 {
		t.Errorf("the tooltip opens under %+v, not the link", a)
	}
	click(r, f.at(0, links[1].Box))
	if !slices.Equal(f.opened, []string{"https://example.org/"}) {
		t.Errorf("the link out opened %q", f.opened)
	}
	r.Move(f.at(0, links[0].Box))
	if want := i18n.T("preview-link-page", i18n.Str("page", "2")); slot.TooltipText() != want {
		t.Errorf("over the link to page 3 the tooltip is %q, want %q", slot.TooltipText(), want)
	}
	click(r, f.at(0, links[0].Box))
	f.settle(t)
	if got, want := p.scroll.AxisRange(widget.Column).Offset, min(p.top(2), p.scroll.AxisRange(widget.Column).Max()); got != want {
		t.Errorf("the link to page 3 scrolled to %d, want %d", got, want)
	}
	if !p.Drawn(2) {
		t.Error("the page the link leads to did not draw")
	}
}

// Without a way to open links out of a document they are not read, so
// they show no hand and a click on them opens nothing; the links within
// it still lead to their page.
func TestLinksOutOfADocumentAreInertWithoutAnOpener(t *testing.T) {
	f := readingLook(t, func(c *Config) { c.OpenURI = nil })
	links := f.v.pages.read[0].links
	if len(links) != 1 || links[0].Page != 2 {
		t.Fatalf("the first page leads %+v, want only to page 3", links)
	}
	r := f.pointer()
	out := f.at(0, dochelper.Box{X0: 72, Y0: 104, X1: 300, Y1: 126})
	r.Move(out)
	if c := f.v.pages.slots[0].CursorName(); c == "pointer" {
		t.Errorf("over the inert link the cursor is %q", c)
	}
	click(r, out)
	if len(f.opened) != 0 {
		t.Errorf("the inert link opened %q", f.opened)
	}
}

// A document whose pages are pictures with no text layer, docrender's
// jbig2.pdf, still draws its pages, but it has nothing to select or
// follow: a drag across a page selects nothing, the pointer stays the
// plain one, a click opens nothing and a search finds nothing.
func TestADocumentWithNoTextLayerSelectsAndFindsNothing(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docrender", "testdata", "jbig2.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "scan.pdf"), data))
	v, p := f.v, f.v.pages
	if !p.Drawn(0) {
		t.Fatal("the scanned page did not draw")
	}
	r, ok := p.read[0]
	if !ok {
		t.Fatal("the scanned page drew without its text read")
	}
	if r.text.Len() != 0 || len(r.links) != 0 {
		t.Fatalf("the scanned page reads %d characters and %d links, want none", r.text.Len(), len(r.links))
	}
	b := p.slots[0].Bounds()
	from, to := widget.Point{X: b.X + b.W/4, Y: b.Y + b.H/4}, widget.Point{X: b.X + 3*b.W/4, Y: b.Y + 3*b.H/4}
	ptr := f.pointer()
	ptr.Move(from)
	if c := p.slots[0].CursorName(); c != "" {
		t.Errorf("over the scanned page the cursor is %q", c)
	}
	ptr.Press(widget.BTNLeft, from, 0, widget.NoInputTime)
	ptr.Move(to)
	ptr.Release(widget.BTNLeft, to, widget.NoInputTime)
	sel, ok := ptr.Focused().(widget.SelectedTexter)
	if !ok {
		t.Fatalf("the press focused %T, which has no selection to copy", ptr.Focused())
	}
	if got, ok := sel.SelectedText(); ok || got != "" {
		t.Errorf("a drag across the scanned page selected %q", got)
	}
	if f.marked(0) != 0 {
		t.Errorf("a drag across the scanned page marks %d boxes", f.marked(0))
	}
	click(ptr, from)
	if len(f.opened) != 0 {
		t.Errorf("a click on the scanned page opened %q", f.opened)
	}
	if _, ok := v.Find().(*widget.Entry); !ok {
		t.Fatal("the scanned document shows no find bar")
	}
	p.find.entry.SetText("report")
	v.FindNext(1)
	f.settle(t)
	if p.find.status.Text() != i18n.T("preview-find-none") || p.find.page != -1 {
		t.Errorf("a search of the scanned document says %q and shows page %d", p.find.status.Text(), p.find.page+1)
	}
}

// Find marks the query on the pages read and steps through its matches
// round the document, the helper reading the pages it has not; a query
// nowhere in it says so, and Escape ends the search before it closes
// the card.
func TestFindStepsThroughTheMatchesRoundTheDocument(t *testing.T) {
	closed := 0
	f := readingLook(t, func(c *Config) { c.OnClose = func() { closed++ } })
	v, p := f.v, f.v.pages
	entry, ok := v.Find().(*widget.Entry)
	if !ok || !p.find.bar.Visible() {
		t.Fatalf("find shows the bar %v with its field %T", p.find.bar.Visible(), v.Find())
	}
	entry.SetText("NEEDLE")
	for _, w := range []struct{ page, match, matches int }{{1, 0, 1}, {2, 0, 2}, {2, 1, 2}, {1, 0, 1}} {
		if !v.FindNext(1) {
			t.Fatal("a search with a query does not step")
		}
		f.settle(t)
		if p.find.page != w.page || p.find.match != w.match {
			t.Fatalf("the step shows match %d of page %d, want %d of page %d", p.find.match+1, p.find.page+1, w.match+1, w.page+1)
		}
		if f.marked(w.page) != w.matches*len("needle") {
			t.Errorf("page %d marks %d boxes for %d matches", w.page+1, f.marked(w.page), w.matches)
		}
		if want := i18n.T("preview-find-match", i18n.Int("match", int64(w.match+1)), i18n.Int("matches", int64(w.matches))); p.find.status.Text() != want {
			t.Errorf("the status reads %q, want %q", p.find.status.Text(), want)
		}
		r := p.read[w.page]
		top, view := p.top(w.page), p.scroll.AxisRange(widget.Column)
		at := top + int(r.text.Bounds(r.matches[w.match]).Y0*float64(p.width)/p.doc.info.Sizes[w.page].W)
		if at < view.Offset || at >= view.Offset+view.Page {
			t.Errorf("match %d of page %d at %d lies outside the viewport %+v", w.match+1, w.page+1, at, view)
		}
	}
	v.FindNext(-1)
	f.settle(t)
	if p.find.page != 2 || p.find.match != 1 {
		t.Errorf("a step back shows match %d of page %d, want 2 of page 3", p.find.match+1, p.find.page+1)
	}
	entry.SetText("haystack")
	v.FindNext(1)
	f.settle(t)
	if p.find.status.Text() != i18n.T("preview-find-none") || p.find.page != -1 || f.marked(2) != 0 {
		t.Errorf("a query found nowhere says %q, shows page %d and marks %d boxes", p.find.status.Text(), p.find.page+1, f.marked(2))
	}
	if !v.Key(xkb.KeyEscape) || p.find.bar.Visible() || p.find.query != "" || closed != 0 {
		t.Errorf("Escape leaves the bar showing %v with %q, or closed the card %d times", p.find.bar.Visible(), p.find.query, closed)
	}
	if v.FindNext(1) {
		t.Error("a step without a query moved")
	}
	if !v.Key(xkb.KeyEscape) || closed != 1 {
		t.Errorf("Escape with no search closed the card %d times, want once", closed)
	}
}

// While the find bar's field holds the keyboard, the keys type into it:
// Space neither closes the card nor pages, and the arrows are not the
// host's.
func TestKeysTypeIntoTheFindField(t *testing.T) {
	closed := 0
	f := readingLook(t, func(c *Config) { c.OnClose = func() { closed++ } })
	r := f.pointer()
	if err := r.SetFocus(f.v.Find()); err != nil {
		t.Fatal(err)
	}
	if !f.v.Typing() {
		t.Fatal("the focused find field is not typing")
	}
	for _, sym := range []xkb.Keysym{xkb.KeySpace, xkb.KeyLeft, xkb.KeyPageDown} {
		if !f.v.Key(sym) {
			t.Errorf("key %v while typing went to the host", sym)
		}
	}
	if closed != 0 || f.v.pages.scroll.AxisRange(widget.Column).Offset != 0 {
		t.Errorf("typing closed the card %d times or scrolled it", closed)
	}
	if !f.v.Key(xkb.KeyEscape) || f.v.Typing() || closed != 0 {
		t.Fatalf("Escape in the find field closed the card %d times, or still types", closed)
	}
	if !f.v.Key(xkb.KeySpace) || closed != 1 {
		t.Errorf("Space with the find bar gone closed the card %d times, want once", closed)
	}
}

// Find shows no bar over anything but a document's pages.
func TestFindNeedsADocument(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "notes.txt"), []byte("a needle\n")))
	if w := v.Find(); w != nil || v.FindNext(1) {
		t.Errorf("text shows a find bar %T, or steps", w)
	}
}

// A workbook's hyperlinks show as links in Quick Look and lead where
// they point: its external hyperlink and its HYPERLINK formula out of
// it, its link to another sheet to that sheet's page. Each is drawn in
// the link color; the plain cell under them is not, and leads nowhere.
func TestAWorkbooksLinksShowAndLead(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "links.xlsx"), dochelpertest.LinkedWorkbook(t)))
	p := f.v.pages
	if p.Pages() != 2 {
		t.Fatalf("the workbook shows %d pages, want one for each sheet", p.Pages())
	}
	r0 := p.read[0]
	if len(r0.links) != 3 {
		t.Fatalf("the first sheet leads %+v, want three links", r0.links)
	}
	shown := f.d.Shown(t, p.slots[0].Bounds())
	origin := p.slots[0].Bounds()
	blue := func(b dochelper.Box) int {
		n := 0
		x0, y0 := p.slots[0].viewAt(b.X0, b.Y0)
		x1, y1 := p.slots[0].viewAt(b.X1, b.Y1)
		for y := int(y0); y < int(y1); y++ {
			for x := int(x0); x < int(x1); x++ {
				c := shown.RGBAAt(shown.Rect.Min.X+x-origin.X, shown.Rect.Min.Y+y-origin.Y)
				if int(c.B) > int(c.R)+60 {
					n++
				}
			}
		}
		return n
	}
	for i, l := range r0.links {
		if blue(l.Box) == 0 {
			t.Errorf("link %d over %+v is not drawn in the link color", i+1, l.Box)
		}
	}
	plain := r0.text.Bounds(r0.text.Find("Plain text")[0])
	if n := blue(plain); n != 0 {
		t.Errorf("the plain cell has %d link-colored pixels", n)
	}
	r := f.pointer()
	click(r, f.at(0, plain))
	click(r, f.at(0, r0.links[0].Box))
	click(r, f.at(0, r0.links[2].Box))
	if want := []string{"https://example.org/", "https://example.com/"}; !slices.Equal(f.opened, want) {
		t.Errorf("the links out opened %q, want %q", f.opened, want)
	}
	if r0.links[1].Page != 1 {
		t.Fatalf("the link to the second sheet leads to page %d", r0.links[1].Page+1)
	}
	click(r, f.at(0, r0.links[1].Box))
	f.settle(t)
	if got, want := p.scroll.AxisRange(widget.Column).Offset, min(p.top(1), p.scroll.AxisRange(widget.Column).Max()); got != want || !p.Drawn(1) {
		t.Errorf("the link to the second sheet scrolled to %d, want %d, its page drawn %v", got, want, p.Drawn(1))
	}
}

// A workbook shows a tab for each sheet, the first marked; a click on
// another scrolls to its sheet and marks it. A document of pages shows
// no tabs.
func TestAWorkbookShowsItsSheetsAsTabs(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "links.xlsx"), dochelpertest.LinkedWorkbook(t)))
	p := f.v.pages
	if p.doc.info.Layout != dochelper.Sheets {
		t.Fatalf("the workbook's layout is %d, want its sheets", p.doc.info.Layout)
	}
	tabs := p.sheets.tabs
	if !p.sheets.bar.Visible() || len(tabs) != 2 || tabs[0].AccessibleName() != "Links" || tabs[1].AccessibleName() != "Sheet 2" {
		t.Fatalf("the workbook shows tabs %v, want Links and Sheet 2", len(tabs))
	}
	if p.sheets.marked() != 0 {
		t.Errorf("tab %d is marked at the start, want the first", p.sheets.marked())
	}
	click(f.pointer(), widget.Point{X: tabs[1].Bounds().X + tabs[1].Bounds().W/2, Y: tabs[1].Bounds().Y + tabs[1].Bounds().H/2})
	f.settle(t)
	if got, want := p.scroll.AxisRange(widget.Column).Offset, min(p.top(1), p.scroll.AxisRange(widget.Column).Max()); got != want || p.sheets.marked() != 1 {
		t.Errorf("the second tab scrolled to %d, want %d, and marks tab %d", got, want, p.sheets.marked())
	}
	r := readingLook(t)
	if r.v.pages.sheets.bar.Visible() || len(r.v.pages.sheets.tabs) != 0 {
		t.Error("a PDF shows sheet tabs")
	}
}

// A presentation shows its slides as a strip of thumbnails, the first
// marked, each drawn once the pages near the viewport are; a click on
// one scrolls to its slide and marks it. It shows no page indicator, and
// a PDF of several pages shows no strip.
func TestAPresentationShowsItsSlidesAsAStrip(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "deck.pptx"), dochelpertest.Deck(t, 4)))
	p := f.v.pages
	if p.doc.info.Layout != dochelper.Slides {
		t.Fatalf("the deck's layout is %d, want its slides", p.doc.info.Layout)
	}
	s := p.strip
	if !s.bar.Visible() || len(s.thumbs) != 4 || s.marked() != 0 || p.indicator.Visible() {
		t.Fatalf("the deck shows %d thumbnails (strip %v), marks %d, indicator %v", len(s.thumbs), s.bar.Visible(), s.marked(), p.indicator.Visible())
	}
	if !s.drawn[0] || !s.drawn[3] {
		t.Errorf("the strip's thumbnails drawn: %v, want all four", s.drawn)
	}
	b := s.thumbs[3].Bounds()
	click(f.pointer(), widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	f.settle(t)
	if got, want := p.scroll.AxisRange(widget.Column).Offset, min(p.top(3), p.scroll.AxisRange(widget.Column).Max()); got != want || s.marked() != 3 {
		t.Errorf("the fourth thumbnail scrolled to %d, want %d, and marks %d", got, want, s.marked())
	}
	r := readingLook(t)
	if r.v.pages.strip.bar.Visible() || len(r.v.pages.strip.thumbs) != 0 {
		t.Error("a PDF shows a slide strip")
	}
}

// A PowerPoint 97–2003 presentation shows as its slides, a thumbnail for
// each, its text read.
func TestAPowerPointBinaryPresentationShowsItsSlides(t *testing.T) {
	deck := ppttest.Sample(pngData(t, image.NewGray(image.Rect(0, 0, 4, 4))))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "review.ppt"), deck))
	p := f.v.pages
	if p.doc.info.Layout != dochelper.Slides || p.Pages() != 2 {
		t.Fatalf("the presentation lays out %d pages as %d, want its two slides", p.Pages(), p.doc.info.Layout)
	}
	if len(p.strip.thumbs) != 2 {
		t.Errorf("the presentation shows %d thumbnails, want two", len(p.strip.thumbs))
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the first slide drew without its text")
	}
	if found := first.text.Find("Quarterly Review"); len(found) != 1 {
		t.Errorf("the first slide's text finds %d of its title, want one", len(found))
	}
}

// An RTF document, which is text to the MIME database, shows as its
// pages rather than its source: its text read, its hyperlink leading
// out.
func TestAnRTFDocumentShowsAsPages(t *testing.T) {
	doc := rtftest.Sample(pngData(t, image.NewGray(image.Rect(0, 0, 4, 4))))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "notes.rtf"), []byte(doc)))
	p := f.v.pages
	if f.v.Renderer() != Document || p.doc.info.Layout != dochelper.Paged || p.Pages() != 1 {
		t.Fatalf("the RTF shows as %v, %d pages as %d, want one page", f.v.Renderer(), p.Pages(), p.doc.info.Layout)
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	if found := first.text.Find("A Heading"); len(found) != 1 {
		t.Errorf("the page's text finds %d of its heading, want one", len(found))
	}
	if found := first.text.Find(`\rtf1`); len(found) != 0 {
		t.Error("the page reads the RTF source")
	}
	out := false
	for _, l := range first.links {
		out = out || l.URI == "https://example.com/"
	}
	if !out {
		t.Errorf("the page leads %+v, want out to its hyperlink", first.links)
	}
}

// An RTFD bundle, a directory to the MIME database, shows as its pages
// rather than a folder: its text read; a directory named like one but
// holding no TXT.rtf shows as a folder.
func TestAnRTFDBundleShowsAsPages(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "notes.rtfd")
	if err := os.Mkdir(bundle, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range rtftest.RTFD(pngData(t, image.NewGray(image.Rect(0, 0, 4, 4)))) {
		writeFile(t, filepath.Join(bundle, name), data)
	}
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], bundle)
	p := f.v.pages
	if f.v.Renderer() != Document || p.Pages() != 1 {
		t.Fatalf("the bundle shows as %v of %d pages, want one page", f.v.Renderer(), p.Pages())
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	if found := first.text.Find("After the picture."); len(found) != 1 {
		t.Errorf("the page's text finds %d of its last paragraph, want one", len(found))
	}
	fake := filepath.Join(t.TempDir(), "fake.rtfd")
	if err := os.Mkdir(fake, 0o700); err != nil {
		t.Fatal(err)
	}
	if g := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], fake); g.v.Renderer() != Folder {
		t.Errorf("a directory named like a bundle without its text shows as %v, want a folder", g.v.Renderer())
	}
}

// An OpenDocument text, packaged, as a template or flat, shows as its
// pages rather than an archive's listing or its XML: its text read, its
// hyperlink leading out.
func TestAnOpenDocumentTextShowsAsPages(t *testing.T) {
	pic := pngData(t, image.NewGray(image.Rect(0, 0, 4, 4)))
	for name, data := range map[string][]byte{"notes.odt": odttest.Sample(pic), "notes.ott": odttest.Sample(pic), "notes.fodt": odttest.Flat(pic)} {
		t.Run(name, func(t *testing.T) {
			f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), name), data))
			p := f.v.pages
			if f.v.Renderer() != Document || p.Pages() != 1 {
				t.Fatalf("%s shows as %v of %d pages, want one page", name, f.v.Renderer(), p.Pages())
			}
			first, ok := p.read[0]
			if !ok {
				t.Fatal("the page drew without its text")
			}
			if found := first.text.Find("A Heading"); len(found) != 1 {
				t.Errorf("the page's text finds %d of its heading, want one", len(found))
			}
			out := false
			for _, l := range first.links {
				out = out || l.URI == "https://example.com/"
			}
			if !out {
				t.Errorf("the page leads %+v, want out to its hyperlink", first.links)
			}
		})
	}
}

// An OpenDocument spreadsheet, packaged, as a template or flat, shows
// as its sheets, a tab for each shown one, its cells read and its link
// to its other sheet leading there.
func TestAnOpenDocumentSpreadsheetShowsItsSheets(t *testing.T) {
	for name, data := range map[string][]byte{"ledger.ods": odstest.Sample(), "ledger.ots": odstest.Sample(), "ledger.fods": odstest.Flat()} {
		t.Run(name, func(t *testing.T) {
			f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), name), data))
			p := f.v.pages
			if p.doc.info.Layout != dochelper.Sheets {
				t.Fatalf("%s lays out as %d, want its sheets", name, p.doc.info.Layout)
			}
			if tabs := p.sheets.tabs; len(tabs) != 2 || tabs[0].AccessibleName() != "Data" || tabs[1].AccessibleName() != "Other" {
				t.Fatalf("%s shows %d tabs, want Data and Other", name, len(tabs))
			}
			first, ok := p.read[0]
			if !ok {
				t.Fatal("the first sheet drew without its text")
			}
			if found := first.text.Find("Filled"); len(found) != 1 {
				t.Errorf("the first sheet's text finds %d of a filled cell, want one", len(found))
			}
			var into []int
			for _, l := range first.links {
				if l.URI == "" {
					into = append(into, l.Page)
				}
			}
			if len(into) != 1 || into[0] != 1 {
				t.Errorf("the first sheet links into pages %v, want the second sheet's", into)
			}
		})
	}
}

// An OpenDocument presentation, packaged or flat, shows as its slides,
// a thumbnail for each, its text read; a drawing shows as its pages.
func TestAnOpenDocumentPresentationShowsItsSlides(t *testing.T) {
	pic := pngData(t, image.NewGray(image.Rect(0, 0, 4, 4)))
	for name, data := range map[string][]byte{"review.odp": odptest.Sample(pic), "review.fodp": odptest.Flat(pic)} {
		t.Run(name, func(t *testing.T) {
			f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), name), data))
			p := f.v.pages
			if p.doc.info.Layout != dochelper.Slides || p.Pages() != 2 || len(p.strip.thumbs) != 2 {
				t.Fatalf("%s lays out %d pages as %d with %d thumbnails, want its two slides", name, p.Pages(), p.doc.info.Layout, len(p.strip.thumbs))
			}
			first, ok := p.read[0]
			if !ok {
				t.Fatal("the first slide drew without its text")
			}
			if found := first.text.Find("Quarterly Review"); len(found) != 1 {
				t.Errorf("the first slide's text finds %d of its title, want one", len(found))
			}
		})
	}
	g := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "sketch.odg"), odptest.Drawing()))
	if g.v.Renderer() != Document || g.v.pages.doc.info.Layout != dochelper.Paged || g.v.pages.Pages() != 1 {
		t.Errorf("the drawing shows as %v laid out %d in %d pages, want one page", g.v.Renderer(), g.v.pages.doc.info.Layout, g.v.pages.Pages())
	}
}

// An HTML file shows as its laid out page rather than its source: its
// picture beside it drawn, its text read and its link leading out.
func TestAnHTMLFileShowsAsPages(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "img", "dot.png"), pngData(t, image.NewGray(image.Rect(0, 0, 4, 4))))
	page := writeFile(t, filepath.Join(dir, "page.html"), []byte(`<!DOCTYPE html><html><head><title>Page</title></head><body>`+
		`<h1>A web page</h1><p><img src="img/dot.png" width="40" height="40"/> and <a href="https://example.com/">a link</a></p></body></html>`))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], page)
	p := f.v.pages
	if f.v.Renderer() != Document || p.Pages() != 1 {
		t.Fatalf("the HTML file shows as %v of %d pages, want one page", f.v.Renderer(), p.Pages())
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	if found := first.text.Find("A web page"); len(found) != 1 {
		t.Errorf("the page's text finds %d of its heading, want one", len(found))
	}
	if found := first.text.Find("<h1>"); len(found) != 0 {
		t.Error("the page reads its source")
	}
	out := false
	for _, l := range first.links {
		out = out || l.URI == "https://example.com/"
	}
	if !out {
		t.Errorf("the page leads %+v, want out to its link", first.links)
	}
}

// An iWork document, a zip or a package directory, shows as the preview
// it carries: its first page's picture, or an older one's Preview.pdf
// with its text read.
func TestAnIWorkDocumentShowsItsPreview(t *testing.T) {
	pages := iwatest.Pages(64, 48, color.NRGBA{255, 0, 0, 255})
	bundle := filepath.Join(t.TempDir(), "letter.pages")
	for name, data := range pages {
		writeFile(t, filepath.Join(bundle, filepath.FromSlash(name)), data)
	}
	for name, path := range map[string]string{
		"zip":     writeFile(t, filepath.Join(t.TempDir(), "letter.pages"), iwatest.Zip(pages)),
		"package": bundle,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], path)
			if f.v.Renderer() != Document || f.v.pages.Pages() != 1 {
				t.Fatalf("the iWork document shows as %v of %d pages, want its preview's one", f.v.Renderer(), f.v.pages.Pages())
			}
		})
	}
	old := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "old.pages"), iwatest.Zip(iwatest.OldPages("An older page"))))
	first, ok := old.v.pages.read[0]
	if old.v.Renderer() != Document || !ok {
		t.Fatalf("the older iWork document shows as %v, its text read %v", old.v.Renderer(), ok)
	}
	if found := first.text.Find("An older page"); len(found) != 1 {
		t.Errorf("the older document's preview finds %d of its text, want one", len(found))
	}
}

// A Safari web archive, which the MIME database has no type for, shows
// as its saved page by its name: its text read, its link leading out.
func TestAWebArchiveShowsItsSavedPage(t *testing.T) {
	pic := pngData(t, image.NewGray(image.Rect(0, 0, 4, 4)))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "page.webarchive"), webarchivetest.Sample(pic, pic, pic)))
	p := f.v.pages
	if f.v.Renderer() != Document || p.Pages() != 1 {
		t.Fatalf("the web archive shows as %v of %d pages, want its page", f.v.Renderer(), p.Pages())
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	if found := first.text.Find("Café"); len(found) != 1 {
		t.Errorf("the page's text finds %d of its heading, want one", len(found))
	}
	out := false
	for _, l := range first.links {
		out = out || l.URI == "https://example.com/other"
	}
	if !out {
		t.Errorf("the page leads %+v, want out to its link", first.links)
	}
}

// A message shows as its page: its header and its body read, its
// addresses and its links followed out; a plain text file that begins
// like a header but is no message still shows as its text.
func TestAMessageShowsItsPage(t *testing.T) {
	pic := pngData(t, image.NewGray(image.Rect(0, 0, 4, 4)))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "menu.eml"), mailtest.Sample(pic)))
	p := f.v.pages
	if f.v.Renderer() != Document || p.Pages() != 1 {
		t.Fatalf("the message shows as %v of %d pages, want its page", f.v.Renderer(), p.Pages())
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	for _, want := range []string{"Café menu", "André", "menu.pdf"} {
		if found := first.text.Find(want); len(found) != 1 {
			t.Errorf("the page's text finds %d of %q, want one", len(found), want)
		}
	}
	out := map[string]bool{}
	for _, l := range first.links {
		out[l.URI] = true
	}
	if !out["https://example.com/menu"] || !out["mailto:andre@example.com"] {
		t.Errorf("the page leads %+v, want out to its link and its sender", first.links)
	}
	note := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "note.txt"), []byte("Notes: buy milk\nFrom: me\n\nHi\n")))
	if note.v.Renderer() != Text {
		t.Errorf("a note shows as %v, want its text", note.v.Renderer())
	}
}

// A message's page says what it composes in the desktop's language,
// which the document helper is started with: its header labels in
// German for a German desktop.
func TestAMessageSpeaksTheDesktopsLanguage(t *testing.T) {
	t.Setenv("LANGUAGE", "de")
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "menu.eml"), mailtest.Sample(nil)))
	first, ok := f.v.pages.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	for label, want := range map[string]int{"Von:": 1, "Betreff:": 1, "From:": 0} {
		if found := first.text.Find(label); len(found) != want {
			t.Errorf("the page's text finds %d of %q, want %d", len(found), label, want)
		}
	}
}

// A calendar shows as its page of events, in the desktop's language:
// each event's summary, when it is, how it repeats, its people's links.
func TestACalendarShowsItsEvents(t *testing.T) {
	t.Setenv("LANGUAGE", "de")
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "work.ics"), icstest.Sample()))
	if f.v.Renderer() != Document || f.v.pages.Pages() != 1 {
		t.Fatalf("the calendar shows as %v of %d pages, want its page", f.v.Renderer(), f.v.pages.Pages())
	}
	first, ok := f.v.pages.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	for _, want := range []string{"Team meeting", "Wann:", "Alle 2 Wochen am Montag, Mittwoch", "Holiday"} {
		if found := first.text.Find(want); len(found) == 0 {
			t.Errorf("the page's text finds no %q", want)
		}
	}
	out := map[string]bool{}
	for _, l := range first.links {
		out[l.URI] = true
	}
	if !out["mailto:ann@example.com"] || !out["https://example.com/agenda"] {
		t.Errorf("the page leads %+v, want out to its organizer and its agenda", first.links)
	}
}

// A vCard file shows as its page of cards, in the desktop's language:
// each card's name, its lines labelled, its phone a tel: link.
func TestAVCardFileShowsItsCards(t *testing.T) {
	t.Setenv("LANGUAGE", "de")
	pic := pngData(t, image.NewGray(image.Rect(0, 0, 8, 8)))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "people.vcf"), vcftest.Sample(pic)))
	if f.v.Renderer() != Document || f.v.pages.Pages() != 1 {
		t.Fatalf("the cards show as %v of %d pages, want their page", f.v.Renderer(), f.v.pages.Pages())
	}
	first, ok := f.v.pages.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	for _, want := range []string{"Ann Andersen", "Telefon:", "geschäftlich", "Jürgen Müller"} {
		if found := first.text.Find(want); len(found) == 0 {
			t.Errorf("the page's text finds no %q", want)
		}
	}
	out := map[string]bool{}
	for _, l := range first.links {
		out[l.URI] = true
	}
	if !out["tel:+4512345678"] || !out["mailto:ann@example.com"] {
		t.Errorf("the page leads %+v, want out to Ann's phone and email", first.links)
	}
}

// A link file shows as a page leading to its target: a .webloc, an
// Internet shortcut and a desktop entry of the Link type; an
// application's desktop entry still shows as its text.
func TestALinkFileShowsItsTarget(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"site.webloc":  plisttest.Binary(map[string]any{"URL": "https://example.com/a"}),
		"site.url":     []byte("[InternetShortcut]\r\nURL=https://example.com/a\r\n"),
		"site.desktop": []byte("[Desktop Entry]\nType=Link\nName=Site\nURL=https://example.com/a\n"),
	} {
		f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(dir, name), data))
		first, ok := f.v.pages.read[0]
		if f.v.Renderer() != Document || !ok {
			t.Errorf("%s shows as %v, want its page", name, f.v.Renderer())
			continue
		}
		if len(first.links) != 1 || first.links[0].URI != "https://example.com/a" {
			t.Errorf("%s leads %+v, want out to its target", name, first.links)
		}
	}
	app := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(dir, "editor.desktop"), []byte("[Desktop Entry]\nType=Application\nName=Editor\nExec=editor\n")))
	if app.v.Renderer() != Text {
		t.Errorf("an application's desktop entry shows as %v, want its text", app.v.Renderer())
	}
}

// A desktop link is named in the desktop's language, which the document
// helper is started with.
func TestADesktopLinkIsNamedInTheDesktopsLanguage(t *testing.T) {
	t.Setenv("LANGUAGE", "de")
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "site.desktop"),
		[]byte("[Desktop Entry]\nType=Link\nName=The site\nName[de]=Die Seite\nURL=https://example.com/a\n")))
	first, ok := f.v.pages.read[0]
	if f.v.Renderer() != Document || !ok {
		t.Fatalf("the link shows as %v, want its page", f.v.Renderer())
	}
	if len(first.text.Find("Die Seite")) != 1 || len(first.text.Find("The site")) != 0 {
		t.Error("the link is not named in German")
	}
}

// A certificate file shows as a page of its certificates, labelled in
// the desktop's language, its validity told at the moment the helper
// started; a PKCS #12 file's part protected by a password is said so,
// and nothing of its key is shown.
func TestACertificateShowsItsDetails(t *testing.T) {
	t.Setenv("LANGUAGE", "de")
	ca, leaf, _ := certtest.Chain()
	dir := t.TempDir()
	for name, data := range map[string][]byte{"site.crt": leaf, "bundle.p12": certtest.PKCS12(leaf, ca)} {
		f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(dir, name), data))
		first, ok := f.v.pages.read[0]
		if f.v.Renderer() != Document || !ok {
			t.Errorf("%s shows as %v, want its page", name, f.v.Renderer())
			continue
		}
		want := []string{"example.com", "Aussteller:", "SHA-256-Fingerabdruck:", "Status:"}
		if name == "bundle.p12" {
			want = append(want, "Durch ein Passwort geschützt", "Privater Schlüssel")
		}
		for _, w := range want {
			if len(first.text.Find(w)) == 0 {
				t.Errorf("%s's text finds no %q", name, w)
			}
		}
	}
}

// A property list shows as its XML, binary or not, highlighted; nothing
// of it shows as raw bytes.
func TestAPropertyListShowsAsItsXML(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string][]byte{
		"Info.plist":  plisttest.Binary(map[string]any{"CFBundleName": "Notes"}),
		"Prefs.plist": []byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<plist version="1.0"><dict><key>CFBundleName</key><string>Notes</string></dict></plist>`),
	} {
		f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(dir, name), data))
		first, ok := f.v.pages.read[0]
		if f.v.Renderer() != Document || !ok {
			t.Errorf("%s shows as %v, want its XML", name, f.v.Renderer())
			continue
		}
		for _, want := range []string{"<key>CFBundleName</key>", "<string>Notes</string>"} {
			if len(first.text.Find(want)) != 1 {
				t.Errorf("%s's text finds no %q", name, want)
			}
		}
	}
}

// A message's attachment opens in its place, followed from its link:
// shown as its file is, under its name, with no Open button, as it
// lives in a private directory of its own. Escape goes back to the
// message and removes the directory; so does the host showing another
// file.
func TestAMessagesAttachmentOpensInItsPlace(t *testing.T) {
	dir := t.TempDir()
	eml := writeFile(t, filepath.Join(dir, "notes.eml"), mailtest.Attaching("notes.txt", "text/plain", []byte("Attached notes")))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], eml, func(c *Config) { c.Open = func(string) {} })
	follow := func() string {
		t.Helper()
		first, ok := f.v.pages.read[0]
		if !ok {
			t.Fatal("the message drew without its links")
		}
		for _, l := range first.links {
			if l.Attachment != "" {
				if label := f.v.pages.linkLabel(l); label != "notes.txt" {
					t.Errorf("the attachment's link says %q, want notes.txt", label)
				}
				f.v.pages.follow(l)
				f.settle(t)
				return filepath.Dir(f.v.Path())
			}
		}
		t.Fatalf("the message links %+v, want its attachment", first.links)
		return ""
	}
	at := follow()
	if f.v.Renderer() != Text || f.v.Name() != "notes.txt" || filepath.Base(f.v.Path()) != "notes.txt" {
		t.Fatalf("the attachment shows as %v named %q at %s, want notes.txt's text", f.v.Renderer(), f.v.Name(), f.v.Path())
	}
	if data, err := os.ReadFile(f.v.Path()); err != nil || string(data) != "Attached notes" {
		t.Errorf("the attachment's file holds %q, %v", data, err)
	}
	if f.v.open.Visible() {
		t.Error("an attachment shows the Open button")
	}
	if !f.v.Key(xkb.KeyEscape) {
		t.Fatal("Escape did nothing on the attachment")
	}
	f.settle(t)
	if f.v.Renderer() != Document || f.v.Path() != eml || !f.v.open.Visible() {
		t.Errorf("after Escape the view shows %v of %s, want the message", f.v.Renderer(), f.v.Path())
	}
	if _, err := os.Stat(at); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the attachment's directory %s is still there: %v", at, err)
	}
	at = follow()
	f.v.Show(writeFile(t, filepath.Join(dir, "other.txt"), []byte("other")))
	f.settle(t)
	if _, err := os.Stat(at); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the attachment's directory %s outlived another file shown: %v", at, err)
	}
}

// An attachment that cannot be opened (here as no directory can be made
// for it) is said over the message, in the user's language, naming it;
// the message stays, and the notice goes with it when another file
// shows.
func TestAnAttachmentThatDoesNotOpenIsSaid(t *testing.T) {
	dir := t.TempDir()
	eml := writeFile(t, filepath.Join(dir, "notes.eml"), mailtest.Attaching("notes.txt", "text/plain", []byte("Attached notes")))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], eml)
	t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
	first := f.v.pages.read[0]
	i := slices.IndexFunc(first.links, func(l dochelper.Link) bool { return l.Attachment != "" })
	if i < 0 {
		t.Fatalf("the message links %+v, want its attachment", first.links)
	}
	if f.v.pages.notice.Visible() {
		t.Fatal("a notice shows before anything failed")
	}
	f.v.pages.follow(first.links[i])
	f.settle(t)
	want := i18n.T("preview-attachment-failed", i18n.Str("name", "notes.txt"))
	if f.v.Renderer() != Document || f.v.Path() != eml {
		t.Fatalf("after the failed attachment the view shows %v of %s, want the message", f.v.Renderer(), f.v.Path())
	}
	if !f.v.pages.notice.Visible() || f.v.pages.notice.Text() != want {
		t.Errorf("the notice shows %v reading %q, want %q", f.v.pages.notice.Visible(), f.v.pages.notice.Text(), want)
	}
	f.v.Show(writeFile(t, filepath.Join(dir, "other.eml"), mailtest.Attaching("other.txt", "text/plain", []byte("x"))))
	f.settle(t)
	if f.v.pages.notice.Visible() {
		t.Error("the notice outlived its message")
	}
}

// An EPS file shows the preview it carries as its page; one carrying
// none does not show as a document, PostScript not being drawn; and a
// PostScript file, of no preview to carry, still reads as its text.
func TestAnEPSFileShowsItsPreview(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "figure.eps"), epstest.DOS(64, 32, color.NRGBA{255, 0, 0, 255}, nil)))
	if f.v.Renderer() != Document || f.v.pages.Pages() != 1 {
		t.Fatalf("the EPS file shows as %v of %d pages, want its preview's one", f.v.Renderer(), f.v.pages.Pages())
	}
	bare := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "bare.eps"), epstest.Plain()))
	if bare.v.Renderer() == Document {
		t.Error("an EPS file of no preview shows as a document")
	}
	ps := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "page.ps"), epstest.Plain()))
	if ps.v.Renderer() != Text {
		t.Errorf("a PostScript file shows as %v, want its text", ps.v.Renderer())
	}
}

// A page that runs past the viewport only at the width it takes
// without the scrollbar's gutter (the letter's, 600 by 900, at the
// report size) settles at one width, rather than growing and shrinking
// with the gutter frame after frame.
func TestAPageTooTallOnlyWithoutTheGutterSettles(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "letter.docx"), dochelpertest.Letter(t)))
	p := f.v.pages
	width := p.column.Bounds().W
	for range 3 {
		if st := f.d.Frame(t); st.Painted != 0 {
			t.Fatalf("the settled page painted %d device pixels again", st.Painted)
		}
		if w := p.column.Bounds().W; w != width {
			t.Fatalf("the settled page went from %d wide to %d", width, w)
		}
	}
}

// The macro-enabled, template and slideshow variants of Word, Excel and
// PowerPoint's formats, and Excel's binary workbook, show as their base
// types do: a document as pages, a workbook as sheets, a presentation as
// slides, each with its text read.
func TestOfficeVariantsShowAsTheirBaseTypes(t *testing.T) {
	letter, book, deck := dochelpertest.Letter(t), dochelpertest.LinkedWorkbook(t), dochelpertest.Deck(t, 2)
	for _, c := range []struct {
		name   string
		data   []byte
		layout dochelper.Layout
		text   string
	}{
		{"letter.docx", letter, dochelper.Paged, "A letter"},
		{"letter.docm", letter, dochelper.Paged, "A letter"},
		{"letter.dotx", letter, dochelper.Paged, "A letter"},
		{"book.xlsm", book, dochelper.Sheets, "Plain text"},
		{"book.xltx", book, dochelper.Sheets, "Plain text"},
		{"ledger.xlsb", xlsbtest.Sample(), dochelper.Sheets, "cached"},
		{"deck.pptm", deck, dochelper.Slides, ""},
		{"deck.ppsx", deck, dochelper.Slides, ""},
		{"deck.potx", deck, dochelper.Slides, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), c.name), c.data))
			p := f.v.pages
			if p.Pages() == 0 || p.doc.info.Layout != c.layout {
				t.Fatalf("%s lays out %d pages as %d, want %d", c.name, p.Pages(), p.doc.info.Layout, c.layout)
			}
			if c.text == "" {
				return
			}
			first, ok := p.read[0]
			if !ok {
				t.Fatalf("%s drew without its text", c.name)
			}
			if found := first.text.Find(c.text); len(found) != 1 {
				t.Errorf("%s's text finds %d of %q, want one", c.name, len(found), c.text)
			}
		})
	}
}

// A document of several pages that is no workbook or presentation says
// which of its pages the viewport's middle shows, by the page's label,
// and follows a scroll; a workbook says nothing of pages.
func TestADocumentSaysWhichPageShows(t *testing.T) {
	f := readingLook(t)
	p := f.v.pages
	want := func(page string) string {
		return i18n.T("preview-page-of", i18n.Str("page", page), i18n.Int("pages", 3))
	}
	if !p.indicator.Visible() || p.indicator.Text() != want("i") {
		t.Fatalf("the PDF's indicator shows %v reading %q, want %q", p.indicator.Visible(), p.indicator.Text(), want("i"))
	}
	p.scroll.SetOffset(0, p.column.Bounds().H)
	f.settle(t)
	if p.indicator.Text() != want("2") {
		t.Errorf("scrolled to its end, the indicator reads %q, want %q", p.indicator.Text(), want("2"))
	}
	w := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "links.xlsx"), dochelpertest.LinkedWorkbook(t)))
	if w.v.pages.indicator.Visible() {
		t.Error("a workbook shows a page indicator")
	}
}

// A Word 97–2003 document shows as pages, its text read with its
// footnote, and its hyperlink leading out, as a PDF's do.
func TestAWordBinaryDocumentShowsAsPages(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "sample.doc"), wordtest.Sample()))
	p := f.v.pages
	if p.doc.info.Layout != dochelper.Paged || p.Pages() != 1 {
		t.Fatalf("the document lays out %d pages as %d, want one page", p.Pages(), p.doc.info.Layout)
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the page drew without its text")
	}
	if found := first.text.Find("A Heading"); len(found) != 1 {
		t.Errorf("the page's text finds %d of its heading, want one", len(found))
	}
	if len(first.links) != 1 || first.links[0].URI != "https://example.com/" {
		t.Errorf("the page leads %+v, want out to its hyperlink", first.links)
	}
	if found := first.text.Find("A footnote."); len(found) != 1 {
		t.Errorf("the page's text finds %d of its footnote, want one, at its foot", len(found))
	}
}

// An Excel 97–2003 workbook shows as its sheets, a tab for each, its
// cells read and its link to its other sheet leading there.
func TestAnExcelBinaryWorkbookShowsItsSheets(t *testing.T) {
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), "ledger.xls"), xlstest.Sample()))
	p := f.v.pages
	if p.doc.info.Layout != dochelper.Sheets {
		t.Fatalf("the workbook's layout is %d, want its sheets", p.doc.info.Layout)
	}
	if tabs := p.sheets.tabs; len(tabs) != 2 || tabs[0].AccessibleName() != "Data" || tabs[1].AccessibleName() != "Other" {
		t.Fatalf("the workbook shows %d tabs, want Data and Other", len(tabs))
	}
	first, ok := p.read[0]
	if !ok {
		t.Fatal("the first sheet drew without its text")
	}
	if found := first.text.Find("cached text"); len(found) != 1 {
		t.Errorf("the first sheet's text finds %d of a formula's cached text, want one", len(found))
	}
	var into []int
	for _, l := range first.links {
		if l.URI == "" {
			into = append(into, l.Page)
		}
	}
	if len(into) != 1 || into[0] != 1 {
		t.Errorf("the first sheet links into pages %v, want the second sheet's", into)
	}
}

// A Word, Excel or PowerPoint file of the legacy binary formats that
// does not read as one shows its icon, never a wrong page, saying why: a
// truncated document is damaged, and a compound file holding no Word
// document, workbook or presentation unsupported.
func TestALegacyOfficeFileThatDoesNotReadSaysWhy(t *testing.T) {
	dir := t.TempDir()
	deck := ppttest.Sample(pngData(t, image.NewGray(image.Rect(0, 0, 4, 4))))
	for _, c := range []struct {
		name, want string
		data       []byte
	}{
		{"paper.doc", i18n.T("preview-document-damaged"), wordtest.Sample()[:700]},
		{"ledger.xls", i18n.T("preview-document-damaged"), xlstest.Sample()[:700]},
		{"deck.ppt", i18n.T("preview-document-damaged"), deck[:700]},
		{"notes.doc", i18n.T("preview-document-unsupported"), cfbtest.Build([]cfbtest.File{{Path: "ObjectPool/Contents", Data: []byte("an embedded object")}}, 9)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(dir, c.name), c.data))
			if f.v.Renderer() != Icon {
				t.Fatalf("%s shows as %v, want its icon", c.name, f.v.Renderer())
			}
			if said := f.v.message.Text(); said != c.want {
				t.Errorf("%s says %q, want %q", c.name, said, c.want)
			}
			if icons := treetest.All[*widget.Icon](f.v.visual); len(icons) != 1 {
				t.Errorf("%s says why under %d icons, want one", c.name, len(icons))
			}
		})
	}
}

// A metafile, EMF or WMF, shows as one page drawn from its records, its
// text read.
func TestAMetafileShowsAsAPage(t *testing.T) {
	for name, data := range map[string][]byte{"drawing.emf": metafiletest.EMF(), "drawing.wmf": metafiletest.WMF()} {
		f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], writeFile(t, filepath.Join(t.TempDir(), name), data))
		p := f.v.pages
		if p.Pages() != 1 {
			t.Fatalf("%s lays out %d pages, want one", name, p.Pages())
		}
		first, ok := p.read[0]
		if !ok {
			t.Fatalf("%s drew without its text", name)
		}
		word := map[string]string{"drawing.emf": "World", "drawing.wmf": "Hello"}[name]
		if found := first.text.Find(word); len(found) != 1 {
			t.Errorf("%s's text finds %d of %q, want one", name, len(found), word)
		}
	}
}
