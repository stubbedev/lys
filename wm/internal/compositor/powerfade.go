package compositor

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
)

const powerCover = render.Color(0xff000000)

type powerFade struct {
	cover anim.Tween[float64]
	curve anim.Curve
	begun bool
	off   *loop.Timer
}

func (f *powerFade) dimming() bool {
	return f.off != nil
}

func (c *Compositor) fadeToOff(o *output.Output, curve anim.Curve) error {
	f := c.powerFades[o]
	if f == nil {
		f = &powerFade{cover: anim.NewTween(0.0, anim.Lerp)}
		c.powerFades[o] = f
	}
	t, err := c.loop.AddTimer(func() error { return c.fadedToOff(o) })
	if err != nil {
		return fmt.Errorf("compositor: time the fade of %s to black before it powers off: %w", o.Backend().Name(), err)
	}
	if err := t.Arm(curve.Duration()); err != nil {
		return errors.Join(fmt.Errorf("compositor: time the fade of %s to black before it powers off: %w", o.Backend().Name(), err), t.Remove())
	}
	f.off, f.begun = t, true
	f.cover.Set(1, c.clock(), curve)
	return c.schedule(o)
}

func (c *Compositor) fadedToOff(o *output.Output) error {
	f := c.powerFades[o]
	if f == nil || !f.dimming() {
		return nil
	}
	if err := c.dropPowerFade(o); err != nil {
		return err
	}
	if !o.Backend().State().Enabled() {
		return nil
	}
	return c.commitPower(o, false)
}

func (c *Compositor) fadeBackOn(o *output.Output, f *powerFade) error {
	err := f.off.Remove()
	f.off = nil
	f.cover.Set(0, c.clock(), c.animations.Curve(anim.FadeIn))
	return errors.Join(err, c.schedule(o))
}

func (c *Compositor) fadeInFromOff(o *output.Output) {
	curve := c.animations.Curve(anim.FadeIn)
	if curve == anim.Instant {
		return
	}
	c.powerFades[o] = &powerFade{cover: anim.NewTween(1.0, anim.Lerp), curve: curve}
}

func (c *Compositor) drawPowerFade(pass *frame, o *output.Output, bounds image.Rectangle) {
	f := c.powerFades[o]
	if f == nil {
		return
	}
	if !f.begun {
		f.begun = true
		f.cover.Set(0, c.frameTime, f.curve)
	}
	a := fadeStep(f.cover.At(c.frameTime))
	if a <= 0 {
		return
	}
	pass.FillRect(bounds, scaleColor(powerCover, a))
}

func (c *Compositor) powerFading(o *output.Output, now time.Duration) bool {
	f := c.powerFades[o]
	return f != nil && (!f.begun || !f.cover.Done(now))
}

func (c *Compositor) settlePowerFade(o *output.Output, now time.Duration) {
	f := c.powerFades[o]
	if f == nil || f.dimming() || !f.begun || !f.cover.Done(now) {
		return
	}
	delete(c.powerFades, o)
}

func (c *Compositor) dropPowerFade(o *output.Output) error {
	f := c.powerFades[o]
	if f == nil {
		return nil
	}
	delete(c.powerFades, o)
	if f.off == nil {
		return nil
	}
	if err := f.off.Remove(); err != nil {
		return fmt.Errorf("compositor: stop the fade of %s to black: %w", o.Backend().Name(), err)
	}
	return nil
}
