package iwa

import "math"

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
		d.drawable(&out, sr, ref, 0, Rect{})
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
		d.textBox(out, shape, Rect{})
	}
}

// drawable adds the drawable id: a shape's text box, a group's
// drawables (field 2), a picture.
func (d *docReading) drawable(out *Slide, sr *showReading, id uint64, depth int, origin Rect) {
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
		inner := origin
		if p, ok := d.sub(Msg(m.Data), 1); ok {
			f := d.placement(p)
			inner.X, inner.Y = origin.X+f.X, origin.Y+f.Y
		}
		for _, ref := range d.refs(Msg(m.Data), 2) {
			d.drawable(out, sr, ref, depth+1, inner)
		}
		delete(sr.visiting, id)
	case typeImage:
		d.picture(out, sr, Msg(m.Data), origin)
	}
}

// moved is the frame f placed in a group whose own frame begins at
// origin.
func moved(f, origin Rect) Rect {
	f.X, f.Y = f.X+origin.X, f.Y+origin.Y
	return f
}

// The object a shape's graphic style is kept in.
const typeGraphicStyle = 2025

// shape adds a drawable shape's own geometry, filled and stroked as its
// graphic style says (field 2 of its shape, field 1), where its path
// (field 3) or style draws something: a rounded rectangle or regular
// polygon (a scalar path, field 4), an arrow or star (a point path,
// field 3), a Bézier path (field 5), else its frame's rectangle.
func (d *docReading) shape(out *Slide, drawable Msg, origin Rect) {
	s, ok := d.sub(drawable, 1)
	if !ok {
		return
	}
	var frame Rect
	if p, ok := d.sub(s, 1); ok {
		frame = moved(d.placement(p), origin)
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
func (d *docReading) textBox(out *Slide, shape Msg, origin Rect) {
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
	out.Boxes = append(out.Boxes, Box{Frame: moved(frame, origin), Paragraphs: paras})
}

// placement is the frame a placement gives: its geometry's (field 1)
// position (1) and size (2), each an x (1) and a y (2).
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
	return r
}

// picture adds a picture: its placement (field 1) and the first of its
// data files (fields 15, 13, 11 and 12) the package holds, within
// MaxPictureBytes in all.
func (d *docReading) picture(out *Slide, sr *showReading, img Msg, origin Rect) {
	var frame Rect
	if p, ok := d.sub(img, 1); ok {
		frame = moved(d.placement(p), origin)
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
