package widget

import (
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
)

// Crossfade shows one child and dissolves a frame it kept (Keep) into
// what the child paints later (Fade): a child that changed all at once
// changes over the fade instead. The frame it fades from stays centred
// on the crossfade, so one that changes size with what it shows fades
// about its centre. Layout is a pass-through.
//
// It copies its pixels only when asked to keep a frame, once, on the
// paint after Keep; at rest it holds no layer.
type Crossfade struct {
	node
	last  arrangement
	child Widget
	// kept is the frame Keep asked for, from the frame fading out, each
	// with where it was taken and what it is valid under; progress is
	// how far the fade is, cancel stops it.
	kept, from frameShot
	progress   float64
	cancel     anim.Cancel
	// keeping is a Keep the next paint answers, painted whether the
	// crossfade painted since it last reset, waiting what runs once the
	// frame is kept, and ready the tick that runs it after the paint.
	keeping bool
	painted bool
	waiting []func()
	ready   anim.Timer
}

// frameShot is a layer holding a painted frame, the device rect it was
// taken from, and what that layer depends on besides the pixels.
type frameShot struct {
	layer *render.Layer
	at    render.Rect
	under shotStamp
}

// shotStamp is what a kept frame composites under: the recording it was
// taken in, the device scale, and the kept-layer generation, which a
// frame that failed bumps.
type shotStamp struct {
	list  *render.List
	scale render.DeviceScale
	kept  uint64
}

func shotStampOf(cv *render.Canvas) shotStamp {
	return shotStamp{list: cv.Recording(), scale: cv.DeviceScale(), kept: keptLayerGen.Load()}
}

// NewCrossfade wraps child, keeping and fading nothing until asked.
func NewCrossfade(child Widget) *Crossfade {
	f := &Crossfade{child: child}
	f.ready.Bind(f, f.runWaiting)
	return f
}

// Child returns the wrapped widget.
func (f *Crossfade) Child() Widget { return f.child }

// Keep asks the next paint to keep the frame it puts on screen, for the
// next Fade to start from: what the child shows now, unless it changes
// first, which WhenKept holds off. A crossfade that has not painted
// since it was made or reset keeps nothing.
func (f *Crossfade) Keep() {
	if !f.painted || f.keeping {
		return
	}
	f.keeping = true
	f.Invalidate()
}

// WhenKept runs fn once the frame Keep asked for is kept, on the loop
// after the paint that kept it, or at once with no Keep pending. A reset
// runs it at once too: whoever waits always hears back.
func (f *Crossfade) WhenKept(fn func()) {
	if !f.keeping {
		fn()
		return
	}
	f.waiting = append(f.waiting, fn)
}

// runWaiting runs what waited for the frame to be kept.
func (f *Crossfade) runWaiting() {
	waiting := f.waiting
	f.waiting = nil
	for _, fn := range waiting {
		fn()
	}
}

// Fade dissolves the frame kept into the child over d, from the next
// paint on: the frame stays on top, fading out, while the child paints
// under it as it changes. A fade under way gives way to the new one,
// whose kept frame showed it part done. Nothing fades without a kept
// frame, for a zero d, or on a clock whose motion does not fade.
func (f *Crossfade) Fade(d time.Duration) {
	if f.kept.layer == nil {
		return
	}
	if d <= 0 || !anim.MotionOf(f).Fades() {
		f.release(&f.kept)
		return
	}
	f.stop()
	f.from, f.kept = f.kept, frameShot{}
	f.progress = 0
	f.Invalidate()
	f.cancel = anim.Play(f, anim.Animate(d, func(t float64) {
		f.progress = t
		if t >= 1 {
			f.cancel = nil
			f.release(&f.from)
		}
		f.Invalidate()
	}))
}

// Reset lets go of the frames kept and ends any fade: what the child
// paints next shows at once, and keeps nothing until the crossfade has
// painted again. What waited for a frame to be kept runs.
func (f *Crossfade) Reset() {
	f.stop()
	f.release(&f.kept)
	f.keeping, f.painted = false, false
	f.ready.Stop()
	f.runWaiting()
}

// Fading reports a fade under way.
func (f *Crossfade) Fading() bool { return f.from.layer != nil }

// Measure reports the child's request.
func (f *Crossfade) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := f.measureHit(axis, forSize); ok {
		return sz
	}
	return f.measureStore(axis, forSize, measureChild(f, f.child, axis, forSize))
}

// Arrange passes the rect straight through to the child.
func (f *Crossfade) Arrange(r render.Rect) {
	if f.last.holds(f, r) {
		return
	}
	defer f.last.begin(&f.node, r).end()
	f.ArrangeRoot(r)
	setParents(f, f.child)
	arrangeChild(f.child, r)
}

// ArrangeRoot records the crossfade's own rect.
func (f *Crossfade) ArrangeRoot(r render.Rect) { f.node.Arrange(r) }

// Paint paints the child and the frame fading out over it, and keeps
// what that put on screen when Keep asked. A frame taken under another
// recording, scale or kept-layer generation no longer holds what it was
// taken of: its fade ends, and a kept one goes.
func (f *Crossfade) Paint(cv *render.Canvas) {
	PaintChild(cv, f.child)
	f.painted = true
	stamp := shotStampOf(cv)
	if f.from.layer != nil && f.from.under != stamp {
		f.stop()
	}
	if f.kept.layer != nil && f.kept.under != stamp {
		f.release(&f.kept)
	}
	if f.from.layer != nil {
		f.paintFrom(cv)
	}
	if !f.keeping {
		return
	}
	f.keeping = false
	if dev := cv.MapRect(f.bounds); !dev.Empty() {
		f.kept = frameShot{layer: cv.Snapshot(f.kept.layer, dev), at: dev, under: stamp}
	}
	if len(f.waiting) > 0 {
		f.ready.Restart(0)
	}
}

// paintFrom composites the frame fading out over the child, centred on
// the crossfade's device rect and clipped to it.
func (f *Crossfade) paintFrom(cv *render.Canvas) {
	dev := cv.MapRect(f.bounds)
	dx := (2*dev.X + dev.W - 2*f.from.at.X - f.from.at.W) / 2
	dy := (2*dev.Y + dev.H - 2*f.from.at.Y - f.from.at.H) / 2
	prev := cv.PushClipDevice(dev)
	cv.Composite(f.from.layer, f.from.at, render.Translate(float64(dx), float64(dy)), 1-f.progress)
	cv.PopClip(prev)
}

// stop ends the fade under way, the frame it faded from let go.
func (f *Crossfade) stop() {
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	f.release(&f.from)
}

// release lets s's layer go once no frame recorded until now draws it.
func (f *Crossfade) release(s *frameShot) {
	if l := s.layer; l != nil {
		render.Retire(l.Free)
	}
	*s = frameShot{}
}

// detach implements detacher: a crossfade leaving the tree lets its
// frames go, and its fade ends.
func (f *Crossfade) detach() { f.Reset() }

// HitTest returns the child's pick, or the crossfade over its bounds.
func (f *Crossfade) HitTest(p Point) Widget {
	if hit := HitChild(f.child, p); hit != nil {
		return hit
	}
	return f.HitLeaf(f, p)
}

// Children exposes the child for the damage collector, focus traversal,
// and the accessibility walk.
func (f *Crossfade) Children() []Widget {
	if f.child == nil {
		return nil
	}
	return []Widget{f.child}
}

// AppendChildren appends the wrapped child, matching Children.
func (f *Crossfade) AppendChildren(buf []Widget) []Widget {
	if f.child != nil {
		return append(buf, f.child)
	}
	return buf
}

// SetEnabled turns the crossfade's child on or off through the
// per-query enable walk, like Box.
func (f *Crossfade) SetEnabled(enabled bool) {
	if f.turnEnabled(enabled) {
		invalidateTree(f)
	}
}
