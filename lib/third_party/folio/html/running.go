package html

import (
	"math"
	"slices"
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
	header, footer map[string]runningPart
	// pins are the drawings of the part's text pinned to its pages, and
	// pages what its section draws on whole pages, its background and
	// borders, on the pages of the set each says.
	pins, pages []pin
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

// runningPart is a header or footer: its markup, and the drawings it
// pins to the page.
type runningPart struct {
	markup string
	pins   []pin
}

// pin is a drawing placed on the page rather than in the text: markup
// laid out across the page's column, its drawing absolutely placed
// against the column's top left corner, or, to follow, against where
// the element fragment begins on the page. fragment is the element of
// the part whose page the pin is drawn on, "" for one of a header or
// footer, drawn with it; behind draws it under the page's text, and a
// pin to stack lies below the stacking pin before it on the page where
// they would overlap.
type pin struct {
	fragment, markup      string
	behind, follow, stack bool
	on                    pageSet
}

// pageSet is which pages of a section a page-wide pin is drawn on.
type pageSet uint8

const (
	everyPage pageSet = iota
	firstPage
	laterPages
)

// has reports page at (from zero) of a section in the set.
func (s pageSet) has(at int) bool {
	switch s {
	case firstPage:
		return at == 0
	case laterPages:
		return at > 0
	}
	return true
}

// pick is the header or footer of the kind of a set; a first or even
// page whose kind the set lacks shows nothing, as in Word.
func pick(set map[string]runningPart, kind string) runningPart {
	if v, ok := set[kind]; ok || kind != "default" {
		return v
	}
	return set["default"]
}

// matterLayer is where laid out matter draws against a page's text.
type matterLayer uint8

const (
	layerHeader matterLayer = iota
	layerBehind
	layerFront
	layerFooter
)

// before reports a layer drawn, and read, before the page's text.
func (l matterLayer) before() bool { return l == layerHeader || l == layerBehind }

// placedMatter is a header, a footer or a pinned drawing laid out for a
// page, the matrix that places its column on the page, in points, and
// its layer.
type placedMatter struct {
	root  *box
	at    raster.Matrix
	layer matterLayer
}

// unbounded are the top and bottom of a window that shows all of a
// box tree, for matter never cut into pages.
const unbounded = float32(math.MaxFloat32)

// placed lays out page p's header, footer and pinned drawings, the
// page's number and the page count filled in, the header and footer at
// their distances from the page's edges, in the order they are read.
func (m *runningMatter) placed(p *Page, o LayoutOptions) []placedMatter {
	c := p.count
	kind := m.kind(c.at, c.number)
	fill := strings.NewReplacer(pageToken, strconv.Itoa(c.number), pagesToken, strconv.Itoa(len(p.doc.pages)), sectionPagesToken, strconv.Itoa(c.of))
	left, top, _, _ := o.box()
	column := raster.Matrix{A: pxPerPoint, D: pxPerPoint, E: float32(left * pxPerPoint), F: float32(top * pxPerPoint)}
	header, footer := pick(m.header, kind), pick(m.footer, kind)
	var out []placedMatter
	for _, pn := range m.pages {
		if !pn.on.has(c.at) {
			continue
		}
		if root := m.laidPart(p.doc, pn.markup, o); root != nil {
			layer := layerFront
			if pn.behind {
				layer = layerBehind
			}
			out = append(out, placedMatter{root: root, at: column, layer: layer})
		}
	}
	if root := m.laidPart(p.doc, fill.Replace(header.markup), o); root != nil {
		out = append(out, placedMatter{root: root, at: raster.Matrix{A: pxPerPoint, D: pxPerPoint, E: column.E, F: float32(m.headerAt * pxPerPoint)}, layer: layerHeader})
	}
	stacked := float32(math.Inf(-1))
	for _, pn := range slices.Concat(header.pins, footer.pins, m.pinned(p)) {
		root := m.laidPart(p.doc, pn.markup, o)
		if root == nil {
			continue
		}
		layer := layerFront
		if pn.behind {
			layer = layerBehind
		}
		at := column
		if pn.follow {
			y := p.part.anchors[pn.fragment] - p.top
			if pn.stack {
				y = max(y, stacked)
				stacked = y + max(root.h, root.reach-root.y) + stackGap
			}
			at.F += float32(y * pxPerPoint)
		}
		out = append(out, placedMatter{root: root, at: at, layer: layer})
	}
	if root := m.laidPart(p.doc, fill.Replace(footer.markup), o); root != nil {
		y := o.Height - m.footerAt - root.h
		out = append(out, placedMatter{root: root, at: raster.Matrix{A: pxPerPoint, D: pxPerPoint, E: column.E, F: float32(y * pxPerPoint)}, layer: layerFooter})
	}
	return out
}

// stackGap is the room between stacked pins, in CSS pixels.
const stackGap = 4

// pinned is the drawings of the part's text pinned to page p: those
// whose element lands on it.
func (m *runningMatter) pinned(p *Page) []pin {
	var out []pin
	for _, pn := range m.pins {
		if y, ok := p.part.anchors[pn.fragment]; ok && y >= p.top && y < p.bottom {
			out = append(out, pn)
		}
	}
	return out
}

// laidPart is laid markup, nil for none.
func (m *runningMatter) laidPart(d *Document, markup string, o LayoutOptions) *box {
	if markup == "" {
		return nil
	}
	return m.laid(d, markup, o)
}

// draw draws the matter of a layer placed on a page through dev, from
// page space in points to the device by ctm.
func drawMatter(placed []placedMatter, before bool, dev gfx.Device, ctm raster.Matrix) []error {
	var errs []error
	for _, pl := range placed {
		if pl.layer.before() != before {
			continue
		}
		r := &painter{dev: dev, ctm: raster.Concat(pl.at, ctm), top: -unbounded, bottom: unbounded}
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
