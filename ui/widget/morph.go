package widget

import (
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// Morph is a transient surface's enter and exit visual: it grows its
// child out of an origin side - scaling up from 92% while a rounded
// clip unrolls from that side and the subtree fades in - and shrinks
// it back on the way out. A reveal past 1 (a spring's overshoot)
// swells the child a touch past its size. Lifting, it scales the child
// about its center from LiftScale as it fades, without a clip; fading,
// it only fades. Layout and hit-testing pass straight through: the motion is
// visual, and a surface mid-enter takes clicks like one at rest. The
// paint never leaves the wrapper's bounds.
type Morph struct {
	node
	last  arrangement
	child Widget
	// reveal is 0 hidden through 1 at rest, drawn as visual says.
	reveal float64
	visual anim.Visual
	// originX and originY are the fractions of the bounds the motion
	// grows from: (0.5, 0) the top edge's middle, (0.5, 0.5) the center.
	originX, originY float64
	// radius rounds the unrolling clip's corners.
	radius int
	// inset and plate describe a surface whose content sits inside a
	// margin (a popup's shadow gutter): the content is the bounds less
	// inset, and plate paints the surface's own backing (shadow and
	// plate) for a content rect - at rest the whole content, mid-motion
	// the unrolled part, so the elevation follows the visible shape.
	inset int
	plate func(cv *render.Canvas, content render.Rect)
	// plateOpaque: the plate fills the content rect with one opaque
	// color, rounded no more than radius, so a scroll inside it can copy
	// its pixels.
	plateOpaque bool
	layer       *render.Layer
	inner       *render.Layer
	// compositorFade leaves the fade to whoever applies Fade to the
	// surface; see SetCompositorFade.
	compositorFade bool
}

// NewMorph wraps child at rest, growing from its center.
func NewMorph(child Widget) *Morph {
	return &Morph{child: child, reveal: 1, originX: 0.5, originY: 0.5}
}

// Child returns the wrapped widget.
func (m *Morph) Child() Widget { return m.child }

// SetReveal applies one motion frame: the reveal fraction and how the
// child shows it, fading, growing or lifting.
func (m *Morph) SetReveal(reveal float64, visual anim.Visual) {
	if m.reveal == reveal && m.visual == visual {
		return
	}
	m.reveal, m.visual = reveal, visual
	m.Invalidate()
}

// Fade is the opacity of the surface at the current reveal.
func (m *Morph) Fade() float64 {
	r := math.Max(0, m.reveal)
	if m.visual == anim.VisualGrow {
		r *= morphFade
	}
	return math.Min(1, r)
}

// SetCompositorFade makes the owner responsible for Fade, on the surface
// through the compositor, so the paint itself stays fully opaque. The
// compositor's blur behind the surface can then fade along with it,
// which no opacity painted into the buffer can do.
func (m *Morph) SetCompositorFade(on bool) {
	if m.compositorFade == on {
		return
	}
	m.compositorFade = on
	m.Invalidate()
}

// paintedFade is the part of Fade the paint itself applies.
func (m *Morph) paintedFade() float64 {
	if m.compositorFade {
		return 1
	}
	return m.Fade()
}

// BackdropRegion is the region behind the surface for the compositor to
// blur at the current reveal: the content's (widget.BackdropRegion, or
// the child's own report), cut by the unrolled clip and scaled as the
// paint is, so the blur never leads the shape it backs. Empty while
// hidden.
func (m *Morph) BackdropRegion() []render.Rect {
	if m.reveal <= 0 || m.child == nil {
		return nil
	}
	var rest []render.Rect
	if c, ok := m.child.(interface{ BackdropRegion() []render.Rect }); ok {
		rest = c.BackdropRegion()
	} else {
		rest = BackdropRegion(m.child)
	}
	if m.visual == anim.VisualFade || m.reveal == 1 {
		return rest
	}
	content := m.ShownContent()
	clip, s, fx, fy := m.motionAt(content)
	ox := float64(content.X) + float64(fx*float64(content.W))
	oy := float64(content.Y) + float64(fy*float64(content.H))
	return clipRegion(render.Scale(s, s).About(ox, oy).MapRegion(clipRegion(rest, clip)), m.bounds)
}

// Reveal is the current reveal fraction.
func (m *Morph) Reveal() float64 { return m.reveal }

// SetOrigin sets the point the motion grows from, as fractions of the
// bounds: a popover below its anchor grows from (0.5, 0).
func (m *Morph) SetOrigin(fx, fy float64) {
	if fx == m.originX && fy == m.originY {
		return
	}
	m.originX, m.originY = fx, fy
	m.Invalidate()
}

// SetRadius rounds the unrolling clip's corners, the surface's own.
func (m *Morph) SetRadius(r int) {
	if r == m.radius {
		return
	}
	m.radius = r
	m.Invalidate()
}

// SetPlate gives the surface a margin of inset around its content and
// the painter of its backing for a content rect; see the field.
func (m *Morph) SetPlate(inset int, plate func(cv *render.Canvas, content render.Rect)) {
	m.plate = plate
	if m.inset != inset {
		m.inset = inset
		m.InvalidateLayout()
		return
	}
	m.Invalidate()
}

// MoveInset moves the content to inset px inside the morph, arranged at
// r, as a pure move of what it laid out at the inset it had: the content
// keeps its size, and nothing in it owes damage for the move, whose
// pixels the surface carries itself. It reports false, the morph owing
// its whole ink instead, when the morph paints more than its child or
// the content did not follow the move as it stood.
func (m *Morph) MoveInset(inset int, r render.Rect) bool {
	if m.inset != inset {
		m.inset, m.arrangeStale = inset, true
		m.dropMeasureCache()
	}
	if !m.paintsOnlyChild() {
		m.Invalidate()
		ArrangeOwn(m, r)
		return false
	}
	t := m.scratch()
	st := t.beginShift(render.Rect{}, false)
	ArrangeOwn(m, r)
	if t.endShift(st) {
		m.Invalidate()
		return false
	}
	return true
}

// SetPlateOpaque declares that the plate fills the content rect with one
// opaque color, its corners rounded no more than the morph's radius: a
// Scroll inside it may then move its pixels on a step instead of
// repainting its view, as it does in a window.
func (m *Morph) SetPlateOpaque(opaque bool) {
	if opaque == m.plateOpaque {
		return
	}
	m.plateOpaque = opaque
	m.Invalidate()
}

// plateCorners reports whether the plate is one flat color under area
// but for its rounded corners, and appends the corners area overlaps to
// corners.
func (m *Morph) plateCorners(area render.Rect, corners []render.Rect) ([]render.Rect, bool) {
	if m.plate == nil {
		return corners, true
	}
	content := m.content()
	if !m.plateOpaque || area.Intersect(content) != area {
		return corners, false
	}
	r := m.radius
	for _, c := range [...]render.Rect{
		{X: content.X, Y: content.Y, W: r, H: r},
		{X: content.X + content.W - r, Y: content.Y, W: r, H: r},
		{X: content.X, Y: content.Y + content.H - r, W: r, H: r},
		{X: content.X + content.W - r, Y: content.Y + content.H - r, W: r, H: r},
	} {
		if c = c.Intersect(area); !c.Empty() {
			corners = append(corners, c)
		}
	}
	return corners, true
}

// content is the content rect: the bounds less the plate inset.
func (m *Morph) content() render.Rect {
	return render.UniformInsets(m.inset).Shrink(m.bounds)
}

// ShownContent is the content rect the backing is drawn for, and a
// surface takes input on: the child's own report when it has one (a
// surface root whose content is mid layout motion, or smaller than the
// surface holding it), else the content rect.
func (m *Morph) ShownContent() render.Rect {
	if s, ok := m.child.(interface{ ShownRect() render.Rect }); ok {
		return s.ShownRect()
	}
	return m.content()
}

func (m *Morph) atRest() bool {
	return m.reveal == 1 || m.visual == anim.VisualFade && m.reveal >= 1
}

func (m *Morph) paintsOnlyChild() bool { return m.plate == nil && m.atRest() }

// paintAtRest paints the backing and the child, unanimated.
func (m *Morph) paintAtRest(cv *render.Canvas) {
	if m.plate != nil {
		m.plate(cv, m.ShownContent())
	}
	PaintChild(cv, m.child)
}

// Measure reports the child's natural size plus the plate inset on
// every side.
func (m *Morph) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := m.measureHit(axis, forSize); ok {
		return sz
	}
	in := 2 * m.inset
	inner := forSize
	if inner != Unknown {
		inner = max(0, inner-in)
	}
	return m.measureStore(axis, forSize, measureChild(m, m.child, axis, inner).grow(in))
}

// Arrange gives the child the content rect: r less the plate inset.
func (m *Morph) Arrange(r render.Rect) {
	if m.last.holds(m, r) {
		return
	}
	defer m.last.begin(&m.node, r).end()
	m.ArrangeRoot(r)
	setParents(m, m.child)
	arrangeChild(m.child, render.UniformInsets(m.inset).Shrink(r))
}

// ArrangeRoot records the wrapper's own rect.
func (m *Morph) ArrangeRoot(r render.Rect) { m.node.Arrange(r) }

// morphScale and morphClip are where the growth starts: the scale and
// the clip's unrolled fraction at reveal 0. The fade runs ahead of
// them (morphFade), so the surface is opaque well before it is whole.
const (
	morphScale = 0.92
	morphClip  = 0.3
	morphFade  = 1.6
)

// Paint draws the child at the current reveal.
func (m *Morph) Paint(cv *render.Canvas) {
	r := m.reveal
	// Only a morphing frame keeps the layers, full-canvas buffers: at
	// rest, hidden or fading, the content paints directly.
	layer, inner := m.layer, m.inner
	m.layer, m.inner = nil, nil
	defer keepOrFree(layer, &m.layer)
	defer keepOrFree(inner, &m.inner)
	switch {
	case r <= 0 || m.child == nil:
		return
	case m.atRest():
		m.paintAtRest(cv)
		return
	case m.visual == anim.VisualFade:
		prev := cv.PushAlpha(m.paintedFade())
		m.paintAtRest(cv)
		cv.PopAlpha(prev)
		return
	}
	b := m.bounds
	dev := cv.MapRect(b)
	if dev.Empty() {
		return
	}
	l := cv.Layer(layer, dev)
	m.layer = l
	content := m.ShownContent()
	clip, s, fx, fy := m.motionAt(content)
	if clip == content {
		m.paintAtRest(l.Canvas())
	} else {
		if m.plate != nil {
			m.plate(l.Canvas(), clip)
		}
		in := cv.Layer(inner, dev)
		m.inner = in
		PaintChild(in.Canvas(), m.child)
		p := &render.Path{}
		render.RoundedRectPath(p, clip, render.UniformCorners(m.radius))
		in.ApplyPathMask(p, dev)
		l.Canvas().DrawLayer(in, dev, render.BlendNormal)
	}
	devContent := cv.MapRect(content)
	ox := float64(devContent.X) + float64(fx*float64(devContent.W))
	oy := float64(devContent.Y) + float64(fy*float64(devContent.H))
	prev := cv.PushClip(b)
	cv.Composite(l, dev, render.Scale(s, s).About(ox, oy), m.paintedFade())
	cv.PopClip(prev)
}

// keepOrFree frees taken, a layer a transition took for this frame,
// unless the frame kept a layer in *kept (nil for none): canvas.Layer
// reuses a layer it is handed or frees it for a bigger one, so only a
// frame at rest, which takes no layer, leaves taken to free.
func keepOrFree(taken *render.Layer, kept **render.Layer) {
	if taken == nil || (kept != nil && *kept != nil) {
		return
	}
	taken.Free()
}

// motionAt is the moving frame of the content rect b at the current
// reveal: the clip it shows, the scale it is drawn at, and the point
// that scale is about, as fractions of b. A growing child unrolls its
// clip from the origin side, a centered origin having no side, and
// scales up from morphScale about the origin; a lifting one shows
// whole and scales down from LiftScale about its center.
func (m *Morph) motionAt(b render.Rect) (clip render.Rect, scale, fx, fy float64) {
	scale, fx, fy = morphScaleAt(m.visual, m.reveal, m.originX, m.originY)
	if m.visual == anim.VisualLift {
		return b, scale, fx, fy
	}
	return m.clipAt(b, m.reveal), scale, fx, fy
}

// morphScaleAt is the scale a morph growing from (originX, originY)
// draws its content at for reveal as visual says, and the point, as
// fractions of the content, it scales about.
func morphScaleAt(visual anim.Visual, reveal, originX, originY float64) (scale, fx, fy float64) {
	switch visual {
	case anim.VisualFade:
		return 1, originX, originY
	case anim.VisualLift:
		return LiftScale + float64((1-LiftScale)*reveal), 0.5, 0.5
	}
	return morphScale + float64((1-morphScale)*reveal), originX, originY
}

// MorphOutset is how far a Morph growing from (originX, originY) draws
// past content of size whose paint reaches ink outside it, at any
// reveal up to peak in any of visuals: the room the surface around the
// content reserves so no frame of the motion meets its edge.
func MorphOutset(size Size, ink render.Insets, originX, originY, peak float64, visuals ...anim.Visual) render.Insets {
	b := render.Rect{W: size.W, H: size.H}
	region := ink.Grow(b)
	reach := region
	for _, visual := range visuals {
		for i := range outsetSamples + 1 {
			s, fx, fy := morphScaleAt(visual, float64(peak*float64(i))/outsetSamples, originX, originY)
			about := render.Scale(s, s).About(float64(fx*float64(b.W)), float64(fy*float64(b.H)))
			reach = reach.Union(about.MapBounds(region))
		}
	}
	return overhang(b, reach)
}

// clipAt is the unrolled clip of the content rect b at reveal r: cut
// from the side opposite the origin, whole from morphClip of the size
// at 0 to all of it at rest.
func (m *Morph) clipAt(b render.Rect, r float64) render.Rect {
	f := math.Min(1, math.Max(0, morphClip+float64((1-morphClip)*r)))
	switch {
	case m.originY == 0:
		b.H = int(math.Ceil(float64(b.H) * f))
	case m.originY == 1:
		h := int(math.Ceil(float64(b.H) * f))
		b.Y, b.H = b.Y+b.H-h, h
	case m.originX == 0:
		b.W = int(math.Ceil(float64(b.W) * f))
	case m.originX == 1:
		w := int(math.Ceil(float64(b.W) * f))
		b.X, b.W = b.X+b.W-w, w
	}
	return b
}

// HitTest returns the child's pick, or the wrapper over its bounds.
func (m *Morph) HitTest(p Point) Widget {
	if hit := HitChild(m.child, p); hit != nil {
		return hit
	}
	return m.HitLeaf(m, p)
}

// Children exposes the child for the damage collector, focus
// traversal, and the accessibility walk.
func (m *Morph) Children() []Widget {
	if m.child == nil {
		return nil
	}
	return []Widget{m.child}
}

// AppendChildren appends the wrapped child, matching Children.
func (m *Morph) AppendChildren(buf []Widget) []Widget {
	if m.child != nil {
		return append(buf, m.child)
	}
	return buf
}
