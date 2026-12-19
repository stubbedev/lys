package onerender

import (
	"math"
	"sort"
)

// flexMaxIter bounds the rounds of the flexible length resolution of one
// line; every round freezes an item, so only lines of more items than this
// can be cut short, and the unfrozen rest then keep their current sizes.
const flexMaxIter = 1024

// flexAxes maps the flex axes onto the physical ones. mainRev and crossRev
// say that the flex-start side of the axis is the physical end (the right or
// bottom edge).
type flexAxes struct {
	row               bool
	mainRev, crossRev bool
}

// mainMargins returns the margins on the main-start and main-end sides.
func (ax flexAxes) mainMargins(e *edgeSet) (s, en float64, as, ae bool) {
	switch {
	case ax.row && !ax.mainRev:
		return e.ml, e.mr, e.mlAuto, e.mrAuto
	case ax.row:
		return e.mr, e.ml, e.mrAuto, e.mlAuto
	case !ax.mainRev:
		return e.mt, e.mb, e.mtAuto, e.mbAuto
	}
	return e.mb, e.mt, e.mbAuto, e.mtAuto
}

// crossMargins returns the margins on the cross-start and cross-end sides.
func (ax flexAxes) crossMargins(e *edgeSet) (s, en float64, as, ae bool) {
	switch {
	case !ax.row && !ax.crossRev:
		return e.ml, e.mr, e.mlAuto, e.mrAuto
	case !ax.row:
		return e.mr, e.ml, e.mrAuto, e.mlAuto
	case !ax.crossRev:
		return e.mt, e.mb, e.mtAuto, e.mbAuto
	}
	return e.mb, e.mt, e.mbAuto, e.mtAuto
}

// flexItem is one flex item with the sizes the algorithm works with. Main
// and cross sizes named inner are content-box sizes, the others border-box.
type flexItem struct {
	box      *Box
	st       *Style
	e        edgeSet
	idx      int
	replaced bool

	mMS, mME, mCS, mCE     float64 // margins on the flex sides
	aMS, aME, aCS, aCE     bool    // auto margins
	pbM, pbC               float64 // padding plus border on each axis
	base, hypo, minM, maxM float64 // inner main sizes
	target                 float64
	frozen                 bool
	ratio                  float64 // preferred aspect ratio, width over height; 0 for none
	specM, specC           float64 // definite specified inner sizes
	okM, okC               bool
	crossHypo              float64 // border-box cross size before stretching
	cross                  float64 // border-box cross size used
	self                   Alignment
	stretch                bool
	frag                   *Fragment
	mainIndef              bool    // the flexed main size is not definite for percentages (section 9.8)
	posMain, posCross      float64 // flex-start offsets of the outer margin box
	minLazy                bool    // minM is not measured yet
	minCrossW              float64 // the cross size to measure it at
}

func (it *flexItem) outerExtraMain() float64 { return it.pbM + it.mMS + it.mME }

type flexLine struct {
	items []*flexItem
	cross float64
	pos   float64 // flex-start offset of the line in the cross axis
}

type flexAbsBox struct {
	box    *Box
	x, y   float64 // static-position rectangle origin (content box coordinates)
	sx, sy staticAlign
}

// flexIn describes the room a flex container's items are laid out in.
type flexIn struct {
	contentW   float64
	hDef       bool    // the inner height is definite
	h          float64 // the inner height when definite (min and max applied)
	minH, maxH float64 // limits on an auto inner height
	cbH        float64 // the height percentages inside resolve against, when cbHDef
	cbHDef     bool
	dir        Direction
	// linesIndef collects the lines as if the main size were indefinite while
	// the items flex in the definite one: a main size that calc-size() works
	// out from the content is not available when the lines are collected.
	linesIndef bool
}

// flexOut is the result of laying out a flex container's content.
type flexOut struct {
	kids        []*Fragment // positioned through absX and absY, content box coordinates
	height      float64     // inner height
	hasBase     bool
	first, last float64 // baselines from the content box top
	abs         []flexAbsBox
}

// flexRun carries the state of one container's layout.
type flexRun struct {
	c        *layoutCtx
	b        *Box
	st       *Style
	ax       flexAxes
	in       flexIn
	rtl      bool
	bfc      *bfcState
	mainDef  bool
	mainSize float64
	crossDef bool
	crossSz  float64
	gapM     float64
	gapC     float64
}

func (c *layoutCtx) flexAxesOf(st *Style) flexAxes {
	fl := &st.Flex
	rtl := st.Direction == DirectionRTL
	if fl.Direction == FlexRow || fl.Direction == FlexRowReverse {
		return flexAxes{row: true, mainRev: rtl != (fl.Direction == FlexRowReverse), crossRev: fl.Wrap == FlexWrapWrapReverse}
	}
	return flexAxes{row: false, mainRev: fl.Direction == FlexColumnReverse, crossRev: rtl != (fl.Wrap == FlexWrapWrapReverse)}
}

// flexItemsOf returns the flex items of a container in order-modified
// document order, and its absolutely positioned children.
func flexItemsOf(b *Box, legend *Box) (items []*flexItem, abs []*Box) {
	for _, ch := range b.Children {
		if ch.Style.Display == DisplayNone || ch == legend {
			continue
		}
		if ch.OutOfFlow {
			abs = append(abs, ch)
			continue
		}
		items = append(items, &flexItem{box: ch, st: ch.Style, idx: len(items), replaced: ch.Kind == BoxReplaced})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].st.Flex.Order < items[j].st.Flex.Order })
	return
}

// layoutFlex lays out the items of a flex container (CSS Flexible Box
// Layout 1 section 9).
func (c *layoutCtx) layoutFlex(b *Box, in flexIn) flexOut {
	st := b.Style
	ax := c.flexAxesOf(st)
	fx := &flexRun{c: c, b: b, st: st, ax: ax, in: in, rtl: st.Direction == DirectionRTL, bfc: &bfcState{}}
	items, absKids := flexItemsOf(b, c.fieldsetLegend(b))
	if ax.row {
		fx.mainDef, fx.mainSize = true, in.contentW
		fx.crossDef, fx.crossSz = in.hDef, in.h
	} else {
		fx.mainDef, fx.mainSize = in.hDef, in.h
		fx.crossDef, fx.crossSz = true, in.contentW
	}
	// Gaps (CSS Box Alignment 3 section 8): percentages resolve against the
	// inner size of the axis when it is definite, else count as zero.
	rowGap, colGap := st.Flex.RowGap, st.Flex.ColumnGap
	gapOf := func(l Length, basis float64, def bool) float64 {
		if !l.IsLengthPercentage() {
			return 0
		}
		if l.HasPercent() && !def {
			c.indef++
			return math.Max(0, l.Resolve(0))
		}
		return math.Max(0, l.Resolve(basis))
	}
	colG := gapOf(colGap, in.contentW, true)
	rowG := gapOf(rowGap, in.h, in.hDef)
	if ax.row {
		fx.gapM, fx.gapC = colG, rowG
	} else {
		fx.gapM, fx.gapC = rowG, colG
	}

	for _, it := range items {
		fx.prepare(it)
	}
	// Collapse the main size of an indefinite container to its content, then
	// split into lines and resolve flexible lengths (sections 9.2 to 9.7).
	for _, it := range items {
		fx.baseSize(it)
	}
	var lines []*flexLine
	if !fx.mainDef {
		// An auto height: a wrapping column breaks at its max-height, and
		// the container grows to its longest line (section 9.3 and 9.9).
		limit := math.Inf(1)
		if !math.IsInf(in.maxH, 1) {
			limit = in.maxH
		}
		lines = fx.breakLines(items, limit)
		longest := 0.0
		for _, ln := range lines {
			sum := float64(fx.gapM * float64(maxInt(len(ln.items)-1, 0)))
			for _, it := range ln.items {
				sum += it.hypo + it.outerExtraMain()
			}
			longest = math.Max(longest, sum)
		}
		fx.mainSize = clampSize(longest, in.minH, in.maxH)
		fx.mainDef = true
	} else if in.linesIndef {
		limit := math.Inf(1)
		if !math.IsInf(in.maxH, 1) {
			limit = in.maxH
		}
		lines = fx.breakLines(items, limit)
	} else {
		lines = fx.breakLines(items, fx.mainSize)
	}
	for _, ln := range lines {
		fx.resolveFlexible(ln)
	}
	// Cross sizes (sections 9.4 and 9.5).
	for _, ln := range lines {
		for _, it := range ln.items {
			fx.hypoCross(it)
		}
	}
	fx.sizeLines(lines)
	crossUsed := fx.crossSz
	// Alignment (sections 9.5 and 9.6).
	for _, ln := range lines {
		fx.alignMain(ln)
	}
	fx.alignContent(lines)
	for _, ln := range lines {
		fx.alignCross(ln)
	}
	out := flexOut{}
	fx.place(lines, &out)
	fx.recordGaps(b, lines, crossUsed)
	if ax.row {
		out.height = crossUsed
	} else {
		out.height = fx.mainSize
	}
	fx.staticPositions(absKids, &out)
	return out
}

// sizeSet reports whether the item has a specified size on its main axis, as
// opposed to one that only its ratio supplies: the specified size suggestion
// of the automatic minimum size needs the former (CSS Flexbox 1 section 4.5).
func (it *flexItem) sizeSet(row bool) bool {
	if !it.okM {
		return false
	}
	if row {
		return it.st.Width.Kind != LengthAuto
	}
	return it.st.Height.Kind != LengthAuto
}

// prepare resolves an item's margins, paddings, and specified sizes.
func (fx *flexRun) prepare(it *flexItem) {
	st := it.st
	it.e = resolveEdges(st, fx.in.contentW)
	if fx.ax.row {
		it.pbM, it.pbC = it.e.bpH(), it.e.bpV()
	} else {
		it.pbM, it.pbC = it.e.bpV(), it.e.bpH()
	}
	it.mMS, it.mME, it.aMS, it.aME = fx.ax.mainMargins(&it.e)
	it.mCS, it.mCE, it.aCS, it.aCE = fx.ax.crossMargins(&it.e)
	// visibility: collapse on an item behaves as hidden here: browsers keep
	// the item's main size and its place in the line, so nothing special is
	// done for it (observed in browsers; the specification would drop it).
	it.mMS, it.mME, it.mCS, it.mCE = flexFinite(it.mMS), flexFinite(it.mME), flexFinite(it.mCS), flexFinite(it.mCE)
	it.pbM, it.pbC = flexFinite(it.pbM), flexFinite(it.pbC)
	it.ratio = fx.itemRatio(it)
	// Specified sizes. A percentage height resolves only against a definite
	// container height.
	if fx.ax.row {
		it.specM, it.okM = fx.specWidth(it)
		it.specC, it.okC = fx.specHeight(it)
	} else {
		it.specM, it.okM = fx.specHeight(it)
		it.specC, it.okC = fx.specWidth(it)
	}
	it.specM, it.specC = flexFinite(it.specM), flexFinite(it.specC)
	// Resolve the alignment of the item.
	self := st.Flex.AlignSelf
	if self.Kind == AlignAuto {
		self = fx.st.Flex.AlignItems
	}
	if self.Kind == AlignNormal || self.Kind == AlignAuto {
		self.Kind = AlignStretch
	}
	it.self = self
	crossAuto := (!fx.ax.row && fx.widthIsAuto(st)) || (fx.ax.row && (st.Height.Kind == LengthAuto || st.Height.Kind == LengthStretch))
	it.stretch = self.Kind == AlignStretch && crossAuto && !it.aCS && !it.aCE
}

func (fx *flexRun) widthIsAuto(st *Style) bool {
	return st.Width.Kind == LengthAuto || st.Width.Kind == LengthStretch
}

// itemRatio returns the preferred aspect ratio of an item.
func (fx *flexRun) itemRatio(it *flexItem) float64 {
	// A natural ratio yields to a ratio set without auto (CSS Sizing 4
	// section 5.1).
	if it.replaced && (it.st.AspectRatio == 0 || it.st.AspectAuto) {
		if r := fx.c.replacedInfo(it.box).ratio; r > 0 {
			return r
		}
	}
	if it.st.AspectRatio > 0 {
		return it.st.AspectRatio
	}
	return 0
}

// specWidth resolves the specified width of an item to a definite inner
// size.
func (fx *flexRun) specWidth(it *flexItem) (float64, bool) {
	st, c := it.st, fx.c
	bp := it.e.bpH()
	wl := st.Width
	if it.replaced {
		wl, _ = c.p.replacedSpecified(it.box, c.frame.Vertical())
	}
	switch wl.Kind {
	case LengthMinContent:
		mn, _ := c.intrinsicBox(it.box)
		return mn, true
	case LengthMaxContent:
		_, mx := c.intrinsicBox(it.box)
		return mx, true
	case LengthFitContent:
		mn, mx := c.intrinsicBox(it.box)
		avail := math.Max(0, fx.in.contentW-it.e.ml-it.e.mr-bp)
		if wl.HasArg {
			avail = math.Max(0, contentFromSpecified(wl.Resolve(fx.in.contentW), st, bp))
		}
		return math.Min(mx, math.Max(mn, avail)), true
	case LengthStretch:
		return math.Max(0, fx.in.contentW-it.e.ml-it.e.mr-bp), true
	}
	if v, ok := c.specifiedSizeW(wl, fx.in.contentW, true); ok {
		return contentFromSpecified(v, st, bp), true
	}
	if it.replaced {
		// A replaced box takes its natural width unless the height says
		// otherwise; that is not a specified size.
		return 0, false
	}
	// A definite height and a ratio give a width (CSS Sizing 4 section 5.1).
	if st.AspectRatio > 0 && st.Height.Kind != LengthAuto {
		if h, ok := c.specifiedSize(st.Height, fx.in.cbH, fx.in.cbHDef); ok {
			h = contentFromSpecified(h, st, it.e.bpV())
			return fx.widthFromHeight(it, h), true
		}
	}
	return 0, false
}

func (fx *flexRun) specHeight(it *flexItem) (float64, bool) {
	st, c := it.st, fx.c
	hl := st.Height
	if it.replaced {
		// A canvas's size attributes are its natural size, not a CSS size.
		_, hl = c.p.replacedSpecified(it.box, c.frame.Vertical())
	}
	if v, ok := c.specifiedSize(hl, fx.in.cbH, fx.in.cbHDef); ok {
		return contentFromSpecified(v, st, it.e.bpV()), true
	}
	if st.AspectRatio > 0 && !it.replaced && st.Height.Kind == LengthAuto {
		if w, ok := fx.specWidthNoRatio(it); ok {
			return fx.heightFromWidth(it, w), true
		}
	}
	return 0, false
}

func (fx *flexRun) specWidthNoRatio(it *flexItem) (float64, bool) {
	st := it.st
	if v, ok := fx.c.specifiedSizeW(st.Width, fx.in.contentW, true); ok {
		return contentFromSpecified(v, st, it.e.bpH()), true
	}
	return 0, false
}

// widthFromHeight and heightFromWidth transfer a size through the ratio of
// an item, honouring box-sizing: the ratio applies to the box-sizing box.
// stretchedCross returns the inner cross size a stretched item with a
// preferred aspect ratio will get in a single-line row container whose height
// is definite. That size counts as definite for the item (CSS Flexbox 1
// section 9.8), so the ratio gives its flex base size (section 9.2, step B).
func (fx *flexRun) stretchedCross(it *flexItem) (float64, bool) {
	if !fx.ax.row || !fx.crossDef || fx.st.Flex.Wrap != FlexWrapNowrap || !it.stretch || it.ratio <= 0 {
		return 0, false
	}
	h := fx.crossSz - it.mCS - it.mCE - it.pbC
	if h < 0 {
		h = 0
	}
	return h, true
}

// mainContentWidth returns the content size of an item in a row container.
// For a box of the other writing mode that is its block size, which its
// specified width must not decide.
func (fx *flexRun) mainContentWidth(it *flexItem) (mn, mx float64) {
	if fx.c.isIsland(it.box) && !sameAxes(fx.c.frame, it.st.WritingMode) {
		w := fx.c.islandContentWidth(it.box)
		return w, w
	}
	return fx.c.intrinsicBox(it.box)
}

func (fx *flexRun) widthFromHeight(it *flexItem, h float64) float64 {
	r := it.ratio
	if r <= 0 {
		return 0
	}
	if it.st.ratioInBorderBox() {
		return math.Max(0, float64((h+it.e.bpV())*r)-it.e.bpH())
	}
	return h * r
}

func (fx *flexRun) heightFromWidth(it *flexItem, w float64) float64 {
	r := it.ratio
	if r <= 0 {
		return 0
	}
	if it.st.ratioInBorderBox() {
		return math.Max(0, (w+it.e.bpH())/r-it.e.bpV())
	}
	return w / r
}

// flexLimits returns an item's min and max inner sizes on one axis;
// minAuto is set for min-width/min-height: auto.
func (fx *flexRun) flexLimits(it *flexItem, horizontal bool) (mn float64, minAuto bool, mx float64) {
	st, c := it.st, fx.c
	mx = math.Inf(1)
	var minL, maxL Length
	var basis float64
	var def bool
	var bp float64
	if horizontal {
		minL, maxL, basis, def, bp = st.MinWidth, st.MaxWidth, fx.in.contentW, true, it.e.bpH()
	} else {
		minL, maxL, basis, def, bp = st.MinHeight, st.MaxHeight, fx.in.cbH, fx.in.cbHDef, it.e.bpV()
	}
	lim := func(l Length, isMax bool) (float64, bool) {
		if horizontal {
			return c.limitSize(l, basis, def, st, bp, it.box, isMax)
		}
		switch l.Kind {
		case LengthPx, LengthPercent, LengthCalc:
			v, ok := c.specifiedSize(l, basis, def)
			if !ok {
				return 0, false
			}
			return contentFromSpecified(v, st, bp), true
		}
		return 0, false
	}
	if v, ok := lim(maxL, true); ok {
		mx = v
	}
	if minL.Kind == LengthAuto || isCalcSizeAuto(minL) {
		minAuto = true
		return
	}
	if v, ok := lim(minL, false); ok {
		mn = v
	}
	return
}

// isCalcSizeAuto reports whether l is a calc-size() whose basis is auto: as a
// minimum it starts from the automatic minimum size (CSS Values 5 section
// 10.1, CSS Flexbox 1 section 4.5).
func isCalcSizeAuto(l Length) bool {
	return l.Kind == LengthCalcSize && l.basis != nil && l.basis.Kind == LengthAuto
}

func isScrollContainer(st *Style) bool {
	return (st.OverflowX != OverflowVisible && st.OverflowX != OverflowClip) || (st.OverflowY != OverflowVisible && st.OverflowY != OverflowClip)
}

// crossWidthOf is the border-box width of a column item before stretching:
// its specified width, or its fit-content width.
//
// In a wrapping container an item that would stretch still has a content-based
// hypothetical cross size: the lines are sized from those and share the
// container's free cross space afterwards (CSS Flexbox 1 section 9.4 step 7
// and section 9.6 step 15, align-content: stretch).
func (fx *flexRun) crossWidthOf(it *flexItem) float64 {
	st, c := it.st, fx.c
	bp := it.e.bpH()
	avail := math.Max(0, fx.in.contentW-it.e.ml-it.e.mr-bp)
	var w float64
	switch {
	case it.okC:
		w = it.specC
	case it.stretch && fx.st.Flex.Wrap == FlexWrapNowrap:
		w = avail
	case it.replaced:
		w, _ = c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
	default:
		mn, mx := c.intrinsicBoxBase(it.box)
		w = math.Min(mx, math.Max(mn, avail))
	}
	if v, ok := c.limitSize(st.MaxWidth, fx.in.contentW, true, st, bp, it.box, true); ok {
		w = math.Min(w, v)
	}
	if v, ok := c.limitSize(st.MinWidth, fx.in.contentW, true, st, bp, it.box, false); ok {
		w = math.Max(w, v)
	}
	return w + bp
}

// itemIn returns the flow input to lay an item out with sizes in its
// border box.
func (fx *flexRun) itemIn(fixedW, fixedH float64, hasW, hasH, autoH bool) flowIn {
	return flowIn{bfc: fx.bfc, cbX: 0, cbW: fx.in.contentW, cbH: fx.in.cbH, cbHDef: fx.in.cbHDef, dir: fx.in.dir,
		fixedW: fixedW, hasFixedW: hasW, fixedH: fixedH, hasFixedH: hasH, forceNewBFC: true, autoH: autoH}
}

// layoutItem lays an item out at given border-box sizes and returns its
// fragment.
func (fx *flexRun) layoutItem(it *flexItem, fixedW, fixedH float64, hasW, hasH, autoH bool) *Fragment {
	in := fx.itemIn(fixedW, fixedH, hasW, hasH, autoH)
	in.fixedHIndef = hasH && !fx.ax.row && it.mainIndef
	if it.replaced {
		out := fx.c.layoutReplacedBlock(it.box, in)
		return out.frag
	}
	out := fx.c.layoutBlock(it.box, in)
	return out.frag
}

// contentHeight lays an item out at a border-box width with an auto height
// and returns the inner height.
func (fx *flexRun) contentHeight(it *flexItem, borderW float64) float64 {
	if it.replaced {
		_, h := fx.c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
		return h
	}
	f := fx.layoutItem(it, borderW, 0, true, false, true)
	return math.Max(0, f.H-it.pbM)
}

// baseSize determines the flex base size and hypothetical main size of an
// item (section 9.2).
func (fx *flexRun) baseSize(it *flexItem) {
	c := fx.c
	st := it.st
	horizontalMain := fx.ax.row
	minM, minAuto, maxM := fx.flexLimits(it, horizontalMain)
	minLen := st.MinHeight
	if horizontalMain {
		minLen = st.MinWidth
	}
	minCalc := minAuto && isCalcSizeAuto(minLen)
	it.maxM = maxM
	var crossW float64
	if !fx.ax.row {
		crossW = fx.crossWidthOf(it)
	}
	content := func() float64 {
		if fx.ax.row {
			if h, ok := fx.stretchedCross(it); ok {
				return fx.widthFromHeight(it, h)
			}
			if it.replaced {
				w, _ := c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
				return w
			}
			if it.ratio > 0 && it.okC {
				return fx.widthFromHeight(it, it.specC)
			}
			_, mx := fx.mainContentWidth(it)
			return mx
		}
		if it.ratio > 0 && (it.okC || it.stretch) {
			w := crossW - it.pbC
			return fx.heightFromWidth(it, w)
		}
		return fx.contentHeight(it, crossW)
	}
	fl := &st.Flex
	// In a column container of indefinite height an item sized by its content
	// has no definite height, though the flexed result is a number (section
	// 9.8); a percentage in the basis then counts as content as well.
	// A size that follows from the ratio and a definite cross size is definite
	// (section 9.8, CSS Sizing 4 section 5.1).
	fromRatio := it.ratio > 0 && (it.okC || it.stretch)
	it.mainIndef = !fx.ax.row && !fx.mainDef && !fromRatio && (fl.BasisContent || fl.Basis.HasPercent() || fl.Basis.Kind == LengthAuto && !it.okM)
	var base float64
	switch {
	case fl.BasisContent:
		base = content()
	case fl.Basis.Kind == LengthAuto:
		if it.okM {
			base = it.specM
		} else {
			base = content()
		}
	case fl.Basis.IsLengthPercentage():
		if fl.Basis.HasPercent() && !fx.mainDef {
			fx.c.indef++
			base = content()
		} else {
			basis := fx.mainSize
			base = contentFromSpecified(fl.Basis.Resolve(basis), st, it.pbM)
		}
	default:
		if fx.ax.row {
			mn, mx := c.intrinsicBox(it.box)
			switch fl.Basis.Kind {
			case LengthMinContent:
				base = mn
			case LengthMaxContent:
				base = mx
			default:
				base = math.Min(mx, math.Max(mn, math.Max(0, fx.in.contentW-it.mMS-it.mME-it.pbM)))
			}
		} else {
			base = content()
		}
	}
	if base < 0 {
		base = 0
	}
	base = flexFinite(base)
	it.base = base
	// Automatic minimum size (section 4.5).
	if minAuto {
		switch {
		case isScrollContainer(st), fx.c.hidesSVGOverflow(it.box):
			// An svg element's overflow is hidden by default (SVG 2 section
			// 8.8.2), which makes it a scroll container with no automatic
			// minimum size.
			minM = 0
		default:
			var suggest float64
			if fx.ax.row {
				if h, ok := fx.stretchedCross(it); ok && it.replaced {
					suggest = fx.widthFromHeight(it, h)
				} else if ok {
					// A definite cross size transfers through the ratio, and
					// the content can only widen what it gives (CSS Sizing 4
					// section 5.1).
					mn, _ := c.intrinsicBox(it.box)
					suggest = math.Max(mn, fx.widthFromHeight(it, h))
				} else if it.replaced {
					w, _ := c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
					suggest = w
				} else {
					// Only a replaced item gets a transferred size
					// suggestion; the content size suggestion of the others
					// already counts the ratio (CSS Flexbox 1 section 4.5).
					suggest, _ = fx.mainContentWidth(it)
				}
			} else if it.ratio > 0 && (it.okC || it.stretch) {
				// The cross size is definite, so the ratio transfers it
				// (CSS Flexbox 1 section 4.5); the content of a box that is
				// not replaced can only make it taller.
				suggest = fx.heightFromWidth(it, crossW-it.pbC)
				if !it.replaced {
					suggest = math.Max(suggest, fx.contentHeight(it, crossW))
				}
			} else if it.replaced {
				_, h := c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
				suggest = h
			} else if it.sizeSet(fx.ax.row) && fl.Basis.Kind == LengthAuto && !fl.BasisContent && !minCalc {
				// The base size is the specified size and the automatic
				// minimum is never above it, so the content height is only
				// needed if the item is asked to shrink.
				it.minLazy, it.minCrossW = true, crossW
				suggest = 0
			} else {
				suggest = fx.contentHeight(it, crossW)
			}
			if it.ratio > 0 && !it.replaced {
				// The content size suggestion stays within the cross-size
				// limits, converted through the ratio.
				crossMin, _, crossMax := fx.flexLimits(it, !fx.ax.row)
				conv := fx.heightFromWidth
				if fx.ax.row {
					conv = fx.widthFromHeight
				}
				if !math.IsInf(crossMax, 1) {
					suggest = math.Min(suggest, conv(it, crossMax))
				}
				if crossMin > 0 {
					suggest = math.Max(suggest, conv(it, crossMin))
				}
			}
			if it.sizeSet(fx.ax.row) {
				suggest = math.Min(suggest, it.specM)
			}
			minM = math.Min(suggest, maxM)
		}
		if minCalc && !isScrollContainer(st) {
			size := minM
			bp := it.e.bpH()
			if !fx.ax.row {
				bp = it.e.bpV()
			}
			if st.BoxSizing == BoxSizingBorder {
				size += bp
			}
			minM = contentFromSpecified(minLen.calcSizeValue(size, fx.in.contentW), st, bp)
		}
	}
	it.minM = flexFinite(math.Max(0, minM))
	if it.maxM > flexHuge {
		it.maxM = math.Inf(1)
	}
	it.hypo = clampSize(base, it.minM, it.maxM)
}

// minFor returns the minimum main size to clamp a candidate size v with,
// measuring the content of an item only when v goes below its base size.
func (fx *flexRun) minFor(it *flexItem, v float64) float64 {
	if it.minLazy {
		if v >= it.base {
			return 0
		}
		it.minLazy = false
		suggest := math.Min(fx.contentHeight(it, it.minCrossW), it.specM)
		it.minM = flexFinite(math.Max(0, math.Min(suggest, it.maxM)))
	}
	return it.minM
}

// breakLines collects items into flex lines (section 9.3).
func (fx *flexRun) breakLines(items []*flexItem, limit float64) []*flexLine {
	lines := fx.breakLines0(items, limit)
	fx.trimLines(lines)
	return lines
}

func (fx *flexRun) breakLines0(items []*flexItem, limit float64) []*flexLine {
	if len(items) == 0 {
		return nil
	}
	if fx.st.Flex.Wrap == FlexWrapNowrap {
		return []*flexLine{{items: items}}
	}
	ms, me, _, _ := flexTrimSides(fx.st, fx.ax)
	var lines []*flexLine
	cur := &flexLine{}
	sum := 0.0
	for _, it := range items {
		w := it.hypo + it.outerExtraMain()
		// The margin that ends the line is trimmed, so the item fits when
		// it would be the last one; the start margin of a line's first item
		// is trimmed too (CSS Box 4 section 3.3).
		fit := w - it.mainSideMargin(me)
		if len(cur.items) > 0 && sum+fx.gapM+fit > limit+1e-9 {
			lines = append(lines, cur)
			cur = &flexLine{}
			sum = 0
		}
		if len(cur.items) > 0 {
			sum += fx.gapM
		} else {
			w -= it.mainSideMargin(ms)
		}
		sum += w
		cur.items = append(cur.items, it)
	}
	return append(lines, cur)
}

// resolveFlexible distributes the free space of a line over its items
// (section 9.7).
func (fx *flexRun) resolveFlexible(ln *flexLine) {
	items := ln.items
	n := len(items)
	if n == 0 {
		return
	}
	gaps := float64(fx.gapM * float64(n-1))
	avail := fx.mainSize
	sumHypo := gaps
	for _, it := range items {
		sumHypo += it.hypo + it.outerExtraMain()
	}
	grow := sumHypo < avail
	factor := func(it *flexItem) float64 {
		if grow {
			return it.st.Flex.Grow
		}
		return it.st.Flex.Shrink
	}
	for _, it := range items {
		it.target = it.base
		it.frozen = false
		f := factor(it)
		if f == 0 || (grow && it.base > it.hypo) || (!grow && it.base < it.hypo) {
			it.frozen = true
			it.target = it.hypo
		}
	}
	used := func() float64 {
		s := gaps
		for _, it := range items {
			v := it.base
			if it.frozen {
				v = it.target
			}
			s += v + it.outerExtraMain()
		}
		return s
	}
	initFree := avail - used()
	for iter := 0; iter < flexMaxIter; iter++ {
		unfrozen := 0
		sumF := 0.0
		sumScaled := 0.0
		for _, it := range items {
			if it.frozen {
				continue
			}
			unfrozen++
			sumF += factor(it)
			sumScaled += float64(it.st.Flex.Shrink * it.base)
		}
		if unfrozen == 0 {
			break
		}
		remaining := avail - used()
		if sumF < 1 {
			if v := float64(initFree * sumF); math.Abs(v) < math.Abs(remaining) {
				remaining = v
			}
		}
		if remaining != 0 {
			for _, it := range items {
				if it.frozen {
					continue
				}
				if grow {
					if sumF > 0 {
						it.target = it.base + float64(remaining*it.st.Flex.Grow)/sumF
					}
				} else if sumScaled > 0 {
					it.target = it.base - float64(math.Abs(remaining)*float64(it.st.Flex.Shrink*it.base))/sumScaled
				}
			}
		}
		// Clamp to min and max and freeze by the total violation.
		type viol struct {
			it *flexItem
			v  float64
		}
		var vs []viol
		total := 0.0
		for _, it := range items {
			if it.frozen {
				continue
			}
			v := clampSize(it.target, fx.minFor(it, it.target), it.maxM)
			vs = append(vs, viol{it, v - it.target})
			total += v - it.target
		}
		for _, x := range vs {
			switch {
			case total == 0:
				x.it.frozen = true
			case total > 0 && x.v > 0:
				x.it.frozen = true
			case total < 0 && x.v < 0:
				x.it.frozen = true
			}
			if x.it.frozen {
				x.it.target = clampSize(x.it.target, fx.minFor(x.it, x.it.target), x.it.maxM)
			}
		}
	}
	for _, it := range items {
		if !it.frozen {
			it.target = clampSize(it.target, fx.minFor(it, it.target), it.maxM)
			it.frozen = true
		}
	}
}

// hypoCross finds the border-box cross size an item would have before any
// stretching, with its main size settled.
func (fx *flexRun) hypoCross(it *flexItem) {
	if fx.ax.row {
		w := it.target + it.pbM
		if it.replaced {
			f := fx.layoutItem(it, w, 0, true, false, false)
			_, h := fx.c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
			if it.target != fx.replacedNaturalW(it) && it.ratio > 0 && !it.okC {
				h = it.target / it.ratio
			}
			it.crossHypo = h + it.pbC
			it.frag = f
			return
		}
		f := fx.layoutItem(it, w, 0, true, false, false)
		it.frag = f
		it.crossHypo = f.H
		return
	}
	if it.ratio > 0 && !it.okC && !it.stretch {
		// With the main size settled, an item with a ratio and an automatic
		// cross size takes it through the ratio (CSS Flexbox 1 section 9.4
		// step 7, Sizing 4 section 5.1).
		st, c := it.st, fx.c
		bp := it.pbC
		w := fx.widthFromHeight(it, it.target)
		if v, ok := c.limitSize(st.MaxWidth, fx.in.contentW, true, st, bp, it.box, true); ok {
			w = math.Min(w, v)
		}
		if v, ok := c.limitSize(st.MinWidth, fx.in.contentW, true, st, bp, it.box, false); ok {
			w = math.Max(w, v)
		}
		it.crossHypo = w + bp
		return
	}
	it.crossHypo = fx.crossWidthOf(it)
}

func (fx *flexRun) replacedNaturalW(it *flexItem) float64 {
	w, _ := fx.c.replacedSize(it.box, &it.e, fx.in.contentW, fx.in.cbH, fx.in.cbHDef)
	return w
}

// sizeLines determines the cross size of each line and of the container
// (section 9.4).
func (fx *flexRun) sizeLines(lines []*flexLine) {
	ax := fx.ax
	var minC, maxC float64 = 0, math.Inf(1)
	if ax.row {
		minC, maxC = fx.in.minH, fx.in.maxH
	}
	for _, ln := range lines {
		var maxOuter float64
		// The first-baseline and the last-baseline items each share a
		// baseline of their own (CSS Box Alignment 3 section 9.3).
		var maxAsc, maxDesc [2]float64
		var haveBase [2]bool
		for _, it := range ln.items {
			outer := it.crossHypo + it.mCS + it.mCE
			if fx.baselineAligned(it) {
				asc, desc := fx.baselineMetrics(it)
				g := baselineGroup(it)
				if asc+it.mCS > maxAsc[g] {
					maxAsc[g] = asc + it.mCS
				}
				if desc+it.mCE > maxDesc[g] {
					maxDesc[g] = desc + it.mCE
				}
				haveBase[g] = true
				continue
			}
			if outer > maxOuter {
				maxOuter = outer
			}
		}
		for g := range maxAsc {
			if haveBase[g] && maxAsc[g]+maxDesc[g] > maxOuter {
				maxOuter = maxAsc[g] + maxDesc[g]
			}
		}
		ln.cross = maxOuter
	}
	single := fx.st.Flex.Wrap == FlexWrapNowrap
	switch {
	case single && len(lines) == 1:
		if fx.crossDef {
			lines[0].cross = fx.crossSz
		} else {
			lines[0].cross = clampSize(lines[0].cross, minC, maxC)
			fx.crossSz = lines[0].cross
		}
	case !fx.crossDef:
		sum := float64(fx.gapC * float64(maxInt(len(lines)-1, 0)))
		for _, ln := range lines {
			sum += ln.cross
		}
		fx.crossSz = clampSize(sum, minC, maxC)
	}
	if len(lines) == 0 && !fx.crossDef {
		// An editable container with no items still has a line (HTML Standard
		// section 6.8: an editing host "has a line if empty").
		empty := 0.0
		if fx.b.Node != NoNode && fx.c.isEditingHost(fx.b.Node) {
			empty = lineHeightOf(fx.st, fx.c.metricsFor(fx.st))
		}
		fx.crossSz = clampSize(empty, minC, maxC)
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// baselineAligned reports whether an item takes part in baseline alignment.
func (fx *flexRun) baselineAligned(it *flexItem) bool {
	if !fx.ax.row || it.aCS || it.aCE {
		return false
	}
	return it.self.Kind == AlignBaseline || it.self.Kind == AlignLastBaseline
}

// itemBaselines returns the first and last baselines of an item from its
// border-box top (the physical top, as rows measure).
func (fx *flexRun) itemBaselines(it *flexItem) (first, last float64) {
	f := it.frag
	if f == nil {
		return 0, 0
	}
	if f.hasBase {
		return f.baseline, f.lastBase
	}
	if fx.c.frame.flow() == flowVLR {
		// An item with no baseline takes its line-under edge, which is the
		// left side in vertical-lr: the block start of the frame (CSS Writing
		// Modes 4 section 4.1, CSS Box Alignment 3 section 9.1).
		return 0, 0
	}
	return f.H, f.H
}

// baselineMetrics returns the distances from the item's border-box cross
// start to its baseline and from the baseline to its cross end.
func (fx *flexRun) baselineMetrics(it *flexItem) (asc, desc float64) {
	first, last := fx.itemBaselines(it)
	h := it.crossHypo
	b := first
	if it.self.Kind == AlignLastBaseline {
		b = last
	}
	if fx.ax.crossRev {
		return h - b, b
	}
	return b, h - b
}

// alignContent places the lines in the cross axis (section 9.6 step 15).
func (fx *flexRun) alignContent(lines []*flexLine) {
	if len(lines) == 0 {
		return
	}
	single := fx.st.Flex.Wrap == FlexWrapNowrap
	free := fx.crossSz - float64(fx.gapC*float64(len(lines)-1))
	for _, ln := range lines {
		free -= ln.cross
	}
	ac := fx.st.Flex.AlignContent
	if single {
		lines[0].pos = 0
		return
	}
	kind := fx.resolveContentKind(ac, free, len(lines), false)
	start, between := 0.0, fx.gapC
	switch kind {
	case AlignStretch:
		if free > 0 {
			// Browsers keep layout in 1/64 px units and truncate the share
			// each line gets, so three lines of 800px are 266.65625px, the
			// same as 33.3333% of it, not 266.6667px.
			add := float64(math.Floor(free/float64(len(lines))*64) / 64)
			for _, ln := range lines {
				ln.cross += add
			}
		}
	case AlignFlexEnd:
		start = free
	case AlignCenter:
		start = free / 2
	case AlignSpaceBetween:
		between += free / float64(len(lines)-1)
	case AlignSpaceAround:
		between += free / float64(len(lines))
		start = free / float64(len(lines)) / 2
	case AlignSpaceEvenly:
		between += free / float64(len(lines)+1)
		start = free / float64(len(lines)+1)
	}
	pos := start
	for _, ln := range lines {
		ln.pos = pos
		pos += ln.cross + between
	}
}

// resolveContentKind maps an align-content or justify-content value to the
// flex-relative kind that applies, folding start/end, overflow positions and
// the fallbacks of the space distribution values.
func (fx *flexRun) resolveContentKind(a Alignment, free float64, n int, mainAxis bool) AlignKind {
	k := a.Kind
	physicalLeftIsFlexStart := fx.leftIsFlexStart(mainAxis)
	switch k {
	case AlignNormal, AlignAuto:
		if mainAxis {
			return AlignFlexStart
		}
		k = AlignStretch
	case AlignStart, AlignSelfStart:
		k = fx.startToFlex(mainAxis)
	case AlignEnd, AlignSelfEnd:
		if fx.startToFlex(mainAxis) == AlignFlexStart {
			k = AlignFlexEnd
		} else {
			k = AlignFlexStart
		}
	case AlignLeft, AlignRight:
		if !fx.physicallyHorizontal(mainAxis) {
			// Off the left-right axis left acts as start (CSS Box Alignment 3
			// section 6.1). Along the container's inline axis, as in a row of a
			// vertical writing mode, right acts as end; along its block axis
			// as start too (observed behaviour).
			k = fx.startToFlex(mainAxis)
			if a.Kind == AlignRight && mainAxis == fx.ax.row {
				k = flipFlexSide(k)
			}
		} else if (k == AlignLeft) == physicalLeftIsFlexStart {
			k = AlignFlexStart
		} else {
			k = AlignFlexEnd
		}
	case AlignBaseline:
		k = AlignFlexStart
	case AlignLastBaseline:
		k = AlignFlexEnd
	}
	if mainAxis && k == AlignStretch {
		k = AlignFlexStart
	}
	if !mainAxis && k == AlignStretch && free < 0 {
		return AlignFlexStart
	}
	switch k {
	case AlignSpaceBetween:
		if free < 0 || n < 2 {
			return AlignFlexStart
		}
	case AlignSpaceAround, AlignSpaceEvenly:
		if free < 0 {
			return AlignFlexStart
		}
		if n < 2 {
			return AlignCenter
		}
	case AlignCenter, AlignFlexEnd:
		if free < 0 && a.Safe {
			return AlignFlexStart
		}
	}
	return k
}

// leftIsFlexStart reports whether the physical left edge is the flex-start
// side of the axis; for vertical axes it is meaningless.
func (fx *flexRun) leftIsFlexStart(mainAxis bool) bool {
	rev := fx.ax.crossRev
	if mainAxis {
		rev = fx.ax.mainRev
	}
	if fl := fx.c.frame.flow(); fl != flowHorizontal {
		// In a vertical frame the physical left-right axis is the frame's
		// block axis, which runs rightward except in vertical-rl (CSS
		// Writing Modes 4 section 6.2).
		return rev == (fl == flowVRL)
	}
	return !rev
}

// physicallyHorizontal reports whether an axis of the container runs along
// the physical left-right direction: the inline axis in a horizontal frame,
// the block axis in a vertical one.
func (fx *flexRun) physicallyHorizontal(mainAxis bool) bool {
	return (mainAxis == fx.ax.row) == (fx.c.frame.flow() == flowHorizontal)
}

// startToFlex maps the keyword start of the container's writing mode to the
// flex-start or flex-end side of an axis.
func (fx *flexRun) startToFlex(mainAxis bool) AlignKind {
	// The writing mode start of the inline axis is the left edge in ltr and
	// the right edge in rtl; of the block axis it is the top edge.
	var startIsPhysEnd bool
	horizontal := (mainAxis && fx.ax.row) || (!mainAxis && !fx.ax.row)
	if horizontal {
		startIsPhysEnd = fx.rtl
	}
	rev := fx.ax.crossRev
	if mainAxis {
		rev = fx.ax.mainRev
	}
	if startIsPhysEnd == rev {
		return AlignFlexStart
	}
	return AlignFlexEnd
}

// alignMain resolves auto margins and distributes the free space of a line
// on the main axis (section 9.5).
func (fx *flexRun) alignMain(ln *flexLine) {
	items := ln.items
	n := len(items)
	if n == 0 {
		return
	}
	used := float64(fx.gapM * float64(n-1))
	autos := 0
	for _, it := range items {
		used += it.target + it.outerExtraMain()
		if it.aMS {
			autos++
		}
		if it.aME {
			autos++
		}
	}
	free := fx.mainSize - used
	if autos > 0 && free > 0 {
		share := free / float64(autos)
		for _, it := range items {
			if it.aMS {
				it.mMS += share
			}
			if it.aME {
				it.mME += share
			}
		}
		free = 0
	}
	kind := fx.resolveContentKind(fx.st.Flex.JustifyContent, free, n, true)
	start, between := 0.0, fx.gapM
	switch kind {
	case AlignFlexEnd:
		start = free
	case AlignCenter:
		start = free / 2
	case AlignSpaceBetween:
		between += free / float64(n-1)
	case AlignSpaceAround:
		between += free / float64(n)
		start = free / float64(n) / 2
	case AlignSpaceEvenly:
		between += free / float64(n+1)
		start = free / float64(n+1)
	}
	pos := start
	for _, it := range items {
		it.posMain = pos
		pos += it.target + it.pbM + it.mMS + it.mME + between
	}
}

// selfKind resolves the alignment of an item on the cross axis to a
// flex-relative kind, or baseline.
func (fx *flexRun) selfKind(it *flexItem, free float64) AlignKind {
	a := it.self
	k := a.Kind
	switch k {
	case AlignStretch, AlignNormal, AlignAuto:
		if it.stretch {
			return AlignStretch
		}
		return AlignFlexStart
	case AlignStart:
		k = fx.startToFlex(false)
	case AlignEnd:
		if fx.startToFlex(false) == AlignFlexStart {
			k = AlignFlexEnd
		} else {
			k = AlignFlexStart
		}
	case AlignSelfStart, AlignSelfEnd:
		// The item's own writing mode: only direction differs, and only on
		// the inline axis (a column container's cross axis).
		startPhysEnd := false
		if !fx.ax.row {
			startPhysEnd = it.st.Direction == DirectionRTL
		}
		isStart := startPhysEnd == fx.ax.crossRev
		if (k == AlignSelfStart) == isStart {
			k = AlignFlexStart
		} else {
			k = AlignFlexEnd
		}
	case AlignLeft, AlignRight:
		if !fx.physicallyHorizontal(false) {
			k = fx.startToFlex(false)
			if a.Kind == AlignRight && !fx.ax.row {
				k = flipFlexSide(k)
			}
		} else if (k == AlignLeft) == fx.leftIsFlexStart(false) {
			k = AlignFlexStart
		} else {
			k = AlignFlexEnd
		}
	case AlignBaseline:
		if !fx.ax.row {
			k = AlignFlexStart
		}
	case AlignLastBaseline:
		if !fx.ax.row {
			k = AlignFlexEnd
		}
	case AlignSpaceBetween, AlignSpaceAround, AlignSpaceEvenly:
		k = AlignFlexStart
	}
	if (k == AlignCenter || k == AlignFlexEnd) && free < 0 && a.Safe {
		return AlignFlexStart
	}
	return k
}

// alignCross finishes cross sizes and offsets of a line's items (section
// 9.6).
func (fx *flexRun) alignCross(ln *flexLine) {
	var maxAsc, maxDesc [2]float64
	for _, it := range ln.items {
		if fx.baselineAligned(it) {
			asc, desc := fx.baselineMetrics(it)
			g := baselineGroup(it)
			maxAsc[g] = math.Max(maxAsc[g], asc+it.mCS)
			maxDesc[g] = math.Max(maxDesc[g], desc+it.mCE)
		}
	}
	for _, it := range ln.items {
		st := it.st
		outer := it.crossHypo + it.mCS + it.mCE
		free := ln.cross - outer
		// Auto margins in the cross axis absorb the free space.
		if it.aCS || it.aCE {
			if free > 0 {
				switch {
				case it.aCS && it.aCE:
					it.mCS += float64(free / 2)
					it.mCE += float64(free / 2)
				case it.aCS:
					it.mCS += free
				default:
					it.mCE += free
				}
			}
			it.cross = it.crossHypo
			it.posCross = ln.pos
			fx.finalLayout(it)
			continue
		}
		kind := fx.selfKind(it, free)
		it.cross = it.crossHypo
		if kind == AlignStretch {
			target := ln.cross - it.mCS - it.mCE
			if fx.ax.row {
				// The stretched height obeys min-height and max-height (section
				// 9.4 step 11).
				h := math.Max(target-it.pbC, 0)
				if mn, _, mx := fx.flexLimits(it, false); !math.IsInf(mx, 1) || mn > 0 {
					h = clampSize(h, mn, mx)
				}
				it.cross = h + it.pbC
			} else {
				w := target - it.pbC
				if v, ok := fx.c.limitSize(st.MaxWidth, fx.in.contentW, true, st, it.e.bpH(), it.box, true); ok {
					w = math.Min(w, v)
				}
				if v, ok := fx.c.limitSize(st.MinWidth, fx.in.contentW, true, st, it.e.bpH(), it.box, false); ok {
					w = math.Max(w, v)
				}
				it.cross = math.Max(w, 0) + it.pbC
			}
			it.posCross = ln.pos
			fx.finalLayout(it)
			continue
		}
		outer = it.crossHypo + it.mCS + it.mCE
		if !fx.ax.row && fx.rtl && fx.c.isIsland(it.box) && (kind == AlignFlexStart || kind == AlignFlexEnd) {
			// A box of another flow is placed from the frame's own inline start
			// whatever the direction of its container is, as it is in a block
			// container (CSS Writing Modes 4 section 7.3; observed behaviour).
			kind = flipFlexSide(kind)
		}
		switch {
		case fx.baselineAligned(it):
			asc, desc := fx.baselineMetrics(it)
			if g := baselineGroup(it); g == 1 {
				it.posCross = ln.pos + ln.cross - (maxDesc[g] - desc - it.mCE) - outer
			} else {
				it.posCross = ln.pos + (maxAsc[g] - asc - it.mCS)
			}
		case kind == AlignFlexEnd:
			it.posCross = ln.pos + ln.cross - outer
		case kind == AlignCenter:
			it.posCross = ln.pos + float64((ln.cross-outer)/2)
		default:
			it.posCross = ln.pos
		}
		fx.finalLayout(it)
	}
}

// finalLayout lays an item out at its used sizes.
func (fx *flexRun) finalLayout(it *flexItem) {
	if fx.ax.row {
		w := it.target + it.pbM
		if it.stretch && it.cross != it.crossHypo || it.replaced {
			if it.replaced {
				it.frag = fx.layoutItem(it, w, it.cross, true, true, false)
				fx.forceReplacedSize(it, w, it.cross)
			} else {
				it.frag = fx.layoutItem(it, w, it.cross, true, true, false)
			}
		} else if it.frag == nil || it.frag.W != w {
			it.frag = fx.layoutItem(it, w, 0, true, false, false)
		} else if it.stretch {
			it.frag = fx.layoutItem(it, w, it.cross, true, true, false)
		}
		if it.stretch && !it.replaced && it.frag.H != it.cross && it.cross > it.crossHypo {
			// a stretched item whose height was clamped keeps the clamp
			_ = it
		}
		it.cross = it.frag.H
		return
	}
	h := it.target + it.pbM
	it.frag = fx.layoutItem(it, it.cross, h, true, true, false)
	if it.replaced {
		fx.forceReplacedSize(it, it.cross, h)
	}
}

func (fx *flexRun) forceReplacedSize(it *flexItem, w, h float64) {
	f := it.frag
	f.W, f.H = w, h
	f.contW, f.contH = math.Max(0, w-it.pbH()), math.Max(0, h-it.pbV())
	f.hasBase, f.baseline, f.lastBase = true, h, h
}

func (it *flexItem) pbH() float64 { return it.e.bpH() }
func (it *flexItem) pbV() float64 { return it.e.bpV() }

// place converts flex offsets to the physical positions of the fragments.
func (fx *flexRun) place(lines []*flexLine, out *flexOut) {
	ax := fx.ax
	var baseItem, lastItem *flexItem
	for li, ln := range lines {
		for _, it := range ln.items {
			f := it.frag
			outerM := it.target + it.pbM + it.mMS + it.mME
			var mainPhys float64
			if !ax.mainRev {
				mainPhys = it.posMain + it.mMS
			} else {
				mainPhys = fx.mainSize - (it.posMain + outerM) + it.mME
			}
			crossSize := it.cross
			outerC := crossSize + it.mCS + it.mCE
			var crossPhys float64
			if !ax.crossRev {
				crossPhys = it.posCross + it.mCS
			} else {
				crossPhys = fx.crossSz - (it.posCross + outerC) + it.mCE
			}
			if ax.row {
				f.absX, f.absY = mainPhys, crossPhys
			} else {
				f.absX, f.absY = crossPhys, mainPhys
			}
			out.kids = append(out.kids, f)
			if li == 0 && (baseItem == nil || (fx.baselineAligned(it) && !fx.baselineAligned(baseItem))) {
				baseItem = it
			}
			if li == len(lines)-1 {
				lastItem = it
			}
		}
	}
	if baseItem != nil {
		first, _ := fx.itemBaselines(baseItem)
		if !ax.row && len(lines) > 1 {
			// A column container of several lines has no line of items sharing
			// a baseline across its main axis: the baseline of its first item
			// does not run along that axis, so it is made from the item's
			// border edge (CSS Flexbox 1 section 8.5; observed behaviour).
			first = baseItem.frag.H
			if fx.c.frame.flow() == flowVLR {
				first = 0
			}
		}
		out.hasBase = true
		out.first = baseItem.frag.absY + first
	}
	if lastItem != nil {
		_, last := fx.itemBaselines(lastItem)
		out.last = lastItem.frag.absY + last
	}
}

// staticPositions records where absolutely positioned children would sit as
// the sole item of the container (section 4.1).
func (fx *flexRun) staticPositions(abs []*Box, out *flexOut) {
	for _, b := range abs {
		st := b.Style
		// main axis: justify-content; cross axis: align-self
		mk := fx.resolveContentKind(fx.st.Flex.JustifyContent, 1, 1, true)
		mfrac := 0.0
		switch mk {
		case AlignCenter:
			mfrac = 0.5
		case AlignFlexEnd:
			mfrac = 1
		}
		if fx.st.Flex.JustifyContent.Kind == AlignSpaceAround || fx.st.Flex.JustifyContent.Kind == AlignSpaceEvenly {
			mfrac = 0.5
		}
		fake := &flexItem{st: st, box: b}
		self := st.Flex.AlignSelf
		if self.Kind == AlignAuto || self.Kind == AlignNormal {
			self = fx.st.Flex.AlignItems
		}
		fake.self = self
		if fake.self.Kind == AlignNormal || fake.self.Kind == AlignAuto || fake.self.Kind == AlignStretch {
			fake.self.Kind = AlignFlexStart
		}
		ck := fx.selfKind(fake, 1)
		cfrac := 0.0
		switch ck {
		case AlignCenter:
			cfrac = 0.5
		case AlignFlexEnd:
			cfrac = 1
		}
		if (mk == AlignCenter || mk == AlignFlexEnd) && fx.st.Flex.JustifyContent.Safe {
			mk = AlignFlexStart
		}
		// flex fractions to physical ones
		if fx.ax.mainRev {
			mfrac = 1 - mfrac
		}
		if fx.ax.crossRev {
			cfrac = 1 - cfrac
		}
		var ax2, ay2 staticAlign
		cw, ch := fx.in.contentW, fx.mainSize
		if fx.ax.row {
			ch = fx.crossSz
			ax2 = staticAlign{set: true, frac: mfrac, size: cw, safe: fx.st.Flex.JustifyContent.Safe}
			ay2 = staticAlign{set: true, frac: cfrac, size: ch, safe: self.Safe}
		} else {
			ax2 = staticAlign{set: true, frac: cfrac, size: cw, safe: self.Safe}
			ay2 = staticAlign{set: true, frac: mfrac, size: ch, safe: fx.st.Flex.JustifyContent.Safe}
		}
		out.abs = append(out.abs, flexAbsBox{box: b, x: 0, y: 0, sx: ax2, sy: ay2})
	}
}

// flexIntrinsic returns the min-content and max-content inner widths of a
// flex container (CSS Flexible Box Layout 1 section 9.9.1).
func (c *layoutCtx) flexIntrinsic(b *Box) (min, max float64) {
	st := b.Style
	ax := c.flexAxesOf(st)
	items, _ := flexItemsOf(b, c.fieldsetLegend(b))
	wrap := st.Flex.Wrap != FlexWrapNowrap
	gap := 0.0
	if ax.row {
		if l := st.Flex.ColumnGap; l.IsLengthPercentage() && !l.HasPercent() {
			gap = math.Max(0, l.Resolve(0))
		}
	}
	if !ax.row && wrap && st.Height.Kind == LengthPx {
		return c.flexColumnWrapIntrinsic(b, items)
	}
	n := 0
	ms, me, cs, ce := flexTrimSides(st, ax)
	for ii, it := range items {
		cmin, cmax := c.contribution(it.box)
		if w, ok := c.stretchedRatioWidth(b, it, ax.row && !wrap); ok {
			cmin, cmax = w, w
		}
		// Margins trimmed at the container's edges do not add to its width.
		var tm float64
		if ms|me|cs|ce != 0 {
			ie := edgeSetNoPercent(it.st)
			it.e = ie
			if ax.row != st.WritingMode.Vertical() {
				if ii == 0 {
					tm += it.mainSideMargin(ms)
				}
				if ii == len(items)-1 {
					tm += it.mainSideMargin(me)
				}
			} else {
				tm += it.mainSideMargin(cs) + it.mainSideMargin(ce)
			}
		}
		if ax.row {
			cmin, cmax = c.flexClampContribution(it, cmin, cmax)
			cmax -= tm
			if wrap {
				min = math.Max(min, cmin)
			} else {
				min += cmin - tm
			}
			max += cmax
			n++
		} else {
			cmin, cmax = cmin-tm, cmax-tm
			min = math.Max(min, cmin)
			max = math.Max(max, cmax)
		}
	}
	if ax.row && n > 1 {
		max += float64(gap * float64(n-1))
		if !wrap {
			min += float64(gap * float64(n-1))
		}
	}
	return
}

// stretchedRatioWidth returns the outer width of an item with a preferred
// aspect ratio that a single-line row container of a specified height
// stretches: the stretched height is definite, so the ratio turns it into the
// width the item contributes (CSS Flexbox 1 section 9.8 and CSS Sizing 4
// section 5.1).
func (c *layoutCtx) stretchedRatioWidth(b *Box, it *flexItem, singleRow bool) (float64, bool) {
	st, cs := it.st, b.Style
	if !singleRow || st.Height.Kind != LengthAuto || !(cs.Height.Kind == LengthPx || cs.Height.Kind == LengthCalc && !cs.Height.HasPercent()) {
		return 0, false
	}
	self := st.Flex.AlignSelf
	if self.Kind == AlignAuto {
		self = cs.Flex.AlignItems
	}
	if self.Kind != AlignStretch && self.Kind != AlignNormal && self.Kind != AlignAuto {
		return 0, false
	}
	ratio := 0.0
	if it.box.Kind == BoxReplaced && (st.AspectRatio == 0 || st.AspectAuto) {
		ratio = c.replacedInfo(it.box).ratio
	}
	if ratio <= 0 {
		ratio = st.AspectRatio
	}
	if ratio <= 0 {
		return 0, false
	}
	ce := edgeSetNoPercent(cs)
	H := contentFromSpecified(cs.Height.Resolve(0), cs, ce.bpV())
	e := edgeSetNoPercent(st)
	h := math.Max(0, H-e.mt-e.mb-e.bpV())
	var w float64
	if st.ratioInBorderBox() {
		w = math.Max(0, float64((h+e.bpV())*ratio)-e.bpH())
	} else {
		w = h * ratio
	}
	return w + e.bpH() + e.ml + e.mr, true
}

// flexColumnWrapIntrinsic sizes a wrapping column container with a specified
// height: the lines are its columns, so its width is the sum of the
// widest item of each line.
func (c *layoutCtx) flexColumnWrapIntrinsic(b *Box, items []*flexItem) (min, max float64) {
	st := b.Style
	e := edgeSetNoPercent(st)
	limit := contentFromSpecified(st.Height.Px, st, e.bpV())
	rowGap, colGap := 0.0, 0.0
	if l := st.Flex.RowGap; l.IsLengthPercentage() && !l.HasPercent() {
		rowGap = math.Max(0, l.Resolve(0))
	}
	if l := st.Flex.ColumnGap; l.IsLengthPercentage() && !l.HasPercent() {
		colGap = math.Max(0, l.Resolve(0))
	}
	bfc := &bfcState{}
	lineH, lineW, lineMin := 0.0, 0.0, 0.0
	lines, lineN := 0, 0
	ms, me, _, _ := flexTrimSides(st, c.flexAxesOf(st))
	flush := func() {
		if lines > 0 {
			max += colGap
		}
		max += lineW
		min = math.Max(min, lineMin)
		lines++
		lineH, lineW, lineMin, lineN = 0, 0, 0, 0
	}
	count := 0
	for _, it := range items {
		cmin, cmax := c.contribution(it.box)
		ie := edgeSetNoPercent(it.st)
		var h float64
		if fl := &it.st.Flex; fl.Basis.Kind == LengthPx && !fl.BasisContent {
			h = contentFromSpecified(fl.Basis.Px, it.st, ie.bpV()) + ie.bpV()
		} else if v, ok := c.specifiedSize(it.st.Height, 0, false); ok {
			h = contentFromSpecified(v, it.st, ie.bpV()) + ie.bpV()
		} else {
			bw := math.Max(0, cmax-ie.ml-ie.mr)
			out := c.layoutBlock(it.box, flowIn{bfc: bfc, cbW: bw, fixedW: bw, hasFixedW: true, forceNewBFC: true, autoH: true, dir: st.Direction})
			h = out.frag.H
		}
		if w, ok := c.flexGrownRatioWidth(it, &ie, h, limit, len(items) == 1); ok {
			cmin, cmax = w+ie.ml+ie.mr, w+ie.ml+ie.mr
		}
		it.e = ie
		h += ie.mt + ie.mb
		// A margin that ends a column is trimmed, so the item fits when it
		// would be the last in it; the first item loses its start margin.
		if count > 0 && lineH+rowGap+h-it.mainSideMargin(me) > limit+1e-9 {
			flush()
		}
		if lineN == 0 {
			h -= it.mainSideMargin(ms)
		}
		if count > 0 && lineH > 0 {
			lineH += rowGap
		}
		count = 1
		lineN++
		lineH += h
		lineW = math.Max(lineW, cmax)
		lineMin = math.Max(lineMin, cmin)
	}
	if count > 0 {
		flush()
	}
	return
}

// flexGrownRatioWidth is the border-box width an item with a preferred aspect
// ratio and an automatic width gets in a column container when it alone
// fills a line and grows to the container's height: its main size, converted
// through the ratio (CSS Flexbox 1 section 9.4 step 7 and Sizing 4 section
// 5.1).
func (c *layoutCtx) flexGrownRatioWidth(it *flexItem, ie *edgeSet, baseH, limit float64, alone bool) (float64, bool) {
	st := it.st
	if !alone || st.Width.Kind != LengthAuto || st.Flex.Grow <= 0 {
		return 0, false
	}
	ratio := st.AspectRatio
	if it.replaced {
		info := c.replacedInfo(it.box)
		if r := info.ratio; r > 0 && (ratio == 0 || st.AspectAuto) {
			ratio = r
		}
	}
	if ratio <= 0 {
		return 0, false
	}
	h := math.Max(baseH, limit-ie.mt-ie.mb)
	h = math.Max(0, h-ie.bpV())
	if v, ok := pxLength(st.MaxHeight); ok {
		h = math.Min(h, contentFromSpecified(v, st, ie.bpV()))
	}
	cp := *st
	cp.AspectRatio = ratio
	return aspectWidth(&cp, h, ie) + ie.bpH(), true
}

// flexClampContribution applies the flex base size to the contributions of
// an item to its container's size: the base size is a maximum when the item
// cannot grow and a minimum when it cannot shrink (CSS Flexible Box Layout 1
// section 9.9.1).
func (c *layoutCtx) flexClampContribution(it *flexItem, cmin, cmax float64) (float64, float64) {
	st := it.st
	e := edgeSetNoPercent(st)
	bp := e.bpH()
	var base float64
	switch fl := &st.Flex; {
	case fl.BasisContent:
		return cmin, cmax
	case fl.Basis.Kind == LengthPx || fl.Basis.Kind == LengthCalc && !fl.Basis.HasPercent():
		base = contentFromSpecified(fl.Basis.Resolve(0), st, bp)
	case fl.Basis.Kind == LengthAuto && (st.Width.Kind == LengthPx || st.Width.Kind == LengthCalc && !st.Width.HasPercent()):
		base = contentFromSpecified(st.Width.Resolve(0), st, bp)
	default:
		return cmin, cmax
	}
	if v, ok := c.limitSize(st.MaxWidth, 0, false, st, bp, it.box, true); ok {
		base = math.Min(base, v)
	}
	if v, ok := c.limitSize(st.MinWidth, 0, false, st, bp, it.box, false); ok {
		base = math.Max(base, v)
	}
	outer := base + bp + e.ml + e.mr
	if st.MinWidth.Kind == LengthAuto && !isScrollContainer(st) {
		// The item cannot get smaller than its automatic minimum size,
		// which is its min-content size, or its specified width when that is
		// smaller (CSS Flexbox 1 section 4.5).
		am := cmin
		if it.box.Kind != BoxReplaced {
			mn, _ := c.intrinsicBox(it.box)
			am = mn + bp + e.ml + e.mr
			if st.Width.Kind == LengthPx || st.Width.Kind == LengthCalc && !st.Width.HasPercent() {
				am = math.Min(am, contentFromSpecified(st.Width.Resolve(0), st, bp)+bp+e.ml+e.mr)
			}
		}
		outer = math.Max(outer, am)
	}
	if st.Flex.Grow == 0 {
		cmin, cmax = math.Min(cmin, outer), math.Min(cmax, outer)
	}
	if st.Flex.Shrink == 0 {
		cmin, cmax = math.Max(cmin, outer), math.Max(cmax, outer)
	}
	return cmin, cmax
}

// flexHuge bounds the sizes the algorithm adds up, so that absurd values in
// a style sheet cannot overflow to infinity or not-a-number.
const flexHuge = 1e15

// flexFinite maps NaN to zero and limits a size to [-flexHuge, flexHuge].
func flexFinite(v float64) float64 {
	switch {
	case v != v:
		return 0
	case v > flexHuge:
		return flexHuge
	case v < -flexHuge:
		return -flexHuge
	}
	return v
}

// fieldsetLegend returns the rendered legend of a fieldset box, which sits in
// the block-start border and is not a flex item (HTML Standard section
// 15.5.12), or nil.
func (c *layoutCtx) fieldsetLegend(b *Box) *Box {
	if b.Node != NoNode && c.p.tree.Tag(b.Node) == "fieldset" {
		return renderedLegend(b, c.p.tree)
	}
	return nil
}

// flexTrimSides returns the physical edges (sideTop and so on) of the
// container that margin-trim reaches, as the ones on the main-start,
// main-end, cross-start and cross-end sides of its flex axes; zero for a side
// that is not trimmed.
func flexTrimSides(st *Style, ax flexAxes) (ms, me, cs, ce uint8) {
	t := st.MarginTrim.sides(st)
	if t == 0 {
		return
	}
	pair := func(a, b uint8, rev bool) (uint8, uint8) {
		if rev {
			return b, a
		}
		return a, b
	}
	horizMain := ax.row != st.WritingMode.Vertical()
	if horizMain {
		ms, me = pair(sideLeft, sideRight, ax.mainRev)
		cs, ce = pair(sideTop, sideBottom, ax.crossRev)
	} else {
		ms, me = pair(sideTop, sideBottom, ax.mainRev)
		cs, ce = pair(sideLeft, sideRight, ax.crossRev)
	}
	return ms & t, me & t, cs & t, ce & t
}

// sideMargin returns the item's margin on a physical side, zero for none.
func (it *flexItem) sideMargin(side uint8) float64 {
	switch side {
	case sideTop:
		return it.e.mt
	case sideRight:
		return it.e.mr
	case sideBottom:
		return it.e.mb
	case sideLeft:
		return it.e.ml
	}
	return 0
}

// mainSideMargin is sideMargin for a side on the main axis.
func (it *flexItem) mainSideMargin(side uint8) float64 {
	if side == 0 {
		return 0
	}
	return flexFinite(it.sideMargin(side))
}

// trimMargin discards the item's margin on a physical side; an auto margin
// stays, as it takes free space rather than being a margin to discard.
func (it *flexItem) trimMargin(side uint8) bool {
	switch {
	case side == sideTop && !it.e.mtAuto && it.e.mt != 0:
		it.e.mt = 0
	case side == sideRight && !it.e.mrAuto && it.e.mr != 0:
		it.e.mr = 0
	case side == sideBottom && !it.e.mbAuto && it.e.mb != 0:
		it.e.mb = 0
	case side == sideLeft && !it.e.mlAuto && it.e.ml != 0:
		it.e.ml = 0
	default:
		return false
	}
	return true
}

// trimLines applies margin-trim to the items that touch the container's
// edges: the first and last item of every line on the main axis, and every
// item of the first and last line on the cross axis (CSS Box 4 section 3.3).
func (fx *flexRun) trimLines(lines []*flexLine) {
	ms, me, cs, ce := flexTrimSides(fx.st, fx.ax)
	if ms|me|cs|ce == 0 {
		return
	}
	for li, ln := range lines {
		for ii, it := range ln.items {
			changed := false
			if ii == 0 {
				changed = it.trimMargin(ms) || changed
			}
			if ii == len(ln.items)-1 {
				changed = it.trimMargin(me) || changed
			}
			if li == 0 {
				changed = it.trimMargin(cs) || changed
			}
			if li == len(lines)-1 {
				changed = it.trimMargin(ce) || changed
			}
			if changed {
				it.mMS, it.mME, it.aMS, it.aME = fx.ax.mainMargins(&it.e)
				it.mCS, it.mCE, it.aCS, it.aCE = fx.ax.crossMargins(&it.e)
				it.mMS, it.mME, it.mCS, it.mCE = flexFinite(it.mMS), flexFinite(it.mME), flexFinite(it.mCS), flexFinite(it.mCE)
			}
		}
	}
}

// flipFlexSide swaps flex-start and flex-end.
func flipFlexSide(k AlignKind) AlignKind {
	if k == AlignFlexStart {
		return AlignFlexEnd
	}
	return AlignFlexStart
}

// isEditingHost reports whether the element has a contenteditable attribute
// that makes its content editable: empty, true or plaintext-only.
func (c *layoutCtx) isEditingHost(n NodeID) bool {
	v, ok := c.p.tree.Attr(n, "contenteditable")
	if !ok {
		return false
	}
	v = asciiLower(trimSpace(v))
	return v == "" || v == "true" || v == "plaintext-only"
}

// baselineGroup returns 0 for an item aligned by its first baseline and 1 for
// one aligned by its last baseline.
func baselineGroup(it *flexItem) int {
	if it.self.Kind == AlignLastBaseline {
		return 1
	}
	return 0
}
