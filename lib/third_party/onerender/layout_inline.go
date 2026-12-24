package onerender

import (
	"math"
	"slices"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

type itemKind uint8

const (
	itText itemKind = iota
	itOpen
	itClose
	itAtomic
	itFloat
	itAbs
	itBreak
)

type item struct {
	kind        itemKind
	box         *Box
	st          *Style
	s, e        int
	collapsible bool
	// text: the white-space and capitalisation state before the text, to
	// map positions in the paragraph back to the node's data
	prevLetter, prevSpace bool
	// skip counts the characters of the text node's collapsed string that
	// come before s in the node but not in the paragraph (a first letter
	// split off before it).
	skip   int
	pieces []*piece
	// atomic
	afrag    *Fragment
	ovDone   bool    // ruby overhang already applied
	ovCut    float64 // how much narrower the ruby's overhang makes it
	aw, ah   float64 // margin box
	aml, amt float64
	abase    float64 // baseline distance from the margin box top
	// central marks an atomic box with no baseline of its own in a vertical
	// line of upright-capable text: it is centred on the line's central
	// baseline instead of sitting on its bottom margin edge.
	central bool
	// ownCentral marks one that takes the baseline of its own first or last
	// line: that line's centre is what lines up with the central baseline.
	ownCentral bool
	// edges
	startW, endW float64
	// wbr marks the zero width space a <wbr> element stands for; its break
	// opportunity survives white-space: nowrap (observed in browsers).
	wbr    bool
	parent int // item index of the innermost open inline box, -1 for none
	// ctl is one more than the offset in the paragraph of the isolate
	// control an edge's box writes (0 for none): the edge has that control's
	// bidi level, not its neighbours', so an isolate keeps what is outside it
	// from running together with what is inside (UAX #9 rules X5a to X6a).
	ctl int
}

// isIsolateStyle reports whether a box with the style is bidi-isolated from
// its surroundings.
func isIsolateStyle(st *Style) bool {
	return st.Bidi == UnicodeBidiIsolate || st.Bidi == UnicodeBidiIsolateOverride || st.Bidi == UnicodeBidiPlaintext
}

type atomKind uint8

const (
	aText atomKind = iota
	aOpen
	aClose
	aAtomic
	aFloat
	aAbs
	aBreak
)

type atom struct {
	kind        atomKind
	item        int
	s, e        int
	p           *piece
	w           float64
	trail       float64
	hang        float64 // preserved spaces that hang at a wrap and do not count toward min-content
	hangIdeo    bool    // the hanging part is ideographic spaces of a collapsing text
	hangSp      int     // how many spaces hang
	punctW      float64 // the width of the punctuation mark that ends the text, which may hang
	punctKind   uint8   // what kind of mark that is (hangClosing, hangStop)
	punctTrim   float64 // how much of the mark text-spacing-trim already takes off the line end
	spaces      int
	nbsp        int // no-break spaces, which justification stretches like spaces
	breakBefore bool
	allSpace    bool
	level       uint8
	tabs        bool // the text holds tab characters, whose width depends on where they fall
	ell         bool // the block overflow ellipsis of a line-clamp container
	synth       bool // an edge repeated on a later line by box-decoration-break: clone
}

type para struct {
	tabOrigin float64 // how far the line being filled starts from the container edge tab stops count from (its text-indent)
	rootLS    float64 // the block's own letter-spacing
	cbW       float64 // the containing block width percentages of inline edges resolve against
	ps        []byte
	items     []item
	brk       []uint8
	atoms     []atom
	placed    map[int]bool // float atoms already placed
	levels    []onefont.BidiLevel
	runeIdx   []int32 // byte offset -> rune index
	dir       Direction
	// blockSt is the block's style as the first line sees it, nil when
	// the block's own style applies.
	blockSt *Style
	// initShift is how far an initial letter that rises above the first line
	// pushes the first line down.
	initShift float64
	// closeOf maps an open item to its close item, filled when a box with
	// box-decoration-break: clone has to repeat its edges on a wrapped line.
	closeOf map[int]int
}

type inlineIn struct {
	bfc     *bfcState
	x, w, y float64
	dir     Direction
	cbH     float64
	cbHDef  bool
	holder  *Fragment
	originX float64
	originY float64
	pendIdx int
	measure bool // intrinsic measurement: no floats placed
	// first holds the ::first-line and ::first-letter styles of the block.
	first firstStyles
	// trim is the text-box-trim that applies to the first and last lines.
	trim TextBoxTrim
	// absorb is the margin that adjoins the top of the first line: ruby
	// annotations and emphasis marks reaching above the line use it before
	// they make the line taller.
	absorb float64
	// markerA and markerD are the extents above and below the baseline that
	// an outside marker adds to the first line, which holds it as an inline
	// box of its own (CSS Lists 3 section 3.1.1); zero when there is none.
	markerA, markerD float64
}

type absRec struct {
	box  *Box
	x, y float64
	// relDY is the vertical part of the shift of the relatively positioned
	// inline boxes around the box, already in y.
	relDY float64
	fixed bool
	// rtl marks a static position measured from the box's right edge: the
	// box extends leftwards from x.
	rtl bool
	// cb is the positioned inline box the box is placed against, nil when
	// the containing block is a block container or the viewport.
	cb *Box
}

// inlineCB returns the innermost open inline box around an item that is the
// containing block of absolutely positioned (or, for fixed, transformed)
// descendants.
func (pa *para) inlineCB(item int, fixed bool) *Box {
	return pa.inlineCBOf(pa.items[item].parent, fixed)
}

// inlineCBOf is inlineCB for the open inline box item parent and the boxes
// around it.
func (pa *para) inlineCBOf(parent int, fixed bool) *Box {
	for i := parent; i >= 0; i = pa.items[i].parent {
		b := pa.items[i].box
		if b == nil {
			continue
		}
		if inlineIsContainingBlock(b, fixed) {
			return b
		}
	}
	return nil
}

// relShift is the sum of the offsets of the relatively positioned inline
// boxes around an item: an absolutely positioned box whose static position
// is inside them moves with them (CSS 2.2 section 9.4.3).
func (c *layoutCtx) relShift(pa *para, item int, in inlineIn) (dx, dy float64) {
	for i := pa.items[item].parent; i >= 0; i = pa.items[i].parent {
		b := pa.items[i].box
		if b == nil || b.Style.Position != PositionRelative {
			continue
		}
		cbH := -1.0
		if in.cbHDef {
			cbH = in.cbH
		}
		x, y := c.relativeOffset(b.Style, in.w, cbH, in.dir == DirectionRTL)
		dx, dy = dx+x, dy+y
	}
	return dx, dy
}

type inlineOut struct {
	lines               []*Fragment
	height              float64
	hasBase             bool
	firstBase, lastBase float64
	abs                 []absRec
	// edges is set when an inline box has a non-zero margin, border or
	// padding along the line: its line is not a phantom line box (CSS 2.2
	// section 8.3.1).
	edges bool
	// text is set when the lines hold text other than white space set in a
	// font of size zero: such a line has no height from its font but still
	// counts as content for margin collapsing; a line that is only short
	// through its line-height still collapses.
	text bool
}

// buildPara flattens the inline content of a block container into items and
// the paragraph string (CSS Text 3 section 4: white space processing before
// line breaking).
func (c *layoutCtx) buildPara(b *Box, in inlineIn, measureOnly bool) *para {
	return c.buildParaWith(b, in, measureOnly, nil, nil)
}

// buildParaWith builds the paragraph of buildPara. With overlay set it
// builds the variant the first line is broken with: the same items, with
// the ::first-line properties laid over the styles that inherit them. ref is
// the plain paragraph, whose atomic inline boxes the variant reuses.
func (c *layoutCtx) buildParaWith(b *Box, in inlineIn, measureOnly bool, overlay *Style, ref *para) *para {
	pa := c.p.getPara(in.dir)
	pa.cbW = edgeBasis(in.w)
	pa.rootLS = b.Style.LetterSpacing
	styled := map[*Style]*Style(nil)
	styleOf := func(s *Style) *Style {
		if overlay == nil {
			return s
		}
		if o, ok := styled[s]; ok {
			return o
		}
		if styled == nil {
			styled = map[*Style]*Style{}
		}
		o := overlayFirstLine(s, b.Style, overlay)
		styled[s] = o
		return o
	}
	// A marker inside the block is not on the first line the ::first-line
	// style styles: it keeps the style it has (observed in browsers; CSS
	// Pseudo-Elements 4 leaves it open).
	styleFor := func(bx *Box) *Style {
		if overlay != nil && c.inMarker(bx, b) {
			return bx.Style
		}
		return styleOf(bx.Style)
	}
	if overlay != nil {
		pa.blockSt = styleOf(b.Style)
		pa.rootLS = pa.blockSt.LetterSpacing
	}
	letter := in.first.letter
	if letter != nil && overlay != nil {
		// The first letter is part of the first line, so it inherits what the
		// ::first-line style sets and the letter does not set itself.
		letter = overlayFirstLetter(letter, b.Style, overlay)
	}
	letterPending := letter != nil && !measureOnly
	prevSpace := true
	prevLetter := false
	type frame struct {
		box *Box
		i   int
	}
	var stack []frame
	var openItems []int // item indices of open inline boxes
	parentItem := func() int {
		if len(openItems) == 0 {
			return -1
		}
		return openItems[len(openItems)-1]
	}
	if b.Style.Bidi == UnicodeBidiPlaintext {
		pa.dir = DirectionLTR
	}
	// block-level bidi context
	stack = append(stack, frame{box: b})
	total := 0
	addCtl := func(r rune) {
		pa.ps = utf8.AppendRune(pa.ps, r)
	}
	openCtl := func(st *Style) int {
		n := 0
		switch st.Bidi {
		case UnicodeBidiEmbed:
			if st.Direction == DirectionRTL {
				addCtl('\u202B')
			} else {
				addCtl('\u202A')
			}
			n = 1
		case UnicodeBidiOverride:
			if st.Direction == DirectionRTL {
				addCtl('\u202E')
			} else {
				addCtl('\u202D')
			}
			n = 1
		case UnicodeBidiIsolate:
			if st.Direction == DirectionRTL {
				addCtl('\u2067')
			} else {
				addCtl('\u2066')
			}
			n = 2
		case UnicodeBidiIsolateOverride:
			if st.Direction == DirectionRTL {
				addCtl('\u2067')
				addCtl('\u202E')
			} else {
				addCtl('\u2066')
				addCtl('\u202D')
			}
			n = 3
		case UnicodeBidiPlaintext:
			addCtl('\u2068')
			n = 2
		}
		return n
	}
	closeCtl := func(st *Style) {
		switch st.Bidi {
		case UnicodeBidiEmbed, UnicodeBidiOverride:
			addCtl('\u202C')
		case UnicodeBidiIsolate, UnicodeBidiPlaintext:
			addCtl('\u2069')
		case UnicodeBidiIsolateOverride:
			addCtl('\u202C')
			addCtl('\u2069')
		}
	}
	// A block container with unicode-bidi: bidi-override overrides its
	// inline content (CSS Writing Modes 4 section 2.4.1).
	blockOverride := b.Style.Bidi == UnicodeBidiOverride || b.Style.Bidi == UnicodeBidiIsolateOverride
	if blockOverride {
		if b.Style.Direction == DirectionRTL {
			addCtl('\u202E')
		} else {
			addCtl('\u202D')
		}
	}
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.i >= len(f.box.Children) {
			if f.box != b {
				ob := f.box
				st := ob.Style
				closeCtl(st)
				endW := 0.0
				if !ob.splitAfterFlag() {
					endW = edgeEnd(st, pa.cbW)
				}
				cl := item{kind: itClose, box: ob, st: styleFor(ob), endW: endW, parent: parentItem()}
				if isIsolateStyle(st) {
					// The terminating PDI is the last control closeCtl wrote.
					cl.ctl = len(pa.ps) - 3 + 1
				}
				pa.items = append(pa.items, cl)
				openItems = openItems[:len(openItems)-1]
			}
			stack = stack[:len(stack)-1]
			continue
		}
		ch := f.box.Children[f.i]
		f.i++
		total += 1
		if total > c.lim.MaxBoxes {
			break
		}
		if len(pa.ps) > c.lim.MaxTextBytes {
			break
		}
		switch {
		case ch.OutOfFlow:
			kind := itAbs
			if ch.Style.Float != FloatNone {
				kind = itFloat
			}
			pa.items = append(pa.items, item{kind: kind, box: ch, st: ch.Style, parent: parentItem()})
		case ch.Kind == BoxText:
			st := styleFor(ch)
			pl0, ps0 := prevLetter, prevSpace
			start := len(pa.ps)
			if st.TextFullWidth {
				// full-width acts on the text white space processing leaves, so
				// spaces that collapse away never become ideographic spaces (CSS
				// Text 3 section 2.1).
				pa.ps = collapseText(pa.ps, ch.Text, st.Collapse, &prevSpace)
				txt := applyTransform(string(pa.ps[start:]), st, &prevLetter)
				pa.ps = append(pa.ps[:start], txt...)
			} else {
				txt := applyTransform(ch.Text, st, &prevLetter)
				pa.ps = collapseText(pa.ps, txt, st.Collapse, &prevSpace)
			}
			if len(pa.ps) > start {
				coll := st.Collapse == WhiteSpaceCollapseCollapse || st.Collapse == WhiteSpaceCollapsePreserveBreaks
				if letterPending && !c.inMarker(ch, b) {
					letterPending = false
					lead := 0
					if !coll {
						// Preserved tabs before the letter belong to it.
						for start+lead < len(pa.ps) && pa.ps[start+lead] == '\t' {
							lead++
						}
					}
					if n := firstLetterLen(pa.ps[start+lead:], b.Style.Lang); n > 0 {
						n += lead
						c.addFirstLetter(pa, b, ch, st, styleOf, letter, start, n, coll, pl0, ps0, parentItem())
						break
					}
				}
				pa.items = append(pa.items, item{kind: itText, box: ch, st: st, s: start, e: len(pa.ps), collapsible: coll, prevLetter: pl0, prevSpace: ps0, parent: parentItem()})
			}
		case ch.Kind == BoxBreak:
			start := len(pa.ps)
			pa.ps = append(pa.ps, '\n')
			prevSpace = true
			// A forced break ends the word before it for capitalize (CSS Text 3
			// section 2.1).
			prevLetter = false
			letterPending = false
			pa.items = append(pa.items, item{kind: itBreak, box: ch, st: styleFor(ch), s: start, e: len(pa.ps), parent: parentItem()})
		case ch.Kind == BoxInline || emptyRubyBox(ch):
			st := styleFor(ch)
			startW := 0.0
			if !ch.Continuation {
				startW = edgeStart(st, pa.cbW)
			}
			pa.items = append(pa.items, item{kind: itOpen, box: ch, st: st, startW: startW, parent: parentItem()})
			openItems = append(openItems, len(pa.items)-1)
			if isIsolateStyle(st) {
				pa.items[len(pa.items)-1].ctl = len(pa.ps) + 1
			}
			openCtl(st)
			if len(ch.Children) == 0 && ch.Node != NoNode && c.p.tree.Tag(ch.Node) == "wbr" {
				// <wbr> is a line break opportunity (HTML Standard section
				// 15.3.1): a zero width space inside the element.
				start := len(pa.ps)
				if st.WordSpaceTransform != 0 {
					// word-space-transform turns it into a real space, which
					// collapses with the spaces beside it (CSS Text 4 section 2.2).
					coll := st.Collapse == WhiteSpaceCollapseCollapse || st.Collapse == WhiteSpaceCollapsePreserveBreaks
					pl0, ps0 := prevLetter, prevSpace
					pa.ps = collapseText(pa.ps, wordSpaceOf(st), st.Collapse, &prevSpace)
					if len(pa.ps) > start {
						tb := &Box{Kind: BoxText, Text: wordSpaceOf(st), Style: ch.Style, Node: NoNode, Parent: ch}
						pa.items = append(pa.items, item{kind: itText, box: tb, st: st, s: start, e: len(pa.ps), collapsible: coll, prevLetter: pl0, prevSpace: ps0, parent: parentItem()})
					}
				} else {
					pa.ps = append(pa.ps, 0xE2, 0x80, 0x8B)
					tb := &Box{Kind: BoxText, Text: "\u200b", Style: ch.Style, Node: NoNode, Parent: ch}
					pa.items = append(pa.items, item{kind: itText, box: tb, st: st, s: start, e: len(pa.ps), prevLetter: prevLetter, prevSpace: prevSpace, parent: parentItem(), wbr: true})
					prevSpace = false
				}
			}
			if len(stack) < c.lim.MaxBoxDepth {
				stack = append(stack, frame{box: ch})
			} else {
				stack = append(stack, frame{box: ch, i: len(ch.Children)})
			}
		default: // atomic inline or replaced inline
			start := len(pa.ps)
			pa.ps = append(pa.ps, 0xEF, 0xBF, 0xBC) // U+FFFC
			prevSpace = false
			if !c.inMarker(ch, b) {
				letterPending = false
			}
			it := item{kind: itAtomic, box: ch, st: ch.Style, s: start, e: len(pa.ps), parent: parentItem()}
			if ref != nil && len(pa.items) < len(ref.items) {
				r := &ref.items[len(pa.items)]
				it.afrag, it.aw, it.ah, it.aml, it.amt, it.abase, it.central, it.ownCentral = r.afrag, r.aw, r.ah, r.aml, r.amt, r.abase, r.central, r.ownCentral
			} else if !measureOnly || ch.Style.Display == DisplayRuby {
				// A ruby is laid out even to measure: how far its annotations
				// overhang the text beside it makes it narrower.
				prevCB := c.atomCB
				if cb := pa.inlineCBOf(it.parent, false); cb != nil {
					c.atomCB = cb
				}
				c.layoutAtomic(ch, &it, in)
				c.atomCB = prevCB
			}
			pa.items = append(pa.items, it)
		}
	}
	// A collapsible space that ends the block is removed before shaping, so
	// kerning with it does not narrow the last word (CSS Text 3 section
	// 4.1.3: it is removed at the end of the line; browsers shape what is left).
	for i := len(pa.items) - 1; i >= 0; i-- {
		it := &pa.items[i]
		if it.kind == itOpen || it.kind == itClose {
			continue
		}
		if it.kind == itText && it.collapsible && !it.wbr && it.e == len(pa.ps) && it.e-it.s > 1 && pa.ps[it.e-1] == ' ' {
			pa.ps = pa.ps[:it.e-1]
			it.e--
		}
		break
	}
	if blockOverride {
		addCtl('\u202C')
	}
	// close boxes left open by a depth cut
	for len(openItems) > 0 {
		ob := pa.items[openItems[len(openItems)-1]].box
		pa.items = append(pa.items, item{kind: itClose, box: ob, st: ob.Style, endW: edgeEnd(ob.Style, pa.cbW), parent: -1})
		openItems = openItems[:len(openItems)-1]
	}

	// Bidi, break opportunities.
	ps := string(pa.ps)
	dir := onefont.DirectionLTR
	if pa.dir == DirectionRTL {
		dir = onefont.DirectionRTL
	}
	if b.Style.Bidi == UnicodeBidiPlaintext {
		dir = onefont.DirectionAuto
	}
	if len(ps) == 0 {
		return pa
	}
	c.ts.bidi.Resolve(uprightBidiText(pa, ps), dir)
	pa.levels = append(pa.levels[:0], c.ts.bidi.Levels()...)
	// Characters rule X9 removes (joiners, soft hyphens, other format
	// controls) have no level of their own; they take the level of the
	// character before them so that they stay inside its run and its shaping.
	for i, lv := range pa.levels {
		if lv != onefont.BidiRemoved {
			continue
		}
		switch {
		case i > 0:
			pa.levels[i] = pa.levels[i-1]
		default:
			// At the start there is no character before: join the first one
			// after (the scan starts past i, which still has no level).
			first := onefont.BidiLevel(0)
			for _, n := range pa.levels[i+1:] {
				if n != onefont.BidiRemoved {
					first = n
					break
				}
			}
			pa.levels[i] = first
		}
	}
	pa.runeIdx = slices.Grow(pa.runeIdx[:0], len(ps)+1)[:len(ps)+1]
	clear(pa.runeIdx)
	ri := int32(0)
	for i := 0; i < len(ps); {
		_, n := utf8.DecodeRuneInString(ps[i:])
		for k := 0; k < n; k++ {
			pa.runeIdx[i+k] = ri
		}
		i += n
		ri++
	}
	pa.runeIdx[len(ps)] = ri
	pa.brk = slices.Grow(pa.brk[:0], len(ps)+1)[:len(ps)+1]
	clear(pa.brk)
	c.ts.breaks = c.ts.seg.AppendLineBreaks(c.ts.breaks[:0], ps)
	for _, lb := range c.ts.breaks {
		if lb.Pos <= len(ps) {
			pa.brk[lb.Pos] |= 1
			if lb.Mandatory {
				pa.brk[lb.Pos] |= 2
			}
		}
	}
	c.tailorBreaks(pa, ps)
	adjustBreaks(pa.ps, pa.brk)
	carryBreaksPastControls(pa.ps, pa.brk)
	c.noBreaksInCombined(pa)
	for i := range pa.items {
		it := &pa.items[i]
		switch it.kind {
		case itText:
			st := it.st
			if st.NoWrap && !(it.wbr && st.Collapse != WhiteSpaceCollapsePreserve) {
				// A <wbr> still breaks text that collapses its white space and
				// does not wrap; where spaces are preserved too (pre) the line
				// has no break opportunity at all.
				// The start of text that follows bidi controls (an inline box with
				// a direction of its own) is cleared too when the text before it
				// does not wrap either: the opportunity before the controls was
				// carried to it.
				lo := it.s + 1
				if it.s >= 3 && isBidiControl(pa.ps, it.s-3) {
					for j := i - 1; j >= 0; j-- {
						if k := pa.items[j].kind; k == itText || k == itAtomic {
							// Only when the text before does not wrap either.
							if k == itText && pa.items[j].st.NoWrap {
								lo = it.s
							}
							break
						}
					}
				}
				for o := lo; o <= it.e && o < len(pa.brk); o++ {
					pa.brk[o] &^= 1
				}
			}
			if st.WordBreak == WordBreakAutoPhrase && !st.NoWrap {
				addPhraseBreaks(pa.ps, it.s, it.e, pa.brk)
			}
			if st.Collapse == WhiteSpaceCollapsePreserve && !st.NoWrap {
				// A run of preserved spaces and tabs can only be broken
				// after its end, not between or after each tab (CSS Text 3
				// section 5.1).
				for o := it.s + 1; o < it.e && o < len(pa.ps); o++ {
					if (pa.ps[o-1] == '\t' || pa.ps[o-1] == ' ') && (pa.ps[o] == ' ' || pa.ps[o] == '\t') && pa.brk[o]&2 == 0 {
						pa.brk[o] &^= 1
					}
				}
			}
			if st.Collapse == WhiteSpaceCollapseBreakSpaces && !st.NoWrap {
				// A soft wrap opportunity follows every preserved space, even
				// between spaces (CSS Text 3 section 5.1, break-spaces).
				for o := it.s + 1; o <= it.e && o < len(pa.ps); o++ {
					// The ideographic space is a preserved space too: browsers
					// wrap after it as after U+0020.
					if (pa.ps[o-1] == ' ' || o >= 3 && pa.ps[o-3] == 0xE3 && pa.ps[o-2] == 0x80 && pa.ps[o-1] == 0x80) && pa.ps[o] != '\n' {
						pa.brk[o] |= 1
					}
				}
			}
			// CSS Text 3 section 5.2: text that does not wrap (white-space: pre, nowrap)
			// has no break opportunities at all, break-all and anywhere included.
			if (st.WordBreak == WordBreakBreakAll || st.LineBreakAnywhere) && !(st.NoWrap && !it.wbr) {
				c.ts.graphs = c.ts.seg.AppendGraphemeBreaks(c.ts.graphs[:0], string(pa.ps[it.s:it.e]))
				if it.s > 0 && (st.LineBreakAnywhere || !breakAllKeeps(pa.ps, it.s)) {
					pa.brk[it.s] |= 1
				}
				for _, g := range c.ts.graphs {
					if o := it.s + g; o < it.e {
						if !st.LineBreakAnywhere && breakAllKeeps(pa.ps, o) {
							continue
						}
						if pa.ps[o] == ' ' && o > it.s && pa.ps[o-1] != ' ' && c.inMarker(it.box, nil) {
							// A space stays with the character before it, where
							// it hangs at the end of the line, instead of
							// starting a line of its own (observed behaviour).
							continue
						}
						pa.brk[o] |= 1
					}
				}
			}
		case itAtomic:
			// Atomic inlines break before and after like ideographs, unless
			// nowrap forbids it. What counts is the white-space of the line
			// the object sits in, not the object's own: a text field's
			// white-space: pre does not stop a line from breaking before it
			// (CSS Text 3 section 5.1).
			// A ruby is laid out as the atomic it is but keeps the line breaking
			// rules of its base text: no break after an opening bracket or
			// before a closing one (UAX #14 rules LB13 and LB14).
			ruby := it.box != nil && it.box.Style.Display == DisplayRuby
			nowrap := b.Style.NoWrap
			if it.parent >= 0 {
				nowrap = pa.items[it.parent].st.NoWrap
			}
			// Next to other content it is the white-space of the nearest
			// common ancestor of the two that decides.
			nowrapBefore, nowrapAfter := nowrap, nowrap
			if j := neighbourAtomic(pa, i, -1); j >= 0 {
				nowrapBefore = pa.commonNoWrap(b, i, j)
			}
			if j := neighbourAtomic(pa, i, 1); j >= 0 {
				nowrapAfter = pa.commonNoWrap(b, i, j)
			}
			// Except next to glue: no opportunity lies between an atomic
			// inline and an adjacent GL, WJ or ZWJ character, but U+00A0 does
			// not hold it (CSS Text 3 section 5.1).
			if nowrapBefore {
				// the line breaker's own opportunity before the object goes too
				if it.s < len(pa.brk) && pa.brk[it.s]&2 == 0 {
					pa.brk[it.s] &^= 1
				}
			} else if r, _ := utf8.DecodeLastRune(pa.ps[:it.s]); it.s > 0 && (glueAroundAtomic(r) || ruby && unicode.Is(unicode.Ps, r)) {
				pa.brk[it.s] &^= 1
			} else {
				pa.brk[it.s] |= 1
			}
			if nowrapAfter {
				if it.e < len(pa.brk) && pa.brk[it.e]&2 == 0 {
					pa.brk[it.e] &^= 1
				}
			} else if r, _ := utf8.DecodeRune(pa.ps[it.e:]); it.e < len(pa.ps) && (glueAroundAtomic(r) || ruby && noBreakBefore(r)) {
				pa.brk[it.e] &^= 1
			} else {
				pa.brk[it.e] |= 1
			}
		}
		if it.kind == itText || it.kind == itBreak {
			for o := it.s; o < it.e; o++ {
				if pa.ps[o] == '\n' && it.st.Collapse != WhiteSpaceCollapseCollapse && !c.combinedCellHolds(pa, it, o, o+1) {
					// A preserved line break inside a combined cell does not end
					// the line: the cell is one character (CSS Writing Modes 4
					// section 9.1; observed in browsers).
					pa.brk[o+1] |= 3
				}
			}
		}
	}
	if len(pa.brk) > 0 {
		pa.brk[len(ps)] |= 1
	}
	return pa
}

func (b *Box) splitAfterFlag() bool { return b.splitAfter }

// edgeStart and edgeEnd are the margin, border and padding widths at the
// inline-start and inline-end side of an inline box (CSS 2.2 section 8, 10.3.1).
func edgeStart(st *Style, cbW float64) float64 {
	s := EdgeLeft
	if st.Direction == DirectionRTL {
		s = EdgeRight
	}
	return edgeWidth(st, s, cbW)
}

// edgePieceNonZero reports whether the margin, border or padding on the side
// an open or close atom stands for is non-zero in itself, even when the three
// add up to a zero width: such an edge still keeps its line from being a
// phantom line box (CSS 2.2 section 8.3.1).
func (pa *para) edgePieceNonZero(a *atom) bool {
	if a.item < 0 || a.item >= len(pa.items) {
		return false
	}
	st := pa.items[a.item].st
	if st == nil {
		return false
	}
	side := EdgeLeft
	if (a.kind == aOpen) == (st.Direction == DirectionRTL) {
		side = EdgeRight
	}
	return borderUsed(st, side) != 0 || st.Margin[side].Resolve(pa.cbW) != 0 || st.Padding[side].Resolve(pa.cbW) != 0
}

func edgeEnd(st *Style, cbW float64) float64 {
	s := EdgeRight
	if st.Direction == DirectionRTL {
		s = EdgeLeft
	}
	return edgeWidth(st, s, cbW)
}

// edgeBasis is the width percentages of an inline box's margins and padding
// resolve against (CSS 2.2 section 8.1: the containing block's width); a
// width that is not a finite size gives 0.
func edgeBasis(w float64) float64 {
	if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
		return 0
	}
	return w
}

func edgeWidth(st *Style, side Edge, cbW float64) float64 {
	return borderUsed(st, side) + st.Margin[side].Resolve(cbW) + max(st.Padding[side].Resolve(cbW), 0)
}

// layoutAtomic lays out an atomic inline-level box (inline-block, image) as
// a unit and records its margin box and baseline (CSS 2.2 section 10.8.1).
func (c *layoutCtx) layoutAtomic(b *Box, it *item, in inlineIn) {
	st := b.Style
	e := resolveEdges(st, in.w)
	var out blockOut
	ab := c.p.fpool.getBFC()
	fin := flowIn{bfc: ab, cbX: 0, cbW: in.w, cbH: in.cbH, cbHDef: in.cbHDef, shrink: true, dir: in.dir, forceNewBFC: true}
	if b.Kind == BoxReplaced {
		out = c.layoutReplacedBlock(b, fin)
	} else {
		out = c.layoutBlock(b, fin)
	}
	c.p.fpool.putBFC(ab)
	f := out.frag
	it.afrag = f
	it.aml, it.amt = e.ml, e.mt
	it.aw = f.W + e.ml + e.mr
	it.ah = f.H + e.mt + e.mb
	// With no line box to take a baseline from, the baseline is the bottom
	// margin edge (CSS 2.2 section 10.8.1).
	base := f.H + e.mb
	synth := true
	if cc := c.p.control(b.Node); cc != nil && (cc.kind == ckRange || b.Kind == BoxReplaced && cc.w > 0 && (cc.kind == ckCheckbox || cc.kind == ckRadio)) {
		base = f.H // a toggle or slider sits on the bottom border edge (observed in browsers)
	}
	cc2 := c.p.control(b.Node)
	isCtl := cc2 != nil && (cc2.kind == ckText || cc2.kind == ckSelectMenu || cc2.kind == ckInputButton || cc2.kind == ckSelectList)
	// A box with layout containment has no baseline of its own (CSS Containment
	// 2 section 3.2): it sits on its bottom margin edge.
	if f.hasBase && st.Contain&ContainLayout == 0 && (st.OverflowX == OverflowVisible && st.OverflowY == OverflowVisible || st.IsFlexContainer() || st.IsGridContainer() || isCtl) && b.Kind != BoxReplaced {
		base = f.lastBase
		synth = false
		if st.Grid.Lanes && f.hasInl && !st.WritingMode.Vertical() {
			// An inline-level grid lanes container sits on the highest of
			// the baselines of the items placed first in each track (CSS
			// Grid 3 section 6.5).
			base = f.inlBase
		} else if st.IsFlexContainer() || isCtl || st.IsGridContainer() {
			// A flex container takes its first baseline (CSS Flexible Box
			// Layout 1 section 8.5).
			base = f.baseline
		}
	}
	if c.isIsland(b) && !synth && b.Kind != BoxReplaced && cc2 == nil {
		// A box of the other writing mode has no baseline in this line's axis:
		// it sits on its bottom margin edge like an empty inline-block (CSS 2.2
		// section 10.8.1; CSS Writing Modes 4 section 7.3).
		base = f.H + e.mb
	}
	if cc2 != nil && (cc2.kind == ckButton || cc2.kind == ckSelectMenu) && synth {
		// A button is a flex container, and one whose content has no baseline
		// takes it from the bottom of its content box, not its border box
		// (CSS Flexible Box Layout 1 section 8.5, observed in browsers). A drop
		// down list laid out with containment sits like a button then.
		base = f.H - e.bb - e.pb
		synth = false
	}
	if cc2 != nil && cc2.kind == ckSelectList && st.Contain&ContainLayout == 0 {
		// A listbox sits 3px above its bottom margin edge on the line, whatever
		// it holds (observed in browsers); with layout containment it has no
		// baseline to offer.
		base = f.H - 3
		synth = false
	}
	if cc := c.p.control(b.Node); cc != nil && cc.kind == ckRange {
		base = f.H // a slider sits on its bottom border edge, whatever it holds
		synth = true
	}
	if cc2 != nil && cc2.kind == ckImage {
		if alt, _ := c.p.tree.Attr(b.Node, "alt"); alt != "" {
			m := c.metricsFor(st)
			altAscent, _ := leadingAD(m, lineHeightOf(st, m))
			base = e.bt + e.pt + imageInputBaseline(c.p.measureString(st, alt), f.W-e.bpH(), altAscent)
		}
	}
	if synth && c.frame.flow() == flowVLR && b.Kind != BoxReplaced && cc2 == nil && !st.LineHeightNormal && st.LineHeight == 0 {
		// The alphabetic baseline of a vertical-lr line is on its left, the
		// frame's top, where the font's under side is: a box with no line box
		// of its own hangs from it rather than sitting on its far margin
		// edge (CSS Writing Modes 4 section 4.1; CSS Inline 3 section 4). With a
		// strut of normal height the box keeps sitting on its far edge.
		base = -e.mt
	}
	if synth && cc2 != nil && c.frame == WritingModeVerticalLr && st.TextOrientation == TextOrientationSideways {
		// A control with no baseline of its own sits on its under edge, which
		// in vertical-lr is the left one, where sideways text has its
		// alphabetic baseline (CSS Inline 3 section 4: synthesized from the
		// border box; observed in browsers).
		base = 0
	}
	it.abase = e.mt + base
	// In vertical lines with mixed or upright text the dominant baseline is
	// central, and a control that has no baseline of its own is aligned by the
	// centre of its margin box (CSS Writing Modes 4 section 4.1, CSS Inline 3
	// section 4; observed in browsers for form controls).
	mixed := (c.frame == WritingModeVerticalRl || c.frame == WritingModeVerticalLr) && st.TextOrientation != TextOrientationSideways
	// A flex container with text in it, or an empty inline-block of
	// vertical-lr, keeps the bottom margin edge (observed in browsers).
	// A replaced box has no baseline either, so in a vertical line it is
	// centred on the central baseline too (CSS Writing Modes 4 section 4.1;
	// observed in browsers for images).
	// An atomic inline with no text anywhere in it has no baseline of its own
	// to offer: in a vertical-rl line, or a vertical-lr one with a strut of
	// some height (a zero line height hangs it from the left edge above), it is centred on the central baseline
	// (CSS Writing Modes 4 section 4.1; observed in browsers), a flex
	// container of empty items included.
	vlrStrut := c.frame == WritingModeVerticalLr && (st.LineHeightNormal || st.LineHeight != 0)
	emptyBlock := b.Kind != BoxReplaced && cc2 == nil && (c.frame == WritingModeVerticalRl || vlrStrut) && st.TextOrientation != TextOrientationSideways && !holdsText(b)
	// A box that runs along the other axis (horizontal text in a vertical
	// line) has no baseline in the line's axis; its baseline is synthesized
	// from the dominant one, which is central here, so its middle sits on the
	// line's central baseline (CSS Inline 3 section 4; observed in browsers).
	orthIsland := mixed && !synth && b.Kind != BoxReplaced && cc2 == nil && c.isIsland(b) && !sameAxes(c.frame, b.Style.WritingMode)
	it.central = synth && mixed && (cc2 != nil || b.Kind == BoxReplaced) || emptyBlock || orthIsland
	it.ownCentral = !synth && mixed && b.Kind != BoxReplaced && !emptyBlock && !orthIsland
}

// imageInputBaseline is where an image input without a picture and with
// alternative text puts its baseline, measured down from its top edge. The
// text sits beside a 16px icon, below it when the content box is too narrow
// for both, and the baseline is that of the text rather
// than the box's bottom edge, so it can fall below the box. The sizes (the
// rounded ascent of the control's font, a 16px icon) come from measurements
// of browsers at several box and font sizes.
func imageInputBaseline(textW, boxW, ascent float64) float64 {
	const icon = 16
	base := math.Round(ascent)
	if boxW < icon+textW {
		base += icon
	}
	return base
}

// shapeItems shapes every text item into pieces and builds the atoms.
func (c *layoutCtx) buildAtoms(pa *para) {
	runeAt := func(o int) int { return int(pa.runeIdx[o]) }
	c.shapeItems(pa, runeAt)
	c.spacingAtEdges(pa)
	for i := range pa.items {
		it := &pa.items[i]
		switch it.kind {
		case itText:
			keepTabs := it.st.Collapse != WhiteSpaceCollapseCollapse && it.st.Collapse != WhiteSpaceCollapsePreserveBreaks
			for _, p := range it.pieces {
				start := p.s
				xs := 0.0
				for k := 1; k < len(p.cuts); k++ {
					off := int(p.cuts[k].off)
					last := k == len(p.cuts)-1
					if !last && pa.brk[off] == 0 && !(keepTabs && (pa.ps[off-1] == '\t') != (pa.ps[off] == '\t')) {
						// Preserved tabs stand alone as text boxes of their own
						// (observed in browsers).
						continue
					}
					if off <= start {
						continue
					}
					a := atom{kind: aText, item: i, s: start, e: off, p: p, w: p.cuts[k].x - xs, level: p.level}
					a.breakBefore = pa.brk[start]&1 != 0
					if pa.ps[off-1] == '\n' {
						// A preserved line break takes no room.
						a.w = p.xAt(off-1) - xs
					}
					if it.st.Collapse != WhiteSpaceCollapseCollapse && it.st.Collapse != WhiteSpaceCollapsePreserveBreaks {
						for o := start; o < off; o++ {
							if pa.ps[o] == '\t' {
								a.tabs = true
								break
							}
						}
					}
					c.trailInfo(pa, it, &a)
					if it.st.HangingPunctuation&^HangFirst != 0 {
						trailInfoPunct(pa, &a)
					}
					pa.atoms = append(pa.atoms, a)
					start, xs = off, p.cuts[k].x
				}
			}
		case itOpen:
			lv := uint8(0)
			pa.atoms = append(pa.atoms, atom{kind: aOpen, item: i, w: it.startW, level: lv})
		case itClose:
			pa.atoms = append(pa.atoms, atom{kind: aClose, item: i, w: it.endW})
		case itAtomic:
			a := atom{kind: aAtomic, item: i, s: it.s, e: it.e, w: it.aw, breakBefore: pa.brk[it.s]&1 != 0}
			a.level = uint8(pa.levels[runeAt(it.s)])
			pa.atoms = append(pa.atoms, a)
		case itFloat:
			pa.atoms = append(pa.atoms, atom{kind: aFloat, item: i})
		case itAbs:
			pa.atoms = append(pa.atoms, atom{kind: aAbs, item: i})
		case itBreak:
			pa.atoms = append(pa.atoms, atom{kind: aBreak, item: i, s: it.s, e: it.e, level: uint8(pa.levels[runeAt(it.s)])})
		}
	}
	// An out-of-flow box takes the direction of the text around it when both
	// sides agree, and the paragraph's otherwise: the rule bidi gives a
	// neutral between two runs (UAX #9, rules N1 and N2). It decides which
	// edge its static position is measured from.
	paraLevel := uint8(0)
	if pa.dir == DirectionRTL {
		paraLevel = 1
	}
	for k := range pa.atoms {
		if pa.atoms[k].kind != aAbs {
			continue
		}
		lv := paraLevel
		prev, next := -1, -1
		for j := k - 1; j >= 0; j-- {
			if kd := pa.atoms[j].kind; kd == aText || kd == aAtomic {
				prev = int(pa.atoms[j].level)
				break
			}
		}
		for j := k + 1; j < len(pa.atoms); j++ {
			if kd := pa.atoms[j].kind; kd == aText || kd == aAtomic {
				next = int(pa.atoms[j].level)
				break
			}
		}
		if prev >= 0 && prev == next {
			lv = uint8(prev)
		}
		pa.atoms[k].level = lv
	}
	c.rubyOverhang(pa)
	// A break opportunity before an atom needs the previous atom to end at it.
	for k := range pa.atoms {
		a := &pa.atoms[k]
		if a.kind == aText || a.kind == aAtomic {
			a.breakBefore = a.breakBefore && pa.brk[a.s]&1 != 0
			if a.kind == aText && a.allSpace && k > 0 && k+1 < len(pa.atoms) && pa.atoms[k-1].kind == aAtomic && !pa.items[a.item].wbr {
				// A space never starts a line of its own: after an atomic
				// inline it hangs at the end of the line (UAX #14 rule LB7).
				// The space that ends the paragraph is left to wrap.
				a.breakBefore = false
			}
		}
	}
	// The start edges of inline boxes belong to the content that follows them:
	// a line may break before the edges but not between them and their text.
	for k := len(pa.atoms) - 1; k > 0; k-- {
		a := &pa.atoms[k]
		if !a.breakBefore || a.kind == aOpen {
			continue
		}
		// An inline-level out-of-flow box beside the edge adds no opportunity
		// of its own (CSS Text 3 section 5.1); one written as a block does.
		j, edges := k, 0
		for j > 0 && (pa.atoms[j-1].kind == aOpen || pa.atoms[j-1].kind == aAbs && pa.items[pa.atoms[j-1].item].st.OriginalInline) {
			j--
			if pa.atoms[j].kind == aOpen {
				edges++
			}
		}
		if edges > 0 {
			pa.atoms[j].breakBefore = true
			a.breakBefore = false
		}
	}
	// Levels of edges follow their neighbours, except an isolate's, which
	// have the level of its initiator and terminator.
	last := uint8(pa.dirLevel())
	for k := range pa.atoms {
		a := &pa.atoms[k]
		if a.kind == aText || a.kind == aAtomic || a.kind == aBreak {
			last = a.level
		} else if a.kind != aAbs {
			// An out-of-flow box keeps the level its neighbours' agreement
			// gave it above (UAX #9, rules N1 and N2 for a neutral).
			a.level = last
		}
	}
	next := uint8(pa.dirLevel())
	for k := len(pa.atoms) - 1; k >= 0; k-- {
		a := &pa.atoms[k]
		if a.kind == aText || a.kind == aAtomic || a.kind == aBreak {
			next = a.level
		} else if a.kind == aOpen {
			a.level = next
		}
	}
	for k := range pa.atoms {
		a := &pa.atoms[k]
		if a.kind != aOpen && a.kind != aClose {
			continue
		}
		if ctl := pa.items[a.item].ctl; ctl > 0 && ctl-1 < len(pa.runeIdx) {
			if r := int(pa.runeIdx[ctl-1]); r < len(pa.levels) {
				a.level = uint8(pa.levels[r])
			}
		}
	}
}

func (pa *para) dirLevel() int {
	if len(pa.levels) > 0 {
		return int(pa.levels[0]) & 1
	}
	if pa.dir == DirectionRTL {
		return 1
	}
	return 0
}

// trailInfo records trailing collapsible spaces and justification
// opportunities of a text atom.
func (c *layoutCtx) trailInfo(pa *para, it *item, a *atom) {
	allSpace := true
	for o := a.s; o < a.e; o++ {
		if pa.ps[o] != ' ' {
			allSpace = false
			if pa.ps[o] == 0xA0 && o > a.s && pa.ps[o-1] == 0xC2 {
				a.nbsp++
			}
		} else {
			a.spaces++
		}
	}
	a.allSpace = allSpace && it.collapsible
	if a.allSpace && c.inCombinedCell(pa, it, a) {
		// A one-em cell of combined text is a single upright character, so
		// the space it holds is not trailing white space of the line.
		a.allSpace = false
		return
	}
	c.closingTrail(pa, it, a)
	autospaceTrail(pa, it, a)
	c.softHyphenTrail(pa, it, a)
	if !it.collapsible {
		if it.st.NoWrap || it.st.Collapse != WhiteSpaceCollapsePreserve && it.st.Collapse != WhiteSpaceCollapsePreserveSpaces {
			return
		}
		// Preserved spaces before the end of a line hang (CSS Text 3 section
		// 4.1.3): they stay out of the min-content size.
		o := a.e
		if o > a.s && pa.ps[o-1] == '\n' {
			o--
		}
		end := o
		for o > a.s {
			if pa.ps[o-1] == ' ' {
				o--
			} else if n := spaceSeparatorLen(pa.ps[a.s:o]); n > 0 {
				o -= n
			} else {
				break
			}
		}
		if o < end {
			a.hang = a.p.xAt(end) - a.p.xAt(o)
			a.hangSp = end - o
		}
		return
	}
	o := a.e
	for o > a.s {
		if pa.ps[o-1] == ' ' {
			o--
		} else if endsOghamSpace(pa.ps[:o]) {
			// U+1680 collapses away at the end of a line like a space
			// (CSS Text 3 section 4.1.3).
			o -= 3
		} else {
			break
		}
	}
	if o < a.e {
		a.trail = a.w - (a.p.xAt(o) - a.p.xAt(a.s))
		if o == a.s {
			a.trail = a.w
		}
	}
	// An ideographic space at the end of a line hangs whatever the
	// white-space value, and so do the spaces between such characters (CSS
	// Text 3 section 4.1.3); the plain spaces after the last one are removed.
	if !it.st.NoWrap && o > a.s && endsIdeographicSpace(pa.ps[:o]) {
		h := o
		for h > a.s && (pa.ps[h-1] == ' ' || endsIdeographicSpace(pa.ps[:h])) {
			if pa.ps[h-1] == ' ' {
				h--
			} else {
				h -= 3
			}
		}
		a.hang = a.p.xAt(o) - a.p.xAt(h)
		a.hangSp = 0
		for x := h; x < o; x++ {
			if pa.ps[x] == ' ' {
				a.hangSp++
			}
		}
		a.hangIdeo = true
	}
}

// spaceSeparatorLen returns the byte length of the space separator (Unicode
// category Zs) that ends b, other than the no-break space, or 0. Preserved
// white space of this kind hangs at a soft wrap like U+0020 does.
func spaceSeparatorLen(b []byte) int {
	r, n := utf8.DecodeLastRune(b)
	if n > 1 && r != 0xA0 && unicode.Is(unicode.Zs, r) {
		return n
	}
	return 0
}

// endsOghamSpace reports whether b ends with U+1680.
func endsOghamSpace(b []byte) bool {
	n := len(b)
	return n >= 3 && b[n-3] == 0xE1 && b[n-2] == 0x9A && b[n-1] == 0x80
}

// endsIdeographicSpace reports whether b ends with U+3000.
func endsIdeographicSpace(b []byte) bool {
	n := len(b)
	return n >= 3 && b[n-3] == 0xE3 && b[n-2] == 0x80 && b[n-1] == 0x80
}

// layoutInline lays out the inline content of a block container into line
// boxes (CSS 2.2 section 9.4.2 and 10.8; CSS Text 3 section 5, 7).
func (c *layoutCtx) layoutInline(b *Box, in inlineIn) inlineOut {
	if d := c.ell; d != nil && d.reached && !in.measure {
		// Past a line-clamp container's clamp point nothing is laid out.
		return inlineOut{}
	}
	// The pieces of the paragraph live until its lines are made.
	defer c.p.fpool.releasePieces(c.p.fpool.markPieces())
	pa := c.buildPara(b, in, false)
	c.buildAtoms(pa)
	var pf *para
	if in.first.line != nil && len(pa.atoms) > 0 {
		pf = c.buildParaWith(b, in, false, in.first.line, pa)
		c.buildAtoms(pf)
	}
	out := c.breakLines(b, pa, in, pf)
	c.p.putPara(pa)
	c.p.putPara(pf)
	return out
}

// getPara returns an empty paragraph, reusing the storage of one a layout
// finished with. A paragraph is only used while its block is laid out; the
// lines it makes copy what they keep.
func (p *Page) getPara(dir Direction) *para {
	if n := len(p.paras); n > 0 {
		pa := p.paras[n-1]
		p.paras = p.paras[:n-1]
		pa.dir = dir
		return pa
	}
	return &para{dir: dir}
}

// putPara hands a paragraph back; nil is ignored.
func (p *Page) putPara(pa *para) {
	if pa == nil || len(p.paras) >= 16 {
		return
	}
	clear(pa.items)
	clear(pa.atoms)
	*pa = para{ps: pa.ps[:0], items: pa.items[:0], brk: pa.brk[:0], atoms: pa.atoms[:0], levels: pa.levels[:0], runeIdx: pa.runeIdx[:0]}
	p.paras = append(p.paras, pa)
}

// firstLineResume returns the index in the plain paragraph real of the atom
// that follows the first line, which was broken in the first-line variant
// pf with end atoms. It splits a plain atom the line ended inside.
func (c *layoutCtx) firstLineResume(real, pf *para, end int) int {
	if end <= 0 {
		return 0
	}
	last := pf.atoms[end-1]
	for k := range real.atoms {
		a := &real.atoms[k]
		if a.item != last.item {
			continue
		}
		if last.kind == aText {
			if a.kind != aText || last.e <= a.s || last.e > a.e {
				continue
			}
			if last.e < a.e {
				c.splitAtom(real, k, last.e)
			}
			return k + 1
		}
		if a.kind == last.kind {
			return k + 1
		}
	}
	return min(end, len(real.atoms))
}

func (c *layoutCtx) breakLines(b *Box, pa *para, in inlineIn, pf *para) inlineOut {
	var out inlineOut
	real := pa
	if pf != nil {
		// The first line is broken with the ::first-line styles.
		pa = pf
	}
	st := b.Style
	if pa.blockSt != nil {
		st = pa.blockSt
	}
	strutM := c.metricsFor(st)
	y := in.y
	i := 0
	first := true
	linesCount := 0
	trimmedTop, haveLast := false, false
	var lastBase, lastH float64
	// lastClearY is where the clearance of a br clear on the last line puts
	// what follows, minus infinity when it has none.
	lastClearY := math.Inf(-1)
	var openStack []int
	var initFrag *Fragment
	letterAdj := false
	floats0, afterFl, afterLn := 0, 0, 0
	if in.bfc != nil {
		floats0 = len(in.bfc.floats)
	}
	placeFloat := func(box *Box, fy float64) {
		if in.bfc == nil {
			return
		}
		cbL, cbR := in.x, in.x+in.w
		if box.initialLetter && !st.TextIndentHanging {
			// CSS Inline 3 section 7.8.2: text-indent moves the start of the
			// originating line, the initial letter with it.
			if ind := st.TextIndent.Resolve(in.w); box.Style.Float == FloatRight {
				cbR -= ind
			} else {
				cbL += ind
			}
		}
		if box.initialLetter {
			// An initial letter keeps clear of the letters before it, and its
			// line moves down with it (CSS Inline 3 section 7.9.2).
			// A letter that rises above its margin box (a negative top
			// margin aligns it) must clear with the part that shows.
			above := math.Max(-box.Style.Margin[EdgeTop].Resolve(0), 0)
			for k := range in.bfc.floats {
				if r := &in.bfc.floats[k]; r.initial && r.y1+above > fy {
					y += r.y1 + above - fy
					fy = r.y1 + above
				}
			}
		}
		ff := c.layoutFloat(box, floatIn{bfc: in.bfc, cbL: cbL, cbR: cbR, y: fy, cbW: in.w, dir: in.dir, cbH: in.cbH, cbHDef: in.cbHDef})
		if box.initialLetter {
			initFrag = ff
		}
		out.lines = c.p.fpool.appendKid(out.lines, ff)
	}
	shrink := 0.0
	if st.TextWrapBalance && !st.NoWrap && in.bfc != nil {
		switch {
		case c.clamped == 0 && !b.Style.Clamp:
			shrink = c.balanceShrink(pa, st, in, 0)
		case !c.balOn:
			c.balSeen = true
		case !in.measure:
			// Inside a line-clamp container, balancing applies to the lines
			// the clamp keeps: all of a paragraph the clamp leaves whole, and
			// the lines before the cut of the one it cuts (CSS Overflow 4
			// section 5; CSS Text 4 section 5.2).
			if m, ok := c.balMemo[b]; ok && m.w == in.w {
				shrink = m.shrink
			} else {
				limit := 0
				if b == c.balOwner {
					limit = c.balLines
				}
				shrink = c.balanceShrink(pa, st, in, limit)
				if c.balMemo == nil {
					c.balMemo = map[*Box]balanceMemo{}
				}
				c.balMemo[b] = balanceMemo{in.w, shrink}
			}
		}
	}
	for i < len(pa.atoms) {
		n := len(pa.atoms)
		// Floats and absolutely positioned boxes at the start of a line take
		// effect before the line is filled (CSS 2.2 section 9.5.1 rule 6).
		for i < n && (pa.atoms[i].kind == aFloat || pa.atoms[i].kind == aAbs) {
			it := &pa.items[pa.atoms[i].item]
			if pa.atoms[i].kind == aFloat {
				if !pa.placed[i] {
					placeFloat(it.box, y)
				}
			} else {
				fx := it.box.Style.Position == PositionFixed
				rx, ry := c.relShift(pa, pa.atoms[i].item, in)
				out.abs = append(out.abs, absRec{box: it.box, x: c.emptyLineX(st, in, pa, i) + rx, y: y + ry, fixed: fx, rtl: pa.atoms[i].level&1 == 1, cb: pa.inlineCB(pa.atoms[i].item, fx)})
			}
			i++
		}
		if first && real.initShift > 0 {
			y += real.initShift
		}
		if i >= n || linesCount >= c.lim.MaxLines || c.poll() {
			break
		}
		estH := math.Max(lineHeightOf(st, strutM), 1)
		lineTop := y
		var l, r, lineW, avail, indent float64
		var end int
		var forced bool
		var line lineResult
		retryH := 0.0
		shrinks := 0
		// lineShrink is how much balancing narrowed this line; the block
		// ellipsis still has the full line to fit in.
		lineShrink := 0.0
		var openSave []int
		for {
			openSave = append(openSave[:0], openStack...)
			for attempt := 0; attempt < 256; attempt++ {
				l, r = in.x, in.x+in.w
				if in.bfc != nil {
					l, r = in.bfc.lineEdges(in.x, in.x+in.w, lineTop, lineTop+estH)
				}
				if retryH > 0 && retryH != estH {
					estH = retryH
					if in.bfc != nil {
						l, r = in.bfc.lineEdges(in.x, in.x+in.w, lineTop, lineTop+estH)
					}
				}
				// CSS Text 3 section 7.1: the first line is indented, and with
				// each-line so is the line after a forced break; hanging
				// inverts which lines those are.
				indent = 0
				indented := first || (st.TextIndentEachLine && i > 0 && pa.atoms[i-1].kind == aBreak)
				if indented != st.TextIndentHanging && !(first && initFrag != nil) {
					// The indent of a line that starts with an initial letter is
					// already spent on the letter's position (CSS Inline 3
					// section 7.8.2).
					indent = st.TextIndent.Resolve(in.w)
				}
				if first && st.HangingPunctuation&HangFirst != 0 {
					// An opening bracket or quote at the start hangs in the indent.
					indent -= firstHangWidth(pa, i)
				}
				avail = r - l - indent - cloneStartW(pa, openStack)
				lineShrink = 0
				if shrink > 0 && l == in.x && r == in.x+in.w {
					avail -= shrink
					lineShrink = shrink
				}
				pa.tabOrigin = indent
				end, forced, lineW = c.fillLine(pa, i, avail, openStack)
				if in.bfc != nil && !in.measure && c.placeLineFloats(pa, i, end, lineTop, avail, in, &out) {
					// A float that fits on the line sits at its top and narrows it:
					// fill the line again beside it (CSS 2.2 section 9.5.1).
					continue
				}
				if in.bfc != nil && (l > in.x || r < in.x+in.w) && end > i && lineW > avail+1e-6 {
					// the content does not fit beside the floats: below the next one
					if nb := in.bfc.lineRetry(in.x, in.x+in.w, lineTop, estH, lineW+(r-l-avail)); !math.IsInf(nb, 1) {
						lineTop = nb
						continue
					}
				}
				break
			}
			if end <= i {
				end = i + 1
			}
			if d := c.ell; d != nil && d.box == b && d.ord == linesCount && !d.reached && d.leaf == nil && !d.start && !d.off && !in.measure {
				// This is the last line before the clamp point: it gets the block
				// overflow ellipsis and what follows is dropped.
				if d.text != "" {
					if e2, w2, ok := c.applyBlockEllipsis(b, pa, i, end, avail+lineShrink, openStack, d.text); ok {
						end, forced, lineW = e2, false, w2
					}
				} else {
					end = c.cutAfter(pa, i, end, openStack)
				}
				d.reached = true
			}
			line = c.buildLine(b, pa, i, end, forced, lineTop, l, r, indent, lineW, first, &openStack, in, &out, strutM)
			if in.bfc != nil && !in.measure && line.height > estH+1e-6 && retryH < line.height && (lineHasNoFloats(pa, i, end) || in.bfc.shaped > 0 && lineRepeatable(pa, i, end)) {
				// The line came out taller than the strut: floats that start below
				// its first estimate but within its real height narrow it too, so
				// it is laid out again beside them (CSS 2.2 section 9.5.1: a line
				// box next to a float is shortened for its whole height).
				if l2, r2 := in.bfc.lineEdges(in.x, in.x+in.w, lineTop, lineTop+line.height); l2 != l || r2 != r {
					retryH = line.height
					openStack = append(openStack[:0], openSave...)
					continue
				}
			}
			if in.bfc != nil && !in.measure && in.bfc.shaped > 0 && line.height < estH-1e-6 && shrinks < 3 && lineRepeatable(pa, i, end) {
				// The shape reaches further into a tall band than into the
				// line that came out shorter than the estimate: the line is
				// laid out again against its own height (CSS Shapes 1 section
				// 6.1: a line box is shortened for its whole height).
				if h := math.Max(line.height, 1e-3); h != estH {
					if l2, r2 := in.bfc.lineEdges(in.x, in.x+in.w, lineTop, lineTop+h); l2 != l || r2 != r {
						shrinks++
						retryH = h
						openStack = append(openStack[:0], openSave...)
						continue
					}
				}
			}
			if first && !trimmedTop && in.trim&TextBoxTrimStart != 0 && line.hasContent {
				// CSS Inline 3 section 6.1: the line box starts at the text-box-edge
				// of the block container's own font, so everything moves up by the
				// distance from the line's top to that edge and the line is made
				// again from there.
				trimmedTop = true
				if d, ok := st.TextBoxEdge.over(strutM); ok {
					if amt := line.baseline - d; amt != 0 {
						lineTop -= amt
						// Floats set before the line sit at the line's top, so they
						// move up with it.
						if in.bfc != nil {
							for k := floats0; k < len(in.bfc.floats); k++ {
								in.bfc.floats[k].move(0, -amt)
							}
						}
						for _, lf := range out.lines {
							if lf.Box != nil && lf.Box.Style.Float != FloatNone {
								lf.absY -= amt
							}
						}
						openStack = append(openStack[:0], openSave...)
						continue
					}
				}
			}
			if first && !letterAdj && initFrag != nil && line.lead > 0 && in.bfc != nil {
				// An initial letter aligns with the first line's own box, not
				// with annotations over it (CSS Inline 3 section 5.1): the
				// room they add above the line is room the letter uses, so a
				// letter that rises above the line pushes the text down only
				// by what the annotations do not cover, and one that does not
				// moves down with them.
				letterAdj = true
				// The letter that rises lifts the line by the whole of the room
				// the annotations took, the pixel they reach into the base
				// included (observed in browsers).
				move := math.Min(real.initShift, line.lead+1)
				if d := math.Max(real.initShift, line.lead) - real.initShift; d > 0 {
					initFrag.absY += d
					in.bfc.shiftInitial(d)
				}
				if move > 0 {
					lineTop -= move
					openStack = append(openStack[:0], openSave...)
					continue
				}
			}
			break
		}
		if line.hasContent {
			lastBase, lastH, haveLast = line.baseline, line.height, true
		}
		out.lines = c.p.fpool.appendKid(out.lines, line.frag)
		if line.hasContent {
			if !out.hasBase {
				out.hasBase = true
				out.firstBase = line.baseline + (lineTop - in.y)
			}
			out.lastBase = line.baseline + (lineTop - in.y)
		}
		y = lineTop + line.height
		// What is placed from here on comes after the line.
		afterLn = len(out.lines)
		if in.bfc != nil {
			afterFl = len(in.bfc.floats)
		}
		lastClearY = math.Inf(-1)
		if forced && end > i && end <= len(pa.atoms) && pa.atoms[end-1].kind == aBreak && in.bfc != nil && !in.measure {
			// A br with clear moves what follows below the floats it clears
			// (HTML Standard, Rendering: the clear attribute of br).
			if cl := pa.items[pa.atoms[end-1].item].st.Clear; cl != ClearNone {
				if fy := in.bfc.clearY(cl); !math.IsInf(fy, -1) {
					lastClearY = fy
					if fy > y {
						y = fy
					}
				}
			}
		}
		for _, k := range line.deferred {
			if pa.atoms[k].kind == aFloat {
				placeFloat(pa.items[pa.atoms[k].item].box, y)
			}
		}
		i = end
		first = false
		linesCount++
		if pf != nil && pa == pf {
			// Later lines use the plain styles: carry on from where the first
			// line ended.
			j := c.firstLineResume(real, pf, end)
			if d := c.ell; d != nil && d.reached && d.box == b {
				// The clamp ended the paragraph on its first line: nothing
				// of the plain paragraph follows.
				j = len(real.atoms)
			}
			for k := range pf.placed {
				for jj := range real.atoms {
					if real.atoms[jj].kind == aFloat && real.atoms[jj].item == pf.atoms[k].item {
						if real.placed == nil {
							real.placed = map[int]bool{}
						}
						real.placed[jj] = true
					}
				}
			}
			pa, i = real, j
			st = b.Style
			strutM = c.metricsFor(st)
		}
	}
	if in.trim&TextBoxTrimEnd != 0 && haveLast {
		// CSS Inline 3 section 6.1: the last line box ends at the text-box-edge.
		st := b.Style
		if real.blockSt != nil {
			st = real.blockSt
		}
		if d, ok := st.TextBoxEdge.under(c.metricsFor(st)); ok {
			// Trimming never lifts the end above the clearance of a br clear
			// on the last line, which the floats it clears set.
			moved := y
			y = math.Max(y-(lastH-lastBase-d), lastClearY)
			if moved -= y; moved != 0 {
				// Floats after the last line sit at the end the trim gives.
				if in.bfc != nil {
					for k := afterFl; k < len(in.bfc.floats); k++ {
						in.bfc.floats[k].move(0, -moved)
					}
				}
				for k := afterLn; k < len(out.lines); k++ {
					if lf := out.lines[k]; lf.Box != nil && lf.Box.Style.Float != FloatNone {
						lf.absY -= moved
					}
				}
			}
		}
	}
	out.height = y - in.y
	for k := range real.atoms {
		a := &real.atoms[k]
		if (a.kind == aOpen || a.kind == aClose) && (a.w != 0 || real.edgePieceNonZero(a)) {
			out.edges = true
		}
		if a.kind == aText && !a.allSpace && a.p != nil && a.p.size < 0.01 {
			out.text = true
		}
	}
	return out
}

// fillLine decides which atoms go on the line that starts at atom i, with
// avail inline room. It returns the end index, whether a forced break ended
// the line, and the line's content width (without trailing spaces).
func (c *layoutCtx) fillLine(pa *para, i int, avail float64, openStack []int) (end int, forced bool, width float64) {
	n := len(pa.atoms)
	commitIdx := i
	commitW := 0.0
	pendW := 0.0
	pendTrail := 0.0
	// commitTrail is the hanging part at the end of what is committed. A
	// chunk that only hangs (ideographic spaces after the line's text) adds
	// nothing to the width however many of them follow (CSS Text 3 section
	// 4.1.3).
	commitTrail := 0.0
	k := i
	// Lengths reach layout rounded to three decimals, so a line that exactly
	// fills its box (10ch of a monospace face) may measure a little over.
	fits := func(w float64) bool { return w <= avail+1e-3 }
	need := func() float64 {
		if pendW > 0 && pendTrail >= pendW-1e-9 && commitIdx > i {
			return commitW - commitTrail
		}
		return commitW + pendW - pendTrail
	}
	commit := func() {
		if pendW > 0 && pendTrail >= pendW-1e-9 {
			commitTrail += pendTrail
		} else {
			commitTrail = pendTrail
		}
	}
	lineHas := func() bool { return commitIdx > i }
	// overflowing is where the line ends short of the forced break before k,
	// and its width, when the last chunk before that break does not fit.
	overflowing := func() (end int, width float64, over bool) {
		switch {
		case fits(need()):
			return 0, 0, false
		case lineHas():
			return commitIdx, c.trimmed(pa, i, commitIdx, commitW), true
		case !c.allowOverflowBreak(pa, commitIdx, k):
			return 0, 0, false
		}
		e2 := c.splitChunk(pa, commitIdx, k, avail)
		if e2 == k && len(pa.atoms) == n {
			return 0, 0, false
		}
		return e2, c.trimmed(pa, i, e2, c.widthOf(pa, i, e2)), true
	}
	for k < n {
		a := &pa.atoms[k]
		if a.breakBefore && k > commitIdx {
			// chunk [commitIdx, k) is complete
			if fits(need()) {
				commit()
				commitIdx = k
				commitW += pendW
				pendW, pendTrail = 0, 0
			} else if lineHas() {
				return commitIdx, false, c.trimmed(pa, i, commitIdx, commitW)
			} else if c.allowOverflowBreak(pa, commitIdx, k) {
				e2 := c.splitChunk(pa, commitIdx, k, avail)
				return e2, false, c.trimmed(pa, i, e2, c.widthOf(pa, i, e2))
			} else {
				// unbreakable chunk wider than the line: it overflows
				commitIdx = k
				commitW += pendW
				pendW, pendTrail = 0, 0
				// the line ends after it unless it is followed by nothing
				return commitIdx, false, c.trimmed(pa, i, commitIdx, commitW)
			}
		}
		prevTrail := pendTrail
		tabHang := 0.0
		if a.tabs {
			ww := c.tabbedWidth(pa, a, pa.tabOrigin+commitW+pendW)
			if a.kind == aText && a.e > a.s && (pa.ps[a.e-1] == '\t' || pa.ps[a.e-1] == ' ') {
				if st := pa.items[a.item].st; !st.NoWrap && (st.Collapse == WhiteSpaceCollapsePreserve || st.Collapse == WhiteSpaceCollapsePreserveSpaces) {
					// A preserved tab before a line end hangs like the spaces
					// do (CSS Text 3 section 4.1.3; observed in browsers).
					before := *a
					for before.e > before.s && (pa.ps[before.e-1] == '\t' || pa.ps[before.e-1] == ' ') {
						before.e--
					}
					tabHang = ww - c.tabbedWidth(pa, &before, pa.tabOrigin+commitW+pendW)
					if before.e == before.s && tabHang > 0 {
						// Nothing but white space: it hangs together with what
						// hung before it.
						tabHang += prevTrail
					}
				}
			}
			pendW += ww
		} else {
			pendW += a.w
		}
		if a.kind == aText && pa.items[a.item].wbr {
			// A <wbr> is no content: the spaces before it still hang.
		} else if a.kind == aText && a.e-a.s == 1 && pa.ps[a.s] == '\n' && a.w == 0 {
			// A preserved line feed alone is no content: what hangs before it
			// still does.
		} else if a.kind == aText {
			pendTrail = a.trail
			if a.allSpace {
				// spaces after spaces (or after a word's own trailing space)
				// hang together at the line end
				pendTrail = prevTrail + a.w
			}
			if ls := pa.items[a.item].st.LetterSpacing; ls > 0 && !a.allSpace && a.hang == 0 {
				// The spacing after the last letter of a line is not applied
				// there, so it does not count when the line is fitted (CSS Text
				// 4 section 8.2); the glyph advances keep it.
				o := a.e
				for o > a.s && (pa.ps[o-1] == ' ' || pa.ps[o-1] == '\n') {
					o--
				}
				if o > a.s {
					_, n := utf8.DecodeLastRune(pa.ps[a.s:o])
					if letterSpaced(pa.ps, o-n) {
						pendTrail += ls
					}
				}
			}
			if a.hang > 0 {
				// Preserved spaces at the end of a line hang and never make
				// it overflow (CSS Text 3 section 4.1.3).
				pendTrail = a.hang
				if a.hangIdeo {
					pendTrail += a.trail
				}
				if a.hang >= a.w-1e-9 || a.hangIdeo && pendTrail >= a.w-1e-9 {
					pendTrail += prevTrail
				}
			}
		} else if a.w != 0 || a.kind == aAtomic {
			pendTrail = 0
		}
		if a.kind == aClose && a.w < 0 {
			// A negative end margin pulls what follows closer but does not
			// make room: the box must still fit before the margin applies
			// (observed in browsers), while its width counts the margin.
			pendTrail = a.w
		}
		if tabHang > 0 && tabHang > pendTrail {
			pendTrail = tabHang
		}
		if a.punctW > 0 {
			// A stop or closing mark that ends the line may hang.
			if hw, _ := endHang(pa.atoms, k, pa, k == lastTextAtom(pa.atoms)); hw > 0 {
				pendTrail += hw - a.punctTrim
			}
		}
		k++
		if a.kind == aBreak {
			// The words before a forced break still have to fit: those after
			// the last break opportunity move to the next line.
			if e2, w, over := overflowing(); over {
				return e2, false, w
			}
			return k, true, c.trimmed(pa, i, k, commitW+pendW)
		}
		if a.kind == aText && a.e <= len(pa.ps) && a.e > a.s && pa.ps[a.e-1] == '\n' && pa.brk[a.e]&2 != 0 {
			// The word before a preserved line break still has to fit.
			if e2, w, over := overflowing(); over {
				return e2, false, w
			}
			return k, true, c.trimmed(pa, i, k, commitW+pendW)
		}
	}
	// the last chunk
	if commitIdx < n {
		if fits(need()) || !lineHas() && !c.allowOverflowBreak(pa, commitIdx, n) {
			return n, false, c.trimmed(pa, i, n, commitW+pendW)
		}
		if lineHas() {
			return commitIdx, false, c.trimmed(pa, i, commitIdx, commitW)
		}
		e2 := c.splitChunk(pa, commitIdx, n, avail)
		return e2, false, c.trimmed(pa, i, e2, c.widthOf(pa, i, e2))
	}
	return n, false, c.trimmed(pa, i, n, commitW)
}

// placeLineFloats places the floats among atoms [i, end) that fit on the
// line beside the content before them, at the line top. It reports whether
// it placed any, in which case the line must be filled again.
func (c *layoutCtx) placeLineFloats(pa *para, i, end int, lineTop, avail float64, in inlineIn, out *inlineOut) bool {
	placed := false
	for k := i; k < end && k < len(pa.atoms); k++ {
		if pa.atoms[k].kind != aFloat || pa.placed[k] {
			continue
		}
		fb := pa.items[pa.atoms[k].item].box
		fe := resolveEdges(fb.Style, in.w)
		before := c.widthOf(pa, i, k)
		room := avail
		if before <= 1e-6 {
			// Nothing precedes the float on the line, so the indent has
			// nothing to sit beside it (CSS Text 3 section 7.1).
			room += pa.tabOrigin
		}
		if before+floatMarginW(fb, fe, c, in) > room+1e-6 {
			// A later float may not sit higher than one that is pushed down
			// (CSS 2.2 section 9.5.1 rule 5).
			break
		}
		if pa.placed == nil {
			pa.placed = map[int]bool{}
		}
		pa.placed[k] = true
		ff := c.layoutFloat(fb, floatIn{bfc: in.bfc, cbL: in.x, cbR: in.x + in.w, y: lineTop, cbW: in.w, dir: in.dir, cbH: in.cbH, cbHDef: in.cbHDef, lineTop: lineTop})
		out.lines = c.p.fpool.appendKid(out.lines, ff)
		placed = true
	}
	return placed
}

func (c *layoutCtx) widthOf(pa *para, a, b int) float64 {
	w := 0.0
	for k := a; k < b; k++ {
		w += pa.atoms[k].w
	}
	return w
}

// trimmed returns the width of atoms [a,b) without trailing collapsible
// spaces (they hang past the line end).
func (c *layoutCtx) trimmed(pa *para, a, b int, w float64) float64 {
	for k := b - 1; k >= a; k-- {
		at := &pa.atoms[k]
		switch at.kind {
		case aText:
			if pa.items[at.item].wbr || at.ell {
				continue
			}
			if at.allSpace {
				w -= at.w
				continue
			}
			if at.hang > 0 {
				// Spaces that hang are no part of the line's width.
				if at.hangIdeo && at.hang+at.trail >= at.w-1e-6 {
					w -= at.w
					continue
				}
				if at.hang >= at.w-1e-6 {
					w -= at.hang
					continue
				}
				return w - at.trail - at.hang
			}
			return w - at.trail
		case aClose:
			continue
		case aOpen:
			if at.w != 0 {
				return w
			}
			continue
		case aFloat, aAbs:
			continue
		case aBreak:
			continue
		default:
			return w
		}
	}
	return w
}

func (c *layoutCtx) allowOverflowBreak(pa *para, a, b int) bool {
	for k := a; k < b; k++ {
		at := &pa.atoms[k]
		if at.kind == aText {
			st := pa.items[at.item].st
			if st.NoWrap {
				// CSS Text 3 section 5.5: overflow-wrap needs a wrapping
				// white-space.
				continue
			}
			if st.OverflowWrap != OverflowWrapNormal || st.WordBreak == WordBreakBreakWord || keepsIdeographs(st.WordBreak) {
				// With overflow-wrap: normal, keep-all gives way to normal word
				// breaking when a line has no other break (CSS Text 3 section
				// 5.2); cutAllowed limits where.
				return true
			}
		}
	}
	return false
}

// cutAllowed reports whether an over-long chunk may be split at paragraph
// offset off. Under keep-all with overflow-wrap: normal only the boundaries
// between ideographic letters open, the ones word-break: normal has.
func cutAllowed(pa *para, at *atom, off int) bool {
	st := pa.items[at.item].st
	if st.OverflowWrap != OverflowWrapNormal || !keepsIdeographs(st.WordBreak) || off <= 0 || off >= len(pa.ps) {
		return true
	}
	prev, _ := utf8.DecodeLastRune(pa.ps[:off])
	next, _ := utf8.DecodeRune(pa.ps[off:])
	return (isIdeographicLetter(prev) || isCJ(prev)) && (isIdeographicLetter(next) || isCJ(next))
}

// splitChunk breaks an over-long unbreakable chunk at the last cluster that
// fits avail and returns the new end atom index; the atoms are split in
// place (CSS Text 3 section 5.5, overflow-wrap).
func (c *layoutCtx) splitChunk(pa *para, a, b int, avail float64) int {
	w := 0.0
	for k := a; k < b; k++ {
		at := &pa.atoms[k]
		if w+at.w <= avail+1e-6 {
			w += at.w
			continue
		}
		if at.kind == aText && k > a && onlySpaces(pa.ps[at.s:at.e]) && c.inMarker(pa.items[at.item].box, nil) {
			// Preserved spaces at the end of a line hang past its edge.
			continue
		}
		if at.kind == aText {
			p := at.p
			x0 := p.xAt(at.s)
			cut := -1
			for _, ct := range p.cuts {
				off := int(ct.off)
				if off <= at.s || off >= at.e || pa.ps[off] == ' ' && c.inMarker(pa.items[at.item].box, nil) || !cutAllowed(pa, at, off) {
					// A space stays with the character before it and hangs.
					continue
				}
				if w+(ct.x-x0) <= avail+1e-6 {
					cut = off
				} else {
					break
				}
			}
			if cut < 0 && k == a {
				// Not even the first cluster fits: it still takes a line of its
				// own, so the text cannot stay in one piece (CSS Text 3
				// section 5.5: a line holds at least one character unit).
				for _, ct := range p.cuts {
					if off := int(ct.off); off > at.s && off < at.e && pa.ps[off] != ' ' && cutAllowed(pa, at, off) {
						cut = off
						break
					}
				}
			}
			if cut > 0 {
				c.splitAtom(pa, k, cut)
				return k + 1
			}
		}
		if k == a {
			// The spaces that follow hang at the end of this line.
			j := a + 1
			for j < b && pa.atoms[j].kind == aText && c.inMarker(pa.items[pa.atoms[j].item].box, nil) && onlySpaces(pa.ps[pa.atoms[j].s:pa.atoms[j].e]) {
				j++
			}
			return j
		}
		return k
	}
	return b
}

// splitAtom splits text atom k at paragraph offset off.
func (c *layoutCtx) splitAtom(pa *para, k, off int) {
	at := pa.atoms[k]
	p := at.p
	x0, xo, x1 := p.xAt(at.s), p.xAt(off), p.xAt(at.e)
	left := at
	left.e = off
	left.w = xo - x0
	right := at
	right.s = off
	right.w = x1 - xo
	right.breakBefore = true
	it := &pa.items[at.item]
	// trailInfo counts spaces afresh for each half.
	left.spaces, left.nbsp, right.spaces, right.nbsp = 0, 0, 0, 0
	c.trailInfo(pa, it, &left)
	c.trailInfo(pa, it, &right)
	left.trail = 0
	pa.atoms = append(pa.atoms, atom{})
	copy(pa.atoms[k+2:], pa.atoms[k+1:])
	pa.atoms[k] = left
	pa.atoms[k+1] = right
}

type lineResult struct {
	frag       *Fragment
	height     float64
	baseline   float64 // from the line top
	hasContent bool
	deferred   []int // float atom indexes to place after the line
	// lead is how far ruby annotations over the line's boxes push the
	// strut's top below the line's top.
	lead float64
}

// tabbedWidth returns the width of a text atom that holds tab characters
// when it starts x px into the line: each tab advances to the next multiple
// of the tab size (CSS Text 3 section 4.2, tab-size). A tab size given as a
// number counts the advance of a space plus letter and word spacing.
func (c *layoutCtx) tabbedWidth(pa *para, a *atom, x float64) float64 {
	st := pa.items[a.item].st
	stop := st.TabSize
	if !st.TabSizeIsLength {
		m := c.metricsFor(st)
		sp := m.spaceAdvance
		if w, ok := c.fonts.resolve(st).spaceAdvanceOf(st.FontSize); ok {
			sp = w
		}
		stop = float64(st.TabSize * (sp + st.LetterSpacing + st.WordSpacing))
	}
	cur := x
	prev := a.s
	p := a.p
	for o := a.s; o < a.e; o++ {
		if pa.ps[o] != '\t' {
			continue
		}
		cur += p.xAt(o) - p.xAt(prev)
		if stop > 0 {
			next := float64((math.Floor(cur/stop+1e-9) + 1) * stop)
			// A tab that would be only a sliver ends at the stop after the
			// next. CSS Text 3 section 4.2 puts the limit at half a ch; a
			// tab that comes out within a 64th of a pixel of it is not bumped,
			// since browsers lay out in units of that size (observed: one
			// space wide beside a 8.9px ch stays).
			if next-cur < float64(0.5*c.metricsFor(st).zeroAdvance)-1.0/64 {
				next += stop
			}
			cur = next
		}
		prev = o + 1
	}
	cur += p.xAt(a.e) - p.xAt(prev)
	return cur - x
}

// isBidiControl reports whether ps holds a bidi formatting character (U+202A
// to U+202E, U+2066 to U+2069) at o.
func isBidiControl(ps []byte, o int) bool {
	if o+2 >= len(ps) || ps[o] != 0xE2 {
		return false
	}
	return ps[o+1] == 0x80 && ps[o+2] >= 0xAA && ps[o+2] <= 0xAE || ps[o+1] == 0x81 && ps[o+2] >= 0xA6 && ps[o+2] <= 0xA9
}

// carryBreaksPastControls moves a break opportunity that falls inside a run
// of bidi controls to the end of the run: the controls come from inline box
// edges, which belong with the content after them, so the opportunity is
// before that content.
func carryBreaksPastControls(ps []byte, brk []uint8) {
	for o := 0; o < len(ps); {
		if !isBidiControl(ps, o) {
			o++
			continue
		}
		start, any := o, false
		for o < len(ps) && isBidiControl(ps, o) {
			if brk[o]&1 != 0 {
				any = true
			}
			o += 3
		}
		if any && o < len(brk) {
			brk[o] |= 1
		}
		_ = start
	}
}

// emptyLineX is the inline position a box taken out of the flow at the start
// of a line has when nothing else is on the line: where an empty line's
// alignment puts it. When content follows on the line it starts at the
// line's start edge.
func (c *layoutCtx) emptyLineX(st *Style, in inlineIn, pa *para, i int) float64 {
	for _, a := range pa.atoms[i:] {
		if a.kind != aAbs && a.kind != aFloat {
			return in.x
		}
	}
	return emptyLineAlignX(st, pa.dir == DirectionRTL, in.x, in.w)
}

// emptyLineAlignX is the position text-align gives an empty line spanning
// [x, x+w].
func emptyLineAlignX(st *Style, rtl bool, x, w float64) float64 {
	al := st.TextAlign
	switch al {
	case TextAlignStart, TextAlignJustify, TextAlignJustifyAll, TextAlignMatchParent, TextAlignAuto:
		if rtl {
			al = TextAlignRight
		} else {
			al = TextAlignLeft
		}
	case TextAlignEnd:
		if rtl {
			al = TextAlignLeft
		} else {
			al = TextAlignRight
		}
	}
	switch al {
	case TextAlignCenter:
		return x + float64(w/2)
	case TextAlignRight:
		return x + w
	}
	return x
}

// breakAllKeeps reports whether word-break: break-all leaves the position o
// unbroken. The keyword adds opportunities between letters, but the break
// rules for spaces, closing punctuation and glue still hold (CSS Text 3
// section 5.2, UAX #14 rules LB7, LB8, LB11 to LB13).
func breakAllKeeps(ps []byte, o int) bool {
	next, _ := utf8.DecodeRune(ps[o:])
	prev, _ := utf8.DecodeLastRune(ps[:o])
	switch next {
	case ' ', '\t', '\n', '\u00a0', '\u3000', '\u200b', '\u2060', '\ufeff', '\u200d', '\u200c',
		')', ']', '}', '!', '?', ',', '.', ':', ';', '/', '-', '\u2010', '\u2013', '\u3001', '\u3002', '\uff09', '\u300d':
		return true
	}
	switch prev {
	case '(', '[', '{', '\u00a0', '\u2060', '\u200d', '\ufeff', '\u3008', '\u300c', '\uff08',
		'$', '\\', '+', '\u00a3', '\u00a5', '\u00b1', '\u20ac': // prefixes keep what follows them (LB24, LB23a)
		return true
	}
	return false
}

// emptyRubyBox reports whether ch is a ruby container with nothing to show: no
// content, or only out-of-flow boxes and inline boxes that hold nothing
// themselves. It takes part in the line as an inline box, so an empty line
// stays empty and the boxes in it have it for their containing block (CSS
// Inline 3 section 3, empty inline boxes; observed in browsers).
func emptyRubyBox(ch *Box) bool {
	if ch.Kind != BoxBlock || !ch.Atomic || ch.OutOfFlow || ch.Style.Display != DisplayRuby {
		return false
	}
	budget := 64
	var inert func(kids []*Box, depth int) bool
	inert = func(kids []*Box, depth int) bool {
		for _, k := range kids {
			budget--
			if budget < 0 || depth > 8 {
				return false
			}
			switch {
			case k.OutOfFlow:
			case k.Kind == BoxText && isBlankText(k.Text) && k.Style.Collapse == WhiteSpaceCollapseCollapse:
			case k.Kind == BoxInline:
				if !inert(k.Children, depth+1) {
					return false
				}
			default:
				return false
			}
		}
		return true
	}
	return inert(ch.Children, 0)
}

// cloneStartW is the room a wrapped line reserves for the start edges that
// boxes with box-decoration-break: clone repeat on it. The end edges are not
// reserved: browsers break lines as if only the start edges repeated, and the
// end edges may overflow (observed in browsers).
func cloneStartW(pa *para, openStack []int) float64 {
	w := 0.0
	for _, idx := range openStack {
		if it := &pa.items[idx]; it.st != nil && it.st.BoxDecorationClone {
			w += it.startW
		}
	}
	return w
}

// cloneEdges returns the atoms of a line with the edges of boxes that
// box-decoration-break: clone repeats: a start edge for every cloned box
// already open when the line begins, and an end edge for every cloned box
// still open when it ends (CSS Fragmentation 3 section 5.3). pre and post
// count the added atoms. Lines without such boxes come back unchanged.
func cloneEdges(pa *para, orig []atom, openStack []int) (A []atom, pre, post int) {
	any := false
	for _, idx := range openStack {
		if it := &pa.items[idx]; it.st != nil && it.st.BoxDecorationClone {
			any = true
			break
		}
	}
	if !any {
		for k := range orig {
			if orig[k].kind == aOpen {
				if it := &pa.items[orig[k].item]; it.st != nil && it.st.BoxDecorationClone {
					any = true
					break
				}
			}
		}
	}
	if !any {
		return orig, 0, 0
	}
	stack := append([]int(nil), openStack...)
	for _, idx := range openStack {
		if it := &pa.items[idx]; it.st != nil && it.st.BoxDecorationClone {
			A = append(A, atom{kind: aOpen, item: idx, w: it.startW, synth: true})
			pre++
		}
	}
	A = append(A, orig...)
	for k := range orig {
		switch orig[k].kind {
		case aOpen:
			stack = append(stack, orig[k].item)
		case aClose:
			if n := len(stack); n > 0 {
				stack = stack[:n-1]
			}
		}
	}
	for j := len(stack) - 1; j >= 0; j-- {
		idx := stack[j]
		it := &pa.items[idx]
		if it.st == nil || !it.st.BoxDecorationClone {
			continue
		}
		ci := pa.closeItem(idx)
		if ci < 0 {
			continue
		}
		A = append(A, atom{kind: aClose, item: ci, w: pa.items[ci].endW, synth: true})
		post++
	}
	return A, pre, post
}

// closeItem finds the close item that ends the inline box opened by item
// idx, or -1.
func (pa *para) closeItem(idx int) int {
	if pa.closeOf == nil {
		pa.closeOf = map[int]int{}
		var open []int
		for k := range pa.items {
			switch pa.items[k].kind {
			case itOpen:
				open = append(open, k)
			case itClose:
				if n := len(open); n > 0 {
					pa.closeOf[open[n-1]] = k
					open = open[:n-1]
				}
			}
		}
	}
	if ci, ok := pa.closeOf[idx]; ok {
		return ci
	}
	return -1
}

// lineRepeatable reports whether laying the atoms [i, end) out again has no
// side effect: they hold no absolutely positioned box and every float in them
// is already placed, which a repeat skips.
func lineRepeatable(pa *para, i, end int) bool {
	for k := i; k < end && k < len(pa.atoms); k++ {
		switch pa.atoms[k].kind {
		case aAbs:
			return false
		case aFloat:
			if !pa.placed[k] {
				return false
			}
		}
	}
	return true
}

// lineHasNoFloats reports whether the atoms [i, end) hold no float or
// absolutely positioned box, so laying the line out again has no side effect.
func lineHasNoFloats(pa *para, i, end int) bool {
	for k := i; k < end && k < len(pa.atoms); k++ {
		if kd := pa.atoms[k].kind; kd == aFloat || kd == aAbs {
			return false
		}
	}
	return true
}

// rubyOverhang lets the annotations of a ruby that are wider than their bases
// overhang the text beside the ruby: on each side by at most half the
// annotation's font size, at most half the width of the adjacent text (the
// text box next to the ruby, empty at a line's edge), and at most half the
// excess of the annotation over its base (CSS Ruby 1 section 4.3; the limits
// observed in browsers). The ruby's box shrinks by what overhangs and its
// columns move left by the overhang at the start.
func (c *layoutCtx) rubyOverhang(pa *para) {
	for k := range pa.atoms {
		a := &pa.atoms[k]
		if a.kind != aAtomic {
			continue
		}
		it := &pa.items[a.item]
		if it.box == nil || it.box.Style.Display != DisplayRuby || it.box.Style.WritingMode.Vertical() || it.box.Style.RubyBetween || it.afrag == nil || it.ovDone {
			continue
		}
		f := it.afrag
		first, last := rubyEndColumns(f)
		if first == nil {
			continue
		}
		none := it.box.Style.RubyOverhangNone
		spaces := it.box.Style.RubyOverhangSpaces
		side := func(col *Fragment, dir int) float64 {
			rtW, baseW, fs := rubyColumnWidths(col)
			if spaces {
				if rtW <= baseW || baseW <= 1e-6 {
					return 0
				}
				return math.Min((rtW-baseW)/2, c.overhangSpace(pa, k, dir))
			}
			if rtW <= baseW || baseW <= 1e-6 || fs <= 0 {
				return 0
			}
			room := math.Min(fs/2, (rtW-baseW)/2)
			nb := 0.0
			for j := k + dir; j >= 0 && j < len(pa.atoms); j += dir {
				b := &pa.atoms[j]
				if b.kind == aOpen || b.kind == aClose {
					continue
				}
				if b.kind != aText {
					break
				}
				if none {
					if dir < 0 {
						nb = 2 * b.trail
					} else if b.s < len(pa.ps) && pa.ps[b.s] == ' ' {
						nb = 2 * c.metricsFor(pa.items[b.item].st).spaceAdvance
					}
					break
				}
				for m := j; m >= 0 && m < len(pa.atoms) && pa.atoms[m].kind == aText && pa.atoms[m].item == b.item; m += dir {
					nb += pa.atoms[m].w
				}
				break
			}
			return math.Min(room, nb/2)
		}
		l, r := side(first, -1), side(last, 1)
		if l+r <= 0 {
			continue
		}
		it.ovDone = true
		it.ovCut = l + r
		f.W -= l + r
		it.aw -= l + r
		a.w -= l + r
		for _, ln := range f.Children {
			ln.X -= l
		}
	}
}

// rubyEndColumns returns the first and last column of a ruby container's
// fragment, nil when it has none.
func rubyEndColumns(f *Fragment) (first, last *Fragment) {
	for _, ln := range f.Children {
		for _, g := range ln.Children {
			if g.Box != nil && g.Box.rubyCol {
				if first == nil {
					first = g
				}
				last = g
			}
		}
	}
	return
}

// rubyColumnWidths returns the widest annotation's text width, the base's
// text width and the annotation's font size for a ruby column.
func rubyColumnWidths(col *Fragment) (rtW, baseW, fs float64) {
	text := func(b *Fragment) float64 {
		w := 0.0
		for _, ln := range b.Children {
			w = math.Max(w, ln.contW)
		}
		return w
	}
	for _, g := range col.Children {
		if g.Box == nil {
			continue
		}
		if g.Box.Style.Display == DisplayRubyText {
			if w := text(g); w > rtW {
				rtW, fs = w, g.Box.Style.FontSize
			}
		} else if w := text(g); w > baseW {
			baseW = w
		}
	}
	return
}

// glueAroundAtomic reports the characters of the line breaking classes GL,
// WJ and ZWJ, other than U+00A0, that keep an atomic inline beside them.
func glueAroundAtomic(r rune) bool {
	switch r {
	case 0x034F, 0x0F08, 0x0F0C, 0x0F12, 0x0FD9, 0x0FDA, 0x180E, 0x2007, 0x2011, 0x202F, 0x2060, 0xFEFF, 0x200D:
		return true
	}
	return r >= 0x035C && r <= 0x0362
}

// neighbourAtomic returns the index of the nearest content item (an atomic
// inline or non-empty text) before (dir -1) or after (dir 1) item i, with
// only box edges between them, or -1 when nothing else comes first.
func neighbourAtomic(pa *para, i, dir int) int {
	for j := i + dir; j >= 0 && j < len(pa.items); j += dir {
		switch pa.items[j].kind {
		case itOpen, itClose:
			continue
		case itAtomic:
			return j
		case itText:
			if pa.items[j].e > pa.items[j].s {
				return j
			}
			continue
		}
		return -1
	}
	return -1
}

// commonNoWrap reports whether the nearest common ancestor of items i and j
// does not wrap (block is the paragraph's own box, the ancestor of items at
// the top).
func (pa *para) commonNoWrap(block *Box, i, j int) bool {
	depth := func(k int) int {
		n := 0
		for p := pa.items[k].parent; p >= 0 && n < 1<<16; p = pa.items[p].parent {
			n++
		}
		return n
	}
	a, b := pa.items[i].parent, pa.items[j].parent
	da, db := depth(i), depth(j)
	for da > db {
		a, da = pa.items[a].parent, da-1
	}
	for db > da {
		b, db = pa.items[b].parent, db-1
	}
	for a != b && a >= 0 && b >= 0 {
		a, b = pa.items[a].parent, pa.items[b].parent
	}
	if a < 0 || a != b {
		return block.Style.NoWrap
	}
	return pa.items[a].st.NoWrap
}

// overhangSpace measures the spaces beside atom k on the side dir (-1 before,
// 1 after) that an annotation may overhang with ruby-overhang: spaces (CSS
// Ruby 1 section 4.3): space characters whole, then half of the advance of a
// fullwidth bracket on the side facing the ruby that is empty, or a quarter of
// a fullwidth middle dot, where the run of spaces ends.
func (c *layoutCtx) overhangSpace(pa *para, k, dir int) float64 {
	total := 0.0
	for j := k + dir; j >= 0 && j < len(pa.atoms); j += dir {
		b := &pa.atoms[j]
		if b.kind == aOpen || b.kind == aClose {
			continue
		}
		if b.kind != aText {
			return total
		}
		st := pa.items[b.item].st
		fs := st.FontSize
		spaceW := c.metricsFor(st).spaceAdvance
		text := pa.ps[b.s:b.e]
		for len(text) > 0 {
			var r rune
			var n int
			if dir < 0 {
				r, n = utf8.DecodeLastRune(text)
				text = text[:len(text)-n]
			} else {
				r, n = utf8.DecodeRune(text)
				text = text[n:]
			}
			switch {
			case r == ' ':
				if st.Collapse != WhiteSpaceCollapsePreserve && st.Collapse != WhiteSpaceCollapseBreakSpaces {
					return total
				}
				total += spaceW
			case r == 0xA0:
				total += spaceW
			case r == 0x3000 || r == 0x2003:
				total += fs
			case r == 0x2002:
				total += float64(fs / 2)
			case unicode.Is(unicode.Zs, r):
				total += spaceW
			case r == 0x30FB:
				return total + float64(fs/4)
			case fullwidthBracket(r, dir < 0):
				return total + float64(fs/2)
			default:
				return total
			}
		}
	}
	return total
}

// fullwidthBracket reports whether r is a fullwidth closing bracket (when
// closing is set) or opening bracket, whose empty half faces the ruby.
func fullwidthBracket(r rune, closing bool) bool {
	if !(r >= 0x3000 && r <= 0x30FF || r >= 0xFF00 && r <= 0xFFEF) {
		return false
	}
	if closing {
		return unicode.Is(unicode.Pe, r)
	}
	return unicode.Is(unicode.Ps, r)
}

// noBreakBefore reports whether no line break may come before r: closing
// brackets and quotes, and the punctuation that ends a clause (UAX #14 rule
// LB13: classes CL, CP, EX, IS and SY).
func noBreakBefore(r rune) bool {
	switch r {
	case ',', '.', ':', ';', '!', '?', '/', 0x3001, 0x3002, 0xFF0C, 0xFF0E, 0xFF01, 0xFF1F, 0xFF1A, 0xFF1B:
		return true
	}
	return unicode.Is(unicode.Pe, r)
}

// holdsText reports whether any text box lies inside b; the walk is bounded.
func holdsText(b *Box) bool {
	stack := []*Box{b}
	for n := 0; len(stack) > 0 && n < 256; n++ {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range cur.Children {
			if ch.Kind == BoxText {
				return true
			}
			stack = append(stack, ch)
		}
	}
	return len(stack) > 0
}
