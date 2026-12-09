package compositor

import (
	"errors"
	"fmt"
	"image"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	gtext "github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
)

// splashFade is the greeter's frame on one output: the picture the first
// frames draw as their base, and the dissolve that brings the desktop in
// over it.
type splashFade struct {
	tex   render.Texture
	curve anim.Curve
	alpha anim.Tween[float64]
	// begun is set by the first frame drawn over the picture: the
	// dissolve runs from that frame, so the first one shows it whole.
	begun bool
}

// prepareSplash keeps the greeter's frame for the outputs this session
// brings up, so that each one's first frame is the greeter's own and the
// desktop dissolves in over it. A session with animations off shows its
// desktop at once: lys-wm says so once.
func (c *Compositor) prepareSplash(f *splashframe.GreeterFrame) {
	if f == nil {
		return
	}
	curve := c.animations.Curve(anim.FadeIn)
	if curve == anim.Instant {
		c.report(fmt.Errorf("compositor: animations are off, so the session shows its desktop at once instead of dissolving in over the greeter's frame in %s", splashframe.GreeterFramePath))
		return
	}
	c.splash, c.splashCurve = f, curve
}

// splashOn turns the greeter's frame into the picture o's first frames
// draw as their base. An output the greeter did not draw on, or drew at
// another size, shows its desktop at once, and lys-wm says so once.
func (c *Compositor) splashOn(o *output.Output) {
	f := c.splash
	if f == nil {
		return
	}
	name := o.Backend().Name()
	p, ok := greeterPicture(f, name)
	switch {
	case !ok:
		c.missedSplash(fmt.Sprintf("%s (the greeter drew nothing on it)", name))
		return
	case p.Size != o.PixelSize():
		c.missedSplash(fmt.Sprintf("%s (the greeter drew %dx%d there, the output is %dx%d)", name, p.Size.X, p.Size.Y, o.PixelSize().X, o.PixelSize().Y))
		return
	}
	tex, err := c.splashTexture(p.Picture)
	if err != nil {
		c.missedSplash(fmt.Sprintf("%s (%v)", name, err))
		return
	}
	c.splashFades[o] = &splashFade{tex: tex, curve: c.splashCurve, alpha: anim.NewTween(1.0, anim.Lerp)}
}

// missedSplash says once that an output does not dissolve in over the
// greeter's frame, whatever the reason for it.
func (c *Compositor) missedSplash(why string) {
	if c.splashSaid {
		return
	}
	c.splashSaid = true
	c.report(fmt.Errorf("compositor: the greeter's frame in %s does not cover %s, which shows its desktop at once", splashframe.GreeterFramePath, why))
}

// greeterPicture is the picture the greeter drew on the output name.
func greeterPicture(f *splashframe.GreeterFrame, name string) (splashframe.GreeterOutput, bool) {
	for _, o := range f.Outputs {
		if o.Name == name {
			return o, true
		}
	}
	return splashframe.GreeterOutput{}, false
}

// splashTexture is picture uploaded as an opaque texture, one pixel to
// one device pixel.
func (c *Compositor) splashTexture(picture image.Image) (render.Texture, error) {
	b := picture.Bounds()
	size := b.Size()
	pix := make([]byte, size.X*size.Y*4)
	cv := gtext.NewScaled(pix, size.X*4, size.X, size.Y, 1, 1)
	cv.DrawImageDevice(picture, -b.Min.X, -b.Min.Y)
	tex, err := c.renderer.NewTexture(render.XRGB8888, size, size.X*4, pix)
	if err != nil {
		return nil, fmt.Errorf("upload the picture: %w", err)
	}
	return tex, nil
}

// drawSplash draws the greeter's frame over the desktop on o and fades it
// out over the configured dissolve, so that the desktop comes in over the
// frame the greeter left rather than cutting to it.
func (c *Compositor) drawSplash(pass *frame, o *output.Output, bounds image.Rectangle) {
	f := c.splashFades[o]
	if f == nil {
		return
	}
	if !f.begun {
		f.begun = true
		f.alpha.Jump(1)
		f.alpha.Set(0, c.frameTime, f.curve)
	}
	alpha := min(max(f.alpha.At(c.frameTime), 0), 1)
	if alpha <= 0 {
		return
	}
	src := render.FRect{W: float64(bounds.Dx()), H: float64(bounds.Dy())}.Source()
	pass.DrawTexture(f.tex, src, bounds, render.Normal, float32(alpha))
}

// splashFading reports whether o is still dissolving the desktop in over
// the greeter's frame, so that its frames keep coming.
func (c *Compositor) splashFading(o *output.Output, now time.Duration) bool {
	f := c.splashFades[o]
	return f != nil && !f.alpha.Done(now)
}

// settleSplashFade releases the greeter's frame on o once it has given way
// to the desktop whole.
func (c *Compositor) settleSplashFade(o *output.Output, now time.Duration) error {
	f := c.splashFades[o]
	if f == nil || !f.alpha.Done(now) {
		return nil
	}
	return c.dropSplashFade(o)
}

func (c *Compositor) dropSplashFade(o *output.Output) error {
	f := c.splashFades[o]
	if f == nil {
		return nil
	}
	delete(c.splashFades, o)
	if len(c.splashFades) == 0 {
		c.splash = nil
	}
	if err := f.tex.Destroy(); err != nil {
		return fmt.Errorf("compositor: release the greeter's frame on %s: %w", o.Backend().Name(), err)
	}
	return nil
}

func (c *Compositor) dropSplashFades() error {
	var errs []error
	for o := range c.splashFades {
		errs = append(errs, c.dropSplashFade(o))
	}
	return errors.Join(errs...)
}
