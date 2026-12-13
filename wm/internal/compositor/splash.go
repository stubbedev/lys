package compositor

import (
	"fmt"
	"image"
	"sync"

	"github.com/stubbedev/lys/desktop/splashframe"
	gtext "github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
)

func (c *Compositor) prepareSplash(read func() *splashframe.GreeterFrame) {
	if read != nil {
		c.splash = sync.OnceValue(read)
	}
}

func (c *Compositor) greeterTexture(o *output.Output) render.Texture {
	if c.splash == nil || c.animations.Curve(anim.FadeIn) == anim.Instant {
		return nil
	}
	f := c.splash()
	if f == nil {
		return nil
	}
	name := o.Backend().Name()
	p, ok := greeterPicture(f, name)
	switch {
	case !ok:
		c.missedSplash(name + " (the greeter drew nothing on it)")
		return nil
	case p.Size != o.PixelSize():
		c.missedSplash(fmt.Sprintf("%s (the greeter drew %dx%d there, the output is %dx%d)", name, p.Size.X, p.Size.Y, o.PixelSize().X, o.PixelSize().Y))
		return nil
	}
	tex, err := c.splashTexture(p.Picture)
	if err != nil {
		c.missedSplash(fmt.Sprintf("%s (%v)", name, err))
		return nil
	}
	return tex
}

func (c *Compositor) missedSplash(why string) {
	if c.splashSaid {
		return
	}
	c.splashSaid = true
	c.report(fmt.Errorf("compositor: the greeter's frame in %s does not cover %s, which shows its desktop at once", splashframe.GreeterFramePath, why))
}

func greeterPicture(f *splashframe.GreeterFrame, name string) (splashframe.GreeterOutput, bool) {
	for _, o := range f.Outputs {
		if o.Name == name {
			return o, true
		}
	}
	return splashframe.GreeterOutput{}, false
}

func (c *Compositor) splashTexture(picture image.Image) (render.Texture, error) {
	b := picture.Bounds()
	size := b.Size()
	pix := make([]byte, size.X*size.Y*4)
	cv := gtext.NewScaled(pix, size.X*4, size.X, size.Y, gtext.DeviceScale{Num: 1, Denom: 1})
	cv.DrawImageDevice(picture, -b.Min.X, -b.Min.Y)
	tex, err := c.renderer.NewTexture(render.XRGB8888, size, size.X*4, pix)
	if err != nil {
		return nil, fmt.Errorf("upload the picture: %w", err)
	}
	return tex, nil
}
