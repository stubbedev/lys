package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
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

// PaintPage draws page i of p, from 0, with its corner at at.
func PaintPage(cv *render.Canvas, p *BlockPages, i int, at Point) {
	prev := cv.PushClip(p.arrange(i, at))
	defer cv.PopClip(prev)
	PaintChild(cv, p.e)
}

// arrange has page i with its corner at at, and is where that shows.
func (p *BlockPages) arrange(i int, at Point) render.Rect {
	from, to := p.cuts[i], p.cuts[i+1]
	ArrangeOwn(p.e, render.Rect{X: at.X, Y: at.Y - from, W: p.size.W, H: p.cuts[len(p.cuts)-1]})
	return render.Rect{X: at.X, Y: at.Y, W: p.size.W, H: min(to-from, p.size.H)}
}

// PrintedText is a run of text as a page shows it: the left edge of each rune
// and its width, on a baseline.
type PrintedText struct {
	Runes    []rune
	X, W     []float64
	Baseline float64
	// Px is the size of the text.
	Px float64
}

// PrintedLink is where a page shows a link to the web or to a mail address.
type PrintedLink struct {
	Area    render.Rect
	Address string
}

// Text is what page i, painted at at, says, in the order it is read in, and the
// links on it.
func (p *BlockPages) Text(i int, at Point) (text []PrintedText, links []PrintedLink) {
	shown := p.arrange(i, at)
	for _, place := range p.e.places {
		first := true
		for _, l := range place.row.body.labels() {
			l.eachPrinted(func(t PrintedText, area render.Rect, href string) {
				if area.Y < shown.Y || area.Y >= shown.Y+shown.H {
					first = false
					return
				}
				if mark, ok := place.row.printedMarker(t); first && ok {
					text = append(text, mark)
				}
				first = false
				text = append(text, t)
				if richtext.IsWeb(href) {
					links = append(links, PrintedLink{Area: area, Address: href})
				}
			})
		}
	}
	return text, links
}

// eachPrinted has each run of the laid out text, the area it covers and what it
// links to.
func (l *RichLabel) eachPrinted(yield func(t PrintedText, area render.Rect, href string)) {
	for i, line := range l.lines {
		x, baseline := l.rowGeom(i)
		top, lineH, _ := l.rowStack()
		for _, r := range line.runs {
			t := PrintedText{Runes: []rune(r.sh.Text()), Baseline: float64(baseline), Px: l.runPx(r.style)}
			carets := r.sh.CaretPositions()
			for k := range t.Runes {
				t.X = append(t.X, x+r.left+min(carets[k], carets[k+1]))
				t.W = append(t.W, math.Abs(carets[k+1]-carets[k]))
			}
			from := int(math.Round(x))
			x += r.advance()
			yield(t, render.Rect{X: from, Y: top + i*lineH, W: int(math.Round(x)) - from, H: lineH}, r.style.Href)
		}
	}
}

// The marks of a task in text.
const (
	taskOpenRune = '\u2610'
	taskDoneRune = '\u2611'
)

// printedMarker is the marker of the row as text, on the baseline of first, the
// start of its text; false for a block without one.
func (r *blockRow) printedMarker(first PrintedText) (PrintedText, bool) {
	b := r.place.block
	if !b.Kind.Item() {
		return PrintedText{}, false
	}
	box, text := r.bullet.Bounds(), r.bullet.Text()
	if b.Kind == richtext.Task {
		box, text = r.check.Bounds(), string(taskOpenRune)
		if b.Done {
			text = string(taskDoneRune)
		}
	}
	out := PrintedText{Runes: []rune(text), Baseline: first.Baseline, Px: first.Px}
	w := min(float64(box.W)/float64(len(out.Runes)), first.Px/2)
	for i := range out.Runes {
		out.X = append(out.X, float64(box.X+box.W)-float64(w*float64(len(out.Runes)-i)))
		out.W = append(out.W, w)
	}
	return out, true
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
