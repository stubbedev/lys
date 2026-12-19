package onerender

import (
	"math"
	"unicode"
	"unicode/utf8"
)

// firstLetterLen returns the byte length of the first letter of a text: the
// punctuation before the first letter or digit, that character and the
// marks that combine with it and the punctuation right after it (CSS Pseudo-Elements 4 section 3.2). It is
// zero when the text has no such character at its start.
func firstLetterLen(b []byte, lang string) int {
	i, punctEnd := 0, 0
	for i < len(b) {
		r, n := utf8.DecodeRune(b[i:])
		if isFirstLetterPunct(r) {
			i += n
			i += markRun(b[i:])
			punctEnd = i
			continue
		} else if !(i > 0 && isFirstLetterSpace(r)) {
			break
		}
		i += n
	}
	if i >= len(b) {
		// Punctuation with no letter after it in this text is the first
		// letter by itself.
		return punctEnd
	}
	r, n := utf8.DecodeRune(b[i:])
	if isFirstLetterControl(r) {
		// A C0 control is not skipped: it is the letter itself (observed
		// behaviour; the specification leaves it open).
		return i + n + markRun(b[i+n:])
	}
	if unicode.IsSpace(r) || r == utf8.RuneError || r == 0xFFFC || isBidiControlRune(r) {
		return 0
	}
	i += n
	i += letterTail(b[i:])
	if isDigraphStart(lang, r) && i < len(b) {
		// The Dutch "ij" counts as one letter when both halves have the same
		// case (CSS Pseudo-Elements 4 section 3.2, language tailoring).
		if r2, n2 := utf8.DecodeRune(b[i:]); r2 == digraphSecond(r) {
			i += n2
			i += letterTail(b[i:])
		}
	}
	// Punctuation that follows the letter belongs to it too, except opening
	// brackets and dashes, which start what comes next; a space between
	// them stays in only when punctuation follows it (CSS Pseudo-Elements 4
	// section 3.2). No-break spaces do not carry the letter on.
	end := i
	for j := i; j < len(b); {
		r, n := utf8.DecodeRune(b[j:])
		j += n
		if isFirstLetterPunct(r) && !unicode.In(r, unicode.Ps, unicode.Pd) {
			j += markRun(b[j:])
			end = j
		} else if !isFirstLetterSpace(r) || r == '\u00a0' || r == '\u202f' {
			break
		}
	}
	return end
}

// markRun returns the byte length of the combining marks at the start of b.
func markRun(b []byte) int {
	i := 0
	for i < len(b) {
		r, n := utf8.DecodeRune(b[i:])
		if !unicode.IsMark(r) {
			break
		}
		i += n
	}
	return i
}

// letterTail returns the byte length of what attaches to a letter: its
// combining marks and, after a virama, the next consonant with its own marks,
// so that a conjunct of an Indic script is one typographic letter unit (CSS
// Pseudo-Elements 4 section 3.2).
func letterTail(b []byte) int {
	i := 0
	for {
		m := markRun(b[i:])
		if m == 0 {
			return i
		}
		i += m
		last, _ := utf8.DecodeLastRune(b[:i])
		if !isVirama(last) || i >= len(b) {
			continue
		}
		next, n := utf8.DecodeRune(b[i:])
		if !unicode.Is(unicode.Lo, next) {
			continue
		}
		i += n
	}
}

// isVirama reports whether r is the vowel-killer of an Indic script, which
// joins the consonant before it to the one after it.
func isVirama(r rune) bool {
	switch r {
	case 0x094D, 0x09CD, 0x0A4D, 0x0ACD, 0x0B4D, 0x0BCD, 0x0C4D, 0x0CCD, 0x0D4D, 0x0DCA, 0x1039, 0x17D2:
		return true
	}
	return false
}

// isFirstLetterControl reports whether r is a control character that stays
// in the text after white space processing and so cannot be skipped.
func isFirstLetterControl(r rune) bool {
	return r < 0x20 && r != '\t' && r != '\n' && r != '\f' && r != '\r' || r == 0x7f
}

// isDigraphStart reports whether a letter starts a digraph in the language.
func isDigraphStart(lang string, r rune) bool {
	if r != 'i' && r != 'I' {
		return false
	}
	if len(lang) < 2 || len(lang) > 2 && lang[2] != '-' {
		return false
	}
	return asciiLower(lang[:2]) == "nl"
}

// digraphSecond is the letter that completes a digraph begun by r, in the
// same case.
func digraphSecond(r rune) rune {
	if r == 'I' {
		return 'J'
	}
	return 'j'
}

// inMarker reports whether a text box belongs to a ::marker below block:
// the text of a marker is not formatted content of the block, so the first
// letter skips it (CSS Pseudo-Elements 4 section 3.2).
func (c *layoutCtx) inMarker(ch, block *Box) bool {
	for p := ch; p != nil && p != block; p = p.Parent {
		if p.Node != NoNode && c.p.tree.nodes[p.Node].pseudo == PseudoMarker {
			return true
		}
	}
	return false
}

// holdsOnlyMarker reports whether an anonymous block holds nothing but
// list markers: its line is not the first formatted line the ::first-line and
// ::first-letter styles look for, the next block's is (CSS Pseudo-Elements 4
// section 3.2).
func (c *layoutCtx) holdsOnlyMarker(b *Box) bool {
	if !b.Anonymous || len(b.Children) == 0 {
		return false
	}
	for _, k := range b.Children {
		if k.Node == NoNode || c.p.tree.nodes[k.Node].pseudo != PseudoMarker {
			return false
		}
	}
	return true
}

// isFirstLetterSpace reports whether r is a space separator that sits inside
// a first letter. A plain space is not one: white space collapsing keeps it
// as the break after the letter.
func isFirstLetterSpace(r rune) bool {
	return r != ' ' && unicode.Is(unicode.Zs, r)
}

func isBidiControlRune(r rune) bool {
	return r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

func isFirstLetterPunct(r rune) bool {
	return unicode.In(r, unicode.Ps, unicode.Pe, unicode.Pi, unicode.Pf, unicode.Po, unicode.Pd, unicode.Pc)
}

// addFirstLetter splits the first letter off a text and adds it to the
// paragraph as an inline box of its own, or as a float when the
// ::first-letter style floats it. n bytes of the collapsed text starting at
// start are the letter.
func (c *layoutCtx) addFirstLetter(pa *para, block *Box, ch *Box, st *Style, styleOf func(*Style) *Style, letter *Style, start, n int, collapsible, prevLetter, prevSpace bool, parent int) {
	ls := styleOf(inheritLetterFrom(letter, st))
	if m := block.Style.WritingMode; m.Vertical() {
		// The letter is laid out in the block's logical frame, so its
		// physical sides and sizes are renamed to the frame's.
		ls = ls.frameView(m)
	}
	end := len(pa.ps)
	initial := false
	if ls.Paint.InitialLetter[0] > 0 && ls.Position != PositionAbsolute && ls.Position != PositionFixed {
		if is, shift, ok := c.initialLetterStyle(pa, block, ls); ok {
			ls, initial = is, true
			pa.initShift = shift
		}
	}
	if initial || ls.Float != FloatNone && ls.Position != PositionAbsolute && ls.Position != PositionFixed {
		txt := string(pa.ps[start : start+n])
		ts := *ls
		ts.Float, ts.Display = FloatNone, DisplayInline
		fs := *ls
		fs.Display = DisplayBlock
		tb := &Box{Kind: BoxText, Style: &ts, Text: txt, Node: ch.Node}
		fb := &Box{Kind: BoxBlock, Style: &fs, OutOfFlow: true, Children: []*Box{tb}, built: true}
		tb.Parent = fb
		if initial {
			bs := block.Style
			if pa.blockSt != nil {
				bs = pa.blockSt
			}
			tb.decoSize = bs.FontSize
		}
		// The letter leaves the paragraph; the rest of the text keeps its
		// place in the node's data through skip.
		copy(pa.ps[start:], pa.ps[start+n:])
		pa.ps = pa.ps[:end-n]
		fb.initialLetter = initial
		pa.items = append(pa.items, item{kind: itFloat, box: fb, st: &fs, parent: parent})
		if len(pa.ps) > start {
			pa.items = append(pa.items, item{kind: itText, box: ch, st: st, s: start, e: len(pa.ps), skip: n, collapsible: collapsible, prevLetter: prevLetter, prevSpace: prevSpace, parent: parent})
		}
		return
	}
	ib := &Box{Kind: BoxInline, Style: ls}
	pa.items = append(pa.items, item{kind: itOpen, box: ib, st: ls, startW: edgeStart(ls, pa.cbW), parent: parent})
	open := len(pa.items) - 1
	pa.items = append(pa.items, item{kind: itText, box: ch, st: ls, s: start, e: start + n, collapsible: collapsible, prevLetter: prevLetter, prevSpace: prevSpace, parent: open})
	pa.items = append(pa.items, item{kind: itClose, box: ib, st: ls, endW: edgeEnd(ls, pa.cbW), parent: parent})
	if end > start+n {
		pa.items = append(pa.items, item{kind: itText, box: ch, st: st, s: start + n, e: end, skip: n, collapsible: collapsible, prevLetter: prevLetter, prevSpace: prevSpace, parent: parent})
	}
}

// initialLetterStyle makes the style of an initial letter that floats at the
// start of the block's first lines (CSS Inline 3 section 5). The letter's
// font size makes its capital height span size lines: the capital height of
// the text beside it plus size-1 line heights. Its baseline lies on the
// sink-th baseline of the text, and a letter that rises above the first line
// (size greater than sink) pushes the text down by the lines it rises over.
// The returned shift is that push; ok is false when the fonts say nothing
// usable. The letter's own font-size and line-height are ignored.
func (c *layoutCtx) initialLetterStyle(pa *para, block *Box, ls *Style) (*Style, float64, bool) {
	bst := block.Style
	if pa.blockSt != nil {
		bst = pa.blockSt
	}
	size, sink := ls.Paint.InitialLetter[0], ls.Paint.InitialLetter[1]
	bm := c.metricsFor(bst)
	lh := lineHeightOf(bst, bm)
	probe := ls.FontSize
	if !(probe > 0) {
		return nil, 0, false
	}
	pm := c.metricsFor(ls)
	if !(pm.capHeight > 0) {
		return nil, 0, false
	}
	ratio := pm.capHeight / probe
	fs := (float64((size-1)*lh) + bm.capHeight) / ratio
	if !(fs > 0) || fs > 1e5 {
		return nil, 0, false
	}
	is := *ls
	is.FontSize = fs
	is.LineHeightNormal, is.LineHeightNumber = false, 0
	lm := c.metricsFor(&is)
	is.LineHeight = lm.ascent + lm.descent
	if !is.TabSizeIsLength {
		// A tab in the letter advances by the text's tab stops, not by the
		// letter's own, much wider, spaces.
		sp := bm.spaceAdvance
		if w, ok := c.fonts.resolve(bst).spaceAdvanceOf(bst.FontSize); ok {
			sp = w
		}
		is.TabSize, is.TabSizeIsLength = is.TabSize*(sp+bst.LetterSpacing+bst.WordSpacing), true
	}
	is.Float = FloatLeft
	if bst.Direction == DirectionRTL {
		is.Float = FloatRight
	}
	bA, _ := leadingAD(bm, lh)
	shift := float64(math.Max(size-sink, 0) * lh)
	// A letter that is smaller than its sink aligns its top with the first
	// line's capital height instead of sinking its baseline (CSS Inline 3
	// section 7.6.1), which is the baseline of the size-th line.
	base := shift + bA + float64((math.Min(size, sink)-1)*lh)
	top := base - lm.ascent
	if bst.WritingMode == WritingModeVerticalRl || bst.WritingMode == WritingModeVerticalLr {
		// A vertical line aligns on its central baseline: the middle of the
		// letter's em box sits on the middle of the size lines it spans from
		// the first line (CSS Inline 3 section 7.6.1; observed in browsers).
		top = float64(size*lh/2) - float64((lm.ascent+lm.descent)/2)
	}
	if sink > size {
		// Its exclusion still runs down to the end of the sink-th line.
		if extra := float64(sink*lh) - (ls.Margin[EdgeTop].Resolve(0) + top + lm.ascent + lm.descent); extra > 0 {
			is.Margin[EdgeBottom] = PxLength(ls.Margin[EdgeBottom].Resolve(0) + extra)
		}
	}
	// the letter's own margins add to what places its baseline
	is.Margin[EdgeTop] = PxLength(ls.Margin[EdgeTop].Resolve(0) + top)
	is.Display = DisplayBlock
	return &is, shift, true
}

// isFormControl reports whether a box is the box of an input, textarea or
// select element.
func (c *layoutCtx) isFormControl(b *Box) bool {
	if b.Node == NoNode || b.Anonymous {
		return false
	}
	switch c.p.tree.Tag(b.Node) {
	case "input", "textarea", "select":
		return true
	}
	return false
}
