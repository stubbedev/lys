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
	inner.WriteString(dmlText(c.o, c.theme, d, sp, pptxFrame{w: w, h: h, ok: true}))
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
