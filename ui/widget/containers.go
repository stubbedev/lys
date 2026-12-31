package widget

import (
	"math"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/gomath"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// StackTransition is how a Stack moves between pages.
type StackTransition uint8

const (
	// StackNone switches at once.
	StackNone StackTransition = iota
	// StackCrossfade cross-fades the old page into the new one.
	StackCrossfade
	// StackSlideLeftRight slides the pages sideways: a page added
	// later comes in from the right, an earlier one from the left.
	StackSlideLeftRight
)

// Stack holds named children and shows exactly one at a time, switching
// through its transition (none by default).
type Stack struct {
	node
	last    arrangement
	kids    map[string]Widget
	order   []string
	visible string

	transition StackTransition
	duration   time.Duration
	// prev is the page leaving and progress how far the switch is
	// (eased); cancel stops the running switch.
	prev     string
	progress float64
	cancel   anim.Cancel
	layers   [2]*render.Layer
	// kept is what each switch layer holds: the leaving page, then the
	// one coming in. At rest the layer of the page shown stays, kept up
	// to date by its damage, to be the leaving page's layer at the next
	// switch.
	kept [2]keptPage
	// fade is what of the root a cross-fade changes, the tiles where its
	// layers differ, once fadeKnown: each frame of it owes only those.
	// fadeDev is the same in device pixels, its storage kept.
	fade      []render.Rect
	fadeDev   []render.Rect
	fadeKnown bool
	// walk drains the damage of a page the window's walk passes by.
	walk DamageCollector
	// heterogeneous sizes the stack to its visible page instead of its
	// largest (GTK's homogeneous off); interpolate tweens that size
	// through a switch (GTK's interpolate-size).
	heterogeneous bool
	interpolate   bool
	// held is a switch that started while an interpolating one ran:
	// it tweens from from, the request the stack had then, along each
	// axis (Row, Column), rather than from the page it left. innerW is
	// the width the pages were last arranged at.
	held   bool
	from   [2]Sizes
	innerW int
}

// NewStack returns an empty stack.
func NewStack() *Stack {
	return &Stack{kids: make(map[string]Widget)}
}

// Add puts a child under name; adding an existing name replaces it.
// The replaced widget detaches like Stack.Remove — parent link
// cleared, removal hook fired — instead of staying parented to a
// stack it no longer belongs to.
func (s *Stack) Add(name string, w Widget) *Stack {
	if old, ok := s.kids[name]; ok {
		if old == w {
			return s
		}
		notifyRemoved(old)
		s.forget(old)
		clearParents(old)
	}
	if _, ok := s.kids[name]; !ok {
		s.order = append(s.order, name)
	}
	s.kids[name] = w
	if s.visible == "" {
		s.visible = name
	}
	s.pagesChanged(s.shows(name))
	return s
}

// shows reports whether the page under name is on screen: the visible
// one, or the one a switch is leaving.
func (s *Stack) shows(name string) bool {
	shown := s.shownPages()
	return slices.Contains(shown[:], name)
}

func (s *Stack) shownPages() [2]string { return [2]string{s.visible, s.prev} }

// pagesChanged owes the layout a change of a page: one that shows owes
// the stack's pixels too, a hidden one only its measure, so adding or
// dropping a page out of sight repaints nothing.
func (s *Stack) pagesChanged(shown bool) {
	if shown {
		s.InvalidateLayout()
		return
	}
	s.dropLayout()
	s.owePaint(damageState)
}

// Insert puts a child under name at position i of the page order
// (clamped), with Add's replacement rule for an existing name.
func (s *Stack) Insert(i int, name string, w Widget) *Stack {
	s.Add(name, w)
	s.Move(name, i)
	return s
}

// Move moves the page under name to position i of the page order
// (clamped); the page stays attached. An unknown name is a no-op.
func (s *Stack) Move(name string, i int) {
	from := slices.Index(s.order, name)
	if from < 0 {
		return
	}
	i = min(max(i, 0), len(s.order)-1)
	if from == i {
		return
	}
	s.order = slices.Insert(slices.Delete(s.order, from, from+1), i, name)
	s.Invalidate()
}

// Remove deletes the child under name and reports whether there was
// one. Removing the visible child leaves the stack showing nothing —
// Visible reads "" until the next Show or Add names a child; removal
// never silently promotes a sibling (pinned). The removed widget's
// parent link clears and the removal hook fires, so routers drop it;
// an unknown name is a no-op.
func (s *Stack) Remove(name string) bool {
	w, ok := s.kids[name]
	if !ok {
		return false
	}
	notifyRemoved(w)
	s.forget(w)
	shown := s.shows(name)
	delete(s.kids, name)
	s.order = slices.DeleteFunc(s.order, func(n string) bool { return n == name })
	if s.visible == name {
		s.visible = ""
	}
	if s.prev == name {
		s.prev = ""
	}
	clearParents(w)
	s.pagesChanged(shown)
	return true
}

// Children exposes the visible child for focus traversal.
func (s *Stack) Children() []Widget {
	if k, ok := s.kids[s.visible]; ok {
		return []Widget{k}
	}
	return nil
}

// AppendChildren appends the visible child, matching Children.
func (s *Stack) AppendChildren(buf []Widget) []Widget {
	if k, ok := s.kids[s.visible]; ok {
		return append(buf, k)
	}
	return buf
}

func (s *Stack) showsChild(kid Widget) bool {
	for _, name := range s.shownPages() {
		if k, ok := s.kids[name]; ok && sameWidget(k, kid) {
			return true
		}
	}
	return false
}

// appendStyleKids is every page, shown or not (styleKids): a hidden
// page keeps its cascade, so a restyle reaches it before it shows.
func (s *Stack) appendStyleKids(buf []Widget) []Widget {
	for _, name := range s.order {
		buf = append(buf, s.kids[name])
	}
	return buf
}

// SetEnabled turns the visible child on or off through the per-query
// enable walk, like Box (hidden children stay untouched; they paint
// nothing, so they need no repaint either).
func (s *Stack) SetEnabled(enabled bool) {
	if s.turnEnabled(enabled) {
		invalidateTree(s)
	}
}

// Children exposes a snapshot of the overlay's children in add order
// for focus traversal. A copy, like Box.Children: tree walks must be
// able to survive a callback that mutates the container.
func (o *Overlay) Children() []Widget { return slices.Clone(o.kids) }

// AppendChildren appends the overlay's children in add order, matching
// Children.
func (o *Overlay) AppendChildren(buf []Widget) []Widget {
	return append(buf, o.kids...)
}

// SetEnabled turns the overlay's whole stack on or off through the
// per-query enable walk, like Box.
func (o *Overlay) SetEnabled(enabled bool) {
	if o.turnEnabled(enabled) {
		invalidateTree(o)
	}
}

// SetTransition picks how later Show calls switch pages and how long a
// switch takes (GTK's stack transition type and duration); a zero
// duration switches at once.
func (s *Stack) SetTransition(t StackTransition, d time.Duration) {
	s.transition, s.duration = t, max(0, d)
}

// SetHomogeneous picks whether the stack is as large as its largest
// page (true, the default) or as its visible one (GTK's hhomogeneous
// and vhomogeneous off), so pages of different sizes resize what holds
// the stack.
func (s *Stack) SetHomogeneous(h bool) {
	if s.heterogeneous == !h {
		return
	}
	s.heterogeneous = !h
	s.InvalidateLayout()
}

// SetInterpolateSize makes a stack sized to its visible page tween
// between the two pages' sizes through a switch, on the switch's own
// easing (GTK's interpolate-size); off, the size jumps.
func (s *Stack) SetInterpolateSize(on bool) { s.interpolate = on }

// Homogeneous reports whether the stack is as large as its largest
// page (SetHomogeneous).
func (s *Stack) Homogeneous() bool { return !s.heterogeneous }

// InterpolateSize reports whether a switch tweens the stack's size
// (SetInterpolateSize).
func (s *Stack) InterpolateSize() bool { return s.interpolate }

// Page is the child added under name, visible or not (GtkStack's
// get_child_by_name); nil for an unknown name.
func (s *Stack) Page(name string) Widget { return s.kids[name] }

// Order returns the page names in add order.
func (s *Stack) Order() []string { return slices.Clone(s.order) }

// Show makes the child under name the visible one through the stack's
// transition; unknown names are ignored. A switch during a running one
// starts from the page then showing.
func (s *Stack) Show(name string) {
	if _, ok := s.kids[name]; !ok || name == s.visible {
		return
	}
	held := s.sizeMoving()
	if held {
		s.from = [2]Sizes{s.visibleRequest(Row, Unknown), s.visibleRequest(Column, s.innerW)}
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	prev := s.visible
	s.visible = name
	s.Invalidate()
	if s.heterogeneous {
		// The visible page sizes the stack: the holder relayouts.
		s.InvalidateLayout()
	}
	if s.transition == StackNone || s.duration == 0 || prev == "" {
		s.prev, s.held = "", false
		return
	}
	s.prev, s.progress, s.fadeKnown, s.held = prev, 0, false, held
	s.cancel = anim.Play(s, anim.Animate(s.duration, func(t float64) {
		s.progress = t
		if t >= 1 {
			s.prev, s.cancel, s.held = "", nil, false
		}
		s.invalidateSwitch()
		if s.heterogeneous && s.interpolate {
			noteSizeStep(s)
			s.InvalidateLayout()
		}
	}).Easing(anim.EaseOutCubic))
}

// sizeMoving reports an interpolating switch under way: the stack's
// size tweens between its pages' (sizeMover).
func (s *Stack) sizeMoving() bool { return s.prev != "" && s.heterogeneous && s.interpolate }

func (s *Stack) moverNode() *node { return &s.node }

// invalidateSwitch owes what a step of the switch changes: where a
// cross-fade's pages differ, once its first frame found them, else the
// whole stack.
func (s *Stack) invalidateSwitch() {
	if !s.fadeKnown || s.shownTransition() != StackCrossfade {
		s.Invalidate()
		return
	}
	for _, r := range s.fade {
		s.InvalidateRect(r)
	}
}

// shownTransition is the transition drawn: under anim.MotionReduced a
// slide becomes a cross-fade.
func (s *Stack) shownTransition() StackTransition {
	if s.transition == StackSlideLeftRight && anim.MotionOf(s) == anim.MotionReduced {
		return StackCrossfade
	}
	return s.transition
}

// Switching reports whether a page transition is running.
func (s *Stack) Switching() bool { return s.prev != "" }

// Visible returns the visible child's name.
func (s *Stack) Visible() string {
	return s.visible
}

// Measure reports the widest request of its children - or, sized to
// its visible page, that page's, tweened from the page leaving while an
// interpolating switch runs - inside the stack's CSS box (GtkStack's
// padding, border and min sizes). Every page is measured either way, as
// every page is arranged: a hidden page is laid out as it would show, so
// a switch to it measures nothing anew.
func (s *Stack) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := s.measureHit(axis, forSize); ok {
		return sz
	}
	v := s.style(s)
	return s.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		var widest Sizes
		for _, name := range s.order {
			widest = widest.widest(measureChild(s, s.kids[name], axis, forSize))
		}
		if s.heterogeneous {
			return s.visibleRequest(axis, forSize)
		}
		return widest
	}))
}

// Arrange assigns the content box to every child.
func (s *Stack) Arrange(r render.Rect) {
	if s.last.holds(s, r) {
		return
	}
	defer s.last.begin(&s.node, r).end()
	border, inner := boxRects(boxOf(s.style(s), render.Insets{}), r)
	s.ArrangeRoot(border)
	s.innerW = inner.W
	s.innerW = inner.W
	for _, name := range s.order {
		arrangeChild(s.kids[name], inner)
		setParents(s, s.kids[name])
	}
}

// ArrangeRoot records the stack's own rect.
func (s *Stack) ArrangeRoot(r render.Rect) {
	s.node.Arrange(r)
}

// Paint draws the stack's own CSS layers, then the visible child, or
// both pages mid-switch.
func (s *Stack) Paint(cv *render.Canvas) {
	paintCSSBox(cv, s.style(s), s.bounds)
	w, ok := s.kids[s.visible]
	if !ok {
		return
	}
	dev := cv.MapRect(s.bounds)
	old, switching := s.kids[s.prev]
	if !switching {
		s.rest(cv, w, dev)
		return
	}
	s.pageLayers(s.prev, s.visible)
	s.keepLayer(cv, 0, old, dev)
	s.keepLayer(cv, 1, w, dev)
	switch s.shownTransition() {
	case StackSlideLeftRight:
		// Moving to a later page pushes the old one out to the left.
		dir := 1.0
		if slices.Index(s.order, s.visible) < slices.Index(s.order, s.prev) {
			dir = -1
		}
		off := math.Round(float64(dev.W) * s.progress)
		prev := cv.PushClipDevice(dev)
		cv.Composite(s.layers[0], dev, render.Translate(-dir*off, 0), 1)
		cv.Composite(s.layers[1], dev, render.Translate(dir*(float64(dev.W)-off), 0), 1)
		cv.PopClip(prev)
	default:
		if !s.fadeKnown {
			s.findFade(cv, dev)
		}
		cv.CompositeCrossFade(s.layers[0], s.layers[1], dev, s.progress)
	}
}

// findFade finds what of dev the cross-fade between the kept layers
// changes, in root coordinates.
func (s *Stack) findFade(cv *render.Canvas, dev render.Rect) {
	s.fadeDev, s.fadeKnown = s.layers[0].Differences(s.layers[1], dev, s.fadeDev[:0])
	s.fade = s.fade[:0]
	for _, r := range s.fadeDev {
		s.fade = append(s.fade, cv.UnmapRect(r))
	}
}

// rest paints the shown page at rest. It paints directly, but on the
// frame a switch ends on it composites the layer the switch kept of it
// rather than painting it again. A stack that switches through layers
// keeps that layer, the other goes: a full-canvas buffer kept up to
// date by the page's damage, so the next switch finds the leaving page
// already painted. It goes too once the page leaves the stack or the
// stack the tree (detach).
func (s *Stack) rest(cv *render.Canvas, w Widget, dev render.Rect) {
	s.pageLayers("", s.visible)
	if s.transition == StackNone || s.duration == 0 {
		s.detach()
	}
	if s.kept[1].landing && s.reuses(cv, 1, w, dev) {
		s.update(cv, 1, w, dev)
		cv.Composite(s.layers[1], dev, render.Identity, 1)
		s.kept[1].landing = false
		return
	}
	s.kept[1].landing = false
	PaintChild(cv, w)
}

// pageLayers moves the layers the stack keeps to the slots of the pages
// they hold: from, the page leaving, in the first, to in the second.
// A layer holding neither page goes.
func (s *Stack) pageLayers(from, to string) {
	holds := func(i int, name string) bool {
		return name != "" && s.kept[i].page != nil && s.kept[i].page == nodeOf(s.kids[name])
	}
	if holds(1, from) || holds(0, to) {
		s.layers[0], s.layers[1] = s.layers[1], s.layers[0]
		s.kept[0], s.kept[1] = s.kept[1], s.kept[0]
	}
	for i, name := range [2]string{from, to} {
		if s.kept[i].page != nil && !holds(i, name) {
			s.drop(i)
		}
	}
}

// reuses reports whether layer i holds page as cv paints it at dev, up to
// the damage it owes, and readies it to be drawn into and composited. A
// page the window's damage walk passes by, the one a switch leaves,
// drains what it owes here (a restyle from an ancestor's :hover, say), so
// only what really changed on it paints into the layer again.
func (s *Stack) reuses(cv *render.Canvas, i int, page Widget, dev render.Rect) bool {
	k := &s.kept[i]
	if k.page == nil || k.page != nodeOf(page) || k.stamp != layerStampOf(cv, dev) || !cv.ReuseLayer(s.layers[i], dev) {
		return false
	}
	if k.page.damageStale {
		rects, _ := s.walk.Collect(page)
		for _, r := range rects {
			k.owed = k.owed.Union(r.Intersect(s.bounds))
		}
	}
	return true
}

// update paints into layer i, which reuses page, the damage the page
// owed since it was painted there.
func (s *Stack) update(cv *render.Canvas, i int, page Widget, dev render.Rect) {
	k := &s.kept[i]
	owed := cv.MapRect(k.owed).Intersect(dev)
	k.owed = render.Rect{}
	if owed.Empty() {
		return
	}
	s.fadeKnown = false
	lc := s.layers[i].Canvas()
	prev := lc.PushClipDevice(owed)
	lc.ClearDevice(owed, 0)
	paintOwn(lc, page)
	lc.PopClip(prev)
}

// keepLayer readies layer i to hold page as cv paints it at dev: only
// what the page owed painted again into the layer that holds it, else
// the whole page painted afresh. A switch thereby paints each page once
// and then only what changes on it, and a page it leaves that showed
// since the last switch not even once.
func (s *Stack) keepLayer(cv *render.Canvas, i int, page Widget, dev render.Rect) {
	if s.reuses(cv, i, page, dev) {
		s.update(cv, i, page, dev)
		s.kept[i].landing = true
		return
	}
	s.layers[i] = cv.Layer(s.layers[i], dev)
	s.fadeKnown = false
	paintOwn(s.layers[i].Canvas(), page)
	s.kept[i] = keptPage{page: nodeOf(page), stamp: layerStampOf(cv, dev), landing: true}
}

// detach implements detacher: a stack leaving the tree, or one that no
// longer switches through layers, lets its layers go.
func (s *Stack) detach() {
	for i := range s.layers {
		s.drop(i)
	}
}

// forget lets go the layer holding page, a page the stack no longer
// holds.
func (s *Stack) forget(page Widget) {
	for i := range s.kept {
		if s.kept[i].page != nil && s.kept[i].page == nodeOf(page) {
			s.drop(i)
		}
	}
}

// drop lets layer i go.
func (s *Stack) drop(i int) {
	keepOrFree(s.layers[i], nil)
	s.layers[i], s.kept[i] = nil, keptPage{}
}

// kidDamaged implements kidDamageWatcher: the layer holding the page
// that owed damage owes what of it the stack shows, never what lies
// beyond its bounds (a row far down a page laid out again), which the
// layer does not hold and which would only widen what it repaints.
func (s *Stack) kidDamaged(kid Widget, owed render.Rect) {
	owed = owed.Intersect(s.bounds)
	if owed.Empty() {
		return
	}
	for i := range s.kept {
		if k := &s.kept[i]; k.page != nil && k.page == nodeOf(kid) {
			k.owed = k.owed.Union(owed)
		}
	}
}

// HitTest returns the visible child under p, or the stack inside its
// bounds.
func (s *Stack) HitTest(p Point) Widget {
	if w, ok := s.kids[s.visible]; ok {
		if hit := HitChild(w, p); hit != nil {
			return hit
		}
	}
	return s.HitLeaf(s, p)
}

// keptPage is the page a stack's switch layer holds, what it was painted
// for, the damage the page owed since, in root coordinates, and whether
// the layer was last composited by a switch, which the frame it ends on
// composites once more.
type keptPage struct {
	page    *node
	stamp   layerStamp
	owed    render.Rect
	landing bool
}

// Overlay stacks all children on the same rect and paints them in add
// order. The last child paints on top and wins hit tests. A hidden
// child takes no part: it neither sizes, paints, nor hits, as in a Box.
type Overlay struct {
	node
	last arrangement
	kids []Widget
	// aligns holds the per-axis alignment of each child (index-matched
	// with kids); AlignFill on both axes is a plain Append.
	aligns [][2]Align
}

// NewOverlay returns an empty overlay.
func NewOverlay() *Overlay { return &Overlay{} }

// Append adds a child on top.
func (o *Overlay) Append(w Widget) *Overlay {
	return o.AppendAligned(w, AlignFill, AlignFill)
}

// AppendAligned adds a child on top, sized and placed per axis like a
// GtkOverlay child: AlignFill takes the overlay's extent, the others
// keep the child's natural size pinned to the start, center or end.
// The child hits only inside its own rect, so a corner button leaves
// the rest of the content clickable.
func (o *Overlay) AppendAligned(w Widget, h, v Align) *Overlay {
	o.kids = append(o.kids, w)
	o.aligns = append(o.aligns, [2]Align{h, v})
	o.InvalidateLayout()
	return o
}

// Measure reports the widest request of its visible children inside
// the overlay's CSS box: padding, border and min sizes.
func (o *Overlay) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := o.measureHit(axis, forSize); ok {
		return sz
	}
	v := o.style(o)
	return o.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		var req Sizes
		for _, k := range o.kids {
			if ownVisible(k) {
				req = req.widest(measureChild(o, k, axis, forSize))
			}
		}
		return req
	}))
}

// Arrange records the border box and assigns the content box to every
// filling child, placing the aligned ones within it.
func (o *Overlay) Arrange(r render.Rect) {
	if o.last.holds(o, r) {
		return
	}
	defer o.last.begin(&o.node, r).end()
	border, inner := boxRects(boxOf(o.style(o), render.Insets{}), r)
	o.ArrangeRoot(border)
	for i, k := range o.kids {
		cell := inner
		if a := o.aligns[i]; a != [2]Align{} {
			cell = alignRect(inner, childWithin(o, k, Size{W: inner.W, H: inner.H}), a[0], a[1])
		}
		arrangeChild(k, cell)
		setParents(o, k)
	}
}

// ArrangeRoot records the overlay's own rect.
func (o *Overlay) ArrangeRoot(r render.Rect) {
	o.node.Arrange(r)
}

// Paint draws the overlay's CSS box, then every child bottom to top.
func (o *Overlay) Paint(cv *render.Canvas) {
	v := o.style(o)
	if bg := pickc(0, v, style.PropBackgroundColor, 0); bg != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, o.bounds, radiusOr(v, 0), borderOf(v), bg)
	}
	for _, k := range o.kids {
		if !ownVisible(k) {
			continue
		}
		PaintChild(cv, k)
	}
}

// HitTest returns the topmost child under p, or the overlay inside its
// bounds.
func (o *Overlay) HitTest(p Point) Widget {
	for i := range slices.Backward(o.kids) {
		if hit := HitChild(o.kids[i], p); hit != nil {
			return hit
		}
	}
	return o.HitLeaf(o, p)
}

// Scroll embeds a child larger than the viewport and shifts it by an
// offset. With ShowBars, overflowing axes reserve a scrollbar gutter,
// or under Overlay paint their bars over the content's edge;
// the bars fade in on hover or scrolling and out after a dwell, drag 1:1, and gutter
// clicks page. A child smaller than the viewport is centered, or
// stretched along an axis when the matching Fill flag is set.
type Scroll struct {
	node
	last       arrangement
	child      Widget
	nat        Size
	offX, offY int
	// arrOffX, arrOffY are the offset the child was last arranged at:
	// its descendants' bounds sit there until the next arrange, so
	// content positions read from them subtract this, not the live
	// offset.
	arrOffX, arrOffY int
	maxH             int

	// ShowBars enables the auto-hiding scrollbar indicators.
	ShowBars bool
	// Overlay leaves content that fits as it would lie with no scroll
	// around it: the bars reserve no gutter and paint over the
	// content's edge (macOS's overlay scrollbars), taking presses only
	// while they show, and the scroll clips only along an axis the
	// content overflows, so the ink of content that fits, a shadow past
	// the viewport, paints whole. scrollbar-gutter: stable still
	// reserves its gutter.
	Overlay bool
	// overflows is, per axis (x, y), whether the content overflowed the
	// viewport at the last Arrange: the axes an Overlay scroll clips.
	overflows [2]bool
	// pxFrac is pixel scrolling below a whole pixel (ScrollPixels).
	pxFrac [2]float64
	// OnScrolled fires when a wheel, bar drag, or keyboard scroll lands
	// at a NEW offset (same-offset scrolls stay silent). Nil means
	// nobody listens.
	OnScrolled func(x, y int)
	// FillX and FillY stretch a smaller child across the viewport
	// instead of centering it.
	FillX, FillY bool
	// VerticalOnly scrolls up and down only (GTK's hscrollbar-policy
	// never): the child is measured and laid out at the viewport's
	// width, so a wrapping label wraps there instead of at infinity.
	VerticalOnly bool
	// PropagateNaturalWidth (GTK's propagate-natural-width) makes a
	// VerticalOnly scroll ask for its child's natural width; without
	// it the scroll asks for the child's minimum, as GTK's does.
	PropagateNaturalWidth bool
	// PropagateNaturalHeight (GTK's propagate-natural-height): the
	// scroll asks for its content's height, capped by
	// SetMaxContentHeight, giving nothing up to a short parent. Without
	// it, as GTK's, the scroll asks for no height of its own: it takes
	// what its parent gives it (an expanding slot, FillY) and scrolls
	// the rest.
	PropagateNaturalHeight bool

	// view is the viewport, the content box inside the stylesheet's
	// border and padding; viewW/viewH is its child area inside the
	// reserved gutters.
	view           render.Rect
	viewW, viewH   int
	childX, childY int
	viewAt         render.Rect
	childAt        render.Rect
	shift          viewShift

	// drag state: which handle is grabbed and where in it the press
	// landed, so the content tracks the pointer 1:1.
	dragV, dragH  bool
	dragGrab      int
	dragStartOffX int
	dragStartOffY int

	// auto-hide: bar alpha 0..1, the running fade's Cancel so a fresh
	// fade replaces the previous one mid-flight, and hideBars the
	// dwell after the last scroll or hover that ends in the fade out.
	// fadeTarget is the target the running fade aims at: a second
	// request for the same target would restart the same animation, so
	// the wheel path (one fadeTo per tick) skips it.
	alpha      float64
	barLook    quantum[barLook]
	fadeTarget float64
	hovered    bool
	cancelFade anim.Cancel
	hideBars   anim.Timer

	// watchers hear every range change (WatchRange) at the end of the
	// Arrange that applies it; ranges is the pair they last heard, so an
	// unchanged relayout stays silent.
	watchers []func()
	ranges   [2]ScrollRange

	// kin is the touchpad glide; overshoot is how far (0..1, signed:
	// negative at the start edge) a finger scroll or glide pushed past
	// each axis's end, shown as an edge glow that fades when released.
	kin        kinetic
	overshoot  [2]float64
	cancelGlow anim.Cancel
	// cancelScroll stops the scroll-behavior: smooth tween.
	cancelScroll anim.Cancel

	// The lazy columns of the content (lazy.go): pass is the reach of
	// the layout running, reached the furthest an arrange reached,
	// idleReach how far the frames after it lay out, lazyBoxes the
	// columns those frames lay out further, cancelLazy stops them, and
	// revealing is a widget revealed once laid out: one they hold, or
	// one RevealLaidOut named.
	pass       lazyPass
	reached    int
	idleReach  int
	lazyBoxes  []*Box
	cancelLazy anim.Cancel
	revealing  Widget
}

// gutter is the scrollbar strip width reserved inside the viewport, at
// scale 1.
const gutter = 8

// scrollFloor is the least height a Scroll gives way to: room for the
// bar to still read as one, at scale 1.
const scrollFloor = 4 * gutter

// barInset keeps a bar's track off the viewport's outer edge and off
// both ends of its axis, and barRoom is the least viewport extent that
// gives a bar its strip, at scale 1.
const (
	barInset = 1
	barRoom  = 40
)

// barDwell is how long the bars stay after the last scroll or hover;
// barFade is the fade duration through the anim package.
const (
	barDwell = 1200 * time.Millisecond
	barFade  = 220 * time.Millisecond
)

// childMotionOrigin is the scrolled content's origin: the scroll's,
// less the offset its child was last arranged at, so a scroll step
// carries the child along and springs nothing.
func (s *Scroll) childMotionOrigin() (x, y int) {
	return s.bounds.X - s.arrOffX, s.bounds.Y - s.arrOffY
}

// Children exposes the wrapped child for focus traversal; an empty
// scroll (SetChild(nil)) exposes none.
func (s *Scroll) Children() []Widget {
	if s.child == nil {
		return nil
	}
	return []Widget{s.child}
}

// AppendChildren appends the wrapped child, matching Children.
func (s *Scroll) AppendChildren(buf []Widget) []Widget {
	if s.child != nil {
		return append(buf, s.child)
	}
	return buf
}

// SetEnabled turns the viewport and everything inside it on or off
// through the per-query enable walk, like Box. A disabled scroll
// ignores wheel, bar drags, and gutter clicks; its child is disabled
// with it.
func (s *Scroll) SetEnabled(enabled bool) {
	if s.turnEnabled(enabled) {
		invalidateTree(s)
	}
}

// NewScroll wraps child in a scrollable viewport.
func NewScroll(child Widget) *Scroll {
	s := &Scroll{child: child}
	s.hideBars.Bind(s, s.dwelt)
	return s
}

// SetChild replaces the wrapped child. The old child detaches like any
// removal — parent link cleared, removal hook fired — and the scroll
// forgets the old content's position: offsets reset to the top-left
// (new content keeps no memory of the old scroll), any bar drag ends,
// and the watchers hear the new content's first range however like the
// old content's it is. Re-setting the current child is a no-op. nil clears the
// content: an empty scroll measures empty, paints nothing, and hit
// tests as itself.
func (s *Scroll) SetChild(child Widget) {
	if s.child == child {
		return
	}
	old := s.child
	notifyRemoved(old)
	s.child = child
	s.offX, s.offY = 0, 0
	s.reached, s.idleReach, s.revealing = 0, 0, nil
	s.relayLazy()
	s.viewAt, s.childAt, s.shift = render.Rect{}, render.Rect{}, viewShift{}
	s.dragV, s.dragH = false, false
	s.stopSmooth()
	s.nat = Size{}
	s.ranges = [2]ScrollRange{}
	clearParents(old)
	s.InvalidateLayout()
}

// RevealLaidOut scrolls w, a descendant, into view as RevealRect does
// once the next layout has placed it, where that layout puts it: a
// change that moves it, content before it growing or going, still
// leaves it in view. The last widget named before the layout is the
// one revealed.
func (s *Scroll) RevealLaidOut(w Widget) {
	s.revealing = w
	s.InvalidateLayout()
}

// Offset returns the current scroll offset.
func (s *Scroll) Offset() (int, int) {
	return s.offX, s.offY
}

// scrollMax reports the scrollable range per axis, on the device grid.
func (s *Scroll) scrollMax() (int, int) {
	g := DeviceGrid(s)
	return scrollSpan(s.nat.W, s.viewW, g), scrollSpan(s.nat.H, s.viewH, g)
}

// extent is the content's extent the offsets range over: its natural
// size, or along an axis it overflows the view and the scrollable
// range, which the device grid may round past the natural size.
func (s *Scroll) extent() Size {
	maxX, maxY := s.scrollMax()
	e := s.nat
	if maxX > 0 {
		e.W = s.viewW + maxX
	}
	if maxY > 0 {
		e.H = s.viewH + maxY
	}
	return e
}

// SetOffset scrolls to x, y, clamped so the child never leaves the
// viewport (overshoot clamps). A child smaller than the viewport stays
// pinned at 0. The next Arrange moves the content, owes the damage and
// tells the range watchers, the content then laid out at the offset.
func (s *Scroll) SetOffset(x, y int) {
	maxX, maxY := s.scrollMax()
	g := DeviceGrid(s)
	x = onGrid(min(max(0, x), maxX), g, maxX)
	y = onGrid(min(max(0, y), maxY), g, maxY)
	if x == s.offX && y == s.offY {
		return
	}
	s.offX, s.offY = x, y
	s.rearrange()
	if s.OnScrolled != nil {
		s.OnScrolled(x, y)
	}
}

// AxisRange implements Adjustable: the offset, the visible extent, and
// the content's extent along axis.
func (s *Scroll) AxisRange(axis Axis) ScrollRange {
	e := s.extent()
	if axis == Row {
		return ScrollRange{Offset: s.offX, Page: s.viewW, Total: e.W}
	}
	return ScrollRange{Offset: s.offY, Page: s.viewH, Total: e.H}
}

// SetAxisOffset implements Adjustable.
func (s *Scroll) SetAxisOffset(axis Axis, offset int) {
	if axis == Row {
		s.SetOffset(offset, s.offY)
		return
	}
	s.SetOffset(s.offX, offset)
}

// WatchRange implements Adjustable.
func (s *Scroll) WatchRange(fn func()) { s.watchers = append(s.watchers, fn) }

// notifyRange tells the watchers when either range moved since they
// last heard; only Arrange calls it, once the content lies at the range.
func (s *Scroll) notifyRange() {
	now := [2]ScrollRange{s.AxisRange(Row), s.AxisRange(Column)}
	if now == s.ranges {
		return
	}
	s.ranges = now
	for _, fn := range s.watchers {
		fn()
	}
}

// showBars shows the bars and starts the dwell they fade out after,
// again: called on scroll and hover activity.
func (s *Scroll) showBars() {
	if !s.ShowBars {
		return
	}
	s.fadeTo(1)
	s.hideLater()
}

// hideLater fades the bars out barDwell from now on the scroll's
// animation clock, the dwell running before replaced; a hovered scroll
// keeps its bars until the pointer leaves.
func (s *Scroll) hideLater() {
	if s.hovered || !s.ShowBars {
		s.hideBars.Stop()
		return
	}
	s.hideBars.Restart(barDwell)
}

func (s *Scroll) dwelt() { s.fadeTo(0) }

// fadeTo animates the bar alpha toward to, canceling any fade still
// running: the new tween's first callback takes over from the old
// one's last value. Each step invalidates the gutter strips so the
// fading bars repaint. A fade already running toward the same target
// keeps running - a wheel tick per frame would otherwise restart the
// same tween (a fresh Tween per tick) and stretch the fade forever.
func (s *Scroll) fadeTo(to float64) {
	if (to == 1 && s.alpha == 1) || (to == 0 && s.alpha == 0) {
		return
	}
	if s.cancelFade != nil && s.fadeTarget == to {
		return
	}
	if s.cancelFade != nil {
		s.cancelFade()
	}
	from := s.alpha
	s.fadeTarget = to
	s.cancelFade = anim.Start(s, barFade, func(t float64) {
		s.alpha = from + float64((to-from)*t)
		s.invalidateBars()
	})
}

// SetHovered implements HoverSetter: entering shows the bars, leaving
// starts the dwell before they fade. Hovering itself paints nothing;
// the fade tweens invalidate the gutter strips as alpha moves.
func (s *Scroll) SetHovered(on bool) {
	if on == s.hovered {
		return
	}
	s.hovered = on
	s.restyleState(style.Hover)
	if on {
		s.showBars()
		return
	}
	s.hideLater()
}

// invalidateBars schedules a repaint of just the scrollbar strips -
// the only pixels an alpha change touches - instead of the whole
// viewport.
func (s *Scroll) invalidateBars() {
	if !s.ShowBars {
		return
	}
	was := s.barLook.shown
	if !s.barLook.moved(barSpecOf(s.style(s)).at(s.alpha)) {
		return
	}
	tracks := was.track.A() > 0 || s.barLook.shown.track.A() > 0
	for _, bar := range [...]func() (render.Rect, render.Rect){s.vBarGeometry, s.hBarGeometry} {
		track, thumb := bar()
		switch {
		case track.Empty():
		case tracks:
			s.repaintRect(track)
		default:
			s.repaintRect(thumb)
		}
	}
}

// Measure reports the scroll's request inside its CSS box. Across, a
// scroll that pans sideways asks for its child's natural width and
// needs none; a VerticalOnly one needs its child's minimum and asks for
// it too, or for the natural width under PropagateNaturalWidth (GTK's
// never policy). Down, it asks for nothing of its own unless
// PropagateNaturalHeight, then for its child's height up to the
// SetMaxContentHeight cap, needing only scrollFloor: a short parent
// gets the rest back and the scroll scrolls it.
func (s *Scroll) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := s.measureHit(axis, forSize); ok {
		return sz
	}
	v := s.style(s)
	t := s.scratch()
	prev := s.beginLazy(t, s.view.H, false)
	defer func() { t.lazy = prev }()
	return s.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, s.measureContent))
}

// measureContent is Measure inside the CSS box.
func (s *Scroll) measureContent(axis Axis, forSize int) Sizes {
	if s.child == nil {
		return Sizes{}
	}
	gutters := s.stableGutters()
	if axis == Column {
		if !s.PropagateNaturalHeight {
			return Sizes{}
		}
		width := forSize
		if width == Unknown {
			width = s.measureContent(Row, Unknown).Nat
		}
		h := s.contentAt(max(0, width-gutters)).H
		if s.maxH > 0 {
			h = min(h, s.maxH)
		}
		return Sizes{Min: min(h, atScale(scrollFloor)), Nat: h}
	}
	child := measureChild(s, s.child, Row, Unknown)
	req := Sizes{Nat: child.Nat}
	if s.VerticalOnly {
		req = FixedSizes(child.Min)
		if s.PropagateNaturalWidth {
			req.Nat = child.Nat
		}
	}
	if s.capOverflows(req.Nat) {
		// Capped, the content overflows: the vertical bar's gutter
		// comes on top of the content width, not out of it.
		req = req.grow(atScale(gutter))
	}
	return req.grow(gutters)
}

// stableGutters is the width scrollbar-gutter reserves up front: stable
// the bar's column, both-edges a matching one on the far side, so
// content does not reflow when a bar appears.
func (s *Scroll) stableGutters() int {
	stable, both := s.gutterStable()
	switch {
	case both:
		return 2 * atScale(gutter)
	case stable:
		return atScale(gutter)
	}
	return 0
}

// capOverflows reports whether content laid out at width runs past the
// SetMaxContentHeight cap with a bar that shows and has no stable
// gutter yet.
func (s *Scroll) capOverflows(width int) bool {
	if !s.reservesBars() || s.maxH == 0 || !s.PropagateNaturalHeight || s.stableGutters() > 0 {
		return false
	}
	return s.contentAt(width).H > s.maxH
}

// contentAt is the child's size laid out at width: that width, or its
// natural one when it pans sideways, and its natural height for it.
func (s *Scroll) contentAt(width int) Size {
	if !s.VerticalOnly {
		return naturalChild(s, s.child)
	}
	return Size{W: width, H: measureChild(s, s.child, Column, width).Nat}
}

// SetMaxContentHeight caps the height the scroll asks for (GTK's
// max-content-height) and turns PropagateNaturalHeight on, the only
// height a cap applies to: up to h it is as tall as its content, past
// it h tall and scrolling. 0 is no cap; a negative h is 0.
func (s *Scroll) SetMaxContentHeight(h int) {
	h = max(h, 0)
	if h == s.maxH && s.PropagateNaturalHeight {
		return
	}
	s.maxH = h
	s.PropagateNaturalHeight = true
	s.InvalidateLayout()
}

// MaxContentHeight is the cap SetMaxContentHeight set, 0 for none.
func (s *Scroll) MaxContentHeight() int { return s.maxH }

// Arrange pins the viewport to r, reserving a gutter for each
// overflowing axis that shows a bar, and places the child at the negative offset:
// stretched across the viewport when Fill is set and the child is
// smaller, centered when it is smaller without fill, otherwise at its
// natural size shifted by the offset.
func (s *Scroll) Arrange(r render.Rect) {
	if s.last.holds(s, r) {
		return
	}
	defer s.last.begin(&s.node, r).end()
	border, inner := boxRects(boxOf(s.style(s), render.Insets{}), r)
	s.ArrangeRoot(border)
	s.view = inner
	r = inner
	t := s.scratch()
	prev := s.beginLazy(t, r.H, true)
	defer func() {
		t.lazy = prev
		s.awaitLazy()
		if w := s.revealing; w != nil {
			s.revealing = nil
			RevealRect(w, boundsOf(w))
		}
	}()
	stable, both := s.gutterStable()
	s.nat = Size{}
	if s.child != nil {
		s.nat = s.contentAt(r.W - s.stableGutters())
	}
	reserves := s.reservesBars()
	gutterV, gutterH, g := 0, 0, atScale(gutter)
	if reserves && s.nat.H > r.H && r.H > atScale(barRoom) || stable {
		gutterV = g
	}
	if reserves && s.nat.W > r.W && r.W > atScale(barRoom) {
		gutterH = g
	}
	if s.VerticalOnly {
		gutterV, gutterH = 0, 0
		if stable {
			gutterV = g
		}
		if s.child != nil && gutterV == 0 && reserves && s.nat.H > r.H {
			// Overflowing, the bar takes its column; the content keeps
			// the narrower width even if it now fits, so the layout
			// cannot flip back and forth.
			gutterV = g
			s.nat = s.contentAt(max(0, r.W-g))
		}
	}
	s.viewW = r.W - gutterV
	if both {
		// both-edges: the matching empty column on the near edge.
		s.viewW -= g
	}
	s.viewH = r.H - gutterH
	// A viewport that grew or content that shrank brings the offset
	// back within the content, so no blank shows past its end, and
	// mandatory snapping re-settles through a relayout or resize: the
	// offset a viewport change invalidated lands back on its snap
	// position before the frame paints.
	x, y := s.offX, s.offY
	if st := s.snapStyle(); st.Mandatory {
		x, y = s.snapTarget(x, y)
	}
	maxX, maxY := s.scrollMax()
	if x, y = min(max(0, x), maxX), min(max(0, y), maxY); x != s.offX || y != s.offY {
		s.offX, s.offY = x, y
		s.Invalidate()
	}
	if overflows := [2]bool{maxX > 0, maxY > 0}; overflows != s.overflows {
		was := s.clipAxes()
		s.overflows = overflows
		if s.clipAxes() != was {
			s.Invalidate()
			s.settleInk()
		}
	}

	ext := s.extent()
	childW, childH := ext.W, ext.H
	if s.VerticalOnly {
		childW = s.viewW
	}
	if s.FillX && childW < s.viewW {
		childW = s.viewW
	}
	if s.FillY && childH < s.viewH {
		childH = s.viewH
	}
	childX := 0
	if !s.FillX && childW < s.viewW {
		childX = (s.viewW - childW) / 2
	}
	childY := 0
	if !s.FillY && childH < s.viewH {
		childY = (s.viewH - childH) / 2
	}
	s.childX, s.childY = childX, childY

	if s.child != nil {
		s.arrangeContent(render.Rect{
			X: r.X + childX - s.offX,
			Y: r.Y + childY - s.offY,
			W: childW,
			H: childH,
		})
		s.arrOffX, s.arrOffY = s.offX, s.offY
		setParents(s, s.child)
	}
	s.notifyRange()
}

// ArrangeRoot records the viewport rect.
func (s *Scroll) ArrangeRoot(r render.Rect) {
	s.node.Arrange(r)
}

// Paint clips to the viewport, paints the shifted child, and draws
// the auto-hiding bars in their gutters at the current fade alpha.
func (s *Scroll) Paint(cv *render.Canvas) {
	v := s.style(s)
	radii := radiusOr(v, 0)
	if bg := pickc(0, v, style.PropBackgroundColor, 0); bg != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, s.bounds, radii, borderOf(v), bg)
	}
	defer paintOutline(cv, v, s.bounds, radii)
	clip, _ := s.clipRect()
	prev := cv.PushClip(clip)
	if s.child != nil {
		deferred := cv.Overlays()
		PaintChild(cv, s.child)
		s.noteEscapes(cv, s.view, prev, deferred)
	}
	s.paintGlow(cv)
	if s.ShowBars && s.alpha > 0 {
		spec := barSpecOf(v)
		if track, handle := s.vBarGeometry(); track.W > 0 {
			paintScrollbar(cv, track, handle, s.alpha, spec)
		}
		if track, handle := s.hBarGeometry(); track.W > 0 {
			paintScrollbar(cv, track, handle, s.alpha, spec)
		}
	}
	cv.PopClip(prev)
}

// Role implements Roleer.
func (s *Scroll) Role() Role { return RoleScrollArea }

// HitTest returns the widget under p: the shown scrollbars belong to
// the scroll itself (a press there drags or pages, never hits content),
// the child's bounds already carry the scroll offset so hit-testing
// through a scrolled viewport lands on the right content, and anything
// else inside the bounds is the scroll.
func (s *Scroll) HitTest(p Point) Widget {
	if !s.bounds.Contains(p.X, p.Y) {
		return nil
	}
	if _, handle := s.vBarGeometry(); handle.W > 0 && p.X >= handle.X && s.barsTakePresses() {
		return s
	}
	if _, handle := s.hBarGeometry(); handle.H > 0 && p.Y >= handle.Y && s.barsTakePresses() {
		return s
	}
	if s.child != nil {
		if hit := HitChild(s.child, p); hit != nil {
			return hit
		}
	}
	return s
}

// reservesBars reports whether the bars take a gutter of their own
// beside the content: shown, and not Overlay.
func (s *Scroll) reservesBars() bool { return s.ShowBars && !s.Overlay }

// barsTakePresses reports whether presses on the bars' strips are the
// bars': always for bars in their gutter, for Overlay bars only while
// they show, so hidden ones leave the content under them its presses.
func (s *Scroll) barsTakePresses() bool { return !s.Overlay || s.alpha > 0 }

// unclipped is how far past the viewport an axis an Overlay scroll
// does not clip reaches: further than any ink paints.
const unclipped = 1 << 20

// clipAxes is, per axis (x, y), whether the scroll clips its content
// along it: both always, or for an Overlay scroll those its content
// overflows.
func (s *Scroll) clipAxes() [2]bool {
	if !s.Overlay {
		return [2]bool{true, true}
	}
	return s.overflows
}

// clipRect is the rect the scroll clips its content to, the viewport
// reaching unclipped past it along an axis it does not clip, and
// whether it clips along any.
func (s *Scroll) clipRect() (render.Rect, bool) {
	axes, r := s.clipAxes(), s.view
	if !axes[0] {
		r.X, r.W = r.X-unclipped, r.W+2*unclipped
	}
	if !axes[1] {
		r.Y, r.H = r.Y-unclipped, r.H+2*unclipped
	}
	return r, axes[0] || axes[1]
}

// vBarGeometry returns the vertical track and handle rects, barInset
// from the viewport's right, top and bottom; the track width is zero
// without bars or vertical overflow.
func (s *Scroll) vBarGeometry() (track, handle render.Rect) {
	r := s.AxisRange(Column)
	if !s.ShowBars || !r.Overflows() {
		return track, handle
	}
	g, in := atScale(gutter), atScale(barInset)
	track = render.Rect{X: s.view.X + s.view.W - g, Y: s.view.Y + in, W: g - in, H: s.viewH - 2*in}
	return track, r.thumbRect(track, Column)
}

// hBarGeometry returns the horizontal track and handle rects, barInset
// from the viewport's bottom, left and right; the track height is zero
// without bars or horizontal overflow.
func (s *Scroll) hBarGeometry() (track, handle render.Rect) {
	r := s.AxisRange(Row)
	if !s.ShowBars || !r.Overflows() {
		return track, handle
	}
	g, in := atScale(gutter), atScale(barInset)
	track = render.Rect{X: s.view.X + in, Y: s.view.Y + s.view.H - g, W: s.viewW - 2*in, H: g - in}
	return track, r.thumbRect(track, Row)
}

// ScrollBy shifts the offset by dx, dy wheel steps and shows the bars.
// A step is GTK's wheel scroll: the visible extent raised to 2/3 (a
// taller page scrolls further per notch), at least one pixel. A
// disabled scroll does not scroll.
func (s *Scroll) ScrollBy(dx, dy int) {
	if !IsEnabled(s) {
		return
	}
	s.kin.stop()
	s.stopSmooth()
	// The wheel never animates (scroll-behavior scopes smooth to
	// programmatic scrolls), but snapping still settles the step.
	x, y := s.snapTarget(s.offX+dx*wheelStep(s.viewW), s.offY+dy*wheelStep(s.viewH))
	s.SetOffset(x, y)
	s.showBars()
}

// wheelStep is one wheel notch's distance along an axis.
func wheelStep(extent int) int {
	if extent <= 0 {
		return scrollStep()
	}
	return max(1, int(gomath.Pow(float64(extent), 2.0/3.0)))
}

// SetPressed implements PressSetter: ending the press ends any drag.
func (s *Scroll) SetPressed(on bool) {
	if on {
		s.kin.stop() // a press catches a glide
		return       // the grab geometry arrives with the first DragMove
	}
	s.dragV, s.dragH = false, false
	s.restyleState(style.Active)
	s.snapCurrent()
}

// DragMove implements DragMover. The first call inside a scrollbar
// track grabs that handle (recording the press position and offset);
// later calls map pointer motion 1:1 onto content motion through the
// viewport-to-track ratio. Outside the tracks this is content drugging
// of the wrapped child, which the child handles. Disabled scrolls
// ignore drags.
func (s *Scroll) DragMove(p Point) {
	if !IsEnabled(s) {
		return
	}
	s.stopSmooth()
	vTrack, _ := s.vBarGeometry()
	hTrack, _ := s.hBarGeometry()
	switch {
	case !s.dragV && !s.dragH && vTrack.W > 0 && p.X >= vTrack.X:
		s.dragV = true
		s.dragGrab = p.Y
		s.dragStartOffY = s.offY
	case !s.dragV && !s.dragH && hTrack.H > 0 && p.Y >= hTrack.Y:
		s.dragH = true
		s.dragGrab = p.X
		s.dragStartOffX = s.offX
	case s.dragV:
		s.SetAxisOffset(Column, s.AxisRange(Column).dragged(s.dragStartOffY, p.Y-s.dragGrab, vTrack.H))
		s.showBars()
	case s.dragH:
		s.SetAxisOffset(Row, s.AxisRange(Row).dragged(s.dragStartOffX, p.X-s.dragGrab, hTrack.W))
		s.showBars()
	}
}

// ClickAt implements Clicker: a gutter press above or below (or left
// or right of) a handle pages by one viewport; the first DragMove of
// such a press would have grabbed the handle instead. A click on a
// handle without motion does nothing. Disabled scrolls ignore clicks.
func (s *Scroll) ClickAt(p Point) {
	if !IsEnabled(s) {
		return
	}
	for _, axis := range [2]Axis{Column, Row} {
		track, _ := s.vBarGeometry()
		if axis == Row {
			track, _ = s.hBarGeometry()
		}
		if !track.Empty() && track.Contains(p.X, p.Y) {
			at, n := along(p, track, axis)
			target := s.AxisRange(axis).paged(at, n)
			if st := s.snapStyle(); st.Mandatory {
				target = s.snapAxisTo(axis, target, true)
			}
			s.SetAxisOffset(axis, target)
			return
		}
	}
}

// visibleRequest is the visible page's request, tweened while an
// interpolating switch runs from the page leaving, or from where a
// switch it cut short had the size.
func (s *Stack) visibleRequest(axis Axis, forSize int) Sizes {
	to := s.pageRequest(s.visible, axis, forSize)
	if s.prev == "" || !s.interpolate {
		return to
	}
	from := s.pageRequest(s.prev, axis, forSize)
	if s.held {
		from = s.from[axis]
	}
	return Sizes{Min: s.lerp(from.Min, to.Min), Nat: s.lerp(from.Nat, to.Nat)}
}

// pageRequest is the named page's request, none for no page.
func (s *Stack) pageRequest(name string, axis Axis, forSize int) Sizes {
	page, ok := s.kids[name]
	if !ok {
		return Sizes{}
	}
	return measureChild(s, page, axis, forSize)
}

// lerp is a at the switch's start to b at its end.
func (s *Stack) lerp(a, b int) int { return a + int(math.Round(float64(b-a)*s.progress)) }

// ScrollPixels implements PixelScroller: exact deltas, the fraction
// kept for the next one so slow finger motion still moves. The deltas
// feed the kinetic glide, and pushing past an end builds the edge glow.
func (s *Scroll) ScrollPixels(dx, dy float64) {
	if !IsEnabled(s) {
		return
	}
	s.kin.sample(s, dx, dy)
	s.movePixels(dx, dy)
	s.showBars()
}

// ScrollEnd implements ScrollEnder: the fingers lifted, so the content
// glides on from the gesture's velocity, and the glow fades once the
// motion is over.
func (s *Scroll) ScrollEnd() {
	s.kin.fling(s, func(dx, dy float64) bool {
		s.showBars()
		return s.movePixels(dx, dy)
	}, func() {
		s.snapCurrent()
		s.releaseGlow()
	})
}

// movePixels applies a pixel delta, keeping the sub-pixel remainder;
// what a clamp swallowed pushes the edge glow. Reports whether any of
// the motion moved the content.
func (s *Scroll) movePixels(dx, dy float64) bool {
	s.pxFrac[0] += dx
	s.pxFrac[1] += dy
	g := DeviceGrid(s)
	wx, wy := int(s.pxFrac[0])/g*g, int(s.pxFrac[1])/g*g
	s.pxFrac[0] -= float64(wx)
	s.pxFrac[1] -= float64(wy)
	if wx == 0 && wy == 0 {
		return true
	}
	x0, y0 := s.offX, s.offY
	s.SetOffset(s.offX+wx, s.offY+wy)
	maxX, maxY := s.scrollMax()
	lost := [2]int{beyond(x0+wx, maxX), beyond(y0+wy, maxY)}
	for axis, l := range lost {
		if l != 0 {
			s.overscroll(axis, l)
		}
	}
	return s.offX != x0 || s.offY != y0
}

// beyond is how far v lies outside 0..limit, negative before 0.
func beyond(v, limit int) int { return v - min(max(0, v), limit) }

// glowSpan is the swallowed motion that fills the edge glow, and
// glowDepth the glow's deepest band, at scale 1.
const (
	glowSpan  = 160.0
	glowDepth = 32
)

// pushGlow grows the glow at the edge the swallowed motion points at.
func (s *Scroll) pushGlow(axis int, lost float64) {
	if s.cancelGlow != nil {
		s.cancelGlow()
		s.cancelGlow = nil
	}
	o := s.overshoot[axis]
	if (o < 0) != (lost < 0) {
		o = 0 // the other edge: start over
	}
	s.overshoot[axis] = max(-1, min(1, o+lost/lengths().PxF(glowSpan)))
	s.Invalidate()
}

// releaseGlow fades the glow out.
func (s *Scroll) releaseGlow() {
	from := s.overshoot
	if from == [2]float64{} {
		return
	}
	s.cancelGlow = anim.Start(s, barFade, func(t float64) {
		s.overshoot = [2]float64{from[0] * (1 - t), from[1] * (1 - t)}
		s.Invalidate()
	})
}

// paintGlow shades the viewport edge each axis overshot: an accent
// band that thins and fades with the overshoot.
func (s *Scroll) paintGlow(cv *render.Canvas) {
	for axis, o := range s.overshoot {
		if o == 0 {
			continue
		}
		th := Current()
		a := th.Accent
		mag := math.Abs(o)
		depth := max(1, int(float64(th.Px(glowDepth))*mag))
		for k := range 4 {
			alpha := uint8(110 * mag * float64(4-k) / 4)
			band := depth * (k + 1) / 4
			r := render.Rect{X: s.view.X, Y: s.view.Y, W: s.view.W, H: band}
			switch {
			case axis == 1 && o > 0:
				r.Y = s.view.Y + s.view.H - band
			case axis == 0:
				r = render.Rect{X: s.view.X, Y: s.view.Y, W: band, H: s.view.H}
				if o > 0 {
					r.X = s.view.X + s.view.W - band
				}
			}
			cv.FillRect(r, render.RGBA(a.R(), a.G(), a.B(), alpha/4))
		}
	}
}

// CursorName asks for no shape of its own: only part of it is clickable.
func (*Scroll) CursorName() string { return "" }

func (s *Scroll) hoverState() style.State {
	return stateIf(s.hovered, style.Hover) | stateIf(s.dragV || s.dragH, style.Active)
}

func (o *Overlay) elementName() (Widget, string) { return o, "overlay" }

func (s *Scroll) elementName() (Widget, string) { return s, "scrolledwindow" }

func (s *Stack) elementName() (Widget, string) { return s, "stack" }
