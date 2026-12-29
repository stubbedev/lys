package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// tableBody is a table as a grid of cells, each a label of its own. The runes
// of the block's text between two cells show nowhere.
type tableBody struct {
	e     *BlockEditor
	grid  *Grid
	cells []tableCell
	// rows and columns are the table's as the grid stands.
	rows, columns int
	comp          composing
}

type tableCell struct {
	richtext.Cell
	box   *Box
	label *RichLabel
}

func newTableBody(e *BlockEditor) *tableBody {
	t := &tableBody{e: e, grid: NewGrid(0, 0)}
	t.grid.AddClass(blockTableClass)
	return t
}

func (t *tableBody) widget() Widget { return t.grid }

func (t *tableBody) show(b richtext.Block, c composing) {
	t.comp = c
	cells := b.Cells()
	if rows, columns := b.Rows(), len(b.Columns); rows != t.rows || columns != t.columns {
		t.build(rows, columns)
	}
	at := -1
	if c.on() {
		at = cellOf(cells, c.at)
	}
	for i := range t.cells {
		cell := &t.cells[i]
		cell.Cell = cells[i]
		cell.label.SetAlignment(cellAlign(b.Columns[cell.Column]))
		base := TextStyle{}
		if cell.Row == 0 {
			base = withWeight(base, weightBold)
		}
		in := c.from(cell.From)
		if i != at {
			in.text = nil
		}
		cell.label.SetRuns(t.e.runs(cell.label, cell.Spans, base, in))
	}
}

func cellAlign(a richtext.Align) render.Alignment {
	switch a {
	case richtext.AlignCenter:
		return render.AlignCenter
	case richtext.AlignRight:
		return render.AlignEnd
	}
	return render.AlignStart
}

// build fills the grid with the cells of a table of rows and columns.
func (t *tableBody) build(rows, columns int) {
	for _, c := range t.cells {
		t.grid.Remove(c.box)
	}
	t.rows, t.columns = rows, columns
	t.cells = make([]tableCell, 0, rows*columns)
	for row := range rows {
		for column := range columns {
			c := tableCell{box: NewBox(Column, 0, 0), label: t.e.newText()}
			c.box.AddClass(blockCellClass)
			c.box.SetClass(blockHeaderClass, row == 0)
			c.box.SetClass(blockLastClass, row == rows-1)
			c.box.SetClass(blockFirstClass, column == 0)
			c.box.Append(c.label, false)
			t.grid.Attach(c.box, column, row, 1, 1)
			t.cells = append(t.cells, c)
		}
	}
}

// cellOf is the index of the cell of cells rune at of the block is in.
func cellOf(cells []richtext.Cell, at int) int {
	i := slices.IndexFunc(cells, func(c richtext.Cell) bool { return at <= c.To })
	if i < 0 {
		return len(cells) - 1
	}
	return i
}

// cellAt is the cell rune at is in, and the rune of its label at is: past what
// is composed there, the runes composed count.
func (t *tableBody) cellAt(at int) (*tableCell, int) {
	find := at
	if t.comp.on() && at > t.comp.at {
		find = max(t.comp.at, at-len(t.comp.text))
	}
	i := slices.IndexFunc(t.cells, func(c tableCell) bool { return find <= c.To })
	if i < 0 {
		i = len(t.cells) - 1
	}
	return &t.cells[i], at - t.cells[i].From
}

func (t *tableBody) caretAt(at int) (x, top, h int) {
	c, in := t.cellAt(at)
	return c.label.caretAt(in)
}

// runeAt is the rune nearest p in the cell p is over, or the one nearest it.
func (t *tableBody) runeAt(p Point) int {
	var near *tableCell
	for i := range t.cells {
		c := &t.cells[i]
		b := c.box.Bounds()
		if c.Row > 0 && p.Y < b.Y || c.Column > 0 && p.X < b.X {
			continue
		}
		near = c
	}
	return near.From + min(near.label.runeNear(p), near.To-near.From)
}

func (t *tableBody) labels() []*RichLabel {
	out := make([]*RichLabel, len(t.cells))
	for i, c := range t.cells {
		out[i] = c.label
	}
	return out
}

func (t *tableBody) rowSpan(at int) (start, end int) {
	c, in := t.cellAt(at)
	start, end = c.label.rowSpan(in)
	return c.From + start, c.From + end
}

// next is a row of the cell's text, and past it the cell in the next row.
func (t *tableBody) next(at, dir, x int) (int, bool) {
	c, in := t.cellAt(at)
	if to, ok := c.label.runeInRow(in, dir, x); ok {
		return c.From + to, true
	}
	i := (c.Row+dir)*t.columns + c.Column
	if i < 0 || i >= len(t.cells) {
		return 0, false
	}
	return t.runeAt(edgeOf(t.cells[i].box, dir, x)), true
}

// edgeOf is the point at x inside w where a caret going dir enters it.
func edgeOf(w Boundser, dir, x int) Point {
	b := w.Bounds()
	if dir < 0 {
		return Point{X: x, Y: b.Y + b.H - 1}
	}
	return Point{X: x, Y: b.Y}
}

func (t *tableBody) mark(from, to int) {
	for _, c := range t.cells {
		markLabel(c.label, max(from, c.From)-c.From, min(to, c.To)-c.From)
	}
}

func (t *tableBody) found(at []RuneRange) {
	for _, c := range t.cells {
		var in []RuneRange
		for _, r := range at {
			if from, to := max(r.Start, c.From), min(r.End, c.To); from < to {
				in = append(in, RuneRange{Start: from - c.From, End: to - c.From})
			}
		}
		c.label.setFound(in)
	}
}
