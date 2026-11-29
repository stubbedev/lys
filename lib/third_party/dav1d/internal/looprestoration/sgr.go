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
	sumsq, sum := b.rowSq(off)[:w+2], b.rowS(off)[:w+2]
	a := edgePixel(left, leftRow, -2, src, srcOff, edges)
	bb := edgePixel(left, leftRow, -1, src, srcOff, edges)
	n := w + 2
	if edges&HaveRight == 0 {
		n = w
	}
	row := src[srcOff : srcOff+n]
	for x, v := range row {
		c := int(v)
		sum[x] = int32(a + bb + c)
		sumsq[x] = int32(a*a + bb*bb + c*c)
		a, bb = bb, c
	}
	c := int(src[srcOff+w-1])
	for x := n; x < w+2; x++ {
		sum[x] = int32(a + bb + c)
		sumsq[x] = int32(a*a + bb*bb + c*c)
		a, bb = bb, c
	}
}

func sgrBox5RowH[P levels.Pixel](b sums, off int, left [][4]P, leftRow int, src []P, srcOff, w int, edges EdgeFlags) {
	sumsq, sum := b.rowSq(off)[:w+2], b.rowS(off)[:w+2]
	a := edgePixel(left, leftRow, -3, src, srcOff, edges)
	bb := edgePixel(left, leftRow, -2, src, srcOff, edges)
	c := edgePixel(left, leftRow, -1, src, srcOff, edges)
	d := int(src[srcOff])
	n := w + 2
	if edges&HaveRight == 0 {
		n = max(w-1, 0)
	}
	row := src[srcOff+1 : srcOff+1+n]
	for x, v := range row {
		e := int(v)
		sum[x] = int32(a + bb + c + d + e)
		sumsq[x] = int32(a*a + bb*bb + c*c + d*d + e*e)
		a, bb, c, d = bb, c, d, e
	}
	e := int(src[srcOff+w-1])
	for x := n; x < w+2; x++ {
		sum[x] = int32(a + bb + c + d + e)
		sumsq[x] = int32(a*a + bb*bb + c*c + d*d + e*e)
		a, bb, c, d = bb, c, d, e
	}
}

func sgrBox35RowH[P levels.Pixel](b3 sums, off3 int, b5 sums, off5 int, left [][4]P, leftRow int, src []P, srcOff, w int, edges EdgeFlags) {
	sgrBox3RowH(b3, off3, left, leftRow, src, srcOff, w, edges)
	sgrBox5RowH(b5, off5, left, leftRow, src, srcOff, w, edges)
}

func sgrBoxRowV(b sums, ptrs []int, out sums, outOff, w int) {
	outSq, outS := out.rowSq(outOff)[:w+2], out.rowS(outOff)[:w+2]
	if len(ptrs) == 3 {
		q0, q1, q2 := b.rowSq(ptrs[0])[:len(outSq)], b.rowSq(ptrs[1])[:len(outSq)], b.rowSq(ptrs[2])[:len(outSq)]
		s0, s1, s2 := b.rowS(ptrs[0])[:len(outS)], b.rowS(ptrs[1])[:len(outS)], b.rowS(ptrs[2])[:len(outS)]
		for x := range outSq {
			outSq[x] = q0[x] + q1[x] + q2[x]
		}
		for x := range outS {
			outS[x] = s0[x] + s1[x] + s2[x]
		}
		return
	}
	q0, q1, q2 := b.rowSq(ptrs[0])[:len(outSq)], b.rowSq(ptrs[1])[:len(outSq)], b.rowSq(ptrs[2])[:len(outSq)]
	q3, q4 := b.rowSq(ptrs[3])[:len(outSq)], b.rowSq(ptrs[4])[:len(outSq)]
	s0, s1, s2 := b.rowS(ptrs[0])[:len(outS)], b.rowS(ptrs[1])[:len(outS)], b.rowS(ptrs[2])[:len(outS)]
	s3, s4 := b.rowS(ptrs[3])[:len(outS)], b.rowS(ptrs[4])[:len(outS)]
	for x := range outSq {
		outSq[x] = q0[x] + q1[x] + q2[x] + q3[x] + q4[x]
	}
	for x := range outS {
		outS[x] = s0[x] + s1[x] + s2[x] + s3[x] + s4[x]
	}
}

func sgrCalcRowAB(ab sums, off, w int, s uint32, bitdepthMax, n int, oneByX uint32) {
	bitdepthMin8 := bitdepth(bitdepthMax) - 8
	aa, bb := ab.rowSq(off)[:w+2], ab.rowS(off)[:w+2]
	bb = bb[:len(aa)]
	shA, shB := uint(2*bitdepthMin8), uint(bitdepthMin8)
	rndA, rndB := (1<<shA)>>1, (1<<shB)>>1
	for i, va := range aa {
		a := (int(va) + rndA) >> shA
		b := (int(bb[i]) + rndB) >> shB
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
	out := tmp[:w]
	px := src[srcOff:][:len(out)]
	neighbours := func(r0, r1, r2 []int32, i int) int32 {
		return (r1[i+1]+r1[i]+r1[i+2]+r0[i+1]+r2[i+1])*4 + (r0[i]+r2[i]+r0[i+2]+r2[i+2])*3
	}
	a0, a1, a2 := ab.rowSq(ptrs[0])[:w+2], ab.rowSq(ptrs[1])[:w+2], ab.rowSq(ptrs[2])[:w+2]
	b0, b1, b2 := ab.rowS(ptrs[0])[:w+2], ab.rowS(ptrs[1])[:w+2], ab.rowS(ptrs[2])[:w+2]
	for i := range out {
		a := neighbours(b0, b1, b2, i)
		b := neighbours(a0, a1, a2, i)
		out[i] = (b - a*int32(px[i]) + 1<<8) >> 9
	}
}

func sgrFinishFilter2[P levels.Pixel](tmp []int32, src []P, srcOff, stride int, ab sums, ptrs []int, w, h int) {
	a0, a1 := ab.rowSq(ptrs[0])[:w+2], ab.rowSq(ptrs[1])[:w+2]
	b0, b1 := ab.rowS(ptrs[0])[:w+2], ab.rowS(ptrs[1])[:w+2]
	six := func(r0, r1 []int32, i int) int32 {
		return (r0[i+1]+r1[i+1])*6 + (r0[i]+r1[i]+r0[i+2]+r1[i+2])*5
	}
	out := tmp[:w]
	px := src[srcOff:][:len(out)]
	for i := range out {
		a := six(b0, b1, i)
		b := six(a0, a1, i)
		out[i] = (b - a*int32(px[i]) + 1<<8) >> 9
	}
	if h <= 1 {
		return
	}
	out = tmp[filterOutStride:][:w]
	px = src[srcOff+stride:][:len(out)]
	for i := range out {
		a := b1[i+1]*6 + (b1[i]+b1[i+2])*5
		b := a1[i+1]*6 + (a1[i]+a1[i+2])*5
		out[i] = (b - a*int32(px[i]) + 1<<7) >> 8
	}
}

func sgrWeightedRow1[P levels.Pixel](dst []P, t1 []int32, w, w1, bitdepthMax int) {
	out := dst[:w]
	t := t1[:len(out)]
	for i, v := range out {
		out[i] = P(min(max(int(v)+(w1*int(t[i])+1<<10)>>11, 0), bitdepthMax))
	}
}

func sgrWeighted2[P levels.Pixel](dst []P, dstOff, stride int, t1, t2 []int32, w, h, w0, w1, bitdepthMax int) {
	for j := range h {
		out := dst[dstOff+j*stride:][:w]
		u := t1[j*filterOutStride:][:len(out)]
		v := t2[j*filterOutStride:][:len(out)]
		for i, d := range out {
			out[i] = P(min(max(int(d)+(w0*int(u[i])+w1*int(v[i])+1<<10)>>11, 0), bitdepthMax))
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
