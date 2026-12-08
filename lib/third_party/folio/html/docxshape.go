package html

import (
	"strconv"
	"strings"
)

// hasTextBox reports a drawing holding a shape with a text box.
func hasTextBox(n *xnode) bool { return findChild(n, "txbx", 0) != nil }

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
		case k.name == "drawing" && hasTextBox(k):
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
	if a := d.child("anchor"); a != nil {
		return c.anchored(a)
	}
	return c.drawn(d, "display:block")
}

// drawn writes what a drawing holds, styled style: a Word shape, a
// chart or a picture.
func (c *docx) drawn(n *xnode, style string) string {
	if sp := findChild(n, "wsp", 0); sp != nil {
		return c.wordShape(n, sp, style)
	}
	return c.picture(n, style)
}

// wordShape writes a Word shape (wps:wsp) at the size its drawing
// declares: its geometry filled and outlined as its properties and
// style say, and the paragraphs of its text box laid out in it as its
// body properties say, in the colour of its style's font by default.
// A shape with a text box is a block, which a paragraph cannot hold;
// one without is an inline block.
func (c *docx) wordShape(n, sp *xnode, style string) string {
	ext := findChild(n, "extent", 0)
	w, h := emu(ext.at("cx")), emu(ext.at("cy"))
	var b strings.Builder
	if pic, ok := c.theme.shapePicture(sp.child("spPr"), sp.child("style"), w, h); ok {
		b.WriteString(`<img src="` + c.drawing("shape", []byte(pic.svg)) + `" style="position:absolute;left:` + px(round2(pic.dx)) + "px;top:" +
			px(round2(pic.dy)) + "px;width:" + px(round2(pic.bw)) + "px;height:" + px(round2(pic.bh)) + `px"/>`)
	}
	tag := "span"
	if box := sp.child("txbx").child("txbxContent"); box != nil {
		tag = "div"
		text := c.capture(func() {
			c.block(box, 1)
			c.closeLists(0)
		})
		cell := textCell(sp.child("bodyPr").at, w, h)
		if col, _ := c.theme.drawingColor(sp.child("style").child("fontRef")); col != "" {
			cell = append(cell, "color:"+col)
		}
		b.WriteString(`<table class="text-box"><tr><td style="` + esc(strings.Join(cell, ";")) + `">` + text + `</td></tr></table>`)
	}
	if b.Len() == 0 {
		return ""
	}
	return "<" + tag + ` style="display:inline-block;position:relative;width:` + px(w) + "px;height:" + px(h) + "px;" + esc(style) + `">` +
		b.String() + "</" + tag + ">"
}

// capture is what write writes, written apart from the paragraph, the
// fields and the lists open where the writing is.
func (c *docx) capture(write func()) string {
	body, paragraph, fields, lists := c.body, c.paragraph, c.fields, c.lists
	c.body, c.paragraph, c.fields, c.lists = &strings.Builder{}, [2]string{}, nil, nil
	write()
	out := c.body.String()
	c.body, c.paragraph, c.fields, c.lists = body, paragraph, fields, lists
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
