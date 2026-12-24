package widget

import (
	"sort"

	"github.com/stubbedev/lys/lib/render"
)

// boxSpan is how a box's paint finds the children meeting its clip
// without visiting the rest: a box laying its shown children out along
// its axis one after the other, in child order, keeps their indexes,
// and how far any of their ink reaches past its slot along the axis.
// The children meeting a clip are then a run of them, found by a
// binary search over their slots grown by that reach.
type boxSpan struct {
	// ordered: kids are the shown children in child order, their slots
	// running along axis without overlapping, none sticky or moving on
	// a layout motion, the box painting in tree order. Without it the
	// paint visits every child.
	ordered bool
	axis    Axis
	kids    []int
	// reach is how far past its slot along axis any kid's ink reaches,
	// at least; open is a kid whose ink is unbounded.
	reach int
	open  bool
	// drained: a damage walk visited every child since the arrange that
	// recorded the span. An arrange that moved a child leaves it owing
	// its old place, which may lie anywhere, so the first walk after
	// one visits them all.
	drained bool
}

// rectSpan is r's start and end on axis.
func rectSpan(r render.Rect, axis Axis) (lo, hi int) {
	if axis == Row {
		return r.X, r.X + r.W
	}
	return r.Y, r.Y + r.H
}

// settleSpan records the span of b's children as its arrange left them
// in mode, inside inner, its content box.
func (b *Box) settleSpan(mode layoutMode, inner render.Rect) {
	s := &b.span
	s.kids = s.kids[:0]
	s.axis, s.reach, s.open, s.drained = b.axis, 0, false, false
	s.ordered = mode == modeBox && !inner.Empty() && b.shiftable && len(b.stack) == 0 && (b.axis != Row || b.dir != DirectionRTL)
	if !s.ordered {
		return
	}
	end := 0
	for i, c := range b.child {
		n := nodeOf(c.w)
		if !n.slotSet {
			continue
		}
		lo, hi := rectSpan(n.slot, s.axis)
		if n.rare != nil && n.rare.sticky || n.effLayoutMotion(c.w) != LayoutMotionNone || len(s.kids) > 0 && lo < end {
			s.ordered = false
			return
		}
		end = hi
		s.kids = append(s.kids, i)
		s.note(n)
	}
}

// dropSpan forgets the span: the children changed, and the next arrange
// records them.
func (b *Box) dropSpan() { b.span.ordered = false }

// noteKidInk widens the span's reach to what kid's ink, settled anew,
// reaches past its slot.
func (b *Box) noteKidInk(kid *node) {
	if b.span.ordered {
		b.span.note(kid)
	}
}

// renoteKidInk takes the span's reach from the ink its kids have now,
// none of it unbounded any more.
func (b *Box) renoteKidInk() {
	s := &b.span
	if !s.ordered {
		return
	}
	s.reach, s.open = 0, false
	for _, k := range s.kids {
		s.note(nodeOf(b.child[k].w))
	}
}

func (s *boxSpan) note(n *node) {
	switch {
	case !n.slotSet || n.inkHidden():
	case !n.inkClosed:
		s.open = true
	case !n.inkBox.Empty():
		lo, hi := rectSpan(n.slot, s.axis)
		inkLo, inkHi := rectSpan(n.inkBox, s.axis)
		s.reach = max(s.reach, lo-inkLo, inkHi-hi)
	}
}

// inkNoter is a container that keeps what its children's ink reaches:
// bubbleInk tells it each child whose ink settled anew, and foldKidsInk
// to take them all again.
type inkNoter interface {
	noteKidInk(kid *node)
	renoteKidInk()
}

func noteKidInk(p Widget, kid *node) {
	if s, ok := p.(inkNoter); ok {
		s.noteKidInk(kid)
	}
}

// spanCulls reports whether the span can say which kids meet a run along
// its axis; without it every child is visited.
func (b *Box) spanCulls() bool { return b.span.ordered && !b.span.open && b.culls() }

// spanRun is the run of the span's kids whose slots, where b's lag puts
// them, grown by the reach and mapped by cv when it is not nil (into its
// device pixels), meet lo to hi along the axis.
func (b *Box) spanRun(cv *render.Canvas, lo, hi int) []int {
	s := &b.span
	reach := render.UniformInsets(s.reach)
	extent := func(k int) (int, int) {
		r := reach.Grow(b.trueSlot(nodeOf(b.child[s.kids[k]].w)))
		if cv != nil {
			r = cv.MapRect(r)
		}
		return rectSpan(r, s.axis)
	}
	from := sort.Search(len(s.kids), func(k int) bool { _, end := extent(k); return end > lo })
	to := from + sort.Search(len(s.kids)-from, func(k int) bool { start, _ := extent(from + k); return start >= hi })
	return s.kids[from:to]
}

// within is the run of the span's kids whose slots, grown by the reach,
// meet cv's clip along the axis; false when the span cannot say, and
// every child is visited.
func (s *boxSpan) within(cv *render.Canvas, b *Box) (kids []int, ok bool) {
	if !b.spanCulls() {
		return nil, false
	}
	clip := cv.Clip()
	lo, hi := rectSpan(clip, s.axis)
	return b.spanRun(cv, lo, hi), true
}

// appendDamageKids appends the children a damage walk under clip
// visits: the run of the span's kids meeting it, whose damage alone the
// clip lets through; every child when the span cannot say or an arrange
// since the last full walk may have left any child owing its old place.
func (b *Box) appendDamageKids(buf []Widget, clip render.Rect) []Widget {
	if !b.spanCulls() || !b.span.drained {
		b.span.drained = b.span.ordered
		return b.AppendChildren(buf)
	}
	lo, hi := rectSpan(clip, b.span.axis)
	for _, i := range b.spanRun(nil, lo, hi) {
		buf = append(buf, b.child[i].w)
	}
	return buf
}
