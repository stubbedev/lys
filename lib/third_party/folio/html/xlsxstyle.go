package html

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// xlsxIndexed is SpreadsheetML's default indexed palette (ECMA-376
// 18.8.27), 64 and 65 being the system's foreground and background.
var xlsxIndexed = [...]string{
	"#000000", "#ffffff", "#ff0000", "#00ff00", "#0000ff", "#ffff00", "#ff00ff", "#00ffff",
	"#000000", "#ffffff", "#ff0000", "#00ff00", "#0000ff", "#ffff00", "#ff00ff", "#00ffff",
	"#800000", "#008000", "#000080", "#808000", "#800080", "#008080", "#c0c0c0", "#808080",
	"#9999ff", "#993366", "#ffffcc", "#ccffff", "#660066", "#ff8080", "#0066cc", "#ccccff",
	"#000080", "#ff00ff", "#ffff00", "#00ffff", "#800080", "#800000", "#008080", "#0000ff",
	"#00ccff", "#ccffff", "#ccffcc", "#ffff99", "#99ccff", "#ff99cc", "#cc99ff", "#ffcc99",
	"#3366ff", "#33cccc", "#99cc00", "#ffcc00", "#ff9900", "#ff6600", "#666699", "#969696",
	"#003366", "#339966", "#003300", "#333300", "#993300", "#993366", "#333399", "#333333",
	"#000000", "#ffffff",
}

// xlsxThemeOrder names the theme colours SpreadsheetML numbers, light
// before dark as Excel counts them.
var xlsxThemeOrder = [...]string{"lt1", "dk1", "lt2", "dk2", "accent1", "accent2", "accent3", "accent4", "accent5", "accent6", "hlink", "folHlink"}

// The colours a cell's text, fill and gridlines take where the workbook
// names none.
const (
	xlsxGridColor   = "#d4d4d4"
	xlsxPatternFore = "#000000"
	xlsxPatternBack = "#ffffff"
	// xlsxIndentPx is the room one level of indent takes.
	xlsxIndentPx = 9
)

// palette is the colour index i of the workbook's palette: its own
// indexedColors, else the default one; "" past both.
func (c *xlsx) palette(i int) string {
	if i >= 0 && i < len(c.indexed) {
		return c.indexed[i]
	}
	if i >= 0 && i < len(xlsxIndexed) {
		return xlsxIndexed[i]
	}
	return ""
}

// color is the colour a CT_Color element gives, its tint applied: by
// ARGB, by theme or by palette index; "" for automatic and for none.
func (c *xlsx) color(n *xnode) string {
	if n == nil || n.at("auto") == "1" || n.at("auto") == "true" {
		return ""
	}
	var hex string
	switch {
	case n.at("rgb") != "":
		hex = argbColor(n.at("rgb"))
	case n.at("theme") != "":
		if i, err := strconv.Atoi(n.at("theme")); err == nil && i >= 0 && i < len(xlsxThemeOrder) {
			hex = c.theme.colors[xlsxThemeOrder[i]]
		}
	case n.at("indexed") != "":
		if i, err := strconv.Atoi(n.at("indexed")); err == nil {
			hex = c.palette(i)
		}
	}
	if hex == "" {
		return ""
	}
	if t, err := strconv.ParseFloat(n.at("tint"), 64); err == nil && t >= -1 && t <= 1 {
		hex = tinted(hex, t)
	}
	return hex
}

// argbColor is a colour a workbook writes as alpha and three components.
func argbColor(v string) string {
	if len(v) == 8 {
		v = v[2:]
	}
	return ooxmlColor(v)
}

// xlsxStyle is one entry of the cell style table: its number format,
// the CSS its font, borders and alignment come to, whether its font is
// one of its own rather than the workbook's first, which a table's
// style gives way to, and whether it aligns its text across the cell
// itself (rather than by the value's kind, as General does).
type xlsxStyle struct {
	format              numFormat
	font, border, align string
	ownFont, aligned    bool
	// fill is the cell's fill, and diag its diagonal border, nil for
	// none, which draws over the fill in a picture of the cell's size.
	fill xlsxFill
	diag *xlsxDiagonal
}

// background is the CSS of a w by h pixel cell's background: its fill,
// or the fill its conditional formats give it, else its table's, or,
// for a cell with diagonals, marks or a data bar, a picture of its own
// of its fill under them.
func (c *xlsx) background(st xlsxStyle, d xlsxDress, w, h int) string {
	cf, mark := d.cf, d.mark
	fill := st.fill
	switch {
	case cf.fill != "":
		fill = xlsxFill{css: "background-color:" + cf.fill, paint: cf.fill}
	case fill.css == "" && d.table.fill != "":
		fill = xlsxFill{css: "background-color:" + d.table.fill, paint: d.table.fill}
	}
	if st.diag == nil && mark.none() && cf.barColor == "" || w <= 0 || h <= 0 {
		return fill.css
	}
	name := "cell" + strconv.Itoa(len(c.pages)) + ".svg"
	c.pages[name] = []byte(cellPicture(fill, st.diag, mark, cf, w, h))
	return "background-image:url(" + name + ");background-size:100% 100%;background-repeat:no-repeat"
}

// xlsxNoteMarker is the side of the red triangle at a noted cell's top
// right corner, and xlsxNoteColor its colour.
const (
	xlsxNoteMarker = 6
	xlsxNoteColor  = "#c00000"
)

// readStyles reads the style table: the palette, the number formats,
// fonts, fills and borders, and each cell format made of them.
func (c *xlsx) readStyles() {
	root, err := c.o.part("xl/styles.xml")
	if err != nil {
		return
	}
	for _, rgb := range root.child("colors").child("indexedColors").all("rgbColor") {
		c.indexed = append(c.indexed, argbColor(rgb.at("rgb")))
	}
	codes := map[string]string{}
	for _, f := range root.child("numFmts").all("numFmt") {
		if code := f.at("formatCode"); len(code) <= xlsxMaxFormat {
			codes[f.at("numFmtId")] = code
		}
	}
	var fonts []string
	var fills []xlsxFill
	var borders []xlsxBorder
	for _, f := range root.child("fonts").all("font") {
		fonts = append(fonts, c.fontCSS(f))
	}
	for _, f := range root.child("fills").all("fill") {
		fills = append(fills, c.fill(f))
	}
	for _, b := range root.child("borders").all("border") {
		borders = append(borders, c.border(b))
	}
	c.readDXFs(root)
	c.readTableStyles(root)
	for _, xf := range root.child("cellXfs").all("xf") {
		code, ok := codes[xf.at("numFmtId")]
		if !ok {
			code = xlsxBuiltin(xf.at("numFmtId"))
		}
		st := xlsxStyle{format: parseNumFormat(code, c.palette)}
		border := pickOf(borders, xf.at("borderId"))
		if xf.at("applyFill") != "0" {
			st.fill = pickOf(fills, xf.at("fillId"))
		}
		st.diag = border.diag
		st.align, st.aligned = c.alignCSS(xf.child("alignment"))
		st.font, st.border = pickOf(fonts, xf.at("fontId")), border.css
		st.ownFont = xf.at("fontId") != "" && xf.at("fontId") != "0"
		c.styles = append(c.styles, st)
	}
}

// pickOf is the entry of list an index attribute at names, the zero
// value for one it does not.
func pickOf[T any](list []T, at string) T {
	if i, err := strconv.Atoi(at); err == nil && i >= 0 && i < len(list) {
		return list[i]
	}
	var zero T
	return zero
}

// joinCSS joins the declarations that are some.
func joinCSS(parts ...string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, ";")
}

// fontCSS is the CSS a font, or a rich text run's properties, come to.
func (c *xlsx) fontCSS(f *xnode) string {
	if f == nil {
		return ""
	}
	var css []string
	if f.on("b") {
		css = append(css, "font-weight:bold")
	}
	if f.on("i") {
		css = append(css, "font-style:italic")
	}
	var lines []string
	if u, ok := f.val("u"); ok && u != "none" {
		lines = append(lines, "underline")
	}
	if f.on("strike") {
		lines = append(lines, "line-through")
	}
	if len(lines) > 0 {
		css = append(css, "text-decoration:"+strings.Join(lines, " "))
	}
	if col := c.color(f.child("color")); col != "" {
		css = append(css, "color:"+col)
	}
	if v, ok := f.num("sz"); ok && v > 0 && v < 1000 {
		css = append(css, "font-size:"+px(round2(float64(float64(v*4)/3)))+"px")
	}
	name := f.child("name").at("val")
	if name == "" {
		name = f.child("rFont").at("val")
	}
	switch f.child("scheme").at("val") {
	case "major":
		name = c.theme.font("+mj-lt")
	case "minor":
		name = c.theme.font("+mn-lt")
	}
	if name != "" {
		css = append(css, "font-family:"+cssFamily(name))
	}
	switch f.child("vertAlign").at("val") {
	case "superscript":
		css = append(css, "vertical-align:super;font-size:smaller")
	case "subscript":
		css = append(css, "vertical-align:sub;font-size:smaller")
	}
	return strings.Join(css, ";")
}

// xlsxFill is what a fill comes to: the CSS that paints it behind a
// cell, and, for a cell that draws a picture of its own over it (a
// diagonal border), the SVG paint of it with the definitions that paint
// names.
type xlsxFill struct {
	css, defs, paint string
}

// fill is what a fill comes to: a solid colour, a pattern tiled in its
// two colours, or a gradient across the cell.
func (c *xlsx) fill(f *xnode) xlsxFill {
	if g := f.child("gradientFill"); g != nil {
		return c.gradient(g)
	}
	p := f.child("patternFill")
	kind := p.at("patternType")
	if p == nil || kind == "" || kind == "none" {
		return xlsxFill{}
	}
	fore, back := c.color(p.child("fgColor")), c.color(p.child("bgColor"))
	if kind == "solid" {
		if fore == "" {
			fore = back
		}
		if fore == "" {
			return xlsxFill{}
		}
		return xlsxFill{css: "background-color:" + fore, paint: fore}
	}
	if fore == "" {
		fore = xlsxPatternFore
	}
	if back == "" {
		back = xlsxPatternBack
	}
	bits, ok := xlsxPatterns[kind]
	if !ok {
		return xlsxFill{css: "background-color:" + back, paint: back}
	}
	var tile strings.Builder
	tile.WriteString(`<rect width="4" height="4" fill="` + back + `"/>`)
	for y := range 4 {
		for x := range 4 {
			if bits(x, y) {
				tile.WriteString(`<rect x="` + strconv.Itoa(x) + `" y="` + strconv.Itoa(y) + `" width="1" height="1" fill="` + fore + `"/>`)
			}
		}
	}
	name := "pattern-" + kind + "-" + strings.TrimPrefix(fore, "#") + "-" + strings.TrimPrefix(back, "#") + ".svg"
	if _, done := c.pages[name]; !done {
		c.pages[name] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="4" height="4" viewBox="0 0 4 4">` + tile.String() + "</svg>")
	}
	return xlsxFill{
		css:   "background-color:" + back + ";background-image:url(" + name + ");background-size:4px 4px;background-repeat:repeat",
		defs:  `<pattern id="f" width="4" height="4" patternUnits="userSpaceOnUse">` + tile.String() + "</pattern>",
		paint: "url(#f)",
	}
}

// xlsxPatterns draw the pattern fills on a four pixel tile: whether the
// pixel at x, y takes the pattern's colour.
var xlsxPatterns = map[string]func(x, y int) bool{
	"darkGray":        func(x, y int) bool { return !(x%2 == 1 && y%2 == 0) },
	"mediumGray":      func(x, y int) bool { return (x+y)%2 == 0 },
	"lightGray":       func(x, y int) bool { return x%2 == 0 && y%2 == 0 },
	"gray125":         func(x, y int) bool { return x%4 == 0 && y%2 == 0 },
	"gray0625":        func(x, y int) bool { return x == 0 && y == 0 },
	"darkHorizontal":  func(_, y int) bool { return y < 2 },
	"lightHorizontal": func(_, y int) bool { return y == 0 },
	"darkVertical":    func(x, _ int) bool { return x < 2 },
	"lightVertical":   func(x, _ int) bool { return x == 0 },
	"darkDown":        func(x, y int) bool { return (x-y+4)%4 < 2 },
	"lightDown":       func(x, y int) bool { return (x-y+4)%4 == 0 },
	"darkUp":          func(x, y int) bool { return (x+y)%4 < 2 },
	"lightUp":         func(x, y int) bool { return (x+y)%4 == 0 },
	"darkGrid":        func(x, y int) bool { return x < 2 || y < 2 },
	"lightGrid":       func(x, y int) bool { return x == 0 || y == 0 },
	"darkTrellis":     func(x, y int) bool { return (x+y)%2 == 0 || x%2 == 0 && y%2 == 0 },
	"lightTrellis":    func(x, y int) bool { return (x+y)%4 == 0 || (x-y+4)%4 == 0 },
}

// gradient is a gradient fill drawn as a picture stretched over the
// cell: linear at its degree, or out from the box it names.
func (c *xlsx) gradient(g *xnode) xlsxFill {
	var stops strings.Builder
	for _, s := range g.all("stop") {
		col := c.color(s.child("color"))
		pos, err := strconv.ParseFloat(s.at("position"), 64)
		if col == "" || err != nil {
			continue
		}
		stops.WriteString(`<stop offset="` + px(round2(pos)) + `" stop-color="` + col + `"/>`)
	}
	if stops.Len() == 0 {
		return xlsxFill{}
	}
	var grad string
	if g.at("type") == "path" {
		at := func(name string) float64 {
			v, _ := strconv.ParseFloat(g.at(name), 64)
			return v
		}
		cx, cy := float64((at("left")+at("right"))/2), float64((at("top")+at("bottom"))/2)
		grad = `<radialGradient id="f" cx="` + px(round2(cx)) + `" cy="` + px(round2(cy)) + `" r="1">` + stops.String() + `</radialGradient>`
	} else {
		deg, _ := strconv.ParseFloat(g.at("degree"), 64)
		x1, y1, x2, y2 := xlsxDirection(deg)
		grad = `<linearGradient id="f" x1="` + px(round2(x1)) + `" y1="` + px(round2(y1)) + `" x2="` + px(round2(x2)) + `" y2="` + px(round2(y2)) + `">` + stops.String() + `</linearGradient>`
	}
	name := "gradient" + strconv.Itoa(len(c.pages)) + ".svg"
	c.pages[name] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 1 1" preserveAspectRatio="none"><defs>` +
		grad + `</defs><rect width="1" height="1" fill="url(#f)"/></svg>`)
	return xlsxFill{
		css:   "background-image:url(" + name + ");background-size:100% 100%;background-repeat:no-repeat",
		defs:  grad,
		paint: "url(#f)",
	}
}

// xlsxDirection is the line a linear gradient of degree runs along
// across a unit square, corner to corner on the diagonals: 0 runs left
// to right, 90 top to bottom.
func xlsxDirection(deg float64) (x1, y1, x2, y2 float64) {
	rad := float64(float64(deg*math.Pi) / 180)
	c, s := gomath.Cos(rad), gomath.Sin(rad)
	m := math.Max(math.Abs(c), math.Abs(s))
	c, s = c/m, s/m
	return float64((1 - c) / 2), float64((1 - s) / 2), float64((1 + c) / 2), float64((1 + s) / 2)
}

// The CSS each border style of a cell comes to.
var xlsxBorderStyles = map[string]string{
	"thin": "1px solid", "medium": "2px solid", "thick": "3px solid", "double": "3px double",
	"hair": "1px dotted", "dotted": "1px dotted", "dashed": "1px dashed", "dashDot": "1px dashed",
	"dashDotDot": "1px dashed", "mediumDashed": "2px dashed", "mediumDashDot": "2px dashed",
	"mediumDashDotDot": "2px dashed", "slantDashDot": "2px dashed",
}

// xlsxBorder is what a border comes to: the CSS of its four sides and
// its diagonals, nil for none.
type xlsxBorder struct {
	css  string
	diag *xlsxDiagonal
}

// xlsxDiagonal is a cell's diagonal border: which of its two diagonals
// it draws, how wide, dashed how, and in what colour.
type xlsxDiagonal struct {
	up, down bool
	width    int
	dash     string
	color    string
}

// border is what a border comes to; a side without a style keeps the
// sheet's gridline.
func (c *xlsx) border(b *xnode) xlsxBorder {
	var css []string
	for _, side := range [...][2]string{{"left", "start"}, {"right", "end"}, {"top", ""}, {"bottom", ""}} {
		n := b.child(side[0])
		if n == nil && side[1] != "" {
			n = b.child(side[1])
		}
		style, ok := xlsxBorderStyles[n.at("style")]
		if !ok {
			continue
		}
		col := c.color(n.child("color"))
		if col == "" {
			col = "#000000"
		}
		css = append(css, "border-"+side[0]+":"+style+" "+col)
	}
	out := xlsxBorder{css: strings.Join(css, ";")}
	on := func(name string) bool { return b.at(name) == "1" || b.at(name) == "true" }
	d := b.child("diagonal")
	if style, ok := xlsxBorderStyles[d.at("style")]; ok && (on("diagonalUp") || on("diagonalDown")) {
		width, dash, _ := strings.Cut(style, "px ")
		w, _ := strconv.Atoi(width)
		col := c.color(d.child("color"))
		if col == "" {
			col = "#000000"
		}
		out.diag = &xlsxDiagonal{up: on("diagonalUp"), down: on("diagonalDown"), width: w, dash: dash, color: col}
	}
	return out
}

// cellPicture is a w by h pixel cell's background as an SVG drawing:
// its fill, a data bar's, its sparkline, its diagonals over them, a
// drop-down button at its right, and a note's marker in its top right
// corner, each if it has one.
func cellPicture(f xlsxFill, d *xlsxDiagonal, mark xlsxMark, cf xlsxCF, w, h int) string {
	var b strings.Builder
	sw, sh := strconv.Itoa(w), strconv.Itoa(h)
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + sw + `" height="` + sh + `" viewBox="0 0 ` + sw + " " + sh + `">`)
	if f.defs != "" {
		b.WriteString("<defs>" + f.defs + "</defs>")
	}
	if f.paint != "" {
		b.WriteString(`<rect width="` + sw + `" height="` + sh + `" fill="` + f.paint + `"/>`)
	}
	if cf.barColor != "" && w > 2 && h > 4 {
		bw := strconv.Itoa(max(1, int(float64(cf.bar*float64(w-2)))))
		b.WriteString(`<defs><linearGradient id="bar"><stop offset="0" stop-color="` + cf.barColor + `"/><stop offset="1" stop-color="` +
			blend(cf.barColor, "#ffffff", 0.15) + `"/></linearGradient></defs>`)
		b.WriteString(`<rect x="1" y="2" width="` + bw + `" height="` + strconv.Itoa(h-4) + `" fill="url(#bar)" stroke="` + cf.barColor + `" stroke-width="0.5"/>`)
	}
	if mark.spark != nil {
		mark.spark.draw(&b, w, h)
	}
	if d != nil {
		stroke := `" stroke="` + d.color + `" stroke-width="` + strconv.Itoa(d.width) + `"`
		switch d.dash {
		case "dashed":
			stroke += ` stroke-dasharray="` + strconv.Itoa(3*d.width) + `"`
		case "dotted":
			stroke += ` stroke-dasharray="` + strconv.Itoa(d.width) + `"`
		}
		if d.down {
			b.WriteString(`<line x1="0" y1="0" x2="` + sw + `" y2="` + sh + stroke + "/>")
		}
		if d.up {
			b.WriteString(`<line x1="0" y1="` + sh + `" x2="` + sw + `" y2="0` + stroke + "/>")
		}
	}
	if mark.dropDown {
		drawDropDown(&b, w, h)
	}
	if mark.note {
		m := min(xlsxNoteMarker, w, h)
		b.WriteString(`<path d="M` + strconv.Itoa(w-m) + ` 0H` + sw + `V` + strconv.Itoa(m) + `Z" fill="` + xlsxNoteColor + `"/>`)
	}
	b.WriteString("</svg>")
	return b.String()
}

// alignCSS is the CSS a cell format's alignment comes to, and whether
// it sets the horizontal alignment itself.
func (c *xlsx) alignCSS(a *xnode) (string, bool) {
	if a == nil {
		return "", false
	}
	var css []string
	aligned := true
	indent, _ := strconv.Atoi(a.at("indent"))
	indent = max(0, min(indent, 250))
	switch a.at("horizontal") {
	case "center", "centerContinuous":
		css = append(css, "text-align:center")
	case "right":
		css = append(css, "text-align:right")
		if indent > 0 {
			css = append(css, "padding-right:"+strconv.Itoa(indent*xlsxIndentPx+4)+"px")
		}
	case "left", "fill":
		css = append(css, "text-align:left")
		if indent > 0 {
			css = append(css, "padding-left:"+strconv.Itoa(indent*xlsxIndentPx+4)+"px")
		}
	case "justify", "distributed":
		css = append(css, "text-align:justify")
	default:
		aligned = false
	}
	switch a.at("vertical") {
	case "top":
		css = append(css, "vertical-align:top")
	case "center", "justify", "distributed":
		css = append(css, "vertical-align:middle")
	}
	if a.at("wrapText") == "1" || a.at("wrapText") == "true" {
		css = append(css, "white-space:pre-wrap")
	}
	switch rot, _ := strconv.Atoi(a.at("textRotation")); {
	case rot == 255:
		css = append(css, "writing-mode:vertical-rl;text-orientation:upright")
	case rot >= 45 && rot <= 180:
		css = append(css, "writing-mode:vertical-rl;text-orientation:sideways")
	}
	return strings.Join(css, ";"), aligned
}

// runsHTML is a rich text's runs as markup, each run's properties as
// the CSS of a span; a plain text is its escaped text.
func (c *xlsx) runsHTML(si *xnode) string {
	if t := si.child("t"); t != nil && len(si.all("r")) == 0 {
		return esc(t.text)
	}
	var b strings.Builder
	for _, r := range si.all("r") {
		t := r.child("t")
		if t == nil {
			continue
		}
		if css := c.fontCSS(r.child("rPr")); css != "" {
			b.WriteString(`<span style="` + esc(css) + `">` + esc(t.text) + "</span>")
		} else {
			b.WriteString(esc(t.text))
		}
	}
	return b.String()
}
