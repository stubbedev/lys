package mpeg2

// The inverse DCT is computed in integers with enough fraction bits to
// round as the exact transform does all but always, well within what
// H.262 Annex A asks (IEEE Std 1180-1990).
const (
	// basisBits is the fraction bits of the basis below, keepBits those
	// the rows keep for the columns.
	basisBits = 20
	keepBits  = 12

	// cN is cos(Nπ/16)/2.
	c1 = 514214
	c2 = 484379
	c3 = 435930
	c4 = 370728
	c5 = 291279
	c6 = 200636
	c7 = 102284
)

// inverse transforms the coefficients into samples in place.
func (b *block) inverse() {
	const (
		rowShift = basisBits - keepBits
		colShift = basisBits + keepBits
	)
	c := &b.coefs
	for y := range blockSize {
		if b.rows>>y&1 == 0 {
			continue
		}
		in := (*[blockSize]int32)(c[y*blockSize:])
		out := inverse8(int64(in[0]), int64(in[1]), int64(in[2]), int64(in[3]), int64(in[4]), int64(in[5]), int64(in[6]), int64(in[7]), 1<<(rowShift-1))
		for x := range out {
			in[x] = int32(out[x] >> rowShift) //nolint:gosec // 12 fraction bits on 15 of samples
		}
	}
	if b.rows == 1 {
		b.flatColumns()
		return
	}
	for x := range blockSize {
		out := inverse8(int64(c[x]), int64(c[8+x]), int64(c[16+x]), int64(c[24+x]), int64(c[32+x]), int64(c[40+x]), int64(c[48+x]), int64(c[56+x]), 1<<(colShift-1))
		for y := range out {
			c[y*blockSize+x] = int32(out[y] >> colShift) //nolint:gosec // a sample
		}
	}
}

// flatColumns is the transform of columns that are their first
// coefficient alone.
func (b *block) flatColumns() {
	const shift = basisBits + keepBits
	first := (*[blockSize]int32)(b.coefs[:])
	for x, v := range first {
		first[x] = int32((int64(v)*c4 + 1<<(shift-1)) >> shift) //nolint:gosec // a sample
	}
	for y := 1; y < blockSize; y++ {
		copy(b.coefs[y*blockSize:], first[:])
	}
}

// inverse8 is the 8-point inverse DCT, with half added to every output
// for the shift that follows. The even coefficients make its symmetric
// half and the odd ones the antisymmetric.
func inverse8(f0, f1, f2, f3, f4, f5, f6, f7, half int64) [blockSize]int64 {
	e0, e1 := c4*(f0+f4)+half, c4*(f0-f4)+half
	e2, e3 := c2*f2+c6*f6, c6*f2-c2*f6
	a0, a1, a2, a3 := e0+e2, e1+e3, e1-e3, e0-e2
	o0 := c1*f1 + c3*f3 + c5*f5 + c7*f7
	o1 := c3*f1 - c7*f3 - c1*f5 - c5*f7
	o2 := c5*f1 - c1*f3 + c7*f5 + c3*f7
	o3 := c7*f1 - c5*f3 + c3*f5 - c1*f7
	return [blockSize]int64{a0 + o0, a1 + o1, a2 + o2, a3 + o3, a3 - o3, a2 - o2, a1 - o1, a0 - o0}
}
