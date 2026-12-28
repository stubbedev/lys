package vt

import "strings"

// Place is a place between two cells: before column Column of a line.
type Place struct{ Line, Column int }

// Before reports whether p comes before q.
func (p Place) Before(q Place) bool {
	return p.Line < q.Line || p.Line == q.Line && p.Column < q.Column
}

// Between is the text from one place to another: a line that went on in
// the next without a break is one line, and the blanks ending a line are
// left out.
func (t *Terminal) Between(from, to Place) string {
	var b strings.Builder
	for n := max(from.Line, t.First()); n <= min(to.Line, t.End()-1); n++ {
		l := t.Line(n)
		cells := l.Cells
		if n == to.Line {
			cells = cells[:min(max(to.Column, 0), len(cells))]
		}
		if n == from.Line {
			cells = cells[min(max(from.Column, 0), len(cells)):]
		}
		t.writeCells(&b, cells, !l.Wrapped || n == to.Line)
		if n < to.Line && !l.Wrapped {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// writeCells writes what cells show, the blanks that end them left out
// with trim.
func (t *Terminal) writeCells(b *strings.Builder, cells []Cell, trim bool) {
	if trim {
		for len(cells) > 0 && cells[len(cells)-1].Blank() {
			cells = cells[:len(cells)-1]
		}
	}
	for _, c := range cells {
		if c.Kind != Tail && c.Kind != Gap {
			b.WriteString(t.Text(c))
		}
	}
}

// Screen is the text on the screen, a line a row.
func (t *Terminal) Screen() string {
	var b strings.Builder
	for y, l := range t.lines {
		if y > 0 {
			b.WriteByte('\n')
		}
		t.writeCells(&b, l.Cells, true)
	}
	return b.String()
}
