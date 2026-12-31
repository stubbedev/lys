package widget

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The adaptive vocabulary of #94: Clamp, BreakpointBin, ViewSwitcher,
// StackSwitcher, and Carousel - the pieces an app reshapes itself
// with when the window narrows. NavigationView/SplitView and
// OverlaySplitView live in navigation.go.

// Clamp centers its child at a maximum width: wider allocations pad
// the sides, narrower ones pass through untouched (the adw Clamp, a
// pure measure wrapper).
type Clamp struct {
	composite
	max int
	// slot is where the child was last arranged; shift is how far it
	// moved since the last frame without being laid out again, and area
	// the part of the clamp both frames hold, whose pixels can move with
	// it.
	slot  render.Rect
	grid  int
	shift viewShift
	area  render.Rect
}

// NewClamp returns a clamp over child capping its width at max.
func NewClamp(max int, child Widget) *Clamp {
	c := &Clamp{max: max}
	c.initComposite(c, child)
	return c
}

// SetMaximum changes the cap.
func (c *Clamp) SetMaximum(max int) {
	if max == c.max {
		return
	}
	c.max = max
	c.InvalidateLayout()
}

// Maximum reports the cap.
func (c *Clamp) Maximum() int { return c.max }

// Measure is the child's request with its natural width capped, and
// its height at the capped width.
func (c *Clamp) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := c.measureHit(axis, forSize); ok {
		return sz
	}
	if axis == Column && forSize != Unknown && c.max > 0 {
		forSize = min(forSize, c.max)
	}
	req := measureChild(c, c.root, axis, forSize)
	if axis == Row && c.max > 0 {
		req.Nat = max(req.Min, min(req.Nat, c.max))
	}
	return c.measureStore(axis, forSize, req)
}

// Arrange centers the child's rect inside r, its inset on the device
// pixel grid, so a clamp resized in place moves its child by whole device
// pixels: when the child keeps its size at the scale it last stood at,
// it moves without laying out again, and its pixels move with it
// (drainScroll).
func (c *Clamp) Arrange(r render.Rect) {
	if c.last.holds(c, r) {
		return
	}
	defer c.last.begin(&c.node, r).end()
	old := c.bounds
	c.node.Arrange(r)
	w := r.W
	if c.max > 0 {
		w = min(w, c.max)
	}
	g := DeviceGrid(c)
	slot := render.Rect{X: r.X + (r.W-w)/2/g*g, Y: r.Y, W: w, H: r.H}
	prev, grid := c.slot, c.grid
	c.slot, c.grid = slot, g
	t := c.scratch()
	sh, ok := c.root.(shifter)
	if !ok || t.shift.shifted || g != grid || r.X != old.X || r.Y != old.Y || prev.Empty() || slot.Y != prev.Y || slot.W != prev.W || slot.H != prev.H || slot.X == prev.X || !sh.canShift() {
		arrangeChild(c.root, slot)
		return
	}
	st := t.beginShift(render.Rect{}, false)
	arrangeChild(c.root, slot)
	if t.endShift(st) {
		c.Invalidate()
		return
	}
	c.shift.dx += slot.X - prev.X
	c.area = old.Intersect(r)
}

// drainScroll implements scrollDrainer: a child the clamp moved without
// laying it out again moves its pixels over the part of the clamp both
// frames hold, where what is behind it lets them, and owes the strip it
// left.
func (c *Clamp) drainScroll(dc *DamageCollector) {
	if !c.shift.moved() {
		return
	}
	dc.carriedRects = dc.carriedRects[:0]
	area := clearOfRightCorners(c.self, c.area)
	blit := c.blittable(dc, c.self, area)
	c.takeShift(dc, &c.shift, c.bounds, area, blit)
}

// clearOfRightCorners is area within what w and the containers above it
// hold, cut short of their right corners and borders: pixels there are
// not one flat colour behind w, so they repaint rather than move. A
// clamp in a scrolled page holds far more than its view shows, and a
// window's rounded corners at the right of a page column are the usual
// cases.
func clearOfRightCorners(w Widget, area render.Rect) render.Rect {
	for p := w; p != nil; p = parentOf(p) {
		n := nodeOf(p)
		if n == nil {
			continue
		}
		v := n.style(p)
		b, c, border := n.bounds, radiusOr(v, 0), borderOf(v)
		area = area.Intersect(render.Rect{X: area.X, Y: b.Y + border.Top, W: area.W, H: b.H - border.Top - border.Bottom})
		right := b.X + b.W - border.Right
		for _, corner := range [2]render.Rect{
			{X: b.X + b.W - c.TopRight - 1, Y: b.Y, W: c.TopRight + 1, H: c.TopRight + 1},
			{X: b.X + b.W - c.BottomRight - 1, Y: b.Y + b.H - c.BottomRight - 1, W: c.BottomRight + 1, H: c.BottomRight + 1},
		} {
			if corner.W > 1 && !area.Intersect(corner).Empty() {
				right = min(right, corner.X)
			}
		}
		area.W = max(0, min(area.W, right-area.X))
	}
	return area
}

// Breakpoint applies while the allocated width is at or below Max
// (or at or above Min, when Max is zero) - the adw 1.4 condition
// model narrowed to the width axis the adaptive shell needs.
type Breakpoint struct {
	Max int
	Min int
	// Apply runs when the breakpoint starts holding; Unapply, when it
	// stops. Batches of setters are just closures.
	Apply   func()
	Unapply func()
}

// holds reports whether width satisfies the condition.
func (b Breakpoint) holds(width int) bool {
	switch {
	case b.Max > 0 && b.Min > 0:
		return width <= b.Max && width >= b.Min
	case b.Max > 0:
		return width <= b.Max
	case b.Min > 0:
		return width >= b.Min
	}
	return false
}

// breakpoints tracks a set of Breakpoints against an allocated width:
// the one condition engine BreakpointBin and the split views share.
// evaluate runs each breakpoint's Apply or Unapply on the transitions
// only - an unchanged width, or a width on the same side of every
// condition, runs nothing.
type breakpoints struct {
	points []Breakpoint
	held   []bool
	width  int
	seen   bool
}

// add appends a breakpoint; evaluation order is add order.
func (b *breakpoints) add(bp Breakpoint) {
	b.points = append(b.points, bp)
	b.held = append(b.held, false)
	b.seen = false // re-evaluate the new point at the next width
}

// evaluate applies the conditions to width.
func (b *breakpoints) evaluate(width int) {
	if b.seen && b.width == width {
		return
	}
	b.seen, b.width = true, width
	for i, bp := range b.points {
		now := bp.holds(width)
		if now == b.held[i] {
			continue
		}
		b.held[i] = now
		if now && bp.Apply != nil {
			bp.Apply()
		} else if !now && bp.Unapply != nil {
			bp.Unapply()
		}
	}
}

// BreakpointBin wraps one widget and runs its breakpoints' apply
// batches as the allocated width crosses them - the seam an adaptive
// shell swaps layouts through. Conditions evaluate at the top of
// Arrange, before the child is laid out, so a batch's changes land in
// the same pass; a batch that changes what the child wants calls
// InvalidateLayout and the engine re-measures on demand.
type BreakpointBin struct {
	composite
	bps breakpoints
}

// NewBreakpointBin returns a bin over child with no breakpoints.
func NewBreakpointBin(child Widget) *BreakpointBin {
	b := &BreakpointBin{}
	b.initComposite(b, child)
	return b
}

// Add appends a breakpoint; apply order is add order.
func (b *BreakpointBin) Add(bp Breakpoint) {
	b.bps.add(bp)
	b.InvalidateLayout()
}

// Width reports the last allocated width (the condition input).
func (b *BreakpointBin) Width() int { return b.bps.width }

// Arrange evaluates every breakpoint against the allocated width,
// then lays the child out.
func (b *BreakpointBin) Arrange(r render.Rect) {
	b.bps.evaluate(r.W)
	b.composite.Arrange(r)
}

// layoutSwitch shows one of several layouts over the same widgets,
// the core of Adaptive and the split views. The shared widgets live in
// every layout's containers; a switch clears their parent links, so
// the next Arrange links them under the layout showing them as a first
// link, which re-cascades their subtrees - a plain re-link would keep
// the style resolved under the hidden layout's ancestors. They are
// never removed: they keep the focus, their caches and what they show.
type layoutSwitch struct {
	composite
	layouts []Widget
	shared  []Widget
	showing int
}

// initSwitch wires the core over layouts, the first one showing.
func (l *layoutSwitch) initSwitch(self Widget, layouts, shared []Widget) {
	if len(layouts) == 0 {
		panic("widget: a layout switch without a layout")
	}
	l.initComposite(self, layouts[0])
	l.layouts, l.shared = layouts, shared
}

// show switches to layout i and re-homes the shared widgets.
func (l *layoutSwitch) show(i int) {
	if i < 0 || i >= len(l.layouts) {
		panic(fmt.Sprintf("widget: layout %d of %d", i, len(l.layouts)))
	}
	if i == l.showing {
		return
	}
	l.showing = i
	for _, w := range l.shared {
		if n := nodeOf(w); n != nil {
			n.placeChanged()
		}
	}
	l.setRoot(l.layouts[i])
	clearParents(l.shared...)
}

// Adaptive shows one of several layouts of the same widgets, the one
// choose picks for the width it is given: an app that reshapes itself
// by its room (three columns wide, stacked when narrow) beyond the one
// breakpoint of the split views. choose runs at the top of every
// Arrange, before the layout is laid out, so a switch never paints a
// frame of the old layout; it is handed the layout showing, so it can
// hold one near a threshold (hysteresis), and InvalidateLayout asks it
// again when something it reads changed. The first layout shows until
// the first arrangement.
//
// Its minimum width is SetMinimumWidth's, none until then, never a
// layout's: the window it fills must shrink past the wide layouts'
// minimums to reach the narrow ones. Its natural width and its height
// are the showing layout's.
type Adaptive struct {
	layoutSwitch
	choose   func(showing, width int) int
	minWidth int
}

// NewAdaptive returns the layouts, of the shared widgets, choose
// picks between by index.
func NewAdaptive(choose func(showing, width int) int, layouts []Widget, shared ...Widget) *Adaptive {
	a := &Adaptive{choose: choose}
	a.initSwitch(a, layouts, shared)
	return a
}

// Showing is the index of the layout showing.
func (a *Adaptive) Showing() int { return a.showing }

// SetMinimumWidth sets the least width it lays out at.
func (a *Adaptive) SetMinimumWidth(px int) {
	if a.minWidth == px {
		return
	}
	a.minWidth = max(px, 0)
	a.placeChanged()
}

// Measure is the showing layout's request, its minimum width
// SetMinimumWidth's.
func (a *Adaptive) Measure(axis Axis, forSize int) Sizes {
	req := a.composite.Measure(axis, forSize)
	if axis == Row {
		req.Min = a.minWidth
		req.Nat = max(req.Nat, req.Min)
	}
	return req
}

// Arrange shows the layout choose picks for r's width, then lays it
// out.
func (a *Adaptive) Arrange(r render.Rect) {
	a.show(a.choose(a.showing, r.W))
	a.composite.Arrange(r)
}

// ViewSwitcher is a ToggleGroup bound to a Stack: one toggle per page
// (title, and an icon when given), the visible page's toggle active,
// activating a toggle showing its page - the adw pill for bottom bars
// and headers alike.
type ViewSwitcher struct {
	*ToggleGroup
	stack  *Stack
	face   render.Font
	sizePx float64
	titles map[string]string
	icons  map[string]string
	policy StackSwitcherPolicy
	names  []string
}

// StackSwitcherPolicy decides what switcher toggles show.
type StackSwitcherPolicy uint8

// Switcher policies.
const (
	// SwitcherAll shows icon and title where both exist.
	SwitcherAll StackSwitcherPolicy = iota
	// SwitcherText titles only (no icons), the narrow variant.
	SwitcherText
	// SwitcherIcons icons only, the bottom-bar variant.
	SwitcherIcons
)

// NewViewSwitcher returns a strip driving stack; titles names the
// pages (missing names fall back to the page names), icons is
// optional.
func NewViewSwitcher(tf TextFace, stack *Stack, titles, icons map[string]string) *ViewSwitcher {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewViewSwitcher", face)
	v := &ViewSwitcher{ToggleGroup: NewToggleGroup(), stack: stack, face: face, sizePx: sizePx, titles: titles, icons: icons}
	v.setSelf(v)
	v.SetElement("viewswitcher")
	v.SetHExpand(true)
	v.OnChanged = func(i int) { v.stack.Show(v.names[i]) }
	v.Sync()
	return v
}

// SetPolicy changes what the toggles show and rebuilds.
func (v *ViewSwitcher) SetPolicy(p StackSwitcherPolicy) {
	if p == v.policy {
		return
	}
	v.policy = p
	v.Sync()
}

// Sync rebuilds the toggles over the stack's pages (the stack has no
// signal: the app calls this after adding pages).
func (v *ViewSwitcher) Sync() {
	v.Clear()
	v.names = v.stack.Order()
	for _, name := range v.names {
		title := name
		if t, ok := v.titles[name]; ok {
			title = t
		}
		icon := v.icons[name]
		switch v.policy {
		case SwitcherIcons:
			if icon != "" {
				title = ""
			}
		case SwitcherText:
			icon = ""
		}
		v.Append(NewButtonContent(TextFace{Font: v.face, Px: v.sizePx}, icon, title))
	}
	v.ReflectVisible()
}

// ReflectVisible activates the visible page's toggle after a
// programmatic stack.Show (the app drives, the switcher shows).
func (v *ViewSwitcher) ReflectVisible() {
	for i, name := range v.names {
		if name == v.stack.Visible() {
			v.SetActive(i)
		}
	}
}

// StackSwitcher is GTK's classic stack switcher: a text-only
// ViewSwitcher, the variant for windows that title pages in words.
type StackSwitcher struct {
	*ViewSwitcher
}

// NewStackSwitcher returns a tab strip driving stack.
func NewStackSwitcher(tf TextFace, stack *Stack, titles map[string]string) *StackSwitcher {
	s := &StackSwitcher{ViewSwitcher: NewViewSwitcher(tf, stack, titles, nil)}
	s.setSelf(s)
	s.SetPolicy(SwitcherText)
	return s
}

// carouselNav is the previous and next buttons' size and their inset
// from the carousel's sides, carouselDot an indicator dot's side and
// carouselDotGap the room between two dots beyond their own, at scale
// 1.
const (
	carouselNav      = 32
	carouselNavInset = 8
	carouselDot      = 5
	carouselDotGap   = 4
)

// Carousel is a horizontal swipeable page strip: pages side by side at
// the carousel's width, pointer drags and touchpad swipes pan, releases
// snap to the nearest page on the animation clock, the round previous
// and next buttons step a page (disabled at the ends, Left and Right on
// them step too), and the painted dots index the position. It styles as
// the `carousel` element: the button.nav pair.
type Carousel struct {
	node
	last   arrangement
	face   render.Font
	sizePx float64
	pages  []Widget
	nav    [2]*Button
	offset float64 // in pages, fractional
	cancel anim.Cancel

	// drag state: the press position and the page offset it started
	// from.
	drag     dragGesture
	dragFrom float64

	// OnPage fires when the settled page changes.
	OnPage func(i int)
}

// NewCarousel returns an empty carousel.
func NewCarousel(tf TextFace) *Carousel {
	face, sizePx := tf.Font, tf.Px
	c := &Carousel{face: requireFace("widget.NewCarousel", face), sizePx: sizePx}
	for i, kind := range [2]SymbolKind{SymbolArrowLeft, SymbolArrowRight} {
		b := NewButton(NewSymbol(kind, lengths().Px(16)), 0, 0)
		b.AddClass(css.Outline)
		b.AddClass("nav")
		b.SetSizeRequest(carouselNav, carouselNav)
		step := 2*i - 1
		b.OnClick = func() { c.step(step) }
		c.nav[i] = b
	}
	c.nav[0].SetAccessibleName(Tr("Previous slide"))
	c.nav[1].SetAccessibleName(Tr("Next slide"))
	setParents(c, c.nav[0], c.nav[1])
	c.syncNav()
	return c
}

func (c *Carousel) elementName() (Widget, string) { return c, "carousel" }

// Append adds a page at the end.
func (c *Carousel) Append(w Widget) {
	c.pages = append(c.pages, w)
	setParents(c, w)
	c.syncNav()
	c.InvalidateLayout()
}

// step snaps d pages on from the shown one.
func (c *Carousel) step(d int) { c.snapTo(c.Page() + d) }

// syncNav enables the previous and next buttons where there is a page
// to step to.
func (c *Carousel) syncNav() {
	c.nav[0].SetEnabled(c.Page() > 0)
	c.nav[1].SetEnabled(c.Page() < len(c.pages)-1)
}

// Children are the pages and the previous and next buttons.
func (c *Carousel) Children() []Widget { return c.AppendChildren(nil) }

// AppendChildren appends the pages and the buttons, matching Children.
func (c *Carousel) AppendChildren(buf []Widget) []Widget {
	return append(append(buf, c.pages...), c.nav[0], c.nav[1])
}

// InterceptKey implements KeyInterceptor: Left and Right on the
// previous or next button step a page.
func (c *Carousel) InterceptKey(target Widget, a KeyAction, _ Mods) bool {
	if target != Widget(c.nav[0]) && target != Widget(c.nav[1]) {
		return false
	}
	switch a {
	case KeyLeft:
		c.step(-1)
	case KeyRight:
		c.step(1)
	default:
		return false
	}
	return true
}

// Pages reports the page count.
func (c *Carousel) Pages() int { return len(c.pages) }

// Page shows page i (animated snap).
func (c *Carousel) Page() int { return int(c.offset + 0.5) }

// SetPage snaps to page i without animation.
func (c *Carousel) SetPage(i int) {
	i = max(0, min(i, len(c.pages)-1))
	if c.offset == float64(i) {
		return
	}
	c.slideTo(float64(i))
	c.syncNav()
	if c.OnPage != nil {
		c.OnPage(i)
	}
}

// slideTo stands the carousel at offset pages, the next arrange placing
// them there.
func (c *Carousel) slideTo(offset float64) {
	c.offset = offset
	c.rearrange()
	c.Invalidate()
}

// Measure wants the widest page's request: each page lays out at the
// carousel's full width, the tallest at that width wins.
func (c *Carousel) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := c.measureHit(axis, forSize); ok {
		return sz
	}
	var req Sizes
	for _, p := range c.pages {
		req = req.widest(measureChild(c, p, axis, forSize))
	}
	return c.measureStore(axis, forSize, req)
}

// Arrange lays the pages side by side at the carousel's width (each
// aligned in its slot), offset by the fractional page position, and
// the previous and next
// buttons inside the sides, centered.
func (c *Carousel) Arrange(r render.Rect) {
	if c.last.holds(c, r) {
		return
	}
	defer c.last.begin(&c.node, r).end()
	c.node.Arrange(r)
	x := r.X - int(c.offset*float64(r.W))
	for _, p := range c.pages {
		arrangeChild(p, render.Rect{X: x, Y: r.Y, W: r.W, H: r.H})
		x += r.W
	}
	th := lengths()
	nav, inset := th.Px(carouselNav), th.Px(carouselNavInset)
	y := r.Y + (r.H-nav)/2
	ArrangeOwn(c.nav[0], render.Rect{X: r.X + inset, Y: y, W: nav, H: nav})
	ArrangeOwn(c.nav[1], render.Rect{X: r.X + r.W - inset - nav, Y: y, W: nav, H: nav})
}

// Paint draws, clipped to the carousel, the visible pages, then the
// indicator dots and the buttons.
func (c *Carousel) Paint(cv *render.Canvas) {
	th := Current()
	prev := cv.PushClip(c.bounds)
	for _, p := range c.pages {
		if b, ok := p.(Boundser); ok && b.Bounds().X < c.bounds.X+c.bounds.W && b.Bounds().X+b.Bounds().W > c.bounds.X {
			PaintChild(cv, p)
		}
	}
	if n := len(c.pages); n > 1 {
		dot, gap := th.Px(carouselDot), th.Px(carouselDotGap)
		total := n * (dot*2 + gap)
		x := c.bounds.X + (c.bounds.W-total)/2
		y := c.bounds.Y + c.bounds.H - dot*3
		for i := range n {
			col := th.Border
			if i == c.Page() {
				col = th.Accent
			}
			cv.RoundedRect(render.Rect{X: x + dot, Y: y, W: dot, H: dot}, dot, col)
			x += dot*2 + gap
		}
	}
	for _, b := range c.nav {
		PaintChild(cv, b)
	}
	cv.PopClip(prev)
}

func (c *Carousel) damageClip() (render.Rect, bool, bool) { return c.bounds, true, false }

// HitTest resolves the buttons, else the carousel itself.
func (c *Carousel) HitTest(p Point) Widget {
	for _, b := range c.nav {
		if hit := HitChild(b, p); hit != nil {
			return hit
		}
	}
	if c.bounds.Contains(p.X, p.Y) {
		return c
	}
	return nil
}

// PressAt begins a drag from the current page offset.
func (c *Carousel) PressAt(p Point) {
	c.drag.begin(p)
	c.dragFrom = c.offset
}

// DragMove pans the pages with the pointer.
func (c *Carousel) DragMove(p Point) {
	dx, _, ok := c.drag.travel(p)
	if !ok || c.bounds.W == 0 {
		return
	}
	if c.cancel != nil {
		c.cancel()
	}
	c.slideTo(clamp01pages(c.dragFrom-float64(dx)/float64(c.bounds.W), len(c.pages)))
}

// PressEnd snaps to the nearest page when a drag ends - released,
// cancelled, or lost alike.
func (c *Carousel) PressEnd() {
	if c.drag.end() {
		c.snap()
	}
}

// Gesture implements GestureHandler: a touchpad swipe pans the pages
// like a drag, snapping when the fingers lift (touchscreen drags reach
// the carousel through the touch pointer emulation).
func (c *Carousel) Gesture(g Gesture) bool {
	if g.Kind != GestureSwipe || c.bounds.W == 0 {
		return false
	}
	switch g.Phase {
	case GestureBegin:
		if c.cancel != nil {
			c.cancel()
		}
	case GestureUpdate:
		c.slideTo(clamp01pages(c.offset-g.DX/float64(c.bounds.W), len(c.pages)))
	case GestureEnd, GestureCancel:
		c.snap()
	}
	return true
}

// snap animates the offset to the nearest integer page.
func (c *Carousel) snap() { c.snapTo(int(c.offset + 0.5)) }

// snapTo animates the offset to page i, clamped.
func (c *Carousel) snapTo(i int) {
	page := max(0, min(len(c.pages)-1, i))
	target, from := float64(page), c.offset
	if c.cancel != nil {
		c.cancel()
	}
	c.cancel = anim.Start(c, 220*time.Millisecond, func(t float64) {
		c.slideTo(from + float64((target-from)*easeOut(t)))
		c.syncNav()
	})
	if c.OnPage != nil {
		c.OnPage(page)
	}
}

// easeOut is the snap curve.
func easeOut(t float64) float64 { return 1 - float64((1-t)*(1-t)) }

// clamp01pages keeps the fractional offset inside the pages.
func clamp01pages(v float64, pages int) float64 {
	if pages <= 1 {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > float64(pages-1) {
		return float64(pages - 1)
	}
	return v
}
