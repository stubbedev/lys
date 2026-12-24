package metafile

import (
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/hexcolor"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/lib/urischeme"
)

// emrComment is the EMF record EMF+ records travel in, after the
// "EMF+" identifier.
const (
	emrComment = 70
	emfPlusTag = 0x2B464D45
)

// The EMF+ records drawn (MS-EMFPLUS 2.1.1.1).
const (
	epHeader            = 0x4001
	epEOF               = 0x4002
	epGetDC             = 0x4004
	epObject            = 0x4008
	epClear             = 0x4009
	epFillRects         = 0x400A
	epDrawRects         = 0x400B
	epFillPolygon       = 0x400C
	epDrawLines         = 0x400D
	epFillEllipse       = 0x400E
	epDrawEllipse       = 0x400F
	epFillPie           = 0x4010
	epDrawPie           = 0x4011
	epDrawArc           = 0x4012
	epFillRegion        = 0x4013
	epFillPath          = 0x4014
	epDrawPath          = 0x4015
	epFillClosedCurve   = 0x4016
	epDrawClosedCurve   = 0x4017
	epDrawCurve         = 0x4018
	epDrawBeziers       = 0x4019
	epDrawImage         = 0x401A
	epDrawImagePoints   = 0x401B
	epDrawString        = 0x401C
	epSave              = 0x4025
	epRestore           = 0x4026
	epBeginContainer    = 0x4027
	epBeginContainerNP  = 0x4028
	epEndContainer      = 0x4029
	epSetWorldTransform = 0x402A
	epResetWorld        = 0x402B
	epMultiplyWorld     = 0x402C
	epTranslateWorld    = 0x402D
	epScaleWorld        = 0x402E
	epRotateWorld       = 0x402F
	epSetPageTransform  = 0x4030
	epResetClip         = 0x4031
	epSetClipRect       = 0x4032
	epSetClipPath       = 0x4033
	epSetClipRegion     = 0x4034
	epDrawDriverString  = 0x4036
)

// The kinds of EMF+ object (ObjectType).
const (
	eoBrush  = 1
	eoPen    = 2
	eoPath   = 3
	eoRegion = 4
	eoImage  = 5
	eoFont   = 6
	eoFormat = 7
)

// plusObject is an EMF+ object: its kind and its data; a large object
// gathers its continued parts.
type plusObject struct {
	kind int
	data []byte
}

// plusState is the EMF+ graphics state saved and restored: the world
// transform, the page unit and scale, and the clip.
type plusState struct {
	world matrix
	unit  int
	scale float64
	clip  []string
}

// plus is an EMF+ player's state: whether the file draws from its EMF+
// records (which then mute the EMF drawing records but for those a
// GetDC lets through), the reference resolution, the graphics state,
// the objects and the saved states.
type plus struct {
	on, getDC  bool
	dpiX, dpiY float64
	state      plusState
	objects    map[int]*plusObject
	saved      map[uint32]plusState
	pending    *plusObject
	pendingID  int
}

// f32 reads a float32.
func f32(b []byte) float64 { return float64(math.Float32frombits(le32(b))) }

// argb is an EMF+ ARGB colour (blue, green, red, alpha) as CSS and its
// opacity.
func argb(b []byte) (string, float64) {
	return hexcolor.RGB(b[2], b[1], b[0]).String(), float64(float64(b[3]) / 255)
}

// plusComment plays the EMF+ records of an EMF comment.
func (p *player) plusComment(r []byte) {
	if len(r) < 8 || le32(r[4:]) != emfPlusTag {
		return
	}
	p.plus.getDC = false
	recs := r[8:]
	for at, n := 0, 0; at+12 <= len(recs) && n < maxRecords; n++ {
		kind, flags, size, dataSize := le16(recs[at:]), le16(recs[at+2:]), int(le32(recs[at+4:])), int(le32(recs[at+8:]))
		if size < 12 || at+size > len(recs) || dataSize > size-12 {
			return
		}
		p.plusRecord(kind, flags, recs[at+12:at+12+dataSize])
		at += size
	}
}

// matrix is the EMF+ transform from world units to device units: the
// world transform, then the page unit at the reference resolution and
// the page scale.
func (pl *plus) matrix() matrix {
	s := pl.state.scale
	if s == 0 {
		s = 1
	}
	ux, uy := 1.0, 1.0
	switch pl.state.unit {
	case 3:
		ux, uy = float64(pl.dpiX/72), float64(pl.dpiY/72)
	case 4:
		ux, uy = pl.dpiX, pl.dpiY
	case 5:
		ux, uy = float64(pl.dpiX/300), float64(pl.dpiY/300)
	case 6:
		ux, uy = float64(pl.dpiX/25.4), float64(pl.dpiY/25.4)
	}
	return pl.state.world.then(matrix{a: float64(ux * s), d: float64(uy * s)})
}

// plusPoints reads n points, compressed (16-bit integers) or not (floats).
func plusPoints(b []byte, n int, compressed bool) []point {
	size := 8
	if compressed {
		size = 4
	}
	if n < 0 || n*size > len(b) {
		return nil
	}
	ps := make([]point, n)
	for i := range ps {
		if compressed {
			ps[i] = point{s16(b[4*i:]), s16(b[4*i+2:])}
		} else {
			ps[i] = point{f32(b[8*i:]), f32(b[8*i+4:])}
		}
	}
	return ps
}

// rectPoints is a rectangle's corners.
func rectPoints(x, y, w, h float64) []point {
	return []point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}
}

// plusRect reads a rectangle, compressed or not.
func plusRect(b []byte, compressed bool) ([4]float64, bool) {
	ps := plusPoints(b, 2, compressed)
	if ps == nil {
		return [4]float64{}, false
	}
	return [4]float64{ps[0].x, ps[0].y, ps[1].x, ps[1].y}, true
}

// device is world points in device units.
func (p *player) device(subs [][]point) [][]point {
	m := p.plus.matrix()
	out := make([][]point, len(subs))
	for i, ps := range subs {
		out[i] = make([]point, len(ps))
		for k, q := range ps {
			out[i][k] = m.apply(q)
		}
	}
	return out
}

// plusFill is the fill attributes of brush id, or of the ARGB colour id
// is when solid is set.
func (p *player) plusFill(id uint32, solid bool) string {
	if solid {
		c, a := argb(binary.LittleEndian.AppendUint32(nil, id))
		return `fill="` + c + `" fill-opacity="` + num(a) + `"`
	}
	o := p.plus.objects[int(id)]
	if o == nil || o.kind != eoBrush {
		return `fill="none"`
	}
	return p.brushFill(o.data)
}

// brushFill is the fill attributes of an EmfPlusBrush: a solid colour, a
// hatch, a linear gradient along its rectangle, or a texture's or path
// gradient's first colour.
func (p *player) brushFill(b []byte) string {
	if len(b) < 12 {
		return `fill="none"`
	}
	data := b[8:]
	switch le32(b[4:]) {
	case 0:
		c, a := argb(data)
		return `fill="` + c + `" fill-opacity="` + num(a) + `"`
	case 1:
		if len(data) < 12 {
			return `fill="none"`
		}
		fore, _ := argb(data[4:])
		back, _ := argb(data[8:])
		was, bk := p.dc.bkOpaque, p.dc.bk
		p.dc.bkOpaque, p.dc.bk = true, back
		hatch := map[uint32]int{0: 0, 1: 1, 2: 2, 3: 3, 4: 4, 5: 5}[le32(data)]
		br := p.hatchBrush(hatch, fore)
		p.dc.bkOpaque, p.dc.bk = was, bk
		return `fill="url(#` + br.pattern + `)"`
	case 4:
		if len(data) < 32 {
			return `fill="none"`
		}
		r := [4]float64{f32(data[8:]), f32(data[12:]), f32(data[16:]), f32(data[20:])}
		c0, a0 := argb(data[24:])
		c1, a1 := argb(data[28:])
		m := p.plus.matrix()
		s, e := m.apply(point{r[0], r[1]}), m.apply(point{r[0] + r[2], r[1]})
		id := p.id("g")
		p.defs.WriteString(`<linearGradient id="` + id + `" gradientUnits="userSpaceOnUse" x1="` + num(s.x) + `" y1="` + num(s.y) + `" x2="` + num(e.x) + `" y2="` + num(e.y) +
			`"><stop offset="0" stop-color="` + c0 + `" stop-opacity="` + num(a0) + `"/><stop offset="1" stop-color="` + c1 + `" stop-opacity="` + num(a1) + `"/></linearGradient>`)
		return `fill="url(#` + id + `)"`
	case 3:
		if len(data) < 8 {
			return `fill="none"`
		}
		c, a := argb(data[4:])
		return `fill="` + c + `" fill-opacity="` + num(a) + `"`
	}
	return `fill="#808080"`
}

// pen is the stroke attributes of pen object id: its brush's colour and
// its width in device units, at least one, dashed as its line style says.
func (p *player) plusStroke(id int) string {
	o := p.plus.objects[id]
	if o == nil || o.kind != eoPen || len(o.data) < 20 {
		return `stroke="none"`
	}
	d := o.data[8:]
	flags := le32(d)
	width := f32(d[8:])
	at := 12
	style := 0
	skip := []struct {
		bit  uint32
		size int
	}{{0x1, 24}, {0x2, 4}, {0x4, 4}, {0x8, 4}, {0x10, 4}}
	for _, s := range skip {
		if flags&s.bit != 0 {
			at += s.size
		}
	}
	if flags&0x20 != 0 && at+4 <= len(d) {
		style = int(le32(d[at:]))
		at += 4
	}
	for _, s := range []struct {
		bit  uint32
		size int
	}{{0x40, 4}, {0x80, 4}} {
		if flags&s.bit != 0 {
			at += s.size
		}
	}
	if flags&0x100 != 0 && at+4 <= len(d) {
		at += 4 + 4*int(le32(d[at:]))
	}
	if flags&0x200 != 0 {
		at += 4
	}
	if flags&0x400 != 0 && at+4 <= len(d) {
		at += 4 + 4*int(le32(d[at:]))
	}
	for _, bit := range []uint32{0x800, 0x1000} {
		if flags&bit != 0 && at+4 <= len(d) {
			at += 4 + int(le32(d[at:]))
		}
	}
	fill := `fill="#000000"`
	if at >= 0 && at < len(d) {
		fill = p.brushFill(d[at:])
	}
	color := strings.Replace(strings.Replace(fill, "fill-opacity", "stroke-opacity", 1), "fill=", "stroke=", 1)
	w := float64(width * p.plus.matrix().scale())
	if w < 1 {
		w = 1
	}
	out := color + ` stroke-width="` + num(w) + `" stroke-linejoin="round"`
	switch style {
	case 1:
		out += ` stroke-dasharray="` + num(float64(3*w)) + " " + num(w) + `"`
	case 2:
		out += ` stroke-dasharray="` + num(w) + " " + num(w) + `"`
	case 3:
		out += ` stroke-dasharray="` + num(float64(3*w)) + " " + num(w) + " " + num(w) + " " + num(w) + `"`
	}
	return out
}

// shape draws subpaths in world units, filled and stroked as given.
func (p *player) shape(subs [][]point, closed bool, fill, stroke string) {
	p.emitPlus(`<path d="` + pathData(p.device(subs), closed) + `" ` + fill + ` fill-rule="evenodd" ` + stroke + "/>")
}

// emitPlus writes an element drawn from EMF+ records, in the EMF+ clip.
func (p *player) emitPlus(s string) {
	clip := p.dc.clip
	p.dc.clip = p.plus.state.clip
	p.emit(s)
	p.dc.clip = clip
}

// ellipsePoints flattens the arc of the ellipse in a rectangle from
// start degrees through sweep degrees, clockwise for a positive sweep as
// GDI+ measures it, from the centre when pie is set.
func ellipsePoints(r [4]float64, start, sweep float64, pie bool) []point {
	cx, cy, rx, ry := r[0]+float64(r[2]/2), r[1]+float64(r[3]/2), float64(r[2]/2), float64(r[3]/2)
	steps := max(int(math.Ceil(math.Abs(float64(sweep/11.25)))), 2)
	var ps []point
	if pie {
		ps = append(ps, point{cx, cy})
	}
	for i := range steps + 1 {
		a := float64(float64(float64(start+float64(float64(sweep*float64(i))/float64(steps)))*math.Pi) / 180)
		ps = append(ps, point{cx + float64(rx*gomath.Cos(a)), cy + float64(ry*gomath.Sin(a))})
	}
	return ps
}

// plusPath reads an EmfPlusPath object: its subpaths, from its points and
// their types (start, line, Bézier; a closing flag closing the subpath).
func plusPath(b []byte) ([][]point, bool) {
	if len(b) < 12 {
		return nil, false
	}
	n, flags := int(le32(b[4:])), le16(b[8:])
	if flags&0x0800 != 0 {
		return nil, false
	}
	ps := plusPoints(b[12:], n, flags&0x4000 != 0)
	size := 8
	if flags&0x4000 != 0 {
		size = 4
	}
	types := 12 + size*n
	if ps == nil || types+n > len(b) {
		return nil, false
	}
	var subs [][]point
	var cur []point
	closed := false
	for i := 0; i < n; i++ {
		t := b[types+i]
		switch t & 0x07 {
		case 0:
			if len(cur) > 1 {
				subs = append(subs, cur)
			}
			cur = []point{ps[i]}
		case 1:
			cur = append(cur, ps[i])
		case 3:
			if i+2 < n && len(cur) > 0 {
				cur = append(cur, beziers(cur[len(cur)-1], ps[i:i+3])[1:]...)
				i += 2
				t = b[types+i]
			}
		}
		if t&0x80 != 0 && len(cur) > 0 {
			cur = append(cur, cur[0])
			closed = true
		}
	}
	if len(cur) > 1 {
		subs = append(subs, cur)
	}
	return subs, closed
}

// cardinal is a cardinal spline through points of tension t, as Bézier
// segments flattened, closed when closed is set.
func cardinal(ps []point, t float64, closed bool) []point {
	n := len(ps)
	if n < 2 {
		return ps
	}
	at := func(i int) point {
		if closed {
			return ps[(i+n)%n]
		}
		return ps[max(0, min(i, n-1))]
	}
	segs := n - 1
	if closed {
		segs = n
	}
	out := []point{ps[0]}
	k := float64(t / 3)
	for i := range segs {
		p0, p1, p2, p3 := at(i-1), at(i), at(i+1), at(i+2)
		c1 := point{p1.x + float64(k*(p2.x-p0.x)), p1.y + float64(k*(p2.y-p0.y))}
		c2 := point{p2.x - float64(k*(p3.x-p1.x)), p2.y - float64(k*(p3.y-p1.y))}
		out = append(out, beziers(out[len(out)-1], []point{c1, c2, p2})[1:]...)
	}
	return out
}

// plusRecord plays one EMF+ record.
func (p *player) plusRecord(kind, flags uint16, d []byte) {
	pl := &p.plus
	compressed := flags&0x4000 != 0
	solid := flags&0x8000 != 0
	u32 := func(at int) uint32 {
		if at+4 > len(d) {
			return 0
		}
		return le32(d[at:])
	}
	switch kind {
	case epHeader:
		pl.on = true
		if len(d) >= 16 {
			pl.dpiX, pl.dpiY = float64(u32(8)), float64(u32(12))
		}
		if pl.dpiX <= 0 || pl.dpiY <= 0 {
			pl.dpiX, pl.dpiY = 96, 96
		}
	case epGetDC:
		pl.getDC = true
	case epObject:
		p.plusObject(flags, d)
	case epClear:
		if len(d) >= 4 {
			c, a := argb(d)
			v := p.view
			p.emitPlus(`<rect x="` + num(v[0]) + `" y="` + num(v[1]) + `" width="` + num(v[2]) + `" height="` + num(v[3]) + `" fill="` + c + `" fill-opacity="` + num(a) + `"/>`)
		}
	case epFillRects, epDrawRects:
		at, fill, stroke := 4, "", `stroke="none"`
		if kind == epFillRects {
			fill = p.plusFill(u32(0), solid)
		} else {
			at, fill, stroke = 0, `fill="none"`, p.plusStroke(int(flags&0xFF))
		}
		n := int(u32(at))
		size := 16
		if compressed {
			size = 8
		}
		var subs [][]point
		for i := 0; i < n && at+4+size*(i+1) <= len(d); i++ {
			if r, ok := plusRect(d[at+4+size*i:], compressed); ok {
				subs = append(subs, rectPoints(r[0], r[1], r[2], r[3]))
			}
		}
		if len(subs) > 0 {
			p.shape(subs, true, fill, stroke)
		}
	case epFillPolygon:
		n := int(u32(4))
		if ps := plusPoints(d[min(8, len(d)):], n, compressed); len(ps) > 1 {
			p.shape([][]point{ps}, true, p.plusFill(u32(0), solid), `stroke="none"`)
		}
	case epDrawLines:
		n := int(u32(0))
		if ps := plusPoints(d[min(4, len(d)):], n, compressed); len(ps) > 1 {
			p.shape([][]point{ps}, flags&0x2000 != 0, `fill="none"`, p.plusStroke(int(flags&0xFF)))
		}
	case epDrawBeziers:
		n := int(u32(0))
		if ps := plusPoints(d[min(4, len(d)):], n, compressed); len(ps) > 1 {
			p.shape([][]point{beziers(ps[0], ps[1:])}, false, `fill="none"`, p.plusStroke(int(flags&0xFF)))
		}
	case epDrawCurve:
		if len(d) >= 16 {
			tension, n := f32(d), int(u32(12))
			if ps := plusPoints(d[16:], n, compressed); len(ps) > 1 {
				p.shape([][]point{cardinal(ps, tension, false)}, false, `fill="none"`, p.plusStroke(int(flags&0xFF)))
			}
		}
	case epDrawClosedCurve, epFillClosedCurve:
		at, fill, stroke := 0, `fill="none"`, p.plusStroke(int(flags&0xFF))
		if kind == epFillClosedCurve {
			at, fill, stroke = 4, p.plusFill(u32(0), solid), `stroke="none"`
		}
		if len(d) >= at+8 {
			tension, n := f32(d[at:]), int(u32(at+4))
			if ps := plusPoints(d[at+8:], n, compressed); len(ps) > 2 {
				p.shape([][]point{cardinal(ps, tension, true)}, true, fill, stroke)
			}
		}
	case epFillEllipse, epDrawEllipse:
		at, fill, stroke := 4, p.plusFill(u32(0), solid), `stroke="none"`
		if kind == epDrawEllipse {
			at, fill, stroke = 0, `fill="none"`, p.plusStroke(int(flags&0xFF))
		}
		if r, ok := plusRect(d[min(at, len(d)):], compressed); ok {
			p.shape([][]point{ellipsePoints(r, 0, 360, false)}, true, fill, stroke)
		}
	case epFillPie, epDrawPie, epDrawArc:
		at, fill, stroke := 4, p.plusFill(u32(0), solid), `stroke="none"`
		if kind != epFillPie {
			at, fill, stroke = 0, `fill="none"`, p.plusStroke(int(flags&0xFF))
		}
		if len(d) >= at+8 {
			start, sweep := f32(d[at:]), f32(d[at+4:])
			if r, ok := plusRect(d[at+8:], compressed); ok {
				p.shape([][]point{ellipsePoints(r, start, sweep, kind != epDrawArc)}, kind != epDrawArc, fill, stroke)
			}
		}
	case epFillPath, epDrawPath:
		o := pl.objects[int(flags&0xFF)]
		if o == nil || o.kind != eoPath {
			return
		}
		subs, closed := plusPath(o.data)
		if len(subs) == 0 {
			return
		}
		if kind == epFillPath {
			p.shape(subs, true, p.plusFill(u32(0), solid), `stroke="none"`)
		} else {
			p.shape(subs, closed, `fill="none"`, p.plusStroke(int(u32(0))))
		}
	case epFillRegion:
		o := pl.objects[int(flags&0xFF)]
		if o != nil && o.kind == eoRegion {
			if subs := regionPaths(o.data); len(subs) > 0 {
				p.shape(subs, true, p.plusFill(u32(0), solid), `stroke="none"`)
			}
		}
	case epDrawImage, epDrawImagePoints:
		p.plusImage(kind, flags, d)
	case epDrawString:
		p.plusString(flags, d)
	case epDrawDriverString:
		p.plusDriverString(flags, d)
	case epSave, epBeginContainerNP:
		if pl.saved == nil {
			pl.saved = map[uint32]plusState{}
		}
		if len(pl.saved) < maxSaved {
			pl.saved[u32(0)] = pl.state
		}
	case epBeginContainer:
		if len(d) >= 36 {
			dst := [4]float64{f32(d), f32(d[4:]), f32(d[8:]), f32(d[12:])}
			src := [4]float64{f32(d[16:]), f32(d[20:]), f32(d[24:]), f32(d[28:])}
			if pl.saved == nil {
				pl.saved = map[uint32]plusState{}
			}
			if len(pl.saved) < maxSaved {
				pl.saved[u32(32)] = pl.state
			}
			if src[2] != 0 && src[3] != 0 {
				sx, sy := dst[2]/src[2], dst[3]/src[3]
				m := matrix{a: sx, d: sy, e: dst[0] - float64(src[0]*sx), f: dst[1] - float64(src[1]*sy)}
				pl.state.world = m.then(pl.state.world)
			}
		}
	case epRestore, epEndContainer:
		if s, ok := pl.saved[u32(0)]; ok {
			pl.state = s
			delete(pl.saved, u32(0))
		}
	case epSetWorldTransform:
		if len(d) >= 24 {
			pl.state.world = plusMatrix(d)
		}
	case epResetWorld:
		pl.state.world = identity
	case epMultiplyWorld, epTranslateWorld, epScaleWorld, epRotateWorld:
		var m matrix
		switch {
		case kind == epMultiplyWorld && len(d) >= 24:
			m = plusMatrix(d)
		case kind == epTranslateWorld && len(d) >= 8:
			m = matrix{a: 1, d: 1, e: f32(d), f: f32(d[4:])}
		case kind == epScaleWorld && len(d) >= 8:
			m = matrix{a: f32(d), d: f32(d[4:])}
		case kind == epRotateWorld && len(d) >= 4:
			a := float64(float64(f32(d)*math.Pi) / 180)
			c, s := gomath.Cos(a), gomath.Sin(a)
			m = matrix{a: c, b: s, c: -s, d: c}
		default:
			return
		}
		if flags&0x2000 != 0 {
			pl.state.world = pl.state.world.then(m)
		} else {
			pl.state.world = m.then(pl.state.world)
		}
	case epSetPageTransform:
		if len(d) >= 4 {
			pl.state.unit, pl.state.scale = int(flags&0xFF), f32(d)
		}
	case epResetClip:
		pl.state.clip = nil
	case epSetClipRect:
		if r, ok := plusRect(d, false); ok {
			p.plusClip(pathData(p.device([][]point{rectPoints(r[0], r[1], r[2], r[3])}), true), int(flags>>8&0x0F))
		}
	case epSetClipPath:
		if o := pl.objects[int(flags&0xFF)]; o != nil && o.kind == eoPath {
			if subs, _ := plusPath(o.data); len(subs) > 0 {
				p.plusClip(pathData(p.device(subs), true), int(flags>>8&0x0F))
			}
		}
	case epSetClipRegion:
		if o := pl.objects[int(flags&0xFF)]; o != nil && o.kind == eoRegion {
			if subs := regionPaths(o.data); len(subs) > 0 {
				p.plusClip(pathData(p.device(subs), true), int(flags>>8&0x0F))
			}
		}
	}
}

// plusClip combines the EMF+ clip with device path data d by a GDI+
// combine mode: replace (0), intersect (1), exclude (4); union, xor and
// complement replace, an intersection of clips not drawing them.
func (p *player) plusClip(d string, mode int) {
	saved := p.dc.clip
	p.dc.clip = p.plus.state.clip
	switch mode {
	case 1:
		p.clipTo(d, rgnAnd)
	case 4:
		p.clipTo(d, rgnDiff)
	default:
		p.clipTo(d, rgnCopy)
	}
	p.plus.state.clip, p.dc.clip = p.dc.clip, saved
}

// plusMatrix reads six floats as a transform.
func plusMatrix(d []byte) matrix {
	return matrix{a: f32(d), b: f32(d[4:]), c: f32(d[8:]), d: f32(d[12:]), e: f32(d[16:]), f: f32(d[20:])}
}

// regionPaths reads an EmfPlusRegion whose node is a rectangle or a path,
// the regions drawn; nil for any other.
func regionPaths(b []byte) [][]point {
	if len(b) < 12 {
		return nil
	}
	node := b[8:]
	switch le32(node) {
	case 0x10000000:
		if len(node) >= 20 {
			return [][]point{rectPoints(f32(node[4:]), f32(node[8:]), f32(node[12:]), f32(node[16:]))}
		}
	case 0x10000001:
		if len(node) >= 8 {
			subs, _ := plusPath(node[8:])
			return subs
		}
	}
	return nil
}

// plusObject keeps an EMF+ object by its id, gathering a continued one's
// parts.
func (p *player) plusObject(flags uint16, d []byte) {
	pl := &p.plus
	if pl.objects == nil {
		pl.objects = map[int]*plusObject{}
	}
	id, kind := int(flags&0xFF), int(flags>>8&0x7F)
	if flags&0x8000 != 0 {
		if len(d) < 4 {
			return
		}
		if pl.pending == nil || pl.pendingID != id {
			pl.pending, pl.pendingID = &plusObject{kind: kind}, id
		}
		if len(pl.pending.data)+len(d) <= maxOutput {
			pl.pending.data = append(pl.pending.data, d[4:]...)
		}
		return
	}
	o := &plusObject{kind: kind, data: d}
	if pl.pending != nil && pl.pendingID == id {
		o.data = append(pl.pending.data, d...)
		pl.pending = nil
	}
	if id < 64 {
		pl.objects[id] = o
	}
}

// plusImage draws an image object into its destination: a rectangle
// (DrawImage) or the parallelogram three points make (DrawImagePoints).
func (p *player) plusImage(kind, flags uint16, d []byte) {
	o := p.plus.objects[int(flags&0xFF)]
	if o == nil || o.kind != eoImage || len(d) < 24 {
		return
	}
	href, ok := p.imageHref(o.data)
	if !ok {
		return
	}
	src := [4]float64{f32(d[8:]), f32(d[12:]), f32(d[16:]), f32(d[20:])}
	if src[2] == 0 || src[3] == 0 {
		return
	}
	var dst matrix
	compressed := flags&0x4000 != 0
	if kind == epDrawImage {
		r, ok := plusRect(d[24:], compressed)
		if !ok {
			return
		}
		dst = matrix{a: r[2], d: r[3], e: r[0], f: r[1]}
	} else {
		ps := plusPoints(d[min(28, len(d)):], 3, compressed)
		if ps == nil {
			return
		}
		dst = matrix{a: ps[1].x - ps[0].x, b: ps[1].y - ps[0].y, c: ps[2].x - ps[0].x, d: ps[2].y - ps[0].y, e: ps[0].x, f: ps[0].y}
	}
	m := dst.then(p.plus.matrix())
	p.emitPlus(`<image x="0" y="0" width="1" height="1" preserveAspectRatio="none" transform="matrix(` + num(m.a) + " " + num(m.b) + " " + num(m.c) + " " +
		num(m.d) + " " + num(m.e) + " " + num(m.f) + `)" href="` + href + `"/>`)
}

// imageHref is an EmfPlusImage as a data URI: a bitmap's file (PNG,
// JPEG, GIF, BMP) as it is or its pixels as a PNG, a metafile drawn as
// SVG.
func (p *player) imageHref(b []byte) (string, bool) {
	if len(b) < 8 {
		return "", false
	}
	data := b[8:]
	switch le32(b[4:]) {
	case 1:
		if len(data) < 20 {
			return "", false
		}
		w, h, stride, format := int(le32(data)), int(le32(data[4:])), int(s32(data[8:])), le32(data[12:])
		pix := data[20:]
		if le32(data[16:]) == 1 {
			kind := sniffImage(pix)
			if kind == "" {
				return "", false
			}
			return urischeme.Data + kind + ";base64," + base64.StdEncoding.EncodeToString(pix), true
		}
		img, ok := plusPixels(w, h, stride, format, pix)
		if !ok {
			return "", false
		}
		return pngHref(img)
	case 2:
		if len(data) < 8 {
			return "", false
		}
		size := int(le32(data[4:]))
		if 8+size > len(data) || size <= 0 {
			return "", false
		}
		drawing, err := SVG(data[8 : 8+size])
		if err != nil {
			return "", false
		}
		return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(drawing), true
	}
	return "", false
}

// sniffImage is the media type of an image file by its head, "" for one
// not drawn.
func sniffImage(b []byte) string {
	switch {
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return mediatype.PNG
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return mediatype.JPEG
	case len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return mediatype.GIF
	case len(b) >= 2 && string(b[:2]) == "BM":
		return mediatype.BMP
	}
	return ""
}

// plusPixels decodes an EMF+ bitmap's pixels of 24 or 32 bits (RGB,
// ARGB, premultiplied ARGB), rows of stride bytes, top down.
func plusPixels(w, h, stride int, format uint32, pix []byte) (image.Image, bool) {
	if w <= 0 || h <= 0 || w > maxBitmapPixels/h || stride <= 0 || stride*h > len(pix) {
		return nil, false
	}
	size := 0
	switch format {
	case 0x21808:
		size = 3
	case 0x22009, 0x26200A, 0xE200B:
		size = 4
	default:
		return nil, false
	}
	if size*w > stride {
		return nil, false
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := pix[stride*y:]
		for x := range w {
			q := row[size*x:]
			c := color.NRGBA{q[2], q[1], q[0], 255}
			if format == 0x26200A || format == 0xE200B {
				c.A = q[3]
			}
			if format == 0xE200B && c.A > 0 && c.A < 255 {
				un := func(v byte) byte { return intconv.Must[byte](min(int(v)*255/int(c.A), 255)) }
				c.R, c.G, c.B = un(c.R), un(c.G), un(c.B)
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img, true
}

// plusFont is a font object's family, em size in device units, weight
// and style.
func (p *player) plusFont(id int) (font, bool) {
	o := p.plus.objects[id]
	if o == nil || o.kind != eoFont || len(o.data) < 24 {
		return font{}, false
	}
	d := o.data
	em, unit, style, n := f32(d[4:]), le32(d[8:]), le32(d[12:]), int(le32(d[20:]))
	if 24+2*n > len(d) {
		return font{}, false
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = le16(d[24+2*i:])
	}
	switch unit {
	case 3:
		em = float64(float64(em*p.plus.dpiY) / 72)
	case 4:
		em = float64(em * p.plus.dpiY)
	case 5:
		em = float64(float64(em*p.plus.dpiY) / 300)
	case 6:
		em = float64(float64(em*p.plus.dpiY) / 25.4)
	case 0:
		em = float64(em * p.plus.matrix().scale())
	}
	f := font{height: -em, face: string(utf16.Decode(units)), weight: 400, italic: style&2 != 0, under: style&4 != 0, strike: style&8 != 0}
	if style&1 != 0 {
		f.weight = 700
	}
	return f, true
}

// plusText draws text in device units at a device point, its baseline
// there or its top, aligned near, centre or far, in a font and fill.
func (p *player) plusText(at point, s string, f font, fill string, xs []float64, top bool, align int) {
	size := math.Abs(f.height)
	if top {
		at.y += float64(size * 0.8)
	}
	anchor := []string{"start", "middle", "end"}[max(0, min(align, 2))]
	x := num(at.x)
	if len(xs) > 0 {
		list := make([]string, len(xs))
		for i, v := range xs {
			list[i] = num(v)
		}
		x = strings.Join(list, " ")
	}
	var b strings.Builder
	b.WriteString(`<text x="` + x + `" y="` + num(at.y) + `" font-family="` + escAttr(f.face) + `" font-size="` + num(size) + `" ` + fill + ` text-anchor="` + anchor + `" xml:space="preserve"`)
	if f.weight >= 600 {
		b.WriteString(` font-weight="bold"`)
	}
	if f.italic {
		b.WriteString(` font-style="italic"`)
	}
	if f.under {
		b.WriteString(` text-decoration="underline"`)
	}
	b.WriteString(">" + escText(s) + "</text>")
	p.emitPlus(b.String())
}

// plusString draws an EmfPlusDrawString: its text in its layout
// rectangle, aligned as its string format says.
func (p *player) plusString(flags uint16, d []byte) {
	if len(d) < 28 {
		return
	}
	f, ok := p.plusFont(int(flags & 0xFF))
	if !ok {
		return
	}
	fill := p.plusFill(le32(d), flags&0x8000 != 0)
	format, n := int(le32(d[4:])), int(le32(d[8:]))
	r := [4]float64{f32(d[12:]), f32(d[16:]), f32(d[20:]), f32(d[24:])}
	if n <= 0 || 28+2*n > len(d) {
		return
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = le16(d[28+2*i:])
	}
	align := 0
	if o := p.plus.objects[format]; o != nil && o.kind == eoFormat && len(o.data) >= 16 {
		align = int(le32(o.data[12:]))
	}
	m := p.plus.matrix()
	x := r[0]
	switch align {
	case 1:
		x = r[0] + float64(r[2]/2)
	case 2:
		x = r[0] + r[2]
	}
	p.plusText(m.apply(point{x, r[1]}), string(utf16.Decode(units)), f, fill, nil, true, align)
}

// plusDriverString draws an EmfPlusDrawDriverString: its characters (as
// code points, when its options say they are) at their own positions.
func (p *player) plusDriverString(flags uint16, d []byte) {
	if len(d) < 16 {
		return
	}
	f, ok := p.plusFont(int(flags & 0xFF))
	if !ok {
		return
	}
	fill := p.plusFill(le32(d), flags&0x8000 != 0)
	options, n := le32(d[4:]), int(le32(d[12:]))
	if n <= 0 || 16+2*n+8*n > len(d) || options&0x1 == 0 {
		return
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = le16(d[16+2*i:])
	}
	pos := plusPoints(d[16+2*n:], n, false)
	m := p.plus.matrix()
	var xs []float64
	for _, q := range pos {
		xs = append(xs, m.apply(q).x)
	}
	text := string(utf16.Decode(units))
	if len([]rune(text)) != n {
		xs = nil
	}
	p.plusText(m.apply(pos[0]), text, f, fill, xs, false, 0)
}
