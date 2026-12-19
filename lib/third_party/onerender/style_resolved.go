package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// resolvedValue is ResolvedValue (without the CSSOM rewrites) with the computed style and typed style to
// read optionally replaced (the style an animation starts from) and the used
// values of laid-out properties optionally left out.
func (p *Page) resolvedValue(id NodeID, pseudo, name string, cs0 *onehtml.ComputedStyle, st0 *Style, used bool) (value string, ok bool) {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return "", false
	}
	if used && cs0 == nil && p.cqSeen && !p.inLayout {
		// A container query reads the size layout gives its container, so a
		// computed value is only settled after the page has been laid out.
		p.Layout()
		if p.styles == nil {
			return "", false
		}
	}
	cs := cs0
	if cs == nil {
		if pseudo == "" {
			cs = p.styles.ComputedStyle(n)
		} else {
			cs = p.styles.PseudoStyle(n, pseudo)
		}
	}
	if cs == nil {
		return "", false
	}
	if !(len(name) > 2 && name[:2] == "--") {
		name = asciiLower(name) // custom property names are case-sensitive
	}
	v := cs.Get(name)
	switch {
	case name == "animation-delay" && v == "":
		// animation-delay is the shorthand of animation-delay-start and -end
		// (CSS Animations 2 section 3.6); the cascade keeps the longhands.
		v = secondsText(cs.Get("animation-delay-start"))
	case name == "box-shadow" && v == "":
		v = "none"
	case name == "animation-duration" && v == "auto":
		v = "0s"
	case name == "animation-name":
		v = unquoteAnimationNames(v)
	}
	if used && cs0 == nil && pseudo == "" {
		// A running transition or animation decides the value.
		if av, ok := p.animOverride(id, name); ok {
			v = av
		}
	}
	if pseudo != "" && used && cs0 == nil {
		if pn := p.pseudoNodeOf(id, pseudo); pn != NoNode {
			if av, ok := p.animOverride(pn, name); ok {
				v = av
			}
		}
	}
	if pseudo == "" && p.tree.Kind(id) == NodeElement {
		if st := p.tree.styleOr(id, st0); st != nil {
			v = fixupResolved(name, v, fixCtx{styles: p.styles, n: n, cs: cs, used: used})
			if len(name) > 7 && name[:7] == "border-" && name[len(name)-6:] == "-width" && v == "0px" {
				// Used widths follow the typed style (inherited widths of
				// a box whose own style is not none).
				for i, e := range [...]string{"top", "right", "bottom", "left"} {
					if name == "border-"+e+"-width" && st.BorderWidth[i] > 0 {
						v = formatPx(st.BorderWidth[i] / st.effZoom())
					}
				}
			}
		}
	}
	if pseudo == "" && used {
		if u, has := p.usedValue(id, name, v); has {
			return u, true
		}
	} else if used && cs0 == nil {
		// A generated box has used values like any other box.
		if pn := p.pseudoNodeOf(id, pseudo); pn != NoNode {
			if u, has := p.usedValue(pn, name, v); has {
				return u, true
			}
		}
	}
	if v == "" && name == "text-indent" {
		// The cascade drops a min(), max() or clamp() with a percentage; the typed
		// style holds it (droppedMathIndent).
		v = "0px"
	}
	if v == "" && !(len(name) > 2 && name[:2] == "--") {
		return "", false
	}
	if v == "" {
		// A custom property nothing declares computes to the empty string
		// (CSS Variables 1 section 2).
		return "", true
	}
	if v != "" && pseudo == "" && p.tree.Kind(id) == NodeElement {
		if st := p.tree.styleOr(id, st0); st != nil {
			// The typed style holds zoomed lengths; a resolved value is the
			// computed one (CSS Viewport zoom).
			z := st.effZoom()
			unz := func(s string) string {
				if z == 1 {
					return s
				}
				return scalePxLengths(s, 1/z)
			}
			root := p.tree.Style(p.tree.root)
			rfs := 16.0
			if root != nil {
				rfs = root.FontSize / root.effZoom()
			}
			switch name {
			case "font-size":
				v = formatPx(st.FontSize / z)
			case "text-indent":
				v = lengthText(unz(serializeLength(st.TextIndent)), unitCtx{})
				if v == "" && st.TextIndent.Kind == LengthCalc {
					if ds := declaredWhere(p.styles, n, func(x string) bool { return x == "text-indent" }); len(ds) > 0 {
						v, _ = mathArgsText(ds[len(ds)-1].value, unitCtx{fs: st.FontSize / z, rootFs: rfs})
					}
				}
				if st.TextIndentHanging {
					v += " hanging"
				}
				if st.TextIndentEachLine {
					v += " each-line"
				}
			case "width", "height", "min-width", "min-height", "max-width", "max-height":
				if len(v) > 5 && v[:5] == "calc(" {
					l := map[string]Length{"width": st.Width, "height": st.Height, "min-width": st.MinWidth, "min-height": st.MinHeight, "max-width": st.MaxWidth, "max-height": st.MaxHeight}[name]
					if s := serializeLength(l); s != "" {
						v = unz(s)
					}
				}
			}
			v = resolveText(name, v, unitCtx{fs: st.FontSize / z, rootFs: rfs, vw: p.opts.Width, vh: p.opts.Height})
		}
	}
	return v, v != ""
}

// formatPx serializes a used length the way getComputedStyle does: at most
// six significant digits, no trailing zeros.
func formatPx(v float64) string {
	if v == 0 {
		return "0px"
	}
	s := strconv.FormatFloat(v, 'g', 6, 64)
	return s + "px"
}

// usedValue answers the layout-dependent properties from the fragment tree
// (CSSOM section 7.1.2: width, height, margins and paddings give used values
// for an element with a box; offsets only for positioned boxes).
//
// The layout works in zoomed lengths; a resolved value is reported in the
// unzoomed lengths of the computed style (CSS Viewport zoom).
func (p *Page) usedValue(id NodeID, name, computed string) (string, bool) {
	v, ok := p.usedValueZoomed(id, name, computed)
	if ok && p.tree.Kind(id) == NodeElement {
		if z := p.tree.Style(id).effZoom(); z != 1 {
			v = scalePxLengths(v, 1/z)
		}
	}
	return v, ok
}

func (p *Page) usedValueZoomed(id NodeID, name, computed string) (string, bool) {
	switch name {
	case "width", "height", "margin-top", "margin-right", "margin-bottom", "margin-left",
		"padding-top", "padding-right", "padding-bottom", "padding-left",
		"top", "right", "bottom", "left", "min-width", "min-height":
	default:
		return "", false
	}
	if p.tree.Kind(id) != NodeElement {
		return "", false
	}
	p.Layout()
	st := p.tree.Style(id)
	var fr *Fragment
	if int(id) < len(p.fragIndex()) {
		for _, f := range p.fragIndex()[id] {
			if !f.text && (f.f.Kind == FragBox || f.f.Kind == FragInline) {
				fr = f.f
				break
			}
		}
	}
	if st == nil {
		return "", false
	}
	// The containing block width percentages resolve against.
	cbW := 0.0
	if fr != nil {
		for a := fr.parent; a != nil; a = a.parent {
			if a.Kind == FragBox {
				cbW = a.contW
				break
			}
		}
		if fr.parent == nil {
			cbW = p.opts.Width
		}
	}
	side := map[string]int{"top": 0, "right": 1, "bottom": 2, "left": 3}
	switch {
	case name == "min-width" || name == "min-height":
		if computed == "auto" {
			if par := p.tree.Parent(id); par != NoNode {
				switch p.tree.Style(par).Display {
				case DisplayFlex, DisplayInlineFlex, DisplayGrid, DisplayInlineGrid:
					return "", false
				}
			}
			return "0px", true
		}
		return "", false
	case len(name) > 8 && name[:8] == "padding-":
		if st.Display == DisplayNone || st.Display == DisplayContents {
			return "", false
		}
		if fr != nil && fr.Kind == FragInline {
			// An inline box has no used padding box of its own to report:
			// browsers answer the computed value.
			if t := serializeLength(st.Padding[side[name[8:]]]); t != "" {
				return t, true
			}
		}
		return formatPx(st.Padding[side[name[8:]]].Resolve(cbW)), true
	case len(name) > 7 && name[:7] == "margin-":
		if st.Display == DisplayNone || st.Display == DisplayContents {
			return "", false
		}
		i := side[name[7:]]
		m := st.Margin[i]
		if fr != nil && fr.Kind == FragInline && !m.IsAuto() {
			if t := serializeLength(m); t != "" {
				return t, true
			}
		}
		if !m.IsAuto() {
			return formatPx(m.Resolve(cbW)), true
		}
		if fr == nil || (i == 0 || i == 2) {
			return "0px", true
		}
		return formatPx(autoMarginUsed(fr, st, cbW, Edge(i))), true
	case name == "width" || name == "height":
		if fr == nil || fr.Kind != FragBox {
			return "", false
		}
		if st.Display == DisplayTable || st.Display == DisplayInlineTable {
			return "", false
		}
		w, bw := fr.W, st.BorderWidth
		h := fr.H
		v := w
		pad := st.Padding[1].Resolve(cbW) + st.Padding[3].Resolve(cbW)
		bd := bw[1] + bw[3]
		if name == "height" {
			v = h
			pad = st.Padding[0].Resolve(cbW) + st.Padding[2].Resolve(cbW)
			bd = bw[0] + bw[2]
		}
		if st.BoxSizing != BoxSizingBorder {
			v -= pad + bd
		}
		if v < 0 {
			v = 0
		}
		return formatPx(v), true
	default: // offsets
		if st.Position == PositionStatic {
			return "", false
		}
		i := side[name]
		if st.Position == PositionAbsolute || st.Position == PositionFixed {
			if fr == nil || fr.Kind != FragBox {
				return "", false
			}
			if l := st.Inset[i]; l.Kind == LengthPx {
				// A written length is reported as it is; only an auto offset
				// takes the used value (observed in browsers).
				return formatPx(l.Px), true
			}
			return formatPx(p.absoluteOffset(fr, st, i)), true
		}
		l := st.Inset[i]
		if !l.IsAuto() {
			basis := cbW
			if i == 0 || i == 2 {
				basis = p.containingHeight(fr)
			}
			return formatPx(l.Resolve(basis)), true
		}
		if st.Position == PositionRelative {
			opp := st.Inset[(i+2)%4]
			if opp.IsAuto() {
				return "0px", true
			}
			basis := cbW
			if i == 0 || i == 2 {
				basis = p.containingHeight(fr)
			}
			return formatPx(-opp.Resolve(basis)), true
		}
		return "", false
	}
}

// absoluteOffset is the used value of an inset of an absolutely positioned
// box: the distance from that edge of the containing block's padding box to
// the box's margin edge (CSS Position 3 section 3; CSSOM section 7.1.2). The
// containing block is the viewport for a fixed box, the padding box of the
// nearest positioned ancestor for an absolute one, otherwise the initial
// containing block.
func (p *Page) absoluteOffset(fr *Fragment, st *Style, side int) float64 {
	var cb *Fragment
	if st.Position != PositionFixed {
		for a := fr.parent; a != nil; a = a.parent {
			if a.Kind == FragBox && a.Box != nil && a.parent != nil && a.Box.Style != nil && isAbsContainingBlock(a.Box.Style) {
				cb = a
				break
			}
		}
	}
	var cbX, cbY, cbW, cbH, x, y float64
	if cb != nil {
		bw := cb.Box.Style.BorderWidth
		cbX, cbY = bw[3], bw[0]
		cbW, cbH = cb.W-bw[1]-bw[3], cb.H-bw[0]-bw[2]
		x, y = fragOffsetWithin(fr, cb)
	} else {
		cbW, cbH = p.opts.Width, p.opts.Height
		x, y = fragOffsetWithin(fr, nil)
	}
	ml, mr := st.Margin[3], st.Margin[1]
	mt, mb := st.Margin[0], st.Margin[2]
	marg := func(m Length, basis float64) float64 {
		if m.IsAuto() {
			return 0
		}
		return m.Resolve(basis)
	}
	left := x - cbX - marg(ml, cbW)
	top := y - cbY - marg(mt, cbW)
	switch side {
	case 0:
		return top
	case 3:
		return left
	case 1:
		return cbW - (left + marg(ml, cbW) + fr.W + marg(mr, cbW))
	}
	return cbH - (top + marg(mt, cbW) + fr.H + marg(mb, cbW))
}

func (p *Page) containingHeight(fr *Fragment) float64 {
	if fr != nil {
		for a := fr.parent; a != nil; a = a.parent {
			if a.Kind == FragBox {
				return a.contH
			}
		}
	}
	return p.opts.Height
}

// autoMarginUsed returns the used value of an auto horizontal margin from
// where the fragment ended up inside its containing block (CSS 2.2 section
// 10.3.3).
func autoMarginUsed(fr *Fragment, st *Style, cbW float64, side Edge) float64 {
	left := fr.X
	if fr.parent != nil {
		left -= fr.parent.padL
	}
	if side == 3 {
		return math.Max(0, left)
	}
	return math.Max(0, cbW-fr.W-left)
}

// keywordSizes is the table of absolute font-size keywords at a medium size of
// 16px: xx-small to xxx-large (CSS Fonts 4 section 2.5, user-agent table).
var keywordSizes = [8]float64{9, 10, 13, 16, 18, 24, 32, 48}

// keywordFactors are the size steps of the absolute-size keywords relative to
// medium (CSS Fonts 4 section 2.5).
var keywordFactors = [8]float64{3.0 / 5, 3.0 / 4, 8.0 / 9, 1, 6.0 / 5, 3.0 / 2, 2, 3}

// monospaceKeywordSize is an absolute-size keyword's size in the bare
// generic monospace family, whose medium is 13px: each step scaled and
// rounded to whole px, never below 9px. Observed in browsers for small,
// medium and large; the others follow the same scaling.
func monospaceKeywordSize(kw int8) float64 {
	return math.Max(9, math.Round(float64(13*keywordFactors[kw-1])))
}

// fixMonospaceSize applies the size rule for the bare generic monospace
// family: a size that comes from a keyword (the default medium included, and
// a font-size of 1em or 100% on a keyword-sized parent) is that keyword's
// monospace size, and an inherited keyword size is recomputed for the
// element's own family (observed in browsers; the cascade reports px only).
// smaller and larger on a keyword-sized parent step the parent's monospace
// size by 1.2. A size declared as a length is never scaled.
func fixMonospaceSize(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node) {
	src, ok := cs.Source("font-size")
	if !ok {
		return
	}
	mono := len(st.FontFamily) == 1 && st.FontFamily[0] == "monospace"
	kw := int8(0) // keyword index + 1, 0 for none
	step := 0     // -1 smaller, 1 larger
	switch {
	case src.Initial:
		kw = 4
	case src.Inherited && parent != nil:
		kw = parent.fontKw
	default:
		text, ok := declaredValue(styles, n, cs, "font-size")
		low := asciiLower(trimSpace(text))
		if idx, isKw := absoluteSizeIndex(low); ok && isKw {
			kw = int8(idx + 1)
		} else if ok && parent != nil && (low == "1em" || low == "100%") {
			kw = parent.fontKw
		} else if ok && mono && parent != nil && parent.fontKw != 0 {
			switch low {
			case "smaller":
				step = -1
			case "larger":
				step = 1
			}
		}
	}
	st.fontKw = kw
	var size float64
	switch {
	case step != 0:
		size = monospaceKeywordSize(parent.fontKw)
		if step < 0 {
			size = float64(size) / 1.2
		} else {
			size = float64(size * 1.2)
		}
	case kw == 0:
		// Not keyword-derived: browsers never scale such a size for the
		// monospace family (a parent's px size reaches a code element as it
		// is), where the cascade scales every inherited or relative size that
		// crosses between the bare monospace family and another.
		if parent == nil {
			return
		}
		size = unscaledSize(src, parent.FontSize, cs, styles, n)
		if size == 0 {
			return
		}
	case mono:
		size = monospaceKeywordSize(kw)
	default:
		size = keywordSizes[kw-1]
	}
	if st.FontSize != size {
		old := st.FontSize
		// line-height numbers follow the new size
		st.FontSize = size
		reResolveEm(st, cs, styles, n, old)
		if !st.LineHeightNormal && st.LineHeightNumber > 0 {
			st.LineHeight = float64(st.LineHeightNumber * size)
		}
	}
}

// unscaledSize is the font size of an element whose size does not come from
// a keyword: the parent's size when inherited, or the parent's size times the
// factor of an em, percentage, smaller or larger declaration (CSS Fonts 4
// section 2.5, smaller and larger step by 1.2). It is 0 for any other
// declaration, whose px value the cascade has right.
func unscaledSize(src onehtml.Source, parentSize float64, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node) float64 {
	if src.Inherited {
		return parentSize
	}
	text, ok := declaredValue(styles, n, cs, "font-size")
	if !ok {
		return 0
	}
	low := asciiLower(trimSpace(text))
	switch {
	case low == "smaller":
		return float64(parentSize) / 1.2
	case low == "larger":
		return float64(parentSize * 1.2)
	case strings.HasSuffix(low, "%"):
		if f, err := strconv.ParseFloat(low[:len(low)-1], 64); err == nil {
			return float64(parentSize*f) / 100
		}
	case strings.HasSuffix(low, "em") && !strings.HasSuffix(low, "rem"):
		if f, err := strconv.ParseFloat(low[:len(low)-2], 64); err == nil {
			return float64(parentSize * f)
		}
	}
	return 0
}

// reResolveEm recomputes the em-based lengths of an element whose font size
// the cascade got wrong (it computed them against oldSize).
func reResolveEm(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, oldSize float64) {
	reResolveLengths(st, cs, styles, n, unitCtx{fs: st.FontSize, rootFs: 16}, hasEmUnit)
	if st.LetterSpacing != 0 || st.WordSpacing != 0 {
		st.LetterSpacing = float64(st.LetterSpacing*st.FontSize) / oldSize
		st.WordSpacing = float64(st.WordSpacing*st.FontSize) / oldSize
	}
}

// reResolveLengths parses again the box lengths of an element whose winning
// declaration text satisfies uses, with the unit context c.
func reResolveLengths(st *Style, cs *onehtml.ComputedStyle, styles *onehtml.Styles, n onehtml.Node, c unitCtx, uses func(string) bool) {
	redo := func(name string, dst *Length) {
		if dst.Kind != LengthPx && dst.Kind != LengthCalc {
			return
		}
		text, ok := declaredValue(styles, n, cs, name)
		if !ok || !uses(text) {
			return
		}
		if l, ok := ParseLength(pxify(text, c, true)); ok && l.IsLengthPercentage() {
			*dst = l
		}
	}
	edges := [4]string{"top", "right", "bottom", "left"}
	for i, e := range edges {
		redo("margin-"+e, &st.Margin[i])
		redo("padding-"+e, &st.Padding[i])
		redo(e, &st.Inset[i])
	}
	redo("width", &st.Width)
	redo("height", &st.Height)
	redo("min-width", &st.MinWidth)
	redo("min-height", &st.MinHeight)
	redo("max-width", &st.MaxWidth)
	redo("max-height", &st.MaxHeight)
	redo("text-indent", &st.TextIndent)
	redo("row-gap", &st.Flex.RowGap)
	redo("column-gap", &st.Flex.ColumnGap)
	redo("flex-basis", &st.Flex.Basis)
	if st.VerticalAlign.Kind == VerticalAlignLength {
		// A raised or lowered length in the font's ex or ch counts with the
		// element's own font, not the cascade's estimate.
		redo("vertical-align", &st.VerticalAlign.Length)
		redo("baseline-shift", &st.VerticalAlign.Length)
	}
}

// hasExChUnit reports whether text holds a length in a font-measured unit
// (ex, ch, cap, ic, lh and their root-prefixed forms), whose size the
// cascade can only estimate without the font, or in vi or vb.
func hasExChUnit(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			if c != '.' || i+1 >= len(s) || s[i+1] < '0' || s[i+1] > '9' {
				continue
			}
		}
		if i > 0 && (isAlpha(s[i-1]) || s[i-1] == '-' && i > 1 && isAlpha(s[i-2]) || s[i-1] == '_') {
			continue
		}
		j := i
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
			j++
		}
		k := j
		for k < len(s) && isAlpha(s[k]) {
			k++
		}
		if k-j >= 2 && k-j <= 4 {
			switch asciiLower(s[j:k]) {
			case "ex", "ch", "cap", "ic", "lh", "rex", "rch", "rcap", "ric", "rlh",
				"vi", "vb", "svi", "svb", "lvi", "lvb", "dvi", "dvb":
				// vi and vb follow the root element's writing mode, which the
				// cascade does not know.
				return true
			}
		}
		i = k - 1
	}
	return false
}

// hasEmUnit reports whether text holds a length in em (not rem).
func hasEmUnit(s string) bool {
	for i := 1; i+1 < len(s); i++ {
		if s[i] == 'e' && s[i+1] == 'm' && (s[i-1] >= '0' && s[i-1] <= '9' || s[i-1] == '.') && (i+2 >= len(s) || !isAlpha(s[i+2])) {
			return true
		}
	}
	return false
}

// unquoteAnimationNames writes the names of an animation-name list the way
// getComputedStyle does: a quoted name that reads as a plain identifier (and
// is not a keyword) is written bare.
func unquoteAnimationNames(v string) string {
	if len(v) == 0 || !containsByte(v, '"') {
		return v
	}
	parts := splitTopCommas(v)
	for i, p := range parts {
		p = trimSpace(p)
		if len(p) >= 3 && p[0] == '"' && p[len(p)-1] == '"' {
			in := p[1 : len(p)-1]
			ok := true
			for j := 0; j < len(in); j++ {
				c := in[j]
				if !(isAlpha(c) || c == '_' || c == '-' || j > 0 && c >= '0' && c <= '9') {
					ok = false
					break
				}
			}
			switch asciiLower(in) {
			case "none", "initial", "inherit", "unset", "default", "revert", "revert-layer":
				ok = false
			}
			if ok && in[0] != '-' || ok && len(in) > 1 && in[1] != '-' && !(in[1] >= '0' && in[1] <= '9') {
				p = in
			}
		}
		parts[i] = p
	}
	return joinComma(parts)
}

func containsByte(s string, b byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return true
		}
	}
	return false
}

func joinComma(a []string) string {
	out := ""
	for i, s := range a {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

// secondsText writes each time of a list in seconds, as computed values are.
func secondsText(v string) string {
	parts := splitTopCommas(v)
	for i, p := range parts {
		if ms, ok := parseTimeMs(p); ok {
			parts[i] = fmtNum(ms/1000) + "s"
		}
	}
	return joinComma(parts)
}

// pseudoNodeOf returns the generated node of an element's ::before, ::after,
// ::marker, ::scroll-marker-group or ::scroll-marker (colons optional), or
// NoNode.
func (p *Page) pseudoNodeOf(id NodeID, pseudo string) NodeID {
	switch strings.TrimLeft(pseudo, ":") {
	case "before":
		return p.tree.PseudoNode(id, PseudoBefore)
	case "after":
		return p.tree.PseudoNode(id, PseudoAfter)
	case "marker":
		return p.tree.PseudoNode(id, PseudoMarker)
	case "scroll-marker-group":
		return p.tree.PseudoNode(id, PseudoScrollMarkerGroup)
	case "scroll-marker":
		return p.tree.PseudoNode(id, PseudoScrollMarker)
	}
	return NoNode
}
