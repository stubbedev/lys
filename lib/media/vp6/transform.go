package vp6

// The cosines of the inverse transform, of 16 fraction bits (section 16).
const (
	cos1 = 64277
	cos2 = 60547
	cos3 = 54491
	cos4 = 46341
	cos5 = 36410
	cos6 = 25080
	cos7 = 12785
)

// butterfly is the inverse transform of eight coefficients.
func butterfly(round, c0, c1, c2, c3, c4, c5, c6, c7 int32) [8]int32 {
	mul := func(k, v int32) int32 { return int32(int64(k) * int64(v) >> 16) } //nolint:gosec // k is under 1<<16
	a, b := mul(cos1, c1)+mul(cos7, c7), mul(cos7, c1)-mul(cos1, c7)
	c, d := mul(cos3, c3)+mul(cos5, c5), mul(cos3, c5)-mul(cos5, c3)
	ad, bd := mul(cos4, a-c), mul(cos4, b-d)
	cd, dd := a+c, b+d
	e, f := mul(cos4, c0+c4)+round, mul(cos4, c0-c4)+round
	g, h := mul(cos2, c2)+mul(cos6, c6), mul(cos6, c2)-mul(cos2, c6)
	ed, gd := e-g, e+g
	add, bdd := f+ad, bd-h
	fd, hd := f-ad, bd+h
	return [8]int32{gd + cd, add + hd, add - hd, ed + dd, ed - dd, fd + bdd, fd - bdd, gd - cd}
}

// residual is a block of differences.
type residual [64]int32

// inverse transforms the coefficients.
func (out *residual) inverse(in *coefficients) {
	const round = 8
	var rows residual
	for y := 0; y < 64; y += 8 {
		c := in[y : y+8 : y+8]
		row := butterfly(0, int32(c[0]), int32(c[1]), int32(c[2]), int32(c[3]), int32(c[4]), int32(c[5]), int32(c[6]), int32(c[7]))
		copy(rows[y:], row[:])
	}
	for x := range 8 {
		column := butterfly(round, rows[x], rows[8+x], rows[16+x], rows[24+x], rows[32+x], rows[40+x], rows[48+x], rows[56+x])
		for y, v := range column {
			out[8*y+x] = v >> 4
		}
	}
}

// flat is the difference of every sample of a block with no AC.
func flat(dc int16) int32 { return (int32(dc) + 15) >> 5 }
