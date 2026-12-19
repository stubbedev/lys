package onerender

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// TextSpacingTrim is the computed text-spacing-trim (CSS Text 4 section
// 8.5). Only the values that change what is set within a line are told
// apart: space-all, trim-all and the rest, which behave as normal.
type TextSpacingTrim uint8

// The text-spacing-trim behaviours.
const (
	// TextSpacingTrimNormal trims fullwidth punctuation next to other punctuation. It
	// stands for normal, space-first, trim-start, trim-both and auto: the
	// line-edge parts of those values are not implemented.
	TextSpacingTrimNormal TextSpacingTrim = iota
	// TextSpacingTrimSpaceAll sets every fullwidth punctuation glyph fullwidth.
	TextSpacingTrimSpaceAll
	// TextSpacingTrimAll is normal plus the marks at the start and end of the
	// text: it trims them as well as those beside other punctuation.
	TextSpacingTrimAll
)

func parseSpacingTrim(v string) TextSpacingTrim {
	switch asciiLower(trimSpace(v)) {
	case "space-all":
		return TextSpacingTrimSpaceAll
	case "trim-all":
		return TextSpacingTrimAll
	}
	return TextSpacingTrimNormal
}

type punctClass uint8

const (
	punctNone punctClass = iota
	punctOpening
	punctClosing
	punctMiddle
)

// cjkPunct classifies a character for text-spacing-trim (CSS Text 4 section
// 8.5.2): fullwidth opening and closing punctuation are the Ps and Pe
// characters of CJK Symbols and Punctuation and of the fullwidth forms; the
// ideographic comma and full stop and the fullwidth comma and full stop count
// as closing, and the middle dots and fullwidth colon and semicolon as middle
// dots (the conventions for Japanese).
func cjkPunct(r rune) punctClass {
	if r < 0x2000 {
		if r == 0xB7 {
			return punctMiddle
		}
		return punctNone
	}
	switch r {
	case 0x2027, 0x30FB, 0xFF1A, 0xFF1B:
		return punctMiddle
	case 0x3001, 0x3002, 0xFF0C, 0xFF0E:
		return punctClosing
	}
	if r >= 0x3000 && r <= 0x303F || r >= 0xFF01 && r <= 0xFF60 {
		switch {
		case unicode.Is(unicode.Ps, r):
			return punctOpening
		case unicode.Is(unicode.Pe, r):
			return punctClosing
		}
	}
	return punctNone
}

// trimHalf reports whether the punctuation at ps[o] is set half-width
// because of its neighbours (CSS Text 4 section 8.5.1): an opening mark after
// another opening mark, a middle dot, an ideographic space, a closing mark or
// any Ps character; a closing mark before another closing mark, a middle dot,
// an ideographic space or any Pe character.
func trimHalf(ps []byte, o int, mode TextSpacingTrim) bool {
	r, n := utf8.DecodeRune(ps[o:])
	cls := cjkPunct(r)
	if cls == punctNone || mode == TextSpacingTrimSpaceAll {
		return false
	}
	switch cls {
	case punctOpening:
		if o == 0 {
			// trim-all also trims the mark at the start of the text; it
			// does not trim isolated marks inside it (observed in browsers).
			return mode == TextSpacingTrimAll
		}
		p, _ := utf8.DecodeLastRune(ps[:o])
		pc := cjkPunct(p)
		return pc != punctNone || p == 0x3000 || unicode.Is(unicode.Ps, p)
	case punctClosing:
		if o+n >= len(ps) {
			return mode == TextSpacingTrimAll
		}
		nx, _ := utf8.DecodeRune(ps[o+n:])
		nc := cjkPunct(nx)
		return nc == punctClosing || nc == punctMiddle || nx == 0x3000 || unicode.Is(unicode.Pe, nx)
	}
	return false
}

// haltFeatures is the feature list of a trimmed punctuation glyph: the
// OpenType halt feature, which the spec names for the half-width forms.
func haltFeatures(feats []onefont.Feature) []onefont.Feature {
	out := append([]onefont.Feature(nil), feats...)
	return append(out, onefont.Feature{Tag: onefont.MakeTag("halt"), Value: 1})
}

// closingTrail records the half of a fullwidth closing punctuation mark that
// text-spacing-trim lets a line drop when the mark ends the line and the line
// would not otherwise fit (CSS Text 4 section 8.5: normal). The hanging part
// counts as trailing space: a line may end with it past the edge.
func (c *layoutCtx) closingTrail(pa *para, it *item, a *atom) {
	if a.kind != aText || a.p == nil || a.e <= a.s || it.st == nil || it.st.TextSpacingTrim != TextSpacingTrimNormal {
		return
	}
	r, n := utf8.DecodeLastRune(pa.ps[a.s:a.e])
	if r < 0x2000 || cjkPunct(r) != punctClosing || trimHalf(pa.ps, a.e-n, TextSpacingTrimNormal) {
		return
	}
	adv := a.p.xAt(a.e) - a.p.xAt(a.e-n)
	if t := a.p.face.haltTrim(r, a.p.size, adv); t > 0 {
		a.trail += t
	}
}

// haltTrim returns how much narrower the character is with the halt feature
// than its advance adv at the given size, in px, or 0 when the font has none.
func (ff *FontFace) haltTrim(r rune, size, adv float64) float64 {
	units, ok := ff.halt[r]
	if !ok {
		units = -1
		run, err := onefont.Shape(string(r), ff.Face, onefont.WithFeatures(onefont.Feature{Tag: onefont.MakeTag("halt"), Value: 1}))
		if err == nil && run.Len() == 1 {
			units = float64(run.At(0).AdvanceX)
		}
		if ff.halt == nil || len(ff.halt) > 256 {
			ff.halt = map[rune]float64{}
		}
		ff.halt[r] = units
	}
	if units < 0 {
		return 0
	}
	t := adv - float64(float64(units)*ff.scale(size))
	if t < 0.01 {
		return 0
	}
	return t
}

// substituteNBHyphen shows the non-breaking hyphen U+2011 as the hyphen
// U+2010 when no font of the chain has a glyph for it but one has the hyphen
// (observed in browsers: it takes the hyphen's width). Both are three bytes,
// so offsets are unchanged.
func (c *fontChain) substituteNBHyphen(text string) string {
	if !strings.Contains(text, "\u2011") {
		return text
	}
	has := func(r rune) bool {
		for _, ff := range c.faces {
			if ff.Face.GlyphIndex(r) != 0 && (len(ff.ranges) == 0 || rangesContain(ff.ranges, r)) {
				return true
			}
		}
		return false
	}
	if has(0x2011) || !has(0x2010) {
		return text
	}
	return strings.ReplaceAll(text, "\u2011", "\u2010")
}

// haltTrimUnits returns how many font units narrower the character's glyph is
// with the halt feature than without it, or 0 when the font has no such form.
func (ff *FontFace) haltTrimUnits(r rune) float64 {
	units, ok := ff.haltU[r]
	if !ok {
		var plain, half float64
		if run, err := onefont.Shape(string(r), ff.Face); err == nil && run.Len() == 1 {
			plain = float64(run.At(0).AdvanceX)
		}
		if run, err := onefont.Shape(string(r), ff.Face, onefont.WithFeatures(onefont.Feature{Tag: onefont.MakeTag("halt"), Value: 1})); err == nil && run.Len() == 1 {
			half = float64(run.At(0).AdvanceX)
		}
		if half > 0 && plain > half {
			units = plain - half
		}
		if ff.haltU == nil || len(ff.haltU) > 256 {
			ff.haltU = map[rune]float64{}
		}
		ff.haltU[r] = units
	}
	return units
}

// verticalTrim shortens the vertical advance of each upright glyph of p by
// the amount the font's halt form saves, and lifts an opening mark by the
// same amount so its ink stays at the end of the cell that remains (CSS Text
// 4 section 8.5.1, vertical text).
func verticalTrim(p *piece, ps []byte, st *Style) {
	k := p.face.scale(p.size)
	for i := range p.glyphs {
		cl := int(p.cl[i])
		if cl < 0 || cl >= len(ps) {
			continue
		}
		r, _ := utf8.DecodeRune(ps[cl:])
		if !uprightRune(r, st.TextOrientation) {
			continue
		}
		t := float64(p.face.haltTrimUnits(r) * k)
		if t <= 0 || t >= p.adv[i] {
			continue
		}
		p.adv[i] -= t
		if cjkPunct(r) == punctOpening {
			if p.offX == nil {
				p.offX, p.offY = make([]float64, len(p.glyphs)), make([]float64, len(p.glyphs))
			}
			p.offY[i] -= t
		}
	}
	buildCuts(p)
}
