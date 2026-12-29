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

// wholeSpan is the span of all of text.
func wholeSpan(text string) span { return span{0, utf8.RuneCountInString(text)} }

// selectable is a widget showing text a selection addresses: where it
// stands, the rune nearest a point, and the highlight of a rune range.
type selectable interface {
	Bounds() render.Rect
	widget.RuneAtter
	SetSelection(start, end int)
	ClearSelection()
}

// selPart is a part a selection addresses: the widget showing a stretch
// of its row's text.
type selPart struct {
	w selectable
	span
}

// selectionText is the text a row contributes to a copy: a table row's
// separates its cells with a tab; a rule's, and that of a picture that
// has its pixels, is none.
func (c textRow) selectionText() string { return runsText(c.runs) }

func (c sampleRow) selectionText() string { return runsText(c.runs) }

func (c codeRow) selectionText() string { return c.text.DisplayText() }

func (ruleRow) selectionText() string { return "" }

func (c pictureRow) selectionText() string {
	if c.image != nil {
		return ""
	}
	return runsText(c.text)
}

func (galleryRow) selectionText() string { return "" }

func (c tableRow) selectionText() string {
	var b strings.Builder
	for i, cell := range c.cells {
		if i > 0 {
			b.WriteByte('\t')
		}
		for _, r := range cell {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

// cellSpans is the span of selectionText each cell shows, none covering
// the tabs between them.
func (c tableRow) cellSpans() []span {
	spans := make([]span, len(c.cells))
	start := 0
	for i, cell := range c.cells {
		end := start
		for _, r := range cell {
			end += utf8.RuneCountInString(r.Text)
		}
		spans[i] = span{start, end}
		start = end + 1
	}
	return spans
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
	p.clicked(pt)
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
	for i := start.row; i <= end.row && i < len(rows); i = p.next(i) {
		text := rows[i].content.selectionText()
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
	i := min(max(p.rowAt(pt.Y-p.origin), 0), len(rows)-1)
	text := rows[i].content.selectionText()
	n := utf8.RuneCountInString(text)
	l := p.layouts[i]
	if l == nil || len(l.sel) == 0 {
		if pt.Y-p.origin >= p.heights.top(i)+p.heights.height(i) {
			return position{row: i, rune: n}
		}
		return position{row: i}
	}
	sp := nearestSel(l.sel, pt.X)
	return position{row: i, rune: min(sp.start+sp.w.RuneAt(pt), n)}
}

// nearestSel is the part of l whose x span is nearest x.
func nearestSel(parts []selPart, x int) selPart {
	best, dist := parts[0], int(^uint(0)>>1)
	for _, sp := range parts {
		r := sp.w.Bounds()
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
	if l.plate != nil {
		l.plate.SetState(widget.StateSelected, p.marks(i, CodePart))
	}
	if len(l.sel) == 0 {
		return
	}
	if start, end := p.sel.ordered(); start == end && p.marks(i, LinkPart) {
		p.markLink(l)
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
			sp.w.SetSelection(lo-sp.start, hi-sp.start)
			continue
		}
		sp.w.ClearSelection()
	}
}

// markLink highlights the link marked in the row laid out as l.
func (p *page) markLink(l *layout) {
	link := p.marked.part.span
	for _, sp := range l.sel {
		if lo, hi := max(sp.start, link.start), min(sp.end, link.end); lo < hi {
			sp.w.SetSelection(lo-sp.start, hi-sp.start)
			continue
		}
		sp.w.ClearSelection()
	}
}
