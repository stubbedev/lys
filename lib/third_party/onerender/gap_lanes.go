package onerender

import (
	"math"
	"sort"
)

// Gap decorations of a grid lanes container (CSS Gap Decorations 1 section 3
// and CSS Grid 3). The lanes are the tracks of the grid axis, and the gutters
// between them run the whole stacking range, continuously except where an
// item spans across them. Items stack in each lane with a gap between them;
// that gap, which exists per lane, is a gutter of the stacking axis, and
// decorates only the width of its lane. The values of a decoration list for
// the stacking axis are counted in each lane on its own.

const gapLanesEps = 1e-6

// laneGutter is a gap between two items of a lane along the stacking axis, in
// the stacking range's own coordinates before any reversal.
type laneGutter struct {
	a, b float64
	// spanner says the item below the gutter spans more than this lane.
	spanner bool
	// n is the gutter's number among those of its lane.
	n int
}

// lanesRecordGaps keeps the gutters of a laid-out grid lanes container for
// painting.
func (g *gridRun) lanesRecordGaps(b *Box) {
	b.gapGeo = nil
	L := g.lanes
	if g.st.gap == nil || L == nil {
		return
	}
	a, s := L.a, L.s
	tracks := g.ax[a].tracks
	var live []int
	for i := range tracks {
		if !tracks[i].collapsed {
			live = append(live, i)
		}
	}
	if len(live) == 0 || len(tracks) > maxGapCells {
		return
	}
	gap := L.gapS
	// the items of each lane in stacking order
	type placed = lanePlaced
	lanes := make([][]*placed, len(tracks))
	items := make([]placed, 0, len(L.placed))
	for _, p := range L.placed {
		if p.outer >= 0 {
			items = append(items, p)
		}
	}
	for i := range items {
		p := &items[i]
		for t := p.start; t < p.start+p.n && t < len(tracks); t++ {
			lanes[t] = append(lanes[t], p)
		}
	}
	gutters := make([][]laneGutter, len(tracks))
	for t := range lanes {
		l := lanes[t]
		sort.SliceStable(l, func(i, j int) bool { return l[i].pos < l[j].pos })
		for k := 1; k < len(l); k++ {
			gutters[t] = append(gutters[t], laneGutter{a: l[k].pos - gap, b: l[k].pos, spanner: l[k].n > 1, n: k - 1})
		}
	}
	// Stacking coordinates become physical ones: the range is shifted by
	// align-content, and mirrored when items fill in reverse or, along a row
	// of columns, in a right-to-left container.
	flip := L.frev
	mirror := s == gCol && g.rtl
	ext := L.extent
	// The decoration runs over the stacking range the items take up, or over
	// the whole content box when align-content leaves the range unplaced.
	lo, hi := 0.0, ext
	al := g.st.Grid.AlignContent
	if s == gCol {
		al = g.st.Grid.JustifyContent
	}
	switch lanesFlexKeyword(al).Kind {
	case AlignNormal, AlignAuto, AlignStretch:
		if flip {
			lo, hi = ext+L.shift-L.size, ext+L.shift
		} else {
			lo, hi = -L.shift, L.size-L.shift
		}
	}
	if len(items) == 0 && L.size > 0 {
		lo, hi = 0, L.size
	}
	conv := func(x float64) float64 {
		if flip {
			x = ext - x
		}
		x += L.shift
		if mirror {
			x = L.w - x
		}
		return x
	}
	reversed := flip != mirror
	convIvl := func(x0, x1 float64) (float64, float64) {
		p, q := conv(x0), conv(x1)
		if p > q {
			p, q = q, p
		}
		return p, q
	}
	// the extent of a lane along the grid axis, physical
	laneIvl := func(t int) (float64, float64) {
		tr := &tracks[t]
		if a == gCol {
			lo, hi := unit64(tr.pos), unit64(tr.pos+tr.size)
			if g.rtl {
				lo, hi = g.colW-hi, g.colW-lo
			}
			return lo, hi
		}
		return tr.pos, tr.pos + tr.size
	}
	// gutter axes: the gutters between lanes belong to the axis the lanes lie
	// along, the gaps between items to the other one
	gridAx, stackAx := gapCol, gapRow
	if a == gRow {
		gridAx, stackAx = gapRow, gapCol
	}
	geo := &gapGeom{kind: gapLanes}
	geo.total[gridAx] = max(len(live)-1, 0)
	if a == gCol {
		geo.rev[gapCol] = reversed
		geo.rev[gapRow] = g.rtl
	} else {
		geo.rev[gapRow] = reversed
	}
	most := 0
	for t := range gutters {
		most = max(most, len(gutters[t]))
	}
	geo.total[stackAx] = most

	// Gutters between lanes.
	for gi := 0; gi+1 < len(live); gi++ {
		t0, t1 := live[gi], live[gi+1]
		l0, h0 := laneIvl(t0)
		l1, h1 := laneIvl(t1)
		st := gapStrip{idx: gi}
		if L.trev {
			// track-reverse counts the gutters from the last lane
			st.idx = len(live) - 2 - gi
		}
		if l0 < l1 {
			st.lo, st.hi = h0, l1
		} else {
			st.lo, st.hi = h1, l0
		}
		st.cells, st.joins = laneCells(items, gutters, lanes, t0, t1, lo, hi, gap, convIvl, a == gCol && g.rtl)
		if reversed {
			reverseStrip(&st)
		}
		geo.strips[gridAx] = append(geo.strips[gridAx], st)
	}

	// Gaps between the items of a lane.
	// physical order of the live lanes, to find the neighbours of a lane
	order := append([]int(nil), live...)
	sort.SliceStable(order, func(i, j int) bool {
		li, _ := laneIvl(order[i])
		lj, _ := laneIvl(order[j])
		return li < lj
	})
	pos := make(map[int]int, len(order))
	for i, t := range order {
		pos[t] = i
	}
	gutIdx := func(x, y int) int {
		i := laneGutterIndex(live, x, y)
		if L.trev && i >= 0 {
			i = len(live) - 2 - i
		}
		return i
	}
	nStrips := 0
	for _, t := range live {
		lo, hi := laneIvl(t)
		for _, gt := range gutters[t] {
			if nStrips >= 1<<16 {
				break
			}
			nStrips++
			st := gapStrip{idx: gt.n, total: len(gutters[t])}
			st.lo, st.hi = convIvl(gt.a, gt.b)
			st.cells = []gapCell{{a: lo, b: hi, occ: [2]bool{true, true}}}
			// the run ends against the gutter between lanes, when there is one
			i := pos[t]
			if i > 0 {
				_, ph := laneIvl(order[i-1])
				st.edge[0] = &gapJoin{a: ph, b: lo, cross: [2]bool{true, true}, idx: gutIdx(order[i-1], t)}
			}
			if i+1 < len(order) {
				nl, _ := laneIvl(order[i+1])
				st.edge[1] = &gapJoin{a: hi, b: nl, cross: [2]bool{true, true}, idx: gutIdx(t, order[i+1])}
			}
			geo.strips[stackAx] = append(geo.strips[stackAx], st)
		}
	}
	b.gapGeo = geo
}

// laneGutterIndex is the number of the gutter between two lanes.
func laneGutterIndex(live []int, x, y int) int {
	lo := min(x, y)
	for i, t := range live {
		if t == lo {
			return i
		}
	}
	return -1
}

// laneCells divides the gutter between lanes t0 and t1 into cells and joins
// along the stacking range, listed in ascending physical order unless the
// caller reverses them.
func laneCells(items []lanePlaced, gutters [][]laneGutter, lanes [][]*lanePlaced, t0, t1 int, lo, hi, gap float64,
	convIvl func(float64, float64) (float64, float64), swap bool) ([]gapCell, []gapJoin) {
	type blockIvl struct {
		a, b             float64
		crossLo, crossHi [2]bool
		loIdx, loN       int
		hiIdx, hiN       int
	}
	covers := func(p *lanePlaced, t int) bool { return p.start <= t && t < p.start+p.n }
	// An item spanning both lanes ends the gutter's decoration from the gap
	// before it to the next item after it in either lane, or to the gap after it.
	var blocks []blockIvl
	for i := range items {
		p := &items[i]
		if !(covers(p, t0) && covers(p, t1)) {
			continue
		}
		end := p.pos + p.outer
		next := math.Inf(1)
		for k := range items {
			if q := &items[k]; k != i && (covers(q, t0) || covers(q, t1)) && q.pos >= end-gapLanesEps && q.pos < next {
				next = q.pos
			}
		}
		if math.IsInf(next, 1) {
			next = math.Min(end+gap, hi)
		}
		blocks = append(blocks, blockIvl{a: math.Max(p.pos-gap, lo), b: math.Max(next, end), loIdx: -1, hiIdx: -1})
	}
	sort.Slice(blocks, func(i, j int) bool { return blocks[i].a < blocks[j].a })
	var mb []blockIvl
	for _, bl := range blocks {
		if k := len(mb) - 1; k >= 0 && bl.a <= mb[k].b+gapLanesEps {
			mb[k].b = math.Max(mb[k].b, bl.b)
			continue
		}
		mb = append(mb, bl)
	}
	// gutters of the two lanes, outside the blocks
	type jn struct {
		a, b   float64
		cross  [2]bool
		idx, n int
	}
	var js []jn
	for side, t := range [2]int{t0, t1} {
		for _, gt := range gutters[t] {
			a, b := math.Max(gt.a, lo), gt.b
			inside := false
			for k := range mb {
				bl := &mb[k]
				if a >= bl.a-gapLanesEps && b <= bl.b+gapLanesEps {
					inside = true
					if a <= bl.a+gapLanesEps {
						bl.crossLo[side] = true
						if bl.loIdx < 0 {
							bl.loIdx, bl.loN = gt.n, len(gutters[t])
						}
					} else if b >= bl.b-gapLanesEps {
						bl.crossHi[side] = true
						if bl.hiIdx < 0 {
							bl.hiIdx, bl.hiN = gt.n, len(gutters[t])
						}
					}
					break
				}
			}
			if inside || b <= a {
				continue
			}
			j := jn{a: a, b: b, idx: gt.n, n: len(gutters[t])}
			j.cross[side] = true
			js = append(js, j)
		}
	}
	sort.SliceStable(js, func(i, j int) bool { return js[i].a < js[j].a })
	var mj []jn
	for _, j := range js {
		if k := len(mj) - 1; k >= 0 && j.a <= mj[k].b+gapLanesEps {
			mj[k].b = math.Max(mj[k].b, j.b)
			mj[k].cross[0] = mj[k].cross[0] || j.cross[0]
			mj[k].cross[1] = mj[k].cross[1] || j.cross[1]
			continue
		}
		mj = append(mj, j)
	}
	// ordered separators: blocks as span cells, gutters as joins
	type el struct {
		a, b                           float64
		span                           bool
		cross                          [2]bool
		lo                             [2]bool // crossings at a block's low end
		hi                             [2]bool
		idx, n, loIdx, loN, hiIdx, hiN int
	}
	var els []el
	for _, bl := range mb {
		els = append(els, el{a: bl.a, b: bl.b, span: true, lo: bl.crossLo, hi: bl.crossHi, loIdx: bl.loIdx, loN: bl.loN, hiIdx: bl.hiIdx, hiN: bl.hiN})
	}
	for _, j := range mj {
		// a gutter overlapping a block is cut to what lies outside it
		a, b := j.a, j.b
		for _, bl := range mb {
			if a < bl.b && b > bl.a {
				if a >= bl.a {
					a = bl.b
				}
				if b <= bl.b {
					b = bl.a
				}
				if a < bl.a && b > bl.b {
					b = bl.a
				}
			}
		}
		if b > a+gapLanesEps {
			els = append(els, el{a: a, b: b, cross: j.cross, idx: j.idx, n: j.n})
		}
	}
	sort.SliceStable(els, func(i, j int) bool { return els[i].a < els[j].a })
	// A lane is occupied from an item to the next one in the lane, or to the
	// end of the stacking range for the last: the room an item can align
	// into. An item spanning lanes occupies only its own extent.
	occupied := func(t int, a, b float64) bool {
		l := lanes[t]
		for k, p := range l {
			end := p.pos + p.outer
			if p.n == 1 {
				if k+1 < len(l) {
					end = math.Max(end, l[k+1].pos-gap)
				} else {
					end = math.Max(end, hi)
				}
			}
			if p.pos < b-gapLanesEps && end > a+gapLanesEps || p.outer <= 0 && p.pos >= a-gapLanesEps && p.pos <= b+gapLanesEps {
				return true
			}
		}
		return false
	}
	var cells []gapCell
	var joins []gapJoin
	addCell := func(a, b float64, span bool) {
		c := gapCell{span: span}
		c.a, c.b = convIvl(a, b)
		if span {
			c.occ = [2]bool{true, true}
		} else {
			c.occ = [2]bool{occupied(t0, a, b), occupied(t1, a, b)}
			if swap {
				c.occ[0], c.occ[1] = c.occ[1], c.occ[0]
			}
		}
		cells = append(cells, c)
	}
	addJoin := func(a, b float64, cross [2]bool, idx, n int) {
		j := gapJoin{idx: idx, n: n, cross: cross}
		if swap {
			j.cross[0], j.cross[1] = j.cross[1], j.cross[0]
		}
		j.a, j.b = convIvl(a, b)
		joins = append(joins, j)
	}
	// Cells and joins alternate: each separator is preceded by the cell that
	// reaches it, possibly of no length.
	cur := lo
	for _, e := range els {
		addCell(cur, math.Max(e.a, cur), false)
		if e.span {
			// the gaps either side of a spanner are what cross the rule
			addJoin(e.a, e.a+gap, e.lo, e.loIdx, e.loN)
			addCell(e.a, e.b, true)
			addJoin(e.b-gap, e.b, e.hi, e.hiIdx, e.hiN)
		} else {
			addJoin(e.a, e.b, e.cross, e.idx, e.n)
		}
		cur = math.Max(e.b, cur)
	}
	addCell(cur, math.Max(hi, cur), false)
	return cells, joins
}
