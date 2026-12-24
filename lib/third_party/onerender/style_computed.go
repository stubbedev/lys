package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// parseComputed fills st from the values onehtml's cascade computed. Values
// it cannot read keep their initial value.
func parseComputed(st *Style, cs *onehtml.ComputedStyle, dpr float64) {
	parseComputedWith(st, cs, sheetRelative(cs), dpr)
}

// parseComputedWith is parseComputed reading values through get, so that a
// caller can substitute some of them (animated values).
func parseComputedWith(st *Style, cs *onehtml.ComputedStyle, get func(string) string, dpr float64) {
	st.Display = parseDisplay(get("display"))
	st.InlineBlockItem = isInlineBlockItemDisplay(get("display"))
	if isRunInDisplay(get("display")) {
		st.RunIn = true
	}
	parseLineClamp(st, get)
	parseBlockStep(st, get)
	st.Position = Position(enumIndex(get("position"), "static", "relative", "absolute", "fixed", "sticky", "-webkit-sticky"))
	if st.Position == 5 {
		st.Position = PositionSticky
	}
	rtl := get("direction") == "rtl"
	if wm := parseWritingMode(get("writing-mode")); rtl && (wm == WritingModeVerticalRl || wm == WritingModeVerticalLr) && get("text-orientation") == "upright" {
		// Upright text in a vertical mode is strong left to right: the used
		// direction is ltr (CSS Writing Modes 3 section 5.1).
		rtl = false
	}
	if rtl {
		st.Direction = DirectionRTL
	}
	switch get("float") {
	case "left":
		st.Float = FloatLeft
	case "right":
		st.Float = FloatRight
	case "inline-start":
		st.Float = FloatLeft
		if rtl {
			st.Float = FloatRight
		}
	case "inline-end":
		st.Float = FloatRight
		if rtl {
			st.Float = FloatLeft
		}
	}
	if st.Float != FloatNone && (st.Position == PositionAbsolute || st.Position == PositionFixed) {
		// float computes to none on an absolutely positioned box (CSS 2.2
		// section 9.7).
		st.Float = FloatNone
	}
	switch get("clear") {
	case "left":
		st.Clear = ClearLeft
	case "right":
		st.Clear = ClearRight
	case "both":
		st.Clear = ClearBoth
	case "inline-start":
		st.Clear = ClearLeft
		if rtl {
			st.Clear = ClearRight
		}
	case "inline-end":
		st.Clear = ClearRight
		if rtl {
			st.Clear = ClearLeft
		}
	}
	if get("box-sizing") == "border-box" {
		st.BoxSizing = BoxSizingBorder
	}
	st.OverflowX = Overflow(enumIndex(get("overflow-x"), "visible", "hidden", "clip", "scroll", "auto"))
	st.OverflowY = Overflow(enumIndex(get("overflow-y"), "visible", "hidden", "clip", "scroll", "auto"))
	st.WritingMode = parseWritingMode(get("writing-mode"))
	st.TextOrientation = TextOrientation(enumIndex(get("text-orientation"), "mixed", "upright", "sideways"))
	st.TextCombine = parseTextCombine(get("text-combine-upright"))
	st.CascadedTextOrientation = st.TextOrientation
	if st.WritingMode == WritingModeSidewaysRl || st.WritingMode == WritingModeSidewaysLr {
		// text-orientation and text-combine-upright have no effect in the
		// sideways modes, which set every character sideways (CSS Writing
		// Modes 4 sections 5.1 and 9.1).
		st.TextOrientation, st.TextCombine = TextOrientationSideways, TextCombineUprightNone
	}
	st.Bidi = UnicodeBidi(enumIndex(get("unicode-bidi"), "normal", "embed", "isolate", "bidi-override", "isolate-override", "plaintext"))
	st.Visible = Visibility(enumIndex(get("visibility"), "visible", "hidden", "collapse"))
	if get("pointer-events") == "none" {
		st.Pointer = PointerEventsNone
	}
	st.UserSelect = UserSelect(enumIndex(get("user-select"), "auto", "none", "text", "all", "contain"))

	st.Width = lengthOr(get("width"), Length{})
	st.Height = lengthOr(get("height"), Length{})
	st.MinWidth = lengthOr(get("min-width"), Length{})
	st.MinHeight = lengthOr(get("min-height"), Length{})
	st.MaxWidth = lengthOr(get("max-width"), Length{Kind: LengthNone})
	st.MaxHeight = lengthOr(get("max-height"), Length{Kind: LengthNone})
	for i, e := range edgeProps {
		st.Margin[i] = lengthOr(get(e.margin), PxLength(0))
		st.Padding[i] = lengthOr(get(e.padding), PxLength(0))
		st.Inset[i] = lengthOr(get(e.side), Length{})
		st.BorderWidth[i] = snapBorder(pxOr(get(e.width), 0), dpr)
		st.BorderStyle[i] = borderStyleOf(get(e.style))
		st.BorderColor[i] = parseColor(get(e.color))
		if st.BorderStyle[i].bevelled() && !isTablePart(st) && cs.IsCurrentColor(e.color) && get(e.color) == cs.Get(e.color) {
			st.BorderColor[i] = bevelColor
		}
	}
	for i, c := range cornerProps {
		st.BorderRadius[i] = parseRadius(get(c))
	}
	// A preferred aspect ratio does not apply to internal table boxes (CSS
	// Sizing 4 section 5.1).
	if r, ok := parseRatio(get("aspect-ratio")); ok && !isTableInternal(st.Display) {
		st.AspectRatio = r
	}
	st.AspectAuto = hasPrefix(get("aspect-ratio"), "auto")

	if z := get("z-index"); z != "auto" && z != "" {
		if v, err := strconv.Atoi(z); err == nil {
			st.ZIndex, st.ZIndexSet = v, true
		}
	}
	if o, err := strconv.ParseFloat(get("opacity"), 64); err == nil {
		st.Opacity = o
	}
	st.Color = parseColor(get("color"))
	if v := get("-webkit-text-fill-color"); v != "" && asciiLower(v) != "currentcolor" {
		st.TextFill, st.HasTextFill = parseColor(v), true
	}
	st.BackgroundColor = parseColor(get("background-color"))

	st.FontFamily = parseFamilyList(get("font-family"))
	st.FontSize = pxOr(get("font-size"), 16)
	if w, err := strconv.ParseFloat(get("font-weight"), 64); err == nil {
		st.FontWeight = w
	}
	switch fs := get("font-style"); {
	case fs == "italic":
		st.FontStyle = FontStyleItalic
	case hasPrefix(fs, "oblique"):
		st.FontStyle = FontStyleOblique
		st.FontObliqueAngle = parseObliqueAngle(fs)
	}
	st.FontStretch = parseStretch(get("font-stretch"))
	vget := func(name string) string {
		v := get(name)
		if name == "font-variant-caps" && (v == "" || v == "normal") {
			// the font-variant shorthand reaches us unexpanded
			if c := capsInVariant(get("font-variant")); c != "" {
				return c
			}
		}
		return v
	}
	st.FontNoSynthWeight, st.FontNoSynthStyle, st.FontNoSynthSmallCaps = get("font-synthesis-weight") == "none", get("font-synthesis-style") == "none", get("font-synthesis-small-caps") == "none"
	st.FontNoSynthPosition = get("font-synthesis-position") == "none"
	st.FontNoKerning = get("font-kerning") == "none"
	st.FontOpticalNone = get("font-optical-sizing") == "none"
	st.FontSizeAdjust = parseSizeAdjust(get("font-size-adjust"))
	st.FontCaps = parseFontCaps(vget("font-variant-caps"))
	st.FontAlternates = alternatesValue(get)
	st.FontLangOverride = parseLangOverride(get("font-language-override"))
	if fp := trimSpace(get("font-palette")); fp != "normal" && fp != "" {
		st.FontPalette = fp
	}
	st.TextSpacingTrim = parseSpacingTrim(get("text-spacing-trim"))
	st.HangingPunctuation = parseHangingPunctuation(get("hanging-punctuation"))
	st.Emph = emphasisFromLonghands(get, st.WritingMode.Vertical())
	st.Emph.resolveAuto(st.Lang)
	if st.Display == DisplayRubyText {
		// Emphasis marks apply to the ruby base only (CSS Text Decoration 3
		// section 3.2, its style sheet: rt { text-emphasis: none }).
		st.Emph = EmphasisSpec{}
	}
	// Browsers draw annotations under the base only for plain under:
	// alternate and inter-character fall back to over.
	rp := asciiLower(get("ruby-position"))
	st.RubyUnder = hasWord(rp, "under") && !hasWord(rp, "alternate")
	st.RubyStart = asciiLower(trimSpace(get("ruby-align"))) == "start"
	st.RubyBetween = asciiLower(trimSpace(get("ruby-align"))) == "space-between"
	st.RubyOverhangNone = asciiLower(trimSpace(get("ruby-overhang"))) == "none"
	st.RubyOverhangSpaces = asciiLower(trimSpace(get("ruby-overhang"))) == "spaces"
	{
		// The text-box shorthand reaches us unexpanded.
		sht, she := parseTextBox(get("text-box"))
		trim, edge := get("text-box-trim"), get("text-box-edge")
		if trim == "" || trim == "none" {
			trim = sht
		}
		if edge == "" || edge == "auto" {
			edge = she
		}
		st.TextBoxTrim, st.TextBoxEdge = parseTextBoxTrim(trim), parseTextBoxEdge(edge)
	}
	st.MarginTrim = parseMarginTrim(get("margin-trim"))
	st.FontVariations = parseVariationSettings(get("font-variation-settings"))
	st.FontFeatures = fontFeatureList(vget)
	st.FontNoLigatures = hasWord(vget("font-variant-ligatures"), "none") || hasWord(vget("font-variant-ligatures"), "no-common-ligatures")

	// Lengths the cascade leaves in font-relative units become px against this
	// element's font size.
	fu := unitCtx{fs: st.FontSize, rootFs: 16}
	getPx := func(name string) string { return foldPxCalcs(pxify(get(name), fu, false)) }
	if lh := getPx("line-height"); lh == "normal" || lh == "" {
		st.LineHeightNormal = true
	} else {
		st.LineHeightNormal = false
		if v, err := strconv.ParseFloat(lh, 64); err == nil {
			st.LineHeightNumber = v
			st.LineHeight = float64(v * st.FontSize)
		} else if l, ok := ParseLength(lh); ok && l.Kind == LengthPx {
			st.LineHeight = l.Px
		} else if ok && l.Kind == LengthPercent {
			st.LineHeight = float64(l.Pct*st.FontSize) / 100
		} else {
			st.LineHeightNormal = true
		}
	}
	st.LetterSpacing = pxOr(getPx("letter-spacing"), 0)
	st.WordSpacing = pxOr(getPx("word-spacing"), 0)
	ti := getPx("text-indent")
	st.TextIndentHanging = hasWord(ti, "hanging")
	st.TextIndentEachLine = hasWord(ti, "each-line")
	st.TextIndent = lengthOr(firstWord(ti), PxLength(0))
	st.TextAlign = parseTextAlign(get("text-align"), st.Direction)
	st.WebkitAlign = WebkitAlign(enumIndex(get("text-align"), "", "-webkit-left", "-webkit-right", "-webkit-center"))
	st.TextAlignLast = parseTextAlign(get("text-align-last"), st.Direction)
	if get("text-align") == "justify-all" {
		// justify-all justifies every line, the last one too (CSS Text 3
		// section 7.1: it sets text-align-last to justify as well).
		st.TextAlign, st.TextAlignLast = TextAlignJustify, TextAlignJustify
	}
	st.TextJustifyNone = get("text-justify") == "none"
	switch get("white-space-collapse") {
	case "preserve":
		st.Collapse = WhiteSpaceCollapsePreserve
	case "preserve-breaks":
		st.Collapse = WhiteSpaceCollapsePreserveBreaks
	case "preserve-spaces":
		// The value was dropped from the specification and browsers
		// treat it as collapse (observed in browsers).
	case "break-spaces":
		st.Collapse = WhiteSpaceCollapseBreakSpaces
	}
	st.NoWrap = get("text-wrap-mode") == "nowrap"
	st.TextWrapBalance = get("text-wrap-style") == "balance"
	switch get("overflow-wrap") {
	case "break-word":
		st.OverflowWrap = OverflowWrapBreakWord
	case "anywhere":
		st.OverflowWrap = OverflowWrapAnywhere
	}
	switch get("word-break") {
	case "break-all":
		st.WordBreak = WordBreakBreakAll
	case "keep-all":
		st.WordBreak = WordBreakKeepAll
	case "break-word":
		st.WordBreak = WordBreakBreakWord
	case "manual":
		st.WordBreak = WordBreakManual
	case "auto-phrase":
		st.WordBreak = WordBreakAutoPhrase
	}
	st.LineBreakAnywhere = get("line-break") == "anywhere"
	st.LineBreak = parseLineBreak(get("line-break"))
	st.HyphenateChar, st.HyphenateCharAuto = parseHyphenateChar(get("hyphenate-character"))
	switch w := get("word-space-transform"); {
	case hasWord(w, "space"):
		st.WordSpaceTransform = 1
	case hasWord(w, "ideographic-space"):
		st.WordSpaceTransform = 2
	}
	st.Hyphens = Hyphens(enumIndex(get("hyphens"), "manual", "none", "auto"))
	st.TextTransform, st.TextFullWidth, st.TextFullSizeKana = parseTextTransform(get("text-transform"))
	if ts := getPx("tab-size"); ts != "" {
		if v, err := strconv.ParseFloat(ts, 64); err == nil {
			st.TabSize, st.TabSizeIsLength = v, false
		} else if l, ok := ParseLength(ts); ok && l.Kind == LengthPx {
			st.TabSize, st.TabSizeIsLength = l.Px, true
		}
	}
	st.VerticalAlign = parseVerticalAlign(getPx("vertical-align"))
	// baseline-shift is the longhand of the shift half of the vertical-align
	// shorthand and also accepts center (CSS Inline 3 section 4.4). A shift
	// other than zero declared on it wins over the shorthand's.
	if bs := trimSpace(getPx("baseline-shift")); bs != "" && bs != "0" {
		if v := parseBaselineShift(bs); v.Kind != VerticalAlignBaseline && !(v.Kind == VerticalAlignLength && v.Length.Kind == LengthPx && v.Length.Px == 0) {
			st.VerticalAlign = v
		}
	}
	st.TextOverflowEllipsis = hasPrefix(get("text-overflow"), "ellipsis")

	tr := get("transform")
	if !validTransformList(tr) {
		// An unparsable transform is an invalid declaration: it computes to
		// none and makes no stacking context (CSS Transforms 1 section 2).
		tr = ""
	}
	if t := composeTransform(get("translate"), get("rotate"), get("scale"), parseMotionStyle(st, get, getPx), tr); t != "" {
		st.Transform = t
	}
	var buf1 [4]string
	of := appendSpaces(buf1[:0], get("transform-origin"))
	st.TransformOrigin[0], st.TransformOrigin[1] = parseOriginPair(of, st.TransformOrigin[0], st.TransformOrigin[1])
	st.TransformOriginZ = originZ(of)
	st.Content = get("content")
	cb := containBits(get("contain"))
	switch asciiLower(trimSpace(get("content-visibility"))) {
	case "hidden":
		// The element skips its contents and contains them in every way
		// (CSS Containment 2 section 4.1).
		cb |= ContainSize | ContainLayout | ContainPaint | ContainStyle
		st.ContentHidden = true
	case "auto":
		// With nothing scrolled out of view to skip, auto contains the box
		// as layout, style and paint containment do (section 4.1).
		cb |= ContainLayout | ContainPaint | ContainStyle
	}
	st.Contain = cb & containApplies(st.Display)
	switch get("container-type") {
	case "size":
		// CSS Containment 3 section 2: a query container is an independent
		// formatting context, and size containment makes its content count
		// for nothing in its own size (which is what lets descendants query it).
		st.Contain |= containQuery | ContainSize&containApplies(st.Display)
	case "inline-size":
		st.Contain |= containQuery | ContainInlineSize&containApplies(st.Display)
	}
	if st.Contain&(ContainSize|ContainInlineSize) != 0 {
		st.ContainIntrinsicW = containIntrinsicPx(getPx("contain-intrinsic-width"))
		st.ContainIntrinsicWSet = containIntrinsicIsLength(getPx("contain-intrinsic-width"))
		st.ContainIntrinsicH = containIntrinsicPx(getPx("contain-intrinsic-height"))
	}
	if get("list-style-position") == "inside" {
		st.ListStylePosition = ListStylePositionInside
	}
	st.ListStyleType = get("list-style-type")
	st.Isolation = get("isolation") == "isolate"
	if cp := get("clip-path"); cp != "none" {
		st.ClipPath = cp
	} else if c := get("clip"); c != "auto" && c != "" && (get("position") == "absolute" || get("position") == "fixed") && parseClipProperty(c) != nil {
		// The clip property is painted as a clip shape, which gives the box
		// a stacking context of its own (observed in browsers: only its
		// descendants' stacking order can differ).
		st.ClipPath = "clip " + c
	}
	parseShapeOutside(st, get, getPx)
	parseFragmentStyle(st, cs, get)
	parseGeneratedStyle(st, cs, get)
	parseFlexComputed(st, get)
	legacyBox(st, get)
	parseTableStyle(st, get, getPx)
	parseComputedPosition(st, get)
	parsePaintStyle(st, get, getPx, dpr)
	st.src, st.srcDPR = cs, dpr
}

// parseOriginPair reads the horizontal and vertical offsets of a
// transform-origin (CSS Transforms 1 section 6): one value sets the
// horizontal offset, or the vertical one for top and bottom, and the other
// axis stays at its default; with two, a keyword that names the other axis
// swaps them. A third value (the z offset) is not read here.
// originZ is the third value of transform-origin, a length in px (CSS
// Transforms 2 section 6); it is 0 when absent or not a length.
func originZ(w []string) float64 {
	if len(w) != 3 {
		return 0
	}
	if l, ok := ParseLength(w[2]); ok && l.Kind == LengthPx {
		return l.Px
	}
	return 0
}

func parseOriginPair(w []string, dx, dy Length) (Length, Length) {
	isV := func(s string) bool { return s == "top" || s == "bottom" }
	isH := func(s string) bool { return s == "left" || s == "right" }
	switch {
	case len(w) == 0:
		return dx, dy
	case len(w) == 1:
		if isV(w[0]) {
			return PercentLength(50), originLength(w[0], 1)
		}
		return originLength(w[0], 0), PercentLength(50)
	}
	a, b := w[0], w[1]
	if isV(a) || isH(b) {
		a, b = b, a
	}
	return originLength(a, 0), originLength(b, 1)
}

func originLength(s string, axis int) Length {
	switch s {
	case "left", "top":
		return PercentLength(0)
	case "right", "bottom":
		return PercentLength(100)
	case "center":
		return PercentLength(50)
	}
	return lengthOr(s, PercentLength(50))
}

// isRunInDisplay reports whether a display value is run-in, with or without
// the flow keyword (CSS Display 3 section 2.1).
func isRunInDisplay(s string) bool {
	f := strings.Fields(asciiLower(s))
	switch len(f) {
	case 1:
		return f[0] == "run-in"
	case 2:
		return f[0] == "run-in" && f[1] == "flow" || f[0] == "flow" && f[1] == "run-in"
	}
	return false
}

// isInlineBlockItemDisplay reports whether a display value is a flow-root list
// item, inline or block level, in any keyword order (CSS Display 3 section
// 2.1: the outer type defaults to block).
func isInlineBlockItemDisplay(s string) bool {
	var root, item bool
	for _, k := range strings.Fields(asciiLower(s)) {
		switch k {
		case "flow-root":
			root = true
		case "list-item":
			item = true
		}
	}
	return root && item
}

func parseDisplay(s string) Display {

	switch s {
	case "none":
		return DisplayNone
	case "contents":
		return DisplayContents
	case "block":
		return DisplayBlock
	case "inline":
		return DisplayInline
	case "inline-block":
		return DisplayInlineBlock
	case "flow-root":
		return DisplayFlowRoot
	case "list-item", "block list-item", "flow list-item", "block flow list-item":
		return DisplayListItem
	case "inline list-item", "inline flow list-item", "list-item inline", "flow list-item inline", "list-item flow inline", "inline list-item flow":
		return DisplayInlineListItem
	case "flex", "block flex", "-webkit-box":
		return DisplayFlex
	case "inline-flex", "inline flex", "-webkit-inline-box":
		return DisplayInlineFlex
	case "grid", "block grid", "grid-lanes", "block grid-lanes", "grid-lanes block":
		return DisplayGrid
	case "inline-grid", "inline grid", "inline-grid-lanes", "inline grid-lanes", "grid-lanes inline":
		return DisplayInlineGrid
	case "table":
		return DisplayTable
	case "inline-table":
		return DisplayInlineTable
	case "table-row-group":
		return DisplayTableRowGroup
	case "table-header-group":
		return DisplayTableHeaderGroup
	case "table-footer-group":
		return DisplayTableFooterGroup
	case "table-row":
		return DisplayTableRow
	case "table-cell":
		return DisplayTableCell
	case "table-column":
		return DisplayTableColumn
	case "table-column-group":
		return DisplayTableColumnGroup
	case "table-caption":
		return DisplayTableCaption
	case "ruby":
		return DisplayRuby
	case "ruby-text":
		return DisplayRubyText
	case "ruby-base":
		return DisplayRubyBase
	case "ruby-base-container":
		return DisplayRubyBaseContainer
	case "ruby-text-container":
		return DisplayRubyTextContainer
	case "inline flow-root", "inline flow-root list-item", "inline list-item flow-root", "flow-root inline list-item", "flow-root list-item inline", "list-item inline flow-root", "list-item flow-root inline":
		return DisplayInlineBlock
	case "flow-root list-item", "block flow-root list-item", "list-item flow-root", "list-item block flow-root", "list-item flow-root block", "flow-root block list-item", "block list-item flow-root", "flow-root list-item block":
		return DisplayFlowRoot
	case "block flow", "block math":
		// math inner display is not supported on pseudo-elements: it computes
		// to flow (CSS Display 3 section 2.1; observed in browsers).
		return DisplayBlock
	case "inline flow", "math", "inline math":
		return DisplayInline
	}
	return DisplayInline
}

func parseTextAlign(s string, dir Direction) TextAlign {
	switch s {
	case "left":
		return TextAlignLeft
	case "right":
		return TextAlignRight
	case "center", "-webkit-center":
		return TextAlignCenter
	case "justify":
		return TextAlignJustify
	case "justify-all":
		return TextAlignJustify
	case "start":
		return TextAlignStart
	case "end":
		return TextAlignEnd
	case "match-parent":
		return TextAlignMatchParent
	case "-webkit-left":
		return TextAlignLeft
	case "-webkit-right":
		return TextAlignRight
	case "auto":
		return TextAlignAuto
	}
	return TextAlignLeft
}

// parseBaselineShift reads a baseline-shift value: the vertical-align
// keywords that shift (sub, super, top, bottom), center, or a length or
// percentage of the element's line height.
func parseBaselineShift(s string) VerticalAlign {
	if s == "center" {
		return VerticalAlign{Kind: VerticalAlignCenter}
	}
	switch s {
	case "sub", "super", "top", "bottom":
		return parseVerticalAlign(s)
	}
	if l, ok := ParseLength(s); ok && l.IsLengthPercentage() {
		return VerticalAlign{Kind: VerticalAlignLength, Length: l}
	}
	return VerticalAlign{}
}

func parseVerticalAlign(s string) VerticalAlign {
	switch s {
	case "baseline", "":
		return VerticalAlign{}
	case "sub":
		return VerticalAlign{Kind: VerticalAlignSub}
	case "super":
		return VerticalAlign{Kind: VerticalAlignSuper}
	case "text-top":
		return VerticalAlign{Kind: VerticalAlignTextTop}
	case "text-bottom":
		return VerticalAlign{Kind: VerticalAlignTextBottom}
	case "middle":
		return VerticalAlign{Kind: VerticalAlignMiddle}
	case "top":
		return VerticalAlign{Kind: VerticalAlignTop}
	case "bottom":
		return VerticalAlign{Kind: VerticalAlignBottom}
	}
	if l, ok := ParseLength(s); ok && l.IsLengthPercentage() {
		return VerticalAlign{Kind: VerticalAlignLength, Length: l}
	}
	return VerticalAlign{}
}

func parseStretch(s string) float64 {
	switch s {
	case "ultra-condensed":
		return 50
	case "extra-condensed":
		return 62.5
	case "condensed":
		return 75
	case "semi-condensed":
		return 87.5
	case "semi-expanded":
		return 112.5
	case "expanded":
		return 125
	case "extra-expanded":
		return 150
	case "ultra-expanded":
		return 200
	}
	if len(s) > 1 && s[len(s)-1] == '%' {
		if v, err := strconv.ParseFloat(s[:len(s)-1], 64); err == nil {
			return v
		}
	}
	return 100
}

func parseRatio(s string) (float64, bool) {
	s = trimSpace(s)
	if hasPrefix(s, "auto") {
		s = trimSpace(s[4:])
	}
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			a, e1 := strconv.ParseFloat(trimSpace(s[:i]), 64)
			b, e2 := strconv.ParseFloat(trimSpace(s[i+1:]), 64)
			if e1 != nil || e2 != nil || a <= 0 || b <= 0 {
				return 0, false
			}
			return a / b, true
		}
	}
	a, err := strconv.ParseFloat(s, 64)
	if err != nil || a <= 0 {
		return 0, false
	}
	return a, true
}

func parseRadius(s string) [2]Length {
	var buf [4]string
	f := appendSpaces(buf[:0], s)
	switch len(f) {
	case 1:
		l := lengthOr(f[0], PxLength(0))
		return [2]Length{l, l}
	case 2:
		return [2]Length{lengthOr(f[0], PxLength(0)), lengthOr(f[1], PxLength(0))}
	}
	return [2]Length{PxLength(0), PxLength(0)}
}

func parseFamilyList(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',') {
			i++
		}
		if i >= len(s) {
			break
		}
		var name []byte
		if s[i] == '"' || s[i] == '\'' {
			q := s[i]
			i++
			for i < len(s) && s[i] != q {
				if s[i] == '\\' && i+1 < len(s) {
					i++
				}
				name = append(name, s[i])
				i++
			}
			i++
			if genericKeywords[asciiLower(string(name))] {
				// Quoted, so a family called "serif", not the generic.
				name = append([]byte{quotedGeneric}, name...)
			}
			out = append(out, string(name))
			continue
		}
		for i < len(s) && s[i] != ',' {
			name = append(name, s[i])
			i++
		}
		out = append(out, trimSpace(string(name)))
	}
	if len(out) == 0 {
		return []string{"serif"}
	}
	return out
}

// parseColor reads the rgb(), rgba() and color(srgb) forms of getComputedStyle
// directly and every other form (lab, lch, oklab, oklch, hwb, color() in other
// spaces) through the color converter, which maps it to sRGB; a value neither
// reads is opaque black.
func parseColor(s string) Color {
	s = trimSpace(s)
	if s == "transparent" {
		return Color{}
	}
	open := -1
	for i := 0; i < len(s); i++ {
		if s[i] == '(' {
			open = i
			break
		}
	}
	if open < 0 || s[len(s)-1] != ')' {
		return Color{0, 0, 0, 1}
	}
	if name := s[:open]; name != "rgb" && name != "rgba" && !(name == "color" && hasPrefix(s[open+1:], "srgb ")) {
		if c, ok := cssColor(s, Color{0, 0, 0, 1}); ok {
			return c
		}
		return Color{0, 0, 0, 1}
	}
	name, body := s[:open], s[open+1:len(s)-1]
	var numBuf [6]float64
	nums := numBuf[:0]
	for i := 0; i < len(body); {
		for i < len(body) && (body[i] == ',' || body[i] == ' ' || body[i] == '/') {
			i++
		}
		j := i
		for j < len(body) && body[j] != ',' && body[j] != ' ' && body[j] != '/' {
			j++
		}
		if j > i {
			if v, err := strconv.ParseFloat(body[i:j], 64); err == nil {
				nums = append(nums, v)
			}
		}
		i = j
	}
	switch name {
	case "rgb", "rgba":
		if len(nums) >= 3 {
			a := 1.0
			if len(nums) >= 4 {
				a = nums[3]
			}
			return Color{float32(nums[0] / 255), float32(nums[1] / 255), float32(nums[2] / 255), float32(a)}
		}
	case "color":
		if len(nums) >= 3 && hasPrefix(body, "srgb ") {
			a := 1.0
			if len(nums) >= 4 {
				a = nums[3]
			}
			return Color{float32(nums[0]), float32(nums[1]), float32(nums[2]), float32(a)}
		}
	}
	return Color{0, 0, 0, 1}
}

func enumIndex(s string, names ...string) int {
	for i, n := range names {
		if s == n {
			return i
		}
	}
	return 0
}

func lengthOr(s string, def Length) Length {
	if l, ok := ParseLength(s); ok {
		return l
	}
	return def
}

func pxOr(s string, def float64) float64 {
	if l, ok := ParseLength(s); ok && l.Kind == LengthPx {
		return l.Px
	}
	return def
}

func hasPrefix(s, p string) bool { return len(s) >= len(p) && s[:len(p)] == p }

// splitSpaces splits on spaces outside parentheses.
func splitSpaces(s string) []string { return appendSpaces(nil, s) }

// appendSpaces is splitSpaces into a caller's buffer: a caller whose result
// stays local passes a small array's slice and allocates nothing.
func appendSpaces(out []string, s string) []string {
	depth := 0
	start := -1
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '(':
			depth++
		case c == ')':
			depth--
		}
		if c == ' ' && depth == 0 {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

func firstWord(s string) string {
	var buf [4]string
	f := appendSpaces(buf[:0], s)
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

func hasWord(s, w string) bool {
	var buf [8]string
	for _, f := range appendSpaces(buf[:0], s) {
		if f == w {
			return true
		}
	}
	return false
}

// snapBorder floors a border width to whole device pixels, with a minimum of
// one device pixel for any visible width (observed in browsers).
func snapBorder(w, dpr float64) float64 {
	if w <= 0 {
		return 0
	}
	if dpr <= 0 {
		dpr = 1
	}
	d := math.Floor(w * dpr)
	if d < 1 {
		d = 1
	}
	return d / dpr
}

// containIntrinsicPx reads a computed contain-intrinsic-width or -height:
// none, a length, or auto followed by either (CSS Sizing 4 section 5.2). The
// auto form only matters for boxes that skip their content, which this engine
// does not do, so its fallback length is the one used.
func containIntrinsicPx(v string) float64 {
	v = trimSpace(v)
	if len(v) > 5 && v[:5] == "auto " {
		v = trimSpace(v[5:])
	}
	if l, ok := ParseLength(v); ok && l.Kind == LengthPx && l.Px > 0 {
		return l.Px
	}
	return 0
}

// containIntrinsicIsLength reports whether a computed contain-intrinsic-width
// is a length (after an optional auto), as opposed to none.
func containIntrinsicIsLength(v string) bool {
	v = trimSpace(v)
	if len(v) > 5 && v[:5] == "auto " {
		v = trimSpace(v[5:])
	}
	l, ok := ParseLength(v)
	return ok && l.Kind == LengthPx && l.Px >= 0
}

// containApplies returns the containment types that take effect on a box of
// the given display (CSS Containment 2 sections 3.1 to 3.3, and 3.4 for
// inline-size). Size containment is ignored on tables and every internal
// table box, layout and paint containment on internal table boxes other than
// cells, and all of them on internal ruby boxes. A non-atomic inline box
// ignores them too, but the style cannot tell it from a replaced inline
// element, so the code that reads containment checks the box kind.
func containApplies(d Display) Containment {
	switch d {
	case DisplayRuby, DisplayRubyText, DisplayRubyBase, DisplayRubyBaseContainer, DisplayRubyTextContainer,
		DisplayTableRow, DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup,
		DisplayTableColumn, DisplayTableColumnGroup:
		return ContainStyle
	case DisplayTableCell, DisplayTable, DisplayInlineTable:
		return ^(ContainSize | ContainInlineSize)
	}
	return ^Containment(0)
}

// containBits reads a computed contain value; strict and content stand for
// their longhand lists.
func containBits(v string) Containment {
	var b Containment
	for _, w := range splitWords(v) {
		switch w {
		case "size":
			b |= ContainSize
		case "layout":
			b |= ContainLayout
		case "paint":
			b |= ContainPaint
		case "style":
			b |= ContainStyle
		case "inline-size":
			b |= ContainInlineSize
		case "strict":
			b |= ContainSize | ContainLayout | ContainPaint | ContainStyle
		case "content":
			b |= ContainLayout | ContainPaint | ContainStyle
		}
	}
	return b
}

// parseObliqueAngle reads the angle of a computed font-style of the form
// "oblique" or "oblique <angle>deg"; 14 when none is written.
func parseObliqueAngle(fs string) float64 {
	rest := trimSpace(fs[len("oblique"):])
	if rest == "" {
		return defaultOblique
	}
	f := splitFields(rest)
	if len(f) == 0 || !(len(f[0]) > 3 && f[0][len(f[0])-3:] == "deg") {
		return defaultOblique
	}
	v, err := strconv.ParseFloat(f[0][:len(f[0])-3], 64)
	if err != nil || v < -90 || v > 90 {
		return defaultOblique
	}
	return v
}

// edgeProps names the longhands of each physical side, top to left. They are
// spelled out once so reading a style builds no strings.
var edgeProps = [4]struct{ side, margin, padding, width, style, color string }{
	{"top", "margin-top", "padding-top", "border-top-width", "border-top-style", "border-top-color"},
	{"right", "margin-right", "padding-right", "border-right-width", "border-right-style", "border-right-color"},
	{"bottom", "margin-bottom", "padding-bottom", "border-bottom-width", "border-bottom-style", "border-bottom-color"},
	{"left", "margin-left", "padding-left", "border-left-width", "border-left-style", "border-left-color"},
}

var cornerProps = [4]string{"border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius", "border-bottom-left-radius"}

// parseTextTransform reads a computed text-transform: one case keyword and
// the width keywords full-width and full-size-kana, in any order.
func parseTextTransform(v string) (t TextTransform, fullWidth, kana bool) {
	for _, w := range strings.Fields(v) {
		switch w {
		case "capitalize":
			t = TextTransformCapitalize
		case "uppercase":
			t = TextTransformUppercase
		case "lowercase":
			t = TextTransformLowercase
		case "full-width":
			fullWidth = true
		case "full-size-kana":
			kana = true
		}
	}
	return
}
