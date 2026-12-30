package htmlwidget

import (
	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// Page scrolls a View in the pane it is given. The document is fitted to
// the pane, or in a pane wider than the page's measure to that, at the
// pane's left and with its ground on to the right end, and is drawn no
// smaller than reads (htmlview.ReadableZoom): what then still reaches past the
// pane is scrolled to sideways, with shift and the wheel too, the left and
// right keys, and a selection dragged past the pane's side.
type Page struct {
	*widget.Scroll
	view    *View
	measure int
	// width is what the document is fitted to and across the room it has, both
	// 0 before the page is laid out, and taken what the page's own box took from
	// the pane.
	width, across, taken int
}

// NewPage returns a page of view, its document fitted to at most measure
// logical pixels, 0 for no limit.
func NewPage(view *View, measure int) *Page {
	p := &Page{Scroll: widget.NewScroll(view), view: view, measure: measure}
	p.FillY = true
	p.SetOnScroll(p.sideways)
	view.page = p
	return p
}

// ViewportIn is what a document to show in the page is laid out at in a pane
// room wide, which the page may not have been given yet, or 0 for a pane that
// was not laid out itself.
func (p *Page) ViewportIn(room int) htmlview.Viewport {
	width := p.measure
	if room > 0 {
		width = p.fitted(room - p.taken)
	}
	return p.view.Viewport(width)
}

// Measure is the scroll's request, but for no width: the document is fitted
// to what it is given.
func (p *Page) Measure(axis widget.Axis, forSize int) widget.Sizes {
	s := p.Scroll.Measure(axis, forSize)
	if axis == widget.Row {
		s.Nat = s.Min
	}
	return s
}

// Arrange fits the document to the room the page's box leaves in r, and lays
// it out again where that box takes another width than it last did.
func (p *Page) Arrange(r render.Rect) {
	p.fit(r.W - p.taken)
	p.Scroll.Arrange(r)
	if taken := r.W - p.AxisRange(widget.Row).Page; taken != p.taken {
		p.taken = taken
		p.fit(r.W - taken)
		p.Scroll.Arrange(r)
	}
}

func (p *Page) fit(room int) {
	if width, across := p.fitted(room), max(room, 0); width != p.width || across != p.across {
		p.width, p.across = width, across
		p.view.InvalidateLayout()
	}
}

func (p *Page) fitted(room int) int {
	if p.measure > 0 {
		room = min(room, p.measure)
	}
	return max(room, 0)
}

// sideways takes the wheel with shift held.
func (p *Page) sideways(e widget.ScrollEvent) bool {
	if e.Mods&widget.ModShift == 0 || e.DY == 0 || !p.AxisRange(widget.Row).Overflows() {
		return false
	}
	p.ScrollBy(e.DY, 0)
	return true
}

// key takes the left and right keys.
func (p *Page) key(a widget.KeyAction) {
	switch a {
	case widget.KeyLeft:
		p.ScrollBy(-1, 0)
	case widget.KeyRight:
		p.ScrollBy(1, 0)
	}
}

// follow scrolls the page sideways to a drag at x, in root coordinates, past
// its side.
func (p *Page) follow(x int) {
	left, across := p.Bounds().X, p.AxisRange(widget.Row)
	if past := x - min(max(x, left), left+across.Page); past != 0 {
		p.SetAxisOffset(widget.Row, across.Offset+past)
	}
}
