// Package metafile draws Windows Metafiles (WMF, MS-WMF) and Enhanced
// Metafiles (EMF, MS-EMF) as SVG, in pure Go: the vector pictures Office
// documents, RTF and the clipboard carry. It plays a metafile's records
// through a device context of its own (window and viewport mapping, the
// world transform, pens, brushes, fonts, text colour and alignment, the
// current position and paths) and writes each drawing record as SVG,
// bitmaps as PNG images within it.
package metafile

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The errors Draw returns wrap one of these.
var (
	// ErrFormat is data that is neither kind of metafile, or is damaged.
	ErrFormat = errors.New("metafile: not a valid metafile")
)

// Format is a kind of metafile.
type Format int

// The formats.
const (
	Unknown Format = iota
	WMF
	EMF
)

// maxRecords bounds the records a metafile is played to.
const maxRecords = 1 << 20

// maxObjects bounds a metafile's object table.
const maxObjects = 1 << 16

// maxSaved bounds the device contexts a metafile saves.
const maxSaved = 1 << 10

// maxOutput bounds the SVG a metafile draws as.
const maxOutput = 1 << 24

// ErrTooLarge is a metafile whose drawing is larger than this package
// draws.
var ErrTooLarge = errors.New("metafile: drawing too large")

// Detect reports which kind of metafile data is, by its header.
func Detect(b []byte) Format {
	switch {
	case len(b) >= 44 && le32(b) == 1 && le32(b[40:]) == 0x464D4520:
		return EMF
	case len(b) >= 22 && le32(b) == 0x9AC6CDD7:
		return WMF
	case len(b) >= 18 && (le16(b) == 1 || le16(b) == 2) && le16(b[2:]) == 9:
		return WMF
	}
	return Unknown
}

// SVG draws the metafile b as an SVG document.
func SVG(b []byte) ([]byte, error) {
	switch Detect(b) {
	case WMF:
		return playWMF(b)
	case EMF:
		return playEMF(b)
	}
	return nil, fmt.Errorf("%w: no WMF or EMF header", ErrFormat)
}

func le16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }
func le32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}

// s16 and s32 are a signed 16- or 32-bit little-endian value.
func s16(b []byte) float64 {
	v := int(le16(b))
	if v >= 1<<15 {
		v -= 1 << 16
	}
	return float64(v)
}

func s32(b []byte) float64 {
	v := int64(le32(b))
	if v >= 1<<31 {
		v -= 1 << 32
	}
	return float64(v)
}

// point is a point in logical or output units.
type point struct{ x, y float64 }

// matrix is an affine transform: x' = a x + c y + e, y' = b x + d y + f.
type matrix struct{ a, b, c, d, e, f float64 }

var identity = matrix{a: 1, d: 1}

func (m matrix) apply(p point) point {
	return point{float64(m.a*p.x) + float64(m.c*p.y) + m.e, float64(m.b*p.x) + float64(m.d*p.y) + m.f}
}

// then is m followed by n.
func (m matrix) then(n matrix) matrix {
	return matrix{
		a: float64(n.a*m.a) + float64(n.c*m.b), b: float64(n.b*m.a) + float64(n.d*m.b),
		c: float64(n.a*m.c) + float64(n.c*m.d), d: float64(n.b*m.c) + float64(n.d*m.d),
		e: float64(n.a*m.e) + float64(n.c*m.f) + n.e, f: float64(n.b*m.e) + float64(n.d*m.f) + n.f,
	}
}

// scale is how much m enlarges a length, the root of its determinant.
func (m matrix) scale() float64 {
	return math.Sqrt(math.Abs(float64(m.a*m.d) - float64(m.b*m.c)))
}

// pen is a pen object: its style (PS_*), width in logical units and
// colour, "" for none.
type pen struct {
	style int
	width float64
	color string
}

// brush is a brush object: its colour, "" for a null brush.
type brush struct{ color string }

// font is a font object.
type font struct {
	height, escapement    float64
	weight                int
	italic, under, strike bool
	face                  string
}

// object is an entry of the object table.
type object struct {
	kind  int
	pen   pen
	brush brush
	font  font
}

// The kinds of object.
const (
	objPen = iota + 1
	objBrush
	objFont
	objOther
)

// dc is the device context records draw through.
type dc struct {
	winOrg, winExt, vpOrg, vpExt point
	mapMode                      int
	world                        matrix
	pen                          pen
	brush                        brush
	font                         font
	text, bk                     string
	bkOpaque                     bool
	align                        int
	fill                         string
	cur                          point
}

// The map modes (MM_*).
const (
	mmText        = 1
	mmLoMetric    = 2
	mmHiMetric    = 3
	mmLoEnglish   = 4
	mmHiEnglish   = 5
	mmTwips       = 6
	mmIsotropic   = 7
	mmAnisotropic = 8
)

// player plays records into SVG.
type player struct {
	// logical draws in logical units, the picture's own: a WMF's, whose
	// view box is its window or bounds.
	logical bool
	dc      dc
	saved   []dc
	objects []*object
	out     strings.Builder
	path    strings.Builder
	inPath  bool
}

func newPlayer() *player {
	return &player{dc: dc{
		winExt: point{1, 1}, vpExt: point{1, 1}, mapMode: mmText, world: identity,
		pen: pen{color: "#000000", width: 1}, brush: brush{color: "#ffffff"}, text: "#000000", bk: "#ffffff",
		bkOpaque: true, fill: "evenodd", font: font{height: 12, face: "sans-serif", weight: 400},
	}}
}

// transform is the mapping from logical units to output units: the world
// transform, then the window to the viewport.
func (p *player) transform() matrix {
	d := p.dc
	if p.logical {
		return d.world
	}
	sx, sy := 1.0, 1.0
	switch d.mapMode {
	case mmIsotropic, mmAnisotropic:
		if d.winExt.x != 0 && d.winExt.y != 0 {
			sx, sy = d.vpExt.x/d.winExt.x, d.vpExt.y/d.winExt.y
		}
		if d.mapMode == mmIsotropic {
			s := math.Min(math.Abs(sx), math.Abs(sy))
			sx, sy = math.Copysign(s, sx), math.Copysign(s, sy)
		}
	case mmLoMetric:
		sx, sy = 96/254.0, -96/254.0
	case mmHiMetric:
		sx, sy = 96/2540.0, -96/2540.0
	case mmLoEnglish:
		sx, sy = 0.96, -0.96
	case mmHiEnglish:
		sx, sy = 0.096, -0.096
	case mmTwips:
		sx, sy = 96/1440.0, -96/1440.0
	}
	window := matrix{a: sx, d: sy, e: float64(-d.winOrg.x*sx) + d.vpOrg.x, f: float64(-d.winOrg.y*sy) + d.vpOrg.y}
	return d.world.then(window)
}

// pt is a logical point in output units.
func (p *player) pt(x, y float64) point { return p.transform().apply(point{x, y}) }

// num writes a number for SVG, to two decimals.
func num(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "0"
	}
	return strconv.FormatFloat(float64(math.Round(float64(v*100))/100), 'f', -1, 64)
}

// paint is the fill and stroke attributes of the current brush and pen,
// none for either where filled or stroked is false.
func (p *player) paint(filled, stroked bool) string {
	fill := "none"
	if filled && p.dc.brush.color != "" {
		fill = p.dc.brush.color
	}
	var b strings.Builder
	b.WriteString(`fill="` + fill + `" fill-rule="` + p.dc.fill + `"`)
	if stroked && p.dc.pen.color != "" && p.dc.pen.style != 5 {
		w := float64(p.dc.pen.width * p.transform().scale())
		if w < 1 {
			w = 1
		}
		b.WriteString(` stroke="` + p.dc.pen.color + `" stroke-width="` + num(w) + `" stroke-linejoin="round"`)
		switch p.dc.pen.style & 0x0F {
		case 1:
			b.WriteString(` stroke-dasharray="` + num(float64(3*w)) + " " + num(w) + `"`)
		case 2:
			b.WriteString(` stroke-dasharray="` + num(w) + " " + num(w) + `"`)
		case 3:
			b.WriteString(` stroke-dasharray="` + num(float64(3*w)) + " " + num(w) + " " + num(w) + " " + num(w) + `"`)
		case 4:
			b.WriteString(` stroke-dasharray="` + num(float64(3*w)) + " " + num(w) + " " + num(w) + " " + num(w) + " " + num(w) + " " + num(w) + `"`)
		}
		return b.String()
	}
	b.WriteString(` stroke="none"`)
	return b.String()
}

// pathData is subpaths as SVG path data, each closed when close is set.
func pathData(subpaths [][]point, close bool) string {
	var b strings.Builder
	for _, ps := range subpaths {
		for i, q := range ps {
			if i == 0 {
				b.WriteString("M" + num(q.x) + " " + num(q.y))
				continue
			}
			b.WriteString("L" + num(q.x) + " " + num(q.y))
		}
		if close && len(ps) > 0 {
			b.WriteByte('Z')
		}
	}
	return b.String()
}

// poly draws polylines or polygons of logical points: into the open path
// when one is being recorded, else as SVG.
func (p *player) poly(subpaths [][]point, closed bool) {
	out := make([][]point, len(subpaths))
	for i, ps := range subpaths {
		out[i] = make([]point, len(ps))
		for k, q := range ps {
			out[i][k] = p.pt(q.x, q.y)
		}
	}
	d := pathData(out, closed)
	if p.inPath {
		p.path.WriteString(d)
		return
	}
	p.out.WriteString(`<path d="` + d + `" ` + p.paint(closed, true) + "/>")
}

// rect draws a rectangle of logical corners, its corners rounded by rx
// and ry logical units.
func (p *player) rect(l, t, r, b, rx, ry float64) {
	if p.inPath {
		p.poly([][]point{{{l, t}, {r, t}, {r, b}, {l, b}}}, true)
		return
	}
	m := p.transform()
	if m.b != 0 || m.c != 0 {
		p.poly([][]point{{{l, t}, {r, t}, {r, b}, {l, b}}}, true)
		return
	}
	a, z := m.apply(point{l, t}), m.apply(point{r, b})
	x, y := math.Min(a.x, z.x), math.Min(a.y, z.y)
	w, h := math.Abs(z.x-a.x), math.Abs(z.y-a.y)
	round := ""
	if rx > 0 || ry > 0 {
		round = ` rx="` + num(float64(math.Abs(float64(rx*m.a))/2)) + `" ry="` + num(float64(math.Abs(float64(ry*m.d))/2)) + `"`
	}
	p.out.WriteString(`<rect x="` + num(x) + `" y="` + num(y) + `" width="` + num(w) + `" height="` + num(h) + `"` + round + " " + p.paint(true, true) + "/>")
}

// ellipse draws the ellipse in a logical rectangle.
func (p *player) ellipse(l, t, r, b float64) {
	start := point{r, float64((t + b) / 2)}
	p.arc(l, t, r, b, start, start, 'e')
}

// arc draws an arc of the ellipse in a logical rectangle from the radial
// at start to the radial at end, counterclockwise as GDI draws it: as an
// open arc (a), a pie closed to the centre (p), a chord closed across
// (c), or a whole ellipse (e).
func (p *player) arc(l, t, r, b float64, start, end point, kind byte) {
	cx, cy := float64((l+r)/2), float64((t+b)/2)
	rx, ry := float64(math.Abs(r-l)/2), float64(math.Abs(b-t)/2)
	if rx == 0 || ry == 0 {
		return
	}
	at := func(q point) float64 { return gomath.Atan2(float64((q.y-cy)/ry), float64((q.x-cx)/rx)) }
	a0, a1 := at(start), at(end)
	sweep := a0 - a1
	for sweep <= 0 {
		sweep += 2 * math.Pi
	}
	if kind == 'e' {
		sweep = 2 * math.Pi
	}
	steps := max(int(math.Ceil(float64(sweep/(math.Pi/16)))), 2)
	var ps []point
	if kind == 'p' {
		ps = append(ps, point{cx, cy})
	}
	for i := range steps + 1 {
		a := a0 - float64(float64(sweep*float64(i))/float64(steps))
		ps = append(ps, point{cx + float64(rx*gomath.Cos(a)), cy + float64(ry*gomath.Sin(a))})
	}
	p.poly([][]point{ps}, kind != 'a')
}

// text draws a string at a logical point in the current font, colour and
// alignment, its background opaque when the mode says.
func (p *player) textOut(x, y float64, s string) {
	if s == "" {
		return
	}
	m := p.transform()
	at := m.apply(point{x, y})
	if p.dc.align&1 != 0 {
		at = m.apply(p.dc.cur)
	}
	f := p.dc.font
	size := math.Abs(float64(f.height * m.scale()))
	if size == 0 {
		size = 12
	}
	if f.height > 0 {
		size = float64(size * 0.85)
	}
	switch {
	case p.dc.align&24 == 24:
	case p.dc.align&8 != 0:
		at.y -= float64(size * 0.2)
	default:
		at.y += float64(size * 0.8)
	}
	anchor := "start"
	switch p.dc.align & 6 {
	case 6:
		anchor = "middle"
	case 2:
		anchor = "end"
	}
	var b strings.Builder
	b.WriteString(`<text x="` + num(at.x) + `" y="` + num(at.y) + `" font-family="` + escAttr(f.face) + `" font-size="` + num(size) + `" fill="` + p.dc.text + `" text-anchor="` + anchor + `" xml:space="preserve"`)
	if f.weight >= 600 {
		b.WriteString(` font-weight="bold"`)
	}
	if f.italic {
		b.WriteString(` font-style="italic"`)
	}
	switch {
	case f.under && f.strike:
		b.WriteString(` text-decoration="underline line-through"`)
	case f.under:
		b.WriteString(` text-decoration="underline"`)
	case f.strike:
		b.WriteString(` text-decoration="line-through"`)
	}
	if f.escapement != 0 {
		b.WriteString(` transform="rotate(` + num(float64(-f.escapement/10)) + " " + num(at.x) + " " + num(at.y) + `)"`)
	}
	b.WriteString(">" + escText(s) + "</text>")
	p.out.WriteString(b.String())
}

// escAttr and escText escape a value for an attribute and for text.
func escAttr(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func escText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' {
			return -1
		}
		return r
	}, s)
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// colorRef is a COLORREF (red, green, blue, reserved) as CSS.
func colorRef(b []byte) string {
	return "#" + hex2(b[0]) + hex2(b[1]) + hex2(b[2])
}

func hex2(v byte) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[v>>4], digits[v&15]})
}

// put places an object in the first free slot of the table (WMF) or at
// index i (EMF), refusing a table past maxObjects.
func (p *player) put(i int, o *object) {
	if i < 0 {
		for k, v := range p.objects {
			if v == nil {
				p.objects[k] = o
				return
			}
		}
		if len(p.objects) < maxObjects {
			p.objects = append(p.objects, o)
		}
		return
	}
	if i >= maxObjects {
		return
	}
	for len(p.objects) <= i {
		p.objects = append(p.objects, nil)
	}
	p.objects[i] = o
}

// sel selects object i into the device context.
func (p *player) sel(i int) {
	if i < 0 || i >= len(p.objects) || p.objects[i] == nil {
		return
	}
	o := p.objects[i]
	switch o.kind {
	case objPen:
		p.dc.pen = o.pen
	case objBrush:
		p.dc.brush = o.brush
	case objFont:
		p.dc.font = o.font
	}
}

// stock selects a stock object (EMF's 0x80000000 + n).
func (p *player) stock(n int) {
	switch n {
	case 0:
		p.dc.brush = brush{color: "#ffffff"}
	case 1:
		p.dc.brush = brush{color: "#c0c0c0"}
	case 2:
		p.dc.brush = brush{color: "#808080"}
	case 3:
		p.dc.brush = brush{color: "#404040"}
	case 4:
		p.dc.brush = brush{color: "#000000"}
	case 5:
		p.dc.brush = brush{}
	case 6:
		p.dc.pen = pen{color: "#ffffff", width: 1}
	case 7:
		p.dc.pen = pen{color: "#000000", width: 1}
	case 8:
		p.dc.pen = pen{style: 5}
	case 10, 11, 12, 13, 14, 16, 17:
		p.dc.font = font{height: 12, face: "sans-serif", weight: 400}
	}
}

// document is the SVG document of what was drawn, w by h pixels, its
// drawing's coordinates spanning view.
func (p *player) document(w, h float64, view [4]float64) []byte {
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + num(w) + `" height="` + num(h) + `" viewBox="` +
		num(view[0]) + " " + num(view[1]) + " " + num(view[2]) + " " + num(view[3]) + `" preserveAspectRatio="none">`)
	b.WriteString(p.out.String())
	b.WriteString("</svg>")
	return []byte(b.String())
}

// save saves the device context, up to maxSaved of them; a save past
// them is ignored, as is its restore's not finding it.
func (p *player) save() {
	if len(p.saved) < maxSaved {
		p.saved = append(p.saved, p.dc)
	}
}
