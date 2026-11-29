// Package warpmv is dav1d 1.5.3's src/warpmv.c: the shear parameters of a
// warped motion model, which also decide whether the model may be used, and
// the least-squares fit of a local warp to the motion of neighbouring
// blocks.
//
// Its arithmetic is dav1d's, 32-bit where dav1d's is, so that values
// truncate and wrap as they do there.
package warpmv

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

var divLut = [257]uint16{
	16384, 16320, 16257, 16194, 16132, 16070, 16009, 15948, 15888, 15828, 15768,
	15709, 15650, 15592, 15534, 15477, 15420, 15364, 15308, 15252, 15197, 15142,
	15087, 15033, 14980, 14926, 14873, 14821, 14769, 14717, 14665, 14614, 14564,
	14513, 14463, 14413, 14364, 14315, 14266, 14218, 14170, 14122, 14075, 14028,
	13981, 13935, 13888, 13843, 13797, 13752, 13707, 13662, 13618, 13574, 13530,
	13487, 13443, 13400, 13358, 13315, 13273, 13231, 13190, 13148, 13107, 13066,
	13026, 12985, 12945, 12906, 12866, 12827, 12788, 12749, 12710, 12672, 12633,
	12596, 12558, 12520, 12483, 12446, 12409, 12373, 12336, 12300, 12264, 12228,
	12193, 12157, 12122, 12087, 12053, 12018, 11984, 11950, 11916, 11882, 11848,
	11815, 11782, 11749, 11716, 11683, 11651, 11619, 11586, 11555, 11523, 11491,
	11460, 11429, 11398, 11367, 11336, 11305, 11275, 11245, 11215, 11185, 11155,
	11125, 11096, 11067, 11038, 11009, 10980, 10951, 10923, 10894, 10866, 10838,
	10810, 10782, 10755, 10727, 10700, 10673, 10645, 10618, 10592, 10565, 10538,
	10512, 10486, 10460, 10434, 10408, 10382, 10356, 10331, 10305, 10280, 10255,
	10230, 10205, 10180, 10156, 10131, 10107, 10082, 10058, 10034, 10010, 9986,
	9963, 9939, 9916, 9892, 9869, 9846, 9823, 9800, 9777, 9754, 9732,
	9709, 9687, 9664, 9642, 9620, 9598, 9576, 9554, 9533, 9511, 9489,
	9468, 9447, 9425, 9404, 9383, 9362, 9341, 9321, 9300, 9279, 9259,
	9239, 9218, 9198, 9178, 9158, 9138, 9118, 9098, 9079, 9059, 9039,
	9020, 9001, 8981, 8962, 8943, 8924, 8905, 8886, 8867, 8849, 8830,
	8812, 8793, 8775, 8756, 8738, 8720, 8702, 8684, 8666, 8648, 8630,
	8613, 8595, 8577, 8560, 8542, 8525, 8508, 8490, 8473, 8456, 8439,
	8422, 8405, 8389, 8372, 8355, 8339, 8322, 8306, 8289, 8273, 8257,
	8240, 8224, 8208, 8192,
}

func iclip(v, lo, hi int32) int32 {
	return min(max(v, lo), hi)
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// applySign64 is dav1d's apply_sign64: v with the sign of s.
func applySign64(v int32, s int64) int32 {
	if s < 0 {
		return -v
	}
	return v
}

// iclipWmp rounds a shear to a multiple of 64 within int16.
func iclipWmp(v int32) int32 {
	cv := iclip(v, -0x8000, 0x7fff)
	return applySign64((abs32(cv)+32)>>6, int64(cv)) * (1 << 6)
}

// resolveDivisor is dav1d's resolve_divisor_32 and resolve_divisor_64: the
// multiplier and shift that divide by d.
func resolveDivisor(d uint64) (div int32, shift int) {
	shift = bits.Len64(d) - 1
	e := int64(d - 1<<shift)
	var f int64
	if shift > 8 {
		f = (e + 1<<(shift-9)) >> (shift - 8)
	} else {
		f = e << (8 - shift)
	}
	return int32(divLut[f]), shift + 14
}

// roundShift is dav1d's apply_sign64((int) ((llabs(v) + rnd) >> shift), v).
func roundShift(v int64, shift int) int32 {
	return applySign64(int32((abs64(v)+(1<<shift)>>1)>>shift), v)
}

// GetShearParams is dav1d_get_shear_params: it sets wm's alpha, beta,
// gamma and delta from its matrix and reports whether the model is invalid,
// with shears too large for the warp filters.
func GetShearParams(wm *levels.WarpedMotionParams) (invalid bool) {
	mat := &wm.Matrix
	if mat[2] <= 0 {
		return true
	}
	wm.Abcd[0] = int16(iclipWmp(mat[2] - 0x10000))
	wm.Abcd[1] = int16(iclipWmp(mat[3]))

	div, shift := resolveDivisor(uint64(abs32(mat[2])))
	y := int64(applySign64(div, int64(mat[2])))
	v1 := int64(mat[4]) * 0x10000 * y
	wm.Abcd[2] = int16(iclipWmp(roundShift(v1, shift)))
	v2 := int64(mat[3]) * int64(mat[4]) * y
	wm.Abcd[3] = int16(iclipWmp(mat[5] - roundShift(v2, shift) - 0x10000))

	a, b, g, d := abs32(int32(wm.Abcd[0])), abs32(int32(wm.Abcd[1])), abs32(int32(wm.Abcd[2])), abs32(int32(wm.Abcd[3]))
	return 4*a+7*b >= 0x10000 || 4*g+4*d >= 0x10000
}

func multShift(px int64, idet int32, shift int, lo, hi int32) int32 {
	return iclip(roundShift(px*int64(idet), shift), lo, hi)
}

// translation sets wm's translation so that the block's centre moves by mv
// under its matrix.
func translation(mat *[6]int32, bw4, bh4 int, mv levels.Mv, bx4, by4 int) {
	rsuy, rsux := int32(2*bh4-1), int32(2*bw4-1)
	isuy, isux := int32(by4*4)+rsuy, int32(bx4*4)+rsux
	mat[0] = iclip(int32(mv.X)*0x2000-(isux*(mat[2]-0x10000)+isuy*mat[3]), -0x800000, 0x7fffff)
	mat[1] = iclip(int32(mv.Y)*0x2000-(isux*mat[4]+isuy*(mat[5]-0x10000)), -0x800000, 0x7fffff)
}

// SetAffineMv2d is dav1d_set_affine_mv2d: it sets the translation of wm so
// that the centre of the bw4×bh4 block at (bx4, by4), in 4×4 units, moves
// by mv.
func SetAffineMv2d(bw4, bh4 int, mv levels.Mv, wm *levels.WarpedMotionParams, bx4, by4 int) {
	translation(&wm.Matrix, bw4, bh4, mv, bx4, by4)
}

// FindAffineInt is dav1d_find_affine_int: the least-squares affine model of
// the block moving by mv from the pairs of source and destination points
// pts, in 1/8 pixels. It reports whether no model fits, leaving wm as it
// was.
func FindAffineInt(pts [][2][2]int, bw4, bh4 int, mv levels.Mv, wm *levels.WarpedMotionParams, bx4, by4 int) (invalid bool) {
	var a [2][2]int32
	var bx, by [2]int32
	rsuy, rsux := int32(2*bh4-1), int32(2*bw4-1)
	suy, sux := rsuy*8, rsux*8
	duy, dux := suy+int32(mv.Y), sux+int32(mv.X)

	for _, p := range pts {
		dx, dy := int32(p[1][0])-dux, int32(p[1][1])-duy
		sx, sy := int32(p[0][0])-sux, int32(p[0][1])-suy
		if abs32(sx-dx) >= 256 || abs32(sy-dy) >= 256 {
			continue
		}
		a[0][0] += (sx*sx)>>2 + sx*2 + 8
		a[0][1] += (sx*sy)>>2 + sx + sy + 4
		a[1][1] += (sy*sy)>>2 + sy*2 + 8
		bx[0] += (sx*dx)>>2 + sx + dx + 8
		bx[1] += (sy*dx)>>2 + sy + dx + 4
		by[0] += (sx*dy)>>2 + sx + dy + 4
		by[1] += (sy*dy)>>2 + sy + dy + 8
	}

	det := int64(a[0][0])*int64(a[1][1]) - int64(a[0][1])*int64(a[0][1])
	if det == 0 {
		return true
	}
	div, shift := resolveDivisor(uint64(abs64(det)))
	idet := applySign64(div, det)
	shift -= 16
	if shift < 0 {
		idet <<= -shift
		shift = 0
	}

	mat := &wm.Matrix
	mat[2] = multShift(int64(a[1][1])*int64(bx[0])-int64(a[0][1])*int64(bx[1]), idet, shift, 0xe001, 0x11fff)
	mat[3] = multShift(int64(a[0][0])*int64(bx[1])-int64(a[0][1])*int64(bx[0]), idet, shift, -0x1fff, 0x1fff)
	mat[4] = multShift(int64(a[1][1])*int64(by[0])-int64(a[0][1])*int64(by[1]), idet, shift, -0x1fff, 0x1fff)
	mat[5] = multShift(int64(a[0][0])*int64(by[1])-int64(a[0][1])*int64(by[0]), idet, shift, 0xe001, 0x11fff)
	translation(mat, bw4, bh4, mv, bx4, by4)
	return false
}
