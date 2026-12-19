package onerender

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// minLogicalFontSize is the smallest size browsers give a font-size that was
// not written as an absolute length (observed in browsers).
const minLogicalFontSize = 6

// columnRuleWidth answers column-rule-width when the cascade computed zero
// because the rule has no style: browsers report the declared (or initial
// medium) width all the same.
func (p *Page) columnRuleWidth(id NodeID, v string) string {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return v
	}
	cs := p.styles.ComputedStyle(n)
	if cs == nil {
		return v
	}
	text, ok := declaredValue(p.styles, n, cs, "column-rule-width")
	if !ok {
		return "3px"
	}
	switch text = asciiLower(trimSpace(text)); text {
	case "thin":
		return "1px"
	case "medium":
		return "3px"
	case "thick":
		return "5px"
	}
	c := unitCtx{fs: 16, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if st := p.tree.Style(id); st != nil {
		c.fs = st.FontSize
	}
	if m, ok := evalMath(text, c); ok && m.dim == dimLength {
		return formatPx(m.v)
	}
	return v
}

// fontSizeText resolves a font-size written with a math function over
// percentages (CSS Fonts 4 section 2.5), and applies the minimum logical size
// to a relative size.
func (p *Page) fontSizeText(id NodeID, v string, c unitCtx) string {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return v
	}
	cs := p.styles.ComputedStyle(n)
	if cs == nil {
		return v
	}
	text, ok := declaredValue(p.styles, n, cs, "font-size")
	if !ok {
		return v
	}
	text = trimSpace(text)
	parent := 16.0
	if par := p.tree.Parent(id); par != NoNode {
		if ps := p.tree.Style(par); ps != nil {
			parent = ps.FontSize
		}
	}
	pc := c
	pc.fs = parent
	relative := strings.ContainsAny(text, "%") || hasEmUnit(text)
	if strings.Contains(text, "(") {
		if m, ok := evalMathPct(text, pc, parent, true); ok && m.dim == dimLength {
			px := m.v
			if relative && px < minLogicalFontSize && px > 0 {
				px = minLogicalFontSize
			}
			return formatPx(px)
		}
		return v
	}
	if relative && c.fs < minLogicalFontSize && c.fs > 0 {
		return "6px"
	}
	return v
}

// fontSizeAdjustText writes font-size-adjust with from-font replaced by the
// font's own ratio and the default metric (ex-height) left out (CSS Fonts 5
// section 2.5).
func (p *Page) fontSizeAdjustText(id NodeID, v string) string {
	if v == "none" {
		return v
	}
	toks := splitTokens(v)
	metric := ""
	if len(toks) > 1 && isAlpha(toks[0][0]) && toks[0] != "from-font" {
		metric, toks = toks[0], toks[1:]
	}
	if len(toks) != 1 {
		return v
	}
	val := toks[0]
	if val == "from-font" {
		st := p.tree.Style(id)
		if st == nil {
			return v
		}
		m := p.fontMetrics(onehtml.FontQuery{Families: st.FontFamily, Weight: st.FontWeight, Stretch: st.FontStretch, WritingMode: st.WritingMode.String(), TextOrientation: st.TextOrientation.String()})
		r := m.XHeight
		if metric == "cap-height" {
			r = m.CapHeight
		}
		if r == 0 {
			return v
		}
		val = fmtCSS(r)
	}
	if metric == "ex-height" {
		metric = ""
	}
	if metric != "" {
		return metric + " " + val
	}
	return val
}

// identListText writes a comma list of identifiers the way CSSOM does:
// escapes are resolved and then written again only where the identifier needs
// them (CSSOM section 2.1, serialize an identifier). Keywords are lower case.
func identListText(v string) string {
	items := splitTopCommas(v)
	for i, it := range items {
		it = trimSpace(it)
		if it == "" || it[0] == '"' || it[0] == '\'' {
			items[i] = it
			continue
		}
		if low := asciiLower(it); low == "none" {
			items[i] = low
			continue
		}
		items[i] = serializeIdent(cssUnescape(it))
	}
	return joinComma(items)
}

// serializeIdent writes an identifier with the minimum escaping CSSOM calls
// for.
func serializeIdent(s string) string {
	var b strings.Builder
	for i, r := range s {
		switch {
		case r == 0:
			b.WriteString("\uFFFD")
		case r < 0x20 || r == 0x7f:
			b.WriteString("\\" + strconv.FormatInt(int64(r), 16) + " ")
		case i == 0 && r >= '0' && r <= '9', i == 1 && r >= '0' && r <= '9' && s[0] == '-':
			b.WriteString("\\" + strconv.FormatInt(int64(r), 16) + " ")
		case i == 0 && r == '-' && len(s) == 1:
			b.WriteString("\\-")
		case r >= 0x80 || r == '-' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		default:
			b.WriteByte('\\')
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sizeKeywordText answers the sizing properties of an element without a box
// (display: none), where the computed value is reported: the stretch keyword
// the cascade folds into auto stays stretch (CSS Sizing 4 section 2.1).
func (p *Page) sizeKeywordText(id NodeID, pseudo, name, v string) string {
	if _, _, ok := p.borderBoxSize(id, pseudo); ok || pseudo != "" {
		return v
	}
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return v
	}
	cs := p.styles.ComputedStyle(n)
	if cs == nil {
		return v
	}
	if text, ok := declaredValue(p.styles, n, cs, name); ok {
		switch asciiLower(trimSpace(text)) {
		case "stretch", "-webkit-fill-available", "-moz-available":
			return "stretch"
		}
	} else if ds := declaredWhere(p.styles, n, func(x string) bool { return x == name }); len(ds) > 0 {
		// The cascade drops the prefixed alias of stretch altogether, so the
		// declaration is read from the rule text.
		switch asciiLower(trimSpace(ds[len(ds)-1].value)) {
		case "-webkit-fill-available", "-moz-available":
			return "stretch"
		}
	}
	return v
}

// gridTemplateText answers grid-template-columns and -rows: for a grid
// container the used track sizes in px (CSS Grid 2 section 7.2.3), otherwise
// the computed track list with its lengths in px.
func (p *Page) gridTemplateText(id NodeID, pseudo, name, v string, c unitCtx) string {
	if v == "masonry" {
		return "none"
	}
	if v == "none" || v == "subgrid" || strings.HasPrefix(v, "subgrid ") {
		return v
	}
	if pseudo == "" && p.tree.Kind(id) == NodeElement && !strings.Contains(v, "[") {
		p.Layout()
		if int(id) < len(p.fragIndex()) {
			for _, f := range p.fragIndex()[id] {
				if f.text || f.f.Kind != FragBox || f.f.Box == nil || f.f.Box.gridUsed == nil {
					continue
				}
				if d := f.f.Box.Style.Display; d != DisplayGrid && d != DisplayInlineGrid {
					break
				}
				a := 0
				if name == "grid-template-rows" {
					a = 1
				}
				u := f.f.Box.gridUsed[a]
				if len(u) == 0 {
					break
				}
				parts := make([]string, len(u))
				for i, s := range u {
					parts[i] = formatPx(s)
				}
				return strings.Join(parts, " ")
			}
		}
	}
	return trackListText(v, c)
}

// trackListText writes the lengths of a track list in px and the calc() of a
// track size with its percentage first.
func trackListText(v string, c unitCtx) string {
	toks := splitTokens(v)
	for i, t := range toks {
		toks[i] = trackText(t, c)
	}
	return strings.Join(toks, " ")
}

func trackText(t string, c unitCtx) string {
	if strings.HasPrefix(t, "calc(") {
		return lengthText(t, c)
	}
	if k := strings.IndexByte(t, '('); k > 0 && strings.HasSuffix(t, ")") && !strings.HasPrefix(t, "[") {
		args := splitTopCommas(t[k+1 : len(t)-1])
		for i, a := range args {
			a = trimSpace(a)
			if name := asciiLower(t[:k]); name == "repeat" && i == 0 {
				args[i] = a
				continue
			}
			toks := splitTokens(a)
			for j, x := range toks {
				toks[j] = trackText(x, c)
			}
			args[i] = strings.Join(toks, " ")
		}
		return t[:k+1] + joinComma(args) + ")"
	}
	if strings.HasPrefix(t, "[") {
		return t
	}
	if t == "0" {
		return "0px"
	}
	return pxify(t, c, true)
}
