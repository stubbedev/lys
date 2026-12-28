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
	atEnd := p.atEnd()
	old := p.rows()
	keep := 0
	for keep < min(len(old), len(d.rows)) && old[keep].same(d.rows[keep]) {
		keep++
	}
	p.doc, p.estW = d, -1
	p.probeKinds()
	p.probeInsets()
	vals := slices.Grow(slices.Clone(p.heights.vals[:keep]), len(d.rows)-keep)
	for _, r := range d.rows[keep:] {
		vals = append(vals, p.estimate(r, p.width))
	}
	layouts := make([]*layout, len(d.rows))
	copy(layouts, p.layouts[:keep])
	p.layouts = layouts
	p.held = slices.DeleteFunc(p.held, func(i int) bool { return i >= keep })
	p.heights.reset(vals)
	p.laidTo = min(p.laidTo, p.heights.top(keep))
	p.measured = p.heights.total()
	p.hugs = nil
	if _, end := p.sel.ordered(); end.row >= keep {
		p.sel = selection{}
	}
	if p.anchor >= max(keep, 1) {
		p.anchored = false
	}
	p.groups = nil
	p.resolveMark()
	p.shownFrom, p.shownTo = min(p.shownFrom, len(d.rows)), min(p.shownTo, len(d.rows))
	p.setKids()
	top := p.origin + p.heights.top(keep)
	b := p.Bounds()
	p.InvalidateRect(render.Rect{X: b.X, Y: top, W: b.W, H: max(0, b.Y+max(b.H, p.measured)-top)})
	if atEnd {
		p.end()
	}
	p.InvalidateLayout()
}

// atEnd reports the view standing within a line of the document's end.
func (p *page) atEnd() bool {
	rng := p.host.AxisRange(widget.Column)
	return rng.Offset+rng.Page+p.m.lineH >= p.measured
}

// same reports whether r lays out as o does.
func (r row) same(o row) bool {
	if r.section != o.section {
		if r.section == nil || o.section == nil || r.section.hug || o.section.hug || r.section.name != o.section.name || r.section.kind != o.section.kind {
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
	for i := from; i < to; i++ {
		if p.layouts[i] == nil {
			p.layoutRow(i)
		}
	}
	rng := p.host.AxisRange(widget.Column)
	margin := p.m.spacing
	top := p.heights.top(from) - margin
	bottom := p.heights.top(to) + margin
	off := p.offset()
	want := off
	switch {
	case top < off || bottom-top > rng.Page:
		want = top
	case bottom > off+rng.Page:
		want = bottom - rng.Page
	}
	return p.scrollTo(want)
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
	p.pending = y
	p.InvalidateLayout()
	return true
}
