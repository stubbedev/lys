package widget

import (
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/ui/internal/style"
)

// Pile defaults: the cards peeking behind the front, the step each
// shows past the previous one, the scale and opacity each level of
// depth keeps of the card in front of it, and the gap between cards
// expanded, the step and the gap at scale 1.
const (
	pilePeek        = 2
	pilePeekOffset  = 8
	pilePeekScale   = 0.94
	pilePeekOpacity = 0.7
	pileSpacing     = 8
	pileFrontClass  = "front"
	pilePeekClass   = "peek"
	pileBuriedClass = "buried"
	pileOpenClass   = "expanded"
)

// Pile stacks its children as cards: collapsed, the front card (index
// 0) shows whole and the next few peek out past one edge of it, each a
// step further, scaled down about its middle and fainter, showing only
// their box (background,
// border, shadow; through a box-less single-child wrapper such as a
// SwipeDismiss or Revealer, the box inside it) and never their
// content; expanded, the cards lay out
// as a column with a gap. The change between the two moves the cards
// on their layout motion, which a pile opts its children into
// (smooth) unless the stylesheet's -lys-layout-motion says otherwise.
//
// The pile carries the `expanded` class while expanded; its children
// carry `front`, `peek` or `buried` (deeper than the peek, neither
// painted nor hit). Collapsed, only the front card takes the pointer.
type Pile struct {
	node
	last     arrangement
	kids     []Widget
	expanded bool
	peek     int
	offset   int
	scale    float32
	opacity  float32
	spacing  int
	edge     Edge
	// shown is the buffer visible fills, kept between calls so a frame
	// painting or hit testing the pile allocates nothing.
	shown []Widget
}

// NewPile returns an empty, collapsed pile peeking two cards past its
// bottom edge.
func NewPile() *Pile {
	return &Pile{peek: pilePeek, offset: atScale(pilePeekOffset), scale: pilePeekScale, opacity: pilePeekOpacity, spacing: atScale(pileSpacing), edge: EdgeBottom}
}

func (p *Pile) elementName() (Widget, string) { return p, "pile" }

// Append adds w behind the other cards.
func (p *Pile) Append(w Widget) { p.Insert(len(p.kids), w) }

// Insert adds w at index i (clamped): 0 is the front.
func (p *Pile) Insert(i int, w Widget) {
	i = min(max(i, 0), len(p.kids))
	p.kids = slices.Insert(p.kids, i, w)
	if n := nodeOf(w); n != nil && n.layoutMotionValue() == LayoutMotionNone {
		n.SetLayoutMotion(LayoutMotionSmooth)
	}
	setParents(p, w)
	p.restack()
}

// Remove detaches w; a widget not in the pile is left alone.
func (p *Pile) Remove(w Widget) {
	i := slices.Index(p.kids, w)
	if i < 0 {
		return
	}
	p.kids = slices.Delete(p.kids, i, i+1)
	notifyRemoved(w)
	clearParents(w)
	p.restack()
}

// Children returns the cards, front first.
func (p *Pile) Children() []Widget { return slices.Clone(p.kids) }

// AppendChildren is Children into buf.
func (p *Pile) AppendChildren(buf []Widget) []Widget { return append(buf, p.kids...) }

func (p *Pile) appendPaintOrder(buf []Widget) []Widget {
	from := len(buf)
	buf = append(buf, p.kids...)
	slices.Reverse(buf[from:])
	return buf
}

// SetExpanded lays the cards out as a column (true) or stacks them.
func (p *Pile) SetExpanded(on bool) {
	if p.expanded == on {
		return
	}
	p.expanded = on
	p.restack()
}

// Expanded reports whether the cards lay out as a column.
func (p *Pile) Expanded() bool { return p.expanded }

// SetPeek sets how many cards peek behind the front collapsed; below 0
// it is 0.
func (p *Pile) SetPeek(n int) {
	if n = max(n, 0); n != p.peek {
		p.peek = n
		p.restack()
	}
}

// SetPeekOffset sets the step, in logical pixels, each peeking card
// shows past the one in front of it.
func (p *Pile) SetPeekOffset(px int) {
	if px != p.offset {
		p.offset = px
		p.InvalidateLayout()
	}
}

// SetPeekScale sets the size, as a fraction in (0, 1], each level of
// depth keeps of the card in front of it, both sides scaling about the
// card's middle.
func (p *Pile) SetPeekScale(f float32) {
	if f = min(1, max(0.01, f)); f != p.scale {
		p.scale = f
		p.InvalidateLayout()
	}
}

// SetPeekOpacity sets the opacity, as a fraction in [0, 1], each level
// of depth keeps of the card in front of it.
func (p *Pile) SetPeekOpacity(f float32) {
	if f = min(1, max(0, f)); f != p.opacity {
		p.opacity = f
		p.Invalidate()
	}
}

// depthPow is f to the power d, one factor per level of depth.
func depthPow(f float32, d int) float32 { return float32(gomath.Pow(float64(f), float64(d))) }

// SetSpacing sets the gap between expanded cards.
func (p *Pile) SetSpacing(px int) {
	if px != p.spacing {
		p.spacing = px
		p.InvalidateLayout()
	}
}

// SetPeekEdge sets the edge the cards peek past: EdgeBottom for a pile
// hanging from the top of the screen, EdgeTop for one standing on the
// bottom, whose front card then sits lowest. Expanded, the front card
// stays at that same end of the column.
func (p *Pile) SetPeekEdge(e Edge) {
	if e != EdgeTop {
		e = EdgeBottom
	}
	if e != p.edge {
		p.edge = e
		p.InvalidateLayout()
	}
}

// childMotionOrigin is the end of the pile its front card sits at: a
// pile standing on its bottom edge grows and shrinks upward, so its
// cards spring from where they showed above that edge, not from its
// top, which moves with every change of its height.
func (p *Pile) childMotionOrigin() (x, y int) {
	if p.edge == EdgeTop {
		return p.bounds.X, p.bounds.Y + p.bounds.H
	}
	return p.bounds.X, p.bounds.Y
}

// shownPeeks is how many cards peek behind the front, collapsed, of
// visible cards shown.
func (p *Pile) shownPeeks(visible int) int {
	return max(0, min(p.peek, visible-1))
}

// visible are the children that take part in layout, front first, in
// the pile's buffer: valid until the next call.
func (p *Pile) visible() []Widget {
	p.shown = p.shown[:0]
	for _, w := range p.kids {
		if ownVisible(w) {
			p.shown = append(p.shown, w)
		}
	}
	return p.shown
}

// restack owes the cards a relayout in their new order or state.
func (p *Pile) restack() {
	p.InvalidateLayout()
	restyleChildren(p)
}

// syncClasses moves the state classes onto the pile and its cards: a
// shown card at depth d is the front at 0, collapsed a peek up to the
// peek count and buried past it.
func (p *Pile) syncClasses() {
	p.SetClass(pileOpenClass, p.expanded)
	peeks, d := p.shownPeeks(len(p.visible())), 0
	for _, w := range p.kids {
		c, ok := w.(interface{ SetClass(string, bool) })
		shown := ownVisible(w)
		if ok {
			c.SetClass(pileFrontClass, shown && d == 0)
			c.SetClass(pilePeekClass, shown && !p.expanded && d > 0 && d <= peeks)
			c.SetClass(pileBuriedClass, shown && !p.expanded && d > peeks)
		}
		if shown {
			d++
		}
	}
}

// Measure is the front card and its peeks collapsed, the column of
// cards expanded, inside the pile's CSS box.
func (p *Pile) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := p.measureHit(axis, forSize); ok {
		return sz
	}
	v := p.style(p)
	return p.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		vis := p.visible()
		var req Sizes
		for i, w := range vis {
			n := measureChild(p, w, axis, forSize)
			switch {
			case axis == Row:
				req = req.widest(n)
			case p.expanded && i > 0:
				req = req.plus(n.grow(p.spacing))
			case i == 0:
				req = n
			}
		}
		if axis == Column && !p.expanded && len(vis) > 0 {
			req = req.grow(p.shownPeeks(len(vis)) * p.offset)
		}
		return req
	}))
}

// Arrange places the cards: collapsed, the front at the end away from
// the peek edge and each peek at the front's rect, narrowed and shifted
// toward the edge, the buried ones under the last peek; expanded, a
// column from the front's end.
func (p *Pile) Arrange(r render.Rect) {
	if p.last.holds(p, r) {
		return
	}
	defer p.last.begin(&p.node, r).end()
	p.syncClasses()
	border, inner := boxRects(boxOf(p.style(p), render.Insets{}), r)
	p.node.Arrange(border)
	vis := p.visible()
	if len(vis) == 0 {
		return
	}
	height := func(w Widget) int { return measureChild(p, w, Column, inner.W).Nat }
	if p.expanded {
		y := inner.Y
		if p.edge == EdgeTop {
			y = inner.Y + inner.H
		}
		for _, w := range vis {
			h := height(w)
			if p.edge == EdgeTop {
				y -= h
				arrangeChild(w, render.Rect{X: inner.X, Y: y, W: inner.W, H: h})
				y -= p.spacing
				continue
			}
			arrangeChild(w, render.Rect{X: inner.X, Y: y, W: inner.W, H: h})
			y += h + p.spacing
		}
		return
	}
	peeks := p.shownPeeks(len(vis))
	front := render.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: height(vis[0])}
	step := p.offset
	if p.edge == EdgeTop {
		front.Y = inner.Y + inner.H - front.H
		step = -step
	}
	for i, w := range vis {
		d := min(i, peeks)
		s := depthPow(p.scale, d)
		cw, ch := int(math.Round(float64(float32(front.W)*s))), int(math.Round(float64(float32(front.H)*s)))
		r := render.Rect{X: front.X + (front.W-cw)/2, W: cw, H: ch}
		// The card's far edge shows d steps past the front's.
		if p.edge == EdgeTop {
			r.Y = front.Y + d*step
		} else {
			r.Y = front.Y + front.H + d*step - ch
		}
		arrangeChild(w, r)
	}
}

// Paint draws the cards back to front: collapsed, the peeks as their
// own boxes only, then the front whole; expanded, every card.
func (p *Pile) Paint(cv *render.Canvas) {
	paintCSSBox(cv, p.style(p), p.bounds)
	vis := p.visible()
	if p.expanded {
		for _, w := range slices.Backward(vis) {
			PaintChild(cv, w)
		}
		return
	}
	peeks := p.shownPeeks(len(vis))
	for i := len(vis) - 1; i > 0; i-- {
		w := vis[i]
		n := nodeOf(w)
		if n == nil {
			continue
		}
		// Every card's spring keeps moving, buried ones too, so expanding
		// sets out from under the pile; a buried card shows only on its
		// way down from an expanded column.
		if flying := n.moving(w); i > peeks && !flying {
			continue
		}
		shown := ShownRect(w)
		if box, bn := peekBox(w); bn != nil {
			r := ShownRect(box)
			r.X, r.Y = r.X+shown.X-n.bounds.X, r.Y+shown.Y-n.bounds.Y
			prev := cv.PushAlpha(float64(depthPow(p.opacity, min(i, peeks))))
			paintCSSBox(cv, bn.style(box), r)
			cv.PopAlpha(prev)
		}
	}
	if len(vis) > 0 {
		PaintChild(cv, vis[0])
	}
}

// peekBox is the widget whose box a peeking card w shows: w when it
// paints a box of its own, else, through wrappers that paint none and
// hold one child (a SwipeDismiss, a Revealer), the first descendant
// that does; nil when none does.
func peekBox(w Widget) (Widget, *node) {
	for w != nil {
		n := nodeOf(w)
		if n == nil {
			return nil, nil
		}
		if v := n.style(w); pickc(0, v, style.PropBackgroundColor, 0) != 0 || hasBoxLayers(v) {
			return w, n
		}
		kids := styleKids(w)
		if len(kids) != 1 {
			return nil, nil
		}
		w = kids[0]
	}
	return nil, nil
}

// HitTest is the front card collapsed, any card expanded, else the
// pile within its bounds.
func (p *Pile) HitTest(pt Point) Widget {
	vis := p.visible()
	if !p.expanded && len(vis) > 0 {
		vis = vis[:1]
	}
	for _, w := range vis {
		if hit := w.HitTest(pt); hit != nil {
			return hit
		}
	}
	return p.HitLeaf(p, pt)
}
