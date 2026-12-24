package onerender

import (
	"math"
	"unicode/utf8"
)

// Vertical writing modes (CSS Writing Modes 4).
//
// A box whose writing mode differs from the one its container lays out in is
// laid out as a unit in its own logical frame: a frame in which lines run
// left to right and blocks stack top to bottom, as in horizontal-tb. The
// styles of the boxes in the unit are read through a view of the computed
// style with the physical sides and axes renamed to logical ones (section
// 6.2, abstract-to-physical mapping), so every formatting context (block,
// inline, flex, grid, table, columns) works unchanged inside it. The fragment
// tree of the unit is then mapped to physical coordinates, and the box is
// placed in its container like a replaced block of that size (section 7.3,
// orthogonal flows). Text is rotated at paint time.

// parseWritingMode reads a computed writing-mode keyword, including the SVG
// 1.1 aliases (CSS Writing Modes 4 section 3.1).
func parseWritingMode(s string) WritingMode {
	switch s {
	case "vertical-rl", "tb", "tb-rl":
		return WritingModeVerticalRl
	case "vertical-lr":
		return WritingModeVerticalLr
	case "sideways-rl":
		return WritingModeSidewaysRl
	case "sideways-lr":
		return WritingModeSidewaysLr
	}
	return WritingModeHorizontalTb
}

// parseTextCombine reads a computed text-combine-upright value.
func parseTextCombine(s string) TextCombineUpright {
	switch s {
	case "all":
		return TextCombineUprightAll
	case "digits", "digits 2":
		return TextCombineUprightDigits2
	case "digits 3":
		return TextCombineUprightDigits3
	case "digits 4":
		return TextCombineUprightDigits4
	}
	return TextCombineUprightNone
}

// physicalFlow is the physical direction a writing mode stacks its blocks and
// runs its lines in.
type physicalFlow uint8

const (
	flowHorizontal physicalFlow = iota // lines run left to right, blocks stack downward
	flowVRL                            // lines run downward, blocks stack leftward
	flowVLR                            // lines run downward, blocks stack rightward
	flowSLR                            // lines run upward, blocks stack rightward
)

func (m WritingMode) flow() physicalFlow {
	switch m {
	case WritingModeVerticalRl, WritingModeSidewaysRl:
		return flowVRL
	case WritingModeVerticalLr:
		return flowVLR
	case WritingModeSidewaysLr:
		return flowSLR
	}
	return flowHorizontal
}

// blocksLeftward reports whether later blocks lie to the left of earlier
// ones, so the content of a scroller starts at its right edge.
func (m WritingMode) blocksLeftward() bool { return m.flow() == flowVRL }

// sameAxes reports whether two modes run lines along the same physical axis.
func sameAxes(a, b WritingMode) bool { return a.Vertical() == b.Vertical() }

// logicalEdge[f][i] is the physical edge a logical edge (top, right, bottom,
// left of the frame) stands for in flow f (CSS Writing Modes 4 section 6.2).
var logicalEdge = [4][4]Edge{
	flowHorizontal: {EdgeTop, EdgeRight, EdgeBottom, EdgeLeft},
	flowVRL:        {EdgeRight, EdgeBottom, EdgeLeft, EdgeTop},
	flowVLR:        {EdgeLeft, EdgeBottom, EdgeRight, EdgeTop},
	flowSLR:        {EdgeLeft, EdgeTop, EdgeRight, EdgeBottom},
}

// frameView returns the style as the logical frame of mode m reads it: the
// physical sides and axes of the box renamed to the frame's. The result keeps
// WritingMode as it is, so a view says which mode its box has.
func (s *Style) frameView(m WritingMode) *Style {
	if !m.Vertical() {
		return s
	}
	v := new(Style)
	*v = *s
	le := &logicalEdge[m.flow()]
	for i := range le {
		j := le[i]
		v.Margin[i] = s.Margin[j]
		v.Padding[i] = s.Padding[j]
		v.Inset[i] = s.Inset[j]
		v.BorderWidth[i] = s.BorderWidth[j]
		v.BorderStyle[i] = s.BorderStyle[j]
		v.BorderColor[i] = s.BorderColor[j]
	}
	v.Width, v.Height = s.Height, s.Width
	v.MinWidth, v.MinHeight = s.MinHeight, s.MinWidth
	v.MaxWidth, v.MaxHeight = s.MaxHeight, s.MaxWidth
	v.OverflowX, v.OverflowY = s.OverflowY, s.OverflowX
	if s.AspectRatio > 0 {
		v.AspectRatio = 1 / s.AspectRatio
	}
	if m.flow() == flowVLR {
		// The line-over side of a line is on the right in every vertical
		// mode, but the frame of vertical-lr puts the block start, the frame's
		// top, on the left: what rises above the baseline has to go the other
		// way (CSS Writing Modes 4 section 6.2).
		v.VerticalAlign = flipVerticalAlign(s.VerticalAlign)
	}
	return v
}

// flipVerticalAlign mirrors a vertical-align value across the baseline.
func flipVerticalAlign(a VerticalAlign) VerticalAlign {
	switch a.Kind {
	case VerticalAlignSub:
		a.Kind = VerticalAlignSuper
	case VerticalAlignSuper:
		a.Kind = VerticalAlignSub
	case VerticalAlignTextTop:
		a.Kind = VerticalAlignTextBottom
	case VerticalAlignTextBottom:
		a.Kind = VerticalAlignTextTop
	case VerticalAlignTop:
		a.Kind = VerticalAlignBottom
	case VerticalAlignBottom:
		a.Kind = VerticalAlignTop
	case VerticalAlignLength:
		if a.Length.Kind == LengthPx || a.Length.Kind == LengthPercent {
			a.Length.Px, a.Length.Pct = -a.Length.Px, -a.Length.Pct
		}
	}
	return a
}

// swapRec remembers a box whose style was replaced by a view.
type swapRec = *Box

// enterFrame replaces the styles of root and of the boxes below it by their
// views in frame m. It stops below a box whose own mode differs from m: that
// box is laid out in its own frame when the layout reaches it, and only its
// own style is viewed here (its container reads it). The boxes are appended
// to list, which leaveFrame restores.
func enterFrame(root *Box, m WritingMode, list []swapRec) []swapRec {
	stack := []*Box{root}
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b.phys == nil {
			b.phys = b.Style
			list = append(list, b)
		}
		b.Style = b.phys.frameView(m)
		if b != root && b.phys.WritingMode.flow() != m.flow() {
			continue
		}
		stack = append(stack, b.Children...)
		if b.marker != nil {
			stack = append(stack, b.marker)
		}
	}
	return list
}

// leaveFrame gives the boxes of list their computed styles back.
func leaveFrame(list []swapRec) {
	for _, b := range list {
		b.Style, b.phys = b.phys, nil
	}
}

// frameDims maps the logical size of a box in frame m to its physical size.
func frameDims(m WritingMode, w, h float64) (pw, ph float64) {
	if m.Vertical() {
		return h, w
	}
	return w, h
}

// toPhysical maps a rectangle given in the logical frame of mode m, inside a
// container of logical size cw by ch, to the physical rectangle inside the
// container's physical box (CSS Writing Modes 4 section 6.3).
func toPhysical(m WritingMode, x, y, w, h, cw, ch float64) (px, py, pw, ph float64) {
	switch m.flow() {
	case flowVLR:
		return y, x, h, w
	case flowVRL:
		return ch - y - h, x, h, w
	case flowSLR:
		return y, cw - x - w, h, w
	}
	return x, y, w, h
}

// fromPhysical is the inverse of toPhysical: pw and ph are the physical size
// of the container.
func fromPhysical(m WritingMode, px, py, w, h, pw, ph float64) (x, y, lw, lh float64) {
	switch m.flow() {
	case flowVLR:
		return py, px, h, w
	case flowVRL:
		return py, pw - px - w, h, w
	case flowSLR:
		return ph - py - h, px, h, w
	}
	return px, py, w, h
}

// mapRect moves a rectangle inside a container from frame a to frame b; cw
// and ch are the container's size in frame a, and the result is relative to
// the container as frame b sees it.
func mapRect(a, b WritingMode, x, y, w, h, cw, ch float64) (float64, float64, float64, float64) {
	if a == b || a.flow() == b.flow() {
		return x, y, w, h
	}
	px, py, pw, ph := toPhysical(a, x, y, w, h, cw, ch)
	cpw, cph := frameDims(a, cw, ch)
	return fromPhysical(b, px, py, pw, ph, cpw, cph)
}

// mapFragments returns a copy of the fragment tree of src, laid out in frame
// a, in frame b. The copy does not share fragments with src (a layout cache
// keeps src), but shares glyph runs. Scroll data and overflow extents are made
// again from the mapped geometry. The root keeps its own offset; the caller
// places it.
func (c *layoutCtx) mapFragments(src *Fragment, a, b WritingMode) *Fragment {
	if a.flow() == b.flow() {
		return src
	}
	type pair struct{ s, d *Fragment }
	root := copyFrag(src)
	root.W, root.H = frameSwap(a, b, src.W, src.H)
	mapContent(root, src, a, b)
	if a.Vertical() != b.Vertical() {
		root.islBase, root.hasIslBase = islandFirstBaseline(src, a)
	}
	stack := []pair{{src, root}}
	for len(stack) > 0 {
		pr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		s, d := pr.s, pr.d
		if len(s.Children) == 0 {
			continue
		}
		d.Children = make([]*Fragment, len(s.Children))
		for i, ch := range s.Children {
			if ch == nil {
				continue
			}
			nc := copyFrag(ch)
			nc.parent = d
			nc.X, nc.Y, nc.W, nc.H = mapRect(a, b, ch.X, ch.Y, ch.W, ch.H, s.W, s.H)
			mapContent(nc, ch, a, b)
			d.Children[i] = nc
			stack = append(stack, pair{ch, nc})
		}
	}
	// Scroll containers measure their content again in the new frame.
	stack = append(stack[:0], pair{src, root})
	for len(stack) > 0 {
		pr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for i, ch := range pr.s.Children {
			if ch != nil {
				stack = append(stack, pair{ch, pr.d.Children[i]})
			}
		}
		if pr.s.scr != nil && pr.d != root {
			c.remeasureScroll(pr.d, pr.s.scr, a, b)
		}
	}
	return root
}

// islandFirstBaseline returns how far the first baseline of a box laid out in
// the vertical frame q lies from the side its blocks start at: the middle of
// the first line's block extent, which is the central baseline vertical text
// sits on, or the line's alphabetic baseline when the text is sideways (CSS
// Writing Modes 4 section 4.3). A box without a line has its baseline on the
// edge its blocks start at (CSS Box Alignment 3 section 9.1; observed in
// browsers).
func islandFirstBaseline(src *Fragment, q WritingMode) (float64, bool) {
	type ent struct {
		f *Fragment
		y float64
	}
	stack := []ent{{src, 0}}
	for n := 0; len(stack) > 0 && n < 512; n++ {
		e := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if e.f.Kind == FragLine {
			if !q.Vertical() || e.f.Box != nil && e.f.Box.Style.TextOrientation == TextOrientationSideways {
				return e.y + e.f.baseline, true
			}
			return e.y + float64(e.f.H/2), true
		}
		for i := len(e.f.Children) - 1; i >= 0; i-- {
			if k := e.f.Children[i]; k != nil {
				stack = append(stack, ent{k, e.y + k.Y})
			}
		}
	}
	return 0, true
}

// frameSwap returns the size of a box of logical size w by h in frame a, in
// frame b.
func frameSwap(a, b WritingMode, w, h float64) (float64, float64) {
	if a.Vertical() != b.Vertical() {
		return h, w
	}
	return w, h
}

// copyFrag copies a fragment without its tree links, caches and pool state.
// The copy points at the glyph runs of the source, so the source is marked
// shared: when the pool frees it, the runs stay out of the pool and the copy
// keeps them.
func copyFrag(s *Fragment) *Fragment {
	d := new(Fragment)
	*d = *s
	s.shared = true
	d.Children, d.kids, d.parent = nil, nil, nil
	d.pooled, d.shared, d.ownKids, d.mk, d.spareRuns = false, false, false, 0, nil
	d.ovfOK, d.reachOK = false, false
	d.scr = nil
	d.absX, d.absY = 0, 0
	return d
}

// mapContent maps the content box of a fragment and its clip flags.
func mapContent(d, s *Fragment, a, b WritingMode) {
	d.padL, d.padT, d.contW, d.contH = mapRect(a, b, s.padL, s.padT, s.contW, s.contH, s.W, s.H)
	if l := s.legend; l != nil {
		m := *l
		m.gap.X, m.gap.Y, m.gap.W, m.gap.H = mapRect(a, b, l.gap.X, l.gap.Y, l.gap.W, l.gap.H, s.W, s.H)
		d.legend = &m
	}
	if a.Vertical() != b.Vertical() {
		d.clipX, d.clipY = s.clipY, s.clipX
		d.baseline, d.lastBase = d.H, d.H
	}
}

// remeasureScroll makes the scroll data of a mapped scroll container from its
// mapped geometry.
func (c *layoutCtx) remeasureScroll(f *Fragment, old *scrollData, a, b WritingMode) {
	cb := f.W
	if f.parent != nil {
		cb = f.parent.W
	}
	c.remeasureScrollIn(f, old, cb, a, b)
}

// remeasureScrollIn makes the scroll data of a mapped scroll container again;
// cb is the width percentages of its padding resolve against.
func (c *layoutCtx) remeasureScrollIn(f *Fragment, old *scrollData, cb float64, a, b WritingMode) {
	st := f.Box.Style
	if f.Box.phys != nil {
		st = f.Box.phys
	}
	e := resolveEdges(st, cb)
	room, bars := mapBarRoom(old, a, b)
	if a.flow() == flowVRL && b.flow() == flowHorizontal && room.l > 0 && old.room.l == 0 {
		// The vertical bar of a box whose blocks stack leftward is on the
		// right, as in every mode, while the frame reserved its room at the
		// frame's block end, the physical left. The blocks start at the edge
		// of the scrollport, so the content moves over by the bar's width
		// (CSS Overflow 3 section 3.4; observed in browsers).
		for _, k := range f.Children {
			if k != nil {
				k.X -= room.l
			}
		}
		room.r, room.l = room.l, 0
	}
	f.scr = makeScrollDataDir(&c.p.fpool, f, &e, room, bars, st.OverflowX, st.OverflowY, scrollsLeftward(st))
}

// mapBarRoom returns the room and the bars of a scroll container laid out in
// frame a as frame b sees them. A bar takes its room from the physical edge it
// sits on, which is not the edge of the frame it was made in: in a vertical
// mode the bar along the frame's right is the horizontal bar at the bottom
// (CSS Overflow 3 section 3.4; CSS Writing Modes 4 section 6.2). A bar that
// maps to the top, where classic scrollbars never sit, takes no room.
func mapBarRoom(old *scrollData, a, b WritingMode) (barRoom, barSet) {
	if a.flow() == b.flow() {
		return old.room, old.bars
	}
	var amt [4]float64 // frame edges: top, right, bottom, left
	var on [4]bool
	amt[1], amt[2], amt[3] = old.room.r, old.room.bottom, old.room.l
	if old.bars.v {
		switch {
		case old.room.r > 0 || old.room.l == 0:
			on[1] = true
		}
		if old.room.l > 0 {
			on[3] = true
		}
	}
	on[2] = old.bars.h
	var phys [4]float64
	var physOn [4]bool
	for i, e := range logicalEdge[a.flow()] {
		phys[e], physOn[e] = amt[i], on[i]
	}
	lb := &logicalEdge[b.flow()]
	room := barRoom{r: phys[lb[1]], bottom: phys[lb[2]], l: phys[lb[3]]}
	bars := barSet{v: physOn[lb[1]] || physOn[lb[3]], h: physOn[lb[2]]}
	return room, bars
}

// isIsland reports whether the box has its own frame: its writing mode runs
// along other axes, or against the stacking of blocks, than the frame the
// layout is in (CSS Writing Modes 4 section 7.3 for orthogonal flows).
func (c *layoutCtx) isIsland(b *Box) bool {
	return b.Style.WritingMode.flow() != c.frame.flow() && b != c.p.rootBox
}

// islandLayout lays a box out in its own frame and returns its fragment mapped
// to the container's frame. in describes the container, in the container's
// frame. The box and the boxes in its frame are read through their views while
// it runs; the box ends in the view of the container's frame again.
func (c *layoutCtx) islandLayout(b *Box, in flowIn) *Fragment {
	q, p := b.Style.WritingMode, c.frame
	sp := b.Style
	orth := !sameAxes(p, q)
	in2 := flowIn{cbX: 0, cbW: in.cbW, pctW: in.pct(), hasPct: true, cbH: in.cbH, cbHDef: in.cbHDef, forceNewBFC: true, dir: in.dir,
		shrink: in.shrink, fixedW: in.fixedW, hasFixedW: in.hasFixedW, fixedH: in.fixedH, hasFixedH: in.hasFixedH}
	if orth {
		// The inline axis of the box is the container's block axis, whose room
		// is the container's height when that is known and the initial
		// containing block's otherwise (section 7.3).
		room := c.vh
		if p.Vertical() {
			room = c.vw
		}
		if in.cbHDef && !autoContainedParent(b) {
			room = in.cbH
		} else {
			c.p.islandVP = true
			room = c.orthogonalRoom(b, room)
		}
		in2 = flowIn{cbX: 0, cbW: room, cbH: in.pct(), forceNewBFC: true, shrink: true, dir: in.dir,
			fixedW: in.fixedH, hasFixedW: in.hasFixedH, fixedH: in.fixedW, hasFixedH: in.hasFixedW}
		// A flex container measuring the content size of an item in a row asks
		// for the box's block size, the container's width, without the width the
		// box was given.
		in2.autoH = in.autoW
		// A percentage inline size of the box is a percentage of the
		// container's block size, which acts as auto while that is unknown
		// (CSS Sizing 3 section 5.2.1).
		inl := sp.Width
		if q.Vertical() {
			inl = sp.Height
		}
		in2.pctEdge, in2.hasPctEdge = in.pctE(), true
		// A block container's auto height leaves the percentage a fallback
		// size to resolve against (section 7.3.1); a flex or grid item in an
		// area not yet known has none.
		in2.cbWIndef = !in.cbHDef && inl.HasPercent() && (b.Parent == nil || b.Parent.Style.IsGridContainer() || b.Parent.Style.IsFlexContainer())
		// Its block size is a percentage of the container's inline size.
		in2.cbHDef = !in.cbWIndef
	}
	list := enterFrame(b, q, nil)
	saved := c.frame
	c.frame = q
	in2.bfc = c.p.fpool.getBFC()
	before := c.pendLens()
	out := c.layoutBlock(b, in2)
	if orth && in2.hasFixedH && b.Style.Display == DisplayTableCell {
		alignIslandCell(out.frag, b.phys.VerticalAlign.Kind)
	}
	c.p.fpool.putBFC(in2.bfc)
	c.frame = saved
	f := c.mapFragments(out.frag, q, p)
	if old := out.frag.scr; old != nil && f != out.frag {
		// The island's own scroll container: its content is measured again
		// in the container's frame like those of the boxes inside it.
		c.remeasureScrollIn(f, old, in.cbW, q, p)
	}
	c.retargetIslandPending(before, out.frag, f, q, p)
	leaveFrame(list)
	b.Style = sp
	return f
}

// alignIslandCell moves the content of a table cell of the other writing mode
// within the cell's block size, which the table gave it: the cell is laid out
// as a unit in its own frame, where the table cannot reach its content. Its
// vertical-align applies along its own block axis: top is the block start and
// bottom the block end, whichever way the blocks stack (CSS Tables 3 section
// 3.10.4; observed in browsers for every vertical and sideways mode).
// Baseline alignment leaves the content at the block start.
func alignIslandCell(f *Fragment, kind VerticalAlignKind) {
	var frac float64
	switch kind {
	case VerticalAlignMiddle:
		frac = 0.5
	case VerticalAlignBottom:
		frac = 1
	default:
		return
	}
	end := 0.0
	for _, k := range f.Children {
		if k != nil {
			end = math.Max(end, k.Y+k.H)
		}
	}
	free := f.padT + f.contH - end
	if free <= 0 {
		return
	}
	for _, k := range f.Children {
		if k != nil {
			k.Y += float64(free * frac)
		}
	}
}

// fixedLength returns the px value of a length that needs no basis.
func fixedLength(l Length) (float64, bool) {
	if l.Kind == LengthPx || l.Kind == LengthCalc && !l.HasPercent() {
		return l.Resolve(0), true
	}
	return 0, false
}

// innerBlockLimit returns the content-box block size an ancestor's own
// height gives: the fixed height, else the fixed maximum floored by the
// fixed minimum. ok is false when neither is fixed. The ancestor's style is
// read in the frame the layout is in.
func innerBlockLimit(st *Style, useHeight bool) (float64, bool) {
	adj := 0.0
	if st.BoxSizing == BoxSizingBorder {
		e := edgeSetNoPercent(st)
		adj = e.bpV()
	}
	mn, hasMin := fixedLength(st.MinHeight)
	if useHeight {
		if v, ok := fixedLength(st.Height); ok {
			// A minimum height larger than the height raises the size the
			// box has (CSS Sizing 3 section 5.1).
			if hasMin && mn > v {
				v = mn
			}
			return math.Max(0, v-adj), true
		}
	}
	mx, ok := fixedLength(st.MaxHeight)
	if !ok {
		return 0, false
	}
	if hasMin && mn > mx {
		mx = mn
	}
	return math.Max(0, mx-adj), true
}

// autoContainedParent reports whether the box's parent has an automatic
// block size under size containment. That height is the one of an empty box,
// but a box of the other writing mode inside it is still sized against the
// parent's limits and the initial containing block, as if the height were
// unknown (Writing Modes 4 section 7.3.1; observed in browsers).
func autoContainedParent(b *Box) bool {
	p := b.Parent
	return p != nil && p.Style.Contain&ContainSize != 0 && p.Style.Height.Kind == LengthAuto
}

// orthogonalRoom narrows the room a box of the other writing mode has along
// the container's block axis when that size is not known: the container's own
// maximum size, and the size of the nearest scroll container above it, count
// as well as the initial containing block (Writing Modes 4 section 7.3.1).
func (c *layoutCtx) orthogonalRoom(b *Box, room float64) float64 {
	p := b.Parent
	if p == nil {
		return room
	}
	// A block container whose block size is fixed gives the box that much
	// room, so the size it measures to agrees with the one it is laid out in.
	// A grid or flex container sizes its items by their contributions to
	// tracks and lines, which are not bounded by its own size.
	if v, ok := innerBlockLimit(p.Style, !p.Style.IsGridContainer() && !p.Style.IsFlexContainer()); ok {
		room = math.Min(room, v)
	}
	for a, n := p, 0; a != nil && n < 64; a, n = a.Parent, n+1 {
		st := a.Style
		if st.OverflowY == OverflowVisible || st.OverflowY == OverflowClip {
			continue
		}
		if v, ok := innerBlockLimit(st, true); ok {
			room = math.Min(room, v)
		}
		break
	}
	return room
}

// retargetIslandPending moves the absolutely positioned boxes the island left
// waiting for a containing block outside it into the container's frame: the
// static position, measured in the island's frame from the fragment src, is
// mapped to the mapped fragment dst, which becomes the holder. Without it the
// boxes would be placed with coordinates of another frame (CSS Writing Modes
// 4 section 7.3; CSS Position 3 section 3.1).
func (c *layoutCtx) retargetIslandPending(before []int, src, dst *Fragment, q, p WritingMode) {
	for li := range c.pend {
		if li >= len(before) {
			break
		}
		list := c.pend[li]
		for k := before[li]; k < len(list); k++ {
			pd := &list[k]
			hx, hy := fragOffsetWithin(pd.holder, src)
			lx, ly := hx+pd.relX, hy+pd.relY
			x, y, _, _ := mapRect(q, p, lx, ly, 0, 0, src.W, src.H)
			// The box grows from the static point toward the end of its
			// inline and block axes, which may point left or up in the
			// container's frame: find the corner the point is.
			r := 0.0
			if pd.rtl {
				r = 1
			}
			rx, ry, _, _ := mapRect(q, p, lx-r, ly, 1, 1, src.W, src.H)
			pd.holder, pd.relX, pd.relY = dst, x, y
			pd.rtl, pd.sbottom = x >= rx+0.5, y >= ry+0.5
		}
	}
}

// layoutIsland places a box of another frame in its container like a replaced
// block of the size its own layout comes to (section 7.3: the box does not
// stretch, and its margins do not collapse with its neighbours').
func (c *layoutCtx) layoutIsland(b *Box, in flowIn) blockOut {
	e := resolveEdges(b.Style, in.pct())
	f := c.islandLayout(b, in)
	bw := f.W
	ml := e.ml
	free := in.cbW - bw - e.ml - e.mr
	switch {
	case e.mlAuto && e.mrAuto && !in.shrink:
		if free > 0 {
			ml = free / 2
		}
	case e.mlAuto && !in.shrink:
		ml = free
		if ml < 0 {
			ml = 0
		}
	}
	by := in.y + in.strut.add(e.mt).sum()
	bx := in.cbX + ml
	f.hasBase, f.baseline, f.lastBase = true, f.H, f.H
	if c.frame.flow() == flowVLR && !b.Style.WritingMode.Vertical() {
		// A box without a baseline along this axis has one synthesized on its
		// line-under edge, which is the left side where blocks stack rightward
		// (CSS Box Alignment 3 section 9.1; observed in browsers).
		f.baseline = 0
	}
	f.absX, f.absY = bx, by
	b.dirty, b.sub = false, false
	return blockOut{frag: f, x: bx, topY: by, botY: by + f.H, endStrut: marginStrut{}.add(e.mb)}
}

// islandIntrinsic returns the inline size of the content box of a box of
// another frame: its physical width does not depend on the room it is given
// in the container's inline direction.
func (c *layoutCtx) islandIntrinsic(b *Box) float64 {
	w, _, _ := c.islandMeasure(b)
	return w
}

// islandMeasure lays a box of another frame out as islandIntrinsic does and
// returns the inline size of its content box and where its first baseline lies
// (see Fragment.islBase).
func (c *layoutCtx) islandMeasure(b *Box) (w, base float64, hasBase bool) {
	c.p.islandVP = true
	// Measuring: percentages of the container's size act as auto.
	// A percentage margin or padding is cyclic with the size measured here and
	// counts as zero (CSS Sizing 3 section 5.2.1).
	in := flowIn{bfc: c.p.fpool.getBFC(), cbW: c.vw, cbH: c.vh, shrink: true, cbWIndef: true, hasPct: true}
	if c.frame.Vertical() {
		in.cbW, in.cbH = c.vh, c.vw
	}
	if c.hasIslandRoom {
		in.cbH, in.cbHDef = c.islandRoom, true
	}
	f := c.islandLayout(b, in)
	c.p.fpool.putBFC(in.bfc)
	e := edgeSetNoPercent(b.Style)
	return math.Max(0, f.W-e.bpH()), f.islBase, f.hasIslBase
}

// islandContentWidth returns the physical width the content of an orthogonal
// box needs when its own width is left out: the content size of a flex item
// whose main axis is the box's block axis (CSS Flexbox 1 section 9.2 step 3).
func (c *layoutCtx) islandContentWidth(b *Box) float64 {
	c.p.islandVP = true
	in := flowIn{bfc: c.p.fpool.getBFC(), cbW: c.vw, cbH: c.vh, shrink: true, cbWIndef: true, autoW: true, hasPct: true}
	if c.frame.Vertical() {
		in.cbW, in.cbH = c.vh, c.vw
	}
	if c.hasIslandRoom {
		in.cbH, in.cbHDef = c.islandRoom, true
	}
	f := c.islandLayout(b, in)
	c.p.fpool.putBFC(in.bfc)
	e := edgeSetNoPercent(b.Style)
	return math.Max(0, f.W-e.bpH())
}

// scrollsLeftward reports whether the content of a scroll container in
// physical coordinates starts at its right edge: a right-to-left line, or
// blocks that stack leftward in a vertical mode (CSS Overflow 3 section 2.2;
// CSS Writing Modes 4 section 7.4).
func scrollsLeftward(st *Style) bool {
	if st.WritingMode.Vertical() {
		return st.WritingMode.blocksLeftward()
	}
	return st.Direction == DirectionRTL
}

// layoutVerticalRoot lays the root element out in the logical frame of its
// writing mode, which the viewport takes from it (CSS Writing Modes 4 section
// 3.1.1), and returns its fragment in physical coordinates: the initial
// containing block's inline size is the viewport's height and its block size
// the viewport's width.
func (c *layoutCtx) layoutVerticalRoot(rm WritingMode) blockOut {
	b := c.p.rootBox
	list := enterFrame(b, rm, nil)
	c.frame = rm
	in := flowIn{bfc: c.p.fpool.getBFC(), cbW: c.vh, cbH: c.vw, cbHDef: true}
	out := c.layoutBlock(b, in)
	c.p.fpool.putBFC(in.bfc)
	c.frame = WritingModeHorizontalTb
	f := c.mapFragments(out.frag, rm, WritingModeHorizontalTb)
	x, y, _, _ := toPhysical(rm, out.x, out.topY, out.frag.W, out.frag.H, c.vh, c.vw)
	leaveFrame(list)
	_, ph := frameDims(rm, out.frag.W, out.frag.H)
	f.absX, f.absY = x, y
	c.p.vlog = &vlogRoot{frag: out.frag, x: out.x, y: out.topY}
	return blockOut{frag: f, x: x, topY: y, botY: y + ph, endStrut: out.endStrut}
}

// turnMatrix maps the local frame of a text fragment in a vertical mode, in
// which its line runs left to right from the origin, to the page: lines turn a
// quarter clockwise, or counter-clockwise in sideways-lr (CSS Writing Modes 4
// section 5.1). x, y, w and h are the physical box of the fragment.
func turnMatrix(m WritingMode, x, y, w, h float64) Matrix {
	if m.flow() == flowSLR {
		return Matrix{0, -1, 1, 0, x, y + h}
	}
	return Matrix{0, 1, -1, 0, x + w, y}
}

// paintVerticalText paints a text fragment of a vertical mode: the glyphs are
// painted as in a horizontal line in a local frame that is turned into place.
func (q *painter) paintVerticalText(op *paintOp) {
	f := op.f
	st := f.Box.Style
	if skipVisible(st) {
		return
	}
	seq := int(q.seq[f.Node])
	m := turnMatrix(st.WritingMode, op.x, op.y, f.W, f.H)
	if q.l.PushTransform(q.uid(f.Node, partTextTurn, seq), m) != nil {
		return
	}
	lf := *f
	lf.W, lf.H = f.H, f.W
	if st.WritingMode == WritingModeVerticalRl || st.WritingMode == WritingModeVerticalLr {
		lf.Runs = splitUpright(f, st.TextOrientation)
	}
	lo := *op
	lo.f, lo.x, lo.y = &lf, 0, 0
	q.vcut, q.vcutOK = q.ellipsisCut(f)
	q.vcutSet = true
	q.paintTextLine(&lo)
	q.vcutSet = false
	_ = q.l.PopTransform()
}

// uprightMatrix turns the local frame back about (cx, cy), undoing the quarter
// turn of the line (a clockwise turn; sideways-lr turns the other way, but
// upright text exists there only for text-orientation: upright, which turns
// the same glyphs back by the same angle either way).
func uprightMatrix(cx, cy float64) Matrix {
	return Matrix{0, -1, 1, 0, cx - cy, cx + cy}
}

// uprightRune reports whether text-orientation puts the character upright in a
// vertical line. In mixed orientation these are the characters whose Unicode
// Vertical_Orientation is U or Tu: CJK ideographs, kana, Hangul, the fullwidth
// forms, CJK punctuation and most symbols (UAX 50); everything else turns with
// the line.
func uprightRune(r rune, o TextOrientation) bool {
	switch o {
	case TextOrientationUpright:
		return r >= 0x20
	case TextOrientationSideways:
		return false
	}
	switch {
	case r < 0xA7:
		return false
	case r == 0xA7, r == 0xA9, r == 0xAE, r == 0xB1, r >= 0xBC && r <= 0xBE, r == 0xD7, r == 0xF7:
		return true
	case r < 0x1100:
		return r >= 0x2190 && r <= 0x2BFF && !(r >= 0x2300 && r <= 0x23FF)
	case r <= 0x11FF, r >= 0x2E80 && r <= 0x2FDF, r >= 0x2FF0 && r <= 0x303F:
		return true
	case r >= 0x3040 && r <= 0xA4CF, r >= 0xA960 && r <= 0xA97F, r >= 0xAC00 && r <= 0xD7FF, r >= 0xF900 && r <= 0xFAFF:
		return true
	case r == 0xFF0D, r >= 0xFF1C && r <= 0xFF1E:
		// The fullwidth hyphen-minus, less-than, equals and greater-than
		// signs turn with the line (UAX 50 gives them the rotated orientation).
		return false
	case r >= 0xFE10 && r <= 0xFE1F, r >= 0xFE30 && r <= 0xFE6F, r >= 0xFF00 && r <= 0xFF60, r >= 0xFFE0 && r <= 0xFFE6:
		return true
	case r >= 0x1B000 && r <= 0x1B2FF, r >= 0x1F100 && r <= 0x1FAFF, r >= 0x20000 && r <= 0x3FFFF:
		return true
	}
	return false
}

// splitUpright returns the glyph runs of a text fragment of a vertical line cut
// where the orientation of the characters changes, upright runs flagged. The
// runs share their glyph arrays with the fragment's.
func splitUpright(f *Fragment, o TextOrientation) []*GlyphRun {
	var out []*GlyphRun
	for _, r := range f.Runs {
		if r.tcy > 0 {
			// A combined cell is one upright character.
			t := *r
			t.upright = true
			out = append(out, &t)
			continue
		}
		n := len(r.Glyphs)
		start := 0
		var cur bool
		for i := 0; i <= n; i++ {
			up := false
			if i < n {
				cl := r.Clusters[i]
				if cl >= 0 && cl < len(f.Text) {
					ch, _ := utf8.DecodeRuneInString(f.Text[cl:])
					up = uprightRune(ch, o)
				}
			}
			if i == start {
				cur = up
				continue
			}
			if i < n && up == cur {
				continue
			}
			t := *r
			t.Glyphs, t.Advances, t.Clusters = r.Glyphs[start:i], r.Advances[start:i], r.Clusters[start:i]
			if r.OffsetX != nil {
				t.OffsetX, t.OffsetY = r.OffsetX[start:i], r.OffsetY[start:i]
			}
			t.upright = cur
			out = append(out, &t)
			start, cur = i, up
		}
	}
	return out
}

// textAlong returns how far along its line a point lies from the start of a
// text fragment, given its offset from the fragment's top-left corner.
func textAlong(f *Fragment, dx, dy float64) float64 {
	if f.Box == nil {
		return dx
	}
	switch f.Box.Style.WritingMode.flow() {
	case flowVRL, flowVLR:
		return dy
	case flowSLR:
		return f.H - dy
	}
	return dx
}

// blockEdges returns the physical sides a box of the writing mode starts and
// ends its blocks at: the top and bottom, or the right and left, or the left
// and right sides (CSS Writing Modes 4 section 6.2).
func blockEdges(m WritingMode) (start, end Edge) {
	switch m.flow() {
	case flowVRL:
		return EdgeRight, EdgeLeft
	case flowVLR, flowSLR:
		return EdgeLeft, EdgeRight
	}
	return EdgeTop, EdgeBottom
}

// fragBlockBorder returns the border at the block start (or end) of a box
// fragment laid out in the logical frame of mode frame. While a layout runs
// the box's style is already a view of that frame; afterwards it is the
// computed style, whose physical sides are mapped here.
func fragBlockBorder(f *Fragment, first bool, frame WritingMode) (float64, BorderStyle) {
	st := f.Box.Style
	s, e := EdgeTop, EdgeBottom
	if f.Box.phys == nil {
		s, e = blockEdges(frame)
	}
	if !first {
		s = e
	}
	return st.BorderWidth[s], st.BorderStyle[s]
}

// inlineEdges returns the physical sides a left-to-right line of the writing
// mode starts and ends at.
func inlineEdges(m WritingMode) (start, end Edge) {
	switch m.flow() {
	case flowVRL, flowVLR:
		return EdgeTop, EdgeBottom
	case flowSLR:
		return EdgeBottom, EdgeTop
	}
	return EdgeLeft, EdgeRight
}

// zeroEdgeCorners squares the two corners of a side: the radii are ordered
// top-left, top-right, bottom-right, bottom-left, each as a horizontal and a
// vertical radius.
func zeroEdgeCorners(r *Radii, e Edge) {
	a, b := int(e), (int(e)+1)%4
	// side e runs from corner e to corner e+1 (top: tl, tr)
	for _, c := range [2]int{a, b} {
		r[2*c], r[2*c+1] = 0, 0
	}
}

// logicalSizeName returns the physical size property a logical one stands for
// in a writing mode (CSS Logical 1 section 3): inline-size is the width in a
// horizontal mode and the height in a vertical one.
func logicalSizeName(name string, mode WritingMode) (string, bool) {
	var axis, pre string
	switch {
	case hasPrefix(name, "min-"):
		pre, name = "min-", name[4:]
	case hasPrefix(name, "max-"):
		pre, name = "max-", name[4:]
	}
	switch name {
	case "inline-size", "block-size":
		axis = name
	default:
		return "", false
	}
	if (axis == "inline-size") != mode.Vertical() {
		return pre + "width", true
	}
	return pre + "height", true
}

// orthogonalLimitChanged reports whether a change of style moves the limits
// orthogonalRoom reads from an ancestor: its block size limit, the limit it
// gives as a scroll container, or whether it is one.
func orthogonalLimitChanged(a, b *Style) bool {
	if a == nil || b == nil {
		return true
	}
	if a.OverflowY != b.OverflowY || a.WritingMode != b.WritingMode {
		return true
	}
	for _, h := range [2]bool{false, true} {
		v1, ok1 := innerBlockLimit(a, h)
		v2, ok2 := innerBlockLimit(b, h)
		if ok1 != ok2 || v1 != v2 {
			return true
		}
	}
	return false
}

// markIslandsBelow marks the boxes below b whose writing mode differs in flow
// from their container's. Their room along the container's block axis comes
// from the ancestors' sizes (section 7.3.1), and the layout of the boxes
// between is kept by caches that do not see those sizes.
func (p *Page) markIslandsBelow(b *Box) {
	stack := append(p.islandStack[:0], b.Children...)
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x.Parent != nil && x.Style != nil && x.Parent.Style != nil && x.Style.WritingMode.flow() != x.Parent.Style.WritingMode.flow() {
			x.markDirty()
		}
		stack = append(stack, x.Children...)
	}
	p.islandStack = stack[:0]
}

// uprightBidiText returns the paragraph text as the bidirectional algorithm
// reads it: the characters of upright text in a vertical mode are all strong
// left to right (CSS Writing Modes 4 section 5.1), so each is replaced by a
// left-to-right letter of the same encoded length, and the neutrals between
// two such runs resolve to left to right too. Offsets stay those of ps.
func uprightBidiText(pa *para, ps string) string {
	var b []byte
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || it.st == nil || !it.st.WritingMode.Vertical() || it.st.TextOrientation != TextOrientationUpright {
			continue
		}
		if b == nil {
			b = []byte(ps)
		}
		for j := it.s; j < it.e && j < len(b); {
			_, n := utf8.DecodeRuneInString(ps[j:])
			if n == 1 && (b[j] < 0x20 || b[j] == 0x7F) {
				j++
				continue
			}
			letter := [...][]byte{1: {'a'}, 2: {0xC3, 0xA9}, 3: {0xE4, 0xB8, 0x80}, 4: {0xF0, 0x90, 0x80, 0x80}}[n]
			if j+n > len(b) {
				break
			}
			copy(b[j:], letter)
			j += n
		}
	}
	if b == nil {
		return ps
	}
	return string(b)
}
