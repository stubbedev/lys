package gputest

import (
	"errors"
	"fmt"
	"image"
	"image/color"
)

// AxisSampleDiff is how far a channel of a frame the CPU draws may land
// from the GPU's when the frame composites a layer or a picture through
// a map that scales and moves without turning: the CPU blends such a
// sample in fixed point, within 1 per channel of the float32 bilinear
// sample the GPU takes for every map. Every other draw lands the same.
const AxisSampleDiff = 1

// Within reports whether each channel of a and b differs by at most tol.
func Within(a, b color.RGBA, tol int) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= tol && int(y)-int(x) <= tol }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

// Pixels is a frame as a parity check reads it: premultiplied colours
// by device pixel.
type Pixels interface {
	RGBAAt(x, y int) color.RGBA
}

// ARGB8888 is a frame of premultiplied ARGB8888 pixels, little-endian
// (B, G, R, A in memory), as the software renderers draw it.
type ARGB8888 struct {
	Pix    []byte
	Stride int
}

// RGBAAt is the pixel at (x, y).
func (f ARGB8888) RGBAAt(x, y int) color.RGBA {
	p := f.Pix[y*f.Stride+x*4:]
	return color.RGBA{R: p[2], G: p[1], B: p[0], A: p[3]}
}

// Blends counts, per device pixel, the source-over blends that made a
// frame (render.Blends for a render.List).
type Blends interface {
	At(x, y int) int
}

// Bound is how far each channel of a GPU's pixel may land from the
// CPU's: Base everywhere, for a difference of the whole frame such as
// AxisSampleDiff, and one more for each blend Blends counts at the
// pixel, since a GPU's fixed-function blender rounds each over-blend
// within one level of the CPU's.
type Bound struct {
	Base   int
	Blends Blends
}

func (b Bound) at(x, y int) int { return b.Base + b.Blends.At(x, y) }

// ErrBeyondBound is the error Compare's failure wraps.
var ErrBeyondBound = errors.New("pixels beyond their bound")

// Compare checks every pixel of size of the GPU's frame gpu against the
// CPU's cpu within bound, and fails naming how many lie beyond it and
// the first of them.
func Compare(gpu, cpu Pixels, size image.Point, bound Bound) error {
	bad := 0
	var first string
	for y := range size.Y {
		for x := range size.X {
			g, c, tol := gpu.RGBAAt(x, y), cpu.RGBAAt(x, y), bound.at(x, y)
			if Within(g, c, tol) {
				continue
			}
			if bad == 0 {
				first = fmt.Sprintf("(%d, %d): gpu %v cpu %v, bound %d", x, y, g, c, tol)
			}
			bad++
		}
	}
	if bad > 0 {
		return fmt.Errorf("%w: %d of %d, first %s", ErrBeyondBound, bad, size.X*size.Y, first)
	}
	return nil
}
