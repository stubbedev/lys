package vc1

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCodesFillTheCodeSpace(t *testing.T) {
	sets := map[string][][]code{
		"CBPCY of I":          {cbpcyI},
		"CBPCY of P":          cbpcyP[:],
		"CBPCY of interlaced": cbpcyInterlaced[:],
		"motion vectors":      mvDiff[:],
		"one field's vectors": mvDiffOne[:],
		"two fields' vectors": mvDiffTwo[:],
		"DC":                  dcDiff[:],
		"2MVBP":               twoPattern[:],
		"4MVBP":               fourPattern[:],
		"field modes":         fieldModeOne[:],
		"mixed field modes":   fieldModeMixed[:],
		"frame modes":         frameModeTwo[:],
		"4MV frame modes":     frameModeFour[:],
		"TTMB":                ttmbCodes[:],
		"TTBLK":               ttblkCodes[:],
		"SUBBLKPAT":           subblkCodes[:],
		"tiles":               {tile6Codes()},
	}
	for i := range acSpecs {
		sets["AC"] = append(sets["AC"], acSpecs[i].codes)
	}
	const unit = 1 << vlcPeek
	// The standard's own tables leave these many code words of vlcPeek
	// bits unused.
	const (
		unusedTiles = 0x91 << (vlcPeek - 13)
		unusedAC    = unit >> 9
	)
	unused := map[string]map[int]int{"tiles": {0: unusedTiles}, "AC": {4: unusedAC, 5: unusedAC}}
	for name, tables := range sets {
		for i, codes := range tables {
			filled := 0
			for _, c := range codes {
				filled += unit >> c.size
			}
			if want := unit - unused[name][i]; filled != want {
				t.Errorf("%s, table %d: %d of %d code words, want %d", name, i, filled, unit, want)
			}
		}
	}
}

// The matrices of Annex A.
var (
	matrix8 = [][]int{
		{12, 12, 12, 12, 12, 12, 12, 12},
		{16, 15, 9, 4, -4, -9, -15, -16},
		{16, 6, -6, -16, -16, -6, 6, 16},
		{15, -4, -16, -9, 9, 16, 4, -15},
		{12, -12, -12, 12, 12, -12, -12, 12},
		{9, -16, 4, 15, -15, -4, 16, -9},
		{6, -16, 16, -6, -6, 16, -16, 6},
		{4, -9, 15, -16, 16, -15, 9, -4},
	}
	matrix4 = [][]int{
		{17, 17, 17, 17},
		{22, 10, -10, -22},
		{17, -17, -17, 17},
		{10, -22, 22, -10},
	}
)

// transformed is the inverse transform of the h x w coefficients of c at
// (left, top) by the matrix products of Annex A.
func transformed(c, out *[blockCoefs]int16, left, top, w, h int) {
	matrixOf := func(n int) [][]int {
		if n == blockSize {
			return matrix8
		}
		return matrix4
	}
	across, down := matrixOf(w), matrixOf(h)
	var e [blockSize][blockSize]int
	for y := range h {
		for x := range w {
			sum := 4
			for k := range w {
				sum += int(c[(top+y)*blockSize+left+k]) * across[k][x]
			}
			e[y][x] = sum >> 3
		}
	}
	for y := range h {
		for x := range w {
			sum := 64
			if h == blockSize && y >= h/2 {
				sum++
			}
			for k := range h {
				sum += e[k][x] * down[k][y]
			}
			out[(top+y)*blockSize+left+x] = int16(sum >> 7)
		}
	}
}

func TestInverseTransforms(t *testing.T) {
	sizes := map[transform][2]int{
		transform8x8: {8, 8}, transform8x4: {8, 4}, transform4x8: {4, 8}, transform4x4: {4, 4},
	}
	rnd := rand.New(rand.NewPCG(421, 0))
	for shape, size := range sizes {
		for range 200 {
			var c, want [blockCoefs]int16
			for range 1 + rnd.IntN(12) {
				c[rnd.IntN(blockCoefs)] = int16(rnd.IntN(801) - 400)
			}
			for top := 0; top < blockSize; top += size[1] {
				for left := 0; left < blockSize; left += size[0] {
					transformed(&c, &want, left, top, size[0], size[1])
				}
			}
			got := c
			invert(&got, shape|quadrants)
			if got != want {
				t.Fatalf("transform %dx%d of %v:\n got %v\nwant %v", size[0], size[1], c, got, want)
			}
		}
	}
}

func TestLoneDCTransformsAsABlock(t *testing.T) {
	for dc := -2048; dc < 2048; dc++ {
		c := [blockCoefs]int16{int16(dc)}
		invert(&c, transform8x8|quadrants)
		want := flat8(int16(dc))
		if slices.ContainsFunc(c[:], func(v int16) bool { return v != want }) {
			t.Fatalf("DC %d: %v, want %d everywhere", dc, c, want)
		}
	}
}
