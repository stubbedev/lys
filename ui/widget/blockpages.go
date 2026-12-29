package widget

import (
	"github.com/stubbedev/lys/lib/render"
)

// BlockPages is a document laid out to be printed, cut between its lines into
// pages of one size.
type BlockPages struct {
	e    *BlockEditor
	size Size
	// cuts are where each page starts in the whole of the document, and last
	// where that ends.
	cuts []int
}

// Pages lays the whole document out on pages of size, a heading on that of what
// it heads. The editor is for nothing else from then on.
func (e *BlockEditor) Pages(size Size) *BlockPages {
	for _, p := range e.places {
		p.land()
	}
	p := &BlockPages{e: e, size: size}
	height := e.Measure(Column, size.W).Nat
	ArrangeOwn(e, render.Rect{W: size.W, H: height})
	p.cuts = append(cutPages(e.printedLines(), size.H), height)
	return p
}

// Len is how many pages there are.
func (p *BlockPages) Len() int { return len(p.cuts) - 1 }

// Paint draws page i, from 0, with its corner at at.
func (p *BlockPages) Paint(cv *render.Canvas, i int, at Point) {
	from, to := p.cuts[i], p.cuts[i+1]
	prev := cv.PushClip(render.Rect{X: at.X, Y: at.Y, W: p.size.W, H: min(to-from, p.size.H)})
	defer cv.PopClip(prev)
	ArrangeOwn(p.e, render.Rect{X: at.X, Y: at.Y - from, W: p.size.W, H: p.cuts[len(p.cuts)-1]})
	PaintChild(cv, p.e)
}

// printedLine is a line of a document, a row of a table or a picture, from top
// to bottom. One that is held stays on the page of the one before it.
type printedLine struct {
	top, bottom int
	held        bool
}

func (e *BlockEditor) printedLines() []printedLine {
	var lines []printedLine
	headed := false
	for _, p := range e.places {
		first := len(lines)
		lines = append(lines, bodyLines(p.row.body, len(p.runes()))...)
		heading := p.block.Kind.Level() > 0
		for i := first; i < len(lines); i++ {
			lines[i].held = i == first && headed || i > first && heading
		}
		headed = heading
	}
	return lines
}

func bodyLines(body blockBody, runes int) []printedLine {
	var lines []printedLine
	if t, ok := body.(*tableBody); ok {
		for _, c := range t.cells {
			b := c.box.Bounds()
			if c.Column == 0 {
				lines = append(lines, printedLine{top: b.Y, bottom: b.Y + b.H})
				continue
			}
			row := &lines[len(lines)-1]
			row.top, row.bottom = min(row.top, b.Y), max(row.bottom, b.Y+b.H)
		}
		return lines
	}
	for at := 0; at <= runes; {
		_, top, h := body.caretAt(at)
		if len(lines) == 0 || top > lines[len(lines)-1].top {
			lines = append(lines, printedLine{top: top, bottom: top + h})
		}
		_, end := body.rowSpan(at)
		at = max(end, at+1)
	}
	return lines
}

// cutPages is where the pages that lines fill start, each height high at most.
// A line higher than a page is cut through.
func cutPages(lines []printedLine, height int) []int {
	cuts := []int{0}
	from := 0
	cut := func(at int) {
		cuts = append(cuts, at)
		from = at
	}
	for i, l := range lines {
		if l.bottom-from <= height {
			continue
		}
		if l.top > from {
			first := i
			for first > 0 && lines[first].held && lines[first-1].top > from {
				first--
			}
			if l.bottom-lines[first].top > height {
				first = i
			}
			cut(lines[first].top)
		}
		for l.bottom-from > height {
			cut(from + height)
		}
	}
	return cuts
}
