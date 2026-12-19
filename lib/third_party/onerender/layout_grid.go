package onerender

import (
	"math"
)

// gridIn is what a grid container gets from the block layout around it.
type gridIn struct {
	contentW float64
	// hDef is true when the content height is definite; h is then the
	// height after min-height and max-height.
	hDef       bool
	h          float64
	minH, maxH float64
	dir        Direction
}

// gridOut is the laid-out content of a grid container: item fragments in
// content-box coordinates (absX, absY), the content height, and the
// absolutely positioned children with their grid areas.
type gridOut struct {
	kids        []*Fragment
	height      float64
	hasBase     bool
	first, last float64
	// inl is the baseline an inline-level grid lanes container sits on in
	// its line, when it has one (see lanesBaselines).
	inl    float64
	hasInl bool
	abs    []gridAbs
}

// gridAbs is an absolutely positioned child of a grid container: its grid
// area when the container is its containing block (CSS Grid 2 section 9)
// and its alignment inside the static-position rectangle.
type gridAbs struct {
	box    *Box
	area   gridAbsArea
	sx, sy Alignment
	// xStartIsEnd and yStartIsEnd are set once the alignments are mapped to
	// the physical axes of a container in a vertical writing mode: whether
	// the start of the axis is its high end (right or bottom).
	xStartIsEnd, yStartIsEnd bool
	// flow marks the alignments of a box in a block container: only an axis
	// whose alignment is not the default moves the box off its flow position.
	flow bool
	// yDone says the block-axis alignment was applied to the static position
	// already, where a multi-column container moved the box into a column.
	yDone bool
	// xDone is yDone for the inline axis.
	xDone bool
}

// sizesToContent reports whether the alignment keeps an auto-sized box that
// has both insets set from stretching: anything but normal and stretch does.
func (a Alignment) sizesToContent() bool {
	switch a.Kind {
	case AlignAuto, AlignNormal, AlignStretch:
		return false
	}
	return true
}

// activeStatic reports whether the alignment moves a statically positioned
// box of a block container away from its flow position: the default,
// stretch and start keep it there (CSS Box Alignment 3 section 6).
func (a Alignment) activeStatic() bool {
	switch a.Kind {
	case AlignAuto, AlignNormal, AlignStretch, AlignStart, AlignFlowStart:
		return false
	}
	return true
}

// gridAbsArea gives the edges of an area in content-box coordinates; an edge
// that is not set is the padding edge of the container.
type gridAbsArea struct {
	set            bool
	hasX0, hasX1   bool
	hasY0, hasY1   bool
	x0, x1, y0, y1 float64
}

// gridRun is one grid container being laid out.
type gridRun struct {
	c     *layoutCtx
	b     *Box
	st    *Style
	ax    [2]gridAxis
	items []*gItem
	abs   []*Box
	rtl   bool
	in    gridIn
	colW  float64
	// A run is imposed in an axis when a parent grid gives it the tracks:
	// link while it is only measuring (a subgrid inside the grid being
	// sized), fixed when the subgrid itself is laid out. nest counts the
	// subgrids above it.
	link  [2]*subLink
	fixed [2]*subAxis
	ready [2]bool
	nest  int
	// colsPending is set on the run of an orthogonal subgrid whose columns
	// are not its parent's: their size is not known before the parent's rows
	// are.
	colsPending bool
	// lanes is set for a grid lanes container (CSS Grid 3).
	lanes *lanesRun
	// rowsDone is set once the rows have their final sizes, which the
	// columns are then sized against again (CSS Grid 2 section 12.7 step 2).
	rowsDone bool
}

func (c *layoutCtx) newGridRun(b *Box) *gridRun {
	g := &gridRun{c: c, b: b, st: b.Style, rtl: b.Style.Direction == DirectionRTL, lanes: lanesFor(b.Style)}
	n := 0
	// A fieldset's rendered legend sits in its border, not in the grid.
	var legend *Box
	if b.Node != NoNode && c.p.tree.Tag(b.Node) == "fieldset" {
		legend = renderedLegend(b, c.p.tree)
	}
	for _, ch := range b.Children {
		if ch.Style.Display == DisplayNone || ch == legend {
			continue
		}
		if ch.OutOfFlow {
			g.abs = append(g.abs, ch)
			continue
		}
		g.items = append(g.items, &gItem{box: ch, st: ch.Style, order: ch.Style.Grid.Order, idx: n})
		n++
	}
	sortItemsByOrder(g.items)
	return g
}

// setup expands the templates, places the items and builds the tracks.
func (g *gridRun) setup(cols, rows availInfo) {
	if g.lanes != nil {
		g.setupLanes(cols, rows)
		return
	}
	gs := &g.st.Grid
	g.ax[gCol].auto, g.ax[gRow].auto = gs.AutoColumns, gs.AutoRows
	g.ax[gCol].gapL, g.ax[gRow].gapL = gs.ColumnGap, gs.RowGap
	if g.imposed(gCol) {
		g.ax[gCol].expandSub(&gs.Columns, g.spanOf(gCol))
		g.inheritNames(gCol)
	} else {
		g.ax[gCol].expandTemplate(&gs.Columns, gs.Areas.Cols, cols)
	}
	if g.imposed(gRow) {
		g.ax[gRow].expandSub(&gs.Rows, g.spanOf(gRow))
		g.inheritNames(gRow)
	} else {
		g.ax[gRow].expandTemplate(&gs.Rows, gs.Areas.Rows, rows)
	}
	for _, a := range gs.Areas.Areas {
		// A subgrid names its lines by its areas too; an area reaching past
		// the subgrid ends at its last line (CSS Grid 2 section 2, as browsers
		// do).
		if !g.imposed(gRow) {
			addAreaName(&g.ax[gRow], a.Name, a.Row0+1, a.Row1+1)
		} else {
			addAreaNameWithin(&g.ax[gRow], a.Name, a.Row0+1, a.Row1+1)
		}
		if !g.imposed(gCol) {
			addAreaName(&g.ax[gCol], a.Name, a.Col0+1, a.Col1+1)
		} else {
			addAreaNameWithin(&g.ax[gCol], a.Name, a.Col0+1, a.Col1+1)
		}
	}
	g.placeItems(g.items)
	g.buildTracks(g.items)
	g.applyFixed()
	g.setupSubs()
}

// addAreaNameWithin names the lines of an area in an imposed axis, cutting
// the area at the last line of the subgrid.
func addAreaNameWithin(ax *gridAxis, name string, start, end int) {
	last := ax.explicit + 1
	if start > last {
		return
	}
	if end > last {
		addAreaName(ax, name, start, last)
		return
	}
	addAreaName(ax, name, start, end)
}

func addAreaName(ax *gridAxis, name string, start, end int) {
	add := func(n string, line int) {
		l := ax.names[n]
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
		ax.names[n] = l
	}
	add(name+"-start", start)
	if end > 0 {
		add(name+"-end", end)
	}
}

// itemAlign resolves the alignment of an item along an axis: auto takes the
// container's items value.
func (g *gridRun) itemAlign(it *gItem, a int) Alignment { return g.itemAlignOf(it.st, a) }

func (g *gridRun) itemAlignOf(st *Style, a int) Alignment {
	self := st.Grid.AlignSelf
	items := g.st.Grid.AlignItems
	if a == gCol {
		self, items = st.Grid.JustifySelf, g.st.Grid.JustifyItems
	}
	if self.Kind == AlignAuto {
		return items
	}
	return self
}

// stretches reports whether normal or stretch alignment makes the item fill
// its area in an axis: the size must be auto, no auto margin may take the
// space, and normal alignment does not stretch replaced boxes or boxes with
// a preferred aspect ratio (CSS Grid 2 section 6.2).
func (g *gridRun) stretches(it *gItem, a int, e *edgeSet) bool {
	st := it.st
	if g.lanes != nil && a == g.lanes.s && !g.lanes.stretch {
		// Items take their own size in the stacking axis, and only stretch
		// into the gap after them (CSS Grid 3 section 6.4).
		return false
	}
	al := g.itemAlign(it, a)
	if it.subAx[a] {
		// A subgrid fills its area in the axis it shares.
		al = Alignment{Kind: AlignStretch}
	}
	size := st.Width
	autoM := e.mlAuto || e.mrAuto
	if a == gRow {
		size = st.Height
		autoM = e.mtAuto || e.mbAuto
	}
	if it.subAx[a] {
		// A subgrid is always stretched in the axes it shares; its size
		// properties do not apply there (CSS Grid 2 section 9).
		size = Length{}
	}
	if it.box.Kind == BoxReplaced && it.box.Node != NoNode && g.c.p.tree.nodes[it.box.Node].tag == "canvas" {
		// The size attributes of a canvas are its natural size, not a CSS
		// size that would stop the item from stretching.
		w, h := g.c.p.replacedSpecified(it.box, false)
		if a == gCol {
			size = w
		} else {
			size = h
		}
	}
	if autoM || size.Kind != LengthAuto && size.Kind != LengthStretch {
		return false
	}
	switch al.Kind {
	case AlignStretch:
		return true
	case AlignNormal:
		// A box with a preferred aspect ratio stays as high as its width
		// makes it (CSS Grid 2 section 6.2).
		// Browsers treat form controls as non-replaced here.
		return (it.box.Kind != BoxReplaced || it.box.control) && (a == gCol || st.AspectRatio == 0)
	}
	return false
}

// stretchesLater is stretches for an item of a grid lanes container that is
// stretched along the stacking axis only after the stacking pass: it asks
// as if that stretch had already been applied.
func (g *gridRun) stretchesLater(it *gItem, a int, e *edgeSet) bool {
	if g.lanes != nil && !g.lanes.stretch {
		g.lanes.stretch = true
		defer func() { g.lanes.stretch = false }()
	}
	return g.stretches(it, a, e)
}

func gridScrollContainer(st *Style, a int) bool {
	o := st.OverflowX
	if a == gRow {
		o = st.OverflowY
	}
	return o != OverflowVisible && o != OverflowClip
}

// colContribs computes the size contributions of an item in the column axis.
func (g *gridRun) colContribs(it *gItem) {
	c := g.c
	st := it.st
	b := it.box
	e := edgeSetNoPercent(st)
	tm := g.trimEdges(it, &e)
	if d := g.pendingSub(it); d != nil {
		// The tracks an orthogonal subgrid will share are not sized yet, but
		// their number places its items.
		if c.sub == nil {
			c.sub = map[*Box]*[2]subAxis{}
		}
		c.sub[b] = d
		defer delete(c.sub, b)
	}
	if room, ok := g.rowRoom(it); ok {
		if c.isIsland(b) {
			c.islandRoom, c.hasIslandRoom = room, true
			defer func() { c.hasIslandRoom = false }()
		}
		if g.lanes == nil && g.basisApplies(it) {
			// Rows of known size give the item's percentage heights a basis
			// while the columns are sized: the area the item lies in (observed
			// in browsers). What was measured against it is not kept with the
			// boxes, since the next layout may find other rows.
			pb, ph := c.basisBox, c.basisH
			c.basisBox, c.basisH = b, room
			b.intr.valid = false
			b.dropIntrinsicBelow()
			defer func() {
				c.basisBox, c.basisH = pb, ph
				b.intr.valid = false
				b.dropIntrinsicBelow()
			}()
		}
	}
	defer g.withRowArea(it)()
	mn, mx := c.contribution(b)
	if tm != 0 {
		mn, mx = math.Max(0, mn-tm), math.Max(0, mx-tm)
	}
	bp := e.bpH()
	mm := e.ml + e.mr
	if sw, sh := c.p.replacedSpecified(b, c.frame.Vertical()); b.Kind == BoxReplaced && !b.control && sh.Kind == LengthAuto && sw.Kind == LengthAuto && g.itemAlign(it, gRow).Kind == AlignStretch && g.stretches(it, gRow, &e) {
		// A replaced box stretched into rows of known size takes its width
		// from that height through its ratio (CSS Grid 2 section 6.2;
		// observed in browsers).
		ratio := c.replacedInfo(b).ratio
		if st.AspectRatio > 0 && (ratio == 0 || !st.AspectAuto) {
			ratio = st.AspectRatio
		}
		if room, ok := g.rowRoom(it); ok && ratio > 0 && g.lanes == nil {
			w := float64(math.Max(0, room-e.mt-e.mb-e.bpV()) * ratio)
			mn, mx = w+bp+mm, w+bp+mm
		}
	}
	minC := mn
	if st.Width.Kind == LengthAuto || st.Width.Kind == LengthStretch || st.Width.HasPercent() {
		var used float64
		switch {
		case gridScrollContainer(st, gCol):
			used = 0
		case st.MinWidth.Kind == LengthAuto:
			cmin, _ := c.intrinsicBox(b)
			used = cmin
			if v, ok := c.limitSize(st.MaxWidth, 0, false, st, bp, b, true); ok {
				used = math.Min(used, v)
			}
		default:
			if v, ok := c.limitSize(st.MinWidth, 0, false, st, bp, b, false); ok {
				used = v
			}
		}
		minC = math.Min(used+bp+mm, mn)
	}
	// Layout units are 1/64 px and text widths round up to one, so a track
	// sized to its item always leaves room for the text that sized it.
	round := ceil64
	if _, ok := c.specifiedSize(st.Width, 0, false); ok && st.Width.Kind != LengthStretch {
		// A length given in the style is not text that was measured, so
		// there is no sliver to round up for.
		round = func(v float64) float64 { return v }
	}
	it.minC[gCol], it.minContent[gCol], it.maxContent[gCol] = round(minC), round(mn), round(mx)
	it.extra[gCol] = bp + mm
	it.autoMin[gCol] = st.MinWidth.Kind == LengthAuto && !gridScrollContainer(st, gCol) && (st.Width.Kind == LengthAuto || st.Width.Kind == LengthStretch || st.Width.HasPercent())
}

// areaSize returns the size of the area the item spans in an axis using the
// sizes the tracks have now.
func (g *gridRun) areaSize(it *gItem, a int) float64 {
	tr := g.ax[a].tracks
	if g.imposed(a) && it.pos[a]+it.span[a] <= len(tr) && it.span[a] > 0 {
		// Imposed tracks carry their own positions, gaps included.
		last := &tr[it.pos[a]+it.span[a]-1]
		return last.pos + last.size - tr[it.pos[a]].pos
	}
	n := 0
	sum := 0.0
	for i := it.pos[a]; i < it.pos[a]+it.span[a] && i < len(tr); i++ {
		if tr[i].collapsed {
			continue
		}
		sum += tr[i].base
		n++
	}
	if n > 1 {
		sum += float64(float64(n-1) * g.ax[a].gap)
	}
	return sum
}

// layoutItem lays an item out in an area of width aw and height ah. ahDef
// says whether the height is definite (percentage heights of the item resolve
// against it); final makes a stretching item fill the height.
func (g *gridRun) layoutItem(it *gItem, aw, ah float64, ahDef, final bool) blockOut {
	st := it.st
	if it.subAx[gCol] || it.subAx[gRow] {
		// The size properties of a subgrid do not apply in the axes it
		// shares (CSS Grid 2 section 9): lay it out with them cleared.
		cp := *it.box.Style
		if it.subAx[gCol] {
			cp.Width, cp.MinWidth, cp.MaxWidth = Length{}, Length{}, Length{Kind: LengthNone}
		}
		if it.subAx[gRow] {
			cp.Height, cp.MinHeight, cp.MaxHeight = Length{}, Length{}, Length{Kind: LengthNone}
		}
		orig := it.box.Style
		it.box.Style = &cp
		defer func() { it.box.Style = orig }()
		if ph := it.box.phys; ph != nil {
			// A box of another frame is laid out from its physical style, so
			// the cleared axes are named in physical terms there.
			pc := *ph
			vert := g.c.frame.Vertical()
			if it.subAx[gCol] && !vert || it.subAx[gRow] && vert {
				pc.Width, pc.MinWidth, pc.MaxWidth = Length{}, Length{}, Length{Kind: LengthNone}
			}
			if it.subAx[gCol] && vert || it.subAx[gRow] && !vert {
				pc.Height, pc.MinHeight, pc.MaxHeight = Length{}, Length{}, Length{Kind: LengthNone}
			}
			it.box.phys = &pc
			defer func() { it.box.phys = ph }()
		}
	}
	if it.cpad != 0 {
		// Content aligned by a baseline gets the shim as padding on the side
		// the baseline lies towards.
		cp := *it.box.Style
		e0 := g.edgesFor(it, aw)
		if it.cbase == 2 {
			cp.Padding[EdgeBottom] = PxLength(e0.pb + it.cpad)
		} else {
			cp.Padding[EdgeTop] = PxLength(e0.pt + it.cpad)
		}
		orig, ost := it.box.Style, it.st
		it.box.Style, it.st = &cp, &cp
		st = &cp
		defer func() { it.box.Style, it.st = orig, ost }()
	}
	e := g.edgesFor(it, aw)
	if d := g.subData(it); d != nil {
		if g.c.sub == nil {
			g.c.sub = map[*Box]*[2]subAxis{}
		}
		g.c.sub[it.box] = d
		defer delete(g.c.sub, it.box)
	}
	in := flowIn{bfc: &bfcState{}, cbX: 0, cbW: aw, cbH: ah, cbHDef: ahDef, forceNewBFC: true, dir: DirectionLTR, mtrim: g.trimSides(it)}
	explicitCol, explicitRow := false, false
	if st.AspectRatio > 0 && it.box.Kind != BoxReplaced && !it.box.control && !g.c.isIsland(it.box) {
		// Stretch written out fills the area even where a preferred aspect
		// ratio would size the box; the other axis then follows the ratio
		// (CSS Grid 2 section 6.2).
		explicitCol = g.itemAlign(it, gCol).Kind == AlignStretch && g.stretches(it, gCol, &e)
		explicitRow = !explicitCol && final && g.itemAlign(it, gRow).Kind == AlignStretch && g.stretches(it, gRow, &e) && st.Width.Kind == LengthAuto
	}
	switch {
	case explicitCol:
		in.hasFixedW, in.fixedW = true, math.Max(0, aw-e.ml-e.mr)
	case explicitRow:
		h := math.Max(0, ah-e.mt-e.mb-e.bpV())
		in.hasFixedW, in.fixedW = true, aspectWidth(st, h, &e)+e.bpH()
	}
	if explicitCol || explicitRow {
		// sized above
	} else if g.lanesIslandWidth(it) {
		// In lanes of rows of a fixed height a box of the other writing mode
		// is as wide as its content needs when the height does not limit it;
		// the row's height then fills the box, and the text may wrap past its
		// edge (observed in browsers).
		save := g.c.hasIslandRoom
		g.c.hasIslandRoom = false
		w, _, _ := g.c.islandMeasure(it.box)
		g.c.hasIslandRoom = save
		in.hasFixedW, in.fixedW = true, w+e.bpH()
	} else if g.stretches(it, gCol, &e) {
		if it.box.Kind == BoxReplaced && !it.box.control && g.itemAlign(it, gCol).Kind == AlignStretch {
			// Stretch written out fills the area along the line; the other
			// axis follows the ratio (CSS Grid 2 section 6.2).
			in.hasFixedW, in.fixedW = true, math.Max(0, aw-e.ml-e.mr)
			// The stacking axis of grid lanes never stretches, and the box
			// keeps its natural size there (observed behaviour).
			in.ratioFromW = !g.stretches(it, gRow, &e) && g.lanes == nil
		} else if isTableBox(it.box) || it.box.control {
			// A table never fills its container by itself; stretching gives
			// it the area's width.
			in.hasFixedW, in.fixedW = true, math.Max(0, aw-e.ml-e.mr)
			if isTableBox(it.box) {
				// The table keeps its min-width and max-width (CSS Grid 2
				// section 6.2: stretching respects the size limits); they
				// follow box-sizing like its width does.
				add := 0.0
				if st.BoxSizing != BoxSizingBorder {
					add = e.bpH()
				}
				if v, ok := g.c.specifiedSizeW(st.MaxWidth, aw, true); ok {
					in.fixedW = math.Min(in.fixedW, v+add)
				}
				if v, ok := g.c.specifiedSizeW(st.MinWidth, aw, true); ok {
					in.fixedW = math.Max(in.fixedW, v+add)
				}
			}
		} else if it.subAx[gCol] {
			in.hasFixedW, in.fixedW = true, math.Max(0, aw-e.ml-e.mr)
		} else if g.c.isIsland(it.box) && st.Width.Kind == LengthAuto && st.AspectRatio == 0 {
			// The width of an item of the other writing mode is its block
			// size, which its own layout cannot know: it fills the area.
			in.hasFixedW, in.fixedW = true, math.Max(0, aw-e.ml-e.mr)
		}
	} else {
		// A replaced box sizes itself; shrink would also stop its auto
		// margins from taking the free space.
		in.shrink = it.box.Kind != BoxReplaced
		if st.AspectRatio > 0 && st.Width.Kind == LengthAuto && it.box.Kind != BoxReplaced {
			// A definite height gives the width through the ratio.
			if v, ok := g.c.specifiedSize(st.Height, ah, ahDef); ok {
				ch := contentFromSpecified(v, st, e.bpV())
				cw := ch * st.AspectRatio
				if st.ratioInBorderBox() {
					cw = float64((ch+e.bpV())*st.AspectRatio) - e.bpH()
				}
				in.hasFixedW, in.fixedW = true, math.Max(0, cw)+e.bpH()
			}
		}
	}
	if final && g.stretches(it, gRow, &e) {
		h := ah - e.mt - e.mb
		bpV := e.bpV()
		li := flowIn{cbH: ah, cbHDef: ahDef}
		cmin, cmax := g.c.heightLimits(it.box, &e, &li)
		if it.subAx[gRow] {
			cmin, cmax = 0, math.Inf(1)
		}
		h = clampSize(h, cmin+bpV, cmax+bpV)
		if h < bpV {
			h = bpV
		}
		in.hasFixedH, in.fixedH = true, h
		// Stretching a replaced box in one axis keeps its ratio; only
		// stretching in both ignores it (CSS Grid 2 section 6.2).
		in.ratioFromH = it.box.Kind == BoxReplaced && !g.stretchesLater(it, gCol, &e)
	}
	return g.c.layoutBlock(it.box, in)
}

// measureAllowed counts one measuring layout of a grid item and reports
// whether the pass still has budget for it. Every nesting level of grids
// lays its items out once to measure and once for good, so a deep chain of
// grids would otherwise take time exponential in its depth; past the budget
// (half of Limits.MaxBoxes) measuring is skipped and the items count as
// empty.
func (g *gridRun) measureAllowed() bool {
	g.c.gridWork++
	return g.c.gridWork <= g.c.lim.MaxBoxes/2
}

// rowContribs computes the block-axis contributions of an item given the
// column sizes.
func (g *gridRun) rowContribs(it *gItem) {
	if !g.measureAllowed() {
		it.minC[gRow], it.minContent[gRow], it.maxContent[gRow] = 0, 0, 0
		it.frag = nil
		return
	}
	aw := g.areaSize(it, gCol)
	if g.imposed(gCol) && !g.ready[gCol] || g.colsPending {
		// The columns of an orthogonal subgrid lie on its parent's rows,
		// which are sized after the parent's columns: until then the items
		// have the room the initial containing block gives (Writing Modes 4
		// section 7.3.1).
		aw = g.c.frameRoom()
	}
	if g.lanes != nil {
		// The stacking axis is the inline axis: items see the container's
		// content width, not an area.
		aw = g.lanes.availW
	}
	e := g.edgesFor(it, aw)
	mnH := -1.0
	// A box of the other writing mode lies along the rows with its inline
	// axis: its min-content contribution is its size with no room at all,
	// unless a percentage of the unknown area is involved, which measures
	// as the content does (CSS Grid 2 section 6.2).
	if g.c.isIsland(it.box) && !it.st.Height.HasPercent() && !it.st.MinHeight.HasPercent() && !it.st.MaxHeight.HasPercent() {
		mo := g.layoutItem(it, aw, 0, true, false)
		mnH = mo.frag.H + e.mt + e.mb
	}
	out := g.layoutItem(it, aw, 0, false, false)
	h := out.frag.H + e.mt + e.mb
	minC := h
	if (it.st.Height.Kind == LengthAuto || it.st.Height.HasPercent()) && gridScrollContainer(it.st, gRow) {
		minC = e.bpV() + e.mt + e.mb
	} else if it.st.Height.Kind == LengthAuto || it.st.Height.HasPercent() {
		// CSS Grid 2 section 6.6 and 11.5: with an automatic or percentage
		// preferred size, an explicit minimum size is the item's minimum
		// contribution, and a percentage of the still unknown area is zero.
		switch mh := it.st.MinHeight; {
		case mh.Kind == LengthPx:
			minC = math.Min(mh.Px+e.bpV()+e.mt+e.mb, h)
		case mh.HasPercent() && mh.Kind != LengthCalc:
			minC = math.Min(e.bpV()+e.mt+e.mb, h)
		}
	}
	mn := h
	if mnH >= 0 {
		mn = math.Min(mnH, h)
		minC = math.Min(minC, mn)
	}
	it.minC[gRow], it.minContent[gRow], it.maxContent[gRow] = minC, mn, h
	it.extra[gRow] = e.bpV() + e.mt + e.mb
	it.autoMin[gRow] = it.st.MinHeight.Kind == LengthAuto && !gridScrollContainer(it.st, gRow) && (it.st.Height.Kind == LengthAuto || it.st.Height.HasPercent())
	it.frag = out.frag
}

func (g *gridRun) sizeItems(a int) []sizeItem {
	if g.lanes != nil {
		return g.lanesSizeItems()
	}
	out := make([]sizeItem, 0, len(g.items))
	g.collectSizes(a, &out)
	return out
}

// contentStretches reports whether align-content or justify-content lets
// auto tracks grow: normal and stretch do.
func contentStretches(a Alignment) bool {
	return a.Kind == AlignNormal || a.Kind == AlignStretch
}

// sizeColumns sizes the column tracks to the content width (section 12.1,
// step 1).
func (g *gridRun) sizeColumns(w float64, def bool, mode int) float64 {
	ax := &g.ax[gCol]
	ax.gap = gridGapPx(ax.gapL, w, def)
	g.resolveLinks(gCol, 0, 0, ax.gap, ax.gap, w, def)
	if g.link[gRow] == nil && g.lanes == nil && !g.rowsDone {
		// Rows of fixed length have their sizes before the columns are sized,
		// which gives percentage heights of the items a basis (observed in
		// browsers); sizeRows classifies them again with the real basis.
		rax := &g.ax[gRow]
		rax.gap = gridGapPx(rax.gapL, 0, false)
		rts := trackSolver{tracks: rax.tracks}
		rts.resolveKinds(0, false)
	}
	g.colContribsAll()
	ts := trackSolver{tracks: ax.tracks, gap: ax.gap}
	ts.resolveKinds(w, def)
	ts.solve(g.sizeItems(gCol), w, def, mode, 0, math.Inf(1))
	g.settleGhosts(gCol)
	if def && mode == sizeDefinite && contentStretches(g.st.Grid.JustifyContent) {
		ts.stretchAuto(w)
	}
	return ts.total()
}

// sizeRows sizes the row tracks (step 2) and returns the content height.
func (g *gridRun) sizeRows(in gridIn) float64 {
	ax := &g.ax[gRow]
	ax.gap = gridGapPx(ax.gapL, in.h, in.hDef)
	g.resolveLinks(gRow, 0, 0, ax.gap, ax.gap, in.h, in.hDef)
	g.rowContribsAll()
	ts := trackSolver{tracks: ax.tracks, gap: ax.gap}
	ts.resolveKinds(in.h, in.hDef)
	ts.solve(g.sizeItems(gRow), in.h, in.hDef, sizeDefinite, in.minH, in.maxH)
	g.settleGhosts(gRow)
	if in.hDef {
		if contentStretches(g.st.Grid.AlignContent) {
			ts.stretchAuto(in.h)
		}
		return in.h
	}
	h := clampSize(ts.total(), in.minH, in.maxH)
	// Percentages of an indefinite size resolve against the size the content
	// gave (CSS Grid 2 section 7.2.1).
	pct := ax.gapL.HasPercent()
	flexSum := 0.0
	for i := range ax.tracks {
		t := &ax.tracks[i]
		if !t.collapsed && t.maxK == kFlex {
			flexSum += t.fr
		}
		if t.min.Kind == GridLength && t.min.Len.HasPercent() || (t.max.Kind == GridLength || t.max.Kind == GridFitContent) && t.max.Len.HasPercent() {
			pct = true
		}
	}
	if flexSum > 0 && flexSum < 1 {
		// Flexible tracks that sum to less than one take a share of the space
		// once the height they gave the container is known (CSS Grid 2
		// section 12.7.1, find the size of an fr; observed in browsers).
		pct = true
	}
	if pct {
		g.c.indef++
		ax.gap = gridGapPx(ax.gapL, h, true)
		ts.gap = ax.gap
		ts.resolveKinds(h, true)
		ts.solve(g.sizeItems(gRow), h, true, sizeDefinite, in.minH, in.maxH)
	}
	if contentStretches(g.st.Grid.AlignContent) {
		ts.stretchAuto(h)
	}
	return h
}

func (g *gridRun) rowContribsAll() {
	for _, it := range g.items {
		it.cpad = 0
	}
	if g.lanes != nil {
		for _, it := range g.items {
			if it.sub != nil && it.subAx[gRow] {
				g.inSub(it, func() { it.sub.contribsAll(it.sax(gRow)) })
				continue
			}
			g.rowContribs(it)
		}
		if g.lanes.a == gRow {
			g.applyShims()
		}
		return
	}
	for _, it := range g.items {
		switch {
		case it.sub != nil && it.subAx[gRow]:
			// The subgrid's items size the parent's rows themselves.
			g.inSub(it, func() { it.sub.contribsAll(it.sax(gRow)) })
		default:
			g.rowContribs(it)
		}
	}
	g.applyShims()
}

// applyShims implements baseline alignment in the row axis (CSS Grid 2
// section 6.6): items that share a baseline group get extra margin on the
// start (first baseline) or end (last baseline) side so their baselines line
// up.
func (g *gridRun) applyShims() {
	type ent struct {
		it *gItem
		g  *gridRun // the run the item belongs to: a subgrid's items count in their parent's groups
	}
	first := map[int][]ent{}
	last := map[int][]ent{}
	var order []int
	var subItems []*gItem
	// Only the grid that owns its rows, not a subgrid,
	// groups the baselines of the items of its subgrids with its own.
	owns := g.fixed[gRow] == nil && g.link[gRow] == nil
	var add func(o *gridRun, base, depth int)
	add = func(o *gridRun, base, depth int) {
		for _, it := range o.items {
			if o == g {
				// A subgrid's items keep what its own groups gave them.
				it.shim, it.shimEnd = 0, false
			}
			if it.sub != nil && it.subAx[gRow] && !it.orth && depth < maxSubgridNest && owns && it.sub.lanes == nil {
				add(it.sub, base+it.pos[gRow]-it.sub.ax[gRow].offset, depth+1)
				// The subgrid's items stand for it.
				continue
			}
			if o.lanes != nil && !it.def[gRow] {
				continue
			}
			pos := it.pos[gRow]
			if o != g {
				subItems = append(subItems, it)
				pos = base + it.pos[gRow] - o.ax[gRow].offset
			}
			al := o.itemAlign(it, gRow)
			e := o.edgesFor(it, o.areaSize(it, gCol))
			if e.mtAuto || e.mbAuto {
				continue
			}
			it.cbase = 0
			kind := al.Kind
			if kind != AlignBaseline && kind != AlignLastBaseline && !o.c.isIsland(it.box) && it.sub == nil && o.lanes == nil {
				// A block container whose own content is aligned by a baseline
				// shares the baselines of its row, moving its content and not
				// its box (CSS Box Alignment 3 section 9.1).
				switch ac := it.st.Flex.AlignContent.Kind; ac {
				case AlignBaseline, AlignLastBaseline:
					kind = ac
					it.cbase = 1
					if ac == AlignLastBaseline {
						it.cbase = 2
					}
				}
			}
			switch kind {
			case AlignBaseline:
				if _, ok := first[pos]; !ok {
					order = append(order, pos)
				}
				first[pos] = append(first[pos], ent{it, o})
			case AlignLastBaseline:
				k := pos + it.span[gRow] - 1
				last[k] = append(last[k], ent{it, o})
			}
		}
	}
	add(g, 0, 0)
	asc := func(en ent, lastB, endRule bool) (a, d float64) {
		it := en.it
		e := en.g.edgesFor(it, en.g.areaSize(it, gCol))
		f := it.frag
		if f == nil {
			return 0, 0
		}
		h := f.H + e.mt + e.mb
		base := f.H
		if endRule && g.c.isIsland(it.box) {
			// Text of the other writing mode has no baseline along this
			// axis; next to boxes of the grid's own mode the box hangs on
			// its end margin edge (observed in browsers).
			return f.H + e.mb, 0
		}
		if f.hasBase && !lastB {
			base = f.baseline
		} else if f.hasBase {
			base = f.lastBase
		}
		// A shim a subgrid already gave the item moves its baseline.
		sh := it.shim
		if lastB {
			return e.mt + base + sh, h - e.mt - base + sh
		}
		return e.mt + base + sh, h - e.mt - base
	}
	shim := func(grp []ent, lastB bool) {
		if len(grp) < 2 {
			return
		}
		// Boxes of the other writing mode share a baseline with the boxes of
		// the grid's own mode; among themselves they stay at their start.
		endRule := false
		if !lastB && g.st.WritingMode.Vertical() && !g.st.WritingMode.blocksLeftward() {
			for _, en := range grp {
				if !g.c.isIsland(en.it.box) {
					endRule = true
				}
			}
		}
		m := 0.0
		for _, en := range grp {
			a, d := asc(en, lastB, endRule)
			if lastB {
				a = d
			}
			m = math.Max(m, a)
		}
		for _, en := range grp {
			it := en.it
			a, d := asc(en, lastB, endRule)
			if lastB {
				a = d
			}
			sh := m - a
			if it.cbase != 0 {
				it.cpad = sh
			} else {
				it.shim += sh
				it.shimEnd = endRule && g.c.isIsland(it.box)
			}
			it.minC[gRow] += sh
			it.minContent[gRow] += sh
			it.maxContent[gRow] += sh
		}
	}
	for _, k := range order {
		shim(first[k], false)
	}
	for k := 0; k < len(g.ax[gRow].tracks); k++ {
		if grp, ok := last[k]; ok {
			shim(grp, true)
		}
	}
	for _, it := range subItems {
		if it.shim == 0 {
			delete(g.c.subShim, it.box)
			continue
		}
		if g.c.subShim == nil {
			g.c.subShim = map[*Box]float64{}
		}
		g.c.subShim[it.box] = it.shim
	}
}

// positionAxis places the tracks of an axis in the container, applying
// align-content or justify-content (CSS Box Alignment 3 section 5).
func (g *gridRun) positionAxis(a int, inner float64, innerDef bool) {
	ax := &g.ax[a]
	n := 0
	used := 0.0
	for i := range ax.tracks {
		t := &ax.tracks[i]
		t.size = t.base
		if t.collapsed {
			t.size = 0
			continue
		}
		used += t.size
		n++
	}
	if n > 1 {
		used += float64(float64(n-1) * ax.gap)
	}
	al := g.st.Grid.AlignContent
	if a == gCol {
		al = g.st.Grid.JustifyContent
	}
	free := 0.0
	if innerDef {
		free = inner - used
	}
	start, extra := 0.0, 0.0
	kind := al.Kind
	rtlAxis := a == gCol && g.rtl
	if kind == AlignLeft {
		kind = AlignStart
		if rtlAxis {
			kind = AlignEnd
		}
	} else if kind == AlignRight {
		kind = AlignEnd
		if rtlAxis {
			kind = AlignStart
		}
	}
	if kind == AlignFlowStart || kind == AlignFlowEnd {
		kind = g.lanesGridAxisAlign(al).Kind
		if kind == AlignFlowStart {
			kind = AlignStart
		} else {
			kind = AlignEnd
		}
	}
	if g.lanes != nil && g.lanes.trev && a == gCol && g.lanes.a == gCol && g.rtl && free < 0 && (kind == AlignNormal || kind == AlignStart) {
		// Reversed tracks of a right-to-left lanes container that do not fit
		// run from the left edge and overflow on the right (CSS Grid 3
		// section 6).
		kind = AlignEnd
	}
	safe := al.Safe
	switch kind {
	case AlignEnd:
		start = free
	case AlignCenter:
		start = free / 2
	case AlignSpaceBetween:
		if n > 1 && free > 0 {
			extra = free / float64(n-1)
		}
	case AlignSpaceAround:
		if n > 0 && free > 0 {
			extra = free / float64(n)
			start = extra / 2
		} else {
			start = free / 2
			safe = true
		}
	case AlignSpaceEvenly:
		if n > 0 && free > 0 {
			extra = free / float64(n+1)
			start = extra
		} else {
			start = free / 2
			safe = true
		}
	}
	if safe && free < 0 {
		start = 0
	}
	p := start
	first := true
	for i := range ax.tracks {
		t := &ax.tracks[i]
		if t.collapsed {
			t.pos = p
			continue
		}
		if !first {
			p += ax.gap + extra
		}
		first = false
		t.pos = p
		p += t.size
	}
}

// areaRect returns the item's area in content-box coordinates, physical
// (columns are mirrored in a right-to-left container).
func (g *gridRun) areaRect(it *gItem) (x, y, w, h float64) {
	cols, rows := g.ax[gCol].tracks, g.ax[gRow].tracks
	cs, ce := it.pos[gCol], it.pos[gCol]+it.span[gCol]-1
	rs, re := it.pos[gRow], it.pos[gRow]+it.span[gRow]-1
	// Column areas sit on 1/64 px steps, as layout units do, so that the
	// areas of neighbouring tracks share their edges exactly after painting
	// rounds the origin and the size separately. Rows keep their exact edges:
	// fragmentation compares them with the page's remaining space.
	if len(rows) == 0 || len(cols) == 0 {
		// A subgrid whose tracks are not handed down yet has no area.
		return 0, 0, 0, 0
	}
	cs, ce = min(max(cs, 0), len(cols)-1), min(max(ce, 0), len(cols)-1)
	lx := unit64(cols[cs].pos)
	lw := unit64(cols[ce].pos+cols[ce].size) - lx
	if g.rtl {
		x = g.colW - (lx + lw)
	} else {
		x = lx
	}
	rs, re = min(max(rs, 0), len(rows)-1), min(max(re, 0), len(rows)-1)
	ry := rows[rs].pos
	return x, ry, lw, rows[re].pos + rows[re].size - ry
}

// ceil64 rounds a length up to the next 1/64 px.
func ceil64(v float64) float64 { return float64(math.Ceil(float64(v*64)-1e-6) / 64) }

// unit64 rounds a length to the nearest 1/64 px.
func unit64(v float64) float64 { return float64(math.Floor(float64(v*64)+0.5) / 64) }

// alignShift returns the offset of a box inside the free space left in its
// area for an alignment keyword. startIsEnd is true when start is the
// physical end (a right-to-left inline axis); selfRTL is the item's own
// direction for self-start and self-end.
func alignShift(al Alignment, free float64, startIsEnd, selfRTL, inline bool) float64 {
	var v float64
	switch al.Kind {
	case AlignStart, AlignFlowStart:
		if startIsEnd {
			v = free
		}
	case AlignEnd, AlignFlowEnd:
		if !startIsEnd {
			v = free
		}
	case AlignSelfStart:
		if inline && selfRTL {
			v = free
		}
	case AlignSelfEnd:
		if !(inline && selfRTL) {
			v = free
		}
	case AlignLastBaseline:
		// A last baseline in the inline axis falls back to the end edge (CSS
		// Box Alignment 3 section 9.3): the item's own text baseline is not
		// along this axis, so the item sits against the end of its area.
		if !startIsEnd {
			v = free
		}
	case AlignCenter:
		v = free / 2
	case AlignLeft:
		// physical left is the origin whatever the direction
	case AlignRight:
		v = free
	default:
		if startIsEnd {
			v = free
		}
	}
	if al.Safe && free < 0 {
		// An overflowing box falls back to start alignment (CSS Box Alignment
		// 3 section 4.4), which is the far edge when the axis runs backwards.
		if startIsEnd {
			return free
		}
		return 0
	}
	return v
}

// placeItem lays out an item in its area and positions it, filling in the
// fragment's absX and absY.
func (g *gridRun) placeItem(it *gItem) {
	x, y, aw, ah := g.areaRect(it)
	st := it.st
	e0 := g.edgesFor(it, aw)
	out := g.layoutItem(it, aw, ah, true, true)
	f := out.frag
	alX := g.itemAlign(it, gCol)
	var px float64
	if (e0.mlAuto || e0.mrAuto) && aw-f.W-math.Max(e0.ml, 0)-math.Max(e0.mr, 0) >= 0 {
		px = x + out.x
	} else if e0.mlAuto || e0.mrAuto {
		// Auto margins are zero when the item overflows its area (CSS Box
		// Alignment 3 section 8.1); it then starts at the area's start edge.
		px = x + alignShift(Alignment{Kind: AlignStart}, aw-f.W, g.rtl, false, true)
	} else {
		free := aw - f.W - e0.ml - e0.mr
		px = x + e0.ml + alignShift(alX, free, g.rtl, st.Direction == DirectionRTL, true)
		switch it.cdir {
		case 1:
			px = x + e0.ml + it.cshim
		case 2:
			px = x + aw - e0.mr - it.cshim - f.W
		}
	}
	alY := g.itemAlign(it, gRow)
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
			py = y + e0.mt + g.shimOf(it)
			if it.shimEnd {
				py = y + it.shim
			}
		case AlignLastBaseline:
			py = y + ah - f.H - e0.mb - g.shimOf(it)
		default:
			py = y + e0.mt + alignShift(alY, free, false, false, false)
		}
	}
	f.absX, f.absY = px, py
	it.frag = f
}

// alignInlineBaselines implements justify-self: baseline and last baseline
// for horizontal items in a horizontal grid (CSS Grid 2 section 6.6). Along
// the inline axis such an item has no text baseline, so its baseline is its
// border-box start edge: the items of a column that share a baseline line up
// their border-box starts, as a group against the start of the column (first
// baseline, leaving room for the widest start margin) or against its end (last
// baseline, leaving room for the widest end extent). Observed in browsers.
func (g *gridRun) alignInlineBaselines() {
	g.settleIslandBaselines()
	g.settleJoinedBaselines()
	g.alignLanesIslandBaselines()
	if g.rtl || g.st.WritingMode.Vertical() {
		return
	}
	n := len(g.ax[gCol].tracks)
	var ext []float64 // per column: the extent of the group that shares it
	for pass := 0; pass < 2; pass++ {
		kind := AlignBaseline
		if pass == 1 {
			kind = AlignLastBaseline
		}
		used := false
		for _, it := range g.items {
			k, e, ok := g.inlineBaselineItem(it, kind, pass == 1, n)
			if !ok {
				continue
			}
			if !used {
				used = true
				ext = append(ext[:0], make([]float64, n)...)
			}
			v := e.ml
			if pass == 1 {
				v = it.frag.W + e.mr
			}
			ext[k] = math.Max(ext[k], v)
		}
		if !used {
			continue
		}
		for _, it := range g.items {
			k, _, ok := g.inlineBaselineItem(it, kind, pass == 1, n)
			if !ok {
				continue
			}
			var x, aw float64
			if g.lanes != nil {
				lo, hi := laneExtent(g.ax[gCol].tracks, it.pos[gCol], it.span[gCol])
				x = unit64(lo)
				aw = unit64(hi) - x
			} else {
				x, _, aw, _ = g.areaRect(it)
			}
			if pass == 0 {
				it.frag.absX = x + ext[k]
			} else {
				it.frag.absX = x + aw - ext[k]
			}
		}
	}
}

// inlineBaselineItem reports the column that groups an item for inline-axis
// baseline alignment of the given kind, and its margins, when it takes part.
func (g *gridRun) inlineBaselineItem(it *gItem, kind AlignKind, last bool, n int) (int, edgeSet, bool) {
	if it.frag == nil || it.cjoin || it.st.WritingMode.Vertical() || g.itemAlign(it, gCol).Kind != kind {
		return 0, edgeSet{}, false
	}
	k := it.pos[gCol]
	if last {
		k += it.span[gCol] - 1
	}
	if k < 0 || k >= n {
		return 0, edgeSet{}, false
	}
	e := g.edgesFor(it, g.areaSize(it, gCol))
	if e.mlAuto || e.mrAuto {
		return 0, edgeSet{}, false
	}
	return k, e, true
}

// baselines records the first and last baseline of the container: those of
// the first item in the first row and of the item reaching the last row.
func (g *gridRun) baselines(out *gridOut) {
	var best, lastIt *gItem
	for _, it := range g.items {
		if it.frag == nil {
			continue
		}
		if best == nil || it.pos[gRow] < best.pos[gRow] || it.pos[gRow] == best.pos[gRow] && it.pos[gCol] < best.pos[gCol] {
			best = it
		}
		if lastIt == nil || it.pos[gRow]+it.span[gRow] > lastIt.pos[gRow]+lastIt.span[gRow] {
			lastIt = it
		}
	}
	if best == nil {
		return
	}
	out.hasBase = true
	// An item without a baseline of its own has one synthesized from its
	// border box: the alphabetic baseline lies on the bottom edge (CSS Box
	// Alignment 3 section 9.1).
	out.first = best.frag.absY + best.frag.H
	if best.frag.hasBase {
		out.first = best.frag.absY + best.frag.baseline
	}
	out.last = lastIt.frag.absY + lastIt.frag.H
	if lastIt.frag.hasBase {
		out.last = lastIt.frag.absY + lastIt.frag.lastBase
	}
}

func availFor(def bool, size float64, minS, maxS float64) availInfo {
	av := availInfo{def: def, size: size, pctBasis: size}
	if !def {
		if !math.IsInf(maxS, 1) {
			av.hasMax, av.max = true, maxS
		} else if minS > 0 {
			av.hasMin, av.min = true, minS
		}
	}
	return av
}

// layoutGrid lays out the items of a grid container (CSS Grid 2 section
// 12).
func (c *layoutCtx) layoutGrid(b *Box, in gridIn) gridOut {
	g := c.newGridRun(b)
	g.in = in
	g.colW = in.contentW
	if d := c.sub[b]; d != nil {
		for a := range d {
			if d[a].on {
				g.fixed[a] = &d[a]
			}
		}
	}
	if g.lanes != nil {
		return c.layoutLanes(g, in)
	}
	g.setup(availFor(true, in.contentW, 0, math.Inf(1)), availFor(in.hDef, in.h, in.minH, in.maxH))
	if g.fixed[gCol] != nil {
		g.resolveLinks(gCol, 0, 0, g.ax[gCol].gap, g.ax[gCol].gap, in.contentW, true)
	} else {
		g.sizeColumns(in.contentW, true, sizeDefinite)
		g.positionAxis(gCol, in.contentW, true)
	}
	g.afterCols()
	var height float64
	if g.fixed[gRow] != nil {
		g.resolveLinks(gRow, 0, 0, g.ax[gRow].gap, g.ax[gRow].gap, in.h, in.hDef)
		height = g.fixedExtent(gRow)
		if in.hDef {
			height = in.h
		}
	} else {
		height = g.sizeRows(in)
		if g.link[gRow] == nil && g.rerunColumns() {
			height = g.sizeRows(in)
		}
		g.positionAxis(gRow, height, true)
	}
	g.imposeSubs(gRow)
	var out gridOut
	for _, it := range g.items {
		g.placeItem(it)
		out.kids = append(out.kids, it.frag)
	}
	g.alignInlineBaselines()
	out.height = height
	g.baselines(&out)
	g.collectAbs(&out)
	g.recordTracks(b)
	g.recordGaps(b)
	return out
}

// recordTracks keeps the final track sizes on the box (CSS Grid 2 section
// 7.2.3: the resolved value of grid-template-columns and -rows is the used
// track list). The slices are reused, so a steady relayout allocates nothing.
func (g *gridRun) recordTracks(b *Box) {
	if b.gridUsed == nil {
		b.gridUsed = new([2][]float64)
	}
	for a := 0; a < 2; a++ {
		u := b.gridUsed[a][:0]
		end, start := 0.0, math.Inf(1)
		for i := range g.ax[a].tracks {
			t := &g.ax[a].tracks[i]
			u = append(u, t.size)
			if !t.collapsed {
				end = math.Max(end, t.pos+t.size)
				start = math.Min(start, t.pos)
			}
		}
		b.gridUsed[a] = u
		b.gridEnd[a] = end
		if g.fixed[a] != nil {
			// The tracks of a subgrid belong to its parent; only its items
			// can overflow it (CSS Grid 2 section 9).
			b.gridEnd[a] = 0
		}
		b.gridSpan[a] = 0
		if !math.IsInf(start, 1) {
			b.gridSpan[a] = end - start
		}
	}
}

// collectAbs resolves the grid areas of the absolutely positioned children.
func (g *gridRun) collectAbs(out *gridOut) {
	for _, b := range g.abs {
		ga := gridAbs{box: b}
		ga.area = g.absAreaOf(b)
		ga.sx, ga.sy = g.itemAlignOf(b.Style, gCol), g.itemAlignOf(b.Style, gRow)
		if g.lanes != nil {
			g.lanesAbsAlign(&ga)
		}
		out.abs = append(out.abs, ga)
	}
	g.b.gridLast = g
}

// absAreaOf resolves the grid area of an absolutely positioned box whose
// containing block is this grid container: its grid-placement properties pick
// the lines, whether it is a child or a deeper descendant.
func (g *gridRun) absAreaOf(b *Box) gridAbsArea {
	{
		gs := &b.Style.Grid
		area := gridAbsArea{}
		for a := 0; a < 2; a++ {
			ax := &g.ax[a]
			s, e := gs.ColStart, gs.ColEnd
			if a == gRow {
				s, e = gs.RowStart, gs.RowEnd
			}
			l0, ok0, l1, ok1 := ax.absEdges(s, e)
			edge := func(line int) (float64, bool) {
				// A line of the implicit grid that exists counts; only a line
				// beyond the existing tracks is treated as auto (CSS Grid 2
				// section 8.3).
				if ax.offset+line-1 < 0 || ax.offset+line-1 > len(ax.tracks) {
					return 0, false
				}
				if line == ax.explicit+1 && ax.hasEndLine {
					return ax.endLine, true
				}
				i := ax.offset + line - 1
				if i < len(ax.tracks) {
					return ax.tracks[i].pos, true
				}
				if i == len(ax.tracks) && i > 0 {
					end := ax.tracks[i-1].pos + ax.tracks[i-1].size
					if g.lanes != nil && line > ax.explicit+1 {
						// A line past the explicit grid of a lanes grid sits after the gap that
						// would follow its last track.
						end += ax.gap
					}
					return end, true
				}
				if len(ax.tracks) == 0 && line == 1 {
					// A grid without tracks has one line, at the start of the
					// content box (CSS Grid 2 section 9.4).
					return 0, true
				}
				return 0, false
			}
			var v0, v1 float64
			var h0, h1 bool
			if ok0 {
				v0, h0 = edge(l0)
			}
			if ok1 {
				v1, h1 = edge(l1)
			}
			if a == gCol {
				if g.rtl {
					v0, v1 = g.colW-v1, g.colW-v0
					h0, h1 = h1, h0
				}
				area.hasX0, area.hasX1, area.x0, area.x1 = h0, h1, v0, v1
			} else {
				area.hasY0, area.hasY1, area.y0, area.y1 = h0, h1, v0, v1
			}
			if h0 || h1 || s.Kind != GridLineAuto || e.Kind != GridLineAuto {
				area.set = true
			}
		}
		return area
	}
}

// absEdges resolves the start and end lines of an absolutely positioned
// child in an axis; an edge that names a line outside the explicit grid is
// reported as absent (CSS Grid 2 section 9.4).
func (ax *gridAxis) absEdges(s, e GridLine) (l0 int, ok0 bool, l1 int, ok1 bool) {
	line := func(l GridLine, isEnd bool) (int, bool) {
		switch l.Kind {
		case GridLineNumber:
			if l.Name == "" {
				if l.Num > 0 {
					return l.Num, true
				}
				return ax.explicit + 2 + l.Num, true
			}
			return ax.lineNamed(l.Name, l.Num), true
		case GridLineName:
			suffix := "-start"
			if isEnd {
				suffix = "-end"
			}
			if list := ax.names[l.Name+suffix]; len(list) > 0 {
				return list[0], true
			}
			return ax.lineNamed(l.Name, 1), true
		}
		return 0, false
	}
	l0, ok0 = line(s, false)
	l1, ok1 = line(e, true)
	if s.Kind == GridLineSpan && ok1 {
		l0, ok0 = l1-s.Num, true
		if s.Name != "" {
			// A named span runs to the n-th line of that name (CSS Grid 2
			// section 8.3.1).
			l0 = ax.spanNamed(s.Name, s.Num, l1, -1)
		}
	}
	if e.Kind == GridLineSpan && ok0 {
		l1, ok1 = l0+e.Num, true
		if e.Name != "" {
			l1 = ax.spanNamed(e.Name, e.Num, l0, 1)
		}
	}
	if ok0 && ok1 && l1 < l0 {
		l0, l1 = l1, l0
	}
	if ok0 && ok1 && l0 == l1 && s.Kind != GridLineSpan && e.Kind != GridLineSpan {
		// Equal start and end lines drop the end line, which then is the
		// padding edge (CSS Grid 2 section 8.3 and 9.4).
		ok1 = false
	}
	return
}

// gridIntrinsic returns the min-content and max-content widths of a grid
// container's content box (CSS Grid 2 section 12.1, sizing under min- and
// max-content constraints).
func (c *layoutCtx) gridIntrinsic(b *Box) (min, max float64) {
	st := b.Style
	contained := st.Contain&(ContainSize|ContainInlineSize) != 0
	e := edgeSetNoPercent(st)
	lo, hi := 0.0, math.Inf(1)
	// A min-width or max-width in intrinsic keywords (a fieldset's UA
	// min-width: min-content) measures the box itself, so it cannot bound
	// the measurement.
	selfRef := func(l Length) bool {
		if l.Kind == LengthCalcSize && l.basis != nil {
			// calc-size() over a content size is as cyclic as the keyword.
			return selfRefKind(l.basis.Kind)
		}
		return selfRefKind(l.Kind)
	}
	if !selfRef(st.MaxWidth) {
		if v, ok := c.limitSize(st.MaxWidth, 0, false, st, e.bpH(), b, true); ok {
			hi = v
		}
	}
	if !selfRef(st.MinWidth) {
		if v, ok := c.limitSize(st.MinWidth, 0, false, st, e.bpH(), b, false); ok {
			lo = v
		}
	}
	if st.AspectRatio > 0 && st.Width.Kind == LengthAuto {
		// A minimum height reaches the width through the ratio, so it is also
		// the least room the tracks may count repetitions in (CSS Sizing 4
		// section 5.1).
		basis, bdef := 0.0, false
		if st.MinHeight.HasPercent() {
			// A percentage of a height the style sheet fixes above the box.
			basis, bdef = c.definiteHeightAbove(b)
		}
		if v, ok := c.specifiedSize(st.MinHeight, basis, bdef); ok {
			lo = math.Max(lo, aspectWidth(st, contentFromSpecified(v, st, e.bpV()), &e))
		}
	}
	for k, mode := range [2]int{sizeMinContent, sizeMaxContent} {
		g := c.newGridRun(b)
		if contained {
			// Size containment sizes the grid as if it had no items: the
			// tracks it declares are all it has (CSS Containment 2 section
			// 3.1).
			g.items, g.abs = nil, nil
		}
		if d := c.sub[b]; d != nil {
			for a := range d {
				if d[a].on {
					g.fixed[a] = &d[a]
				}
			}
		}
		if g.lanes != nil {
			g.lanesPrepare(mode)
		}
		rowsAv := availInfo{}
		if g.lanes != nil && g.lanes.a == gRow {
			// With the lanes along the block axis the number of auto-repeated
			// rows depends on the height the container may take.
			g.lanes.hIn = c.lanesHeightLimits(b, &e)
			rowsAv = availFor(g.lanes.hIn.hDef, g.lanes.hIn.h, g.lanes.hIn.minH, g.lanes.hIn.maxH)
		}
		g.setup(availFor(false, 0, lo, hi), rowsAv)
		var w float64
		if g.fixed[gCol] != nil {
			w = g.fixedExtent(gCol)
		} else if g.lanes != nil && g.lanes.a == gRow {
			w = g.lanesInlineExtent(mode)
		} else {
			w = g.sizeColumns(0, false, mode)
		}
		if k == 0 {
			min = w
		} else {
			max = w
		}
	}
	return
}

// emptyGridHeight is the content height of a grid container laid out as if
// it had no items, which is what size containment gives it: its declared row
// tracks and gaps (CSS Containment 2 section 3.1).
func (c *layoutCtx) emptyGridHeight(b *Box, contentW float64) float64 {
	g := c.newGridRun(b)
	g.items, g.abs = nil, nil
	g.in = gridIn{contentW: contentW}
	g.colW = contentW
	g.setup(availFor(true, contentW, 0, math.Inf(1)), availFor(false, 0, 0, math.Inf(1)))
	g.sizeColumns(contentW, true, sizeDefinite)
	g.afterCols()
	return g.sizeRows(gridIn{contentW: contentW, minH: 0, maxH: math.Inf(1)})
}

// gridBoxOf returns the grid container a pending box is aligned in, if any.
func gridBoxOf(pd pendingPos, cbFrag *Fragment) *Box {
	if pd.grid != nil && pd.holder != nil {
		return pd.holder.Box
	}
	if cbFrag.Box != nil && cbFrag.Box.gridLast != nil && cbFrag.Box.Style.IsGridContainer() {
		return cbFrag.Box
	}
	return nil
}

// physGridArea maps the lines of a grid area, which are measured in the
// logical frame of a container in a vertical writing mode, to the physical
// sides of its content box (CSS Writing Modes 4 section 6.3).
func physGridArea(a gridAbsArea, gb *Box, f *Fragment) gridAbsArea {
	m := gb.Style.WritingMode
	cw, ch := f.contH, f.contW // inline and block size of the content box
	out := a
	// The logical inline axis runs along y, the block axis along x.
	out.hasY0, out.hasY1, out.y0, out.y1 = a.hasX0, a.hasX1, a.x0, a.x1
	if m.flow() == flowSLR {
		out.hasY0, out.hasY1 = a.hasX1, a.hasX0
		out.y0, out.y1 = cw-a.x1, cw-a.x0
	}
	out.hasX0, out.hasX1, out.x0, out.x1 = a.hasY0, a.hasY1, a.y0, a.y1
	if m.flow() == flowVRL {
		out.hasX0, out.hasX1 = a.hasY1, a.hasY0
		out.x0, out.x1 = ch-a.y1, ch-a.y0
	}
	return out
}

// physGridAbs maps the area and the alignments of an absolutely positioned
// child of a grid container in a vertical writing mode to physical axes: the
// inline alignment acts along y and the block alignment along x.
func physGridAbs(g gridAbs, gb *Box, f *Fragment) gridAbs {
	m := gb.Style.WritingMode
	out := g
	out.area = physGridArea(g.area, gb, f)
	out.sx, out.sy = g.sy, g.sx
	out.xStartIsEnd = m.flow() == flowVRL
	out.yStartIsEnd = !axisForward(m, gb.Style.Direction, gCol)
	return out
}

// selfStartIsEnd reports whether the start side of a box's own writing mode
// lies at the high end of an axis of the frame the box is placed in: the
// inline axis (gCol) or the block axis (gRow) of that frame. The frame's
// coordinates grow along its lines and blocks (CSS Box Alignment 3 section 6.1
// for self-start and self-end).
func selfStartIsEnd(frame WritingMode, st *Style, a int) bool {
	cm := st.WritingMode
	// The axis of the box that lies along the one asked for.
	ca := a
	if frame.Vertical() != cm.Vertical() {
		ca = 1 - a
	}
	return axisForward(cm, st.Direction, ca) != axisForward(frame, DirectionLTR, a)
}

func selfRefKind(k LengthKind) bool {
	return k == LengthMinContent || k == LengthMaxContent || k == LengthFitContent
}

// trimSides returns the physical sides (sideTop and so on) of the item's
// margins that margin-trim removes: those on the edges of the container it
// adjoins. An item adjoins an edge when every track between it and the edge
// is collapsed (CSS Box 4 section 3.3; CSS Grid 2 section 7.2.3.2).
func (g *gridRun) trimSides(it *gItem) uint8 {
	t := g.st.MarginTrim
	if t == 0 || g.lanes != nil || g.st.WritingMode.Vertical() || it.pos[gCol] < 0 || it.pos[gRow] < 0 {
		return 0
	}
	edge := func(a int, atStart bool) bool {
		tr := g.ax[a].tracks
		if atStart {
			for i := 0; i < it.pos[a] && i < len(tr); i++ {
				if !tr[i].collapsed {
					return false
				}
			}
			return true
		}
		for i := it.pos[a] + it.span[a]; i < len(tr); i++ {
			if !tr[i].collapsed {
				return false
			}
		}
		return true
	}
	var s uint8
	if t&MarginTrimBlockStart != 0 && edge(gRow, true) {
		s |= sideTop
	}
	if t&MarginTrimBlockEnd != 0 && edge(gRow, false) {
		s |= sideBottom
	}
	// Inline-start is where the first column is: the right edge when the
	// container's direction is right to left.
	first, last := sideLeft, sideRight
	if g.rtl {
		first, last = sideRight, sideLeft
	}
	if t&MarginTrimInlineStart != 0 && edge(gCol, true) {
		s |= first
	}
	if t&MarginTrimInlineEnd != 0 && edge(gCol, false) {
		s |= last
	}
	return s
}

// trimEdges discards the margins of the item that margin-trim removes and
// returns the inline size they took from the item's contributions. Auto
// margins stay.
func (g *gridRun) trimEdges(it *gItem, e *edgeSet) (inline float64) {
	s := g.trimSides(it)
	if s&sideTop != 0 && !e.mtAuto {
		e.mt = 0
	}
	if s&sideBottom != 0 && !e.mbAuto {
		e.mb = 0
	}
	if s&sideLeft != 0 && !e.mlAuto {
		inline += e.ml
		e.ml = 0
	}
	if s&sideRight != 0 && !e.mrAuto {
		inline += e.mr
		e.mr = 0
	}
	return inline
}

// edgesFor resolves the item's margins, paddings and borders with the
// margin-trim of the grid container applied.
func (g *gridRun) edgesFor(it *gItem, aw float64) edgeSet {
	e := resolveEdges(it.st, aw)
	g.trimEdges(it, &e)
	return e
}

// basisApplies reports whether percentage heights of the item, or of what it
// holds, resolve against the area it lies in while its column contribution
// is measured: a percentage height of the item itself, or an automatic one
// that stretches into the area (observed in browsers).
func (g *gridRun) basisApplies(it *gItem) bool {
	st := it.st
	if g.rowsDone && it.box.Kind == BoxReplaced {
		// A replaced item's own percentage height does not move the columns
		// again once the rows are sized (observed in browsers).
		return false
	}
	if st.Height.HasPercent() || st.MaxHeight.HasPercent() || st.MinHeight.HasPercent() {
		return true
	}
	if st.Height.Kind != LengthAuto || it.box.Kind != BoxBlock {
		return false
	}
	e := edgeSetNoPercent(st)
	return g.stretches(it, gRow, &e) && holdsPercentHeight(it.box)
}

// holdsPercentHeight reports whether a percentage height lies under the box,
// looking at a bounded number of descendants: a larger subtree counts as
// holding one.
func holdsPercentHeight(b *Box) bool {
	stack := append(make([]*Box, 0, 8), b.Children...)
	for n := 0; len(stack) > 0; n++ {
		if n > 64 {
			return true
		}
		d := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if d.Style != nil && (d.Style.Height.HasPercent() || d.Style.MaxHeight.HasPercent() || d.Style.MinHeight.HasPercent()) {
			return true
		}
		stack = append(stack, d.Children...)
	}
	return false
}

// rerunColumns sizes the columns again once the rows are sized when the
// contribution of an item changed with the row sizes (CSS Grid 2 section
// 12.7: re-resolve the columns once only). It reports whether it did.
func (g *gridRun) rerunColumns() bool {
	if g.fixed[gCol] != nil || g.fixed[gRow] != nil || g.lanes != nil {
		return false
	}
	cand := false
	for _, it := range g.items {
		if it.sub != nil {
			return false
		}
		// A box of the other writing mode measures its columns against the
		// rows it lies in, which are known only now (CSS Grid 2 section 12.7
		// and Writing Modes 4 section 7.3.1).
		if g.lanes == nil && (g.basisApplies(it) || g.c.isIsland(it.box)) {
			cand = true
		}
	}
	if !cand {
		return false
	}
	type contrib struct{ minC, mn, mx float64 }
	old := make([]contrib, len(g.items))
	for i, it := range g.items {
		old[i] = contrib{it.minC[gCol], it.minContent[gCol], it.maxContent[gCol]}
	}
	g.rowsDone = true
	for _, it := range g.items {
		g.colContribs(it)
	}
	changed := false
	for i, it := range g.items {
		if old[i] != (contrib{it.minC[gCol], it.minContent[gCol], it.maxContent[gCol]}) {
			changed = true
			break
		}
	}
	if !changed {
		return false
	}
	g.sizeColumns(g.colW, true, sizeDefinite)
	g.positionAxis(gCol, g.colW, true)
	g.afterCols()
	return true
}

// lanesIslandWidth reports whether an item is a box of the other writing mode
// with an automatic width in the lanes of a container whose tracks are rows of
// a fixed size.
func (g *gridRun) lanesIslandWidth(it *gItem) bool {
	st := it.st
	return g.lanes != nil && g.lanes.a == gRow && g.c.isIsland(it.box) && it.sub == nil &&
		st.Width.Kind == LengthAuto && st.AspectRatio == 0 &&
		st.MinWidth.Kind != LengthPx && st.MaxWidth.Kind == LengthNone && g.fixedTracks(it, gRow)
}

// fixedTracks reports whether every track an item spans in an axis has a
// length that does not depend on the items in it.
func (g *gridRun) fixedTracks(it *gItem, a int) bool {
	tr := g.ax[a].tracks
	if it.pos[a] < 0 || it.span[a] < 1 || it.pos[a]+it.span[a] > len(tr) {
		return false
	}
	for _, t := range tr[it.pos[a] : it.pos[a]+it.span[a]] {
		if t.minK != kFixed || t.maxK != kFixed {
			return false
		}
	}
	return true
}

// shimOf returns the baseline shim of an item: that its own run worked out,
// or, for an item of a subgrid sharing its parent's rows, the one the parent
// gave it (the subgrid's items share baseline groups with the parent's).
func (g *gridRun) shimOf(it *gItem) float64 {
	if g.fixed[gRow] != nil {
		if v, ok := g.c.subShim[it.box]; ok {
			return v
		}
	}
	return it.shim
}
