// Package loopfilter is dav1d 1.5.3's src/loopfilter_tmpl.c: the deblocking
// filters across the 4x4 block edges of one superblock column or row,
// generic over the pixel type.
package loopfilter

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// FilterLUT is dav1d's Av1FilterLUT without the field only its assembly
// reads: the edge (E) and interior (I) limits of each filter level.
type FilterLUT struct {
	E, I [64]uint8
}

// SbFunc is dav1d's loopfilter_sb_fn. It filters the edges of a column (h)
// or row (v) of up to 32 4x4 blocks starting at dst[dstOff]; stride is in
// pixels. Bit n of mask[0], mask[1] and mask[2] selects a 4, 8 (6 for
// chroma) or 16 pixel wide filter at block n; chroma reads no mask[2]. lvl
// holds the filter levels four bytes per block, the block's at
// lvl[lvlOff], the next block along the edge 4*lvlStride bytes on for h
// and 4 bytes on for v, and the neighbour across the edge as far back. w is
// the edge's length in blocks, which dav1d's C does not read either.
type SbFunc[P levels.Pixel] func(dst []P, dstOff, stride int, mask *[3]uint32,
	lvl []uint8, lvlOff, lvlStride int, lut *FilterLUT, w, bitdepthMax int)

// Context is dav1d's Dav1dLoopFilterDSPContext: LoopFilterSb[plane][dir],
// plane 0 luma and 1 chroma, dir 0 the column edges (h) and 1 the row edges
// (v).
type Context[P levels.Pixel] struct {
	LoopFilterSb [2][2]SbFunc[P]
}

// Init is dav1d_loop_filter_dsp_init.
func Init[P levels.Pixel](c *Context[P]) {
	c.LoopFilterSb[0][0] = loopFilterHSb128Y[P]
	c.LoopFilterSb[0][1] = loopFilterVSb128Y[P]
	c.LoopFilterSb[1][0] = loopFilterHSb128UV[P]
	c.LoopFilterSb[1][1] = loopFilterVSb128UV[P]
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func iclip(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func loopFilter[P levels.Pixel](dst []P, off, e, i, h, stridea, strideb, wd, bitdepthMax int) {
	bitdepthMin8 := bits.Len(uint(bitdepthMax)) - 8
	f := 1 << bitdepthMin8
	e <<= bitdepthMin8
	i <<= bitdepthMin8
	h <<= bitdepthMin8
	diffMin, diffMax := -128*(1<<bitdepthMin8), 128*(1<<bitdepthMin8)-1

	for n := 0; n < 4; n, off = n+1, off+stridea {
		var p6, p5, p4, p3, p2, q2, q3, q4, q5, q6 int
		p1, p0 := int(dst[off-2*strideb]), int(dst[off-strideb])
		q0, q1 := int(dst[off]), int(dst[off+strideb])

		fm := abs(p1-p0) <= i && abs(q1-q0) <= i && abs(p0-q0)*2+(abs(p1-q1)>>1) <= e
		if wd > 4 {
			p2 = int(dst[off-3*strideb])
			q2 = int(dst[off+2*strideb])
			fm = fm && abs(p2-p1) <= i && abs(q2-q1) <= i
			if wd > 6 {
				p3 = int(dst[off-4*strideb])
				q3 = int(dst[off+3*strideb])
				fm = fm && abs(p3-p2) <= i && abs(q3-q2) <= i
			}
		}
		if !fm {
			continue
		}

		var flat8out, flat8in bool
		if wd >= 16 {
			p6 = int(dst[off-7*strideb])
			p5 = int(dst[off-6*strideb])
			p4 = int(dst[off-5*strideb])
			q4 = int(dst[off+4*strideb])
			q5 = int(dst[off+5*strideb])
			q6 = int(dst[off+6*strideb])
			flat8out = abs(p6-p0) <= f && abs(p5-p0) <= f && abs(p4-p0) <= f &&
				abs(q4-q0) <= f && abs(q5-q0) <= f && abs(q6-q0) <= f
		}
		if wd >= 6 {
			flat8in = abs(p2-p0) <= f && abs(p1-p0) <= f && abs(q1-q0) <= f && abs(q2-q0) <= f
		}
		if wd >= 8 {
			flat8in = flat8in && abs(p3-p0) <= f && abs(q3-q0) <= f
		}

		switch {
		case wd >= 16 && flat8out && flat8in:
			dst[off-6*strideb] = P((p6 + p6 + p6 + p6 + p6 + p6*2 + p5*2 + p4*2 + p3 + p2 + p1 + p0 + q0 + 8) >> 4)
			dst[off-5*strideb] = P((p6 + p6 + p6 + p6 + p6 + p5*2 + p4*2 + p3*2 + p2 + p1 + p0 + q0 + q1 + 8) >> 4)
			dst[off-4*strideb] = P((p6 + p6 + p6 + p6 + p5 + p4*2 + p3*2 + p2*2 + p1 + p0 + q0 + q1 + q2 + 8) >> 4)
			dst[off-3*strideb] = P((p6 + p6 + p6 + p5 + p4 + p3*2 + p2*2 + p1*2 + p0 + q0 + q1 + q2 + q3 + 8) >> 4)
			dst[off-2*strideb] = P((p6 + p6 + p5 + p4 + p3 + p2*2 + p1*2 + p0*2 + q0 + q1 + q2 + q3 + q4 + 8) >> 4)
			dst[off-strideb] = P((p6 + p5 + p4 + p3 + p2 + p1*2 + p0*2 + q0*2 + q1 + q2 + q3 + q4 + q5 + 8) >> 4)
			dst[off] = P((p5 + p4 + p3 + p2 + p1 + p0*2 + q0*2 + q1*2 + q2 + q3 + q4 + q5 + q6 + 8) >> 4)
			dst[off+strideb] = P((p4 + p3 + p2 + p1 + p0 + q0*2 + q1*2 + q2*2 + q3 + q4 + q5 + q6 + q6 + 8) >> 4)
			dst[off+2*strideb] = P((p3 + p2 + p1 + p0 + q0 + q1*2 + q2*2 + q3*2 + q4 + q5 + q6 + q6 + q6 + 8) >> 4)
			dst[off+3*strideb] = P((p2 + p1 + p0 + q0 + q1 + q2*2 + q3*2 + q4*2 + q5 + q6 + q6 + q6 + q6 + 8) >> 4)
			dst[off+4*strideb] = P((p1 + p0 + q0 + q1 + q2 + q3*2 + q4*2 + q5*2 + q6 + q6 + q6 + q6 + q6 + 8) >> 4)
			dst[off+5*strideb] = P((p0 + q0 + q1 + q2 + q3 + q4*2 + q5*2 + q6*2 + q6 + q6 + q6 + q6 + q6 + 8) >> 4)
		case wd >= 8 && flat8in:
			dst[off-3*strideb] = P((p3 + p3 + p3 + 2*p2 + p1 + p0 + q0 + 4) >> 3)
			dst[off-2*strideb] = P((p3 + p3 + p2 + 2*p1 + p0 + q0 + q1 + 4) >> 3)
			dst[off-strideb] = P((p3 + p2 + p1 + 2*p0 + q0 + q1 + q2 + 4) >> 3)
			dst[off] = P((p2 + p1 + p0 + 2*q0 + q1 + q2 + q3 + 4) >> 3)
			dst[off+strideb] = P((p1 + p0 + q0 + 2*q1 + q2 + q3 + q3 + 4) >> 3)
			dst[off+2*strideb] = P((p0 + q0 + q1 + 2*q2 + q3 + q3 + q3 + 4) >> 3)
		case wd == 6 && flat8in:
			dst[off-2*strideb] = P((p2 + 2*p2 + 2*p1 + 2*p0 + q0 + 4) >> 3)
			dst[off-strideb] = P((p2 + 2*p1 + 2*p0 + 2*q0 + q1 + 4) >> 3)
			dst[off] = P((p1 + 2*p0 + 2*q0 + 2*q1 + q2 + 4) >> 3)
			dst[off+strideb] = P((p0 + 2*q0 + 2*q1 + 2*q2 + q2 + 4) >> 3)
		case abs(p1-p0) > h || abs(q1-q0) > h:
			fd := iclip(p1-q1, diffMin, diffMax)
			fd = iclip(3*(q0-p0)+fd, diffMin, diffMax)
			f1 := min(fd+4, diffMax) >> 3
			f2 := min(fd+3, diffMax) >> 3
			dst[off-strideb] = P(iclip(p0+f2, 0, bitdepthMax))
			dst[off] = P(iclip(q0-f1, 0, bitdepthMax))
		default:
			fd := iclip(3*(q0-p0), diffMin, diffMax)
			f1 := min(fd+4, diffMax) >> 3
			f2 := min(fd+3, diffMax) >> 3
			dst[off-strideb] = P(iclip(p0+f2, 0, bitdepthMax))
			dst[off] = P(iclip(q0-f1, 0, bitdepthMax))
			fd = (f1 + 1) >> 1
			dst[off-2*strideb] = P(iclip(p1+fd, 0, bitdepthMax))
			dst[off+strideb] = P(iclip(q1-fd, 0, bitdepthMax))
		}
	}
}

func level(lvl []uint8, off, back int) int {
	if l := lvl[off]; l != 0 {
		return int(l)
	}
	return int(lvl[off-back])
}

func loopFilterHSb128Y[P levels.Pixel](dst []P, dstOff, stride int, mask *[3]uint32,
	lvl []uint8, lvlOff, lvlStride int, lut *FilterLUT, _, bitdepthMax int,
) {
	vm := mask[0] | mask[1] | mask[2]
	for y := uint32(1); vm&^(y-1) != 0; y, dstOff, lvlOff = y<<1, dstOff+4*stride, lvlOff+4*lvlStride {
		if vm&y == 0 {
			continue
		}
		l := level(lvl, lvlOff, 4)
		if l == 0 {
			continue
		}
		wd := 4
		switch {
		case mask[2]&y != 0:
			wd = 16
		case mask[1]&y != 0:
			wd = 8
		}
		loopFilter(dst, dstOff, int(lut.E[l]), int(lut.I[l]), l>>4, stride, 1, wd, bitdepthMax)
	}
}

func loopFilterVSb128Y[P levels.Pixel](dst []P, dstOff, stride int, mask *[3]uint32,
	lvl []uint8, lvlOff, lvlStride int, lut *FilterLUT, _, bitdepthMax int,
) {
	vm := mask[0] | mask[1] | mask[2]
	for x := uint32(1); vm&^(x-1) != 0; x, dstOff, lvlOff = x<<1, dstOff+4, lvlOff+4 {
		if vm&x == 0 {
			continue
		}
		l := level(lvl, lvlOff, 4*lvlStride)
		if l == 0 {
			continue
		}
		wd := 4
		switch {
		case mask[2]&x != 0:
			wd = 16
		case mask[1]&x != 0:
			wd = 8
		}
		loopFilter(dst, dstOff, int(lut.E[l]), int(lut.I[l]), l>>4, 1, stride, wd, bitdepthMax)
	}
}

func loopFilterHSb128UV[P levels.Pixel](dst []P, dstOff, stride int, mask *[3]uint32,
	lvl []uint8, lvlOff, lvlStride int, lut *FilterLUT, _, bitdepthMax int,
) {
	vm := mask[0] | mask[1]
	for y := uint32(1); vm&^(y-1) != 0; y, dstOff, lvlOff = y<<1, dstOff+4*stride, lvlOff+4*lvlStride {
		if vm&y == 0 {
			continue
		}
		l := level(lvl, lvlOff, 4)
		if l == 0 {
			continue
		}
		wd := 4
		if mask[1]&y != 0 {
			wd = 6
		}
		loopFilter(dst, dstOff, int(lut.E[l]), int(lut.I[l]), l>>4, stride, 1, wd, bitdepthMax)
	}
}

func loopFilterVSb128UV[P levels.Pixel](dst []P, dstOff, stride int, mask *[3]uint32,
	lvl []uint8, lvlOff, lvlStride int, lut *FilterLUT, _, bitdepthMax int,
) {
	vm := mask[0] | mask[1]
	for x := uint32(1); vm&^(x-1) != 0; x, dstOff, lvlOff = x<<1, dstOff+4, lvlOff+4 {
		if vm&x == 0 {
			continue
		}
		l := level(lvl, lvlOff, 4*lvlStride)
		if l == 0 {
			continue
		}
		wd := 4
		if mask[1]&x != 0 {
			wd = 6
		}
		loopFilter(dst, dstOff, int(lut.E[l]), int(lut.I[l]), l>>4, 1, stride, wd, bitdepthMax)
	}
}
