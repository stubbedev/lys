package onerender

import (
	"context"
	"math"
)

// splitPt is the top-left corner, in formatting context coordinates, of the
// first block laid out inside an inline box that the block splits.
type splitPt struct {
	node NodeID
	x, y float64
}

// flowIn is what a block gets from the formatting context it sits in.
type flowIn struct {
	bfc       *bfcState
	cbX, cbW  float64 // containing block content box, inline axis, in bfc coordinates
	cbH       float64
	cbHDef    bool
	cbCell    bool    // the containing block is a table cell
	y         float64 // flow cursor: where the previous sibling ended
	strut     marginStrut
	dir       Direction // direction of the containing block
	fixedW    float64
	hasFixedW bool
	fixedH    float64
	hasFixedH bool
	// fixedHIndef says the fixed height is not definite for the percentage
	// heights of the descendants: a flex item whose main size comes from
	// content in a column container of indefinite height (CSS Flexbox 1
	// section 9.8).
	fixedHIndef bool
	shrink      bool // size an auto width to fit its content
	cbWIndef    bool // the containing block width is being measured (percentages act as auto)
	forceNewBFC bool
	// semiStretch marks a form control or gauge whose absolutely positioned
	// box fills the space between its insets on an axis whose size is auto,
	// as a block would (CSS Position 3 section 5.5).
	semiStretch bool
	// split holds where the blocks before this one, that sit inside inline
	// boxes, started: the first piece of such a box ends up there when
	// nothing before the block shares its line (CSS 2.2 section 9.2.1.1).
	split []splitPt
	// pctW is the width percentages resolve against when it differs from the
	// room available (an absolutely positioned box between two offsets).
	pctW   float64
	hasPct bool
	// absPct marks pctW as an absolutely positioned box's containing block
	// width; elsewhere pctW is only the width floats leave, which a replaced
	// box's percentages do not resolve against.
	absPct bool
	// pctEdge is the width percentage margins and paddings resolve against
	// when it differs from that of the box's width: a box of the other writing
	// mode takes them from the container's inline size, its width from the
	// container's block size (Writing Modes 4 section 7.3).
	pctEdge    float64
	hasPctEdge bool
	// autoH makes the block lay out as if its height were auto, so a flex
	// container can measure the content height of an item.
	autoH bool
	// autoW is autoH for the width: an orthogonal box measured for the size of
	// its block axis.
	autoW bool
	// absorbTop drops the box's top margin: clearance on an ancestor already
	// accounted for it (CSS 2.2 section 8.3.1, margins adjoining a cleared box).
	absorbTop bool
	// adjFloats says the floats placed just before this box, by boxes whose
	// margins all collapsed through them, are adjoining its top margin.
	adjFloats bool
	// ratioFromH makes a replaced box with auto sizes take the height
	// fixedH and the width its ratio gives (a grid item stretched in the
	// block axis only; CSS Grid 2 section 6.2).
	ratioFromH bool
	// ratioFromW is the same for a box stretched in the inline axis only: it
	// takes the width fixedW and the height its ratio gives.
	ratioFromW bool
	// first carries the ::first-line and ::first-letter styles a parent
	// hands to its first in-flow block child.
	first firstStyles
	// trim says which sides of this box's first and last formatted lines an
	// ancestor's text-box-trim reaches (CSS Inline 3 section 6.1).
	trim TextBoxTrim
	// mtrim says which of the box's top and bottom margins an ancestor's
	// margin-trim discards (sideTop and sideBottom; CSS Box 4 section 3.3).
	mtrim uint8
	// prevLine is where the last line before this box ends, when the block
	// above ends with one and nothing but empty space lies between.
	prevLine    float64
	hasPrevLine bool
}

// pct returns the width percentages of the box's width, margins and paddings
// resolve against.
func (in *flowIn) pct() float64 {
	if in.hasPct {
		return in.pctW
	}
	return in.cbW
}

// pctE returns the width percentages of margins and paddings resolve against.
func (in *flowIn) pctE() float64 {
	if in.hasPctEdge {
		return in.pctEdge
	}
	return in.pct()
}

// blockOut is the result of laying out one block.
type blockOut struct {
	frag     *Fragment
	x, topY  float64 // border box top-left in the bfc coordinates of the caller
	botY     float64
	endStrut marginStrut
	// endKind says how the block ends for what follows it: with a line that
	// ends at endY, as space the line before it can be seen through, or as
	// something that hides what is above (the zero value).
	endKind uint8
	endY    float64
	through bool
	cleared bool
}

const (
	endLine uint8 = iota + 1
	endPass
)

// layoutCache keeps the last result of a block so an unchanged subtree is
// not laid out again. Offsets are relative to the flow position it was laid
// out at, so the result can be placed anywhere.
type layoutCache struct {
	valid    bool
	key      cacheKey
	frag     *Fragment
	dx, dTop float64
	dBot     float64
	endStrut marginStrut
	dEnd     float64
	endKind  uint8
	through  bool
	cleared  bool
	// hFree marks a layout whose height came from its content alone, so the
	// same layout serves a later request that fixes the height to what it came
	// to (a flex or grid item measured, then placed); hSpec marks a layout
	// whose height came from the style and serves a request that fixes the
	// same height. pctDep marks a layout
	// that ignored a percentage because its basis was indefinite: a definite
	// height would have changed it.
	hFree, hSpec, pctDep, hUse bool
	// zeroPct marks a layout in which a percentage height inside a table cell
	// counted as 0 until the cell's final height is known.
	zeroPct bool
	// softPct marks a layout that left a percentage height unresolved; a
	// table cell with a height of its own lays out again to resolve it.
	softPct bool
	floats  []floatRec // floats added to the shared formatting context, relative to (cbX, y)
	pending []pendingPos
}

type cacheKey struct {
	cbW, cbH, fixedW, fixedH                                 float64
	cbHDef, hasFixedW, hasFixedH, fixedHIndef, shrink, indef bool
	strut                                                    marginStrut
	dir                                                      Direction
	pctW, pctE                                               float64
	autoH                                                    bool
	bars                                                     barSet
	// sub hashes the tracks a parent grid imposes on a subgrid.
	sub uint64
	// wa is the parent's -webkit- text-align, which moves block children.
	wa    WebkitAlign
	first firstStyles
	trim  TextBoxTrim
	mtrim uint8
	// prevRel is the distance from the box's start to the end of the line
	// above it (see flowIn.prevLine).
	hasPrev bool
	prevRel float64
	// hg is the pass of hints the layout was made in (0 for none).
	hg uint64
	// qfill is the height the quirks-mode fill gave the box (0 for none).
	qfill float64
}

// pendingPos is an absolutely positioned box waiting for its containing
// block to be known.
type pendingPos struct {
	box        *Box
	holder     *Fragment
	relX, relY float64
	fixed      bool
	// rtl marks a static position measured from the right edge.
	rtl bool
	// sbottom marks a static position measured from the bottom edge: the
	// box's block axis runs upward there.
	sbottom bool
	// sx and sy place a flex container's absolutely positioned child inside
	// its static-position rectangle.
	sx, sy staticAlign
	// grid carries the grid area of a child of a grid container.
	grid *gridAbs
	// ap is set while an anchored box is placed in one of its position
	// options.
	ap *anchorPlace
	// waited marks an anchored box that was already put behind the boxes
	// registered while its round was placed.
	waited bool
	// inl is the positioned inline box that is the containing block of the
	// box when it sits inside an atomic inline that the inline box encloses;
	// the box is placed once the lines holding that inline box are known.
	inl *Box
}

// staticAlign positions a box inside a static-position rectangle of the
// given size along one axis: frac 0 puts it at the start, 1 at the end. A
// safe alignment falls back to the start when the box does not fit.
type staticAlign struct {
	set, safe  bool
	frac, size float64
}

// offsetIn is offset for a box whose containing block spans lo to hi along
// the axis, starting from origin. A safe alignment only falls back to the start
// where the box would overflow what it is aligned within; when that is the
// containing block, not the flex container the static position comes from, a
// box that stays inside the block keeps its alignment (CSS Box Alignment 3
// section 4.4; CSS Flexbox 1 section 4.1).
func (s staticAlign) offsetIn(boxSize, origin, lo, hi float64) float64 {
	if free := s.size - boxSize; free < 0 && s.safe && s.frac != 0 {
		if at := origin + float64(free*s.frac); at >= lo && at+boxSize <= hi {
			return float64(free * s.frac)
		}
	}
	return s.offset(boxSize)
}

func (s staticAlign) offset(boxSize float64) float64 {
	free := s.size - boxSize
	if free < 0 && s.safe {
		return 0
	}
	return float64(free * s.frac)
}

type layoutCtx struct {
	p *Page
	// atomCB is the positioned inline box around the atomic inline being
	// laid out, which absolutely positioned boxes inside it have as their
	// containing block (CSS 2.2 section 10.1, item 4). A positioned block
	// inside the atomic inline ends it.
	atomCB *Box
	// aidx indexes the anchors of the containing block whose positioned
	// boxes are being placed.
	aidx *anchorIndex
	// parFloats names the floats of the multi-column container being laid out
	// that a column end pushed on while the content around them kept its
	// column: they sit where they would, but nothing flows around them.
	parFloats map[*Box]*Box
	// clamped counts the line-clamped blocks being laid out around the
	// current one.
	clamped int
	// clampBuf is scratch for the clamp points of a container.
	clampBuf []clampPoint
	// ell is the block overflow ellipsis the line-clamp container being laid
	// out a second time asks for, ellAsk the request its first pass made, and
	// inClamp counts the clamp containers around the current block.
	ell     *ellDirective
	ellAsk  ellDirective
	inClamp int
	// balSeen notes that a text-wrap: balance paragraph met a line-clamp
	// container's first pass; balOn then lays the container out again with
	// balancing on. balOwner and balLines say which paragraph the first pass
	// cut and after how many lines, and balMemo keeps each paragraph's result
	// so that every later pass of the container breaks it the same way.
	balSeen, balOn bool
	balOwner       *Box
	balLines       int
	balMemo        map[*Box]balanceMemo
	// lastLine is where the last line laid out ends in the flow of the block
	// being laid out, when space alone separates it from the next sibling.
	lastLine    float64
	hasLastLine bool
	// frame is the writing mode of the logical frame the layout is in.
	frame WritingMode
	// islandRoom is the block-axis room a grid gives a box of the other
	// writing mode while it measures the box, when the rows it lies in are
	// definite; hasIslandRoom says it applies.
	islandRoom float64
	// rowArea is the height of the area a grid stretches into while its
	// parent measures it, where the parent's rows are known.
	rowArea map[*Box]float64
	// basisBox is a grid item whose percentage heights resolve against the
	// definite height basisH of its grid area while the columns are measured.
	basisBox      *Box
	basisH        float64
	hasIslandRoom bool
	fonts         *fontSet
	vw, vh        float64
	depth         int
	// beside counts the boxes whose width is being retried beside floats, so
	// nested retries stay bounded.
	beside int
	// inCols counts the column strips being laid out.
	inCols int
	pend   [][]pendingPos // one list per open containing block, outermost first
	// pieceBoxes are boxes made for the pieces of blocks split around column
	// spanners while in a logical frame; they take their computed style back
	// when the layout of the columns is done.
	pieceBoxes []*Box
	// splitDist holds, for the pieces of a block with a height that a column
	// spanner splits, what the pieces share of it.
	splitDist map[*Box]*pieceDist
	// pendFix marks the lists whose box also contains fixed boxes.
	pendFix []bool
	ts      *textState
	lim     Limits
	// fq holds floats that came before their container's top margin edge was
	// settled; flushFloats places them once a box fixes that edge.
	fq    []queuedFloat
	fqAlt []queuedFloat
	// pulls lists the floats set in blocks that margins collapsed through,
	// which a box making a formatting context may still move (see
	// pullShifted).
	pulls []pullRec
	// barBox and barSt hand the scrollbars to show to the layout of one box.
	barBox *Box
	barSt  barSet
	// vl is the room the viewport gives a scrollbar on its left side.
	vl float64
	// sub hands the tracks of a parent grid to the subgrid laid out next.
	sub map[*Box]*[2]subAxis
	// subShim holds the baseline shim a grid worked out for the items of its
	// subgrids, which share its rows: the subgrid's own layout applies it.
	subShim map[*Box]float64
	// gridWork counts the measuring layouts of grid items in one pass; see
	// gridMeasureBudget.
	gridWork int
	// work counts box layouts and intrinsic measurements done in this pass.
	work int
	// ctx is the caller's context, polled as the work goes on; err is set
	// once it is done, after which every box lays out empty so the pass
	// unwinds quickly. halted is the same for the work limit.
	ctx    context.Context
	err    error
	halted bool
	polls  int
	// indef counts the percentages ignored for want of a definite basis, so a
	// cached layout can tell whether it depended on one.
	indef int
	// hUse counts the percentages of the containing block's height looked at.
	hUse int
	// zeroPct counts the percentage heights taken as 0 for a table cell's
	// first layout.
	zeroPct int
	// softPct counts the percentage heights left unresolved for lack of a
	// basis, which a table cell with a height of its own resolves.
	softPct int
	// hints are the rooms outer columns leave nested multi-column containers
	// (see mcHint); hintGen names the pass that uses them, so a layout made
	// under other hints is not taken from the cache.
	hints   map[*Box]mcHint
	hintGen uint64
	// retries counts the extra passes containers made for hints.
	retries int
}

// pullRec names the floats floats[k0:k1] of bfc and their fragments, which
// sit in the children of holder.
type pullRec struct {
	holder *Fragment
	bfc    *bfcState
	k0, k1 int
	kids   []*Fragment
}

// shift moves the floats of r down by d.
func (r *pullRec) shift(d float64) {
	for k := r.k0; k < r.k1 && k < len(r.bfc.floats); k++ {
		r.bfc.floats[k].move(0, d)
	}
	for _, f := range r.kids {
		f.absY += d
		f.Y += d
	}
}

// flushFloats places the floats waiting for a settled top edge at y.
func (c *layoutCtx) flushFloats(y float64) {
	if len(c.fq) == 0 {
		return
	}
	q := c.fq
	c.fq, c.fqAlt = c.fqAlt[:0], nil
	for i := range q {
		at := y
		if q[i].stamped {
			at = q[i].y
		}
		c.placeFloat(q[i].holder, q[i].box, q[i].in, at)
		if q[i].closed {
			// The block that held it is finished and has converted its
			// children already, so the float's offsets are made here.
			h := q[i].holder
			k := h.Children[len(h.Children)-1]
			k.parent = h
			k.X, k.Y = k.absX-h.absX, k.absY-h.absY
		}
	}
	c.fqAlt = q[:0]
}

// edgeSet is the resolved box edges of a box for one containing block width.
type edgeSet struct {
	mt, mr, mb, ml                 float64
	mtAuto, mrAuto, mbAuto, mlAuto bool
	bt, br, bb, bl                 float64
	pt, pr, pb, pl                 float64
	// legend is how much of bt a fieldset's legend adds to the border.
	legend float64
}

func (e edgeSet) bpH() float64 { return e.bl + e.br + e.pl + e.pr }
func (e edgeSet) bpV() float64 { return e.bt + e.bb + e.pt + e.pb }

func resolveEdges(st *Style, cbW float64) edgeSet {
	var e edgeSet
	if cbW < 0 || math.IsNaN(cbW) {
		cbW = 0
	}
	m := func(l Length) (float64, bool) {
		if l.Kind == LengthAuto {
			return 0, true
		}
		return l.Resolve(cbW), false
	}
	e.mt, e.mtAuto = m(st.Margin[EdgeTop])
	e.mr, e.mrAuto = m(st.Margin[EdgeRight])
	e.mb, e.mbAuto = m(st.Margin[EdgeBottom])
	e.ml, e.mlAuto = m(st.Margin[EdgeLeft])
	pad := func(l Length) float64 {
		v := l.Resolve(cbW)
		if v < 0 {
			return 0
		}
		return v
	}
	e.pt, e.pr, e.pb, e.pl = pad(st.Padding[EdgeTop]), pad(st.Padding[EdgeRight]), pad(st.Padding[EdgeBottom]), pad(st.Padding[EdgeLeft])
	e.bt, e.br, e.bb, e.bl = borderUsed(st, EdgeTop), borderUsed(st, EdgeRight), borderUsed(st, EdgeBottom), borderUsed(st, EdgeLeft)
	return e
}

func borderUsed(st *Style, side Edge) float64 {
	if st.BorderStyle[side] == BorderNone || st.BorderStyle[side] == BorderHidden {
		return 0
	}
	return st.BorderWidth[side]
}

// isBFCRoot reports whether a box establishes a block formatting context
// (CSS 2.2 section 9.4.1; CSS Display 3 flow-root; CSS Overflow 3).
func isBFCRoot(b *Box, isRoot bool) bool {
	st := b.Style
	if isRoot || b.Atomic || b.OutOfFlow {
		return true
	}
	if b.Anonymous && b.Parent != nil && b.Parent.rubyCol {
		return true
	}
	if b.Node != NoNode && b.Kind == BoxBlock && isFieldsetTag(b) {
		return true
	}
	if multicolApplies(b) {
		return true
	}
	if b.Parent != nil && b.Kind == BoxBlock && st.WritingMode != b.Parent.Style.WritingMode {
		// A block container whose writing mode differs from its parent's is an
		// independent formatting context, even when both stack blocks the same
		// way (CSS Writing Modes 4 section 3.1).
		return true
	}
	if b.stepped() {
		// A box with a block-step-size establishes an independent formatting
		// context (CSS Rhythmic Sizing 1 section 3.1).
		return true
	}
	if st.Clamp {
		// A line-clamp container is an independent formatting context (CSS
		// Overflow 4 section 5.3).
		switch st.Display {
		case DisplayBlock, DisplayListItem:
			return true
		}
	}
	if st.Flex.AlignContent.Kind != AlignNormal && (st.Display == DisplayBlock || st.Display == DisplayListItem) {
		// A block container whose align-content is not normal lays its content
		// out in its own formatting context (CSS Box Alignment 3 section 5.1).
		return true
	}
	if st.Contain&(ContainLayout|ContainPaint|containQuery) != 0 {
		// Layout and paint containment make the box an independent formatting
		// context (CSS Containment 2 sections 3.2 and 3.3).
		return true
	}
	switch st.Display {
	case DisplayRubyText, DisplayRubyBase:
		// Ruby bases and annotations are independent formatting contexts (CSS
		// Ruby 1 section 3.1).
		return true
	case DisplayFlowRoot, DisplayInlineBlock, DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid, DisplayTable, DisplayInlineTable, DisplayTableCell, DisplayTableCaption:
		return true
	}
	if !b.ovProp && ((st.OverflowX != OverflowVisible && st.OverflowX != OverflowClip) || (st.OverflowY != OverflowVisible && st.OverflowY != OverflowClip)) {
		return true
	}
	return false
}

// renderedLegend returns the legend child that is drawn in a fieldset's
// border: the first legend child that is neither floated nor positioned.
func renderedLegend(b *Box, t *Tree) *Box {
	for _, ch := range b.Children {
		if ch.Node != NoNode && t.Tag(ch.Node) == "legend" && !ch.OutOfFlow && ch.Kind == BoxBlock {
			return ch
		}
	}
	return nil
}

func clampSize(v, min, max float64) float64 {
	if v > max {
		v = max
	}
	if v < min {
		v = min
	}
	return v
}

// specifiedSize resolves a height value (or a flex basis along a column) to
// the size of the box that box-sizing refers to. ok is false for auto,
// keywords that need content, and percentages without a definite basis.
// A percentage counts as a use of the containing block's height, which a
// cached layout needs to know.
func (c *layoutCtx) specifiedSize(l Length, basis float64, basisDef bool) (float64, bool) {
	if l.HasPercent() {
		c.hUse++
		if !basisDef {
			c.indef++
		}
	}
	return c.specifiedSizeW(l, basis, basisDef)
}

// specifiedSizeW is specifiedSize for widths, whose basis is part of every
// cache key.
func (c *layoutCtx) specifiedSizeW(l Length, basis float64, basisDef bool) (float64, bool) {
	switch l.Kind {
	case LengthPx:
		return l.Px, true
	case LengthPercent, LengthCalc:
		if l.HasPercent() && !basisDef {
			return 0, false
		}
		return l.Resolve(basis), true
	case LengthCalcSize:
		return l.calcSizeFixed(basis, basisDef)
	}
	return 0, false
}

// calcSizeFixed evaluates a calc-size() whose basis needs no layout: a
// length-percentage, no basis at all (any), or another such calc-size()
// (CSS Values 5 section 10.1). Content keywords as the basis need a box and
// are handled where the box is laid out.
func (l Length) calcSizeFixed(pct float64, pctDef bool) (float64, bool) {
	if l.HasPercent() && !pctDef {
		return 0, false
	}
	size := 0.0
	if b := l.basis; b != nil {
		switch b.Kind {
		case LengthPx, LengthPercent, LengthCalc:
			size = b.Resolve(pct)
		case LengthCalcSize:
			v, ok := b.calcSizeFixed(pct, pctDef)
			if !ok {
				return 0, false
			}
			size = v
		default:
			return 0, false
		}
	}
	return l.calcSizeValue(size, pct), true
}

// contentFromSpecified converts a specified box-sizing-box size to a
// content-box size.
func contentFromSpecified(v float64, st *Style, bp float64) float64 {
	if st.BoxSizing == BoxSizingBorder {
		v -= bp
	}
	if v < 0 {
		v = 0
	}
	return v
}

// contentHeight is the content height of a box of style st whose height is said
// to be v. A legend takes its room from that, and is no border.
func (e *edgeSet) contentHeight(v float64, st *Style) float64 {
	if st.BoxSizing != BoxSizingBorder {
		v -= e.legend
	}
	return contentFromSpecified(v, st, e.bpV())
}

// resolveInlineSize returns the used border-box width of a block and its
// horizontal margins (CSS 2.2 sections 10.3.3 and 10.3.5; CSS Sizing 3).
func (c *layoutCtx) resolveInlineSize(b *Box, e *edgeSet, in *flowIn, shrink bool) (bw, ml, mr float64) {
	st := b.Style
	if st.Width.Kind == LengthCalcSize && !in.hasFixedW {
		if _, ok := st.Width.calcSizeFixed(in.pct(), !in.cbWIndef); !ok {
			return c.resolveCalcSizeWidth(b, e, in, shrink)
		}
	}
	bp := e.bpH()
	cbW := in.pct()
	cbWDef := !in.cbWIndef
	ml, mr = e.ml, e.mr
	fixedCB := in.cbW
	if !cbWDef {
		fixedCB = 0
	}
	var cw float64
	switch {
	case in.hasFixedW:
		cw = math.Max(0, in.fixedW-bp)
	default:
		w := st.Width
		if v, ok := c.specifiedSizeW(w, cbW, cbWDef); ok {
			if w.Kind == LengthPercent {
				// A percentage width is kept in 1/64 px, the unit browsers
				// lay out in, so it agrees with a share of the same size
				// worked out by dividing free space.
				v = layoutUnitFloor(v)
			}
			cw = contentFromSpecified(v, st, bp)
		} else {
			switch w.Kind {
			case LengthMinContent, LengthMaxContent, LengthFitContent:
				if t, ok := c.ratioTransferred(b); ok && !(w.Kind == LengthFitContent && w.HasArg) {
					cw = t
					if st.MinWidth.Kind == LengthAuto && st.OverflowX == OverflowVisible && st.OverflowY == OverflowVisible {
						// The automatic minimum width of a box with a ratio is
						// its content size (CSS Sizing 4 section 5.1).
						cw = math.Max(cw, c.contentMinWidth(b))
					}
					break
				}
				mn, mx := c.intrinsicBox(b)
				if cc := c.p.control(b.Node); cc != nil && (cc.kind == ckText || cc.kind == ckTextarea) && b.Kind == BoxBlock && hasInlineContent(b) {
					// A text field sized by a content keyword is as wide as
					// its text, not as wide as its default columns.
					mn, mx = c.inlineIntrinsic(b)
					if cc.kind == ckTextarea && (st.OverflowY == OverflowAuto || st.OverflowY == OverflowScroll) {
						mn, mx = mn+15, mx+15 // room for a scrollbar, as for its default width
					}
				}
				if w.Kind == LengthMinContent {
					cw = mn
					break
				}
				if w.Kind == LengthMaxContent {
					cw = mx
					break
				}
				avail := math.Max(0, fixedCB-ml-mr-bp)
				if w.HasArg {
					avail = math.Max(0, contentFromSpecified(w.Resolve(fixedCB), st, bp))
				}
				cw = math.Min(mx, math.Max(mn, avail))
			default: // auto, stretch, unresolvable percentages
				if replacedLike(b) {
					cw = c.replacedWidth(b, e, in)
				} else if hv, ok := c.ratioDefiniteHeight(b, e, in); ok && w.Kind == LengthAuto {
					// A definite height gives an automatic width through the
					// preferred aspect ratio (CSS Sizing 4 section 5.1).
					// The min and max heights transfer through the ratio, so
					// the height it starts from is the one the box will have
					// (CSS Sizing 4 section 5.1).
					minH, maxH := c.heightLimits(b, e, in)
					cw = aspectWidth(st, clampSize(hv, minH, maxH), e)
					if st.MinWidth.Kind == LengthAuto && (st.OverflowX == OverflowVisible && st.OverflowY == OverflowVisible || c.p.ctlAutoW(b) > 0) {
						// The automatic minimum width of such a box is its
						// min-content width (CSS Sizing 4 section 5.1); a
						// form control clips its overflow but still counts.
						cw = math.Max(cw, c.contentMinWidth(b))
					}
				} else if (shrink || c.p.ctlShrinks(b) && !c.blockStretched(b, in) || c.blockSelfAligned(b, in) && w.Kind == LengthAuto) && w.Kind != LengthStretch {
					mn, mx := c.intrinsicBox(b)
					avail := math.Max(0, fixedCB-ml-mr-bp)
					cw = math.Min(mx, math.Max(mn, avail))
				} else {
					cw = math.Max(0, fixedCB-ml-mr-bp)
				}
			}
		}
		if st.AspectRatio > 0 && (w.Kind == LengthAuto || w.Kind == LengthMinContent || w.Kind == LengthMaxContent || w.Kind == LengthFitContent) && !replacedLike(b) {
			// An automatic width takes the height limits through the ratio
			// (CSS Sizing 4 section 5.1; observed in browsers for blocks).
			if _, ok := c.ratioDefiniteHeight(b, e, in); !ok {
				minH, maxH := c.heightLimits(b, e, in)
				if !math.IsInf(maxH, 1) {
					cw = math.Min(cw, aspectWidth(st, maxH, e))
				}
				if minH > 0 {
					cw = math.Max(cw, aspectWidth(st, minH, e))
				}
			}
		}
		// min and max (CSS 2.2 section 10.4): max first, then min wins.
		// stretch fills the room the containing block leaves, which beside
		// floats is less than its width (CSS Sizing 4 section 4.1).
		maxBasis, minBasis := cbW, cbW
		if st.MaxWidth.Kind == LengthStretch {
			maxBasis = fixedCB
		}
		if st.MinWidth.Kind == LengthStretch {
			minBasis = fixedCB
		}
		if mx, ok := c.limitSize(st.MaxWidth, maxBasis, cbWDef, st, bp, b, true); ok {
			cw = math.Min(cw, mx)
		}
		if mn, ok := c.limitSize(st.MinWidth, minBasis, cbWDef, st, bp, b, false); ok {
			cw = math.Max(cw, mn)
		}
	}
	bw = cw + bp
	if !cbWDef {
		return bw, ml, mr
	}
	free := in.cbW - bw - ml - mr
	switch {
	case e.mlAuto && e.mrAuto:
		if free > 0 {
			ml, mr = free/2, free/2
		} else {
			ml, mr = 0, 0
		}
	case e.mlAuto:
		ml = free
		if free < 0 && in.dir != DirectionRTL && !b.OutOfFlow {
			// Over-constrained: auto margins count as zero and the right
			// margin takes the difference (CSS 2.2 section 10.3.3).
			ml = 0
		}
	case e.mrAuto:
		mr = free
	default:
		// Over-constrained: in a right-to-left containing block the left margin
		// absorbs the difference (CSS 2.2 section 10.3.3).
		container := b.Parent
		if in.shrink || st.Flex.JustifySelf.sizesToContent() {
			// justify-self takes over from a -webkit- text-align keyword.
			container = nil
		}
		ml += startShift(container, e, in.dir, free)
	}
	return bw, ml, mr
}

// blockStretched reports whether an explicit justify-self: stretch makes a
// block-level form control fill its container, as it does any block (CSS Box
// Alignment 3 section 6.1; a control's normal alignment is start).
func (c *layoutCtx) blockStretched(b *Box, in *flowIn) bool {
	if in.shrink || b.OutOfFlow || b.Style.Float != FloatNone || b.Style.Flex.JustifySelf.Kind != AlignStretch || b.Parent == nil || b.Parent.Style == nil {
		return false
	}
	p := b.Parent.Style
	return !p.IsFlexContainer() && !p.IsGridContainer() && b.Style.Display == DisplayBlock
}

// blockSelfAligned reports whether justify-self moves a block-level box in
// the normal flow of a block container: the box must be a block-level box of
// the container's own writing mode, and the keyword neither the default nor
// stretch, which fill the line like an auto width does.
func (c *layoutCtx) blockSelfAligned(b *Box, in *flowIn) bool {
	st := b.Style
	if in.shrink || in.forceNewBFC || in.hasFixedW || b.OutOfFlow || b.Atomic || st.Float != FloatNone || b.Parent == nil || b.Parent.Style == nil {
		return false
	}
	if !st.Flex.JustifySelf.sizesToContent() || c.frame.Vertical() || st.WritingMode.Vertical() {
		return false
	}
	switch st.Display {
	case DisplayBlock, DisplayListItem, DisplayFlowRoot, DisplayTable, DisplayFlex, DisplayGrid:
	default:
		return false
	}
	p := b.Parent.Style
	return !p.IsFlexContainer() && !p.IsGridContainer()
}

// limitSize resolves min-width/max-width style limits to a content-box size.
func (c *layoutCtx) limitSize(l Length, basis float64, def bool, st *Style, bp float64, b *Box, isMax bool) (float64, bool) {
	switch l.Kind {
	case LengthNone, LengthAuto:
		return 0, false
	case LengthMinContent, LengthMaxContent, LengthFitContent:
		if t, ok := c.ratioTransferred(b); ok && !(l.Kind == LengthFitContent && l.HasArg) {
			return t, true
		}
	}
	switch l.Kind {
	case LengthMinContent:
		mn, _ := c.intrinsicBox(b)
		return mn, true
	case LengthStretch:
		if !def {
			return 0, false
		}
		// The margin box fills the containing block (CSS Sizing 4 section
		// 4.1).
		e := resolveEdges(st, basis)
		return math.Max(0, basis-e.ml-e.mr-bp), true
	case LengthMaxContent:
		_, mx := c.intrinsicBox(b)
		return mx, true
	case LengthCalcSize:
		if _, ok := l.calcSizeFixed(basis, def); !ok && l.basis != nil {
			mn, mx := c.intrinsicBox(b)
			size := 0.0
			switch l.basis.Kind {
			case LengthMinContent:
				size = mn
			case LengthMaxContent:
				size = mx
			case LengthFitContent:
				size = math.Min(mx, math.Max(mn, basis))
			case LengthStretch:
				size = basis
			default: // auto is the initial value of a minimum and no limit for a maximum
				if isMax {
					return 0, false
				}
				if st.AspectRatio > 0 && st.OverflowX == OverflowVisible && st.OverflowY == OverflowVisible && !replacedLike(b) {
					// The automatic minimum width of a box with a ratio is
					// its content size (CSS Sizing 4 section 5.1).
					size = c.contentMinWidth(b)
				}
			}
			if st.BoxSizing == BoxSizingBorder {
				size += bp
			}
			return contentFromSpecified(l.calcSizeValue(size, basis), st, bp), true
		}
	case LengthFitContent:
		mn, mx := c.intrinsicBox(b)
		if !l.HasArg {
			return mx, true
		}
		// fit-content(<length-percentage>) is min(max-content, max(min-content,
		// argument)) (CSS Sizing 3 section 5.1). A percentage that cannot be
		// resolved counts as 0 for a minimum and as unbounded for a maximum.
		arg := math.Inf(1)
		if !l.HasPercent() || def {
			arg = contentFromSpecified(l.Resolve(basis), st, bp)
		} else if !isMax {
			arg = 0
		}
		return math.Min(mx, math.Max(mn, arg)), true
	}
	v, ok := c.specifiedSizeW(l, basis, def)
	if !ok {
		return 0, false
	}
	return contentFromSpecified(v, st, bp), true
}

func replacedLike(b *Box) bool { return b.Kind == BoxReplaced }

// fieldsetTags is set while laying out so isBFCRoot can see element names;
// fieldset boxes establish an independent formatting context.
func isFieldsetTag(b *Box) bool { return b.fieldset }

// halt reports whether the pass must stop laying boxes out: the caller's
// context is done, or the pass has done [Limits].MaxLayoutWork box layouts.
// Past the work limit the rest of the document lays out as empty boxes and a
// diagnostic is noted; a done context makes the whole pass return its error.
func (c *layoutCtx) halt() bool {
	if c.err != nil || c.halted {
		return true
	}
	if c.work > c.lim.MaxLayoutWork {
		c.halted = true
		c.p.limitHit("layout work")
		return true
	}
	return c.poll()
}

// poll checks the context every 256 calls.
func (c *layoutCtx) poll() bool {
	if c.err != nil {
		return true
	}
	if c.ctx == nil {
		return false
	}
	if c.polls++; c.polls&255 != 0 {
		return false
	}
	c.err = c.ctx.Err()
	return c.err != nil
}

// layoutUnitFloor truncates a length to 1/64 px, the unit browsers lay out in.
func layoutUnitFloor(v float64) float64 {
	if v <= 0 {
		return v
	}
	return math.Floor(v*64) / 64
}

// resolveCalcSizeWidth lays out the width of a box whose width is a
// calc-size() with an intrinsic basis: the box is sized as if its width were
// the basis, and the expression then gives the width it takes (CSS Values 5
// section 10.1). The size keyword stands for the basis in the units of the
// box-sizing property.
func (c *layoutCtx) resolveCalcSizeWidth(b *Box, e *edgeSet, in *flowIn, shrink bool) (bw, ml, mr float64) {
	st := b.Style
	w := st.Width
	bp := e.bpH()
	pct := in.pct()
	basis := Length{}
	if w.basis != nil {
		basis = *w.basis
	}
	if basis.Kind == LengthCalcSize {
		// The inner calc-size() sizes the box first.
		basis = Length{Kind: LengthCalcSize, expr: basis.expr, basis: basis.basis}
	}
	st2 := *st
	st2.Width = basis
	b.Style = &st2
	bw0, _, _ := c.resolveInlineSize(b, e, in, shrink)
	size := bw0
	if st.BoxSizing != BoxSizingBorder {
		size -= bp
	}
	b.Style = st
	v := w.calcSizeValue(size, pct)
	st3 := *st
	st3.Width = PxLength(v)
	b.Style = &st3
	bw, ml, mr = c.resolveInlineSize(b, e, in, shrink)
	b.Style = st
	return bw, ml, mr
}
