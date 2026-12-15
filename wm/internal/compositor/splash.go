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

func (c *Compositor) prepareSplash(read func() (splashframe.GreeterFrame, error)) {
	if read != nil {
		c.splash = sync.OnceValues(read)
	}
}

func (c *Compositor) greeterTexture(o *output.Output) (render.Texture, error) {
	if c.splash == nil {
		return nil, errNoHandover
	}
	if c.animations.Curve(anim.FadeIn) == anim.Instant {
		return nil, ErrFadeOff
	}
	f, err := c.splash()
	if err != nil {
		return nil, err
	}
	name := o.Backend().Name()
	p, ok := greeterPicture(f, name)
	switch {
	case !ok:
		return nil, fmt.Errorf("%s has no picture of %s", fromGreeter, name)
	case p.Size != o.PixelSize():
		return nil, fmt.Errorf("%s is %dx%d on %s, the output is %dx%d", fromGreeter, p.Size.X, p.Size.Y, name, o.PixelSize().X, o.PixelSize().Y)
	}
	tex, err := c.splashTexture(p.Picture)
	if err != nil {
		return nil, fmt.Errorf("%s on %s: %w", fromGreeter, name, err)
	}
	return tex, nil
}

func greeterPicture(f splashframe.GreeterFrame, name string) (splashframe.GreeterOutput, bool) {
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
