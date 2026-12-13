package html

import "strings"

// dmlTextSheet styles the tables a shape's DrawingML text is laid out
// in.
const dmlTextSheet = "table.text{border-collapse:collapse;border-spacing:0}\ntable.text td{border:none}\n"

// dmlText is the DrawingML text (txBody) of a shape sp of the part at
// part, laid out at f, against its box, in a table cell as its body
// properties say, in the theme's body font and the colour of its
// style's font by default, its paragraphs written as a slide's are, in
// the theme th; "" for a shape
// with no text. Sheets and documents lay out their shapes' DrawingML
// text so, a SmartArt drawing's among them.
func dmlText(o *ooxml, th ooxmlTheme, part string, sp *xnode, f pptxFrame) string {
	body := sp.child("txBody")
	if body == nil || !f.ok {
		return ""
	}
	k := pptxCascade{}.with(body)
	t := (&pptx{o: o, th: th}).newText(part, k)
	var text strings.Builder
	for _, p := range body.all("p") {
		t.para(&text, p)
	}
	if strings.TrimSpace(stripTags(text.String())) == "" {
		return ""
	}
	cell := textCell(k.bodyAt, f.w, f.h)
	if th.minor != "" {
		cell = append(cell, "font-family:"+th.family(th.minor))
	}
	if col, _ := th.drawingColor(sp.child("style").child("fontRef")); col != "" {
		cell = append(cell, "color:"+col)
	}
	return `<table class="text" style="position:absolute;left:` + px(round2(f.x)) + `px;top:` + px(round2(f.y)) + `px;width:` + px(round2(f.w)) + `px;height:` +
		px(round2(f.h)) + `px"><tr><td style="` + esc(strings.Join(cell, ";")) + `">` + text.String() + `</td></tr></table>`
}
