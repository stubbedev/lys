// Package mc is dav1d 1.5.3's motion compensation DSP (src/mc_tmpl.c and
// src/mc.h): sub-pixel interpolation into a picture (put) or into the 16-bit
// intermediate of a compound prediction (prep), at the reference's scale or
// scaled, the compound combiners, the OBMC and inter-intra blends, warped
// motion, edge emulation and the superres upscaler.
//
// Pointers dav1d indexes before the block (the source of the filters, which
// reach three rows and columns back) are a slice and the offset of the
// block's top-left sample in it; every other pointer is a slice starting at
// the block. Strides are in samples.
package mc

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// MCFn is dav1d's mc_fn: it predicts the w×h block at sub-pixel position
// (mx, my), in 1/16 pixels, of src into dst. w is even, as the width of
// every AV1 block and of its chroma is.
type MCFn[P levels.Pixel] func(dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, bitdepthMax int)

// MCScaledFn is dav1d's mc_scaled_fn: MCFn against a scaled reference, whose
// position (mx, my) and steps (dx, dy) per output sample are in 1/1024
// pixels.
type MCScaledFn[P levels.Pixel] func(dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, bitdepthMax int)

// MCTFn is dav1d's mct_fn: MCFn into the w×h intermediate tmp, rows packed.
type MCTFn[P levels.Pixel] func(tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, bitdepthMax int)

// MCTScaledFn is dav1d's mct_scaled_fn: MCScaledFn into an intermediate.
type MCTScaledFn[P levels.Pixel] func(tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, bitdepthMax int)

// Warp8x8Fn is dav1d's warp8x8_fn: the 8×8 block of an affine warp with
// shears abcd (alpha, beta, gamma, delta) from position (mx, my).
type Warp8x8Fn[P levels.Pixel] func(dst []P, dstStride int, src []P, srcOff, srcStride int, abcd [4]int16, mx, my, bitdepthMax int)

// Warp8x8tFn is dav1d's warp8x8t_fn: Warp8x8Fn into an intermediate.
type Warp8x8tFn[P levels.Pixel] func(tmp []int16, tmpStride int, src []P, srcOff, srcStride int, abcd [4]int16, mx, my, bitdepthMax int)

// AvgFn is dav1d's avg_fn: the average of two intermediates.
type AvgFn[P levels.Pixel] func(dst []P, dstStride int, tmp1, tmp2 []int16, w, h, bitdepthMax int)

// WAvgFn is dav1d's w_avg_fn: tmp1 weighted weight/16, tmp2 the rest.
type WAvgFn[P levels.Pixel] func(dst []P, dstStride int, tmp1, tmp2 []int16, w, h, weight, bitdepthMax int)

// MaskFn is dav1d's mask_fn: tmp1 weighted mask/64 per sample.
type MaskFn[P levels.Pixel] func(dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, bitdepthMax int)

// WMaskFn is dav1d's w_mask_fn: the difference-weighted compound, which also
// writes the weights, subsampled for the chroma planes and inverted when
// sign is 1.
type WMaskFn[P levels.Pixel] func(dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, sign, bitdepthMax int)

// BlendFn is dav1d's blend_fn: tmp over dst, weighted mask/64 per sample.
type BlendFn[P levels.Pixel] func(dst []P, dstStride int, tmp []P, w, h int, mask []uint8)

// BlendDirFn is dav1d's blend_dir_fn: an OBMC blend of tmp over dst.
type BlendDirFn[P levels.Pixel] func(dst []P, dstStride int, tmp []P, w, h int)

// EmuEdgeFn is dav1d's emu_edge_fn: it copies the bw×bh block at (x, y) of
// the iw×ih picture ref into dst, repeating the picture's edge samples where
// the block lies outside it.
type EmuEdgeFn[P levels.Pixel] func(bw, bh, iw, ih, x, y int, dst []P, dstStride int, ref []P, refStride int)

// ResizeFn is dav1d's resize_fn: the superres upscale of h rows of srcW
// samples to dstW, stepping dx from mx0, both in 1/16384 pixels.
type ResizeFn[P levels.Pixel] func(dst []P, dstStride int, src []P, srcStride, dstW, h, srcW, dx, mx0, bitdepthMax int)

// Context is dav1d's Dav1dMCDSPContext.
type Context[P levels.Pixel] struct {
	MC        [levels.N2DFilters]MCFn[P]
	MCScaled  [levels.N2DFilters]MCScaledFn[P]
	MCT       [levels.N2DFilters]MCTFn[P]
	MCTScaled [levels.N2DFilters]MCTScaledFn[P]
	Avg       AvgFn[P]
	WAvg      WAvgFn[P]
	Mask      MaskFn[P]
	WMask     [levels.NMaskLayouts]WMaskFn[P]
	Blend     BlendFn[P]
	BlendV    BlendDirFn[P]
	BlendH    BlendDirFn[P]
	Warp8x8   Warp8x8Fn[P]
	Warp8x8t  Warp8x8tFn[P]
	EmuEdge   EmuEdgeFn[P]
	Resize    ResizeFn[P]
}

// filterTypes is each 8-tap pair's filter_type: the horizontal filter in the
// low two bits, the vertical one above them.
var filterTypes = [levels.Filter2dBilinear]int{
	levels.Filter2d8TapRegular:       filterType(levels.Filter8TapRegular, levels.Filter8TapRegular),
	levels.Filter2d8TapRegularSmooth: filterType(levels.Filter8TapRegular, levels.Filter8TapSmooth),
	levels.Filter2d8TapRegularSharp:  filterType(levels.Filter8TapRegular, levels.Filter8TapSharp),
	levels.Filter2d8TapSharpRegular:  filterType(levels.Filter8TapSharp, levels.Filter8TapRegular),
	levels.Filter2d8TapSharpSmooth:   filterType(levels.Filter8TapSharp, levels.Filter8TapSmooth),
	levels.Filter2d8TapSharp:         filterType(levels.Filter8TapSharp, levels.Filter8TapSharp),
	levels.Filter2d8TapSmoothRegular: filterType(levels.Filter8TapSmooth, levels.Filter8TapRegular),
	levels.Filter2d8TapSmooth:        filterType(levels.Filter8TapSmooth, levels.Filter8TapSmooth),
	levels.Filter2d8TapSmoothSharp:   filterType(levels.Filter8TapSmooth, levels.Filter8TapSharp),
}

func filterType(h, v levels.FilterMode) int {
	return int(h) | int(v)<<2
}

// Init is dav1d_mc_dsp_init: it fills c with the C kernels for P.
func Init[P levels.Pixel](c *Context[P]) {
	for f, ft := range filterTypes {
		c.MC[f] = func(dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, bitdepthMax int) {
			put8tap(dst, dstStride, src, srcOff, srcStride, w, h, mx, my, ft, bitdepthMax)
		}
		c.MCScaled[f] = func(dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, bitdepthMax int) {
			put8tapScaled(dst, dstStride, src, srcOff, srcStride, w, h, mx, my, dx, dy, ft, bitdepthMax)
		}
		c.MCT[f] = func(tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, bitdepthMax int) {
			prep8tap(tmp, src, srcOff, srcStride, w, h, mx, my, ft, bitdepthMax)
		}
		c.MCTScaled[f] = func(tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, bitdepthMax int) {
			prep8tapScaled(tmp, src, srcOff, srcStride, w, h, mx, my, dx, dy, ft, bitdepthMax)
		}
	}
	c.MC[levels.Filter2dBilinear] = putBilin[P]
	c.MCScaled[levels.Filter2dBilinear] = putBilinScaled[P]
	c.MCT[levels.Filter2dBilinear] = prepBilin[P]
	c.MCTScaled[levels.Filter2dBilinear] = prepBilinScaled[P]

	c.Avg = avg[P]
	c.WAvg = wAvg[P]
	c.Mask = mask[P]
	c.Blend = blend[P]
	c.BlendV = blendV[P]
	c.BlendH = blendH[P]
	c.WMask[levels.MaskLayout444] = wMask444[P]
	c.WMask[levels.MaskLayout422] = wMask422[P]
	c.WMask[levels.MaskLayout420] = wMask420[P]
	c.Warp8x8 = warpAffine8x8[P]
	c.Warp8x8t = warpAffine8x8t[P]
	c.EmuEdge = emuEdge[P]
	c.Resize = resize[P]
}

// intermediateBits is dav1d's get_intermediate_bits: the extra precision of
// the intermediates, 4 for 8- and 10-bit pictures, 2 for 12-bit ones.
func intermediateBits[P levels.Pixel](bitdepthMax int) int {
	if is8bit[P]() {
		return 4
	}
	return 14 - bits.Len(uint(bitdepthMax))
}

// prepBias is dav1d's PREP_BIAS: the offset that keeps the high bit depth
// intermediates inside int16.
func prepBias[P levels.Pixel]() int {
	if is8bit[P]() {
		return 0
	}
	return 8192
}

func is8bit[P levels.Pixel]() bool {
	return ^P(0) == 0xff
}

func clipPixel[P levels.Pixel](v, bitdepthMax int) P {
	return P(min(max(v, 0), bitdepthMax))
}
