package html

import (
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// The tokens running matter's markup carries where the number of the
// page it is drawn on, the number of pages, and the number of pages of
// its section go.
const (
	pageToken         = "\uE000PAGE\uE000"
	pagesToken        = "\uE000NUMPAGES\uE000"
	sectionPagesToken = "\uE000SECTIONPAGES\uE000"
)

// pageCount is where a page is counted: the number it shows, from one
// or where its section restarts the count; which page of its part it
// is, from zero; and how many pages its part has.
type pageCount struct {
	number, at, of int
}

// countPages counts pages laid out of parts that may repeat running
// matter: each part's pages number on from the part before's, but for
// a part whose running matter restarts the count.
func countPages(pages []*Page, running map[string]*runningMatter) {
	number := 0
	for i := 0; i < len(pages); {
		part := pages[i].part
		end := i + 1
		for end < len(pages) && pages[end].part == part {
			end++
		}
		if m := running[part.path]; m != nil && m.startAt > 0 {
			number = m.startAt - 1
		}
		for j := i; j < end; j++ {
			number++
			pages[j].count = pageCount{number: number, at: j - i, of: end - i}
		}
		i = end
	}
}

// runningMatter is what a word processor repeats on its pages: headers
// over the text and footers under it, each the markup of a part to lay
// out across the page's column, for the first page, even pages and the
// rest, at their distances from the page's edges.
type runningMatter struct {
	// path is the part the markup is styled as, which its stylesheet
	// links resolve against.
	path string
	// header and footer are the markup by kind: "default", "first",
	// "even"; a kind not set takes the default.
	header, footer map[string]string
	// headerAt and footerAt are how far the header lies below the page's
	// top edge and the footer above its bottom edge, in CSS pixels.
	headerAt, footerAt float32
	// titlePg gives a section's first page its own header and footer,
	// and evenOdd even pages theirs; startAt is the number the section's
	// pages count from, 0 to go on from the pages before.
	titlePg, evenOdd bool
	startAt          int

	mu    sync.Mutex
	cache map[string]*box
	order []string
}

// maxRunningLaid bounds the laid out headers and footers kept.
const maxRunningLaid = 64

// kind is which header and footer a page takes: the at'th of its
// section (from zero), numbered number.
func (m *runningMatter) kind(at, number int) string {
	switch {
	case at == 0 && m.titlePg:
		return "first"
	case m.evenOdd && number%2 == 0:
		return "even"
	}
	return "default"
}

// pick is the markup of the kind of a set; a first or even page whose
// kind the set lacks shows nothing, as in Word.
func pick(set map[string]string, kind string) string {
	if v, ok := set[kind]; ok || kind != "default" {
		return v
	}
	return set["default"]
}

// placedMatter is a header or footer laid out for a page, the matrix
// that places its column on the page, in points, and which it is.
type placedMatter struct {
	root   *box
	at     raster.Matrix
	header bool
}

// placed lays out page p's header and footer, the page's number and
// the page count filled in, and places them at their distances from
// the page's edges.
func (m *runningMatter) placed(p *Page, o LayoutOptions) []placedMatter {
	c := p.count
	kind := m.kind(c.at, c.number)
	fill := strings.NewReplacer(pageToken, strconv.Itoa(c.number), pagesToken, strconv.Itoa(len(p.doc.pages)), sectionPagesToken, strconv.Itoa(c.of))
	left, _, _, _ := o.box()
	var out []placedMatter
	for _, part := range []struct {
		markup string
		header bool
	}{{pick(m.header, kind), true}, {pick(m.footer, kind), false}} {
		if part.markup == "" {
			continue
		}
		root := m.laid(p.doc, fill.Replace(part.markup), o)
		if root == nil {
			continue
		}
		y := m.headerAt
		if !part.header {
			y = o.Height - m.footerAt - root.h
		}
		out = append(out, placedMatter{root: root, at: raster.Matrix{A: pxPerPoint, D: pxPerPoint, E: float32(left * pxPerPoint), F: float32(y * pxPerPoint)}, header: part.header})
	}
	return out
}

// draw draws page p's header and footer through dev, from page space in
// points to the device by ctm.
func (m *runningMatter) draw(p *Page, dev gfx.Device, ctm raster.Matrix, o LayoutOptions) []error {
	var errs []error
	for _, pl := range m.placed(p, o) {
		r := &painter{dev: dev, ctm: raster.Concat(pl.at, ctm), top: 0, bottom: pl.root.h + 1}
		r.walk(pl.root)
		errs = append(errs, r.errs...)
	}
	return errs
}

// laid is markup laid out across the column of o, kept for the next
// page that shows the same.
func (m *runningMatter) laid(d *Document, markup string, o LayoutOptions) *box {
	m.mu.Lock()
	if b, ok := m.cache[markup]; ok {
		m.mu.Unlock()
		return b
	}
	m.mu.Unlock()
	root, err := Parse([]byte(markup))
	if err != nil {
		return nil
	}
	_, _, cw, ch := o.box()
	_, b, _ := d.layRoot(Item{Path: m.path}, root, o, Media{Width: cw, Height: ch, FontSize: o.FontSize})
	if b == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cache == nil {
		m.cache = map[string]*box{}
	}
	if len(m.order) >= maxRunningLaid {
		delete(m.cache, m.order[0])
		m.order = m.order[1:]
	}
	m.cache[markup] = b
	m.order = append(m.order, markup)
	return b
}
