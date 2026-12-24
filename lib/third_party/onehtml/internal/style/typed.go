package style

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Typed properties. Everything the accessibility tree and the checker read has
// a typed parser and a computed value per CSS Values 4 §7 (lengths to px) and
// the property's own specification; every other property keeps its tokens and
// is reported as written (whitespace normalized).

type hkind uint8

const (
	hGeneric hkind = iota
	hKeyword
	hColor
	hLength
	hBorderWidth
	hOpacity
	hFlexFactor // flex-grow, flex-shrink: <number [0,inf]>
	hFontSize
	hFontWeight
	hFontStyle
	hFontStretch
	hBgPosition
	hBgSize // background-size
	hFontFamily
	hDisplay
	hOverflow
	hClip
	hBorderImageSlice
	hBorderImageSides // border-image-width, border-image-outset
	hBorderImageRepeat
	hLineHeight
	hTime
	hTimeAuto
	hInteger
	hIntegerAuto
	hShadow     // box-shadow (read through shorthandText)
	hTextShadow // text-shadow
	hList       // comma-separated list of items of one kind (lists.go)
	hImage      // background-image
	hImageAny   // other image properties: kept as written, container units resolved
	hClipPath
	hSpeakAs
	hContent
	hReject   // generic, except that the idents in kws make the value invalid
	hIdent    // a single identifier
	hScheme   // color-scheme
	hPosition // <position>, as object-position takes it
	hTextIndent
	hContainerName
	hContainerType
	hColumnCount    // auto | <integer [1,inf]>
	hLanesDirection // normal | [ row | column ] [ fill-reverse || track-reverse ]?
	hTextTransform  // none | [ capitalize | uppercase | lowercase ] || full-width || full-size-kana
	hTabSize        // <number [0,inf]> | <length [0,inf]>
	hListStyleType  // none | <counter-style-name> | symbols() | <string>
	hMaxLines       // max-lines: [ <integer [1,inf]> || auto ]
	hBlockEllipsis  // no-ellipsis | ellipsis | <string>
	hGapList        // column-rule-width, -style and -color and the row forms: lists with repeat() (gap.go)
)

const (
	fAuto = 1 << iota
	fNone
	fNoPct
	fNonNeg
	fNormal
	fVertical
	fLeading    // hReject: only a leading identifier is rejected
	fSizing     // a sizing property: fit-content() and calc-size() are values
	fAnchor     // anchor() and anchor-size() are values (inset properties)
	fAnchorSize // anchor-size() is a value (sizes and margins)
)

type handler struct {
	kind  hkind
	flags uint16
	kws   string   // keywords: the whole syntax for hKeyword, extra ones for hLength
	item  itemKind // the item grammar of an hList
}

var (
	handlers [len(propTable) + 1]handler

	pColor, pFontSize, pFontFamily, pAnimationDelay, pAnimationDelayStart, pFontWeight, pDisplay, pPosition, pFloat, pOverflowX, pOverflowY, pAll, pColorScheme, pLineHeight, pBackgroundImage, pBackgroundPosition, pBackgroundPositionX, pBackgroundPositionY Prop
	pBoxShadow                                                                                                                                                                                                                                                  Prop
	pOutlineColor, pOutlineStyle, pOutlineWidth                                                                                                                                                                                                                 Prop
)

func init() {
	for i := range propTable {
		if k := propTable[i].kws; k != "" && propTable[i].alias == "" {
			handlers[i+1] = handler{kind: hKeyword, kws: k}
		}
	}
	set := func(names string, h handler) {
		for _, n := range splitSpace(names) {
			handlers[mustProp(n)] = h
		}
	}
	set("color background-color caret-color text-decoration-color border-top-color border-right-color border-bottom-color border-left-color", handler{kind: hColor})
	handlers[mustProp("caret-color")].flags = fAuto
	handlers[mustProp("outline-color")] = handler{kind: hColor, flags: fAuto}
	set("flex-grow flex-shrink", handler{kind: hFlexFactor})
	// Flexbox 1, 7.2: content | <'width'>. A bare non-zero number or a
	// negative length is invalid, as it is for width.
	set("flex-basis", handler{kind: hLength, flags: fAuto | fNonNeg | fSizing, kws: "content min-content max-content fit-content stretch -webkit-fill-available"})
	set("opacity fill-opacity stroke-opacity flood-opacity stop-opacity shape-image-threshold", handler{kind: hOpacity})
	set("top right bottom left inset-block-start inset-block-end inset-inline-start inset-inline-end margin-top margin-right margin-bottom margin-left margin-block-start margin-block-end margin-inline-start margin-inline-end",
		handler{kind: hLength, flags: fAuto})
	set("padding-top padding-right padding-bottom padding-left padding-block-start padding-block-end padding-inline-start padding-inline-end",
		handler{kind: hLength, flags: fNonNeg})
	set("width height min-width min-height", handler{kind: hLength, flags: fAuto | fNonNeg | fSizing, kws: "min-content max-content fit-content stretch -webkit-fill-available"})
	set("max-width max-height", handler{kind: hLength, flags: fNone | fNonNeg | fSizing, kws: "min-content max-content fit-content stretch -webkit-fill-available"})
	set("outline-offset", handler{kind: hLength, flags: fNoPct, kws: "inset"})
	set("text-indent", handler{kind: hTextIndent})
	set("letter-spacing", handler{kind: hLength, flags: fNormal | fNoPct})
	// Text 4, word-spacing: a percentage is of the width of a space, so it
	// stays a percentage in the computed value; letter-spacing takes lengths only.
	set("word-spacing", handler{kind: hLength, flags: fNormal})
	set("row-gap column-gap", handler{kind: hLength, flags: fNormal | fNonNeg})
	set("outline-width border-top-width border-right-width border-bottom-width border-left-width", handler{kind: hBorderWidth})
	set("text-shadow", handler{kind: hTextShadow})
	set("font-size", handler{kind: hFontSize})
	set("font-weight", handler{kind: hFontWeight})
	set("font-style", handler{kind: hFontStyle})
	set("font-stretch", handler{kind: hFontStretch})
	set("background-position-x", handler{kind: hBgPosition})
	set("background-position-y", handler{kind: hBgPosition, flags: fVertical})
	set("background-size", handler{kind: hBgSize})
	set("font-family", handler{kind: hFontFamily})
	set("display", handler{kind: hDisplay})
	set("overflow-x overflow-y", handler{kind: hOverflow})
	set("clip", handler{kind: hClip})
	set("border-image-slice", handler{kind: hBorderImageSlice})
	set("border-image-width", handler{kind: hBorderImageSides, flags: fAuto | fNonNeg})
	set("border-image-outset", handler{kind: hBorderImageSides, flags: fNoPct | fNonNeg})
	set("border-image-repeat", handler{kind: hBorderImageRepeat})
	set("line-height", handler{kind: hLineHeight})
	set("transition-delay", handler{kind: hTime})
	set("transition-duration", handler{kind: hTime, flags: fNonNeg})
	set("animation-duration", handler{kind: hTimeAuto, flags: fNonNeg})
	set("animation-delay-start animation-delay-end", handler{kind: hTime})
	set("animation-direction", handler{kind: hList, item: itemKeyword, kws: "normal reverse alternate alternate-reverse"})
	set("animation-fill-mode", handler{kind: hList, item: itemKeyword, kws: "none forwards backwards both"})
	set("animation-play-state", handler{kind: hList, item: itemKeyword, kws: "running paused"})
	set("animation-name", handler{kind: hList, item: itemName})
	set("animation-iteration-count", handler{kind: hList, item: itemCount})
	set("animation-timing-function transition-timing-function", handler{kind: hList, item: itemEasing})
	set("transition-property", handler{kind: hList, item: itemProp})
	set("background-image", handler{kind: hImage})
	set("mask-image -webkit-mask-image border-image-source list-style-image", handler{kind: hImageAny})
	set("clip-path", handler{kind: hClipPath})
	set("speak-as", handler{kind: hSpeakAs})
	set("content", handler{kind: hContent})
	set("z-index", handler{kind: hIntegerAuto})
	set("order", handler{kind: hInteger})
	set("container-name", handler{kind: hContainerName})
	set("container-type", handler{kind: hContainerType})
	// Grid 3 4.2: normal | <length-percentage [0,inf]> | infinite.
	set("fit-tolerance", handler{kind: hLength, flags: fNormal | fNonNeg, kws: "infinite"})
	set("column-count", handler{kind: hColumnCount})
	set("tab-size", handler{kind: hTabSize})
	set("column-width column-height", handler{kind: hLength, flags: fAuto | fNoPct | fNonNeg})
	set("speak", handler{kind: hKeyword, kws: "auto never always normal none spell-out"})
	set("visibility", handler{kind: hKeyword, kws: "visible hidden collapse"})
	set("position", handler{kind: hKeyword, kws: "static relative absolute fixed sticky -webkit-sticky"})
	set("float", handler{kind: hKeyword, kws: "none left right inline-start inline-end"})
	set("clear", handler{kind: hKeyword, kws: "none left right both inline-start inline-end"})
	set("pointer-events", handler{kind: hKeyword, kws: "auto none visiblepainted visiblefill visiblestroke visible painted fill stroke all bounding-box"})
	set("outline-style border-top-style border-right-style border-bottom-style border-left-style", handler{kind: hKeyword, kws: "none hidden dotted dashed solid double groove ridge inset outset"})
	handlers[mustProp("outline-style")].kws = strings.Replace(handlers[mustProp("outline-style")].kws, " hidden", "", 1) + " auto"
	// Text 3 2.1, in full: the case keyword, full-width and full-size-kana
	// combine in any order and compute in the order of the grammar.
	set("text-transform", handler{kind: hTextTransform})
	set("grid-lanes-direction", handler{kind: hLanesDirection})
	// anchor-center is a value of align-self and justify-self only in Chrome 156.
	set("align-items justify-items", handler{kind: hReject, kws: "anchor-center"})
	// Masonry layout is the grid-lanes display now, not a track list value
	// (Grid 3); a leading masonry keyword makes the track list invalid.
	set("grid-template-columns grid-template-rows", handler{kind: hReject, flags: fLeading, kws: "masonry"})
	// Page 3: auto or a custom identifier; a string is not one.
	set("page", handler{kind: hIdent})
	set("color-scheme", handler{kind: hScheme})
	set("object-position", handler{kind: hPosition})
	set("max-lines", handler{kind: hMaxLines})
	set("list-style-type", handler{kind: hListStyleType})
	set("block-ellipsis", handler{kind: hBlockEllipsis})
	// Anchor Positioning 1 3.2 and 5.1.
	for _, n := range splitSpace("top right bottom left inset-block-start inset-block-end inset-inline-start inset-inline-end") {
		handlers[mustProp(n)].flags |= fAnchor
	}
	for _, n := range splitSpace("margin-top margin-right margin-bottom margin-left margin-block-start margin-block-end margin-inline-start margin-inline-end width height min-width min-height max-width max-height") {
		handlers[mustProp(n)].flags |= fAnchorSize
	}
	pColor, pFontSize, pFontWeight, pDisplay = mustProp("color"), mustProp("font-size"), mustProp("font-weight"), mustProp("display")
	pFontFamily = mustProp("font-family")
	pLineHeight = mustProp("line-height")
	pBackgroundImage = mustProp("background-image")
	pBackgroundPosition, pBackgroundPositionX, pBackgroundPositionY = mustProp("background-position"), mustProp("background-position-x"), mustProp("background-position-y")
	pAnimationDelay, pAnimationDelayStart = mustProp("animation-delay"), mustProp("animation-delay-start")
	pPosition, pFloat = mustProp("position"), mustProp("float")
	pOverflowX, pOverflowY = mustProp("overflow-x"), mustProp("overflow-y")
	pAll = mustProp("all")
	pColorScheme = mustProp("color-scheme")
	pBoxShadow = mustProp("box-shadow")
	pOutlineColor, pOutlineStyle, pOutlineWidth = mustProp("outline-color"), mustProp("outline-style"), mustProp("outline-width")
}

func (s *Style) lenCtx() *lenCtx {
	rfs := s.ctx.defaultFS()
	if s.root != nil && s.root != s {
		rfs = s.root.fontSize
	} else if s.root == s && s.fontSize > 0 {
		rfs = s.fontSize
	}
	fs := s.fontSize
	if fs == 0 {
		fs = s.ctx.defaultFS()
	}
	if lc := s.lc.Load(); lc != nil && lc.fontSize == fs && lc.rootFontSize == rfs {
		return lc
	}
	lc := &lenCtx{fontSize: fs, rootFontSize: rfs, viewW: s.ctx.viewW(), viewH: s.ctx.viewH(), cq: true}
	if s.el != nil {
		lc.cqf = s.el.Containers
	}
	if s.ctx != nil && s.ctx.Metrics != nil {
		st := s
		if s.id == 0 {
			st = s.parent // a font view measures the parent's font
		}
		ctx := s.ctx
		lc.fm = func(root bool) [4]float64 { return measureFont(ctx, st, root) }
	}
	// ch is the advance of "0" along the inline axis; in upright vertical text
	// that is its height (Values 4 section 6.1.1).
	lc.up = func(root bool) bool {
		st := s
		if s.id == 0 {
			st = s.parent
		}
		if root && st != nil {
			st = st.root
		}
		return uprightVertical(st)
	}
	s.lc.Store(lc)
	return lc
}

// uprightVertical reports a style in a vertical writing mode whose text is
// set upright, so that its inline advance runs down the page.
func uprightVertical(st *Style) bool {
	if st == nil {
		return false
	}
	switch st.Get("writing-mode") {
	case "vertical-rl", "vertical-lr":
		return st.Get("text-orientation") == "upright"
	}
	return false
}

// measure asks the context's metrics hook for the font of the style, or of
// its root element; a style that does not exist (the parent of the root) has
// the initial font. Answers are kept per font, since many elements share one.
func measureFont(c *Context, s *Style, root bool) [4]float64 {
	families, weight, style, stretch := []string{"serif"}, 400.0, "normal", 100.0
	wm, orient := "horizontal-tb", "mixed"
	st := s
	if root && st != nil {
		st = st.root
	}
	if st != nil {
		families = splitFamilies(st.GetProp(pFontFamily))
		weight = parseFloatPrefix(st.GetProp(pFontWeight), weight)
		style = st.Get("font-style")
		stretch = parseFloatPrefix(st.Get("font-stretch"), stretch)
		wm, orient = st.Get("writing-mode"), st.Get("text-orientation")
	}
	key := strings.Join(families, "\x00") + "\x01" + fmtNum(weight) + "\x01" + style + "\x01" + fmtNum(stretch) + "\x01" + wm + "\x01" + orient
	c.metricsMu.Lock()
	if v, ok := c.metricsCache[key]; ok {
		c.metricsMu.Unlock()
		return v
	}
	c.metricsMu.Unlock()
	v := c.Metrics(FontSpec{Families: families, Weight: weight, Style: style, Stretch: stretch, WritingMode: wm, TextOrientation: orient})
	for i := range v {
		if !(v[i] > 0) || math.IsInf(v[i], 0) {
			v[i] = 0
		}
	}
	c.metricsMu.Lock()
	if c.metricsCache == nil {
		c.metricsCache = map[string][4]float64{}
	}
	if len(c.metricsCache) < 1024 {
		c.metricsCache[key] = v
	}
	c.metricsMu.Unlock()
	return v
}

// splitFamilies lists the names of a computed font-family value, unquoted.
func splitFamilies(v string) []string {
	var out []string
	for _, part := range splitTopLevelCommas(v) {
		part = strings.TrimSpace(part)
		if n := len(part); n >= 2 && (part[0] == '"' || part[0] == '\'') && part[n-1] == part[0] {
			part = strings.NewReplacer("\\\"", "\"", "\\'", "'", "\\\\", "\\").Replace(part[1 : n-1])
		}
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// splitTopLevelCommas splits at commas outside quotes.
func splitTopLevelCommas(v string) []string {
	var out []string
	start, quote := 0, byte(0)
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == ',':
			out = append(out, v[start:i])
			start = i + 1
		}
	}
	return append(out, v[start:])
}

// parseFloatPrefix reads the number at the start of s (a computed weight or a
// stretch percentage), or returns def.
func parseFloatPrefix(s string, def float64) float64 {
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.' || s[end] == '-') {
		end++
	}
	if f, err := strconv.ParseFloat(s[:end], 64); err == nil {
		return f
	}
	return def
}

func (s *Style) colorCtx() *colorCtx {
	return &colorCtx{math: mathCtx{len: s.lenCtx()}, dark: s.dark, current: s.color, hasCurrent: true}
}

// computeValue turns a value (after substitution) into the serialized computed
// value of p on this element. It reports false when the value does not match
// the property's grammar.
func (s *Style) computeValue(p Prop, v value) (string, bool) {
	if v.empty() || v.kw != wideNone {
		return "", false
	}
	h := handlers[p]
	if p == pPosition && runningPosition(v) {
		return serializeTokens(v.t, v.lo, v.hi), true
	}
	switch h.kind {
	case hKeyword:
		out, ok := keywordValue(v, h.kws)
		if ok && strings.HasPrefix(out, "-internal-") {
			// Engine-internal keywords (browsers hide them from pages, this
			// library takes them from any source).
			pa := "start"
			for up := s.parent; up != nil; up = up.parent {
				if pa = up.GetProp(p); pa != "match-parent" {
					break
				}
			}
			switch {
			case out == "-internal-center" && pa == "start":
				// Centred unless the parent aligns text some other way, as th
				// is in the HTML rendering rules.
				out = "center"
			case out == "-internal-table" && strings.HasPrefix(pa, "-webkit-"):
				// A -webkit- keyword moves the table and stops there.
				out = "start"
			default:
				out = pa
			}
		}
		return out, ok
	case hColor:
		c := v.cursor()
		if h.flags&fAuto != 0 {
			if id, ok := peekIdent(c); ok && id == "auto" {
				c.ident()
				if p == pOutlineColor && s.GetProp(pOutlineStyle) != "auto" {
					// CSS UI 4, outline-color: auto is currentcolor unless the outline is auto.
					return s.color.String(), c.done()
				}
				return "auto", c.done()
			}
		}
		if id, ok := peekIdent(c); ok && id == "currentcolor" {
			c.ident()
			if !c.done() {
				return "", false
			}
			return s.color.String(), true
		}
		cc := s.colorCtx()
		if p == pColor {
			// currentcolor in color's own value is the inherited color.
			cc.current = s.inheritedColor()
		}
		col, ok := cc.parseColor(c)
		if !ok || !c.done() {
			return "", false
		}
		return col.String(), true
	case hLength:
		return s.lengthValue(v, h)
	case hBorderWidth:
		return s.borderWidth(p, v)
	case hOpacity:
		return s.opacityValue(v)
	case hFlexFactor:
		return s.nonNegativeNumber(v)
	case hFontSize:
		px, ok := s.fontSizeValue(v)
		return pxString(px), ok
	case hFontWeight:
		w, ok := s.fontWeightValue(v)
		return fmtNum(w), ok
	case hBgSize:
		return s.bgSizeValue(v)
	case hBgPosition:
		return s.bgPositionValue(v, h.flags&fVertical != 0)
	case hFontStretch:
		return s.fontStretchValue(v)
	case hFontStyle:
		return s.fontStyleValue(v)
	case hFontFamily:
		return fontFamilyValue(v)
	case hDisplay:
		return s.displayValue(v)
	case hOverflow:
		return s.overflowValue(p, v)
	case hClip:
		return s.clipValue(v)
	case hBorderImageSlice:
		return s.borderImageSlice(v)
	case hBorderImageSides:
		return s.borderImageValue(v, components(v), h)
	case hBorderImageRepeat:
		return borderImageRepeat(v)
	case hLineHeight:
		return s.lineHeightValue(v)
	case hTime, hTimeAuto:
		out, ok := s.timeValue(v, h.kind == hTimeAuto, h.flags&fNonNeg != 0)
		if ok && h.kind == hTimeAuto {
			out = s.durationForTimelines(out)
		}
		return out, ok
	case hList:
		return s.listValue(v, h.item, h.kws)
	case hImage:
		return s.imageList(v)
	case hImageAny:
		return s.resolveContainerUnits(s.resolveLightDark(serializeTokens(v.t, v.lo, v.hi))), true
	case hClipPath:
		return s.clipPathValue(v)
	case hSpeakAs:
		return speakAsValue(v)
	case hContent:
		return s.contentValue(v)
	case hTextIndent:
		return s.textIndentValue(v)
	case hPosition:
		return s.positionValue(v)
	case hGapList:
		return s.gapListValue(p, v)
	case hListStyleType:
		if id, ok := peekIdent(v.cursor()); ok && id == "none" {
			return keywordValue(v, "none")
		}
		return listStyleTypeValue(v)
	case hMaxLines:
		return maxLinesValue(v)
	case hBlockEllipsis:
		return blockEllipsisValue(v)
	case hLanesDirection:
		return lanesDirectionValue(v)
	case hTextTransform:
		return textTransformValue(v)
	case hContainerName:
		return containerNameValue(v)
	case hContainerType:
		return containerTypeValue(v)
	case hTabSize:
		return s.tabSizeValue(v)
	case hColumnCount:
		// Multicol 1 3.1: a literal below 1 is invalid; a calculation is
		// clamped to the range (Values 4 10.9).
		cc := v.cursor()
		if id, ok := peekIdent(cc); ok {
			cc.ident()
			return id, id == "auto" && cc.done()
		}
		cc.ws()
		if cc.kind() == css.Number && cc.t.Number(cc.i) < 1 {
			return "", false
		}
		out, ok := s.integerValue(v, false)
		if ok && len(out) > 0 && out[0] == '-' || out == "0" {
			out = "1"
		}
		return out, ok
	case hScheme:
		str, _, ok := s.parseScheme(v)
		return str, ok
	case hReject:
		if h.flags&fLeading != 0 {
			if id, ok := peekIdent(v.cursor()); ok && identWord(h.kws, id) {
				return "", false
			}
		} else if rejectsIdent(v, h.kws) {
			return "", false
		}
	case hIdent:
		c := v.cursor()
		id, ok := c.ident()
		if !ok || !c.done() {
			return "", false
		}
		return css.SerializeIdent(id), true
	case hInteger, hIntegerAuto:
		return s.integerValue(v, h.kind == hIntegerAuto)
	case hShadow, hTextShadow:
		return s.shadowValue(v, h.kind == hShadow)
	}
	if isFontProp(p) {
		return s.fontView().foldMath(v), true
	}
	return serializeTokens(v.t, v.lo, v.hi), true
}

// foldMath serializes a value as written but with every math function that
// folds to a single number, length, angle or percentage replaced by that value
// (Values 4 §10.12): font-feature-settings "swsh" calc(1em / 1px) computes
// to "swsh" 10. A calculation a percentage keeps open stays as written.
func (s *Style) foldMath(v value) string {
	var b strings.Builder
	m := mathCtx{len: s.lenCtx()}
	folded := false
	for i := v.lo; i < v.hi; {
		if v.t.Kind(i) == css.Function && isMathFn(v.t.Value(i)) {
			if r, next, ok := m.parse(v.t, i); ok && !r.opaque() && r.kw == "" && !r.none && (r.pctOnly() || !r.hasPct) &&
				!math.IsNaN(r.v) && !math.IsInf(r.v, 0) && !math.IsNaN(r.pct) && !math.IsInf(r.pct, 0) {
				b.WriteString(r.rawString())
				folded = true
				i = next
				continue
			}
		}
		b.WriteString(v.t.Raw(i))
		i++
	}
	if !folded {
		return serializeTokens(v.t, v.lo, v.hi)
	}
	if nv, ok := textValue(b.String()); ok {
		return serializeTokens(nv.t, nv.lo, nv.hi)
	}
	return serializeTokens(v.t, v.lo, v.hi)
}

// pxString writes a length in px with six significant digits, as browsers do
// (13.3333px, 37.7953px); fmtNum's six decimals would keep more digits.
func pxString(px float64) string {
	if a := math.Abs(px); a >= 1e-4 && a < 1e15 && px != math.Trunc(px) {
		px, _ = strconv.ParseFloat(strconv.FormatFloat(px, 'e', 5, 64), 64)
	}
	return fmtNum(px) + "px"
}

func peekIdent(c *cur) (string, bool) {
	save := c.i
	id, ok := c.ident()
	c.i = save
	return id, ok
}

// rejectsIdent reports whether a top-level identifier of the value is one of kws.
func rejectsIdent(v value, kws string) bool {
	for i := v.lo; i < v.hi; i++ {
		if v.t.Kind(i) == css.Ident && identWord(kws, asciiLower(v.t.Value(i))) {
			return true
		}
	}
	return false
}

func keywordValue(v value, kws string) (string, bool) {
	c := v.cursor()
	id, ok := c.ident()
	if !ok || !c.done() {
		return "", false
	}
	for k := range strings.SplitSeq(kws, " ") {
		if k == id {
			return id, true
		}
	}
	return "", false
}

// numeric evaluates a single numeric component (number, percentage, dimension
// or math function) with the element's length context.
func (s *Style) numeric(c *cur) (cv, bool, bool) { return s.numericA(c, 0) }

// numericA is numeric with the anchor functions in anchors as operands.
func (s *Style) numericA(c *cur, anchors uint8) (cv, bool, bool) {
	return s.numericAD(c, anchors, 0)
}

// numericAD is numericA inside depth anchor functions.
func (s *Style) numericAD(c *cur, anchors uint8, depth int) (cv, bool, bool) {
	c.ws()
	if c.i >= c.hi {
		return cv{}, false, false
	}
	m := mathCtx{len: s.lenCtx(), anchors: anchors, sty: s, anchorDepth: depth}
	k := c.t.Kind(c.i)
	switch k {
	case css.Function:
		if _, isA := isAnchorFn(c.t.Value(c.i)); isA {
			v, next, ok := m.anchorOperand(c.t, c.i)
			if ok {
				c.i = next
			}
			return v, ok, true
		}
		if !isMathFn(c.t.Value(c.i)) {
			return cv{}, false, false
		}
		v, next, ok := m.parse(c.t, c.i)
		if !ok || v.kw != "" || v.none {
			return cv{}, false, false
		}
		c.i = next
		return v, true, true
	case css.Number, css.Percentage, css.Dimension:
		v, ok := m.operand(c.t, c.i)
		c.i++
		return v, ok, false
	}
	return cv{}, false, false
}

func finite(v float64) float64 {
	switch {
	case math.IsNaN(v):
		return 0
	case math.IsInf(v, 1):
		return maxFloat32
	case math.IsInf(v, -1):
		return -maxFloat32
	}
	return v
}

// lengthString serializes a length-percentage result.
func lengthString(r cv) string {
	if r.opaque() {
		if r.isFn {
			return r.text
		}
		return "calc(" + r.text + ")"
	}
	// A calculation that is NaN has no length to resolve to, and neither has
	// the sum of opposite infinities, whatever the percentage is of (Values 4
	// §10.9: the result of an invalid operation is NaN, which computes to zero).
	if r.hasPct && (math.IsNaN(r.pct) || math.IsInf(r.v, 0) && math.IsInf(r.pct, 0) && (r.v > 0) != (r.pct > 0)) {
		return "0px"
	}
	r.v, r.pct = finite(r.v), finite(r.pct)
	if r.hasPct && r.kind == dkLen && r.v == 0 {
		r.kind = dkNum // a sum whose length part is zero is the percentage alone
	}
	switch {
	case r.pctOnly():
		return fmtNum(r.pct) + "%"
	case !r.hasPct:
		return pxString(r.v)
	}
	return "calc(" + r.rawString() + ")"
}

// lengthValue computes <length-percentage> with the keywords the handler allows.
func (s *Style) lengthValue(v value, h handler) (string, bool) {
	c := v.cursor()
	c.ws()
	if h.flags&fSizing != 0 {
		if out, isFn, ok := s.sizingFunction(c, 0); isFn {
			if !ok || !c.done() {
				return "", false
			}
			return out, true
		}
	}
	if c.kind() == css.Ident {
		id, _ := c.ident()
		if !c.done() {
			return "", false
		}
		switch {
		case id == "auto" && h.flags&fAuto != 0, id == "none" && h.flags&fNone != 0, id == "normal" && h.flags&fNormal != 0:
			return id, true
		}
		for k := range strings.SplitSeq(h.kws, " ") {
			if k == id {
				return id, true
			}
		}
		return "", false
	}
	// a bare 0 is a length
	if c.kind() == css.Number && c.t.Number(c.i) == 0 {
		c.i++
		if !c.done() {
			return "", false
		}
		return "0px", true
	}
	var anchors uint8
	if h.flags&fAnchor != 0 {
		anchors = anchorFn | anchorSize
	} else if h.flags&fAnchorSize != 0 {
		anchors = anchorSize
	}
	r, ok, isFn := s.numericA(c, anchors)
	if !ok || !c.done() {
		return "", false
	}
	if r.kind != dkLen && !r.pctOnly() {
		return "", false
	}
	if r.hasPct && h.flags&fNoPct != 0 {
		return "", false
	}
	if h.flags&fNonNeg != 0 && !r.opaque() {
		if !isFn && (r.v < 0 || r.pct < 0) {
			return "", false
		}
		// A sum of a length and a percentage cannot be clamped term by
		// term: its sign is known only when the percentage resolves.
		if r.v < 0 && (!r.hasPct || r.pct == 0) {
			r.v = 0
		}
		if r.pct < 0 && r.v == 0 {
			r.pct = 0
		}
	}
	return lengthString(r), true
}

// tabSizeValue computes tab-size: a non-negative <number> or <length> (Text 3
// section 6.2). A percentage, a negative value and any keyword are invalid.
func (s *Style) tabSizeValue(v value) (string, bool) {
	c := v.cursor()
	c.ws()
	if c.kind() == css.Number {
		n := c.t.Number(c.i)
		c.i++
		if !c.done() || n < 0 {
			return "", false
		}
		return fmtNum(n), true
	}
	return s.lengthValue(v, handler{kind: hLength, flags: fNoPct | fNonNeg})
}

// borderWidthPx computes a border width as the cascade holds it: snapped to
// whole pixels, before the width of a border without a style is dropped.
func (s *Style) borderWidthPx(p Prop, v value) (float64, bool) {
	c := v.cursor()
	var px float64
	if id, ok := peekIdent(c); ok {
		c.ident()
		switch id {
		case "thin":
			px = 1
		case "medium":
			px = 3
		case "thick":
			px = 5
		default:
			return 0, false
		}
		if !c.done() {
			return 0, false
		}
	} else {
		str, ok := s.lengthValue(v, handler{kind: hLength, flags: fNoPct | fNonNeg})
		if !ok {
			return 0, false
		}
		px = parsePx(str)
	}
	// Widths snap to whole pixels: a width under one pixel becomes one, the
	// rest round down (Backgrounds 3 §4.2, "snapped as a border width").
	if px > 0 {
		px = math.Max(1, math.Floor(px))
	}
	return px, true
}

// borderDrawn reports whether the border width property p has a style that
// draws: a border with no style has no width (Backgrounds 3 §4.2). An
// outline's width does not depend on its style (UI 4, outline-width).
func (s *Style) borderDrawn(p Prop) bool {
	name := p.Name()
	if strings.HasSuffix(name, "-width") && p != pOutlineWidth {
		if sp, ok := Lookup(name[:len(name)-5] + "style"); ok {
			if st := s.GetProp(sp); st == "none" || st == "hidden" {
				return false
			}
		}
	}
	return true
}

func (s *Style) borderWidth(p Prop, v value) (string, bool) {
	px, ok := s.borderWidthPx(p, v)
	if !ok {
		return "", false
	}
	if !s.borderDrawn(p) {
		px = 0
	}
	return pxString(px), true
}

// inheritedBorderWidth is the width border-*-width: inherit takes. Browsers
// pass on the width the parent specified, not the 0 that getComputedStyle
// shows for a border without a style (Backgrounds 3 section 4.2 makes the
// computed value 0 there, but inheritance copies the specified width). With
// nothing specified up the tree it is medium.
func (s *Style) inheritedBorderWidth(p Prop) string {
	for st := s; st != nil; st = st.parent {
		r := st.resolve(p)
		if r.kind == resInherit {
			continue
		}
		if r.kind == resValue {
			if v, ok := st.effective(p, r.e); ok {
				if px, ok := st.borderWidthPx(p, v); ok {
					return pxString(px)
				}
			}
		}
		break
	}
	return "3px"
}

func parsePx(s string) float64 {
	s = strings.TrimSuffix(s, "px")
	var v float64
	neg := false
	i := 0
	if i < len(s) && s[i] == '-' {
		neg = true
		i++
	}
	frac := 0.0
	scale := 1.0
	seenDot := false
	for ; i < len(s); i++ {
		switch ch := s[i]; {
		case ch == '.':
			seenDot = true
		case ch >= '0' && ch <= '9':
			if seenDot {
				scale /= 10
				frac += float64(float64(ch-'0') * scale)
			} else {
				v = float64(v*10) + float64(ch-'0')
			}
		}
	}
	v += frac
	if neg {
		v = -v
	}
	return v
}

// nonNegativeNumber reads a <number [0,inf]>: a negative
// literal is invalid, and a calc() result below zero is clamped to zero.
func (s *Style) nonNegativeNumber(v value) (string, bool) {
	c := v.cursor()
	r, ok, _ := s.numeric(c)
	if !ok || !c.done() || r.kind != dkNum || r.hasPct || !r.plain() {
		return "", false
	}
	x := r.v
	if math.IsNaN(x) {
		x = 0
	}
	if x < 0 {
		if !strings.HasPrefix(asciiLower(serializeTokens(v.t, v.lo, v.hi)), "calc(") {
			return "", false
		}
		x = 0
	}
	// Values 4, 10.7: infinity clamps to the largest supported value.
	if x > maxFloat32 {
		x = maxFloat32
	}
	return fmtNum(x), true
}

func (s *Style) opacityValue(v value) (string, bool) {
	c := v.cursor()
	r, ok, _ := s.numeric(c)
	if !ok || !c.done() {
		return "", false
	}
	var x float64
	switch {
	case r.pctOnly():
		x = r.pct / 100
	case r.kind == dkNum && !r.hasPct && r.plain():
		x = r.v
	default:
		return "", false
	}
	if math.IsNaN(x) {
		x = 0
	}
	return fmtNum(math.Max(0, math.Min(1, x))), true
}

// fontSizeKeywordsMono is the keyword scale when the font family is the generic
// monospace alone: the default fixed size is 13px against 16px (HTML,
// "Rendering"; Fonts 4 section 2.5 leaves the table to the user agent). The
// values are the ones Chrome's scale gives for a 13px medium.
var fontSizeKeywordsMono = map[string]float64{
	"xx-small": 9, "x-small": 10, "small": 12, "medium": 13, "large": 16, "x-large": 20, "xx-large": 26, "xxx-large": 39,
}

// monoRatio is the fixed default font size over the standard one (13px / 16px).
const monoRatio = 13.0 / 16.0

var fontSizeKeywords = map[string]float64{
	"xx-small": 9, "x-small": 10, "small": 13, "medium": 16, "large": 18, "x-large": 24, "xx-large": 32, "xxx-large": 48,
}

// monospaceOnly reports whether the computed font-family is the generic
// monospace by itself. Only then does the fixed default font size apply: a
// list that has anything else in it, ui-monospace or a named family keeps the
// standard size.
func (s *Style) monospaceOnly() bool {
	r := s.resolve(pFontFamily)
	switch r.kind {
	case resInherit:
		return s.parent != nil && s.parent.mono
	case resValue:
		v, ok := s.effective(pFontFamily, r.e)
		if !ok {
			return false
		}
		c := v.cursor()
		id, ok := c.ident()
		return ok && c.done() && asciiEq(id, "monospace")
	}
	return false
}

// basisFontSize is the size that em, percentages, larger, smaller and
// inheritance start from. A monospace-only element under a parent that is not
// monospace starts from the parent's size scaled to the fixed default, so
// font-family: monospace alone gives 13px under a 16px parent while an
// explicit length is taken as written.
func (s *Style) basisFontSize() float64 {
	pfs := s.parentFontSize()
	if s.mono && (s.parent == nil || !s.parent.mono) {
		pfs *= monoRatio
	}
	return pfs
}

func (s *Style) parentFontSize() float64 {
	if s.parent != nil {
		return s.parent.fontSize
	}
	return s.ctx.defaultFS()
}

// fontSizeValue computes font-size in px (Fonts 4 §2.5): em and percentages
// are relative to the parent's font size; larger and smaller step by 1.2.
func (s *Style) fontSizeValue(v value) (float64, bool) {
	c := v.cursor()
	c.ws()
	pfs := s.basisFontSize()
	if c.kind() == css.Ident {
		id, _ := c.ident()
		if !c.done() {
			return 0, false
		}
		if px, ok := fontSizeKeywordsMono[id]; ok && s.mono {
			return px * s.ctx.defaultFS() / 16, true
		}
		if px, ok := fontSizeKeywords[id]; ok {
			if px == 16 {
				return s.ctx.defaultFS(), true
			}
			return px * s.ctx.defaultFS() / 16, true
		}
		switch id {
		case "larger":
			return pfs * 1.2, true
		case "smaller":
			return pfs / 1.2, true
		case "math":
			return pfs, true
		}
		return 0, false
	}
	lc := *s.fontView().lenCtx()
	lc.fontSize = pfs
	m := mathCtx{len: &lc}
	if c.kind() == css.Number && c.t.Number(c.i) == 0 {
		c.i++
		return 0, c.done()
	}
	var r cv
	var ok bool
	switch c.kind() {
	case css.Function:
		if !isMathFn(c.t.Value(c.i)) {
			return 0, false
		}
		var next int
		r, next, ok = m.parse(c.t, c.i)
		c.i = next
	case css.Dimension, css.Percentage:
		r, ok = m.operand(c.t, c.i)
		c.i++
	}
	if !ok || !c.done() || r.opaque() {
		return 0, false
	}
	switch {
	case r.pctOnly():
		return finite(r.pct) * pfs / 100, true
	case r.kind == dkLen && r.hasPct:
		return math.Max(0, finite(r.v)+finite(r.pct)*pfs/100), true
	case r.kind == dkLen:
		if c.t.Kind(v.lo) != css.Function && r.v < 0 {
			return 0, false
		}
		return math.Max(0, finite(r.v)), true
	}
	return 0, false
}

// fontView is s as the font-* properties see it: font-relative lengths in them
// resolve against the parent's metrics, or the initial ones for the root
// (Values 4 §6.1.1).
func (s *Style) fontView() *Style {
	return &Style{ctx: s.ctx, parent: s.parent, root: s.root, fontSize: s.parentFontSize(), el: s.el}
}

// isFontProp reports whether p is a font-* property other than font-size.
func isFontProp(p Prop) bool {
	n := p.Name()
	return len(n) > 5 && n[:5] == "font-" && p != pFontSize
}

// bgSizeValue computes background-size (Backgrounds 3 section 2.9): per layer,
// cover, contain, or one or two of auto and a non-negative length-percentage.
// Browsers report a single length as the length and auto, and two autos as
// one.
func (s *Style) bgSizeValue(v value) (string, bool) {
	var layers []string
	ok := true
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		cs := components(newValue(v.t, lo, hi))
		if len(cs) == 0 || len(cs) > 2 {
			ok = false
			return false
		}
		if len(cs) == 1 && v.t.Kind(cs[0][0]) == css.Ident {
			switch id := asciiLower(v.t.Value(cs[0][0])); id {
			case "cover", "contain", "auto":
				layers = append(layers, id)
				return true
			}
		}
		var parts [2]string
		for i, c := range cs {
			str, good := s.lengthValue(newValue(v.t, c[0], c[1]), handler{kind: hLength, flags: fAuto | fNonNeg})
			if !good {
				ok = false
				return false
			}
			parts[i] = str
		}
		if len(cs) == 1 {
			parts[1] = "auto"
		}
		if parts[0] == "auto" && parts[1] == "auto" {
			layers = append(layers, "auto")
		} else {
			layers = append(layers, parts[0]+" "+parts[1])
		}
		return true
	})
	if !ok || len(layers) == 0 || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	return strings.Join(layers, ", "), true
}

// bgPositionValue computes background-position-x or -y (Backgrounds 3 §2.5,
// CSSOM): each layer is a keyword, a length-percentage, or a keyword with an
// offset from that edge. Keywords become percentages and an offset from the
// far edge becomes a calculation from 100%, as browsers report them.
func (s *Style) bgPositionValue(v value, vertical bool) (string, bool) {
	near, far := "left", "right"
	if vertical {
		near, far = "top", "bottom"
	}
	var parts []string
	ok := true
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		c := &cur{t: v.t, i: lo, hi: hi}
		var edge string
		if id, isID := peekIdent(c); isID {
			switch id {
			case near, far, "center":
				c.ident()
				edge = id
			default:
				ok = false
				return false
			}
		}
		var off string
		var r cv
		if !c.done() {
			if edge == "center" {
				ok = false
				return false
			}
			if c.kind() == css.Number && c.t.Number(c.i) == 0 {
				c.i++
				off = "0px"
				r = cv{kind: dkLen}
			} else {
				var good bool
				r, good, _ = s.numeric(c)
				if !good || r.kind != dkLen && !r.pctOnly() {
					ok = false
					return false
				}
				off = lengthString(r)
			}
			if !c.done() {
				ok = false
				return false
			}
		} else if edge == "" {
			ok = false
			return false
		}
		switch {
		case off == "" && edge == near:
			parts = append(parts, "0%")
		case off == "" && edge == "center":
			parts = append(parts, "50%")
		case off == "" && edge == far:
			parts = append(parts, "100%")
		case edge == "" || edge == near:
			parts = append(parts, off)
		case r.opaque():
			parts = append(parts, "calc(100% - ("+r.text+"))")
		case r.pctOnly():
			parts = append(parts, fmtNum(100-finite(r.pct))+"%")
		default:
			parts = append(parts, lengthString(cv{kind: dkLen, v: -finite(r.v), pct: 100 - finite(r.pct), hasPct: true}))
		}
		return true
	})
	if !ok || len(parts) == 0 || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

// fontStretchValue computes font-stretch (Fonts 4 §2.5): the keywords are
// percentages, and a percentage is kept, never below 0.
func (s *Style) fontStretchValue(v value) (string, bool) {
	c := v.cursor()
	c.ws()
	if c.kind() == css.Ident {
		id, _ := c.ident()
		if !c.done() {
			return "", false
		}
		switch id {
		case "ultra-condensed":
			return "50%", true
		case "extra-condensed":
			return "62.5%", true
		case "condensed":
			return "75%", true
		case "semi-condensed":
			return "87.5%", true
		case "normal":
			return "100%", true
		case "semi-expanded":
			return "112.5%", true
		case "expanded":
			return "125%", true
		case "extra-expanded":
			return "150%", true
		case "ultra-expanded":
			return "200%", true
		}
		return "", false
	}
	r, ok, _ := s.fontView().numeric(c)
	if !ok || !c.done() || !r.pctOnly() || r.pct < 0 {
		return "", false
	}
	return fmtNum(finite(r.pct)) + "%", true
}

func (s *Style) fontWeightValue(v value) (float64, bool) {
	c := v.cursor()
	c.ws()
	if c.kind() == css.Ident {
		id, _ := c.ident()
		if !c.done() {
			return 0, false
		}
		switch id {
		case "normal":
			return 400, true
		case "bold":
			return 700, true
		case "bolder", "lighter":
			w := 400.0
			if s.parent != nil {
				w = s.parent.fontWeight
			}
			if id == "bolder" {
				switch {
				case w < 350:
					return 400, true
				case w < 550:
					return 700, true
				case w < 900:
					return 900, true
				}
				return w, true
			}
			switch {
			case w < 100:
				return w, true
			case w < 550:
				return 100, true
			case w < 750:
				return 400, true
			}
			return 700, true
		}
		return 0, false
	}
	r, ok, isFn := s.fontView().numeric(c)
	if !ok || !c.done() || r.kind != dkNum || r.hasPct || !r.plain() {
		return 0, false
	}
	x := r.v
	if math.IsNaN(x) {
		x = 1
	}
	if !isFn && (x < 1 || x > 1000) {
		return 0, false
	}
	return math.Max(1, math.Min(1000, x)), true
}

func (s *Style) fontStyleValue(v value) (string, bool) {
	c := v.cursor()
	id, ok := c.ident()
	if !ok {
		return "", false
	}
	switch id {
	case "normal", "italic":
		return id, c.done()
	case "oblique":
		if c.done() {
			return "oblique", true
		}
		r, ok, isFn := s.fontView().numeric(c)
		if !ok || !c.done() || r.kind != dkAng || r.hasPct || !r.plain() {
			return "", false
		}
		if r.v < -90 || r.v > 90 {
			// A literal outside the range is invalid; a calculation is clamped
			// (Fonts 4, font-style).
			if !isFn {
				return "", false
			}
			r.v = math.Max(-90, math.Min(90, r.v))
		}
		if r.v == 0 {
			return "normal", true
		}
		return "oblique " + fmtNum(r.v) + "deg", true
	}
	return "", false
}

const reservedFamilyStarts = "serif sans-serif cursive fantasy monospace system-ui ui-serif ui-sans-serif ui-monospace ui-rounded math emoji fangsong inherit initial unset revert revert-layer default"

// fontFamilyValue validates a comma-separated family list and reports it with
// unquoted names where they are valid identifier sequences and quoted
// otherwise (CSSOM serialization of a font-family value).
func fontFamilyValue(v value) (string, bool) {
	t := v.t
	var parts []string
	ok := true
	any := false
	t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		any = true
		lo, hi = t.TrimWS(lo, hi)
		if lo >= hi {
			ok = false
			return false
		}
		if t.Kind(lo) == css.String && t.SkipWS(lo+1, hi) >= hi {
			parts = append(parts, familyName(t.Value(lo)))
			return true
		}
		var names []string
		for i := lo; i < hi; i++ {
			switch t.Kind(i) {
			case css.Whitespace:
			case css.Ident:
				names = append(names, t.Value(i))
			default:
				ok = false
				return false
			}
		}
		// Browsers refuse an unquoted name of several words that starts with
		// a generic family or a CSS-wide keyword ("serif x"), though Fonts 4
		// would read it as a family name.
		if len(names) > 1 && identWord(reservedFamilyStarts, asciiLower(names[0])) {
			ok = false
			return false
		}
		// A single identifier stays one; several words become a quoted
		// string, as browsers serialize an unquoted multi-word family name.
		if len(names) == 1 {
			if id := css.SerializeIdent(names[0]); id == names[0] {
				parts = append(parts, id)
			} else {
				parts = append(parts, css.SerializeString(names[0]))
			}
		} else {
			parts = append(parts, css.SerializeString(strings.Join(names, " ")))
		}
		return true
	})
	if !ok || !any || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

func (s *Style) lineHeightValue(v value) (string, bool) {
	c := v.cursor()
	c.ws()
	if c.kind() == css.Ident {
		id, _ := c.ident()
		return id, id == "normal" && c.done()
	}
	r, ok, _ := s.numeric(c)
	if !ok || !c.done() {
		return "", false
	}
	switch {
	case r.kind == dkNum && r.plain():
		if r.v < 0 {
			return "", false
		}
		return fmtNum(finite(r.v)), true
	case r.pctOnly():
		if r.pct < 0 {
			return "", false
		}
		return pxString(finite(r.pct) * s.fontSize / 100), true
	case r.kind == dkLen && !r.opaque():
		if r.v < 0 && !r.hasPct {
			return "", false
		}
		return pxString(math.Max(0, finite(r.v)+finite(r.pct)*s.fontSize/100)), true
	}
	return "", false
}

func (s *Style) overflowValue(p Prop, v value) (string, bool) {
	own, ok := keywordValue(v, "visible hidden clip scroll auto")
	if !ok {
		return "", false
	}
	// If one axis is neither visible nor clip, a visible axis computes to auto
	// (Overflow 3 §3.1); clip stays.
	other := pOverflowY
	if p == pOverflowY {
		other = pOverflowX
	}
	o := "visible"
	if i, ok := s.last[other]; ok {
		if r := s.resolveHist(i, false, false); r.kind == resValue {
			if ov, ok := keywordValue(r.e.v, "visible hidden clip scroll auto"); ok {
				o = ov
			}
		}
	}
	scrolls := func(x string) bool { return x != "visible" && x != "clip" }
	if scrolls(o) && own == "visible" {
		return "auto", true
	}
	return own, true
}

// clipValue accepts auto and rect() with four lengths or auto (Masking 1 §6.1).
func (s *Style) clipValue(v value) (string, bool) {
	c := v.cursor()
	c.ws()
	if c.kind() == css.Ident {
		id, _ := c.ident()
		return id, id == "auto" && c.done()
	}
	if c.kind() != css.Function || !asciiEq(c.t.Value(c.i), "rect") {
		return "", false
	}
	lo, hi := c.t.Inner(c.i)
	end := c.t.Next(c.i)
	var args []string
	inner := &cur{t: c.t, i: lo, hi: hi}
	for !inner.done() {
		if len(args) > 0 && inner.comma() {
			inner.ws()
		}
		if id, ok := peekIdent(inner); ok {
			inner.ident()
			if id != "auto" {
				return "", false
			}
			args = append(args, "auto")
			continue
		}
		r, ok, calculated := s.numeric(inner)
		zero := r.kind == dkNum && r.v == 0 && !calculated
		if !ok || !zero && r.kind != dkLen || r.hasPct {
			return "", false
		}
		args = append(args, pxString(finite(r.v)))
	}
	c.i = end
	if len(args) != 4 || !c.done() {
		return "", false
	}
	return "rect(" + strings.Join(args, ", ") + ")", true
}

// initFontSize resolves the computed font-size when the style is built.
func (s *Style) initFontSize() {
	s.mono = s.monospaceOnly()
	s.fontSize = s.basisFontSize()
	r := s.resolve(pFontSize)
	switch r.kind {
	case resInitial:
		s.fontSize = s.ctx.defaultFS()
		if s.mono {
			s.fontSize *= monoRatio
		}
	case resValue:
		if v, ok := s.effective(pFontSize, r.e); ok {
			if px, ok := s.fontSizeValue(v); ok {
				s.fontSize = px
				return
			}
		}
	}
}

// parseScheme reads a color-scheme value: normal, or light, dark and other
// identifiers in any order with only first or last (Color Adjust 1, section
// 2). It returns the computed text, which puts only last as browsers do, and
// whether the used scheme is dark: dark wins when it is listed and the host
// prefers it or light is not listed too.
func (s *Style) parseScheme(v value) (text string, dark, ok bool) {
	var words []string
	only, light, dk := false, false, false
	for i := v.lo; i < v.hi; i++ {
		switch v.t.Kind(i) {
		case css.Whitespace:
		case css.Ident:
			id := asciiLower(v.t.Value(i))
			switch id {
			case "only":
				if only {
					return "", false, false
				}
				only = true
				continue
			case "normal", "initial", "inherit", "unset", "revert", "revert-layer", "default":
				if id != "normal" || len(words) > 0 || only || i+1 != v.hi && v.t.SkipWS(i+1, v.hi) < v.hi {
					return "", false, false
				}
				return "normal", false, true
			case "light":
				light = true
			case "dark":
				dk = true
			default:
				id = css.SerializeIdent(v.t.Value(i)) // a custom ident keeps its case
			}
			words = append(words, id)
		default:
			return "", false, false
		}
	}
	if len(words) == 0 {
		return "", false, false
	}
	text = strings.Join(words, " ")
	if only {
		text += " only"
	}
	return text, dk && (!light || s.ctx.dark()), true
}

// initScheme resolves the used color scheme, which the system colors and
// light-dark() follow; it is inherited.
func (s *Style) initScheme() {
	s.dark = false
	if s.parent != nil {
		s.dark = s.parent.dark
	}
	r := s.resolve(pColorScheme)
	switch r.kind {
	case resInitial:
		s.dark = false
	case resValue:
		if v, ok := s.effective(pColorScheme, r.e); ok {
			if _, d, ok := s.parseScheme(v); ok {
				s.dark = d
			}
		}
	}
}

// inheritedColor is the color the parent computed, or the default text colour.
func (s *Style) inheritedColor() Color {
	if s.parent != nil {
		return s.parent.color
	}
	return s.systemColor("canvastext")
}

// initColor resolves the computed color when the style is built.
func (s *Style) initColor() {
	s.color = s.inheritedColor()
	r := s.resolve(pColor)
	switch r.kind {
	case resInitial:
		s.color = s.systemColor("canvastext")
	case resValue:
		v, ok := s.effective(pColor, r.e)
		if !ok {
			return
		}
		c := v.cursor()
		if col, ok := s.colorCtx().parseColor(c); ok && c.done() {
			s.color = col
		}
	}
}

func (s *Style) systemColor(name string) Color {
	tab := systemLight
	if s.dark {
		tab = systemDark
	}
	return rgba8(tab[name])
}

// initFontWeight resolves the computed font-weight when the style is built:
// bolder and lighter are relative to the parent's, and holding the number
// keeps inheritance from walking the parent chain.
func (s *Style) initFontWeight() {
	s.fontWeight = 400
	if s.parent != nil {
		s.fontWeight = s.parent.fontWeight
	}
	r := s.resolve(pFontWeight)
	switch r.kind {
	case resInitial:
		s.fontWeight = 400
	case resValue:
		if v, ok := s.effective(pFontWeight, r.e); ok {
			if w, ok := s.fontWeightValue(v); ok {
				s.fontWeight = w
			}
		}
	}
}

// familyName serializes a quoted family name: a single word that is a valid
// identifier and not a keyword that would change meaning (a generic family or
// a CSS-wide keyword) is written bare, anything else stays a quoted string.
func familyName(name string) string {
	if name == "" || strings.ContainsAny(name, " \t\n\r\f") || css.SerializeIdent(name) != name || name[0] >= '0' && name[0] <= '9' || name[0] == '-' && len(name) > 1 && name[1] >= '0' && name[1] <= '9' {
		return css.SerializeString(name)
	}
	switch asciiLower(name) {
	case "serif", "sans-serif", "cursive", "fantasy", "monospace", "system-ui", "ui-serif", "ui-sans-serif",
		"ui-monospace", "ui-rounded", "math", "emoji", "fangsong", "inherit", "initial", "unset", "default", "revert", "revert-layer":
		return css.SerializeString(name)
	}
	return name
}

// timeValue computes a comma-separated list of <time> values in seconds.
func (s *Style) timeValue(v value, auto, nonNeg bool) (string, bool) {
	var parts []string
	ok := true
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		c := &cur{t: v.t, i: lo, hi: hi}
		if id, isID := peekIdent(c); isID && auto {
			c.ident()
			if id != "auto" || !c.done() {
				ok = false
				return false
			}
			parts = append(parts, "auto")
			return true
		}
		r, good, _ := s.numeric(c)
		if !good || !c.done() || r.kind != dkTime || r.hasPct || !r.plain() || nonNeg && r.v < 0 {
			ok = false
			return false
		}
		parts = append(parts, fmtNum(finite(r.v))+"s")
		return true
	})
	if !ok || len(parts) == 0 || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	return strings.Join(parts, ", "), true
}

// durationForTimelines turns the auto in an animation-duration list into 0s
// for every animation driven by the document timeline, as browsers report it:
// auto only stays for an animation with a scroll, view or no timeline
// (Scroll-driven Animations 1 §4.1; a time-based animation has no use for it).
func (s *Style) durationForTimelines(list string) string {
	if !strings.Contains(list, "auto") {
		return list
	}
	tl := splitTopLevelCommas(s.GetProp(mustProp("animation-timeline")))
	parts := splitTopLevelCommas(list)
	for i, p := range parts {
		if strings.TrimSpace(p) == "auto" && strings.TrimSpace(tl[i%len(tl)]) == "auto" {
			parts[i] = " 0s"
		}
	}
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return strings.Join(parts, ", ")
}

// integerValue computes <integer> (or auto): calculations round half up (Values 4 §10.12).
func (s *Style) integerValue(v value, auto bool) (string, bool) {
	c := v.cursor()
	if id, ok := peekIdent(c); ok {
		c.ident()
		return id, auto && id == "auto" && c.done()
	}
	c.ws()
	literal := c.kind() == css.Number
	if literal && !c.t.IsInteger(c.i) {
		return "", false
	}
	r, ok, _ := s.numeric(c)
	if !ok || !c.done() || r.kind != dkNum || r.hasPct || !r.plain() {
		return "", false
	}
	x := math.Floor(finite(r.v) + 0.5)
	return fmtNum(x), true
}

// shadowValue computes box-shadow and text-shadow: none, or a list of shadows,
// each as the color (currentcolor resolved), the offsets, blur and spread in
// px, then inset (Backgrounds 3 §7.1, CSS Text Decoration 3 §4.1, CSSOM
// serialization of the computed value).
func (s *Style) shadowValue(v value, box bool) (string, bool) { return s.shadowString(v, box, false) }

// shadowString is shadowValue; with keepCC a shadow whose colour is
// currentcolor, written or implied, keeps the keyword, the form that inherits
// (Color 4 section 4.4).
func (s *Style) shadowString(v value, box, keepCC bool) (string, bool) {
	current := s.color.String()
	if keepCC {
		current = "currentcolor"
	}
	if id, ok := keywordValue(v, "none"); ok {
		return id, true
	}
	var layers []string
	bad := false
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		c := &cur{t: v.t, i: lo, hi: hi}
		var lens []float64
		col := ""
		inset := false
		for !c.done() {
			save := c.i
			if id, ok := peekIdent(c); ok {
				switch {
				case id == "inset" && box && !inset:
					c.ident()
					inset = true
					continue
				case id == "currentcolor" && col == "":
					c.ident()
					col = current
					continue
				}
			}
			if c.kind() == css.Number && c.t.Number(c.i) == 0 && len(lens) < 4 {
				c.i++
				lens = append(lens, 0)
				continue
			}
			if r, ok, _ := s.numeric(c); ok && len(lens) < 4 {
				if r.kind != dkLen || r.hasPct || !r.plain() {
					bad = true
					return false
				}
				lens = append(lens, finite(r.v))
				continue
			}
			c.i = save
			if col == "" {
				if k, ok := s.colorCtx().parseColor(c); ok {
					col = k.String()
					continue
				}
			}
			bad = true
			return false
		}
		max := 3
		if box {
			max = 4
		}
		if len(lens) < 2 || len(lens) > max || (len(lens) > 2 && lens[2] < 0) {
			bad = true
			return false
		}
		if col == "" {
			col = current
		}
		parts := []string{col}
		for _, l := range lens {
			parts = append(parts, pxString(l))
		}
		if inset {
			parts = append(parts, "inset")
		}
		layers = append(layers, strings.Join(parts, " "))
		return true
	})
	if bad || len(layers) == 0 {
		return "", false
	}
	return strings.Join(layers, ", "), true
}

// positionValue computes a <position> (Values 4 section 9.4) to the two
// length-percentages browsers report: keywords become percentages, an offset
// from the right or bottom edge becomes a calc() from 100%, and every length
// is in px.
func (s *Style) positionValue(v value) (string, bool) {
	x, y, ok := positionPair(v)
	if !ok {
		return "", false
	}
	xs, ok := s.axisValue(x)
	if !ok {
		return "", false
	}
	ys, ok := s.axisValue(y)
	if !ok {
		return "", false
	}
	return xs + " " + ys, true
}

// axisValue computes one axis of a position: a keyword with an optional
// offset, or a length-percentage.
func (s *Style) axisValue(txt string) (string, bool) {
	v, ok := textValue(txt)
	if !ok {
		return "", false
	}
	c := v.cursor()
	if id, ok := peekIdent(c); ok {
		c.ident()
		kw := asciiLower(id)
		if c.done() {
			switch kw {
			case "left", "top":
				return "0%", true
			case "center":
				return "50%", true
			case "right", "bottom":
				return "100%", true
			}
			return "", false
		}
		var r cv
		var ok bool
		c.ws()
		if c.kind() == css.Number && c.t.Number(c.i) == 0 {
			// A bare 0 is a length (Values 4 section 6.1).
			c.i++
			r, ok = cv{kind: dkLen}, true
		} else {
			r, ok, _ = s.numeric(c)
		}
		if !ok || !c.done() || r.opaque() || (r.kind != dkLen && !r.pctOnly()) {
			return "", false
		}
		if kw == "left" || kw == "top" {
			return lengthString(r), true
		}
		n := cv{kind: dkLen, v: -r.v, pct: 100 - r.pct, hasPct: true}
		if r.v == 0 {
			n.kind = dkNum
		}
		return lengthString(n), true
	}
	return s.lengthValue(v, handler{kind: hLength})
}

// textIndentValue computes text-indent (Text 3 section 9.1): a
// length-percentage with hanging and each-line in either order, which
// browsers report as the length, then hanging, then each-line.
func (s *Style) textIndentValue(v value) (string, bool) {
	var length string
	hanging, each := false, false
	have := false
	for _, cp := range components(v) {
		if v.t.Kind(cp[0]) == css.Ident {
			switch asciiLower(v.t.Value(cp[0])) {
			case "hanging":
				if hanging {
					return "", false
				}
				hanging = true
				continue
			case "each-line":
				if each {
					return "", false
				}
				each = true
				continue
			}
		}
		if have {
			return "", false
		}
		str, ok := s.lengthValue(pieceValue(v, cp[0], cp[1]), handler{kind: hLength})
		if !ok {
			return "", false
		}
		length, have = str, true
	}
	if !have {
		return "", false
	}
	if hanging {
		length += " hanging"
	}
	if each {
		length += " each-line"
	}
	return length, true
}

// textTransformValue parses text-transform (Text 3 2.1): none alone, or any
// of one case keyword, full-width and full-size-kana, each at most once. The
// computed value lists them in the grammar's order.
func textTransformValue(v value) (string, bool) {
	c := v.cursor()
	case_, wide, kana := "", false, false
	n := 0
	for !c.done() {
		id, ok := c.ident()
		if !ok {
			return "", false
		}
		n++
		switch id {
		case "none":
			if n > 1 || !c.done() {
				return "", false
			}
			return "none", true
		case "capitalize", "uppercase", "lowercase":
			if case_ != "" {
				return "", false
			}
			case_ = id
		case "full-width":
			if wide {
				return "", false
			}
			wide = true
		case "full-size-kana":
			if kana {
				return "", false
			}
			kana = true
		default:
			return "", false
		}
	}
	var parts []string
	if case_ != "" {
		parts = append(parts, case_)
	}
	if wide {
		parts = append(parts, "full-width")
	}
	if kana {
		parts = append(parts, "full-size-kana")
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, " "), true
}

// lanesDirectionValue computes grid-lanes-direction: normal, or row or column
// with fill-reverse and track-reverse each at most once in either order. The
// computed value writes them in canonical order.
func lanesDirectionValue(v value) (string, bool) {
	c := v.cursor()
	axis, fill, track := "", false, false
	n := 0
	for !c.done() {
		id, ok := c.ident()
		if !ok {
			return "", false
		}
		n++
		switch id {
		case "normal":
			if n > 1 || !c.done() {
				return "", false
			}
			return "normal", true
		case "row", "column":
			if axis != "" {
				return "", false
			}
			axis = id
		case "fill-reverse":
			if fill {
				return "", false
			}
			fill = true
		case "track-reverse":
			if track {
				return "", false
			}
			track = true
		default:
			return "", false
		}
	}
	if axis == "" {
		return "", false
	}
	out := axis
	if fill {
		out += " fill-reverse"
	}
	if track {
		out += " track-reverse"
	}
	return out, true
}
