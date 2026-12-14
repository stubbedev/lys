package preview

import (
	"image"
	"log"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/pagetext"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
)

// pageGapPx is the space between two pages, and pagesAhead how many
// screens of pages around the one showing are drawn ahead of a scroll
// (and kept drawn: pages further away let their pixels go).
const (
	pageGapPx  = 8
	pagesAhead = 1
)

// pageOverlapPx is how much of the screen a Page Up or Page Down keeps
// in view.
const pageOverlapPx = 32

// paper is what a page shows until it is drawn.
var paper = render.RGBA(255, 255, 255, 255)

// document is an open document a load found: the client reading it,
// the view's to close, what it says of itself, and the column it was
// opened at (dochelper.Opening).
type document struct {
	client *dochelper.Client
	info   dochelper.Info
	column int
}

// reflowed reports a document laid out as one column at its column,
// whose pages read back to back.
func (d document) reflowed() bool { return d.info.Layout == dochelper.Reflow }

// gap is the space between two of d's pages: none between the
// stretches of one column.
func (d document) gap() int {
	if d.reflowed() {
		return 0
	}
	return pageGapPx
}

// pageRead is what the helper read off a page besides its pixels: its
// text, the links on it, and where the search's words are in the text.
type pageRead struct {
	text    pagetext.Page
	links   []dochelper.Link
	matches []pagetext.Span
}

// pages shows a document whole, its pages one under another in a
// scroll (a workbook's sheets as tabs at its foot), each drawn by the document's helper once it scrolls near and
// let go once it scrolls far away, one page drawing at a time. A page
// drawn has its text and links read with it: a drag over it selects
// its text, which the window copies as any selection, a click on a
// link follows it (to its page, out of the document through openURI,
// or to a file it carries through openAttachment), and a search finds
// and marks words on every page.
type pages struct {
	invoke, spawn  func(func())
	openURI        func(uri string)
	openAttachment func(client *dochelper.Client, path string)
	root           *widget.Overlay
	scroll         *widget.Scroll
	column         *widget.Box
	slots          []*pageSlot
	doc            document
	find           *finder
	sheets         *sheetTabs
	strip          *slideStrip
	// indicator says which page of how many the viewport's middle shows,
	// for a document of more than one page that is no workbook or
	// presentation.
	indicator *widget.Label
	// notice says what went wrong following a link, such as an
	// attachment that could not be opened, until the document goes.
	notice *widget.Label
	// outer is the scroll's width in logical pixels, kept what of it
	// the scroll keeps for itself (its bar's gutter) as its last layout
	// gave it, and width the width pages show at, outer less kept, so a
	// page draws at the size it shows at; box is the size of the box the
	// scroll fits in.
	outer, kept, width int
	box                image.Point
	// drawn are the pages whose slot shows them, failed those the
	// helper could not draw at all, and read what was read off the
	// pages near the viewport, the selection's and the search's; gen
	// counts the documents shown, so a page drawn for another is
	// dropped, and drawing is the page the helper is drawing, -1 for
	// none.
	drawn   map[int]bool
	failed  map[int]bool
	read    map[int]pageRead
	gen     uint64
	drawing int
	// thumbing is whether the helper draws a slide's thumbnail.
	thumbing bool
	// selected is the page holding the selection, -1 for none, and
	// selection the characters selected on it; gesture is the press
	// selecting, on the page pressed.
	selected  int
	selection pagetext.Span
	gesture   pagetext.Gesture
	pressed   int
}

func newPages(font render.Font, invoke, spawn func(func()), openURI func(string), openAttachment func(*dochelper.Client, string)) *pages {
	p := &pages{invoke: invoke, spawn: spawn, openURI: openURI, openAttachment: openAttachment}
	p.scroll = widget.NewScroll(nil)
	p.scroll.AddClass("preview-pages")
	p.scroll.ShowBars, p.scroll.VerticalOnly = true, true
	p.scroll.WatchRange(p.refresh)
	p.find = newFinder(font, p)
	p.sheets = newSheetTabs(font)
	p.strip = newSlideStrip()
	p.strip.bar.WatchRange(p.refresh)
	p.indicator = newPageIndicator(font)
	p.indicator.SetVisible(false)
	p.notice = newNotice(font)
	p.root = widget.NewOverlay()
	p.root.Append(p.scroll)
	p.root.AppendAligned(p.find.bar, widget.AlignEnd, widget.AlignStart)
	p.root.AppendAligned(p.sheets.bar, widget.AlignStart, widget.AlignEnd)
	p.root.AppendAligned(p.strip.bar, widget.AlignCenter, widget.AlignEnd)
	p.root.AppendAligned(p.indicator, widget.AlignEnd, widget.AlignEnd)
	p.root.AppendAligned(p.notice, widget.AlignCenter, widget.AlignStart)
	p.clear()
	return p
}

// newNotice is the label saying what went wrong following a link out
// of what shows, hidden until it says something.
func newNotice(font render.Font) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: font, Px: widgets.TextPx(styling.Caption, 1)}, "", 0)
	l.AddClass(css.Toolbar, "preview-notice")
	l.SetWrap(true)
	l.SetVisible(false)
	return l
}

// newPageIndicator is the label saying which page of how many shows.
func newPageIndicator(font render.Font) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: font, Px: widgets.TextPx(styling.Caption, 1)}, "", 0)
	l.AddClass(css.Toolbar, "preview-page-indicator")
	return l
}

// pageOf is what a page indicator says of the page labelled label of
// pages.
func pageOf(label string, pages int) string {
	return i18n.T("preview-page-of", i18n.Str("page", label), i18n.Int("pages", int64(pages)))
}

// show shows d's pages fitted into box: as wide as the box lets the
// first page show whole, at most the box's width; a reflowed column as
// wide as the box.
func (p *pages) show(d document, box image.Point) {
	p.clear()
	p.doc = d
	p.column.SetSpacing(d.gap())
	p.slots = make([]*pageSlot, d.info.Pages())
	for i := range p.slots {
		p.slots[i] = newPageSlot(p, i)
		p.column.Append(p.slots[i], false)
	}
	p.sheets.show(d.info, func(page int) { p.showAt(page, 0) })
	p.strip.show(d.info, func(page int) { p.showAt(page, 0) })
	p.indicator.SetVisible(d.info.Layout == dochelper.Paged && d.info.Pages() > 1)
	p.fit(box)
}

// fit lays the pages out for box.
func (p *pages) fit(box image.Point) {
	if len(p.slots) == 0 {
		return
	}
	first := p.doc.info.Sizes[0]
	p.box = box
	p.outer = max(1, box.X)
	if !p.doc.reflowed() {
		p.outer = max(1, min(box.X, int(math.Round(float64(float64(box.Y)*first.W)/first.H))))
	}
	if width := max(1, p.outer-p.kept); width != p.width {
		p.width = width
		clear(p.drawn)
		clear(p.failed)
		for _, s := range p.slots {
			s.image.SetImage(nil)
		}
	}
	for i, s := range p.slots {
		h := p.height(i)
		s.SetSizeRequest(p.width, h)
		s.SetMaximumSize(p.width, h)
	}
	p.scroll.SetSizeRequest(p.outer, box.Y)
	p.scroll.SetMaximumSize(box.X, box.Y)
}

// clear drops the document shown: what it drew and read goes, a page
// it is drawing lands nowhere, its search ends, and its pages leave the
// scroll with their column. The next document's pages lay out in a
// column new to the scroll, whose first layout tells refresh its range
// however like the last document's it is.
func (p *pages) clear() {
	p.gen++
	replace := p.column == nil || len(p.slots) > 0
	p.doc, p.slots, p.drawing, p.width, p.thumbing = document{}, nil, -1, 0, false
	p.drawn, p.failed, p.read = map[int]bool{}, map[int]bool{}, map[int]pageRead{}
	p.selected, p.selection, p.gesture, p.pressed = -1, pagetext.Span{}, pagetext.Gesture{}, -1
	p.find.end()
	p.sheets.show(dochelper.Info{}, nil)
	p.strip.show(dochelper.Info{}, nil)
	p.indicator.SetVisible(false)
	p.notice.SetVisible(false)
	if !replace {
		return
	}
	p.column = widget.NewBox(widget.Column, pageGapPx, 0)
	p.scroll.SetChild(p.column)
}

// page scrolls the pages a viewport's height, but pageOverlapPx, down
// for a positive delta and up for a negative one, and reports whether
// they moved: not for a zero delta, nor at the end it heads for.
func (p *pages) page(delta int) bool {
	r := p.scroll.AxisRange(widget.Column)
	step := max(1, r.Page-pageOverlapPx)
	to := r.Offset
	switch {
	case delta > 0:
		to = min(r.Offset+step, r.Max())
	case delta < 0:
		to = max(r.Offset-step, 0)
	}
	if to == r.Offset {
		return false
	}
	p.scroll.SetAxisOffset(widget.Column, to)
	return true
}

// say shows text over the pages, until the document goes or another
// notice replaces it.
func (p *pages) say(text string) {
	p.notice.SetText(text)
	p.notice.SetVisible(true)
}

// Pages is how many pages show, and Drawn whether page (from zero)
// shows drawn.
func (p *pages) Pages() int { return len(p.slots) }

func (p *pages) Drawn(page int) bool { return p.drawn[page] }

// near is the range of pages from first to last that lie within
// pagesAhead screens of the scroll's viewport, measured from the
// column's top against the scroll's range: the viewport's height, not
// the scroll's with its gutters and borders.
func (p *pages) near() (first, last int) {
	view := p.scroll.AxisRange(widget.Column)
	reach := view.Page * pagesAhead
	top, bottom := view.Offset-reach, view.Offset+view.Page+reach
	origin := p.column.Bounds().Y
	first, last = -1, -1
	for i, s := range p.slots {
		b := s.Bounds()
		if y := b.Y - origin; y+b.H < top || y > bottom || b.H == 0 {
			continue
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	return first, last
}

// refresh lays the pages out again at the width the scroll's viewport
// gives them when its gutter came, or went where they fit without it, lets go of the pages far from the
// viewport (what was read off them too, but for the selection's and the
// search's) and draws the first near one not drawn yet.
func (p *pages) refresh() {
	if len(p.slots) == 0 || p.scroll.Bounds().H == 0 {
		return
	}
	if kept := max(0, p.scroll.Bounds().W-p.column.Bounds().W); kept > p.kept || kept < p.kept && !p.overflows(max(1, p.outer-kept)) {
		p.kept = kept
		p.fit(p.box)
	}
	middle := p.middlePage()
	p.sheets.mark(middle)
	p.strip.mark(middle)
	if p.indicator.Visible() {
		if text := pageOf(p.doc.info.Label(middle), len(p.slots)); text != p.indicator.Text() {
			p.indicator.SetText(text)
		}
	}
	first, last := p.near()
	for i := range p.drawn {
		if i < first || i > last {
			p.slots[i].image.SetImage(nil)
			delete(p.drawn, i)
		}
	}
	for i := range p.read {
		if (i < first || i > last) && i != p.selected && i != p.find.page {
			delete(p.read, i)
		}
	}
	if p.drawing >= 0 || p.thumbing || first < 0 {
		return
	}
	for i := first; i <= last; i++ {
		if !p.drawn[i] && !p.failed[i] {
			p.draw(i)
			return
		}
	}
	if i := p.strip.next(); i >= 0 {
		p.drawThumb(i)
	}
}

// drawThumb has the helper draw slide page's thumbnail for the strip,
// off the loop, once no page near the viewport waits to be drawn.
func (p *pages) drawThumb(page int) {
	t := p.strip.tile(page, p.deviceScale())
	p.thumbing = true
	gen, client := p.gen, p.doc.client
	p.spawn(func() {
		img, err := client.Render(t)
		p.invoke(func() {
			if gen != p.gen {
				return
			}
			p.thumbing = false
			if err != nil {
				log.Printf("preview: drawing the thumbnail of slide %d: %v", page+1, err)
			}
			p.strip.land(page, img)
			p.refresh()
		})
	})
}

// draw has the helper draw page at the width pages show at, in device
// pixels, and read its text and links unless they were, off the loop.
func (p *pages) draw(page int) {
	t := p.tile(page)
	p.drawing = page
	_, known := p.read[page]
	gen, client, width, reach := p.gen, p.doc.client, p.width, p.reach()
	p.spawn(func() {
		img, err := client.Render(t)
		var r *pageRead
		if img != nil && !known {
			read := readPage(client, page, reach)
			r = &read
		}
		p.invoke(func() { p.landed(drawnPage{gen: gen, width: width, page: page, img: img, err: err, read: r}) })
	})
}

// linkReach is which of a page's links are kept: those within the
// document (to its pages and the files it carries), or every one.
type linkReach uint8

const (
	linksWithin linkReach = iota
	linksAnywhere
)

// reach is the links p keeps: every one when it can open what lies
// outside the document, else those within it.
func (p *pages) reach() linkReach {
	if p.openURI != nil {
		return linksAnywhere
	}
	return linksWithin
}

// readPage reads page's text and the links reach keeps through client.
// What cannot be read is logged and left out: the page still shows.
func readPage(client *dochelper.Client, page int, reach linkReach) pageRead {
	return pageRead{text: readPageText(client, page), links: readPageLinks(client, page, reach)}
}

// readPageText reads page's text through client, none when it cannot be
// read, which is logged.
func readPageText(client *dochelper.Client, page int) pagetext.Page {
	text, err := client.Text(page)
	if err != nil {
		log.Printf("preview: reading the text of page %d: %v", page+1, err)
	}
	return pagetext.New(text)
}

// readPageLinks reads the links of page that reach keeps through
// client, none when they cannot be read, which is logged.
func readPageLinks(client *dochelper.Client, page int, reach linkReach) []dochelper.Link {
	links, err := client.Links(page)
	if err != nil {
		log.Printf("preview: reading the links of page %d: %v", page+1, err)
	}
	if reach == linksAnywhere {
		return links
	}
	kept := links[:0]
	for _, l := range links {
		if l.URI == "" {
			kept = append(kept, l)
		}
	}
	return kept
}

// height is the height in logical pixels page shows at, its slot's.
func (p *pages) height(page int) int { return pageHeight(p.doc.info.Sizes[page], p.width) }

// pageHeight is the height of a page of size laid out width wide.
func pageHeight(size dochelper.Size, width int) int {
	return max(1, int(math.Round(float64(float64(width)*size.H)/size.W)))
}

// overflows reports pages laid out width wide running past the scroll's
// viewport: widened to it as a gutter goes, they would bring the gutter
// back, so they keep the width it left them.
func (p *pages) overflows(width int) bool {
	total := (len(p.slots) - 1) * p.doc.gap()
	for _, size := range p.doc.info.Sizes {
		total += pageHeight(size, width)
	}
	return total > p.scroll.AxisRange(widget.Column).Page
}

// top is how far below the column's top page starts, in logical
// pixels.
func (p *pages) top(page int) int {
	y := page * p.doc.gap()
	for i := range page {
		y += p.height(i)
	}
	return y
}

// topPage is the page at the top of the viewport, and middlePage the
// one across its middle.
func (p *pages) topPage() int { return p.pageAt(p.scroll.AxisRange(widget.Column).Offset) }

func (p *pages) middlePage() int {
	view := p.scroll.AxisRange(widget.Column)
	return p.pageAt(view.Offset + view.Page/2)
}

// pageAt is the page at y below the column's top, the gap under a page
// its own.
func (p *pages) pageAt(at int) int {
	y := 0
	for i := range p.slots {
		if y += p.height(i) + p.doc.gap(); y > at {
			return i
		}
	}
	return len(p.slots) - 1
}

// tile is page whole at the size its slot shows at in device pixels,
// within what the helper draws in one tile: no larger than the slot
// either way, so the page shows one pixel for one and its slot never
// resamples it.
func (p *pages) tile(page int) dochelper.Tile {
	size := p.doc.info.Sizes[page]
	ds := p.deviceScale()
	scale := min(float64(float64(p.width)*ds)/size.W, math.Floor(float64(float64(p.height(page))*ds))/size.H)
	scale = min(scale, dochelper.MaxSize/size.W, dochelper.MaxSize/size.H, dochelper.MaxScale)
	return dochelper.Tile{Page: page, Scale: scale, Rect: image.Rectangle{Max: size.At(scale)}}
}

func (p *pages) deviceScale() float64 {
	scale := widget.DeviceScaleOf(p.scroll)
	if scale.Num == 0 {
		return 1
	}
	return float64(scale.Num) / float64(scale.Denom)
}

// drawnPage is a page the helper drew: of the document shown as gen, at
// width, as img or failing with err, and what was read off it (nil when
// it was read before).
type drawnPage struct {
	gen         uint64
	width, page int
	img         *image.RGBA
	err         error
	read        *pageRead
}

// landed shows d's page, unless another document shows or the pages
// were laid out again since, and keeps what was read off it.
func (p *pages) landed(d drawnPage) {
	gen, width, page, img, err, r := d.gen, d.width, d.page, d.img, d.err, d.read
	if gen != p.gen {
		return
	}
	p.drawing = -1
	if err != nil {
		log.Printf("preview: drawing page %d: %v", page+1, err)
	}
	if r != nil {
		p.keepRead(page, *r)
	}
	switch {
	case width != p.width:
	case img == nil:
		p.failed[page] = true
	default:
		p.slots[page].image.SetImage(img)
		p.drawn[page] = true
	}
	p.refresh()
}

// keepRead keeps what was read off page, finding the search's words on
// it.
func (p *pages) keepRead(page int, r pageRead) {
	r.matches = r.text.Find(p.find.query)
	p.read[page] = r
	p.slots[page].Invalidate()
}

// showAt scrolls so the page point y of page shows: the page's top
// for 0, else the point a third down the viewport, unless it shows
// already.
func (p *pages) showAt(page int, y float64) {
	at := p.top(page) + int(math.Round(float64(y*float64(p.width))/p.doc.info.Sizes[page].W))
	view := p.scroll.AxisRange(widget.Column)
	switch {
	case y == 0:
	case at >= view.Offset && at < view.Offset+view.Page:
		return
	default:
		at -= view.Page / 3
	}
	p.scroll.SetOffset(0, at)
}

// follow goes where l leads: to its page, to the file the document
// carries, or out of the document.
func (p *pages) follow(l dochelper.Link) {
	switch {
	case l.Page >= 0:
		p.showAt(l.Page, 0)
	case l.Attachment != "":
		p.openAttachment(p.doc.client, l.Attachment)
	default:
		p.openURI(l.URI)
	}
}

// press starts a gesture on page at the logical point at, the page
// point x, y: what was selected goes.
func (p *pages) press(page int, at widget.Point, x, y float64) {
	anchor := -1
	if r, ok := p.read[page]; ok {
		anchor = r.text.CharAt(x, y)
	}
	p.gesture.Press(at.X, at.Y, anchor)
	p.pressed = page
	p.deselect()
}

// deselect lets go of the selection.
func (p *pages) deselect() {
	if p.selected < 0 {
		return
	}
	if p.selected < len(p.slots) {
		p.slots[p.selected].Invalidate()
	}
	p.selected, p.selection = -1, pagetext.Span{}
}

// drag extends the gesture on the page pressed to the logical point at,
// the page point x, y of that page, selecting from where it started.
func (p *pages) drag(at widget.Point, x, y float64) {
	if p.pressed < 0 || !p.gesture.Drag(at.X, at.Y) {
		return
	}
	r := p.read[p.pressed]
	p.selected, p.selection = p.pressed, pagetext.Between(p.gesture.Anchor(), r.text.CharAt(x, y))
	p.slots[p.pressed].Invalidate()
}

// click follows the link at the page point x, y of page, unless the
// press dragged.
func (p *pages) click(page int, x, y float64) {
	if p.gesture.Moved() {
		return
	}
	if l, ok := pagetext.LinkAt(p.read[page].links, x, y); ok {
		p.follow(l)
	}
}

// selectedText is the text selected, "" for none.
func (p *pages) selectedText() string {
	if p.selected < 0 || p.selection.Empty() {
		return ""
	}
	return p.read[p.selected].text.Text(p.selection)
}

// marks are what is marked over page: the search's matches on it and
// the selection.
func (p *pages) marks(page int) pagetext.Marks {
	m := p.find.marks(page)
	if page == p.selected {
		m.Selection = p.selection
	}
	return m
}

// linkLabel is what a link says it leads to: its URI, the file the
// document carries, or the page.
func (p *pages) linkLabel(l dochelper.Link) string {
	if l.Attachment != "" {
		name, err := dochelper.AttachmentName(l.Attachment)
		if err != nil {
			return l.Attachment
		}
		return name
	}
	if l.Page < 0 {
		return l.URI
	}
	return i18n.T("preview-link-page", i18n.Str("page", p.doc.info.Label(l.Page)))
}

// pageSlot shows one page: its pixels once drawn, paper until then,
// the search's matches and the selection marked over it, and the
// pointer's presses, drags and clicks on it, which select its text and
// follow its links.
type pageSlot struct {
	widget.Base
	p     *pages
	page  int
	image *widget.Image
	kids  [1]widget.Widget
	// cursor is the pointer's shape where it hovers, and hover the
	// link under it while hovering one.
	cursor   string
	hover    dochelper.Link
	hovering bool
}

func newPageSlot(p *pages, page int) *pageSlot {
	s := &pageSlot{Base: widget.NewBase(), p: p, page: page, image: widget.NewImage(nil)}
	s.AddClass("preview-page")
	s.image.SetPlaceholderColor(paper)
	s.kids[0] = s.image
	return s
}

func (s *pageSlot) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

func (s *pageSlot) Arrange(r render.Rect) {
	s.ArrangeSelf(r)
	widget.ArrangeOwn(s.image, r)
	widget.SetParents(s, s.kids[:]...)
}

func (s *pageSlot) Paint(cv *render.Canvas) {
	prev := cv.PushClip(s.Bounds())
	widget.PaintChild(cv, s.image)
	if r, ok := s.p.read[s.page]; ok {
		s.p.marks(s.page).Draw(cv, r.text, widget.Current().Accent, s.viewAt)
	}
	cv.PopClip(prev)
}

func (s *pageSlot) Children() []widget.Widget { return s.kids[:] }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (s *pageSlot) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, s.kids[:]...)
}

func (s *pageSlot) HitTest(p widget.Point) widget.Widget { return s.HitLeaf(s, p) }

// pageAt is the page point the logical point at shows.
func (s *pageSlot) pageAt(at widget.Point) (x, y float64) {
	b, size := s.Bounds(), s.p.doc.info.Sizes[s.page]
	return float64(float64(at.X-b.X)*size.W) / float64(max(b.W, 1)), float64(float64(at.Y-b.Y)*size.H) / float64(max(b.H, 1))
}

// viewAt is the logical point the page point x, y shows at.
func (s *pageSlot) viewAt(x, y float64) (float64, float64) {
	b, size := s.Bounds(), s.p.doc.info.Sizes[s.page]
	return float64(b.X) + float64(x*float64(b.W))/size.W, float64(b.Y) + float64(y*float64(b.H))/size.H
}

func (s *pageSlot) PressAt(at widget.Point) {
	x, y := s.pageAt(at)
	s.p.press(s.page, at, x, y)
}

func (s *pageSlot) DragMove(at widget.Point) {
	if s.p.pressed < 0 || s.p.pressed >= len(s.p.slots) {
		return
	}
	x, y := s.p.slots[s.p.pressed].pageAt(at)
	s.p.drag(at, x, y)
}

func (s *pageSlot) SetPressed(on bool) {
	if !on {
		s.p.gesture.Release()
	}
}

func (s *pageSlot) ClickAt(at widget.Point) {
	x, y := s.pageAt(at)
	s.p.click(s.page, x, y)
}

func (s *pageSlot) HoverMove(at widget.Point) {
	x, y := s.pageAt(at)
	r := s.p.read[s.page]
	s.cursor = pagetext.Cursor(r.text, r.links, x, y)
	s.hover, s.hovering = pagetext.LinkAt(r.links, x, y)
}

func (s *pageSlot) CursorName() string { return s.cursor }

// TooltipText is where the link the pointer hovers leads.
func (s *pageSlot) TooltipText() string {
	if !s.hovering {
		return ""
	}
	return s.p.linkLabel(s.hover)
}

// TooltipAnchor is the link the pointer hovers, the tooltip's to open
// under.
func (s *pageSlot) TooltipAnchor() render.Rect {
	if !s.hovering {
		return s.Bounds()
	}
	b := s.hover.Box
	x0, y0 := s.viewAt(b.X0, b.Y0)
	x1, y1 := s.viewAt(b.X1, b.Y1)
	r := render.Rect{X: int(math.Floor(x0)), Y: int(math.Floor(y0))}
	r.W, r.H = int(math.Ceil(x1))-r.X, int(math.Ceil(y1))-r.Y
	return r
}

// SelectedText is the text selected on the pages, which the window
// copies as the focused widget's selection.
func (s *pageSlot) SelectedText() (string, bool) {
	text := s.p.selectedText()
	return text, text != ""
}
