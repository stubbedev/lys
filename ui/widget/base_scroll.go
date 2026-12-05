package widget

import "github.com/stubbedev/lys/lib/render"

// baseScroll is what a widget defined outside the kit opts into to move
// its pixels on a scroll, as the kit's List and Scroll do.
type baseScroll struct {
	// view is the clipping viewport its content scrolls in; set, the
	// widget is a scrolled view.
	view render.Rect
	on   bool
	// shift is the move its layout made since the damage walk last
	// drained it.
	shift viewShift
	// host is the widget painting nothing but its children, so a view
	// inside it may move its pixels through it.
	host bool
}

// SetScrollView declares view, inside the widget's bounds, the clipping
// viewport its content scrolls in: a ScrollShift then moves the pixels
// on show instead of repainting them, wherever nothing paints over the
// view. Paint through PaintView. A widget that never calls it is no
// scrolled view.
func (b *Base) SetScrollView(view render.Rect) {
	b.scroll.view, b.scroll.on = view, true
}

// ScrollShift runs layout, which arranges the content moved by dx, dy
// logical pixels (whole device pixels at the tree's scale), and records
// the move: the frame copies the view's pixels and owes only what the
// move exposed and what layout changed. A layout that breaks the move
// (a child arranged anywhere but its old place moved by dx, dy)
// repaints the view.
func (b *Base) ScrollShift(dx, dy int, layout func()) {
	t := b.scratch()
	st := t.beginShift(b.scroll.view, false)
	layout()
	if t.endShift(st) || !b.scroll.on {
		b.Invalidate()
		return
	}
	b.scroll.shift.dx += dx
	b.scroll.shift.dy += dy
	b.markBranchStale()
	markDamage()
	b.markSub(damageState)
}

// PaintView paints the content through paint, clipped to the scroll
// view, and notes whether it painted anything the clip does not hold,
// which a copy of the view could not carry.
func (b *Base) PaintView(cv *render.Canvas, paint func(cv *render.Canvas)) {
	prev := cv.PushClip(b.scroll.view)
	deferred := cv.Overlays()
	paint(cv)
	b.noteEscapes(cv, b.scroll.view, prev, deferred)
	cv.PopClip(prev)
}

// SetPaintsOnlyChildren declares that the widget paints nothing of its
// own over its children, so a scrolled view among them may move its
// pixels where no sibling covers them.
func (b *Base) SetPaintsOnlyChildren(on bool) { b.scroll.host = on }

// onlyChildrenPainter is a widget declared to paint nothing of its own
// over its children.
type onlyChildrenPainter interface{ paintsOnlyChildren() bool }

func (b *Base) paintsOnlyChildren() bool { return b.scroll.host }

func (b *Base) damageClip() (render.Rect, bool, bool) {
	return b.scroll.view, b.scroll.on, !b.escapes()
}

func (b *Base) drainScroll(c *DamageCollector) {
	if !b.scroll.on {
		return
	}
	c.carriedRects = c.carriedRects[:0]
	blit := b.scroll.shift.moved() && b.self != nil && b.blittable(c, b.self, b.scroll.view)
	b.takeShift(c, &b.scroll.shift, b.scroll.view, b.scroll.view, blit)
}

func (b *Base) clearOver(c *DamageCollector, self Widget, area render.Rect) bool {
	if !b.scroll.host || b.self == nil {
		return false
	}
	ch, ok := b.self.(childser)
	return ok && coverSiblings(c, ch.Children(), self, area)
}
