package onerender

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// LineBreak is the computed line-break (CSS Text 3 section 5.3), other than
// anywhere, which Style.LineBreakAnywhere carries.
type LineBreak uint8

// The line-break strictness levels. auto behaves as normal.
const (
	LineBreakAuto LineBreak = iota
	LineBreakLoose
	LineBreakNormal
	LineBreakStrict
)

func parseLineBreak(v string) LineBreak {
	switch asciiLower(trimSpace(v)) {
	case "loose":
		return LineBreakLoose
	case "normal":
		return LineBreakNormal
	case "strict":
		return LineBreakStrict
	}
	return LineBreakAuto
}

// breakKey is what decides which tailoring of the UAX 14 classes applies to
// the break opportunities of a text item.
type breakKey struct {
	keepAll bool
	manual  bool
	mode    LineBreak
}

func breakKeyOf(st *Style) breakKey {
	return breakKey{keepAll: keepsIdeographs(st.WordBreak), manual: st.WordBreak == WordBreakManual, mode: st.LineBreak}
}

// Stand-ins of the classes the tailoring moves characters to, with the same
// UTF-8 length as the characters they replace so that offsets carry over:
// letters of the alphabetic class and an ideograph.
const (
	subAL3 = "\u2C00"     // Glagolitic capital letter: class AL
	subAL4 = "\U00010000" // Linear B syllable: class AL
	subID3 = "\u3042"     // hiragana a: class ID
)

// isDictionaryScript reports whether r is in Thai, Lao, Myanmar or Khmer, the
// scripts whose words are found by dictionary (UAX #14 class SA).
func isDictionaryScript(r rune) bool {
	return r >= 0x0E01 && r <= 0x0EDF || r >= 0x1000 && r <= 0x109F || r >= 0x1780 && r <= 0x17FF || r >= 0x19E0 && r <= 0x19FF
}

// isCJ reports whether r is in the line breaking class CJ: the small kana and
// the prolonged sound mark.
func isCJ(r rune) bool {
	switch r {
	case 0x3041, 0x3043, 0x3045, 0x3047, 0x3049, 0x3063, 0x3083, 0x3085, 0x3087, 0x308E, 0x3095, 0x3096,
		0x30A1, 0x30A3, 0x30A5, 0x30A7, 0x30A9, 0x30C3, 0x30E3, 0x30E5, 0x30E7, 0x30EE, 0x30F5, 0x30F6, 0x30FC:
		return true
	}
	return r >= 0x31F0 && r <= 0x31FF || r >= 0xFF67 && r <= 0xFF70
}

// isIdeographicLetter reports whether r is a letter of the class ID that
// word-break: keep-all keeps together: ideographs, kana, bopomofo and Hangul.
func isIdeographicLetter(r rune) bool {
	switch {
	case r >= 0x4E00 && r <= 0x9FFF, r >= 0x3400 && r <= 0x4DBF, r >= 0xF900 && r <= 0xFAFF,
		r >= 0x20000 && r <= 0x3FFFF,
		r >= 0x3041 && r <= 0x3096, r >= 0x309D && r <= 0x309F, r >= 0x30A1 && r <= 0x30FA, r >= 0x30FC && r <= 0x30FF,
		r >= 0x3105 && r <= 0x312F, r >= 0x31A0 && r <= 0x31BF, r >= 0x31F0 && r <= 0x31FF,
		r >= 0xAC00 && r <= 0xD7A3, r >= 0x1100 && r <= 0x11FF, r >= 0x3131 && r <= 0x318E,
		r >= 0xFF66 && r <= 0xFF9D:
		return true
	}
	return false
}

// hyphenLikeCJK are the breaks CSS Text 3 section 5.3 allows before in normal
// and loose: the wave dash and the katakana-hiragana double hyphen. With the
// default auto they stay non-starters, as UAX 14 has them (observed in
// browsers).
func hyphenLikeCJK(r rune) bool { return r == 0x301C || r == 0x30A0 }

// looseOnlyID are the characters loose line-break lets a line break before
// (CSS Text 3 section 5.3): iteration marks, the inseparable two and three
// dot leaders, centered punctuation and the doubled marks.
func looseOnlyID(r rune) bool {
	switch r {
	case 0x3005, 0x303B, 0x309D, 0x309E, 0x30FD, 0x30FE, // iteration marks
		0x2025, 0x2026, // class IN
		0x30FB, 0xFF1A, 0xFF1B, 0xFF65, 0x203C, 0x2047, 0x2048, 0x2049, 0xFF01, 0xFF1F, // centered punctuation
		0x00A2, 0x00B0, 0x2030, 0x2032, 0x2033, 0x2103, 0x2109, 0xFE6A, 0xFF05, 0xFFE0, // suffixes: class PO, wide or ambiguous
		0x00A3, 0x00A4, 0x00A5, 0x00B1, 0x20AC, 0x2116, 0xFE69, 0xFF04, 0xFFE1, 0xFFE5, 0xFFE6: // prefixes: class PR, wide or ambiguous
		return true
	}
	return false
}

// tailorFor returns text with the characters whose line breaking class the
// key changes replaced by same-length stand-ins, or text itself when none is.
// Under keep-all the letters of the class ID and CJ become alphabetic, so no
// break opens between them; otherwise, for normal, loose and auto, CJ becomes
// ID, for normal and loose so do the CJK hyphen-like characters, and for loose
// the iteration marks, inseparable characters and centered punctuation do too,
// and a hyphen after an ideograph. Observed in browsers: normal breaks before
// small kana as loose does.
func tailorFor(text string, k breakKey) string {
	var out []byte
	var prev rune
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		sub := ""
		switch {
		case k.keepAll && (isIdeographicLetter(r) || isCJ(r)):
			sub = subAL3
			if n == 4 {
				sub = subAL4
			}
		case k.manual && n == 3 && isDictionaryScript(r):
			// No dictionary: the letters of such a script keep together.
			sub = subAL3
		case k.mode == LineBreakStrict:
		case isCJ(r) || (k.mode == LineBreakLoose || k.mode == LineBreakNormal) && hyphenLikeCJK(r):
			sub = subID3
		case k.mode == LineBreakLoose && (looseOnlyID(r) || (r == 0x2010 || r == 0x2013) && isIdeographicLetter(prev)):
			sub = subID3
		}
		if sub != "" && len(sub) == n {
			if out == nil {
				out = append(make([]byte, 0, len(text)), text[:i]...)
			}
			out = append(out, sub...)
		} else if out != nil {
			out = append(out, text[i:i+n]...)
		}
		prev = r
		i += n
	}
	if out == nil {
		return text
	}
	return string(out)
}

// tailorBreaks applies each text item's line-break and word-break to the
// break opportunities inside it (pa.brk bit 0), recomputing the opportunities
// of a stand-in text for every distinct setting that changes some character.
func (c *layoutCtx) tailorBreaks(pa *para, ps string) {
	var done map[breakKey][]onefont.LineBreak
	defer looseSignBreaks(pa, ps)
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || it.e-it.s < 1 || it.st == nil {
			continue
		}
		if it.st.Hyphens == HyphensNone {
			// hyphens: none also ignores soft hyphens (CSS Text 3 section 6.1).
			for o := it.s + 2; o <= it.e && o < len(pa.brk); o++ {
				if pa.brk[o]&2 == 0 && pa.ps[o-2] == 0xC2 && pa.ps[o-1] == 0xAD {
					pa.brk[o] &^= 1
				}
			}
		}
		k := breakKeyOf(it.st)
		// The character before the item matters too: a break between it and
		// the item's first character is the item's to settle.
		ctx := it.s
		if ctx > 0 {
			ctx--
			for ctx > 0 && !utf8.RuneStart(ps[ctx]) {
				ctx--
			}
		}
		if tailorFor(ps[ctx:it.e], k) == ps[ctx:it.e] {
			continue
		}
		brs, ok := done[k]
		if !ok {
			tx := tailorFor(ps, k)
			brs = c.ts.seg.AppendLineBreaks(nil, tx)
			if done == nil {
				done = map[breakKey][]onefont.LineBreak{}
			}
			done[k] = brs
		}
		// Replace the opportunities inside the item and the one before it, so
		// a break before the first character follows the setting of the text
		// that starts the next line.
		from := it.s
		if from == 0 {
			from = 1
		}
		for o := from; o < it.e && o < len(pa.brk); o++ {
			pa.brk[o] &^= 1
		}
		for _, lb := range brs {
			if lb.Pos >= from && lb.Pos < it.e && lb.Pos < len(pa.brk) {
				pa.brk[lb.Pos] |= 1
			}
		}
	}
}

// endsWithSoftHyphen reports whether the atom's text ends with U+00AD.
func endsWithSoftHyphen(pa *para, a *atom) bool {
	return a.e-a.s >= 2 && pa.ps[a.e-2] == 0xC2 && pa.ps[a.e-1] == 0xAD
}

// softHyphenTrail gives an atom that ends with a soft hyphen a negative
// trailing width: when a line ends there the hyphen is shown, so the line is
// that much wider (CSS Text 3 section 6.1), and elsewhere it takes no room.
func (c *layoutCtx) softHyphenTrail(pa *para, it *item, a *atom) {
	if a.kind != aText || a.p == nil || a.trail != 0 || it.st == nil || it.st.Hyphens == HyphensNone || !endsWithSoftHyphen(pa, a) {
		return
	}
	if _, advs := a.p.face.hyphenGlyphs(a.p.size, it.st); len(advs) > 0 {
		total := 0.0
		for _, adv := range advs {
			total += adv
		}
		if total > 0 {
			a.trail = -total
		}
	}
}

// hyphenGlyphs returns the glyphs and advances a hyphenation break shows at
// size: the string of hyphenate-character when st sets one (CSS Text 4
// section 5.4; characters the face lacks are skipped), else the hyphen.
func (ff *FontFace) hyphenGlyphs(size float64, st *Style) ([]uint16, []float64) {
	var gs []uint16
	var advs []float64
	var rs []rune
	if st == nil || st.HyphenateCharAuto {
		g, adv := ff.hyphenGlyph(size)
		if adv <= 0 {
			return nil, nil
		}
		gs, advs, rs = []uint16{g}, []float64{adv}, []rune{0x2010}
	} else {
		for _, r := range st.HyphenateChar {
			if g := ff.Face.GlyphIndex(r); g != 0 {
				gs = append(gs, uint16(g))
				advs = append(advs, float64(ff.Face.Advance(g))*ff.scale(size))
				rs = append(rs, r)
			}
		}
	}
	// Upright characters of a vertical line advance by the face's vertical
	// advance, the hyphen included (CSS Writing Modes 4 section 5.1).
	if st != nil && verticalFeatures(st) {
		for i, r := range rs {
			if uprightRune(r, st.TextOrientation) {
				advs[i] = ff.uprightAdvance(gs[i], size, advs[i])
			}
		}
	}
	return gs, advs
}

// parseHyphenateChar reads hyphenate-character: auto, or a string with CSS
// escapes. Anything else keeps the initial auto.
func parseHyphenateChar(v string) (string, bool) {
	v = trimSpace(v)
	if len(v) < 2 || (v[0] != '"' && v[0] != '\'') || v[len(v)-1] != v[0] {
		return "", true
	}
	in := v[1 : len(v)-1]
	var out []rune
	for i := 0; i < len(in); i++ {
		if in[i] != '\\' || i+1 >= len(in) {
			r, n := utf8.DecodeRuneInString(in[i:])
			out = append(out, r)
			i += n - 1
			continue
		}
		i++
		j, val := i, 0
		for j < len(in) && j < i+6 && isHexByte(in[j]) {
			val = val*16 + hexVal(in[j])
			j++
		}
		if j == i {
			r, n := utf8.DecodeRuneInString(in[i:])
			out = append(out, r)
			i += n - 1
			continue
		}
		if val == 0 || val > 0x10FFFF || val >= 0xD800 && val < 0xE000 {
			val = 0xFFFD
		}
		out = append(out, rune(val))
		if j < len(in) && (in[j] == ' ' || in[j] == '\t' || in[j] == '\n') {
			j++
		}
		i = j - 1
	}
	return string(out), false
}

// hyphenGlyph returns the glyph a soft hyphen shows when a line breaks at
// it: the hyphen U+2010 or else the hyphen-minus, and its advance at size.
func (ff *FontFace) hyphenGlyph(size float64) (uint16, float64) {
	g := ff.Face.GlyphIndex(0x2010)
	if g == 0 {
		g = ff.Face.GlyphIndex('-')
	}
	if g == 0 {
		return 0, 0
	}
	return uint16(g), float64(ff.Face.Advance(g)) * ff.scale(size)
}

// looseSignBreaks adds the breaks loose line-break allows before the suffixes
// and after the prefixes whose UTF-8 form is too short for a stand-in
// (CSS Text 3 section 5.3): a suffix after an ideograph, a prefix before one.
func looseSignBreaks(pa *para, ps string) {
	for i := range pa.items {
		it := &pa.items[i]
		if it.kind != itText || it.st == nil || it.st.LineBreak != LineBreakLoose {
			continue
		}
		for o := it.s; o < it.e && o < len(ps); {
			r, n := utf8.DecodeRuneInString(ps[o:])
			switch r {
			case 0xA2, 0xB0: // suffixes
				if p, _ := utf8.DecodeLastRuneInString(ps[:o]); o > 0 && o < len(pa.brk) && isIdeographicLetter(p) {
					pa.brk[o] |= 1
				}
			case 0xA3, 0xA4, 0xA5, 0xB1: // prefixes
				if nx, _ := utf8.DecodeRuneInString(ps[o+n:]); o+n < len(ps) && o+n < len(pa.brk) && isIdeographicLetter(nx) {
					pa.brk[o+n] |= 1
				}
			}
			o += n
		}
	}
}
