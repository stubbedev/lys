package onerender

import (
	"math"
	"sort"
)

// Grid lanes layout (CSS Grid 3). A grid lanes container is a grid container
// whose tracks lie along one axis, the grid axis; items stack one after the
// other in the other, the stacking axis. The run reuses the grid track
// sizing for the grid axis and replaces item placement.

// lanesRun is the state of a grid lanes container being laid out.
type lanesRun struct {
	a, s  int // the grid axis and the stacking axis (gCol or gRow)
	trev  bool
	frev  bool
	dense bool
	// availW is the width items are laid out against when the grid axis is
	// the block axis: the content width, or what a min-content or
	// max-content measurement of the container uses instead.
	availW float64
	// auto counts the items without a definite grid axis position.
	auto int
	// stretch lets an item with align-self: stretch fill its alignment
	// container along the stacking axis; it is set only while that final
	// layout runs.
	stretch bool
	// shift is the offset align-content gave the stacking range.
	shift float64
	// placed, extent, gapS and w keep what the stacking pass settled, for the
	// gap decorations: the items with their margin-box positions, the length
	// of the stacking range, the gap between items and the content width.
	placed []lanePlaced
	// hIn is the height the container may take, for a measurement of its
	// width when the lanes run along the block axis.
	hIn                   gridIn
	extent, gapS, w, size float64
}

// lanesFor returns the lanes state for a container, or nil when it is an
// ordinary grid.
func lanesFor(st *Style) *lanesRun {
	gs := &st.Grid
	if !gs.Lanes {
		return nil
	}
	l := &lanesRun{a: gCol, s: gRow, trev: gs.TrackReverse, frev: gs.FillReverse, dense: gs.LanesDense}
	switch gs.LanesAxis {
	case 1:
		l.a, l.s = gRow, gCol
	case 2:
	default:
		// With no explicit orientation, rows make the lanes when only the
		// row template is given (CSS Grid 3 section 2.3).
		if len(gs.Columns.Parts) == 0 && !gs.Columns.Subgrid && (len(gs.Rows.Parts) > 0 || gs.Rows.Subgrid) {
			l.a, l.s = gRow, gCol
		}
	}
	return l
}

// setupLanes expands the template of the grid axis, resolves the explicit
// placement of the items in it and builds the tracks. Items without a
// definite position keep def false; the stacking pass places them.
func (g *gridRun) setupLanes(cols, rows availInfo) {
	defer g.setupSubs()
	L := g.lanes
	gs := &g.st.Grid
	a := L.a
	g.ax[gCol].gapL, g.ax[gRow].gapL = gs.ColumnGap, gs.RowGap
	ax := &g.ax[a]
	av := cols
	tpl, areas := &gs.Columns, gs.Areas.Cols
	ax.auto = gs.AutoColumns
	if a == gRow {
		av = rows
		tpl, areas = &gs.Rows, gs.Areas.Rows
		ax.auto = gs.AutoRows
	}
	if g.imposed(a) {
		// A lanes container that is a subgrid in its grid axis has the tracks
		// of the parent it spans.
		ax.expandSub(tpl, g.spanOf(a))
		g.inheritNames(a)
	} else {
		ax.forceReps = g.lanesRepeats(tpl, av)
		ax.expandTemplate(tpl, areas, av)
		ax.forceReps = 0
	}
	for _, ar := range gs.Areas.Areas {
		if a == gCol {
			addAreaName(ax, ar.Name, ar.Col0+1, ar.Col1+1)
		} else {
			addAreaName(ax, ar.Name, ar.Row0+1, ar.Row1+1)
		}
	}
	items := g.items
	minLine := 1
	for _, it := range items {
		s, e := it.st.Grid.ColStart, it.st.Grid.ColEnd
		if a == gRow {
			s, e = it.st.Grid.RowStart, it.st.Grid.RowEnd
		}
		l, sp, d := ax.resolvePlacement(s, e)
		if sp < 1 {
			sp = 1
		}
		if d && g.imposed(a) && ax.explicit > 0 {
			// A lanes subgrid has no tracks but the ones it shares, so a line
			// outside them puts the item in the nearest one (observed in
			// browsers).
			lo, hi := max(l-1, 0), min(l-1+sp, ax.explicit)
			if hi <= lo {
				if l-1 < 0 {
					lo, hi = 0, 1
				} else {
					lo, hi = ax.explicit-1, ax.explicit
				}
			}
			l, sp = lo+1, hi-lo
		}
		if sp > maxGridTracks {
			sp = maxGridTracks
		}
		it.pos[a], it.span[a], it.def[a] = l, sp, d
		it.pos[L.s], it.span[L.s], it.def[L.s] = 0, 1, true
		if d && l < minLine {
			minLine = l
		}
	}
	if minLine < 1-maxGridTracks {
		minLine = 1 - maxGridTracks
	}
	ax.offset = 1 - minLine
	n := ax.offset + ax.explicit
	L.auto = 0
	for _, it := range items {
		if it.def[a] {
			it.pos[a] = max(it.pos[a]-minLine, 0)
			n = max(n, it.pos[a]+it.span[a])
		} else {
			it.pos[a] = 0
			L.auto++
			n = max(n, it.span[a])
		}
	}
	n = min(n, maxGridTracks)
	ax.tracks = make([]gTrack, n)
	for _, it := range items {
		if it.span[a] > n {
			it.span[a] = n
		}
		if it.def[a] && it.pos[a]+it.span[a] > n {
			it.pos[a] = n - it.span[a]
		}
	}
	fit := ax.autoFit
	ax.autoFit = false
	g.buildTracks(nil)
	ax.autoFit = fit
	g.applyFixed()
	if fit && ax.autoLen > 0 {
		// An auto-fit track counts as occupied when an explicit item lies in
		// it, or when it is among the first unoccupied tracks as many as the
		// spans of the auto-placed items add up to (CSS Grid 3 section 3.3.1).
		used := make([]bool, n)
		sum := 0
		for _, it := range items {
			if it.def[a] {
				for t := it.pos[a]; t < it.pos[a]+it.span[a]; t++ {
					used[t] = true
				}
			} else {
				sum += it.span[a]
			}
		}
		for t := 0; t < n && t < sum; t++ {
			used[t] = true
		}
		for i := 0; i < ax.autoLen; i++ {
			t := ax.offset + ax.autoStart + i
			if t < n && !used[t] {
				ax.tracks[t].ghost = true
			}
		}
	}
}

// sizeItems returns the items that size the grid axis: explicitly placed
// items count for the tracks they lie in, and an item without a position
// counts for every position it could take (CSS Grid 3 section 3.4). Items
// of the same span are folded into one that carries their largest
// contributions (section 3.4.2).
func (g *gridRun) lanesSizeItems() []sizeItem {
	return g.lanesSizeItemsN(len(g.ax[g.lanes.a].tracks))
}

func (g *gridRun) lanesSizeItemsN(n int) []sizeItem {
	a := g.lanes.a
	out := make([]sizeItem, 0, len(g.items))
	// An auto-placed item is folded by its span and, for the pieces a subgrid
	// hands to the tracks it spans, by the tracks they cover relative to its
	// first one.
	type grp struct {
		span, rs, re int
		it           sizeItem
	}
	var groups []grp
	idx := map[[3]int]int{}
	fold := func(span int, si sizeItem) {
		key := [3]int{span, si.s, si.e}
		k, ok := idx[key]
		if !ok {
			idx[key] = len(groups)
			groups = append(groups, grp{span: span, rs: si.s, re: si.e, it: si})
			return
		}
		o := &groups[k].it
		o.minC = math.Max(o.minC, si.minC)
		o.minContent = math.Max(o.minContent, si.minContent)
		o.maxContent = math.Max(o.maxContent, si.maxContent)
		o.autoMin = o.autoMin || si.autoMin
		o.extra = math.Max(o.extra, si.extra)
	}
	for _, it := range g.items {
		si := sizeItem{autoMin: it.autoMin[a], extra: it.extra[a], hasExtra: true, minC: it.minC[a], minContent: it.minContent[a], maxContent: it.maxContent[a]}
		if it.def[a] {
			si.s, si.e = it.pos[a], it.pos[a]+it.span[a]
			if it.sub != nil && it.subAx[a] {
				out = g.lanesSubSizes(it, out)
				continue
			}
			out = append(out, si)
			continue
		}
		if it.sub != nil && it.subAx[a] {
			// The subgrid may land anywhere, so what it asks of one track is
			// the most any of its tracks asks, for every track of the
			// container (CSS Grid 3 section 3.4). What spans several of its
			// tracks keeps its place relative to the subgrid.
			var m sizeItem
			one := false
			for _, p := range g.lanesSubSizes(it, nil) {
				if p.e-p.s != 1 {
					fold(it.span[a], p)
					continue
				}
				m.minC = math.Max(m.minC, p.minC)
				m.minContent = math.Max(m.minContent, p.minContent)
				m.maxContent = math.Max(m.maxContent, p.maxContent)
				m.autoMin = m.autoMin || p.autoMin
				one = true
			}
			if one {
				m.s, m.e = 0, 1
				fold(1, m)
			}
			continue
		}
		si.s, si.e = 0, it.span[a]
		fold(it.span[a], si)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		x, y := groups[i], groups[j]
		if x.span != y.span {
			return x.span < y.span
		}
		if x.rs != y.rs {
			return x.rs < y.rs
		}
		return x.re < y.re
	})
	// Bound the copies so a hostile track count cannot make this quadratic.
	budget := 200000
	for _, gr := range groups {
		for s := 0; s+gr.span <= n && budget > 0; s++ {
			si := gr.it
			si.s, si.e = s+gr.rs, s+gr.re
			out = append(out, si)
			budget--
		}
	}
	return out
}

// lanesSubSizes adds what a subgrid in the grid axis asks of the tracks it
// spans: the extra space at its edges and the sizes of its own items
// (CSS Grid 3 section 3.2).
func (g *gridRun) lanesSubSizes(it *gItem, out []sizeItem) []sizeItem {
	a := g.lanes.a
	s, e := it.pos[a], it.pos[a]+it.span[a]
	sl := it.sub.link[it.sax(a)]
	if e-s == 1 {
		x := sl.es + sl.ee
		out = append(out, sizeItem{s: s, e: e, minC: x, minContent: x, maxContent: x})
	} else if !it.def[a] {
		// An auto-placed subgrid has to fit its edge space in every track it
		// could land on, as the first or as the last one of its span.
		x := math.Max(sl.es, sl.ee)
		// A track inside the subgrid has half the gap difference on each side
		// that faces another of its tracks, and the edge space on the sides
		// that face its edges.
		for j := 0; j < it.span[a]; j++ {
			l, r := sl.gapX, sl.gapX
			if j == 0 {
				l = sl.es
			}
			if j == it.span[a]-1 {
				r = sl.ee
			}
			x = math.Max(x, math.Max(l, 0)+math.Max(r, 0))
		}
		if it.sub.hasSubChild(it.sax(a)) {
			x = math.Max(x, it.sub.chainTotal(it.sax(a), it.span[a]))
		}
		for t := s; t < e && x > 0; t++ {
			out = append(out, sizeItem{s: t, e: t + 1, minC: x, minContent: x, maxContent: x})
		}
	} else {
		if sl.es > 0 {
			out = append(out, sizeItem{s: s, e: s + 1, minC: sl.es, minContent: sl.es, maxContent: sl.es})
		}
		if sl.ee > 0 {
			out = append(out, sizeItem{s: e - 1, e: e, minC: sl.ee, minContent: sl.ee, maxContent: sl.ee})
		}
	}
	it.sub.collectSizes(it.sax(a), &out)
	return out
}

// lanesRelink points the link of an auto-placed subgrid at the tracks the
// stacking pass chose for it and hands those tracks down again.
func (g *gridRun) lanesRelink(it *gItem) {
	pa := g.lanes.a
	sa := it.sax(pa)
	ln := it.sub.link[sa]
	ln.q = it.pos[pa] - g.ax[pa].offset
	ln.off, ln.valid, ln.i0 = 0, 0, 0
	if rs, re, skip, ok := g.rootSpan(pa, it.pos[pa], it.span[pa]); ok {
		ln.off, ln.valid = rs, re-rs
		if !ln.relRev {
			ln.i0 = skip
		}
	}
	it.sub.imposeFrom(sa)
	it.sub.imposeSubs(sa)
	if sa == gCol {
		g.inSub(it, it.sub.lateSetups)
	}
}

// lanesTolerance resolves flow-tolerance against the grid axis size.
func (g *gridRun) lanesTolerance(basis float64, def bool) (tol float64, inf bool) {
	gs := &g.st.Grid
	if gs.FlowInfinite {
		return 0, true
	}
	if gs.FlowTolerance.Kind == LengthAuto {
		return g.st.FontSize, false
	}
	v, ok := lengthPx(gs.FlowTolerance, basis, def)
	if !ok {
		return 0, false
	}
	return math.Max(v, 0), false
}

// lanePlaced is an item the stacking pass has placed: where its margin box
// starts along the stacking axis, its outer size there, the offset of its
// border box inside the margin box, and the tracks it lies in.
type lanePlaced struct {
	it         *gItem
	pos, outer float64
	x, y       float64
	start, n   int
}

// stack places the items along the stacking axis (CSS Grid 3 section 4.4)
// and fills in the fragments' positions. w is the content width; h and hDef
// the content height when definite. It returns the stacking range.
func (g *gridRun) lanesStack(w float64, hDef bool, h float64) float64 {
	L := g.lanes
	a, s := L.a, L.s
	ax := &g.ax[a]
	n := len(ax.tracks)
	gapS := 0.0
	if s == gRow {
		gapS = gridGapPx(g.ax[gRow].gapL, h, hDef)
	} else {
		gapS = gridGapPx(g.ax[gCol].gapL, w, true)
	}
	basis, bdef := w, true
	if a == gRow {
		basis, bdef = h, hDef
	}
	tol, inf := g.lanesTolerance(basis, bdef)
	rp := make([]float64, n)
	has := make([]bool, n)
	var done []lanePlaced
	cursor := 0
	if g.lanes.trev {
		cursor = n
	}
	occ := make([][]laneIvl, n)
	work := 0
	win := make([]float64, 0)
	var dq []int
	for _, it := range g.items {
		span := min(it.span[a], max(n, 1))
		start := it.pos[a]
		auto := !it.def[a]
		savedCursor := cursor
		if auto {
			// Find the line that puts the item as high as possible, with
			// those within the tie threshold counted as equal.
			cnt := n - span + 1
			if cnt < 1 {
				cnt = 1
			}
			work += n
			if work > 60_000_000 || n == 0 {
				start = min(cursor, max(n-span, 0))
			} else {
				win = win[:0]
				dq = dq[:0]
				for i := 0; i < n; i++ {
					for len(dq) > 0 && rp[dq[len(dq)-1]] <= rp[i] {
						dq = dq[:len(dq)-1]
					}
					dq = append(dq, i)
					if dq[0] <= i-span {
						dq = dq[1:]
					}
					if i >= span-1 {
						win = append(win, rp[dq[0]])
					}
				}
				best := math.Inf(1)
				for l := 0; l < cnt && l < len(win); l++ {
					if g.laneBlocked(l, span) {
						continue
					}
					best = math.Min(best, win[l])
				}
				first, firstAfter := -1, -1
				// With track-reverse the lanes are searched from the last
				// one, and the cursor moves toward the first.
				for k := 0; k < cnt && k < len(win); k++ {
					l := k
					if L.trev {
						l = min(cnt, len(win)) - 1 - k
					}
					if g.laneBlocked(l, span) {
						continue
					}
					if inf || win[l] <= best+tol+1e-6 {
						if first < 0 {
							first = l
						}
						if firstAfter < 0 && (!L.trev && l >= cursor || L.trev && l+span <= cursor) {
							firstAfter = l
						}
					}
				}
				switch {
				case firstAfter >= 0:
					start = firstAfter
				case first >= 0:
					start = first
				default:
					start = 0
				}
			}
			it.pos[a] = start
			cursor = start + span
			if L.trev {
				cursor = start
			}
		}
		it.span[a] = span
		pos0 := 0.0
		for t := start; t < start+span && t < n; t++ {
			pos0 = math.Max(pos0, rp[t])
		}
		it.pos[a] = start
		if auto && it.sub != nil && it.subAx[a] {
			g.lanesRelink(it)
		}
		// Lay the item out in its area and measure it along the stacking
		// axis.
		var outer float64
		pd := lanePlaced{it: it}
		var out blockOut
		var e0 edgeSet
		var aw, ah float64
		if a == gCol {
			aw = g.areaSize(it, gCol)
			if !g.imposed(gCol) {
				// Column areas sit on 1/64 px steps, as in an ordinary grid.
				lo, hi := laneExtent(g.ax[gCol].tracks, it.pos[gCol], it.span[gCol])
				aw = unit64(hi) - unit64(lo)
			}
			out = g.layoutItem(it, aw, h, hDef, false)
			e0 = resolveEdges(it.st, aw)
			outer = out.frag.H + e0.mt + e0.mb
			pd.y = e0.mt
		} else {
			ah = g.areaSize(it, gRow)
			out = g.layoutItem(it, L.availW, ah, true, true)
			e0 = resolveEdges(it.st, L.availW)
			outer = out.frag.W + e0.ml + e0.mr
			if _, ok := g.c.specifiedSize(it.st.Width, 0, false); !ok && gapS != 0 && g.hasSubgridItem() {
				// Layout units are 1/64 px and text widths round up to one, so
				// beside a subgrid, whose tracks are sums of such sizes, the
				// next item starts after the width the text was measured at
				// (observed in browsers).
				outer = ceil64(out.frag.W) + e0.ml + e0.mr
			}
			if hDef && (it.st.Height.HasPercent() || it.st.MinHeight.HasPercent() || it.st.MaxHeight.HasPercent()) {
				// Where the next item may start is settled while a height in
				// percent still stands for the height of the container, as when
				// the lanes were sized; the item is then drawn in its area.
				m := g.layoutItem(it, L.availW, h, true, false)
				outer = m.frag.W + e0.ml + e0.mr
			}
			pd.x = e0.ml
		}
		if L.dense && work < 60_000_000 {
			// Dense packing moves the item into an earlier gap of the same
			// width, and leaves the auto-placement cursor where it was.
			if ns, np, ok := g.lanesBackfill(occ, start, span, pos0, math.Max(outer, 0), gapS, tol, inf, !auto, &work); ok {
				start, pos0 = ns, np
				it.pos[a] = ns
				cursor = savedCursor
			}
		}
		f := out.frag
		it.frag = f
		if a == gCol {
			g.lanesPlaceGridX(it, f, out, e0, aw)
		} else {
			g.lanesPlaceGridY(it, f, e0, ah)
		}
		pd.pos, pd.outer = pos0, outer
		pd.start, pd.n = start, span
		done = append(done, pd)
		// An item whose margin box has a negative size adds nothing to its lanes,
		// not even the gap after it.
		np := pos0
		if outer >= 0 {
			np += outer + gapS
		}
		for t := start; t < start+span && t < n; t++ {
			rp[t] = math.Max(rp[t], np)
			has[t] = true
			if outer >= 0 {
				occ[t] = append(occ[t], laneIvl{pos0, pos0 + outer})
			}
		}
	}
	extent := 0.0
	for t := 0; t < n; t++ {
		if has[t] {
			extent = math.Max(extent, rp[t]-gapS)
		}
	}
	// Position along the stacking axis once the range is known.
	size := extent
	if s == gRow && hDef {
		size = h
	} else if s == gCol {
		size = w
	}
	// Tracks are sized in whole 1/64 px units, rounded up, so the free space
	// is what is left after the extent rounded up.
	free := size - extent
	if free > 0 && !L.frev {
		free = math.Max(size-ceil64(extent), 0)
	}
	shift := g.lanesContentShift(free)
	L.shift = shift
	L.placed, L.extent, L.gapS, L.w, L.size = done, extent, gapS, w, size
	// The alignment container of an item is its margin box plus the gap
	// that follows it in its tracks: up to the next item there, or to the end
	// of the stacking range for the last one (CSS Grid 3 section 6.4).
	bound := make([]float64, len(done))
	for i := range bound {
		bound[i] = math.Inf(1)
	}
	lists := make([][]int, n)
	for i, p := range done {
		for t := p.start; t < p.start+p.n && t < n; t++ {
			lists[t] = append(lists[t], i)
		}
	}
	for t := range lists {
		l := lists[t]
		sort.SliceStable(l, func(i, j int) bool { return done[l[i]].pos < done[l[j]].pos })
		for k, idx := range l {
			b := math.Max(extent, size)
			if k+1 < len(l) {
				b = done[l[k+1]].pos - gapS
			}
			bound[idx] = math.Min(bound[idx], b)
		}
	}
	for i, p := range done {
		free := bound[i] - p.pos - p.outer
		if free < 0 || math.IsInf(free, 0) || math.IsNaN(free) {
			free = 0
		}
		al := lanesFlexKeyword(g.itemAlign(p.it, s))
		self := 0.0
		if al.Kind == AlignStretch && free > 0 {
			L.stretch = true
			g.lanesRestretch(&p, free)
			L.stretch = false
		} else if al.Kind == AlignNormal || al.Kind == AlignAuto || al.Kind == AlignStretch {
			if L.frev {
				self = free
			}
		} else if al.Kind == AlignFlowStart || al.Kind == AlignFlowEnd {
			// Flow keywords follow the stacking direction.
			if (al.Kind == AlignFlowEnd) != L.frev {
				self = free
			}
		} else {
			self = alignShift(al, free, s == gCol && g.rtl, false, s == gCol)
		}
		off := p.pos
		if L.frev {
			off = extent - p.pos - p.outer - free
		}
		off += shift + self
		f := p.it.frag
		if s == gRow {
			f.absY = off + p.y
		} else if g.rtl {
			f.absX = w - off - p.outer + p.x
		} else {
			// Offsets along a row of columns separated by a gap sit on 1/64 px
			// steps, as the columns of an ordinary grid do.
			if L.frev || gapS == 0 {
				f.absX = off + p.x
			} else {
				f.absX = unit64(off) + p.x
			}
		}
	}
	return extent
}

// laneBlocked reports whether a collapsed track lies in the span: items
// without a position do not go into those.
func (g *gridRun) laneBlocked(start, span int) bool {
	tr := g.ax[g.lanes.a].tracks
	for t := start; t < start+span && t < len(tr); t++ {
		if tr[t].collapsed {
			return true
		}
	}
	return false
}

// lanesContentShift is the offset of the stacking range inside the free
// space of the container: align-content (or justify-content) places it as a
// whole (CSS Grid 3 section 6.3).
func (g *gridRun) lanesContentShift(free float64) float64 {
	al := g.st.Grid.AlignContent
	if g.lanes.s == gCol {
		al = g.st.Grid.JustifyContent
	}
	al = lanesFlexKeyword(al)
	if al.Safe && free < 0 {
		// Safe alignment falls back to the start of the flow, which is the
		// end edge when items fill in reverse.
		if g.lanes.frev {
			return free
		}
		return 0
	}
	end := false
	switch al.Kind {
	case AlignSpaceAround, AlignSpaceEvenly:
		// Their fallback alignment is safe center (CSS Box Alignment 3
		// section 5.3).
		if free < 0 {
			return 0
		}
		return free / 2
	case AlignNormal, AlignAuto, AlignStretch, AlignSpaceBetween, AlignBaseline, AlignLastBaseline:
		// These act as flow-start: the end edge when items fill in reverse.
		end = g.lanes.frev
	case AlignEnd:
		end = true
	case AlignFlowStart, AlignFlowEnd:
		end = (al.Kind == AlignFlowEnd) != g.lanes.frev
	case AlignCenter:
		if al.Safe && free < 0 {
			return 0
		}
		return free / 2
	case AlignLeft:
		end = g.lanes.s == gCol && g.rtl
	case AlignRight:
		end = !(g.lanes.s == gCol && g.rtl)
	}
	if end {
		if al.Safe && free < 0 {
			return 0
		}
		return free
	}
	return 0
}

// lanesGridAxisAlign resolves the flow keywords along the grid axis: the
// direction of the tracks, which track-reverse flips (CSS Grid 3 section 6).
func (g *gridRun) lanesGridAxisAlign(al Alignment) Alignment {
	if (al.Kind == AlignFlowStart || al.Kind == AlignFlowEnd) && g.lanes != nil && g.lanes.trev {
		if al.Kind == AlignFlowStart {
			al.Kind = AlignFlowEnd
		} else {
			al.Kind = AlignFlowStart
		}
	}
	return al
}

// lanesPlaceGridX gives a column-lane item its x: its area in the grid axis
// and its justify-self alignment inside it.
func (g *gridRun) lanesPlaceGridX(it *gItem, f *Fragment, out blockOut, e0 edgeSet, aw float64) {
	cols := g.ax[gCol].tracks
	lo, hi := laneExtent(cols, it.pos[gCol], it.span[gCol])
	lx := unit64(lo)
	lw := unit64(hi) - lx
	x := lx
	if g.rtl {
		x = g.colW - (lx + lw)
	}
	alX := g.lanesGridAxisAlign(g.itemAlign(it, gCol))
	var px float64
	if (e0.mlAuto || e0.mrAuto) && aw-f.W-math.Max(e0.ml, 0)-math.Max(e0.mr, 0) >= 0 {
		px = x + out.x
	} else if e0.mlAuto || e0.mrAuto {
		px = x + alignShift(Alignment{Kind: AlignStart}, aw-f.W, g.rtl, false, true)
	} else {
		free := aw - f.W - e0.ml - e0.mr
		px = x + e0.ml + alignShift(alX, free, g.rtl, it.st.Direction == DirectionRTL, true)
	}
	f.absX = px
}

// lanesPlaceGridY gives a row-lane item its y inside the area of its rows.
func (g *gridRun) lanesPlaceGridY(it *gItem, f *Fragment, e0 edgeSet, ah float64) {
	rows := g.ax[gRow].tracks
	y, _ := laneExtent(rows, it.pos[gRow], it.span[gRow])
	alY := g.lanesGridAxisAlign(g.itemAlign(it, gRow))
	free := ah - f.H - e0.mt - e0.mb
	var py float64
	switch {
	case e0.mtAuto && e0.mbAuto:
		py = y + float64(math.Max(free, 0)/2)
	case e0.mtAuto:
		py = y + math.Max(free, 0)
	case e0.mbAuto:
		py = y + e0.mt
	default:
		switch alY.Kind {
		case AlignBaseline:
			py = y + e0.mt + it.shim
		case AlignLastBaseline:
			py = y + ah - f.H - e0.mb - it.shim
		default:
			py = y + e0.mt + alignShift(alY, free, false, false, false)
		}
	}
	f.absY = py
}

// lanesReverseTracks mirrors the positions of the tracks of the grid axis
// within the space they take up (grid-lanes-direction: track-reverse).
func (g *gridRun) lanesReverseTracks(inner float64) {
	if true || !g.lanes.trev {
		return
	}
	tr := g.ax[g.lanes.a].tracks
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range tr {
		if tr[i].collapsed {
			continue
		}
		lo, hi = math.Min(lo, tr[i].pos), math.Max(hi, tr[i].pos+tr[i].size)
	}
	for i := range tr {
		t := &tr[i]
		t.pos = lo + hi - t.pos - t.size
	}
}

// layoutLanes lays out the items of a grid lanes container.
func (c *layoutCtx) layoutLanes(g *gridRun, in gridIn) gridOut {
	L := g.lanes
	L.availW = in.contentW
	g.setup(availFor(true, in.contentW, 0, math.Inf(1)), availFor(in.hDef, in.h, in.minH, in.maxH))
	var height float64
	if L.a == gCol {
		if g.fixed[gCol] != nil {
			g.resolveLinks(gCol, 0, 0, g.ax[gCol].gap, g.ax[gCol].gap, in.contentW, true)
		} else {
			g.sizeColumns(in.contentW, true, sizeDefinite)
			g.positionAxis(gCol, in.contentW, true)
		}
		g.lanesReverseTracks(in.contentW)
		g.imposeSubs(gCol)
		ext := g.lanesStack(in.contentW, in.hDef, in.h)
		g.alignInlineBaselines()
		height = clampSize(ext, in.minH, in.maxH)
		if in.hDef {
			height = in.h
		}
	} else {
		// Subgrids that share only the rows take the width of the stacking
		// axis, and their own columns are sized to it, before the rows are.
		g.lateSetups()
		if g.fixed[gRow] != nil {
			g.resolveLinks(gRow, 0, 0, g.ax[gRow].gap, g.ax[gRow].gap, in.h, in.hDef)
			height = g.fixedExtent(gRow)
			if in.hDef {
				height = in.h
			}
		} else {
			height = g.sizeRows(in)
			g.positionAxis(gRow, height, true)
		}
		g.lanesReverseTracks(height)
		g.imposeSubs(gRow)
		g.lanesStack(in.contentW, true, height)
	}
	var out gridOut
	for _, it := range g.items {
		out.kids = append(out.kids, it.frag)
	}
	out.height = height
	g.lanesBaselines(&out)
	g.collectAbs(&out)
	g.recordTracks(g.b)
	g.lanesRecordGaps(g.b)
	return out
}

// lanesBaselines sets the baselines of the container: the first baseline set
// comes from the highest baseline among the items placed first in each
// track, the last from the lowest among those placed last (CSS Grid 3
// section 6.5). With the grid axis along the block axis only the first (last)
// row that has items counts.
func (g *gridRun) lanesBaselines(out *gridOut) {
	a := g.lanes.a
	n := len(g.ax[a].tracks)
	first := make([]*gItem, n)
	last := make([]*gItem, n)
	for _, it := range g.items {
		if it.frag == nil {
			continue
		}
		for t := it.pos[a]; t < it.pos[a]+it.span[a] && t < n; t++ {
			if first[t] == nil {
				first[t] = it
			}
			last[t] = it
		}
	}
	// The offset align-content gives the stacking range moves the baselines
	// with it.
	un := 0.0
	// The first baseline comes from the item placed first in the first track
	// and the last from the item placed last in the last track, which is how
	// browsers resolve the sets of the spec (CSS Grid 3 section 6.5).
	var bf, bl *gItem
	for t := 0; t < n && bf == nil; t++ {
		bf = first[t]
	}
	if bf == nil {
		return
	}
	// An item with no line of text has only a synthesized baseline; the
	// container takes the baseline of the first item in document order that
	// has one of its own (observed behaviour).
	if !bf.frag.hasBase {
		for _, it := range g.items {
			if it.frag != nil && it.frag.hasBase {
				bf = it
				break
			}
		}
	}
	bl = lastBaselineItem(last)
	if a == gCol {
		bl = g.lastLaneBaselineItem(n, bl)
	}
	if bl == nil {
		return
	}
	fOff := func(it *gItem) float64 {
		if it.frag.hasBase {
			return it.frag.baseline
		}
		return it.frag.H
	}
	lOff := func(it *gItem) float64 {
		if it.frag.hasBase {
			return it.frag.H - it.frag.lastBase
		}
		return 0
	}
	f := bf.frag.absY - un + fOff(bf)
	l := bl.frag.absY - un + bl.frag.H - lOff(bl)
	out.hasBase, out.first, out.last = true, f, l
	inl := math.Inf(1)
	for t := 0; t < n; t++ {
		if it := first[t]; it != nil {
			inl = math.Min(inl, it.frag.absY-un+fOff(it))
		}
	}
	out.inl, out.hasInl = inl, !math.IsInf(inl, 1)
}

// lanesInlineExtent measures a container whose grid axis is the block axis
// under a min-content or max-content constraint: the stacking range of its
// lanes when every item is as narrow or as wide as its content allows
// (CSS Grid 3 section 5).
func (g *gridRun) lanesInlineExtent(mode int) float64 {
	L := g.lanes
	in := L.hIn
	in.contentW = L.availW
	// Subgrids that share only the rows take their own columns from the width
	// the stacking axis gives them, as in the layout itself.
	g.lateSetups()
	h := g.sizeRows(in)
	g.positionAxis(gRow, h, true)
	g.imposeSubs(gRow)
	g.colW = L.availW
	ext := g.lanesStack(L.availW, true, h)
	return ext
}

// lanesRestretch lays an item out again so that it fills its alignment
// container: the margin box plus the free space after it.
func (g *gridRun) lanesRestretch(p *lanePlaced, free float64) {
	it := p.it
	if g.lanes.a == gCol {
		aw := g.areaSize(it, gCol)
		out := g.layoutItem(it, aw, p.outer+free, true, true)
		it.frag = out.frag
		g.lanesPlaceGridX(it, out.frag, out, resolveEdges(it.st, aw), aw)
		return
	}
	ah := g.areaSize(it, gRow)
	out := g.layoutItem(it, p.outer+free, ah, true, true)
	it.frag = out.frag
	g.lanesPlaceGridY(it, out.frag, resolveEdges(it.st, p.outer+free), ah)
}

// laneExtent returns the start and end of the tracks an item spans, which
// need not be in order when the tracks are reversed.
func laneExtent(tr []gTrack, start, span int) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for t := start; t < start+span && t < len(tr); t++ {
		lo = math.Min(lo, tr[t].pos)
		hi = math.Max(hi, tr[t].pos+tr[t].size)
	}
	if math.IsInf(lo, 1) {
		return 0, 0
	}
	return lo, hi
}

// laneIvl is the stretch of a track an item's margin box takes.
type laneIvl struct{ s, e float64 }

// lanesBackfill looks for room above the running positions for an item of
// outer size o that normal placement would put at pos0 (CSS Grid 3 section
// 4.4, dense packing). Only lines whose tracks add up to the size of the
// item's current area qualify; the highest space wins, and among those
// within the tie threshold of it the start-most line.
func (g *gridRun) lanesBackfill(occ [][]laneIvl, start, span int, pos0, o, gap, tol float64, inf, fixed bool, work *int) (int, float64, bool) {
	L := g.lanes
	a := L.a
	tr := g.ax[a].tracks
	n := len(tr)
	sum := func(l int) float64 {
		t := 0.0
		for i := l; i < l+span; i++ {
			t += tr[i].size
		}
		return t
	}
	want := sum(start)
	nl := n - span + 1
	bestP := math.Inf(1)
	ps := make([]float64, 0, 8)
	ls := make([]int, 0, 8)
	var cand []float64
	for l := 0; l < nl; l++ {
		if fixed && l != start {
			continue
		}
		if g.laneBlocked(l, span) || math.Abs(sum(l)-want) > 1e-6 {
			continue
		}
		cand = append(cand[:0], 0)
		for t := l; t < l+span; t++ {
			for _, iv := range occ[t] {
				if iv.e+gap < pos0+1e-6 {
					cand = append(cand, iv.e+gap)
				}
			}
		}
		*work += len(cand) * span
		sort.Float64s(cand)
		for _, c := range cand {
			if c >= pos0+1e-6 {
				break
			}
			fits := true
			for t := l; t < l+span && fits; t++ {
				for _, iv := range occ[t] {
					if c < iv.e+gap-1e-6 && iv.s < c+o+gap-1e-6 {
						fits = false
						break
					}
				}
			}
			if fits {
				ps = append(ps, c)
				ls = append(ls, l)
				bestP = math.Min(bestP, c)
				break
			}
		}
	}
	for k := range ps {
		i := k
		if L.trev {
			i = len(ps) - 1 - k
		}
		if inf || ps[i] <= bestP+tol+1e-6 {
			return ls[i], ps[i], true
		}
	}
	return 0, 0, false
}

// lanesPrepare sets the width items are measured against when the run only
// measures the container under a min-content or max-content constraint.
func (g *gridRun) lanesPrepare(mode int) {
	g.lanes.availW = 0
	if mode != sizeMinContent {
		g.lanes.availW = 1e7
	}
}

// lanesRepeats works out how many times an auto repeat with intrinsic tracks
// repeats (CSS Grid 3 section 3.1.1): the tracks are sized with every item
// taken as auto-placed and the listing repeated enough to hold the largest
// span twice over; the largest size at each position of the repetition then
// stands for it when counting how many fit. It returns 0 when the template
// needs no such work.
func (g *gridRun) lanesRepeats(tpl *GridTemplate, av availInfo) int {
	L := g.lanes
	a := L.a
	pi := -1
	for i := range tpl.Parts {
		if r := tpl.Parts[i].Repeat; r == GridRepeatAutoFill || r == GridRepeatAutoFit {
			pi = i
			break
		}
	}
	if pi < 0 || len(g.items) == 0 {
		return 0
	}
	part := tpl.Parts[pi]
	intr := false
	for _, t := range part.Tracks {
		if !t.fixedSize() {
			intr = true
		}
	}
	k := len(part.Tracks)
	if !intr || k == 0 {
		return 0
	}
	gapL := g.st.Grid.ColumnGap
	if a == gRow {
		gapL = g.st.Grid.RowGap
	}
	gap := gridGapPx(gapL, av.pctBasis, av.def)
	pre := 0
	for i := 0; i < pi; i++ {
		p := tpl.Parts[i]
		c := 1
		if p.Repeat == GridRepeatCount {
			c = p.Count
		}
		pre += len(p.Tracks) * c
	}
	expand := func(copies int) *gridAxis {
		parts := append([]GridTrackPart(nil), tpl.Parts...)
		parts[pi].Repeat, parts[pi].Count = GridRepeatCount, copies
		ht := GridTemplate{Parts: parts, SubAutoAt: -1}
		hx := &gridAxis{gapL: gapL}
		hx.expandTemplate(&ht, 0, av)
		return hx
	}
	spanOf := func(hx *gridAxis, it *gItem) int {
		s, e := it.st.Grid.ColStart, it.st.Grid.ColEnd
		if a == gRow {
			s, e = it.st.Grid.RowStart, it.st.Grid.RowEnd
		}
		_, sp, _ := hx.resolvePlacement(s, e)
		return min(max(sp, 1), maxGridTracks)
	}
	hx := expand(2)
	maxSpan := 1
	for _, it := range g.items {
		maxSpan = max(maxSpan, spanOf(hx, it))
	}
	copies := 2 + (maxSpan-2)/k
	if copies < 2 {
		copies = 2
	}
	if copies > 2 {
		hx = expand(copies)
	}
	n := len(hx.tpl)
	tracks := make([]gTrack, n)
	for i, ts := range hx.tpl {
		tracks[i] = gTrack{min: ts.Min, max: ts.Max}
	}
	// Every item counts as auto-placed, at each position it could take.
	saved := make([][3]int, len(g.items))
	for i, it := range g.items {
		saved[i] = [3]int{it.pos[a], it.span[a], 0}
		if it.def[a] {
			saved[i][2] = 1
		}
		it.span[a], it.def[a] = spanOf(hx, it), false
	}
	if a == gCol {
		g.colContribsAll()
	} else {
		g.rowContribsAll()
	}
	items := g.lanesSizeItemsN(n)
	for i, it := range g.items {
		it.pos[a], it.span[a], it.def[a] = saved[i][0], saved[i][1], saved[i][2] == 1
	}
	ts := trackSolver{tracks: tracks, gap: gap}
	ts.resolveKinds(av.pctBasis, av.def)
	ts.solve(items, av.size, false, sizeMaxContent, 0, math.Inf(1))
	parts := append([]GridTrackPart(nil), tpl.Parts...)
	fixed := make([]GridTrackSize, k)
	for j := 0; j < k; j++ {
		v := 0.0
		for c := 0; c < copies; c++ {
			if i := pre + c*k + j; i < n {
				v = math.Max(v, tracks[i].base)
			}
		}
		b := GridBreadth{Kind: GridLength, Len: PxLength(v)}
		fixed[j] = GridTrackSize{Min: b, Max: b}
	}
	parts[pi].Tracks = fixed
	ct := GridTemplate{Parts: parts, SubAutoAt: -1}
	cx := &gridAxis{gapL: gapL}
	cx.expandTemplate(&ct, 0, av)
	if cx.autoLen < k {
		return 1
	}
	return cx.autoLen / k
}

// lanesAbsAlign resolves the flow keywords of an absolutely positioned child
// along the stacking axis, where fill-reverse makes the flow start at the end
// edge of the container (CSS Grid 3 section 6.4), and along the grid axis,
// where track-reverse flips them.
func (g *gridRun) lanesAbsAlign(ga *gridAbs) {
	L := g.lanes
	st, gr := &ga.sx, &ga.sy
	if L.s == gRow {
		st, gr = &ga.sy, &ga.sx
	}
	k := st.Kind
	switch k {
	case AlignNormal, AlignAuto, AlignStretch:
		if L.frev {
			st.Kind = AlignEnd
		}
	case AlignFlowStart, AlignFlowEnd:
		st.Kind = AlignStart
		if (k == AlignFlowEnd) != L.frev {
			st.Kind = AlignEnd
		}
	}
	*gr = g.lanesGridAxisAlign(*gr)
}

// lanesFlexKeyword turns flex-start and flex-end into the flow keywords: in a
// grid lanes container they follow the placement direction, which fill-reverse
// flips (CSS Grid 3 section 6).
func lanesFlexKeyword(al Alignment) Alignment {
	if al.FlexKw {
		switch al.Kind {
		case AlignStart:
			al.Kind = AlignFlowStart
		case AlignEnd:
			al.Kind = AlignFlowEnd
		}
	}
	return al
}

// settleGhosts collapses the tracks an auto-fit repetition left empty. Items
// without a position still count towards their size while the tracks are
// sized (CSS Grid 3 section 3.4), so the collapse comes after sizing.
func (g *gridRun) settleGhosts(a int) {
	if g.lanes == nil {
		return
	}
	tr := g.ax[a].tracks
	for i := range tr {
		t := &tr[i]
		if !t.ghost {
			continue
		}
		t.ghost, t.collapsed = false, true
		t.base, t.limit, t.size = 0, 0, 0
		t.minPx, t.maxPx = 0, 0
	}
}

// chainEdge is what the innermost subgrids of a nested chain ask of a track,
// as gathered up to one subgrid of the chain. The index of a table of four is
// 2 when the start side still reaches the subgrid's outer edge and 1 when the
// end side does. sum is the largest start plus end space of an innermost
// subgrid that spans one track, and s and e the largest start and end space
// of one that spans more (which asks for the larger side). A negative value
// stands for none.
type chainEdge struct{ sum, s, e float64 }

var noChainEdge = chainEdge{-1, -1, -1}

// chainMargin gathers the edge space a nested subgrid chain asks of one track
// when its outermost subgrid lands anywhere in a grid-lanes container: the
// padding of every level that still reaches the edge on a side, plus half the
// gap on a side where a level has a sibling track next to it. A level that
// spans every track of its parent keeps both sides open. Explicit positions of
// the nested subgrids do not matter, as they count as auto-placed (CSS Grid 3
// section 3.2). k is the span of g in its parent.
func (g *gridRun) chainMargin(a, k, depth int) (res [4]chainEdge) {
	l := g.link[a]
	if l == nil || depth > maxSubgridNest {
		return [4]chainEdge{noChainEdge, noChainEdge, noChainEdge, noChainEdge}
	}
	res = [4]chainEdge{noChainEdge, noChainEdge, noChainEdge, noChainEdge}
	half := math.Max(l.gapX, 0)
	n := l.span
	found := false
	add := func(v, d float64) float64 {
		if v < 0 {
			return v
		}
		return v + d
	}
	max := func(x, y float64) float64 { return math.Max(x, y) }
	for _, c := range g.items {
		if c.sub == nil || !c.subAx[a] || n < 1 || c.span[a] < 1 {
			continue
		}
		found = true
		ck := c.span[a]
		cr := c.sub.chainMargin(c.sax(a), ck, depth+1)
		for f := 0; f < 4; f++ {
			r := cr[f]
			if r.sum < 0 && r.s < 0 && r.e < 0 {
				continue
			}
			openS, openE := f&2 != 0, f&1 != 0
			apply := func(first, last bool) {
				var dS, dE float64
				nf := 0
				if openS {
					if first {
						dS, nf = l.mbp0, nf|2
					} else {
						dS = half
					}
				}
				if openE {
					if last {
						dE, nf = l.mbp1, nf|1
					} else {
						dE = half
					}
				}
				o := &res[nf]
				o.sum = max(o.sum, add(r.sum, dS+dE))
				o.s = max(o.s, add(r.s, dS))
				o.e = max(o.e, add(r.e, dE))
			}
			if ck >= n {
				apply(true, true)
				continue
			}
			apply(true, false)
			apply(false, true)
			if n-ck >= 2 {
				apply(false, false)
			}
		}
	}
	if found {
		return res
	}
	// An innermost subgrid: both sides reach its own edges.
	if k == 1 {
		res[3] = chainEdge{sum: l.mbp0 + l.mbp1, s: -1, e: -1}
	} else {
		// The track at either edge also faces a sibling track on its inner
		// side, which takes half the gap difference.
		res[3] = chainEdge{sum: -1, s: l.mbp0 + half, e: l.mbp1 + half}
	}
	return res
}

// chainTotal is the extra space the nested chain below an auto-placed
// subgrid asks of every track it could land on.
func (g *gridRun) chainTotal(a, k int) float64 {
	best := 0.0
	for _, r := range g.chainMargin(a, k, 0) {
		best = math.Max(best, math.Max(r.sum, math.Max(r.s, r.e)))
	}
	return best
}

// hasSubChild reports whether a subgrid nests another one in an axis.
func (g *gridRun) hasSubChild(a int) bool {
	for _, c := range g.items {
		if c.sub != nil && c.subAx[a] {
			return true
		}
	}
	return false
}

// lanesHeightLimits is the content height of a container whose width is being
// measured: the fixed height, or the fixed minimum and maximum around an
// automatic one. Sizes that need a basis count as automatic.
func (c *layoutCtx) lanesHeightLimits(b *Box, e *edgeSet) gridIn {
	st := b.Style
	in := gridIn{minH: 0, maxH: math.Inf(1)}
	if v, ok := c.specifiedSize(st.Height, 0, false); ok {
		h := contentFromSpecified(v, st, e.bpV())
		in.hDef, in.h, in.minH, in.maxH = true, h, h, h
		return in
	}
	if v, ok := c.specifiedSize(st.MaxHeight, 0, false); ok {
		in.maxH = contentFromSpecified(v, st, e.bpV())
	}
	if v, ok := c.specifiedSize(st.MinHeight, 0, false); ok {
		in.minH = math.Max(0, contentFromSpecified(v, st, e.bpV()))
		in.maxH = math.Max(in.maxH, in.minH)
	}
	return in
}

// hasSubgridItem reports whether an item of the container is a subgrid in
// the grid axis.
func (g *gridRun) hasSubgridItem() bool {
	for _, it := range g.items {
		if it.sub != nil && it.subAx[g.lanes.a] {
			return true
		}
	}
	return false
}

// lastLaneBaselineItem picks the item the last baseline set comes from when
// the lanes run down the page: the last item of the last lane that has a
// baseline of its own, so an empty item at the end of a lane is skipped. When
// that item spans several lanes, the lowest ending item takes its place (the
// spanning item itself when it ends lowest)
// (observed browser behaviour for CSS Grid 3 section 6.5).
func (g *gridRun) lastLaneBaselineItem(n int, fallback *gItem) *gItem {
	pick := g.lastLaneBaselinePick(n, fallback)
	if pick == nil || pick.frag == nil {
		return pick
	}
	// A row that follows an item spanning every lane it lies in is a row of
	// its own: the items that start where the pick does form it, and the
	// first of them gives the baseline.
	start := pick.frag.absY - edgeSetNoPercent(pick.st).mt
	afterSpan := false
	for _, it := range g.items {
		if it.frag != nil && it.span[g.lanes.a] > 1 && it.frag.absY+it.frag.H+edgeSetNoPercent(it.st).mb <= start+1.0/64 {
			afterSpan = true
		}
	}
	if !afterSpan {
		return pick
	}
	for _, it := range g.items {
		if it.frag != nil && it.frag.hasBase && math.Abs(it.frag.absY-edgeSetNoPercent(it.st).mt-start) < 1.0/64 {
			return it
		}
	}
	return pick
}

// lastLaneBaselinePick is the last item of the last lane that has a baseline of
// its own, so an empty item at the end of a lane is skipped. When that item
// spans several lanes, the lowest ending item takes its place (the spanning
// item itself when it ends lowest).
func (g *gridRun) lastLaneBaselinePick(n int, fallback *gItem) *gItem {
	a := g.lanes.a
	var pick *gItem
	for t := n - 1; t >= 0 && pick == nil; t-- {
		for _, it := range g.items {
			if it.frag != nil && it.frag.hasBase && it.pos[a] <= t && t < it.pos[a]+it.span[a] {
				pick = it
			}
		}
	}
	if pick == nil {
		return fallback
	}
	if pick.span[a] < 2 {
		return pick
	}
	var low *gItem
	end := math.Inf(-1)
	for _, it := range g.items {
		if it.frag == nil || !it.frag.hasBase {
			continue
		}
		if e := it.frag.absY + it.frag.H; e > end || (e == end && it == pick) {
			end, low = e, it
		}
	}
	if low == nil {
		return pick
	}
	return low
}

// lastBaselineItem picks the item the last baseline set comes from: the one
// placed last in the last track, or, when that one has no baseline of its own,
// the last one of the nearest earlier track that has one (observed browser
// behaviour for CSS Grid 3 section 6.5).
func lastBaselineItem(last []*gItem) *gItem {
	var fallback *gItem
	for t := len(last) - 1; t >= 0; t-- {
		it := last[t]
		if it == nil {
			continue
		}
		if it.frag.hasBase {
			return it
		}
		if fallback == nil {
			fallback = it
		}
	}
	return fallback
}
