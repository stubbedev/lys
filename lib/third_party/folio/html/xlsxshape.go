package html

import (
	"strconv"
	"strings"
)

// writeShape writes a shape (xdr:sp, xdr:cxnSp) of the sheet's drawing
// part d at box: its geometry filled and outlined as its properties and
// style say, and its text, an equation's among it, laid out in it as
// its body says; and reports whether it wrote anything.
func (c *xlsx) writeShape(b *strings.Builder, d string, sp *xnode, box xlsxBox) bool {
	w, h := float64(box.w), float64(box.h)
	var inner strings.Builder
	if pic, ok := c.theme.shapePicture(sp.child("spPr"), sp.child("style"), w, h); ok {
		name := "shape" + strconv.Itoa(len(c.pages)) + ".svg"
		c.pages[name] = []byte(pic.svg)
		inner.WriteString(`<img src="` + name + `" style="position:absolute;left:` + px(round2(pic.dx)) + "px;top:" + px(round2(pic.dy)) +
			"px;width:" + px(round2(pic.bw)) + "px;height:" + px(round2(pic.bh)) + `px"/>`)
	}
	if body := sp.child("txBody"); body != nil {
		inner.WriteString(c.shapeText(d, sp, body, w, h))
	}
	if inner.Len() == 0 {
		return false
	}
	b.WriteString(`<div class="drawing" style="left:` + strconv.Itoa(box.x) + "px;top:" + strconv.Itoa(box.y) + "px;width:" + strconv.Itoa(box.w) +
		"px;height:" + strconv.Itoa(box.h) + `px">` + inner.String() + "</div>")
	return true
}

// writeDiagram writes a diagram (SmartArt) of the sheet's drawing part
// d at box as its drawing caches it: each shape of the shape tree tree
// where it lies within the box; and reports whether it wrote anything.
func (c *xlsx) writeDiagram(b *strings.Builder, d string, tree *xnode, box xlsxBox) bool {
	wrote := false
	for _, sp := range tree.all("sp") {
		if c.o.full(b.Len()) {
			break
		}
		f := frameOf(sp)
		if !f.ok || f.w >= 1<<15 || f.h >= 1<<15 {
			continue
		}
		at := xlsxBox{x: box.x + int(f.x), y: box.y + int(f.y), w: int(f.w), h: int(f.h)}
		if c.writeShape(b, d, sp, at) {
			wrote = true
		}
	}
	return wrote
}

// shapeText is a sheet shape's text, of the text body body, laid out in
// its w by h box as its body properties say, in the colour of its
// style's font by default: DrawingML paragraphs as a slide's, through
// the presentation text writer, in the workbook's theme; "" for no text.
func (c *xlsx) shapeText(d string, sp, body *xnode, w, h float64) string {
	k := pptxCascade{}.with(body)
	t := (&pptx{o: c.o, th: c.theme}).newText(d, k)
	var text strings.Builder
	for _, p := range body.all("p") {
		t.para(&text, p)
	}
	if strings.TrimSpace(stripTags(text.String())) == "" {
		return ""
	}
	cell := textCell(k.bodyAt, w, h)
	if col, _ := c.theme.drawingColor(sp.child("style").child("fontRef")); col != "" {
		cell = append(cell, "color:"+col)
	}
	return `<table class="text" style="position:absolute;left:0;top:0;width:` + px(round2(w)) + `px;height:` + px(round2(h)) + `px"><tr><td style="` +
		esc(strings.Join(cell, ";")) + `">` + text.String() + `</td></tr></table>`
}
