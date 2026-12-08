package html

import (
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
)

// The tokens running matter's markup carries where the number of the
// page it is drawn on, and the number of pages, go.
const (
	pageToken  = "PAGE"
	pagesToken = "NUMPAGES"
)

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
	// titlePg gives the first page its own header and footer, and
	// evenOdd the even pages theirs.
	titlePg, evenOdd bool

	mu    sync.Mutex
	cache map[string]*box
	order []string
}

// maxRunningLaid bounds the laid out headers and footers kept.
const maxRunningLaid = 64

// kind is which header and footer page num (from zero) takes.
func (m *runningMatter) kind(num int) string {
	switch {
	case num == 0 && m.titlePg:
		return "first"
	case m.evenOdd && (num+1)%2 == 0:
		return "even"
	}
	return "default"
}

// pick is the markup of the kind of a set, the default for a kind it
// lacks (but for a first page, which shows nothing it lacks).
func pick(set map[string]string, kind string) string {
	if v, ok := set[kind]; ok || kind == "first" {
		return v
	}
	return set["default"]
}

// draw draws page p's header and footer through dev, from page space in
// points to the device by ctm, the page numbered in them.
func (m *runningMatter) draw(p *Page, dev gfx.Device, ctm raster.Matrix, o LayoutOptions) []error {
	pages := len(p.doc.pages)
	kind := m.kind(p.num)
	left, _, _, _ := o.box()
	var errs []error
	for _, part := range []struct {
		markup string
		header bool
	}{{pick(m.header, kind), true}, {pick(m.footer, kind), false}} {
		if part.markup == "" {
			continue
		}
		markup := strings.ReplaceAll(strings.ReplaceAll(part.markup, pageToken, strconv.Itoa(p.num+1)), pagesToken, strconv.Itoa(pages))
		root := m.laid(p.doc, markup, o)
		if root == nil {
			continue
		}
		h := root.h
		y := m.headerAt
		if !part.header {
			y = o.Height - m.footerAt - h
		}
		at := raster.Concat(raster.Matrix{A: pxPerPoint, D: pxPerPoint, E: float32(left * pxPerPoint), F: float32(y * pxPerPoint)}, ctm)
		r := &painter{dev: dev, ctm: at, top: 0, bottom: h + 1}
		r.walk(root)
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
