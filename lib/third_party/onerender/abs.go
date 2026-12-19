package onerender

import "math"

// resolveAbs lays out the absolutely positioned boxes whose containing block
// is cbFrag (CSS 2.2 sections 10.3.7 and 10.6.4). The containing block is
// the padding box of cbFrag, or the rectangle cb (relative to cbFrag's
// border-box origin) when given.
func (c *layoutCtx) resolveAbs(list []pendingPos, cbBox *Box, cbFrag *Fragment, cb Rect) {
	dir := DirectionLTR
	if cbBox != nil {
		dir = cbBox.Style.Direction
	}
	var last map[*Box]int
	if len(list) > 16 {
		last = make(map[*Box]int, len(list))
		for i := range list {
			last[list[i].box] = i
		}
	}
	for i := 0; i < len(list); i++ {
		pd := list[i]
		// Measuring passes over a subtree register its positioned boxes
		// again each time; only the last registration is the one of the
		// layout that stays.
		if last != nil {
			if last[pd.box] != i {
				continue
			}
		} else {
			stale := false
			for _, q := range list[i+1:] {
				if q.box == pd.box {
					stale = true
					break
				}
			}
			if stale {
				continue
			}
		}
		// An anchored box waits once for boxes that this round's placements
		// registered at the same level: its anchor may sit in one of them,
		// such as a fixed box nested in another fixed box (CSS Anchor
		// Positioning 1 section 2.3 only asks that the anchor is not
		// positioned after it by layout order of the containing blocks).
		if a := pd.box.Style.anchor; a != nil && pd.ap == nil && len(c.pend) > 0 && a.active(pd.box.Style) {
			if top := len(c.pend) - 1; hasNewPending(c.pend[top]) {
				pd.waited = true
				c.pend[top] = append(c.pend[top], pd)
				continue
			}
		}
		// The boxes of a line come in visual order, which is not the tree
		// order in right-to-left text: an anchored box also waits for the
		// boxes behind it that carry anchor names.
		if a := pd.box.Style.anchor; a != nil && !pd.waited && pd.ap == nil && a.active(pd.box.Style) && namesBehind(list[i+1:]) {
			pd.waited = true
			list = append(list, pd)
			if last != nil {
				last[pd.box] = len(list) - 1
			}
			continue
		}
		if pd.inl != nil {
			// The box sits inside an atomic inline that a positioned inline
			// box encloses: that inline box is its containing block, once its
			// lines are laid out.
			if r, ok := inlineCBFor(pd.holder, pd.inl, cbFrag); ok {
				c.placeAbs(pd, cbFrag, r, pd.inl.Style.Direction)
				continue
			}
		}
		c.placeAbs(pd, cbFrag, cb, dir)
	}
}

// namesBehind reports whether a box that is not itself anchored but has an
// anchor name is in the list.
func namesBehind(l []pendingPos) bool {
	for i := range l {
		if a := l[i].box.Style.anchor; a != nil && len(a.names) > 0 && !l[i].waited && !a.active(l[i].box.Style) {
			return true
		}
	}
	return false
}

// inlineCBFor finds the containing block that the inline box makes, in the
// coordinates of cbFrag, by looking for it in the lines of the blocks around
// the fragment holder, innermost first.
func inlineCBFor(holder *Fragment, box *Box, cbFrag *Fragment) (Rect, bool) {
	for f := holder; f != nil; f = f.parent {
		// A multi-column container is the holder of the boxes its strips left
		// waiting, and the pieces of the inline box are in its columns.
		if f.Kind == FragBox && (f != holder || len(f.Children) > 0 && f.Children[0].Kind == FragColumn) {
			if r, ok := inlineCBRect(f, box, nil); ok {
				ox, oy := fragOffsetWithin(f, cbFrag)
				return Rect{r.X + ox, r.Y + oy, r.W, r.H}, true
			}
		}
		if f == cbFrag {
			break
		}
	}
	return Rect{}, false
}

func fragOffsetWithin(f, anchor *Fragment) (x, y float64) {
	for cur := f; cur != nil && cur != anchor; cur = cur.parent {
		x += cur.X
		y += cur.Y
	}
	return
}

// cbDir is the direction of the containing block: when both insets and the
// width are given, the inset on the end side is the one that gives way (CSS
// 2.2 section 10.3.7).
func (c *layoutCtx) placeAbs(pd pendingPos, cbFrag *Fragment, cb Rect, cbDir Direction) {
	if a := pd.box.Style.anchor; a != nil && pd.ap == nil && a.active(pd.box.Style) {
		c.placeAnchored(pd, cbFrag, cb, cbDir)
		return
	}
	c.placeAbsAt(pd, cbFrag, cb, cbDir, false)
}

// placeAbsAt places an absolutely positioned box. A trial placement lays the
// box out and returns its fragment without adding it to the containing block.
func (c *layoutCtx) placeAbsAt(pd pendingPos, cbFrag *Fragment, cb Rect, cbDir Direction, trial bool) *Fragment {
	b := pd.box
	if b.phys == nil && c.frame.Vertical() {
		// A box that waited in a nested frame for its containing block comes
		// back with its computed style; it is read in the frame of the
		// containing block like the boxes laid out there directly (Writing
		// Modes 4 section 7.3).
		defer leaveFrame(enterFrame(b, c.frame, nil))
	}
	st := b.Style
	var gridArea *gridAbsArea
	var phys gridAbs
	hasPhys := false
	deep := false
	ga, d, ph, hp, ok := c.absGridArea(pd, cbFrag)
	deep, hasPhys = d, hp
	if ph != nil {
		phys = *ph
		pd.grid = &phys
	}
	if ok && pd.ap == nil {
		cb = areaRect(ga, cbFrag, cb)
	}
	if ok {
		gridArea = &ga
	}
	hx, hy := fragOffsetWithin(pd.holder, cbFrag)
	staticX, staticY := hx+pd.relX, hy+pd.relY
	if gridArea != nil && !deep {
		// The static-position rectangle is the grid area; an axis without
		// lines uses the padding edges (observed in browsers).
		staticX = cb.X
		if pd.rtl {
			staticX = cb.X + cb.W
		}
		staticY = cb.Y
	}
	// A child of a grid container aligns itself inside the static-position
	// rectangle: the grid area, or the content box without grid lines.
	var gridRect Rect
	if pd.grid != nil {
		if gridArea != nil {
			gridRect = cb
		} else if h := pd.holder; h != nil {
			gridRect = Rect{hx + h.padL, hy + h.padT, h.contW, h.contH}
			// In a block container the block axis has no extent: a box
			// there keeps its flow position and aligns around it (CSS
			// Position 3 section 4.1).
			zeroX := pd.grid.flow && hasPhys
			zeroY := pd.grid.flow && !hasPhys
			if !zeroX && !pd.grid.xDone && (!pd.grid.flow || pd.grid.sx.activeStatic()) {
				staticX = gridRect.X
				if pd.rtl {
					staticX = gridRect.X + gridRect.W
				}
			}
			if !zeroY && !pd.grid.yDone && (!pd.grid.flow || pd.grid.sy.activeStatic()) {
				staticY = gridRect.Y
			}
		}
	}
	cbW, cbH := cb.W, cb.H
	e := resolveEdges(st, cbW)
	left, right, top, bottom := st.Inset[EdgeLeft], st.Inset[EdgeRight], st.Inset[EdgeTop], st.Inset[EdgeBottom]
	lAuto, rAuto, tAuto, bAuto := left.IsAuto(), right.IsAuto(), top.IsAuto(), bottom.IsAuto()
	var lv, rv, tv, bv float64
	if !lAuto {
		lv = left.Resolve(cbW)
	}
	if !rAuto {
		rv = right.Resolve(cbW)
	}
	if !tAuto {
		tv = top.Resolve(cbH)
	}
	if !bAuto {
		bv = bottom.Resolve(cbH)
	}
	rtl := pd.rtl
	// With both insets set, the box's own alignment places it in the space
	// they leave, and a value other than normal and stretch sizes an auto
	// extent to the content (CSS Box Alignment 3 section 6.1.1, Position 3
	// section 4.2). Only boxes in the frame's writing mode are handled.
	alignAbsX, alignAbsY := false, false
	selfX, selfY := st.Grid.JustifySelf, st.Grid.AlignSelf
	xStartEnd, yStartEnd := rtl, false
	if st.WritingMode.Vertical() && !c.frame.Vertical() {
		// The inline axis of a vertical box runs down the page.
		selfX, selfY = selfY, selfX
		xStartEnd = st.WritingMode.flow() == flowVRL
		yStartEnd = !axisForward(st.WritingMode, st.Direction, gCol)
	}
	if st.WritingMode.Vertical() == c.frame.Vertical() || st.WritingMode.Vertical() {
		alignAbsX = !lAuto && !rAuto && selfX.sizesToContent()
		alignAbsY = !tAuto && !bAuto && selfY.sizesToContent()
	}
	// Horizontal.
	widthAuto := st.Width.Kind == LengthAuto || st.Width.Kind == LengthStretch || (st.Width.HasPercent() && false)
	fin := flowIn{bfc: &bfcState{}, cbH: cbH, cbHDef: true, dir: cbDir}
	availW := cbW
	both := !lAuto && !rAuto
	switch {
	case both:
		availW = cbW - lv - rv
	case !lAuto:
		availW = cbW - lv
	case !rAuto:
		availW = cbW - rv
	default:
		if rtl {
			availW = staticX - cb.X // the static position is the right edge
		} else {
			availW = cbW - (staticX - cb.X)
		}
	}
	if lAuto && rAuto && pd.sx.set && pd.sx.size > 0 && b.Kind != BoxReplaced {
		// A box a flex container centres on its static position can use the
		// room on both sides of that position, which is twice the smaller
		// side; one aligned to the end, the room before the end of the
		// static-position rectangle (observed in browsers).
		switch pd.sx.frac {
		case 0.5:
			mid := staticX + float64(pd.sx.size/2)
			availW = math.Max(0, 2*math.Min(mid-cb.X, cb.X+cbW-mid))
		case 1:
			availW = math.Max(0, math.Min(cbW, staticX+pd.sx.size-cb.X))
		}
	}
	if availW < 0 {
		availW = 0
	}
	if d := st.Display; d == DisplayTable || d == DisplayInlineTable {
		// The available width of an absolutely positioned table never
		// exceeds its containing block's (CSS Tables 3 section 4.2 leaves
		// this open; observed in browsers).
		availW = math.Min(availW, cbW)
	}
	fin.cbW = availW
	fin.pctW, fin.hasPct = cbW, true
	fin.absPct = true
	fin.shrink = widthAuto && (!both || alignAbsX) && st.Width.Kind != LengthStretch
	fin.cbWIndef = false
	// Vertical stretch.
	if st.Height.Kind == LengthStretch && b.Kind != BoxReplaced {
		// stretch fills the containing block between the insets that are set.
		top := tv
		if tAuto && bAuto {
			top = staticY - cb.Y // the space starts at the static position
		}
		fixed := cbH - top - bv - e.mt - e.mb
		fin.hasFixedH, fin.fixedH = true, math.Max(0, fixed)
	} else if st.Height.Kind == LengthAuto && !tAuto && !bAuto && b.Kind != BoxReplaced && !alignAbsY && !isTableBox(b) {
		fixed := cbH - tv - bv - e.mt - e.mb
		if fixed < 0 {
			fixed = 0
		}
		switch {
		case st.AspectRatio <= 0:
			fin.hasFixedH, fin.fixedH = true, fixed
		case widthAuto && !both:
			// Only the block axis stretches: the width follows from the
			// preferred aspect ratio (CSS Position 3 section 5.3).
			fin.hasFixedH, fin.fixedH = true, fixed
			if st.Width.Kind == LengthAuto {
				fin.hasFixedW = true
				fin.fixedW = aspectWidth(st, math.Max(0, fixed-e.bpV()), &e) + e.bpH()
			}
		}
		// With a width that is set or stretched, the ratio gives the height.
	}
	semi := b.Node != NoNode && semiReplacedStretches(c.p.tree, b.Node)
	if semi && b.Kind == BoxReplaced {
		fin.semiStretch = true
		if st.Height.Kind == LengthAuto && !tAuto && !bAuto {
			fin.hasFixedH, fin.fixedH = true, math.Max(0, cbH-tv-bv-e.mt-e.mb)
		}
	}
	if semi && widthAuto && both && st.Width.Kind == LengthAuto {
		// A form control with both insets set stretches like a block, though its
		// automatic width is otherwise its content (CSS Position 3
		// section 5.5, semi-replaced elements; observed in browsers).
		fixed := math.Max(availW-e.ml-e.mr, 0)
		fin.hasFixedW, fin.fixedW = true, fixed
	}
	if b.Kind != BoxReplaced && both && st.Width.Kind == LengthAuto && !fin.hasFixedW && c.isIsland(b) {
		// The width of a box of the other writing mode is its block size, which
		// the nested layout cannot know: with both insets set it stretches to
		// fill the space between them (CSS 2.2 section 10.3.7; Writing Modes 4
		// section 7.3).
		fin.hasFixedW, fin.fixedW = true, math.Max(availW-e.ml-e.mr, 0)
		if st.AspectRatio > 0 && st.Height.Kind == LengthAuto && !fin.hasFixedH {
			// The nested layout cannot tell the block size the ratio gives
			// from the width it is handed, so it is handed that as well.
			fin.hasFixedH = true
			fin.fixedH = math.Max(0, contentFromAspect(st, math.Max(0, fin.fixedW-e.bpH()), &e)) + e.bpV()
		}
	}
	if tAuto && bAuto && pd.sy.set && pd.sy.frac == 0.5 && b.Kind != BoxReplaced && b.Style.WritingMode.Vertical() != c.frame.Vertical() {
		// The inline axis of a box in the other writing mode runs along the
		// container's block axis. Centred on a static position it can use
		// the room on both sides of that position, which is twice the
		// smaller side (observed in browsers).
		mid := staticY + float64(pd.sy.size/2) - cb.Y
		fin.cbH = math.Max(0, 2*math.Min(mid, cbH-mid))
	}
	if b.Kind == BoxReplaced && st.Height.Kind == LengthStretch {
		top := tv
		if tAuto && bAuto {
			top = staticY - cb.Y
		}
		fin.cbH = math.Max(0, cbH-top-bv-e.mt-e.mb)
	}
	var out blockOut
	if b.Kind == BoxReplaced {
		// stretch rules do not apply to replaced boxes
		out = c.layoutReplacedBlock(b, fin)
	} else {
		out = c.layoutBlock(b, fin)
	}
	f := out.frag
	mlOut := out.x - fin.cbX
	// X position of the border box relative to cbFrag's origin.
	var x float64
	switch {
	case both && rtl && b.Kind != BoxReplaced && st.Width.Kind != LengthAuto && !e.mlAuto && !e.mrAuto && c.isIsland(b):
		// Over-constrained in a right-to-left containing block, the left
		// inset is the one ignored (CSS 2.2 section 10.3.7); the box of the
		// other writing mode is placed by its mapped size.
		x = cb.X + cbW - rv - e.mr - f.W
	case both && cbDir == DirectionRTL && b.Kind == BoxReplaced && !e.mlAuto && !e.mrAuto:
		// Over-constrained in a right-to-left containing block, the left
		// inset is the one ignored (CSS 2.2 section 10.3.8).
		x = cb.X + cbW - rv - e.mr - f.W
	case both && e.mlAuto && e.mrAuto && cbW-lv-rv-f.W < 0 && (b.Kind == BoxReplaced || st.Width.Kind != LengthAuto):
		// Over-constrained with both margins auto: the margin on the side
		// the direction starts from is zero and the other takes the
		// (negative) rest (CSS 2.2 sections 10.3.7 and 10.3.8).
		x = cb.X + lv
		if cbDir == DirectionRTL {
			x += cbW - lv - rv - f.W
		}
	case both:
		x = cb.X + lv + mlOut
		if alignAbsX && !e.mlAuto && !e.mrAuto {
			if pd.ap != nil {
				// A shrink-to-fit box was placed by the container's
				// direction; alignment in a position-area starts from the
				// margin edge instead.
				x = cb.X + lv + e.ml
			}
			x += alignShift(selfX, cbW-lv-rv-f.W-e.ml-e.mr, xStartEnd, selfStartIsEnd(c.frame, st, gCol), true)
		}
	case !lAuto:
		x = cb.X + lv + e.ml
	case !rAuto:
		x = cb.X + cbW - rv - e.mr - f.W
	case pd.sx.set:
		x = staticX + pd.sx.offsetIn(f.W+e.ml+e.mr, staticX, cb.X, cb.X+cbW) + e.ml
	case pd.grid != nil && gridRect.W >= 0 && pd.holder != nil && !pd.grid.xDone && (!pd.grid.flow || pd.grid.sx.activeStatic()):
		free := gridRect.W - f.W - e.ml - e.mr
		startIsEnd, selfIsEnd := rtl, selfStartIsEnd(c.frame, st, gCol)
		if hasPhys {
			startIsEnd = phys.xStartIsEnd
		}
		if pd.grid.flow && hasPhys {
			free = -f.W - e.ml - e.mr
			gridRect.X = staticX
		}
		x = gridRect.X + e.ml + alignShift(pd.grid.sx, free, startIsEnd, selfIsEnd, true)
	default:
		if rtl {
			x = staticX - e.mr - f.W
		} else {
			x = staticX + e.ml
		}
	}
	// Vertical.
	var y float64
	totalH := f.H
	switch {
	case !tAuto && !bAuto:
		// An auto height stretches to fill, unless max-height or min-height
		// stopped it; then the algorithm runs again with that height (CSS
		// 2.2 section 10.6.4).
		free := cbH - tv - bv - totalH - e.mt - e.mb
		switch {
		case e.mtAuto && e.mbAuto:
			// The margins are equal even when the box overflows, so a
			// negative free space moves it up (CSS 2.2 section 10.6.4).
			y = cb.Y + tv + float64(free/2)
		case e.mtAuto:
			y = cb.Y + tv + free
		default:
			y = cb.Y + tv + e.mt
			if alignAbsY && !e.mtAuto && !e.mbAuto {
				y += alignShift(selfY, free, yStartEnd, selfStartIsEnd(c.frame, st, gRow), false)
			}
		}
	case !tAuto:
		y = cb.Y + tv + e.mt
	case !bAuto:
		y = cb.Y + cbH - bv - e.mb - totalH
	case pd.sy.set:
		y = staticY + pd.sy.offsetIn(totalH+e.mt+e.mb, staticY, cb.Y, cb.Y+cbH) + e.mt
	case pd.grid != nil && pd.holder != nil && !pd.grid.yDone && (!pd.grid.flow || pd.grid.sy.activeStatic()):
		free := gridRect.H - totalH - e.mt - e.mb
		if pd.grid.flow && !hasPhys {
			free = -totalH - e.mt - e.mb
			gridRect.Y = staticY
		}
		yStartIsEnd := hasPhys && phys.yStartIsEnd
		y = gridRect.Y + e.mt + alignShift(pd.grid.sy, free, yStartIsEnd, selfStartIsEnd(c.frame, st, gRow), true)
	case pd.sbottom:
		y = staticY - e.mb - totalH
	default:
		y = staticY + e.mt
	}
	if pd.ap != nil {
		x, y = pd.ap.finish(x, y, f, e.ml, e.mr, e.mt, e.mb, st, cb)
	}
	f.X, f.Y = x, y
	f.parent = cbFrag
	if !trial {
		cbFrag.Children = append(cbFrag.Children, f)
	}
	return f
}

// hasNewPending reports whether a level holds a box that has not been put
// behind others yet; the boxes that waited do not count, so waiting ends.
func hasNewPending(l []pendingPos) bool {
	for i := range l {
		if !l[i].waited {
			return true
		}
	}
	return false
}

// areaRect is the containing block a grid area makes inside cbFrag: the
// grid area bounds the box, and an edge without a line is the padding edge
// (CSS Grid 2 section 9.4).
func areaRect(a gridAbsArea, cbFrag *Fragment, cb Rect) Rect {
	x0, x1, y0, y1 := cb.X, cb.X+cb.W, cb.Y, cb.Y+cb.H
	if a.hasX0 {
		x0 = cbFrag.padL + a.x0
	}
	if a.hasX1 {
		x1 = cbFrag.padL + a.x1
	}
	if a.hasY0 {
		y0 = cbFrag.padT + a.y0
	}
	if a.hasY1 {
		y1 = cbFrag.padT + a.y1
	}
	return Rect{x0, y0, math.Max(0, x1-x0), math.Max(0, y1-y0)}
}

// absGridArea finds the grid area that bounds an absolutely positioned box
// whose containing block is a grid container (CSS Grid 2 section 9.4): the
// box's own lines, or those of a deeper descendant's. phys carries the
// box's grid data mapped to physical sides when the container is in a
// vertical writing mode and the frame is not.
func (c *layoutCtx) absGridArea(pd pendingPos, cbFrag *Fragment) (a gridAbsArea, deep bool, phys *gridAbs, hasPhys bool, ok bool) {
	b := pd.box
	var deepArea gridAbsArea
	if pd.grid == nil && pd.holder != cbFrag && cbFrag.Box != nil && cbFrag.Box.gridLast != nil && cbFrag.Box.Style.IsGridContainer() {
		// A deeper descendant whose containing block is a grid container is
		// placed in its grid area too.
		deepArea = cbFrag.Box.gridLast.absAreaOf(b)
		deep = deepArea.set
	}
	// A box placed outside the frame of its grid container, which is in a
	// vertical writing mode, has the container's lines and alignments mapped
	// to physical sides first.
	g := pd.grid
	if gb := gridBoxOf(pd, cbFrag); gb != nil && gb.Style.WritingMode.Vertical() && !c.frame.Vertical() {
		if pd.grid != nil {
			ph := physGridAbs(*pd.grid, gb, pd.holder)
			phys, hasPhys = &ph, true
			g = &ph
		}
		if deep {
			deepArea = physGridArea(deepArea, gb, cbFrag)
		}
	}
	if deep {
		return deepArea, true, phys, hasPhys, true
	}
	if g != nil && g.area.set && pd.holder == cbFrag {
		return g.area, false, phys, hasPhys, true
	}
	return gridAbsArea{}, false, phys, hasPhys, false
}

// layoutRoot lays out the root element. The root's own position is applied
// here, not by a parent: an absolutely positioned or fixed root is placed in
// the initial containing block by its insets, sizing and margins (CSS 2.2
// sections 10.3.7 and 10.6.4), and a relatively positioned one is shifted by
// them (section 9.4.3). The root's style is kept static for the rest of the
// engine, so the declared position is read from the tree.
func (c *layoutCtx) layoutRoot(b *Box, in flowIn) blockOut {
	var ds *Style
	if b.Node != NoNode {
		ds = c.p.tree.nodes[b.Node].style
	}
	if ds == nil || ds.Position == PositionStatic || ds.Float != FloatNone && ds.Position != PositionAbsolute && ds.Position != PositionFixed {
		return c.layoutBlock(b, in)
	}
	switch ds.Position {
	case PositionAbsolute, PositionFixed:
		if b.Style.Display == DisplayNone || b.Style.Display == DisplayContents {
			return c.layoutBlock(b, in)
		}
		icb := &Fragment{Kind: FragBox, W: c.vw, H: c.vh}
		cb := Rect{c.vl, 0, c.vw, c.vh}
		pd := pendingPos{box: b, holder: icb, fixed: ds.Position == PositionFixed}
		f := c.placeAbsAt(pd, icb, cb, in.dir, true)
		f.parent = nil
		return blockOut{frag: f, x: f.X, topY: f.Y, botY: f.Y + f.H}
	case PositionRelative:
		out := c.layoutBlock(b, in)
		dx, dy := c.relativeOffset(ds, c.vw, c.vh, in.dir == DirectionRTL)
		out.x += dx
		out.topY += dy
		return out
	}
	return c.layoutBlock(b, in)
}

// semiReplacedStretches reports whether the element is a form control or
// gauge that, absolutely positioned with both insets of an axis set and an
// automatic size on it, fills the space between them like a block instead of
// taking its natural size (CSS Position 3 section 5.5; observed in browsers).
func semiReplacedStretches(t *Tree, id NodeID) bool {
	switch t.Tag(id) {
	case "select", "textarea", "button", "meter", "progress":
		return true
	case "input":
		v, _ := t.Attr(id, "type")
		switch asciiLower(v) {
		case "image", "hidden":
			return false
		}
		return true
	}
	return false
}
