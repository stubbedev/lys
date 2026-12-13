package html

import (
	_ "embed"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/folio/raster"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// warpSamples is how many straight pieces each curve and arc of a
// warp's paths is drawn in.
const warpSamples = 96

// warpMaxChars bounds the characters of WordArt drawn.
const warpMaxChars = 1 << 10

// presetTextWarpsXML are DrawingML's preset text warps, each a custom
// geometry of the paths its text follows (ECMA-376 Part 1,
// presetTextWarpDefinitions.xml).
//
//go:embed textwarps.xml
var presetTextWarpsXML []byte

// presetTextWarps are the preset text warps' geometries by name.
var presetTextWarps = sync.OnceValue(func() map[string]*xnode {
	root, err := parseXML(presetTextWarpsXML)
	if err != nil {
		panic(fmt.Errorf("parse the preset text warps: %w", err))
	}
	out := make(map[string]*xnode, len(root.kids))
	for _, k := range root.kids {
		out[k.name] = k
	}
	return out
})

// warpPaths are the paths of the preset warp prst, its adjust values
// those of adj where it gives them, over a box w by h, as lines through
// their points; false for no preset warp, or one of no path.
func warpPaths(prst string, adj *xnode, w, h float64) ([][][2]float64, bool) {
	geom, ok := presetTextWarps()[prst]
	if !ok || prst == "textNoShape" {
		return nil, false
	}
	var out [][][2]float64
	for _, p := range customCommands(geom, adj, w, h) {
		if line := p.polyline(warpSamples); len(line) > 1 {
			out = append(out, line)
		}
	}
	return out, len(out) > 0
}

// warpRun is a run of WordArt text: its shadow, its text, its size in
// pixels, its fill, its outline and that outline's width, its weight
// and slant, and its typeface, "" for the WordArt's.
type warpRun struct {
	shadow       dmlShadow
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

// warpSVG is WordArt, its runs warped as the preset warp prst (adjusted
// by adj) says in a box w by h, as a picture, in family where a run
// names no typeface, casting the first shadow a run casts: a warp of one path lays the text along it, centred
// and shrunk to fit it, inset for the text's height; a warp of more
// bends the text's outlines between its first path and its last, the
// text stretched from end to end of them. False for no warp, or no text.
func warpSVG(prst string, adj *xnode, runs []warpRun, family string, w, h float64) (string, bool) {
	if w < 1 || h < 1 || w >= 1<<15 || h >= 1<<15 {
		return "", false
	}
	chars, largest := 0, 0.0
	var kept []warpRun
	for _, r := range runs {
		if r.text == "" || chars >= warpMaxChars {
			continue
		}
		text := []rune(r.text)
		text = text[:min(len(text), warpMaxChars-chars)]
		r.text = string(text)
		if chars > 0 {
			r.text = " " + r.text
		}
		chars += len(text)
		largest = max(largest, r.size)
		kept = append(kept, r)
	}
	if chars == 0 {
		return "", false
	}
	inset := math.Min(float64(largest*0.8), math.Min(w, h)/4)
	paths, ok := warpPaths(prst, adj, w-2*inset, h-2*inset)
	if !ok {
		return "", false
	}
	sw, sh := f2(w), f2(h)
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + sw + `" height="` + sh + `" viewBox="0 0 ` + sw + " " + sh + `">`)
	shadowed := false
	for _, r := range kept {
		if r.shadow.color != "" {
			b.WriteString(`<defs>` + dmlEffects{outer: r.shadow}.filter(0, 0, w, h) + `</defs><g filter="url(#effects)">`)
			shadowed = true
			break
		}
	}
	if len(paths) == 1 {
		alongPath(&b, paths[0], kept, family, chars, largest, inset)
	} else {
		if paths, ok = warpPaths(prst, adj, w, h); !ok {
			return "", false
		}
		envelope(&b, paths[0], paths[len(paths)-1], kept, family)
	}
	if shadowed {
		b.WriteString("</g>")
	}
	b.WriteString("</svg>")
	return b.String(), true
}

// alongPath writes text runs along the line path, offset by inset, in
// family where a run names no typeface, centred on the path, or, where
// chars characters of the largest size are longer than it, fitted to it
// from end to end.
func alongPath(b *strings.Builder, path [][2]float64, runs []warpRun, family string, chars int, largest, inset float64) {
	var d strings.Builder
	length := 0.0
	for i, p := range path {
		if i == 0 {
			d.WriteString("M")
		} else {
			d.WriteString("L")
			length += gomath.Hypot(p[0]-path[i-1][0], p[1]-path[i-1][1])
		}
		d.WriteString(f2(p[0]+inset) + " " + f2(p[1]+inset))
	}
	fit, place := "", `startOffset="50%" text-anchor="middle"`
	if float64(float64(chars)*largest)*0.6 > length {
		fit, place = ` textLength="`+f2(float64(length*0.98))+`" lengthAdjust="spacingAndGlyphs"`, `startOffset="1%" text-anchor="start"`
	}
	b.WriteString(`<path id="warp" d="` + d.String() + `" fill="none"/><text font-family="` + esc(family) + `"` + fit + `><textPath href="#warp" ` + place + `>`)
	for _, r := range runs {
		b.WriteString(r.tspan())
	}
	b.WriteString(`</textPath></text>`)
}

// envelope writes text runs bent between the lines top and bottom, in
// family where a run names no typeface: the runs' glyph outlines laid
// out on one line, each point of them put as far along both lines as it
// lies along the line of text, and as far from top to bottom as it lies
// from the text's ascent to its descent.
func envelope(b *strings.Builder, top, bottom [][2]float64, runs []warpRun, family string) {
	type placed struct {
		r     warpRun
		f     face
		x     float64
		glyph []int
		at    []float64
	}
	var line []placed
	x, ascent, descent := 0.0, 0.0, 0.0
	for _, r := range runs {
		weight, slant := 400, StyleNormal
		if r.bold {
			weight = 700
		}
		if r.italic {
			slant = StyleItalic
		}
		names := r.family
		if names == "" {
			names = family
		}
		f := styleFace(&Style{FontFamily: familyNames(names), FontWeight: weight, FontStyle: slant, FontSize: float32(r.size)}, nil)
		p := placed{r: r, f: f, x: x}
		for _, ch := range r.text {
			p.glyph = append(p.glyph, f.gid(ch))
			p.at = append(p.at, x)
			x += float64(f.advance(ch))
		}
		ascent, descent = math.Max(ascent, float64(f.ascent())), math.Max(descent, float64(f.descent()))
		line = append(line, p)
	}
	if x <= 0 || ascent+descent <= 0 {
		return
	}
	topAt, bottomAt := alongLine(top), alongLine(bottom)
	for _, p := range line {
		bent := &bender{width: x, ascent: ascent, height: ascent + descent, top: topAt, bottom: bottomAt}
		for i, gid := range p.glyph {
			outline := p.f.prog.GlyphPath(gid)
			if outline == nil {
				continue
			}
			m := raster.Concat(p.f.prog.Matrix, raster.Matrix{A: p.f.size, D: -p.f.size, E: float32(p.at[i])})
			outline.Flatten(m, 0.25, bent)
		}
		if bent.d.Len() == 0 {
			continue
		}
		b.WriteString(`<path d="` + bent.d.String() + `" fill="` + p.r.fill + `"`)
		if p.r.stroke != "" {
			b.WriteString(` stroke="` + p.r.stroke + `" stroke-width="` + f2(p.r.strokeWidth) + `"`)
		}
		b.WriteString("/>")
	}
}

// alongLine is the point a fraction of the way along line, by its
// length.
func alongLine(line [][2]float64) func(u float64) (float64, float64) {
	lengths := make([]float64, len(line))
	for i := 1; i < len(line); i++ {
		lengths[i] = lengths[i-1] + gomath.Hypot(line[i][0]-line[i-1][0], line[i][1]-line[i-1][1])
	}
	total := lengths[len(lengths)-1]
	return func(u float64) (float64, float64) {
		at := float64(math.Max(0, math.Min(1, u)) * total)
		i := max(1, sort.SearchFloat64s(lengths, at))
		if i >= len(line) || total == 0 {
			p := line[len(line)-1]
			return p[0], p[1]
		}
		span := lengths[i] - lengths[i-1]
		t := 0.0
		if span > 0 {
			t = (at - lengths[i-1]) / span
		}
		return line[i-1][0] + float64(t*(line[i][0]-line[i-1][0])), line[i-1][1] + float64(t*(line[i][1]-line[i-1][1]))
	}
}

// bender writes flattened outlines in a line of text width wide, its
// ascent above its baseline and height from top to bottom, as SVG path
// data bent between the lines top and bottom.
type bender struct {
	width, ascent, height float64
	top, bottom           func(float64) (float64, float64)
	d                     strings.Builder
}

func (b *bender) at(x, y float32) string {
	u, v := float64(x)/b.width, (float64(y)+b.ascent)/b.height
	tx, ty := b.top(u)
	bx, by := b.bottom(u)
	return f2(tx+float64(v*(bx-tx))) + " " + f2(ty+float64(v*(by-ty)))
}

func (b *bender) MoveTo(x, y float32) { b.d.WriteString("M" + b.at(x, y)) }
func (b *bender) LineTo(x, y float32) { b.d.WriteString("L" + b.at(x, y)) }
func (b *bender) Close()              { b.d.WriteString("Z") }

// familyNames are the families a CSS font-family value lists, unquoted.
func familyNames(css string) []string {
	var out []string
	for _, f := range strings.Split(css, ",") {
		if f = strings.Trim(strings.TrimSpace(f), `'"`); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// wordArt writes a shape's text that its body warps along a path (a
// WordArt), as a picture of its frame f: its runs in their size,
// weight, colour and outline, warped (warpSVG); false for a body that
// warps none.
func (c *pptx) wordArt(b *strings.Builder, part string, sp *xnode, k pptxCascade, f pptxFrame) bool {
	warp := k.bodyChild("prstTxWarp")
	svg, ok := warpSVG(warp.at("prst"), warp.child("avLst"), c.warpRuns(part, sp, k), c.th.family(c.th.minor), f.w, f.h)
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
			run.shadow = c.th.shadowOf(rp.child("effectLst").child("outerShdw"))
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
