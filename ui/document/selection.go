package document

import (
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/widget"
)

// position is a place in a document: a row and a rune offset into the
// text it shows. A selection holds positions, not pixels, so a scroll
// or a height correction keeps it on the text it covers.
type position struct {
	row, rune int
}

// selection is the rune range a press and drag hold, its anchor where
// the press landed and its cursor where the pointer is; dragged is set
// once a drag moved the cursor, so the release leaves the range alone.
type selection struct {
	anchor, cursor position
	on, dragged    bool
}

// ordered is the selection's ends in reading order.
func (s selection) ordered() (position, position) {
	a, b := s.anchor, s.cursor
	if a.row > b.row || a.row == b.row && a.rune > b.rune {
		return b, a
	}
	return a, b
}

// span is a rune range of a row's text.
type span struct {
	start, end int
}

// selPart is a part a selection addresses: the widget showing a stretch
// of its row's text.
type selPart struct {
	w widget.Widget
	span
}

// rowSelection is the text row r contributes to a copy, in reading
// order, and the rune span each of its selectable parts shows. A table
// row separates its cells with a tab, which no part covers; a rule and
// a picture's pixels show no text.
func rowSelection(r row) (string, []span) {
	switch c := r.content.(type) {
	case textRow:
		text := runsText(c.runs)
		return text, []span{{0, utf8.RuneCountInString(text)}}
	case sampleRow:
		text := runsText(c.runs)
		return text, []span{{0, utf8.RuneCountInString(text)}}
	case pictureRow:
		if c.image != nil {
			return "", nil
		}
		text := runsText(c.text)
		return text, []span{{0, utf8.RuneCountInString(text)}}
	case codeRow:
		text := c.text.DisplayText()
		return text, []span{{0, utf8.RuneCountInString(text)}}
	case tableRow:
		var b strings.Builder
		spans := make([]span, 0, len(c.cells))
		start := 0
		for i, cell := range c.cells {
			if i > 0 {
				b.WriteByte('\t')
				start++
			}
			text := runsText(cell)
			n := utf8.RuneCountInString(text)
			spans = append(spans, span{start, start + n})
			start += n
			b.WriteString(text)
		}
		return b.String(), spans
	}
	return "", nil
}

// runsText is the runs' text, joined.
func runsText(runs []widget.MarkupRun) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// SelectPress starts a selection at p, collapsing any selection there.
func (p *page) SelectPress(pt widget.Point) {
	at := p.positionAt(pt)
	p.sel = selection{anchor: at, cursor: at, on: true}
	p.selectionChanged()
}

// SelectDrag extends the selection to p; the anchor stays where the
// press landed.
func (p *page) SelectDrag(pt widget.Point) {
	if !p.sel.on {
		return
	}
	at := p.positionAt(pt)
	if at != p.sel.cursor {
		p.sel.dragged = true
	}
	p.sel.cursor = at
	p.selectionChanged()
}

// SelectClick settles a press without a drag: the caret moves to p and
// nothing is selected. A drag's release leaves what it selected alone.
func (p *page) SelectClick(pt widget.Point) {
	if p.sel.dragged {
		p.sel.dragged = false
		return
	}
	at := p.positionAt(pt)
	p.sel = selection{anchor: at, cursor: at, on: true}
	p.selectionChanged()
}

// SelectedText is the selected runes in reading order and whether any
// are selected, read from the document rather than the rows laid out,
// so a selection whose block has gone out of the layout budget still
// copies.
func (p *page) SelectedText() (string, bool) {
	start, end := p.sel.ordered()
	if !p.sel.on || start == end {
		return "", false
	}
	rows := p.rows()
	var b strings.Builder
	for i := start.row; i <= end.row && i < len(rows); i++ {
		text, _ := rowSelection(rows[i])
		rs := []rune(text)
		lo, hi := 0, len(rs)
		if i == start.row {
			lo = min(max(start.rune, 0), len(rs))
		}
		if i == end.row {
			hi = min(max(end.rune, 0), len(rs))
		}
		if lo >= hi {
			continue
		}
		if b.Len() > 0 && !rows[i].continues {
			b.WriteByte('\n')
		}
		b.WriteString(string(rs[lo:hi]))
	}
	if b.Len() == 0 {
		return "", false
	}
	return b.String(), true
}

// positionAt maps a point to the row under it and the rune of that
// row's text nearest the pointer, clamped to the document's ends.
func (p *page) positionAt(pt widget.Point) position {
	rows := p.rows()
	if len(rows) == 0 {
		return position{}
	}
	i := min(max(p.heights.at(pt.Y-p.origin), 0), len(rows)-1)
	text, _ := rowSelection(rows[i])
	n := utf8.RuneCountInString(text)
	l := p.layouts[i]
	if l == nil || len(l.sel) == 0 {
		if pt.Y-p.origin >= p.heights.top(i)+p.heights.height(i) {
			return position{row: i, rune: n}
		}
		return position{row: i}
	}
	sp := nearestSel(l.sel, pt.X)
	off := 0
	if r, ok := sp.w.(widget.RuneAtter); ok {
		off = r.RuneAt(pt)
	}
	return position{row: i, rune: min(sp.start+off, n)}
}

// nearestSel is the part of l whose x span is nearest x.
func nearestSel(parts []selPart, x int) selPart {
	best, dist := parts[0], int(^uint(0)>>1)
	for _, sp := range parts {
		b, ok := sp.w.(interface{ Bounds() render.Rect })
		if !ok {
			continue
		}
		r := b.Bounds()
		d := 0
		switch {
		case x < r.X:
			d = r.X - x
		case x > r.X+r.W:
			d = x - (r.X + r.W)
		}
		if d < dist {
			best, dist = sp, d
		}
	}
	return best
}

// selectionChanged paints the new selection on the rows holding a
// layout and repaints the page.
func (p *page) selectionChanged() {
	for _, i := range p.held {
		if l := p.layouts[i]; l != nil {
			p.applySelection(i, l)
		}
	}
	p.Invalidate()
}

// applySelection gives row i's parts the stretches of the selection the
// row holds, and clears the rest.
func (p *page) applySelection(i int, l *layout) {
	if len(l.sel) == 0 {
		return
	}
	start, end := p.sel.ordered()
	for _, sp := range l.sel {
		lo, hi := sp.start, sp.end
		if i == start.row {
			lo = max(lo, start.rune)
		}
		if i == end.row {
			hi = min(hi, end.rune)
		}
		if p.sel.on && i >= start.row && i <= end.row && lo < hi {
			setPartSelection(sp.w, lo-sp.start, hi-sp.start)
			continue
		}
		clearPartSelection(sp.w)
	}
}

// setPartSelection highlights runes [start, end) of a part's text.
func setPartSelection(w widget.Widget, start, end int) {
	switch v := w.(type) {
	case *widget.RichLabel:
		v.SetSelection(start, end)
	case *widget.CodeLines:
		v.SetSelection(start, end)
	}
}

// clearPartSelection drops a part's highlight.
func clearPartSelection(w widget.Widget) {
	switch v := w.(type) {
	case *widget.RichLabel:
		v.ClearSelection()
	case *widget.CodeLines:
		v.ClearSelection()
	}
}
