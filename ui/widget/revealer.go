package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/icons"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// RevealTransition is how a Revealer brings its child in and out.
type RevealTransition uint8

const (
	// RevealNone shows and hides at once; a hidden child takes no space.
	RevealNone RevealTransition = iota
	// RevealFade fades the child's opacity.
	RevealFade
	// RevealSlideUp slides the child in from below, clipped to its slot.
	RevealSlideUp
	// RevealSlideDown slides the child in from above.
	RevealSlideDown
	// RevealSlideLeft slides the child in from the right.
	RevealSlideLeft
	// RevealSlideRight slides the child in from the left.
	RevealSlideRight
	// RevealBounce scales the child up from its center, overshooting,
	// while it fades in.
	RevealBounce
	// RevealZoom scales the child up from its center while it fades in.
	RevealZoom
	// RevealRotate spins the child half a turn while it grows from 30%
	// and fades in.
	RevealRotate
	// RevealFlip widens the child from a vertical line at its center.
	RevealFlip
	// RevealSwingUp swings the child up about its bottom edge.
	RevealSwingUp
	// RevealSwingDown swings the child down about its top edge.
	RevealSwingDown
	// RevealSwingLeft swings the child about its right edge.
	RevealSwingLeft
	// RevealSwingRight swings the child about its left edge.
	RevealSwingRight
	// RevealGenie sucks the child toward the revealer's genie edge.
	RevealGenie
	// RevealLift scales the child about its center from LiftScale while
	// it fades in, and back up to LiftScale while it fades out: a
	// dismissed surface lifts away toward the viewer.
	RevealLift
)

// LiftScale is the scale a lifting surface leaves at and enters from.
const LiftScale = 1.08

// Edge is one side of a rect.
type Edge uint8

// The four edges.
const (
	EdgeBottom Edge = iota
	EdgeTop
	EdgeLeft
	EdgeRight
)

// defaultRevealDuration is the transition length before SetDuration.
const defaultRevealDuration = 200 * time.Millisecond

// Revealer shows one child through an enter/exit transition: a fade, a
// slide clipped to the child's slot, or a transformed composite (zoom,
// bounce, rotate, flip, swing, genie) drawn through an offscreen layer
// with its opacity. Progress runs linearly in time toward the target;
// each transition shapes it with its own curve, the bounce overshooting.
// A transformed composite records the child into its layer once and
// composites that layer again on later frames, the one it lands on
// included, while nothing below the revealer is damaged.
//
// Every transition but RevealNone reserves the child's full size for
// the whole run, hidden included, and moves the child within it, so a
// content-sized surface keeps its size while a card slides in over its
// own slot. RevealNone takes no space while hidden.
//
// The child hit-tests at its slot whenever any of it shows; a transform
// moves pixels, not input.
type Revealer struct {
	node
	last       arrangement
	child      Widget
	transition RevealTransition
	duration   time.Duration
	edge       Edge
	reveal     bool
	progress   float64
	shown      quantum[revealFrame]
	cancel     anim.Cancel
	onDone     func(revealed bool)
	layer      *render.Layer
	// painted is the logical rect the last frame drew into, so the
	// next one repaints what a transform left behind.
	painted render.Rect
	// collapse sizes a slide's slot by its progress (SetCollapse);
	// full is the child's natural size along the slide at the last
	// Arrange.
	collapse bool
	full     Size
	// slot is a collapsing slide's slot as a fraction of the child's
	// extent: eased out over each transition from where the one before
	// left it, so a reveal and a hide alike move from their first frame.
	// motion is where the transform transitions show the child, eased
	// along motionCurve over each transition the same way.
	slot, motion float64
	surfaceAlpha bool
	drawnOpaque  bool
	fadeFrom     float64
	stamp        layerStamp
	// reserved are transitions the revealer may play later
	// (ReserveTransitions).
	reserved []RevealTransition
	// startPainted marks the reveal as having drawn the child since it
	// was asked for; hold is a reveal's wait for the assets the child
	// owes before its first frame shows it, and cancelHold its frames.
	startPainted bool
	hold         AssetHold
	cancelHold   anim.Cancel
	// walk measures the child's subtree each transition frame.
	walk reachWalk
}

type layerStamp struct {
	dev                       render.Rect
	list                      *render.List
	style, theme, icons, kept uint64
}

// NewRevealer wraps child hidden, fading over 200ms.
func NewRevealer(child Widget) *Revealer {
	return &Revealer{child: child, transition: RevealFade, duration: defaultRevealDuration}
}

// Child returns the wrapped widget.
func (r *Revealer) Child() Widget { return r.child }

// SetTransition picks the transition the next reveal or hide plays.
func (r *Revealer) SetTransition(t RevealTransition) {
	if r.transition == t {
		return
	}
	r.transition = t
	r.resettleInk()
	r.InvalidateLayout()
}

// Transition returns the transition style.
func (r *Revealer) Transition() RevealTransition { return r.transition }

// shownTransition is the transition drawn: under anim.MotionReduced
// everything that moves becomes a fade.
func (r *Revealer) shownTransition() RevealTransition {
	if r.transition != RevealNone && anim.MotionOf(r) == anim.MotionReduced {
		return RevealFade
	}
	return r.transition
}

// SetDuration sets the full transition length; zero snaps.
func (r *Revealer) SetDuration(d time.Duration) { r.duration = max(0, d) }

// Animates reports whether the next reveal or hide plays rather than
// snaps: a transition other than RevealNone, over some time.
func (r *Revealer) Animates() bool { return r.transition != RevealNone && r.duration > 0 }

// SetGenieEdge picks the edge RevealGenie collapses toward.
func (r *Revealer) SetGenieEdge(e Edge) { r.edge = e }

// SetFadeFrom sets the opacity a fade in from hidden starts at, 0 (the
// default) to 1: the child shows at alpha from the reveal's first frame
// and fades to full over the whole duration. A fade out still runs to
// hidden, and the other transitions start from hidden whatever this
// says.
func (r *Revealer) SetFadeFrom(alpha float64) { r.fadeFrom = min(max(alpha, 0), 1) }

// FadeFrom reports SetFadeFrom.
func (r *Revealer) FadeFrom() float64 { return r.fadeFrom }

// SetOnTransitionDone runs fn whenever a transition lands, with the
// state it landed in: the hook for unmapping a surface or dropping a
// card once its exit has played.
func (r *Revealer) SetOnTransitionDone(fn func(revealed bool)) { r.onDone = fn }

// Revealed reports the target state: true once SetRevealed(true) asked
// for the child, whether or not the enter has finished.
func (r *Revealer) Revealed() bool { return r.reveal }

// Progress is how far the child is shown, 0 hidden to 1 shown, before
// the transition's curve.
func (r *Revealer) Progress() float64 { return r.progress }

// SetRevealed starts the transition toward shown or hidden. A reversal
// mid-flight starts from where the child is and runs the full
// duration. Asking for the current target changes nothing.
//
// A reveal waits for the assets its child's tree owes before it first
// shows the child, under the rule a window's first frame waits under
// (AssetHold): content added to a surface already on screen shows with
// its icons, never before them.
func (r *Revealer) SetRevealed(reveal bool) {
	if r.reveal == reveal {
		return
	}
	r.reveal = reveal
	MarkA11yChanged()
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.stopHold()
	r.startPainted = false
	if reveal {
		r.linkChild()
	}
	r.startTransition()
}

// linkChild records the child and its tree as arranging it would, so a
// widget in it that starts an animation with the reveal finds its
// tree's host now, on the reveal's own frame.
func (r *Revealer) linkChild() {
	if r.child == nil {
		return
	}
	setParents(r, r.child)
	LinkBelow(r.child)
}

// startTransition starts the tween toward the target.
func (r *Revealer) startTransition() {
	target := 0.0
	if r.reveal {
		target = 1
	}
	if r.shownTransition() == RevealNone {
		r.InvalidateLayout()
	}
	if r.duration == 0 {
		r.land(target)
		return
	}
	from := r.progress
	if r.reveal && from == 0 && r.shownTransition() == RevealFade {
		from = r.fadeFrom
		r.setProgress(from)
	}
	r.shown.shown = r.frame()
	slotFrom, motionFrom, curve := r.slot, r.motion, motionCurve(r.shownTransition())
	r.cancel = anim.Play(r, anim.Animate(r.duration, func(t float64) {
		if t >= 1 {
			r.cancel = nil
			r.land(target)
			return
		}
		r.slot = slotFrom + float64((target-slotFrom)*anim.EaseOutCubic(t))
		r.motion = motionFrom + float64((target-motionFrom)*curve(t))
		r.setProgress(from + float64((target-from)*t))
	}).Easing(anim.Linear))
}

// owed is how many assets the child's tree has asked for whose answers
// have yet to land.
func (r *Revealer) owed() int { return TreeAssetsOwed(r.child) }

// holdsAppearance reports whether the reveal waits for the assets its
// child's tree owes before it first shows the child: the frame it would
// appear on paints nothing until they land, so content added to a
// surface already on screen never shows before its icons.
func (r *Revealer) holdsAppearance() bool {
	return !r.startPainted && r.reveal && r.shows() && r.owed() > 0
}

// holdAssets waits for the child's owed assets to land, under the asset
// hold rule, then shows it: the reveal plays on from where it was held,
// or, past the rule's limit, shows what it has.
func (r *Revealer) holdAssets() {
	if r.cancelHold != nil {
		return
	}
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.hold = AssetHold{}
	r.cancelHold = anim.Drive(r, func(now time.Time) bool {
		if r.hold.Holding(now, r.owed()) {
			return true
		}
		r.cancelHold, r.startPainted = nil, true
		if r.progress < 1 && r.duration > 0 {
			r.startTransition()
			return false
		}
		r.Invalidate()
		return false
	})
}

// stopHold drops a reveal's pending wait, if it has one.
func (r *Revealer) stopHold() {
	if r.cancelHold != nil {
		r.cancelHold()
		r.cancelHold = nil
	}
	r.hold = AssetHold{}
}

// SetCollapse makes a slide take space as it shows, the way a GTK
// revealer does: along the slide's axis the revealer measures the
// child's natural size scaled by the eased progress, nothing while
// hidden, and the child keeps its full size, its leading edge riding
// the slot's growing edge, clipped to the slot. Content below a
// collapsing revealer moves with it. Only the four slides collapse;
// the other transitions reserve the child's full size whatever this
// says.
func (r *Revealer) SetCollapse(collapse bool) {
	if r.collapse != collapse {
		r.collapse = collapse
		r.InvalidateLayout()
	}
}

// Collapse reports SetCollapse.
func (r *Revealer) Collapse() bool { return r.collapse }

// collapses reports whether the slot follows the progress.
func (r *Revealer) collapses() bool { return r.collapse && r.slides() }

// sizeMoving reports a collapsing slide under way: the slot's size
// follows its progress (sizeMover).
func (r *Revealer) sizeMoving() bool { return r.cancel != nil && r.collapses() }

func (r *Revealer) moverNode() *node { return &r.node }

// vertical reports a slide along y.
func (r *Revealer) vertical() bool {
	return r.shownTransition() == RevealSlideUp || r.shownTransition() == RevealSlideDown
}

// Finish lands a running transition at once, reporting it as its end
// would; with none running it does nothing. A reveal still waiting for
// its child's assets lands too. It is the escape for a surface that must
// go now (a shutdown, a test without a clock).
func (r *Revealer) Finish() {
	if r.cancel == nil && r.cancelHold == nil {
		return
	}
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	r.stopHold()
	target := 0.0
	if r.reveal {
		target = 1
	}
	r.land(target)
}

// land settles the progress at a transition's end and reports it.
func (r *Revealer) land(target float64) {
	r.slot, r.motion = target, target
	r.setProgress(target)
	if r.onDone != nil {
		r.onDone(target == 1)
	}
}

func (r *Revealer) setProgress(p float64) {
	if r.progress == p {
		return
	}
	if (r.progress > 0) != (p > 0) || (r.progress < 1) != (p < 1) {
		shapeGen.Add(1)
		MarkA11yChanged()
	}
	r.progress = p
	r.resettleInk()
	if !r.shown.moved(r.frame()) {
		r.dropLandedLayer()
		return
	}
	if r.fadesSurface(p) && r.drawnOpaque && r.shownTransition() == RevealFade {
		return
	}
	if r.collapses() {
		noteSizeStep(r)
		r.InvalidateLayout()
	}
	r.Invalidate()
	if !r.painted.Empty() {
		r.InvalidateRect(r.painted)
	}
	if ink := r.ink(); !ink.Empty() {
		r.InvalidateRect(ink)
	}
}

func (r *Revealer) fadesSurface(alpha float64) bool {
	if !r.fadesThroughSurface() {
		return false
	}
	r.surfaceAlpha = fadeSurface(r, alpha)
	return r.surfaceAlpha
}

// fadesThroughSurface reports a transition whose opacity a surface's
// root can hand to the compositor: every one whose opacity is its
// progress, the transform still painted. A slide never fades, and
// RevealNone does not move.
func (r *Revealer) fadesThroughSurface() bool {
	switch r.shownTransition() {
	case RevealNone, RevealSlideUp, RevealSlideDown, RevealSlideLeft, RevealSlideRight:
		return false
	}
	return true
}

// BackdropRegion implements BackdropRegioner: the blur shape behind
// the child where the frame draws it - the child's own at rest, carried
// mid-transition through the transform the paint draws it with, and
// for a slide cut to the slot it slides in. Empty while hidden.
func (r *Revealer) BackdropRegion() []render.Rect {
	if r.child == nil || !r.shows() {
		return nil
	}
	return r.carried(BackdropRegion(r.child))
}

func (r *Revealer) carried(rest []render.Rect) []render.Rect {
	if r.progress >= 1 || r.shownTransition() == RevealFade || r.shownTransition() == RevealNone {
		return rest
	}
	if r.collapses() {
		return clipRegion(rest, r.bounds)
	}
	m, _, clip := r.transform(r.bounds)
	shown := m.MapRegion(rest)
	if clip {
		return clipRegion(shown, r.bounds)
	}
	return shown
}

func (r *Revealer) fadesApart() bool {
	return r.child != nil && r.progress > 0 && r.progress < 1 && !r.surfaceAlpha && r.fadesThroughSurface() && len(r.childGlass()) > 0
}

func (r *Revealer) fadingFrost() FadingFrost {
	_, alpha, _ := r.transform(r.bounds)
	return FadingFrost{Shape: r.carried(r.childGlass()), Alpha: alpha}
}

func (r *Revealer) childGlass() []render.Rect {
	c := r.ensureBackdrop()
	at := backdropStamp{shapeGen.Load(), styleGen.Load(), themeGen.Load()}
	if !c.ok || c.at != at {
		c.split, c.at, c.ok = backdropShape(r.child, 0), at, true
	}
	return c.split.glass
}

// clipRegion is region cut to clip.
func clipRegion(region []render.Rect, clip render.Rect) []render.Rect {
	out := make([]render.Rect, 0, len(region))
	for _, r := range region {
		if r = r.Intersect(clip); !r.Empty() {
			out = append(out, r)
		}
	}
	return out
}

// Measure is the child's size, nothing for a hidden RevealNone, and
// for a collapsing slide the child's natural extent along the slide
// scaled by the eased progress.
func (r *Revealer) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := r.measureHit(axis, forSize); ok {
		return sz
	}
	if r.child == nil || (r.shownTransition() == RevealNone && !r.reveal) {
		return r.measureStore(axis, forSize, Sizes{})
	}
	if !r.collapses() {
		return r.measureStore(axis, forSize, measureChild(r, r.child, axis, forSize))
	}
	if axis != r.slideAxis() {
		// The child lays out at its full extent along the slide, not
		// at the slot's.
		return r.measureStore(axis, forSize, measureChild(r, r.child, axis, Unknown))
	}
	return r.measureStore(axis, forSize, FixedSizes(r.collapsedExtent(measureChild(r, r.child, axis, forSize).Nat)))
}

// collapsedExtent is a collapsing slide's slot along the slide for a
// child nat long.
func (r *Revealer) collapsedExtent(nat int) int {
	return int(roundHalfUp(float64(float64(nat) * r.slot)))
}

type revealFrame struct {
	progress float64
	extent   int
	slide    render.Affine
}

func (r *Revealer) frame() revealFrame {
	switch {
	case r.child == nil:
		return revealFrame{}
	case r.collapses():
		axis, across := r.slideAxis(), r.bounds.W
		if axis == Row {
			across = r.bounds.H
		}
		return revealFrame{extent: r.collapsedExtent(measureChild(r, r.child, axis, across).Nat)}
	case r.slides():
		scale := DeviceScaleOf(r)
		if scale.Num <= 0 {
			scale.Num = scale.Denom
		}
		m, _, _ := r.transform(render.MapRect(r.bounds, scale))
		return revealFrame{slide: m}
	}
	return revealFrame{progress: r.progress}
}

func (r *Revealer) slides() bool {
	switch r.shownTransition() {
	case RevealSlideUp, RevealSlideDown, RevealSlideLeft, RevealSlideRight:
		return true
	}
	return false
}

func (r *Revealer) dropLandedLayer() {
	if r.layer == nil || r.progress != 0 && r.progress != 1 {
		return
	}
	render.Retire(r.layer.Free)
	r.layer = nil
}

// slideAxis is the axis a slide runs along.
func (r *Revealer) slideAxis() Axis {
	if r.vertical() {
		return Column
	}
	return Row
}

// Arrange gives the child the whole rect; a collapsing slide's child
// keeps its natural extent along the slide, its leading edge on the
// slot's growing edge.
func (r *Revealer) Arrange(rect render.Rect) {
	if r.last.holds(r, rect) {
		return
	}
	defer r.last.begin(&r.node, rect).end()
	r.node.Arrange(rect)
	if r.child == nil {
		return
	}
	setParents(r, r.child)
	if r.collapses() {
		r.full = naturalChild(r, r.child)
		if r.vertical() {
			r.full.H = measureChild(r, r.child, Column, rect.W).Nat
		}
		rect = r.restRect(rect)
	}
	arrangeChild(r.child, rect)
}

// restRect is where a collapsing slide's child lies in slot: at the
// slot's start, its full size along the slide. The slide moves its
// paint to childRect, never its layout, so the child records once and
// its frames composite it.
func (r *Revealer) restRect(slot render.Rect) render.Rect {
	c := slot
	if r.vertical() {
		c.H = max(r.full.H, slot.H)
	} else {
		c.W = max(r.full.W, slot.W)
	}
	return c
}

// childRect places a collapsing slide's child in slot: entering from
// above (slide down) its bottom shows first, from below its top, and
// likewise across.
func (r *Revealer) childRect(slot render.Rect) render.Rect {
	c := slot
	switch r.shownTransition() {
	case RevealSlideDown:
		c.H = max(r.full.H, slot.H)
		c.Y = slot.Y + slot.H - c.H
	case RevealSlideUp:
		c.H = max(r.full.H, slot.H)
	case RevealSlideRight:
		c.W = max(r.full.W, slot.W)
		c.X = slot.X + slot.W - c.W
	case RevealSlideLeft:
		c.W = max(r.full.W, slot.W)
	}
	return c
}

// shows reports whether any of the child is drawn.
func (r *Revealer) shows() bool {
	if r.shownTransition() == RevealNone {
		return r.reveal
	}
	return r.progress > 0
}

// Paint draws the child through the transition at its progress.
func (r *Revealer) Paint(cv *render.Canvas) {
	r.painted = render.Rect{}
	r.drawnOpaque = false
	if r.holdsAppearance() {
		r.holdAssets()
		return
	}
	if r.surfaceAlpha && !r.fadesThroughSurface() {
		fadeSurface(r, 1)
		r.surfaceAlpha = false
	}
	// Only a transformed, faded or slid frame keeps the layer, a
	// full-canvas buffer: at rest or hidden the child paints directly,
	// but for the frame a transition lands on, which composites the
	// layer once more.
	layer := r.layer
	r.layer = nil
	defer func() {
		if layer != nil {
			keepOrFree(layer, &r.layer)
		}
	}()
	if r.child == nil {
		return
	}
	if !r.shows() {
		if r.surfaceAlpha || r.fadesSurface(0) {
			PaintChild(cv, r.child)
			r.painted = r.bounds
			r.drawnOpaque = true
		}
		return
	}
	r.startPainted = true
	p := r.progress
	switch {
	case r.shownTransition() == RevealNone || p >= 1 || (r.surfaceAlpha && r.shownTransition() == RevealFade):
		if p >= 1 && r.landLayer(cv, layer) {
			layer = nil
		} else {
			PaintChild(cv, r.child)
		}
		r.painted = r.bounds
		r.drawnOpaque = true
		return
	case r.collapses():
		r.paintSlid(cv, layer)
		r.painted = r.bounds
		return
	}
	dev := cv.MapRect(r.bounds)
	region := cv.MapRect(r.paintRegion())
	m, alpha, clip := r.transform(dev)
	if r.surfaceAlpha {
		alpha = 1
	}
	if r.reuses(cv, layer, region) {
		r.layer = layer
	} else {
		r.subDamaged, r.stamp = false, layerStampOf(cv, region)
		r.layer = cv.Layer(layer, region)
		paintOwn(r.layer.Canvas(), r.child)
	}
	if clip {
		prev := cv.PushClipDevice(dev)
		cv.Composite(r.layer, region, m, alpha)
		cv.PopClip(prev)
		r.painted = r.bounds
		return
	}
	cv.Composite(r.layer, region, m, alpha)
	r.painted = r.logical(cv, m.MapBounds(region))
}

// paintSlid draws a collapsing slide's frame: the child, recorded into
// the layer at its rest rect when the layer no longer holds it,
// composited at whole device pixels where the slide has it, clipped to
// the slot.
func (r *Revealer) paintSlid(cv *render.Canvas, layer *render.Layer) {
	rest := cv.MapRect(r.restRect(r.bounds))
	at := cv.MapRect(r.childRect(r.bounds))
	if r.reuses(cv, layer, rest) {
		r.layer = layer
	} else {
		r.subDamaged, r.stamp = false, layerStampOf(cv, rest)
		r.layer = cv.Layer(layer, rest)
		paintOwn(r.layer.Canvas(), r.child)
	}
	prev := cv.PushClipDevice(cv.MapRect(r.bounds))
	cv.Composite(r.layer, rest, render.Translate(float64(at.X-rest.X), float64(at.Y-rest.Y)), 1)
	cv.PopClip(prev)
}

// logical maps a device rect back to logical pixels, rounded outward.
func (r *Revealer) logical(cv *render.Canvas, d render.Rect) render.Rect {
	return cv.UnmapRect(d)
}

// ink is the logical rect the current progress draws into, for damage:
// mid-transition the child's subtree as the layer composites it, at
// rest the bounds, the child's own ink being the child's to report.
func (r *Revealer) ink() render.Rect {
	if r.bounds.Empty() || !r.shows() {
		return render.Rect{}
	}
	switch r.shownTransition() {
	case RevealNone, RevealSlideUp, RevealSlideDown, RevealSlideLeft, RevealSlideRight:
		return r.bounds
	}
	if r.progress >= 1 {
		return r.bounds
	}
	m, _, _ := r.transform(r.bounds)
	return m.MapBounds(r.paintRegion())
}

// paintRegion is the logical rect the child's subtree paints over: its
// bounds grown by what it paints outside them, a box shadow, an outline
// or a nested transition, so a transition records the whole card,
// elevation included.
func (r *Revealer) paintRegion() render.Rect {
	if r.child == nil {
		return r.bounds
	}
	return r.bounds.Union(r.walk.reach(r.child, render.Rect{}, false))
}

// ReserveTransitions names the transitions the revealer may play besides
// the one set now, the exit a surface arms as it closes, so PaintReach
// counts their reach before they start.
func (r *Revealer) ReserveTransitions(ts ...RevealTransition) {
	r.reserved = append(r.reserved[:0], ts...)
}

// motionReach is the logical rect the revealer's subtree paints over
// through any frame of the transition set now or a reserved one.
func (r *Revealer) motionReach() render.Rect {
	region := r.paintRegion()
	reach := transitionReach(r.transition, r.edge, r.bounds, region)
	for _, tr := range r.reserved {
		reach = reach.Union(transitionReach(tr, r.edge, r.bounds, region))
	}
	return reach
}

// transform is the map, opacity and slot clip that draw the child of
// rect b now (the WayleRevealer snapshot: slides translate within a
// clip, the rest transform about a pivot while fading): the opacity at
// the progress, the motion where it eased to.
func (r *Revealer) transform(b render.Rect) (m render.Affine, alpha float64, clip bool) {
	return transitionTransform(r.shownTransition(), r.edge, b, r.progress, r.motion)
}

// motionCurve is the curve a transition's motion eases along over
// time, from where the transition before left it.
func motionCurve(tr RevealTransition) anim.Easing {
	if tr == RevealBounce {
		return easeOutBackUnclamped
	}
	return anim.EaseInOutCubic
}

// transitionTransform is transform for one transition at progress p
// (its opacity) and motion e (motionCurve's), drawn from edge for a
// genie.
func transitionTransform(tr RevealTransition, edge Edge, b render.Rect, p, e float64) (m render.Affine, alpha float64, clip bool) {
	x, y, w, h := float64(b.X), float64(b.Y), float64(b.W), float64(b.H)
	cx, cy := x+float64(w/2), y+float64(h/2)
	switch tr {
	case RevealSlideUp, RevealSlideDown, RevealSlideLeft, RevealSlideRight:
		d := 1 - e
		var dx, dy float64
		switch tr {
		case RevealSlideUp:
			dy = d * h
		case RevealSlideDown:
			dy = -d * h
		case RevealSlideLeft:
			dx = d * w
		default:
			dx = -d * w
		}
		// Whole pixels keep the sliding content crisp.
		return render.Translate(roundHalfUp(dx), roundHalfUp(dy)), 1, true
	case RevealBounce:
		s := max(e, 0.001)
		return render.Scale(s, s).About(cx, cy), p, false
	case RevealZoom:
		return render.Scale(e, e).About(cx, cy), p, false
	case RevealLift:
		s := LiftScale + float64((1-LiftScale)*e)
		return render.Scale(s, s).About(cx, cy), p, false
	case RevealRotate:
		s := 0.3 + float64(0.7*e)
		return render.Rotate((1-e)*180).Mul(render.Scale(s, s)).About(cx, cy), p, false
	case RevealFlip:
		return render.Scale(max(e, 0.001), 1).About(cx, cy), p, false
	case RevealSwingUp, RevealSwingDown, RevealSwingLeft, RevealSwingRight:
		angle := (1 - e) * 90
		switch tr {
		case RevealSwingUp:
			return render.Rotate(-angle).About(cx, y+h), p, false
		case RevealSwingDown:
			return render.Rotate(angle).About(cx, y), p, false
		case RevealSwingLeft:
			return render.Rotate(angle).About(x+w, cy), p, false
		default:
			return render.Rotate(-angle).About(x, cy), p, false
		}
	case RevealGenie:
		narrow := 0.15 + float64(0.85*e)
		switch edge {
		case EdgeTop:
			return render.Scale(max(narrow, 0.001), max(e, 0.001)).About(cx, y), p, false
		case EdgeLeft:
			return render.Scale(max(e, 0.001), max(narrow, 0.001)).About(x, cy), p, false
		case EdgeRight:
			return render.Scale(max(e, 0.001), max(narrow, 0.001)).About(x+w, cy), p, false
		default:
			return render.Scale(max(narrow, 0.001), max(e, 0.001)).About(cx, y+h), p, false
		}
	}
	return render.Identity, p, false
}

// outsetSamples is how many points across a motion its reach samples.
const outsetSamples = 64

// transitionReach is the rect region, painted by a child of rect b,
// covers through every frame of transition tr. A slide clips to b and
// reaches no further than the region at rest.
func transitionReach(tr RevealTransition, edge Edge, b, region render.Rect) render.Rect {
	switch tr {
	case RevealNone, RevealFade, RevealSlideUp, RevealSlideDown, RevealSlideLeft, RevealSlideRight:
		return region
	}
	reach := region
	for i := range outsetSamples + 1 {
		p := float64(i) / outsetSamples
		m, _, _ := transitionTransform(tr, edge, b, p, motionCurve(tr)(p))
		reach = reach.Union(m.MapBounds(region))
	}
	return reach
}

// easeOutBackUnclamped is the back-ease overshoot without anim's
// endpoint clamp, which only matters at the exact ends.
func easeOutBackUnclamped(t float64) float64 {
	const c1 = 1.70158
	const c3 = c1 + 1
	u := t - 1
	return 1 + float64(c3*u*u*u) + float64(c1*u*u)
}

func roundHalfUp(v float64) float64 {
	if v < 0 {
		return -roundHalfUp(-v)
	}
	return float64(int(v + 0.5))
}

// HitTest picks inside the child while any of it shows.
func (r *Revealer) HitTest(p Point) Widget {
	if r.child == nil || !r.shows() {
		return nil
	}
	if r.collapses() && !r.bounds.Contains(p.X, p.Y) {
		return nil
	}
	if hit := HitChild(r.child, p); hit != nil {
		return hit
	}
	return r.HitLeaf(r, p)
}

// Children exposes the child for damage, focus and accessibility
// while any of it shows or is being revealed, so keyboard traversal
// and the accessibility tree skip a hidden revealer's content.
func (r *Revealer) Children() []Widget {
	if !r.showing() {
		return nil
	}
	return []Widget{r.child}
}

// AppendChildren appends the shown child, matching Children.
func (r *Revealer) AppendChildren(buf []Widget) []Widget {
	if r.showing() {
		return append(buf, r.child)
	}
	return buf
}

func (r *Revealer) showsChild(Widget) bool { return r.showing() }

// appendStyleKids is the child, shown or not (styleKids): a hidden
// child keeps its cascade, so a reveal starts from its styled look.
func (r *Revealer) appendStyleKids(buf []Widget) []Widget {
	if r.child != nil {
		return append(buf, r.child)
	}
	return buf
}

// showing reports a child that is shown, or on its way in or out.
func (r *Revealer) showing() bool { return r.child != nil && (r.reveal || r.progress > 0) }

// layerStampOf is what a layer a widget kept across frames, recorded for
// dev on cv, depends on besides the widget's own damage.
func layerStampOf(cv *render.Canvas, dev render.Rect) layerStamp {
	return layerStamp{dev: dev, list: cv.Recording(), style: styleGen.Load(), theme: themeGen.Load(), icons: icons.Default().Generation(), kept: keptLayerGen.Load()}
}

// reuses reports whether layer still holds the child as cv would paint
// it at dev, and readies it to composite again.
func (r *Revealer) reuses(cv *render.Canvas, layer *render.Layer, dev render.Rect) bool {
	return layer != nil && !r.subDamaged && r.stamp == layerStampOf(cv, dev) && cv.ReuseLayer(layer, dev)
}

// landLayer draws the frame a transform lands on from the layer its last
// frame kept, untransformed, rather than painting the child again, and
// retires the layer once the List compositing it has ended. It reports
// false, drawing nothing, when the layer no longer holds the child.
func (r *Revealer) landLayer(cv *render.Canvas, layer *render.Layer) bool {
	region := cv.MapRect(r.paintRegion())
	if !r.reuses(cv, layer, region) {
		return false
	}
	cv.Composite(layer, region, render.Identity, 1)
	render.Retire(layer.Free)
	return true
}
