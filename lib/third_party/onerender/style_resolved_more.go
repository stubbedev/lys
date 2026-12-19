package onerender

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// More resolved-value serializations that differ from what the cascade
// stores (CSSOM section 7.1.2 and the property definitions): shorthands the
// cascade does not assemble, keywords that resolve to colours, and the
// spellings browsers use for family names and zero lengths.

// positionKeyword turns a background-position keyword into the percentage
// computed values use.
func positionKeyword(s string) string {
	switch s {
	case "left", "top":
		return "0%"
	case "center":
		return "50%"
	case "right", "bottom":
		return "100%"
	}
	return s
}

// backgroundPositionText assembles background-position from its two axis
// longhands, layer by layer.
func backgroundPositionText(cs *onehtml.ComputedStyle) string {
	xs := paintSplit(cs.Get("background-position-x"), ',')
	ys := paintSplit(cs.Get("background-position-y"), ',')
	if len(xs) == 0 || len(xs) != len(ys) {
		return ""
	}
	parts := make([]string, len(xs))
	for i := range xs {
		parts[i] = positionKeyword(trimSpace(xs[i])) + " " + positionKeyword(trimSpace(ys[i]))
	}
	return strings.Join(parts, ", ")
}

// fontVariantText assembles the font-variant shorthand from the longhands
// the cascade keeps: the values that are not normal, in the order of the
// shorthand's grammar (CSS Fonts 4 section 6.12), or normal.
func fontVariantText(cs *onehtml.ComputedStyle) string {
	var out []string
	for _, p := range [...]string{"ligatures", "caps", "alternates", "numeric", "east-asian", "position", "emoji"} {
		if v := cs.Get("font-variant-" + p); v != "" && v != "normal" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return "normal"
	}
	return strings.Join(out, " ")
}

// initialRooted reports whether the value of a property comes, through
// inheritance, from the property's initial value rather than from a
// declaration.
func initialRooted(c fixCtx, name string) bool {
	n, cs := c.n, c.cs
	for hops := 0; hops < 4096 && n.Valid() && cs != nil; hops++ {
		src, ok := cs.Source(name)
		if !ok || src.Initial {
			return true
		}
		if !src.Inherited {
			return false
		}
		n = n.Parent()
		if !n.Valid() || n.Kind() != onehtml.ElementNode {
			return true
		}
		cs = c.styles.ComputedStyle(n)
	}
	return false
}

// familyText writes a font-family list as browsers serialize it: generic
// keywords and plain identifiers bare, every other name in double quotes.
func familyText(v string) string {
	parts := paintSplit(v, ',')
	for i, p := range parts {
		p = trimSpace(p)
		if len(p) >= 2 && (p[0] == '"' || p[0] == '\'') && p[len(p)-1] == p[0] {
			p = p[1 : len(p)-1]
		}
		p = cssUnescape(p)
		if !plainFamilyIdent(p) {
			p = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p) + `"`
		}
		parts[i] = p
	}
	return strings.Join(parts, ", ")
}

// cssUnescape resolves CSS escapes (CSS Syntax 3 section 4.3.7): a backslash
// and up to six hex digits with one optional white space, or a backslash and
// any other character, which stands for itself.
func cssUnescape(s string) string {
	if strings.IndexByte(s, '\\') < 0 {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		if s[i] == '\n' {
			continue
		}
		n, v := 0, 0
		for n < 6 && i+n < len(s) && hexVal(s[i+n]) >= 0 {
			v = v*16 + hexVal(s[i+n])
			n++
		}
		if n == 0 {
			b.WriteByte(s[i])
			continue
		}
		i += n - 1
		if i+1 < len(s) && (s[i+1] == ' ' || s[i+1] == '\t' || s[i+1] == '\n') {
			i++
		}
		if v == 0 || v > 0x10FFFF || v >= 0xD800 && v <= 0xDFFF {
			v = 0xFFFD
		}
		b.WriteRune(rune(v))
	}
	return b.String()
}

// plainFamilyIdent reports whether a family name is one identifier.
func plainFamilyIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 0x80, c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
		case c == '-' || c >= '0' && c <= '9':
			if i == 0 && c >= '0' && c <= '9' || i == 0 && len(s) == 1 || i == 1 && s[0] == '-' && c >= '0' && c <= '9' {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// fixupMore handles the properties of this file; ok is false for any other.
func fixupMore(name, v string, c fixCtx) (string, bool) {
	switch name {
	case "grid-template-areas":
		if s, ok := gridShorthandLonghand(name, c); ok {
			return s, true
		}
		return areasText(v), true
	case "grid-template-rows", "grid-template-columns", "grid-auto-rows", "grid-auto-columns", "grid-auto-flow":
		if s, ok := gridShorthandLonghand(name, c); ok {
			return s, true
		}
	case "mask-image", "mask-mode", "mask-repeat", "mask-position", "mask-size", "mask-origin", "mask-clip", "mask-composite",
		"border-image-source", "border-image-slice", "border-image-width", "border-image-outset", "border-image-repeat":
		if s, ok := shorthandLonghand(name, c); ok {
			return s, true
		}
		if name == "mask-position" {
			return maskPositionText(fieldsTop(v)), true
		}
	case "letter-spacing":
		if f, ok := droppedLetterSpacingPercent(c.styles, c.n, c.cs); ok {
			return fmtCSS(f) + "%", true
		}
	case "background-position":
		if v == "" {
			if s := backgroundPositionText(c.cs); s != "" {
				return s, true
			}
		}
	case "font-variant":
		if v == "" {
			return fontVariantText(c.cs), true
		}
	case "accent-color", "caret-color":
		// The computed value of a colour is the colour itself: currentcolor
		// resolves against the element's colour, and an automatic caret takes
		// it too (CSS UI 4 section 6.2). An automatic accent colour stays a
		// keyword. The cascade keeps these two as written.
		if v == "auto" && name == "caret-color" || asciiLower(v) == "currentcolor" {
			return c.cs.Get("color"), true
		}
		if v != "auto" {
			if col, err := parseCSSColor(v); err == nil {
				return col.String(), true
			}
		}
	case "-webkit-text-fill-color", "-webkit-text-stroke-color":
		if c.used && asciiLower(v) == "currentcolor" {
			return c.cs.Get("color"), true
		}
	case "-webkit-text-stroke-width":
		if v == "0" {
			return "0px", true
		}
	case "font-family":
		if v == "" {
			return "", false
		}
		if v == "serif" && initialRooted(c, name) {
			// The standard font of the page when nothing sets one.
			return `"Times New Roman"`, true
		}
		return familyText(v), true
	}
	return v, false
}

// gridShorthandLonghand answers a grid longhand for an element whose grid or
// grid-template shorthand the cascade keeps as text (it does not set the
// longhands): the declarations are replayed in order, as parseGridStyle does
// for a grid container (CSS Grid 2 sections 7.4 and 8.4).
func gridShorthandLonghand(name string, c fixCtx) (string, bool) {
	if c.styles == nil || !c.n.Valid() {
		return "", false
	}
	decls := gridDeclared(c.styles, c.n)
	hasShort := false
	for _, d := range decls {
		if d.name == "grid" || d.name == "grid-template" {
			hasShort = true
		}
	}
	if !hasShort {
		return "", false
	}
	raw := gridRaw{rows: "none", cols: "none", areas: "none", autoRows: "auto", autoCols: "auto", autoFlow: "row"}
	for _, d := range decls {
		raw.apply(d.name, d.value)
	}
	switch name {
	case "grid-template-rows":
		return raw.rows, true
	case "grid-template-columns":
		return raw.cols, true
	case "grid-template-areas":
		return areasText(raw.areas), true
	case "grid-auto-rows":
		return raw.autoRows, true
	case "grid-auto-columns":
		return raw.autoCols, true
	}
	return raw.autoFlow, true
}

// areasText writes a grid-template-areas value as browsers serialize it: each
// row a double-quoted string with single spaces between its names.
func areasText(v string) string {
	if v == "none" || v == "" {
		return v
	}
	var rows []string
	for _, t := range gridTokens(v) {
		if len(t) < 2 || (t[0] != '"' && t[0] != '\'') {
			return v
		}
		rows = append(rows, `"`+strings.Join(strings.Fields(t[1:len(t)-1]), " ")+`"`)
	}
	return strings.Join(rows, " ")
}
