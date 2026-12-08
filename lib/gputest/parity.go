package gputest

import "image/color"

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
