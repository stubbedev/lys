package html

import (
	"strconv"
	"strings"
)

// hasTextBox reports a drawing holding a shape with a text box.
func hasTextBox(n *xnode) bool { return findChild(n, "txbxContent", 0) != nil }

// textBoxes are the drawings with text boxes in paragraph p's runs, but
// not those of the text boxes themselves.
func textBoxes(p *xnode, depth int) []*xnode {
	if depth > ooxmlMaxDepth {
		return nil
	}
	var out []*xnode
	for _, k := range p.kids {
		k = chosen(k)
		switch {
		case k.name == "txbxContent":
		case (k.name == "drawing" || k.name == "pict") && hasTextBox(k):
			out = append(out, k)
		default:
			out = append(out, textBoxes(k, depth+1)...)
		}
	}
	return out
}

// textBoxDrawing writes a drawing holding a text box, which goes before
// its paragraph, since a paragraph cannot hold the text box's: one
// anchored where its anchor places it, one in line as a block.
func (c *docx) textBoxDrawing(d *xnode) string {
	if d.name == "pict" {
		return c.vml(d, "display:block")
	}
	if a := d.child("anchor"); a != nil {
		return c.anchored(a)
	}
	return c.drawn(d, "display:block")
}

// drawn writes what a drawing holds, styled style: a diagram, a Word
// shape or group, a chart or a picture.
func (c *docx) drawn(n *xnode, style string) string {
	if tree := c.o.diagramDrawing(c.part, findChild(n, "relIds", 0)); tree != nil {
		return c.wordDiagram(n, tree, style)
	}
	if grp := findChild(n, "wgp", 0); grp != nil {
		return c.wordGroup(n, grp, style)
	}
	if sp := findChild(n, "wsp", 0); sp != nil {
		return c.wordShape(n, sp, style)
	}
	return c.picture(n, style)
}

// wordShape writes a Word shape (wps:wsp) at the size its drawing
// declares; one with a text box is a block, which a paragraph cannot
// hold, one without an inline block.
func (c *docx) wordShape(n, sp *xnode, style string) string {
	ext := findChild(n, "extent", 0)
	w, h := emu(ext.at("cx")), emu(ext.at("cy"))
	inner, text := c.shapeContent(sp, w, h)
	return drawingBox(inner, text, w, h, style)
}

// drawingBox is a drawing's content in a box w by h, styled style: a
// block for content with text boxes, an inline block for the rest; ""
// for no content.
func drawingBox(inner string, text bool, w, h float64, style string) string {
	if inner == "" {
		return ""
	}
	tag := "span"
	if text {
		tag = "div"
	}
	return "<" + tag + ` style="display:inline-block;position:relative;width:` + px(round2(w)) + "px;height:" + px(round2(h)) + "px;" + esc(style) + `">` +
		inner + "</" + tag + ">"
}

// shapeContent is what a Word shape w by h draws: its geometry filled and
// outlined as its properties and style say, and the paragraphs of its
// text box laid out in it as its body properties say, in the colour of
// its style's font by default; and whether it has a text box.
func (c *docx) shapeContent(sp *xnode, w, h float64) (string, bool) {
	box := sp.child("txbx").child("txbxContent")
	warp := sp.child("bodyPr").child("prstTxWarp")
	if svg, ok := warpSVG(warp.at("prst"), warp.child("avLst"), c.warpRuns(box), c.bodyFamily(), w, h); ok {
		return `<img src="` + c.drawing("wordart", []byte(svg)) + `" style="position:absolute;left:0;top:0;width:` + px(round2(w)) + "px;height:" + px(round2(h)) + `px"/>`, false
	}
	var b strings.Builder
	if pic, ok := c.theme.shapePicture(sp.child("spPr"), sp.child("style"), w, h); ok {
		b.WriteString(`<img src="` + c.drawing("shape", []byte(pic.svg)) + `" style="position:absolute;left:` + px(round2(pic.dx)) + "px;top:" +
			px(round2(pic.dy)) + "px;width:" + px(round2(pic.bw)) + "px;height:" + px(round2(pic.bh)) + `px"/>`)
	}
	if box == nil {
		return b.String(), false
	}
	cell := textCell(sp.child("bodyPr").at, w, h)
	if col, _ := c.theme.drawingColor(sp.child("style").child("fontRef")); col != "" {
		cell = append(cell, "color:"+col)
	}
	b.WriteString(c.textBoxTable(box, cell))
	return b.String(), true
}

// wordDiagram writes a diagram (SmartArt) at the size its drawing n
// declares, styled style, as its drawing caches it (tree): each shape's
// geometry where it lies, and its DrawingML text in its text frame.
func (c *docx) wordDiagram(n, tree *xnode, style string) string {
	ext := findChild(n, "extent", 0)
	w, h := emu(ext.at("cx")), emu(ext.at("cy"))
	var b strings.Builder
	for _, sp := range tree.all("sp") {
		if c.o.full(b.Len()) {
			break
		}
		f := frameOf(sp)
		if !f.ok {
			continue
		}
		if pic, ok := c.theme.shapePicture(sp.child("spPr"), sp.child("style"), f.w, f.h); ok {
			b.WriteString(`<img src="` + c.drawing("shape", []byte(pic.svg)) + `" style="position:absolute;left:` + px(round2(f.x+pic.dx)) + "px;top:" +
				px(round2(f.y+pic.dy)) + "px;width:" + px(round2(pic.bw)) + "px;height:" + px(round2(pic.bh)) + `px"/>`)
		}
		if tf := xfrmFrame(sp.child("txXfrm")); tf.ok {
			f = tf
		}
		b.WriteString(dmlText(c.o, c.theme, c.part, sp, f))
	}
	return drawingBox(b.String(), true, w, h, style)
}

// bodyFamily is the typeface of the document's theme's body text, Word's
// where the theme names none.
func (c *docx) bodyFamily() string {
	if c.theme.minor == "" {
		return "Calibri, sans-serif"
	}
	return c.theme.family(c.theme.minor)
}

// warpRuns are the runs of a Word text box's paragraphs, as WordArt
// draws them: each in its own size (eleven points where it sets none),
// weight, slant and typeface, filled in its text fill (w14:textFill) or
// its colour, black where it sets neither, outlined as its text outline
// (w14:textOutline) says, casting its shadow (w14:shadow).
func (c *docx) warpRuns(box *xnode) []warpRun {
	var out []warpRun
	for _, p := range box.all("p") {
		for _, r := range p.all("r") {
			var text strings.Builder
			for _, t := range r.all("t") {
				text.WriteString(t.text)
			}
			rPr := r.child("rPr")
			run := warpRun{text: text.String(), size: float64(11*4) / 3, fill: "#000000", bold: rPr.on("b"), italic: rPr.on("i")}
			if v, ok := chartNumber(rPr.child("sz").at("val")); ok && v > 0 && v < 3200 {
				run.size = float64(v*2) / 3
			}
			if col, _ := c.theme.drawingColor(rPr.child("textFill").child("solidFill")); col != "" {
				run.fill = col
			} else if col := ooxmlColor(rPr.child("color").at("val")); col != "" {
				run.fill = col
			}
			if f := rPr.child("rFonts").at("ascii"); f != "" {
				run.family = cssFamily(f)
			}
			run.stroke, run.strokeWidth = c.theme.textOutline(rPr.child("textOutline"))
			run.shadow = c.theme.shadowOf(rPr.child("shadow"))
			out = append(out, run)
		}
	}
	return out
}

// textBoxSheet styles the tables text boxes are laid out in.
const textBoxSheet = "table.text-box{border-collapse:collapse}\ntable.text-box td{border:none}\n"

// textBoxTable is the paragraphs of a text box laid out in a table cell
// styled cell.
func (c *docx) textBoxTable(box *xnode, cell []string) string {
	text := c.capture(func() { c.block(box, 1) })
	return `<table class="text-box"><tr><td style="` + esc(strings.Join(cell, ";")) + `">` + text + `</td></tr></table>`
}

// wordGroup writes a group of Word shapes and pictures (wpg:wgp) at the
// size its drawing declares, each member where the group's transforms,
// nested ones too, place it.
func (c *docx) wordGroup(n, grp *xnode, style string) string {
	ext := findChild(n, "extent", 0)
	w, h := emu(ext.at("cx")), emu(ext.at("cy"))
	var b strings.Builder
	text := c.groupMembers(&b, grp, []pptxGroup{groupOf(grp)}, 0)
	return drawingBox(b.String(), text, w, h, style)
}

// groupMembers writes the members of a group, placed by the groups it is
// in, outermost first, against the outermost's own offset, and reports
// any with a text box.
func (c *docx) groupMembers(b *strings.Builder, grp *xnode, groups []pptxGroup, depth int) bool {
	if depth > ooxmlMaxDepth {
		return false
	}
	text := false
	place := func(k *xnode) pptxFrame {
		f := frameOf(k)
		for i := len(groups) - 1; i >= 0; i-- {
			f = groups[i].place(f)
		}
		f.x, f.y = f.x-groups[0].offX, f.y-groups[0].offY
		return f
	}
	at := func(f pptxFrame) string {
		return "position:absolute;left:" + px(round2(f.x)) + "px;top:" + px(round2(f.y)) + "px;width:" + px(round2(f.w)) + "px;height:" + px(round2(f.h)) + "px"
	}
	for _, k := range grp.kids {
		k = chosen(k)
		switch k.name {
		case "wsp":
			f := place(k)
			if !f.ok {
				continue
			}
			inner, own := c.shapeContent(k, f.w, f.h)
			text = text || own
			if inner != "" {
				b.WriteString(`<span style="display:block;` + at(f) + `">` + inner + `</span>`)
			}
		case "pic":
			if f := place(k); f.ok {
				b.WriteString(c.picture(k, at(f)))
			}
		case "grpSp":
			text = c.groupMembers(b, k, append(groups[:len(groups):len(groups)], groupOf(k)), depth+1) || text
		}
	}
	return text
}

// capture is what write writes, written apart from the paragraph and
// the fields open where the writing is.
func (c *docx) capture(write func()) string {
	body, paragraph, fields := c.body, c.paragraph, c.fields
	c.body, c.paragraph, c.fields = &strings.Builder{}, [2]string{}, nil
	write()
	out := c.body.String()
	c.body, c.paragraph, c.fields = body, paragraph, fields
	return out
}

// drawing keeps an SVG the document draws, named after kind, and is
// the path it names it by.
func (c *docx) drawing(kind string, svg []byte) string {
	name := kind + strconv.Itoa(len(c.drawings)+1) + ".svg"
	c.drawings[name] = svg
	return name
}

// styleAttr is a style attribute of an element, "" for no style.
func styleAttr(style string) string {
	if style == "" {
		return ""
	}
	return ` style="` + esc(style) + `"`
}
