package richtext

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// The runes that end a cell and a row of a Table's text.
const (
	cellEnd = '\t'
	rowEnd  = '\n'
)

const cellEnds = string(cellEnd) + string(rowEnd)

// Cell is a cell of a Table block: its row, the header 0, its column, and
// where its text starts and ends in the block's.
type Cell struct {
	Row, Column int
	From, To    int
	Spans       []Span
}

// NewTable is an empty table of rows, its header among them, and columns.
func NewTable(rows, columns int) Block {
	return Block{Kind: Table, Columns: make([]Align, max(columns, 1)), Spans: []Span{{Text: strings.Repeat(string(rowEnd), max(rows, 1)-1)}}}.squared()
}

// Cells are the cells of a Table, row by row.
func (b Block) Cells() []Cell {
	var out []Cell
	cur := Cell{}
	at := 0
	end := func() {
		cur.To = at
		out = append(out, cur)
	}
	for _, sp := range b.Spans {
		rest := sp.Text
		for rest != "" {
			i := strings.IndexAny(rest, cellEnds)
			if i < 0 {
				i = len(rest)
			}
			if i > 0 {
				cur.Spans = joined(cur.Spans, Span{Text: rest[:i], Style: sp.Style})
				at += utf8.RuneCountInString(rest[:i])
			}
			if i == len(rest) {
				break
			}
			end()
			at++
			next := Cell{Row: cur.Row, Column: cur.Column + 1, From: at}
			if rest[i] == rowEnd {
				next = Cell{Row: cur.Row + 1, From: at}
			}
			cur, rest = next, rest[i+1:]
		}
	}
	end()
	return out
}

// Rows is how many rows a Table has, its header among them.
func (b Block) Rows() int { return strings.Count(b.Text(), string(rowEnd)) + 1 }

// CellAt is the cell of a Table that rune at of its text is in.
func (b Block) CellAt(at int) Cell {
	cells := b.Cells()
	i := slices.IndexFunc(cells, func(c Cell) bool { return at <= c.To })
	if i < 0 {
		i = len(cells) - 1
	}
	return cells[i]
}

// grid is a Table's cells as rows of runs.
func (b Block) grid() [][][]Span {
	rows := make([][][]Span, b.Rows())
	for _, c := range b.Cells() {
		rows[c.Row] = append(rows[c.Row], c.Spans)
	}
	return rows
}

// gridded is b with the cells of rows, each as many as its columns: what a
// row has more goes in its last cell.
func (b Block) gridded(rows [][][]Span) Block {
	n := len(b.Columns)
	var spans []Span
	for i, row := range rows {
		if i > 0 {
			spans = joined(spans, Span{Text: string(rowEnd)})
		}
		for len(row) > n {
			last := len(row) - 1
			row = append(slices.Clone(row[:last-1]), slices.Concat(row[last-1], []Span{{Text: " "}}, row[last]))
		}
		for c := range n {
			if c > 0 {
				spans = joined(spans, Span{Text: string(cellEnd)})
			}
			if c < len(row) {
				for _, sp := range row[c] {
					spans = joined(spans, sp)
				}
			}
		}
	}
	return b.with(spans)
}

// squared is a Table with a cell a column in every row.
func (b Block) squared() Block {
	rows := b.grid()
	if len(b.Columns) == 0 {
		b.Columns = make([]Align, len(rows[0]))
	}
	return b.gridded(rows)
}

// flat is spans as a cell holds them: on one line, pictures by their names.
func flat(blocks []Block) []Span {
	var out []Span
	clean := strings.NewReplacer(string(cellEnd), " ", string(rowEnd), " ")
	for i, b := range blocks {
		if i > 0 {
			out = joined(out, Span{Text: " "})
		}
		for _, sp := range b.Spans {
			if sp.object() {
				sp = Span{Text: sp.Picture.name}
			}
			out = joined(out, Span{Text: clean.Replace(sp.Text), Style: sp.Style})
		}
	}
	return out
}

// replaceCells puts spans in place of the text of Table i from rune from
// to rune to, the cells between them left empty.
func (d Doc) replaceCells(i, from, to int, spans []Span) (Doc, Pos) {
	bs := slices.Clone(d.all())
	left, rest := cut(bs[i].Spans, from)
	mid, right := cut(rest, to-from)
	var ends strings.Builder
	for _, r := range (Block{Spans: mid}).Text() {
		if strings.ContainsRune(cellEnds, r) {
			ends.WriteRune(r)
		}
	}
	bs[i] = bs[i].with(slices.Concat(left, spans, []Span{{Text: ends.String()}}, right)).squared()
	return d.of(bs), Pos{Block: i, Offset: from + (Block{Spans: spans}).Len()}
}

// editTable is d with the Table p is in as f makes its rows and columns,
// and the start of its cell at row and column f returns; false where p is
// in no table.
func (d Doc) editTable(p Pos, f func(b *Block, rows [][][]Span, at Cell) (edited [][][]Span, row, column int)) (Doc, Pos, bool) {
	p = d.Clamp(p)
	b := d.Block(p.Block)
	if b.Kind != Table {
		return d, p, false
	}
	b.Columns = slices.Clone(b.Columns)
	rows, row, column := f(&b, b.grid(), b.CellAt(p.Offset))
	bs := slices.Clone(d.all())
	bs[p.Block] = b.gridded(rows)
	return d.of(bs), Pos{Block: p.Block, Offset: bs[p.Block].cellStart(row, column)}, true
}

// cellStart is where the cell at row and column starts, the last cell for
// one past it.
func (b Block) cellStart(row, column int) int {
	cells := b.Cells()
	return cells[min(row*len(b.Columns)+column, len(cells)-1)].From
}

// InsertRow puts an empty row under the one p is in.
func (d Doc) InsertRow(p Pos) (Doc, Pos, bool) {
	return d.editTable(p, func(_ *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		return slices.Insert(rows, at.Row+1, nil), at.Row + 1, 0
	})
}

// InsertColumn puts an empty column after the one p is in.
func (d Doc) InsertColumn(p Pos) (Doc, Pos, bool) {
	return d.editTable(p, func(b *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		b.Columns = slices.Insert(b.Columns, at.Column+1, AlignNone)
		for i := range rows {
			rows[i] = slices.Insert(rows[i], at.Column+1, nil)
		}
		return rows, at.Row, at.Column + 1
	})
}

// MoveRow makes the row p is in row to: the first one is the header, whichever
// it was before.
func (d Doc) MoveRow(p Pos, to int) (Doc, Pos, bool) {
	return d.editTable(p, func(_ *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		to := min(max(to, 0), len(rows)-1)
		return moved(rows, at.Row, to), to, at.Column
	})
}

// MoveColumn makes the column p is in column to.
func (d Doc) MoveColumn(p Pos, to int) (Doc, Pos, bool) {
	return d.editTable(p, func(b *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		to := min(max(to, 0), len(b.Columns)-1)
		b.Columns = moved(b.Columns, at.Column, to)
		for i := range rows {
			rows[i] = moved(rows[i], at.Column, to)
		}
		return rows, at.Row, to
	})
}

// moved is s with the one at from at to.
func moved[T any](s []T, from, to int) []T {
	one := s[from]
	return slices.Insert(slices.Delete(s, from, from+1), to, one)
}

// DeleteRow takes out the row p is in, the row after a header becoming the
// header; the last row left takes the table with it.
func (d Doc) DeleteRow(p Pos) (Doc, Pos, bool) {
	if b := d.Block(d.Clamp(p).Block); b.Kind == Table && b.Rows() == 1 {
		return d.withoutTable(p)
	}
	return d.editTable(p, func(_ *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		return slices.Delete(rows, at.Row, at.Row+1), min(at.Row, len(rows)-2), at.Column
	})
}

// DeleteColumn takes out the column p is in; the last one left takes the
// table with it.
func (d Doc) DeleteColumn(p Pos) (Doc, Pos, bool) {
	if b := d.Block(d.Clamp(p).Block); b.Kind == Table && len(b.Columns) == 1 {
		return d.withoutTable(p)
	}
	return d.editTable(p, func(b *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		b.Columns = slices.Delete(b.Columns, at.Column, at.Column+1)
		for i := range rows {
			rows[i] = slices.Delete(rows[i], at.Column, at.Column+1)
		}
		return rows, at.Row, min(at.Column, len(b.Columns)-1)
	})
}

// AlignColumn sets how the column p is in sets its cells.
func (d Doc) AlignColumn(p Pos, a Align) (Doc, bool) {
	out, _, ok := d.editTable(p, func(b *Block, rows [][][]Span, at Cell) ([][][]Span, int, int) {
		b.Columns[at.Column] = a
		return rows, at.Row, at.Column
	})
	return out, ok
}

// withoutTable is d with an empty paragraph for the table p is in.
func (d Doc) withoutTable(p Pos) (Doc, Pos, bool) {
	bs := slices.Clone(d.all())
	bs[p.Block] = bs[p.Block].fresh().as(Paragraph).with(nil)
	return d.of(nested(bs)), Pos{Block: p.Block}, true
}
