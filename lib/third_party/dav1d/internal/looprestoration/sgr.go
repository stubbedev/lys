package looprestoration

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

const (
	bufStride       = 384 + 16
	filterOutStride = 384
)

var sgrXByX = [256]uint8{
	255, 128, 85, 64, 51, 43, 37, 32, 28, 26, 23, 21, 20, 18, 17,
	16, 15, 14, 13, 13, 12, 12, 11, 11, 10, 10, 9, 9, 9, 9,
	8, 8, 8, 8, 7, 7, 7, 7, 7, 6, 6, 6, 6, 6, 6,
	6, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 4, 4, 4, 4,
	4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3,
	3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 2, 2, 2,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2,
	2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1,
	0,
}

// sums is a window of rows of box sums (sumsq and sum, dav1d's sumsq_ptrs
// and sum_ptrs, which always move together) or of the A and B planes
// derived from them: ptrs holds each window row's offset into both
// buffers.
type sums struct {
	sq, s []int32
}

func (b sums) rowSq(off int) []int32 { return b.sq[off : off+bufStride] }
func (b sums) rowS(off int) []int32  { return b.s[off : off+bufStride] }

func rotate(ptrs []int, n int) {
	t := ptrs[0]
	copy(ptrs[:n-1], ptrs[1:n])
	ptrs[n-1] = t
}

func rotate5x2(ptrs []int) {
	t0, t1 := ptrs[0], ptrs[1]
	copy(ptrs[:3], ptrs[2:5])
	ptrs[3], ptrs[4] = t0, t1
}

func edgePixel[P levels.Pixel](left [][4]P, leftRow, i int, src []P, srcOff int, edges EdgeFlags) int {
	switch {
	case edges&HaveLeft == 0:
		return int(src[srcOff])
	case left != nil:
		return int(left[leftRow][4+i])
	default:
		return int(src[srcOff+i])
	}
}

func sgrBox3RowH[P levels.Pixel](b sums, off int, left [][4]P, leftRow int, src []P, srcOff, w int, edges EdgeFlags) {
	sumsq, sum := b.rowSq(off), b.rowS(off)
	a := edgePixel(left, leftRow, -2, src, srcOff, edges)
	bb := edgePixel(left, leftRow, -1, src, srcOff, edges)
	for x := -1; x < w+1; x++ {
		var c int
		if x+1 < w || edges&HaveRight != 0 {
			c = int(src[srcOff+x+1])
		} else {
			c = int(src[srcOff+w-1])
		}
		sum[x+1] = int32(a + bb + c)
		sumsq[x+1] = int32(a*a + bb*bb + c*c)
		a, bb = bb, c
	}
}

func sgrBox5RowH[P levels.Pixel](b sums, off int, left [][4]P, leftRow int, src []P, srcOff, w int, edges EdgeFlags) {
	sumsq, sum := b.rowSq(off), b.rowS(off)
	a := edgePixel(left, leftRow, -3, src, srcOff, edges)
	bb := edgePixel(left, leftRow, -2, src, srcOff, edges)
	c := edgePixel(left, leftRow, -1, src, srcOff, edges)
	d := int(src[srcOff])
	for x := -1; x < w+1; x++ {
		var e int
		if x+2 < w || edges&HaveRight != 0 {
			e = int(src[srcOff+x+2])
		} else {
			e = int(src[srcOff+w-1])
		}
		sum[x+1] = int32(a + bb + c + d + e)
		sumsq[x+1] = int32(a*a + bb*bb + c*c + d*d + e*e)
		a, bb, c, d = bb, c, d, e
	}
}

func sgrBox35RowH[P levels.Pixel](b3 sums, off3 int, b5 sums, off5 int, left [][4]P, leftRow int, src []P, srcOff, w int, edges EdgeFlags) {
	sgrBox3RowH(b3, off3, left, leftRow, src, srcOff, w, edges)
	sgrBox5RowH(b5, off5, left, leftRow, src, srcOff, w, edges)
}

func sgrBoxRowV(b sums, ptrs []int, out sums, outOff, w int) {
	outSq, outS := out.rowSq(outOff)[:w+2], out.rowS(outOff)[:w+2]
	clear(outSq)
	clear(outS)
	for _, p := range ptrs {
		sq, s := b.rowSq(p)[:w+2], b.rowS(p)[:w+2]
		for x := range outSq {
			outSq[x] += sq[x]
			outS[x] += s[x]
		}
	}
}

func sgrCalcRowAB(ab sums, off, w int, s uint32, bitdepthMax, n int, oneByX uint32) {
	bitdepthMin8 := bitdepth(bitdepthMax) - 8
	aa, bb := ab.rowSq(off)[:w+2], ab.rowS(off)[:w+2]
	for i := range aa {
		a := (int(aa[i]) + (1<<(2*bitdepthMin8))>>1) >> (2 * bitdepthMin8)
		b := (int(bb[i]) + (1<<bitdepthMin8)>>1) >> bitdepthMin8
		p := uint32(max(a*n-b*b, 0))
		z := (p*s + 1<<19) >> 20
		x := uint32(sgrXByX[min(z, 255)])
		aa[i] = int32((x*uint32(bb[i])*oneByX + 1<<11) >> 12)
		bb[i] = int32(x)
	}
}

func sgrBox3Vert(b sums, ptrs []int, ab sums, abOff, w int, s uint32, bitdepthMax int) {
	sgrBoxRowV(b, ptrs[:3], ab, abOff, w)
	sgrCalcRowAB(ab, abOff, w, s, bitdepthMax, 9, 455)
	rotate(ptrs, 3)
}

func sgrBox5Vert(b sums, ptrs []int, ab sums, abOff, w int, s uint32, bitdepthMax int) {
	sgrBoxRowV(b, ptrs[:5], ab, abOff, w)
	sgrCalcRowAB(ab, abOff, w, s, bitdepthMax, 25, 164)
	rotate5x2(ptrs)
}

func sgrBox3HV[P levels.Pixel](b sums, ptrs []int, ab sums, abOff int, left [][4]P, leftRow int,
	src []P, srcOff, w int, s uint32, edges EdgeFlags, bitdepthMax int,
) {
	sgrBox3RowH(b, ptrs[2], left, leftRow, src, srcOff, w, edges)
	sgrBox3Vert(b, ptrs, ab, abOff, w, s, bitdepthMax)
}

func sgrFinishFilterRow1[P levels.Pixel](tmp []int32, src []P, srcOff int, ab sums, ptrs []int, w int) {
	a0, a1, a2 := ab.rowSq(ptrs[0]), ab.rowSq(ptrs[1]), ab.rowSq(ptrs[2])
	b0, b1, b2 := ab.rowS(ptrs[0]), ab.rowS(ptrs[1]), ab.rowS(ptrs[2])
	for i := range w {
		j := i + 1
		a := (b1[j]+b1[j-1]+b1[j+1]+b0[j]+b2[j])*4 + (b0[j-1]+b2[j-1]+b0[j+1]+b2[j+1])*3
		b := (a1[j]+a1[j-1]+a1[j+1]+a0[j]+a2[j])*4 + (a0[j-1]+a2[j-1]+a0[j+1]+a2[j+1])*3
		tmp[i] = (b - a*int32(src[srcOff+i]) + 1<<8) >> 9
	}
}

func sgrFinishFilter2[P levels.Pixel](tmp []int32, src []P, srcOff, stride int, ab sums, ptrs []int, w, h int) {
	a0, a1 := ab.rowSq(ptrs[0]), ab.rowSq(ptrs[1])
	b0, b1 := ab.rowS(ptrs[0]), ab.rowS(ptrs[1])
	for i := range w {
		j := i + 1
		a := (b0[j]+b1[j])*6 + (b0[j-1]+b1[j-1]+b0[j+1]+b1[j+1])*5
		b := (a0[j]+a1[j])*6 + (a0[j-1]+a1[j-1]+a0[j+1]+a1[j+1])*5
		tmp[i] = (b - a*int32(src[srcOff+i]) + 1<<8) >> 9
	}
	if h <= 1 {
		return
	}
	tmp = tmp[filterOutStride:]
	srcOff += stride
	for i := range w {
		j := i + 1
		a := b1[j]*6 + (b1[j-1]+b1[j+1])*5
		b := a1[j]*6 + (a1[j-1]+a1[j+1])*5
		tmp[i] = (b - a*int32(src[srcOff+i]) + 1<<7) >> 8
	}
}

func sgrWeightedRow1[P levels.Pixel](dst []P, t1 []int32, w, w1, bitdepthMax int) {
	for i := range w {
		v := w1 * int(t1[i])
		dst[i] = P(iclip(int(dst[i])+(v+1<<10)>>11, 0, bitdepthMax))
	}
}

func sgrWeighted2[P levels.Pixel](dst []P, dstOff, stride int, t1, t2 []int32, w, h, w0, w1, bitdepthMax int) {
	for j := range h {
		for i := range w {
			v := w0*int(t1[j*filterOutStride+i]) + w1*int(t2[j*filterOutStride+i])
			d := &dst[dstOff+j*stride+i]
			*d = P(iclip(int(*d)+(v+1<<10)>>11, 0, bitdepthMax))
		}
	}
}

func sgrFinish1[P levels.Pixel](dst []P, dstOff *int, stride int, ab sums, ptrs []int, w, w1, bitdepthMax int) {
	var tmp [filterOutStride]int32
	sgrFinishFilterRow1(tmp[:], dst, *dstOff, ab, ptrs, w)
	sgrWeightedRow1(dst[*dstOff:], tmp[:], w, w1, bitdepthMax)
	*dstOff += stride
	rotate(ptrs, 3)
}

func sgrFinish2[P levels.Pixel](dst []P, dstOff *int, stride int, ab sums, ptrs []int, w, h, w1, bitdepthMax int) {
	var tmp [2 * filterOutStride]int32
	sgrFinishFilter2(tmp[:], dst, *dstOff, stride, ab, ptrs, w, h)
	sgrWeightedRow1(dst[*dstOff:], tmp[:], w, w1, bitdepthMax)
	*dstOff += stride
	if h > 1 {
		sgrWeightedRow1(dst[*dstOff:], tmp[filterOutStride:], w, w1, bitdepthMax)
		*dstOff += stride
	}
	rotate(ptrs, 2)
}

func sgrFinishMix[P levels.Pixel](dst []P, dstOff *int, stride int, ab5 sums, ptrs5 []int, ab3 sums, ptrs3 []int,
	w, h, w0, w1, bitdepthMax int,
) {
	var tmp5, tmp3 [2 * filterOutStride]int32
	sgrFinishFilter2(tmp5[:], dst, *dstOff, stride, ab5, ptrs5, w, h)
	sgrFinishFilterRow1(tmp3[:], dst, *dstOff, ab3, ptrs3, w)
	if h > 1 {
		sgrFinishFilterRow1(tmp3[filterOutStride:], dst, *dstOff+stride, ab3, ptrs3[1:], w)
	}
	sgrWeighted2(dst, *dstOff, stride, tmp5[:], tmp3[:], w, h, w0, w1, bitdepthMax)
	*dstOff += h * stride
	rotate(ptrs5, 2)
	rotate(ptrs3, 4)
}

func rowOffsets(ptrs []int) {
	for i := range ptrs {
		ptrs[i] = i * bufStride
	}
}

func sgr3x3[P levels.Pixel](dst []P, stride int, left [][4]P, lpf []P, lpfOff int,
	w, h int, params *Params, edges EdgeFlags, bitdepthMax int,
) {
	var sumsqBuf, sumBuf, aBuf, bBuf [bufStride*3 + 16]int32
	b := sums{sumsqBuf[:], sumBuf[:]}
	ab := sums{aBuf[:], bBuf[:]}
	var ptrs, rows, abPtrs [3]int
	rowOffsets(rows[:])
	rowOffsets(abPtrs[:])
	s1, w1 := params.Sgr.S1, int(params.Sgr.W1)
	src, dstOff, leftRow := 0, 0, 0
	lpfBottom := lpfOff + 6*stride

	if edges&HaveTop != 0 {
		ptrs = rows

		sgrBox3RowH(b, rows[0], nil, 0, lpf, lpfOff, w, edges)
		lpfOff += stride
		sgrBox3RowH(b, rows[1], nil, 0, lpf, lpfOff, w, edges)

		sgrBox3HV(b, ptrs[:], ab, abPtrs[2], left, leftRow, dst, src, w, s1, edges, bitdepthMax)
		leftRow++
		src += stride
		rotate(abPtrs[:], 3)

		if h--; h <= 0 {
			goto vert1
		}

		sgrBox3HV(b, ptrs[:], ab, abPtrs[2], left, leftRow, dst, src, w, s1, edges, bitdepthMax)
		leftRow++
		src += stride
		rotate(abPtrs[:], 3)

		if h--; h <= 0 {
			goto vert2
		}
	} else {
		ptrs = [3]int{rows[0], rows[0], rows[0]}

		sgrBox3RowH(b, rows[0], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox3Vert(b, ptrs[:], ab, abPtrs[2], w, s1, bitdepthMax)
		rotate(abPtrs[:], 3)

		if h--; h <= 0 {
			goto vert1
		}

		ptrs[2] = rows[1]

		sgrBox3HV(b, ptrs[:], ab, abPtrs[2], left, leftRow, dst, src, w, s1, edges, bitdepthMax)
		leftRow++
		src += stride
		rotate(abPtrs[:], 3)

		if h--; h <= 0 {
			goto vert2
		}

		ptrs[2] = rows[2]
	}

	for {
		sgrBox3HV(b, ptrs[:], ab, abPtrs[2], left, leftRow, dst, src, w, s1, edges, bitdepthMax)
		leftRow++
		src += stride

		sgrFinish1(dst, &dstOff, stride, ab, abPtrs[:], w, w1, bitdepthMax)
		if h--; h <= 0 {
			break
		}
	}

	if edges&HaveBottom == 0 {
		goto vert2
	}

	sgrBox3HV(b, ptrs[:], ab, abPtrs[2], nil, 0, lpf, lpfBottom, w, s1, edges, bitdepthMax)
	lpfBottom += stride

	sgrFinish1(dst, &dstOff, stride, ab, abPtrs[:], w, w1, bitdepthMax)

	sgrBox3HV(b, ptrs[:], ab, abPtrs[2], nil, 0, lpf, lpfBottom, w, s1, edges, bitdepthMax)

	sgrFinish1(dst, &dstOff, stride, ab, abPtrs[:], w, w1, bitdepthMax)
	return

vert2:
	ptrs[2] = ptrs[1]
	sgrBox3Vert(b, ptrs[:], ab, abPtrs[2], w, s1, bitdepthMax)

	sgrFinish1(dst, &dstOff, stride, ab, abPtrs[:], w, w1, bitdepthMax)

output1:
	ptrs[2] = ptrs[1]
	sgrBox3Vert(b, ptrs[:], ab, abPtrs[2], w, s1, bitdepthMax)

	sgrFinish1(dst, &dstOff, stride, ab, abPtrs[:], w, w1, bitdepthMax)
	return

vert1:
	ptrs[2] = ptrs[1]
	sgrBox3Vert(b, ptrs[:], ab, abPtrs[2], w, s1, bitdepthMax)
	rotate(abPtrs[:], 3)
	goto output1
}

func sgr5x5[P levels.Pixel](dst []P, stride int, left [][4]P, lpf []P, lpfOff int,
	w, h int, params *Params, edges EdgeFlags, bitdepthMax int,
) {
	var sumsqBuf, sumBuf [bufStride*5 + 16]int32
	var aBuf, bBuf [bufStride*2 + 16]int32
	b := sums{sumsqBuf[:], sumBuf[:]}
	ab := sums{aBuf[:], bBuf[:]}
	var ptrs, rows [5]int
	var abPtrs [2]int
	rowOffsets(rows[:])
	rowOffsets(abPtrs[:])
	s0, w0 := params.Sgr.S0, int(params.Sgr.W0)
	src, dstOff, leftRow := 0, 0, 0
	lpfBottom := lpfOff + 6*stride

	if edges&HaveTop != 0 {
		ptrs = [5]int{rows[0], rows[0], rows[1], rows[2], rows[3]}

		sgrBox5RowH(b, rows[0], nil, 0, lpf, lpfOff, w, edges)
		lpfOff += stride
		sgrBox5RowH(b, rows[1], nil, 0, lpf, lpfOff, w, edges)

		sgrBox5RowH(b, rows[2], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto vert1
		}

		sgrBox5RowH(b, rows[3], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride
		sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
		rotate(abPtrs[:], 2)

		if h--; h <= 0 {
			goto vert2
		}

		ptrs[3] = rows[4]
	} else {
		ptrs = [5]int{rows[0], rows[0], rows[0], rows[0], rows[0]}

		sgrBox5RowH(b, rows[0], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto vert1
		}

		ptrs[4] = rows[1]

		sgrBox5RowH(b, rows[1], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
		rotate(abPtrs[:], 2)

		if h--; h <= 0 {
			goto vert2
		}

		ptrs[3] = rows[2]
		ptrs[4] = rows[3]

		sgrBox5RowH(b, rows[2], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto odd
		}

		sgrBox5RowH(b, rows[3], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
		sgrFinish2(dst, &dstOff, stride, ab, abPtrs[:], w, 2, w0, bitdepthMax)

		if h--; h <= 0 {
			goto vert2
		}

		ptrs[3] = rows[4]
	}

	for {
		sgrBox5RowH(b, ptrs[3], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		if h--; h <= 0 {
			goto odd
		}

		sgrBox5RowH(b, ptrs[4], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
		sgrFinish2(dst, &dstOff, stride, ab, abPtrs[:], w, 2, w0, bitdepthMax)
		if h--; h <= 0 {
			break
		}
	}

	if edges&HaveBottom == 0 {
		goto vert2
	}

	sgrBox5RowH(b, ptrs[3], nil, 0, lpf, lpfBottom, w, edges)
	lpfBottom += stride
	sgrBox5RowH(b, ptrs[4], nil, 0, lpf, lpfBottom, w, edges)

output2:
	sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
	sgrFinish2(dst, &dstOff, stride, ab, abPtrs[:], w, 2, w0, bitdepthMax)
	return

vert2:
	ptrs[3] = ptrs[2]
	ptrs[4] = ptrs[2]
	goto output2

odd:
	ptrs[4] = ptrs[3]

	sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
	sgrFinish2(dst, &dstOff, stride, ab, abPtrs[:], w, 2, w0, bitdepthMax)

output1:
	ptrs[3] = ptrs[2]
	ptrs[4] = ptrs[2]

	sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
	sgrFinish2(dst, &dstOff, stride, ab, abPtrs[:], w, 1, w0, bitdepthMax)
	return

vert1:
	ptrs[4] = ptrs[3]

	sgrBox5Vert(b, ptrs[:], ab, abPtrs[1], w, s0, bitdepthMax)
	rotate(abPtrs[:], 2)

	goto output1
}

func sgrMix[P levels.Pixel](dst []P, stride int, left [][4]P, lpf []P, lpfOff int,
	w, h int, params *Params, edges EdgeFlags, bitdepthMax int,
) {
	var sumsq5Buf, sum5Buf [bufStride*5 + 16]int32
	var sumsq3Buf, sum3Buf [bufStride*3 + 16]int32
	var a5Buf, b5Buf [bufStride*2 + 16]int32
	var a3Buf, b3Buf [bufStride*4 + 16]int32
	b5 := sums{sumsq5Buf[:], sum5Buf[:]}
	b3 := sums{sumsq3Buf[:], sum3Buf[:]}
	ab5 := sums{a5Buf[:], b5Buf[:]}
	ab3 := sums{a3Buf[:], b3Buf[:]}
	var p5, rows5 [5]int
	var p3, rows3 [3]int
	var ab5Ptrs [2]int
	var ab3Ptrs [4]int
	rowOffsets(rows5[:])
	rowOffsets(rows3[:])
	rowOffsets(ab5Ptrs[:])
	rowOffsets(ab3Ptrs[:])
	sgr := params.Sgr
	w0, w1 := int(sgr.W0), int(sgr.W1)
	src, dstOff, leftRow := 0, 0, 0
	lpfBottom := lpfOff + 6*stride

	if edges&HaveTop != 0 {
		p5 = [5]int{rows5[0], rows5[0], rows5[1], rows5[2], rows5[3]}
		p3 = rows3

		sgrBox35RowH(b3, rows3[0], b5, rows5[0], nil, 0, lpf, lpfOff, w, edges)
		lpfOff += stride
		sgrBox35RowH(b3, rows3[1], b5, rows5[1], nil, 0, lpf, lpfOff, w, edges)

		sgrBox35RowH(b3, rows3[2], b5, rows5[2], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		rotate(ab3Ptrs[:], 4)

		if h--; h <= 0 {
			goto vert1
		}

		sgrBox35RowH(b3, p3[2], b5, rows5[3], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride
		sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
		rotate(ab5Ptrs[:], 2)
		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		rotate(ab3Ptrs[:], 4)

		if h--; h <= 0 {
			goto vert2
		}

		p5[3] = rows5[4]
	} else {
		p5 = [5]int{rows5[0], rows5[0], rows5[0], rows5[0], rows5[0]}
		p3 = [3]int{rows3[0], rows3[0], rows3[0]}

		sgrBox35RowH(b3, rows3[0], b5, rows5[0], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		rotate(ab3Ptrs[:], 4)

		if h--; h <= 0 {
			goto vert1
		}

		p5[4] = rows5[1]
		p3[2] = rows3[1]

		sgrBox35RowH(b3, rows3[1], b5, rows5[1], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
		rotate(ab5Ptrs[:], 2)
		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		rotate(ab3Ptrs[:], 4)

		if h--; h <= 0 {
			goto vert2
		}

		p5[3] = rows5[2]
		p5[4] = rows5[3]
		p3[2] = rows3[2]

		sgrBox35RowH(b3, rows3[2], b5, rows5[2], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		rotate(ab3Ptrs[:], 4)

		if h--; h <= 0 {
			goto odd
		}

		sgrBox35RowH(b3, p3[2], b5, rows5[3], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		sgrFinishMix(dst, &dstOff, stride, ab5, ab5Ptrs[:], ab3, ab3Ptrs[:], w, 2, w0, w1, bitdepthMax)

		if h--; h <= 0 {
			goto vert2
		}

		p5[3] = rows5[4]
	}

	for {
		sgrBox35RowH(b3, p3[2], b5, p5[3], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		rotate(ab3Ptrs[:], 4)

		if h--; h <= 0 {
			goto odd
		}

		sgrBox35RowH(b3, p3[2], b5, p5[4], left, leftRow, dst, src, w, edges)
		leftRow++
		src += stride

		sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
		sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
		sgrFinishMix(dst, &dstOff, stride, ab5, ab5Ptrs[:], ab3, ab3Ptrs[:], w, 2, w0, w1, bitdepthMax)
		if h--; h <= 0 {
			break
		}
	}

	if edges&HaveBottom == 0 {
		goto vert2
	}

	sgrBox35RowH(b3, p3[2], b5, p5[3], nil, 0, lpf, lpfBottom, w, edges)
	lpfBottom += stride
	sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
	rotate(ab3Ptrs[:], 4)

	sgrBox35RowH(b3, p3[2], b5, p5[4], nil, 0, lpf, lpfBottom, w, edges)

output2:
	sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
	sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
	sgrFinishMix(dst, &dstOff, stride, ab5, ab5Ptrs[:], ab3, ab3Ptrs[:], w, 2, w0, w1, bitdepthMax)
	return

vert2:
	p5[3] = p5[2]
	p5[4] = p5[2]

	p3[2] = p3[1]
	sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
	rotate(ab3Ptrs[:], 4)

	p3[2] = p3[1]

	goto output2

odd:
	p5[4] = p5[3]

	p3[2] = p3[1]

	sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
	sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
	sgrFinishMix(dst, &dstOff, stride, ab5, ab5Ptrs[:], ab3, ab3Ptrs[:], w, 2, w0, w1, bitdepthMax)

output1:
	p5[3] = p5[2]
	p5[4] = p5[2]

	p3[2] = p3[1]

	sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
	sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
	rotate(ab3Ptrs[:], 4)
	sgrFinishMix(dst, &dstOff, stride, ab5, ab5Ptrs[:], ab3, ab3Ptrs[:], w, 1, w0, w1, bitdepthMax)
	return

vert1:
	p5[4] = p5[3]

	p3[2] = p3[1]

	sgrBox5Vert(b5, p5[:], ab5, ab5Ptrs[1], w, sgr.S0, bitdepthMax)
	rotate(ab5Ptrs[:], 2)
	sgrBox3Vert(b3, p3[:], ab3, ab3Ptrs[3], w, sgr.S1, bitdepthMax)
	rotate(ab3Ptrs[:], 4)

	goto output1
}
