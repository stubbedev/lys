package compositor

import (
	"errors"
	"image"

	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
)

// downscaler draws a picture smaller than it is without aliasing: once
// at its full size, then halved step by step down to the target. It
// keeps the steps for the next picture of the same size.
type downscaler struct {
	steps  []render.TextureTarget
	region [1]image.Rectangle
}

func stepDown(at, size image.Point) (image.Point, bool) {
	half := at.Div(2)
	switch {
	case half.X >= size.X && half.Y >= size.Y:
		return half, true
	case at.X > 2*size.X:
		return image.Pt(half.X, at.Y), true
	case at.Y > 2*size.Y:
		return image.Pt(at.X, half.Y), true
	}
	return at, false
}

func (d *downscaler) fits(full, size image.Point) bool {
	at, more := full, size.X < full.X || size.Y < full.Y
	for _, t := range d.steps {
		if !more || t.Size() != at {
			return false
		}
		at, more = stepDown(at, size)
	}
	return !more
}

func (d *downscaler) fit(c *Compositor, o *output.Output, full, size image.Point) error {
	if d.fits(full, size) {
		return nil
	}
	if err := d.drop(); err != nil {
		return err
	}
	for at, more := full, size.X < full.X || size.Y < full.Y; more; at, more = stepDown(at, size) {
		t, err := c.newSceneTarget(o, at)
		if err != nil {
			return errors.Join(err, d.drop())
		}
		d.steps = append(d.steps, t)
	}
	return nil
}

func (d *downscaler) drop() error {
	var errs []error
	for _, t := range d.steps {
		errs = append(errs, t.Destroy())
	}
	d.steps = nil
	return errors.Join(errs...)
}

func (d *downscaler) whole(t render.TextureTarget) render.Region {
	d.region[0] = image.Rectangle{Max: t.Size()}
	return d.region[:]
}

// draw shows the picture f holds within bounds, over background, in all
// of target.
func (d *downscaler) draw(c *Compositor, o *output.Output, target render.TextureTarget, f *frame, bounds image.Rectangle, background render.Color) error {
	if err := d.fit(c, o, bounds.Size(), target.Size()); err != nil {
		return err
	}
	first := target
	if len(d.steps) > 0 {
		first = d.steps[0]
	}
	f.remap(0, bounds, image.Rectangle{Max: first.Size()})
	pass, err := c.renderer.Begin(first, d.whole(first))
	if err != nil {
		return err
	}
	pass.Clear(background)
	f.replayFrom(pass, image.Point{}, c.sceneOut(o))
	if err := pass.End(); err != nil {
		return err
	}
	for i, from := range d.steps {
		to := target
		if i+1 < len(d.steps) {
			to = d.steps[i+1]
		}
		region := d.whole(to)
		step, err := c.renderer.Begin(to, region)
		if err != nil {
			return err
		}
		step.Clear(render.Color(0))
		c.kawase(step, from.Texture(), region[0], region, 1, render.KawaseDown)
		if err := step.End(); err != nil {
			return err
		}
	}
	return nil
}
