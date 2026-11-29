// Package cdef is dav1d 1.5.3's src/cdef_tmpl.c: the constrained directional
// enhancement filter of an 8x8, 4x8 or 4x4 block and the direction finder,
// generic over the pixel type.
package cdef

import (
	"math"
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// EdgeFlags is dav1d's enum CdefEdgeFlags: which neighbours of a block
// exist.
type EdgeFlags uint8

// The neighbours a block can have.
const (
	HaveLeft EdgeFlags = 1 << iota
	HaveRight
	HaveTop
	HaveBottom
)

// Func is dav1d's cdef_fn. It filters the block at dst in place; stride is
// in pixels. The filter reads pre-filter pixels only: two columns left of
// each row from left, the two rows above from top and the two below from
// bottom, each starting two pixels left of the block at top[topOff] and
// bottom[bottomOff] and stride apart, and the two columns right of the
// block from dst itself. Neighbours edges lacks are not read.
type Func[P levels.Pixel] func(dst []P, stride int, left [][2]P,
	top []P, topOff int, bottom []P, bottomOff int,
	priStrength, secStrength, dir, damping int, edges EdgeFlags, bitdepthMax int)

// DirFunc is dav1d's cdef_dir_fn: the dominant direction of the 8x8 block
// at src and the variance along it.
type DirFunc[P levels.Pixel] func(src []P, stride int, bitdepthMax int) (dir int, variance uint32)

// Context is dav1d's Dav1dCdefDSPContext; Fb is indexed 0 for 8x8 (luma and
// 4:4:4 chroma), 1 for 4x8 (4:2:2) and 2 for 4x4 (4:2:0).
type Context[P levels.Pixel] struct {
	Dir DirFunc[P]
	Fb  [3]Func[P]
}

// Init is dav1d_cdef_dsp_init.
func Init[P levels.Pixel](c *Context[P]) {
	c.Dir = findDir[P]
	c.Fb[0] = filterBlock8x8[P]
	c.Fb[1] = filterBlock4x8[P]
	c.Fb[2] = filterBlock4x4[P]
}

const tmpStride = 12

var directions = [2 + 8 + 2][2]int{
	{1*12 + 0, 2*12 + 0},
	{1*12 + 0, 2*12 - 1},
	{-1*12 + 1, -2*12 + 2},
	{0*12 + 1, -1*12 + 2},
	{0*12 + 1, 0*12 + 2},
	{0*12 + 1, 1*12 + 2},
	{1*12 + 1, 2*12 + 2},
	{1*12 + 0, 2*12 + 1},
	{1*12 + 0, 2*12 + 0},
	{1*12 + 0, 2*12 - 1},
	{-1*12 + 1, -2*12 + 2},
	{0*12 + 1, -1*12 + 2},
}

func constrain(diff, threshold, shift int) int {
	adiff := diff
	if adiff < 0 {
		adiff = -adiff
	}
	v := min(adiff, max(0, threshold-(adiff>>shift)))
	if diff < 0 {
		return -v
	}
	return v
}

func ulog2(v int) int {
	return bits.Len(uint(v)) - 1
}

func umin(a, b int) int {
	if uint32(a) < uint32(b) {
		return a
	}
	return b
}

func fill(tmp []int16, off, w, h int) {
	for y := range h {
		row := tmp[off+y*tmpStride : off+y*tmpStride+w]
		for x := range row {
			row[x] = math.MinInt16
		}
	}
}

func padding[P levels.Pixel](tmp []int16, src []P, stride int, left [][2]P,
	top []P, topOff int, bottom []P, bottomOff int, w, h int, edges EdgeFlags,
) {
	const o = 2*tmpStride + 2
	xStart, xEnd, yStart, yEnd := -2, w+2, -2, h+2
	if edges&HaveTop == 0 {
		fill(tmp, o-2-2*tmpStride, w+4, 2)
		yStart = 0
	}
	if edges&HaveBottom == 0 {
		fill(tmp, o+h*tmpStride-2, w+4, 2)
		yEnd -= 2
	}
	if edges&HaveLeft == 0 {
		fill(tmp, o+yStart*tmpStride-2, 2, yEnd-yStart)
		xStart = 0
	}
	if edges&HaveRight == 0 {
		fill(tmp, o+yStart*tmpStride+w, 2, yEnd-yStart)
		xEnd -= 2
	}

	for y := yStart; y < 0; y++ {
		for x := xStart; x < xEnd; x++ {
			tmp[o+x+y*tmpStride] = int16(top[topOff+x])
		}
		topOff += stride
	}
	for y := range h {
		for x := xStart; x < 0; x++ {
			tmp[o+x+y*tmpStride] = int16(left[y][2+x])
		}
	}
	for y := range h {
		for x := range xEnd {
			tmp[o+y*tmpStride+x] = int16(src[y*stride+x])
		}
	}
	for y := h; y < yEnd; y++ {
		for x := xStart; x < xEnd; x++ {
			tmp[o+y*tmpStride+x] = int16(bottom[bottomOff+x])
		}
		bottomOff += stride
	}
}

func filterBlock[P levels.Pixel](dst []P, stride int, left [][2]P,
	top []P, topOff int, bottom []P, bottomOff int,
	priStrength, secStrength, dir, damping, w, h int, edges EdgeFlags, bitdepthMax int,
) {
	var tmpBuf [144]int16
	tmp := tmpBuf[:]
	padding(tmp, dst, stride, left, top, topOff, bottom, bottomOff, w, h, edges)
	t := 2*tmpStride + 2

	if priStrength == 0 {
		secShift := damping - ulog2(secStrength)
		for y := range h {
			for x := range w {
				px := int(dst[y*stride+x])
				sum := 0
				for k := range 2 {
					off1 := directions[dir+4][k]
					off2 := directions[dir+0][k]
					s0 := int(tmp[t+x+off1])
					s1 := int(tmp[t+x-off1])
					s2 := int(tmp[t+x+off2])
					s3 := int(tmp[t+x-off2])
					secTap := 2 - k
					sum += secTap * constrain(s0-px, secStrength, secShift)
					sum += secTap * constrain(s1-px, secStrength, secShift)
					sum += secTap * constrain(s2-px, secStrength, secShift)
					sum += secTap * constrain(s3-px, secStrength, secShift)
				}
				dst[y*stride+x] = P(px + (sum-b2i(sum < 0)+8)>>4)
			}
			t += tmpStride
		}
		return
	}

	bitdepthMin8 := bits.Len(uint(bitdepthMax)) - 8
	priTap := 4 - ((priStrength >> bitdepthMin8) & 1)
	priShift := max(0, damping-ulog2(priStrength))
	if secStrength == 0 {
		for y := range h {
			for x := range w {
				px := int(dst[y*stride+x])
				sum := 0
				priTapK := priTap
				for k := range 2 {
					off := directions[dir+2][k]
					p0 := int(tmp[t+x+off])
					p1 := int(tmp[t+x-off])
					sum += priTapK * constrain(p0-px, priStrength, priShift)
					sum += priTapK * constrain(p1-px, priStrength, priShift)
					priTapK = (priTapK & 3) | 2
				}
				dst[y*stride+x] = P(px + (sum-b2i(sum < 0)+8)>>4)
			}
			t += tmpStride
		}
		return
	}

	secShift := damping - ulog2(secStrength)
	for y := range h {
		for x := range w {
			px := int(dst[y*stride+x])
			sum := 0
			hi, lo := px, px
			priTapK := priTap
			for k := range 2 {
				off1 := directions[dir+2][k]
				p0 := int(tmp[t+x+off1])
				p1 := int(tmp[t+x-off1])
				sum += priTapK * constrain(p0-px, priStrength, priShift)
				sum += priTapK * constrain(p1-px, priStrength, priShift)
				priTapK = (priTapK & 3) | 2
				lo = umin(p0, lo)
				hi = max(p0, hi)
				lo = umin(p1, lo)
				hi = max(p1, hi)
				off2 := directions[dir+4][k]
				off3 := directions[dir+0][k]
				s0 := int(tmp[t+x+off2])
				s1 := int(tmp[t+x-off2])
				s2 := int(tmp[t+x+off3])
				s3 := int(tmp[t+x-off3])
				secTap := 2 - k
				sum += secTap * constrain(s0-px, secStrength, secShift)
				sum += secTap * constrain(s1-px, secStrength, secShift)
				sum += secTap * constrain(s2-px, secStrength, secShift)
				sum += secTap * constrain(s3-px, secStrength, secShift)
				lo = umin(s0, lo)
				hi = max(s0, hi)
				lo = umin(s1, lo)
				hi = max(s1, hi)
				lo = umin(s2, lo)
				hi = max(s2, hi)
				lo = umin(s3, lo)
				hi = max(s3, hi)
			}
			dst[y*stride+x] = P(min(max(px+(sum-b2i(sum < 0)+8)>>4, lo), hi))
		}
		t += tmpStride
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func filterBlock8x8[P levels.Pixel](dst []P, stride int, left [][2]P,
	top []P, topOff int, bottom []P, bottomOff int,
	priStrength, secStrength, dir, damping int, edges EdgeFlags, bitdepthMax int,
) {
	filterBlock(dst, stride, left, top, topOff, bottom, bottomOff, priStrength, secStrength, dir, damping, 8, 8, edges, bitdepthMax)
}

func filterBlock4x8[P levels.Pixel](dst []P, stride int, left [][2]P,
	top []P, topOff int, bottom []P, bottomOff int,
	priStrength, secStrength, dir, damping int, edges EdgeFlags, bitdepthMax int,
) {
	filterBlock(dst, stride, left, top, topOff, bottom, bottomOff, priStrength, secStrength, dir, damping, 4, 8, edges, bitdepthMax)
}

func filterBlock4x4[P levels.Pixel](dst []P, stride int, left [][2]P,
	top []P, topOff int, bottom []P, bottomOff int,
	priStrength, secStrength, dir, damping int, edges EdgeFlags, bitdepthMax int,
) {
	filterBlock(dst, stride, left, top, topOff, bottom, bottomOff, priStrength, secStrength, dir, damping, 4, 4, edges, bitdepthMax)
}

var divTable = [7]uint32{840, 420, 280, 210, 168, 140, 120}

func findDir[P levels.Pixel](img []P, stride int, bitdepthMax int) (int, uint32) {
	bitdepthMin8 := bits.Len(uint(bitdepthMax)) - 8
	var partialSumHV [2][8]int32
	var partialSumDiag [2][15]int32
	var partialSumAlt [4][11]int32

	for y := range 8 {
		row := img[y*stride : y*stride+8]
		for x, v := range row {
			px := int32(v>>bitdepthMin8) - 128
			partialSumDiag[0][y+x] += px
			partialSumAlt[0][y+(x>>1)] += px
			partialSumHV[0][y] += px
			partialSumAlt[1][3+y-(x>>1)] += px
			partialSumDiag[1][7+y-x] += px
			partialSumAlt[2][3-(y>>1)+x] += px
			partialSumHV[1][x] += px
			partialSumAlt[3][(y>>1)+x] += px
		}
	}

	sq := func(v int32) uint32 { return uint32(v * v) }
	var cost [8]uint32
	for n := range 8 {
		cost[2] += sq(partialSumHV[0][n])
		cost[6] += sq(partialSumHV[1][n])
	}
	cost[2] *= 105
	cost[6] *= 105

	for n := range 7 {
		d := divTable[n]
		cost[0] += (sq(partialSumDiag[0][n]) + sq(partialSumDiag[0][14-n])) * d
		cost[4] += (sq(partialSumDiag[1][n]) + sq(partialSumDiag[1][14-n])) * d
	}
	cost[0] += sq(partialSumDiag[0][7]) * 105
	cost[4] += sq(partialSumDiag[1][7]) * 105

	for n := range 4 {
		c := &cost[n*2+1]
		for m := range 5 {
			*c += sq(partialSumAlt[n][3+m])
		}
		*c *= 105
		for m := range 3 {
			d := divTable[2*m+1]
			*c += (sq(partialSumAlt[n][m]) + sq(partialSumAlt[n][10-m])) * d
		}
	}

	bestDir := 0
	bestCost := cost[0]
	for n := 1; n < 8; n++ {
		if cost[n] > bestCost {
			bestCost = cost[n]
			bestDir = n
		}
	}
	return bestDir, (bestCost - cost[bestDir^4]) >> 10
}
