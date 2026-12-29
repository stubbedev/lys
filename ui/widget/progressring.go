package widget

import (
	"math"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

const (
	// progressRingSize is the ring's diameter when min-width and
	// min-height leave it unset, at scale 1.
	progressRingSize = 32
	// progressRingStroke is the stroke when the trough's min-height
	// leaves it unset, at scale 1.
	progressRingStroke = 4
	// progressRingPeriod is the time per turn of a spinning ring, whose
	// arc is progressRingArc of it.
	progressRingPeriod = 1200 * time.Millisecond
	progressRingArc    = 0.28
)

// ProgressRing is a circular determinate progress: the fraction sweeps
// clockwise from twelve o'clock over a full-circle track, with an
// optional child centered inside, a percentage or an icon. Its node
// tree is ProgressBar's, `progressring > trough > progress`: the ring's
// min-width and min-height set the diameter, the trough's min-height
// the stroke, and the trough's and progress's background colors the
// track and the fill, the fill the accent (or the accent-color) and the
// track the fill at a fifth of its opacity unless set. The success,
// warning and error classes recolor it. A new value eases in over the
// theme's medium motion. For work of unknown length the ring spins: an
// arc of one length goes round the track, as long as the ring is on
// screen.
type ProgressRing struct {
	node
	value, shown float64
	cancel       anim.Cancel
	// turn is how far round the spinning arc is, in [0, 1).
	turn   float64
	spin   loop
	trough meterTrough
	child  Widget
}

// NewProgressRing returns a ring at value clamped to [0, 1].
func NewProgressRing(value float64) *ProgressRing {
	r := &ProgressRing{value: math01(value), shown: math01(value)}
	r.SetElement("progressring")
	r.trough.SetElement("trough")
	r.trough.fill.SetElement("progress")
	setParents(r, &r.trough)
	setParents(&r.trough, &r.trough.fill)
	r.spin = loop{period: progressRingPeriod, owner: r, step: func(t float64) {
		r.turn = t
		r.InvalidateRect(r.trough.bounds)
	}}
	return r
}

// appendStyleKids is the trough and the centered widget (styleKids).
func (r *ProgressRing) appendStyleKids(buf []Widget) []Widget {
	return appendNonNil(append(buf, &r.trough), r.child)
}

// Value returns the fraction in [0, 1].
func (r *ProgressRing) Value() float64 { return r.value }

// SetValue clamps v to [0, 1] and eases the sweep to it.
func (r *ProgressRing) SetValue(v float64) {
	v = math01(v)
	if v == r.value {
		return
	}
	r.value = v
	if r.cancel != nil {
		r.cancel()
	}
	from := r.shown
	_, medium, _ := Current().MotionDurations()
	if !ThemedMotion(r).Travels() {
		medium = 0
	}
	r.cancel = anim.Start(r, medium, func(t float64) {
		r.shown = from + float64((v-from)*t)
		r.InvalidateRect(r.trough.bounds)
	})
}

// SetValueNow shows v at once, clamped to [0, 1], ending any ease
// under way: a first reading, which no earlier one eases from.
func (r *ProgressRing) SetValueNow(v float64) {
	v = math01(v)
	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}
	if v == r.value && v == r.shown {
		return
	}
	r.value, r.shown = v, v
	r.InvalidateRect(r.trough.bounds)
}

// Spinning reports whether an arc goes round instead of a value.
func (r *ProgressRing) Spinning() bool { return r.spin.on }

// SetSpinning has an arc go round the ring, or its value show.
func (r *ProgressRing) SetSpinning(on bool) {
	if on == r.spin.on {
		return
	}
	r.spin.set(on)
	r.InvalidateRect(r.trough.bounds)
}

func (r *ProgressRing) resumeSeen() { r.spin.sync() }

// sweep is where the fill begins, in turns from twelve o'clock, and how
// much of the turn it takes.
func (r *ProgressRing) sweep() (from, length float64) {
	if r.spin.on {
		return r.turn, progressRingArc
	}
	return 0, r.shown
}

// SetChild centers w inside the ring; nil removes it.
func (r *ProgressRing) SetChild(w Widget) {
	if r.child == w {
		return
	}
	if r.child != nil {
		notifyRemoved(r.child)
		clearParents(r.child)
	}
	r.child = w
	r.InvalidateLayout()
}

// Child returns the centered widget, nil when none.
func (r *ProgressRing) Child() Widget { return r.child }

// Children returns the centered widget.
func (r *ProgressRing) Children() []Widget { return r.AppendChildren(nil) }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (r *ProgressRing) AppendChildren(buf []Widget) []Widget { return appendNonNil(buf, r.child) }

// diameter is the ring's side: the larger of min-width and min-height,
// progressRingSize when neither is set.
func (r *ProgressRing) diameter() int {
	v := r.style(r)
	if !v.Has(style.PropMinWidth) && !v.Has(style.PropMinHeight) {
		return atScale(progressRingSize)
	}
	return max(picki(v, style.PropMinWidth, 0), picki(v, style.PropMinHeight, 0))
}

// Measure wants the diameter square inside the ring's CSS box.
func (r *ProgressRing) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := r.measureHit(axis, forSize); ok {
		return sz
	}
	d := r.diameter()
	v := r.style(r)
	return r.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		return FixedSizes(d)
	}))
}

// Arrange centers the ring's square in the content box and the child
// at its natural size in the square.
func (r *ProgressRing) Arrange(rect render.Rect) {
	border, inner := boxRects(boxOf(r.style(r), render.Insets{}), rect)
	r.node.Arrange(border)
	side := min(inner.W, inner.H)
	sq := alignRect(inner, Size{W: side, H: side}, AlignCenter, AlignCenter)
	ArrangeOwn(&r.trough, sq)
	ArrangeOwn(&r.trough.fill, sq)
	r.spin.sync()
	if r.child == nil {
		return
	}
	setParents(r, r.child)
	arrangeChild(r.child, alignRect(sq, childWithin(r, r.child, Size{W: sq.W, H: sq.H}), AlignCenter, AlignCenter))
}

// Paint strokes the track and the sweep, then the child.
func (r *ProgressRing) Paint(cv *render.Canvas) {
	sq := r.trough.bounds
	tv := r.trough.style(&r.trough)
	fv := r.trough.fill.style(&r.trough.fill)
	stroke := float64(picki(tv, style.PropMinHeight, atScale(progressRingStroke)))
	radius := float64(float64(sq.W)/2) - float64(stroke/2)
	if radius > 0 {
		fill := pickc(0, fv, style.PropBackgroundColor, accentOf(r.style(r), Current().Accent))
		track := pickc(0, tv, style.PropBackgroundColor, progressTrack(fill))
		cx, cy := float64(sq.X)+float64(float64(sq.W)/2), float64(sq.Y)+float64(float64(sq.H)/2)
		cv.Arc(cx, cy, radius, stroke, 0, 2*math.Pi, track)
		from, length := r.sweep()
		cv.Arc(cx, cy, radius, stroke, float64(2*math.Pi*(from-0.25)), float64(2*math.Pi*length), fill)
	}
	if r.child != nil && ownVisible(r.child) {
		PaintChild(cv, r.child)
	}
}

// Role implements Roleer.
func (r *ProgressRing) Role() Role { return RoleProgressBar }

// HitTest returns the child under p, else the ring inside its bounds.
func (r *ProgressRing) HitTest(p Point) Widget {
	if r.child != nil && ownVisible(r.child) {
		if hit := HitChild(r.child, p); hit != nil {
			return hit
		}
	}
	return r.HitLeaf(r, p)
}
