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
	s.axis, s.reach, s.open = b.axis, 0, false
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
		if n.sticky || n.effLayoutMotion(c.w) != LayoutMotionNone || len(s.kids) > 0 && lo < end {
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
// bubbleInk tells it each child whose ink settled anew.
type inkNoter interface{ noteKidInk(kid *node) }

func noteKidInk(p Widget, kid *node) {
	if s, ok := p.(inkNoter); ok {
		s.noteKidInk(kid)
	}
}

// within is the run of the span's kids whose slots, grown by the reach,
// meet cv's clip along the axis; false when the span cannot say, and
// every child is visited.
func (s *boxSpan) within(cv *render.Canvas, b *Box) (kids []int, ok bool) {
	if !s.ordered || s.open || !cullInk {
		return nil, false
	}
	clip := cv.PushClipDevice(render.Rect{})
	cv.PopClip(clip)
	clipLo, clipHi := rectSpan(clip, s.axis)
	reach := render.UniformInsets(s.reach)
	extent := func(k int) (int, int) {
		return rectSpan(cv.MapRect(reach.Grow(b.trueSlot(nodeOf(b.child[s.kids[k]].w)))), s.axis)
	}
	lo := sort.Search(len(s.kids), func(k int) bool { _, hi := extent(k); return hi > clipLo })
	hi := lo + sort.Search(len(s.kids)-lo, func(k int) bool { start, _ := extent(lo + k); return start >= clipHi })
	return s.kids[lo:hi], true
}
