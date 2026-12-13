package html

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	pptxSheet    = "slides.css"
	pptxMaxSlide = 1 << 12
	// pptxPoint is the hundredths of a point in one CSS pixel.
	pptxPoint = 75
	// pptxNoteFont and pptxNotePad are the slide's width over the
	// size of its speaker notes' text and over their padding, as a
	// notes page sets 12-point notes under a ten-inch slide;
	// pptxNoteLine is their line height in ems.
	pptxNoteFont = 60
	pptxNotePad  = 40
	pptxNoteLine = 1.3
	// pptxNoteChar is a generous width of a character of notes in ems,
	// so their box holds their lines; pptxMaxNoteLines is the most
	// lines it holds.
	pptxNoteChar     = 0.6
	pptxMaxNoteLines = 1 << 10
)

// pptxFrame is the position and size of a shape on the slide.
type pptxFrame struct {
	x, y, w, h float64
	ok         bool
}

type pptx struct {
	o *ooxml
	// slides are the parts the presentation lists, in order.
	slides []string
	w, h   float64
	// place is each layout's and master's placeholder shapes, by part
	// and by kind and index; defaultText the presentation's default text
	// style.
	place       map[string]map[string]*xnode
	defaultText *xnode
	media       map[string]string
	pages       map[string][]byte
	// fonts are the Embedded OpenType font parts the presentation
	// embeds.
	fonts map[string]bool
	sheet []byte
	// themes are the themes of the slide masters, by master part, and
	// th the theme of the slide being written, its colour map applied.
	themes map[string]ooxmlTheme
	th     ooxmlTheme
	// groups are the transforms of the groups the shape being written
	// lies in, outermost first.
	groups []pptxGroup
}

func openPPTX(o *ooxml) (*Document, error) {
	root, err := o.part("ppt/presentation.xml")
	if err != nil {
		return nil, err
	}
	c := &pptx{o: o, w: 960, h: 720, place: map[string]map[string]*xnode{},
		media: map[string]string{}, pages: map[string][]byte{}, fonts: map[string]bool{}}
	c.defaultText = root.child("defaultTextStyle")
	if sz := root.child("sldSz"); sz != nil {
		if v := emu(sz.at("cx")); v > 0 {
			c.w = v
		}
		if v := emu(sz.at("cy")); v > 0 {
			c.h = v
		}
	}
	if lst := root.child("sldIdLst"); lst != nil {
		for _, s := range lst.all("sldId") {
			if p := o.target("ppt/presentation.xml", s.rel("id")); p != "" && o.has(p) {
				c.slides = append(c.slides, p)
			}
			if len(c.slides) >= pptxMaxSlide {
				break
			}
		}
	}
	if len(c.slides) == 0 {
		return nil, fmt.Errorf("%w: the presentation has no slides", ErrInvalid)
	}

	c.sheet = append(slidesSheet(c.w, c.h), c.embeddedFonts(root)...)

	d := &Document{kind: KindPPTX, sections: map[string]LayoutOptions{}}
	d.natural = LayoutOptions{Width: float32(c.w), Height: float32(c.h)}
	d.meta = c.metadata()
	for i, part := range c.slides {
		name := slideName(i)
		notes := c.notes(part)
		c.pages[name] = c.slide(part, notes)
		if notes != nil {
			d.sections[name] = LayoutOptions{Width: float32(c.w), Height: float32(c.h + c.notesHeight(notes))}
		}
		item := Item{Path: name, Type: "application/xhtml+xml", Linear: true}
		d.spine = append(d.spine, item)
		d.manifest = append(d.manifest, item)
		d.outline = append(d.outline, Outline{Title: c.titleOf(part, i), Path: name})
	}
	d.manifest = append(d.manifest, Item{Path: pptxSheet, Type: "text/css"})
	for p, t := range c.media {
		d.manifest = append(d.manifest, Item{Path: p, Type: t})
	}
	d.read = func(p string) ([]byte, error) {
		if b, ok := c.pages[p]; ok {
			return b, nil
		}
		if p == pptxSheet {
			return c.sheet, nil
		}
		if _, ok := c.media[p]; ok {
			return o.read(p)
		}
		if c.fonts[p] {
			b, err := o.read(p)
			if err != nil {
				return nil, err
			}
			return eotFont(b)
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return d, nil
}

// pptxMaxFonts bounds the embedded font faces a presentation lists that
// are read.
const pptxMaxFonts = 64

// embeddedFonts are the @font-face rules of the faces the presentation
// embeds (embeddedFontLst): each face of each font, its regular, bold,
// italic and bold italic parts, Embedded OpenType fonts (.fntdata) kept
// to read back as their font programs.
func (c *pptx) embeddedFonts(root *xnode) string {
	var b strings.Builder
	for _, f := range root.child("embeddedFontLst").all("embeddedFont") {
		name := f.child("font").at("typeface")
		if name == "" {
			continue
		}
		for _, face := range [...]struct {
			name         string
			bold, italic bool
		}{{"regular", false, false}, {"bold", true, false}, {"italic", false, true}, {"boldItalic", true, true}} {
			part := c.o.target("ppt/presentation.xml", f.child(face.name).rel("id"))
			if part == "" || !c.o.has(part) || len(c.fonts) >= pptxMaxFonts {
				continue
			}
			c.fonts[part] = true
			b.WriteString(fontFaceRule(name, part, face.bold, face.italic))
		}
	}
	return b.String()
}

// slidesSheet is the stylesheet of a presentation's slides, w by h.
func slidesSheet(w, h float64) []byte {
	return []byte(fmt.Sprintf("body{margin:0;padding:0}\n"+
		".slide{position:relative;width:%spx;height:%spx;overflow:hidden;"+
		"page-break-after:always}\n"+
		".shape{position:absolute}\n.shape p{margin:0}\n.shape img{display:block}\n"+
		dmlTextSheet+
		"a.shape-link{color:inherit;text-decoration:none}\n"+
		".notes{padding:%spx;border-top:1px solid #bfbfbf;background:#ffffff;color:#262626;"+
		"font-size:%spx;line-height:%s}\n.notes p{margin:0}\n"+textBoxSheet,
		px(w), px(h), px(notePad(w)), px(noteFont(w)), px(pptxNoteLine)) + mathSheet)
}

// notes are the paragraphs of the speaker notes of the slide at part,
// the text of its notes slide's body placeholders, nil for a slide with
// none; a line break starts a paragraph.
func (c *pptx) notes(part string) []string {
	targets := c.o.targetsOfType(part, "/notesSlide")
	if len(targets) == 0 {
		return nil
	}
	root, err := c.o.part(targets[0])
	if err != nil {
		return nil
	}
	tree := shapeTree(root)
	if tree == nil {
		return nil
	}
	var paras []string
	for _, sp := range tree.all("sp") {
		if kind, _ := placeholder(sp); kind != "body" || sp.child("txBody") == nil {
			continue
		}
		for _, p := range sp.child("txBody").all("p") {
			var b strings.Builder
			for _, k := range p.kids {
				switch k.name {
				case "r", "fld":
					if t := k.child("t"); t != nil {
						b.WriteString(t.text)
					}
				case "br":
					paras = append(paras, b.String())
					b.Reset()
				}
			}
			paras = append(paras, b.String())
		}
	}
	for len(paras) > 0 && strings.TrimSpace(paras[len(paras)-1]) == "" {
		paras = paras[:len(paras)-1]
	}
	if len(paras) == 0 {
		return nil
	}
	return c.fitNotes(paras)
}

// fitNotes is as much of paras as the notes' box holds: the lines,
// wrapped as paraLines wraps them, that fit in pptxMaxNoteLines, the
// paragraph that crosses the last cut there.
func (c *pptx) fitNotes(paras []string) []string {
	lines := 0
	for i, p := range paras {
		n := c.paraLines(p)
		if lines+n <= pptxMaxNoteLines {
			lines += n
			continue
		}
		kept := paras[:i:i]
		if room := pptxMaxNoteLines - lines; room > 0 {
			kept = append(kept, string([]rune(p)[:room*c.lineChars()]))
		}
		return kept
	}
	return paras
}

// lineChars is how many characters a line of the notes' box holds.
func (c *pptx) lineChars() int {
	return max(1, int((c.w-float64(2*notePad(c.w)))/float64(noteFont(c.w)*pptxNoteChar)))
}

// noteFont and notePad are the size of the text of speaker notes under
// a slide w wide, and the padding around them, in pixels.
func noteFont(w float64) float64 { return round2(float64(w / pptxNoteFont)) }

func notePad(w float64) float64 { return round2(float64(w / pptxNotePad)) }

// paraLines is how many lines of the notes' box paragraph p fills,
// wrapped at the characters a line holds, a line at least.
func (c *pptx) paraLines(p string) int {
	perLine := c.lineChars()
	return max(1, (utf8.RuneCountInString(p)+perLine-1)/perLine)
}

// noteLines is how many lines of the notes' box paras fill.
func (c *pptx) noteLines(paras []string) int {
	lines := 0
	for _, p := range paras {
		lines += c.paraLines(p)
	}
	return lines
}

// noteText is the height of the text of the notes' box in pixels.
func (c *pptx) noteText(paras []string) float64 {
	return float64(float64(c.noteLines(paras)) * round2(float64(noteFont(c.w)*pptxNoteLine)))
}

// notesHeight is the height of the notes' box under the slide: its
// lines, padding and rule.
func (c *pptx) notesHeight(paras []string) float64 {
	return c.noteText(paras) + float64(2*notePad(c.w)) + 1
}

// writeNotes writes the notes' box, as tall as its lines.
func (c *pptx) writeNotes(b *strings.Builder, paras []string) {
	b.WriteString(`<div class="notes" style="height:` + px(c.noteText(paras)) + `px">`)
	for _, p := range paras {
		if strings.TrimSpace(p) == "" {
			p = "\u00a0"
		}
		b.WriteString("<p>" + esc(p) + "</p>")
	}
	b.WriteString("</div>")
}

func slideName(i int) string { return fmt.Sprintf("slide%d.xhtml", i+1) }

func (c *pptx) metadata() Metadata {
	var m Metadata
	root, err := c.o.part("docProps/core.xml")
	if err != nil {
		return m
	}
	for _, k := range root.kids {
		v := strings.TrimSpace(k.text)
		switch k.name {
		case "title":
			m.Title = v
		case "creator":
			m.Author = v
		case "description":
			m.Description = v
		}
	}
	return m
}

// titleOf is the title of a slide, or its number.
func (c *pptx) titleOf(part string, i int) string {
	root, err := c.o.part(part)
	if err == nil {
		if tree := shapeTree(root); tree != nil {
			for _, sp := range tree.all("sp") {
				if kind, _ := placeholder(sp); strings.Contains(kind, "title") {
					if v := strings.TrimSpace(shapeText(sp)); v != "" {
						return v
					}
				}
			}
		}
	}
	return "Slide " + strconv.Itoa(i+1)
}

// slide writes one slide as a page of boxes placed where the shape tree
// says, its speaker notes, if it has any, under it.
func (c *pptx) slide(part string, notes []string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="utf-8"?>` + "\n" +
		`<html xmlns="http://www.w3.org/1999/xhtml"><head>` +
		`<link rel="stylesheet" type="text/css" href="` + pptxSheet + `"/>` +
		`</head><body>`)
	c.th = c.themeOf(part)
	b.WriteString(`<div class="slide"`)
	var style []string
	if c.th.minor != "" {
		style = append(style, "font-family:"+esc(c.th.family(c.th.minor)))
	}
	if notes != nil {
		style = append(style, "page-break-after:auto")
	}
	if len(style) > 0 {
		b.WriteString(` style="` + strings.Join(style, ";") + `"`)
	}
	b.WriteString(">")
	root, err := c.o.part(part)
	if err == nil {
		c.th = c.th.mapped(root.child("clrMapOvr").child("overrideClrMapping"))
		b.WriteString(c.background(part))
		c.behind(&b, part, root)
		if tree := shapeTree(root); tree != nil {
			c.shapes(&b, tree, part, 0)
		}
	}
	b.WriteString("</div>")
	if notes != nil {
		c.writeNotes(&b, notes)
	}
	b.WriteString("</body></html>")
	c.o.spent += b.Len()
	return []byte(b.String())
}

func shapeTree(root *xnode) *xnode {
	if s := root.child("cSld"); s != nil {
		return s.child("spTree")
	}
	return nil
}

func (c *pptx) shapes(b *strings.Builder, tree *xnode, part string, depth int) {
	if depth > ooxmlMaxDepth {
		return
	}
	for _, sp := range tree.kids {
		if c.o.full(b.Len()) {
			return
		}
		sp = chosen(sp)
		switch sp.name {
		case "sp", "cxnSp":
			c.shape(b, sp, part)
		case "pic":
			c.pic(b, sp, part)
		case "grpSp":
			c.groups = append(c.groups, groupOf(sp))
			c.shapes(b, sp, part, depth+1)
			c.groups = c.groups[:len(c.groups)-1]
		case "graphicFrame":
			c.graphic(b, sp, part)
		}
	}
}

func (c *pptx) shape(b *strings.Builder, sp *xnode, part string) {
	kind, idx := placeholder(sp)
	k := c.cascade(part, kind, idx)
	f := c.frame(sp)
	if !f.ok {
		f = k.frame
	}
	if !f.ok {
		return
	}
	if pic, ok := c.th.shapePicture(sp.child("spPr"), sp.child("style"), f.w, f.h); ok {
		c.picture(b, pic, f)
	}
	if body := sp.child("txBody"); body != nil {
		if tf := c.onSlide(xfrmFrame(sp.child("txXfrm"))); tf.ok {
			f = tf
		}
		if c.wordArt(b, part, sp, k.with(body), f) {
			return
		}
		c.textBox(b, part, sp, k.with(body), f)
	}
}

// picture writes a shape's picture where it lies against the frame f.
func (c *pptx) picture(b *strings.Builder, pic dmlPicture, f pptxFrame) {
	name := "shape" + strconv.Itoa(len(c.pages)+1) + ".svg"
	c.pages[name] = []byte(pic.svg)
	fmt.Fprintf(b, `<div class="shape" style="left:%spx;top:%spx;width:%spx;height:%spx"><img src="%s" style="width:%spx;height:%spx"/></div>`,
		px(round2(f.x+pic.dx)), px(round2(f.y+pic.dy)), px(round2(pic.bw)), px(round2(pic.bh)), name, px(round2(pic.bw)), px(round2(pic.bh)))
}

// background is the slide's background as the first box of its page:
// the slide's own, else its layout's, else its master's; a solid or
// gradient fill, a fill from the theme's background styles, or a
// picture; "" for none.
func (c *pptx) background(part string) string {
	for at, i := part, 0; at != "" && i < 3; at, i = c.parentOf(at), i+1 {
		root, err := c.o.part(at)
		if err != nil {
			continue
		}
		bg := root.child("cSld").child("bg")
		if bg == nil {
			continue
		}
		box := `<div class="shape" style="left:0;top:0;width:` + px(c.w) + "px;height:" + px(c.h) + "px;"
		if pr := bg.child("bgPr"); pr != nil {
			if blip := pr.child("blipFill").child("blip"); blip != nil {
				path := c.o.target(at, blip.rel("embed"))
				if path == "" || !c.o.has(path) {
					return ""
				}
				c.media[path] = chmType(path)
				return box + `"><img src="` + esc(path) + `" style="width:` + px(c.w) + "px;height:" + px(c.h) + `px"/></div>`
			}
			if f := fillChoice(pr); f != nil {
				return c.backgroundPaint(box, f, c.th)
			}
			return ""
		}
		ref := bg.child("bgRef")
		idx, err := strconv.Atoi(ref.at("idx"))
		if err != nil {
			return ""
		}
		ph, _ := c.th.drawingColor(ref)
		list := c.th.fills
		if idx >= 1001 {
			list, idx = c.th.backs, idx-1000
		}
		if idx >= 1 && idx <= len(list) {
			return c.backgroundPaint(box, list[idx-1], c.th.withPlaceholder(ph))
		}
		return ""
	}
	return ""
}

// backgroundPaint is a background box opened as box, painted by the
// fill choice f in theme t.
func (c *pptx) backgroundPaint(box string, f *xnode, t ooxmlTheme) string {
	p, ok := t.paintOf(f, "bg")
	if !ok || p.paint == "none" {
		return ""
	}
	if !strings.HasPrefix(p.paint, "url(") {
		return box + "background-color:" + p.paint + `"></div>`
	}
	name := "background" + strconv.Itoa(len(c.pages)+1) + ".svg"
	c.pages[name] = []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="` + px(c.w) + `" height="` + px(c.h) + `" viewBox="0 0 ` + px(c.w) + " " + px(c.h) +
		`" preserveAspectRatio="none"><defs>` + p.defs + `</defs><rect width="` + px(c.w) + `" height="` + px(c.h) + `" fill="` + p.paint + `"/></svg>`)
	return box + `"><img src="` + name + `" style="width:` + px(c.w) + "px;height:" + px(c.h) + `px"/></div>`
}

// behind writes the shapes a slide shows behind its own: its master's
// and its layout's that fill no placeholder, unless the slide (or, for
// the master's, the layout) says not to show them.
func (c *pptx) behind(b *strings.Builder, part string, slide *xnode) {
	if slide.at("showMasterSp") == "0" || slide.at("showMasterSp") == "false" {
		return
	}
	layout := c.parentOf(part)
	if layout == "" {
		return
	}
	root, err := c.o.part(layout)
	if err != nil {
		return
	}
	if master := c.parentOf(layout); master != "" && root.at("showMasterSp") != "0" && root.at("showMasterSp") != "false" {
		if m, err := c.o.part(master); err == nil {
			c.decorations(b, m, master)
		}
	}
	c.decorations(b, root, layout)
}

// decorations writes the shapes of a layout or master that fill no
// placeholder: logos, rules, backgrounds of their own.
func (c *pptx) decorations(b *strings.Builder, root *xnode, part string) {
	tree := shapeTree(root)
	if tree == nil {
		return
	}
	kept := &xnode{name: tree.name}
	for _, sp := range tree.kids {
		if kind, _ := placeholder(sp); kind == "" && sp.name != "nvGrpSpPr" && sp.name != "grpSpPr" {
			kept.kids = append(kept.kids, sp)
		}
	}
	c.shapes(b, kept, part, 0)
}

func (c *pptx) pic(b *strings.Builder, sp *xnode, part string) {
	id := findRel(sp, 0)
	path := c.o.target(part, id)
	if path == "" || !c.o.has(path) {
		return
	}
	f := c.frame(sp)
	if !f.ok {
		return
	}
	c.media[path] = chmType(path)
	img := fmt.Sprintf(`<img src="%s" width="%s" height="%s"/>`, esc(path), px(f.w), px(f.h))
	if href := c.link(part, sp.child("nvPicPr").child("cNvPr").child("hlinkClick")); href != "" {
		img = `<a href="` + esc(href) + `">` + img + "</a>"
	}
	fmt.Fprintf(b, `<div class="shape" style="left:%spx;top:%spx;width:%spx;height:%spx">%s</div>`,
		px(f.x), px(f.y), px(f.w), px(f.h), img)
}

// graphic writes the chart, the diagram or the table a graphic frame
// may hold.
func (c *pptx) graphic(b *strings.Builder, sp *xnode, part string) {
	f := c.frame(sp)
	if tree := c.o.diagramDrawing(part, findChild(sp, "relIds", 0)); tree != nil && f.ok {
		c.groups = append(c.groups, pptxGroup{offX: f.x, offY: f.y, sx: 1, sy: 1})
		c.shapes(b, tree, part, 1)
		c.groups = c.groups[:len(c.groups)-1]
		return
	}
	if ch := findChart(sp, 0); ch != nil && f.ok {
		svg, ok := c.o.chartPart(part, ch, c.themeOf(part), int(f.w), int(f.h))
		if !ok {
			return
		}
		name := "chart" + strconv.Itoa(len(c.pages)+1) + ".svg"
		c.pages[name] = svg
		fmt.Fprintf(b, `<div class="shape" style="left:%spx;top:%spx;width:%spx;height:%spx"><img src="%s" style="width:%spx;height:%spx"/></div>`,
			px(f.x), px(f.y), px(f.w), px(f.h), name, px(f.w), px(f.h))
		return
	}
	tbl := findChild(sp, "tbl", 0)
	if !f.ok || tbl == nil {
		return
	}
	fmt.Fprintf(b, `<div class="shape" style="left:%spx;top:%spx;width:%spx">`+
		`<table style="border-collapse:collapse;width:100%%">`, px(f.x), px(f.y), px(f.w))
	for _, tr := range tbl.all("tr") {
		b.WriteString("<tr>")
		for _, tc := range tr.all("tc") {
			b.WriteString(`<td style="border:1px solid #999;padding:2px 4px">`)
			if body := tc.child("txBody"); body != nil {
				t := c.newText(part, c.cascade(part, "", "").with(body))
				for _, p := range body.all("p") {
					t.para(b, p)
				}
			}
			b.WriteString("</td>")
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table></div>")
}

// themeOf is the theme of the slide, layout or master at part: its
// master's, mapped by the master's colour map.
func (c *pptx) themeOf(part string) ooxmlTheme {
	master := part
	for _, kind := range []string{"/slideLayout", "/slideMaster"} {
		if next := c.o.targetsOfType(master, kind); len(next) > 0 {
			master = next[0]
		}
	}
	if c.themes == nil {
		c.themes = map[string]ooxmlTheme{}
	}
	t, ok := c.themes[master]
	if !ok {
		t = c.o.readTheme(c.o.themePart(master))
		if root, err := c.o.part(master); err == nil {
			t = t.mapped(root.child("clrMap"))
		}
		c.themes[master] = t
	}
	return t
}

// placeholder is the kind and the index of the placeholder a shape fills.
func placeholder(sp *xnode) (string, string) {
	nv := sp.child("nvSpPr")
	if nv == nil {
		return "", ""
	}
	pr := nv.child("nvPr")
	if pr == nil {
		return "", ""
	}
	ph := pr.child("ph")
	if ph == nil {
		return "", ""
	}
	kind := ph.at("type")
	if kind == "" {
		kind = "body"
	}
	return kind, ph.at("idx")
}

// parentOf is the layout a slide is drawn on, or the master a layout is.
func (c *pptx) parentOf(part string) string {
	dir, base := splitPart(part)
	root, err := c.o.part(dir + "_rels/" + base + ".rels")
	if err != nil {
		return ""
	}
	for _, r := range root.all("Relationship") {
		t := r.at("Type")
		if strings.HasSuffix(t, "/slideLayout") || strings.HasSuffix(t, "/slideMaster") {
			return joinPart(dir, r.at("Target"))
		}
	}
	return ""
}

// frameOf is the rectangle a shape declares, zero when it declares none.
func frameOf(sp *xnode) pptxFrame { return xfrmFrame(findChild(sp, "xfrm", 0)) }

// xfrmFrame is the rectangle a transform (xfrm, or a diagram shape's
// txXfrm) declares, zero for none.
func xfrmFrame(x *xnode) pptxFrame {
	if x == nil {
		return pptxFrame{}
	}
	off, ext := x.child("off"), x.child("ext")
	if off == nil || ext == nil {
		return pptxFrame{}
	}
	w, h := emu(ext.at("cx")), emu(ext.at("cy"))
	if w <= 0 && h <= 0 {
		return pptxFrame{}
	}
	return pptxFrame{x: emuSigned(off.at("x")), y: emuSigned(off.at("y")), w: w, h: h, ok: true}
}

// pptxGroup maps a group's child space onto the space the group lies
// in: a child at (x, y) in the group's chOff/chExt lies at off plus its
// offset scaled to ext.
type pptxGroup struct {
	offX, offY, chX, chY, sx, sy float64
}

// groupOf reads a group shape's transform.
func groupOf(grp *xnode) pptxGroup {
	x := grp.child("grpSpPr").child("xfrm")
	f := func(n *xnode, name string) float64 { return emuSigned(n.at(name)) }
	g := pptxGroup{offX: f(x.child("off"), "x"), offY: f(x.child("off"), "y"), chX: f(x.child("chOff"), "x"), chY: f(x.child("chOff"), "y"), sx: 1, sy: 1}
	if cw, w := f(x.child("chExt"), "cx"), f(x.child("ext"), "cx"); cw > 0 {
		g.sx = w / cw
	}
	if ch, h := f(x.child("chExt"), "cy"), f(x.child("ext"), "cy"); ch > 0 {
		g.sy = h / ch
	}
	return g
}

// place maps a frame in the group's child space onto the space it lies
// in.
func (g pptxGroup) place(f pptxFrame) pptxFrame {
	if !f.ok {
		return f
	}
	return pptxFrame{x: g.offX + float64((f.x-g.chX)*g.sx), y: g.offY + float64((f.y-g.chY)*g.sy), w: float64(f.w * g.sx), h: float64(f.h * g.sy), ok: true}
}

// frame is a shape's frame on the slide: its own, through the groups it
// lies in, innermost first.
func (c *pptx) frame(sp *xnode) pptxFrame { return c.onSlide(frameOf(sp)) }

// onSlide is a frame in the space of the groups the shape being written
// lies in, on the slide.
func (c *pptx) onSlide(f pptxFrame) pptxFrame {
	for i := len(c.groups) - 1; i >= 0; i-- {
		f = c.groups[i].place(f)
	}
	return f
}

// emuSigned is a length in EMU as CSS pixels, negative ones too.
func emuSigned(v string) float64 {
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	return round2(float64(n / emuPerPixel))
}

func findChild(n *xnode, name string, depth int) *xnode {
	if depth > ooxmlMaxDepth {
		return nil
	}
	for _, k := range n.kids {
		if k.name == name {
			return k
		}
		if v := findChild(k, name, depth+1); v != nil {
			return v
		}
	}
	return nil
}

// shapeText is all the text of one shape.
func shapeText(sp *xnode) string {
	body := sp.child("txBody")
	if body == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range body.all("p") {
		for _, r := range p.all("r") {
			if t := r.child("t"); t != nil {
				b.WriteString(t.text)
			}
		}
		b.WriteString(" ")
	}
	return b.String()
}

func stripTags(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch {
		case r == '<':
			in = true
		case r == '>':
			in = false
		case !in:
			b.WriteRune(r)
		}
	}
	return b.String()
}
