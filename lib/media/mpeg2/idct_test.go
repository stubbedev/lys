package mpeg2

import (
	"math"
	"math/rand/v2"
	"testing"
)

// exactInverse is the inverse DCT of H.262 Annex A as it is defined, or
// the forward one.
func exactTransform(in *[64]float64, inverse bool) [64]float64 {
	var basis [8][8]float64
	for k := range 8 {
		scale := 0.5
		if k == 0 {
			scale = math.Sqrt(0.125)
		}
		for n := range 8 {
			basis[k][n] = scale * math.Cos(float64(2*n+1)*float64(k)*math.Pi/16)
		}
	}
	at := func(k, n int) float64 {
		if inverse {
			return basis[k][n]
		}
		return basis[n][k]
	}
	var rows, out [64]float64
	for y := range 8 {
		for n := range 8 {
			for k := range 8 {
				rows[y*8+n] += float64(in[y*8+k] * at(k, n))
			}
		}
	}
	for x := range 8 {
		for n := range 8 {
			for k := range 8 {
				out[n*8+x] += float64(rows[k*8+x] * at(k, n))
			}
		}
	}
	return out
}

// The inverse DCT meets the bounds of IEEE Std 1180-1990: random blocks of
// each of its ranges are transformed forward, rounded, and back.
func TestTheInverseDCTMeetsIEEE1180(t *testing.T) {
	const blocks = 10000
	for _, limits := range []struct{ low, high int }{{-256, 255}, {-5, 5}, {-300, 300}} {
		rng := rand.New(rand.NewPCG(1, uint64(limits.high)))
		var sum, squares [64]float64
		for range blocks {
			var samples [64]float64
			for i := range samples {
				samples[i] = float64(limits.low + rng.IntN(limits.high-limits.low+1))
			}
			coefs := exactTransform(&samples, false)
			var b block
			for i := range coefs {
				coefs[i] = min(max(math.Round(coefs[i]), minLevel), maxLevel)
				if coefs[i] != 0 {
					b.set(uint8(i), int32(coefs[i]))
				}
			}
			exact := exactTransform(&coefs, true)
			b.inverse()
			for i, v := range b.coefs {
				e := min(max(float64(v), -256), 255) - min(max(math.Round(exact[i]), -256), 255)
				if math.Abs(e) > 1 {
					t.Fatalf("a sample is %d, the exact transform's %.3f", v, exact[i])
				}
				sum[i] += e
				squares[i] += float64(e * e)
			}
		}
		meanError, meanSquare := 0.0, 0.0
		for i := range sum {
			if m := math.Abs(sum[i]) / blocks; m > 0.015 {
				t.Errorf("%v: mean error %.4f at %d, want at most 0.015", limits, m, i)
			}
			if m := squares[i] / blocks; m > 0.06 {
				t.Errorf("%v: mean square error %.4f at %d, want at most 0.06", limits, m, i)
			}
			meanError += sum[i] / (64 * blocks)
			meanSquare += squares[i] / (64 * blocks)
		}
		if math.Abs(meanError) > 0.0015 || meanSquare > 0.02 {
			t.Errorf("%v: mean error %.5f and mean square error %.5f overall, want at most 0.0015 and 0.02", limits, meanError, meanSquare)
		}
	}
}

// A block of a DC alone takes a shorter way to the same samples, with the
// mismatch control's last coefficient or without.
func TestABlockOfDCAloneIsFlat(t *testing.T) {
	for dc := range int32(maxLevel + 1) {
		if !flatDC(int(dc)) {
			continue
		}
		for _, last := range []int32{0, 1} {
			var b block
			b.set(0, dc)
			b.set(lastCoef, last)
			b.inverse()
			for _, v := range b.coefs {
				if v != (dc+4)>>3 {
					t.Fatalf("DC %d with a last coefficient of %d: a sample is %d, want %d", dc, last, v, (dc+4)>>3)
				}
			}
		}
	}
}
