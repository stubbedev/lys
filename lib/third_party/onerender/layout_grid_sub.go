package onerender

import "math"

// Subgrids (CSS Grid 2 section 9). A grid item that is a grid container with
// `subgrid` in an axis shares the tracks of its parent in that axis instead
// of making its own. While the parent sizes its tracks, the subgrid's items
// take part as if they were the parent's own items, with the subgrid's
// margin, border and padding (and any difference in gap) added at the edges
// they touch. Once the tracks are final, the subgrid is laid out with the
// slice of them it spans, shrunk by those same edge amounts.

// maxSubgridNest bounds how many subgrids may nest inside one grid being
// sized; deeper ones are sized as ordinary grid items.
const maxSubgridNest = 32

// subAxis is what a parent grid imposes on a subgrid along one axis: the
// sizes and offsets of the tracks it spans (relative to the subgrid's
// content edge) and the gap between them.
type subAxis struct {
	on         bool
	sizes, pos []float64
	gap        float64
	// endLine is the position of the last line, see gridAxis.endLine.
	endLine    float64
	hasEndLine bool
	// names are the line names of the subgrid, those it inherits from its
	// parent included.
	names map[string][]int
}

// subLink ties a run that is only measuring a subgrid to the grid whose
// tracks it shares.
type subLink struct {
	// root is the run that owns the tracks. The subgrid has span tracks of
	// its own; of those, valid of them, starting at its track i0, lie on
	// tracks of the root, the first of them (the lowest) being track off.
	// The rest are implicit tracks past the parent's, which share nothing.
	root *gridRun
	// ra is the axis of root the subgrid's axis lies on and pa the axis of
	// parent; both differ from the subgrid's own axis in an orthogonal
	// subgrid.
	ra, pa    int
	off, span int
	i0, valid int
	// parent is the grid the subgrid is an item of; the subgrid's first line
	// is that grid's line q+1, counted from the other end when relRev is set.
	parent *gridRun
	q      int
	relRev bool
	// noNames is set for a subgrid that a grid lanes container places by
	// itself along its grid axis: it takes no line names from the container
	// (CSS Grid 3 section 6.5, subgrids in grid lanes).
	noNames bool
	// rev is set when the subgrid's lines run against the root's: its start
	// edge is where the root's tracks end (CSS Grid 2 section 9, a subgrid in
	// the opposite writing direction).
	rev bool
	// mbp0 and mbp1 are the subgrid's own margin, border and padding at its
	// start and end edges.
	mbp0, mbp1 float64
	// es and ee are the extra space at the start and end edges including
	// what the subgrids around it add; gapX is half the gap difference at
	// an inner line; gap the gap between the subgrid's tracks.
	es, ee, gapX, gap float64
}

// imposed reports whether the run's tracks in an axis come from a parent.
func (g *gridRun) imposed(a int) bool { return g.link[a] != nil || g.fixed[a] != nil }

// spanOf returns the number of tracks a run shares in an imposed axis.
func (g *gridRun) spanOf(a int) int {
	if l := g.link[a]; l != nil {
		return l.span
	}
	if f := g.fixed[a]; f != nil {
		return len(f.sizes)
	}
	return 0
}

// rootOf returns the run that owns the tracks the run uses in an axis.
func (g *gridRun) rootOf(a int) *gridRun {
	if l := g.link[a]; l != nil {
		return l.root
	}
	return g
}

// rootSpan is the part of an item's tracks that lies on root tracks: the
// root range [s, e) it covers and the first track of the item's span (relative
// to its start) that is on one. ok is false when none is.
func (g *gridRun) rootSpan(a, p, span int) (s, e, skip int, ok bool) {
	l := g.link[a]
	if l == nil {
		return p, p + span, 0, true
	}
	q := p - g.ax[a].offset
	lo, hi := max(q, l.i0), min(q+span, l.i0+l.valid)
	if lo >= hi {
		return 0, 0, 0, false
	}
	if l.rev {
		s = l.off + l.valid - (hi - l.i0)
	} else {
		s = l.off + lo - l.i0
	}
	return s, s + hi - lo, lo - q, true
}

// rootAxOf returns the axis of the run that owns the tracks the run uses in
// axis a.
func (g *gridRun) rootAxOf(a int) int {
	if l := g.link[a]; l != nil {
		return l.ra
	}
	return a
}

// sax returns the axis of the subgrid item that shares the parent's axis pa.
func (it *gItem) sax(pa int) int {
	if it.orth {
		return 1 - pa
	}
	return pa
}

// axisForward reports whether axis a of a container with the given writing
// mode and direction runs toward increasing physical x or y: the inline axis
// follows the direction (and sideways-lr runs lines upward), the block axis
// the stacking of blocks (CSS Writing Modes 4 sections 3.2 and 6.2).
func axisForward(m WritingMode, d Direction, a int) bool {
	if a == gCol {
		if m == WritingModeSidewaysLr {
			return d == DirectionRTL
		}
		return d != DirectionRTL
	}
	return m.flow() != flowVRL
}

// inSub runs f with the layout in the frame of the subgrid item: its style
// and those of the boxes in its writing mode are read through the views of
// that frame, as when the box is laid out for good. The frame is left as it
// was when f returns.
func (g *gridRun) inSub(it *gItem, f func()) {
	q := it.box.Style.WritingMode
	if q.flow() == g.c.frame.flow() {
		f()
		return
	}
	prev := it.box.Style
	phys := it.box.phys
	list := enterFrame(it.box, q, nil)
	saved := g.c.frame
	g.c.frame = q
	f()
	g.c.frame = saved
	leaveFrame(list)
	it.box.Style, it.box.phys = prev, phys
}

// reversed reports whether the run's lines run against its root's in an axis.
func (g *gridRun) reversed(a int) bool {
	l := g.link[a]
	return l != nil && l.rev
}

// expandSub gives an imposed axis its explicit grid: one track per spanned
// parent track, with the line names the subgrid declares.
func (ax *gridAxis) expandSub(tpl *GridTemplate, span int) {
	ax.names = map[string][]int{}
	ax.autoFit = false
	ax.autoStart, ax.autoLen = 0, 0
	if span > maxGridTracks {
		span = maxGridTracks
	}
	ax.tpl = make([]GridTrackSize, span)
	ax.tplLen, ax.explicit = span, span
	lines := span + 1
	var names [][]string
	if tpl.Subgrid {
		names = tpl.SubNames
		if tpl.hasSubAuto && len(tpl.SubAuto) > 0 && tpl.SubAutoAt >= 0 && tpl.SubAutoAt <= len(tpl.SubNames) {
			reps := (lines - len(tpl.SubNames)) / len(tpl.SubAuto)
			names = append(names[:tpl.SubAutoAt:tpl.SubAutoAt], make([][]string, 0, lines)...)
			for r := 0; r < reps; r++ {
				names = append(names, tpl.SubAuto...)
			}
			names = append(names, tpl.SubNames[tpl.SubAutoAt:]...)
		}
	}
	for i, list := range names {
		if i >= lines {
			break
		}
		for _, n := range list {
			l := ax.names[n]
			if len(l) == 0 || l[len(l)-1] != i+1 {
				ax.names[n] = append(l, i+1)
			}
		}
	}
}

// applyFixed copies the tracks a parent imposed on the laid-out subgrid into
// the run.
func (g *gridRun) applyFixed() {
	for a := 0; a < 2; a++ {
		d := g.fixed[a]
		if d == nil {
			continue
		}
		ax := &g.ax[a]
		ax.gap = d.gap
		ax.endLine, ax.hasEndLine = d.endLine, d.hasEndLine
		for j := range ax.tracks {
			t := &ax.tracks[j]
			i := j - ax.offset
			if i < 0 || i >= len(d.sizes) {
				t.base, t.size = 0, 0
				if i >= len(d.sizes) && len(d.sizes) > 0 {
					t.pos = d.pos[len(d.sizes)-1] + d.sizes[len(d.sizes)-1]
				}
				continue
			}
			t.base, t.size, t.pos = d.sizes[i], d.sizes[i], d.pos[i]
		}
		g.ready[a] = true
	}
}

// fixedExtent returns where the imposed tracks of an axis end.
func (g *gridRun) fixedExtent(a int) float64 {
	end := 0.0
	for i := range g.ax[a].tracks {
		t := &g.ax[a].tracks[i]
		end = math.Max(end, t.pos+t.size)
	}
	return end
}

// setupSubs creates the runs of the items that are subgrids. A subgrid in
// the columns is set up at once; one in the rows only waits for the column
// sizes, since its own columns depend on them.
func (g *gridRun) setupSubs() {
	if g.nest >= maxSubgridNest {
		return
	}
	for _, it := range g.items {
		st := it.st
		if it.box.Kind != BoxBlock || !st.IsGridContainer() {
			continue
		}
		// CSS Grid 2 section 9: an item that establishes an independent
		// formatting context cannot be a subgrid; it lays out as an ordinary
		// grid.
		if st.Contain&(ContainLayout|ContainPaint|containQuery) != 0 {
			continue
		}
		own := [2]bool{st.Grid.Columns.Subgrid, st.Grid.Rows.Subgrid}
		if g.lanes != nil {
			// Only the grid axis is subgridded; the stacking axis of a grid
			// lanes parent has no tracks to share.
			own[g.lanes.s] = false
		}
		if !own[gCol] && !own[gRow] {
			continue
		}
		// The columns of an orthogonal subgrid lie on its parent's rows and
		// its rows on its parent's columns.
		it.orth = st.WritingMode.Vertical() != g.st.WritingMode.Vertical()
		for sa := 0; sa < 2; sa++ {
			it.subAx[it.sax(sa)] = own[sa]
		}
		it.late = !own[gCol]
		g.inSub(it, func() {
			sr := g.c.newGridRun(it.box)
			sr.nest = g.nest + 1
			sr.in = g.in
			it.sub = sr
			sr.colsPending = it.orth && it.late
			e := edgeSetNoPercent(it.st)
			for pa := 0; pa < 2; pa++ {
				if !it.subAx[pa] {
					continue
				}
				sa := it.sax(pa)
				m0, m1 := e.ml+e.bl+e.pl, e.mr+e.br+e.pr
				if pa == gRow {
					m0, m1 = e.mt+e.bt+e.pt, e.mb+e.bb+e.pb
				}
				// The extras are kept in the order of the root's axis: the
				// parent's own axis may run against its frame (a right-to-left
				// inline axis) or against the root's.
				if pa == gCol && g.rtl != g.reversed(pa) || pa == gRow && g.reversed(pa) {
					m0, m1 = m1, m0
				}
				local := axisForward(g.st.WritingMode, g.st.Direction, pa) != axisForward(it.st.WritingMode, it.st.Direction, sa)
				ln := &subLink{root: g.rootOf(pa), ra: g.rootAxOf(pa), pa: pa, span: it.span[pa], rev: g.reversed(pa) != local, mbp0: m0, mbp1: m1, parent: g, q: it.pos[pa] - g.ax[pa].offset, relRev: local, noNames: g.lanes != nil && g.lanes.a == pa && !it.def[pa]}
				if rs, re, skip, ok := g.rootSpan(pa, it.pos[pa], it.span[pa]); ok {
					ln.off, ln.valid = rs, re-rs
					// Against its parent the subgrid's first tracks are the ones
					// at the parent's far end, so nothing leading is cut off.
					if !local {
						ln.i0 = skip
					}
				}
				sr.link[sa] = ln
			}
			if own[gCol] {
				sr.setup(availInfo{}, availInfo{})
			} else if it.orth {
				// The rows of an orthogonal subgrid take part in the sizing of
				// its parent's columns before its own columns are known: they
				// are laid out for the room of the initial containing block
				// until then.
				sr.setup(availFor(true, g.c.frameRoom(), 0, math.Inf(1)), availInfo{})
			}
		})
	}
}

// lateSetups sets up the subgrids that only share rows now that the column
// sizes are known: their own columns are sized for the width the item takes.
func (g *gridRun) lateSetups() {
	for _, it := range g.items {
		if !it.late || it.sub == nil {
			continue
		}
		it.late = false
		if !g.measureAllowed() {
			it.subAx, it.sub = [2]bool{}, nil
			continue
		}
		aw := g.areaSize(it, gCol)
		out := g.layoutItemPlain(it, aw)
		e := resolveEdges(it.st, aw)
		// The width of the columns is the box's inline size, which is its
		// height when its writing mode runs the other way.
		cw := math.Max(0, out.frag.W-e.bpH())
		if it.orth {
			cw = math.Max(0, out.frag.H-e.bpV())
		}
		g.inSub(it, func() {
			sr := it.sub
			if it.orth {
				// Set up again for the width the columns really have; the
				// parent's columns are already positioned.
				old := sr
				sr = g.c.newGridRun(it.box)
				sr.nest, sr.in, sr.link = old.nest, old.in, old.link
				it.sub = sr
			}
			sr.colsPending = false
			sr.colW = cw
			sr.setup(availFor(true, cw, 0, math.Inf(1)), availInfo{})
			sr.sizeColumns(cw, true, sizeDefinite)
			sr.positionAxis(gCol, cw, true)
			sr.afterCols()
			if it.orth {
				sr.imposeFrom(gRow)
				sr.imposeSubs(gRow)
			}
		})
	}
}

// layoutItemPlain lays an item out as an ordinary item, to learn the width
// it takes.
func (g *gridRun) layoutItemPlain(it *gItem, aw float64) blockOut {
	saved := it.subAx
	it.subAx = [2]bool{}
	defer func() { it.subAx = saved }()
	if g.c.sub != nil {
		delete(g.c.sub, it.box)
	}
	return g.layoutItem(it, aw, 0, false, false)
}

// afterCols runs once the column tracks of the run are positioned: the
// subgrids sharing them take their slice, and the ones that need the column
// sizes are set up.
func (g *gridRun) afterCols() {
	g.imposeSubs(gCol)
	g.lateSetups()
}

// colContribsAll computes the column contributions of the items, descending
// into subgrids that share the columns.
func (g *gridRun) colContribsAll() {
	for _, it := range g.items {
		if it.sub != nil && it.subAx[gCol] {
			done := g.withRowArea(it)
			g.inSub(it, func() { it.sub.contribsAll(it.sax(gCol)) })
			done()
			continue
		}
		g.colContribs(it)
	}
	g.applyColShims()
}

// applyColShims implements justify-self: baseline for boxes of the other
// writing mode (CSS Grid 2 section 6.6, CSS Box Alignment 3 section 9). Their
// text has a baseline along the container's inline axis, the central baseline
// of the first line of vertical text. The boxes of a column whose blocks stack
// the same way share a baseline; each gets a shim on the side its blocks start
// at that brings its baseline to the farthest one, which also widens its
// contribution to the column.  Boxes whose blocks stack leftward lie against the
// right side of the column, the others against the left.
func (g *gridRun) applyColShims() {
	if g.lanes != nil || g.st.WritingMode.Vertical() && g.st.WritingMode.flow() == flowSLR {
		return
	}
	type key struct{ col, dir int }
	groups := map[key][]*gItem{}
	var order []key
	for _, it := range g.items {
		it.cdir, it.cshim, it.cjoin = 0, 0, false
		if it.sub != nil || !g.c.isIsland(it.box) || g.itemAlign(it, gCol).Kind != AlignBaseline {
			continue
		}
		dir := 1
		if it.st.WritingMode.blocksLeftward() {
			dir = 2
		}
		b, ok := g.islandBase(it)
		if !ok {
			continue
		}
		k := key{it.pos[gCol], dir}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], it)
		it.cshim = b // the baseline offset until the group is known
		it.jbase = b
		it.cdir = dir
	}
	par := map[*gItem]bool{}
	// A box of the container's own writing mode has no text baseline along
	// its inline axis either; next to boxes whose blocks stack rightward it
	// takes its end margin edge as the baseline, so it joins their group
	// (observed behaviour: a row of such boxes lines up by their end edges).
	for _, k := range order {
		if k.dir != 1 {
			continue
		}
		for _, it := range g.items {
			if g.rtl || it.cdir != 0 || it.sub != nil || g.c.isIsland(it.box) ||
				it.st.WritingMode.Vertical() || g.st.WritingMode.Vertical() || it.pos[gCol] != k.col || it.span[gCol] != 1 ||
				g.itemAlign(it, gCol).Kind != AlignBaseline {
				continue
			}
			if e := edgeSetNoPercent(it.st); e.mlAuto || e.mrAuto {
				continue
			}
			it.cdir, it.cjoin = 1, true
			it.cshim = it.maxContent[gCol] - g.startMargin(it)
			par[it] = true
			groups[k] = append(groups[k], it)
		}
	}
	for _, k := range order {
		grp := groups[k]
		if len(grp) < 2 {
			// Alone, the box falls back to the side its blocks start at
			// (CSS Box Alignment 3 section 9.3).
			grp[0].cshim = 0
			continue
		}
		far := 0.0
		for _, it := range grp {
			if par[it] {
				// Its start margin lies before the baseline and takes no room.
				far = math.Max(far, it.cshim)
				continue
			}
			far = math.Max(far, it.cshim+g.startMargin(it))
		}
		for _, it := range grp {
			it.cshim = far - it.cshim - g.startMargin(it)
			it.minC[gCol] += it.cshim
			it.minContent[gCol] += it.cshim
			it.maxContent[gCol] += it.cshim
		}
	}
}

// settleJoinedBaselines places the groups that boxes of the container's own
// writing mode joined once those boxes have their widths: the track sizing
// worked from their max-content widths, but a box in a narrower track is
// only as wide as the track lets it be.
func (g *gridRun) settleJoinedBaselines() {
	if g.lanes != nil {
		return
	}
	far := map[int]float64{}
	for _, it := range g.items {
		if !it.cjoin || it.frag == nil {
			continue
		}
		far[it.pos[gCol]] = 0
	}
	if len(far) == 0 {
		return
	}
	for _, it := range g.items {
		if it.cdir != 1 || it.frag == nil || it.span[gCol] != 1 {
			continue
		}
		k := it.pos[gCol]
		if v, ok := far[k]; ok {
			if it.cjoin {
				v = math.Max(v, it.frag.W+edgeSetNoPercent(it.st).mr)
			} else {
				v = math.Max(v, it.jbase+g.startMargin(it))
			}
			far[k] = v
		}
	}
	for _, it := range g.items {
		if it.cdir != 1 || it.frag == nil || it.span[gCol] != 1 {
			continue
		}
		v, ok := far[it.pos[gCol]]
		if !ok {
			continue
		}
		x, _, _, _ := g.areaRect(it)
		if it.cjoin {
			it.frag.absX = x + v - it.frag.W - edgeSetNoPercent(it.st).mr
		} else {
			it.frag.absX = x + v - it.jbase
		}
	}
}

// settleIslandBaselines closes the gap that rounding a track up to a layout
// unit leaves between a group flush against the right side and the track's
// edge: the group is as wide as its widest member, which is what the track was
// sized to.
func (g *gridRun) settleIslandBaselines() {
	for _, it := range g.items {
		if it.cdir != 2 || it.frag == nil {
			continue
		}
		ext := 0.0
		for _, o := range g.items {
			if o.cdir == 2 && o.frag != nil && o.pos[gCol] == it.pos[gCol] && o.span[gCol] == 1 && it.span[gCol] == 1 {
				e := edgeSetNoPercent(o.st)
				ext = math.Max(ext, e.ml+o.frag.W+e.mr+o.cshim)
			}
		}
		x, _, aw, _ := g.areaRect(it)
		if d := aw - ext; d < 1.0/32 && (d >= 0 || g.lanes == nil && d > -1.0/32) {
			e := edgeSetNoPercent(it.st)
			it.frag.absX = x + ext - e.mr - it.cshim - it.frag.W
		}
	}
}

// alignLanesIslandBaselines is applyColShims for a grid lanes container, whose
// items only have their lanes once they are stacked: the boxes of the other
// writing mode that share a lane and a block direction line up by their
// baselines, within the lane.
func (g *gridRun) alignLanesIslandBaselines() {
	if g.lanes == nil || g.lanes.a != gCol || g.lanes.frev || g.lanes.trev || g.rtl || g.st.WritingMode.Vertical() {
		return
	}
	type key struct{ col, dir int }
	groups := map[key][]*gItem{}
	var order []key
	for _, it := range g.items {
		it.cdir, it.cshim, it.cjoin = 0, 0, false
		if it.frag == nil || it.sub != nil || !g.c.isIsland(it.box) || g.itemAlign(it, gCol).Kind != AlignBaseline {
			continue
		}
		dir := 1
		if it.st.WritingMode.blocksLeftward() {
			dir = 2
		}
		b, ok := g.islandBase(it)
		if !ok {
			continue
		}
		k := key{it.pos[gCol], dir}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], it)
		it.cshim, it.cdir = b, dir
	}
	// Boxes of the container's own writing mode in the lane take their end
	// margin edge as the baseline and join the group of rightward-stacking
	// boxes, as in a grid (see applyColShims).
	par := map[*gItem]bool{}
	for _, k := range order {
		if k.dir != 1 {
			continue
		}
		for _, it := range g.items {
			if it.frag == nil || it.cdir != 0 || it.sub != nil || g.c.isIsland(it.box) || it.st.WritingMode.Vertical() ||
				it.pos[gCol] != k.col || it.span[gCol] != 1 || g.itemAlign(it, gCol).Kind != AlignBaseline {
				continue
			}
			e := edgeSetNoPercent(it.st)
			if e.mlAuto || e.mrAuto {
				continue
			}
			it.cdir, it.cjoin = 1, true
			it.cshim = it.frag.W + e.mr
			par[it] = true
			groups[k] = append(groups[k], it)
		}
	}
	for _, k := range order {
		grp := groups[k]
		// A box alone in its lane has no shim and lies against the side its
		// blocks start at (CSS Box Alignment 3 section 9.3).
		far := 0.0
		for _, it := range grp {
			if par[it] {
				far = math.Max(far, it.cshim)
				continue
			}
			far = math.Max(far, it.cshim+g.startMargin(it))
		}
		for _, it := range grp {
			it.cshim = far - it.cshim - g.startMargin(it)
			lo, hi := laneExtent(g.ax[gCol].tracks, it.pos[gCol], it.span[gCol])
			x := unit64(lo)
			aw := unit64(hi) - x
			e := edgeSetNoPercent(it.st)
			if it.cdir == 2 {
				it.frag.absX = x + aw - e.mr - it.cshim - it.frag.W
			} else {
				it.frag.absX = x + e.ml + it.cshim
			}
		}
	}
}

// startMargin returns the margin at the side the blocks of an item of the
// other writing mode start at.
func (g *gridRun) startMargin(it *gItem) float64 {
	e := edgeSetNoPercent(it.st)
	if it.cdir == 2 {
		return e.mr
	}
	return e.ml
}

// islandBase measures an item of the other writing mode and returns where its
// first baseline lies from the side its blocks start at.
func (g *gridRun) islandBase(it *gItem) (float64, bool) {
	c := g.c
	if room, ok := g.rowRoom(it); ok {
		c.islandRoom, c.hasIslandRoom = room, true
		defer func() { c.hasIslandRoom = false }()
	}
	_, b, ok := c.islandMeasure(it.box)
	return b, ok
}

// contribsAll computes the contributions of the items in an axis.
func (g *gridRun) contribsAll(a int) {
	if a == gCol {
		g.colContribsAll()
	} else {
		g.rowContribsAll()
	}
}

// resolveLinks works out the edge extras of every subgrid below the run in
// an axis. es and ee are the extras at the run's own edges, gapUsed its gap
// and rootGap the gap of the grid that owns the tracks.
func (g *gridRun) resolveLinks(a int, es, ee, gapUsed, rootGap, basis float64, def bool) {
	if g.nest >= maxSubgridNest {
		return
	}
	gapX := (gapUsed - rootGap) / 2
	n := len(g.ax[a].tracks)
	for _, it := range g.items {
		if it.sub == nil || !it.subAx[a] {
			continue
		}
		sa := it.sax(a)
		l := it.sub.link[sa]
		j0 := it.pos[a] - g.ax[a].offset
		j1 := j0 + it.span[a]
		// es and ee are extras at the root's low and high edges (left and
		// right, top and bottom). The item touches the low edge at the run's
		// first track, or at its last when the run runs against the root.
		lowTouch, highTouch := j0 <= 0, j1 >= n
		if g.reversed(a) {
			lowTouch, highTouch = highTouch, lowTouch
		}
		sx, ex := gapX, gapX
		if lowTouch {
			sx = es
		}
		if highTouch {
			ex = ee
		}
		l.es, l.ee = sx+l.mbp0, ex+l.mbp1
		gl := it.st.Grid.ColumnGap
		if sa == gRow {
			gl = it.st.Grid.RowGap
		}
		l.gap = gapUsed
		if gl.Kind != LengthAuto && gl.Kind != LengthNone {
			l.gap = gridGapPx(gl, basis, def)
		}
		l.gapX = (l.gap - rootGap) / 2
		it.sub.resolveLinks(sa, l.es, l.ee, l.gap, rootGap, basis, def)
	}
}

// collectSizes lists the items that size the tracks of an axis: the run's own
// items and, for subgrids sharing the axis, their items with the edge extras
// added.
func (g *gridRun) collectSizes(a int, out *[]sizeItem) {
	l := g.link[a]
	for _, it := range g.items {
		s, e, _, ok := g.rootSpan(a, it.pos[a], it.span[a])
		if !ok {
			// CSS Grid 2 section 9: a subgrid has only the tracks it spans.
			// An item placed in an implicit track before or after them
			// shares no parent track, so it adds nothing to the parent's
			// sizes; one that straddles an edge counts for the part inside.
			if it.sub != nil && it.subAx[a] {
				it.sub.collectSizes(it.sax(a), out)
			}
			continue
		}
		if it.sub != nil && it.subAx[a] {
			// The edges of a subgrid take their extra space from the tracks
			// at the edges, whether or not an item lies in them.
			sl := it.sub.link[it.sax(a)]
			if e-s == 1 {
				x := sl.es + sl.ee
				*out = append(*out, sizeItem{s: s, e: e, minC: x, minContent: x, maxContent: x})
			} else {
				if sl.es > 0 {
					*out = append(*out, sizeItem{s: s, e: s + 1, minC: sl.es, minContent: sl.es, maxContent: sl.es})
				}
				if sl.ee > 0 {
					*out = append(*out, sizeItem{s: e - 1, e: e, minC: sl.ee, minContent: sl.ee, maxContent: sl.ee})
				}
			}
			it.sub.collectSizes(it.sax(a), out)
			continue
		}
		x := 0.0
		if l != nil {
			if s == l.off {
				x += l.es
			} else {
				x += l.gapX
			}
			if e == l.off+l.valid {
				x += l.ee
			} else {
				x += l.gapX
			}
		}
		*out = append(*out, sizeItem{s: s, e: e, autoMin: it.autoMin[a], extra: it.extra[a], hasExtra: true, minC: it.minC[a] + x, minContent: it.minContent[a] + x, maxContent: it.maxContent[a] + x})
	}
}

// imposeSubs hands the positioned tracks of an axis down to the subgrids
// that share them.
func (g *gridRun) imposeSubs(a int) {
	if g.nest >= maxSubgridNest {
		return
	}
	for _, it := range g.items {
		if it.sub == nil || !it.subAx[a] {
			continue
		}
		sa := it.sax(a)
		it.sub.imposeFrom(sa)
		it.sub.imposeSubs(sa)
		if sa == gCol {
			g.inSub(it, it.sub.lateSetups)
		}
	}
}

// imposeFrom fills the run's tracks in an axis from the root's positioned
// tracks: each spans the root track less the edge extras, and positions are
// measured from the subgrid's content edge.
func (g *gridRun) imposeFrom(a int) {
	l := g.link[a]
	if l == nil {
		return
	}
	T := l.root.ax[l.ra].tracks
	ax := &g.ax[a]
	// The content edges in the root's coordinates; positions count from the
	// subgrid's own start edge, which is the root's end when it runs against
	// it.
	x0, x1 := 0.0, 0.0
	if l.valid > 0 && l.off >= 0 && l.off+l.valid <= len(T) {
		x0 = T[l.off].pos + l.es
		x1 = T[l.off+l.valid-1].pos + T[l.off+l.valid-1].size - l.ee
	}
	ax.gap = l.gap
	// The last line, where the tracks past the parent's sit; it can lie before
	// the start of the last track when the edge extras exceed that track.
	ax.endLine, ax.hasEndLine = x1-x0, true
	for j := range ax.tracks {
		t := &ax.tracks[j]
		i := j - ax.offset
		k := i - l.i0
		if k < 0 || k >= l.valid || l.off < 0 || l.off+l.valid > len(T) {
			t.base, t.size = 0, 0
			if k >= l.valid {
				t.pos = x1 - x0
			}
			continue
		}
		ri := k
		if l.rev {
			ri = l.valid - 1 - k
		}
		rt := &T[l.off+ri]
		start, end := rt.pos, rt.pos+rt.size
		if ri == 0 {
			start += l.es
		} else {
			start += l.gapX
		}
		if ri == l.valid-1 {
			end -= l.ee
		} else {
			end -= l.gapX
		}
		size := math.Max(0, end-start)
		pos := start - x0
		if l.rev {
			pos = x1 - end
		}
		t.base, t.size, t.pos, t.collapsed = size, size, pos, rt.collapsed
	}
	g.ready[a] = true
}

// subData returns the tracks to impose on an item that is a subgrid, for the
// axes whose tracks are known.
func (g *gridRun) subData(it *gItem) *[2]subAxis {
	if it.sub == nil {
		return nil
	}
	var d [2]subAxis
	any := false
	for a := 0; a < 2; a++ {
		if !it.subAx[it.sax(a)] || !it.sub.ready[a] {
			continue
		}
		ax := &it.sub.ax[a]
		sizes := make([]float64, 0, len(ax.tracks))
		pos := make([]float64, 0, len(ax.tracks))
		for j := range ax.tracks {
			if j < ax.offset {
				continue
			}
			sizes = append(sizes, ax.tracks[j].size)
			pos = append(pos, ax.tracks[j].pos)
		}
		d[a] = subAxis{on: true, sizes: sizes, pos: pos, gap: ax.gap, endLine: ax.endLine, hasEndLine: ax.hasEndLine, names: ax.names}
		any = true
	}
	if !any {
		return nil
	}
	return &d
}

// subSig hashes the tracks imposed on a box, for the layout cache key.
func (c *layoutCtx) subSig(b *Box) uint64 {
	d := c.sub[b]
	if d == nil {
		return 0
	}
	h := uint64(14695981039346656037)
	mix := func(v float64) {
		h ^= math.Float64bits(v)
		h *= 1099511628211
	}
	for a := range d {
		if !d[a].on {
			mix(-1)
			continue
		}
		mix(d[a].gap)
		for i := range d[a].sizes {
			mix(d[a].sizes[i])
			mix(d[a].pos[i])
		}
	}
	return h | 1
}

// inheritNames gives the lines of an imposed axis the names of the parent's
// lines they coincide with, besides the ones the subgrid declares (CSS Grid 2
// section 9).
func (g *gridRun) inheritNames(a int) {
	ax := &g.ax[a]
	if f := g.fixed[a]; f != nil {
		for n, lines := range f.names {
			for _, l := range lines {
				ax.addName(n, l)
			}
		}
		return
	}
	l := g.link[a]
	if l == nil || l.parent == nil || l.noNames {
		return
	}
	for n, lines := range l.parent.ax[l.pa].names {
		for _, pl := range lines {
			i := pl - 1 - l.q // the subgrid's line index, from 0
			if i < 0 || i > l.span {
				continue
			}
			if l.relRev {
				i = l.span - i
			}
			ax.addName(n, i+1)
		}
	}
}

// addName adds a line number to a name, keeping the numbers sorted and
// unique.
func (ax *gridAxis) addName(name string, line int) {
	l := ax.names[name]
	i := 0
	for i < len(l) && l[i] < line {
		i++
	}
	if i < len(l) && l[i] == line {
		return
	}
	l = append(l, 0)
	copy(l[i+1:], l[i:])
	l[i] = line
	ax.names[name] = l
}

// frameRoom is the room the initial containing block gives along the inline
// axis of the frame the layout is in.
func (c *layoutCtx) frameRoom() float64 {
	if c.frame.Vertical() {
		return c.vh
	}
	return c.vw
}

// pendingSub returns the tracks to impose on a subgrid that is measured
// before its parent has sized the tracks it shares: as many as it spans, so
// that its items are placed as they will be. Those of an orthogonal subgrid
// are as long as the initial containing block, so that its items take the
// room they would have on their own; the others have no size yet.
func (g *gridRun) pendingSub(it *gItem) *[2]subAxis {
	if it.sub == nil {
		return nil
	}
	d := g.subData(it)
	if d == nil {
		d = new([2]subAxis)
	}
	any := false
	for sa := 0; sa < 2; sa++ {
		if !it.subAx[it.sax(sa)] || d[sa].on {
			continue
		}
		ax := &it.sub.ax[sa]
		n := min(it.span[it.sax(sa)], maxGridTracks)
		room := 0.0
		if it.orth {
			room = g.c.frameRoom()
		}
		sizes := make([]float64, n)
		pos := make([]float64, n)
		for i := range sizes {
			sizes[i], pos[i] = room, float64(i)*room
		}
		gap := 0.0
		if rs, base, ok := g.definiteRows(); ok && !it.orth && sa == gRow {
			// Rows the parent already knows are the room the subgrid's own
			// items measure against.
			gap = g.rowGap()
			end := 0.0
			for i := range sizes {
				j := it.pos[gRow] + i - base
				if j < 0 || j >= len(rs) {
					continue
				}
				sizes[i], pos[i] = rs[j], end
				end += rs[j] + gap
			}
			room = end - gap
			d[sa] = subAxis{on: true, sizes: sizes, pos: pos, gap: gap, endLine: room, hasEndLine: true, names: ax.names}
			any = true
			continue
		}
		d[sa] = subAxis{on: true, sizes: sizes, pos: pos, endLine: float64(n) * room, hasEndLine: true, names: ax.names}
		any = true
	}
	if !any {
		return nil
	}
	return d
}

// rowRoom returns the size of the rows an item lies in when they are known
// before the columns are sized: a box of the other writing mode measures its
// column contribution against it, since its inline axis runs along the rows
// (CSS Grid 2 section 9, standalone axis; CSS Writing Modes 4 section 7.3.1).
func (g *gridRun) rowRoom(it *gItem) (float64, bool) {
	if it.pos[gRow] < 0 || it.span[gRow] < 1 {
		return 0, false
	}
	if g.rowsDone && g.link[gRow] == nil {
		return g.areaSize(it, gRow), true
	}
	if l := g.link[gRow]; l != nil {
		// A subgrid being measured inside the grid that owns its rows.
		if l.ra != gRow || l.relRev || l.root == nil {
			return 0, false
		}
		rs, base, ok := l.root.definiteRows()
		if !ok {
			return 0, false
		}
		t0 := it.pos[gRow] - g.ax[gRow].offset - l.i0
		t1 := t0 + it.span[gRow]
		if t0 < 0 || t1 > l.valid {
			return 0, false
		}
		j0, j1 := l.off+t0-base, l.off+t1-base
		if j0 < 0 || j1 > len(rs) {
			return 0, false
		}
		sum := 0.0
		for _, v := range rs[j0:j1] {
			sum += v
		}
		return sum + float64(float64(j1-j0-1)*l.root.rowGap()), true
	}
	sizes, base, ok := g.definiteRows()
	if !ok {
		return 0, false
	}
	j0, j1 := it.pos[gRow]-base, it.pos[gRow]+it.span[gRow]-base
	if j0 < 0 || j1 > len(sizes) {
		return 0, false
	}
	sum := 0.0
	for _, v := range sizes[j0:j1] {
		sum += v
	}
	return sum + float64(float64(j1-j0-1)*g.rowGap()), true
}

// rowGap is the gap between the rows of the run, as the run itself or its
// parent resolves it.
func (g *gridRun) rowGap() float64 {
	if d := g.fixed[gRow]; d != nil {
		return d.gap
	}
	return g.ax[gRow].gap
}

// definiteRows returns the sizes of the row tracks of a run, the first being
// track base, when they are known before the columns are sized: the tracks a
// parent gives a subgrid, or fixed lengths and flexible tracks in a container
// with a definite height.
func (g *gridRun) definiteRows() (sizes []float64, base int, ok bool) {
	tr := g.ax[gRow].tracks
	if d := g.fixed[gRow]; d != nil {
		if !d.on {
			return nil, 0, false
		}
		return d.sizes, g.ax[gRow].offset, true
	}
	if g.link[gRow] != nil {
		return nil, 0, false
	}
	hl := g.st.Height
	e := edgeSetNoPercent(g.st)
	var h float64
	if ah, has := g.c.rowArea[g.b]; has && hl.Kind == LengthAuto {
		h = math.Max(0, ah-e.bpV())
	} else if hl.Kind != LengthPx && !(hl.Kind == LengthCalc && !hl.HasPercent()) {
		// Without a definite height only tracks of fixed length are known.
		if hl.Kind != LengthAuto || !g.fixedRows() {
			return nil, 0, false
		}
	} else {
		h = contentFromSpecified(hl.Resolve(0), g.st, e.bpV())
	}
	fixed, frs := 0.0, 0.0
	n := 0
	onlyAuto := len(tr) == 1 && (hl.Kind == LengthPx || hl.Kind == LengthCalc && !hl.HasPercent()) &&
		(g.st.Flex.AlignContent.Kind == AlignNormal || g.st.Flex.AlignContent.Kind == AlignStretch)
	for i := range tr {
		t := &tr[i]
		if t.collapsed {
			continue
		}
		n++
		switch {
		case t.minK == kFixed && t.maxK == kFixed && t.minPx == t.maxPx:
			fixed += t.maxPx
		case t.maxK == kFlex && t.minK != kFlex:
			frs += t.fr
		case onlyAuto && t.minK == kAuto && t.maxK == kAuto:
			// The one automatic row of a container with a height the style
			// sheet fixes stretches to fill it (CSS Box Alignment 3, align-content:
			// normal behaves as stretch in grid).
			frs++
		default:
			return nil, 0, false
		}
	}
	fixed += float64(float64(max(n-1, 0)) * g.ax[gRow].gap)
	per := 0.0
	if frs > 0 {
		per = math.Max(0, h-fixed) / math.Max(1, frs)
	}
	sizes = make([]float64, len(tr))
	for i := range tr {
		t := &tr[i]
		switch {
		case t.collapsed:
		case t.maxK == kFlex:
			sizes[i] = t.fr * per
		default:
			sizes[i] = t.maxPx
		}
	}
	return sizes, 0, true
}

// fixedRows reports whether every row track has a fixed length, so that the
// rows have their sizes whatever the height of the container is.
func (g *gridRun) fixedRows() bool {
	if len(g.ax[gRow].tracks) == 0 || g.link[gCol] == nil && g.lanes != nil {
		// Only a subgrid has its rows measured ahead of the columns it
		// shares with its parent.
		return false
	}
	for i := range g.ax[gRow].tracks {
		t := &g.ax[gRow].tracks[i]
		if !t.collapsed && !(t.minK == kFixed && t.maxK == kFixed && t.minPx == t.maxPx) {
			return false
		}
	}
	return true
}

// withRowArea tells a grid item that stretches into rows of a known size
// what height that gives it, which its own rows may divide, and returns the
// function that takes it back.
func (g *gridRun) withRowArea(it *gItem) func() {
	b := it.box
	if b.Kind != BoxBlock || !it.st.IsGridContainer() || it.st.Height.Kind != LengthAuto {
		return func() {}
	}
	e := edgeSetNoPercent(it.st)
	if !g.stretches(it, gRow, &e) {
		return func() {}
	}
	room, ok := g.rowRoom(it)
	if !ok {
		return func() {}
	}
	c := g.c
	if c.rowArea == nil {
		c.rowArea = map[*Box]float64{}
	}
	c.rowArea[b] = math.Max(0, room-e.mt-e.mb)
	return func() { delete(c.rowArea, b) }
}
