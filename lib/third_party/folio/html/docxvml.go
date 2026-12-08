package html

import (
	"strconv"
	"strings"
)

// vmlShapes are the VML elements that draw a shape of their own.
var vmlShapes = map[string]bool{"shape": true, "rect": true, "roundrect": true, "oval": true}

// vml writes a legacy VML drawing (w:pict, w:object): its first shape at
// the size its style gives, its fill and outline drawn, its picture
// (v:imagedata) filling it, the paragraphs of its text box laid out in
// it; a drawing of no shape is its picture alone.
func (c *docx) vml(n *xnode, style string) string {
	var sp *xnode
	for _, k := range n.kids {
		if vmlShapes[k.name] {
			sp = k
			break
		}
	}
	if sp == nil {
		return c.picture(n, style)
	}
	css := vmlStyle(sp.at("style"))
	w, h := cssPixels(css["width"]), cssPixels(css["height"])
	if w <= 0 || h <= 0 {
		return c.picture(n, style)
	}
	var b strings.Builder
	if svg, ok := vmlPicture(sp, w, h); ok {
		b.WriteString(`<img src="` + c.drawing("shape", []byte(svg)) + `" style="position:absolute;left:0;top:0;width:` + px(round2(w)) + "px;height:" + px(round2(h)) + `px"/>`)
	}
	if sp.child("imagedata") != nil {
		b.WriteString(c.picture(sp, "position:absolute;left:0;top:0;width:"+px(round2(w))+"px;height:"+px(round2(h))+"px"))
	}
	box := sp.child("textbox").child("txbxContent")
	if box != nil {
		inset := [4]float64{9.6, 4.8, 9.6, 4.8}
		for i, v := range strings.Split(sp.child("textbox").at("inset"), ",") {
			if i < 4 && strings.TrimSpace(v) != "" {
				inset[i] = cssPixels(strings.TrimSpace(v))
			}
		}
		cell := []string{"vertical-align:top", "padding:" + px(inset[1]) + "px " + px(inset[2]) + "px " + px(inset[3]) + "px " + px(inset[0]) + "px",
			"width:" + px(round2(max(w-inset[0]-inset[2], 0))) + "px", "height:" + px(round2(max(h-inset[1]-inset[3], 0))) + "px"}
		b.WriteString(c.textBoxTable(box, cell))
	}
	return drawingBox(b.String(), box != nil, w, h, style)
}

// vmlStyle reads a VML element's style attribute into its properties.
func vmlStyle(v string) map[string]string {
	out := map[string]string{}
	for _, decl := range strings.Split(v, ";") {
		name, value, ok := strings.Cut(decl, ":")
		if ok {
			out[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
		}
	}
	return out
}

// cssPixels is a VML length (pt, in, cm, mm, px, or a bare number of
// pixels) in CSS pixels, 0 for none.
func cssPixels(v string) float64 {
	v = strings.TrimSpace(v)
	for _, u := range []struct {
		unit string
		px   float64
	}{{"pt", 4.0 / 3}, {"in", 96}, {"cm", 96 / 2.54}, {"mm", 96 / 25.4}, {"px", 1}} {
		if num, ok := strings.CutSuffix(v, u.unit); ok {
			n, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
			if err != nil {
				return 0
			}
			return round2(float64(n * u.px))
		}
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	return n
}

// vmlColor is a VML colour (#rrggbb, #rgb or a name, with any palette
// suffix after a space), "" for none.
func vmlColor(v string) string {
	v, _, _ = strings.Cut(strings.TrimSpace(v), " ")
	if strings.HasPrefix(v, "#") && len(v) == 4 {
		v = "#" + strings.Repeat(v[1:2], 2) + strings.Repeat(v[2:3], 2) + strings.Repeat(v[3:4], 2)
	}
	if col := ooxmlColor(v); col != "" {
		return col
	}
	if col, ok := wordHighlights[v]; ok {
		return col
	}
	return ""
}

// vmlPicture is the SVG of a VML shape w by h: a rectangle, a rounded
// one (arcsize, a share of the shorter side) or an ellipse, filled
// (white by default) and stroked (black, 0.75 pt, by default) unless
// filled or stroked is false; false for one that draws neither.
func vmlPicture(sp *xnode, w, h float64) (string, bool) {
	off := func(name string) bool { v := sp.at(name); return v == "f" || v == "false" }
	fill, stroke := "none", "none"
	if !off("filled") {
		fill = vmlColor(sp.at("fillcolor"))
		if fill == "" {
			fill = "#ffffff"
		}
	}
	width := 1.0
	if !off("stroked") {
		stroke = vmlColor(sp.at("strokecolor"))
		if stroke == "" {
			stroke = "#000000"
		}
		if v := cssPixels(sp.at("strokeweight")); v > 0 {
			width = v
		}
	}
	if fill == "none" && stroke == "none" {
		return "", false
	}
	if sp.name == "shape" && sp.child("textbox") == nil && sp.child("imagedata") != nil {
		return "", false
	}
	paint := `fill="` + fill + `" stroke="` + stroke + `" stroke-width="` + px(width) + `"`
	half := float64(width / 2)
	iw, ih := max(w-width, 0), max(h-width, 0)
	var shape string
	switch sp.name {
	case "oval":
		shape = `<ellipse cx="` + px(round2(float64(w/2))) + `" cy="` + px(round2(float64(h/2))) + `" rx="` + px(round2(float64(iw/2))) + `" ry="` + px(round2(float64(ih/2))) + `" ` + paint + `/>`
	default:
		r := 0.0
		if sp.name == "roundrect" {
			share := 0.2
			if v, err := strconv.ParseFloat(strings.TrimSuffix(sp.at("arcsize"), "f"), 64); err == nil {
				share = v
				if strings.HasSuffix(sp.at("arcsize"), "f") {
					share = float64(v / 65536)
				}
			}
			r = float64(float64(min(iw, ih)*share) / 2)
		}
		shape = `<rect x="` + px(half) + `" y="` + px(half) + `" width="` + px(round2(iw)) + `" height="` + px(round2(ih)) + `" rx="` + px(round2(r)) + `" ` + paint + `/>`
	}
	return `<svg xmlns="http://www.w3.org/2000/svg" width="` + px(round2(w)) + `" height="` + px(round2(h)) + `" viewBox="0 0 ` + px(round2(w)) + " " + px(round2(h)) + `">` + shape + `</svg>`, true
}
