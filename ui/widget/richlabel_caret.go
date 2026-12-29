package widget

import (
	"math"
	"unicode/utf8"
)

// caretAt is where a caret before rune at of the text stands: its x, and
// its row's top and height. Past the text's shaped end, where a row ends in
// spaces, it stands as many spaces on.
func (l *RichLabel) caretAt(at int) (x, top, h int) {
	if l.lines == nil {
		lineH, _ := l.lineBox()
		return l.content.X, l.content.Y, lineH
	}
	row := l.rowOf(at)
	lineX, _ := l.rowGeom(row)
	first, lineH, _ := l.rowStack()
	k := at - l.lineStarts[row]
	px := lineX
	shown := 0
	var last TextStyle
	for _, run := range l.lines[row].runs {
		n := utf8.RuneCountInString(run.sh.Text())
		if k >= run.start && k <= run.start+n {
			return int(math.Round(px + run.sh.CaretPositions()[k-run.start])), first + row*lineH, lineH
		}
		shown, last = max(shown, run.start+n), run.style
		px += run.sh.Advance()
	}
	if k > shown {
		px += float64(float64(k-shown) * l.faceFor(last).Shape(" ", l.runPx(last)).Advance())
	}
	return int(math.Round(px)), first + row*lineH, lineH
}

// rowOf is the row a caret before rune at stands on.
func (l *RichLabel) rowOf(at int) int {
	row := 0
	for i, s := range l.lineStarts {
		if s <= at {
			row = i
		}
	}
	return row
}

// rowSpan is the row a caret before rune at stands on, from its first rune to
// where its text ends.
func (l *RichLabel) rowSpan(at int) (start, end int) {
	if l.lines == nil {
		return 0, l.runes
	}
	row := l.rowOf(at)
	start, end = l.lineStarts[row], l.runes
	if row+1 < len(l.lineStarts) {
		rs := []rune(l.text)
		end = l.lineStarts[row+1]
		for end > start && isRowEnd(rs[end-1]) {
			end--
		}
	}
	return start, end
}

// runeNear is the rune nearest p, on the first row for a point above the text
// and on the last for one under it.
func (l *RichLabel) runeNear(p Point) int {
	if len(l.lines) > 0 {
		top, lineH, _ := l.rowStack()
		p.Y = min(max(p.Y, top), top+len(l.lines)*lineH-1)
	}
	return min(l.RuneAt(p), l.runes)
}

// runeInRow is the rune of the row dir rows from the one rune at stands on
// that is nearest x, false where the text has no such row.
func (l *RichLabel) runeInRow(at, dir, x int) (int, bool) {
	row := l.rowOf(at) + dir
	if row < 0 || row >= len(l.lines) {
		return 0, false
	}
	top, lineH, _ := l.rowStack()
	return l.RuneAt(Point{X: x, Y: top + row*lineH + lineH/2}), true
}
