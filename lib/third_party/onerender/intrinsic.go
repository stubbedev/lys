package onerender

import (
	"math"
	"unicode/utf8"
)

// intrinsicBox returns the min-content and max-content inline sizes of a
// box's content box (CSS Sizing 3 section 4).
func (c *layoutCtx) intrinsicBox(b *Box) (min, max float64) {
	var spanMin float64 // the widest spanner of a multi-column container
	if c.isIsland(b) {
		if c.hasIslandRoom {
			w := c.islandIntrinsic(b)
			return w, w
		}
		if c.sub[b] != nil {
			// Measured with tracks a parent gives it: not kept with the box.
			w := c.islandIntrinsic(b)
			return w, w
		}
		if !b.iintr.valid || b.iintr.vw != c.vw || b.iintr.vh != c.vh || b.iintr.fl != c.frame.flow() {
			w := c.islandIntrinsic(b)
			b.iintr = islandCache{intrinsicCache{valid: true, min: w, max: w}, c.vw, c.vh, c.frame.flow()}
		}
		return b.iintr.min, b.iintr.max
	}
	if c.sub[b] != nil && b.Style.IsGridContainer() && b.Kind == BoxBlock && b.Style.Contain&(ContainSize|ContainInlineSize) == 0 {
		// A subgrid sizes its tracks by the ones its parent gives it, so its
		// size is not cached with the box.
		return c.gridIntrinsic(b)
	}
	if b.intr.valid {
		return b.intr.min, b.intr.max
	}
	if c.depth > c.lim.MaxBoxDepth {
		return 0, 0
	}
	c.depth++
	c.work++
	defer func() { c.depth-- }()
	switch {
	case b.Style.Contain&(ContainSize|ContainInlineSize) != 0 && !isTableBox(b) && !(b.Style.IsGridContainer() && b.Kind == BoxBlock && b.Style.ContainIntrinsicW == 0 && !b.Style.ContainIntrinsicWSet) && c.p.ctlAutoW(b) == 0:
		// Size containment sizes the box as if it had no content (CSS
		// Containment 2 section 3.1); a table keeps its own columns. The
		// content's size is contain-intrinsic-width instead (CSS Sizing 4
		// section 5.2).
		ciw, _ := c.containIntrinsic(b)
		min, max = ciw, ciw
	case c.p.ctlAutoW(b) > 0:
		min, max = c.p.ctlAutoW(b), c.p.ctlAutoW(b)
		if b.Style.Width.HasPercent() {
			// Form controls are compressible replaced elements: a percentage
			// width gives them no least width (CSS Sizing 3 section 5.2.2).
			min = 0
		}
	case b.Style.IsGridContainer() && b.Kind == BoxBlock:
		min, max = c.gridIntrinsic(b)
	case isTableBox(b):
		min, max = c.tableIntrinsic(b)
	case b.Kind == BoxReplaced:
		w := c.replacedIntrinsicWidth(b)
		min, max = w, w
		if sw, _ := c.p.replacedSpecified(b, c.frame.Vertical()); sw.HasPercent() {
			min = 0
		}
	case b.Style.IsFlexContainer():
		min, max = c.flexIntrinsic(b)
	case hasInlineContent(b):
		min, max = c.inlineIntrinsic(b)
	default:
		var floatRun float64
		mc := b.Kind == BoxBlock && b.Style.isMulticol()
		for _, ch := range b.Children {
			if ch.Style.Display == DisplayNone {
				continue
			}
			if ch.OutOfFlow {
				if ch.Style.Float != FloatNone {
					cmin, cmax := c.contribution(ch)
					min = math.Max(min, cmin)
					if ch.Style.Clear != ClearNone {
						// A cleared float starts a new row of floats.
						floatRun = 0
					}
					floatRun += cmax
					max = math.Max(max, floatRun)
				}
				continue
			}
			floatRun = 0
			cmin, cmax := c.contribution(ch)
			if mc && holdsSpanner(ch) {
				// A spanner is as wide as the container, not as wide as a
				// column, so it does not set the width of the columns.
				spanMin = math.Max(spanMin, cmin)
				cmin = 0
			}
			min = math.Max(min, cmin)
			max = math.Max(max, cmax)
		}
	}
	var rawMin, rawMax float64
	if st := b.Style; st.AspectRatio > 0 && b.Kind != BoxReplaced && !isTableBox(b) {
		rawMin, rawMax = min, max
		rmin := min
		if _, ok := c.ratioLength(b, st.Height); ok && isCalcSizeAuto(st.MinWidth) {
			// calc-size(auto, ...) replaces the content-based automatic
			// minimum, so the content width does not hold the box open; the
			// minimum is applied from the style afterwards (CSS Values 5
			// section 10.1).
			min, max = c.ratioContribution(b, 0, 0, true)
		} else {
			min, max = c.ratioContribution(b, min, max, true)
		}
		if isScrollContainer(st) {
			// A scroll container has no content-based minimum, and the
			// size its ratio transfers is not a minimum either.
			min = rmin
		}
	}
	if b.Kind == BoxBlock && b.Style.isMulticol() {
		min, max = multicolIntrinsic(b.Style, min, max, spanMin)
	}
	if w := c.intrinsicBarWidth(b); w > 0 {
		min += w
		max += w
	}
	b.intr = intrinsicCache{valid: true, min: min, max: max, rawMin: rawMin, rawMax: rawMax}
	return
}

// contentMinWidth is the content-based automatic minimum width of a box: its
// min-content width, which for a box with a preferred ratio leaves out the
// limits its heights transfer through the ratio (CSS Sizing 4 section 5.1: a
// transferred maximum does not clamp the automatic minimum).
func (c *layoutCtx) contentMinWidth(b *Box) float64 {
	mn, _ := c.intrinsicBox(b)
	if b.Style.AspectRatio > 0 && b.Kind != BoxReplaced && !isTableBox(b) && !c.isIsland(b) && b.intr.valid {
		mn = b.intr.rawMin + c.intrinsicBarWidth(b)
	}
	return mn
}

// intrinsicBoxBase is intrinsicBox without the minimum height's transfer
// through a preferred aspect ratio, which a flex item's base size leaves out
// (CSS Flexbox 1 section 9.2 step 3).
func (c *layoutCtx) intrinsicBoxBase(b *Box) (min, max float64) {
	min, max = c.intrinsicBox(b)
	st := b.Style
	if st.AspectRatio > 0 && b.Kind != BoxReplaced && !isTableBox(b) && !c.isIsland(b) && b.intr.valid {
		bar := c.intrinsicBarWidth(b)
		min, max = c.ratioContribution(b, b.intr.rawMin-bar, b.intr.rawMax-bar, false)
		min, max = min+bar, max+bar
	}
	return
}

// contribution is a child's min and max contribution to its container's
// intrinsic size: its margin box width, using a specified width when it has
// one (CSS Sizing 3 section 5).
func (c *layoutCtx) contribution(b *Box) (min, max float64) {
	if isTableBox(b) {
		return c.tableContribution(b)
	}
	st := b.Style
	e := edgeSetNoPercent(st)
	bp := e.bpH()
	mm := e.ml + e.mr
	mn, mx := c.intrinsicBox(b)
	wl := st.Width
	if b.Kind == BoxReplaced {
		wl, _ = c.p.replacedSpecified(b, c.frame.Vertical())
	}
	if wl.Kind == LengthPx || wl.Kind == LengthCalc && !wl.HasPercent() {
		w := contentFromSpecified(wl.Resolve(0), st, bp)
		mn, mx = w, w
	} else if wl.Kind == LengthMinContent {
		mx = mn
	} else if wl.Kind == LengthMaxContent {
		mn = mx
	} else if wl.Kind == LengthFitContent && wl.HasArg && !wl.HasPercent() {
		// fit-content(<length>) clamps the length between the content sizes; a
		// percentage is cyclic here and counts as auto (CSS Sizing 3 section
		// 5.2.1).
		w := math.Min(mx, math.Max(mn, contentFromSpecified(wl.Resolve(0), st, bp)))
		mn, mx = w, w
	} else if wl.Kind == LengthCalcSize {
		// calc-size() maps the content sizes through its expression, the min
		// and the max separately (CSS Values 5 section 10.1).
		if v, ok := wl.calcSizeFixed(0, false); ok {
			w := contentFromSpecified(v, st, bp)
			mn, mx = w, w
		} else if wl.basis != nil && !wl.HasPercent() {
			at := func(size float64) float64 {
				if st.BoxSizing == BoxSizingBorder {
					size += bp
				}
				return contentFromSpecified(wl.calcSizeValue(size, 0), st, bp)
			}
			smn, smx := mn, mx
			switch wl.basis.Kind {
			case LengthMinContent:
				smx = mn
			case LengthMaxContent:
				smn = mx
			}
			mn, mx = at(smn), at(smx)
		}
	}
	if sw, _ := c.p.replacedSpecified(b, c.frame.Vertical()); b.Kind == BoxReplaced && (sw.HasPercent() || st.MaxWidth.HasPercent() && !c.isIsland(b)) {
		// A replaced box with a percentage width or maximum width is
		// compressible: it contributes no least width (CSS Sizing 3 section
		// 5.2.2).
		mn = 0
	}
	if v, ok := c.limitSize(st.MaxWidth, 0, false, st, bp, b, true); ok {
		mn, mx = math.Min(mn, v), math.Min(mx, v)
	}
	if v, ok := c.limitSize(st.MinWidth, 0, false, st, bp, b, false); ok {
		mn, mx = math.Max(mn, v), math.Max(mx, v)
	}
	return mn + bp + mm, mx + bp + mm
}

// edgeSetNoPercent resolves margins and paddings with percentages as 0.
func edgeSetNoPercent(st *Style) edgeSet {
	return resolveEdges(st, 0)
}

// inlineIntrinsic measures an inline formatting context: the widest word
// chunk for min-content, the widest line without soft wraps for max-content.
func (c *layoutCtx) inlineIntrinsic(b *Box) (min, max float64) {
	in := inlineIn{w: 1e7, dir: b.Style.Direction, measure: true}
	if h, ok := c.definiteHeightOf(b, 0); ok {
		// Percentage heights of atomic content resolve against a height the
		// style sheet fixes (CSS Sizing 3 section 5.2.1).
		in.cbH, in.cbHDef = h, true
		for a := b; a != nil; a = a.Parent {
			a.pctDesc = true
		}
	}
	defer c.p.fpool.releasePieces(c.p.fpool.markPieces())
	pa := c.buildPara(b, in, true)
	c.buildAtoms(pa)
	line := 0.0 // width of the current line (max-content)
	lineTrail := 0.0
	lineFloats := 0
	chunk := 0.0 // width of the current chunk (min-content)
	chunkTrail := 0.0
	// The indent sits before the first chunk, so the first line can never be
	// narrower than that chunk plus the indent (CSS Text 3 section 7.1;
	// browsers count it in min-content too). A percentage counts as zero
	// while sizing (CSS Sizing 3 section 5.2.1).
	firstIndent := 0.0
	if ind := b.Style.TextIndent; ind.IsLengthPercentage() && !b.Style.TextIndentHanging {
		firstIndent = math.Max(ind.Resolve(0), 0)
	}
	loose := 0.0 // width of the chunk's text that breaks anywhere, where Options.WordClaim has it claim some
	flushChunk := func() {
		if w := chunk - chunkTrail; w > 0 || chunk > 0 {
			if loose > 0 {
				w = math.Min(w, chunk-loose+c.p.opts.WordClaim)
			}
			if firstIndent != 0 {
				w += firstIndent
				firstIndent = 0
			}
			if w > min {
				min = w
			}
		}
		chunk, chunkTrail, loose = 0, 0, 0
	}
	// Hanging punctuation lies outside the line, so it does not widen the
	// box: an opening mark on the first line, and a closing mark or stop that
	// hangs even when it fits on the last (CSS Text 3 section 8.1).
	firstHang, lastText, firstLine := 0.0, -1, true
	endHung := 0.0
	if b.Style.HangingPunctuation&HangFirst != 0 {
		firstHang = firstHangWidth(pa, 0)
	}
	lineIndent := 0.0
	if ind := b.Style.TextIndent; ind.IsLengthPercentage() {
		lineIndent = ind.Resolve(0)
	}
	flushLine := func(last bool) {
		if lineTrail < 0 {
			// A line of max-content width never wraps, so the hyphen of a
			// soft hyphen at its end is not shown (CSS Text 3 section 6.1).
			lineTrail = 0
		}
		w := line - lineTrail
		if firstLine {
			w -= firstHang
			// The indent belongs to the first line only: a later line after
			// a forced break starts at the edge (CSS Text 3 section 7.1).
			if !b.Style.TextIndentHanging {
				w = math.Max(w+lineIndent, 0)
			}
			firstLine = false
		}
		if last && lastText >= 0 {
			if hw, always := endHang(pa.atoms, lastText, pa, true); always {
				w -= hw
				endHung = hw
			}
		}
		if w > max {
			max = w
		}
		line, lineTrail, lineFloats = 0, 0, 0
	}
	for k := range pa.atoms {
		a := &pa.atoms[k]
		switch a.kind {
		case aFloat:
			cmin, cmax := c.contribution(pa.items[a.item].box)
			if cmin > min {
				min = cmin
			}
			if pa.items[a.item].box.Style.Clear != ClearNone && lineFloats > 0 {
				// A cleared float starts a new row once floats precede it.
				flushLine(false)
			}
			lineFloats++
			// A float shares its line with the text around it (CSS 2.2
			// section 9.5).
			line += cmax
			lineTrail = 0
			continue
		case aAbs:
			continue
		}
		if a.breakBefore || a.kind == aBreak && false {
			flushChunk()
		}
		w := a.w
		if a.tabs {
			// A tab advances to the next tab stop, counted from the line's
			// start (CSS Text 3 section 4.2).
			x := line
			if firstLine && b.Style.TextIndent.IsLengthPercentage() && !b.Style.TextIndentHanging {
				x += math.Max(b.Style.TextIndent.Resolve(0), 0)
			}
			w = c.tabbedWidth(pa, a, x)
		}
		if a.kind == aAtomic {
			cmin, cmax := c.contribution(pa.items[a.item].box)
			if cut := pa.items[a.item].ovCut; cut > 0 {
				cmin, cmax = math.Max(cmin-cut, 0), math.Max(cmax-cut, 0)
			}
			w = cmax
			if cmin > min {
				min = math.Max(min, cmin)
			}
			// the atomic's min size counts toward the chunk through w; use max for the line
			chunk += cmin
			line += cmax
			chunkTrail, lineTrail = 0, 0
			continue
		}
		prevChunkTrail, prevLineTrail := chunkTrail, lineTrail
		if st := pa.items[a.item].st; a.kind == aText && a.p != nil && st != nil && !st.NoWrap && (st.OverflowWrap == OverflowWrapAnywhere || st.WordBreak == WordBreakBreakWord) {
			// Every character boundary is a soft wrap opportunity for
			// overflow-wrap: anywhere, and for word-break: break-word, which
			// acts as it, so the widest cluster is the min-content width of
			// the atom (CSS Text 3 section 5.5).
			if c.p.opts.WordClaim > 0 {
				chunk += w
				loose += w
			} else {
				flushChunk()
			}
			// Spaces that hang at the end of a line are not part of any cluster
			// that has to fit.
			end := a.e
			for end > a.s && pa.ps[end-1] == ' ' && (a.trail > 0 || a.hang > 0) {
				end--
			}
			prev := a.p.xAt(a.s)
			widest := 0.0
			for _, ct := range a.p.cuts {
				if off := int(ct.off); off > a.s && off < end {
					widest, prev = math.Max(widest, ct.x-prev), ct.x
				}
			}
			if end > a.s {
				widest = math.Max(widest, a.p.xAt(end)-prev)
			}
			min = math.Max(min, widest)
		} else {
			chunk += w
		}
		line += w
		if a.kind == aText {
			chunkTrail, lineTrail = a.trail, a.trail
			if a.hang > 0 {
				chunkTrail = a.hang
			}
			if a.hangIdeo {
				// Ideographic spaces at the end of a line hang, so they do
				// not widen the box (CSS Text 3 section 4.1.3).
				chunkTrail, lineTrail = a.hang+a.trail, a.hang+a.trail
				if a.hang+a.trail >= a.w-1e-9 {
					chunkTrail, lineTrail = chunkTrail+prevChunkTrail, lineTrail+prevLineTrail
				}
			}
			if a.allSpace {
				// Spaces after text hang with whatever hung before them; the
				// text itself stays in the width.
				chunkTrail, lineTrail = prevChunkTrail+w, prevLineTrail+w
			}
		} else if w != 0 {
			chunkTrail, lineTrail = 0, 0
		}
		if a.kind == aBreak || a.kind == aText && a.e > a.s && pa.ps[a.e-1] == '\n' && pa.brk[a.e]&2 != 0 {
			flushChunk()
			flushLine(false)
		}
		if a.kind == aText && a.e > a.s {
			lastText = k
		}
	}
	if chunkTrail < 0 {
		// Nothing wraps after the last chunk, so no hyphen is shown there.
		chunkTrail = 0
	}
	flushChunk()
	flushLine(true)
	// Negative margins can make the widest line narrower than the widest
	// chunk; the max-content size is never below the min-content size (CSS
	// Sizing 3 section 4.1). Both sizes carry the first-line indent.
	// The hanging marks are outside the minimum as well.
	mn := min - firstHang - endHung
	if lineIndent < 0 && !b.Style.TextIndentHanging {
		// The minimum counts only a positive indent; a negative one still
		// pulls the first line in.
		mn = math.Max(mn+lineIndent, 0)
	}
	if max < mn {
		max = mn
	}
	// text-indent adds to the first line of max-content
	// A percentage in the indent counts as zero while sizing (CSS Sizing 3
	// section 5.2.1).
	if ind := b.Style.TextIndent; ind.IsLengthPercentage() && b.Style.TextIndentHanging {
		if v := ind.Resolve(0); v != 0 {
			max = math.Max(max+v, 0)
		}
	}
	return
}

var _ = utf8.RuneError

// intrinsicBarWidth is the room a scroll container's vertical scrollbar and
// gutters add to its intrinsic inline sizes.
func (c *layoutCtx) intrinsicBarWidth(b *Box) float64 {
	if c.p.opts.Scrollbars != ScrollbarsClassic || b.ovProp {
		return 0
	}
	st := b.Style
	bars := barSet{v: st.OverflowY == OverflowScroll || st.OverflowY == OverflowAuto && b.bars.v}
	rm := barRoomFor(st, st.OverflowY, bars, c.p.opts.Scrollbars)
	return rm.l + rm.r
}

// pxLength resolves a length that needs no containing block.
func pxLength(l Length) (float64, bool) {
	switch l.Kind {
	case LengthPx:
		return l.Px, true
	case LengthCalc:
		if !l.HasPercent() {
			return l.Resolve(0), true
		}
	}
	return 0, false
}

// ratioContribution adjusts the content-box intrinsic widths of a box with a
// preferred aspect ratio: a definite height gives the width it transfers
// through the ratio, which the content can only widen, and the maximum height
// bounds the width the same way (CSS Sizing 4 section 5.1). The minimum height
// does too, unless minHeight is false.
func (c *layoutCtx) ratioContribution(b *Box, min, max float64, minHeight bool) (float64, float64) {
	st := b.Style
	e := edgeSetNoPercent(st)
	var minH, maxH float64
	hasMax := false
	if v, ok := c.ratioLength(b, st.MaxHeight); ok {
		maxH, hasMax = contentFromSpecified(v, st, e.bpV()), true
	}
	if v, ok := c.ratioLength(b, st.MinHeight); ok {
		minH = contentFromSpecified(v, st, e.bpV())
	}
	if v, ok := c.ratioLength(b, st.Height); ok {
		h := contentFromSpecified(v, st, e.bpV())
		if hasMax {
			h = math.Min(h, maxH)
		}
		t := aspectWidth(st, math.Max(h, minH), &e)
		min, max = math.Max(min, t), math.Max(max, t)
	}
	if hasMax {
		m := aspectWidth(st, maxH, &e)
		min, max = math.Min(min, m), math.Min(max, m)
	}
	if minHeight && minH > 0 {
		m := aspectWidth(st, minH, &e)
		min, max = math.Max(min, m), math.Max(max, m)
	}
	return min, max
}

// ratioTransferred is the content width a box with a preferred aspect ratio
// and a definite height has as a content keyword (min-content, max-content,
// fit-content): the height, limited by its maximum and minimum, converted
// through the ratio, whatever the content is (CSS Sizing 4 section 5.1).
func (c *layoutCtx) ratioTransferred(b *Box) (float64, bool) {
	st := b.Style
	if st.AspectRatio <= 0 || b.Kind == BoxReplaced || isTableBox(b) {
		return 0, false
	}
	v, ok := c.ratioLength(b, st.Height)
	if !ok {
		return 0, false
	}
	e := edgeSetNoPercent(st)
	h := contentFromSpecified(v, st, e.bpV())
	if m, ok := c.ratioLength(b, st.MaxHeight); ok {
		h = math.Min(h, contentFromSpecified(m, st, e.bpV()))
	}
	if m, ok := c.ratioLength(b, st.MinHeight); ok {
		h = math.Max(h, contentFromSpecified(m, st, e.bpV()))
	}
	return aspectWidth(st, h, &e), true
}

// ratioLength resolves a height of a box with a preferred ratio to a length
// for transfer through the ratio: a length as it is, a percentage when the
// style sheet makes the height it refers to definite (CSS Sizing 3 section
// 5.2.1).
func (c *layoutCtx) ratioLength(b *Box, l Length) (float64, bool) {
	if v, ok := pxLength(l); ok {
		return v, true
	}
	if l.HasPercent() {
		if cbh, ok := c.definiteHeightAbove(b); ok {
			for a := b; a != nil; a = a.Parent {
				a.pctDesc = true
			}
			return l.Resolve(cbh), true
		}
	}
	return 0, false
}

// holdsSpanner reports whether a box is a column spanner or has one among the
// blocks inside it (a spanner may sit in nested blocks as long as none of them
// starts a formatting context; the walk is bounded and leaves nested
// multi-column containers alone).
func holdsSpanner(b *Box) bool {
	stack := []*Box{b}
	for budget := 0; len(stack) > 0 && budget < 4096; budget++ {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x.Style == nil {
			continue
		}
		if x.Style.ColumnSpanAll {
			return true
		}
		if x.Kind == BoxBlock && !x.Style.isMulticol() && !x.Atomic {
			stack = append(stack, x.Children...)
		}
	}
	return false
}

// multicolIntrinsic turns the intrinsic sizes of a multi-column container's
// content into the container's. Its max-content holds every column side by
// side, and no column is narrower than column-width. Its min-content is one
// column when a column width is given, else one column of content for each
// column of the count; a spanner has to fit too (CSS Multi-column 1 section
// 3.4; observed in browsers). spanMin is the widest min-content of a spanner.
func multicolIntrinsic(st *Style, min, max, spanMin float64) (float64, float64) {
	gap := st.FontSize
	if st.ColumnGap.Kind != LengthAuto {
		gap = math.Max(0, st.ColumnGap.Resolve(0))
	}
	switch {
	case st.ColumnWidthSet:
		min = st.ColumnWidth
		max = math.Max(max, st.ColumnWidth)
	case st.ColumnCount > 1:
		n := float64(min64i(st.ColumnCount, maxColumns))
		min = float64(n*min) + float64((n-1)*gap)
	}
	if st.ColumnCount > 1 {
		n := float64(min64i(st.ColumnCount, maxColumns))
		max = float64(n*max) + float64((n-1)*gap)
	}
	min = math.Max(min, spanMin)
	return min, math.Max(min, max)
}

func min64i(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// containIntrinsic returns the inline and block sizes a size-contained box
// takes for its contents: contain-intrinsic-width and -height, exchanged in a
// vertical frame, where the width is the block size (CSS Sizing 4 section
// 5.2). A replaced box keeps them physical.
func (c *layoutCtx) containIntrinsic(b *Box) (inline, block float64) {
	if c.frame.Vertical() && b.Kind != BoxReplaced {
		return b.Style.ContainIntrinsicH, b.Style.ContainIntrinsicW
	}
	return b.Style.ContainIntrinsicW, b.Style.ContainIntrinsicH
}
