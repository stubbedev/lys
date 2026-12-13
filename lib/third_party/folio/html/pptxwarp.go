package html

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// warpSamples is how many straight pieces a warp's path is drawn in.
const warpSamples = 64

// textWarps are the preset text warps (a:prstTxWarp) drawn as a path
// the text lies along, each a point of the path for t from 0 to 1 in a
// box w by h, for text e pixels high, kept inside the box. The warps
// that bend each glyph within an envelope rather than lay the text
// along a line are drawn as plain text.
var textWarps = map[string]func(t, w, h, e float64) (float64, float64){
	"textPlain": func(t, w, h, e float64) (float64, float64) { return float64(t * w), h/2 + float64(e*0.35) },
	"textArchUp": func(t, w, h, e float64) (float64, float64) {
		return ellipseAt(math.Pi-float64(t*math.Pi), w, h, float64(e*0.8))
	},
	"textArchDown": func(t, w, h, e float64) (float64, float64) {
		return ellipseAt(math.Pi+float64(t*math.Pi), w, h, float64(e*0.25))
	},
	"textCircle": func(t, w, h, e float64) (float64, float64) {
		return ellipseAt(math.Pi-float64(t*2*math.Pi), w, h, float64(e*0.8))
	},
	"textWave1":       wave(1, 0),
	"textWave2":       wave(1, math.Pi),
	"textDoubleWave1": wave(2, 0),
	"textSlantUp": func(t, w, h, e float64) (float64, float64) {
		return float64(t * w), h - float64(e*0.25) - float64(t*(h-e))
	},
	"textSlantDown": func(t, w, h, e float64) (float64, float64) {
		return float64(t * w), float64(e*0.75) + float64(t*(h-e))
	},
}

// ellipseAt is the point at angle a, counter-clockwise from the right,
// of the ellipse inset from the edges of a box w by h.
func ellipseAt(a, w, h, inset float64) (float64, float64) {
	rx, ry := max(w/2-inset, 1), max(h/2-inset, 1)
	return w/2 + float64(rx*gomath.Cos(a)), h/2 - float64(ry*gomath.Sin(a))
}

// wave is a warp of a sine wave of periods across the box, starting at
// phase, swinging as far as the text's height leaves room for.
func wave(periods, phase float64) func(t, w, h, e float64) (float64, float64) {
	return func(t, w, h, e float64) (float64, float64) {
		swing := max(h-e, 0) * 0.4
		return float64(t * w), h/2 + float64(e*0.35) - float64(swing*gomath.Sin(float64(float64(t*2*math.Pi)*periods)+phase))
	}
}

// wordArt writes a shape's text that its body warps along a path (a
// WordArt), as a picture of its frame f: its runs in their size,
// weight, colour and outline along the warp, centred on it and shrunk
// to fit it; false for a body that warps none, or as a warp drawn as
// plain text.
func (c *pptx) wordArt(b *strings.Builder, part string, sp *xnode, k pptxCascade, f pptxFrame) bool {
	at, ok := textWarps[k.bodyChild("prstTxWarp").at("prst")]
	if !ok || f.w < 1 || f.h < 1 {
		return false
	}
	t := c.newText(part, k)
	color, _ := c.th.drawingColor(sp.child("style").child("fontRef"))
	if color == "" {
		color = "#000000"
	}
	var runs strings.Builder
	chars, largest := 0, 0.0
	for _, p := range sp.child("txBody").all("p") {
		pPr := p.child("pPr")
		lvl, _ := strconv.Atoi(pPr.at("lvl"))
		l := append(pptxLevel{pPr}, k.levels[max(0, min(lvl, 8))]...)
		for _, r := range p.all("r") {
			text := r.child("t").content()
			if text == "" {
				continue
			}
			if chars > 0 {
				text = " " + text
			}
			chars += len([]rune(text))
			rp := l.runProps(r.child("rPr"))
			size := t.size(rp)
			largest = max(largest, size)
			runs.WriteString(c.warpRun(rp, text, size, color))
		}
	}
	if chars == 0 {
		return false
	}
	var path strings.Builder
	length := 0.0
	px0, py0 := at(0, f.w, f.h, largest)
	path.WriteString("M" + f2(px0) + " " + f2(py0))
	for i := 1; i <= warpSamples; i++ {
		x, y := at(float64(i)/warpSamples, f.w, f.h, largest)
		length += gomath.Hypot(x-px0, y-py0)
		path.WriteString("L" + f2(x) + " " + f2(y))
		px0, py0 = x, y
	}
	fit := ""
	if float64(float64(chars)*largest)*0.6 > length {
		fit = ` textLength="` + f2(float64(length*0.98)) + `" lengthAdjust="spacingAndGlyphs"`
	}
	w, h := f2(f.w), f2(f.h)
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="` + w + `" height="` + h + `" viewBox="0 0 ` + w + " " + h + `">` +
		`<path id="warp" d="` + path.String() + `" fill="none"/><text font-family="` + esc(c.th.family(c.th.minor)) + `">` +
		`<textPath href="#warp" startOffset="50%" text-anchor="middle"` + fit + `>` + runs.String() + `</textPath></text></svg>`
	c.picture(b, dmlPicture{svg: svg, bw: f.w, bh: f.h}, f)
	return true
}

// warpRun is a run of a WordArt, of run properties rp, size pixels high,
// in color where they name none.
func (c *pptx) warpRun(rp pptxLevel, text string, size float64, color string) string {
	attrs := ` font-size="` + f2(size) + `"`
	if col, _ := c.th.drawingColor(rp.child("solidFill")); col != "" {
		color = col
	}
	attrs += ` fill="` + color + `"`
	if rp.at("b") == "1" {
		attrs += ` font-weight="bold"`
	}
	if rp.at("i") == "1" {
		attrs += ` font-style="italic"`
	}
	if f := rp.child("latin").at("typeface"); f != "" {
		attrs += ` font-family="` + esc(c.th.family(f)) + `"`
	}
	if ln := rp.child("ln"); ln != nil {
		if col, _ := c.th.drawingColor(ln.child("solidFill")); col != "" {
			width := 0.75
			if v, ok := chartNumber(ln.at("w")); ok && v > 0 && v < 20*emuPerPixel {
				width = v / emuPerPixel
			}
			attrs += ` stroke="` + col + `" stroke-width="` + f2(width) + `"`
		}
	}
	return `<tspan` + attrs + `>` + esc(text) + `</tspan>`
}
