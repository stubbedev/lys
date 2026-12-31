package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

const scrollOverscan = 64

// DeviceGrid is the step a scroll offset moves in, in logical pixels:
// the least whole logical distance that is whole in device pixels too at
// the device scale w's tree presents at, so every step can move pixels
// rather than repaint the view (two at 1.5, four at 1.25, one at a whole
// scale or while the scale is unknown).
func DeviceGrid(w Widget) int {
	scale := DeviceScaleOf(w)
	if scale.Num <= 0 {
		return 1
	}
	a, b := scale.Num, scale.Denom
	for b != 0 {
		a, b = b, a%b
	}
	return scale.Denom / a
}

// onGrid is v at the nearest multiple of g, at most limit, the
// offset's end, which scrollSpan keeps on the grid.
func onGrid(v, g, limit int) int {
	return min(limit, (v+g/2)/g*g)
}

// onSteps is the distance d as the nearest whole number of steps of g.
func onSteps(d, g int) int {
	if d < 0 {
		return -onSteps(-d, g)
	}
	return (d + g/2) / g * g
}

// scrollSpan is how far content scrolls past view, rounded up onto the
// grid g: the offset showing the content's end is then a step a frame
// can copy, the content ending less than g px short of the view's end,
// where an end between device pixels moved every pixel of the view by
// a fraction of one.
func scrollSpan(content, view, g int) int {
	return (max(0, content-view) + g - 1) / g * g
}

// ScrollMove is a viewport whose pixels moved by DX, DY as they stand:
// a frame can copy them there instead of painting them, and owes only
// what the move exposed, which the damage holds. All in logical pixels.
type ScrollMove struct {
	View   render.Rect
	DX, DY int
}

type viewShift struct{ dx, dy int }

func (s viewShift) moved() bool { return s.dx != 0 || s.dy != 0 }

func (s viewShift) minus(o viewShift) viewShift { return viewShift{s.dx - o.dx, s.dy - o.dy} }

// addLag moves the box's children by dx, dy as far as their fields know:
// each stands its lag, the box's less what it last took in, from where
// they say (lag). A box lagging counts among its tree's culled, so a
// bounds read settles.
func (b *Box) addLag(dx, dy int) {
	b.lag.dx += dx
	b.lag.dy += dy
	if !b.lag.moved() || b.lags {
		return
	}
	b.lags = true
	b.scratch().culled++
}

// endLag drops the box's lag once an arrange placed every child anew.
func (b *Box) endLag() {
	b.lag = viewShift{}
	if b.lags {
		b.lags = false
		b.scratch().culled--
	}
}

// trueSlot is where the child n of b stands: its slot moved by its lag.
func (b *Box) trueSlot(n *node) render.Rect {
	d := b.lag.minus(n.shiftSeen)
	return n.slot.Shifted(d.dx, d.dy)
}

// lagHost is a container whose children may lag behind its moves: a
// Box, or a type embedding one.
type lagHost interface{ shiftBox() *Box }

func (b *Box) shiftBox() *Box { return b }

// lag is how far n's box moved it since n last took a move in, and
// that box; zero when n stands where its fields say.
func (n *node) lag() (viewShift, *Box) {
	pn := n.parentNode
	if pn == nil || !pn.lags || !n.slotSet {
		return viewShift{}, nil
	}
	h, ok := n.parent.(lagHost)
	if !ok {
		return viewShift{}, nil
	}
	b := h.shiftBox()
	return b.lag.minus(n.shiftSeen), b
}

// settleLag takes n's lag in as a cull takes a move: its slot, bounds
// and ink move, its subtree waiting for a read to place it. It reports
// whether n lagged.
func (n *node) settleLag() bool {
	d, b := n.lag()
	if !d.moved() {
		return false
	}
	n.slot = n.slot.Shifted(d.dx, d.dy)
	n.shiftSeen = b.lag
	n.cullBy(d.dx, d.dy)
	return true
}

// dropLags settles every child lagging behind n, a box leaving its tree,
// whose count of culled it leaves.
func (n *node) dropLags(old *treeState) {
	if !n.lags {
		return
	}
	if h, ok := n.self.(lagHost); ok {
		h.shiftBox().settleKids()
	}
	n.lags = false
	old.culled--
}

// settleKids takes every child's lag in, as an arrange placing them all
// again needs: where their fields say is where they stand.
func (b *Box) settleKids() {
	if !b.lags {
		return
	}
	for _, c := range b.child {
		if n := nodeOf(c.w); n != nil {
			n.settleLag()
		}
	}
}

func (t *treeState) beginShift(view render.Rect, culling bool) shiftState {
	st := t.shift
	t.shift.shifted, t.shiftBroken = true, false
	if !culling {
		return st
	}
	cull := render.UniformInsets(scrollOverscan).Grow(view)
	if t.shift.culling {
		cull = cull.Intersect(t.shift.cull)
	}
	t.shift.culling, t.shift.cull = true, cull
	return st
}

func (t *treeState) endShift(st shiftState) (broken bool) {
	broken = t.shiftBroken
	t.shift = st
	t.shiftBroken = st.shifted && broken
	return broken
}

func (n *node) cullBy(dx, dy int) {
	n.bounds = n.bounds.Shifted(dx, dy)
	n.inkBox = n.inkBox.Shifted(dx, dy)
	n.solidBox = n.solidBox.Shifted(dx, dy)
	if !n.culled {
		n.culled = true
		n.scratch().culled++
	}
}

func (n *node) settleCulled() {
	var top *node
	for a := n; a != nil; a = parentNodeOf(a) {
		a.settleLag()
		if a.culled {
			top = a
		}
	}
	if top == nil || top.self == nil {
		return
	}
	t := top.scratch()
	st := t.beginShift(render.Rect{}, false)
	wasCulling := t.shift.culling
	t.shift.culling = false
	wasReading := t.reading
	t.reading = true
	t.unculling++
	ArrangeOwn(top.self, top.slot)
	t.unculling--
	t.reading = wasReading
	t.shift.culling = wasCulling
	t.endShift(st)
}

// settleShiftable records whether a move can follow the arrangement:
// every shown child placed in flow at a slot that moves with the box. An
// empty box lays its in-flow children at the origin, wherever it stands,
// so a move leaves them where they are.
func (b *Box) settleShiftable(inner render.Rect) {
	b.shiftable = len(b.departing) == 0
	b.endLag()
	for _, c := range b.child {
		n := nodeOf(c.w)
		if n != nil {
			n.shiftSeen = viewShift{}
		}
		switch {
		case n == nil:
			b.shiftable = false
		case n.lazyKid == lazyDeferred:
			// A child held back past the reach paints nothing and
			// holds no slot: it reads no style until a layout lays it.
		case !ownVisible(c.w):
			n.slotSet = false
		case flowOf(c.w) == flowOut:
			b.shiftable = false
		case inner.Empty():
			n.slotSet = false
		case !n.slotSet:
			b.shiftable = false
		}
	}
}

// noteEscapes records, after a clipping view painted its content under
// the clip prev was the device clip before, whether the content deferred
// top-layer paints past deferred, which its clip does not hold: a view
// whose content paints only inside its clip may move its pixels. A paint
// clipped short of the view may have skipped such content, so it keeps
// an escape it saw before.
func (n *node) noteEscapes(cv *render.Canvas, view, prev render.Rect, deferred int) {
	dev := cv.MapRect(view)
	n.setEscapes(cv.Overlays() > deferred || n.escapes() && dev.Intersect(prev) != dev)
}

// shifter is a scrolled child that can follow its viewport's offset by
// moving what it laid out, rather than laying it out again.
type shifter interface{ canShift() bool }

// canShift lets a clamp pass the move to its root: its own layout reads
// only the width it is given, which a move keeps.
func (c *Clamp) canShift() bool {
	s, ok := c.root.(shifter)
	return ok && s.canShift()
}

func (b *Box) canShift() bool {
	return !b.relayout && b.shiftable && b.last.movesWhole()
}

// shiftTo moves the box and what it laid out by where r moved it from
// its last rect. The children move by the box's lag, which grows by the
// move: one placed again or culled takes it in, and with an ordered span
// under a culling move only the run meeting the cull is visited, the
// rest lagging (lag) at no cost until a read settles them.
func (b *Box) shiftTo(t *treeState, r render.Rect) {
	dx, dy := r.X-b.last.rect.X, r.Y-b.last.rect.Y
	b.last.rect = r
	ink, solid, closed := b.inkBox, b.solidBox, b.inkClosed
	border, _ := boxRects(b.box(b.style(b)), r)
	b.ArrangeRoot(border)
	b.addLag(dx, dy)
	if kids, ok := b.shiftRun(t); ok {
		for _, i := range kids {
			c := b.child[i]
			n := nodeOf(c.w)
			n.shifts++
			n.slot = b.trueSlot(n)
			n.shiftSeen = b.lag
			ArrangeOwn(c.w, n.slot)
		}
		b.keepInk(ink, solid, closed, dx, dy)
		return
	}
	for _, c := range b.child {
		n := nodeOf(c.w)
		if !n.slotSet {
			continue
		}
		n.shifts++
		d := b.lag.minus(n.shiftSeen)
		n.shiftSeen = b.lag
		if n.rare != nil && n.rare.sticky {
			restick(c.w, n, d.dx, d.dy)
			continue
		}
		n.slot = n.slot.Shifted(d.dx, d.dy)
		if t.shift.culling && n.inkClosed && n.inkBox.Shifted(d.dx, d.dy).Intersect(t.shift.cull).Empty() {
			n.cullBy(d.dx, d.dy)
			n.bubbleInk()
			continue
		}
		ArrangeOwn(c.w, n.slot)
	}
}

// shiftRun is the run of the span's kids whose slots, where the box's
// lag puts them and grown by the span's reach, meet the cull along the
// axis; false when the move does not cull or the span cannot say, and
// every child is visited.
func (b *Box) shiftRun(t *treeState) (kids []int, ok bool) {
	if !t.shift.culling || !b.spanCulls() {
		return nil, false
	}
	lo, hi := rectSpan(t.shift.cull, b.span.axis)
	return b.spanRun(nil, lo, hi), true
}

// keepInk keeps the ink the box held before a move that visited only
// the run meeting the cull, moved with it: the children left lagging
// carry theirs up no more, and everything the box laid out moved alike.
func (b *Box) keepInk(ink, solid render.Rect, closed bool, dx, dy int) {
	if !closed {
		b.inkClosed = false
	} else if b.inkClosed && !b.inkClips() {
		b.inkBox = b.inkBox.Union(ink.Shifted(dx, dy))
		b.solidBox = b.solidBox.Union(solid.Shifted(dx, dy))
	}
	b.bubbleInk()
}

// restick places a sticky widget again after its parent moved by dx, dy:
// its flow rect moves with the content, the constraint holds it against
// the view, and it owes its place before and after, which the moved
// view's damage also owes where the copy carried them.
func restick(w Widget, n *node, dx, dy int) {
	before := n.bounds
	arrangeAt(w, n.style(w), n.rare.stickyFlow.Shifted(dx, dy))
	if n.bounds == before.Shifted(dx, dy) {
		return
	}
	n.InvalidateRect(before)
	n.Invalidate()
}

func (n *node) drainShift(c *DamageCollector, sh *viewShift, view, area render.Rect, blit bool) {
	moved := *sh
	*sh = viewShift{}
	if !moved.moved() || n.invalid {
		return
	}
	st := n.rareState()
	if !blit || !c.takesMoves || max(moved.dx, -moved.dx) >= area.W || max(moved.dy, -moved.dy) >= area.H {
		st.extras = append(st.extras, view)
		return
	}
	c.moves = append(c.moves, ScrollMove{View: area, DX: moved.dx, DY: moved.dy})
	c.shiftNext = moved
	switch {
	case moved.dy < 0:
		st.extras = append(st.extras, render.Rect{X: area.X, Y: area.Y + area.H + moved.dy, W: area.W, H: -moved.dy})
	case moved.dy > 0:
		st.extras = append(st.extras, render.Rect{X: area.X, Y: area.Y, W: area.W, H: moved.dy})
	}
	switch {
	case moved.dx < 0:
		st.extras = append(st.extras, render.Rect{X: area.X + area.W + moved.dx, Y: area.Y, W: -moved.dx, H: area.H})
	case moved.dx > 0:
		st.extras = append(st.extras, render.Rect{X: area.X, Y: area.Y, W: moved.dx, H: area.H})
	}
	st.extras = view.AppendSubtract(st.extras, area)
}

// wholeOn is the part of r whose edges lie on the grid g, which holds
// whole device pixels alone.
func wholeOn(r render.Rect, g int) render.Rect {
	x, y := -snapDown(-r.X, g), -snapDown(-r.Y, g)
	return render.Rect{X: x, Y: y, W: snapDown(r.X+r.W, g) - x, H: snapDown(r.Y+r.H, g) - y}
}

// takeShift drains a view's shift as drainShift does, and owes the
// rects a copied view carried over. Only the whole device pixels of area
// are copied: one an edge of it cuts through shows what lies beside the
// view too, which does not move, so it is painted.
func (n *node) takeShift(c *DamageCollector, sh *viewShift, view, area render.Rect, blit bool) {
	moved := *sh
	if blit {
		area = wholeOn(area, DeviceGrid(n.self))
	}
	n.drainShift(c, sh, view, area, blit)
	if !blit || !moved.moved() {
		return
	}
	st := n.rareState()
	for _, cover := range c.carriedRects {
		st.extras = append(st.extras, cover)
		if to := cover.Shifted(moved.dx, moved.dy).Intersect(area); !to.Empty() {
			st.extras = append(st.extras, to)
		}
	}
	c.carriedRects = c.carriedRects[:0]
}

// flatBehind reports whether n paints area one flat color, or nothing,
// behind its children: inside its border, clear of the squares its
// rounded corners (and a device pixel of their antialiasing) clip.
func flatBehind(n *node, w Widget, area render.Rect) bool {
	if !flatPaint(n, w) {
		return false
	}
	v := n.style(w)
	if pickc(0, v, style.PropBackgroundColor, 0) == 0 && borderOf(v).Zero() {
		return true
	}
	return insideBox(v, n.bounds, area)
}

// insideBox reports whether area lies inside the border of the box b
// under v, clear of its rounded corners.
func insideBox(v *style.Values, b, area render.Rect) bool {
	if area.Intersect(borderOf(v).Shrink(b)) != area {
		return false
	}
	c := radiusOr(v, 0)
	for _, corner := range [4]render.Rect{
		{X: b.X, Y: b.Y, W: c.TopLeft + 1, H: c.TopLeft + 1},
		{X: b.X + b.W - c.TopRight - 1, Y: b.Y, W: c.TopRight + 1, H: c.TopRight + 1},
		{X: b.X + b.W - c.BottomRight - 1, Y: b.Y + b.H - c.BottomRight - 1, W: c.BottomRight + 1, H: c.BottomRight + 1},
		{X: b.X, Y: b.Y + b.H - c.BottomLeft - 1, W: c.BottomLeft + 1, H: c.BottomLeft + 1},
	} {
		if c != (render.Corners{}) && !area.Intersect(corner).Empty() {
			return false
		}
	}
	return true
}

// flatPaint reports whether w paints its box in flat color, border and
// outer shadow alone: nothing it paints inside its box varies across
// it, and no motion, transition or effect is under way on it.
func flatPaint(n *node, w Widget) bool {
	v := n.style(w)
	if n.sharedTagOf() != "" || n.motion() != nil || n.anims != nil || n.transitioning() || n.pseudo != nil {
		return false
	}
	if effectsHeavy(v) || v.Has(style.PropTransform) || v.Has(style.PropBackdropFilter) || v.Bg.Painted() || borderImagePainted(v) {
		return false
	}
	for _, sh := range v.Shadow.List() {
		if sh.Inset {
			return false
		}
	}
	return true
}

// anchoredWidth reports whether w paints the same pixels left of its
// right edge whatever its width: a container painting its CSS box and
// its children, which arrange themselves, or an app's widget built on
// one that paints exactly as it does (paintsAs), or a widget defined
// outside the kit that paints only its children; and edge, how far left
// of that edge it paints what follows the edge (a scroll's bars).
func anchoredWidth(w Widget) (edge int, ok bool) {
	switch v := w.(type) {
	case *Sheet:
		return 0, !v.showing()
	case *Morph:
		return 0, v.paintsOnlyChild()
	}
	b, ok := w.(inkBounder)
	if !ok {
		return 0, false
	}
	owner, _, closed := b.ownInk()
	if !closed || owner != w && !paintsAs(w, owner) {
		return 0, false
	}
	switch v := owner.(type) {
	case *Box, *Overlay:
		return 0, true
	case *composite:
		return 0, !v.boxed && v.surface == nil || v.surfaceRadius == 0 && v.surfaceRing == 0
	case *Stack:
		return 0, !v.Switching()
	case *Scroll:
		return atScale(gutter) + 2*atScale(barInset), true
	case onlyChildrenPainter:
		return 0, v.paintsOnlyChildren()
	}
	return 0, false
}

// shiftHost is a container a scrolled view inside it can move its
// pixels through: clearOver reports whether, besides child, it paints
// nothing over area but what bounds itself, and appends what does to the
// collector's carried rects, owed where it stands and where a copy
// carries it.
type shiftHost interface {
	clearOver(c *DamageCollector, child Widget, area render.Rect) bool
}

// clearOfSiblings reports whether nothing p paints besides self covers
// area but what the collector's carried rects then hold. A container that is no
// shiftHost may paint anything, so it refuses.
func clearOfSiblings(c *DamageCollector, p Widget, self Widget, area render.Rect) bool {
	h, ok := p.(shiftHost)
	return ok && h.clearOver(c, self, area)
}

// coverSiblings is clearOver for children painted in one plane: each
// shown child but self whose paint meets area is a cover.
func coverSiblings(c *DamageCollector, kids []Widget, self Widget, area render.Rect) bool {
	at := nodeOf(self)
	for _, k := range kids {
		if nodeOf(k) != at && !coverSibling(c, k, area) {
			return false
		}
	}
	return true
}

func coverSibling(c *DamageCollector, k Widget, area render.Rect) bool {
	if !ownVisible(k) {
		return true
	}
	n := nodeOf(k)
	if n == nil {
		return false
	}
	n.settleLag()
	box := n.coverBox()
	if cover := box.Intersect(area); !cover.Empty() {
		c.carriedRects = append(c.carriedRects, cover)
	}
	return true
}

// coverBox is what a widget paints, as far as a move beside it knows:
// its audited ink, or else what it repaints when it changes, its bounds
// grown by its CSS ink, and its focus ring while it holds the focus.
func (n *node) coverBox() render.Rect {
	switch {
	case n.inkClosed && n.focusWithin > 0:
		return n.inkBox
	case n.inkClosed:
		return n.solidBox
	case n.focusWithin > 0:
		return focusInk().Grow(n.ink.Grow(n.bounds))
	}
	return n.ink.Grow(n.bounds)
}

func (b *Box) clearOver(c *DamageCollector, self Widget, area render.Rect) bool {
	at := nodeOf(self)
	for _, k := range b.child {
		if nodeOf(k.w) != at && !coverSibling(c, k.w, area) {
			return false
		}
	}
	return true
}

func (o *Overlay) clearOver(c *DamageCollector, self Widget, area render.Rect) bool {
	return coverSiblings(c, o.kids, self, area)
}

func (*Scroll) clearOver(*DamageCollector, Widget, render.Rect) bool { return true }

// clearOver lets a stack at rest pass a move: it paints only its visible
// page, while a switch paints both through layers.
func (s *Stack) clearOver(*DamageCollector, Widget, render.Rect) bool { return s.prev == "" }

// clearOver lets a switch of layouts pass a move: it paints only the one
// showing.
func (*layoutSwitch) clearOver(*DamageCollector, Widget, render.Rect) bool { return true }

func (*Clamp) clearOver(*DamageCollector, Widget, render.Rect) bool { return true }

// clearOver lets a crossfade at rest pass a move from its child: it
// paints only the child, while a fade paints the frame it fades from
// over it.
func (f *Crossfade) clearOver(*DamageCollector, Widget, render.Rect) bool { return !f.Fading() }

// clearOver lets a revealer at rest, shown whole, pass a move from its
// child, which it then paints directly: a transition, and the frame one
// lands on, paint it through a layer.
func (r *Revealer) clearOver(*DamageCollector, Widget, render.Rect) bool {
	return r.shows() && (r.shownTransition() == RevealNone || r.progress >= 1) && r.layer == nil
}

// clearOver lets a paned pass a move from either pane: its divider lies
// beside both.
func (p *Paned) clearOver(c *DamageCollector, self Widget, area render.Rect) bool {
	return coverSiblings(c, p.Children(), self, area)
}

// clearOver lets a terminal pass a move from its cells where the ground
// it paints behind them is flat.
func (t *TerminalView) clearOver(_ *DamageCollector, _ Widget, area render.Rect) bool {
	v := t.style(t)
	return insideBox(v, t.insets().margin.Shrink(t.bounds), area)
}

func (*Sidebar) clearOver(*DamageCollector, Widget, render.Rect) bool { return true }

// clearOver lets a closed sheet pass a move from its content: an open one
// shades it and paints its panel over it.
func (s *Sheet) clearOver(_ *DamageCollector, self Widget, _ render.Rect) bool {
	return !s.showing() && nodeOf(self) == nodeOf(s.root)
}

func (m *Morph) clearOver(c *DamageCollector, _ Widget, area render.Rect) bool {
	if !m.atRest() {
		return false
	}
	var ok bool
	c.carriedRects, ok = m.plateCorners(area, c.carriedRects)
	return ok
}

// blittable reports whether a clipping view's pixels in area may move:
// its content paints only inside its clip, its backdrop is one flat
// colour under area, and every container above it passes the move.
func (n *node) blittable(c *DamageCollector, self Widget, area render.Rect) bool {
	if n.escapes() || !flatBehind(n, self, area) {
		return false
	}
	at := self
	for p := parentOf(at); p != nil; at, p = p, parentOf(p) {
		pn := nodeOf(p)
		if pn == nil || !clearOfSiblings(c, p, at, area) || !flatBehind(pn, p, area) {
			return false
		}
	}
	return true
}

// contentArea is the part of the viewport the content shows in, whose
// pixels a scroll may move: an Overlay scroll's bars, painted over the
// content where they stand, are left out with their strips.
func (s *Scroll) contentArea() render.Rect {
	area := render.Rect{X: s.view.X, Y: s.view.Y, W: s.viewW, H: s.viewH}
	if !s.Overlay {
		return area
	}
	if track, _ := s.vBarGeometry(); !track.Empty() {
		area.W -= gutter
	}
	if track, _ := s.hBarGeometry(); !track.Empty() {
		area.H -= gutter
	}
	return area
}

func (s *Scroll) arrangeContent(to render.Rect) {
	dx, dy := to.X-s.childAt.X, to.Y-s.childAt.Y
	offsetMoved := s.offX != s.arrOffX || s.offY != s.arrOffY
	same := s.viewAt == s.view && to.W == s.childAt.W && to.H == s.childAt.H && (dx != 0 || dy != 0)
	s.viewAt, s.childAt = s.view, to
	if sh, ok := s.child.(shifter); ok && same && offsetMoved && sh.canShift() {
		t := s.scratch()
		st := t.beginShift(s.view, true)
		arrangeChild(s.child, to)
		if t.endShift(st) {
			s.Invalidate()
			return
		}
		s.shift.dx += dx
		s.shift.dy += dy
		return
	}
	arrangeChild(s.child, to)
	if offsetMoved {
		s.Invalidate()
	}
}

func (s *Scroll) drainScroll(c *DamageCollector) {
	if s.child != nil && (s.offX != s.arrOffX || s.offY != s.arrOffY) {
		s.invalid = true
	}
	_, both := s.gutterStable()
	area := s.contentArea()
	c.carriedRects = c.carriedRects[:0]
	blit := s.shift.moved() && !both && s.overshoot == [2]float64{} && s.blittable(c, s, area)
	s.takeShift(c, &s.shift, s.view, area, blit)
}

func (s *Scroll) damageClip() (render.Rect, bool, bool) {
	clip, clips := s.clipRect()
	return clip, clips, !s.escapes()
}

func (l *List) damageClip() (render.Rect, bool, bool) { return l.view, true, !l.escapes() }

//nolint:unparam
func (b *Box) damageClip() (render.Rect, bool, bool) {
	if !b.inkClips() {
		return render.Rect{}, false, false
	}
	clip, clips := b.overflowClip(b.style(b))
	return clip, clips, false
}

func (l *List) drainScroll(c *DamageCollector) {
	c.carriedRects = c.carriedRects[:0]
	blit := l.shift.moved() && l.blittable(c, l, l.view)
	l.takeShift(c, &l.shift, l.view, l.view, blit)
}

func (n *node) ownInkBounded(w Widget) bool {
	b, ok := w.(inkBounder)
	if !ok || n.opensInk(w) {
		return false
	}
	owner, _, closed := b.ownInk()
	return closed && owner == w
}

// resizeBands is what a flat box owes when its origin stays and only
// its size changes to r's: the band between its old and new bottom
// edges, grown up by its bottom corners' radius and border and out by
// its shadow's reach, across its width and the shadow's sides; and for
// a container that paints nothing but its CSS box and its children (and
// a scroll its bars, within its gutter), the band between its old and
// new right edges, grown the same way to the left. A box whose paint is
// not flat, that moves, or that paints more and changes width, owes
// its whole ink.
func (n *node) resizeBands(r render.Rect) ([2]render.Rect, bool) {
	b := n.bounds
	edge, anchored := anchoredWidth(n.self)
	if m, ok := n.self.(*Morph); ok && !m.paintsOnlyChild() {
		return [2]render.Rect{}, false
	}
	if n.self == nil || r.X != b.X || r.Y != b.Y || r.W != b.W && !anchored || !flatPaint(n, n.self) {
		return [2]render.Rect{}, false
	}
	v := n.style(n.self)
	c, border := radiusOr(v, 0), borderOf(v)
	w, h := max(b.W, r.W), max(b.H, r.H)
	var bands [2]render.Rect
	if r.H != b.H {
		reach := max(n.ink.Top, n.ink.Bottom)
		top := max(min(b.Y+b.H, r.Y+r.H)-max(c.BottomLeft, c.BottomRight)-border.Bottom-reach, b.Y-n.ink.Top)
		bottom := b.Y + h + n.ink.Bottom
		bands[0] = render.Rect{X: b.X - n.ink.Left, Y: top, W: w + n.ink.Left + n.ink.Right, H: bottom - top}
	}
	if r.W != b.W {
		reach := max(n.ink.Left, n.ink.Right)
		left := max(min(b.X+b.W, r.X+r.W)-max(c.TopRight, c.BottomRight)-border.Right-reach-edge, b.X-n.ink.Left)
		right := b.X + w + n.ink.Right
		bands[1] = render.Rect{X: left, Y: b.Y - n.ink.Top, W: right - left, H: h + n.ink.Top + n.ink.Bottom}
	}
	return bands, true
}
