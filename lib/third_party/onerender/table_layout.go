package onerender

import "math"

// tableGeom is what the table-level width and border resolution produces
// before columns are laid out.
type tableEdges struct {
	bt, br, bb, bl float64
	pt, pr, pb, pl float64
}

func (t tableEdges) bpH() float64 { return t.bl + t.br + t.pl + t.pr }
func (t tableEdges) bpV() float64 { return t.bt + t.bb + t.pt + t.pb }

// tableEdgesOf returns the border and padding of the table box: the style's
// in the separated model, half the winning collapsed borders and no padding
// in the collapsing model (CSS 2.2 section 17.6.2).
func tableEdgesOf(e edgeSet, m *tblModel) tableEdges {
	if m.collapse {
		return tableEdges{bt: m.edgeHalf[0], br: m.edgeHalf[1], bb: m.edgeHalf[2], bl: m.edgeHalf[3]}
	}
	return tableEdges{e.bt, e.br, e.bb, e.bl, e.pt, e.pr, e.pb, e.pl}
}

func (m *tblModel) spacing() (h, v float64) {
	if m.collapse {
		return 0, 0
	}
	s := m.tb.Style.Table
	return s.SpacingH, s.SpacingV
}

// prepare builds the model and resolves collapsed borders; it clears the
// border overrides the cells carry when the table separates its borders.
func (c *layoutCtx) tablePrepare(b *Box) *tblModel {
	if m := b.tmodel; m != nil && !m.inUse && m.fresh() {
		// Nothing the model reads changed: its grid and resolved borders stand.
		m.reset()
		m.inUse = true
		b.collapsedTable = m.collapsedTable
		return m
	}
	m := c.buildTableModel(b)
	b.collapsedTable = false
	if m.collapse && !c.resolveCollapsedBorders(m) {
		m.collapse = false
	}
	if !m.collapse {
		for i := range m.cells {
			cb := m.cells[i].box
			cb.collB = nil
			if cb.bordOv != nil {
				cb.bordOv = nil
				cb.dropCaches()
				cb.intr.valid = false
			}
		}
	}
	m.collapsedTable = b.collapsedTable
	m.collectDeps()
	m.inUse = true
	if b.tmodel == nil || !b.tmodel.inUse {
		b.tmodel = m
	}
	return m
}

// liveCols counts the columns that take space.
func (m *tblModel) liveCols() int {
	n := 0
	for j := range m.cols {
		if !m.cols[j].collapsed {
			n++
		}
	}
	return n
}

func (m *tblModel) liveRows() int {
	n := 0
	for i := range m.rows {
		if !m.rows[i].collapsed {
			n++
		}
	}
	return n
}

// tableWidthIsDefinite reports whether table-layout: fixed applies: a table
// whose width is not auto (CSS 2.2 section 17.5.2.1).
func tableWidthIsDefinite(st *Style, in *flowIn) bool {
	if in != nil && in.hasFixedW {
		return true
	}
	switch st.Width.Kind {
	case LengthPx, LengthCalc:
		return true
	case LengthPercent:
		return in == nil || !in.cbWIndef
	case LengthStretch:
		// stretch is the containing block's width, definite when that is
		// (CSS Sizing 4 section 4.1).
		return in != nil && !in.cbWIndef && !in.shrink
	}
	return false
}

// tableIntrinsic returns the min-content and max-content border-box widths of
// a table, captions included.
func (c *layoutCtx) tableIntrinsic(b *Box) (min, max float64) {
	m := c.tablePrepare(b)
	defer func() { m.inUse = false }()
	e := resolveEdges(b.Style, 0)
	te := tableEdgesOf(e, m)
	c.tableCellMeasure(m, 0)
	sH, _ := m.spacing()
	live := m.liveCols()
	space := 0.0
	if live > 0 {
		space = sH * float64(live+1)
	}
	var amin, amax float64
	if b.Style.Table.Fixed && tableWidthIsDefinite(b.Style, nil) {
		_, need := c.fixedLayoutColumns(m, 0)
		amin, amax = need, need
	} else {
		cons := c.tableColumns(m, sH)
		amin, amax = tableAutoBounds(cons)
	}
	min = amin + space + te.bpH()
	max = amax + space + te.bpH()
	b.tblBP = te.bpH()
	for _, cp := range m.caps {
		cmn, cmx := c.contribution(cp)
		_ = cmx // a caption wraps to the table; only its min-content widens it
		min = math.Max(min, cmn)
	}
	max = math.Max(max, min)
	c.tableClearFlags(m)
	return
}

// tableUnboundedMax stands for the unbounded max-content width of a fixed
// table with a percentage width, in px.
const tableUnboundedMax = 1e6

// tableContribution is a table's contribution to the intrinsic size of its
// container: its margin box (CSS Sizing 3 section 5).
func (c *layoutCtx) tableContribution(b *Box) (min, max float64) {
	st := b.Style
	tmin, tmax := c.intrinsicBox(b)
	e := edgeSetNoPercent(st)
	mm := e.ml + e.mr
	bp := b.tblBP
	min, max = tmin, tmax
	if st.Width.Kind == LengthPx || st.Width.Kind == LengthCalc && !st.Width.HasPercent() {
		w := st.Width.Resolve(0)
		if st.BoxSizing != BoxSizingBorder {
			w += bp
		}
		w = math.Max(w, tmin)
		min, max = w, w
	}
	// Observed in browsers: a table-layout: fixed table whose width is a
	// percentage has no max-content size to speak of (its columns take the
	// percentage of whatever room the container gives), so it contributes an
	// effectively unbounded one, max-width included. A flex item holding
	// one then takes the container's width or shrinks in proportion to it
	// instead of collapsing to the borders.
	unbounded := st.Table.Fixed && st.Width.Kind == LengthPercent
	if unbounded {
		max = math.Max(max, tableUnboundedMax)
	}
	if l := st.MaxWidth; l.Kind == LengthPx {
		v := l.Px
		if st.BoxSizing != BoxSizingBorder {
			v += bp
		}
		min = math.Min(min, v)
		if !unbounded {
			max = math.Min(max, v)
		}
	}
	if l := st.MinWidth; l.Kind == LengthPx {
		v := l.Px
		if st.BoxSizing != BoxSizingBorder {
			v += bp
		}
		min, max = math.Max(min, v), math.Max(max, v)
	}
	return min + mm, max + mm
}

// tableClearFlags marks the boxes laid out here as clean; rows, row groups
// and columns never go through the block layout that does it.
func (c *layoutCtx) tableClearFlags(m *tblModel) {
	for i := range m.rows {
		r := m.rows[i].box
		r.dirty, r.sub = false, false
		if r.Parent != nil && r.Parent != m.tb {
			r.Parent.dirty, r.Parent.sub = false, false
		}
	}
	for i := range m.groups {
		g := m.groups[i].box
		g.dirty, g.sub = false, false
	}
	for i := range m.cols {
		if cb := m.cols[i].box; cb != nil {
			cb.dirty, cb.sub = false, false
		}
		if g := m.cols[i].grp; g != nil {
			g.dirty, g.sub = false, false
		}
	}
	for _, g := range m.colGrps {
		g.box.dirty, g.box.sub = false, false
	}
	for i := range m.cells {
		cb := m.cells[i].box
		if cb.Parent != nil && cb.Parent.Anonymous {
			cb.Parent.dirty, cb.Parent.sub = false, false
		}
	}
}

// spreadPositions returns the start of each track given sizes, spacing before
// every live track and the starting offset; and the end of the last track.
func trackStarts(start, space float64, size []float64, dead func(i int) bool) (pos []float64, end float64) {
	var buf []float64
	return trackStartsInto(&buf, start, space, size, dead)
}

// trackStartsInto is trackStarts that keeps its answer in *buf.
func trackStartsInto(buf *[]float64, start, space float64, size []float64, dead func(i int) bool) (pos []float64, end float64) {
	pos = zeroF(buf, len(size))
	x := start
	live := false
	for i, s := range size {
		if dead(i) {
			// A collapsed track sits where the next one would start, after
			// the leading spacing when nothing precedes it.
			pos[i] = x
			if !live {
				pos[i] = x + space
			}
			continue
		}
		x += space
		live = true
		pos[i] = x
		x += s
	}
	return pos, x
}

// layoutTable lays out a table box and its captions (CSS 2.2 chapter 17,
// CSS Tables 3). The table makes its own block formatting context; auto
// margins centre it and a width of auto shrinks to fit.
func (c *layoutCtx) layoutTable(b *Box, in flowIn) blockOut {
	st := b.Style
	e := resolveEdges(st, in.pct())
	if c.depth >= c.lim.MaxBoxDepth {
		return c.emptyBlock(b, in, &e)
	}
	c.depth++
	defer func() { c.depth-- }()

	// A root element that is a table is the containing block of the boxes
	// that no positioned box encloses only through the initial containing
	// block (CSS 2.2 section 10.1).
	isRoot := b == c.p.rootBox
	cbForAbs := isRoot || isAbsContainingBlock(st)
	if cbForAbs {
		c.pend = append(c.pend, nil)
		c.pendFix = append(c.pendFix, isRoot || isFixedContainingBlock(st))
		defer func(prev *Box) { c.atomCB = prev }(c.atomCB)
		c.atomCB = nil
	}

	m := c.tablePrepare(b)
	defer func() { m.inUse = false }()
	te := tableEdgesOf(e, m)
	bpH, bpV := te.bpH(), te.bpV()
	sH, sV := m.spacing()
	// Percentage paddings of cells count as zero while columns are sized.
	c.tableCellMeasure(m, 0)
	live := m.liveCols()
	spaceH := 0.0
	if live > 0 {
		spaceH = sH * float64(live+1)
	}
	fixedLayout := st.Table.Fixed && tableWidthIsDefinite(st, &in)

	// Width of the table wrapper (CSS 2.2 section 17.5.2: fixed and auto
	// algorithms; the used width is at least the min-content width).
	var cons []colCons
	var amin, amax float64
	var fixedNeed float64
	if fixedLayout {
		_, fixedNeed = c.fixedLayoutColumns(m, 0)
		amin, amax = fixedNeed, fixedNeed
	} else {
		cons = c.tableColumns(m, sH)
		amin, amax = tableAutoBounds(cons)
	}
	tmin, tmax := amin+spaceH+bpH, amax+spaceH+bpH
	for _, cp := range m.caps {
		cmn, cmx := c.contribution(cp)
		_ = cmx // a caption wraps to the table; only its min-content widens it
		tmin = math.Max(tmin, cmn)
	}
	tmax = math.Max(tmax, tmin)
	cbDef := !in.cbWIndef
	avail := in.cbW - e.ml - e.mr
	if !cbDef {
		avail = tmax
	}
	var W float64
	specified := false
	switch {
	case in.hasFixedW:
		W, specified = in.fixedW, true
	case st.Width.Kind == LengthPx || st.Width.Kind == LengthCalc && !st.Width.HasPercent():
		W, specified = st.Width.Resolve(0), true
		if st.BoxSizing != BoxSizingBorder {
			W += bpH
		}
	case st.Width.HasPercent() && cbDef:
		W, specified = st.Width.Resolve(in.pct()), true
		if st.BoxSizing != BoxSizingBorder {
			W += bpH
		}
	}
	if !specified {
		W = math.Max(tmin, math.Min(tmax, avail))
		if !in.shrink && st.Width.Kind == LengthStretch {
			W = math.Max(tmin, avail)
		}
	}
	if !in.hasFixedW {
		if v, ok := c.specifiedSizeW(st.MaxWidth, in.pct(), cbDef); ok {
			if st.BoxSizing != BoxSizingBorder {
				v += bpH
			}
			W = math.Min(W, v)
		}
		if v, ok := c.specifiedSizeW(st.MinWidth, in.pct(), cbDef); ok {
			if st.BoxSizing != BoxSizingBorder {
				v += bpH
			}
			W = math.Max(W, v)
		}
	}
	W = math.Max(W, tmin)

	ml := e.ml
	if cbDef && !in.shrink {
		free := in.cbW - W - ml - e.mr
		switch {
		case e.mlAuto && e.mrAuto:
			if free > 0 {
				ml = free / 2
			}
		case e.mlAuto:
			ml = math.Max(free, 0)
		default:
			if in.dir == DirectionRTL {
				ml += free
			} else if !st.Flex.JustifySelf.sizesToContent() {
				ml += webkitShift(b.Parent, &e, free)
			}
			if !in.forceNewBFC && !in.hasFixedW && !b.OutOfFlow && !e.mlAuto && !e.mrAuto {
				ml += justifySelfShift(st, free, in.dir)
			}
		}
	}
	bx := in.cbX + ml

	// Vertical position of the top margin edge: the table makes a block
	// formatting context, so its margins collapse with its siblings' only.
	if in.absorbTop {
		// Clearance on an ancestor already counted this margin.
		e.mt = 0
	}
	by := in.y + in.strut.add(e.mt).sum()
	cleared := false
	if st.Clear != ClearNone {
		c.flushFloats(by)
		if fy := in.bfc.clearY(st.Clear); !math.IsInf(fy, -1) && fy > by {
			by = fy
			cleared = true
		}
	}
	c.flushFloats(by)

	// Column widths.
	assign := math.Max(0, W-bpH-spaceH)
	var colW []float64
	if fixedLayout {
		colW, _ = c.fixedLayoutColumns(m, assign)
	} else {
		colW = distributeAutoWidth(cons, assign)
	}
	for j := range m.cols {
		if m.cols[j].collapsed {
			colW[j] = 0
		}
		m.cols[j].w = colW[j]
	}
	colX, _ := trackStarts(te.bl+te.pl, sH, colW, func(i int) bool { return m.cols[i].collapsed })
	// A right-to-left table lays its columns out from the right edge.
	rtl := st.Direction == DirectionRTL
	if rtl {
		lo, hi := te.bl+te.pl, W-te.br-te.pr
		for j := range colX {
			colX[j] = lo + hi - (colX[j] + colW[j])
		}
	}
	// cellSpan returns the left edge and width of the columns a cell covers.
	cellSpan := func(cl *tblCell) (x, w float64) {
		last := cl.col + cl.cs - 1
		if rtl {
			return colX[last], colX[cl.col] + colW[cl.col] - colX[last]
		}
		return colX[cl.col], colX[last] + colW[last] - colX[cl.col]
	}
	cellW := func(cl *tblCell) float64 {
		_, w := cellSpan(cl)
		return w
	}

	// Top captions.
	frag := c.p.fpool.newFrag()
	frag.Kind, frag.Node, frag.Box = FragBox, b.Node, b
	var kids []*Fragment
	cursor := 0.0
	capFrag := func(cp *Box) *Fragment {
		out := c.layoutBlock(cp, flowIn{bfc: &bfcState{}, cbX: 0, cbW: W, cbH: 0, y: cursor, dir: st.Direction})
		f := out.frag
		f.X, f.Y = out.x, out.topY
		cursor = out.botY + out.endStrut.sum()
		return f
	}
	var bottomCaps []*Box
	for _, cp := range m.caps {
		if cp.Style.Table.CaptionBottom {
			bottomCaps = append(bottomCaps, cp)
			continue
		}
		kids = append(kids, capFrag(cp))
	}
	gridY := cursor

	// Cells: natural heights at their column widths.
	ts := c.p.fpool.getTable()
	defer c.p.fpool.putTable(ts)
	rowH := zeroF(&ts.rowH, len(m.rows))
	rowBase := zeroF(&ts.rowBase, len(m.rows))
	hasBase := zeroB(&ts.hasBase, len(m.rows))
	for i := range m.cells {
		cl := &m.cells[i]
		w := cellW(cl)
		cb := cl.box
		hiddenNow := w == 0 && cellInCollapsedCols(m, cl) || cl.rs == 1 && m.rows[cl.row].zero
		if mm := cb.tmemo; c.hintGen == 0 && mm != nil && mm.valid && mm.nk.matches(cb, w, W, st.Direction, c.vw, c.vh) && cb.clean() && !hiddenNow {
			// Nothing in the cell changed and it has the same width: its
			// natural layout is what it was.
			cl.reused, cl.nat, cl.frag = true, mm.nat, mm.frag
			cl.pctDep, cl.softDep = false, false
		} else {
			cellIn := flowIn{bfc: &bfcState{}, cbX: 0, cbW: w, y: 0, hasFixedW: true, fixedW: w, dir: st.Direction, pctW: W, hasPct: true}
			out := c.layoutCell(m, cl, cellIn)
			f := out.frag
			cl.reused = false
			cl.pctDep = cb.cache != nil && cb.cache.valid && cb.cache.zeroPct
			cl.softDep = cb.cache != nil && cb.cache.valid && cb.cache.softPct
			cl.frag = f
			cl.nat = cellNat{H: f.H, ContH: f.contH, HasBase: f.hasBase, Baseline: f.baseline}
			cl.h = f.H
			if hiddenNow {
				// Content in a collapsed column is not shown and takes no part in
				// sizing the row (observed in browsers).
				cb.dropCaches()
				cl.h, cl.base, cl.hidden = 0, 0, true
				if cb.tmemo != nil {
					cb.tmemo.valid = false
				}
				continue
			}
			cl.base = f.H - cellBottomBP(cb)
			if f.hasBase {
				cl.base = f.baseline
			}
			// A specified height is a minimum (CSS 2.2 section 17.5.3).
			cl.h = f.H
			if h := cb.Style.Height; h.Kind == LengthPx {
				v := h.Px
				if cb.Style.BoxSizing != BoxSizingBorder {
					v += f.H - f.contH
					if f.scr != nil && f.scr.bars.h && cb.Style.VerticalAlign.Kind == VerticalAlignTop {
						// A cell aligned to the top keeps a horizontal bar inside
						// the content height the style asks for, as any scroll
						// container does; the other alignments add the bar to
						// it (observed in browsers).
						v -= barThickness(cb.Style, c.p.opts.Scrollbars)
					}
				}
				cl.h = math.Max(cl.h, v)
			}
			if !f.hasBase {
				// A cell with no line box takes its baseline from the bottom of
				// its box, as tall as it ends up (observed in browsers).
				cl.base = cl.h - cellBottomBP(cb)
			}
			cl.nat.H1, cl.nat.Base = cl.h, cl.base
			// A pass that gives nested columns room is not the cell's natural layout.
			if c.hintGen == 0 && cellMemoizable(cb) && m.cellCBBox(cl.row) == nil && cb.cache != nil && cb.cache.valid && len(cb.cache.pending) == 0 && len(cb.cache.floats) == 0 && !cb.cache.pctDep && !cb.cache.hUse && !cb.cache.softPct {
				if cb.tmemo == nil {
					cb.tmemo = &cellMemo{}
				}
				*cb.tmemo = cellMemo{valid: true, nk: c.cellNatKey(cb, w, W, st.Direction), nat: cl.nat, frag: f}
			} else if cb.tmemo != nil {
				cb.tmemo.valid = false
			}
		}
		if cl.reused {
			cl.h, cl.base = cl.nat.H1, cl.nat.Base
		}
		cb.dropCaches() // the fragment is stretched and shifted below
		if !cl.vset {
			switch cb.Style.VerticalAlign.Kind {
			case VerticalAlignTop:
				cl.valign = 1
			case VerticalAlignMiddle:
				cl.valign = 2
			case VerticalAlignBottom:
				cl.valign = 3
			}
			// A cell's align-content, when not normal, replaces what
			// vertical-align maps to (CSS Box Alignment 3 section 5.1:
			// vertical-align is the fallback for align-content: normal).
			switch cb.Style.Flex.AlignContent.Kind {
			case AlignStart, AlignFlexStart, AlignSelfStart, AlignFlowStart:
				cl.valign = 1
			case AlignCenter:
				cl.valign = 2
			case AlignEnd, AlignFlexEnd, AlignSelfEnd, AlignFlowEnd:
				cl.valign = 3
			case AlignBaseline:
				cl.valign = 0
			}
			cl.vset = true
		}
		if cl.rs == 1 {
			r := cl.row
			if m.rows[r].collapsed {
				continue
			}
			if cl.valign == 0 {
				rowBase[r] = math.Max(rowBase[r], cl.base)
				hasBase[r] = hasBase[r] || cl.nat.HasBase
			}
		}
	}
	for r := range m.rows {
		if m.rows[r].collapsed {
			continue
		}
		var below float64
		var other float64
		for _, ci := range m.rows[r].cells {
			cl := &m.cells[ci]
			if cl.rs != 1 {
				continue
			}
			if cl.valign == 0 {
				below = math.Max(below, cl.h-cl.base)
			} else {
				other = math.Max(other, cl.h)
			}
		}
		h := math.Max(rowBase[r]+below, other)
		if m.rows[r].zero {
			h = 0
		}
		if v := m.rows[r].specH; v >= 0 {
			h = math.Max(h, v)
		}
		rowH[r] = h
	}
	// Cells spanning rows grow the rows they cover when they need more.
	for _, ri := range spanningRowCells(m) {
		cl := &m.cells[ri]
		var rows []int
		var sum float64
		spansCollapsed := false
		for r := cl.row; r < cl.row+cl.rs; r++ {
			if !m.rows[r].collapsed {
				rows = append(rows, r)
				sum += rowH[r]
			} else {
				spansCollapsed = true
			}
		}
		// A cell that spans a collapsed row takes only the height of the
		// rows that remain and lets its content overflow (observed in
		// browsers; the cell shrinks with the collapsed row).
		if len(rows) == 0 || spansCollapsed {
			continue
		}
		need := cl.h - float64(sV*float64(len(rows)-1))
		if need > sum {
			spreadRows(rowH, rows, need-sum)
		}
	}
	// A row group's specified height is a minimum for its rows, which share
	// what they lack (observed in browsers; CSS Tables 3 section 4.1).
	for gi := range m.groups {
		g := &m.groups[gi]
		if g.collapsed || g.box == nil || g.box.Style.Height.Kind != LengthPx {
			continue
		}
		var rows []int
		sum := 0.0
		for r := g.r0; r < g.r1 && r < len(m.rows); r++ {
			if !m.rows[r].collapsed {
				rows = append(rows, r)
				sum += rowH[r]
			}
		}
		if len(rows) > 0 {
			if need := g.box.Style.Height.Px - float64(sV*float64(len(rows)-1)); need > sum {
				spreadRows(rowH, rows, need-sum)
			}
		}
	}
	// Table height.
	liveRows := m.liveRows()
	spaceV := 0.0
	if liveRows > 0 {
		spaceV = sV * float64(liveRows+1)
	}
	var rowsSum float64
	for _, h := range rowH {
		rowsSum += h
	}
	gridH := bpV + spaceV + rowsSum
	var hSpec float64
	hDef := false
	// A flex container measuring the content height of a table item (its flex
	// base size or content size suggestion) wants the height the rows need,
	// not the height and minimum height the table was given (CSS Flexbox 1
	// section 9.2 step 3).
	measuring := in.autoH && !in.hasFixedH
	switch {
	case measuring:
	case in.hasFixedH:
		hSpec, hDef = in.fixedH, true
	case st.Height.Kind == LengthPx || st.Height.Kind == LengthCalc && !st.Height.HasPercent():
		hSpec, hDef = st.Height.Resolve(0), true
		if st.BoxSizing != BoxSizingBorder {
			hSpec += bpV
		}
	case st.Height.HasPercent() && in.cbHDef:
		c.hUse++
		hSpec, hDef = st.Height.Resolve(in.cbH), true
		if st.BoxSizing != BoxSizingBorder {
			hSpec += bpV
		}
	case st.Height.HasPercent():
		c.hUse++
		c.indef++
	}
	if hDef && !in.hasFixedH {
		// A maximum height caps the specified one; the rows still keep the
		// height their content needs (CSS 2.2 section 17.5.3: the height of
		// a table is at least what its rows need).
		if mx, ok := c.specifiedSize(st.MaxHeight, in.cbH, in.cbHDef); ok {
			if st.BoxSizing != BoxSizingBorder {
				mx += bpV
			}
			hSpec = math.Min(hSpec, mx)
		}
	}
	if hDef {
		// The specified height is the grid's; captions come on top
		// (observed in browsers).
		target := hSpec
		for r := range m.rows {
			if p := m.rows[r].pctH; p >= 0 && !m.rows[r].collapsed {
				rowH[r] = math.Max(rowH[r], float64(p*math.Max(target-bpV-spaceV, 0))/100)
			}
		}
		rowsSum = 0
		for _, h := range rowH {
			rowsSum += h
		}
		gridH = bpV + spaceV + rowsSum
		if target > gridH && liveRows == 0 {
			// A table with no rows still takes its specified height (CSS
			// Tables 3 section 3.1: the grid is empty, the box is not).
			gridH = target
		}
		if target > gridH && liveRows > 0 {
			// Row groups that are not the header or footer take the extra
			// height (observed in browsers).
			var rows []int
			// A row whose cells state a px height is a fixed row: the extra
			// goes to the other auto rows first (observed in browsers).
			for pass := 0; pass < 2 && len(rows) == 0; pass++ {
				for r := range m.rows {
					if !m.rows[r].collapsed && m.rows[r].specH < 0 && m.rows[r].pctH < 0 && !m.inHeaderFooter(r) && (pass == 1 || !m.rowHasFixedCell(r)) {
						rows = append(rows, r)
					}
				}
			}
			if len(rows) == 0 {
				for r := range m.rows {
					if !m.rows[r].collapsed {
						rows = append(rows, r)
					}
				}
			}
			spreadRows(rowH, rows, target-gridH)
			gridH = target
		}
	}
	min, ok := c.specifiedSize(st.MinHeight, in.cbH, in.cbHDef)
	if ok && st.BoxSizing != BoxSizingBorder {
		min += bpV
	}
	if measuring {
		min, ok = 0, false
	}
	if st.AspectRatio > 0 && st.Height.Kind == LengthAuto && !in.hasFixedH && W > 0 {
		// The table box takes its preferred ratio from its width, with the
		// content able to make it taller (CSS Sizing 4 section 5.1).
		if r := W / st.AspectRatio; !ok || r > min {
			min, ok = r, true
		}
	}
	if ok {
		if gridH < min {
			var rows []int
			for r := range m.rows {
				if !m.rows[r].collapsed {
					rows = append(rows, r)
				}
			}
			if len(rows) > 0 {
				spreadRows(rowH, rows, min-gridH)
			}
			gridH = min
		}
	}

	// Positions of rows.
	rowY, rowsEnd := trackStartsInto(&ts.rowY, gridY+te.bt+te.pt, sV, rowH, func(i int) bool { return m.rows[i].collapsed })
	_ = rowsEnd
	gridBottom := gridY + gridH
	cursor = gridBottom

	// Columns first, so cells paint over them.
	rowsX0 := te.bl + te.pl
	rowsW := 0.0
	if live > 0 {
		first, lastJ := -1, -1
		for j := range m.cols {
			if !m.cols[j].collapsed {
				if first < 0 {
					first = j
				}
				lastJ = j
			}
		}
		x0, x1 := math.Min(colX[first], colX[lastJ]), math.Max(colX[first]+colW[first], colX[lastJ]+colW[lastJ])
		rowsX0, rowsW = x0, x1-x0
	}
	firstRowY, lastRowEnd := gridY+te.bt+te.pt, gridY+te.bt+te.pt
	haveRow := false
	for r := range m.rows {
		if m.rows[r].collapsed {
			continue
		}
		if !haveRow {
			firstRowY = rowY[r]
			haveRow = true
		}
		lastRowEnd = rowY[r] + rowH[r]
	}
	colTop, colH := firstRowY, lastRowEnd-firstRowY
	for _, g := range m.colGrps {
		x0, x1 := math.Inf(1), math.Inf(-1)
		for j := g.c0; j < g.c1; j++ {
			if m.cols[j].collapsed {
				continue
			}
			x0 = math.Min(x0, colX[j])
			x1 = math.Max(x1, colX[j]+colW[j])
		}
		if g.box.Style.Display == DisplayNone || math.IsInf(x0, 1) {
			continue
		}
		kids = append(kids, &Fragment{Kind: FragBox, Node: g.box.Node, Box: g.box, X: x0, Y: colTop, W: x1 - x0, H: colH})
	}
	for j := range m.cols {
		cb := m.cols[j].box
		if cb == nil {
			continue
		}
		if m.cols[j].collapsed {
			kids = append(kids, &Fragment{Kind: FragBox, Node: cb.Node, Box: cb, X: colX[j], Y: colTop})
			continue
		}
		kids = append(kids, &Fragment{Kind: FragBox, Node: cb.Node, Box: cb, X: colX[j], Y: colTop, W: colW[j], H: colH})
	}

	// Rows, groups and cells.
	fbase, fbaseOK := 0.0, false
	firstLive := -1
	for r := range m.rows {
		if !m.rows[r].collapsed {
			firstLive = r
			break
		}
	}
	rowFrags := c.p.fpool.getKids(len(m.rows))[:len(m.rows)]
	defer c.p.fpool.putKids(rowFrags)
	var emptyRow []bool
	if m.collapse {
		// A row no cell starts in or spans is empty.
		emptyRow = make([]bool, len(m.rows))
		for r := range emptyRow {
			emptyRow[r] = true
		}
		for i := range m.cells {
			for r := m.cells[i].row; r < m.cells[i].row+m.cells[i].rs && r < len(emptyRow); r++ {
				emptyRow[r] = false
			}
		}
	}
	rowDirty := zeroB(&ts.rowDirty, len(m.rows)) // a cell of the row has another fragment than at the last layout
	for i := range m.cells {
		cl := &m.cells[i]
		r := cl.row
		if m.rows[r].collapsed {
			// The cells of a collapsed row take no room and show nothing.
			cx, _ := cellSpan(cl)
			cl.frag.X, cl.frag.Y, cl.frag.H = cx-rowsX0, 0, 0
			cl.frag.W = cellW(cl)
			cl.frag.Children = nil
			rowDirty[r] = true
			continue
		}
		last := cl.row + cl.rs - 1
		for last > cl.row && m.rows[last].collapsed {
			last--
		}
		H := rowY[last] + rowH[last] - rowY[cl.row]
		if cb := cl.box.collB; cb != nil {
			cb.gapBelow = 0
			if m.collapse && cb.style[EdgeBottom] != BorderNone && cb.style[EdgeBottom] != BorderHidden {
				for r2 := last + 1; r2 < len(m.rows) && emptyRow[r2]; r2++ {
					if !m.rows[r2].collapsed {
						cb.gapBelow += rowH[r2]
					}
				}
			}
		}
		cf := cl.frag
		cb0 := cl.box
		var dy float64
		switch cl.valign {
		case 0:
			if hasBase[cl.row] || true {
				dy = rowBase[cl.row] - cl.base
			}
		case 2:
			// A cell with a height of its own is as tall as that, but its
			// content is what moves (CSS 2.2 section 17.5.3).
			dy = (H - cl.nat.H) / 2
		case 3:
			dy = H - cl.nat.H
		}
		if cl.h > cl.nat.H && cl.valign == 0 {
			dy = math.Max(dy, 0)
		}
		// A cell of the other writing mode aligns its content along its own
		// block axis, inside its layout (see alignIslandCell).
		orthAlign := cl.valign != 0 && c.isIsland(cb0)
		// Its inline size is the row's height, so its lines align within that
		// whatever its vertical-align says (CSS Tables 3 section 3.10.4).
		orthCell := c.isIsland(cb0) && !sameAxes(cb0.Style.WritingMode, c.frame)
		if orthAlign {
			dy = 0
		}
		// Overflowing content is pushed past the start edge only for an
		// explicitly unsafe alignment (CSS Box Alignment 3 section 4.4).
		if dy < 0 && !(cb0.Style.Flex.AlignContent.Unsafe && cl.valign != 0 && !orthAlign) {
			dy = 0
		}
		if !fbaseOK && cl.row == firstLive {
			// The table's baseline is its first row's: the shared cell
			// baseline, or the bottom of the content when no cell aligns to a
			// baseline (observed in browsers).
			if hasBase[cl.row] {
				fbase = rowY[cl.row] + rowBase[cl.row]
			} else {
				fbase = rowY[cl.row] + rowH[cl.row] - cellBottomBP(cb0)
			}
			fbaseOK = true
		}
		cx, cw := cellSpan(cl)
		// A relatively positioned cell is shifted by its offsets, which
		// leave the rest of the table where it was (CSS 2.2 sections 9.4.3
		// and 17.5.1 apply to table cells).
		var rx, ry float64
		if cb0.Style.Position == PositionRelative {
			// A percentage resolves against the row's specified height, and
			// is taken as auto when the row has none (CSS 2.2 section 9.3.2;
			// observed in browsers).
			rowH0 := -1.0
			if h := m.rows[cl.row].box.Style.Height; h.Kind == LengthPx {
				rowH0 = h.Px
			}
			rx, ry = c.relativeOffset(cb0.Style, rowsW, rowH0, st.Direction == DirectionRTL)
		}
		fk := cellFinalKey{x: cx - rowsX0, w: cw, h: H, dy: dy, rx: rx, ry: ry}
		if cl.reused && cl.placed && cl.pfk == fk {
			// The fragment is already stretched and shifted as it needs to be.
		} else if mm := cb0.tmemo; cl.reused && mm != nil && mm.placed && mm.fk == fk {
			cl.placed, cl.pfk = true, fk
			// The fragment is already stretched and shifted as it needs to be.
		} else {
			rowDirty[cl.row] = true
			if cl.reused {
				// The memoized fragment is in another stretched state: lay
				// the cell out again for its natural one.
				cellIn := flowIn{bfc: &bfcState{}, cbX: 0, cbW: cellW(cl), y: 0, hasFixedW: true, fixedW: cellW(cl), dir: st.Direction, pctW: W, hasPct: true}
				cf = c.layoutCell(m, cl, cellIn).frag
				cl.frag = cf
				cb0.dropCaches()
			}
			if (orthAlign || orthCell) && !cl.reused && (math.Abs(cw-cellW(cl)) > 1e-6 || math.Abs(H-cl.nat.H) > 1e-6) {
				// The cell was laid out at its natural width; its content aligns
				// within the width the column gives it.
				cellIn := flowIn{bfc: &bfcState{}, cbX: 0, cbW: cw, y: 0, hasFixedW: true, fixedW: cw, hasFixedH: true, fixedH: H, dir: st.Direction, pctW: W, hasPct: true}
				cf = c.layoutCell(m, cl, cellIn).frag
				cl.frag = cf
				cb0.dropCaches()
			} else if (cl.pctDep && cellHeightIsSpecified(st, cb0.Style) || cl.softDep && cellOwnHeightIsSpecified(cb0.Style) || cellAbsReach(cb0, cl.nat.H, H)) && !cl.reused {
				// CSS Tables 3 section 3.10.6: percentage heights ignored in
				// the first layout resolve against the cell's used height.
				cellIn := flowIn{bfc: &bfcState{}, cbX: 0, cbW: cw, y: 0, hasFixedW: true, fixedW: cw, hasFixedH: true, fixedH: H, dir: st.Direction, pctW: W, hasPct: true}
				cf = c.layoutCell(m, cl, cellIn).frag
				cl.frag = cf
				cb0.dropCaches()
			}
			if dy != 0 {
				for _, k := range cf.Children {
					k.Y += dy
				}
			}
			if cf.scr != nil {
				// A cell that scrolls or clips shows the height its row gave it.
				cf.scr.growBlock(H - cf.H)
			}
			cf.X, cf.Y, cf.W, cf.H = cx-rowsX0+rx, ry, cw, H
			cf.relShiftX, cf.relShiftY = rx, ry
			cf.contH = math.Max(0, H-(cl.nat.H-cl.nat.ContH))
			cl.placed = false
			if mm := cb0.tmemo; mm != nil && mm.valid {
				mm.frag, mm.fk, mm.placed = cf, fk, true
				cl.placed, cl.pfk = true, fk
			}
		}
	}
	// Assemble: groups hold their rows; rows of no group sit in the table.
	gf := make([]*Fragment, len(m.groups))
	for gi := range m.groups {
		g := &m.groups[gi]
		y0, y1 := math.Inf(1), math.Inf(-1)
		for r := g.r0; r < g.r1; r++ {
			if m.rows[r].collapsed {
				continue
			}
			y0 = math.Min(y0, rowY[r])
			y1 = math.Max(y1, rowY[r]+rowH[r])
		}
		var f *Fragment
		if math.IsInf(y0, 1) {
			f = c.p.fpool.newFrag()
			f.Kind, f.Node, f.Box, f.X, f.Y, f.W, f.H = FragBox, g.box.Node, g.box, rowsX0, firstRowY, rowsW, 0
		} else {
			f = c.p.fpool.newFrag()
			f.Kind, f.Node, f.Box, f.X, f.Y, f.W, f.H = FragBox, g.box.Node, g.box, rowsX0, y0, rowsW, y1-y0
		}
		c.p.fpool.reserveKids(f, g.r1-g.r0)
		if h := g.box.Style.Height; h.Kind == LengthPx {
			// A percentage offset of a relatively positioned row resolves
			// against the group's specified height, not its used one (CSS 2.2
			// section 9.3.2).
			f.contH, f.contHDef = h.Px, true
		}
		gf[gi] = f
		g.y, g.h = f.Y, f.H
	}
	for r := range m.rows {
		row := &m.rows[r]
		x, y, w, h := rowsX0, rowY[r], rowsW, rowH[r]
		if row.collapsed {
			h = 0
		}
		var gx, gy float64
		var g *Fragment
		if row.group >= 0 {
			g = gf[row.group]
			gx, gy = g.X, g.Y
		}
		mem := &row.memo
		var rf *Fragment
		rowCB := m.cellCBBox(r) != nil
		if g != nil && !row.collapsed && !rowCB && !rowDirty[r] && mem.f != nil && mem.x == x && mem.y == y && mem.w == w && mem.h == h && mem.gx == gx && mem.gy == gy && len(mem.f.Children) == len(row.cells) {
			// Every cell of the row is the fragment it was, in the place it was:
			// the row fragment, with its cached overflow, stands.
			rf = mem.f
			for k, ci := range row.cells {
				if mem.f.Children[k] != m.cells[ci].frag {
					rf = nil
					break
				}
			}
		}
		if rf == nil {
			rf = c.p.fpool.newFrag()
			rf.Kind, rf.Node, rf.Box, rf.X, rf.Y, rf.W, rf.H = FragBox, row.box.Node, row.box, x, y, w, h
			c.p.fpool.reserveKids(rf, len(row.cells))
			for _, ci := range row.cells {
				cf := m.cells[ci].frag
				cf.parent = rf
				c.p.fpool.addKid(rf, cf)
			}
			if g != nil && !row.collapsed && !rowCB {
				*mem = rowMemo{f: rf, x: x, y: y, w: w, h: h, gx: gx, gy: gy}
			}
			if g != nil {
				rf.X -= g.X
				rf.Y -= g.Y
			}
		}
		rowFrags[r] = rf
		row.frag = rf
		if rowIsCB(row.box) && !row.collapsed {
			c.placeRowAbs(m, row.box, row.cells, rf, w, h)
		}
		if g != nil {
			rf.parent = g
			c.p.fpool.addKid(g, rf)
		}
	}
	// Positioned boxes whose containing block is a row group.
	for gi := range m.groups {
		g := &m.groups[gi]
		if !rowIsCB(g.box) || gf[gi].Box != g.box {
			continue
		}
		var cells []int
		for r := g.r0; r < g.r1; r++ {
			if !m.rows[r].collapsed && !rowIsCB(m.rows[r].box) {
				cells = append(cells, m.rows[r].cells...)
			}
		}
		c.placeRowAbs(m, g.box, cells, gf[gi], gf[gi].W, gf[gi].H)
	}
	// A relatively positioned row inside a group shifts with its cells (CSS
	// 2.2 section 9.4.3 applies to table rows). Such a row is a containing
	// block, so its fragment is new at every layout and is shifted once.
	for r := range m.rows {
		if m.rows[r].group >= 0 && !m.rows[r].collapsed && rowIsCB(m.rows[r].box) {
			c.applyRelative(rowFrags[r], rowsW)
		}
	}
	// Document order of the table's own children: groups and loose rows by
	// position.
	for gi := range m.groups {
		kids = append(kids, gf[gi])
	}
	for r := range m.rows {
		if m.rows[r].group < 0 {
			kids = append(kids, rowFrags[r])
		}
	}

	// Bottom captions.
	for _, cp := range bottomCaps {
		kids = append(kids, capFrag(cp))
	}
	H := cursor
	frag.W, frag.H = W, H
	frag.padL, frag.padT = te.bl+te.pl, gridY+te.bt+te.pt
	frag.capT, frag.capB = gridY, math.Max(0, H-gridBottom)
	frag.contW, frag.contH = math.Max(0, W-bpH), math.Max(0, gridH-bpV)
	frag.Children = kids
	if st.Contain&ContainPaint != 0 {
		// The content of a table with paint containment is clipped at its
		// padding edge (CSS Containment 2 section 3.3).
		frag.clipX, frag.clipY = true, true
	}
	if !b.ovProp {
		// A table box clips what overflows it on an axis that is hidden or
		// clip, but never scrolls (CSS 2.2 section 11.1.1; observed in
		// browsers).
		if ox := st.OverflowX; ox == OverflowHidden || ox == OverflowClip {
			frag.clipX = true
		}
		if oy := st.OverflowY; oy == OverflowHidden || oy == OverflowClip {
			frag.clipY = true
		}
	}
	// A percentage offset of a row group or row resolves against the table's
	// specified height, and is taken as auto when it has none (CSS 2.2
	// section 9.3.2; observed in browsers).
	tableH := -1.0
	if h := st.Height; h.Kind == LengthPx {
		tableH = h.Px
	}
	for _, k := range kids {
		k.parent = frag
		if k.Kind == FragBox && k.Box != nil && k.Box.Style.Position == PositionRelative && k.Box.Style.Display != DisplayTableCaption {
			c.applyRelativeH(k, W, tableH)
		} else {
			c.applyRelative(k, W)
		}
	}
	if fbaseOK && (b.Atomic || b.Parent != nil && (b.Parent.Style.IsFlexContainer() || b.Parent.Style.Display == DisplayTableCell)) {
		// A table's baseline is its first row's (CSS 2.2 section 17.5.3 for
		// the cells of a row, section 10.8.1 for an inline table). A block-level
		// table gives an ordinary block container none (observed in browsers),
		// so an inline-block around one keeps the bottom-edge baseline. A flex
		// item or a table cell aligns on it.
		frag.hasBase, frag.baseline, frag.lastBase = true, fbase, fbase
	}
	// Absolutely positioned children of the table box take no part in the
	// grid; their static position is the table's content origin (CSS 2.2
	// section 10.6.4).
	if len(c.pend) > 0 {
		add := func(ch *Box) {
			if ch.OutOfFlow && ch.Style.Float == FloatNone {
				fixed := ch.Style.Position == PositionFixed
				idx := c.pendIndex(fixed)
				c.pend[idx] = append(c.pend[idx], pendingPos{box: ch, holder: frag, relX: te.bl, relY: gridY + te.bt, fixed: fixed, rtl: st.Direction == DirectionRTL})
			}
		}
		// Those of a row group or a row are not part of the grid either.
		addRowKids := func(row *Box) {
			if !row.OutOfFlow && row.Style.Display == DisplayTableRow && !rowIsCB(row) {
				for _, r := range row.Children {
					add(r)
				}
			}
		}
		for _, ch := range b.Children {
			add(ch)
			addRowKids(ch)
			if !ch.OutOfFlow && isTableRowGroup(ch.Style.Display) {
				for _, k := range ch.Children {
					add(k)
					addRowKids(k)
				}
			}
		}
	}
	if cbForAbs {
		list := c.pend[len(c.pend)-1]
		c.pend = c.pend[:len(c.pend)-1]
		c.pendFix = c.pendFix[:len(c.pendFix)-1]
		cb := Rect{te.bl, gridY + te.bt, math.Max(0, W-te.bl-te.br), math.Max(0, gridH-te.bt-te.bb)}
		if isRoot {
			if rs := c.p.tree.nodes[b.Node].style; rs == nil || rs.Position == PositionStatic && !isFixedContainingBlock(rs) {
				cb = Rect{c.vl - bx, -by, c.vw, c.vh}
			}
		}
		c.resolveAbs(list, b, frag, cb)
	}
	frag.absX, frag.absY = bx, by
	c.tableClearFlags(m)
	b.dirty, b.sub = false, false
	b.dropCaches()
	return blockOut{frag: frag, x: bx, topY: by, botY: by + H, endStrut: marginStrut{}.add(e.mb), cleared: cleared}
}

// cellBottomBP is the border and padding below a cell's content.
func cellBottomBP(b *Box) float64 {
	e := resolveEdges(b.Style, 0)
	if b.bordOv != nil {
		return b.bordOv[2] + e.pb
	}
	return e.bb + e.pb
}

// spanningRowCells returns the cells that span several rows, narrow spans
// first.
func spanningRowCells(m *tblModel) []int {
	var idx []int
	for i := range m.cells {
		if m.cells[i].rs > 1 {
			idx = append(idx, i)
		}
	}
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0 && m.cells[idx[j]].rs < m.cells[idx[j-1]].rs; j-- {
			idx[j], idx[j-1] = idx[j-1], idx[j]
		}
	}
	return idx
}

// spreadRows adds extra height to rows in proportion to their heights, or
// equally when they are all empty.
func spreadRows(h []float64, rows []int, extra float64) {
	if extra <= 0 || len(rows) == 0 {
		return
	}
	var tot float64
	for _, r := range rows {
		tot += h[r]
	}
	for _, r := range rows {
		if tot > 0 {
			h[r] += extra * h[r] / tot
		} else {
			h[r] += extra / float64(len(rows))
		}
	}
}

// tableCellEdges applies what a table cell lays out with instead of its
// style: no margins, and in a collapsing table the used border widths.
func (c *layoutCtx) tableCellEdges(b *Box, e *edgeSet) {
	if b.Style.Display != DisplayTableCell {
		return
	}
	e.mt, e.mr, e.mb, e.ml = 0, 0, 0, 0
	e.mtAuto, e.mrAuto, e.mbAuto, e.mlAuto = false, false, false, false
	if o := b.bordOv; o != nil {
		e.bt, e.br, e.bb, e.bl = o[0], o[1], o[2], o[3]
	}
}

// cellInCollapsedCols reports whether every column a cell spans is collapsed.
func cellInCollapsedCols(m *tblModel, cl *tblCell) bool {
	for j := cl.col; j < cl.col+cl.cs && j < len(m.cols); j++ {
		if !m.cols[j].collapsed {
			return false
		}
	}
	return true
}

// inHeaderFooter reports whether row r belongs to a header or footer group.
func (m *tblModel) inHeaderFooter(r int) bool {
	g := m.rows[r].group
	if g < 0 {
		return false
	}
	d := m.groups[g].box.Style.Display
	return d == DisplayTableHeaderGroup || d == DisplayTableFooterGroup
}

// cellNat is a cell's layout at its column width before the row stretches it.
type cellNat struct {
	H, ContH float64 // border-box and content height
	HasBase  bool
	Baseline float64
	H1       float64 // the height the row sees: H, or the specified minimum
	Base     float64 // the baseline offset the row aligns on
}

// cellNatKey is everything outside a cell's own subtree that its natural
// layout depends on.
type cellNatKey struct {
	w, pctW float64
	dir     Direction
	vw, vh  float64
	bord    [4]float64
	hasBord bool
}

// cellFinalKey is where a cell sits in its row: its fragment is stretched
// and shifted to match.
type cellFinalKey struct{ x, w, h, dy, rx, ry float64 }

// cellMemo remembers the last layout of a table cell. A cell whose subtree is
// unchanged and whose width is the same does not lay out again, and when its
// place in the row is the same too its fragment is reused as it is.
type cellMemo struct {
	valid  bool
	nk     cellNatKey
	nat    cellNat
	frag   *Fragment
	fk     cellFinalKey
	placed bool
}

// matches reports whether k is the key cellNatKey would build, without
// building it: the common case is a hit, and a hit reads every field.
func (k *cellNatKey) matches(b *Box, w, pctW float64, dir Direction, vw, vh float64) bool {
	if k.w != w || k.pctW != pctW || k.dir != dir || k.vw != vw || k.vh != vh {
		return false
	}
	if b.bordOv != nil {
		return k.hasBord && k.bord == *b.bordOv
	}
	return !k.hasBord
}

func (c *layoutCtx) cellNatKey(b *Box, w, pctW float64, dir Direction) cellNatKey {
	k := cellNatKey{w: w, pctW: pctW, dir: dir, vw: c.vw, vh: c.vh}
	if b.bordOv != nil {
		k.bord, k.hasBord = *b.bordOv, true
	}
	return k
}

// cellMemoizable reports whether a cell's layout depends on nothing but its
// subtree and the key: scroll containers show bars that other passes decide.
func cellMemoizable(b *Box) bool {
	st := b.Style
	return b.bars == barSet{} && st.OverflowX == OverflowVisible && st.OverflowY == OverflowVisible && !b.ovProp
}

// rowHasFixedCell reports whether a cell of one row gives its own height in px.
func (m *tblModel) rowHasFixedCell(r int) bool {
	for _, ci := range m.rows[r].cells {
		cl := &m.cells[ci]
		if cl.rs == 1 && cl.box != nil && cl.box.Style.Height.Kind == LengthPx {
			return true
		}
	}
	return false
}

// rowIsCB reports whether a table row is the containing block of its
// positioned descendants: a positioned row, or one with a transform or
// another property that contains fixed boxes (CSS Transforms 1 section 2;
// CSS Positioned Layout 3 section 3.1).
func rowIsCB(b *Box) bool { return b != nil && b.Style != nil && isAbsContainingBlock(b.Style) }

// cellCBBox returns the row or row group that is the containing block of the
// positioned boxes in the cells of row r (the nearest one), or nil when the
// table's own box is.
func (m *tblModel) cellCBBox(r int) *Box {
	if b := m.rows[r].box; rowIsCB(b) {
		return b
	}
	if g := m.rows[r].group; g >= 0 && rowIsCB(m.groups[g].box) {
		return m.groups[g].box
	}
	return nil
}

// layoutCell lays out a cell's block. When its row is a containing block the
// positioned boxes the cell leaves pending join a level of their own, which
// the row places once its box is known.
func (c *layoutCtx) layoutCell(m *tblModel, cl *tblCell, in flowIn) blockOut {
	row := m.cellCBBox(cl.row)
	if row == nil {
		cl.pend = nil
		return c.layoutBlock(cl.box, in)
	}
	c.pend = append(c.pend, nil)
	c.pendFix = append(c.pendFix, isFixedContainingBlock(row.Style))
	out := c.layoutBlock(cl.box, in)
	top := len(c.pend) - 1
	cl.pend = c.pend[top]
	c.pend = c.pend[:top]
	c.pendFix = c.pendFix[:top]
	return out
}

// placeRowAbs places the positioned boxes waiting for row r, whose fragment
// is rf and whose box is w by h, against the row's padding box.
func (c *layoutCtx) placeRowAbs(m *tblModel, row *Box, cells []int, rf *Fragment, w, h float64) {
	var list []pendingPos
	for _, ci := range cells {
		list = append(list, m.cells[ci].pend...)
		m.cells[ci].pend = nil
	}
	if len(list) == 0 {
		return
	}
	c.pend = append(c.pend, list)
	c.pendFix = append(c.pendFix, isFixedContainingBlock(row.Style))
	top := len(c.pend) - 1
	cb := Rect{0, 0, w, h}
	for len(c.pend[top]) > 0 {
		l := c.pend[top]
		c.pend[top] = nil
		c.resolveAbs(l, row, rf, cb)
	}
	c.pend = c.pend[:top]
	c.pendFix = c.pendFix[:top]
}

// cellAbsReach reports whether a cell that the row stretches from its natural
// height nat to h holds absolutely positioned boxes that resolve against it,
// so they are placed again against the height the row gives it (CSS Tables 3
// section 3.10.5: the cell's used height is its block size).
func cellAbsReach(cell *Box, nat, h float64) bool {
	if math.Abs(nat-h) < 1e-6 || cell.Style.Position == PositionStatic && !isFixedContainingBlock(cell.Style) {
		return false
	}
	stack := append(make([]*Box, 0, 16), cell.Children...)
	for n := 0; len(stack) > 0 && n < 4096; n++ {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b.OutOfFlow && b.Style.Float == FloatNone {
			return true
		}
		if b.Style.Position != PositionStatic || isFixedContainingBlock(b.Style) {
			continue
		}
		stack = append(stack, b.Children...)
	}
	return false
}

// cellHeightIsSpecified reports whether percentage heights of a cell's
// children resolve against the cell: its own height is a length, or the
// table's height is a length or a percentage, even one that behaves as auto
// (CSS Tables 3 section 3.10.2).
// cellOwnHeightIsSpecified reports whether the cell itself has a height: a
// percentage of the table's height, or a length. Percentage heights below
// such a cell resolve against the height its row gives it.
func cellOwnHeightIsSpecified(cell *Style) bool {
	h := cell.Height
	return h.Kind == LengthPx || h.Kind == LengthPercent || h.Kind == LengthCalc
}

func cellHeightIsSpecified(table, cell *Style) bool {
	if h := cell.Height; h.Kind == LengthPx || h.Kind == LengthCalc && !h.HasPercent() {
		return true
	}
	h := table.Height
	return h.Kind == LengthPx || h.Kind == LengthPercent || h.Kind == LengthCalc
}
