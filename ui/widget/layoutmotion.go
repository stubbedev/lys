package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// LayoutMotion is how a widget animates a change of its laid-out rect:
// not at all, or on one of the named springs. The stylesheet's
// -lys-layout-motion outranks it, as it outranks every constructor
// default; containers opt their children in with a selector
// (`.list > * { -lys-layout-motion: smooth; }`).
type LayoutMotion = style.LayoutMotion

// The layout motions.
const (
	LayoutMotionNone   = style.LayoutMotionNone
	LayoutMotionSmooth = style.LayoutMotionSmooth
	LayoutMotionSnappy = style.LayoutMotionSnappy
	LayoutMotionBouncy = style.LayoutMotionBouncy
)

// layoutMotionPrecision is the layout spring's settle precision, in
// logical pixels: a tenth is invisible and ends the motion promptly.
const layoutMotionPrecision = 0.1

// SetLayoutMotion animates the widget's moves and resizes on m: when
// layout puts it somewhere new, it springs there from where it was
// shown. Layout itself runs once, at the destination; the frames in
// between paint the laid-out widget translated to the spring's
// position and clipped to its size, so text never stretches. A widget
// inserted into an already shown parent grows in from no height.
func (n *node) SetLayoutMotion(m LayoutMotion) {
	if m == n.layoutMotionValue() {
		return
	}
	n.setLayoutMotionValue(m)
	if b, ok := n.parent.(interface{ dropSpan() }); ok {
		b.dropSpan()
	}
	n.rearrange()
	n.Invalidate()
}

// LayoutMotion returns the programmatic layout motion.
func (n *node) LayoutMotion() LayoutMotion { return n.layoutMotionValue() }

// layoutMotionState is a widget's running layout animation.
type layoutMotionState struct {
	spring *anim.Spring
	// target is the laid-out rect it heads for, cur the rect it is
	// shown at now, both from the origin its parent lays it out from:
	// a move of an ancestor, a scroll step among them, carries the
	// widget along where it stands in its parent, and only a move
	// within the parent springs.
	target, cur render.Rect
	// following is the motion tracking a size transition inside the
	// widget: the rect follows it frame by frame rather than spring
	// after it.
	following bool
}

// childMotionOrigin is a parent that lays its children out from a
// point other than its own origin: a scroll from its content's, a pile
// standing on its bottom edge from that edge.
type childMotionOrigin interface {
	childMotionOrigin() (x, y int)
}

// LayoutPlacer places a widget whose layout motion springs its size
// alone: a popover's card, which stands by its anchor at every size.
type LayoutPlacer interface {
	// PlaceShown is where the widget shows, in its tree's coordinates,
	// while its motion shows it at size.
	PlaceShown(size Size) render.Rect
}

// SetLayoutPlacer has p place w through its layout motion.
func SetLayoutPlacer(w Widget, p LayoutPlacer) {
	if n := nodeOf(w); n != nil {
		n.rareState().layoutPlacer = p
	}
}

// UnsetLayoutPlacer ends p's placing of w, unless another placer took
// over.
func UnsetLayoutPlacer(w Widget, p LayoutPlacer) {
	if n := nodeOf(w); n != nil && n.layoutPlacer() == p {
		n.rare.layoutPlacer = nil
	}
}

// motionOrigin is the point n's parent lays it out from: the parent's
// origin, or the one it names (childMotionOrigin).
func (n *node) motionOrigin() (x, y int) {
	if o, ok := n.parent.(childMotionOrigin); ok {
		return o.childMotionOrigin()
	}
	pn := n.parentNode
	if pn == nil {
		return 0, 0
	}
	return pn.bounds.X, pn.bounds.Y
}

// fromOrigin is r in the coordinates n's layout motion runs in, those its
// parent lays it out in, and toOrigin r back in the tree's. A placed
// widget's motion runs over its size alone.
func (n *node) fromOrigin(r render.Rect) render.Rect {
	if n.layoutPlacer() != nil {
		return render.Rect{W: r.W, H: r.H}
	}
	x, y := n.motionOrigin()
	return r.Shifted(-x, -y)
}

func (n *node) toOrigin(r render.Rect) render.Rect {
	if p := n.layoutPlacer(); p != nil {
		return p.PlaceShown(Size{W: r.W, H: r.H})
	}
	x, y := n.motionOrigin()
	return r.Shifted(x, y)
}

// motionSpring maps a motion to its spring.
func motionSpring(m LayoutMotion) anim.SpringParams {
	switch m {
	case LayoutMotionSnappy:
		return anim.SpringSnappy
	case LayoutMotionBouncy:
		return anim.SpringBouncy
	}
	return anim.SpringSmooth
}

// effLayoutMotion is the widget's motion: the stylesheet's when it
// declares one, else the programmatic one.
func (n *node) effLayoutMotion(w Widget) LayoutMotion {
	if v := n.style(w); v.Has(style.PropLayoutMotion) {
		return v.LayoutMotion
	}
	return n.layoutMotionValue()
}

// moving updates the widget's layout motion for this paint and reports
// whether it is mid-flight: a new laid-out rect retargets the spring
// from where the widget is shown, a first paint inside an already
// shown parent starts from no height, and a widget without a motion
// drops any it had. A rect moved by a size transition inside the widget
// (SizeTransitioning), through to the step it lands on, is taken at
// once: the transition is the motion, and a spring retargeted at each
// of its steps would trail it and land long after it.
func (n *node) moving(w Widget) bool {
	walk := damageWalks.Load()
	inserted := n.shownWalk == 0 && n.parentShownBefore(walk)
	n.shownWalk = walk
	m := n.effLayoutMotion(w)
	if m == LayoutMotionNone {
		if mo := n.motion(); mo != nil {
			mo.spring.Stop()
			n.setMotion(nil)
			n.resettleInk()
		}
		return false
	}
	b := n.fromOrigin(n.bounds)
	if n.motion() == nil {
		start := b
		if inserted {
			start.H = 0
		}
		n.startMotion(m, start)
	}
	mo := n.motion()
	if b != mo.target {
		mo.target = b
		comps := rectComps(b)
		following := SizeTransitioning(w)
		if following || mo.following {
			mo.spring.Snap(comps[:]...)
		} else {
			mo.spring.SetParams(motionSpring(m))
			mo.spring.SetTarget(comps[:]...)
		}
		mo.following = following
	}
	return mo.cur != b
}

// startMotion has n show at start, from the origin of its parent, until its
// layout says otherwise.
func (n *node) startMotion(m LayoutMotion, start render.Rect) {
	n.setMotion(&layoutMotionState{target: start, cur: start})
	mo := n.motion()
	comps := rectComps(start)
	mo.spring = anim.NewSpring(n, motionSpring(m), comps[:], func(pos []float64) {
		next := compsRect(pos)
		n.InvalidateRect(n.toOrigin(mo.cur).Union(n.toOrigin(next)))
		shapeGen.Add(1)
		mo.cur = next
	})
	mo.spring.SetPrecision(layoutMotionPrecision)
}

// slideFrom has n move on m from the rect from, in its tree's coordinates, to
// where the next layout puts it, whatever it showed there itself before.
func (n *node) slideFrom(m LayoutMotion, from render.Rect) {
	n.still()
	n.setLayoutMotionValue(m)
	n.startMotion(m, n.fromOrigin(from))
	n.Invalidate()
}

// still ends what slideFrom began, where it is.
func (n *node) still() {
	if mo := n.motion(); mo != nil {
		mo.spring.Stop()
		n.InvalidateRect(n.toOrigin(mo.cur))
		n.setMotion(nil)
		n.resettleInk()
	}
	n.setLayoutMotionValue(LayoutMotionNone)
}

// parentShownBefore reports whether the widget's parent showed in a
// walk before this one - a widget appearing inside it then is an
// insertion, not part of the first frame - and stamps the parent as
// shown in this one (a root is painted directly, never as a child).
func (n *node) parentShownBefore(walk uint64) bool {
	if n.parent == nil {
		return false
	}
	pn := n.parentNode
	if pn == nil {
		return false
	}
	before := pn.shownWalk != 0 && pn.shownWalk < walk
	pn.shownWalk = walk
	return before
}

// paintMoving paints w mid-motion: laid out for the paint at the rect
// its spring shows it at, so its own box, border and shadow and every
// box inside it track the animated edge, then laid out back at its
// destination, where it hit-tests. What does not fit the shown rect is
// clipped to it, its ink kept.
func (n *node) paintMoving(cv *render.Canvas, w Widget) {
	slot, c := n.slot, n.toOrigin(n.motion().cur)
	if c.Empty() {
		return
	}
	ArrangeOwn(w, c)
	prev := cv.PushClip(n.ink.Grow(c))
	n.notePaint()
	w.Paint(cv)
	cv.PopClip(prev)
	ArrangeOwn(w, slot)
}

// ShownRect is the rect w is shown at: its laid-out bounds, or
// mid-motion the rect its layout motion paints it at, which a motion
// following a size transition takes at once. A surface's backing (a
// popup's plate and shadow) follows it, so the visible box springs with
// the content.
func ShownRect(w Widget) render.Rect {
	if n := nodeOf(w); n != nil && n.motion() != nil && !n.follows() {
		return n.toOrigin(n.motion().cur)
	}
	if b, ok := w.(Boundser); ok {
		return b.Bounds()
	}
	return render.Rect{}
}

// follows reports a layout motion following a size transition, whose
// rect is the layout's.
func (n *node) follows() bool { mo := n.motion(); return mo != nil && mo.following }

// LayoutShownSize is the size w is shown at and whether it animates
// its layout: mid-motion the size its spring paints it at, else its
// laid-out size. A surface sized from its content (a popover
// shrinking) keeps its size until that is the content's new size, so
// the content springs down inside it before the surface follows. A
// motion following a size transition animates nothing of its own.
func LayoutShownSize(w Widget) (Size, bool) {
	n := nodeOf(w)
	if n == nil || n.effLayoutMotion(w) == LayoutMotionNone || n.follows() {
		return Size{}, false
	}
	r := ShownRect(w)
	return Size{W: r.W, H: r.H}, true
}

// rectComps and compsRect convert a rect to and from spring components.
func rectComps(r render.Rect) [4]float64 {
	return [4]float64{float64(r.X), float64(r.Y), float64(r.W), float64(r.H)}
}

func compsRect(c []float64) render.Rect {
	round := func(v float64) int { return int(math.Round(v)) }
	return render.Rect{X: round(c[0]), Y: round(c[1]), W: max(0, round(c[2])), H: max(0, round(c[3]))}
}
