package mpeg2

import "github.com/stubbedev/lys/lib/media/internal/msb"

// The quantiser matrices, in the order the headers load them.
const (
	matrixIntra = iota
	matrixNonIntra
	matrixChromaIntra
	matrixChromaNonIntra
	matrixCount
)

// matrices are the quantiser matrices in effect, in raster order.
type matrices [matrixCount][64]uint8

// defaultIntraMatrix is the intra matrix of 6.3.11; the non-intra one is
// flat.
var defaultIntraMatrix = [64]uint8{
	8, 16, 19, 22, 26, 27, 29, 34,
	16, 16, 22, 24, 27, 29, 34, 37,
	19, 22, 26, 27, 29, 34, 34, 38,
	22, 22, 26, 27, 29, 34, 37, 40,
	22, 26, 27, 29, 32, 35, 40, 48,
	26, 27, 29, 32, 35, 40, 48, 58,
	26, 27, 29, 34, 38, 46, 56, 69,
	27, 29, 35, 38, 46, 56, 69, 83,
}

const flatWeight = 16

func defaultMatrices() matrices {
	m := matrices{matrixIntra: defaultIntraMatrix, matrixChromaIntra: defaultIntraMatrix}
	for i := range 64 {
		m[matrixNonIntra][i], m[matrixChromaNonIntra][i] = flatWeight, flatWeight
	}
	return m
}

// read loads the matrices named that the header has: a flag, then 64
// weights in zigzag order. One for luma holds for chroma too, until a
// chroma one is loaded.
func (m *matrices) read(r *msb.Reader, which ...int) {
	for _, w := range which {
		if !r.Flag() {
			continue
		}
		for _, at := range &zigzag {
			m[w][at] = uint8(r.Read(8)) //nolint:gosec // eight bits
		}
		if w < matrixChromaIntra {
			m[w+matrixChromaIntra] = m[w]
		}
	}
}

// zigzag and alternate are the scans of Figures 7-2 and 7-3: where in a
// block, in raster order, each coefficient goes.
var (
	zigzag = [64]uint8{
		0, 1, 8, 16, 9, 2, 3, 10,
		17, 24, 32, 25, 18, 11, 4, 5,
		12, 19, 26, 33, 40, 48, 41, 34,
		27, 20, 13, 6, 7, 14, 21, 28,
		35, 42, 49, 56, 57, 50, 43, 36,
		29, 22, 15, 23, 30, 37, 44, 51,
		58, 59, 52, 45, 38, 31, 39, 46,
		53, 60, 61, 54, 47, 55, 62, 63,
	}
	alternate = [64]uint8{
		0, 8, 16, 24, 1, 9, 2, 10,
		17, 25, 32, 40, 48, 56, 57, 49,
		41, 33, 26, 18, 3, 11, 4, 12,
		19, 27, 34, 42, 50, 58, 35, 43,
		51, 59, 20, 28, 5, 13, 6, 14,
		21, 29, 36, 44, 52, 60, 37, 45,
		53, 61, 22, 30, 7, 15, 23, 31,
		38, 46, 54, 62, 39, 47, 55, 63,
	}
)

// nonLinearScale is the quantiser scale of each code where q_scale_type
// is set, Table 7-6; where it is not, a code's scale is twice the code.
var nonLinearScale = [32]uint8{
	0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 14, 16, 18, 20, 22,
	24, 28, 32, 36, 40, 44, 48, 52, 56, 64, 72, 80, 88, 96, 104, 112,
}
