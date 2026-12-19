package dv

import "github.com/stubbedev/lys/lib/media/internal/dct"

// dctMode is ITU-R BT.1618-1 § 2.2.1's DCT mode.
type dctMode uint8

const (
	mode88 dctMode = iota
	mode248
	modes
)

const blockCoefficients = 64

// order is BT.1618-1 Fig. 27 as printed.
var order = [modes][blockCoefficients]uint8{
	mode88: {
		1, 2, 6, 7, 15, 16, 28, 29,
		3, 5, 8, 14, 17, 27, 30, 43,
		4, 9, 13, 18, 26, 31, 42, 44,
		10, 12, 19, 25, 32, 41, 45, 54,
		11, 20, 24, 33, 40, 46, 53, 55,
		21, 23, 34, 39, 47, 52, 56, 61,
		22, 35, 38, 48, 51, 57, 60, 62,
		36, 37, 49, 50, 58, 59, 63, 64,
	},
	mode248: {
		1, 3, 7, 19, 21, 35, 37, 51,
		5, 9, 17, 23, 33, 39, 49, 53,
		11, 15, 25, 31, 41, 47, 55, 61,
		13, 27, 29, 43, 45, 57, 59, 63,
		2, 4, 8, 20, 22, 36, 38, 52,
		6, 10, 18, 24, 34, 40, 50, 54,
		12, 16, 26, 32, 42, 48, 56, 62,
		14, 28, 30, 44, 46, 58, 60, 64,
	},
}

// area is BT.1618-1 Fig. 28 as printed.
var area = [modes][blockCoefficients]uint8{
	mode88: {
		0, 0, 0, 1, 1, 1, 2, 2,
		0, 0, 1, 1, 1, 2, 2, 2,
		0, 1, 1, 1, 2, 2, 2, 3,
		1, 1, 1, 2, 2, 2, 3, 3,
		1, 1, 2, 2, 2, 3, 3, 3,
		1, 2, 2, 2, 3, 3, 3, 3,
		2, 2, 2, 3, 3, 3, 3, 3,
		2, 2, 3, 3, 3, 3, 3, 3,
	},
	mode248: {
		0, 0, 1, 1, 1, 2, 2, 3,
		0, 1, 1, 2, 2, 2, 3, 3,
		1, 1, 2, 2, 2, 3, 3, 3,
		1, 2, 2, 2, 3, 3, 3, 3,
		0, 0, 1, 1, 2, 2, 2, 3,
		0, 1, 1, 2, 2, 2, 3, 3,
		1, 1, 2, 2, 2, 3, 3, 3,
		1, 2, 2, 3, 3, 3, 3, 3,
	},
}

const (
	areas   = 4
	classes = 4
	maxQNO  = 15
	// largeClass is the class § 2.3.4's initial scaling halves.
	largeClass = 3
)

// stepRows is BT.1618-1 Table 23's rows; a class's QNO 15 lies on row
// classRow[class].
var stepRows = [...][areas]uint8{
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 1},
	{1, 1, 1, 2},
	{1, 1, 2, 2},
	{1, 1, 2, 2},
	{1, 2, 2, 4},
	{1, 2, 2, 4},
	{2, 2, 4, 4},
	{2, 2, 4, 4},
	{2, 4, 4, 8},
	{2, 4, 4, 8},
	{4, 4, 8, 8},
	{4, 4, 8, 8},
	{4, 8, 8, 16},
	{4, 8, 8, 16},
	{8, 8, 16, 16},
	{8, 8, 16, 16},
}

var classRow = [classes]int{0, 3, 6, 5}

func steps(class, qno uint8) [areas]float32 {
	row := stepRows[classRow[class]+maxQNO-int(qno)]
	var s [areas]float32
	for i, step := range row {
		s[i] = float32(step)
		if class == largeClass {
			s[i] *= 2
		}
	}
	return s
}

const dcWeight = 0.25

// unweight is the inverse of BT.1618-1 § 2.2.2's weights, CSm being
// 2·dct.Cm.
var unweight = func() [modes][blockCoefficients]float32 {
	cs := func(m float64) float64 { return 2 * m }
	cs1, cs2, cs3, cs4 := cs(dct.C1), cs(dct.C2), cs(dct.C3), cs(dct.C4)
	cs5, cs6, cs7 := cs(dct.C5), cs(dct.C6), cs(dct.C7)
	w := [8]float64{1, cs4 / (4 * cs7 * cs2), cs4 / (2 * cs6), 1 / (2 * cs5), 7.0 / 8, cs4 / cs3, cs4 / cs2, cs4 / cs1}
	var u [modes][blockCoefficients]float32
	for v := range 8 {
		for h := range 8 {
			i := v*8 + h
			u[mode88][i] = float32(2 / (w[h] * w[v]))
			u[mode248][i] = float32(2 / (w[h] * w[2*(v%4)]))
		}
	}
	u[mode88][0], u[mode248][0] = 1/dcWeight, 1/dcWeight
	return u
}()

var scan = func() [modes][blockCoefficients]uint8 {
	var s [modes][blockCoefficients]uint8
	for m := range modes {
		for i, o := range order[m] {
			s[m][o-1] = uint8(i)
		}
	}
	return s
}()

// sdCoding is BT.1618-1 § 2.2 to 2.5.
type sdCoding struct{ blockAreas []blockArea }

func (c sdCoding) areas() []blockArea { return c.blockAreas }

func (sdCoding) start(b *block, _ plane, mode, _ bool, class, qno uint8) bool {
	m := mode88
	if mode {
		m = mode248
	}
	b.mode = m
	b.scale = scale{scan: &scan[m], area: &area[m], weight: &unweight[m], step: steps(class, qno)}
	return true
}
