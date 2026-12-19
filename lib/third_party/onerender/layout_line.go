package onerender

import (
	"bytes"
	"math"
	"slices"
	"sort"
)

type boxPiece struct {
	item    int
	x0, x1  float64
	have    bool
	off     float64 // baseline offset from the root baseline, y down
	a, d    float64 // leading-adjusted ascent and descent
	m       fontMetrics
	hasOff  bool
	valign  VerticalAlign
	aligned int // 0 none, 1 top, 2 bottom, 3 center
	// segs are the stretches of the line the box occupies when bidi
	// reordering has put text of other boxes between its parts (CSS 2.2
	// section 9.10; UAX 9): one fragment each.
	segs []boxSeg
}

// boxSeg is one visually contiguous stretch of an inline box on a line.
type boxSeg struct {
	x0, x1     float64
	vis        int  // the wide-atom count at which the next atom still continues it
	start, end bool // holds the box's own start or end edge
}

// edgeEv records what a box-edge or content atom adds to the inline boxes
// that enclose it, so a second pass in visual order can cut each box into
// its contiguous stretches.
type edgeEv struct {
	item       int
	x0, x1     float64
	ok         bool
	start, end bool
}

// halfLeading splits the leading of a line-height around a font's content
// area. The upper half is rounded down (observed in browsers).
func leadingAD(m fontMetrics, lh float64) (a, d float64) {
	leading := lh - (m.ascent + m.descent)
	// Layout runs in device pixels, so the half rounds down to a whole
	// device pixel, 1/q px.
	q := m.q
	if q < 1 {
		q = 1
	}
	half := math.Floor(float64(leading*q)/2) / q
	if m.under {
		// The smaller half goes to the font's over side, which is the
		// frame's bottom here.
		return m.ascent + (leading - half), m.descent + half
	}
	return m.ascent + half, m.descent + (leading - half)
}

func (c *layoutCtx) buildLine(b *Box, pa *para, i, end int, forced bool, lineTop, l, r, indent, lineW float64, first bool, openStack *[]int, in inlineIn, out *inlineOut, strutM fontMetrics) lineResult {
	st := b.Style
	if pa.blockSt != nil {
		st = pa.blockSt
	}
	orig := pa.atoms[i:end]
	A, pre, _ := cloneEdges(pa, orig, *openStack)
	res := lineResult{}
	rtl := st.Direction == DirectionRTL
	if st.Bidi == UnicodeBidiPlaintext {
		// The paragraph takes its direction from its first strong
		// character, and start alignment follows it (CSS Writing Modes 4
		// section 2.2).
		rtl = pa.dirLevel() == 1
		// Each preserved line break starts a paragraph of its own, with a
		// direction of its own (UAX #9 rule P1).
		for _, a := range orig {
			if a.kind != aText && a.kind != aAtomic && a.kind != aBreak {
				continue
			}
			ps := a.s
			if ps > len(pa.ps) {
				ps = len(pa.ps)
			}
			if k := bytes.LastIndexByte(pa.ps[:ps], '\n'); k >= 0 && k+1 < len(pa.runeIdx) {
				if r := int(pa.runeIdx[k+1]); r < len(pa.levels) {
					rtl = pa.levels[r]&1 == 1
				}
			}
			break
		}
	}

	var belowLine []int // block-level absolute boxes that sit under this line
	ls := c.p.fpool.getLine()
	defer c.p.fpool.putLine(ls)
	// Content and trailing trim.
	hasContent := forced
	for k := range A {
		a := &A[k]
		switch a.kind {
		case aText:
			hasContent = true
		case aAtomic, aBreak:
			hasContent = true
		case aOpen, aClose:
			if a.w != 0 {
				hasContent = true
			}
		}
	}
	// Per-atom effective widths (trailing spaces trimmed from the end).
	w := zeroF(&ls.w, len(A))
	// Tab stops count from the container edge, so the indent shifts them
	// (CSS Text 3 section 4.2).
	tabX := indent
	for k := range A {
		w[k] = A[k].w
		if A[k].tabs {
			w[k] = c.tabbedWidth(pa, &A[k], tabX)
		}
		tabX += w[k]
	}
	trim := 0.0
	trimSp := zeroI(&ls.trimSp, len(A)) // spaces trimmed from the end of a text atom
	paraEnds := end == len(pa.atoms)
	for k := len(A) - 1; k >= 0; k-- {
		at := &A[k]
		if at.kind == aText && at.ell {
			paraEnds = false
		}
		if at.kind == aText && (pa.items[at.item].wbr || at.ell) {
			// A <wbr> is not content: spaces before it still end the line. The
			// block overflow ellipsis is not text the line trims either: what
			// precedes it ends the line, so a soft hyphen there shows.
			continue
		}
		if at.kind == aText {
			if at.allSpace {
				trim += w[k]
				w[k] = 0
				continue
			}
			if at.trail < 0 && paraEnds {
				// A soft hyphen shows only where a line breaks; the end of the
				// paragraph is not a break (CSS Text 3 section 6.1).
				break
			}
			w[k] -= at.trail
			trim += at.trail
			for o := at.e; o > at.s && pa.ps[o-1] == ' '; o-- {
				trimSp[k]++
			}
			break
		}
		// The padding and border after the last text of an inline box do not
		// keep the spaces before them on the line (CSS Text 3 section 4.1.3).
		if (at.kind == aOpen && at.w == 0) || at.kind == aClose || at.kind == aFloat || at.kind == aAbs || at.kind == aBreak {
			continue
		}
		break
	}
	used := 0.0
	for k := range A {
		used += w[k]
	}
	hangOut := 0.0 // the hanging width left out of used
	if st.TextAlign != TextAlignJustify || forced || end >= len(pa.atoms) {
		// Spaces that hang at the end of a line are left out when the line
		// is aligned. At a soft wrap they hang unconditionally; before a
		// forced break or at the end of the block they hang only for the
		// part that does not fit (CSS Text 3 section 4.1.3).
		// uncond is the part of hang that hangs whether or not it fits: an
		// ideographic space hangs when everything after it on the line hangs,
		// and so do preserved spaces right before one. The preserved spaces
		// that end the line hang only for the part that does not fit, and
		// ideographic spaces before them hang only if all of those do (CSS Text
		// 3 section 4.1.3).
		capped := forced || end >= len(pa.atoms)
		overflow := math.Max(used-math.Max(r-l-indent, 0), 0)
		uncond, cond, unHang := 0.0, 0.0, false
		inRubyContent := b.Style.Display == DisplayRubyBase || b.Style.Display == DisplayRubyText || b.Parent != nil && b.Parent.rubyCol
		for k := len(A) - 1; k >= 0; k-- {
			at := &A[k]
			if at.kind == aText && at.hang > 0 && !at.allSpace {
				if at.hangIdeo && inRubyContent {
					// The content of a ruby base or annotation does not end the
					// line: its spaces hang only for what overflows.
					if at.hang+at.trail < at.w-1e-6 {
						cond += at.hang
						break
					}
					cond += w[k]
					continue
				}
				if at.hangIdeo {
					if capped && cond > overflow+1e-6 {
						break
					}
					whole := at.hang+at.trail >= at.w-1e-6
					if whole {
						uncond += w[k]
					} else {
						uncond += at.hang
					}
					unHang = unHang || cond == 0
					if !whole {
						break
					}
					continue
				}
				if !capped || unHang {
					uncond += at.hang
				} else {
					cond += at.hang
				}
				if at.hang < w[k]-1e-6 {
					break
				}
				continue
			}
			if at.kind == aText && w[k] != 0 || at.kind == aAtomic {
				break
			}
		}
		hang := uncond + cond
		if capped {
			hang = uncond + math.Min(cond, overflow)
		}
		used -= hang
		hangOut = hang
	}

	// Alignment.
	indentL, indentR := indent, 0.0
	if rtl {
		indentL, indentR = 0, indent
	}
	availW := r - l - indentL - indentR
	// A stop or closing mark that ends the line hangs outside it
	// (hanging-punctuation); how much depends on the keyword.
	punctHung := 0.0
	if kk := lastTextAtom(A); kk >= 0 && A[kk].punctW > 0 {
		if hw, always := endHang(A, kk, pa, end >= len(pa.atoms)); hw > 0 {
			// The line's end already leaves out what the halt trim took.
			hw = math.Max(hw-A[kk].punctTrim, 0)
			punctHung = hw
			if !always {
				punctHung = math.Min(hw, math.Max(used-availW, 0))
			}
			used -= punctHung
		}
	}
	free := availW - used
	align := st.TextAlign
	lastLine := end >= len(pa.atoms) || forced
	if lastLine && endsWithEllipsis(A) {
		// A line the block overflow ellipsis ends is not the last line of
		// its paragraph: what follows is only hidden, so it justifies
		// (CSS Overflow 4 section 4.2).
		lastLine = false
	}
	if lastLine {
		switch st.TextAlignLast {
		case TextAlignAuto:
			if align == TextAlignJustify {
				align = TextAlignLeft
				if rtl {
					align = TextAlignRight
				}
			}
		default:
			align = st.TextAlignLast
		}
	}
	if align == TextAlignJustify && st.TextJustifyNone {
		// text-justify: none turns justification off (CSS Text 3 section 7.3).
		align = TextAlignLeft
		if rtl {
			align = TextAlignRight
		}
	}
	// start and end follow the paragraph's resolved direction, which for
	// unicode-bidi: plaintext comes from its first strong character.
	switch align {
	case TextAlignMatchParent, TextAlignStart:
		align = TextAlignLeft
		if rtl {
			align = TextAlignRight
		}
	case TextAlignEnd:
		align = TextAlignRight
		if rtl {
			align = TextAlignLeft
		}
	}
	x0 := l + indentL
	extraPerSpace := 0.0
	hangSp := zeroI(&ls.hangSp, len(A)) // hanging preserved spaces of a justified line, by atom
	switch align {
	case TextAlignRight:
		if free > 0 || rtl {
			x0 = r - indentR - used
		}
	case TextAlignCenter:
		if free > 0 {
			x0 = l + indentL + float64(free/2)
		} else if rtl {
			x0 = r - indentR - used
		}
	case TextAlignJustify:
		// Preserved spaces that hang at the line end are not part of the
		// line being justified (CSS Text 3 sections 4.1.3 and 7.3).
		hangW := 0.0
		for k := len(A) - 1; k >= 0; k-- {
			at := &A[k]
			if at.kind == aText && at.hang > 0 {
				hangW += at.hang
				hangSp[k] = max(at.hangSp-trimSp[k], 0)
				if at.hang < at.w-1e-6 {
					break
				}
				continue
			}
			if at.kind == aClose || at.kind == aFloat || at.kind == aAbs || at.kind == aBreak || at.kind == aOpen && at.w == 0 {
				continue
			}
			break
		}
		free += hangW
		if free > 0 {
			// Spaces that stay on the line, including those between atomic
			// inline boxes, take the extra room equally (CSS Text 3 section
			// 7.3); spaces trimmed at the line end are not opportunities.
			sp := 0
			for k := range A {
				if A[k].kind != aText || w[k] == 0 {
					continue
				}
				n := A[k].spaces + A[k].nbsp - trimSp[k] - hangSp[k]
				if n > 0 {
					sp += n
				}
			}
			if sp > 0 {
				extraPerSpace = free / float64(sp)
			}
		}
		if rtl && extraPerSpace == 0 {
			x0 = r - indentR - used
		}
	}

	// Visual order (UAX 9 rule L2).
	order := zeroI(&ls.order, len(A))
	for k := range order {
		order[k] = k
	}
	maxLv, minOdd := uint8(0), uint8(255)
	for k := range A {
		lv := A[k].level
		if lv > maxLv {
			maxLv = lv
		}
		if lv&1 == 1 && lv < minOdd {
			minOdd = lv
		}
	}
	// the paragraph direction rules apply to edge atoms too
	if maxLv > 0 || pa.dirLevel() == 1 {
		base := uint8(pa.dirLevel())
		if base == 1 && maxLv < 1 {
			maxLv = 1
		}
		lowOdd := minOdd
		if lowOdd == 255 {
			lowOdd = 1
		}
		for lv := maxLv; lv >= lowOdd && lv > 0; lv-- {
			for s := 0; s < len(order); {
				if A[order[s]].level < lv {
					s++
					continue
				}
				e := s
				for e < len(order) && A[order[e]].level >= lv {
					e++
				}
				for p, q := s, e-1; p < q; p, q = p+1, q-1 {
					order[p], order[q] = order[q], order[p]
				}
				s = e
			}
		}
	}
	placeBoxEdges(pa, A, order)
	if hangOut > 0 && rtl {
		// Hanging spaces that sit at the left edge of the line (the end of
		// a right-to-left line) stick out past the aligned text.
		for _, k := range order {
			at := &A[k]
			if at.kind != aText || at.hang <= 0 || !(at.hang >= w[k]-1e-6 || at.hangIdeo && at.hang+at.trail >= at.w-1e-6) {
				if at.kind == aText && w[k] == 0 || at.kind != aText && w[k] == 0 {
					continue
				}
				break
			}
			x0 -= w[k]
		}
	}
	if rtl && punctHung > 0 {
		x0 -= punctHung // the mark that ends a right-to-left line is on its left
	}
	xs := zeroF(&ls.xs, len(A))
	cur := x0
	for _, k := range order {
		xs[k] = cur
		ww := w[k]
		if A[k].kind == aText && extraPerSpace != 0 && w[k] > 0 {
			ww += float64(extraPerSpace * float64(A[k].spaces+A[k].nbsp-trimSp[k]-hangSp[k]))
		}
		w[k] = ww
		cur += ww
	}

	// Presence of inline boxes and their vertical metrics.
	pieces := map[int]*boxPiece{}
	closedHere := map[*Box]bool{}
	var order2 []int // box item indexes outer first by first sight
	getPiece := func(idx int) *boxPiece {
		if p, ok := pieces[idx]; ok {
			return p
		}
		p := &boxPiece{item: idx}
		pieces[idx] = p
		order2 = append(order2, idx)
		return p
	}
	ev := zeroEv(&ls.ev, len(A))
	note := func(boxItem int, x0, x1 float64) {
		for idx := boxItem; idx >= 0; idx = pa.items[idx].parent {
			p := getPiece(idx)
			if !p.have {
				p.x0, p.x1, p.have = x0, x1, true
			} else {
				if x0 < p.x0 {
					p.x0 = x0
				}
				if x1 > p.x1 {
					p.x1 = x1
				}
			}
		}
	}
	curK := 0
	note0 := note
	note = func(boxItem int, x0, x1 float64) {
		note0(boxItem, x0, x1)
		ev[curK].item, ev[curK].x0, ev[curK].x1, ev[curK].ok = boxItem, x0, x1, true
		switch A[curK].kind {
		case aOpen:
			ev[curK].start = !A[curK].synth
		case aClose:
			ev[curK].end = !A[curK].synth
		}
	}
	for k := range A {
		curK = k
		a := &A[k]
		it := &pa.items[a.item]
		switch a.kind {
		case aOpen:
			if it.box != nil && it.box.Continuation && w[k] == 0 && k+1 < len(A) && A[k+1].kind == aClose && pa.items[A[k+1].item].parent == a.item {
				// The part of an inline box that continues after a block it
				// contained makes no fragment when nothing follows in it.
				break
			}
			x0b, x1b := xs[k], xs[k]+w[k]
			if it.st != nil && it.st.Direction == DirectionRTL {
				// The start edge of a right-to-left box is on its right.
				x1b -= it.startMargin(pa.cbW)
			} else {
				x0b += it.startMargin(pa.cbW)
			}
			note(a.item, x0b, x1b)
		case aClose:
			if !a.synth {
				closedHere[it.box] = true
			}
			x0b, x1b := xs[k], xs[k]+w[k]
			if it.st != nil && it.st.Direction == DirectionRTL {
				x0b += it.endMargin(pa.cbW)
			} else {
				x1b -= it.endMargin(pa.cbW)
			}
			if w[k] == 0 {
				// A box that ended right after a line break, with no edge
				// and nothing else on this line, makes no fragment here.
				if p, ok := pieces[it.parent]; !ok || !p.have {
					break
				}
			}
			note(it.parent, x0b, x1b)
		case aText, aAtomic, aBreak:
			note(it.parent, xs[k], xs[k]+w[k])
		}
	}
	// carried boxes with no atoms still need no piece.

	// Cut each box into the stretches that are visually contiguous: bidi
	// reordering can leave text of other boxes between two parts of one box,
	// and the box's edges and background belong to its own parts only.
	vis := 0
	for _, k := range order {
		e := &ev[k]
		if !e.ok {
			continue
		}
		wide := w[k] > 0
		n := 0
		for idx := e.item; idx >= 0 && n < maxInlineNest; idx = pa.items[idx].parent {
			n++
			p := pieces[idx]
			var sg *boxSeg
			if m := len(p.segs); m > 0 && (p.segs[m-1].vis == vis || !wide && e.x1 >= p.segs[m-1].x0-0.01 && e.x0 <= p.segs[m-1].x1+0.01) {
				sg = &p.segs[m-1]
				sg.x0, sg.x1 = math.Min(sg.x0, e.x0), math.Max(sg.x1, e.x1)
			} else if wide {
				p.segs = append(p.segs, boxSeg{x0: e.x0, x1: e.x1, vis: vis})
				sg = &p.segs[m]
			}
			// A zero-width event that comes before any extent (a box
			// opening that reordering put away from its text) makes no
			// stretch of its own.
			if sg == nil {
				continue
			}
			if wide {
				sg.vis = vis + 1
			}
			if idx == e.item {
				sg.start = sg.start || e.start
				sg.end = sg.end || e.end
			}
		}
		if wide {
			vis++
		}
	}

	// Vertical metrics. Offsets are from the root baseline, y down.
	rootA, rootD := leadingAD(strutM, lineHeightOf(st, strutM))
	if c.p.lineQuirk {
		// Quirks and limited-quirks modes create no strut: a line with no
		// text is only as tall as its boxes (Quirks Mode Standard sections
		// 3.3 and 3.4).
		// The root inline box takes part only when text is directly in it, or
		// when a forced break is all the line holds: a break inside a span
		// inherits the line height without stretching a line that has other
		// content (Quirks Mode Standard section 3.3).
		hasText, hasBreak, other := false, false, false
		for k := range A {
			a := &A[k]
			switch {
			case a.kind == aBreak:
				hasBreak = true
			case a.kind == aText && (w[k] > 0 || a.e > a.s && a.e <= len(pa.ps) && pa.ps[a.e-1] == '\n'):
				other = true
				if pa.items[a.item].parent == -1 {
					hasText = true
				}
			case a.kind == aAtomic:
				other = true
			}
		}
		if hasBreak && !other {
			hasText = true
		}
		if !hasText {
			rootA, rootD = 0, 0
		}
	}
	if first && (in.markerA != 0 || in.markerD != 0) {
		rootA, rootD = math.Max(rootA, in.markerA), math.Max(rootD, in.markerD)
	}
	// With line-height: normal an inline box also takes the ascent and
	// descent of every fallback font its text used (CSS Inline Layout 3,
	// line-height: normal; observed in browsers).
	// The content area of a box that used a fallback font is the union of
	// the fonts' areas, so boxes report it (caA, caD).
	fbA, fbD := map[int]float64{}, map[int]float64{}
	caA, caD := map[int]float64{}, map[int]float64{}
	// Text inside a display: contents element has no inline box of its own,
	// yet its font and line-height still size the line as an inline box
	// would (CSS Display 3 section 2.5: the element's children behave as its
	// parent's; observed in browsers, where the text's style is the
	// element's).
	cxA, cxD := map[int]float64{}, map[int]float64{}
	for k := range A {
		a := &A[k]
		if a.kind != aText || a.p == nil || w[k] <= 0 {
			continue
		}
		ist := pa.items[a.item].st
		if ist == nil {
			continue
		}
		if ist.Display == DisplayContents {
			par := pa.items[a.item].parent
			cm := c.metricsFor(ist)
			ca, cd := leadingAD(cm, lineHeightOf(ist, cm))
			cxA[par], cxD[par] = math.Max(cxA[par], ca), math.Max(cxD[par], cd)
		}
		if ch := c.fonts.resolve(ist); ch.primary == a.p.face {
			continue
		}
		fm := a.p.face.metricsAt(a.p.size)
		par := pa.items[a.item].parent
		caA[par], caD[par] = math.Max(caA[par], fm.ascent), math.Max(caD[par], fm.descent)
		if !ist.LineHeightNormal {
			continue
		}
		fa, fd := leadingAD(fm, fm.ascent+fm.descent+fm.lineGap)
		if fa > fbA[par] {
			fbA[par] = fa
		}
		if fd > fbD[par] {
			fbD[par] = fd
		}
	}
	// An annotation's normal line height comes from its own font alone: the
	// fonts that fall back for single glyphs do not make it taller (observed
	// in browsers: 10px for an annotation of 10px text in a font that lacks
	// the annotation mark).
	fallbackHeight := st.Display != DisplayRubyText
	if st.LineHeightNormal && fallbackHeight {
		rootA, rootD = math.Max(rootA, fbA[-1]), math.Max(rootD, fbD[-1])
	}
	if _, ok := cxA[-1]; ok {
		rootA, rootD = math.Max(rootA, cxA[-1]), math.Max(rootD, cxD[-1])
	}
	// The lines of a ruby base make no room for marks: they go outside the
	// annotations, which stay next to the base (CSS Text Decoration 3 section
	// 3.2).
	inRubyBase := (st.Display == DisplayRubyBase || b.Anonymous && b.Parent != nil && b.Parent.rubyCol) && c.rubyAnnotated(b, c.emphasisUnder(st))
	if st.Emph.Mark != "" && hasContent && !inRubyBase {
		under := c.emphasisUnder(st)
		ext, outside := c.emphasisReach(st, strutM, under), c.emphasisOutside(st, under)
		if !under && first {
			ext = math.Max(0, ext-in.absorb)
			outside = math.Max(0, outside-in.absorb)
		}
		rootA, rootD = emphasisRoom(rootA, rootD, strutM, under, ext, outside)
	}
	minTop, maxBot := -rootA, rootD
	rubyTop := false
	if !hasContent {
		minTop, maxBot = 0, 0
	}
	sort.Ints(order2)
	var computeOff func(idx int)
	computeOff = func(idx int) {
		p := pieces[idx]
		if p.hasOff {
			return
		}
		it := &pa.items[idx]
		bst := it.st
		p.m = c.metricsFor(bst)
		p.a, p.d = leadingAD(p.m, lineHeightOf(bst, p.m))
		if bst.LineHeightNormal && fallbackHeight {
			p.a, p.d = math.Max(p.a, fbA[idx]), math.Max(p.d, fbD[idx])
		}
		if _, ok := cxA[idx]; ok {
			p.a, p.d = math.Max(p.a, cxA[idx]), math.Max(p.d, cxD[idx])
		}
		if bst.Emph.Mark != "" && !inRubyBase {
			bu := c.emphasisUnder(bst)
			ext, outside := c.emphasisReach(bst, p.m, bu), c.emphasisOutside(bst, bu)
			if !bu && first {
				ext, outside = math.Max(0, ext-in.absorb), math.Max(0, outside-in.absorb)
			}
			p.a, p.d = emphasisRoom(p.a, p.d, p.m, bu, ext, outside)
		}
		parentOff, pm, pA, _ := 0.0, strutM, rootA, rootD
		pxh := strutM.xHeight
		pst := st
		if it.parent >= 0 {
			computeOff(it.parent)
			pp := pieces[it.parent]
			parentOff, pm, pA = pp.off, pp.m, pp.a
			pxh = pp.m.xHeight
			pst = pa.items[it.parent].st
		}
		_ = pst
		_ = pA
		p.valign = bst.VerticalAlign
		p.off = parentOff
		switch bst.VerticalAlign.Kind {
		case VerticalAlignBaseline:
			if c.centralDominant(bst) {
				// The dominant baseline of a vertical line is central: boxes
				// of another font size line up by their centres, not by their
				// alphabetic baselines (Writing Modes 4 section 4.1).
				p.off = parentOff + float64(((p.m.ascent-p.m.descent)-(pm.ascent-pm.descent))/2)
			}
		case VerticalAlignSub:
			// sub and super shift by a fraction of the parent's font size
			// (observed in browsers; the CSS leaves the amount to the UA).
			p.off = parentOff + pst.FontSize/5 + 1
		case VerticalAlignSuper:
			p.off = parentOff - (pst.FontSize/3 + 1)
		case VerticalAlignTextTop:
			p.off = parentOff - pm.ascent + p.a
		case VerticalAlignTextBottom:
			p.off = parentOff + pm.descent - p.d
		case VerticalAlignMiddle:
			p.off = parentOff - float64(pxh/2) - float64((p.d-p.a)/2)
			if c.frame.flow() == flowVLR && !c.centralDominant(bst) {
				p.off = parentOff + float64(pxh/2) - float64((p.d-p.a)/2)
			}
			if c.centralDominant(bst) {
				raise := float64(pxh / 2)
				if c.frame.flow() == flowVLR {
					raise = -raise // the over side is the frame's block end
				}
				// The box's midpoint is its central baseline, which is lined up
				// with the parent's as for baseline alignment and then raised half
				// an x-height of the parent (CSS Inline 3 section 4.2, Writing
				// Modes 4 section 4.1).
				p.off = parentOff + float64(((p.m.ascent-p.m.descent)-(pm.ascent-pm.descent))/2) - raise
			}
		case VerticalAlignBaselineMiddle:
			p.off = parentOff - float64((p.d-p.a)/2)
		case VerticalAlignLength:
			v := bst.VerticalAlign.Length
			var raise float64
			if v.Kind == LengthPercent {
				raise = float64(v.Pct*lineHeightOf(bst, p.m)) / 100
			} else {
				raise = v.Resolve(lineHeightOf(bst, p.m))
			}
			p.off = parentOff - raise
		case VerticalAlignTop:
			p.aligned = 1
		case VerticalAlignBottom:
			p.aligned = 2
		case VerticalAlignCenter:
			p.aligned = 3
		}
		p.hasOff = true
	}
	for _, idx := range order2 {
		computeOff(idx)
	}
	alignedH := ls.alignedH[:0]
	botH := 0.0 // the tallest bottom-aligned box
	for _, idx := range order2 {
		p := pieces[idx]
		if p.aligned != 0 {
			alignedH = append(alignedH, p.a+p.d)
			if p.aligned == 2 {
				botH = math.Max(botH, p.a+p.d)
			}
			continue
		}
		if !p.have {
			continue
		}
		// an empty box takes part only with its own box edges
		if p.off-p.a < minTop {
			minTop = p.off - p.a
		}
		if p.off+p.d > maxBot {
			maxBot = p.off + p.d
		}
	}
	atomTop := zeroF(&ls.atomTop, len(A))
	atomAlign := zeroI(&ls.atomAlign, len(A))
	for k := range A {
		if A[k].kind != aAtomic {
			continue
		}
		it := &pa.items[A[k].item]
		parentOff, pxh, pm := 0.0, strutM.xHeight, strutM
		if it.parent >= 0 {
			pp := pieces[it.parent]
			parentOff, pxh, pm = pp.off, pp.m.xHeight, pp.m
		}
		ast := it.st
		parentFS := st.FontSize
		if it.parent >= 0 {
			parentFS = pa.items[it.parent].st.FontSize
		}
		abase := it.abase
		if it.central {
			abase = float64(it.ah/2) + float64((pm.ascent-pm.descent)/2)
		} else if it.ownCentral {
			// Line up the centre of the box's own line with the central
			// baseline: the two fonts' centres lie at different heights
			// above their alphabetic baselines.
			om := c.metricsFor(ast)
			abase += float64((pm.ascent-pm.descent)/2) - float64((om.ascent-om.descent)/2)
		}
		var baseOff float64 // offset of the atomic's baseline
		baseOff = parentOff
		switch ast.VerticalAlign.Kind {
		case VerticalAlignSub:
			baseOff = parentOff + parentFS/5 + 1
		case VerticalAlignSuper:
			baseOff = parentOff - (parentFS/3 + 1)
		case VerticalAlignTextTop:
			baseOff = parentOff - pm.ascent + abase
		case VerticalAlignTextBottom:
			baseOff = parentOff + pm.descent - (it.ah - abase)
		case VerticalAlignMiddle:
			baseOff = parentOff - float64(pxh/2) - float64(it.ah/2) + abase
			if it.central {
				baseOff = parentOff - float64(pxh/2)
				if c.frame.flow() == flowVLR {
					baseOff = parentOff + float64(pxh/2)
				}
			}
		case VerticalAlignBaselineMiddle:
			baseOff = parentOff - float64(it.ah/2) + abase
		case VerticalAlignLength:
			v := ast.VerticalAlign.Length
			m := c.metricsFor(ast)
			if v.Kind == LengthPercent {
				baseOff = parentOff - float64(v.Pct*lineHeightOf(ast, m))/100
			} else {
				baseOff = parentOff - v.Resolve(lineHeightOf(ast, m))
			}
		case VerticalAlignTop:
			atomAlign[k] = 1
			alignedH = append(alignedH, it.ah)
			continue
		case VerticalAlignBottom:
			atomAlign[k] = 2
			alignedH = append(alignedH, it.ah)
			botH = math.Max(botH, it.ah)
			continue
		case VerticalAlignCenter:
			atomAlign[k] = 3
			alignedH = append(alignedH, it.ah)
			continue
		}
		top := baseOff - abase
		atomTop[k] = top
		over, under := 0.0, 0.0
		if f := it.afrag; f != nil && st.Display != DisplayRuby {
			// Annotations over or under the box take the room the line's
			// leading leaves, and grow the line beyond it (CSS Ruby 1 section
			// 4; the strut's leading is already in minTop and maxBot).
			over, under = f.rubyOver, f.rubyUnder
			if first {
				over = math.Max(0, over-in.absorb)
			}
		}
		if over > 0 && top+it.amt-over < minTop {
			minTop = top + it.amt - over
			rubyTop = true
		}
		if top < minTop {
			minTop = top
		}
		if top+it.ah+under > maxBot {
			maxBot = top + it.ah + under
		}
	}
	if rubyTop && minTop < -rootA {
		// The letter sits one pixel above where the line's own box starts:
		// the annotation reaches that far into the base (see
		// placeRubyColumn), and the letter follows it (observed in browsers).
		res.lead = math.Max(0, -minTop-rootA-1)
	}
	lineH := maxBot - minTop
	for _, h := range alignedH {
		if h > lineH {
			lineH = h
		}
	}
	ls.alignedH = alignedH[:0]
	if !hasContent {
		lineH = 0
	}
	// Baseline position: top-aligned boxes sit at the line top, bottom-aligned
	// at the line bottom. When the aligned boxes made the line taller, the
	// extra goes below the baseline content.
	base := -minTop
	if !hasContent {
		base = 0
	} else if botH > maxBot-minTop {
		// A bottom-aligned box taller than the line pushes the baseline content
		// down: the line grows upward (observed in browsers).
		base += botH - (maxBot - minTop)
	}
	baseY := lineTop + base
	lineBot := lineTop + lineH
	for _, idx := range order2 {
		p := pieces[idx]
		switch p.aligned {
		case 1:
			p.off = (lineTop + p.a) - baseY
		case 2:
			p.off = (lineBot - p.d) - baseY
		case 3:
			// The box's centre sits on the line box's centre.
			p.off = float64((lineTop+lineBot)/2) + float64((p.a-p.d)/2) - baseY
		}
	}
	for k := range A {
		switch atomAlign[k] {
		case 1:
			atomTop[k] = lineTop - baseY
		case 2:
			atomTop[k] = lineBot - baseY - pa.items[A[k].item].ah
		case 3:
			atomTop[k] = float64((lineTop+lineBot)/2) - baseY - float64(pa.items[A[k].item].ah/2)
		}
	}

	// Fragments.
	lineFrag := c.p.fpool.newFrag()
	lineFrag.Kind, lineFrag.Box, lineFrag.Node = FragLine, b, NoNode
	lineFrag.absX, lineFrag.absY = l, lineTop
	lineFrag.W, lineFrag.H = math.Max(r-l, 0), lineH
	lineFrag.contW = used
	lineFrag.lineRTL = rtl
	if hangOut > 0 && !rtl && extraPerSpace == 0 {
		lineFrag.hangEnd, lineFrag.hangs = x0-l+used, true
	}
	if pa.blockSt != nil {
		lineFrag.firstBG = pa.blockSt.firstLineBG
	}
	frags := c.p.fpool.getKids(len(pa.items))
	frags = frags[:len(pa.items)]
	defer c.p.fpool.putKids(frags)
	boxOrder := c.p.fpool.getInts()
	defer func() { c.p.fpool.putInts(boxOrder) }()
	var multi map[int][]*Fragment // boxes cut into several stretches, first stretch first
	for _, idx := range order2 {
		p := pieces[idx]
		if !p.have {
			continue
		}
		it := &pa.items[idx]
		bst := it.st
		cbw := in.w
		pt := bst.Padding[EdgeTop].Resolve(cbw)
		pb := bst.Padding[EdgeBottom].Resolve(cbw)
		bt, bb := borderUsed(bst, EdgeTop), borderUsed(bst, EdgeBottom)
		segs := p.segs
		if len(segs) == 1 {
			// One stretch: its extent excludes a zero-width opening that
			// reordering put away from the text.
			p.x0, p.x1 = segs[0].x0, segs[0].x1
		}
		if len(segs) < 2 {
			segs = nil
		}
		n := max(len(segs), 1)
		for si := 0; si < n; si++ {
			f := c.p.fpool.newFrag()
			f.Kind, f.Node, f.Box = FragInline, it.box.Node, it.box
			if bst != it.box.Style && bst.Color != it.box.Style.Color {
				f.lineSt = bst
			}
			x0, x1 := p.x0, p.x1
			if segs != nil {
				x0, x1 = segs[si].x0, segs[si].x1
				f.edgeOwn = edgeOwnSet
				if segs[si].start {
					f.edgeOwn |= edgeOwnStart
				}
				if segs[si].end {
					f.edgeOwn |= edgeOwnEnd
				}
			}
			f.absX = x0
			f.W = math.Max(0, x1-x0)
			ba, bd := p.m.ascent, p.m.descent
			// text-box-trim on an inline box moves the edges of its content
			// area, on every fragment, to the text-box-edge metrics; padding
			// and border stay outside it (CSS Inline 3 section 6.2).
			if bst.TextBoxTrim != 0 {
				if d, ok := bst.TextBoxEdge.over(p.m); ok && bst.TextBoxTrim&TextBoxTrimStart != 0 {
					ba = d
				}
				if d, ok := bst.TextBoxEdge.under(p.m); ok && bst.TextBoxTrim&TextBoxTrimEnd != 0 {
					bd = d
				}
			}
			f.absY = baseY + p.off - ba - pt - bt
			f.H = ba + bd + pt + pb + bt + bb
			if !hasContent && f.W == 0 && pt+pb+bt+bb == 0 {
				// An empty inline box on a line that makes no line box sits at the
				// top of its container with no extent (observed in browsers).
				f.absY, f.H = lineTop, 0
			}
			// The box goes on to a later line unless it closes on this one.
			f.Continued = it.box.splitAfter || !closedHere[it.box]
			if segs != nil {
				if multi == nil {
					multi = map[int][]*Fragment{}
				}
				multi[idx] = append(multi[idx], f)
			}
			if si == 0 {
				frags[idx] = f
				boxOrder = append(boxOrder, idx)
			}
		}
	}
	// Paint order inside a line follows the order of its leaves, which is
	// visual order after bidi reordering, not their horizontal positions: a
	// negative margin can put a later box left of an earlier one without
	// changing which is painted first (CSS 2.2 appendix E, 7.2.1.4).
	leafMode, leafN := false, int32(0)
	leafFrags := ls.leaves[:0]
	attach := func(boxItem int, f *Fragment) {
		if leafMode {
			leafN++
			f.seq = 2*leafN + 1
			leafFrags = append(leafFrags, f)
		}
		parent := lineFrag
		if boxItem >= 0 {
			if pf := frags[boxItem]; pf != nil {
				parent = pf
				if list := multi[boxItem]; list != nil {
					parent = nearestStretch(list, f.absX)
				}
			}
		}
		f.parent = parent
		c.p.fpool.addKid(parent, f)
	}
	for _, idx := range boxOrder {
		if list := multi[idx]; list != nil {
			for _, f := range list {
				attach(pa.items[idx].parent, f)
			}
			continue
		}
		attach(pa.items[idx].parent, frags[idx])
	}
	leafMode = true
	// Leaves in visual order.
	var pendingFloats []int
	var textFrag *Fragment
	var textItem = -1
	var textLevel uint8
	var textEnd, textStart int
	var textTab bool // the open text box is a lone tab
	_ = textStart
	flushText := func() { textFrag = nil }
	// newText makes the text fragment for the stretch [aS, aE) of atom k,
	// wd wide, at x.
	newText := func(k, aS, aE int, x, wd float64, hyphen bool) *Fragment {
		a := &A[k]
		it := &pa.items[a.item]
		f := c.p.fpool.newFrag()
		f.Kind, f.Node, f.Box, f.Text = FragText, it.box.Node, it.box, c.p.fpool.str(pa.ps[aS:aE])
		f.psOff, f.psFlags = aS-it.s+it.skip, textFlags(it.prevLetter, it.prevSpace)
		if it.st != nil && it.st != it.box.Style && it.st.Color != it.box.Style.Color {
			f.textColor, f.hasTextColor = it.st.Color, true
		}
		if it.st != nil && it.st != it.box.Style {
			f.textSt = it.st
		}
		f.absX = x
		f.W = wd
		tm := c.metricsFor(it.st)
		pOff := 0.0
		if it.parent >= 0 {
			pOff = pieces[it.parent].off
		}
		f.absY = baseY + pOff - tm.ascent
		f.H = tm.ascent + tm.descent
		c.addRun(f, a, aS, aE, false, hyphen, it.st, justifyOf(pa.ps, a, extraPerSpace, trimSp[k]+hangSp[k]))
		return f
	}
	// addWord adds the stretch [aS, aE) of atom k to the open text box when it
	// carries on from it, and starts a box otherwise.
	addWord := func(k, aS, aE int, x, wd float64) {
		a := &A[k]
		it := &pa.items[a.item]
		if textFrag != nil && textItem == a.item && textLevel == a.level && !textTab && textEnd == aS && a.level&1 == 0 {
			textFrag.Text = c.p.fpool.cat(textFrag.Text, pa.ps[aS:aE])
			textEnd = aE
			textFrag.W += wd
			c.addRun(textFrag, a, aS, aE, false, false, nil, justifyOf(pa.ps, a, extraPerSpace, trimSp[k]+hangSp[k]))
			return
		}
		f := newText(k, aS, aE, x, wd, false)
		attach(it.parent, f)
		textFrag, textItem, textLevel, textEnd, textStart = f, a.item, a.level, aE, aS
		textTab = false
	}
	// The spaces that start a line get a text box of their own only where a
	// preserved line break or the start of the block began it, not where a
	// soft wrap did (observed in browsers).
	lineStart := first
	for j := i - 1; j >= 0 && !lineStart; j-- {
		switch pa.atoms[j].kind {
		case aOpen, aClose:
			continue
		case aBreak:
			lineStart = true
		case aText:
			lineStart = pa.atoms[j].e > pa.atoms[j].s && pa.ps[pa.atoms[j].e-1] == '\n'
		}
		break
	}
	for _, k := range order {
		a := &A[k]
		it := &pa.items[a.item]
		switch a.kind {
		case aText:
			ww := w[k]
			if w[k] == 0 && a.allSpace {
				continue
			}
			aS, aE := a.s, a.e
			// trailing trimmed spaces leave the text
			if a.trail > 0 && w[k] < a.w-1e-9 || (k == len(A)-1 || k == lastTextIndex(A)) && a.trail > 0 && ww != a.w+float64(extraPerSpace*float64(a.spaces)) {
				for aE > aS && pa.ps[aE-1] == ' ' && it.collapsible {
					aE--
				}
			}
			// In a wrapping mode that preserves spaces, browsers give the
			// spaces that start a line, and those that hang at a soft wrap,
			// text boxes of their own (observed in browsers).
			wrapPreserve := !it.collapsible && !it.st.NoWrap && it.st.Collapse != WhiteSpaceCollapsePreserveBreaks
			if a.trail < 0 && ww > a.w+1e-9 && aE-aS == 2 && a.level&1 == 0 && pa.ps[aE-2] == 0xC2 && pa.ps[aE-1] == 0xAD {
				// A soft hyphen with no letters of its own in this atom (it
				// starts the text of an inline box, or is the whole of it)
				// still shows its hyphen at the wrap.
				if lineStart {
					lineStart = false
				}
				attach(it.parent, newText(k, aS, aE, xs[k], ww, true))
				textFrag = nil
				continue
			}
			if hy := a.trail < 0 && ww > a.w+1e-9 && aE-aS > 2 && a.level&1 == 0 && pa.ps[aE-2] == 0xC2 && pa.ps[aE-1] == 0xAD; hy {
				// The hyphen a soft hyphen shows at a wrap is a text box of
				// its own (observed in browsers).
				wWord := a.p.xAt(aE-2) - a.p.xAt(aS)
				if wWord > 0 && wWord < ww {
					if lineStart {
						lineStart, textFrag = false, nil // spaces before the word stay apart
					}
					addWord(k, aS, aE-2, xs[k], wWord)
					attach(it.parent, newText(k, aE-2, aE, xs[k]+wWord, ww-wWord, true))
					textFrag = nil
					lineStart = false
					continue
				}
			}
			if !wrapPreserve || a.level&1 != 0 || isTabRun(pa.ps[a.s:a.e]) {
				lineStart = false
			}
			if wrapPreserve && a.level&1 == 0 && !isTabRun(pa.ps[a.s:a.e]) {
				if a.hang > 0 && a.hangSp > 0 && !lastLine && k == lastTextIndex(A) && aE-a.hangSp > aS {
					cut := aE - a.hangSp
					if wWord := a.p.xAt(cut) - a.p.xAt(aS); wWord > 0 && wWord < ww {
						if lineStart {
							lineStart, textFrag = false, nil // spaces before the word stay apart
						}
						addWord(k, aS, cut, xs[k], wWord)
						attach(it.parent, newText(k, cut, aE, xs[k]+wWord, ww-wWord, false))
						textFrag = nil
						lineStart = false
						continue
					}
				}
				if lineStart {
					if onlySpaces(pa.ps[aS:aE]) {
						if textFrag == nil {
							f := newText(k, aS, aE, xs[k], ww, false)
							attach(it.parent, f)
							textFrag, textItem, textLevel, textEnd, textStart = f, a.item, a.level, aE, aS
							textTab = false
							continue
						}
					} else {
						// the spaces end here: the text after them starts a box
						lineStart = false
						textFrag = nil
					}
				}
			}
			if textFrag != nil && textItem == a.item && textLevel == a.level && !isTabRun(pa.ps[a.s:a.e]) && !textTab && ((textEnd == a.s && a.level&1 == 0) || (!(a.level&1 == 0) && a.e == textStart)) {
				if a.level&1 == 0 {
					textFrag.Text = c.p.fpool.cat(textFrag.Text, pa.ps[aS:aE])
					textEnd = aE
				} else {
					// The new atom comes first in the text, so the clusters
					// already recorded move up by its length.
					for _, r := range textFrag.Runs {
						for i := range r.Clusters {
							r.Clusters[i] += aE - aS
						}
					}
					textFrag.Text = c.p.fpool.cat(pa.ps[aS:aE], textFrag.Text)
					textStart = aS
					textFrag.psOff = aS - it.s + it.skip
				}
				textFrag.W += ww
				c.addRun(textFrag, a, aS, aE, a.level&1 != 0, a.trail < 0 && ww > a.w+1e-9, pa.items[a.item].st, justifyOf(pa.ps, a, extraPerSpace, trimSp[k]+hangSp[k]))
				continue
			}
			f := newText(k, aS, aE, xs[k], ww, false)
			attach(it.parent, f)
			textFrag, textItem, textLevel, textEnd, textStart = f, a.item, a.level, aE, aS
			textTab = isTabRun(pa.ps[a.s:a.e])
		case aAtomic:
			flushText()
			f := it.afrag
			f.absX = xs[k] + it.aml
			f.absY = baseY + atomTop[k] + it.amt
			attach(it.parent, f)
		case aBreak:
			flushText()
			f := c.p.fpool.newFrag()
			f.Kind, f.Node, f.Box = FragInline, it.box.Node, it.box
			tm := c.metricsFor(it.st)
			pOff := 0.0
			// A line a clamp cuts can leave out the opening of the box the
			// break sits in.
			if pc := pieces[it.parent]; it.parent >= 0 && pc != nil {
				pOff = pc.off
			}
			f.absX = xs[k]
			f.absY = baseY + pOff - tm.ascent
			f.H = tm.ascent + tm.descent
			attach(it.parent, f)
		case aFloat:
			if !pa.placed[i+k] {
				pendingFloats = append(pendingFloats, k)
			}
		case aAbs:
			fx := it.box.Style.Position == PositionFixed
			ax := xs[k]
			blockRTL := a.level&1 == 1
			if !it.box.Style.OriginalInline && !it.box.Style.Display.IsInlineLevel() {
				// A block-level box would have started its own line: its
				// static position is the line's start edge, not the point
				// in the text (CSS 2.2 section 10.6.4; observed in browsers).
				// The edge is the block container's, whatever the embedding
				// level the neutral box got between runs of text.
				blockRTL = in.dir == DirectionRTL
				// Floats on the line do not move it: an out-of-flow box
				// ignores them.
				ax = in.x
				if blockRTL {
					ax = in.x + in.w
				}
				// ... and below the text that came before it on the line.
				for _, p := range A[:k] {
					if p.kind == aText || p.kind == aAtomic {
						belowLine = append(belowLine, len(out.abs))
						break
					}
				}
			}
			rx, ry := c.relShift(pa, a.item, in)
			out.abs = append(out.abs, absRec{box: it.box, x: ax + rx, y: lineTop + ry, relDY: ry, fixed: fx, rtl: blockRTL, cb: pa.inlineCB(a.item, fx)})
		default:
			flushText()
		}
		if a.kind != aText {
			flushText()
		}
	}
	// Inline boxes were attached ahead of the leaves: each takes the position
	// of its first leaf, ahead of it, and a box with no leaf of its own goes
	// by its horizontal position among the leaves. Children are then ordered
	// by that key; the sort is stable, so pieces at one position keep their
	// order.
	byX := func(a, b *Fragment) int {
		switch {
		case a.seq < b.seq:
			return -1
		case a.seq > b.seq:
			return 1
		}
		return 0
	}
	keyBox := func(f *Fragment) {
		best := int32(math.MaxInt32)
		for _, k := range f.Children {
			if k.seq != 0 && k.seq < best {
				best = k.seq
			}
		}
		if best != math.MaxInt32 {
			f.seq = best - 1
			return
		}
		f.seq = 2*leafN + 2
		for _, l := range leafFrags {
			if l.absX >= f.absX {
				f.seq = l.seq - 1
				break
			}
		}
	}
	for bi := len(boxOrder) - 1; bi >= 0; bi-- {
		idx := boxOrder[bi]
		if list := multi[idx]; list != nil {
			for _, f := range list {
				keyBox(f)
			}
			continue
		}
		keyBox(frags[idx])
	}
	slices.SortStableFunc(lineFrag.Children, byX)
	for _, idx := range boxOrder {
		if list := multi[idx]; list != nil {
			for _, f := range list {
				slices.SortStableFunc(f.Children, byX)
			}
			continue
		}
		slices.SortStableFunc(frags[idx].Children, byX)
	}
	clear(leafFrags)
	ls.leaves = leafFrags[:0]
	// Convert absolute positions to relative ones, innermost first.
	conv := func(f *Fragment, ox, oy float64) {
		stack := append(c.p.fpool.getKids(8), f)
		defer func() { c.p.fpool.putKids(stack) }()
		abs := append(c.p.fpool.getPos(), pos2{ox, oy})
		defer func() { c.p.fpool.putPos(abs) }()
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			cp := abs[len(abs)-1]
			stack = stack[:len(stack)-1]
			abs = abs[:len(abs)-1]
			for _, ch := range cur.Children {
				ax, ay := ch.absX, ch.absY
				ch.X, ch.Y = ax-cp.x, ay-cp.y
				ch.parent = cur
				if ch.Kind == FragInline || ch.Kind == FragBox {
					// position: relative moves an inline box or an inline-level
					// block and what it holds (CSS 2.2 section 9.4.3).
					relH := -1.0 // not specified
					if in.cbHDef {
						relH = in.cbH
					}
					c.applyRelativeH(ch, in.w, relH)
				}
				if ch.Kind == FragBox {
					continue // an atomic box's own children are relative already
				}
				stack = append(stack, ch)
				abs = append(abs, pos2{ax, ay})
			}
		}
	}
	conv(lineFrag, lineFrag.absX, lineFrag.absY)

	// Floats on the line: beside the content when they fit, else below.
	pushed := false
	for _, k := range pendingFloats {
		it := &pa.items[A[k].item]
		fb := it.box
		fe := resolveEdges(fb.Style, in.w)
		remaining := (r - l) - (xs[k] - l) // rough room: line's free width
		_ = remaining
		// The indent is room the line's own content takes; a line with none
		// has nothing to indent beside the float (CSS Text 3 section 7.1).
		room := r - l - indent
		if !hasContent {
			room = r - l
		}
		fits := used+floatMarginW(fb, fe, c, in) <= room+1e-6
		if fits && in.bfc != nil && !pushed {
			// What this float takes is gone for the floats after it on the
			// line (CSS 2.2 section 9.5.1 rule 7).
			used += floatMarginW(fb, fe, c, in)
			ff := c.layoutFloat(fb, floatIn{bfc: in.bfc, cbL: in.x, cbR: in.x + in.w, y: lineTop, cbW: in.w, dir: in.dir, cbH: in.cbH, cbHDef: in.cbHDef, lineTop: lineTop})
			if ff.absY < lineTop+lineH+1e-6 && fe.mt == 0 || ff.absY-fe.mt <= lineTop+1e-6 {
				out.lines = c.p.fpool.appendKid(out.lines, ff)
				continue
			}
			out.lines = c.p.fpool.appendKid(out.lines, ff)
			continue
		}
		// Floats after one that goes below the line stay below it (CSS 2.2
		// section 9.5.1 rule 5).
		pushed = true
		res.deferred = append(res.deferred, k-pre+i)
	}
	// Open boxes carried to the next line.
	for k := range orig {
		switch orig[k].kind {
		case aOpen:
			*openStack = append(*openStack, orig[k].item)
		case aClose:
			if n := len(*openStack); n > 0 {
				*openStack = (*openStack)[:n-1]
			}
		}
	}
	for _, idx := range belowLine {
		out.abs[idx].y = lineTop + lineH + out.abs[idx].relDY
	}
	lineFrag.baseline = base // a list marker aligns with the first line's
	if lineFrag.firstBG.A > 0 {
		m := c.metricsFor(pa.blockSt)
		lineFrag.firstTop, lineFrag.firstH = base-m.ascent, m.ascent+m.descent
	}
	res.frag = lineFrag
	res.height = lineH
	res.baseline = base
	res.hasContent = hasContent
	return res
}

func lastTextIndex(A []atom) int {
	for k := len(A) - 1; k >= 0; k-- {
		if A[k].kind == aText {
			return k
		}
	}
	return -1
}

func floatMarginW(b *Box, e edgeSet, c *layoutCtx, in inlineIn) float64 {
	if b.Kind == BoxReplaced {
		cw, _ := c.replacedSize(b, &e, in.w, in.cbH, in.cbHDef)
		return cw + e.bpH() + e.ml + e.mr
	}
	fin := flowIn{bfc: c.p.fpool.getBFC(), cbX: 0, cbW: in.w, cbH: in.cbH, cbHDef: in.cbHDef, shrink: true, dir: in.dir}
	defer c.p.fpool.putBFC(fin.bfc)
	bw, _, _ := c.resolveInlineSize(b, &e, &fin, true)
	// A float's margins are what they say; an auto margin is zero (CSS 2.2
	// section 10.3.5). The over-constrained rule of a block in a
	// right-to-left container must not stretch them.
	ml, mr := e.ml, e.mr
	if e.mlAuto {
		ml = 0
	}
	if e.mrAuto {
		mr = 0
	}
	return bw + ml + mr
}

// justSpec is the room text-align: justify adds to each space of an atom: extra
// for every space before byte offset from (the spaces from there on are the
// ones trimmed or hanging at the line end).
type justSpec struct {
	ps    []byte
	extra float64
	from  int
}

// justifyOf finds where the spaces that take no extra room start in atom a,
// given how many of its last spaces are left out (CSS Text 3 section 7.3).
func justifyOf(ps []byte, a *atom, extra float64, excluded int) justSpec {
	j := justSpec{ps: ps, extra: extra, from: a.e}
	for o := a.e - 1; o >= a.s && excluded > 0; o-- {
		if ps[o] == ' ' {
			j.from = o
			excluded--
		}
	}
	return j
}

// addRun appends the glyphs of atom a, clipped to [s,e), to a text fragment;
// with hyphen set the atom's final soft hyphen is shown as a hyphen glyph,
// because the line breaks there.
func (c *layoutCtx) addRun(f *Fragment, a *atom, s, e int, prepended, hyphen bool, hst *Style, just justSpec) {
	p := a.p
	if p == nil {
		return
	}
	run := c.p.fpool.newRun()
	run.Face, run.Size, run.RTL, run.tcy = p.face, p.size, p.rtl, p.tcy
	base := len(f.Text) - (e - s)
	if prepended {
		base = 0
	}
	// The glyphs of the atom are a contiguous stretch when the piece's
	// clusters are sorted, which a binary search finds; a long paragraph
	// shaped as one piece would otherwise be scanned once per word.
	gLo, gHi := 0, len(p.glyphs)
	switch {
	case p.order == 1 && len(p.cl) == len(p.glyphs):
		gLo = sort.Search(len(p.cl), func(i int) bool { return int(p.cl[i]) >= s })
		gHi = gLo + sort.Search(len(p.cl)-gLo, func(i int) bool { return int(p.cl[gLo+i]) >= e })
	case p.order == -1 && len(p.cl) == len(p.glyphs):
		gLo = sort.Search(len(p.cl), func(i int) bool { return int(p.cl[i]) < e })
		gHi = gLo + sort.Search(len(p.cl)-gLo, func(i int) bool { return int(p.cl[gLo+i]) < s })
	}
	for gi := gLo; gi < gHi; gi++ {
		cl := int(p.cl[gi])
		if cl >= s && cl < e {
			if hyphen && cl == e-2 && cl >= s {
				if gs, advs := p.face.hyphenGlyphs(p.size, hst); len(advs) > 0 {
					for hi, g := range gs {
						run.Glyphs = append(run.Glyphs, g)
						run.Advances = append(run.Advances, advs[hi])
						run.Clusters = append(run.Clusters, base+(cl-s))
						if p.offX != nil {
							run.OffsetX = append(run.OffsetX, 0)
							run.OffsetY = append(run.OffsetY, 0)
						}
					}
					continue
				}
			}
			run.Glyphs = append(run.Glyphs, p.glyphs[gi])
			adv := p.adv[gi]
			if just.extra != 0 && cl < just.from && cl < len(just.ps) && (just.ps[cl] == ' ' || just.ps[cl] == 0xC2 && cl+1 < len(just.ps) && just.ps[cl+1] == 0xA0) {
				adv += just.extra
			}
			run.Advances = append(run.Advances, adv)
			run.Clusters = append(run.Clusters, base+(cl-s))
			if p.offX != nil {
				run.OffsetX = append(run.OffsetX, p.offX[gi])
				run.OffsetY = append(run.OffsetY, p.offY[gi])
			} else if run.OffsetX != nil {
				run.OffsetX = append(run.OffsetX, 0)
				run.OffsetY = append(run.OffsetY, 0)
			}
		}
	}
	if p.offX != nil && run.OffsetX == nil {
		run.OffsetX, run.OffsetY = make([]float64, len(run.Glyphs)), make([]float64, len(run.Glyphs))
	}
	if len(f.Runs) > 0 {
		last := f.Runs[len(f.Runs)-1]
		if last.Face == run.Face && last.RTL == run.RTL && last.Size == run.Size && last.tcy == 0 && run.tcy == 0 {
			last.Glyphs = append(last.Glyphs, run.Glyphs...)
			last.Advances = append(last.Advances, run.Advances...)
			last.Clusters = append(last.Clusters, run.Clusters...)
			if last.OffsetX != nil || run.OffsetX != nil {
				// pad the side that has none, then join
				if last.OffsetX == nil {
					last.OffsetX, last.OffsetY = make([]float64, len(last.Glyphs)-len(run.Glyphs)), make([]float64, len(last.Glyphs)-len(run.Glyphs))
				}
				if run.OffsetX == nil {
					run.OffsetX, run.OffsetY = make([]float64, len(run.Glyphs)), make([]float64, len(run.Glyphs))
				}
				last.OffsetX = append(last.OffsetX, run.OffsetX...)
				last.OffsetY = append(last.OffsetY, run.OffsetY...)
			}
			c.p.fpool.putRun(run)
			return
		}
	}
	if cap(f.Runs) == 0 {
		// Room for a few runs at once: a pooled fragment keeps the list, so
		// growing it one run at a time would keep allocating as lines change.
		f.Runs = make([]*GlyphRun, 0, 4)
	}
	f.Runs = append(f.Runs, run)
}

func (it *item) startMargin(cbW float64) float64 {
	if it.st == nil {
		return 0
	}
	s := EdgeLeft
	if it.st.Direction == DirectionRTL {
		s = EdgeRight
	}
	if it.box != nil && it.box.Continuation {
		return 0
	}
	return it.st.Margin[s].Resolve(cbW)
}

func (it *item) endMargin(cbW float64) float64 {
	if it.st == nil || it.box != nil && it.box.splitAfter {
		return 0
	}
	s := EdgeRight
	if it.st.Direction == DirectionRTL {
		s = EdgeLeft
	}
	return it.st.Margin[s].Resolve(cbW)
}

// maxEdgeFixes bounds the inline boxes per line whose edges are moved, so a
// line of thousands of tiny boxes stays linear.
const maxEdgeFixes = 256

// placeBoxEdges puts the start and end edges (margin, border, padding) of
// each inline box on the outer sides of the box's parts on the line: the
// start edge at the left end of a left-to-right box and at the right end of a
// right-to-left one, whatever direction the text inside runs in (CSS Writing
// Modes 4 section 2.1; observed in browsers). When bidi reordering leaves
// text of other boxes between the parts of one box, the edges go to the
// visually first and last part (CSS 2.2 section 9.10). Bidi reordering alone
// puts them by the text's level, so a right-to-left box around Latin text
// would keep its start edge on the left. order is the visual order of the
// line's atoms and is rearranged in place.
func placeBoxEdges(pa *para, A []atom, order []int) {
	bidi := pa.dirLevel() == 1
	for k := range A {
		if A[k].level != 0 {
			bidi = true
			break
		}
	}
	fixes := 0
	var done map[int]bool
	for k := range A {
		a := &A[k]
		if a.kind != aOpen && a.kind != aClose {
			continue
		}
		box := a.item
		if a.kind == aClose {
			box = pa.items[a.item].parent
		}
		if box < 0 {
			continue
		}
		st := pa.items[box].st
		if st == nil {
			continue
		}
		rtlBox := st.Direction == DirectionRTL
		actualRight, wantRight := a.level&1 == 1, rtlBox
		if a.kind == aClose {
			actualRight, wantRight = !actualRight, !rtlBox
		}
		if actualRight == wantRight && !bidi {
			continue
		}
		if done[box] {
			continue
		}
		if fixes++; fixes > maxEdgeFixes {
			return
		}
		if done == nil {
			done = map[int]bool{}
		}
		done[box] = true
		// The box's atoms are those whose innermost box is it or nested in it.
		inBox := func(j int) bool {
			b := A[j].item
			if A[j].kind != aOpen {
				b = pa.items[b].parent
			}
			for n := 0; b >= 0 && n < maxInlineNest; n++ {
				if b == box {
					return true
				}
				b = pa.items[b].parent
			}
			return false
		}
		open, closeAt := -1, -1
		first, last := -1, -1 // positions of the first and last atom that is not an edge of the box
		n := 0
		for pos, j := range order {
			if !inBox(j) {
				continue
			}
			switch {
			case A[j].kind == aOpen && A[j].item == box:
				open = j
			case A[j].kind == aClose && pa.items[A[j].item].parent == box:
				closeAt = j
			default:
				if first < 0 {
					first = pos
				}
				last = pos
			}
			n++
		}
		if open < 0 && closeAt < 0 {
			continue
		}
		left, right := open, closeAt
		if rtlBox {
			left, right = closeAt, open
		}
		if first < 0 {
			// Nothing but the edges: they sit together, start side first.
			at := -1
			for pos, j := range order {
				if j == open || j == closeAt {
					if at < 0 {
						at = pos
					}
				}
			}
			if at >= 0 && at+1 < len(order) && (order[at] == open || order[at] == closeAt) {
				if left >= 0 && right >= 0 && order[at+1] == right {
					order[at], order[at+1] = left, right
				}
			}
			continue
		}
		out := make([]int, 0, len(order))
		for pos, j := range order {
			if j == left || j == right {
				continue
			}
			if pos == first && left >= 0 {
				out = append(out, left)
			}
			out = append(out, j)
			if pos == last && right >= 0 {
				out = append(out, right)
			}
		}
		copy(order, out)
	}
}

// nearestStretch picks the stretch of a split inline box that holds x.
func nearestStretch(list []*Fragment, x float64) *Fragment {
	best, bd := list[0], math.Inf(1)
	for _, f := range list {
		d := 0.0
		if x < f.absX {
			d = f.absX - x
		} else if x > f.absX+f.W {
			d = x - f.absX - f.W
		}
		if d < bd {
			best, bd = f, d
		}
	}
	return best
}

// maxInlineNest stops a walk up the chain of enclosing inline boxes.
const maxInlineNest = 4096

// isTabRun reports whether s is made of tab characters alone, which browsers
// give a text box of their own.
func isTabRun(s []byte) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		if c != '\t' {
			return false
		}
	}
	return true
}

// onlySpaces reports whether b is made of space characters alone.
func onlySpaces(b []byte) bool {
	for _, c := range b {
		if c != ' ' {
			return false
		}
	}
	return len(b) > 0
}

// emphasisUnder reports whether a style's emphasis marks sit on the side of
// the line the layout calls under. In a vertical-lr frame the font's under
// side comes first, on the left (see metricsFor), so the marks that go to the
// right are the ones on the layout's descent side.
func (c *layoutCtx) emphasisUnder(st *Style) bool {
	if c.frame.flow() == flowVLR {
		return !st.Emph.Under
	}
	return st.Emph.Under
}

// endsWithEllipsis tells whether the block overflow ellipsis stands among the
// atoms of a line.
func endsWithEllipsis(A []atom) bool {
	for k := len(A) - 1; k >= 0; k-- {
		if A[k].ell {
			return true
		}
	}
	return false
}

// centralDominant reports whether the line the box sits in has the central
// baseline as its dominant one: vertical lines of text that is not set
// sideways (Writing Modes 4 section 4.1).
func (c *layoutCtx) centralDominant(st *Style) bool {
	return (c.frame == WritingModeVerticalRl || c.frame == WritingModeVerticalLr) && st.TextOrientation != TextOrientationSideways
}

// rubyAnnotated reports whether the base box b has ruby annotations on the
// side its emphasis marks are on (under or over), which the marks stand
// outside of.
func (c *layoutCtx) rubyAnnotated(b *Box, under bool) bool {
	p := b
	if b.Style.Display == DisplayRubyBase && b.Parent != nil && !b.Parent.rubyCol {
		return false
	}
	if !b.Anonymous && b.Style.Display != DisplayRubyBase {
		return false
	}
	col := p.Parent
	if col == nil || !col.rubyCol {
		return false
	}
	seen := false
	for _, k := range col.Children {
		if k == b {
			seen = true
			continue
		}
		if k.Style != nil && k.Style.Display == DisplayRubyText && seen == under {
			return true
		}
	}
	return false
}
