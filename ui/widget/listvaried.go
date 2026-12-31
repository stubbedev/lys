package widget

// SetVariedHeights gives each row its own height, the one its widget asks
// for at the row's width, where a list's rows otherwise share one; in a
// grid a line is as tall as its tallest cell. Rows are measured as they
// come into view. The rest count as the mean of those measured first, or
// as the row height the list was made with while none is, so the content's
// extent settles as the list is scrolled.
//
// The list scrolls by its rows, not by that extent: the row under the top
// edge of the view, and how far into it the view starts, stay put when a
// height above turns out other than estimated, when the list's width
// changes and its rows wrap anew, when a row in view grows, and when
// RowsMoved tells of rows before it.
func (l *List) SetVariedHeights(on bool) {
	if on == (l.heights != nil) {
		return
	}
	l.heights, l.lines = nil, &l.even
	if on {
		l.probe = nil
		l.heights = newLineHeights(l.even.rowH)
		l.lines = l.heights
	}
	l.InvalidateLayout()
}

// carry moves the offset by d under rows that stand still: d is what
// changed above them.
func (l *List) carry(d int) {
	l.offY += d
	l.corrected += d
}

// measureLine measures line's cells, realizing them, and returns by how
// much the line's height changed.
func (l *List) measureLine(line int) int {
	c, px := l.columns(), 1
	for i := line * c; i < min((line+1)*c, l.model.len()); i++ {
		r := l.realize(i)
		setParents(l, r)
		_, w := l.cellSpan(i)
		px = max(px, r.tall(w))
	}
	return l.heights.set(line, px)
}

// settleLines measures the lines meeting the view, line keeping its place
// in it: those below line push down what follows, those above change what
// is above it. Where that leaves the view past an end of the content, it
// goes back to that end, whose line then keeps its place. Each round but
// the last gives a line a height it did not have, so the rounds end.
func (l *List) settleLines(line int) {
	h := l.heights
	line = min(line, h.n-1)
	for h.n > 0 {
		for i := line; i < h.n && h.top(i) < l.offY+l.view.H; i++ {
			l.measureLine(i)
		}
		for i := line - 1; i >= 0 && h.top(i+1) > l.offY; i-- {
			l.carry(l.measureLine(i))
		}
		if top := h.top(line); h.reestimate() {
			l.carry(h.top(line) - top)
		}
		off := min(max(0, l.offY), l.scrollMax())
		if off == l.offY {
			return
		}
		l.offY, line = off, 0
		if off > 0 {
			line = h.n - 1
		}
	}
	l.offY = 0
}

// resettle follows a change of the view, the gap or the columns from was
// a line, and returns the line that keeps its place (steady), the offset
// into it kept as far as the line still reaches.
func (l *List) resettle(was, gap int) int {
	h := l.heights
	line := l.steady()
	into := l.offY - h.top(line)
	h.setGap(gap)
	if c := l.columns(); c != was {
		h.forget()
		line = line * was / c
	}
	l.countLines()
	line = min(line, h.n-1)
	if line < 0 {
		return 0
	}
	l.measureLine(line)
	l.offY = h.top(line) + min(into, h.height(line)+gap)
	return line
}

// steady is the line whose place in the view a layout keeps: at the very
// top the first, so one new there shows, else the first in view that
// stood in it already. One a removal uncovered or an insertion brought in
// has yet to be measured, and gives way.
func (l *List) steady() int {
	first, c := l.heights.at(l.offY), l.columns()
	if l.offY == 0 {
		return first
	}
	for i := first; i < l.heights.n && l.heights.top(i) < l.offY+l.view.H; i++ {
		if _, stood := l.rows[i*c]; stood {
			return i
		}
	}
	return first
}

// measureUnplaced measures the first lines of a list never arranged for
// the width w, as far as the max height shows, so the height it first
// asks for is near what it needs. Once arranged, the arrange alone
// measures, at the width the list got: a container trying other widths
// leaves the heights be.
func (l *List) measureUnplaced(w int) {
	if l.arranges > 0 {
		l.countLines()
		return
	}
	was := l.columns()
	_, gap := l.spacing()
	l.view.W, l.cols = w, l.fitColumns(w)
	l.resettle(was, gap)
	for i := 1; i < l.heights.n && l.heights.top(i) < l.maxH; i++ {
		l.measureLine(i)
	}
	l.order = nil
	l.heights.reestimate()
}

// askAgain has the list measured again when what it asks for changed
// since it was asked: rows arranged taller or shorter than they were.
func (l *List) askAgain() {
	if now := l.naturalH(); now != l.asked {
		l.asked = now
		l.dropLayout()
	}
}

// measuredAt is how tall line i was measured, 0 for one that was not.
func (h *lineHeights) measuredAt(i int) int {
	b := &h.blocks[h.blockOf(i)]
	if b.heights == nil {
		return 0
	}
	return int(b.heights[i-b.first])
}

// follow makes the lines those of n rows, line i being line to[i] now, or
// gone where that is -1. Those stays reports keep their order, and each
// keeps the height it was measured at.
func (h *lineHeights) follow(to []int, stays []bool, n int) {
	type line struct{ at, px int }
	var moved []line
	for i, at := range to {
		if at >= 0 && !stays[i] {
			if px := h.measuredAt(i); px > 0 {
				moved = append(moved, line{at, px})
			}
		}
	}
	for end := len(to); end > 0; {
		start := end
		for start > 0 && !stays[start-1] {
			start--
		}
		h.remove(start, end-start)
		end = start - 1
	}
	next := 0
	for i, at := range to {
		if stays[i] {
			h.insert(next, at-next)
			next = at + 1
		}
	}
	h.insert(next, n-next)
	for _, l := range moved {
		h.set(l.at, l.px)
	}
}
