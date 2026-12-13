package iwa

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The objects a Keynote document's slides are kept in, and the shapes
// they draw.
const (
	typeSlideList    = 4
	typeSlide        = 5
	typePlaceholder  = 7
	typeDrawable     = 2011
	typeImage        = 3005
	typeGroup        = 3008
	placeholderTitle = 2
	placeholderBody  = 3
)

// The bounds of a presentation read: its slides, the slide lists and
// groups nested, and the bytes of the pictures it shows.
const (
	MaxSlides       = 1 << 12
	maxNesting      = 64
	MaxPictureBytes = 1 << 28
)

// showReading is a presentation being read: the slide lists and groups
// being read, and the bytes of pictures read.
type showReading struct {
	visiting map[uint64]bool
	pictures int
}

// keynote reads a Keynote document's show: its slide size (field 4)
// and the slides of its slide tree (field 3), each list (field 1 of the
// tree, else its field 2) holding lists (1) and slides (2) in order.
func (d *docReading) keynote(show Msg) *Document {
	doc := &Document{Kind: Keynote, SlideSize: Size{W: 1024, H: 768}}
	if size, ok := d.sub(show, 4); ok {
		w, wok := d.float(size, 1)
		h, hok := d.float(size, 2)
		if wok && hok && w > 0 && h > 0 {
			doc.SlideSize = Size{W: w, H: h}
		}
	}
	sr := &showReading{visiting: map[uint64]bool{}}
	if tree, ok := d.sub(show, 3); ok {
		lists := d.refs(tree, 2)
		if list, ok := d.ref(tree, 1); ok {
			lists = []uint64{list}
		}
		for _, l := range lists {
			d.slideList(doc, sr, l, 0)
		}
	}
	return doc
}

func (d *docReading) slideList(doc *Document, sr *showReading, id uint64, depth int) {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeSlideList || depth > maxNesting || sr.visiting[id] {
		return
	}
	sr.visiting[id] = true
	defer delete(sr.visiting, id)
	for _, l := range d.refs(Msg(m.Data), 1) {
		d.slideList(doc, sr, l, depth+1)
	}
	for _, s := range d.refs(Msg(m.Data), 2) {
		if len(doc.Slides) >= MaxSlides {
			return
		}
		if slide, ok := d.slide(sr, s, false); ok {
			doc.Slides = append(doc.Slides, slide)
		}
	}
}

// slide reads a slide: its master's drawables (field 17) under its own,
// a slide (not a master) its title and body placeholders (fields 5 and
// 6), then its drawables (field 7) in order.
func (d *docReading) slide(sr *showReading, id uint64, master bool) (Slide, bool) {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeSlide || sr.visiting[id] {
		return Slide{}, false
	}
	sr.visiting[id] = true
	defer delete(sr.visiting, id)
	sm := Msg(m.Data)
	var out Slide
	if mref, ok := d.ref(sm, 17); ok && !master {
		if ms, ok := d.slide(sr, mref, true); ok {
			out = ms
		}
	}
	if !master {
		for _, n := range []int{5, 6} {
			if ref, ok := d.ref(sm, n); ok {
				d.placeholder(&out, ref)
			}
		}
	}
	for _, ref := range d.refs(sm, 7) {
		d.drawable(&out, sr, ref, 0, identityAffine)
	}
	return out, true
}

// placeholder adds a title or body placeholder's text box: its
// drawable shape (field 1), whose shape's placement and text it holds.
func (d *docReading) placeholder(out *Slide, id uint64) {
	m, ok := d.s.object(id)
	if !ok || m.Type != typePlaceholder {
		return
	}
	kind, _ := d.uint(Msg(m.Data), 2)
	if kind != placeholderTitle && kind != placeholderBody {
		return
	}
	if shape, ok := d.sub(Msg(m.Data), 1); ok {
		d.textBox(out, shape, identityAffine)
	}
}

// drawable adds the drawable id: a shape's text box, a group's
// drawables (field 2), a picture, each placed on the slide by origin.
func (d *docReading) drawable(out *Slide, sr *showReading, id uint64, depth int, origin affine) {
	m, ok := d.s.object(id)
	if !ok || depth > maxNesting || sr.visiting[id] {
		return
	}
	switch m.Type {
	case typeDrawable:
		d.shape(out, Msg(m.Data), origin)
		d.textBox(out, Msg(m.Data), origin)
	case typeGroup:
		sr.visiting[id] = true
		members := d.refs(Msg(m.Data), 2)
		inner := origin
		if p, ok := d.sub(Msg(m.Data), 1); ok {
			inner = origin.mul(groupAffine(d.placement(p), d.extent(members)))
		}
		for _, ref := range members {
			d.drawable(out, sr, ref, depth+1, inner)
		}
		delete(sr.visiting, id)
	case typeImage:
		d.picture(out, sr, Msg(m.Data), origin)
	}
}

// framePlacement is the placement of the drawable m, of type kind: a
// shape's within its shape (field 1), a group's and a picture's its own
// field 1.
func (d *docReading) framePlacement(kind uint32, m Msg) (Msg, bool) {
	if kind == typeDrawable {
		s, ok := d.sub(m, 1)
		if !ok {
			return nil, false
		}
		m = s
	}
	return d.sub(m, 1)
}

// extent is the box the drawables ids cover in their group's plane, each
// turned as it is, its corners the least and the most; the zero Rect
// where none is placed.
func (d *docReading) extent(ids []uint64) Rect {
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, id := range ids {
		m, ok := d.s.object(id)
		if !ok {
			continue
		}
		p, ok := d.framePlacement(m.Type, Msg(m.Data))
		if !ok {
			continue
		}
		f := d.placement(p)
		turned := frameAffine(f)
		for _, c := range [4][2]float64{{0, 0}, {float64(f.W), 0}, {0, float64(f.H)}, {float64(f.W), float64(f.H)}} {
			x, y := turned.apply(c[0], c[1])
			lo[0], lo[1] = math.Min(lo[0], x), math.Min(lo[1], y)
			hi[0], hi[1] = math.Max(hi[0], x), math.Max(hi[1], y)
		}
	}
	if lo[0] > hi[0] {
		return Rect{}
	}
	return Rect{X: float32(lo[0]), Y: float32(lo[1]), W: float32(hi[0] - lo[0]), H: float32(hi[1] - lo[1])}
}

// affine is a transform of the slide's plane, x' = a x + c y + e and
// y' = b x + d y + f, y down.
type affine [6]float64

// identityAffine moves nothing.
var identityAffine = affine{1, 0, 0, 1, 0, 0}

func (m affine) apply(x, y float64) (float64, float64) {
	return float64(m[0]*x) + float64(m[2]*y) + m[4], float64(m[1]*x) + float64(m[3]*y) + m[5]
}

// vector is m applied to the direction (x, y), its move left out.
func (m affine) vector(x, y float64) (float64, float64) {
	return float64(m[0]*x) + float64(m[2]*y), float64(m[1]*x) + float64(m[3]*y)
}

// mul is m after n.
func (m affine) mul(n affine) affine {
	return affine{
		float64(m[0]*n[0]) + float64(m[2]*n[1]), float64(m[1]*n[0]) + float64(m[3]*n[1]),
		float64(m[0]*n[2]) + float64(m[2]*n[3]), float64(m[1]*n[2]) + float64(m[3]*n[3]),
		float64(m[0]*n[4]) + float64(m[2]*n[5]) + m[4], float64(m[1]*n[4]) + float64(m[3]*n[5]) + m[5],
	}
}

// frameAffine is the transform the frame r puts its own plane, from its
// corner, through: flipped and turned about its centre, placed where r
// is.
func frameAffine(r Rect) affine {
	w, h := float64(r.W), float64(r.H)
	sin, cos := gomath.Sincos(float64(r.Angle) * math.Pi / 180)
	turn := affine{cos, sin, -sin, cos, 0, 0}
	flip := identityAffine
	if r.FlipH {
		flip = affine{-1, 0, 0, 1, 0, 0}
	}
	toCentre := affine{1, 0, 0, 1, -w / 2, -h / 2}
	place := affine{1, 0, 0, 1, float64(r.X) + float64(w/2), float64(r.Y) + float64(h/2)}
	return place.mul(turn).mul(flip).mul(toCentre)
}

// groupAffine is the transform a group framed r puts its members'
// plane through: the box they cover (natural) stretched over r, which
// turns and flips it as frameAffine does. A group whose members cover no
// width or height keeps their size along it.
func groupAffine(r, natural Rect) affine {
	sx, sy := 1.0, 1.0
	if natural.W > 0 {
		sx = float64(r.W / natural.W)
	}
	if natural.H > 0 {
		sy = float64(r.H / natural.H)
	}
	stretch := affine{sx, 0, 0, sy, -sx * float64(natural.X), -sy * float64(natural.Y)}
	return frameAffine(r).mul(stretch)
}

// place is the frame f, in a group's plane, as m puts it on the slide:
// its centre moved, its sides stretched as m stretches them, its turn
// that of its own across side under m, and its flip mirrored where m
// mirrors. A side m skews stays as long as it lies, square to the one
// across.
func (m affine) place(f Rect) Rect {
	cx, cy := m.apply(float64(f.X+float32(f.W/2)), float64(f.Y+float32(f.H/2)))
	sin, cos := gomath.Sincos(float64(f.Angle) * math.Pi / 180)
	across := 1.0
	if f.FlipH {
		across = -1
	}
	ux, uy := m.vector(across*cos, across*sin)
	vx, vy := m.vector(-sin, cos)
	f.FlipH = f.FlipH != (float64(m[0]*m[3])-float64(m[1]*m[2]) < 0)
	if f.FlipH {
		ux, uy = -ux, -uy
	}
	f.Angle = float32(math.Mod(gomath.Atan2(uy, ux)*180/math.Pi+360, 360))
	f.W, f.H = f.W*float32(math.Sqrt(float64(ux*ux)+float64(uy*uy))), f.H*float32(math.Sqrt(float64(vx*vx)+float64(vy*vy)))
	f.X, f.Y = float32(cx)-float32(f.W/2), float32(cy)-float32(f.H/2)
	return f
}

// The object a shape's graphic style is kept in.
const typeGraphicStyle = 2025

// shape adds a drawable shape's own geometry, filled and stroked as its
// graphic style says (field 2 of its shape, field 1), where its path
// (field 3) or style draws something: a rounded rectangle or regular
// polygon (a scalar path, field 4), an arrow or star (a point path,
// field 3), a Bézier path (field 5), else its frame's rectangle.
func (d *docReading) shape(out *Slide, drawable Msg, origin affine) {
	s, ok := d.sub(drawable, 1)
	if !ok {
		return
	}
	var frame Rect
	if p, ok := d.sub(s, 1); ok {
		frame = origin.place(d.placement(p))
	}
	var st graphicStyle
	if id, ok := d.ref(s, 2); ok {
		st = d.graphicStyle(id, 0)
	}
	if st.fill == nil && st.stroke == nil {
		return
	}
	g := Geometry{Kind: GeomRect}
	if path, ok := d.sub(s, 3); ok {
		g = d.geometry(path, frame.Size)
	}
	out.Shapes = append(out.Shapes, Shape{Frame: frame, Geometry: g, Fill: st.fill, Stroke: st.stroke})
}

// graphicStyle is what a graphic style says of a shape: its fill and
// its line.
type graphicStyle struct {
	fill   *Color
	stroke *Stroke
}

// graphicStyle is the graphic style id with its parents': its
// properties (field 11 of field 1) over its parent's, which its style
// information (field 1 of field 1) names (field 3): its fill (1, a
// colour in its field 1) and line (2).
func (d *docReading) graphicStyle(id uint64, depth int) graphicStyle {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeGraphicStyle || depth > maxStyleDepth {
		return graphicStyle{}
	}
	base, ok := d.sub(Msg(m.Data), 1)
	if !ok {
		return graphicStyle{}
	}
	var out graphicStyle
	if info, ok := d.sub(base, 1); ok {
		if parent, ok := d.ref(info, 3); ok && parent != id {
			out = d.graphicStyle(parent, depth+1)
		}
	}
	props, ok := d.sub(base, 11)
	if !ok {
		return out
	}
	if fill, ok := d.sub(props, 1); ok {
		if c, ok := d.color(fill, 1); ok {
			out.fill = &c
		}
	}
	if s, ok := d.stroke(props, 2); ok {
		out.stroke = &s
	}
	return out
}

// The kinds of point and scalar path.
const (
	pointArrow       = 1
	pointDoubleArrow = 10
	pointStar        = 100
	scalarRoundRect  = 0
	scalarPolygon    = 1
	maxPathElements  = 1 << 14
)

// geometry is the geometry a shape's path source gives, over a frame of
// size.
func (d *docReading) geometry(path Msg, size Size) Geometry {
	if p, ok := d.sub(path, 3); ok {
		kind, _ := d.uint(p, 1)
		var x, y float32
		if pt, ok := d.sub(p, 2); ok {
			x, _ = d.float(pt, 1)
			y, _ = d.float(pt, 2)
		}
		switch kind {
		case pointArrow:
			return Geometry{Kind: GeomArrow}
		case pointDoubleArrow:
			return Geometry{Kind: GeomDoubleArrow}
		case pointStar:
			if x >= 3 && x <= 100 {
				return Geometry{Kind: GeomStar, Points: int(x + 0.4), Inner: clamp01(y)}
			}
		}
	}
	if p, ok := d.sub(path, 4); ok {
		kind, _ := d.uint(p, 1)
		v, _ := d.float(p, 2)
		switch kind {
		case scalarRoundRect:
			return Geometry{Kind: GeomRoundRect, Radius: max(v, 0)}
		case scalarPolygon:
			if v >= 3 && v <= 100 {
				return Geometry{Kind: GeomPolygon, Points: int(v + 0.4)}
			}
		}
	}
	if p, ok := d.sub(path, 5); ok {
		if bezier, ok := d.sub(p, 3); ok {
			if cmds := d.bezier(bezier, size); len(cmds) > 0 {
				return Geometry{Kind: GeomPath, Path: cmds}
			}
		}
	}
	return Geometry{Kind: GeomRect}
}

// bezier is a Bézier path's elements (field 1), each a kind (1 move, 2
// line, 4 curve, 5 close) and its points (field 2), scaled from their
// bounds to size.
func (d *docReading) bezier(m Msg, size Size) []PathCmd {
	var cmds []PathCmd
	for i, e := range d.subs(m, 1) {
		if i >= maxPathElements {
			break
		}
		kind, _ := d.uint(e, 1)
		var pts []float32
		for _, p := range d.subs(e, 2) {
			x, _ := d.float(p, 1)
			y, _ := d.float(p, 2)
			pts = append(pts, x, y)
		}
		switch {
		case kind == 1 && len(pts) >= 2:
			cmds = append(cmds, PathCmd{Op: 'M', Pts: pts[:2]})
		case kind == 2 && len(pts) >= 2 && len(cmds) > 0:
			cmds = append(cmds, PathCmd{Op: 'L', Pts: pts[:2]})
		case kind == 4 && len(pts) >= 6 && len(cmds) > 0:
			cmds = append(cmds, PathCmd{Op: 'C', Pts: pts[:6]})
		case kind == 5 && len(cmds) > 0:
			cmds = append(cmds, PathCmd{Op: 'Z'})
		}
	}
	x0, y0, x1, y1 := float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, c := range cmds {
		for k := 0; k+1 < len(c.Pts); k += 2 {
			x0, x1 = min(x0, c.Pts[k]), max(x1, c.Pts[k])
			y0, y1 = min(y0, c.Pts[k+1]), max(y1, c.Pts[k+1])
		}
	}
	sx, sy := float32(1), float32(1)
	if x1 > x0 && size.W > 0 {
		sx = size.W / (x1 - x0)
	}
	if y1 > y0 && size.H > 0 {
		sy = size.H / (y1 - y0)
	}
	for i := range cmds {
		for k := 0; k+1 < len(cmds[i].Pts); k += 2 {
			cmds[i].Pts[k] = (cmds[i].Pts[k] - x0) * sx
			cmds[i].Pts[k+1] = (cmds[i].Pts[k+1] - y0) * sy
		}
	}
	return cmds
}

// textBox adds a drawable shape's text (field 2) in the frame its
// shape's placement (field 1 of field 1) gives.
func (d *docReading) textBox(out *Slide, shape Msg, origin affine) {
	text, ok := d.ref(shape, 2)
	if !ok {
		return
	}
	paras := d.text(text)
	if len(paras) == 0 {
		return
	}
	var frame Rect
	if s, ok := d.sub(shape, 1); ok {
		if p, ok := d.sub(s, 1); ok {
			frame = d.placement(p)
		}
	}
	out.Boxes = append(out.Boxes, Box{Frame: origin.place(frame), Paragraphs: paras})
}

// placement is the frame a placement gives: its geometry's (field 1)
// position (1) and size (2), each an x (1) and a y (2), its flags (3),
// whether it is flipped across among them, and its angle (4), turning
// it anticlockwise about its centre.
func (d *docReading) placement(p Msg) Rect {
	var r Rect
	g, ok := d.sub(p, 1)
	if !ok {
		return r
	}
	if pos, ok := d.sub(g, 1); ok {
		r.X, _ = d.float(pos, 1)
		r.Y, _ = d.float(pos, 2)
	}
	if size, ok := d.sub(g, 2); ok {
		r.W, _ = d.float(size, 1)
		r.H, _ = d.float(size, 2)
	}
	if flags, ok := d.uint(g, 3); ok {
		r.FlipH = flags&placementFlipH != 0
	}
	if a, ok := d.float(g, 4); ok {
		r.Angle = -a
	}
	return r
}

// placementFlipH is the bit of a placement's flags (field 3) that flips
// what it places across.
const placementFlipH = 4

// picture adds a picture: its placement (field 1) and the first of its
// data files (fields 15, 13, 11 and 12) the package holds, within
// MaxPictureBytes in all.
func (d *docReading) picture(out *Slide, sr *showReading, img Msg, origin affine) {
	var frame Rect
	if p, ok := d.sub(img, 1); ok {
		frame = origin.place(d.placement(p))
	}
	for _, n := range []int{15, 13, 11, 12} {
		id, ok := d.ref(img, n)
		if !ok {
			continue
		}
		data, name, err := d.s.file(id)
		if err != nil || sr.pictures+len(data) > MaxPictureBytes {
			continue
		}
		sr.pictures += len(data)
		out.Pictures = append(out.Pictures, Picture{Frame: frame, Data: data, Name: name})
		return
	}
}
