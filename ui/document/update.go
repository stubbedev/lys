package document

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// update shows d in place of the document shown, keeping the layouts of
// the rows the two start with alike and what is read where it is; a view
// at the document's end stays at its end.
func (p *page) update(d *Document) {
	if p.doc == nil || p.width < 0 {
		p.setDocument(d)
		return
	}
	p.finishFold()
	atEnd := p.atEnd()
	old := p.rows()
	keep := 0
	for keep < min(len(old), len(d.rows)) && old[keep].same(d.rows[keep]) {
		keep++
	}
	p.doc, p.estW = d, -1
	p.probeKinds()
	p.probeInsets()
	vals := slices.Grow(p.heights.vals[:keep], len(d.rows)-keep)
	for _, r := range d.rows[keep:] {
		vals = append(vals, p.extent(r, p.estimate(r, p.width)))
	}
	p.layouts = slices.Grow(p.layouts[:keep], len(d.rows)-keep)[:len(d.rows)]
	clear(p.layouts[keep:])
	p.held = slices.DeleteFunc(p.held, func(i int) bool { return i >= keep })
	p.heights.reset(vals)
	p.laidTo = min(p.laidTo, p.heights.top(keep))
	p.keepHugs()
	if _, end := p.sel.ordered(); end.row >= keep {
		p.sel = selection{}
	}
	if p.anchored && p.anchor >= keep {
		p.anchorAgain(old[p.anchor])
	}
	p.groups = nil
	p.resolveMark()
	p.shownFrom, p.shownTo = min(p.shownFrom, len(d.rows)), min(p.shownTo, len(d.rows))
	p.setKids()
	top := p.origin + p.heights.top(keep)
	b := p.Bounds()
	p.InvalidateRect(render.Rect{X: b.X, Y: top, W: b.W, H: max(0, b.Y+max(b.H, p.heights.total())-top)})
	if atEnd {
		p.end()
	} else {
		p.extend()
	}
}

// keepHugs forgets the widths of the hugging sections the document has no
// longer.
func (p *page) keepHugs() {
	was := p.hugs
	p.hugs = nil
	for _, r := range p.rows() {
		if w, ok := was[r.section]; ok && r.opens {
			p.hugged(r.section, w)
		}
	}
}

// anchorAgain finds the anchor, which was row was, among the rows of another
// document. It goes by its section, whose rows may stand further down now, and with a space
// above them that the first has not.
func (p *page) anchorAgain(was row) {
	i := -1
	if was.section != nil {
		i = p.rowOf(was.section.name, was.nth)
	}
	if i < 0 || p.offset() != p.anchorOff {
		p.anchored = p.anchor == 0
		return
	}
	within := max(p.within+p.m.gap(p.rows()[i])-p.m.gap(was), 0)
	p.anchor, p.within, p.hold = i, min(within, max(p.heights.height(i)-1, 0)), true
}

// rowOf is the row that is the nth of the section named, -1 for none.
func (p *page) rowOf(section string, nth int) int {
	return slices.IndexFunc(p.rows(), func(r row) bool { return r.section != nil && r.section.name == section && r.nth == nth })
}

// standsAt is where the view stands, false at the end and with nothing laid out.
func (p *page) standsAt() (Place, bool) {
	if p.doc == nil || p.width < 0 || !p.anchored || p.atEnd() || p.anchor >= len(p.rows()) || p.rows()[p.anchor].section == nil {
		return Place{}, false
	}
	r := p.rows()[p.anchor]
	return Place{section: r.section.name, nth: r.nth, within: p.within}, true
}

// goTo has the next arrange find the view at at.
func (p *page) goTo(at Place) bool {
	i := p.rowOf(at.section, at.nth)
	if i < 0 {
		return false
	}
	p.anchor, p.within, p.anchored, p.hold = i, at.within, true, true
	p.pending, p.toEnd = 0, false
	p.InvalidateLayout()
	return true
}

// atEnd reports the view standing within a line of the document's end.
func (p *page) atEnd() bool {
	rng := p.host.AxisRange(widget.Column)
	return rng.Offset+rng.Page+p.m.lineH >= p.measured
}

// same reports whether r lays out as o does.
func (r row) same(o row) bool {
	if r.section != nil && r.section == o.section && r.nth == o.nth {
		return r.spaced == o.spaced
	}
	if r.section != o.section {
		if r.section == nil || o.section == nil || r.section.hug || o.section.hug || r.section.name != o.section.name || r.section.kind != o.section.kind || r.section.folded != o.section.folded || r.section.apart != o.section.apart {
			return false
		}
	}
	return r.marker == o.marker && r.spaced == o.spaced && r.continues == o.continues && r.opens == o.opens && r.closes == o.closes &&
		slices.Equal(r.frames, o.frames) && r.content.same(o.content)
}

func (c textRow) same(o rowContent) bool {
	t, ok := o.(textRow)
	return ok && c.kind == t.kind && slices.Equal(c.runs, t.runs)
}

func (c codeRow) same(o rowContent) bool {
	t, ok := o.(codeRow)
	return ok && c.language == t.language && c.source == t.source
}

func (ruleRow) same(o rowContent) bool {
	_, ok := o.(ruleRow)
	return ok
}

func (c pictureRow) same(o rowContent) bool {
	t, ok := o.(pictureRow)
	return ok && c.image == t.image && c.size == t.size && c.destination == t.destination && slices.Equal(c.text, t.text)
}

func (c galleryRow) same(o rowContent) bool {
	t, ok := o.(galleryRow)
	return ok && slices.EqualFunc(c.pictures, t.pictures, func(a, b pictureRow) bool { return a.same(b) })
}

func (c sampleRow) same(o rowContent) bool {
	t, ok := o.(sampleRow)
	return ok && c.face == t.face && c.px == t.px && c.dim == t.dim && slices.Equal(c.runs, t.runs)
}

func (c tableRow) same(o rowContent) bool {
	t, ok := o.(tableRow)
	return ok && c.header == t.header && slices.Equal(c.columns.align, t.columns.align) && slices.Equal(c.columns.shares, t.columns.shares) &&
		slices.EqualFunc(c.cells, t.cells, slices.Equal[[]widget.MarkupRun])
}

// reveal scrolls the least that shows the rows from up to to, laid out,
// whole, or as much of them as the view holds from the first; it reports
// whether the view moves.
func (p *page) reveal(from, to int) bool {
	if from >= to || p.width < 0 {
		return false
	}
	at := p.spanOf(from, to)
	top, bottom := at.Top-p.m.spacing, at.Bottom+p.m.spacing
	switch {
	case top < 0 || bottom-top > at.View:
		return p.scrollTo(p.offset() + top)
	case bottom > at.View:
		return p.scrollTo(p.offset() + bottom - at.View)
	}
	return false
}

// Span is a stretch of a document as it stands in its view: from Top to
// Bottom in pixels below the view's top, the view View tall.
type Span struct{ Top, Bottom, View int }

// spanOf is where the rows from up to to stand, laid out.
func (p *page) spanOf(from, to int) Span {
	for i := from; i < to; i = p.next(i) {
		if p.layouts[i] == nil {
			p.layoutRow(i)
		}
	}
	off := p.offset()
	return Span{Top: p.heights.top(from) - off, Bottom: p.heights.top(to) - off, View: p.host.AxisRange(widget.Column).Page}
}

// offset is where the view stands, or goes on the next frame.
func (p *page) offset() int {
	if p.pending >= 0 {
		return p.pending
	}
	return p.host.AxisRange(widget.Column).Offset
}

// scrollTo asks the scroll for offset y of the height table as it is
// now, and reports whether that moves the view.
func (p *page) scrollTo(y int) bool {
	off := p.offset()
	p.measured = p.heights.total()
	end := max(0, p.measured-p.host.AxisRange(widget.Column).Page)
	if y = max(0, y); y >= end {
		y = end
	} else {
		g := widget.DeviceGrid(p.host)
		y = y / g * g
	}
	if y == off {
		return false
	}
	p.pending, p.toEnd, p.hold = y, false, false
	p.InvalidateLayout()
	return true
}
