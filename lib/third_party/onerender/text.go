package onerender

import (
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// textState holds the reusable text machinery of a layout: the shaper,
// segmenter and bidi resolver. Not safe for concurrent use.
type textState struct {
	runs  []onefont.FontRun
	carry string // the script before the text being shaped (see shapeSpan)
	// lang is the language the text being shaped is set in (see shapeLanguage).
	lang string
	// langForced says the language comes from font-language-override.
	langForced bool
	// joinBefore and joinAfter ask for a joiner at the start or end of the
	// text being shaped, so that a cursive letter joins the one in the
	// neighbouring element (see shapeItems).
	joinBefore, joinAfter bool
	shaper                *onefont.Shaper
	seg                   onefont.Segmenter
	bidi                  onefont.Bidi
	breaks                []onefont.LineBreak
	graphs                []int
	// ranges are feature ranges for the text being shaped (see shapeFractions).
	ranges []onefont.FeatureRange
	// memo keeps the text the last layout shaped (see shapeChain) and
	// memoBefore what the one before did, which nextPass lets go of; glyphBuf
	// is scratch for text too unusual to keep.
	// para is the paragraph whose items are being shaped, which
	// text-combine-upright consults for the neighbours of a run.
	para             *para
	memo, memoBefore map[shapeKey]*shapeEntry
	memoGlyphs       int
	glyphBuf         []onefont.GlyphInfo
	// shaped counts the texts shaped, not found in the memo; tests bound it.
	shaped int
}

func newTextState() *textState { return &textState{shaper: onefont.NewShaper()} }

// piece is a run of shaped text: one font, one direction, one text item.
type piece struct {
	s, e   int // byte range in the paragraph string
	level  uint8
	face   *FontFace
	size   float64
	glyphs []uint16
	adv    []float64 // per glyph, visual order
	offX   []float64 // per glyph position offsets in px (nil when all zero)
	offY   []float64
	cl     []int32 // per glyph cluster, paragraph byte offsets
	cuts   []cut   // logical cumulative advances, ascending offsets
	// tcy is the compression of a text-combine-upright cell: the glyphs are
	// drawn squeezed by this factor, and 0 means the piece is ordinary text.
	tcy   float64
	width float64
	rtl   bool
	// order is 1 when the glyphs' clusters never decrease, -1 when they never
	// increase and 0 otherwise; it lets a line find its glyphs by search.
	order int8
	// starts caches the sorted cluster offsets (see slicePiece).
	starts []int32
}

type cut struct {
	off int32
	x   float64
}

// xAt returns the cumulative advance at paragraph offset o, snapped to the
// cluster boundary at or before it.
func (p *piece) xAt(o int) float64 {
	i := sort.Search(len(p.cuts), func(i int) bool { return int(p.cuts[i].off) > o }) - 1
	if i < 0 {
		return 0
	}
	return p.cuts[i].x
}

// asciiLower folds ASCII upper case only, as CSS keyword matching does.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// applyTransform applies text-transform (CSS Text 3 section 2.1) of a style
// to s; every output byte range maps back to its source character by the
// caller only through the transformed string.
func applyTransform(s string, st *Style, prevLetter *bool) string {
	if st.WordSpaceTransform != 0 && strings.Contains(s, "\u200b") {
		s = strings.ReplaceAll(s, "\u200b", wordSpaceOf(st))
	}
	return transformText(s, xformOf(st), prevLetter, nil)
}

// wordSpaceOf is the character word-space-transform puts where a zero width
// space or <wbr> stands.
func wordSpaceOf(st *Style) string {
	if st.WordSpaceTransform == 2 {
		return "\u3000"
	}
	return " "
}

// applyTransformMap is applyTransform with a case transform alone; it also
// appends, for every output byte, the byte offset in s of the character it
// came from.
func applyTransformMap(s string, t TextTransform, prevLetter *bool, m *[]int32) string {
	return transformText(s, xform{t: t}, prevLetter, m)
}

// xform is what text-transform asks of a text: the case change, the width
// forms and the language whose casing rules apply.
type xform struct {
	t     TextTransform
	forms uint8
	lang  uint8
}

const (
	formFullWidth uint8 = 1 << iota
	formFullSizeKana
)

// The languages whose casing differs from the default (Unicode
// SpecialCasing.txt and CSS Text 3 section 2.1).
const (
	xlangNone uint8 = iota
	xlangTurkic
	xlangDutch
	xlangGreek
	xlangLithuanian
)

func xformOf(st *Style) xform {
	x := xform{t: st.TextTransform}
	if st.TextFullWidth {
		x.forms |= formFullWidth
	}
	if st.TextFullSizeKana {
		x.forms |= formFullSizeKana
	}
	if x.t != TextTransformNone {
		l := asciiLower(st.Lang)
		if i := strings.IndexAny(l, "-_"); i >= 0 {
			rest := l[i+1:]
			l = l[:i]
			// An explicit script other than the language's own switches
			// the language's casing rules off (CSS Text 3 section 2.1).
			if j := strings.IndexAny(rest, "-_"); j >= 0 {
				rest = rest[:j]
			}
			if len(rest) == 4 && rest != "latn" && rest != "grek" {
				l = ""
			}
		}
		switch l {
		case "tr", "az":
			x.lang = xlangTurkic
		case "nl":
			x.lang = xlangDutch
		case "el":
			x.lang = xlangGreek
		case "lt":
			x.lang = xlangLithuanian
		}
	}
	return x
}

func transformText(s string, x xform, prevLetter *bool, m *[]int32) string {
	t := x.t
	if t == TextTransformNone && x.forms == 0 {
		if len(s) > 0 {
			r, _ := utf8.DecodeLastRuneInString(s)
			*prevLetter = isWordChar(r)
		}
		if m != nil {
			for i := 0; i < len(s); i++ {
				*m = append(*m, int32(i))
			}
		}
		return s
	}
	out := make([]byte, 0, len(s)+4)
	for si, r := range s {
		before := len(out)
		rn := utf8.RuneLen(r)
		if rn < 1 {
			rn = 1
		}
		next, _ := utf8.DecodeRuneInString(s[min(si+rn, len(s)):])
		switch t {
		case TextTransformUppercase:
			switch {
			case x.lang == xlangTurkic && r == 'i':
				out = utf8.AppendRune(out, 'İ')
			case x.lang == xlangGreek && r == 'ή' && !*prevLetter && !isWordChar(next):
				// A lone eta that stands for "or" keeps its accent.
				out = utf8.AppendRune(out, 'Ή')
			case x.lang == xlangGreek && greekUpper(r) != r:
				out = utf8.AppendRune(out, greekUpper(r))
			case x.lang == xlangGreek && (r == 'ι' || r == 'υ') && greekAccentedBefore(s, si):
				if r == 'ι' {
					out = utf8.AppendRune(out, 'Ϊ')
				} else {
					out = utf8.AppendRune(out, 'Ϋ')
				}
			case x.lang == xlangLithuanian && r == 0x307 && afterSoftDotted(s, si):
				// consumed: the dot above an i or j is implied by the capital
			default:
				if sp, ok := specialUpper[r]; ok {
					out = append(out, sp...)
				} else {
					out = utf8.AppendRune(out, unicode.ToUpper(r))
				}
			}
			*prevLetter = isWordChar(r)
		case TextTransformLowercase:
			switch {
			case x.lang == xlangTurkic && r == 'I':
				if next == 0x307 {
					out = utf8.AppendRune(out, 'i')
				} else {
					out = utf8.AppendRune(out, 'ı')
				}
			case x.lang == xlangTurkic && r == 'İ':
				out = utf8.AppendRune(out, 'i')
			case x.lang == xlangLithuanian && ltLower(r) != "":
				out = append(out, ltLower(r)...)
			case x.lang == xlangLithuanian && (r == 'I' || r == 'J' || r == 'Į') && moreAbove(next):
				// An accent above would hide the dot of a lowercased i or j, so
				// the dot is kept as a character (Unicode SpecialCasing.txt).
				out = utf8.AppendRune(out, unicode.ToLower(r))
				out = utf8.AppendRune(out, 0x307)
			case r == 'İ':
				out = append(out, 'i', 0xCC, 0x87) // i + combining dot above
			case x.lang == xlangTurkic && r == 0x307 && si >= 1 && s[si-1] == 'I':
				// consumed with the I before it
			case r == 'Σ':
				// Final sigma: after a letter and not before one (Unicode
				// SpecialCasing.txt).
				if *prevLetter && !unicode.IsLetter(next) {
					out = utf8.AppendRune(out, 'ς')
				} else {
					out = utf8.AppendRune(out, 'σ')
				}
			default:
				out = utf8.AppendRune(out, unicode.ToLower(r))
			}
			*prevLetter = isWordChar(r)
		case TextTransformCapitalize:
			if !*prevLetter && isCaseLetter(r) {
				switch {
				case x.lang == xlangDutch && (r == 'i' || r == 'I') && (next == 'j' || next == 'J'):
					out = utf8.AppendRune(out, 'I')
				case x.lang == xlangTurkic && r == 'i':
					out = utf8.AppendRune(out, 'İ')
				default:
					if sp, ok := specialTitle[r]; ok {
						out = append(out, sp...)
					} else {
						out = utf8.AppendRune(out, unicode.ToTitle(r))
					}
				}
			} else if x.lang == xlangDutch && (r == 'j' || r == 'J') && si > 0 && (s[si-1] == 'i' || s[si-1] == 'I') && ijTitled(s, si-1, false) {
				out = utf8.AppendRune(out, 'J')
			} else {
				out = utf8.AppendRune(out, r)
			}
			*prevLetter = isWordChar(r) || (*prevLetter && (r == '\'' || r == '’'))
		default:
			out = utf8.AppendRune(out, r)
			*prevLetter = isWordChar(r)
		}
		if x.forms != 0 {
			out = applyForms(out, before, x.forms)
		}
		if m != nil {
			for k := before; k < len(out); k++ {
				*m = append(*m, int32(si))
			}
		}
	}
	return string(out)
}

// ijTitled reports whether the i at s[i] started a word, so that the j after
// it is titlecased with it (Dutch "ij" digraph).
func ijTitled(s string, i int, _ bool) bool {
	if i == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return !isWordChar(r)
}

// isCaseLetter reports the characters capitalize may titlecase: letters and
// the letter-like numerals (Number Forms such as the small roman numerals).
func isCaseLetter(r rune) bool { return unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) }

// greekUpper uppercases a Greek letter the way Greek does: the accents on
// vowels are dropped (CSS Text 3 section 2.1, Unicode SpecialCasing).
func greekUpper(r rune) rune {
	switch r {
	case 'ά', 'Ά':
		return 'Α'
	case 'έ', 'Έ':
		return 'Ε'
	case 'ή', 'Ή':
		return 'Η'
	case 'ί', 'Ί':
		return 'Ι'
	case 'ό', 'Ό':
		return 'Ο'
	case 'ύ', 'Ύ':
		return 'Υ'
	case 'ώ', 'Ώ':
		return 'Ω'
	case 'ΐ':
		return 'Ϊ'
	case 'ΰ':
		return 'Ϋ'
	case 'ϊ':
		return 'Ϊ'
	case 'ϋ':
		return 'Ϋ'
	}
	return r
}

// greekDiphthongFirst reports whether r, accented, followed by next forms a
// diphthong whose second letter takes the dialytika when uppercased.
func greekDiphthongFirst(r, next rune) bool {
	switch r {
	case 'ά', 'έ', 'ό', 'ύ':
		return next == 'ι' || next == 'υ' && r != 'ύ'
	}
	return false
}

// greekAccentedBefore reports whether the letter before s[i] is an accented
// first vowel of a diphthong that ends at s[i].
func greekAccentedBefore(s string, i int) bool {
	p, _ := utf8.DecodeLastRuneInString(s[:i])
	n, _ := utf8.DecodeRuneInString(s[i:])
	return greekDiphthongFirst(p, n)
}

// applyForms converts the character just appended to out (from before) to
// its full-width or full-size-kana form (CSS Text 3 section 2.1).
func applyForms(out []byte, before int, f uint8) []byte {
	tmp := string(out[before:])
	out = out[:before]
	for _, r := range tmp {
		if f&formFullSizeKana != 0 {
			r = fullSizeKana(r)
		}
		if f&formFullWidth != 0 {
			out = append(out, fullWidthOf(r)...)
		} else {
			out = utf8.AppendRune(out, r)
		}
	}
	return out
}

// fullWidthOf returns the fullwidth form of r as a string (the halfwidth
// voicing marks stay combining marks), or r itself when it has none.
func fullWidthOf(r rune) string {
	switch {
	case r == ' ':
		return "\u3000"
	case r >= '!' && r <= '~':
		return string(r - '!' + 0xFF01)
	}
	switch r {
	case 0xA2:
		return "\uFFE0"
	case 0xA3:
		return "\uFFE1"
	case 0xA5:
		return "\uFFE5"
	case 0xA6:
		return "\uFFE4"
	case 0xAC:
		return "\uFFE2"
	case 0xAF:
		return "\uFFE3"
	case 0x20A9:
		return "\uFFE6"
	case 0xFF9E:
		return "\u3099"
	case 0xFF9F:
		return "\u309A"
	}
	if r >= 0xFF61 && r <= 0xFF9D {
		return string(halfKatakana[r-0xFF61])
	}
	if r >= 0xFFE8 && r <= 0xFFEE {
		return string([]rune{0x2502, 0x2190, 0x2191, 0x2192, 0x2193, 0x25A0, 0x25CB}[r-0xFFE8])
	}
	return string(r)
}

// halfKatakana lists the fullwidth forms of U+FF61 to U+FF9D.
var halfKatakana = [...]rune{
	0x3002, 0x300C, 0x300D, 0x3001, 0x30FB, 0x30F2, 0x30A1, 0x30A3, 0x30A5, 0x30A7, 0x30A9, 0x30E3, 0x30E5, 0x30E7, 0x30C3,
	0x30FC, 0x30A2, 0x30A4, 0x30A6, 0x30A8, 0x30AA, 0x30AB, 0x30AD, 0x30AF, 0x30B1, 0x30B3, 0x30B5, 0x30B7, 0x30B9, 0x30BB,
	0x30BD, 0x30BF, 0x30C1, 0x30C4, 0x30C6, 0x30C8, 0x30CA, 0x30CB, 0x30CC, 0x30CD, 0x30CE, 0x30CF, 0x30D2, 0x30D5, 0x30D8,
	0x30DB, 0x30DE, 0x30DF, 0x30E0, 0x30E1, 0x30E2, 0x30E4, 0x30E6, 0x30E8, 0x30E9, 0x30EA, 0x30EB, 0x30EC, 0x30ED, 0x30EF,
	0x30F3,
}

// fullSizeKana returns the full-size kana of a small one (CSS Text 3 section
// 2.1, full-size-kana).
func fullSizeKana(r rune) rune {
	switch {
	case r >= 0x3041 && r <= 0x3049 && r%2 == 1, r == 0x3083 || r == 0x3085 || r == 0x3087,
		r >= 0x30A1 && r <= 0x30A9 && r%2 == 1, r == 0x30E3 || r == 0x30E5 || r == 0x30E7:
		return r + 1
	case r == 0x3063:
		return 0x3064
	case r == 0x308E:
		return 0x308F
	case r == 0x3095:
		return 0x304B
	case r == 0x3096:
		return 0x3051
	case r == 0x30C3:
		return 0x30C4
	case r == 0x30EE:
		return 0x30EF
	case r == 0x30F5:
		return 0x30AB
	case r == 0x30F6:
		return 0x30B1
	case r >= 0x31F0 && r <= 0x31FF:
		return []rune{0x30AF, 0x30B7, 0x30B9, 0x30C8, 0x30CC, 0x30CF, 0x30D2, 0x30D5, 0x30D8, 0x30DB, 0x30E0, 0x30E9, 0x30EA, 0x30EB, 0x30EC, 0x30ED}[r-0x31F0]
	case r >= 0xFF67 && r <= 0xFF6B:
		return r + 10
	case r == 0xFF6C:
		return 0xFF94
	case r == 0xFF6D:
		return 0xFF95
	case r == 0xFF6E:
		return 0xFF96
	case r == 0xFF6F:
		return 0xFF82
	case r == 0x1B132:
		return 0x3053
	case r == 0x1B150:
		return 0x3090
	case r == 0x1B151:
		return 0x3091
	case r == 0x1B152:
		return 0x3092
	case r == 0x1B155:
		return 0x30B3
	case r == 0x1B164:
		return 0x30F0
	case r == 0x1B165:
		return 0x30F1
	case r == 0x1B166:
		return 0x30F2
	case r == 0x1B167:
		return 0x30F3
	}
	return r
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || unicode.Is(unicode.Nl, r)
}

// collapseText applies white-space-collapse (CSS Text 3 section 4.1.1) to one
// text node's data and appends the result to dst. prevSpace says whether the
// text before ended in a collapsible space (or a line start).
func collapseText(dst []byte, s string, mode WhiteSpaceCollapse, prevSpace *bool) []byte {
	return collapseTextMap(dst, s, mode, prevSpace, nil)
}

// collapseTextMap is collapseText that also appends to m, for every output
// byte, the byte offset in s it came from (a collapsed run of spaces maps to
// its first character). m holds entries for what dst already held only when
// the caller kept the two in step.
func collapseTextMap(dst []byte, s string, mode WhiteSpaceCollapse, prevSpace *bool, m *[]int32) []byte {
	put := func(c byte, i int) {
		dst = append(dst, c)
		if m != nil {
			*m = append(*m, int32(i))
		}
	}
	unput := func() {
		dst = dst[:len(dst)-1]
		if m != nil {
			*m = (*m)[:len(*m)-1]
		}
	}
	switch mode {
	case WhiteSpaceCollapsePreserve, WhiteSpaceCollapseBreakSpaces:
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '\r' {
				// A carriage return is a space in every respect; one that
				// belongs to a CRLF pair is part of the segment break.
				if i+1 < len(s) && s[i+1] == '\n' {
					continue
				}
				c = ' '
			}
			put(c, i)
		}
		if len(s) > 0 {
			// A preserved line break starts a line, where collapsible spaces
			// that follow are removed (CSS Text 3 section 4.1.2).
			last := s[len(s)-1]
			*prevSpace = last == '\n'
		}
		return dst
	case WhiteSpaceCollapsePreserveBreaks:
		base := len(dst)
		for i := 0; i < len(s); i++ {
			c := s[i]
			if c == '\r' {
				if i+1 < len(s) && s[i+1] == '\n' {
					continue
				}
				c = ' '
			}
			switch c {
			case '\n':
				// Collapsible spaces before a preserved line break are
				// removed (CSS Text 3 section 4.1.1).
				for len(dst) > base && dst[len(dst)-1] == ' ' {
					unput()
				}
				put('\n', i)
				*prevSpace = true
			case ' ', '\t', '\f':
				if !*prevSpace {
					put(' ', i)
					*prevSpace = true
				}
			default:
				put(c, i)
				*prevSpace = false
			}
		}
		return dst
	}
	base := len(dst)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				continue
			}
			c = ' '
		}
		switch c {
		case '\n':
			if segmentBreakRemoved(dst, s[i+1:]) {
				// CSS Text 3 section 4.1.2: a segment break between two
				// wide characters, or next to a zero width space, leaves
				// nothing, and the spaces around it go too.
				for len(dst) > base && dst[len(dst)-1] == ' ' {
					unput()
				}
				*prevSpace = true
			} else if !*prevSpace {
				put(' ', i)
				*prevSpace = true
			}
		case ' ', '\t', '\f':
			if !*prevSpace {
				put(' ', i)
				*prevSpace = true
			}
		default:
			put(c, i)
			*prevSpace = false
		}
	}
	return dst
}

// segmentBreakRemoved reports whether a segment break that follows done and
// precedes rest is removed rather than turned into a space: a zero width
// space on either side, or East Asian wide, fullwidth or halfwidth characters
// (other than Hangul) on both (CSS Text 3 section 4.1.2). Default ignorable
// characters are looked through; with nothing known on a side the break
// stays a space.
func segmentBreakRemoved(done []byte, rest string) bool {
	var before rune = -1
	for j := len(done); j > 0; {
		r, n := utf8.DecodeLastRune(done[:j])
		j -= n
		if r == ' ' || isIgnorableForBreak(r) {
			continue
		}
		before = r
		break
	}
	var after rune = -1
	for j := 0; j < len(rest); {
		r, n := utf8.DecodeRuneInString(rest[j:])
		j += n
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '\f' || isIgnorableForBreak(r) {
			continue
		}
		after = r
		break
	}
	if before < 0 || after < 0 {
		return false
	}
	if before == 0x200B || after == 0x200B {
		return true
	}
	return isEastAsianWide(before) && isEastAsianWide(after)
}

// isIgnorableForBreak reports the default ignorable characters that sit
// beside a letter without being one: soft hyphen, direction marks, variation
// selectors. A zero width space is not among them.
func isIgnorableForBreak(r rune) bool {
	return r == 0xAD || r == 0x200C || r == 0x200D || r == 0x200E || r == 0x200F || r == 0x2060 ||
		r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE01EF || r >= 0x202A && r <= 0x202E || r >= 0x2066 && r <= 0x2069
}

// isEastAsianWide reports East_Asian_Width F, W or H, without the Hangul
// that the segment break rule excludes (UAX 11).
func isEastAsianWide(r rune) bool {
	for _, rg := range eastAsianWideRanges {
		if r < rg[0] {
			return false
		}
		if r <= rg[1] {
			return true
		}
	}
	return false
}

var eastAsianWideRanges = [...][2]rune{
	{0x2E80, 0x2FFB}, {0x3000, 0x303E}, {0x3041, 0x3129}, {0x3190, 0x31E5}, {0x31EF, 0x321E},
	{0x3220, 0x3247}, {0x3250, 0x4DBF}, {0x4E00, 0xA48C}, {0xA490, 0xA4C6},
	{0xF900, 0xFAFF}, {0xFE10, 0xFE19}, {0xFE30, 0xFE52}, {0xFE54, 0xFE66}, {0xFE68, 0xFE6B},
	{0xFF01, 0xFF60}, {0xFF61, 0xFF9F}, {0xFFE0, 0xFFE6}, {0xFFE8, 0xFFEE},
	{0x16FE0, 0x16FE4}, {0x16FF0, 0x16FF1}, {0x17000, 0x187F7}, {0x18800, 0x18CD5}, {0x18D00, 0x18D08},
	{0x1AFF0, 0x1B16F}, {0x1B170, 0x1B2FB}, {0x1F200, 0x1F202}, {0x1F210, 0x1F23B}, {0x1F240, 0x1F248},
	{0x1F250, 0x1F251}, {0x1F260, 0x1F265}, {0x20000, 0x2FFFD}, {0x30000, 0x3FFFD},
}

// adjustBreaks changes UAX 14 opportunities where browsers differ (observed
// in browsers): a hyphen after a letter or digit breaks even before a digit,
// and a slash, bar or exclamation mark followed by a letter or digit does not.
func adjustBreaks(ps []byte, brk []uint8) {
	for o := 1; o < len(ps); o++ {
		// A space always ends a word: the line may break after it even before
		// a character that UAX 14 glues to the text before the space
		// (slash, comma, closing marks), as observed in browsers.
		if ps[o-1] == ' ' && ps[o] != ' ' && ps[o] != '\n' {
			brk[o] |= 1
		}
		if brk[o]&1 == 0 && brk[o]&2 == 0 && ps[o-1] == '-' && o >= 2 {
			p, _ := utf8.DecodeLastRune(ps[:o-1])
			n, _ := utf8.DecodeRune(ps[o:])
			if (unicode.IsLetter(p) || unicode.IsDigit(p)) && unicode.IsDigit(n) {
				brk[o] |= 1
			}
		}
		if brk[o]&1 != 0 && brk[o]&2 == 0 {
			switch ps[o-1] {
			case '/', '|', '!':
				n, _ := utf8.DecodeRune(ps[o:])
				if ps[o-1] == '/' && (unicode.IsLetter(n) || unicode.IsDigit(n) || n == '/') || ps[o-1] != '/' && (unicode.IsLetter(n) || unicode.IsDigit(n)) {
					brk[o] &^= 1
				}
			}
		}
	}
}

// shapeText shapes text[s:e] of the paragraph as pieces: split by bidi level
// and by font. The returned pieces are in logical order.
func (c *layoutCtx) shapePieces(ps []byte, s, e int, st *Style, levels []onefont.BidiLevel, runeAt func(int) int, out []*piece) []*piece {
	if out == nil {
		out = c.p.fpool.newList()
	}
	chain := c.fonts.resolve(st)
	if c.fonts.host.sys != nil && c.fonts.coverSystem(string(ps[s:e]), chain) {
		chain = c.fonts.resolve(st)
	}
	if len(chain.faces) == 0 {
		return out
	}
	caps := c.syntheticCaps(chain, st)
	c.ts.carry = scriptBefore(ps, s)
	c.ts.lang = shapeLanguage(st)
	c.ts.langForced = st.FontLangOverride != ""
	firstOut := len(out)
	size := st.FontSize
	if size <= 0 {
		size = 1e-6
	}
	feats := fontFeaturesIn(st, chain.primary, c.fonts)
	// split by bidi level
	shapeRange := func(s, e int) {
		for a := s; a < e; {
			lv := levels[runeAt(a)]
			b := a
			for b < e {
				_, n := utf8.DecodeRune(ps[b:e])
				if levels[runeAt(b)] != lv {
					break
				}
				b += n
			}
			if caps == CapsNormal {
				jb, ja := c.ts.joinBefore && a == s, c.ts.joinAfter && b == e
				if jb || ja {
					// The joiner is a character of the shaper's text only: its
					// bytes map to the edge of the span.
					const zwj = "\u200d"
					text, m := "", make([]int32, 0, b-a+6)
					if jb {
						text = zwj
						m = append(m, 0, 0, 0)
					}
					text += string(ps[a:b])
					for i := 0; i < b-a; i++ {
						m = append(m, int32(i))
					}
					if ja {
						text += zwj
						m = append(m, int32(b-a), int32(b-a), int32(b-a))
					}
					out = c.shapeSpan(out, chain, ps, a, b, text, m, size, feats, st, lv)
				} else {
					out = c.shapeSpan(out, chain, ps, a, b, c.p.fpool.str(ps[a:b]), nil, size, feats, st, lv)
				}
			} else {
				// Synthetic small capitals (CSS Fonts 4 section 6.3, font-variant-caps):
				// each lowercase letter (every character for all-small-caps) is
				// set as its capital in a smaller size.
				feats := dropCapsFeatures(feats)
				for x := a; x < b; {
					small := capsSmall(ps, x, caps)
					y := x
					for y < b && capsSmall(ps, y, caps) == small {
						_, n := utf8.DecodeRune(ps[y:b])
						y += n
					}
					if !small {
						out = c.shapeSpan(out, chain, ps, x, y, c.p.fpool.str(ps[x:y]), nil, size, feats, st, lv)
					} else {
						var m []int32
						prev := false
						up := applyTransformMap(string(ps[x:y]), TextTransformUppercase, &prev, &m)
						out = c.shapeSpan(out, chain, ps, x, y, up, m, smallCapsSize(size), feats, st, lv)
					}
					x = y
				}
			}
			a = b
		}
	}
	if combineActive(st) && caps == CapsNormal {
		for _, cell := range c.ts.combineCells(ps, s, e, st) {
			if cell.combined {
				out = c.shapeCombined(out, chain, ps, cell.s, cell.e, st, levels[runeAt(cell.s)], feats, size)
			} else if cell.trimmed {
				n0 := len(out)
				shapeRange(cell.s, cell.e)
				for _, p := range out[n0:] {
					clear(p.adv)
					buildCuts(p)
				}
			} else {
				shapeRange(cell.s, cell.e)
			}
		}
	} else {
		shapeRange(s, e)
	}
	// Upright characters get no autospace: the space is for letters that lie
	// in the inline direction beside an ideograph (CSS Text 4 section 8.1).
	if st.TextAutospace != 0 && !(st.WritingMode.Vertical() && st.TextOrientation == TextOrientationUpright) {
		autospacePieces(ps, s, e, out[firstOut:], st.TextAutospace, size, !st.WritingMode.Vertical())
	}
	return out
}

// shapeSpanScript shapes text, the text of ps[x:y] (upper-cased for synthetic small
// capitals, in which case m maps each byte of text to the byte of ps[x:y] it
// came from), at size, and appends its pieces. Clusters and ranges of the
// pieces are offsets in ps.
func (c *layoutCtx) shapeSpanScript(out []*piece, chain *fontChain, ps []byte, x, y int, text string, m []int32, size float64, feats []onefont.Feature, st *Style, lv onefont.BidiLevel) []*piece {
	if m == nil && chain.primary != nil && chain.primary.Face != nil {
		if tag := positionFeature(feats); tag != 0 && !st.FontNoSynthPosition && text == string(ps[x:y]) && !chain.primary.hasGSUBFeature(tag.String()) {
			return c.shapePositioned(out, chain, ps, x, y, size, feats, st, lv, tag)
		}
	}
	if m == nil && strings.Contains(text, "\u2044") && chain.primary != nil && chain.primary.hasGSUBFeature("frac") {
		return c.shapeFractions(out, chain, ps, x, y, text, size, feats, st, lv)
	}
	if m == nil && st.TextSpacingTrim != TextSpacingTrimSpaceAll && hasWidePunct(text) {
		// Punctuation that text-spacing-trim sets half-width is shaped on its
		// own with the halt feature (CSS Text 4 section 8.5.1).
		for a := x; a < y; {
			b := a
			trim := trimHalf(ps, a, st.TextSpacingTrim)
			for b < y {
				_, n := utf8.DecodeRune(ps[b:y])
				b += n
				if b >= y || trimHalf(ps, b, st.TextSpacingTrim) != trim {
					break
				}
			}
			f := feats
			vert := trim && verticalFeatures(st)
			if trim && !vert {
				f = haltFeatures(feats)
			}
			n0 := len(out)
			out = c.shapeSpanRaw(out, chain, ps, a, b, string(ps[a:b]), nil, size, f, st, lv)
			if vert {
				// Upright text is trimmed along the line, which is the vhal
				// feature's job; the shaper only lays out horizontally, so the
				// trim the font's halt feature makes is taken from the
				// vertical advance instead (CSS Text 4 section 8.5.1).
				for _, p := range out[n0:] {
					verticalTrim(p, ps, st)
				}
			}
			a = b
		}
		return out
	}
	return c.shapeSpanRaw(out, chain, ps, x, y, text, m, size, feats, st, lv)
}

// hasWidePunct reports whether text has a character text-spacing-trim cares
// about (a quick filter so that Latin text is shaped in one piece).
func hasWidePunct(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= 0xC2 {
			r, _ := utf8.DecodeRuneInString(text[i:])
			if cjkPunct(r) != punctNone {
				return true
			}
		}
	}
	return false
}

func (c *layoutCtx) shapeSpanRaw(out []*piece, chain *fontChain, ps []byte, x, y int, text string, m []int32, size float64, feats []onefont.Feature, st *Style, lv onefont.BidiLevel) []*piece {
	rtl := lv&1 == 1
	orig := func(o int) int {
		if m == nil {
			return x + o
		}
		if o >= len(m) {
			return y
		}
		return x + int(m[o])
	}
	text = chain.substituteNBHyphen(text)
	ranges := c.ts.ranges
	emit := func(start, end, fidx, base int, gl []onefont.GlyphInfo) {
		face := chain.faces[fidx]
		fsize := chain.sizeFor(face, size)
		k := face.scale(fsize)
		p := c.p.fpool.newPiece()
		p.s, p.e, p.level, p.face, p.size, p.rtl = orig(base+start), orig(base+end), uint8(lv), face, fsize, rtl
		n := len(gl)
		p.glyphs, p.adv, p.cl = growU16(p.glyphs, n), growF64(p.adv, n), growI32(p.cl, n)
		for i := 0; i < n; i++ {
			g := &gl[i]
			p.glyphs[i] = uint16(g.Glyph)
			p.adv[i] = float64(g.AdvanceX) * k
			p.cl[i] = int32(orig(base + g.Cluster))
			if cl := int(p.cl[i]); c.ts.para != nil && cl >= 0 && cl < len(ps) && ps[cl] == '\n' {
				// A preserved line break takes no room, wherever bidi puts it.
				p.adv[i] = 0
			}
			if cl := int(p.cl[i]); cl >= 0 && cl+2 < len(ps) && ps[cl] == 0xE2 && ps[cl+1] == 0x80 && (ps[cl+2] == 0xA8 || ps[cl+2] == 0xA9) {
				// The line and paragraph separators are not drawn as the glyphs a
				// font may carry for them: they show as a space (observed in
				// browsers; they are not segment breaks in HTML, CSS Text 3
				// section 4.1.1).
				if sg := face.Face.GlyphIndex(' '); sg != 0 {
					p.glyphs[i] = uint16(sg)
					p.adv[i] = float64(face.Face.Advance(sg)) * k
				}
			}
			// Pair kerning and mark placement move a glyph without
			// changing the pen (GPOS), so they travel beside the advances.
			if g.OffsetX != 0 || g.OffsetY != 0 {
				if p.offX == nil {
					p.offX, p.offY = make([]float64, n), make([]float64, n)
				}
				p.offX[i] = float64(g.OffsetX) * k
				p.offY[i] = -float64(g.OffsetY) * k
			}
		}
		if m == nil {
			zeroMarkAdvances(p, ps, chain.anyCovers)
		}
		uprightAdvances(p, ps, st, k)
		var split []bool
		if m != nil && st.LetterSpacing != 0 {
			// Text changed in case (a small-capital sharp s becomes two letters)
			// has one source cluster but several characters, each of which takes
			// the spacing (CSS Text 3 section 8.2: after every typographic character unit).
			for i := 1; i < n; i++ {
				if gl[i].Cluster != gl[i-1].Cluster && p.cl[i] == p.cl[i-1] {
					if split == nil {
						split = make([]bool, n)
					}
					split[i] = true
				}
			}
		}
		c.spacePiece(p, ps, st, split)
		buildCuts(p)
		out = append(out, p)
	}
	segs := c.fallbackSegments(chain, text)
	if segs == nil {
		c.shapeChain(chain, -1, chain.chain, text, rtl, feats, ranges, func(start, end, fidx int, gl []onefont.GlyphInfo) { emit(start, end, fidx, 0, gl) })
		return out
	}
	for _, sg := range segs {
		sub := text[sg.Start:sg.End]
		var sranges []onefont.FeatureRange
		if len(ranges) > 0 {
			// Ranges count bytes from the start of the text given to the call.
			for _, r := range ranges {
				r.Start, r.End = r.Start-sg.Start, r.End-sg.Start
				sranges = append(sranges, r)
			}
		}
		base := sg.Start
		c.shapeChain(chain, sg.Font, chain.chain, sub, rtl, feats, sranges, func(start, end, fidx int, gl []onefont.GlyphInfo) {
			if sg.Font >= 0 {
				fidx = sg.Font
			}
			emit(start, end, fidx, base, gl)
		})
	}
	return out
}

// shapeKey names a shaping request: the chain, the single font of a fallback
// segment (-1 for the whole chain), the direction, the features and the text.
type shapeKey struct {
	chain *onefont.FallbackChain
	font  int
	rtl   bool
	fh    uint64
	text  string
	lang  string
}

type shapedRun struct {
	start, end, font int
	gl               []onefont.GlyphInfo
}

type shapeEntry struct {
	feats []onefont.Feature
	runs  []shapedRun
}

// mirrorForLTRScript returns text with its paired characters (brackets and the
// like) replaced by their mirror images when the text is set right to left
// but is written in a script that reads left to right, as under
// unicode-bidi: bidi-override. The shaper mirrors only the text of
// right-to-left scripts and of no script at all, so for Latin text set
// backwards the substitution is made here (UAX 9 rule L4). A mirror image
// that takes more bytes than the character keeps the original, so cluster
// offsets stay the same.
func mirrorForLTRScript(text string) string {
	// The first letter names the script, as the shaper picks it.
	ltr := false
	for _, r := range text {
		if r < 0x80 {
			if r|0x20 >= 'a' && r|0x20 <= 'z' {
				ltr = true
				break
			}
			continue
		}
		if isRTLNativeRune(r) {
			return text
		}
		if unicode.IsLetter(r) {
			ltr = true
			break
		}
	}
	if !ltr {
		return text
	}
	var out []byte
	for i, r := range text {
		m, ok := onefont.BidiMirror(r)
		if !ok || utf8.RuneLen(m) != utf8.RuneLen(r) {
			continue
		}
		if out == nil {
			out = []byte(text)
		}
		utf8.EncodeRune(out[i:], m)
	}
	if out == nil {
		return text
	}
	return string(out)
}

// isRTLNativeRune reports whether r belongs to a script that reads right to
// left.
func isRTLNativeRune(r rune) bool {
	switch {
	case r >= 0x0590 && r <= 0x08FF, r >= 0xFB1D && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFF,
		r >= 0x10800 && r <= 0x10FFF, r >= 0x1E800 && r <= 0x1EFFF:
		return true
	}
	return false
}

// maxShapeMemoGlyphs is how many shaped glyphs a page that is not laid out
// whole again keeps for its edits ([Page.ReleaseWorkspace]).
const maxShapeMemoGlyphs = 1 << 16

// minShapeMemo is how many texts the memo holds before a layout lets go of
// those neither it nor the layout before it set.
const minShapeMemo = 4096

// nextPass starts a layout. The memo of a larger document holds what one
// layout after another sets of it, as a change of width sets the same texts.
func (ts *textState) nextPass() {
	if len(ts.memo) >= minShapeMemo {
		ts.memo, ts.memoBefore = make(map[shapeKey]*shapeEntry, len(ts.memo)), ts.memo
	}
}

// recall is the shaped text kept for key.
func (ts *textState) recall(key shapeKey, feats []onefont.Feature) (*shapeEntry, bool) {
	e, ok := ts.memo[key]
	if !ok {
		if e, ok = ts.memoBefore[key]; ok {
			ts.memo[key] = e
		}
	}
	return e, ok && slices.Equal(e.feats, feats)
}

// shapeChain shapes text with the chain (or with one font of it) and calls
// emit for each run. The answer for a text and its settings is kept, so
// setting a label again that was set before shapes nothing: shaping is the
// same whenever the chain, text, direction and features are.
func (c *layoutCtx) shapeChain(chain *fontChain, font int, ch *onefont.FallbackChain, text string, rtl bool, feats []onefont.Feature, ranges []onefont.FeatureRange, emit func(start, end, fidx int, gl []onefont.GlyphInfo)) {
	ts := c.ts
	if rtl {
		text = mirrorForLTRScript(text)
	}
	memo := len(ranges) == 0
	// The element's language reaches the shaper for ideographic text, where
	// fonts pick regional forms by it, and for an explicit
	// font-language-override. For other scripts it is left out: with it the
	// pieces of one paragraph measure differently from the same text shaped
	// in one run, which moves generated content (quotation marks) against
	// literal text.
	lang := ts.lang
	if lang != "" && !ts.langForced && !hasIdeographs(text) && !langSelectsForms(lang) {
		lang = ""
	}
	var key shapeKey
	if memo {
		h := uint64(14695981039346656037)
		for _, f := range feats {
			h = (h ^ uint64(f.Tag)) * 1099511628211
			h = (h ^ uint64(f.Value)) * 1099511628211
		}
		key = shapeKey{chain: ch, font: font, rtl: rtl, fh: h, text: text, lang: lang}
		if e, ok := ts.recall(key, feats); ok {
			for i := range e.runs {
				r := &e.runs[i]
				emit(r.start, r.end, r.font, r.gl)
			}
			return
		}
	}
	dir := onefont.DirectionLTR
	if rtl {
		dir = onefont.DirectionRTL
	}
	opts := []onefont.ShapeOption{onefont.WithDirection(dir)}
	if lang != "" {
		opts = append(opts, onefont.WithLanguage(lang))
	}
	if len(feats) > 0 {
		opts = append(opts, onefont.WithFeatures(feats...))
	}
	if len(ranges) > 0 {
		opts = append(opts, onefont.WithFeatureRanges(ranges...))
	}
	if font >= 0 {
		ch = onefont.NewFallbackChain(ch.Font(font))
	}
	ts.shaped++
	var ent *shapeEntry
	ok := memo
	if memo {
		ent = &shapeEntry{feats: slices.Clone(feats)}
	}
	for run, err := range ch.ShapeRuns(ts.shaper, text, opts...) {
		if err != nil || run.Run == nil {
			ok = false
			break
		}
		n := run.Run.Len()
		var gl []onefont.GlyphInfo
		if memo {
			gl = make([]onefont.GlyphInfo, 0, n)
		} else {
			gl = ts.glyphBuf[:0]
		}
		for i := 0; i < n; i++ {
			gl = append(gl, run.Run.At(i))
		}
		if memo {
			ent.runs = append(ent.runs, shapedRun{run.Start, run.End, run.Font, gl})
			ts.memoGlyphs += n
		} else {
			ts.glyphBuf = gl[:0]
		}
		emit(run.Start, run.End, run.Font, gl)
	}
	if memo && ok {
		if ts.memo == nil {
			ts.memo = make(map[shapeKey]*shapeEntry)
		}
		ts.memo[key] = ent
	}
}

func growU16(s []uint16, n int) []uint16 {
	if cap(s) < n {
		return make([]uint16, n, n+n/2+4)
	}
	return s[:n]
}

func growF64(s []float64, n int) []float64 {
	if cap(s) < n {
		return make([]float64, n, n+n/2+4)
	}
	return s[:n]
}

func growI32(s []int32, n int) []int32 {
	if cap(s) < n {
		return make([]int32, n, n+n/2+4)
	}
	return s[:n]
}

// spacePiece adds letter-spacing and word-spacing (CSS Text 3 section 8).
func (c *layoutCtx) spacePiece(p *piece, ps []byte, st *Style, split []bool) {
	if st.LetterSpacing == 0 && st.WordSpacing == 0 {
		return
	}
	seen := map[int32]bool{}
	n := len(p.adv)
	for i := range p.adv {
		cl := p.cl[i]
		first := !seen[cl] || split != nil && split[i]
		seen[cl] = true
		if st.LetterSpacing != 0 && first {
			// Cursive letters keep their connections, so they take no
			// spacing between them (CSS Text 4 section 8.2.1).
			// A preserved line break and the character before it end a
			// line, where no spacing is added (section 8.2).
			r, _ := utf8.DecodeRune(ps[min(int(cl), len(ps)):])
			if !isCursive(r) && r != '\n' && !isBidiControlRune(r) {
				// The spacing follows the whole character unit, marks and
				// all: spacing before a mark would push it off its base
				// (CSS Text 3 section 8.2). It goes
				// on the last glyph of the cluster, after the glyphs that
				// position over the base.
				at := i
				for at+1 < n && p.cl[at+1] == cl && !(split != nil && split[at+1]) {
					at++
				}
				// The next character in reading order starts the next cluster
				// along the glyph array, or the one before it in a right-to-left
				// piece.
				nx := p.e
				if !p.rtl && at+1 < n {
					nx = int(p.cl[at+1])
				} else if p.rtl && i > 0 {
					nx = int(p.cl[i-1])
				}
				if !extendsCluster(ps[min(nx, len(ps)):]) {
					p.adv[at] += st.LetterSpacing
				}
			}
		}
		if st.WordSpacing != 0 && first && int(cl) < len(ps) && (ps[cl] == ' ' || ps[cl] == 0xC2 && int(cl)+1 < len(ps) && ps[cl+1] == 0xA0) {
			p.adv[i] += st.WordSpacing
		}
	}
}

// buildCuts computes the logical cumulative advance at every cluster start.
func buildCuts(p *piece) {
	sc := cutScratchPool.Get().(*cutScratch)
	defer cutScratchPool.Put(sc)
	n := len(p.glyphs)
	p.order = clusterOrder(p.cl[:min(n, len(p.cl))])
	cl := sc.cl[:0]
	// While the offsets only grow, a new offset is never one seen before. The
	// first one that goes back builds an index, so a long run of glyphs whose
	// clusters are out of order is still linear.
	var idx map[int32]int
	add := func(off int32, w float64) {
		if k := len(cl); k > 0 && cl[k-1].off == off {
			cl[k-1].w += w
			return
		} else if k == 0 || (idx == nil && off > cl[k-1].off) {
			cl = append(cl, cutAcc{off, w})
			return
		}
		if idx == nil {
			idx = make(map[int32]int, len(cl)*2)
			for i, c := range cl {
				idx[c.off] = i
			}
		}
		if i, ok := idx[off]; ok {
			cl[i].w += w
			return
		}
		idx[off] = len(cl)
		cl = append(cl, cutAcc{off, w})
	}
	if p.rtl {
		for i := n - 1; i >= 0; i-- {
			add(p.cl[i], p.adv[i])
		}
	} else {
		for i := 0; i < n; i++ {
			add(p.cl[i], p.adv[i])
		}
	}
	slices.SortStableFunc(cl, func(a, b cutAcc) int { return int(a.off) - int(b.off) })
	sc.cl = cl[:0]
	x := 0.0
	p.cuts = slices.Grow(p.cuts[:0], len(cl))
	for _, c := range cl {
		p.cuts = append(p.cuts, cut{c.off, x})
		x += c.w
	}
	p.cuts = append(p.cuts, cut{int32(p.e), x})
	p.width = x
	if len(p.cuts) > 1 && p.cuts[0].off > int32(p.s) {
		p.cuts[0].off = int32(p.s)
	}
	if len(p.cuts) == 1 {
		p.cuts = append(p.cuts[:0], cut{int32(p.s), 0}, cut{int32(p.e), x})
	}
}

type cutAcc struct {
	off int32
	w   float64
}

// cutScratch is the working memory of buildCuts.
type cutScratch struct{ cl []cutAcc }

var cutScratchPool = sync.Pool{New: func() any { return new(cutScratch) }}

// metricsFor returns the line-relevant metrics of a style's primary font.
func (c *layoutCtx) metricsFor(st *Style) fontMetrics {
	chain := c.fonts.resolve(st)
	m := chain.metrics(st.FontSize)
	if c.frame.flow() == flowVLR {
		// In vertical-lr the frame's block start is on the left, the side
		// where descenders go, so a line is laid out with the font's under
		// side first (CSS Writing Modes 4 section 6.2).
		m.ascent, m.descent, m.under = m.descent, m.ascent, true
	}
	return m
}

// lineHeightOf returns the used line-height of a style given its metrics.
func lineHeightOf(st *Style, m fontMetrics) float64 {
	if st.LineHeightNormal {
		return m.ascent + m.descent + m.lineGap
	}
	// Used line heights are cut to 1/64 px (observed in browsers). The
	// cascade serializes a unitless line-height to six digits, so a product
	// that is a whole number of 64ths in exact arithmetic may land a hair
	// below it; the small allowance puts it back.
	return math.Floor(float64(st.LineHeight*64)+0.02) / 64
}

// textFlags packs the state recorded before a text item (see textSourceMap).
func textFlags(prevLetter, prevSpace bool) uint8 {
	var f uint8
	if prevLetter {
		f |= 1
	}
	if prevSpace {
		f |= 2
	}
	return f
}

// textSourceMap maps each byte of the collapsed, transformed string of one
// text node to the UTF-16 offset in the node's data of the character it came
// from. flags is the state recorded when the paragraph was built.
func textSourceMap(data string, st *Style, flags uint8) []int32 {
	prevLetter, prevSpace := flags&1 != 0, flags&2 != 0
	var tm []int32
	tx := transformText(data, xformOf(st), &prevLetter, &tm)
	var cm []int32
	collapseTextMap(nil, tx, st.Collapse, &prevSpace, &cm)
	// UTF-16 offset of every byte offset of data
	u16 := make([]int32, len(data)+1)
	n := int32(0)
	for i, r := range data {
		u16[i] = n
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	u16[len(data)] = n
	out := make([]int32, len(cm)+1)
	for i, c := range cm {
		out[i] = u16[tm[c]]
	}
	out[len(cm)] = n
	return out
}

// fontFeatures returns the shaping features of a style: its feature list with
// later settings of a tag replacing earlier ones, and common ligatures off
// while letter-spacing is not zero (CSS Text 3 section 8.2).
func fontFeatures(st *Style, primary *FontFace) []onefont.Feature {
	return fontFeaturesIn(st, primary, nil)
}

// fontFeaturesIn is fontFeatures with the page's font set, which holds the
// names font-variant-alternates refers to.
func fontFeaturesIn(st *Style, primary *FontFace, fs *fontSet) []onefont.Feature {
	var defaults []FontFeature
	if primary != nil {
		defaults = primary.features
	}
	vert := verticalFeatures(st)
	if len(defaults) == 0 && len(st.FontFeatures) == 0 && st.FontAlternates == "" && st.LetterSpacing == 0 && !st.FontNoKerning && !st.FontNoLigatures && !vert {
		return nil
	}
	var feats []onefont.Feature
	set := func(tag string, v uint32) {
		t := onefont.MakeTag(tag)
		for i := range feats {
			if feats[i].Tag == t {
				feats[i].Value = v
				return
			}
		}
		feats = append(feats, onefont.Feature{Tag: t, Value: v})
	}
	if vert {
		// Upright characters of a vertical line take their vertical forms
		// (CSS Writing Modes 4 section 5.1).
		set("vert", 1)
		set("vrt2", 1)
	}
	// The descriptor of the @font-face rule gives the face's defaults; the
	// style's own settings replace them tag by tag (CSS Fonts 4 section
	// 4.7), and so do letter-spacing and font-variant-ligatures.
	for _, f := range defaults {
		set(f.Tag, f.Value)
	}
	if st.FontNoKerning {
		set("kern", 0)
	}
	if st.LetterSpacing != 0 || st.FontNoLigatures {
		set("liga", 0)
		set("clig", 0)
	}
	if st.LetterSpacing != 0 {
		set("dlig", 0)
		set("hlig", 0)
	}
	if st.FontAlternates != "" && primary != nil {
		for _, f := range fs.alternateFeatures(st.FontAlternates, primary.Family) {
			set(f.Tag, f.Value)
		}
	}
	for _, f := range st.FontFeatures {
		set(f.Tag, f.Value)
	}
	return feats
}

// clusterOrder reports whether cl is sorted ascending (1), descending (-1) or
// neither (0). A run of equal values counts as both; it reports 1.
func clusterOrder(cl []int32) int8 {
	asc, desc := true, true
	for i := 1; i < len(cl) && (asc || desc); i++ {
		if cl[i] < cl[i-1] {
			asc = false
		} else if cl[i] > cl[i-1] {
			desc = false
		}
	}
	switch {
	case asc:
		return 1
	case desc:
		return -1
	}
	return 0
}

// shapingStyle reports whether two text items can be shaped as one run: every
// property that reaches the shaper is equal, so kerning and ligatures apply
// across the boundary of an inline element that changes only colours or
// decorations (observed in browsers).
func (c *layoutCtx) shapingStyle(a, b *Style) bool {
	if a == b {
		return true
	}
	// Only a language that can reach the shaper splits a run: a font-language-
	// override, or a regional ideographic language (see shapeChain). Other
	// language changes (a generated quotation mark beside literal text) must
	// not break kerning and fallback across the boundary.
	if a.FontLangOverride != b.FontLangOverride || (a.FontLangOverride == "" && (cjkRegion(a.Lang) != cjkRegion(b.Lang) || langSelectsForms(a.Lang) != langSelectsForms(b.Lang) ||
		langSelectsForms(a.Lang) && asciiLower(a.Lang) != asciiLower(b.Lang))) {
		return false
	}
	if a.FontSize != b.FontSize || a.LetterSpacing != b.LetterSpacing || a.WordSpacing != b.WordSpacing ||
		a.TextSpacingTrim != b.TextSpacingTrim || a.TextAutospace != b.TextAutospace || a.TextOrientation != b.TextOrientation {
		return false
	}
	ca, cb := c.fonts.resolve(a), c.fonts.resolve(b)
	if ca != cb || len(ca.faces) == 0 {
		return false
	}
	if c.syntheticCaps(ca, a) != CapsNormal || c.syntheticCaps(cb, b) != CapsNormal {
		return false
	}
	return slices.Equal(fontFeaturesIn(a, ca.primary, c.fonts), fontFeaturesIn(b, cb.primary, c.fonts))
}

// slicePiece returns the part of a shaped piece that covers [a, b) of the
// paragraph, or nil when it cannot be cut there. A glyph that spans the
// boundary (a ligature across two elements) belongs to the element it starts
// in, whole: later elements hold a blank glyph of no advance (observed in
// browsers).
func slicePiece(p *piece, a, b int) *piece {
	if a <= p.s && b >= p.e {
		return p
	}
	// starts are the cluster offsets in ascending order, kept on the piece:
	// a paragraph of many items is cut into pieces once per item, and sorting
	// the whole piece each time would be quadratic.
	if p.starts == nil {
		p.starts = slices.Clone(p.cl)
		slices.Sort(p.starts)
	}
	starts := p.starts
	extent := func(cl int32) (end int, glyphs int) {
		lo := sort.Search(len(starts), func(i int) bool { return starts[i] >= cl })
		hi := lo
		for hi < len(starts) && starts[hi] == cl {
			hi++
		}
		end = p.e
		if hi < len(starts) && int(starts[hi]) < end {
			end = int(starts[hi])
		}
		return end, hi - lo
	}
	// Only the glyphs whose clusters lie in [a, b), and the cluster that
	// starts before a and reaches into it, can belong to the slice; with
	// sorted clusters they are a contiguous stretch found by search.
	gLo, gHi := 0, len(p.cl)
	switch {
	case p.order == 1 && len(p.cl) > 0:
		gLo = sort.Search(len(p.cl), func(i int) bool { return int(p.cl[i]) >= a })
		if gLo > 0 {
			c0 := p.cl[gLo-1]
			gLo = sort.Search(len(p.cl), func(i int) bool { return p.cl[i] >= c0 })
		}
		gHi = sort.Search(len(p.cl), func(i int) bool { return int(p.cl[i]) >= b })
	case p.order == -1:
		gLo = sort.Search(len(p.cl), func(i int) bool { return int(p.cl[i]) < b })
		gHi = sort.Search(len(p.cl), func(i int) bool { return int(p.cl[i]) < a })
		if gHi < len(p.cl) {
			c0 := p.cl[gHi]
			gHi = sort.Search(len(p.cl), func(i int) bool { return p.cl[i] < c0 })
		}
	}
	if gHi < gLo {
		gHi = gLo
	}
	q := &piece{s: max(a, p.s), e: min(b, p.e), level: p.level, face: p.face, size: p.size, rtl: p.rtl, tcy: p.tcy}
	q.glyphs, q.adv, q.cl = make([]uint16, 0, gHi-gLo), make([]float64, 0, gHi-gLo), make([]int32, 0, gHi-gLo)
	for i := gLo; i < gHi; i++ {
		cl := p.cl[i]
		ce, ng := extent(cl)
		cs := int(cl)
		if ce <= a || cs >= b {
			continue
		}
		g, adv, ocl := p.glyphs[i], p.adv[i], cl
		if cs < a || ce > b {
			if ng != 1 {
				return nil
			}
			if cs < a {
				g, adv, ocl = uint16(p.face.Face.GlyphIndex(' ')), 0, int32(a)
			}
		}
		q.glyphs, q.adv, q.cl = append(q.glyphs, g), append(q.adv, adv), append(q.cl, ocl)
		if p.offX != nil {
			if q.offX == nil {
				q.offX, q.offY = make([]float64, len(q.glyphs)-1), make([]float64, len(q.glyphs)-1)
			}
			q.offX, q.offY = append(q.offX, p.offX[i]), append(q.offY, p.offY[i])
		} else if q.offX != nil {
			q.offX, q.offY = append(q.offX, 0), append(q.offY, 0)
		}
	}
	if len(q.glyphs) == 0 {
		return nil
	}
	buildCuts(q)
	return q
}

// shapeItems fills the pieces of every text item of a paragraph. Adjacent text
// items whose shaping style is the same, with no bytes between them, are
// shaped together so that pairs across an element boundary kern; the result
// is cut back to one piece list per item.
func (c *layoutCtx) shapeItems(pa *para, runeAt func(int) int) {
	c.ts.para = pa
	defer func() { c.ts.para = nil }()
	for i := 0; i < len(pa.items); {
		it := &pa.items[i]
		if it.kind != itText {
			i++
			continue
		}
		// extend the group over later text items
		last, k := i, i+1
		for ; k < len(pa.items); k++ {
			n := &pa.items[k]
			if n.kind == itText {
				if n.s != pa.items[last].e || !c.shapingStyle(it.st, n.st) || !sameShift(pa, i, k) || combineActive(it.st) || combineActive(n.st) {
					break
				}
				last = k
				continue
			}
			if n.kind != itOpen && n.kind != itClose {
				break
			}
			// Margin, border or padding between two texts keeps them from
			// shaping as one: letters do not join across the gap (CSS Text 3
			// section 4.4).
			if n.kind == itOpen && n.startW != 0 || n.kind == itClose && n.endW != 0 {
				break
			}
		}
		c.ts.joinBefore = joinsAcross(pa, i, -1, runeAt)
		c.ts.joinAfter = joinsAcross(pa, last, 1, runeAt)
		if last == i {
			it.pieces = c.shapePieces(pa.ps, it.s, it.e, it.st, pa.levels, runeAt, nil)
			c.ts.joinBefore, c.ts.joinAfter = false, false
			i++
			continue
		}
		whole := c.shapePieces(pa.ps, it.s, pa.items[last].e, it.st, pa.levels, runeAt, nil)
		c.ts.joinBefore, c.ts.joinAfter = false, false
		ok := true
		parts := make(map[int][]*piece)
		for j := i; j <= last && ok; j++ {
			n := &pa.items[j]
			if n.kind != itText {
				continue
			}
			for _, wp := range whole {
				if wp.e <= n.s || wp.s >= n.e {
					continue
				}
				q := slicePiece(wp, n.s, n.e)
				if q == nil {
					ok = false
					break
				}
				parts[j] = append(parts[j], q)
			}
		}
		for j := i; j <= last; j++ {
			n := &pa.items[j]
			if n.kind != itText {
				continue
			}
			if ok {
				n.pieces = parts[j]
			} else {
				n.pieces = c.shapePieces(pa.ps, n.s, n.e, n.st, pa.levels, runeAt, nil)
			}
		}
		i = last + 1
	}
}

// sameShift reports whether text items a and b sit at the same baseline shift:
// the elements around them have the same vertical-align other than baseline.
// Text shaped across a raised or lowered box would be set apart, so it is
// shaped in separate runs (CSS Text 3 section 4.4).
func sameShift(pa *para, a, b int) bool {
	for a != b {
		x, y := &pa.items[a], &pa.items[b]
		if x.parent == y.parent {
			return true
		}
		// Climb from the deeper element: parents precede their children.
		up := &a
		p := x.parent
		if y.parent > x.parent {
			up, p = &b, y.parent
		}
		if pa.items[p].st.VerticalAlign.Kind != VerticalAlignBaseline {
			return false
		}
		*up = p
	}
	return true
}

// joinsAcross reports whether the text item at index i continues, in direction
// dir (-1 before it, 1 after it), into a text item of another style without
// anything between them, where both edge letters are of a cursive script and
// share a bidi level. Such letters join although the elements are shaped
// apart (CSS Text 3 section 4.4: font changes do not break cursive joining).
func joinsAcross(pa *para, i, dir int, runeAt func(int) int) bool {
	it := &pa.items[i]
	j := i + dir
	for ; j >= 0 && j < len(pa.items); j += dir {
		n := &pa.items[j]
		if n.kind == itText {
			break
		}
		if n.kind != itOpen && n.kind != itClose || n.kind == itOpen && n.startW != 0 || n.kind == itClose && n.endW != 0 {
			return false
		}
	}
	if j < 0 || j >= len(pa.items) {
		return false
	}
	n := &pa.items[j]
	left, right := it, n
	if dir < 0 {
		left, right = n, it
	}
	if left.e != right.s || left.e <= left.s || right.e <= right.s || n.wbr || it.wbr {
		return false
	}
	l, _ := utf8.DecodeLastRune(pa.ps[left.s:left.e])
	r, _ := utf8.DecodeRune(pa.ps[right.s:right.e])
	if !isCursive(l) || !isCursive(r) {
		return false
	}
	_, ln := utf8.DecodeLastRune(pa.ps[left.s:left.e])
	return pa.levels[runeAt(left.e-ln)] == pa.levels[runeAt(right.s)]
}

// isCursive reports whether r belongs to a script whose letters join their
// neighbours: Arabic, Syriac, N'Ko, Mandaic and Mongolian.
func isCursive(r rune) bool {
	switch {
	case r >= 0x0620 && r <= 0x06D3, r >= 0x06FA && r <= 0x06FF,
		r >= 0x0700 && r <= 0x074F, r >= 0x0750 && r <= 0x077F, r >= 0x07C0 && r <= 0x07FF,
		r >= 0x0840 && r <= 0x085F, r >= 0x08A0 && r <= 0x08FF, r >= 0x1800 && r <= 0x18AF,
		r >= 0xFB50 && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFF:
		return true
	}
	return false
}

// zeroMarkAdvances gives nonspacing marks no advance when the shaper has not
// (the font has no mark positioning): each combining mark glyph sits at the
// pen of its base, as browsers do when the font's glyph classes are missing
// or incomplete.
func zeroMarkAdvances(p *piece, ps []byte, has func(rune) bool) {
	n := len(p.cl)
	if n == 0 {
		return
	}
	at := func(k int) int { // k-th glyph in logical order
		if p.rtl {
			return n - 1 - k
		}
		return k
	}
	isMark := func(r rune) bool { return unicode.In(r, unicode.Mn, unicode.Me) }
	for a := 0; a < n; {
		cl := p.cl[at(a)]
		b := a + 1
		for b < n && p.cl[at(b)] == cl {
			b++
		}
		end := p.e
		if b < n {
			end = int(p.cl[at(b)])
		}
		if int(cl) < end && end <= len(ps) {
			// The shaper may compose or reorder marks, so glyphs are not
			// matched to characters one by one: a cluster of marks only has
			// none left of its width, and one that has a base keeps the base.
			rs := []rune(string(ps[cl:end]))
			first := 0
			if !isMark(rs[0]) {
				first = 1
			}
			marks := true
			for _, r := range rs[first:] {
				marks = marks && isMark(r)
			}
			covered := false
			for _, r := range rs[first:] {
				covered = covered || has(r)
			}
			if marks {
				for k := first; k < b-a; k++ {
					gi := at(a + k)
					// A mark this face lacks but a later font in the chain has is
					// drawn from that font at the pen; one no font has keeps the
					// width of its missing-glyph box.
					if p.glyphs[gi] != 0 || covered {
						p.adv[gi] = 0
					}
				}
			}
		}
		a = b
	}
}

// shapeFractions shapes text with the frac feature switched on over each
// fraction slash (U+2044) and the digits around it, the way browsers do when
// the font has the feature, so the font's contextual rules see the whole
// fraction.
func (c *layoutCtx) shapeFractions(out []*piece, chain *fontChain, ps []byte, x, y int, text string, size float64, feats []onefont.Feature, st *Style, lv onefont.BidiLevel) []*piece {
	frac := onefont.Feature{Tag: onefont.MakeTag("frac"), Value: 1}
	var ranges []onefont.FeatureRange
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		if r != '\u2044' {
			i += n
			continue
		}
		a, b := i, i+n
		for a > 0 {
			d, dn := utf8.DecodeLastRuneInString(text[:a])
			if !unicode.IsDigit(d) {
				break
			}
			a -= dn
		}
		for b < len(text) {
			d, dn := utf8.DecodeRuneInString(text[b:])
			if !unicode.IsDigit(d) {
				break
			}
			b += dn
		}
		ranges = append(ranges, onefont.FeatureRange{Feature: frac, Start: a, End: b})
		i = b
	}
	c.ts.ranges = ranges
	out = c.shapeSpanRaw(out, chain, ps, x, y, text, nil, size, feats, st, lv)
	c.ts.ranges = nil
	return out
}

// fallbackSegments finds text where a fallback font should also take a space
// that the first font covers by itself but whose combining marks it lacks: the
// cluster fails as a whole, so it is set in the fallback font of the text
// before it when that font has the marks (observed in browsers). It returns nil
// when no run needs that; otherwise segments that tile text, with Font the
// chain index to shape the segment in, or -1 for the whole chain.
func (c *layoutCtx) fallbackSegments(chain *fontChain, text string) []onefont.FontRun {
	if len(text) < 2 || chain.chain.Len() < 2 {
		return nil
	}
	c.ts.runs = chain.chain.AppendRuns(c.ts.runs[:0], text)
	runs := c.ts.runs
	neutral := func(s string) bool {
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsPunct(r) && r > 0x7F {
				return false
			}
		}
		return true
	}
	f0 := chain.chain.Font(chain.primaryIdx)
	covered := func(f int) bool { return f < chain.nlist || f == chain.primaryIdx }
	var segs []onefont.FontRun
	changed := false
	push := func(start, end, font int) {
		if n := len(segs); n > 0 && segs[n-1].Font == font && segs[n-1].End == start && font >= 0 {
			segs[n-1].End = end
			return
		}
		segs = append(segs, onefont.FontRun{Start: start, End: end, Font: font})
	}
	for _, r := range runs {
		if covered(r.Font) {
			if n := len(segs); n > 0 && segs[n-1].Font > 0 && !covered(segs[n-1].Font) && r.Font == chain.primaryIdx && neutral(text[r.Start:r.End]) {
				// A space and marks after a fallback run: the fallback font
				// takes the cluster when it has what the first font lacks.
				ff := chain.chain.Font(segs[n-1].Font)
				join := false
				for _, x := range text[r.Start:r.End] {
					if f0.GlyphIndex(x) == 0 && ff.GlyphIndex(x) != 0 {
						join = true
					}
				}
				if join {
					segs[n-1].End = r.End
					changed = true
					continue
				}
			}
			font := -1
			if r.Font != 0 {
				font = r.Font
			}
			push(r.Start, r.End, font)
			continue
		}
		push(r.Start, r.End, r.Font)
	}
	if !changed {
		return nil
	}
	return segs
}

// shapeSpan shapes text as shapeSpanScript does, one script run at a time:
// kerning and substitution do not reach across a change of script, and a
// space or mark takes the script of the character before it (observed in
// browsers, which split text into script runs the way UAX 24 describes).
func (c *layoutCtx) shapeSpan(out []*piece, chain *fontChain, ps []byte, x, y int, text string, m []int32, size float64, feats []onefont.Feature, st *Style, lv onefont.BidiLevel) []*piece {
	carry := c.ts.carry
	if m != nil || isASCII(text) && (carry == scriptCommon || carry == "Latin") {
		return c.shapeSpanScript(out, chain, ps, x, y, text, m, size, feats, st, lv)
	}
	prev, start := carry, 0
	for i, r := range text {
		sc := scriptOf(r)
		if sc == scriptCommon {
			continue
		}
		if prev == scriptCommon {
			prev = sc
			continue
		}
		if sc != prev {
			out = c.shapeSpanScript(out, chain, ps, x+start, x+i, text[start:i], nil, size, feats, st, lv)
			start, prev = i, sc
		}
	}
	return c.shapeSpanScript(out, chain, ps, x+start, y, text[start:], nil, size, feats, st, lv)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

const scriptCommon = ""

// scriptOf returns the script name of r, or scriptCommon for characters
// that take the script around them (Common and Inherited).
func scriptOf(r rune) string {
	switch {
	case r < 0x80:
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' {
			return "Latin"
		}
		return scriptCommon
	case r >= 0xC0 && r <= 0x24F && r != 0xD7 && r != 0xF7:
		return "Latin"
	case r >= 0x2000 && r <= 0x206F:
		return scriptCommon
	}
	for name, t := range unicode.Scripts {
		if name == "Common" || name == "Inherited" {
			continue
		}
		if unicode.Is(t, r) {
			if name == "Katakana" {
				// Hiragana and Katakana share one OpenType script (kana), so
				// kerning works across them.
				return "Hiragana"
			}
			return name
		}
	}
	return scriptCommon
}

// scriptBefore returns the script of the last character before ps[s:] that
// has one, looking back over at most 256 bytes of common characters.
func scriptBefore(ps []byte, s int) string {
	// The look-back is bounded so that a long run of digits or spaces split
	// over many items costs no more than a fixed amount per item.
	for lim := s - 256; s > 0 && s > lim; {
		r, n := utf8.DecodeLastRune(ps[:s])
		if sc := scriptOf(r); sc != scriptCommon {
			return sc
		}
		s -= n
	}
	return scriptCommon
}

// specialUpper holds the characters whose upper case is more than one
// character (Unicode SpecialCasing, unconditional mappings that need no
// language), which text-transform: uppercase applies (CSS Text 3 section
// 2.1).
var specialUpper = map[rune]string{
	'ß': "SS", 'ŉ': "ʼN", 'ǰ': "J\u030c", 'ΐ': "\u0399\u0308\u0301", 'ΰ': "\u03a5\u0308\u0301",
	'և': "ԵՒ", 'ẖ': "H\u0331", 'ẗ': "T\u0308", 'ẘ': "W\u030a", 'ẙ': "Y\u030a", 'ẚ': "Aʾ",
	'ﬀ': "FF", 'ﬁ': "FI", 'ﬂ': "FL", 'ﬃ': "FFI", 'ﬄ': "FFL", 'ﬅ': "ST", 'ﬆ': "ST",
	'ﬓ': "ՄՆ", 'ﬔ': "ՄԵ", 'ﬕ': "ՄԻ", 'ﬖ': "ՎՆ", 'ﬗ': "ՄԽ",
}

// specialTitle is the title case of the same characters where it differs
// from their upper case.
var specialTitle = map[rune]string{
	'ß': "Ss", 'ﬀ': "Ff", 'ﬁ': "Fi", 'ﬂ': "Fl", 'ﬃ': "Ffi", 'ﬄ': "Ffl", 'ﬅ': "St", 'ﬆ': "St",
	'և': "Եւ", 'ŉ': "ʼN",
}

// ltLower is the Lithuanian lowercase of a capital vowel with an accent
// built in: the dot above is spelled out so the accent sits on it (Unicode
// SpecialCasing.txt). It is empty for any other character.
func ltLower(r rune) string {
	switch r {
	case 0xCC:
		return "i̇̀"
	case 0xCD:
		return "i̇́"
	case 0x128:
		return "i̇̃"
	}
	return ""
}

// moreAbove reports whether r is a combining mark that sits above its base
// (canonical combining class 230), the condition of the Lithuanian rules.
func moreAbove(r rune) bool {
	switch {
	case r >= 0x300 && r <= 0x314, r >= 0x33D && r <= 0x344, r == 0x346,
		r >= 0x34A && r <= 0x34C, r >= 0x350 && r <= 0x352, r == 0x357,
		r == 0x35B, r >= 0x363 && r <= 0x36F:
		return true
	}
	return false
}

// afterSoftDotted reports whether the character before s[i] is a letter whose
// dot a following U+0307 repeats.
func afterSoftDotted(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return r == 'i' || r == 'j' || r == 0x12F
}

// hasIdeographs reports whether text holds a Han, kana or Hangul character.
func hasIdeographs(text string) bool {
	for _, r := range text {
		if r >= 0x1100 && (r <= 0x11FF || r >= 0x2E80 && r <= 0xD7AF || r >= 0xF900 && r <= 0xFAFF || r >= 0xFF00 && r <= 0xFFEF || r >= 0x20000 && r <= 0x3FFFF) {
			return true
		}
	}
	return false
}
