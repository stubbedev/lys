package onerender

import "recursiveai.org/go/onefont"

// combineActive reports whether text-combine-upright applies to text of the
// style: it only has an effect in a vertical writing mode (CSS Writing Modes 4
// section 9.1).
func combineActive(st *Style) bool {
	return st.TextCombine != TextCombineUprightNone && st.WritingMode.Vertical()
}

// combineLimit returns the longest run of digits a digits value combines, or
// 0 for all.
func combineLimit(v TextCombineUpright) int {
	switch v {
	case TextCombineUprightDigits2:
		return 2
	case TextCombineUprightDigits3:
		return 3
	case TextCombineUprightDigits4:
		return 4
	}
	return 0
}

// combineCell is a stretch of the paragraph that is set either as one
// upright cell of one em (combined) or as ordinary text.
type combineCell struct {
	s, e     int
	combined bool
	// trimmed marks the white space at the ends of an all cell: it is set
	// with no advance, as at the ends of a line.
	trimmed bool
}

// continuesRun reports whether the text item next to the stretch [s, e) of the
// paragraph, on the given side, has the same text-combine-upright value and so
// forms one sequence with it that a box boundary only interrupts: such a
// sequence is not combined at all (section 9.1.1). For digits, the character
// across the boundary also has to be a digit.
func (ts *textState) continuesRun(ps []byte, pos int, before bool, st *Style) bool {
	pa := ts.para
	if pa == nil {
		return false
	}
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || it.e == it.s {
			continue
		}
		if before && it.e == pos || !before && it.s == pos {
			if it.st.TextCombine != st.TextCombine || !it.st.WritingMode.Vertical() {
				return false
			}
			if combineLimit(st.TextCombine) == 0 {
				return true
			}
			if before {
				return pos > 0 && isASCIIDigit(ps[pos-1])
			}
			return pos < len(ps) && isASCIIDigit(ps[pos])
		}
	}
	return false
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

// combineCells splits the text item [s, e) into the stretches that
// text-combine-upright sets as one cell each and the text between them: with
// all, the whole text apart from white space at its ends; with digits, each
// maximal run of ASCII digits that is not longer than the limit (section 9.1).
// An item that continues a sequence begun or ended in a neighbouring item with
// the same value is left alone (section 9.1.1).
func (ts *textState) combineCells(ps []byte, s, e int, st *Style) []combineCell {
	limit := combineLimit(st.TextCombine)
	var out []combineCell
	add := func(a, b int, comb bool) {
		if a < b {
			out = append(out, combineCell{s: a, e: b, combined: comb})
		}
	}
	if limit == 0 {
		a, b := s, e
		// Only white space that collapses is trimmed; preserved spaces are
		// part of the cell (CSS Text 3 section 4.1.1).
		if st.Collapse == WhiteSpaceCollapseCollapse || st.Collapse == WhiteSpaceCollapsePreserveBreaks {
			for a < b && ps[a] == ' ' {
				a++
			}
			for b > a && ps[b-1] == ' ' {
				b--
			}
		}
		if a == b && s < e && !ts.continuesRun(ps, s, true, st) && !ts.continuesRun(ps, e, false, st) {
			// Collapsible white space alone still makes the one-em cell: the
			// box is there whatever its text collapses to (observed in browsers).
			return append(out, combineCell{s: s, e: e, combined: true})
		}
		if a == b || a == s && ts.continuesRun(ps, s, true, st) || b == e && ts.continuesRun(ps, e, false, st) {
			return append(out, combineCell{s: s, e: e})
		}
		if s < a {
			out = append(out, combineCell{s: s, e: a, trimmed: true})
		}
		add(a, b, true)
		if b < e {
			out = append(out, combineCell{s: b, e: e, trimmed: true})
		}
		return out
	}
	pos := s
	for i := s; i < e; {
		if !isASCIIDigit(ps[i]) {
			i++
			continue
		}
		j := i
		for j < e && isASCIIDigit(ps[j]) {
			j++
		}
		ok := j-i <= limit
		if ok && i == s && ts.continuesRun(ps, s, true, st) || ok && j == e && ts.continuesRun(ps, e, false, st) {
			ok = false
		}
		if ok {
			add(pos, i, false)
			add(i, j, true)
			pos = j
		}
		i = j
	}
	add(pos, e, false)
	if len(out) == 0 {
		out = append(out, combineCell{s: s, e: e})
	}
	return out
}

// shapeCombined shapes the text of ps[s:e] as one upright cell of one em: the
// glyphs are set horizontally with the element's font settings, without
// letter or word spacing, and compressed to fit when they are wider than the
// em or centred in it when they are narrower (section 9.1.2 and 9.1.3). The
// pieces carry the compression so the painter can draw the glyphs squeezed.
func (c *layoutCtx) shapeCombined(out []*piece, chain *fontChain, ps []byte, s, e int, st *Style, lv onefont.BidiLevel, feats []onefont.Feature, size float64) []*piece {
	plain := *st
	plain.LetterSpacing, plain.WordSpacing = 0, 0
	n0 := len(out)
	out = c.shapeSpan(out, chain, ps, s, e, c.p.fpool.str(ps[s:e]), nil, size, feats, &plain, lv)
	w := 0.0
	for _, p := range out[n0:] {
		for _, a := range p.adv {
			w += a
		}
	}
	if w <= 0 || len(out) == n0 {
		return out
	}
	scale := 1.0
	if w > size {
		scale = size / w
	}
	pad := 0.0
	if w < size {
		pad = size - w
	}
	for k, p := range out[n0:] {
		for i := range p.adv {
			p.adv[i] *= scale
		}
		if pad > 0 {
			// Centred: half the spare room before the glyphs and half after.
			if p.offX == nil {
				p.offX, p.offY = make([]float64, len(p.adv)), make([]float64, len(p.adv))
			}
			for i := range p.offX {
				p.offX[i] += float64(pad / 2)
			}
			if k == len(out)-n0-1 && len(p.adv) > 0 {
				p.adv[len(p.adv)-1] += pad
			}
		}
		p.tcy = scale
		buildCuts(p)
	}
	return out
}

// noBreaksInCombined removes the line break opportunities inside a combined
// cell: it is set as a single upright character, so a space within it does not
// let the line end there (CSS Writing Modes 4 section 9.1).
func (c *layoutCtx) noBreaksInCombined(pa *para) {
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || it.st == nil || !combineActive(it.st) {
			continue
		}
		c.ts.para = pa
		cells := c.ts.combineCells(pa.ps, it.s, it.e, it.st)
		c.ts.para = nil
		for _, cell := range cells {
			if !cell.combined {
				continue
			}
			for o := cell.s + 1; o < cell.e && o < len(pa.brk); o++ {
				pa.brk[o] &^= 3
			}
		}
	}
}

// inCombinedCell reports whether the atom lies inside a cell that
// text-combine-upright sets as one character.
func (c *layoutCtx) inCombinedCell(pa *para, it *item, a *atom) bool {
	return c.combinedCellHolds(pa, it, a.s, a.e)
}

// combinedCellHolds reports whether [s, e) of the item's text lies inside one
// cell that text-combine-upright sets as one character.
func (c *layoutCtx) combinedCellHolds(pa *para, it *item, s, e int) bool {
	if it.st == nil || !combineActive(it.st) {
		return false
	}
	c.ts.para = pa
	cells := c.ts.combineCells(pa.ps, it.s, it.e, it.st)
	c.ts.para = nil
	for _, cell := range cells {
		if cell.combined && cell.s <= s && e <= cell.e {
			return true
		}
	}
	return false
}
