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

// warpRun is a run of WordArt text: its text, its size in pixels, its
// fill, its outline and that outline's width, its weight and slant, and
// its typeface, "" for the WordArt's.
type warpRun struct {
	text         string
	size         float64
	fill, stroke string
	strokeWidth  float64
	bold, italic bool
	family       string
}

// tspan is the run as an SVG text span.
func (r warpRun) tspan() string {
	attrs := ` font-size="` + f2(r.size) + `" fill="` + r.fill + `"`
	if r.bold {
		attrs += ` font-weight="bold"`
	}
	if r.italic {
		attrs += ` font-style="italic"`
	}
	if r.family != "" {
		attrs += ` font-family="` + esc(r.family) + `"`
	}
	if r.stroke != "" {
		attrs += ` stroke="` + r.stroke + `" stroke-width="` + f2(r.strokeWidth) + `"`
	}
	return `<tspan` + attrs + `>` + esc(r.text) + `</tspan>`
}

// warpSVG is WordArt, its runs laid along the path of the preset warp
// prst in a box w by h, as a picture: centred on the path and shrunk to
// fit it, in family where a run names no typeface of its own; false for
// a warp drawn as plain text, or no text.
func warpSVG(prst string, runs []warpRun, family string, w, h float64) (string, bool) {
	at, ok := textWarps[prst]
	if !ok || w < 1 || h < 1 {
		return "", false
	}
	var spans strings.Builder
	chars, largest := 0, 0.0
	for _, r := range runs {
		if r.text == "" {
			continue
		}
		if chars > 0 {
			r.text = " " + r.text
		}
		chars += len([]rune(r.text))
		largest = max(largest, r.size)
		spans.WriteString(r.tspan())
	}
	if chars == 0 {
		return "", false
	}
	var path strings.Builder
	length := 0.0
	px0, py0 := at(0, w, h, largest)
	path.WriteString("M" + f2(px0) + " " + f2(py0))
	for i := 1; i <= warpSamples; i++ {
		x, y := at(float64(i)/warpSamples, w, h, largest)
		length += gomath.Hypot(x-px0, y-py0)
		path.WriteString("L" + f2(x) + " " + f2(y))
		px0, py0 = x, y
	}
	fit := ""
	if float64(float64(chars)*largest)*0.6 > length {
		fit = ` textLength="` + f2(float64(length*0.98)) + `" lengthAdjust="spacingAndGlyphs"`
	}
	sw, sh := f2(w), f2(h)
	return `<svg xmlns="http://www.w3.org/2000/svg" width="` + sw + `" height="` + sh + `" viewBox="0 0 ` + sw + " " + sh + `">` +
		`<path id="warp" d="` + path.String() + `" fill="none"/><text font-family="` + esc(family) + `">` +
		`<textPath href="#warp" startOffset="50%" text-anchor="middle"` + fit + `>` + spans.String() + `</textPath></text></svg>`, true
}

// wordArt writes a shape's text that its body warps along a path (a
// WordArt), as a picture of its frame f: its runs in their size,
// weight, colour and outline along the warp (warpSVG); false for a body
// that warps none, or as a warp drawn as plain text.
func (c *pptx) wordArt(b *strings.Builder, part string, sp *xnode, k pptxCascade, f pptxFrame) bool {
	svg, ok := warpSVG(k.bodyChild("prstTxWarp").at("prst"), c.warpRuns(part, sp, k), c.th.family(c.th.minor), f.w, f.h)
	if !ok {
		return false
	}
	c.picture(b, dmlPicture{svg: svg, bw: f.w, bh: f.h}, f)
	return true
}

// warpRuns are the runs of a shape's DrawingML text under cascade k, in
// its style's font colour where they name none.
func (c *pptx) warpRuns(part string, sp *xnode, k pptxCascade) []warpRun {
	t := c.newText(part, k)
	color, _ := c.th.drawingColor(sp.child("style").child("fontRef"))
	if color == "" {
		color = "#000000"
	}
	var out []warpRun
	for _, p := range sp.child("txBody").all("p") {
		pPr := p.child("pPr")
		lvl, _ := strconv.Atoi(pPr.at("lvl"))
		l := append(pptxLevel{pPr}, k.levels[max(0, min(lvl, 8))]...)
		for _, r := range p.all("r") {
			rp := l.runProps(r.child("rPr"))
			run := warpRun{text: r.child("t").content(), size: t.size(rp), fill: color, bold: rp.at("b") == "1", italic: rp.at("i") == "1"}
			if col, _ := c.th.drawingColor(rp.child("solidFill")); col != "" {
				run.fill = col
			}
			if f := rp.child("latin").at("typeface"); f != "" {
				run.family = c.th.family(f)
			}
			run.stroke, run.strokeWidth = c.th.textOutline(rp.child("ln"))
			out = append(out, run)
		}
	}
	return out
}

// textOutline is the colour and width of a text outline (a:ln, w14's
// textOutline), "" for none: its solid fill, three quarters of a pixel
// wide where it says no width, within 20 pixels.
func (t ooxmlTheme) textOutline(ln *xnode) (string, float64) {
	col, _ := t.drawingColor(ln.child("solidFill"))
	if col == "" {
		return "", 0
	}
	width := 0.75
	if v, ok := chartNumber(ln.at("w")); ok && v > 0 && v < 20*emuPerPixel {
		width = v / emuPerPixel
	}
	return col, width
}
