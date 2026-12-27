package vc1

// The inverse transforms of Annex A, in place on a block of rows eight
// apart: rows are transformed first and rounded to eighths, then columns
// and rounded by 7 bits.
const (
	rowRound = 4
	rowShift = 3
	colRound = 64
	colShift = 7
)

// even8 are the sums the even coefficients of an eight-point transform
// make, at the first four points and mirrored at the last.
func even8(s0, s2, s4, s6, round int32) (e0, e1, e2, e3 int32) {
	a, b := 12*(s0+s4)+round, 12*(s0-s4)+round
	c, d := 16*s2+6*s6, 6*s2-16*s6
	return a + c, b + d, b - d, a - c
}

// odd8 are those of the odd coefficients, negated at the mirrored points.
func odd8(s1, s3, s5, s7 int32) (o0, o1, o2, o3 int32) {
	return 16*s1 + 15*s3 + 9*s5 + 4*s7,
		15*s1 - 4*s3 - 16*s5 - 9*s7,
		9*s1 - 16*s3 + 4*s5 + 15*s7,
		4*s1 - 9*s3 + 15*s5 - 16*s7
}

// four are the points of a four-point transform.
func four(s0, s1, s2, s3, round int32) (r0, r1, r2, r3 int32) {
	a, b := 17*(s0+s2)+round, 17*(s0-s2)+round
	c, d := 22*s1+10*s3, 10*s1-22*s3
	return a + c, b + d, b - d, a - c
}

// The transforms' results have 10 bits and what lies between them 13, so
// nothing in them narrows a value a conforming stream makes.
func narrow(v int32) int16 { return int16(v) } //nolint:gosec // see above

func rows8(b *[blockCoefs]int16, from, to int) {
	for y := from; y < to; y++ {
		r := (*[blockSize]int16)(b[y*blockSize:])
		if r[1]|r[2]|r[3]|r[4]|r[5]|r[6]|r[7] == 0 {
			v := narrow((12*int32(r[0]) + rowRound) >> rowShift)
			*r = [blockSize]int16{v, v, v, v, v, v, v, v}
			continue
		}
		e0, e1, e2, e3 := even8(int32(r[0]), int32(r[2]), int32(r[4]), int32(r[6]), rowRound)
		o0, o1, o2, o3 := odd8(int32(r[1]), int32(r[3]), int32(r[5]), int32(r[7]))
		r[0], r[7] = narrow((e0+o0)>>rowShift), narrow((e0-o0)>>rowShift)
		r[1], r[6] = narrow((e1+o1)>>rowShift), narrow((e1-o1)>>rowShift)
		r[2], r[5] = narrow((e2+o2)>>rowShift), narrow((e2-o2)>>rowShift)
		r[3], r[4] = narrow((e3+o3)>>rowShift), narrow((e3-o3)>>rowShift)
	}
}

func rows4(b *[blockCoefs]int16, from, to, left int) {
	for y := from; y < to; y++ {
		r := (*[blockSize / 2]int16)(b[y*blockSize+left:])
		r0, r1, r2, r3 := four(int32(r[0]), int32(r[1]), int32(r[2]), int32(r[3]), rowRound)
		*r = [blockSize / 2]int16{
			narrow(r0 >> rowShift), narrow(r1 >> rowShift), narrow(r2 >> rowShift), narrow(r3 >> rowShift),
		}
	}
}

// columns8 rounds the last four points up by one more, as the standard's
// vector C8 does.
func columns8(b *[blockCoefs]int16, from, to int) {
	for x := from; x < to; x++ {
		c := b[x:]
		_ = c[7*blockSize]
		e0, e1, e2, e3 := even8(int32(c[0]), int32(c[2*blockSize]), int32(c[4*blockSize]), int32(c[6*blockSize]), colRound)
		o0, o1, o2, o3 := odd8(int32(c[blockSize]), int32(c[3*blockSize]), int32(c[5*blockSize]), int32(c[7*blockSize]))
		c[0], c[7*blockSize] = narrow((e0+o0)>>colShift), narrow((e0-o0+1)>>colShift)
		c[blockSize], c[6*blockSize] = narrow((e1+o1)>>colShift), narrow((e1-o1+1)>>colShift)
		c[2*blockSize], c[5*blockSize] = narrow((e2+o2)>>colShift), narrow((e2-o2+1)>>colShift)
		c[3*blockSize], c[4*blockSize] = narrow((e3+o3)>>colShift), narrow((e3-o3+1)>>colShift)
	}
}

func columns4(b *[blockCoefs]int16, top, from, to int) {
	for x := from; x < to; x++ {
		c := b[top*blockSize+x:]
		_ = c[3*blockSize]
		r0, r1, r2, r3 := four(int32(c[0]), int32(c[blockSize]), int32(c[2*blockSize]), int32(c[3*blockSize]), colRound)
		c[0], c[blockSize] = narrow(r0>>colShift), narrow(r1>>colShift)
		c[2*blockSize], c[3*blockSize] = narrow(r2>>colShift), narrow(r3>>colShift)
	}
}

// flat8 is what an 8x8 transform makes of a lone DC, the same at every
// point.
func flat8(dc int16) int16 {
	v := (12*int32(dc) + rowRound) >> rowShift
	return narrow((12*v + colRound) >> colShift)
}

// invert turns the coefficients of a block into its residual.
func invert(b *[blockCoefs]int16, t transform) {
	const half = blockSize / 2
	switch t.shape() {
	case transform8x8:
		rows8(b, 0, blockSize)
		columns8(b, 0, blockSize)
	case transform8x4:
		if t&quadsTop != 0 {
			rows8(b, 0, half)
			columns4(b, 0, 0, blockSize)
		}
		if t&quadsBottom != 0 {
			rows8(b, half, blockSize)
			columns4(b, half, 0, blockSize)
		}
	case transform4x8:
		if t&quadsLeft != 0 {
			rows4(b, 0, blockSize, 0)
			columns8(b, 0, half)
		}
		if t&quadsRight != 0 {
			rows4(b, 0, blockSize, half)
			columns8(b, half, blockSize)
		}
	case transform4x4:
		for q := range 4 {
			if t>>q&1 != 0 {
				top, left := q/2*half, q%2*half
				rows4(b, top, top+half, left)
				columns4(b, top, left, left+half)
			}
		}
	}
}
