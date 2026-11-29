package dsptest

// Range is postfilter.h's rng_range: a number in [lo, hi].
func (r *Rng) Range(lo, hi int) int {
	return lo + r.Intn(hi-lo+1)
}

var amps = [13]int{0, 1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 64, 255}

// Amp is postfilter.h's rng_amp: a noise amplitude for bitDepth, from none
// to the whole range.
func (r *Rng) Amp(bitDepth int) int {
	a := amps[r.Intn(13)]
	if a == 255 {
		return 1<<bitDepth - 1
	}
	return a << (bitDepth - 8)
}

// Clip is postfilter.h's clipi.
func Clip(v, lo, hi int) int {
	return min(max(v, lo), hi)
}
