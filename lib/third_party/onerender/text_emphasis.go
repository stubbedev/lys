package onerender

import (
	"math"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Emphasis marks (CSS Text Decoration 3 section 3): a small mark drawn next
// to every typographic character of the text, over it (or under it) in
// horizontal text, right or left of it in vertical text.

// EmphasisSkip is the set of characters text-emphasis-skip leaves unmarked.
type EmphasisSkip uint8

// The characters text-emphasis-skip can leave unmarked.
const (
	// EmphasisSkipSpaces leaves spaces, separators and control characters
	// unmarked.
	EmphasisSkipSpaces EmphasisSkip = 1 << iota
	// EmphasisSkipPunctuation leaves punctuation unmarked.
	EmphasisSkipPunctuation
	// EmphasisSkipSymbols leaves symbols unmarked.
	EmphasisSkipSymbols
	// EmphasisSkipNarrow leaves characters unmarked that are not fullwidth.
	EmphasisSkipNarrow
)

// EmphasisSpec is the computed text-emphasis of an element. The zero value
// draws no marks.
type EmphasisSpec struct {
	// Mark is the text of the mark drawn beside each character: the shape
	// keyword's character, or the string the style gave. Empty means
	// text-emphasis-style: none.
	Mark string
	// Color is text-emphasis-color; HasColor false means currentcolor, the
	// element's own text colour.
	Color    Color
	HasColor bool
	// Under puts the marks under the text instead of over it; Left puts them
	// left of vertical text instead of right of it.
	Under, Left bool
	// Skip is text-emphasis-skip, which characters get no mark. Its zero
	// value skips nothing; the computed default is spaces and punctuation.
	Skip EmphasisSkip
	// auto is text-emphasis-position: auto, which resolveAuto settles once
	// the element's language is known.
	auto bool
}

// emphasisShapes are the marks of the shape keywords in horizontal text
// (filled, open) as CSS Text Decoration 3 section 3.1 lists them.
var emphasisShapes = map[string][2]string{
	"dot":           {"\u2022", "\u25E6"},
	"circle":        {"\u25CF", "\u25CB"},
	"double-circle": {"\u25C9", "\u25CE"},
	"triangle":      {"\u25B2", "\u25B3"},
	"sesame":        {"\uFE45", "\uFE46"},
}

// parseEmphasisStyle reads text-emphasis-style: none, a fill and shape
// keyword in either order, or a string. A fill alone means a circle, in
// vertical text a sesame; a shape alone means filled. ok is false for a
// value that is none or invalid.
func parseEmphasisStyle(v string, vertical bool) (mark string, ok bool) {
	v = trimSpace(v)
	if v == "" || asciiLower(v) == "none" {
		return "", false
	}
	if v[0] == '"' || v[0] == '\'' {
		s, n, good := readCSSString(v)
		if !good || trimSpace(v[n:]) != "" || s == "" {
			return "", false
		}
		return s, true
	}
	fill, shape := "", ""
	for _, w := range splitSpaces(v) {
		switch w = asciiLower(w); w {
		case "filled", "open":
			if fill != "" {
				return "", false
			}
			fill = w
		default:
			if _, known := emphasisShapes[w]; !known || shape != "" {
				return "", false
			}
			shape = w
		}
	}
	if fill == "" && shape == "" {
		return "", false
	}
	if shape == "" {
		shape = "circle"
		if vertical {
			shape = "sesame"
		}
	}
	m := emphasisShapes[shape]
	if fill == "open" {
		return m[1], true
	}
	return m[0], true
}

// parseEmphasisPosition reads text-emphasis-position: over or under with
// right or left, in either order (the horizontal pair decides nothing in
// vertical text and the vertical one nothing in horizontal text).
func parseEmphasisPosition(v string) (under, left bool) {
	var sawVert bool
	for _, w := range splitSpaces(v) {
		switch asciiLower(w) {
		case "over":
			sawVert = true
		case "under":
			under, sawVert = true, true
		case "left":
			left = true
		}
	}
	if !sawVert {
		// left or right alone is not a valid position; the default stays
		// (observed in browsers).
		return false, false
	}
	return
}

// parseEmphasisSkip reads text-emphasis-skip (CSS Text Decoration 4 section
// 3.1): none, or any of spaces, punctuation, symbols and narrow.
func parseEmphasisSkip(v string) EmphasisSkip {
	var s EmphasisSkip
	for _, w := range splitSpaces(v) {
		switch asciiLower(w) {
		case "spaces":
			s |= EmphasisSkipSpaces
		case "punctuation":
			s |= EmphasisSkipPunctuation
		case "symbols":
			s |= EmphasisSkipSymbols
		case "narrow":
			s |= EmphasisSkipNarrow
		}
	}
	return s
}

// emphasisFromLonghands reads the text-emphasis properties of one style.
// get reads a computed value by name. The text-emphasis shorthand reaches us
// unexpanded, so its style and colour fill in the longhands that are still
// at their initial values (an explicit longhand wins; the cascade does not
// tell us which of the two came last).
func emphasisFromLonghands(get func(string) string, vertical bool) EmphasisSpec {
	var e EmphasisSpec
	styleV, colorV := get("text-emphasis-style"), get("text-emphasis-color")
	if sh := trimSpace(get("text-emphasis")); sh != "" {
		var sty, col string
		for _, w := range fieldsTop(sh) {
			if isEmphasisStyleWord(w) {
				if sty != "" {
					sty += " "
				}
				sty += w
			} else if col == "" {
				col = w
			}
		}
		if trimSpace(styleV) == "none" || styleV == "" {
			styleV = sty
		}
		if trimSpace(colorV) == "currentcolor" || colorV == "" {
			if col != "" {
				colorV = col
			}
		}
	}
	if m, ok := parseEmphasisStyle(styleV, vertical); ok {
		e.Mark = m
	}
	if c := trimSpace(colorV); c != "" && asciiLower(c) != "currentcolor" {
		// The shorthand's colour is written text (a name, a hex colour);
		// the longhand's is the computed form. cssColor reads both.
		if col, ok := cssColor(c, Color{}); ok {
			e.Color, e.HasColor = col, true
		}
	}
	pos := get("text-emphasis-position")
	e.Under, e.Left = parseEmphasisPosition(pos)
	e.auto = hasWord(asciiLower(pos), "auto")
	e.Skip = parseEmphasisSkip(get("text-emphasis-skip"))
	return e
}

// emphasisOf computes an element's emphasis. The text-emphasis shorthand
// reaches us unexpanded and only on the element that wrote it, so an element
// that declares neither the shorthand nor a longhand takes its parent's
// style and colour here instead of the longhands' inherited initial values.
func emphasisOf(cs *onehtml.ComputedStyle, parent *Style, vertical bool) EmphasisSpec {
	e := emphasisFromLonghands(cs.Get, vertical)
	if parent == nil || trimSpace(cs.Get("text-emphasis")) != "" {
		return e
	}
	declared := func(name string) bool {
		src, ok := cs.Source(name)
		return ok && !src.Initial && !src.Inherited
	}
	if !declared("text-emphasis-style") {
		e.Mark = parent.Emph.Mark
	}
	if !declared("text-emphasis-color") {
		e.Color, e.HasColor = parent.Emph.Color, parent.Emph.HasColor
	}
	return e
}

func isEmphasisStyleWord(w string) bool {
	if w == "" {
		return false
	}
	if w[0] == '"' || w[0] == '\'' {
		return true
	}
	switch w = asciiLower(w); w {
	case "none", "filled", "open":
		return true
	}
	_, ok := emphasisShapes[w]
	return ok
}

// canTakeEmphasis reports whether the character at the start of s gets a
// mark under skip (CSS Text Decoration 3 section 3.2 and CSS Text Decoration 4 section
// 3.1: control characters never do; spaces, punctuation and the rest only
// when text-emphasis-skip does not leave them out).
func canTakeEmphasis(s string, skip EmphasisSkip) bool {
	r, _ := utf8.DecodeRuneInString(s)
	switch {
	case unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError:
		return false
	case unicode.Is(unicode.Z, r):
		return skip&EmphasisSkipSpaces == 0
	case unicode.Is(unicode.P, r):
		return skip&EmphasisSkipPunctuation == 0
	case unicode.Is(unicode.S, r):
		return skip&EmphasisSkipSymbols == 0
	}
	if skip&EmphasisSkipNarrow != 0 && r < 0x2E80 {
		return false
	}
	return true
}

// emphasisReach is how far a style's marks reach beyond the inline box on the
// side they are drawn, for text whose font has metrics m: what an annotation
// of the same text at half the size would reach (CSS Text Decoration 3
// section 3.3). Over the text it reaches into the box by as much as a ruby
// annotation does, and a content area taller than the em leaves part of its
// height free; under the text it reaches into the box by a pixel when the
// base's content area is taller than its em.
func (c *layoutCtx) emphasisReach(st *Style, m fontMetrics, under bool) float64 {
	if st.Emph.Mark == "" {
		return 0
	}
	mm := c.p.fonts.resolve(st).metrics(st.FontSize / 2)
	ho := mm.ascent + mm.descent
	if under {
		if m.ascent+m.descent > st.FontSize+0.01 {
			ho--
		}
		return math.Max(0, ho)
	}
	overlap := math.Max(1, math.Round(m.ascent-float64(0.8*st.FontSize)))
	if c.frame.flow() == flowVLR && m.ascent+m.descent <= st.FontSize+0.01 {
		// Marks on the left of vertical-lr text reach into no part of the
		// box of a font whose content area is no taller than its em (observed in
		// browsers).
		overlap = 0
	}
	free := 0.0
	if d := ho - float64(st.FontSize/2); d > 1 {
		free = d + 2
	}
	return math.Max(0, ho-overlap-free)
}

// emphasisRoom grows an inline box's leaded ascent a (or descent d, for marks
// under the text) to hold its marks. They sit outside the inline box with its
// half-leading, where a ruby annotation would, so the room they need is added
// to the leaded box and the leading does not absorb it. A box whose font's
// content area is taller than its leaded box also keeps room for the marks
// beyond that content area (CSS Text Decoration 3 section 3.3).
func emphasisRoom(a, d float64, m fontMetrics, under bool, extent, outside float64) (float64, float64) {
	if under {
		return a, math.Max(d+extent, m.descent+outside)
	}
	return math.Max(a+extent, m.ascent+outside), d
}

// emphasisOutside is how far marks reach beyond the font's content area, for
// boxes whose leading is smaller than that area: one pixel less than the
// marks' height over the text of the block itself, and one more in vertical
// text (heights observed in browsers).
func (c *layoutCtx) emphasisOutside(st *Style, under bool) float64 {
	if st.Emph.Mark == "" {
		return 0
	}
	mm := c.p.fonts.resolve(st).metrics(st.FontSize / 2)
	ext := mm.ascent + mm.descent
	if (!under || c.frame.Vertical()) && ext >= 1 {
		ext--
	}
	if c.frame.Vertical() && ext >= 1 {
		ext--
	}
	return ext
}

// paintEmphasis draws the emphasis marks of a text fragment whose line runs
// left to right: one mark centred on each typographic character, outside
// the font's content area, over it or under it (CSS Text Decoration 3
// section 3.2). textColor is the colour the text itself is drawn in, which
// marks without a colour of their own take.
func (q *painter) paintEmphasis(op *paintOp, base float64, met fontMetrics, textColor Color, keepLo, keepHi float64) {
	f := op.f
	st := f.Box.Style
	e := &st.Emph
	ms := *st
	ms.FontSize = st.FontSize / 2
	mr := q.shapeEllipsis(e.Mark, &ms)
	if mr == nil || len(mr.Glyphs) == 0 {
		return
	}
	mm := q.p.fonts.resolve(&ms).metrics(ms.FontSize)
	var markW float64
	for _, a := range mr.Advances {
		markW += a
	}
	// CSS Text Decoration 3 section 3.2: marks are placed as ruby
	// annotations would be, outside the inline box with its half-leading, and
	// reaching into it as far as an annotation does.
	lead, trail := leadingAD(met, lineHeightOf(st, met))
	overlap := math.Max(1, math.Round(met.ascent-float64(0.8*st.FontSize)))
	baseline := base - lead + overlap - mm.descent
	underOverlap := 0.0
	if met.ascent+met.descent > st.FontSize+0.01 {
		underOverlap = 1
	}
	if e.Under {
		baseline = base + trail - underOverlap + mm.ascent
	}
	// Ruby annotations on the side the marks are on sit nearer the base: the
	// marks go outside them (CSS Text Decoration 3 section 3.2).
	if st.WritingMode == WritingModeHorizontalTb {
		if e.Under {
			if ext := rubyAnnotationExtent(f, true); ext > 0 {
				baseline += math.Max(0, ext-underOverlap)
			}
		} else {
			if ext := rubyAnnotationExtent(f, false); ext > 0 {
				// The annotation reaches into the base by the overlap.
				baseline -= math.Max(0, ext-overlap)
			}
		}
	}
	col := textColor
	if e.HasColor {
		col = e.Color
	}
	node := f.Node
	l := q.l
	vertical := st.WritingMode.Vertical() && !(st.WritingMode.flow() == flowSLR) && emphasisUpright(e.Mark, st.TextOrientation)
	n := 0
	pen := op.x
	for _, r := range f.Runs {
		x := 0.0
		for i := 0; i < len(r.Glyphs); {
			j, w := i, 0.0
			for j < len(r.Glyphs) && r.Clusters[j] == r.Clusters[i] {
				w += r.Advances[j]
				j++
			}
			at := x
			if r.OffsetX != nil {
				at += r.OffsetX[i]
			}
			// Characters that text-overflow cut away carry no marks, and the
			// string that replaces them none either.
			cut := x < keepLo-1e-6 || x+w > keepHi+1e-6
			x += w
			c := r.Clusters[i]
			i = j
			if cut || w <= 0 || c < 0 || c >= len(f.Text) || !canTakeEmphasis(f.Text[c:], e.Skip) {
				continue
			}
			xs, cl := q.pool.glyphBufs(len(mr.Glyphs))
			mx := 0.0
			for k := range mr.Glyphs {
				xs[k] = mx
				mx += mr.Advances[k]
				cl[k] = int32(mr.Clusters[k])
			}
			ox := pen + at + float64(w/2) - float64(markW/2)
			turned := false
			if vertical {
				// Marks in a vertical line stand upright whatever
				// text-orientation says (CSS Text Decoration 3 section
				// 3.2): the line is turned, so each mark is turned back
				// about the middle of its em box.
				turned = l.PushTransform(q.uid(node, partTextTurn, 1<<24+n), uprightMatrix(ox+float64(markW/2), baseline-float64((mm.ascent-mm.descent)/2))) == nil
			}
			l.DrawGlyphRun(q.uid(node, partEmphasis, n), GlyphRunSpec{
				Face: q.p.runFace(mr.Face, &ms), Size: mr.Face.drawSize(mr.Size), Origin: [2]float64{ox, baseline}, Color: col,
				Glyphs: mr.Glyphs, X: xs, Clusters: cl, Text: e.Mark,
				Bounds: Rect{ox, baseline - mm.ascent, markW, mm.ascent + mm.descent},
			})
			if turned {
				_ = l.PopTransform()
			}
			n++
		}
		pen += x
	}
}

// emphasisUpright reports whether the marks of a vertical line stand upright.
// A string a style gives always does; the shape keywords' characters turn
// with the line unless orientation puts them upright, as text of their kind
// would (CSS Text Decoration 3 section 3.2).
func emphasisUpright(mark string, o TextOrientation) bool {
	for _, shapes := range emphasisShapes {
		for _, m := range shapes {
			if m == mark {
				r, _ := utf8.DecodeRuneInString(mark)
				return uprightRune(r, o)
			}
		}
	}
	return true
}

// resolveAuto settles text-emphasis-position: auto for an element of the given
// language: marks go under the line in Chinese and over it elsewhere, on the
// right in vertical text (CSS Text Decoration 4 section 3.2).
func (e *EmphasisSpec) resolveAuto(lang string) {
	if !e.auto {
		return
	}
	e.Left = false
	e.Under = len(lang) >= 2 && asciiLower(lang[:2]) == "zh" && (len(lang) == 2 || lang[2] == '-')
}

// rubyAnnotationExtent returns the height of the annotations drawn over (or
// under) the ruby base that holds the text fragment f, 0 when it is in none.
func rubyAnnotationExtent(f *Fragment, under bool) float64 {
	col := f.parent
	for depth := 0; col != nil && depth < 8; col, depth = col.parent, depth+1 {
		if col.Box != nil && col.Box.rubyCol {
			break
		}
	}
	if col == nil || col.Box == nil || !col.Box.rubyCol {
		return 0
	}
	baseY := math.Inf(1)
	for _, k := range col.Children {
		if k.Box != nil && k.Box.Style.Display != DisplayRubyText {
			baseY = math.Min(baseY, k.Y)
		}
	}
	sum := 0.0
	for _, k := range col.Children {
		if k.Box == nil || k.Box.Style.Display != DisplayRubyText {
			continue
		}
		if (k.Y > baseY) == under {
			sum += k.H
		}
	}
	return sum
}
