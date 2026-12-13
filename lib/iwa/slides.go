package iwa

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
		d.drawable(&out, sr, ref, 0)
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
		d.textBox(out, shape)
	}
}

// drawable adds the drawable id: a shape's text box, a group's
// drawables (field 2), a picture.
func (d *docReading) drawable(out *Slide, sr *showReading, id uint64, depth int) {
	m, ok := d.s.object(id)
	if !ok || depth > maxNesting || sr.visiting[id] {
		return
	}
	switch m.Type {
	case typeDrawable:
		d.textBox(out, Msg(m.Data))
	case typeGroup:
		sr.visiting[id] = true
		for _, ref := range d.refs(Msg(m.Data), 2) {
			d.drawable(out, sr, ref, depth+1)
		}
		delete(sr.visiting, id)
	case typeImage:
		d.picture(out, sr, Msg(m.Data))
	}
}

// textBox adds a drawable shape's text (field 2) in the frame its
// shape's placement (field 1 of field 1) gives.
func (d *docReading) textBox(out *Slide, shape Msg) {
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
	out.Boxes = append(out.Boxes, Box{Frame: frame, Paragraphs: paras})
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
func (d *docReading) picture(out *Slide, sr *showReading, img Msg) {
	var frame Rect
	if p, ok := d.sub(img, 1); ok {
		frame = d.placement(p)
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
