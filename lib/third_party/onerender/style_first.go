package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// firstStyles holds the ::first-line and ::first-letter styles that apply
// to the first formatted line of a block container. A block hands the pair
// it received, or its own, to its first in-flow block child, because both
// pseudo-elements reach into the first block of a container (CSS Pseudo-
// Elements 4 sections 3.1 and 3.2).
type firstStyles struct {
	line, letter *Style
}

// attachFirstStyles gives a block container its ::first-line and
// ::first-letter styles. Elements that make no block container have none.
func (p *Page) attachFirstStyles(st *Style, n onehtml.Node) {
	switch n.Name() {
	case "input", "textarea", "select":
		// The text of a form control is not content of its own formatted
		// lines (CSS Pseudo-Elements 4 section 3).
		return
	}
	switch st.Display {
	case DisplayBlock, DisplayListItem, DisplayInlineBlock, DisplayFlowRoot, DisplayTableCell, DisplayTableCaption:
	default:
		return
	}
	if cs := p.styles.PseudoStyle(n, "first-line"); cs != nil {
		st.firstLine = ComputedFrom(cs, p.opts.DevicePixelRatio)
		st.firstLine.firstLine, st.firstLine.firstLetter = nil, nil
	}
	if cs := p.styles.PseudoStyle(n, "first-letter"); cs != nil {
		st.firstLetter = ComputedFrom(cs, p.opts.DevicePixelRatio)
		st.firstLetter.firstLine, st.firstLetter.firstLetter = nil, nil
		for _, d := range cs.DeclaredProperties() {
			switch d {
			case "font-size":
				st.firstLetter.firstLetterOwn |= flOwnFontSize
			case "font-family":
				st.firstLetter.firstLetterOwn |= flOwnFontFamily
			case "font-weight":
				st.firstLetter.firstLetterOwn |= flOwnFontWeight
			case "font-style":
				st.firstLetter.firstLetterOwn |= flOwnFontStyle
			case "color":
				st.firstLetter.firstLetterOwn |= flOwnColor
			}
		}
	}
}

// attachFirstLineAlt gives an inline element the style it has on the first
// line of a block with a ::first-line style, when its font-relative lengths
// resolve differently there (CSS Pseudo-Elements 4 section 3.1: the first
// line's style is the parent of the inline boxes on it).
func (p *Page) attachFirstLineAlt(st *Style, n onehtml.Node, cs *onehtml.ComputedStyle, zoom float64) {
	st.firstLineAlt = nil
	if !p.pseudoRules || st.Display != DisplayInline {
		return
	}
	alt := p.styles.FirstLineStyle(n)
	if alt == nil || alt == cs || *alt == *cs {
		return
	}
	a := ComputedFrom(alt, p.opts.DevicePixelRatio)
	a.firstLine, a.firstLetter = nil, nil
	applyZoom(a, zoom, p.opts.DevicePixelRatio)
	st.firstLineAlt = a
}

// The properties of a ::first-letter style that its rules declare.
const (
	flOwnFontSize uint8 = 1 << iota
	flOwnFontFamily
	flOwnFontWeight
	flOwnFontStyle
	flOwnColor
)

// inheritLetterFrom returns the ::first-letter style for a letter that sits
// in an inline element of the block: the letter is a child of that element
// (CSS Pseudo-Elements 4 section 3.2), so the font and colour properties its
// rules leave alone come from the element, not from the block.
func inheritLetterFrom(letter, host *Style) *Style {
	own := letter.firstLetterOwn
	if own&flOwnFontSize != 0 && own&flOwnFontFamily != 0 && own&flOwnFontWeight != 0 && own&flOwnFontStyle != 0 && own&flOwnColor != 0 {
		return letter
	}
	c := *letter
	if own&flOwnFontSize == 0 {
		c.FontSize = host.FontSize
	}
	if own&flOwnFontFamily == 0 {
		c.FontFamily = host.FontFamily
	}
	if own&flOwnFontWeight == 0 {
		c.FontWeight = host.FontWeight
	}
	if own&flOwnFontStyle == 0 {
		c.FontStyle = host.FontStyle
	}
	if own&flOwnColor == 0 {
		c.Color = host.Color
	}
	return &c
}

// firstOf returns the first-line and first-letter styles in force for a
// block: its own, else those handed down by its parent.
func firstOf(st *Style, inherited firstStyles) firstStyles {
	if st.firstLine != nil {
		inherited.line = st.firstLine
	}
	if st.firstLetter != nil {
		inherited.letter = st.firstLetter
	}
	return inherited
}

// overlayFirstLine returns the style an inline box has on the first line:
// the properties the ::first-line style may set are taken from it where the
// box inherits them from the block, that is where the box holds the block's
// own value (CSS Pseudo-Elements 4 section 3.1).
func overlayFirstLine(st, block, fl *Style) *Style {
	c := *st
	own := st == block
	if a := st.firstLineAlt; a != nil {
		// Lengths that depend on the font resolve against the first line's.
		c.Margin, c.Padding, c.BorderWidth = a.Margin, a.Padding, a.BorderWidth
		if !own && !fontGroupEqual(st, block) {
			c.FontFamily, c.FontSize, c.FontWeight, c.FontStyle, c.FontStretch = a.FontFamily, a.FontSize, a.FontWeight, a.FontStyle, a.FontStretch
			c.fontKw = a.fontKw
		}
		if !own && !lineHeightEqual(st, block) {
			c.LineHeightNormal, c.LineHeight, c.LineHeightNumber = a.LineHeightNormal, a.LineHeight, a.LineHeightNumber
		}
	}
	if own || fontGroupEqual(st, block) {
		c.FontFamily, c.FontSize, c.FontWeight, c.FontStyle, c.FontStretch = fl.FontFamily, fl.FontSize, fl.FontWeight, fl.FontStyle, fl.FontStretch
		c.FontNoSynthWeight, c.FontNoSynthStyle, c.FontNoKerning, c.FontNoLigatures = fl.FontNoSynthWeight, fl.FontNoSynthStyle, fl.FontNoKerning, fl.FontNoLigatures
		c.fontKw = fl.fontKw
	}
	if own || lineHeightEqual(st, block) {
		c.LineHeightNormal, c.LineHeight, c.LineHeightNumber = fl.LineHeightNormal, fl.LineHeight, fl.LineHeightNumber
	}
	if own || st.LetterSpacing == block.LetterSpacing {
		c.LetterSpacing = fl.LetterSpacing
	}
	if own || st.WordSpacing == block.WordSpacing {
		c.WordSpacing = fl.WordSpacing
	}
	if own || st.Color == block.Color {
		c.Color = fl.Color
		if c.Color != st.Color && st.src != nil {
			// currentcolor in backgrounds, shadows and the like follows the
			// colour the box has on the first line (CSS Pseudo-Elements 4
			// section 3.1: the box inherits from the ::first-line style).
			get := sheetRelative(st.src)
			fu := unitCtx{fs: c.FontSize, rootFs: 16}
			c.Paint = PaintStyle{}
			parsePaintStyle(&c, get, func(n string) string { return pxify(get(n), fu, false) }, st.srcDPR)
			if c.zoom != 0 {
				zoomPaint(&c.Paint, c.zoom)
			}
		}
	}
	if own {
		c.TextTransform = fl.TextTransform
	}
	if fl.Opacity < 1 {
		// The first line is faded as a whole (CSS Pseudo-Elements 4 section
		// 3.1: opacity applies to ::first-line). The text of the line takes the
		// share through its colour, which gives the same result for text that
		// does not overlap.
		c.Color.A *= float32(fl.Opacity)
	}
	// The block's own background is not the first line's: the line gets the
	// ::first-line one, behind its text (CSS Pseudo-Elements 4 section 3.1).
	c.firstLineBG = Color{}
	if own && fl.BackgroundColor.A > 0 {
		c.firstLineBG = fl.BackgroundColor
	}
	return &c
}

// overlayFirstLetter lays the ::first-line properties over a ::first-letter
// style wherever the letter still holds the block's own value (CSS Pseudo-
// Elements 4 section 3.2: the letter is inside the first line).
func overlayFirstLetter(letter, block, fl *Style) *Style {
	c := *letter
	if c.FontWeight == block.FontWeight {
		c.FontWeight = fl.FontWeight
	}
	if c.FontStyle == block.FontStyle {
		c.FontStyle = fl.FontStyle
	}
	if c.FontSize == block.FontSize {
		c.FontSize = fl.FontSize
	}
	if c.LetterSpacing == block.LetterSpacing {
		c.LetterSpacing = fl.LetterSpacing
	}
	if c.WordSpacing == block.WordSpacing {
		c.WordSpacing = fl.WordSpacing
	}
	if c.Color == block.Color {
		c.Color = fl.Color
	}
	return &c
}

func fontGroupEqual(a, b *Style) bool {
	if a.FontSize != b.FontSize || a.FontWeight != b.FontWeight || a.FontStyle != b.FontStyle || a.FontStretch != b.FontStretch || len(a.FontFamily) != len(b.FontFamily) {
		return false
	}
	for i := range a.FontFamily {
		if a.FontFamily[i] != b.FontFamily[i] {
			return false
		}
	}
	return true
}

func lineHeightEqual(a, b *Style) bool {
	return a.LineHeightNormal == b.LineHeightNormal && a.LineHeight == b.LineHeight && a.LineHeightNumber == b.LineHeightNumber
}
