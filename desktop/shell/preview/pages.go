package preview

import (
	"image"
	"log"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// pageGapPx is the space between two pages, and pagesAhead how many
// screens of pages around the one showing are drawn ahead of a scroll
// (and kept drawn: pages further away let their pixels go).
const (
	pageGapPx  = 8
	pagesAhead = 1
)

// paper is what a page shows until it is drawn.
var paper = render.RGBA(255, 255, 255, 255)

// document is an open document a load found: the client reading it,
// the view's to close, and what it says of itself.
type document struct {
	client *dochelper.Client
	info   dochelper.Info
}

// pages shows a document whole, its pages one under another in a
// scroll, each drawn by the document's helper once it scrolls near and
// let go once it scrolls far away, one page drawing at a time.
type pages struct {
	invoke, spawn func(func())
	scroll        *widget.Scroll
	column        *widget.Box
	slots         []*widget.Image
	doc           document
	// outer is the scroll's width in logical pixels, kept what of it
	// the scroll keeps for itself (its bar's gutter) as its last layout
	// gave it, and width the width pages show at, outer less kept, so a
	// page draws at the size it shows at; box is the size of the box the
	// scroll fits in.
	outer, kept, width int
	box                image.Point
	// drawn are the pages whose slot shows them, failed those the
	// helper could not draw at all; gen counts the documents shown, so
	// a page drawn for another is dropped, and drawing is the page the
	// helper is drawing, -1 for none.
	drawn   map[int]bool
	failed  map[int]bool
	gen     uint64
	drawing int
}

func newPages(invoke, spawn func(func())) *pages {
	p := &pages{invoke: invoke, spawn: spawn}
	p.scroll = widget.NewScroll(nil)
	p.scroll.AddClass("preview-pages")
	p.scroll.ShowBars, p.scroll.VerticalOnly = true, true
	p.scroll.WatchRange(p.refresh)
	p.clear()
	return p
}

// show shows d's pages fitted into box: as wide as the box lets the
// first page show whole, at most the box's width.
func (p *pages) show(d document, box image.Point) {
	p.clear()
	p.doc = d
	p.slots = make([]*widget.Image, d.info.Pages())
	for i := range p.slots {
		p.slots[i] = widget.NewImage(nil)
		p.slots[i].AddClass("preview-page")
		p.slots[i].SetPlaceholderColor(paper)
		p.column.Append(p.slots[i], false)
	}
	p.fit(box)
}

// fit lays the pages out for box.
func (p *pages) fit(box image.Point) {
	if len(p.slots) == 0 {
		return
	}
	first := p.doc.info.Sizes[0]
	p.box = box
	p.outer = max(1, min(box.X, int(math.Round(float64(box.Y)*first.W/first.H))))
	if width := max(1, p.outer-p.kept); width != p.width {
		p.width = width
		clear(p.drawn)
		clear(p.failed)
		for _, s := range p.slots {
			s.SetImage(nil)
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

// clear drops the document shown: what it drew goes, a page it is
// drawing lands nowhere, and its pages leave the scroll with their
// column. The next document's pages lay out in a column new to the
// scroll, whose first layout tells refresh its range however like the
// last document's it is.
func (p *pages) clear() {
	p.gen++
	replace := p.column == nil || len(p.slots) > 0
	p.doc, p.slots, p.drawing, p.width = document{}, nil, -1, 0
	p.drawn, p.failed = map[int]bool{}, map[int]bool{}
	if !replace {
		return
	}
	p.column = widget.NewBox(widget.Column, pageGapPx, 0)
	p.scroll.SetChild(p.column)
}

// Pages is how many pages show, and Drawn whether page (from zero)
// shows drawn.
func (p *pages) Pages() int { return len(p.slots) }

func (p *pages) Drawn(page int) bool { return p.drawn[page] }

// near is the range of pages from first to last that lie within
// pagesAhead screens of the scroll's viewport. It measures the pages
// from the column's top against the scroll's range, never against
// where the last layout put them: a scroll tells its range the moment
// its offset moves, before the pages are laid out at it.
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
// gives them when its gutter changed, lets go of the pages far from the
// viewport and draws the first near one not drawn yet.
func (p *pages) refresh() {
	if len(p.slots) == 0 || p.scroll.Bounds().H == 0 {
		return
	}
	if kept := max(0, p.scroll.Bounds().W-p.column.Bounds().W); kept != p.kept {
		p.kept = kept
		p.fit(p.box)
	}
	first, last := p.near()
	for i := range p.drawn {
		if i < first || i > last {
			p.slots[i].SetImage(nil)
			delete(p.drawn, i)
		}
	}
	if p.drawing >= 0 || first < 0 {
		return
	}
	for i := first; i <= last; i++ {
		if !p.drawn[i] && !p.failed[i] {
			p.draw(i)
			return
		}
	}
}

// draw has the helper draw page at the width pages show at, in device
// pixels, off the loop.
func (p *pages) draw(page int) {
	t := p.tile(page)
	p.drawing = page
	gen, client, width := p.gen, p.doc.client, p.width
	p.spawn(func() {
		img, err := client.Render(t)
		p.invoke(func() { p.landed(gen, width, page, img, err) })
	})
}

// height is the height in logical pixels page shows at, its slot's.
func (p *pages) height(page int) int {
	size := p.doc.info.Sizes[page]
	return max(1, int(math.Round(float64(p.width)*size.H/size.W)))
}

// tile is page whole at the size its slot shows at in device pixels,
// within what the helper draws in one tile: no larger than the slot
// either way, so the page shows one pixel for one and its slot never
// resamples it.
func (p *pages) tile(page int) dochelper.Tile {
	size := p.doc.info.Sizes[page]
	ds := p.deviceScale()
	scale := min(float64(p.width)*ds/size.W, math.Floor(float64(p.height(page))*ds)/size.H)
	scale = min(scale, dochelper.MaxSize/size.W, dochelper.MaxSize/size.H, dochelper.MaxScale)
	return dochelper.Tile{Page: page, Scale: scale, Rect: image.Rectangle{Max: size.At(scale)}}
}

func (p *pages) deviceScale() float64 {
	num, denom := widget.DeviceScaleOf(p.scroll)
	if num == 0 {
		return 1
	}
	return float64(num) / float64(denom)
}

// landed shows page drawn as img for the document shown at width,
// unless another shows or the pages were laid out again since.
func (p *pages) landed(gen uint64, width, page int, img *image.RGBA, err error) {
	if gen != p.gen {
		return
	}
	p.drawing = -1
	if err != nil {
		log.Printf("preview: drawing page %d: %v", page+1, err)
	}
	switch {
	case width != p.width:
	case img == nil:
		p.failed[page] = true
	default:
		p.slots[page].SetImage(img)
		p.drawn[page] = true
	}
	p.refresh()
}
