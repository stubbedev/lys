// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import (
	"math/rand/v2"
	"testing"
)

// TestCodesFillTheCodeSpace counts the code words each set leaves unused,
// which a wrong length or a missing code changes.
func TestCodesFillTheCodeSpace(t *testing.T) {
	const unit = 1 << 20
	sets := map[string][][]code{
		"inter patterns": {interPatterns[0][:], interPatterns[1][:], interPatterns[2][:], interPatterns[3][:]},
		"intra pattern":  {intraPattern[:]},
		"luma AC":        {lowMotionLumaCodes[:], highMotionLumaCodes[:], midRateLumaCodes[:]},
		"AC":             {lowMotionCodes[:], highMotionCodes[:], midRateCodes[:]},
		"DC":             {dcCodes[0][0][:], dcCodes[0][1][:], dcCodes[1][0][:], dcCodes[1][1][:]},
		"types":          {oldTypes[:], oldIntraChroma[:]},
	}
	// The codes Microsoft took from MPEG-4 leave those of nine zeros, and
	// the encoders dropped the last ones of its own that nothing uses.
	unused := map[string]map[int]int{
		"inter patterns": {0: 1, 3: 1},
		"luma AC":        {2: unit >> 9},
		"AC":             {2: unit >> 9},
		"DC":             {0: 8, 1: 16, 2: 1, 3: 4},
	}
	for name, tables := range sets {
		for i, codes := range tables {
			filled := 0
			for _, c := range codes {
				if c.size > 0 {
					filled += unit >> c.size
				}
			}
			if got, want := unit-filled, unused[name][i]; got != want {
				t.Errorf("%s %d: %d of %d code words unused, want %d", name, i, got, unit, want)
			}
		}
	}
}

// TestConsecutiveCodesFillTheCodeSpace adds up the codes stated by their
// lengths alone.
func TestConsecutiveCodesFillTheCodeSpace(t *testing.T) {
	const unit = 1 << 20
	check := func(name string, i, n int, size func(k int) uint8) {
		t.Helper()
		filled := 0
		for k := range n {
			filled += unit >> size(k)
		}
		if filled != unit {
			t.Errorf("%s %d: %d of %d code words", name, i, filled, unit)
		}
	}
	for i := range motionSizes {
		check("motion", i, len(motionSizes[i]), func(k int) uint8 { return motionSizes[i][k] })
	}
	sized := func(name string, i int, codes []sizedCode) {
		t.Helper()
		check(name, i, len(codes), func(k int) uint8 { return codes[k].size })
	}
	for i := range x8FineOrients {
		sized("fine directions", i, x8FineOrients[i][:])
	}
	for i := range x8CoarseOrients {
		sized("coarse directions", i, x8CoarseOrients[i][:])
	}
	for fine := range x8DCCodes {
		for i := range x8DCCodes[fine] {
			sized("X8 DC", i, x8DCCodes[fine][i][:])
			sized("X8 AC", i, x8ACCodes[fine][0][i][:])
			sized("X8 AC of more", i, x8ACCodes[fine][1][i][:])
		}
	}
}

func TestLoneDCTransformsAsABlock(t *testing.T) {
	for name, transform := range map[string]blockTransform{"simple": simpleTransform, "version 8": wmv2Transform} {
		for dc := -2048; dc < 2048; dc++ {
			b := [blockCoefs]int16{int16(dc)}
			transform.block(&b)
			want := transform.flat(int16(dc))
			for i, v := range b {
				if int32(v) != want {
					t.Fatalf("%s: DC %d makes %d at %d, want %d", name, dc, v, i, want)
				}
			}
		}
	}
}

// TestPredictionAveragesSamples compares predictions made in words with
// those made by sample.
func TestPredictionAveragesSamples(t *testing.T) {
	const stride, rows = 16, 8
	rnd := rand.New(rand.NewPCG(8, 2))
	var src [stride * (rows + 1)]uint8
	for i := range src {
		src[i] = uint8(rnd.Uint32())
	}
	for halves := range 4 {
		for _, truncate := range []bool{false, true} {
			var got [stride * rows]uint8
			predict(got[:], stride, src[:], stride, rows, halves, truncate)
			right, down := halves&halfRight, halves/halfDown*stride
			bias := 2
			if truncate {
				bias = 1
				if halves != halfRight|halfDown {
					bias = 0
				}
			}
			for i := range got {
				if i%stride >= blockSize {
					continue
				}
				sum := int(src[i]) + int(src[i+right]) + int(src[i+down]) + int(src[i+right+down])
				if want := uint8((sum + bias) >> 2); got[i] != want {
					t.Fatalf("halves %d, truncating %t: %d at %d, want %d", halves, truncate, got[i], i, want)
				}
			}
		}
	}
}
