// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"math"
	"math/rand/v2"
	"testing"
)

// The transform gives the middle half of the inverse MDCT its definition does, negated.
func TestInverseMDCTIsItsDefinition(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for log2 := minBlockBits; log2 <= 10; log2++ {
		n := 1 << log2
		coefficients, samples := make([]float32, n), make([]float32, n)
		for i := range coefficients {
			coefficients[i] = float32(rng.Float64()*2 - 1)
		}
		blockOf(log2).mdct.inverse(samples, coefficients, make([]complex64, n/2))
		for i, got := range samples {
			var want float64
			for k, c := range coefficients {
				want -= float64(c) * math.Cos(math.Pi/float64(n)*(float64(i+n/2)+0.5+float64(n)/2)*(float64(k)+0.5))
			}
			if math.Abs(float64(got)-want) > 1e-4 {
				t.Fatalf("sample %d of %d: %v, want %v", i, n, got, want)
			}
		}
	}
}
