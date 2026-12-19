package onerender

import (
	"unicode"
	"unicode/utf8"
)

// TextAutospace is the computed text-autospace (CSS Text 4 section 8.3): the
// set of boundaries between ideographic and other letters or numerals that get
// extra space. The zero value is no-autospace.
type TextAutospace uint8

// The text-autospace behaviours, which combine.
const (
	// AutospaceIdeographAlpha spaces ideographs and non-ideographic letters.
	AutospaceIdeographAlpha TextAutospace = 1 << iota
	// AutospaceIdeographNumeric spaces ideographs and non-ideographic numerals.
	AutospaceIdeographNumeric
)

// autospaceSize is the space inserted, as a fraction of the font size (the
// initial text-autospace-size, CSS Text 4 section 8.3).
const autospaceSize = 0.125

// parseTextAutospace reads a text-autospace value. The keywords normal and
// auto give both behaviours; punctuation is not applied, and an unknown value
// gives none.
func parseTextAutospace(v string) TextAutospace {
	var a TextAutospace
	for _, w := range splitFields(asciiLower(v)) {
		switch w {
		case "normal", "auto":
			a |= AutospaceIdeographAlpha | AutospaceIdeographNumeric
		case "ideograph-alpha":
			a |= AutospaceIdeographAlpha
		case "ideograph-numeric":
			a |= AutospaceIdeographNumeric
		case "no-autospace":
			return 0
		}
	}
	return a
}

// autospaceClass is 1 for an ideographic character, 2 for a non-ideographic
// letter, 3 for a non-ideographic numeral, 0 for anything else.
func autospaceClass(r rune) uint8 {
	switch {
	case r < 0x80:
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			return 2
		case r >= '0' && r <= '9':
			return 3
		}
		return 0
	case unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Bopomofo):
		return 1
	case unicode.IsLetter(r):
		return 2
	case unicode.Is(unicode.Nd, r):
		return 3
	}
	return 0
}

// autospacePieces adds the space between an ideograph and a neighbouring
// non-ideographic letter or numeral to the pieces that shaped ps[s:e]. The
// space belongs to the ideograph: after it when the other character follows,
// before it when the other precedes, so that it falls between the two on the
// line whatever the direction of either run (observed in browsers). With
// neighbours, the text of an adjacent inline box counts as adjacent too; it is
// off in vertical text, where the neighbour may be a combined upright cell.
func autospacePieces(ps []byte, s, e int, pieces []*piece, mode TextAutospace, size float64, neighbours bool) {
	if mode == 0 || len(pieces) == 0 {
		return
	}
	add := float64(size * autospaceSize)
	touched := map[*piece]bool{}
	prevStart, prevClass := -1, uint8(0)
	// The text of a neighbouring inline box counts as adjacent: the space
	// belongs to the ideograph, so an ideograph at either end of this run
	// takes it when a letter or numeral of the neighbour touches it.
	wants := func(non uint8) bool {
		return neighbours && (non == 2 && mode&AutospaceIdeographAlpha != 0 || non == 3 && mode&AutospaceIdeographNumeric != 0)
	}
	outside := func(o int, back bool) uint8 {
		for o > 0 && back || o < len(ps) && !back {
			var r rune
			var n int
			if back {
				r, n = utf8.DecodeLastRune(ps[:o])
				o -= n
			} else {
				r, n = utf8.DecodeRune(ps[o:])
				o += n
			}
			if r == 0x200D || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069 {
				continue
			}
			if unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc) {
				return 0
			}
			return autospaceClass(r)
		}
		return 0
	}
	for o := s; o < e; {
		r, n := utf8.DecodeRune(ps[o:e])
		if unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc) && prevStart >= 0 || r == 0x200D {
			o += n // a mark belongs to the character before it
			continue
		}
		cl := autospaceClass(r)
		if prevStart < 0 && cl == 1 && wants(outside(s, true)) {
			if p := widenGlyph(pieces, o, add, false); p != nil {
				touched[p] = true
			}
		}
		if prevStart >= 0 && prevClass != 0 && cl != 0 && (prevClass == 1) != (cl == 1) {
			non := cl
			if prevClass != 1 {
				non = prevClass
			}
			if non == 2 && mode&AutospaceIdeographAlpha != 0 || non == 3 && mode&AutospaceIdeographNumeric != 0 {
				var p *piece
				if prevClass == 1 {
					p = widenGlyph(pieces, prevStart, add, true)
				} else if ltrAt(pieces, prevStart) {
					// In a left-to-right run the space goes after the letter,
					// where a line that breaks here drops it with the letter's
					// trailing edge rather than keeping it at the next line's start.
					p = widenGlyph(pieces, prevStart, add, true)
				}
				if p == nil {
					// No glyph of its own (the letter is inside a ligature, or
					// the run reads right to left): the space sits before the
					// ideograph.
					p = widenGlyph(pieces, o, add, false)
				}
				if p != nil {
					touched[p] = true
				}
			}
		}
		prevStart, prevClass = o, cl
		o += n
	}
	if prevClass == 1 && wants(outside(e, false)) {
		if p := widenGlyph(pieces, prevStart, add, true); p != nil {
			touched[p] = true
		}
	}
	for p := range touched {
		buildCuts(p)
	}
}

// ltrAt reports whether the character at offset from is in a left-to-right piece.
func ltrAt(pieces []*piece, from int) bool {
	for _, p := range pieces {
		if from >= p.s && from < p.e {
			return !p.rtl
		}
	}
	return false
}

// widenGlyph adds extra to the advance of the glyph of the character that
// starts at from, on its trailing edge in reading order when after is true and
// on its leading edge otherwise, and returns its piece. A glyph that has
// to be set back on the side the advance grows from moves with an offset.
func widenGlyph(pieces []*piece, from int, extra float64, after bool) *piece {
	for _, p := range pieces {
		if from < p.s || from >= p.e {
			continue
		}
		best := -1
		for i, cl := range p.cl {
			if int(cl) != from {
				continue
			}
			// Reading order is glyph order in a left-to-right piece and its
			// reverse in a right-to-left one.
			first := best < 0
			if !first {
				later := i > best
				if p.rtl {
					later = !later
				}
				if after != later {
					continue
				}
			}
			best = i
		}
		if best < 0 {
			return nil
		}
		p.adv[best] += extra
		// The advance grows to the right of the glyph. The space belongs on
		// its left when it is its leading edge in a left-to-right run, or its
		// trailing edge in a right-to-left one.
		if after == p.rtl {
			if p.offX == nil {
				p.offX, p.offY = make([]float64, len(p.glyphs)), make([]float64, len(p.glyphs))
			}
			p.offX[best] += extra
		}
		return p
	}
	return nil
}

// autospaceTrail records the space text-autospace added after an ideograph
// that ends the atom: it sits at a break opportunity, so a line that ends
// there drops it (CSS Text 4 section 8.3: the space is not applied at a line
// break).
func autospaceTrail(pa *para, it *item, a *atom) {
	mode := it.st.TextAutospace
	if mode == 0 || a.kind != aText || a.e <= a.s || a.e >= len(pa.ps) || a.level&1 != 0 || it.st.WritingMode.Vertical() {
		return
	}
	r, _ := utf8.DecodeLastRune(pa.ps[a.s:a.e])
	nr, _ := utf8.DecodeRune(pa.ps[a.e:])
	cl, ncl := autospaceClass(r), autospaceClass(nr)
	non := ncl
	if cl == 1 {
		// The space after an ideograph belongs to its trailing edge.
	} else if ncl == 1 && a.e < it.e {
		// A letter or numeral before an ideograph of the same run keeps it
		// on its own trailing edge.
		non = cl
	} else {
		return
	}
	if non == 2 && mode&AutospaceIdeographAlpha != 0 || non == 3 && mode&AutospaceIdeographNumeric != 0 {
		a.trail += float64(it.st.FontSize * autospaceSize)
	}
}
