package onerender

import (
	"math"
	"sort"
)

// Gap decoration geometry (CSS Gap Decorations 1 section 3.1). A container
// records, when it has a decoration, where its gutters are and what sits next
// to them, in the physical coordinates of its content box. Painting turns that
// into segments.
//
// A gutter is a strip. Along its run it is cut into cells, the stretches
// between the gutters that cross it, and the crossings are joins:
//
//	cell | join | cell | join | cell
//
// Each cell knows whether an item sits on either side of the strip and
// whether one spans across it; each join knows which sides a crossing gutter
// is visible on.

type gapCell struct {
	a, b float64 // extent along the run, ascending
	// occ says an item lies against the strip on its low side and on its
	// high side; span says one item crosses the strip here.
	occ  [2]bool
	span bool
}

type gapJoin struct {
	a, b float64
	// cross says a crossing gutter is visible on the low side of the strip
	// and on its high side.
	cross [2]bool
	// idx is the index of the crossing gutter in the other axis, or -1; n,
	// when set, is the count its list values are counted over.
	idx, n int
}

type gapStrip struct {
	lo, hi float64 // extent across the run, ascending
	cells  []gapCell
	joins  []gapJoin // len(cells)-1
	// idx is the gutter's position in the container's order of gutters of
	// its axis, which picks its decoration from the lists.
	idx int
	// edge is the join at the low and at the high end of the run when the
	// run ends against a crossing gutter, nil at the edge of the container.
	edge [2]*gapJoin
	// free says the strip is room that align-content left between flex lines
	// with no gap set.
	free bool
	// total, when set, is how many gutters the list values of this strip's
	// axis are counted over, where the strip's neighbours are counted apart
	// (the gaps between the items of one lane).
	total int
	// after is the box of the item the strip lies just above, when the strip
	// separates the items of a column flex container: where a fragmentation
	// break moved that item shows where the strip went.
	after *Box
	// span marks a gutter whose cells run the whole main extent of the
	// container, not the extent of a line.
	span bool
}

// Kinds of container for the defaults of rule-break and rule-visibility-items.
const (
	gapGrid uint8 = iota
	gapFlex
	gapMulticol
	gapLanes
)

type gapGeom struct {
	kind   uint8
	strips [2][]gapStrip
	// total is how many gutters each axis has, whether or not they have a
	// strip here; rev says the run of the axis starts at its high end.
	total [2]int
	rev   [2]bool
	// vert is the flow of a container in a vertical writing mode, whose
	// gutters were recorded in its logical frame (the inline axis along x);
	// cw and ch are the inline and block size of its content box.
	vert   physicalFlow
	cw, ch float64
}

// physical maps a rectangle of the logical frame of a vertical container to
// the physical one (CSS Writing Modes 4 section 6.3): the inline axis runs
// along y, the block axis along x.
func (g *gapGeom) physical(x, y, w, h float64) (float64, float64, float64, float64) {
	px, py := y, x
	if g.vert == flowVRL {
		px = g.ch - y - h
	}
	if g.vert == flowSLR {
		py = g.cw - x - w
	}
	return px, py, h, w
}

// maxGapCells bounds the grid cells a decoration looks at; a grid with more
// tracks than that gets none.
const maxGapCells = 1 << 20

// recordGaps keeps the gutters of a laid-out grid for painting.
func (g *gridRun) recordGaps(b *Box) {
	b.gapGeo = nil
	if g.st.gap == nil {
		return
	}
	nc, nr := len(g.ax[gCol].tracks), len(g.ax[gRow].tracks)
	if nc == 0 || nr == 0 || nc*nr > maxGapCells {
		return
	}
	// occupancy by item (1-based), in track coordinates
	occ := make([]int32, nc*nr)
	for k, it := range g.items {
		for r := max(it.pos[gRow], 0); r < it.pos[gRow]+it.span[gRow] && r < nr; r++ {
			for c := max(it.pos[gCol], 0); c < it.pos[gCol]+it.span[gCol] && c < nc; c++ {
				occ[r*nc+c] = int32(k + 1)
			}
		}
	}
	// item returns what sits on track t of axis a at position p of the other axis
	item := func(a, t, p int) int32 {
		if a == gapCol {
			return occ[p*nc+t]
		}
		return occ[t*nc+p]
	}
	geo := &gapGeom{kind: gapGrid}
	geo.rev[gapRow] = g.rtl
	var live [2][]int
	for a := 0; a < 2; a++ {
		for i := range g.ax[a].tracks {
			if !g.ax[a].tracks[i].collapsed {
				live[a] = append(live[a], i)
			}
		}
		if n := len(live[a]); n > 1 {
			geo.total[a] = n - 1
		}
	}
	if len(live[gapCol]) == 0 || len(live[gapRow]) == 0 {
		return
	}
	// start and end of a track along its axis, logical; columns sit on 1/64 px
	// steps as their areas do
	ends := func(a, i int) (float64, float64) {
		t := &g.ax[a].tracks[i]
		if a == gapCol {
			return unit64(t.pos), unit64(t.pos + t.size)
		}
		return t.pos, t.pos + t.size
	}
	// phys maps a logical interval of axis a to physical coordinates
	phys := func(a int, l, h float64) (float64, float64) {
		if a == gapCol && g.rtl {
			return g.colW - h, g.colW - l
		}
		return l, h
	}
	for a := 0; a < 2; a++ {
		o := 1 - a
		lv, ov := live[a], live[o]
		lowIsFirst := !(a == gapCol && g.rtl)
		for gi := 0; gi+1 < len(lv); gi++ {
			t0, t1 := lv[gi], lv[gi+1]
			_, e0 := ends(a, t0)
			s1, _ := ends(a, t1)
			st := gapStrip{idx: gi}
			st.lo, st.hi = phys(a, e0, s1)
			for k, p := range ov {
				c0, c1 := ends(o, p)
				cell := gapCell{}
				cell.a, cell.b = phys(o, c0, c1)
				first, second := item(a, t0, p), item(a, t1, p)
				cell.span = first != 0 && first == second
				cell.occ = [2]bool{first != 0, second != 0}
				if !lowIsFirst {
					cell.occ[0], cell.occ[1] = cell.occ[1], cell.occ[0]
				}
				st.cells = append(st.cells, cell)
				if k+1 < len(ov) {
					q := ov[k+1]
					_, je := ends(o, p)
					js, _ := ends(o, q)
					j := gapJoin{idx: k}
					j.a, j.b = phys(o, je, js)
					// the crossing gutter shows on a side unless one item spans
					// over it there
					firstX := !(first != 0 && first == item(a, t0, q))
					secondX := !(second != 0 && second == item(a, t1, q))
					j.cross = [2]bool{firstX, secondX}
					if !lowIsFirst {
						j.cross[0], j.cross[1] = j.cross[1], j.cross[0]
					}
					st.joins = append(st.joins, j)
				}
			}
			// the run is listed in physical order
			if o == gapCol && g.rtl {
				reverseStrip(&st)
			}
			geo.strips[a] = append(geo.strips[a], st)
		}
	}
	b.gapGeo = geo
}

// reverseStrip lists a strip's cells and joins from the other end.
func reverseStrip(s *gapStrip) {
	for i, j := 0, len(s.cells)-1; i < j; i, j = i+1, j-1 {
		s.cells[i], s.cells[j] = s.cells[j], s.cells[i]
	}
	for i, j := 0, len(s.joins)-1; i < j; i, j = i+1, j-1 {
		s.joins[i], s.joins[j] = s.joins[j], s.joins[i]
	}
	// the crossing gutters keep their logical index
}

// gapSegment is one painted piece of a strip: its extent along the run.
type gapSegment struct{ s, e float64 }

// recordGaps keeps the gutters of a laid-out flex container for painting: the
// gaps between the items of each line, which run the height of the line, and
// the gaps between lines, which run the width of the container (CSS Gap Decorations 1 section 3.1).
func (fx *flexRun) recordGaps(b *Box, lines []*flexLine, crossUsed float64) {
	b.gapGeo = nil
	if fx.st.gap == nil || len(lines) == 0 {
		return
	}
	ax := fx.ax
	geo := &gapGeom{kind: gapFlex}
	// The axis a gap belongs to: gaps between items are in the main axis.
	mainAxis, crossAxis := gapRow, gapCol
	if ax.row {
		mainAxis, crossAxis = gapCol, gapRow
	}
	geo.rev[gapRow] = fx.rtl
	// logical to physical interval along an axis of size n
	flip := func(rev bool, n, l, h float64) (float64, float64) {
		if rev {
			return n - h, n - l
		}
		return l, h
	}
	mainP := func(l, h float64) (float64, float64) { return flip(ax.mainRev, fx.mainSize, l, h) }
	crossP := func(l, h float64) (float64, float64) { return flip(ax.crossRev, crossUsed, l, h) }
	// per line: cross extent, and the gaps between its items
	type lineGaps struct {
		c0, c1 float64 // physical cross extent
		gaps   [][2]float64
		nexts  []*Box // the item below each gap
		idx    []int  // the number of each gap in the order of the container
	}
	ls := make([]lineGaps, len(lines))
	for i, ln := range lines {
		ls[i].c0, ls[i].c1 = crossP(ln.pos, ln.pos+ln.cross)
		items := ln.items
		for k := 0; k+1 < len(items); k++ {
			a, c := items[k], items[k+1]
			end := a.posMain + a.target + a.pbM + a.mMS + a.mME
			lo, hi := mainP(end, c.posMain)
			ls[i].gaps = append(ls[i].gaps, [2]float64{lo, hi})
			ls[i].nexts = append(ls[i].nexts, c.box)
		}
	}
	// Gaps between items, numbered across the lines in order.
	n := 0
	for i := range ls {
		r0, r1 := ls[i].c0, ls[i].c1
		lo, hi := i-1, i+1
		if ax.crossRev {
			lo, hi = hi, lo
		}
		for gi, gp := range ls[i].gaps {
			ls[i].idx = append(ls[i].idx, n)
			st := gapStrip{idx: n, lo: gp[0], hi: gp[1]}
			if !ax.row && !ax.mainRev {
				st.after = ls[i].nexts[gi]
			}
			st.cells = []gapCell{{a: r0, b: r1, occ: [2]bool{true, true}}}
			// the run ends against the gap to the neighbouring line
			if lo >= 0 && lo < len(ls) {
				st.edge[0] = &gapJoin{a: ls[lo].c1, b: r0, cross: [2]bool{true, true}, idx: min(i, lo)}
			}
			if hi >= 0 && hi < len(ls) {
				st.edge[1] = &gapJoin{a: r1, b: ls[hi].c0, cross: [2]bool{true, true}, idx: min(i, hi)}
			}
			geo.strips[mainAxis] = append(geo.strips[mainAxis], st)
			n++
		}
	}
	geo.total[mainAxis] = n
	// Gaps between lines, numbered in flex order.
	for i := 0; i+1 < len(lines); i++ {
		a, c := lines[i], lines[i+1]
		lo, hi := crossP(a.pos+a.cross, c.pos)
		// the lines on the low and the high side of the strip
		below, above := i, i+1
		if ax.crossRev {
			below, above = above, below
		}
		st := gapStrip{idx: i, lo: lo, hi: hi, free: fx.gapC <= 0 && hi-lo > 1e-6, span: !ax.row}
		// joins: where a gap between items of either neighbouring line lies
		type ev struct {
			a, b float64
			side int
			idx  int
		}
		var evs []ev
		for side, li := range [2]int{below, above} {
			for k, gp := range ls[li].gaps {
				evs = append(evs, ev{gp[0], gp[1], side, ls[li].idx[k]})
			}
		}
		sort.SliceStable(evs, func(x, y int) bool { return evs[x].a < evs[y].a })
		// merge overlapping intervals into joins
		var joins []gapJoin
		for _, e := range evs {
			if k := len(joins) - 1; k >= 0 && e.a <= joins[k].b {
				if e.b > joins[k].b {
					joins[k].b = e.b
				}
				joins[k].cross[e.side] = true
				if joins[k].idx < 0 {
					joins[k].idx = e.idx
				}
				continue
			}
			j := gapJoin{a: e.a, b: e.b, idx: e.idx}
			j.cross[e.side] = true
			joins = append(joins, j)
		}
		// cells between the joins, from 0 to the main size
		pos := 0.0
		for _, j := range joins {
			st.cells = append(st.cells, gapCell{a: pos, b: j.a, occ: [2]bool{true, true}})
			st.joins = append(st.joins, j)
			pos = j.b
		}
		st.cells = append(st.cells, gapCell{a: pos, b: fx.mainSize, occ: [2]bool{true, true}})
		geo.strips[crossAxis] = append(geo.strips[crossAxis], st)
	}
	geo.total[crossAxis] = max(len(lines)-1, 0)
	b.gapGeo = geo
}

// multicolGaps builds the gutters of a laid-out multi-column container from
// its column fragments (CSS Gap Decorations 1 section 3.1; CSS Multi-column 2
// section 3). Columns of one row share a block position; a spanning box ends
// a stretch of rows, so the gutters of the rows above and below it are
// separate strips. Coordinates are those of the logical frame of the content
// box, as the other containers record theirs: the inline axis along x.
func multicolGaps(f *Fragment) *gapGeom {
	gs := f.Box.Style.gap
	if gs == nil {
		return nil
	}
	fl := f.Box.Style.WritingMode.flow()
	// span of a column along the inline and the block axis, logical
	type span struct{ i0, i1, b0, b1 float64 }
	spanOf := func(c *Fragment) span {
		x, y := c.X-f.padL, c.Y-f.padT
		if fl == flowHorizontal {
			return span{x, x + c.W, y, y + c.H}
		}
		s := span{i0: y, i1: y + c.H, b0: x, b1: x + c.W}
		if fl == flowSLR {
			s.i0, s.i1 = f.contH-s.i1, f.contH-s.i0
		}
		if fl == flowVRL {
			s.b0, s.b1 = f.contW-s.b1, f.contW-s.b0
		}
		return s
	}
	type row struct {
		y, h float64
		cols []*Fragment
		sp   []span
	}
	var segs [][]row
	var cur []row
	ncols, nrows := 0, 0
	for _, c := range f.Children {
		if c.Kind != FragColumn {
			if c.Box != nil && c.Box.Style.ColumnSpanAll && len(cur) > 0 {
				segs = append(segs, cur)
				cur = nil
			}
			continue
		}
		sp := spanOf(c)
		if len(cur) == 0 || math.Abs(cur[len(cur)-1].y-sp.b0) > 1e-6 {
			cur = append(cur, row{y: sp.b0, h: sp.b1 - sp.b0})
			nrows++
		}
		r := &cur[len(cur)-1]
		r.cols = append(r.cols, c)
		r.sp = append(r.sp, sp)
		ncols = max(ncols, len(r.cols))
		if nrows > 1<<16 {
			break
		}
	}
	if len(cur) > 0 {
		segs = append(segs, cur)
	}
	if ncols == 0 {
		return nil
	}
	geo := &gapGeom{kind: gapMulticol}
	// Columns are listed in their order; where that runs towards the low end
	// of the axis, the strips are listed from the other end.
	rev := false
	for _, rows := range segs {
		for _, r := range rows {
			if len(r.sp) > 1 {
				rev = r.sp[0].i0 > r.sp[1].i0
			}
		}
	}
	geo.rev[gapRow] = rev
	geo.total[gapCol] = ncols - 1
	// The last row of a container with a definite height reaches the bottom of
	// its content box, however far balancing filled.
	if f.contHDef && fl == flowHorizontal && len(segs) > 0 {
		last := segs[len(segs)-1]
		r := &last[len(last)-1]
		r.h = math.Max(r.h, f.contH-r.y)
	}
	has := func(r *row, k int) bool { return k < len(r.cols) && len(r.cols[k].Children) > 0 }
	nrg := 0
	for _, rows := range segs {
		// column gutters: one strip per gutter and stretch of rows
		for gi := 0; gi+1 < ncols; gi++ {
			st := gapStrip{idx: gi}
			found := false
			for ri := range rows {
				r := &rows[ri]
				if gi+1 < len(r.cols) && !found {
					a, b := r.sp[gi], r.sp[gi+1]
					x0, x1 := a.i1, b.i0
					if x0 > x1 {
						x0, x1 = b.i1, a.i0
					}
					st.lo, st.hi = x0, x1
					found = true
				}
				st.cells = append(st.cells, gapCell{a: r.y, b: r.y + r.h, occ: [2]bool{has(r, gi), has(r, gi+1)}})
				if ri+1 < len(rows) {
					st.joins = append(st.joins, gapJoin{a: r.y + r.h, b: rows[ri+1].y, cross: [2]bool{true, true}, idx: nrg + ri})
				}
			}
			if found {
				geo.strips[gapCol] = append(geo.strips[gapCol], st)
			}
		}
		// row gutters between the rows of the stretch
		for ri := 0; ri+1 < len(rows); ri++ {
			u, d := &rows[ri], &rows[ri+1]
			st := gapStrip{idx: nrg + ri, lo: u.y + u.h, hi: d.y}
			cols := max(len(u.cols), len(d.cols))
			spanAt := func(k int) span {
				if k < len(d.sp) {
					return d.sp[k]
				}
				return u.sp[k]
			}
			for k := 0; k < cols; k++ {
				c := spanAt(k)
				st.cells = append(st.cells, gapCell{a: c.i0, b: c.i1, occ: [2]bool{has(u, k), has(d, k)}})
				if k+1 < cols {
					both := func(r *row) bool { return has(r, k) && has(r, k+1) }
					j := gapJoin{idx: k, cross: [2]bool{both(u), both(d)}}
					n := spanAt(k + 1)
					j.a, j.b = c.i1, n.i0
					if j.a > j.b {
						j.a, j.b = n.i1, c.i0
					}
					st.joins = append(st.joins, j)
				}
			}
			if rev {
				reverseStrip(&st)
			}
			geo.strips[gapRow] = append(geo.strips[gapRow], st)
		}
		nrg += max(len(rows)-1, 0)
	}
	geo.total[gapRow] = nrg
	return geo
}
