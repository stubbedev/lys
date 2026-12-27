// SPDX-License-Identifier: MIT

package nellymoser

import (
	"math"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// transform is the inverse MDCT of a half's coefficients, by the DCT-IV it
// folds into. That is so short, and speech so slow, that the sum itself is
// cheap enough: 128 products a sample.
type transform struct {
	// basis[m][k] is cos(π/n·(m+½)(k+½)).
	basis [halfSamples][halfSamples]float32
	// window is the rising half of the sine window over two halves.
	window [halfSamples]float32
}

// shared is the one transform, made when the first decoder is.
var shared struct {
	once      sync.Once
	transform transform
}

func sharedTransform() *transform {
	shared.once.Do(shared.transform.fill)
	return &shared.transform
}

func (t *transform) fill() {
	const turn = math.Pi / (4 * halfSamples)
	for m := range t.basis {
		for k := range t.basis[m] {
			t.basis[m][k] = float32(gomath.Cos(turn * float64((2*m+1)*(2*k+1))))
		}
		t.window[m] = float32(gomath.Sin(turn * float64(2*m+1)))
	}
}

// synthesize is the samples of spectrum over those the half before left in
// overlap, where it leaves its own for the next.
func (t *transform) synthesize(samples, spectrum *[halfSamples]float32, overlap *[halfSamples / 2]float32) {
	for i := range overlap {
		before, now := overlap[len(overlap)-1-i], t.sum(len(overlap)+i, spectrum)
		rise, fall := t.window[i], t.window[halfSamples-1-i]
		samples[i] = float32(now*rise) - float32(before*fall)
		samples[halfSamples-1-i] = -float32(now*fall) - float32(before*rise)
	}
	for i := range overlap {
		overlap[i] = t.sum(i, spectrum)
	}
}

// sum is output m of the DCT-IV of spectrum, whose last coefficients are
// always zero.
func (t *transform) sum(m int, spectrum *[halfSamples]float32) float32 {
	basis := &t.basis[m]
	var a, b, c, d float32
	for k := 0; k < coefficients; k += 4 {
		a += float32(basis[k] * spectrum[k])
		b += float32(basis[k+1] * spectrum[k+1])
		c += float32(basis[k+2] * spectrum[k+2])
		d += float32(basis[k+3] * spectrum[k+3])
	}
	return a + b + (c + d)
}
