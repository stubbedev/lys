package html

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// A slide's text takes its properties from a cascade, most specific
// first: the paragraph's and run's own, the shape's list style, its
// placeholder's on the layout and the master, the master's text styles
// for the kind of placeholder (title, body, other), and the
// presentation's default text style. Body properties cascade from the
// shape through its placeholders.

// pptxCascade is what a shape's text inherits: its frame from its
// placeholders, its body properties, and, for each level, the
// paragraph properties (lvlNpPr) from the most specific to the least.
type pptxCascade struct {
	frame  pptxFrame
	bodies []*xnode
	levels [9][]*xnode
}

// with is the cascade with a shape's own text body put in front: its
// body properties and its list style.
func (k pptxCascade) with(body *xnode) pptxCascade {
	out := pptxCascade{frame: k.frame, bodies: append([]*xnode{body.child("bodyPr")}, k.bodies...)}
	lst := body.child("lstStyle")
	for i := range out.levels {
		out.levels[i] = append([]*xnode{lst.child("lvl" + strconv.Itoa(i+1) + "pPr")}, k.levels[i]...)
	}
	return out
}

// below appends a list style (a lstStyle, a txStyles style or the
// default text style) as the least specific of the cascade's levels.
func (k *pptxCascade) below(lst *xnode) {
	for i := range k.levels {
		if n := lst.child("lvl" + strconv.Itoa(i+1) + "pPr"); n != nil {
			k.levels[i] = append(k.levels[i], n)
		}
	}
}

// bodyAt is the first body property attribute the cascade sets.
func (k pptxCascade) bodyAt(name string) string {
	for _, b := range k.bodies {
		if v := b.at(name); v != "" {
			return v
		}
	}
	return ""
}

// bodyChild is the first body property element the cascade holds.
func (k pptxCascade) bodyChild(name string) *xnode {
	for _, b := range k.bodies {
		if n := b.child(name); n != nil {
			return n
		}
	}
	return nil
}

// cascade is what a shape of placeholder kind and index on the slide
// at part inherits: from its layout's and master's placeholder of that
// kind, the master's text style for the kind, and the presentation's
// default text style.
func (c *pptx) cascade(part, kind, idx string) pptxCascade {
	var k pptxCascade
	master := ""
	if kind != "" {
		for i, at := 0, part; i < 2; i++ {
			at = c.parentOf(at)
			if at == "" {
				break
			}
			master = at
			m := c.layout(at)
			sp, ok := m[kind+"/"+idx]
			if !ok {
				sp, ok = m[kind+"/"]
			}
			if !ok && kind == "ctrTitle" {
				sp, ok = m["title/"]
			}
			if !ok {
				continue
			}
			if !k.frame.ok {
				k.frame = frameOf(sp)
			}
			k.bodies = append(k.bodies, sp.child("txBody").child("bodyPr"))
			k.below(sp.child("txBody").child("lstStyle"))
		}
	} else if l := c.parentOf(part); l != "" {
		master = c.parentOf(l)
	}
	if root, err := c.o.part(master); err == nil {
		styles := root.child("txStyles")
		switch kind {
		case "title", "ctrTitle":
			k.below(styles.child("titleStyle"))
		case "body", "subTitle", "obj", "":
			if kind == "" {
				k.below(styles.child("otherStyle"))
			} else {
				k.below(styles.child("bodyStyle"))
			}
		default:
			k.below(styles.child("otherStyle"))
		}
	}
	k.below(c.defaultText)
	return k
}

// layout reads the placeholder shapes of one layout or master, by kind
// and index.
func (c *pptx) layout(part string) map[string]*xnode {
	if v, ok := c.place[part]; ok {
		return v
	}
	m := map[string]*xnode{}
	if root, err := c.o.part(part); err == nil {
		if tree := shapeTree(root); tree != nil {
			for _, sp := range tree.all("sp") {
				if kind, idx := placeholder(sp); kind != "" {
					m[kind+"/"+idx] = sp
					if _, ok := m[kind+"/"]; !ok {
						m[kind+"/"] = sp
					}
				}
			}
		}
	}
	c.place[part] = m
	return m
}

// pptxLevel is a paragraph's properties: its own pPr, then the
// cascade's at its level.
type pptxLevel []*xnode

func (l pptxLevel) at(name string) string {
	for _, n := range l {
		if v := n.at(name); v != "" {
			return v
		}
	}
	return ""
}

func (l pptxLevel) child(name string) *xnode {
	for _, n := range l {
		if k := n.child(name); k != nil {
			return k
		}
	}
	return nil
}

// bullet is the first bullet choice (buNone, buChar, buAutoNum,
// buBlip) the level sets.
func (l pptxLevel) bullet() *xnode {
	for _, n := range l {
		for _, k := range n.children() {
			switch k.name {
			case "buNone", "buChar", "buAutoNum", "buBlip":
				return k
			}
		}
	}
	return nil
}

// runProps are a run's properties: its own rPr, then the default run
// properties of its paragraph and of the cascade.
func (l pptxLevel) runProps(rPr *xnode) pptxLevel {
	out := pptxLevel{rPr}
	for _, n := range l {
		if d := n.child("defRPr"); d != nil {
			out = append(out, d)
		}
	}
	return out
}

// pptxText writes the paragraphs of a text body, counting autonumbered
// paragraphs by level as it goes.
type pptxText struct {
	c      *pptx
	part   string
	k      pptxCascade
	scale  float64
	spcRed float64
	counts [9]int
	kinds  [9]string
	font   string
}

// newText is the writer of a text body under cascade k, on the slide at
// part, its text scaled as its autofit says.
func (c *pptx) newText(part string, k pptxCascade) *pptxText {
	t := &pptxText{c: c, part: part, k: k, scale: 1}
	if fit := k.bodyChild("normAutofit"); fit != nil {
		if v, err := strconv.ParseFloat(fit.at("fontScale"), 64); err == nil && v > 0 {
			t.scale = float64(v / 100000)
		}
		if v, err := strconv.ParseFloat(fit.at("lnSpcReduction"), 64); err == nil && v > 0 {
			t.spcRed = float64(v / 100000)
		}
	}
	return t
}

// para writes paragraph p.
func (t *pptxText) para(b *strings.Builder, p *xnode) {
	pPr := p.child("pPr")
	lvl, _ := strconv.Atoi(pPr.at("lvl"))
	lvl = max(0, min(lvl, 8))
	l := append(pptxLevel{pPr}, t.k.levels[lvl]...)
	var style []string
	switch l.at("algn") {
	case "ctr":
		style = append(style, "text-align:center")
	case "r":
		style = append(style, "text-align:right")
	case "just", "dist":
		style = append(style, "text-align:justify")
	}
	marL, _ := strconv.ParseFloat(l.at("marL"), 64)
	indent, _ := strconv.ParseFloat(l.at("indent"), 64)
	marL, indent = float64(marL/emuPerPixel), float64(indent/emuPerPixel)
	if marL != 0 {
		style = append(style, "margin-left:"+px(round2(marL))+"px")
	}
	size := t.size(l.runProps(firstRunProps(p)))
	if lh := t.spacing(l.child("lnSpc"), size); lh != "" {
		style = append(style, "line-height:"+lh)
	}
	if v := t.spacing(l.child("spcBef"), size); v != "" {
		style = append(style, "margin-top:"+v)
	}
	if v := t.spacing(l.child("spcAft"), size); v != "" {
		style = append(style, "margin-bottom:"+v)
	}
	var body strings.Builder
	empty := true
	for _, r := range p.kids {
		switch r.name {
		case "r", "fld":
			if s := t.run(r, l); s != "" {
				body.WriteString(s)
				empty = false
			}
		case "br":
			body.WriteString("<br/>")
		case "m":
			if s := t.math(r, l); s != "" {
				body.WriteString(s)
				empty = false
			}
		}
	}
	bullet := ""
	if !empty {
		bullet = t.bullet(l, lvl, size)
	} else {
		t.counts[lvl] = 0
	}
	if bullet != "" && indent < 0 {
		style = append(style, "text-indent:"+px(round2(indent))+"px")
		bullet = `<span style="display:inline-block;width:` + px(round2(-indent)) + `px">` + bullet + "</span>"
	} else if bullet != "" {
		bullet += " "
	} else if indent != 0 {
		style = append(style, "text-indent:"+px(round2(indent))+"px")
	}
	b.WriteString("<p")
	if len(style) > 0 {
		b.WriteString(` style="` + esc(strings.Join(style, ";")) + `"`)
	}
	b.WriteString(">" + bullet)
	if empty {
		b.WriteString(`<span style="font-size:` + px(round2(size)) + `px">&#160;</span>`)
	}
	b.WriteString(body.String() + "</p>")
}

// firstRunProps are the properties of a paragraph's first run, which
// size its bullet and its empty line.
func firstRunProps(p *xnode) *xnode {
	for _, k := range p.kids {
		if k.name == "r" || k.name == "fld" {
			return k.child("rPr")
		}
	}
	return p.child("endParaRPr")
}

// size is the font size in pixels the run properties rp give, scaled by
// the body's autofit; 18 points where none says.
func (t *pptxText) size(rp pptxLevel) float64 {
	sz := 1800.0
	if v, err := strconv.ParseFloat(rp.at("sz"), 64); err == nil && v > 0 {
		sz = v
	}
	return float64(float64(sz/pptxPoint) * t.scale)
}

// spacing is a line or paragraph spacing (spcPct of the font size, or
// spcPts) as CSS, for text of size pixels; "" for none.
func (t *pptxText) spacing(n *xnode, size float64) string {
	if pts := n.child("spcPts"); pts != nil {
		if v, err := strconv.ParseFloat(pts.at("val"), 64); err == nil {
			return px(round2(float64(v/pptxPoint))) + "px"
		}
	}
	if pct := n.child("spcPct"); pct != nil {
		if v, err := strconv.ParseFloat(pct.at("val"), 64); err == nil {
			f := float64(v/100000) - t.spcRed
			if n.name == "lnSpc" {
				return px(round2(float64(float64(f*1.2)*size))) + "px"
			}
			return px(round2(float64(f*size))) + "px"
		}
	}
	return ""
}

// bullet is the markup of a paragraph's bullet, "" for none: its
// character in its font, colour and size, or its number in its scheme,
// counted from the paragraphs of its level before it.
func (t *pptxText) bullet(l pptxLevel, lvl int, size float64) string {
	bu := l.bullet()
	if bu == nil || bu.name == "buNone" {
		t.counts[lvl] = 0
		return ""
	}
	var css []string
	if col, _ := t.c.th.drawingColor(l.child("buClr")); col != "" {
		css = append(css, "color:"+col)
	}
	if pct, err := strconv.ParseFloat(l.child("buSzPct").at("val"), 64); err == nil && pct > 0 {
		css = append(css, "font-size:"+px(round2(float64(float64(size*pct)/100000)))+"px")
	}
	var mark string
	switch bu.name {
	case "buChar":
		mark = bu.at("char")
		if f := l.child("buFont").at("typeface"); f != "" {
			if sym := symbolChar(f, mark); sym != mark || symbolFont(f) {
				mark = sym
			} else {
				css = append(css, "font-family:"+t.c.th.family(f))
			}
		}
	case "buAutoNum":
		kind := bu.at("type")
		if t.kinds[lvl] != kind {
			t.kinds[lvl], t.counts[lvl] = kind, 0
		}
		start, err := strconv.Atoi(bu.at("startAt"))
		if err != nil || start < 1 {
			start = 1
		}
		t.counts[lvl]++
		for i := lvl + 1; i < len(t.counts); i++ {
			t.counts[i] = 0
		}
		mark = autoNumber(kind, start+t.counts[lvl]-1)
	default:
		mark = "•"
	}
	if mark == "" {
		return ""
	}
	if shape, ok := bulletShapes[mark]; ok {
		col, _ := t.c.th.drawingColor(l.child("buClr"))
		if col == "" {
			col, _ = t.c.th.drawingColor(l.runProps(nil).child("solidFill"))
		}
		if col == "" {
			col = "#000000"
		}
		side := float64(size * 0.45)
		if pct, err := strconv.ParseFloat(l.child("buSzPct").at("val"), 64); err == nil && pct > 0 {
			side = float64(float64(side*pct) / 100000)
		}
		return `<svg xmlns="http://www.w3.org/2000/svg" width="` + f2(side) + `" height="` + f2(side) + `" viewBox="0 0 10 10">` +
			strings.ReplaceAll(shape, `"C"`, `"`+col+`"`) + "</svg>"
	}
	if len(css) == 0 {
		return esc(mark)
	}
	return `<span style="` + esc(strings.Join(css, ";")) + `">` + esc(mark) + "</span>"
}

// bulletShapes draw the bullets symbol fonts give as pictures, which a
// machine without a face holding their characters still shows.
var bulletShapes = map[string]string{
	"■": `<rect width="10" height="10" fill="C"/>`,
	"●": `<circle cx="5" cy="5" r="5" fill="C"/>`,
	"❖": `<path d="M5 0L10 5L5 10L0 5Z" fill="C"/>`,
	"❑": `<rect x="0.5" y="0.5" width="8" height="8" fill="none" stroke="C"/><path d="M9 2V9.5H2" fill="none" stroke="C" stroke-width="1.5"/>`,
	"➢": `<path d="M0 0L10 5L0 10L3 5Z" fill="C"/>`,
	"✓": `<path d="M1 5L4 8L9 1" fill="none" stroke="C" stroke-width="2"/>`,
}

// symbolFont reports a font whose characters are pictures at codes of
// its own, which no other font draws: their bullets are drawn as the
// Unicode characters they look like, in the paragraph's font.
func symbolFont(font string) bool {
	switch strings.ToLower(font) {
	case "wingdings", "wingdings 2", "wingdings 3", "symbol", "webdings":
		return true
	}
	return false
}

// symbolChar is the character a bullet in a symbol font draws, as the
// Unicode character it looks like: Wingdings' and Symbol's private
// codes for the bullets Office's templates use.
func symbolChar(font, ch string) string {
	switch strings.ToLower(font) {
	case "wingdings":
		switch ch {
		case "§":
			return "■"
		case "Ø":
			return "➢"
		case "ü":
			return "✓"
		case "q":
			return "❑"
		case "v":
			return "❖"
		case "l":
			return "●"
		case "n":
			return "■"
		}
	case "symbol":
		switch ch {
		case "·", "":
			return "•"
		}
	}
	return ch
}

// autoNumber writes n in a bullet numbering scheme (ECMA-376
// ST_TextAutonumberScheme).
func autoNumber(kind string, n int) string {
	var num string
	switch {
	case strings.HasPrefix(kind, "alphaLc"):
		num = strings.ToLower(alphaNumber(n))
	case strings.HasPrefix(kind, "alphaUc"):
		num = alphaNumber(n)
	case strings.HasPrefix(kind, "romanLc"):
		num = strings.ToLower(romanNumber(n))
	case strings.HasPrefix(kind, "romanUc"):
		num = romanNumber(n)
	case strings.HasPrefix(kind, "circleNumDbPlain"):
		if n >= 1 && n <= 20 {
			return string(rune(0x2460 + n - 1))
		}
		num = strconv.Itoa(n)
	default:
		num = strconv.Itoa(n)
	}
	switch {
	case strings.HasSuffix(kind, "ParenBoth"):
		return "(" + num + ")"
	case strings.HasSuffix(kind, "ParenR"):
		return num + ")"
	case strings.HasSuffix(kind, "Period"):
		return num + "."
	case strings.HasSuffix(kind, "Minus"):
		return num + "-"
	}
	return num
}

// alphaNumber is n as A, B, ... Z, AA, AB, ...
func alphaNumber(n int) string {
	var b []byte
	for n = max(n, 1); n > 0; n = (n - 1) / 26 {
		b = append([]byte{byte('A' + (n-1)%26)}, b...)
	}
	return string(b)
}

// romanNumber is n in Roman numerals, n itself past 3999.
func romanNumber(n int) string {
	if n < 1 || n > 3999 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, p := range []struct {
		v int
		s string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for ; n >= p.v; n -= p.v {
			b.WriteString(p.s)
		}
	}
	return b.String()
}

// run writes a text run or field of a paragraph at level l, a link
// where its properties carry one.
func (t *pptxText) run(r *xnode, l pptxLevel) string {
	text := r.child("t").content()
	if text == "" {
		return ""
	}
	style := t.runStyle(l.runProps(r.child("rPr")))
	href := t.c.link(t.part, r.child("rPr").child("hlinkClick"))
	if href != "" {
		if col := t.c.th.scheme("hlink"); col != "" {
			style = append(style, "color:"+col)
		}
		style = append(style, "text-decoration:underline")
	}
	out := `<span style="` + esc(strings.Join(style, ";")) + `">` + esc(text) + "</span>"
	if href != "" {
		out = `<a href="` + esc(href) + `">` + out + "</a>"
	}
	return out
}

// math writes the equation (a14:m) a paragraph of level l holds: its
// display equations and zones, each math run in its DrawingML run
// properties.
func (t *pptxText) math(m *xnode, l pptxLevel) string {
	w := omml{runStyle: func(rPr *xnode) string { return strings.Join(t.runStyle(l.runProps(rPr)), ";") }}
	var b strings.Builder
	for _, k := range m.kids {
		switch k.name {
		case "oMathPara":
			b.WriteString(w.para(k))
		case "oMath":
			b.WriteString(w.zone(k))
		}
	}
	return b.String()
}

// runStyle is the CSS of a run of run properties rp: its size, weight,
// slant, lines, colour, typeface, baseline and capitals.
func (t *pptxText) runStyle(rp pptxLevel) []string {
	var style []string
	style = append(style, "font-size:"+px(round2(t.size(rp)))+"px")
	if rp.at("b") == "1" {
		style = append(style, "font-weight:bold")
	} else if rp.at("b") == "0" {
		style = append(style, "font-weight:normal")
	}
	if rp.at("i") == "1" {
		style = append(style, "font-style:italic")
	}
	var lines []string
	if u := rp.at("u"); u != "" && u != "none" {
		lines = append(lines, "underline")
	}
	if s := rp.at("strike"); s != "" && s != "noStrike" {
		lines = append(lines, "line-through")
	}
	if len(lines) > 0 {
		style = append(style, "text-decoration:"+strings.Join(lines, " "))
	}
	if col, _ := t.c.th.drawingColor(rp.child("solidFill")); col != "" {
		style = append(style, "color:"+col)
	}
	if sh := t.c.th.runShadow(rp); sh.color != "" {
		style = append(style, textShadowCSS(sh))
	}
	if f := rp.child("latin").at("typeface"); f != "" {
		style = append(style, "font-family:"+t.c.th.family(f))
	}
	if v, err := strconv.ParseFloat(rp.at("baseline"), 64); err == nil && v != 0 {
		if v > 0 {
			style = append(style, "vertical-align:super")
		} else {
			style = append(style, "vertical-align:sub")
		}
	}
	if rp.at("cap") == "all" {
		style = append(style, "text-transform:uppercase")
	}
	return style
}

// link is where a click (hlinkClick) on the slide at part leads: out of
// the presentation, to a slide of it, or to the first, last, next or
// previous slide; "" for none.
func (c *pptx) link(part string, h *xnode) string {
	if h == nil {
		return ""
	}
	id, action := h.rel("id"), h.at("action")
	switch {
	case strings.HasPrefix(action, "ppaction://hlinksldjump"):
		return c.slidePage(c.o.target(part, id))
	case strings.HasPrefix(action, "ppaction://hlinkshowjump"):
		at := slicesIndex(c.slides, part)
		_, jump, _ := strings.Cut(action, "jump=")
		switch jump {
		case "firstslide":
			at = 0
		case "lastslide":
			at = len(c.slides) - 1
		case "nextslide":
			at++
		case "previousslide":
			at--
		}
		if at >= 0 && at < len(c.slides) {
			return slideName(at)
		}
		return ""
	case action != "":
		return ""
	}
	return c.o.external(part, id)
}

// slidePage is the page the slide at part becomes, "" for one the
// presentation does not show.
func (c *pptx) slidePage(part string) string {
	if i := slicesIndex(c.slides, part); i >= 0 {
		return slideName(i)
	}
	return ""
}

func slicesIndex(list []string, v string) int {
	for i, s := range list {
		if s == v {
			return i
		}
	}
	return -1
}

// textBox writes a shape's text in its frame f: inset, anchored and
// turned as its body properties say, its colour by default the
// style's font colour, a link where the shape carries one.
func (c *pptx) textBox(b *strings.Builder, part string, sp *xnode, k pptxCascade, f pptxFrame) {
	body := sp.child("txBody")
	t := c.newText(part, k)
	var text strings.Builder
	for _, p := range body.all("p") {
		t.para(&text, p)
	}
	if strings.TrimSpace(stripTags(text.String())) == "" {
		return
	}
	cell := textCell(k.bodyAt, f.w, f.h)
	if col, _ := c.th.drawingColor(sp.child("style").child("fontRef")); col != "" {
		cell = append(cell, "color:"+col)
	}
	inner := text.String()
	if href := c.link(part, sp.child("nvSpPr").child("cNvPr").child("hlinkClick")); href != "" {
		inner = `<a class="shape-link" href="` + esc(href) + `">` + inner + "</a>"
	}
	fmt.Fprintf(b, `<div class="shape" style="left:%spx;top:%spx;width:%spx;height:%spx"><table class="text"><tr><td style="%s">%s</td></tr></table></div>`,
		px(round2(f.x)), px(round2(f.y)), px(round2(f.w)), px(round2(f.h)), esc(strings.Join(cell, ";")), inner)
}

// textCell is the style of the table cell a w by h shape's text is laid
// out in, by its body properties, which at reads: inset, anchored and
// turned as they say, wrapped unless they say not to.
func textCell(at func(string) string, w, h float64) []string {
	inset := func(name string, def float64) float64 {
		if v, err := strconv.ParseFloat(at(name), 64); err == nil {
			return float64(v / emuPerPixel)
		}
		return float64(def / emuPerPixel)
	}
	l, tp, r, bt := inset("lIns", 91440), inset("tIns", 45720), inset("rIns", 91440), inset("bIns", 45720)
	valign := "top"
	switch at("anchor") {
	case "ctr":
		valign = "middle"
	case "b":
		valign = "bottom"
	}
	cell := []string{fmt.Sprintf("vertical-align:%s;padding:%spx %spx %spx %spx;height:%spx;width:%spx", valign,
		px(round2(tp)), px(round2(r)), px(round2(bt)), px(round2(l)), px(round2(math.Max(h-tp-bt, 0))), px(round2(math.Max(w-l-r, 0))))}
	switch at("vert") {
	case "vert", "eaVert", "wordArtVert":
		cell = append(cell, "writing-mode:vertical-rl")
	case "vert270":
		cell = append(cell, "writing-mode:vertical-rl;text-orientation:sideways")
	}
	if at("wrap") == "none" {
		cell = append(cell, "white-space:nowrap")
	}
	return cell
}
