package onerender

import (
	"image"
	"image/color"
	"math"
)

// RGBA returns the colour as alpha-premultiplied 16-bit components, so that
// Color is a [color.Color] and converts through any color model. Components
// outside 0..1 are clamped; NaN counts as 0.
func (c Color) RGBA() (r, g, b, a uint32) {
	av := unit(c.A)
	return to16(unit(c.R) * av), to16(unit(c.G) * av), to16(unit(c.B) * av), to16(av)
}

// ColorFrom converts any [color.Color] to a Color with straight alpha. A
// colour with alpha 0 becomes transparent black.
func ColorFrom(c color.Color) Color {
	if c == nil {
		return Color{}
	}
	r, g, b, a := c.RGBA()
	if a == 0 {
		return Color{}
	}
	f := float32(a)
	return Color{R: float32(r) / f, G: float32(g) / f, B: float32(b) / f, A: f / 0xffff}
}

func unit(v float32) float32 {
	switch {
	case v != v || v <= 0:
		return 0
	case v >= 1:
		return 1
	}
	return v
}

func to16(v float32) uint32 { return uint32(math.Floor(float64(float64(v)*0xffff) + 0.5)) }

// Rectangle returns the bounds of everything damaged, rounded outward to
// whole device pixels at the device pixel ratio dpr, as the rectangle a
// rasterizer redraws: raster.DrawRegion(img, damage.Rectangle(dpr), list, opts).
// It is empty when nothing is damaged. A dpr that is not positive counts as 1.
func (d *DamageRegion) Rectangle(dpr float64) image.Rectangle {
	if !(dpr > 0) {
		dpr = 1
	}
	x0, y0, x1, y1 := d.Device(dpr)
	return image.Rect(x0, y0, x1, y1)
}
