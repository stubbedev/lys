package render

import (
	"math"

	"github.com/stubbedev/lys/lib/unorm"
)

// Color is a premultiplied ARGB8888 pixel value, laid out as 0xAARRGGBB.
// Premultiplied is the native format of both the wl_shm buffers and Go's
// image.RGBA, so colors pass through blending without conversion.
type Color uint32

// RGB builds an opaque color from non-premultiplied components.
func RGB(r, g, b uint8) Color {
	return RGBA(r, g, b, 255)
}

// RGBA builds a color from non-premultiplied components and premultiplies
// them through [Straight.Premultiply].
func RGBA(r, g, b, a uint8) Color {
	return Straight{R: r, G: g, B: b, A: a}.Premultiply()
}

// Straight is a color in straight alpha, as configuration and CSS write
// it; [Straight.Premultiply] is the only way from it to a [Color].
type Straight struct {
	R, G, B, A uint8
}

func straightOf(c [4]byte) Straight {
	return Straight{R: c[0], G: c[1], B: c[2], A: c[3]}
}

// Premultiply scales each channel by alpha through [unorm.Mul].
func (s Straight) Premultiply() Color {
	return Color(uint32(s.A)<<24 | uint32(unorm.Mul(s.R, s.A))<<16 | uint32(unorm.Mul(s.G, s.A))<<8 | uint32(unorm.Mul(s.B, s.A)))
}

// Scale is the color with every channel multiplied by k through
// [unorm.Mul], four lanes at once: an alpha or a coverage applied to a
// premultiplied color, which stays premultiplied.
func (c Color) Scale(k uint8) Color { return gather(scaleLanes(c.spread(), k)) }

// scaleLanes is Scale of a color spread into lanes, kept spread.
func scaleLanes(l uint64, k uint8) uint64 { return div255Lanes(l*uint64(k) + lanesHalf) }

// Unit returns the channels in R, G, B, A order, each over 255.
func (c Color) Unit() [4]float32 {
	return [4]float32{float32(c.R()) / 255, float32(c.G()) / 255, float32(c.B()) / 255, float32(c.A()) / 255}
}

// A returns the alpha channel.
func (c Color) A() uint8 { return uint8(c >> 24) }

// R returns the premultiplied red channel.
func (c Color) R() uint8 { return uint8(c >> 16 & 0xff) }

// G returns the premultiplied green channel.
func (c Color) G() uint8 { return uint8(c >> 8 & 0xff) }

// B returns the premultiplied blue channel.
func (c Color) B() uint8 { return uint8(c & 0xff) }

// ColorFromBytes decodes a premultiplied color from the wl_shm byte
// order: little-endian ARGB8888, that is bytes B, G, R, A.
func ColorFromBytes(b []byte) Color {
	return Color(uint32(b[3])<<24 | uint32(b[2])<<16 | uint32(b[1])<<8 | uint32(b[0]))
}

// Straight returns the color as non-premultiplied bytes in R, G, B, A
// order, as PNG and most image code expect.
func (c Color) Straight() [4]byte {
	a := uint32(c.A())
	if a == 0 {
		return [4]byte{}
	}
	unpremul := func(p uint8) uint8 {
		return uint8(min((uint32(p)*255+a/2)/a, 255))
	}
	return [4]byte{unpremul(c.R()), unpremul(c.G()), unpremul(c.B()), c.A()}
}

// over returns the source-over composition of src onto dst. Both colors
// are premultiplied; the result is exact integer math with rounding.
func (src Color) over(dst Color) Color {
	sa := uint32(src.A())
	keep := 255 - sa
	da := (uint32(dst.A())*keep + 127) / 255
	dr := (uint32(dst.R())*keep + 127) / 255
	dg := (uint32(dst.G())*keep + 127) / 255
	db := (uint32(dst.B())*keep + 127) / 255
	return Color((sa+da)<<24 |
		(uint32(src.R())+dr)<<16 |
		(uint32(src.G())+dg)<<8 |
		(uint32(src.B()) + db))
}

const (
	lanes     = 0x00ff_00ff_00ff_00ff
	lanesOne  = 0x0001_0001_0001_0001
	lanesHalf = 0x0080_0080_0080_0080
)

func (c Color) spread() uint64 { return (uint64(c) | uint64(c)<<24) & lanes }

func gather(l uint64) Color { return Color(uint32((l | l>>24) & math.MaxUint32)) }

// Over is the source-over composition of src onto dst, both
// premultiplied, each channel clamped: what every canvas blend writes.
func (src Color) Over(dst Color) Color { return overLanes(src.spread(), dst) }

// overLanes is Over of a source color spread into lanes.
func overLanes(src uint64, dst Color) Color {
	l := div255Lanes(dst.spread()*(255-src>>48)+lanesHalf) + src
	return gather((l | l>>8&lanesOne*0xff) & lanes)
}

// lerp32 is the color f of the way from a to b, each channel
// a + (b-a)*f in float32, rounded half up.
func lerp32(a, b Color, f float32) Color {
	return Color(lerpChannel(a.A(), b.A(), f)<<24 | lerpChannel(a.R(), b.R(), f)<<16 | lerpChannel(a.G(), b.G(), f)<<8 | lerpChannel(a.B(), b.B(), f))
}

func lerpChannel(x, y uint8, f float32) uint32 {
	return uint32(float32(x) + float32((float32(y)-float32(x))*f) + 0.5)
}
