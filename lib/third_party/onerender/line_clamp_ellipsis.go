package onerender

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// ellDirective asks the inline layout of one block to end one of its lines
// with the block overflow ellipsis of a line-clamp container (CSS Overflow 4
// section 4.2). The container lays out once to find its clamp point, then
// again with the directive set.
type ellDirective struct {
	cont *Box   // the line-clamp container
	box  *Box   // the block whose line gets the ellipsis
	ord  int    // the line's place among the block's lines
	text string // the ellipsis
	// leaf is the block-level box after which the container is cut when the
	// point follows no line, and start says it is cut before anything. off
	// asks for no cut at all from the second pass. reached is set once the
	// layout has gone past the clamp point.
	leaf    *Box
	start   bool
	off     bool
	reached bool
}

// ellipsisAtoms shapes the block overflow ellipsis as an unbreakable text atom
// at the end of the paragraph and returns it with its width. The ellipsis is
// an anonymous inline with line-height 0 that takes the paragraph's
// direction (CSS Overflow 4 section 4.2). The atom lives past the content of
// the paragraph, so a line that wants it moves it next to the content it
// keeps.
func (c *layoutCtx) ellipsisAtoms(b *Box, pa *para, text string) ([]atom, float64) {
	// The ::first-line style does not reach the ellipsis (CSS Overflow 4
	// section 4.2).
	es := *b.Style
	es.LineHeightNormal, es.LineHeight = false, 0
	s := len(pa.ps)
	pa.ps = append(pa.ps, text...)
	e := len(pa.ps)
	level := onefont.BidiLevel(ellipsisLevel(pa))
	// The rune index keeps one entry per byte and a last one for the end.
	n := int32(0)
	if len(pa.runeIdx) > 0 {
		n = pa.runeIdx[len(pa.runeIdx)-1]
		pa.runeIdx = pa.runeIdx[:len(pa.runeIdx)-1]
	}
	for o := s; o < e; {
		_, w := utf8.DecodeRune(pa.ps[o:])
		for k := 0; k < w; k++ {
			pa.runeIdx = append(pa.runeIdx, n)
		}
		pa.levels = append(pa.levels, level)
		n++
		o += w
	}
	pa.runeIdx = append(pa.runeIdx, n)
	for len(pa.brk) < e+1 {
		pa.brk = append(pa.brk, 0)
	}
	// The ellipsis paints as text of the block that owns the line, so it has
	// that block's node (an anonymous block lends its parent's).
	node := NoNode
	for a := b; a != nil && node == NoNode; a = a.Parent {
		node = a.Node
	}
	tb := &Box{Kind: BoxText, Text: text, Style: &es, Node: node, Parent: b}
	pa.items = append(pa.items, item{kind: itText, box: tb, st: &es, s: s, e: e, parent: -1})
	idx := len(pa.items) - 1
	runeAt := func(o int) int { return int(pa.runeIdx[o]) }
	c.ts.para = pa
	pieces := c.shapePieces(pa.ps, s, e, &es, pa.levels, runeAt, nil)
	c.ts.para = nil
	pa.items[idx].pieces = pieces
	var out []atom
	w := 0.0
	for _, p := range pieces {
		a := atom{kind: aText, item: idx, s: p.s, e: p.e, p: p, level: p.level, w: p.width, ell: true}
		if n := len(p.cuts); n > 0 {
			a.w = p.cuts[n-1].x
		}
		c.trailInfo(pa, &pa.items[idx], &a)
		if es.HangingPunctuation&^HangFirst != 0 {
			trailInfoPunct(pa, &a)
		}
		w += a.w
		out = append(out, a)
	}
	return out, w
}

// applyBlockEllipsis ends the line made of atoms [i, end) with the block
// overflow ellipsis: content is displaced from the end of the line, at the
// last soft wrap opportunity that leaves room for the ellipsis, all of it
// when none does; trailing white space goes;
// inline boxes still open close before the ellipsis, which is a direct child
// of the root inline box. The atoms after the line are dropped, which the
// clamp has hidden anyway. It returns the new end and the width of the line,
// and false when nothing could be shaped.
func (c *layoutCtx) applyBlockEllipsis(b *Box, pa *para, i, end int, avail float64, openStack []int, text string) (int, float64, bool) {
	ells, ellW := c.ellipsisAtoms(b, pa, text)
	if len(ells) == 0 {
		return end, 0, false
	}
	// A forced break ends the line, but the ellipsis stands before it.
	for end > i && pa.atoms[end-1].kind == aBreak {
		end--
	}
	// An ellipsis that is a closing mark hangs under hanging-punctuation, so it
	// takes no room (CSS Text 3 section 8.2).
	hw, _ := endHang(ells, len(ells)-1, pa, true)
	k := c.displaceFor(pa, i, end, avail-ellW+hw)
	// White space at the end of what stays would hang; it is removed.
	for j := k - 1; j >= i; j-- {
		at := &pa.atoms[j]
		it := &pa.items[at.item]
		if at.kind == aText && it.wbr {
			continue
		}
		if at.kind == aText && it.st != nil && it.st.NoWrap && !it.collapsible {
			// Preserved spaces of text that does not wrap do not hang: they
			// stay before the ellipsis (CSS Text 3 section 4.1.3).
			break
		}
		if at.kind == aText {
			if at.allSpace {
				pa.atoms = append(pa.atoms[:j], pa.atoms[j+1:]...)
				k--
				continue
			}
			o := at.e
			for o > at.s && pa.ps[o-1] == ' ' {
				o--
			}
			if o == at.s && at.e > at.s {
				// Preserved spaces that hang at a wrap leave with the rest.
				pa.atoms = append(pa.atoms[:j], pa.atoms[j+1:]...)
				k--
				continue
			}
			if o < at.e && o > at.s {
				c.splitAtom(pa, j, o)
				pa.atoms = append(pa.atoms[:j+1], pa.atoms[j+2:]...)
				l := &pa.atoms[j]
				l.trail, l.hang, l.hangIdeo, l.punctW = 0, 0, false, 0
			}
			break
		}
		if at.kind == aClose || at.kind == aFloat || at.kind == aAbs || at.kind == aOpen && at.w == 0 {
			continue
		}
		break
	}
	stack := append([]int(nil), openStack...)
	for j := i; j < k; j++ {
		switch pa.atoms[j].kind {
		case aOpen:
			stack = append(stack, pa.atoms[j].item)
		case aClose:
			if n := len(stack); n > 0 {
				stack = stack[:n-1]
			}
		}
	}
	level := uint8(ellipsisLevel(pa))
	keep := append([]atom(nil), pa.atoms[:k]...)
	for n := len(stack) - 1; n >= 0; n-- {
		it := pa.items[stack[n]]
		pa.items = append(pa.items, item{kind: itClose, box: it.box, st: it.st, parent: it.parent})
		keep = append(keep, atom{kind: aClose, item: len(pa.items) - 1, level: level, synth: true})
	}
	for _, a := range ells {
		a.level = level
		a.breakBefore = false
		keep = append(keep, a)
	}
	newEnd0 := len(keep)
	// Absolutely positioned boxes after the clamp point keep their static
	// position at the line end; they are not suppressed unless their
	// containing block is.
	keep = survivors(pa, keep, pa.atoms[k:], stack)
	pa.atoms = keep
	newEnd := len(keep)
	return newEnd, c.trimmed(pa, i, newEnd0, c.widthOf(pa, i, newEnd0)), true
}

// displaceFor returns the index of the atom at which the line made of atoms
// [i, end) is cut so that what stays is no wider than room: at the last soft
// wrap opportunity that leaves it so. The opportunities overflow-wrap and
// word-break add are not used, and none exists in text that does not wrap.
func (c *layoutCtx) displaceFor(pa *para, i, end int, room float64) int {
	fits := func(k int) bool { return c.trimmed(pa, i, k, c.widthOf(pa, i, k)) <= room+1e-3 }
	if fits(end) {
		return end
	}
	for k := end - 1; k > i; k-- {
		if pa.atoms[k].breakBefore && fits(k) {
			return k
		}
	}
	// Nothing but the start of the line leaves room: all the content goes. The
	// ellipsis keeps a strut of the container's own font on the line (CSS
	// Overflow 4 section 4.2).
	return i
}

// keepsAbs tells whether an atom after the clamp point stays: an absolutely
// positioned box rests on the block itself or on an inline box still open at
// the point, and is not visually suppressed with the content (CSS Overflow 4
// section 5.3.1).
func keepsAbs(pa *para, a atom, open []int) bool {
	if a.kind != aAbs {
		return false
	}
	cb := pa.inlineCB(a.item, pa.items[a.item].box.Style.Position == PositionFixed)
	if cb == nil {
		return true
	}
	for _, it := range open {
		if pa.items[it].box == cb {
			return true
		}
	}
	return false
}

// cutAfter drops the atoms after the line that ends at end, which a clamp
// point hides. Absolutely positioned boxes that rest on the block itself
// stay, as they are not visually suppressed with the content.
func (c *layoutCtx) cutAfter(pa *para, i, end int, openStack []int) int {
	stack := append([]int(nil), openStack...)
	for j := i; j < end; j++ {
		switch pa.atoms[j].kind {
		case aOpen:
			stack = append(stack, pa.atoms[j].item)
		case aClose:
			if n := len(stack); n > 0 {
				stack = stack[:n-1]
			}
		}
	}
	keep := survivors(pa, pa.atoms[:end:end], pa.atoms[end:], stack)
	pa.atoms = keep
	return len(keep)
}

// ellipsisLevel is the embedding level of the block overflow ellipsis: the
// paragraph's own direction, whatever the first character of the text
// resolved to.
func ellipsisLevel(pa *para) int {
	if pa.dir == DirectionRTL {
		return 1
	}
	return 0
}

// survivors appends to keep the atoms of rest, which a clamp point hides, that
// stay: absolutely positioned boxes (see keepsAbs) and those inside a hidden
// float whose containing block lies outside it. A box that stays is painted
// inside the inline boxes around it that the clamp closed, as their opacity,
// filters and the like still apply, so they reopen around it.
func survivors(pa *para, keep, rest []atom, open []int) []atom {
	add := func(a atom) {
		var chain []int
		for p := pa.items[a.item].parent; p >= 0 && !containsInt(open, p); p = pa.items[p].parent {
			chain = append(chain, p)
		}
		level := uint8(ellipsisLevel(pa))
		for n := len(chain) - 1; n >= 0; n-- {
			keep = append(keep, atom{kind: aOpen, item: chain[n], level: level, synth: true})
		}
		keep = append(keep, a)
		for _, p := range chain {
			it := pa.items[p]
			pa.items = append(pa.items, item{kind: itClose, box: it.box, st: it.st, parent: it.parent})
			keep = append(keep, atom{kind: aClose, item: len(pa.items) - 1, level: level, synth: true})
		}
	}
	for _, a := range rest {
		switch {
		case a.kind == aAbs && keepsAbs(pa, a, open):
			add(a)
		case a.kind == aFloat:
			fl := pa.items[a.item]
			for _, ab := range clampedAbs(fl.box, nil) {
				pa.items = append(pa.items, item{kind: itAbs, box: ab, st: ab.Style, parent: fl.parent})
				na := atom{kind: aAbs, item: len(pa.items) - 1}
				if keepsAbs(pa, na, open) {
					add(na)
				}
			}
		}
	}
	return keep
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
