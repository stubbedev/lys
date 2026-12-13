package compositor

import (
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/wm"
)

type focusLook struct {
	opacity anim.Tween[float64]
	dim     anim.Tween[float64]
	shadow  anim.Tween[[4]uint8]
}

func newFocusLook() focusLook {
	return focusLook{opacity: anim.NewTween(1.0, anim.Lerp), dim: anim.NewTween(0.0, anim.Lerp), shadow: anim.NewTween([4]uint8{}, anim.LerpColor)}
}

func colorWords(c render.Straight) [4]uint8 {
	return [4]uint8{c.R, c.G, c.B, c.A}
}

func (c *Compositor) dimTarget(w *window) float64 {
	if !c.dimsInactive(w) || w == c.active {
		return 0
	}
	return float64(c.decor.Dim.Strength)
}

func (c *Compositor) shadowTarget(w *window) [4]uint8 {
	if w == c.active {
		return colorWords(c.decor.Shadow.Active)
	}
	return colorWords(c.decor.Shadow.Inactive)
}

func easeTo[V comparable](t *anim.Tween[V], to V, now time.Duration, curve anim.Curve) bool {
	if t.Target() == to {
		return false
	}
	t.Set(to, now, curve)
	return true
}

func (c *Compositor) refreshLooks(now time.Duration, changed []reshapedTree) []reshapedTree {
	for _, w := range c.windows {
		if !w.looked {
			c.firstLook(w, now)
			changed = c.windowTrees(w, now, changed)
			continue
		}
		opacity := easeTo(&w.look.opacity, float64(c.opacity(w)), now, c.animations.Curve(anim.FadeSwitch))
		dim := easeTo(&w.look.dim, c.dimTarget(w), now, c.animations.Curve(anim.FadeDim))
		shadow := easeTo(&w.look.shadow, c.shadowTarget(w), now, c.animations.Curve(anim.FadeShadow))
		if c.refreshBorder(w, now) || opacity || dim || shadow {
			changed = c.windowTrees(w, now, changed)
		}
	}
	return changed
}

func (c *Compositor) firstLook(w *window, now time.Duration) {
	w.looked = true
	w.look.opacity.Jump(float64(c.opacity(w)))
	w.look.dim.Jump(c.dimTarget(w))
	w.look.shadow.Jump(c.shadowTarget(w))
	_, w.border = c.borderColours(w)
	w.borderAngle = anim.NewTween(1.0, anim.Lerp)
	c.refreshBorder(w, now)
}

func (w *window) looking(now time.Duration) bool {
	return !w.look.opacity.Done(now) || !w.look.dim.Done(now) || !w.look.shadow.Done(now)
}

func (c *Compositor) shownOpacity(w *window) float32 {
	return float32(w.look.opacity.At(c.frameTime))
}

func (c *Compositor) shownDim(w *window) render.Color {
	return render.Straight{A: uint8(float64(min(max(w.look.dim.At(c.frameTime), 0), 1)*0xff) + 0.5)}.Premultiply()
}

func (c *Compositor) shownShadow(w *window) render.Straight {
	v := w.look.shadow.At(c.frameTime)
	return render.Straight{R: v[0], G: v[1], B: v[2], A: v[3]}
}

func (c *Compositor) borderTarget(w *window) render.Border {
	active, inactive := c.borderColours(w)
	if w == c.active {
		return active
	}
	return inactive
}

func (c *Compositor) refreshBorder(w *window, now time.Duration) bool {
	to := c.borderTarget(w)
	if to == w.border {
		return false
	}
	w.border = to
	if to.Gradient() {
		w.borderAngle = anim.NewTween(0.0, anim.Lerp)
		w.borderAngle.Set(1, now, c.animations.Curve(anim.BorderAngle))
	}
	return true
}

func (c *Compositor) loopingBorders() bool {
	curve := c.animations.Curve(anim.BorderAngle)
	return curve != anim.Instant && c.animations.Style(anim.BorderAngle).Kind == anim.Loop && curve.Duration() > 0
}

func (c *Compositor) borderTurn(w *window) float64 {
	if !c.loopingBorders() {
		return 360 * w.borderAngle.At(c.frameTime)
	}
	period := c.animations.Curve(anim.BorderAngle).Duration()
	return 360 * float64(c.frameTime%period) / float64(period)
}

func (c *Compositor) borderMoving(w *window, now time.Duration) bool {
	return !w.borderAngle.Done(now) || (c.loopingBorders() && w.border.Gradient() && w.layer != wm.LayerFullscreen)
}
