package iwa

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The objects a Numbers document's sheets and tables are kept in.
const (
	typeSheet        = 2
	typeTabularInfo  = 6000
	typeTabularModel = 6001
	typeTile         = 6002
	typeDataList     = 6005
	typeHeaders      = 6006
	typeMergeRegions = 6144

	typeCalculationEngine = 4000
	typeOwnerDependencies = 4008
)

// The bounds of a table read: its rows and columns, the cells it holds
// in all, and its merged ranges.
const (
	MaxTableRows   = 1 << 16
	MaxTableCols   = 1 << 10
	MaxTableCells  = 1 << 22
	MaxTableMerges = 1 << 12
)

// numbers reads a Numbers document: each sheet (field 1) its name and
// the tables its drawables are.
func (d *docReading) numbers(m Msg) *Document {
	doc := &Document{Kind: Numbers}
	cells := 0
	deps := d.dependencyMerges(m)
	for _, id := range d.refs(m, 1) {
		sm, ok := d.s.object(id)
		if !ok || sm.Type != typeSheet {
			continue
		}
		name, _ := d.str(Msg(sm.Data), 1)
		sheet := Sheet{Name: name}
		for _, ref := range d.refs(Msg(sm.Data), 2) {
			info, ok := d.s.object(ref)
			if !ok || info.Type != typeTabularInfo {
				continue
			}
			model, ok := d.ref(Msg(info.Data), 2)
			if !ok {
				continue
			}
			if t, ok := d.table(model, &cells, deps); ok {
				sheet.Tables = append(sheet.Tables, t)
			}
		}
		doc.Sheets = append(doc.Sheets, sheet)
	}
	return doc
}

// tableReading is a table being read: its lists of texts, formats,
// formatted texts and styles (of cells and of their text), by index.
type tableReading struct {
	texts, formatted map[uint64]string
	formats          map[uint64]Msg
	styles           map[uint64]uint64
}

// table reads the table model id: its size (fields 6 and 7), name (8),
// its merged ranges, its columns' and rows' sizes, and its tiles'
// cells, within the bounds, counting the cells read into cells.
func (d *docReading) table(id uint64, cells *int, deps dependencyMerges) (Table, bool) {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeTabularModel {
		return Table{}, false
	}
	tm := Msg(m.Data)
	rows, rok := d.uint(tm, 6)
	cols, cok := d.uint(tm, 7)
	if !rok || !cok || rows == 0 || cols == 0 || rows > MaxTableRows || cols > MaxTableCols {
		return Table{}, false
	}
	t := Table{Rows: int(rows), Cols: int(cols)}
	t.Name, _ = d.str(tm, 8)
	grid, ok := d.sub(tm, 4)
	t.Merges = d.merges(tm, grid, deps, t.Rows, t.Cols)
	if !ok {
		return t, true
	}
	tr := tableReading{texts: map[uint64]string{}, formatted: map[uint64]string{}, formats: map[uint64]Msg{}, styles: map[uint64]uint64{}}
	d.dataList(grid, 5, func(i uint64, e Msg) {
		if style, ok := d.ref(e, 4); ok {
			tr.styles[i] = style
		}
	})
	d.dataList(grid, 4, func(i uint64, e Msg) {
		if s, ok := d.str(e, 3); ok {
			tr.texts[i] = s
		}
	})
	for _, list := range []int{11, 22} {
		d.dataList(grid, list, func(i uint64, e Msg) {
			if f, ok := d.sub(e, 6); ok {
				tr.formats[i] = f
			}
		})
	}
	d.dataList(grid, 17, func(i uint64, e Msg) {
		if text, ok := d.ref(e, 9); ok {
			tr.formatted[i] = plainText(d.text(text))
		}
	})
	if rh, ok := d.sub(grid, 1); ok {
		if ref, ok := d.ref(rh, 2); ok {
			t.RowHeights = d.headerSizes(ref, t.Rows)
		}
	}
	if ref, ok := d.ref(grid, 2); ok {
		t.ColWidths = d.headerSizes(ref, t.Cols)
	}
	decal := map[uint64]uint64{}
	if dm, ok := d.sub(grid, 9); ok {
		for _, e := range d.subs(dm, 1) {
			row, rok := d.uint(e, 1)
			key, kok := d.uint(e, 2)
			if rok && kok {
				decal[key] = row
			}
		}
	}
	if tiles, ok := d.sub(grid, 3); ok {
		for _, e := range d.subs(tiles, 1) {
			key, kok := d.uint(e, 1)
			tile, tok := d.ref(e, 2)
			if kok && tok {
				d.tile(&t, &tr, tile, decal[key], cells)
			}
		}
	}
	if lines, ok := d.ref(tm, 49); ok {
		d.gridLines(&t, lines, cells)
	}
	return t, true
}

// merges are the merged ranges of the table model tm of rows by cols,
// whose data store is grid: its merge owner's formulas', else those the
// merge owners' range dependencies on it name, else its merge region
// map's.
func (d *docReading) merges(tm, grid Msg, deps dependencyMerges, rows, cols int) []Merge {
	if m := mergesWithin(d.formulaMerges(tm), rows, cols); len(m) > 0 {
		return m
	}
	if m := mergesWithin(deps.of(d.hauntedOwner(tm)), rows, cols); len(m) > 0 {
		return m
	}
	return mergesWithin(d.regionMerges(grid), rows, cols)
}

// span is a run of rows or columns, its first and its last.
type span struct{ first, last uint64 }

// mergeRange is a merged range as a document names it, unchecked.
type mergeRange struct{ rows, cols span }

// astColonTract is the kind of formula node that names a range.
const astColonTract = 67

// formulaMerges are the ranges the table model tm's merge owner (field
// 47) names in its formula store (2): each formula (3) whose formula
// (2) has a range for its first node (field 1 of its node array, 1), a
// node of kind astColonTract (field 1) whose range (40) runs over its
// first absolute rows (4) and columns (3).
func (d *docReading) formulaMerges(tm Msg) []mergeRange {
	owner, ok := d.sub(tm, 47)
	if !ok {
		return nil
	}
	store, ok := d.sub(owner, 2)
	if !ok {
		return nil
	}
	var out []mergeRange
	for _, pair := range d.subs(store, 3) {
		formula, ok := d.sub(pair, 2)
		if !ok {
			continue
		}
		nodes, ok := d.sub(formula, 1)
		if !ok {
			continue
		}
		node, ok := d.first(nodes, 1)
		if kind, _ := d.uint(node, 1); !ok || kind != astColonTract {
			continue
		}
		tract, ok := d.sub(node, 40)
		if !ok {
			continue
		}
		rows, rok := d.tractSpan(tract, 4)
		cols, cok := d.tractSpan(tract, 3)
		if rok && cok {
			out = append(out, mergeRange{rows: rows, cols: cols})
		}
	}
	return out
}

// tractSpan is the first of a range node's runs field n holds: its
// first (field 1) and its last (2), the first where it has none.
func (d *docReading) tractSpan(tract Msg, n int) (span, bool) {
	run, ok := d.first(tract, n)
	if !ok {
		return span{}, false
	}
	first, ok := d.uint(run, 1)
	if !ok {
		return span{}, false
	}
	last, ok := d.uint(run, 2)
	if !ok {
		last = first
	}
	return span{first, last}, true
}

// regionMerges are the ranges the merge region map of the data store
// grid (field 13) lists (1), each its first cell (1) and its size (2),
// both packed.
func (d *docReading) regionMerges(grid Msg) []mergeRange {
	id, ok := d.ref(grid, 13)
	if !ok {
		return nil
	}
	m, ok := d.s.object(id)
	if !ok || m.Type != typeMergeRegions {
		return nil
	}
	var out []mergeRange
	for _, r := range d.subs(Msg(m.Data), 1) {
		col, row, ook := d.packed(r, 1)
		cols, rows, sok := d.packed(r, 2)
		if ook && sok && cols > 0 && rows > 0 {
			out = append(out, mergeRange{rows: span{row, row + rows - 1}, cols: span{col, col + cols - 1}})
		}
	}
	return out
}

// The kinds of owner whose dependencies a calculation engine records
// that name a table's merged ranges, and that tie a table's haunted
// owner to its base owner.
const (
	ownerKindMerge   = 5
	ownerKindHaunted = 35
)

// uuid identifies an owner of a document's calculation engine.
type uuid struct{ upper, lower uint64 }

// dependencyMerges are the merged ranges a document's merge owners'
// range dependencies name, the first MaxTableMerges of each owner they
// name them on, by that owner, and the base owner of each haunted owner.
type dependencyMerges struct {
	ranges map[uuid][]mergeRange
	bases  map[uuid]uuid
}

// of are the merged ranges of the table whose haunted owner is haunted,
// those named on its base owner; none where ok is false.
func (m dependencyMerges) of(haunted uuid, ok bool) []mergeRange {
	base, known := m.bases[haunted]
	if !ok || !known {
		return nil
	}
	return m.ranges[base]
}

// hauntedOwner is the UUID (field 1) of the table model tm's haunted
// owner (84).
func (d *docReading) hauntedOwner(tm Msg) (uuid, bool) {
	owner, ok := d.sub(tm, 84)
	if !ok {
		return uuid{}, false
	}
	return d.uuid(owner, 1)
}

// dependencyMerges reads the calculation engine of the Numbers document
// doc (its super's field 4, else its own field 3). Its dependency
// tracker (2) maps internal owner IDs to UUIDs in its owner ID map (3),
// each entry (1) an ID (1) and a UUID of four words (2), and lists the
// owners' dependencies (6), each of a kind (3). A haunted owner's ties
// its UUID (1) to its base owner's (12); a merge owner's range
// dependencies (5) are back dependencies (2), each an internal range
// reference (4) of an owner ID (1) and a range (2) from its top left
// column (1) and row (2) to its bottom right column (3) and row (4).
func (d *docReading) dependencyMerges(doc Msg) dependencyMerges {
	out := dependencyMerges{ranges: map[uuid][]mergeRange{}, bases: map[uuid]uuid{}}
	tracker, ok := d.dependencyTracker(doc)
	if !ok {
		return out
	}
	owners := map[uint64]uuid{}
	idMap, _ := d.sub(tracker, 3)
	for _, e := range d.subs(idMap, 1) {
		id, iok := d.uint(e, 1)
		u, uok := d.cfUUID(e, 2)
		if iok && uok {
			owners[id] = u
		}
	}
	for _, ref := range d.refs(tracker, 6) {
		m, ok := d.s.object(ref)
		if !ok || m.Type != typeOwnerDependencies {
			continue
		}
		deps := Msg(m.Data)
		switch kind, _ := d.uint(deps, 3); kind {
		case ownerKindHaunted:
			owner, ook := d.uuid(deps, 1)
			base, bok := d.uuid(deps, 12)
			if ook && bok {
				out.bases[owner] = base
			}
		case ownerKindMerge:
			ranges, _ := d.sub(deps, 5)
			for _, back := range d.subs(ranges, 2) {
				reference, _ := d.sub(back, 4)
				id, iok := d.uint(reference, 1)
				owner, known := owners[id]
				r, rok := d.rangeCoordinates(reference, 2)
				if iok && known && rok && len(out.ranges[owner]) < MaxTableMerges {
					out.ranges[owner] = append(out.ranges[owner], r)
				}
			}
		}
	}
	return out
}

// dependencyTracker is the dependency tracker (field 2) of the Numbers
// document doc's calculation engine.
func (d *docReading) dependencyTracker(doc Msg) (Msg, bool) {
	super, _ := d.sub(doc, 8)
	id, ok := d.ref(super, 4)
	if !ok {
		id, ok = d.ref(doc, 3)
	}
	if !ok {
		return nil, false
	}
	m, ok := d.s.object(id)
	if !ok || m.Type != typeCalculationEngine {
		return nil, false
	}
	return d.sub(Msg(m.Data), 2)
}

// rangeCoordinates is the range field n holds: its top left column
// (field 1) and row (2) and its bottom right column (3) and row (4).
func (d *docReading) rangeCoordinates(m Msg, n int) (mergeRange, bool) {
	c, ok := d.sub(m, n)
	if !ok {
		return mergeRange{}, false
	}
	col0, ok0 := d.uint(c, 1)
	row0, ok1 := d.uint(c, 2)
	col1, ok2 := d.uint(c, 3)
	row1, ok3 := d.uint(c, 4)
	return mergeRange{rows: span{row0, row1}, cols: span{col0, col1}}, ok0 && ok1 && ok2 && ok3
}

// uuid is the UUID field n holds as halves: its lower (field 1) and its
// upper (2).
func (d *docReading) uuid(m Msg, n int) (uuid, bool) {
	u, ok := d.sub(m, n)
	if !ok {
		return uuid{}, false
	}
	lower, lok := d.uint(u, 1)
	upper, uok := d.uint(u, 2)
	return uuid{upper: upper, lower: lower}, lok && uok
}

// cfUUID is the UUID field n holds as four 32-bit words, the lowest
// (field 2) to the highest (5).
func (d *docReading) cfUUID(m Msg, n int) (uuid, bool) {
	u, ok := d.sub(m, n)
	if !ok {
		return uuid{}, false
	}
	var w [4]uint64
	for i := range w {
		v, ok := d.uint(u, 2+i)
		if !ok || v > math.MaxUint32 {
			return uuid{}, false
		}
		w[i] = v
	}
	return uuid{upper: w[3]<<32 | w[2], lower: w[1]<<32 | w[0]}, true
}

// packed is the pair the message field n holds packs in its field 1, a
// 32-bit word: its high 16 bits, a column or a count of columns, and its
// low 16, a row or a count of rows.
func (d *docReading) packed(m Msg, n int) (uint64, uint64, bool) {
	sub, ok := d.sub(m, n)
	if !ok {
		return 0, 0, false
	}
	v, ok := d.fixed32(sub, 1)
	return uint64(v >> 16), uint64(v & 0xffff), ok
}

// mergesWithin are the first MaxTableMerges ranges, those of two cells
// or more within a table of rows by cols that overlap no range kept
// before them.
func mergesWithin(ranges []mergeRange, rows, cols int) []Merge {
	ranges = ranges[:min(len(ranges), MaxTableMerges)]
	var out []Merge
	for _, r := range ranges {
		if r.rows.first > r.rows.last || r.cols.first > r.cols.last ||
			r.rows.last >= intconv.Clamp[uint64](rows) || r.cols.last >= intconv.Clamp[uint64](cols) ||
			r.rows.first == r.rows.last && r.cols.first == r.cols.last {
			continue
		}
		m := Merge{
			Row: intconv.Clamp[int](r.rows.first), Col: intconv.Clamp[int](r.cols.first),
			Rows: intconv.Clamp[int](r.rows.last - r.rows.first + 1), Cols: intconv.Clamp[int](r.cols.last - r.cols.first + 1),
		}
		if !slices.ContainsFunc(out, m.overlaps) {
			out = append(out, m)
		}
	}
	return out
}

// overlaps reports whether m and o share a cell.
func (m Merge) overlaps(o Merge) bool {
	return m.Row < o.Row+o.Rows && o.Row < m.Row+m.Rows && m.Col < o.Col+o.Cols && o.Col < m.Col+m.Cols
}

// The objects a table's cell styles and grid lines are kept in.
const (
	typeCellStyle = 6004
	typeGridLines = 6305
	typeGridLine  = 6306
)

// cellStyleOf is the style of a cell record: its cell style's fill,
// vertical alignment and borders, and its text style's alignment and
// characters, each from the table's style list.
func (d *docReading) cellStyleOf(tr *tableReading, v cellValue) CellStyle {
	var out CellStyle
	if v.hasStyle {
		if id, ok := tr.styles[v.style]; ok {
			out = d.cellStyle(id, 0)
		}
	}
	if v.hasPara {
		if id, ok := tr.styles[v.paraStyle]; ok {
			st := d.style(id, typeParagraphStyle)
			out.Text = st.char.style()
			if st.para.align != nil {
				out.Align, out.Aligned = *st.para.align, true
			}
		}
	}
	return out
}

// cellStyle is the cell style id with its parents': its properties
// (field 11) over its parent's, which its style information (field 1)
// names (field 3): its fill (1, a colour in its field 1), vertical
// alignment (8) and borders top, right, bottom and left (10 to 13).
func (d *docReading) cellStyle(id uint64, depth int) CellStyle {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeCellStyle || depth > maxStyleDepth {
		return CellStyle{}
	}
	var out CellStyle
	if info, ok := d.sub(Msg(m.Data), 1); ok {
		if parent, ok := d.ref(info, 3); ok && parent != id {
			out = d.cellStyle(parent, depth+1)
		}
	}
	props, ok := d.sub(Msg(m.Data), 11)
	if !ok {
		return out
	}
	if fill, ok := d.sub(props, 1); ok {
		if c, ok := d.color(fill, 1); ok {
			out.Fill = &c
		}
	}
	if v, ok := d.uint(props, 8); ok && v <= 2 {
		out.VAlign = VAlign(v)
	}
	for side := range 4 {
		if s, ok := d.stroke(props, 10+side); ok {
			out.Border[side] = &s
		}
	}
	return out
}

// stroke is the line field n holds: its colour (1) and width (2).
func (d *docReading) stroke(m Msg, n int) (Stroke, bool) {
	s, ok := d.sub(m, n)
	if !ok {
		return Stroke{}, false
	}
	c, cok := d.color(s, 1)
	w, wok := d.float(s, 2)
	if !cok || !wok || w <= 0 {
		return Stroke{}, false
	}
	return Stroke{Color: c, Width: w}, true
}

// gridLines lays the grid lines id over the table's cells' borders:
// its lines (fields 4 to 7: the left and right of columns, the top and
// bottom of rows), each a column or row (field 1) and its segments (2),
// each a start (1), a length (2) and a line (3) along it.
func (d *docReading) gridLines(t *Table, id uint64, cells *int) {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeGridLines {
		return
	}
	at := make(map[[2]int]int, len(t.Cells))
	for i, c := range t.Cells {
		at[[2]int{c.Row, c.Col}] = i
	}
	sides := [4]int{3, 1, 0, 2}
	for wh := range 4 {
		vertical := wh < 2
		for _, ref := range d.refs(Msg(m.Data), 4+wh) {
			lm, ok := d.s.object(ref)
			if !ok || lm.Type != typeGridLine {
				continue
			}
			pos, ok := d.uint(Msg(lm.Data), 1)
			if !ok || pos > MaxTableRows {
				continue
			}
			for _, seg := range d.subs(Msg(lm.Data), 2) {
				start, sok := d.uint(seg, 1)
				n, nok := d.uint(seg, 2)
				line, lok := d.stroke(seg, 3)
				if !sok || !nok || !lok || start > MaxTableRows || n > MaxTableRows {
					continue
				}
				for k := int(start); k < int(start+n); k++ {
					row, col := k, int(pos)
					if !vertical {
						row, col = int(pos), k
					}
					if row >= t.Rows || col >= t.Cols {
						break
					}
					i, ok := at[[2]int{row, col}]
					if !ok {
						if *cells >= MaxTableCells {
							return
						}
						*cells++
						i = len(t.Cells)
						at[[2]int{row, col}] = i
						t.Cells = append(t.Cells, Cell{Row: row, Col: col})
					}
					l := line
					t.Cells[i].Style.Border[sides[wh]] = &l
				}
			}
		}
	}
	slices.SortStableFunc(t.Cells, func(a, b Cell) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.Col - b.Col
	})
}

// dataList calls fn with each entry of the data list field n of grid
// refers to: its index (field 1) and the entry (field 3 of the list).
func (d *docReading) dataList(grid Msg, n int, fn func(uint64, Msg)) {
	id, ok := d.ref(grid, n)
	if !ok {
		return
	}
	m, ok := d.s.object(id)
	if !ok || m.Type != typeDataList {
		return
	}
	for _, e := range d.subs(Msg(m.Data), 3) {
		if i, ok := d.uint(e, 1); ok {
			fn(i, e)
		}
	}
}

// headerSizes are the sizes the headers id give n columns or rows,
// each entry an index (field 1) and a size in points (field 2).
func (d *docReading) headerSizes(id uint64, n int) []float32 {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeHeaders {
		return nil
	}
	out := make([]float32, n)
	for _, e := range d.subs(Msg(m.Data), 2) {
		i, iok := d.uint(e, 1)
		size, sok := d.float(e, 2)
		if iok && sok && i < intconv.Clamp[uint64](n) && size >= 0 {
			out[i] = size
		}
	}
	return out
}

// tile reads the cells of the tile id, its rows (field 5) moved down by
// decal: each row's index (field 1) and its cells' records and their
// offsets by column, of the current layout (fields 6 and 7, offsets in
// four-byte units where field 8 says) else the older one (3 and 4).
func (d *docReading) tile(t *Table, tr *tableReading, id uint64, decal uint64, cells *int) {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeTile {
		return
	}
	for _, row := range d.subs(Msg(m.Data), 5) {
		r, ok := d.uint(row, 1)
		if !ok || r+decal >= intconv.Clamp[uint64](t.Rows) {
			continue
		}
		data, offsets, factor, current := d.rowStorage(row)
		if data == nil {
			continue
		}
		for col := 0; col*2+2 <= len(offsets) && col < t.Cols; col++ {
			off := int(binary.LittleEndian.Uint16(offsets[col*2:]))
			if off == 0xffff {
				continue
			}
			off *= factor
			if off >= len(data) {
				continue
			}
			if *cells >= MaxTableCells {
				return
			}
			end := len(data)
			for next := col + 1; next*2+2 <= len(offsets); next++ {
				if o := int(binary.LittleEndian.Uint16(offsets[next*2:])); o != 0xffff && o*factor > off {
					end = min(end, o*factor)
					break
				}
			}
			v, ok := parseCell(data[off:end], current)
			if !ok {
				continue
			}
			c, shows := d.cell(tr, v)
			c.Style = d.cellStyleOf(tr, v)
			if !shows && c.Style == (CellStyle{}) {
				continue
			}
			c.Row, c.Col = intconv.Clamp[int](r+decal), col
			t.Cells = append(t.Cells, c)
			*cells++
		}
	}
}

// rowStorage is a tile row's cell records and their offsets, the unit
// the offsets count in, and whether they are of the current layout.
func (d *docReading) rowStorage(row Msg) ([]byte, []byte, int, bool) {
	if data, ok := d.bytes(row, 6); ok {
		if offsets, ok := d.bytes(row, 7); ok {
			factor := 1
			if wide, _ := d.boolean(row, 8); wide {
				factor = 4
			}
			return data, offsets, factor, true
		}
	}
	if data, ok := d.bytes(row, 3); ok {
		if offsets, ok := d.bytes(row, 4); ok {
			return data, offsets, 1, false
		}
	}
	return nil, nil, 0, false
}

// bytes is the bytes field n holds.
func (r *reading) bytes(m Msg, n int) ([]byte, bool) {
	f, ok := r.last(m, n)
	if !ok || f.Wire != Bytes {
		return nil, false
	}
	return f.Data, true
}

// The kinds of a cell, its record's second byte.
const (
	cellEmpty    = 0
	cellNumber   = 2
	cellText     = 3
	cellDate     = 5
	cellBool     = 6
	cellDuration = 7
	cellError    = 8
	cellRichText = 9
	cellCurrency = 10
)

// cellValue is what a cell record holds.
type cellValue struct {
	kind                  byte
	number                float64
	hasNumber             bool
	text, formatted       uint64
	hasText, hasFormatted bool
	format                uint64
	hasFormat             bool
	style, paraStyle      uint64
	hasStyle, hasPara     bool
}

// cell is the cell record v says, as text, false for one that shows
// nothing.
func (d *docReading) cell(tr *tableReading, v cellValue) (Cell, bool) {
	switch {
	case v.hasFormatted:
		s, ok := tr.formatted[v.formatted]
		return Cell{Text: s}, ok && s != ""
	case v.hasText:
		s, ok := tr.texts[v.text]
		return Cell{Text: s}, ok && s != ""
	case v.kind == cellError:
		return Cell{Text: "#ERROR", Numeric: true}, true
	case !v.hasNumber:
		return Cell{}, false
	}
	var format Msg
	if v.hasFormat {
		format = tr.formats[v.format]
	}
	return Cell{Text: d.formatValue(v, format), Numeric: true}, true
}

// parseCell reads a cell record: its kind (byte 1) and, after its flags
// (a 32-bit word at byte 8 of the current layout, a 16-bit one at byte
// 4 of the older), the values the flags say it holds, in their order.
func parseCell(rec []byte, current bool) (cellValue, bool) {
	if len(rec) < 12 {
		return cellValue{}, false
	}
	v := cellValue{kind: rec[1]}
	at := 12
	u32 := func() (uint64, bool) {
		if at+4 > len(rec) {
			return 0, false
		}
		x := binary.LittleEndian.Uint32(rec[at:])
		at += 4
		return uint64(x), true
	}
	f64 := func() (float64, bool) {
		if at+8 > len(rec) {
			return 0, false
		}
		x := math.Float64frombits(binary.LittleEndian.Uint64(rec[at:]))
		at += 8
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	}
	if !current {
		flags := binary.LittleEndian.Uint16(rec[4:])
		ok := true
		take := func(bit uint16, read func() bool) {
			if ok && flags&bit != 0 {
				ok = read()
			}
		}
		skip := func() bool { _, ok := u32(); return ok }
		take(0x2, func() bool { v.style, v.hasStyle = u32(); return v.hasStyle })
		take(0x80, func() bool { v.paraStyle, v.hasPara = u32(); return v.hasPara })
		take(0x800, skip)
		take(0x400, skip)
		take(0x4, func() bool { v.format, v.hasFormat = u32(); return v.hasFormat })
		take(0x8, skip)
		take(0x1000, skip)
		take(0x10, func() bool { v.text, v.hasText = u32(); return v.hasText })
		take(0x20, func() bool { v.number, v.hasNumber = f64(); return v.hasNumber })
		take(0x40, func() bool { v.number, v.hasNumber = f64(); return v.hasNumber })
		take(0x200, func() bool { v.formatted, v.hasFormatted = u32(); return v.hasFormatted })
		return v, ok
	}
	flags := binary.LittleEndian.Uint32(rec[8:])
	if flags&1 != 0 {
		if at+16 > len(rec) {
			return v, false
		}
		v.number, v.hasNumber = decimal128(rec[at:at+16]), true
		at += 16
	}
	for _, bit := range []uint32{2, 4} {
		if flags&bit != 0 {
			n, ok := f64()
			if !ok {
				return v, false
			}
			v.number, v.hasNumber = n, true
		}
	}
	read := func(dst *uint64, has *bool) bool { *dst, *has = u32(); return *has }
	var skipped uint64
	var seen bool
	for _, f := range []struct {
		bit uint32
		dst *uint64
		has *bool
	}{
		{0x8, &v.text, &v.hasText},
		{0x10, &v.formatted, &v.hasFormatted},
		{0x20, &v.style, &v.hasStyle},
		{0x40, &v.paraStyle, &v.hasPara},
		{0x80, &skipped, &seen},
		{0x100, &skipped, &seen},
		{0x200, &skipped, &seen},
		{0x400, &skipped, &seen},
		{0x800, &skipped, &seen},
	} {
		if flags&f.bit != 0 && !read(f.dst, f.has) {
			return v, false
		}
	}
	result := uint64(0)
	if flags&0x1000 != 0 {
		var ok bool
		if result, ok = u32(); !ok {
			return v, false
		}
	}
	for w := range uint64(6) {
		if flags&(0x2000<<w) == 0 {
			continue
		}
		id, ok := u32()
		if !ok {
			return v, false
		}
		if w+1 == result || (result == 0 && !v.hasFormat) {
			v.format, v.hasFormat = id, true
		}
	}
	return v, true
}

// decimal128 is the decimal a current cell keeps a number as: a
// mantissa of seven little-endian 16-bit words and the low bit of the
// eighth, the rest of which is a sign (its top bit) and twice a power
// of ten biased by 6176.
func decimal128(b []byte) float64 {
	var mantissa float64
	scale := 1.0
	for i := range 7 {
		mantissa += float64(scale * float64(binary.LittleEndian.Uint16(b[2*i:])))
		scale *= 65536
	}
	e := binary.LittleEndian.Uint16(b[14:])
	if e&1 != 0 {
		mantissa += scale
	}
	if e&0x8000 != 0 {
		mantissa = -mantissa
	}
	exp := (int(e&0x7ffe) - 12352) / 2
	return mantissa * gomath.Pow(10, float64(exp))
}

// The format types a cell's number is shown in.
const (
	formatNumber     = 256
	formatCurrency   = 257
	formatPercentage = 258
	formatScientific = 259
	formatDateTime   = 261
	formatCheckbox   = 263
	formatControl    = 265
	formatTimeSpan   = 268
)

// iworkEpoch is the moment a cell's dates count seconds from, 2001-01-01
// UTC, in Unix seconds.
const iworkEpoch = 978307200

// formatValue is the text of a cell's value in its format: a number in
// its decimal places, with thousands separated, a currency's symbol or
// as a percentage or in scientific notation; a date in its pattern; a
// truth value as TRUE or FALSE; a duration as hours, minutes and
// seconds.
func (r *reading) formatValue(v cellValue, f Msg) string {
	typ, _ := r.uint(f, 1)
	if typ == formatControl {
		typ, _ = r.uint(f, 24)
	}
	switch {
	case v.kind == cellBool || typ == formatCheckbox:
		if v.number != 0 {
			return "TRUE"
		}
		return "FALSE"
	case v.kind == cellDate || typ == formatDateTime:
		pattern, _ := r.str(f, 14)
		return formatDate(time.Unix(iworkEpoch, 0).UTC().Add(time.Duration(v.number*float64(time.Second))), pattern)
	case v.kind == cellDuration || typ == formatTimeSpan:
		return formatDuration(v.number)
	}
	decimals := -1
	if n, ok := r.uint(f, 2); ok && n <= 20 {
		decimals = int(n)
	} else if n, ok := r.uint(f, 9); ok && n <= 20 {
		decimals = int(n)
	}
	thousands, _ := r.boolean(f, 4)
	switch typ {
	case formatPercentage:
		return formatNumberText(v.number*100, decimals, thousands) + "%"
	case formatScientific:
		return strconv.FormatFloat(v.number, 'E', max(decimals, 2), 64)
	case formatCurrency:
		code, _ := r.str(f, 3)
		return currencySymbol(code) + formatNumberText(v.number, max(decimals, 2), thousands)
	}
	if v.kind == cellCurrency {
		return formatNumberText(v.number, max(decimals, 2), thousands)
	}
	return formatNumberText(v.number, decimals, thousands)
}

// formatNumberText is n in decimals places (-1 for as few as it takes,
// to 12 significant digits), its thousands separated by commas where
// thousands says.
func formatNumberText(n float64, decimals int, thousands bool) string {
	var s string
	if decimals < 0 {
		s = strconv.FormatFloat(n, 'g', 12, 64)
		if strings.ContainsAny(s, "e") {
			return s
		}
	} else {
		s = strconv.FormatFloat(n, 'f', decimals, 64)
	}
	if !thousands {
		return s
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if hasFrac {
		return sign + b.String() + "." + frac
	}
	return sign + b.String()
}

// currencySymbol is the symbol a currency code is written with, else
// the code and a space.
func currencySymbol(code string) string {
	switch code {
	case "", "USD":
		return "$"
	case "EUR":
		return "€"
	case "GBP":
		return "£"
	case "JPY", "CNY":
		return "¥"
	}
	return code + " "
}

// formatDuration is seconds as hours, minutes and seconds.
func formatDuration(seconds float64) string {
	sign := ""
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	s := int64(seconds + 0.5)
	return sign + strconv.FormatInt(s/3600, 10) + ":" + twoDigits(int(s/60%60)) + ":" + twoDigits(int(s%60))
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// formatDate is t in the date pattern (Unicode's: y, M, d, H, h, m, s,
// a, E, and text in quotes), its date as year, month and day for none.
func formatDate(t time.Time, pattern string) string {
	if pattern == "" {
		if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
			return t.Format(time.DateOnly)
		}
		return t.Format(time.DateTime)
	}
	var b strings.Builder
	for i := 0; i < len(pattern); {
		c := pattern[i]
		n := 1
		for i+n < len(pattern) && pattern[i+n] == c {
			n++
		}
		switch c {
		case '\'':
			end := strings.IndexByte(pattern[i+1:], '\'')
			if end < 0 {
				b.WriteString(pattern[i+1:])
				return b.String()
			}
			b.WriteString(pattern[i+1 : i+1+end])
			i += end + 2
			continue
		case 'y':
			if n == 2 {
				b.WriteString(twoDigits(t.Year() % 100))
			} else {
				b.WriteString(strconv.Itoa(t.Year()))
			}
		case 'M':
			switch {
			case n >= 4:
				b.WriteString(t.Month().String())
			case n == 3:
				b.WriteString(t.Month().String()[:3])
			case n == 2:
				b.WriteString(twoDigits(int(t.Month())))
			default:
				b.WriteString(strconv.Itoa(int(t.Month())))
			}
		case 'd':
			if n >= 2 {
				b.WriteString(twoDigits(t.Day()))
			} else {
				b.WriteString(strconv.Itoa(t.Day()))
			}
		case 'E':
			if n >= 4 {
				b.WriteString(t.Weekday().String())
			} else {
				b.WriteString(t.Weekday().String()[:3])
			}
		case 'H':
			b.WriteString(digits(t.Hour(), n))
		case 'h':
			h := t.Hour() % 12
			if h == 0 {
				h = 12
			}
			b.WriteString(digits(h, n))
		case 'm':
			b.WriteString(digits(t.Minute(), n))
		case 's':
			b.WriteString(digits(t.Second(), n))
		case 'a':
			if t.Hour() < 12 {
				b.WriteString("AM")
			} else {
				b.WriteString("PM")
			}
		default:
			b.WriteString(pattern[i : i+n])
		}
		i += n
	}
	return b.String()
}

// digits is v, two digits for n of two or more.
func digits(v, n int) string {
	if n >= 2 {
		return twoDigits(v)
	}
	return strconv.Itoa(v)
}

// plainText is paragraphs' text, a line each.
func plainText(paras []Paragraph) string {
	lines := make([]string, len(paras))
	for i, p := range paras {
		var b strings.Builder
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
		lines[i] = b.String()
	}
	return strings.Join(lines, "\n")
}
