package onehtml

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// Presentational hints: attributes that HTML maps to CSS declarations (HTML,
// "Rendering", the "presentational hints" paragraphs of each element). Only
// the ones that matter for computed values of common pages are mapped:
//
//   - bgcolor on body, table parts and marquee; text and link on body;
//   - background on body and table parts, bordercolor on table;
//   - color, face and size on font; color and noshade on hr;
//   - align on div, p and the parts of a table;
//   - width and height on img, video, canvas, iframe, embed, object, table, td and th;
//   - nowrap on td and th.
//
// Hints that need layout (border, cellpadding, hspace) are left out. The other
// uses of align, and valign, are in the user agent style sheet already.
func hints(n Node, add func(prop, val string)) {
	d := n.doc
	r := n.rec()
	if r.ns == SVG {
		svgHints(n, add)
		return
	}
	name := d.atomString(r.name)
	get := func(a string) (string, bool) { return n.Get(a) }
	addAll := func(props []string, val string) {
		for _, prop := range props {
			add(prop, val)
		}
	}
	color := func(attr string, props ...string) {
		if v, ok := get(attr); ok {
			if c, ok := legacyColor(v); ok {
				addAll(props, c)
			}
		}
	}
	switch name {
	case "body":
		color("bgcolor", "background-color")
		color("text", "color")
	case "table", "thead", "tbody", "tfoot", "tr", "td", "th", "marquee":
		color("bgcolor", "background-color")
	}
	switch name {
	case "body", "table", "thead", "tbody", "tfoot", "tr", "td", "th":
		if v, ok := get("background"); ok && strings.TrimSpace(v) != "" {
			add("background-image", "url("+css.SerializeString(strings.TrimSpace(v))+")")
		}
	}
	switch name {
	case "div", "p", "thead", "tbody", "tfoot", "tr", "td", "th":
		if v, ok := get("align"); ok {
			add("text-align", alignKeyword(v))
		}
	}
	switch name {
	case "table":
		tableBorderHints(n, add)
		color("bordercolor", borderColors[:]...)
		if n.PlainBorders() && !n.Has("frame") {
			addAll(borderStyles[:], "solid")
		}
	case "td", "th":
		if t, ok := n.Table(); ok && t.PlainBorders() {
			addAll(borderColors[:], "inherit")
			if !t.Has("rules") {
				addAll(borderStyles[:], "solid")
			}
		}
	case "hr":
		// A coloured or unshaded rule is a bar of one colour (observed in
		// browsers; the border styles come from the user agent sheet).
		painted := append(borderColors[:], "background-color")
		if _, ok := get("color"); ok {
			color("color", append(painted, "color")...)
		} else if _, ok := get("noshade"); ok {
			addAll(painted, "gray")
		}
	}
	switch name {
	case "font":
		color("color", "color")
		if v, ok := get("face"); ok && strings.TrimSpace(v) != "" {
			add("font-family", v)
		}
		if v, ok := get("size"); ok {
			if s := legacyFontSize(v); s != "" {
				add("font-size", s)
			}
		}
	case "a", "area":
		if r.name == atom.A || name == "area" {
			if _, ok := get("href"); ok {
				if b := d.Body(); b.Valid() && b.Is("body") {
					if v, ok := b.Get("link"); ok {
						if c, ok := legacyColor(v); ok {
							add("color", c)
						}
					}
				}
			}
		}
	case "td", "th":
		if _, ok := get("nowrap"); ok {
			add("white-space", "nowrap")
		}
	}
	switch name {
	case "img", "video", "canvas", "iframe", "embed", "object", "table", "td", "th":
		for _, a := range [2]string{"width", "height"} {
			if v, ok := get(a); ok {
				if dim := dimensionValue(v); dim != "" {
					add(a, dim)
				}
			}
		}
	}
}

// alignKeyword is the text-align an align attribute stands for: the keywords
// that also move block children, or else the value as CSS reads it (observed
// in browsers).
func alignKeyword(v string) string {
	switch asciiLowerString(v) {
	case "left":
		return "-webkit-left"
	case "right":
		return "-webkit-right"
	case "center", "middle":
		return "-webkit-center"
	}
	return v
}

// PlainBorders reports whether a table with a border attribute has a
// bordercolor too: its borders and its cells' are then plain lines of that
// colour, not raised and sunken grey ones (observed in browsers).
func (n Node) PlainBorders() bool {
	v, ok := n.Get("border")
	if c, _ := n.Get("bordercolor"); !ok || c == "" {
		return false
	}
	w, ok := nonNegativeInteger(v)
	return !ok || w != "0"
}

// Table returns the table element a cell, row or row group belongs to.
func (n Node) Table() (Node, bool) {
	p := n.Parent()
	for i := 0; i < 4 && p.Valid(); i++ {
		if p.Is("table") {
			return p, true
		}
		p = p.Parent()
	}
	return Node{}, false
}

var (
	borderColors = [...]string{"border-top-color", "border-right-color", "border-bottom-color", "border-left-color"}
	borderStyles = [...]string{"border-top-style", "border-right-style", "border-bottom-style", "border-left-style"}
)

// tableBorderHints maps a table's border attribute to the four border widths:
// a non-negative integer in pixels, or 1px when the attribute is present and
// does not parse (HTML, "Rendering", tables). The border styles come from the
// user agent sheet.
func tableBorderHints(n Node, add func(prop, val string)) {
	v, ok := n.Get("border")
	if !ok {
		return
	}
	w := "1px"
	if digits, ok := nonNegativeInteger(v); ok {
		w = digits + "px"
	}
	for _, side := range [4]string{"top", "right", "bottom", "left"} {
		add("border-"+side+"-width", w)
	}
}

// nonNegativeInteger is the rules for parsing non-negative integers (HTML,
// "Common microsyntaxes"): leading white space, an optional plus sign, then
// ASCII digits; anything after the digits is ignored. It returns the digits
// without leading zeros.
func nonNegativeInteger(s string) (string, bool) {
	s = strings.TrimLeft(s, " \t\n\f\r")
	s = strings.TrimPrefix(s, "+")
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return "", false
	}
	d := strings.TrimLeft(s[:i], "0")
	if d == "" {
		d = "0"
	}
	return d, true
}

// dimensionValue is the "rules for parsing dimension values", reduced to the
// valid forms: a non-negative number, with or without a percent sign.
func dimensionValue(s string) string {
	s = strings.TrimLeft(s, " \t\n\f\r")
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return ""
	}
	if i < len(s) && s[i] == '.' {
		j := i + 1
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		i = j
	}
	num := strings.TrimRight(s[:i], ".")
	if i < len(s) && s[i] == '%' {
		return num + "%"
	}
	return num + "px"
}

// legacyFontSize implements "rules for parsing a legacy font size" and returns
// the keyword the resulting size maps to, or "".
func legacyFontSize(s string) string {
	s = strings.TrimLeft(s, " \t\n\f\r")
	if s == "" {
		return ""
	}
	sign := byte(0)
	if s[0] == '+' || s[0] == '-' {
		sign = s[0]
		s = s[1:]
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return ""
	}
	v, err := strconv.Atoi(s[:min(i, 9)])
	if err != nil {
		return ""
	}
	switch sign {
	case '+':
		v += 3
	case '-':
		v = 3 - v
	}
	v = max(1, min(7, v))
	return [...]string{"", "x-small", "small", "medium", "large", "x-large", "xx-large", "xxx-large"}[v]
}

// legacyColor implements "rules for parsing a legacy colour value": a named
// color stays a name, anything else becomes rgb() through the standard's
// lenient hex reading.
func legacyColor(s string) (string, bool) {
	s = strings.Trim(s, " \t\n\f\r")
	if s == "" {
		return "", false
	}
	l := asciiLowerString(s)
	if l == "transparent" || l == "currentcolor" {
		return "", false
	}
	if isNamedColor(l) {
		return l, true
	}
	if len(s) == 4 && s[0] == '#' && allHex(s[1:]) {
		return "rgb(" + strconv.Itoa(int(hexVal(s[1])*17)) + ", " + strconv.Itoa(int(hexVal(s[2])*17)) + ", " + strconv.Itoa(int(hexVal(s[3])*17)) + ")", true
	}
	// Replace code points above U+FFFF by "00", cut to 128 code points, drop
	// a leading "#", replace non-hex by "0".
	var b []byte
	for _, c := range s {
		if c > 0xFFFF {
			b = append(b, '0', '0')
		} else if c < 0x80 {
			b = append(b, byte(c))
		} else {
			b = append(b, '0')
		}
	}
	if len(b) > 128 {
		b = b[:128]
	}
	if b[0] == '#' {
		b = b[1:]
	}
	for i, c := range b {
		if !isHex(c) {
			b[i] = '0'
		}
	}
	for len(b) == 0 || len(b)%3 != 0 {
		b = append(b, '0')
	}
	n := len(b) / 3
	comp := [3][]byte{b[:n], b[n : 2*n], b[2*n:]}
	if n > 8 {
		for i := range comp {
			comp[i] = comp[i][n-8:]
		}
		n = 8
	}
	for n > 2 && comp[0][0] == '0' && comp[1][0] == '0' && comp[2][0] == '0' {
		for i := range comp {
			comp[i] = comp[i][1:]
		}
		n--
	}
	if n > 2 {
		for i := range comp {
			comp[i] = comp[i][:2]
		}
	}
	var v [3]int
	for i := range comp {
		for _, c := range comp[i] {
			v[i] = v[i]*16 + int(hexVal(c))
		}
	}
	return "rgb(" + strconv.Itoa(v[0]) + ", " + strconv.Itoa(v[1]) + ", " + strconv.Itoa(v[2]) + ")", true
}

func allHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHex(s[i]) {
			return false
		}
	}
	return true
}

func hexVal(c byte) byte { return unhex(c) }

// isNamedColor asks the property table whether the keyword is a color name.
func isNamedColor(l string) bool {
	for i := 0; i < len(l); i++ {
		if l[i] < 'a' || l[i] > 'z' {
			return false
		}
	}
	if l == "inherit" || l == "initial" || l == "unset" || l == "revert" || l == "currentcolor" {
		return false
	}
	t, err := css.Tokenize(l, nil)
	if err != nil {
		return false
	}
	d, ok := style.NewDeclaration("color", t, 0, len(t.Toks), false)
	if !ok || d == nil {
		return false
	}
	// System colors are accepted by "color" too; they are not legacy names.
	switch l {
	case "canvas", "canvastext", "linktext", "visitedtext", "activetext", "buttonface", "buttontext", "buttonborder",
		"field", "fieldtext", "highlight", "highlighttext", "selecteditem", "selecteditemtext", "mark", "marktext",
		"graytext", "accentcolor", "accentcolortext":
		return false
	}
	return true
}

// svgPresentation lists the SVG presentation attributes: each stands for the
// property of the same name (SVG 2, "Presentation attributes").
var svgPresentation = map[string]bool{
	"alignment-baseline": true, "baseline-shift": true, "clip": true, "clip-path": true, "clip-rule": true,
	"color": true, "color-interpolation": true, "color-interpolation-filters": true, "cursor": true,
	"direction": true, "display": true, "dominant-baseline": true, "fill": true, "fill-opacity": true,
	"fill-rule": true, "filter": true, "flood-color": true, "flood-opacity": true, "font-family": true,
	"font-size": true, "font-size-adjust": true, "font-stretch": true, "font-style": true, "font-variant": true,
	"font-weight": true, "image-rendering": true, "letter-spacing": true, "lighting-color": true,
	"marker-end": true, "marker-mid": true, "marker-start": true, "mask": true, "opacity": true,
	"overflow": true, "paint-order": true, "pointer-events": true, "shape-rendering": true, "stop-color": true,
	"stop-opacity": true, "stroke": true, "stroke-dasharray": true, "stroke-dashoffset": true,
	"stroke-linecap": true, "stroke-linejoin": true, "stroke-miterlimit": true, "stroke-opacity": true,
	"stroke-width": true, "text-anchor": true, "text-decoration": true, "text-overflow": true,
	"text-rendering": true, "transform": true, "unicode-bidi": true, "vector-effect": true, "visibility": true,
	"white-space": true, "word-spacing": true, "writing-mode": true,
}

// svgUnitless are the presentation attributes whose plain numbers are lengths
// in user units, which compute as px.
var svgUnitless = map[string]bool{
	"stroke-width": true, "stroke-dashoffset": true, "font-size": true, "letter-spacing": true,
	"word-spacing": true, "baseline-shift": true,
}

func svgHints(n Node, add func(prop, val string)) {
	d := n.doc
	r := n.rec()
	for i := int32(0); i < int32(r.nattr); i++ {
		at := &d.attrs[r.attr+i]
		if at.ns != NoNamespace {
			continue
		}
		name := d.atomString(at.name)
		if !svgPresentation[name] {
			continue
		}
		v := strings.TrimSpace(d.str(at.value))
		if v == "" {
			continue
		}
		if svgUnitless[name] {
			if _, err := strconv.ParseFloat(v, 64); err == nil {
				v += "px"
			}
		}
		add(name, v)
	}
}
