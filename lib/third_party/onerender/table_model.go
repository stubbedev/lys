package onerender

import (
	"math"
	"sort"
)

// Table model: the grid of cells, rows, row groups and columns of one table
// box (CSS 2.2 section 17.5, CSS Tables 3 section 4).

// Table limits. Columns follow the HTML Standard's processing model for
// tables (colspan and span are clamped to 1000); the slot cap keeps hostile
// spans from allocating a huge grid.
const (
	maxTableColumns = 1000
	maxTableSlots   = 4_000_000
	maxRowSpan      = 65534
)

type tblCell struct {
	box      *Box
	row, col int
	rs, cs   int

	// measure: border-box widths
	mn, mx float64
	fixedW float64 // specified px width, border-box; -1 when none
	pct    float64 // specified percentage width; -1 when none
	pctBP  float64 // border and padding the percentage width adds (content-box), else 0
	minW   float64 // min-width, border-box
	maxW   float64 // max-width, border-box; +Inf when none

	// layout results
	h, base float64
	frag    *Fragment
	// pctDep marks a cell whose content ignored a percentage height in the
	// first layout; the cell is laid out again at its final height.
	pctDep bool
	// softDep marks a cell whose content left a percentage height unresolved.
	softDep bool
	// pend holds the positioned boxes of the cell that wait for its row, when
	// the row is their containing block.
	pend   []pendingPos
	valign uint8 // 0 baseline, 1 top, 2 middle, 3 bottom
	hidden bool  // in collapsed columns only

	// vset says valign was read from the cell's style. It stays with the cell
	// between layouts: a style change makes the model again.
	vset bool
	// placed and pfk record where the cell's memoized fragment was last
	// stretched and shifted, so a clean cell is confirmed without reading its
	// box. They stay between layouts and mean something only while reused.
	placed bool
	pfk    cellFinalKey

	// nat is the cell's own layout at its column width, before the row
	// stretches it; reused marks that it came from the cell's memo, so frag is
	// the fragment of the last layout in its stretched state.
	nat    cellNat
	reused bool

	// measured keeps the width constraints between layouts: the raw content
	// widths, percentage basis and style version they were computed from.
	measured     bool
	rawMn, rawMx float64
	basis        float64
	styleVer     uint64
}

type tblRow struct {
	box       *Box
	group     int // index into groups; -1 for a row that is a direct child of the table
	cells     []int
	specH     float64 // specified px height, -1 when none
	pctH      float64 // specified percentage height, -1 when none
	collapsed bool    // visibility: collapse on the row: no height, no spacing
	zero      bool    // in a collapsed row group: no height, spacing stays
	frag      *Fragment
	memo      rowMemo // the row fragment of the last layout, kept while the model is
}

// rowMemo is the fragment made for a row and the numbers it was made from.
type rowMemo struct {
	f          *Fragment
	x, y, w, h float64
	gx, gy     float64 // the position of the row group's fragment
}

type tblGroup struct {
	box       *Box
	r0, r1    int // rows [r0, r1)
	y, h      float64
	collapsed bool
}

type tblCol struct {
	box, grp  *Box
	fixed     float64 // specified px width, -1 when none
	pct       float64 // specified percentage, -1 when none
	w         float64
	collapsed bool
}

type tblModel struct {
	tb       *Box
	caps     []*Box // in source order
	cols     []tblCol
	colGrps  []colGroupSpan
	groups   []tblGroup
	rows     []tblRow
	cells    []tblCell
	ncols    int
	collapse bool
	// collapsed borders: widths of the outer edges (table border halves),
	// in top, right, bottom, left order
	edgeHalf [4]float64
	hE, vE   []bEdge

	// deps lists every box the model was read from with its version at the
	// time; collapsedTable is the table's flag after the borders were
	// resolved; inUse is set while a layout or measure works on the model.
	deps           []boxVer
	collapsedTable bool
	inUse          bool
}

// boxVer pins a box at the version the model read it.
type boxVer struct {
	b         *Box
	ver, kver uint64
	cell      bool // only its own style and attributes were read, not its children
}

// collectDeps records the table box and every box the model reads: its
// children, the children of row groups and column groups, and the cells.
func (m *tblModel) collectDeps() {
	b := m.tb
	add := func(x *Box) { m.deps = append(m.deps, boxVer{x, x.ver, x.kver, false}) }
	addRow := func(r *Box) {
		add(r)
		for _, cell := range r.Children {
			m.deps = append(m.deps, boxVer{cell, cell.ver, 0, true})
		}
	}
	add(b)
	for _, ch := range b.Children {
		d := ch.Style.Display
		switch {
		case d == DisplayTableRow:
			addRow(ch)
		case isTableRowGroup(d):
			add(ch)
			for _, r := range ch.Children {
				if r.Style.Display == DisplayTableRow {
					addRow(r)
				} else {
					add(r)
				}
			}
		case d == DisplayTableColumnGroup:
			add(ch)
			for _, col := range ch.Children {
				add(col)
			}
		default:
			add(ch)
		}
	}
}

// fresh reports whether no box the model was read from changed since.
func (m *tblModel) fresh() bool {
	for i := range m.deps {
		d := &m.deps[i]
		if d.b.ver != d.ver || !d.cell && d.b.kver != d.kver {
			return false
		}
	}
	return true
}

// reset clears what a layout leaves in the model, so it is used again as
// built.
func (m *tblModel) reset() {
	for i := range m.cells {
		cl := &m.cells[i]
		// The width constraints and the placement stay; tableCellMeasure and
		// the layout check them again.
		cl.h, cl.base, cl.frag, cl.hidden = 0, 0, nil, false
		cl.nat, cl.reused = cellNat{}, false
	}
	for i := range m.rows {
		m.rows[i].frag = nil
	}
	for i := range m.groups {
		m.groups[i].y, m.groups[i].h = 0, 0
	}
	for i := range m.cols {
		m.cols[i].w = 0
	}
}

type colGroupSpan struct {
	box      *Box
	c0, c1   int // columns [c0, c1)
	explicit bool
}

// attrInt reads a non-negative integer attribute of a node (HTML Standard,
// rules for parsing non-negative integers); ok is false when absent or
// invalid.
func (c *layoutCtx) attrInt(id NodeID, name string) (int, bool) {
	if id == NoNode {
		return 0, false
	}
	v, has := c.p.tree.Attr(id, name)
	if !has {
		return 0, false
	}
	i := 0
	for i < len(v) && (v[i] == ' ' || v[i] == '\t' || v[i] == '\n' || v[i] == '\f' || v[i] == '\r') {
		i++
	}
	if i < len(v) && v[i] == '+' {
		i++
	}
	n, digits := 0, 0
	for i < len(v) && v[i] >= '0' && v[i] <= '9' {
		if n < 1<<24 {
			n = n*10 + int(v[i]-'0')
		}
		digits++
		i++
	}
	if digits == 0 {
		return 0, false
	}
	return n, true
}

func (c *layoutCtx) isTag(b *Box, names ...string) bool {
	if b.Node == NoNode {
		return false
	}
	t := c.p.tree.Tag(b.Node)
	for _, n := range names {
		if t == n {
			return true
		}
	}
	return false
}

// buildTableModel reads the children of a table box (already normalised by
// the anonymous-box rules) into a grid. Header and footer groups move to the
// start and end of the row order (CSS 2.2 section 17.2).
func (c *layoutCtx) buildTableModel(b *Box) *tblModel {
	m := &tblModel{tb: b, collapse: b.Style.Table.Collapse}
	type part struct {
		box  *Box
		rows []*Box
	}
	var parts []part
	var header, footer = -1, -1
	for _, ch := range b.Children {
		if ch.OutOfFlow {
			continue
		}
		d := ch.Style.Display
		switch {
		case d == DisplayTableCaption:
			m.caps = append(m.caps, ch)
		case d == DisplayTableColumnGroup:
			c.addColGroup(m, ch)
		case d == DisplayTableColumn:
			c.addCol(m, ch, nil)
		case isTableRowGroup(d):
			p := part{box: ch}
			for _, r := range ch.Children {
				if !r.OutOfFlow && r.Style.Display == DisplayTableRow {
					p.rows = append(p.rows, r)
				}
			}
			if d == DisplayTableHeaderGroup && header < 0 {
				header = len(parts)
			}
			if d == DisplayTableFooterGroup && footer < 0 {
				footer = len(parts)
			}
			parts = append(parts, p)
		case d == DisplayTableRow:
			if n := len(parts); n > 0 && parts[n-1].box == nil {
				parts[n-1].rows = append(parts[n-1].rows, ch)
			} else {
				parts = append(parts, part{rows: []*Box{ch}})
			}
		}
	}
	order := make([]int, 0, len(parts))
	if header >= 0 {
		order = append(order, header)
	}
	for i := range parts {
		if i != header && i != footer {
			order = append(order, i)
		}
	}
	if footer >= 0 {
		order = append(order, footer)
	}

	// The rows and cells are counted first so that their lists are made once.
	nRows, nCells := 0, 0
	for _, pt := range parts {
		nRows += len(pt.rows)
		for _, rb := range pt.rows {
			nCells += len(rb.Children)
		}
	}
	m.rows = make([]tblRow, 0, min(nRows, maxTableSlots))
	m.cells = make([]tblCell, 0, min(nCells, maxTableSlots))

	// Place cells (HTML Standard, forming a table: slots taken by earlier
	// rowspans are skipped; rowspans stop at the end of their row group).
	occ := make([]int, 0, 16)
	slots := 0
	for _, pi := range order {
		pt := parts[pi]
		gi := -1
		if pt.box != nil {
			gi = len(m.groups)
			m.groups = append(m.groups, tblGroup{box: pt.box, r0: len(m.rows), collapsed: pt.box.Style.Visible == VisibilityCollapse})
		}
		for i := range occ {
			occ[i] = 0
		}
		for ri, rb := range pt.rows {
			row := tblRow{box: rb, group: gi, specH: -1, pctH: -1, collapsed: rb.Style.Visible == VisibilityCollapse && !(gi >= 0 && m.groups[gi].collapsed), zero: gi >= 0 && m.groups[gi].collapsed}
			switch h := rb.Style.Height; h.Kind {
			case LengthPx:
				row.specH = math.Max(h.Px, 0)
			case LengthPercent:
				row.pctH = math.Max(h.Pct, 0)
			}
			rowIdx := len(m.rows)
			col := 0
			for _, cb := range rb.Children {
				if cb.OutOfFlow || cb.Style.Display != DisplayTableCell {
					continue
				}
				for col < len(occ) && occ[col] > 0 {
					col++
				}
				cs, rs := 1, 1
				if c.isTag(cb, "td", "th") {
					if v, ok := c.attrInt(cb.Node, "colspan"); ok && v >= 1 {
						cs = v
					}
					if cs > maxTableColumns {
						cs = maxTableColumns
					}
					if v, ok := c.attrInt(cb.Node, "rowspan"); ok {
						rs = v
						if rs > maxRowSpan {
							rs = maxRowSpan
						}
					}
				}
				left := len(pt.rows) - ri
				if rs == 0 || rs > left {
					rs = left
				}
				if col >= maxTableColumns || slots+cs*rs > maxTableSlots {
					cb.bordOv = nil
					continue // dropped: a hostile grid
				}
				if col+cs > maxTableColumns {
					cs = maxTableColumns - col
				}
				if defined := len(m.cols); b.Style.Table.Fixed && defined > 0 && col < defined && col+cs > defined {
					// In a fixed table whose columns come from col elements, a
					// spanning cell fits inside that grid (observed in browsers).
					cs = defined - col
				}
				for len(occ) < col+cs {
					occ = append(occ, 0)
				}
				for j := col; j < col+cs; j++ {
					occ[j] = rs
				}
				slots += cs * rs
				row.cells = append(row.cells, len(m.cells))
				m.cells = append(m.cells, tblCell{box: cb, row: rowIdx, col: col, rs: rs, cs: cs, fixedW: -1, pct: -1, maxW: math.Inf(1)})
				if col+cs > m.ncols {
					m.ncols = col + cs
				}
				col += cs
			}
			for j := range occ {
				if occ[j] > 0 {
					occ[j]--
				}
			}
			m.rows = append(m.rows, row)
		}
		if gi >= 0 {
			m.groups[gi].r1 = len(m.rows)
		}
	}
	if b.Style.Table.Fixed && len(m.cols) > m.ncols && len(m.cells) > 0 {
		// In a fixed table the grid is as wide as its cells reach: columns
		// past the last cell take no part (observed in browsers).
		m.cols = m.cols[:m.ncols]
		for i := range m.colGrps {
			g := &m.colGrps[i]
			g.c0, g.c1 = min(g.c0, m.ncols), min(g.c1, m.ncols)
		}
	}
	for len(m.cols) < m.ncols {
		m.cols = append(m.cols, tblCol{fixed: -1, pct: -1})
	}
	m.ncols = len(m.cols)
	return m
}

func (c *layoutCtx) addColGroup(m *tblModel, g *Box) {
	start := len(m.cols)
	has := false
	for _, ch := range g.Children {
		if ch.Style.Display == DisplayTableColumn {
			has = true
			c.addCol(m, ch, g)
		}
	}
	if !has {
		// A column group without columns stands for span columns.
		n := 1
		if c.isTag(g, "colgroup") {
			if v, ok := c.attrInt(g.Node, "span"); ok && v >= 1 {
				n = v
			}
		}
		for i := 0; i < n && len(m.cols) < maxTableColumns; i++ {
			col := tblCol{grp: g, fixed: -1, pct: -1, collapsed: g.Style.Visible == VisibilityCollapse}
			c.colWidthOf(&col, g)
			m.cols = append(m.cols, col)
		}
	}
	m.colGrps = append(m.colGrps, colGroupSpan{box: g, c0: start, c1: len(m.cols), explicit: has})
}

func (c *layoutCtx) addCol(m *tblModel, cb, g *Box) {
	n := 1
	if c.isTag(cb, "col") {
		if v, ok := c.attrInt(cb.Node, "span"); ok && v >= 1 {
			n = v
		}
	}
	for i := 0; i < n && len(m.cols) < maxTableColumns; i++ {
		col := tblCol{box: cb, grp: g, fixed: -1, pct: -1}
		col.collapsed = cb.Style.Visible == VisibilityCollapse || g != nil && g.Style.Visible == VisibilityCollapse
		c.colWidthOf(&col, cb)
		m.cols = append(m.cols, col)
	}
}

func (c *layoutCtx) colWidthOf(col *tblCol, b *Box) {
	switch w := b.Style.Width; w.Kind {
	case LengthPx:
		col.fixed = math.Max(w.Px, 0)
	case LengthPercent:
		col.pct = math.Max(w.Pct, 0)
	}
}

// ---- collapsed borders (CSS 2.2 section 17.6.2) ----

// bEdge is the winning border of one grid edge segment.
type bEdge struct {
	w     float64
	style BorderStyle
	kind  uint8 // 1 table, 2 column group, 3 column, 4 row group, 5 row, 6 cell
	set   bool
	color Color
}

func borderStyleRank(s BorderStyle) int {
	switch s {
	case BorderDouble:
		return 7
	case BorderSolid:
		return 6
	case BorderDashed:
		return 5
	case BorderDotted:
		return 4
	case BorderRidge:
		return 3
	case BorderOutset:
		return 2
	case BorderGroove:
		return 1
	}
	return 0
}

// beats reports whether border a wins over b in the conflict resolution of
// CSS 2.2 section 17.6.2.1. Equal borders keep the one that came first.
func (a bEdge) beats(b bEdge) bool {
	if !b.set {
		return a.set
	}
	if !a.set {
		return false
	}
	if b.style == BorderHidden {
		return false
	}
	if a.style == BorderHidden {
		return true
	}
	if a.w != b.w {
		return a.w > b.w
	}
	if ra, rb := borderStyleRank(a.style), borderStyleRank(b.style); ra != rb {
		return ra > rb
	}
	return a.kind > b.kind
}

func edgeOf(st *Style, side Edge, kind uint8) bEdge {
	s := st.BorderStyle[side]
	if s == BorderNone {
		return bEdge{}
	}
	if s == BorderHidden {
		return bEdge{style: BorderHidden, kind: kind, set: true}
	}
	return bEdge{w: st.BorderWidth[side], style: s, kind: kind, set: true, color: st.BorderColor[side]}
}

func (e *bEdge) offer(o bEdge) {
	if o.beats(*e) {
		*e = o
	}
}

// resolveCollapsedBorders fills the edge arrays and sets each cell's used
// border widths (half of the winning border on each side) and the table's
// own border halves.
func (c *layoutCtx) resolveCollapsedBorders(m *tblModel) bool {
	nr, nc := len(m.rows), m.ncols
	if (nr+1)*(nc+1)*2 > maxTableSlots || nc == 0 {
		return false
	}
	m.hE = make([]bEdge, (nr+1)*nc)
	m.vE = make([]bEdge, nr*(nc+1))
	h := func(r, col int) *bEdge { return &m.hE[r*nc+col] }
	v := func(r, col int) *bEdge { return &m.vE[r*(nc+1)+col] }
	const (
		top    = 0
		right  = 1
		bottom = 2
		left   = 3
	)
	ts := m.tb.Style
	// Grid columns are logical: a right-to-left table puts column 0 on the
	// right, so the physical left side of the columns [c0, c1) is the grid
	// line after them (CSS 2.2 section 17.5.1; section 17.6.2 resolves the
	// borders on each physical side).
	rtl := ts.Direction == DirectionRTL
	vl := func(r, c0, c1 int) *bEdge {
		if rtl {
			return v(r, c1)
		}
		return v(r, c0)
	}
	vr := func(r, c0, c1 int) *bEdge {
		if rtl {
			return v(r, c0)
		}
		return v(r, c1)
	}
	for j := 0; j < nc; j++ {
		h(0, j).offer(edgeOf(ts, top, 1))
		h(nr, j).offer(edgeOf(ts, bottom, 1))
	}
	for r := 0; r < nr; r++ {
		vl(r, 0, nc).offer(edgeOf(ts, left, 1))
		vr(r, 0, nc).offer(edgeOf(ts, right, 1))
	}
	for _, g := range m.colGrps {
		gs := g.box.Style
		for j := g.c0; j < g.c1; j++ {
			for r := 0; r < nr; r++ {
				if j == g.c0 {
					vl(r, g.c0, g.c1).offer(edgeOf(gs, left, 2))
				}
				if j == g.c1-1 {
					vr(r, g.c0, g.c1).offer(edgeOf(gs, right, 2))
				}
			}
			h(0, j).offer(edgeOf(gs, top, 2))
			h(nr, j).offer(edgeOf(gs, bottom, 2))
		}
	}
	for j := range m.cols {
		cb := m.cols[j].box
		if cb == nil {
			continue
		}
		cs := cb.Style
		for r := 0; r < nr; r++ {
			vl(r, j, j+1).offer(edgeOf(cs, left, 3))
			vr(r, j, j+1).offer(edgeOf(cs, right, 3))
		}
		h(0, j).offer(edgeOf(cs, top, 3))
		h(nr, j).offer(edgeOf(cs, bottom, 3))
	}
	for _, g := range m.groups {
		gs := g.box.Style
		for j := 0; j < nc; j++ {
			h(g.r0, j).offer(edgeOf(gs, top, 4))
			if g.r1 > g.r0 {
				h(g.r1, j).offer(edgeOf(gs, bottom, 4))
			}
		}
		for r := g.r0; r < g.r1; r++ {
			vl(r, 0, nc).offer(edgeOf(gs, left, 4))
			vr(r, 0, nc).offer(edgeOf(gs, right, 4))
		}
	}
	for r := range m.rows {
		rs := m.rows[r].box.Style
		for j := 0; j < nc; j++ {
			h(r, j).offer(edgeOf(rs, top, 5))
			h(r+1, j).offer(edgeOf(rs, bottom, 5))
		}
		vl(r, 0, nc).offer(edgeOf(rs, left, 5))
		vr(r, 0, nc).offer(edgeOf(rs, right, 5))
	}
	for i := range m.cells {
		cl := &m.cells[i]
		cs := cl.box.Style
		for j := cl.col; j < cl.col+cl.cs; j++ {
			h(cl.row, j).offer(edgeOf(cs, top, 6))
			h(cl.row+cl.rs, j).offer(edgeOf(cs, bottom, 6))
		}
		for r := cl.row; r < cl.row+cl.rs; r++ {
			vl(r, cl.col, cl.col+cl.cs).offer(edgeOf(cs, left, 6))
			vr(r, cl.col, cl.col+cl.cs).offer(edgeOf(cs, right, 6))
		}
	}
	width := func(e *bEdge) float64 {
		if e.style == BorderHidden {
			return 0
		}
		return e.w
	}
	// Used widths of the cells' borders and the table's outer halves.
	for i := range m.cells {
		cl := &m.cells[i]
		var t, r, b, l float64
		for j := cl.col; j < cl.col+cl.cs; j++ {
			t = math.Max(t, width(h(cl.row, j)))
			b = math.Max(b, width(h(cl.row+cl.rs, j)))
		}
		for k := cl.row; k < cl.row+cl.rs; k++ {
			l = math.Max(l, width(vl(k, cl.col, cl.col+cl.cs)))
			r = math.Max(r, width(vr(k, cl.col, cl.col+cl.cs)))
		}
		ov := [4]float64{t / 2, r / 2, b / 2, l / 2}
		// What the painter needs of the winning edges along the cell's sides
		// (the first segment of a spanning side stands for it).
		es := [4]*bEdge{h(cl.row, cl.col), vr(cl.row, cl.col, cl.col+cl.cs), h(cl.row+cl.rs, cl.col), vl(cl.row, cl.col, cl.col+cl.cs)}
		cb := &collBorders{outer: [4]bool{cl.row == 0, cl.col+cl.cs == nc, cl.row+cl.rs == nr, cl.col == 0}}
		if rtl {
			cb.outer[1], cb.outer[3] = cb.outer[3], cb.outer[1]
		}
		for k, e := range es {
			if e.style != BorderHidden && e.set {
				cb.style[k], cb.color[k] = e.style, e.color
			}
		}
		cb.half = ov
		cb.mode = ts.WritingMode
		cl.box.collB = cb
		if cl.box.bordOv == nil || *cl.box.bordOv != ov {
			o := ov
			cl.box.bordOv = &o
			cl.box.dropCaches()
			cl.box.intr.valid = false
		}
	}
	m.tb.collapsedTable = true
	m.edgeHalf = [4]float64{}
	for j := 0; j < nc; j++ {
		m.edgeHalf[top] = math.Max(m.edgeHalf[top], width(h(0, j))/2)
		m.edgeHalf[bottom] = math.Max(m.edgeHalf[bottom], width(h(nr, j))/2)
	}
	for r := 0; r < nr; r++ {
		m.edgeHalf[left] = math.Max(m.edgeHalf[left], width(vl(r, 0, nc))/2)
		m.edgeHalf[right] = math.Max(m.edgeHalf[right], width(vr(r, 0, nc))/2)
	}
	return true
}

// sortedSpanning returns the indices of cells that span several columns,
// narrow spans first and, among equal spans, left to right, so the
// distribution is the same on every run.
func (m *tblModel) sortedSpanning() []int {
	var idx []int
	for i := range m.cells {
		if m.cells[i].cs > 1 {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ca, cb := &m.cells[idx[a]], &m.cells[idx[b]]
		if ca.cs != cb.cs {
			return ca.cs < cb.cs
		}
		return ca.col < cb.col
	})
	return idx
}

// physical returns the borders with each side named by the page edge it lies
// on: a table in a vertical writing mode resolves its borders in its own
// frame, whose top, right, bottom and left are other edges of the page
// (CSS Writing Modes 4 section 6.2).
func (cb *collBorders) physical() *collBorders {
	if !cb.mode.Vertical() {
		return cb
	}
	p := *cb
	le := &logicalEdge[cb.mode.flow()]
	for i := range le {
		j := le[i]
		p.style[j], p.color[j], p.half[j], p.outer[j] = cb.style[i], cb.color[i], cb.half[i], cb.outer[i]
	}
	// The empty rows below a cell run down the page only in a horizontal table.
	p.gapBelow = 0
	return &p
}

// collBorders is what painting a cell of a collapsing table needs of the
// borders that won along its sides (CSS 2.2 section 17.6.2): the style and
// colour of each, half its width (the part inside the cell), and whether the
// side lies on the table's outer edge, where the other half belongs to the
// cell too.
type collBorders struct {
	style [4]BorderStyle
	color [4]Color
	half  [4]float64
	outer [4]bool
	// mode is the writing mode of the table, whose frame the sides above are
	// named in: top, right, bottom and left of the frame, not of the page.
	mode WritingMode
	// gapBelow is the height of the empty rows between this cell and the next
	// row that has cells. Browsers paint the bottom border across them (CSS 2.2
	// section 17.6.2 leaves an empty row's borders open; observed in browsers).
	gapBelow float64
}
