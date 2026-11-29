// Package looprestoration is dav1d 1.5.3's src/looprestoration_tmpl.c: the
// Wiener and self-guided restoration filters of one stripe of a restoration
// unit, generic over the pixel type.
package looprestoration

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// EdgeFlags is dav1d's enum LrEdgeFlags: which neighbours of a stripe exist.
type EdgeFlags uint8

// The neighbours a stripe can have.
const (
	HaveLeft EdgeFlags = 1 << iota
	HaveRight
	HaveTop
	HaveBottom
)

// SgrParams are the self-guided filter's strengths and weights.
type SgrParams struct {
	S0, S1 uint32
	W0, W1 int16
}

// Params is dav1d's LooprestorationParams. C overlays the two in a union;
// a kernel reads only the one it filters with: Filter (horizontal, then
// vertical taps) for Wiener, Sgr for the self-guided filters.
type Params struct {
	Filter [2][8]int16
	Sgr    SgrParams
}

// Func is dav1d's looprestorationfilter_fn. It filters w (at most 384)
// columns of h (at most 64) rows at dst in place; stride is in pixels and
// is lpf's too. left holds the four pixels left of each of the h rows when
// edges has HaveLeft. lpf holds the saved rows around the stripe, the two
// above at lpf[lpfOff] and one stride on, the two below six and seven
// strides on, each read from three pixels left of the stripe when edges has
// HaveLeft. Pixels right of the stripe are read when edges has HaveRight,
// up to three of them.
type Func[P levels.Pixel] func(dst []P, stride int, left [][4]P, lpf []P, lpfOff int,
	w, h int, params *Params, edges EdgeFlags, bitdepthMax int)

// Context is dav1d's Dav1dLoopRestorationDSPContext: Wiener's 7- and 5-tap
// filters and the self-guided 5x5, 3x3 and mixed filters.
type Context[P levels.Pixel] struct {
	Wiener [2]Func[P]
	Sgr    [3]Func[P]
}

// Init is dav1d_loop_restoration_dsp_init.
func Init[P levels.Pixel](c *Context[P]) {
	c.Wiener[0] = wiener[P]
	c.Wiener[1] = wiener[P]
	c.Sgr[0] = sgr5x5[P]
	c.Sgr[1] = sgr3x3[P]
	c.Sgr[2] = sgrMix[P]
}

const restUnitStride = 390

func iclip(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func eightBit[P levels.Pixel]() bool {
	var max P
	max--
	return max == 0xff
}

func bitdepth(bitdepthMax int) int {
	return bits.Len(uint(bitdepthMax))
}

func wienerFilterH[P levels.Pixel](dst []uint16, left [][4]P, leftRow int, src []P, srcOff int,
	fh *[8]int16, w int, edges EdgeFlags, bitdepthMax int,
) {
	bd := bitdepth(bitdepthMax)
	roundBitsH := 3
	if bd == 12 {
		roundBitsH = 5
	}
	roundingOffH := 1 << (roundBitsH - 1)
	clipLimit := 1 << (bd + 1 + 7 - roundBitsH)
	center := 0
	if eightBit[P]() {
		center = 128
	}
	finish := func(x, sum int) {
		dst[x] = uint16(iclip((sum+roundingOffH)>>roundBitsH, 0, clipLimit-1))
	}

	if w < 6 {
		for x := range w {
			sum := 1<<(bd+6) + int(src[srcOff+x])*center
			for i := range 7 {
				idx := x + i - 3
				var v P
				switch {
				case idx < 0 && edges&HaveLeft == 0:
					v = src[srcOff]
				case idx < 0 && left != nil:
					v = left[leftRow][4+idx]
				case idx >= w && edges&HaveRight == 0:
					v = src[srcOff+w-1]
				default:
					v = src[srcOff+idx]
				}
				sum += int(v) * int(fh[i])
			}
			finish(x, sum)
		}
		return
	}

	start := 3
	switch {
	case edges&HaveLeft == 0:
		for x := range 3 {
			sum := 1<<(bd+6) + int(src[srcOff+x])*center
			for i := range 7 {
				sum += int(src[srcOff+max(x+i-3, 0)]) * int(fh[i])
			}
			finish(x, sum)
		}
	case left != nil:
		for x := range 3 {
			sum := 1<<(bd+6) + int(src[srcOff+x])*center
			for i := range 7 {
				idx := x + i - 3
				if idx < 0 {
					sum += int(left[leftRow][4+idx]) * int(fh[i])
				} else {
					sum += int(src[srcOff+idx]) * int(fh[i])
				}
			}
			finish(x, sum)
		}
	default:
		start = 0
	}
	end := w - 3
	if edges&HaveRight != 0 {
		end = w
	}
	if start < end {
		f0, f1, f2, f3 := int(fh[0]), int(fh[1]), int(fh[2]), int(fh[3])
		f4, f5, f6 := int(fh[4]), int(fh[5]), int(fh[6])
		base := 1<<(bd+6) + roundingOffH
		hi := clipLimit - 1
		row := src[srcOff+start-3 : srcOff+end+3]
		out := dst[start:end]
		for x := range out {
			win := row[x : x+7 : x+7]
			sum := base + int(win[3])*(center+f3) +
				int(win[0])*f0 + int(win[1])*f1 + int(win[2])*f2 +
				int(win[4])*f4 + int(win[5])*f5 + int(win[6])*f6
			out[x] = uint16(min(max(sum>>roundBitsH, 0), hi))
		}
	}
	for x := end; x < w; x++ {
		sum := 1<<(bd+6) + int(src[srcOff+x])*center
		for i := range 7 {
			sum += int(src[srcOff+min(x+i-3, w-1)]) * int(fh[i])
		}
		finish(x, sum)
	}
}

func wienerRoundV(bitdepthMax int) (roundBitsV, roundingOffV, roundOffset int) {
	bd := bitdepth(bitdepthMax)
	roundBitsV = 11
	if bd == 12 {
		roundBitsV = 9
	}
	return roundBitsV, 1 << (roundBitsV - 1), 1 << (bd + (roundBitsV - 1))
}

func wienerSumV[P levels.Pixel](p []P, hor []uint16, ptrs *[7]int, last []uint16, fv *[8]int16, w, bitdepthMax int) {
	roundBitsV, roundingOffV, roundOffset := wienerRoundV(bitdepthMax)
	out := p[:w]
	r0 := hor[ptrs[0]:][:len(out)]
	r1 := hor[ptrs[1]:][:len(out)]
	r2 := hor[ptrs[2]:][:len(out)]
	r3 := hor[ptrs[3]:][:len(out)]
	r4 := hor[ptrs[4]:][:len(out)]
	r5 := hor[ptrs[5]:][:len(out)]
	r6 := last[:len(out)]
	f0, f1, f2, f3 := int(fv[0]), int(fv[1]), int(fv[2]), int(fv[3])
	f4, f5, f6 := int(fv[4]), int(fv[5]), int(fv[6])
	base := roundingOffV - roundOffset
	for i := range out {
		sum := base + int(r0[i])*f0 + int(r1[i])*f1 + int(r2[i])*f2 + int(r3[i])*f3 +
			int(r4[i])*f4 + int(r5[i])*f5 + int(r6[i])*f6
		out[i] = P(min(max(sum>>roundBitsV, 0), bitdepthMax))
	}
}

func wienerFilterV[P levels.Pixel](p []P, hor []uint16, ptrs *[7]int, fv *[8]int16, w, bitdepthMax int) {
	wienerSumV(p, hor, ptrs, hor[ptrs[5]:], fv, w, bitdepthMax)
	copy(ptrs[0:5], ptrs[1:6])
}

func wienerFilterHV[P levels.Pixel](p []P, hor []uint16, ptrs *[7]int, left [][4]P, leftRow int,
	src []P, srcOff int, filter *[2][8]int16, w int, edges EdgeFlags, bitdepthMax int,
) {
	var tmp [restUnitStride]uint16
	wienerFilterH(tmp[:], left, leftRow, src, srcOff, &filter[0], w, edges, bitdepthMax)
	wienerSumV(p, hor, ptrs, tmp[:], &filter[1], w, bitdepthMax)
	copy(hor[ptrs[6]:ptrs[6]+restUnitStride], tmp[:])
	copy(ptrs[0:6], ptrs[1:7])
	ptrs[6] = ptrs[0]
}

func wiener[P levels.Pixel](p []P, stride int, left [][4]P, lpf []P, lpfOff int,
	w, h int, params *Params, edges EdgeFlags, bitdepthMax int,
) {
	var hor [6 * restUnitStride]uint16
	var ptrs [7]int
	var rows [6]int
	for i := range rows {
		rows[i] = i * restUnitStride
	}
	filter := &params.Filter
	fh, fv := &filter[0], &filter[1]
	lpfBottom := lpfOff + 6*stride
	src, dst, leftRow := 0, 0, 0
	row := func(r int) []uint16 { return hor[rows[r]:] }

	if edges&HaveTop != 0 {
		ptrs = [7]int{rows[0], rows[0], rows[1], rows[2], rows[2], rows[2]}

		wienerFilterH(row(0), nil, 0, lpf, lpfOff, fh, w, edges, bitdepthMax)
		lpfOff += stride
		wienerFilterH(row(1), nil, 0, lpf, lpfOff, fh, w, edges, bitdepthMax)

		wienerFilterH(row(2), left, leftRow, p, src, fh, w, edges, bitdepthMax)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto v1
		}

		ptrs[4], ptrs[5] = rows[3], rows[3]
		wienerFilterH(row(3), left, leftRow, p, src, fh, w, edges, bitdepthMax)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto v2
		}

		ptrs[5] = rows[4]
		wienerFilterH(row(4), left, leftRow, p, src, fh, w, edges, bitdepthMax)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto v3
		}
	} else {
		ptrs = [7]int{rows[0], rows[0], rows[0], rows[0], rows[0], rows[0]}

		wienerFilterH(row(0), left, leftRow, p, src, fh, w, edges, bitdepthMax)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto v1
		}

		ptrs[4], ptrs[5] = rows[1], rows[1]
		wienerFilterH(row(1), left, leftRow, p, src, fh, w, edges, bitdepthMax)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto v2
		}

		ptrs[5] = rows[2]
		wienerFilterH(row(2), left, leftRow, p, src, fh, w, edges, bitdepthMax)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto v3
		}

		ptrs[6] = rows[3]
		wienerFilterHV(p[dst:], hor[:], &ptrs, left, leftRow, p, src, filter, w, edges, bitdepthMax)
		leftRow++
		src += stride
		dst += stride

		if h--; h <= 0 {
			goto v3
		}

		ptrs[6] = rows[4]
		wienerFilterHV(p[dst:], hor[:], &ptrs, left, leftRow, p, src, filter, w, edges, bitdepthMax)
		leftRow++
		src += stride
		dst += stride

		if h--; h <= 0 {
			goto v3
		}
	}

	ptrs[6] = ptrs[5] + restUnitStride
	for {
		wienerFilterHV(p[dst:], hor[:], &ptrs, left, leftRow, p, src, filter, w, edges, bitdepthMax)
		leftRow++
		src += stride
		dst += stride
		if h--; h <= 0 {
			break
		}
	}

	if edges&HaveBottom == 0 {
		goto v3
	}

	wienerFilterHV(p[dst:], hor[:], &ptrs, nil, 0, lpf, lpfBottom, filter, w, edges, bitdepthMax)
	lpfBottom += stride
	dst += stride

	wienerFilterHV(p[dst:], hor[:], &ptrs, nil, 0, lpf, lpfBottom, filter, w, edges, bitdepthMax)
	dst += stride
v1:
	wienerFilterV(p[dst:], hor[:], &ptrs, fv, w, bitdepthMax)
	return

v3:
	wienerFilterV(p[dst:], hor[:], &ptrs, fv, w, bitdepthMax)
	dst += stride
v2:
	wienerFilterV(p[dst:], hor[:], &ptrs, fv, w, bitdepthMax)
	dst += stride
	goto v1
}
