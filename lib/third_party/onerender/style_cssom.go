package onerender

import (
	"strconv"
	"strings"
)

// ResolvedValue returns what getComputedStyle(element[, pseudo])
// .getPropertyValue(name) answers (CSSOM section 7.1.2): the computed value as
// the cascade serializes it, except that the layout-dependent properties
// (width, height, margins, paddings, insets of a positioned box, the tracks of
// a grid, the origin of a transform) give their used values once the page has
// been laid out. name is a longhand or a custom property ("--name"). pseudo
// is "", "::before" or "::after" (colons optional). ok is false when the node
// has no document element behind it, the pseudo-element has no style, or the
// property is unknown.
//
// Values follow the CSSOM serialization of a computed value as browsers write
// it: url() is made absolute against the document address, colours inside
// gradients and shadows are written as rgb(), transforms as a matrix, angles
// in degrees, and lengths in px.
//
// The page lays out first when it needs the used values, so the call is
// synchronous with the current tree.
func (p *Page) ResolvedValue(id NodeID, pseudo, name string) (value string, ok bool) {
	v, ok := p.computedValue(id, pseudo, name)
	if !ok {
		return v, false
	}
	return p.cssomValue(id, pseudo, asciiLower(name), v), true
}

// computedValue is ResolvedValue before the CSSOM-only rewrites: the form the
// engine itself reads back (scroll snapping, cursors, page margins).
func (p *Page) computedValue(id NodeID, pseudo, name string) (string, bool) {
	return p.resolvedValue(id, pseudo, name, nil, nil, true)
}

// cssomValue rewrites a resolved value into the text getComputedStyle gives.
func (p *Page) cssomValue(id NodeID, pseudo, name, v string) string {
	if v == "" || (len(name) > 2 && name[:2] == "--") {
		return v
	}
	var st *Style
	if pseudo == "" && p.tree.Kind(id) == NodeElement {
		st = p.tree.Style(id)
	}
	c := unitCtx{fs: 16, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height}
	if root := p.tree.Style(p.tree.root); root != nil {
		c.rootFs = root.FontSize
	}
	if st != nil {
		c.fs = st.FontSize
	}
	cur := ""
	if n := p.DOMNode(id); n.Valid() && p.styles != nil {
		if cs := p.styles.ComputedStyle(n); cs != nil {
			cur = cs.Get("color")
		}
	}
	if strings.Contains(v, "url(") {
		v = p.resolveURLsIn(v)
	}
	if pseudo == "" && (name == "color" || strings.HasSuffix(name, "-color")) {
		v = p.legacyColorText(id, name, v)
	}
	switch name {
	case "background-image", "list-style-image", "border-image-source", "mask-image", "-webkit-mask-image", "cursor":
		if name != "cursor" {
			return imageListText(v, c)
		}
		return v
	case "scrollbar-color":
		toks := splitTokens(normColors(v, cur))
		for i, t := range toks {
			if t == "currentcolor" && cur != "" {
				toks[i] = cur
			}
		}
		return strings.Join(toks, " ")
	case "box-shadow", "text-shadow":
		return shadowListText(v, name == "box-shadow", c, cur)
	case "filter", "backdrop-filter":
		return filterText(v, c, cur)
	case "transform":
		if v != "none" {
			w, h, _ := p.borderBoxSize(id, pseudo)
			if m, ok := transformMatrix(v, w, h, c); ok {
				return m.text()
			}
		}
	case "transform-origin", "perspective-origin":
		if len(splitTokens(v)) == 4 {
			// Edge offsets are not part of this grammar: the declaration is
			// dropped and the initial value stands.
			v = "50% 50%"
		}
		if w, h, ok := p.borderBoxSize(id, pseudo); ok {
			if s, ok := transformOriginText(v, w, h, c); ok {
				return s
			}
		}
	case "rotate", "scale", "translate":
		return individualTransformText(name, v, c)
	case "break-before", "break-after", "break-inside":
		switch v {
		case "always", "all", "region", "avoid-region":
			// Not values browsers accept for the break properties: the
			// declaration is dropped.
			return "auto"
		}
	case "contain":
		switch v {
		case "layout paint style":
			return "content"
		case "size layout paint style":
			return "strict"
		}
	case "scroll-snap-type":
		if strings.HasSuffix(v, " proximity") {
			return v[:len(v)-len(" proximity")]
		}
	case "image-rendering":
		if v == "smooth" || v == "high-quality" {
			return "auto"
		}
	case "quotes":
		if v == "match-text" {
			return "auto"
		}
	case "align-content":
		if v == "last baseline" {
			return "normal"
		}
	case "justify-content":
		if v == "last baseline" || v == "baseline" {
			return "normal"
		}
	case "justify-items", "align-items":
		if v == "legacy" {
			return "normal"
		}
	case "text-overflow":
		if v == "clip ellipsis" || strings.HasPrefix(v, `"`) || strings.Contains(v, " ") {
			return "clip"
		}
	case "white-space-collapse":
		if v == "preserve-spaces" {
			return "collapse"
		}
	case "text-decoration-line":
		return decorationLineText(v)
	case "background-repeat", "mask-repeat":
		return repeatListText(v)
	case "text-align":
		if v == "match-parent" {
			return p.matchParentAlign(id)
		}
	case "counter-reset", "counter-increment", "counter-set":
		return counterText(name, v)
	case "content":
		if pseudo == "" && v == "none" {
			// An element's own content is never none: it computes to normal.
			return "normal"
		}
		return p.contentText(id, v)
	case "border-spacing":
		parts := splitTokens(v)
		for i, t := range parts {
			parts[i] = lengthText(t, c)
		}
		if len(parts) == 2 && parts[0] == parts[1] {
			parts = parts[:1]
		}
		return strings.Join(parts, " ")
	case "perspective":
		if v != "none" {
			return lengthText(v, c)
		}
	case "overflow-clip-margin":
		return clipMarginText(v, c)
	case "flex-grow", "flex-shrink", "column-count", "orphans", "widows", "opacity", "order", "z-index":
		if strings.Contains(v, "(") {
			if m, ok := evalMath(v, c); ok && m.dim == dimNumber {
				return p.cssomValue(id, pseudo, name, fmtCSS(m.v))
			}
		}
	case "font-feature-settings":
		return featureSettingsText(v)
	case "grid-auto-flow":
		return gridAutoFlowText(v)
	case "clip-path":
		return clipPathText(v, c)
	case "text-emphasis-color", "outline-color":
		if cur != "" && (asciiLower(v) == "currentcolor" || v == "auto") {
			return cur
		}
	case "column-rule-width":
		if v == "0px" {
			// Browsers do not zero the width of a rule with no style.
			return p.columnRuleWidth(id, v)
		}
	case "font-size":
		return p.fontSizeText(id, v, c)
	case "font-size-adjust":
		return p.fontSizeAdjustText(id, v)
	case "animation-duration":
		if v == "0s" {
			// With a timeline other than auto the initial duration is auto
			// (CSS Animations 2 section 3.2).
			if tl, _ := p.computedValue(id, pseudo, "animation-timeline"); tl != "" && tl != "auto" {
				return "auto"
			}
		}
	case "animation-name":
		return identListText(v)
	case "grid-template-columns", "grid-template-rows":
		return p.gridTemplateText(id, pseudo, name, v, c)
	case "width", "height", "min-width", "min-height", "max-width", "max-height":
		return p.sizeKeywordText(id, pseudo, name, v)
	case "flex-basis":
		if strings.HasPrefix(v, "fit-content(") || v == "stretch" || v == "-webkit-fill-available" {
			if _, _, ok := p.borderBoxSize(id, pseudo); !ok && v == "stretch" {
				return v // no box: the keyword is what is computed
			}
			return "auto"
		}
	}
	if strings.Contains(name, "angle") {
		return v
	}
	return clampHugePx(v)
}

// maxLayoutPx is the largest length a computed value keeps: browsers saturate
// layout units at 2^25 - 4 px (CSS Values 4 section 10.9, infinities and
// overflow clamp to the largest representable value).
const maxLayoutPx = 33554428

// clampHugePx limits a single px length to the range of layout units.
func clampHugePx(v string) string {
	if !strings.HasSuffix(v, "px") || strings.ContainsAny(v, " (") {
		return v
	}
	f, err := strconv.ParseFloat(v[:len(v)-2], 64)
	if err != nil || (f <= maxLayoutPx && f >= -maxLayoutPx) {
		return v
	}
	if f < 0 {
		return "-" + formatPx(maxLayoutPx)
	}
	return formatPx(maxLayoutPx)
}

// resolveURLsIn makes every url() in a value absolute against the document
// address (CSS Values 4 section 4.5: a computed url is absolute) and writes
// it with a quoted string, as CSSOM does. A data: URL stays as written.
func (p *Page) resolveURLsIn(v string) string {
	var b strings.Builder
	for i := 0; i < len(v); {
		if i+4 <= len(v) && (v[i] == 'u' || v[i] == 'U') && asciiLower(v[i:i+4]) == "url(" && (i == 0 || !isAlpha(v[i-1]) && v[i-1] != '-') {
			j := i + 4
			for j < len(v) && (v[j] == ' ' || v[j] == '\t') {
				j++
			}
			var raw string
			end := -1
			if j < len(v) && (v[j] == '"' || v[j] == '\'') {
				q := v[j]
				k := j + 1
				for k < len(v) && v[k] != q {
					if v[k] == '\\' {
						k++
					}
					k++
				}
				if k < len(v) {
					raw = cssUnescape(v[j+1 : k])
					m := k + 1
					for m < len(v) && v[m] == ' ' {
						m++
					}
					if m < len(v) && v[m] == ')' {
						end = m + 1
					}
				}
			} else {
				k := strings.IndexByte(v[j:], ')')
				if k >= 0 {
					raw = cssUnescape(strings.TrimSpace(v[j : j+k]))
					end = j + k + 1
				}
			}
			if end > 0 {
				abs := raw
				if !strings.HasPrefix(raw, "#") {
					// A fragment-only reference points into the document itself
					// and stays as written (CSS Values 4 section 4.5.1).
					abs = p.resolveURL(raw)
				}
				b.WriteString(`url("`)
				b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(abs))
				b.WriteString(`")`)
				i = end
				continue
			}
		}
		b.WriteByte(v[i])
		i++
	}
	return b.String()
}

// colourFns are the functions whose value is one colour.
var colourFns = map[string]bool{
	"rgb": true, "rgba": true, "hsl": true, "hsla": true, "hwb": true, "lab": true, "lch": true,
	"oklab": true, "oklch": true, "color": true, "color-mix": true, "light-dark": true,
}

// normColors writes each colour in a value as a computed colour: a named or
// hex colour becomes rgb()/rgba() (CSS Color 4 section 15.1). Text that is
// not a colour, and the insides of url() and strings, pass through.
func normColors(v, cur string) string {
	var b strings.Builder
	for i := 0; i < len(v); {
		ch := v[i]
		prevOK := i == 0 || v[i-1] == ' ' || v[i-1] == '(' || v[i-1] == ','
		switch {
		case ch == '"' || ch == '\'':
			j := i + 1
			for j < len(v) && v[j] != ch {
				if v[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(v) {
				j++
			}
			b.WriteString(v[i:min(j, len(v))])
			i = min(j, len(v))
			continue
		case prevOK && (isAlpha(ch) || ch == '#'):
			j := i + 1
			for j < len(v) && (isAlpha(v[j]) || v[j] >= '0' && v[j] <= '9' || v[j] == '-' || v[j] == '_') {
				j++
			}
			word := v[i:j]
			end := j
			if j < len(v) && v[j] == '(' {
				if !colourFns[asciiLower(word)] {
					if asciiLower(word) == "url" {
						k := strings.IndexByte(v[j:], ')')
						if k > 0 {
							b.WriteString(v[i : j+k+1])
							i = j + k + 1
							continue
						}
					}
					b.WriteString(word)
					i = j
					continue
				}
				depth := 0
				k := j
				for ; k < len(v); k++ {
					if v[k] == '(' {
						depth++
					} else if v[k] == ')' {
						depth--
						if depth == 0 {
							break
						}
					}
				}
				end = min(k+1, len(v))
			}
			text := v[i:end]
			if col, err := parseCSSColor(text); err == nil {
				s := col.String()
				if col.IsCurrentColor() && cur != "" {
					s = "currentcolor"
				}
				b.WriteString(s)
			} else {
				b.WriteString(text)
			}
			i = end
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

func isCSSColour(tok string) bool {
	if tok == "" {
		return false
	}
	_, err := parseCSSColor(tok)
	return err == nil
}

// imageListText writes a list of <image> values (background-image and its
// kin) in computed form: colours as rgb(), the second position of a double
// colour stop as its own stop, zero positions with a unit, resolutions in
// dppx.
func imageListText(v string, c unitCtx) string {
	items := splitTopCommas(v)
	for i, it := range items {
		items[i] = imageText(trimSpace(it), c)
	}
	return joinComma(items)
}

func imageText(it string, c unitCtx) string {
	low := asciiLower(it)
	switch {
	case strings.HasSuffix(it, ")") && strings.Contains(low, "gradient("):
		k := strings.IndexByte(it, '(')
		name := it[:k]
		args := splitTopCommas(it[k+1 : len(it)-1])
		var out []string
		for _, a := range args {
			a = trimSpace(normColors(a, ""))
			toks := splitTokens(a)
			ci := -1
			for ti, t := range toks {
				if isCSSColour(t) {
					ci = ti
					break
				}
			}
			for ti, t := range toks {
				if t == "0" {
					toks[ti] = "0px"
				} else if ti != ci && len(t) > 0 && (t[0] >= '0' && t[0] <= '9' || t[0] == '.' || t[0] == '-') && !strings.HasSuffix(t, "%") {
					if px := pxify(t, c, true); px != t && !strings.HasSuffix(t, "deg") {
						toks[ti] = px
					}
				}
			}
			if ci == 0 && len(toks) == 3 && isStopPos(toks[1]) && isStopPos(toks[2]) {
				out = append(out, toks[0]+" "+toks[1], toks[0]+" "+toks[2])
				continue
			}
			out = append(out, strings.Join(toks, " "))
		}
		return name + "(" + joinComma(out) + ")"
	case strings.HasPrefix(low, "image-set(") && strings.HasSuffix(it, ")"):
		args := splitTopCommas(it[len("image-set(") : len(it)-1])
		for i, a := range args {
			toks := splitTokens(trimSpace(a))
			for ti, t := range toks {
				toks[ti] = resolutionText(t)
			}
			args[i] = strings.Join(toks, " ")
		}
		return "image-set(" + joinComma(args) + ")"
	}
	return normColors(it, "")
}

func isStopPos(t string) bool {
	return t != "" && (t[0] >= '0' && t[0] <= '9' || t[0] == '.' || t[0] == '-' || t[0] == '+' || strings.HasPrefix(t, "calc("))
}

// resolutionText writes an image-set() resolution in dppx (CSS Images 4
// section 2.3; 1x is 1dppx, 1dpi is 1/96dppx, 1dpcm is 2.54/96dppx).
func resolutionText(t string) string {
	for _, u := range [...]struct {
		suf string
		f   float64
	}{{"dppx", 1}, {"dpcm", 2.54 / 96}, {"dpi", 1.0 / 96}, {"x", 1}} {
		if strings.HasSuffix(t, u.suf) && len(t) > len(u.suf) {
			f, err := strconv.ParseFloat(t[:len(t)-len(u.suf)], 64)
			if err == nil {
				return fmtCSS(f*u.f) + "dppx"
			}
		}
	}
	return t
}

// shadowListText writes box-shadow and text-shadow in computed form: colour,
// offsets, blur (and spread for a box), then inset (CSS Backgrounds 3
// section 7.1; the blur and spread default to 0px as written values).
func shadowListText(v string, box bool, c unitCtx, cur string) string {
	if v == "none" {
		return v
	}
	items := splitTopCommas(v)
	for i, it := range items {
		toks := splitTokens(trimSpace(it))
		var col string
		var lens []string
		inset := false
		for _, t := range toks {
			switch {
			case t == "inset":
				inset = true
			case t != "" && (t[0] >= '0' && t[0] <= '9' || t[0] == '.' || t[0] == '-' || t[0] == '+'):
				lens = append(lens, lengthText(t, c))
			case strings.HasPrefix(t, "calc("):
				lens = append(lens, lengthText(t, c))
			default:
				col = normColors(t, cur)
			}
		}
		want := 3
		if box {
			want = 4
		}
		for len(lens) < want {
			lens = append(lens, "0px")
		}
		s := ""
		if col != "" {
			s = col + " "
		}
		s += strings.Join(lens, " ")
		if inset {
			s += " inset"
		}
		items[i] = s
	}
	return joinComma(items)
}

// filterText writes a filter function list in computed form: percentages as
// numbers, angles in degrees, lengths in px, the drop-shadow colour first
// (Filter Effects 1 section 5).
func filterText(v string, c unitCtx, cur string) string {
	if v == "none" {
		return v
	}
	toks := splitTokens(v)
	for i, t := range toks {
		k := strings.IndexByte(t, '(')
		if k <= 0 || !strings.HasSuffix(t, ")") {
			continue
		}
		name := asciiLower(t[:k])
		arg := trimSpace(t[k+1 : len(t)-1])
		switch name {
		case "blur":
			toks[i] = "blur(" + lengthText(arg, c) + ")"
		case "hue-rotate":
			if a, ok := angleText(arg, c); ok {
				toks[i] = "hue-rotate(" + a + ")"
			} else if arg == "" {
				toks[i] = "hue-rotate(0deg)"
			}
		case "brightness", "contrast", "grayscale", "invert", "opacity", "saturate", "sepia":
			if strings.HasSuffix(arg, "%") {
				if f, err := strconv.ParseFloat(arg[:len(arg)-1], 64); err == nil {
					toks[i] = name + "(" + fmtCSS(f/100) + ")"
				}
			}
		case "drop-shadow":
			var col string
			var lens []string
			for _, a := range splitTokens(arg) {
				if a != "" && (a[0] >= '0' && a[0] <= '9' || a[0] == '.' || a[0] == '-' || a[0] == '+') {
					lens = append(lens, lengthText(a, c))
				} else {
					col = normColors(a, cur)
				}
			}
			if col == "" {
				col = cur
				if col == "" {
					col = "rgb(0, 0, 0)"
				}
			}
			toks[i] = "drop-shadow(" + col + " " + strings.Join(lens, " ") + ")"
		}
	}
	return strings.Join(toks, " ")
}

// decorationLineText writes text-decoration-line in the grammar's order:
// underline, overline, line-through, blink (CSS Text Decoration 3 section 2.1).
func decorationLineText(v string) string {
	have := map[string]bool{}
	for _, t := range splitTokens(v) {
		have[t] = true
	}
	var out []string
	for _, k := range [...]string{"underline", "overline", "line-through", "blink"} {
		if have[k] {
			out = append(out, k)
		}
	}
	if len(out) == 0 || len(out) != len(have) {
		return v
	}
	return strings.Join(out, " ")
}

// repeatListText writes the two-value repeat styles as the one-value forms
// where those exist (CSS Backgrounds 3 section 3.4).
func repeatListText(v string) string {
	items := splitTopCommas(v)
	for i, it := range items {
		switch trimSpace(it) {
		case "repeat no-repeat":
			items[i] = "repeat-x"
		case "no-repeat repeat":
			items[i] = "repeat-y"
		case "repeat repeat":
			items[i] = "repeat"
		case "space space":
			items[i] = "space"
		case "round round":
			items[i] = "round"
		case "no-repeat no-repeat":
			items[i] = "no-repeat"
		default:
			items[i] = trimSpace(it)
		}
	}
	return joinComma(items)
}

// counterText gives every counter name of counter-reset, -increment and -set
// its integer (CSS Lists 3 section 4.4: the default is 0, or 1 for an
// increment).
func counterText(name, v string) string {
	if v == "none" {
		return v
	}
	def := "0"
	if name == "counter-increment" {
		def = "1"
	}
	toks := counterTokens(v)
	var out []string
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if strings.HasPrefix(t, "reversed(") || strings.HasPrefix(t, "-") && len(t) > 1 && t[1] >= '0' && t[1] <= '9' {
			if name == "counter-reset" && strings.HasPrefix(t, "reversed(") {
				return "none"
			}
		}
		out = append(out, t)
		if i+1 < len(toks) {
			if _, err := strconv.Atoi(toks[i+1]); err == nil {
				out = append(out, toks[i+1])
				i++
				continue
			}
		}
		out = append(out, def)
	}
	return strings.Join(out, " ")
}

// counterTokens splits on spaces, keeping an escape (and the space that ends a
// hex escape) inside its name (CSS Syntax 3 section 4.3.7).
func counterTokens(v string) []string {
	var out []string
	start := -1
	for i := 0; i < len(v); i++ {
		if v[i] == '\\' {
			if start < 0 {
				start = i
			}
			j := i + 1
			if j < len(v) && isHexByte(v[j]) {
				for n := 0; j < len(v) && n < 6 && isHexByte(v[j]); n++ {
					j++
				}
				if j < len(v) && v[j] == ' ' {
					j++
				}
			} else if j < len(v) {
				j++
			}
			i = j - 1
			continue
		}
		if v[i] == ' ' {
			if start >= 0 {
				out = append(out, v[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, v[start:])
	}
	return out
}

func isHexByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// contentText writes a content list in computed form: attr() resolves to the
// attribute's value as a string (CSS Content 3 section 2.6) and adjacent
// strings join into one.
func (p *Page) contentText(id NodeID, v string) string {
	if !strings.Contains(v, `" "`) && !strings.Contains(v, "attr(") {
		return v
	}
	var items []string // each is one token of the list
	for i := 0; i < len(v); {
		ch := v[i]
		switch {
		case ch == ' ':
			i++
		case ch == '"' || ch == '\'':
			j := i + 1
			for j < len(v) && v[j] != ch {
				if v[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(v))
			items = append(items, v[i:j])
			i = j
		default:
			j, depth := i, 0
			for j < len(v) && (v[j] != ' ' || depth > 0) {
				if v[j] == '(' {
					depth++
				} else if v[j] == ')' {
					depth--
				} else if v[j] == '"' {
					j++
					for j < len(v) && v[j] != '"' {
						j++
					}
				}
				j++
			}
			j = min(j, len(v))
			items = append(items, v[i:j])
			i = j
		}
	}
	n := p.DOMNode(id)
	str := func(t string) (string, bool) {
		if len(t) >= 2 && (t[0] == '"' || t[0] == '\'') {
			return cssUnescape(t[1 : len(t)-1]), true
		}
		if len(t) > 6 && asciiLower(t[:5]) == "attr(" && t[len(t)-1] == ')' {
			name := strings.TrimSpace(t[5 : len(t)-1])
			if k := strings.IndexAny(name, " ,"); k >= 0 {
				name = name[:k]
			}
			if !n.Valid() {
				return "", true
			}
			val, _ := n.Get(name)
			return val, true
		}
		return "", false
	}
	var out []string
	var run strings.Builder
	in := false
	flush := func() {
		if in {
			out = append(out, cssQuote(run.String()))
			run.Reset()
			in = false
		}
	}
	for _, t := range items {
		if sv, ok := str(t); ok {
			run.WriteString(sv)
			in = true
			continue
		}
		flush()
		out = append(out, t)
	}
	flush()
	return strings.Join(out, " ")
}

// cssQuote serializes a string with double quotes (CSSOM section 2.2): quote,
// backslash and line feed are escaped.
func cssQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteByte(s[i])
		case '\n':
			b.WriteString(`\a `)
		default:
			b.WriteByte(s[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

// clipMarginText writes overflow-clip-margin as its computed form: the
// default visual box (padding-box) is left out, a zero length keeps its unit.
func clipMarginText(v string, c unitCtx) string {
	toks := splitTokens(v)
	var box, ln string
	for _, t := range toks {
		switch t {
		case "content-box", "padding-box", "border-box":
			box = t
		default:
			ln = lengthText(t, c)
		}
	}
	if box == "padding-box" {
		box = ""
	}
	if ln == "" {
		ln = "0px"
	}
	if box == "" {
		return ln
	}
	if ln == "0px" {
		return box
	}
	return box + " " + ln
}

// featureSettingsText writes font-feature-settings in tag order with the
// value 1 left out and off as 0 (CSS Fonts 4 section 7.1).
func featureSettingsText(v string) string {
	if v == "normal" {
		return v
	}
	items := splitTopCommas(v)
	type feat struct{ tag, val string }
	fs := make([]feat, 0, len(items))
	for _, it := range items {
		toks := splitTokens(trimSpace(it))
		if len(toks) == 0 {
			continue
		}
		f := feat{tag: toks[0]}
		if len(toks) > 1 {
			switch toks[1] {
			case "on":
				f.val = ""
			case "off":
				f.val = "0"
			case "1":
				f.val = ""
			default:
				f.val = toks[1]
			}
		}
		fs = append(fs, f)
	}
	// Insertion sort by tag; a later duplicate replaces an earlier one.
	var out []feat
	for _, f := range fs {
		replaced := false
		for i := range out {
			if out[i].tag == f.tag {
				out[i] = f
				replaced = true
			}
		}
		if !replaced {
			out = append(out, f)
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].tag < out[j-1].tag; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	parts := make([]string, len(out))
	for i, f := range out {
		parts[i] = f.tag
		if f.val != "" {
			parts[i] += " " + f.val
		}
	}
	return joinComma(parts)
}

// gridAutoFlowText writes grid-auto-flow with row as the omitted direction
// when dense is present (CSS Grid 2 section 7.7).
func gridAutoFlowText(v string) string {
	col, dense := false, false
	for _, t := range splitTokens(v) {
		switch t {
		case "column":
			col = true
		case "dense":
			dense = true
		case "row":
		default:
			return v
		}
	}
	switch {
	case col && dense:
		return "column dense"
	case col:
		return "column"
	case dense:
		return "dense"
	}
	return "row"
}

// matchParentAlign resolves text-align: match-parent against the parent
// (CSS Text 3 section 7.1): start and end take the parent's direction.
func (p *Page) matchParentAlign(id NodeID) string {
	par := p.tree.Parent(id)
	if par == NoNode {
		return "start"
	}
	v, ok := p.computedValue(par, "", "text-align")
	if !ok || v == "match-parent" {
		return "start"
	}
	cur, _ := p.computedValue(id, "", "direction")
	pd, _ := p.computedValue(par, "", "direction")
	if cur != pd {
		switch v {
		case "start":
			return "end"
		case "end":
			return "start"
		}
	}
	return v
}

// borderBoxSize returns the size of the element's border box once laid out
// (the reference box of transforms, CSS Transforms 1 section 6); ok is false
// when the element generates no box.
func (p *Page) borderBoxSize(id NodeID, pseudo string) (w, h float64, ok bool) {
	if pseudo != "" || p.tree.Kind(id) != NodeElement {
		return 0, 0, false
	}
	p.Layout()
	if int(id) < len(p.fragIndex()) {
		for _, f := range p.fragIndex()[id] {
			if !f.text && f.f.Kind == FragBox {
				return f.f.W, f.f.H, true
			}
		}
	}
	return 0, 0, false
}
