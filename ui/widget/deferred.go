package widget

// Deferred is a place in a list the widget built in it lands at the
// first time a layout lays it out: in a lazy column (SetLazy) that is
// once the scroll's reach reaches it, so a long list builds a view of
// rows at a time, and in a box holding nothing back it is that box's
// first layout. Until then it measures and arranges as nothing, so it
// takes no room and its parent holds it back as the child it knows.
// Measuring it builds nothing; the box laying it out does. Once built it
// measures, arranges and paints as the widget it holds.
type Deferred struct {
	*Box
	build func() Widget
}

// NewDeferred returns the place build fills when a layout reaches it.
func NewDeferred(build func() Widget) *Deferred {
	return &Deferred{Box: NewBox(Column, 0, 0), build: build}
}

// Waiting reports whether the layout has yet to reach the place.
func (d *Deferred) Waiting() bool { return d.build != nil }

// land builds what the place holds, once, linked under it before
// anything measures it.
func (d *Deferred) land() {
	build := d.build
	if build == nil {
		return
	}
	d.build = nil
	d.Append(build(), false)
	LinkBelow(d)
}

// landPlace builds the place w, when it is one a layout has yet to
// reach.
func landPlace(w Widget) {
	if d, ok := w.(*Deferred); ok {
		d.land()
	}
}

// notePlace counts a deferred child b was given, so a box holding
// nothing back lays it out with its first layout like every other child
// (layAll).
func (b *Box) notePlace(w Widget) {
	d, ok := w.(*Deferred)
	if !ok || d == nil {
		return
	}
	if n := nodeOf(d); n != nil && n.lazyKid == lazyUndecided {
		n.lazyKid = lazyDeferred
		b.deferred++
	}
}

// AppendDeferred adds build's widget at the end the first time a layout
// lays it out: across the frames after the first view in a lazy column,
// so a list builds only the rows its view meets.
func (b *Box) AppendDeferred(build func() Widget) *Deferred {
	d := NewDeferred(build)
	b.Append(d, false)
	return d
}
