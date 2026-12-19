package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// fontMetrics answers the cascade's questions about the font-relative units
// ex, ch, cap and ic (CSS Values 4 section 6.1.1) from the faces the page
// uses: the primary font of the query, as text layout resolves it. A query
// carries no font size, so the answers are measured at a large size and given
// back in em.
func (p *Page) fontMetrics(q onehtml.FontQuery) onehtml.FontMetrics {
	fs := p.fonts
	if fs == nil {
		return onehtml.FontMetrics{}
	}
	const probe = 1000
	st := NewStyle()
	st.FontFamily = append([]string(nil), q.Families...)
	if q.Weight > 0 {
		st.FontWeight = q.Weight
	}
	switch s := q.Style; {
	case s == "italic":
		st.FontStyle = FontStyleItalic
	case hasPrefix(s, "oblique"):
		st.FontStyle = FontStyleOblique
		st.FontObliqueAngle = parseObliqueAngle(s)
	}
	if q.Stretch > 0 {
		st.FontStretch = q.Stretch
	}
	st.FontSize = probe
	chain := fs.resolve(st)
	if chain.primary == nil {
		return onehtml.FontMetrics{}
	}
	m := chain.metrics(probe)
	out := onehtml.FontMetrics{
		XHeight:     m.xHeight / probe,
		ZeroAdvance: m.zeroAdvance / probe,
		CapHeight:   m.capHeight / probe,
	}
	if adv, ok := uprightZeroAdvance(chain, q, probe, m); ok {
		out.ZeroAdvance = adv / probe
	}
	if pf := chain.primary; pf.Face.GlyphIndex(0x6C34) != 0 {
		g := pf.Face.GlyphIndex(0x6C34)
		out.IdeographAdvance = float64(pf.Face.Advance(g)) * pf.scale(chain.sizeFor(pf, probe)) / probe
	}
	return out
}

// uprightZeroAdvance returns the advance of "0" along the column when the
// query names a vertical writing mode with upright glyphs: ch is measured
// there, so it is the glyph's vertical advance, or the font height when the
// face has no vertical metrics (CSS Values 4 section 6.1.1; the same advance
// the line layout gives upright text).
func uprightZeroAdvance(chain *fontChain, q onehtml.FontQuery, size float64, m fontMetrics) (float64, bool) {
	st := NewStyle()
	st.WritingMode = parseWritingMode(q.WritingMode)
	switch q.TextOrientation {
	case "upright":
		st.TextOrientation = TextOrientationUpright
	case "sideways":
		st.TextOrientation = TextOrientationSideways
	}
	if !verticalFeatures(st) || !uprightRune('0', st.TextOrientation) {
		return 0, false
	}
	pf := chain.primary
	if pf == nil || pf.Face == nil {
		return 0, false
	}
	g := pf.Face.GlyphIndex('0')
	if g == 0 {
		return 0, false
	}
	if u, ok := pf.vertical().verticalAdvance(uint16(g)); ok {
		return u * pf.scale(chain.sizeFor(pf, size)), true
	}
	return m.ascent + m.descent, true
}
