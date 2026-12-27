package theora

// residue is what a block adds to its predictor, or the dequantized
// coefficients it is the transform of, in natural order.
type residue [blockCoeffs]int32

// The cosines of multiples of π/16 in 16 fraction bits (section
// 7.9.3.1).
const (
	cos1 = 64277
	cos2 = 60547
	cos3 = 54491
	cos4 = 46341
	cos5 = 36410
	cos6 = 25080
	cos7 = 12785
)

// inverse is the two-dimensional inverse DCT (section 7.9.3.2) in place:
// of each row, then of each column.
func (r *residue) inverse() {
	for i := 0; i < blockCoeffs; i += blockSize {
		row := (*[blockSize]int32)(r[i : i+blockSize])
		if row[0]|row[1]|row[2]|row[3]|row[4]|row[5]|row[6]|row[7] == 0 {
			continue
		}
		inverseDCT(row)
	}
	for i := range blockSize {
		column := [blockSize]int32{r[i], r[8+i], r[16+i], r[24+i], r[32+i], r[40+i], r[48+i], r[56+i]}
		inverseDCT(&column)
		for j, v := range column {
			r[j*blockSize+i] = (v + 8) >> 4
		}
	}
}

// inverseDCT is the one-dimensional inverse DCT of values of 16 bits, by
// the steps section 7.9.3.1 lays down: decoding is defined by them.
func inverseDCT(y *[blockSize]int32) {
	t0 := cos4 * wrap(y[0]+y[4]) >> 16
	t1 := cos4 * wrap(y[0]-y[4]) >> 16
	t2 := cos6*y[2]>>16 - cos2*y[6]>>16
	t3 := cos2*y[2]>>16 + cos6*y[6]>>16
	t4 := cos7*y[1]>>16 - cos1*y[7]>>16
	t5 := cos3*y[5]>>16 - cos5*y[3]>>16
	t6 := cos5*y[5]>>16 + cos3*y[3]>>16
	t7 := cos1*y[1]>>16 + cos7*y[7]>>16

	t4, t5 = t4+t5, cos4*wrap(t4-t5)>>16
	t7, t6 = t7+t6, cos4*wrap(t7-t6)>>16
	t0, t3 = t0+t3, t0-t3
	t1, t2 = t1+t2, t1-t2
	t6, t5 = t6+t5, t6-t5

	y[0], y[7] = wrap(t0+t7), wrap(t0-t7)
	y[1], y[6] = wrap(t1+t6), wrap(t1-t6)
	y[2], y[5] = wrap(t2+t5), wrap(t2-t5)
	y[3], y[4] = wrap(t3+t4), wrap(t3-t4)
}

// wrap keeps the low 16 bits of v, signed.
func wrap(v int32) int32 { return int32(int16(v)) } //nolint:gosec // the truncation the specification has
