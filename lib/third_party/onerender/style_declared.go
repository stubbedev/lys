package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// The cascade reports computed values only, and a few of them lose
// information the layout needs (a calc() that mixes a percentage with px, a
// length in em once the element's font size is adjusted). declaredValue finds
// the text of the declaration that won the cascade for a longhand so those
// values can be parsed again.

// shorthandOf names the shorthand that sets the box-edge longhand and the
// index of the longhand among its top, right, bottom and left values.
func shorthandOf(longhand string) (short string, idx int) {
	edges := [4]string{"top", "right", "bottom", "left"}
	for _, pre := range [...]string{"margin-", "padding-"} {
		if len(longhand) > len(pre) && longhand[:len(pre)] == pre {
			for i, e := range edges {
				if longhand[len(pre):] == e {
					return pre[:len(pre)-1], i
				}
			}
		}
	}
	for i, e := range edges {
		if longhand == e {
			return "inset", i
		}
	}
	return "", 0
}

// expandEdges expands a one to four value edge shorthand.
func expandEdges(v string) ([4]string, bool) {
	f := splitTokens(v)
	switch len(f) {
	case 1:
		return [4]string{f[0], f[0], f[0], f[0]}, true
	case 2:
		return [4]string{f[0], f[1], f[0], f[1]}, true
	case 3:
		return [4]string{f[0], f[1], f[2], f[1]}, true
	case 4:
		return [4]string{f[0], f[1], f[2], f[3]}, true
	}
	return [4]string{}, false
}

// logicalEdges maps a logical edge shorthand or longhand of the box-edge
// properties to the physical edges it sets in a writing mode.
func logicalEdges(name string, rtl bool, mode WritingMode) (prop string, edges []int, ok bool) {
	for _, pre := range [...]string{"margin", "padding", "inset"} {
		if len(name) < len(pre) || name[:len(pre)] != pre {
			continue
		}
		rest := name[len(pre):]
		if pre == "inset" && rest == "" {
			return "", nil, false
		}
		is, ie := inlineEdges(mode)
		start, end := int(is), int(ie) // inline-start, inline-end
		if rtl {
			start, end = end, start
		}
		bs, be := blockEdges(mode)
		switch rest {
		case "-block":
			return pre, []int{int(bs), int(be)}, true
		case "-inline":
			return pre, []int{start, end}, true
		case "-block-start":
			return pre, []int{int(bs)}, true
		case "-block-end":
			return pre, []int{int(be)}, true
		case "-inline-start":
			return pre, []int{start}, true
		case "-inline-end":
			return pre, []int{end}, true
		}
	}
	return "", nil, false
}

func declValueFor(name, value, longhand string, rtl bool, mode WritingMode) (string, bool) {
	if name == longhand {
		return value, true
	}
	if v, ok := borderWidthDecl(name, value, longhand); ok {
		return v, true
	}
	if physical, ok := logicalSizeName(name, mode); ok && physical == longhand {
		return value, true
	}
	if (longhand == "background-position-x" || longhand == "background-position-y") && (name == "background" || name == "background-position") {
		return backgroundPositionAxes(name == "background", value, longhand == "background-position-y")
	}
	if name == "font" && longhand == "font-size" {
		return fontShorthandSize(value)
	}
	if name == "font" && longhand == "line-height" {
		return fontShorthandLineHeight(value)
	}
	if pre, edges, ok := logicalEdges(name, rtl, mode); ok {
		short, idx := shorthandOf(longhand)
		if short == "" || short != pre {
			return "", false
		}
		f := splitTokens(value)
		for k, e := range edges {
			if e == idx && len(f) > 0 {
				if k < len(f) {
					return f[k], true
				}
				return f[0], true
			}
		}
		return "", false
	}
	if name == "gap" && (longhand == "row-gap" || longhand == "column-gap") {
		f := splitTokens(value)
		switch {
		case len(f) == 0:
		case len(f) == 1 || longhand == "row-gap":
			return f[0], true
		default:
			return f[1], true
		}
	}
	if short, idx := shorthandOf(longhand); short != "" && name == short {
		if e, ok := expandEdges(value); ok {
			return e[idx], true
		}
	}
	return "", false
}

// backgroundPositionAxes reads the position of each layer of a background or
// background-position declaration and returns one axis of them, comma
// separated, as the longhand would be written. It reports false for a layer
// whose position uses the four-value edge form. The cascade drops a calc()
// position written inside the background shorthand, so a declaration that
// holds one is read again here (CSS Backgrounds 3 section 3.6).
func backgroundPositionAxes(shorthand bool, value string, y bool) (string, bool) {
	var out []string
	for _, layer := range paintSplit(value, ',') {
		var pos []string
		inSize := false
		for _, w := range fieldsTop(layer) {
			lw := asciiLower(w)
			if !shorthand {
				pos = append(pos, lw)
				continue
			}
			if w == "/" || w[0] == '/' {
				inSize = true
				continue
			}
			switch lw {
			case "left", "right", "top", "bottom", "center":
				pos, inSize = append(pos, lw), false
			default:
				if _, ok := ParseLength(w); ok && !inSize {
					pos = append(pos, w)
				} else if !(inSize && (lw == "auto" || lw == "cover" || lw == "contain" || ok)) {
					inSize = false
				}
			}
		}
		if len(pos) == 0 || len(pos) > 2 {
			if len(pos) == 0 && shorthand {
				out = append(out, "0%")
				continue
			}
			return "", false
		}
		var xs, ys string
		isY := func(w string) bool { return w == "top" || w == "bottom" }
		isX := func(w string) bool { return w == "left" || w == "right" }
		switch {
		case len(pos) == 1 && isY(pos[0]):
			xs, ys = "center", pos[0]
		case len(pos) == 1:
			xs, ys = pos[0], "center"
		case isY(pos[0]) || isX(pos[1]):
			xs, ys = pos[1], pos[0]
		default:
			xs, ys = pos[0], pos[1]
		}
		if y {
			out = append(out, ys)
		} else {
			out = append(out, xs)
		}
	}
	return strings.Join(out, ", "), len(out) > 0
}

// stripImportant removes a trailing !important.
func stripImportant(v string) string {
	v = trimSpace(v)
	if n := len(v); n > 10 && asciiLower(v[n-10:]) == "!important" {
		v = trimSpace(v[:n-10])
	}
	return v
}

// declaredValue returns the specified text of the winning declaration of a
// longhand for an element, looking through the element's style attribute and
// the matched rules. ok is false when nothing declared it (inherited or
// initial) or when the declaration cannot be found.
func declaredValue(styles *onehtml.Styles, n onehtml.Node, cs *onehtml.ComputedStyle, longhand string) (string, bool) {
	return declaredValueFrom(styles, n, cs, longhand, longhand)
}

// declaredValueFrom is declaredValue for a longhand whose own source the
// cascade lost: the winning declaration is the one that set srcProp, which a
// shorthand shares with its other longhands.
func declaredValueFrom(styles *onehtml.Styles, n onehtml.Node, cs *onehtml.ComputedStyle, srcProp, longhand string) (string, bool) {
	src, ok := cs.Source(srcProp)
	if !ok || src.Initial || src.Inherited {
		return "", false
	}
	rtl := cs.Get("direction") == "rtl"
	mode := parseWritingMode(cs.Get("writing-mode"))
	switch src.Kind {
	case onehtml.SourceInline:
		a, has := n.Attribute("style")
		if !has {
			return "", false
		}
		found := ""
		okf := false
		for _, d := range splitDeclarations(a.Value()) {
			if v, ok := declValueFor(d.name, d.value, longhand, rtl, mode); ok {
				found, okf = stripImportant(v), true
			}
		}
		return found, okf
	case onehtml.SourceSheet:
		found := ""
		okf := false
		for _, r := range styles.MatchedRules(n) {
			if r.Origin != src.Origin || r.Sheet != src.Sheet || r.Selector != src.Selector || r.Layer != src.Layer {
				continue
			}
			for _, d := range r.Declarations {
				if d.Important != src.Important {
					continue
				}
				if v, ok := declValueFor(d.Name, d.Value, longhand, rtl, mode); ok {
					found, okf = v, true
				}
			}
		}
		return found, okf
	}
	return "", false
}

type declaration struct{ name, value string }

// splitDeclarations splits the text of a style attribute into declarations.
func splitDeclarations(s string) []declaration {
	var out []declaration
	depth, start := 0, 0
	var quote byte
	flush := func(end int) {
		part := s[start:end]
		for i := 0; i < len(part); i++ {
			if part[i] == ':' {
				out = append(out, declaration{asciiLower(trimSpace(part[:i])), trimSpace(part[i+1:])})
				break
			}
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case c == ';' && depth <= 0:
			flush(i)
			start = i + 1
		}
	}
	flush(len(s))
	return out
}

// fixDeclared fills in what the cascade's computed text cannot give the typed
// style: whether an out-of-flow box was written inline-level, lengths in lh
// and in the font units of properties the cascade leaves as written (flex
// basis, grid tracks, background sizes), and a word-spacing percentage.
func fixDeclared(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node, fonts *fontSet, exch bool, dpr, vw, vh float64, dropDep bool, dropped []droppedRule) {
	fixOriginalDisplay(st, cs)
	if parent != nil && st.Display == DisplayInline && st.Position == PositionStatic && st.Float == FloatNone && !sameAxes(parent.WritingMode, st.WritingMode) && inlineCanBeAtomic(n.Name()) {
		// An inline box of the other writing-mode axis cannot share its
		// parent's lines, so it is laid out as an atomic inline in its own
		// flow, as an inline-block (observed in browsers; CSS Writing Modes
		// 4 section 7.3 describes only block containers).
		st.Display = DisplayInlineBlock
	}
	if st.Display == DisplayInline {
		// An element whose box is always a block container makes an atomic
		// inline-level box for display: inline (CSS Display 3 section 2.2;
		// HTML Standard section 15.5).
		switch n.Name() {
		case "fieldset", "button", "textarea":
			st.Display = DisplayInlineBlock
		}
	}
	if n.Name() == "fieldset" {
		// A fieldset with an internal table display makes a regular block
		// box (HTML Standard section 15.5.15; CSS Display 3 section 2.4).
		switch st.Display {
		case DisplayTableCell, DisplayTableRow, DisplayTableRowGroup, DisplayTableHeaderGroup, DisplayTableFooterGroup,
			DisplayTableColumn, DisplayTableColumnGroup, DisplayTableCaption:
			st.Display = DisplayBlock
		}
	}
	rootSt, rootSize := st, st.FontSize
	if parent != nil && fonts != nil && fonts.root != nil {
		rootSt, rootSize = fonts.root, fonts.root.FontSize/fonts.root.effZoom()
	} else if parent != nil {
		rootSt, rootSize = nil, 16
	}
	if parent == nil && fonts != nil {
		fonts.root = st
	}
	if st.FontSizeAdjust.FromFont && fonts != nil {
		// Observed in browsers: from-font is read from the first available
		// font of the element that declares it, and descendants inherit the
		// number that gave, whatever their own fonts are.
		if src, ok := cs.Source("font-size-adjust"); ok && src.Inherited && parent != nil && !parent.FontSizeAdjust.FromFont {
			st.FontSizeAdjust = parent.FontSizeAdjust
		} else if pf := fonts.resolve(st).primary; pf != nil && pf.aspect(st.FontSizeAdjust.Metric) > 0 {
			st.FontSizeAdjust = FontSizeAdjust{Metric: st.FontSizeAdjust.Metric, Value: pf.aspect(st.FontSizeAdjust.Metric)}
		} else {
			st.FontSizeAdjust = FontSizeAdjust{}
		}
	}
	// vi and vb follow the writing mode of the element they are used on, as
	// browsers resolve them (CSS Values 4 section 6.1.2 names the root element).
	u := unitCtx{fs: st.FontSize, rootFs: rootSize, vw: vw, vh: vh, vertical: st.WritingMode.Vertical()}
	if exch {
		// lh needs the element's line height, and the root-prefixed forms the
		// root element's; the other font units come from the page's font
		// metrics in the cascade, except where a property is left as written.
		fillFontUnits(&u, fonts, st, false)
		fillFontUnits(&u, fonts, rootSt, true)
		reResolveLengths(st, cs, styles, n, u, hasExChUnit)
		// In line-height itself the lh unit is the parent's line height
		// (CSS Values 4 section 6.1.1).
		ul := u
		if parent != nil {
			var pu unitCtx
			fillFontUnits(&pu, fonts, parent, false)
			ul.lh = pu.lh
		}
		fixLineHeightExCh(st, cs, parent, styles, n, ul)
		fixBackgroundExCh(st, cs, styles, n, u, dpr)
		fixTabSizeExCh(st, styles, cs, n, u)
		fixDecorationExCh(st, cs, styles, n, u)
	} else if bi := cs.Get("background-image"); indexOf(bi, "gradient(") >= 0 && gradientNeedsPx(bi, u) {
		fixBackgroundExCh(st, cs, styles, n, u, dpr)
	}
	fixBorderWidths(st, cs, styles, n, u, dpr)
	fixRelativeUnits(st, cs, u, parent)
	parseGridStyle(st, cs, styles, n, u)
	fixClipSyntax(st, cs, styles, n)
	fixListStyleSymbols(st, styles, n)
	fixBoxShadowList(st, cs, styles, n, u)
	fixBorderImageOrder(st, cs, styles, n, u)
	if dropDep {
		fixDroppedClip(st, cs, n, dropped, u)
	}
	fixContainIntrinsicShorthand(st, cs, styles, n, u)
	if v := cs.Get("word-spacing"); fonts != nil && len(v) > 1 && v[len(v)-1] == '%' {
		// CSS Text 3 section 8.2: a percentage is of the width of the space
		// character in the element's font.
		if f, err := strconv.ParseFloat(v[:len(v)-1], 64); err == nil {
			m := fonts.resolve(st).metrics(st.FontSize)
			st.WordSpacing = float64(f*m.spaceAdvance) / 100
		}
	}
}

// fixDecorationExCh reads the thickness, offset and inset of a text decoration
// written in a font-measured unit again with the element's own font (CSS
// Values 4 section 6.1.1), which the cascade can only estimate.
func fixDecorationExCh(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	d := &st.Paint.Deco
	if d.Lines == 0 {
		return
	}
	for _, name := range [...]string{"text-decoration-thickness", "text-underline-offset", "text-decoration-inset"} {
		text, ok := declaredValue(styles, n, cs, name)
		if !ok || !hasExChUnit(text) {
			continue
		}
		text = pxify(text, u, true)
		switch name {
		case "text-decoration-thickness":
			if v, ok := decoLength(text, st.FontSize); ok {
				d.Thickness = v
			}
		case "text-underline-offset":
			if v, ok := decoLength(text, st.FontSize); ok {
				d.Offset = v
			}
		default:
			*d = decoWithInset(*d, text)
		}
	}
}

// fixLineHeightExCh reads a line-height written in a font-measured unit again
// with the element's own font (CSS Values 4 section 6.1.1; CSS Inline 3
// section 2.1), which the cascade can only estimate. Descendants inherit the
// length that gave, not the estimate.
func fixLineHeightExCh(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	if st.LineHeightNormal || st.LineHeightNumber > 0 {
		return
	}
	if src, ok := cs.Source("line-height"); ok && src.Inherited {
		if parent != nil && !parent.LineHeightNormal && parent.LineHeightNumber == 0 {
			st.LineHeight = parent.LineHeight
		}
		return
	}
	text, ok := declaredValue(styles, n, cs, "line-height")
	if !ok || !hasExChUnit(text) {
		return
	}
	if l, ok := ParseLength(pxify(text, u, true)); ok && l.Kind == LengthPx {
		st.LineHeight = l.Px
	}
}

// fixTabSizeExCh reads a tab-size written in a font-measured unit again with
// the element's own font (CSS Values 4 section 6.1.1), which the cascade can
// only estimate.
func fixTabSizeExCh(st *Style, styles *onehtml.Styles, cs *onehtml.ComputedStyle, n onehtml.Node, u unitCtx) {
	if !st.TabSizeIsLength {
		return
	}
	text, ok := declaredValue(styles, n, cs, "tab-size")
	if !ok || !hasExChUnit(text) {
		return
	}
	if l, ok := ParseLength(pxify(text, u, true)); ok && l.Kind == LengthPx {
		st.TabSize = l.Px
	}
}

// fixBackgroundExCh reads background sizes and positions written in font-
// relative units the cascade cannot measure (ex, ch, lh) again with the
// element's font, since the cascade turns them into px from its own estimate
// (CSS Values 4 section 6.1.1).
func fixBackgroundExCh(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx, dpr float64) {
	names := [...]string{"background-size", "background-position-x", "background-position-y", "background-image"}
	var vals [len(names)]string
	found := false
	var texts [len(names)]string
	var has [len(names)]bool
	posCalc := false
	for i, name := range names {
		vals[i] = cs.Get(name)
		texts[i], has[i] = declaredValue(styles, n, cs, name)
		if !has[i] && name == "background-position-y" {
			// The cascade can drop one axis of a position it cannot read.
			texts[i], has[i] = declaredValueFrom(styles, n, cs, "background-position-x", name)
		}
		if has[i] && name != "background-size" && indexOf(texts[i], "calc(") >= 0 {
			posCalc = true
		}
	}
	for i, name := range names {
		img := name == "background-image"
		if has[i] && (hasExChUnit(texts[i]) || posCalc && name != "background-size" && !img) {
			vals[i] = texts[i]
		}
		if hasExChUnit(vals[i]) || posCalc && i > 0 && !img {
			found = true
		}
		if img && gradientNeedsPx(vals[i], u) {
			// The cascade leaves font-relative stop positions of a gradient as
			// written; they are measured here (CSS Images 3 section 3.4).
			vals[i], found = pxify(vals[i], u, false), true
		}
	}
	if !found {
		return
	}
	get := func(name string) string {
		for i, nm := range names {
			if nm == name {
				if hasExChUnit(vals[i]) {
					return pxify(vals[i], u, true)
				}
				return vals[i]
			}
		}
		return cs.Get(name)
	}
	st.Paint.Layers = st.Paint.Layers[:0:0]
	parseBackgrounds(&st.Paint, get, st.Color, dpr)
}

// fixLineHeightNumber records the unitless factor of a line-height given as a
// number: the cascade reports such a value as the length it multiplies out to
// under the element's own font size (descendants still inherit the number), so
// the factor is read from the declaration, or from the parent when inherited.
// It lets the line height follow a font size corrected after the cascade.
func fixLineHeightNumber(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node) {
	st.LineHeightNumber = 0
	if st.LineHeightNormal {
		return
	}
	src, ok := cs.Source("line-height")
	if !ok || src.Initial {
		return
	}
	if src.Inherited {
		if parent != nil {
			st.LineHeightNumber = parent.LineHeightNumber
		}
		return
	}
	if text, ok := declaredValue(styles, n, cs, "line-height"); ok {
		if v, err := strconv.ParseFloat(trimSpace(text), 64); err == nil && v >= 0 {
			st.LineHeightNumber = v
		}
	}
}

// fixClipSyntax drops a clip rectangle whose declaration mixes commas and
// white space between its four offsets, which is invalid (CSS Masking 1
// section 5.1); the cascade serializes both spellings alike.
func fixClipSyntax(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node) {
	if !hasPrefix(st.ClipPath, "clip ") {
		return
	}
	text, ok := declaredValue(styles, n, cs, "clip")
	if !ok || clipSyntaxValid(text) {
		return
	}
	st.ClipPath, st.Paint.Clip = "", nil
}

// fixContainIntrinsicShorthand reads contain-intrinsic-size, which the
// cascade keeps as written without setting its two longhands. The shorthand
// takes one or two values, each an optional auto and then none or a length;
// one value stands for both axes (CSS Sizing 4 section 5.2). Declarations
// apply in source order, so a longhand written after the shorthand wins on
// its axis.
func fixContainIntrinsicShorthand(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	if st.Contain&(ContainSize|ContainInlineSize) == 0 || styles == nil {
		return
	}
	if sv := cs.Get("contain-intrinsic-size"); sv == "" || sv == "none" {
		return
	}
	var w, h float64
	var wSet bool
	for _, d := range declaredWhere(styles, n, func(x string) bool {
		return x == "contain-intrinsic-size" || x == "contain-intrinsic-width" || x == "contain-intrinsic-height"
	}) {
		v := pxify(d.value, u, true)
		switch d.name {
		case "contain-intrinsic-width":
			w = containIntrinsicPx(v)
			wSet = containIntrinsicIsLength(v)
		case "contain-intrinsic-height":
			h = containIntrinsicPx(v)
		default:
			var groups []string
			f := splitTokens(v)
			for i := 0; i < len(f); i++ {
				g := f[i]
				if asciiLower(g) == "auto" && i+1 < len(f) {
					i++
					g += " " + f[i]
				}
				groups = append(groups, g)
			}
			switch len(groups) {
			case 1:
				w, h = containIntrinsicPx(groups[0]), containIntrinsicPx(groups[0])
				wSet = containIntrinsicIsLength(groups[0])
			case 2:
				w, h = containIntrinsicPx(groups[0]), containIntrinsicPx(groups[1])
				wSet = containIntrinsicIsLength(groups[0])
			}
		}
	}
	st.ContainIntrinsicW, st.ContainIntrinsicH, st.ContainIntrinsicWSet = w, h, wSet
}

// clipSyntaxValid reports whether a rect() value separates its offsets by
// commas throughout or by white space throughout.
func clipSyntaxValid(v string) bool {
	v = trimSpace(stripImportant(v))
	if !hasPrefix(asciiLower(v), "rect(") || v[len(v)-1] != ')' {
		return true
	}
	in := v[5 : len(v)-1]
	if indexOf(in, ",") < 0 {
		return len(splitTokens(in)) == 4
	}
	parts := paintSplit(in, ',')
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if len(fieldsTop(p)) != 1 {
			return false
		}
	}
	return true
}

// borderEdges names the sides in the order of Style.BorderWidth.
var borderEdges = [4]string{"top", "right", "bottom", "left"}

// borderWidthDecl reads the width a border declaration sets on the side the
// longhand border-<side>-width names: the width of the border shorthands
// (border, border-<side>) or the edge of border-width.
func borderWidthDecl(name, value, longhand string) (string, bool) {
	if len(longhand) < 14 || longhand[:7] != "border-" || longhand[len(longhand)-6:] != "-width" {
		return "", false
	}
	side := longhand[7 : len(longhand)-6]
	idx := -1
	for i, e := range borderEdges {
		if e == side {
			idx = i
		}
	}
	if idx < 0 {
		return "", false
	}
	switch {
	case name == "border-width":
		if e, ok := expandEdges(value); ok {
			return e[idx], true
		}
	case name == "border" || name == "border-"+side:
		for _, t := range splitTokens(value) {
			if c := t[0]; c >= '0' && c <= '9' || c == '.' || c == '+' || c == '-' || asciiLower(t) == "thin" || asciiLower(t) == "medium" || asciiLower(t) == "thick" || hasPrefix(asciiLower(t), "calc(") {
				return t, true
			}
		}
	}
	return "", false
}

// fixBorderWidths reads border widths again where the cascade has already
// rounded them to whole CSS pixels: at a device pixel ratio above one a
// border floors to whole device pixels instead, so a width written as 1.5px
// stays 1.5px at a ratio of two and 0.4px becomes one device pixel (the
// snapping browsers apply to the layout they scale by the ratio).
func fixBorderWidths(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx, dpr float64) {
	if dpr == 1 || styles == nil {
		return
	}
	for i, e := range borderEdges {
		if !(st.BorderWidth[i] > 0) {
			continue
		}
		v, ok := declaredValue(styles, n, cs, "border-"+e+"-width")
		if !ok {
			continue
		}
		switch asciiLower(v) {
		case "thin":
			continue
		case "medium", "thick":
			continue
		}
		if m, ok := evalMath(v, u); ok && m.dim == dimLength && m.v >= 0 {
			st.BorderWidth[i] = snapBorder(m.v, dpr)
		}
	}
}

// fixListStyleSymbols replaces a list-style-type that is an invalid symbols()
// function with the last earlier declaration that is valid: the cascade keeps
// the text of a value it cannot judge, but an invalid declaration is dropped
// (CSS Counter Styles 3 section 4).
func fixListStyleSymbols(st *Style, styles *onehtml.Styles, n onehtml.Node) {
	v := trimSpace(st.ListStyleType)
	if len(v) < 8 || asciiLower(v[:8]) != "symbols(" {
		return
	}
	if _, ok := parseSymbolsFunction(v); ok {
		return
	}
	if styles == nil {
		return
	}
	decls := declaredWhere(styles, n, func(name string) bool { return name == "list-style-type" })
	for i := len(decls) - 1; i >= 0; i-- {
		t := trimSpace(decls[i].value)
		if len(t) >= 8 && asciiLower(t[:8]) == "symbols(" {
			if _, ok := parseSymbolsFunction(t); !ok {
				continue
			}
		}
		st.ListStyleType = t
		return
	}
}

// shadowListValid reports whether a box-shadow value is none or a list of
// shadows with no none among them (CSS Backgrounds 3 section 7.1).
func shadowListValid(v string) bool {
	parts := paintSplit(trimSpace(v), ',')
	if len(parts) < 2 {
		return true
	}
	for _, p := range parts {
		if t := asciiLower(trimSpace(p)); t == "none" || t == "" {
			return false
		}
	}
	return true
}

// fixBoxShadowList replaces a box-shadow list that mixes none with shadows
// by the last earlier declaration that is valid: the cascade keeps the text
// of a value it cannot judge, but an invalid declaration is dropped.
func fixBoxShadowList(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	if len(st.Paint.BoxShadow) == 0 || styles == nil || shadowListValid(cs.Get("box-shadow")) {
		return
	}
	decls := declaredWhere(styles, n, func(name string) bool { return name == "box-shadow" })
	st.Paint.BoxShadow = nil
	for i := len(decls) - 1; i >= 0; i-- {
		if shadowListValid(decls[i].value) {
			st.Paint.BoxShadow = parseShadows(pxify(decls[i].value, u, true), st.Color, false)
			return
		}
	}
}

// fixBorderImageOrder replays the border-image declarations of an element in
// source order when the border-image shorthand is among them: the cascade
// keeps the shorthand as written, but it resets every longhand it leaves out,
// so a longhand counts only when it comes after the last shorthand
// (CSS Backgrounds 3 section 6.5).
func fixBorderImageOrder(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, u unitCtx) {
	if styles == nil || cs.Get("border-image") == "" || st.effZoom() != 1 {
		// A zoomed element keeps the cascade's scaled lengths.
		return
	}
	decls := declaredWhere(styles, n, func(name string) bool { return hasPrefix(name, "border-image") })
	for _, d := range decls {
		if indexOf(d.value, "var(") >= 0 || cssWideKeyword(d.value) {
			// The cascade has substituted these, or resolved a CSS-wide
			// keyword against the parent; the written text cannot be read
			// again.
			return
		}
	}
	var b *BorderImageSpec
	for _, d := range decls {
		v := trimSpace(pxify(d.value, u, true))
		if d.name == "border-image" {
			b = parseBorderImage(func(name string) string {
				if name == "border-image" {
					return v
				}
				return ""
			}, st.Color)
			if b == nil {
				b = newBorderImageSpec()
			}
			continue
		}
		if b == nil {
			b = newBorderImageSpec()
		}
		switch d.name {
		case "border-image-source":
			b.Source = parseImageValue(v, st.Color)
		case "border-image-slice":
			var sl []string
			b.SliceFill = false
			for _, w := range fieldsTop(v) {
				if w == "fill" {
					b.SliceFill = true
				} else {
					sl = append(sl, w)
				}
			}
			parseBISlice(b, sl)
		case "border-image-width":
			parseBIQuad(fieldsTop(v), &b.Width, &b.WidthNum)
		case "border-image-outset":
			parseBIQuad(fieldsTop(v), &b.Outset, &b.OutsetNum)
		case "border-image-repeat":
			var reps []BorderImageRepeat
			for _, w := range fieldsTop(v) {
				if r, ok := repeatWord(w); ok {
					reps = append(reps, r)
				}
			}
			if len(reps) > 0 {
				b.RepeatX, b.RepeatY = reps[0], reps[0]
				if len(reps) > 1 {
					b.RepeatY = reps[1]
				}
			}
		}
	}
	if b == nil || b.Source.IsNone() {
		st.Paint.BorderImage = nil
		return
	}
	st.Paint.BorderImage = b
}

// cssWideKeyword reports whether a declared value is one of the CSS-wide
// keywords (CSS Cascade 5 section 7.3).
func cssWideKeyword(v string) bool {
	switch asciiLower(trimSpace(v)) {
	case "inherit", "initial", "unset", "revert", "revert-layer":
		return true
	}
	return false
}

// needsDeclaredText reports whether a stylesheet or style attribute holds
// something the cascade reports wrongly, so the declared text must be read
// again: a length in a font-measured unit, or a calc() inside the background
// shorthand.
func needsDeclaredText(s string) bool {
	return hasExChUnit(s) || indexOf(s, "calc(") >= 0 && indexOf(s, "background") >= 0
}

// inlineCanBeAtomic reports whether an inline element of another writing-mode
// axis than its parent becomes an atomic inline: elements with a box of their
// own already (replaced content and controls) and line breaks keep theirs.
func inlineCanBeAtomic(tag string) bool {
	switch tag {
	case "br", "wbr", "img", "svg", "input", "button", "select", "textarea", "video", "audio", "canvas", "iframe", "embed", "object", "meter", "progress":
		return false
	}
	return true
}

// gradientNeedsPx reports whether a gradient in an image value has a length
// whose unit depends on the font or the viewport and so needs resolving.
func gradientNeedsPx(s string, u unitCtx) bool {
	return indexOf(s, "gradient(") >= 0 && pxify(s, u, false) != s
}
