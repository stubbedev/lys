package render

// maxOpaques is how many opaque areas the walk back through a List keeps:
// a frame nests a handful of filled boxes (window, page, card, row), and
// each one kept is a test for every call before it.
const maxOpaques = 8

// opaques are the largest areas of a frame's canvases that calls after the
// one being looked at fill whole, so that whatever is drawn there before
// them shows nowhere: not in the frame, nor through a call that reads the
// canvas in between, which exposes what it reads.
type opaques struct {
	n  int
	at [maxOpaques]opaqueArea
}

// opaqueArea is a filled rect of a layer's canvas, or of the frame's for
// no layer.
type opaqueArea struct {
	on *Layer
	r  Rect
}

// hide reports whether what is drawn within r on on's canvas is filled over.
func (o *opaques) hide(on *Layer, r Rect) bool {
	for i := range o.n {
		if o.at[i].on == on && covers(o.at[i].r, r) {
			return true
		}
	}
	return false
}

// add keeps r of on's canvas as filled, in place of the smallest area kept
// when there are already as many as are kept.
func (o *opaques) add(on *Layer, r Rect) {
	if r.Empty() {
		return
	}
	if o.n < maxOpaques {
		o.at[o.n] = opaqueArea{on: on, r: r}
		o.n++
		return
	}
	least := 0
	for i := range o.at {
		if o.at[i].r.pixels() < o.at[least].r.pixels() {
			least = i
		}
	}
	if o.at[least].r.pixels() < r.pixels() {
		o.at[least] = opaqueArea{on: on, r: r}
	}
}

// read notes that a call reads r of l: the calls before it that draw there
// show through it.
func (o *opaques) read(l *Layer, r Rect) {
	l.want(r)
	o.expose(l, r)
}

// expose drops the areas of on's canvas that a call reading r of it sees
// through to what was drawn before.
func (o *opaques) expose(on *Layer, r Rect) {
	kept := 0
	for _, a := range o.at[:o.n] {
		if a.on != on || a.r.Intersect(r).Empty() {
			o.at[kept] = a
			kept++
		}
	}
	o.n = kept
}

// opaque is an area the drawing call o fills whole, whatever lay under it:
// the largest rect inside a rounded fill, empty for a call that is
// translucent or not known to be opaque.
func (l *List) opaque(o *op) Rect {
	if o.kind == opClear {
		return o.bounds
	}
	st := &l.states[o.state]
	if alphaByte(st.alpha) != 255 {
		return Rect{}
	}
	var r Rect
	switch o.kind {
	case opFill:
		r = o.bounds
	case opRoundedRect:
		a := l.argsOf(o)
		full := MapRect(a.r, l.scale)
		rad := RoundedRadius(full, a.i[0], l.scale)
		r = SolidOf(full.box(), [4]float32{rad, rad, rad, rad}).largestIn(o.bounds)
	case opRRect:
		a := l.argsOf(o)
		r = SolidOf(DeviceBox(a.r, a.radii, l.scale)).largestIn(o.bounds)
	default:
		return Rect{}
	}
	if l.argsOf(o).col.A() != 255 {
		return Rect{}
	}
	if st.round.Active() {
		r = SolidOf(st.round.Box, st.round.Radii).largestIn(r)
	}
	return r
}
