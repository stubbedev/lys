// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"math"
	"math/bits"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The blocks of the versions are of powers of two samples.
const (
	minBlockBits = 6
	maxBlockBits = 13
)

// block is what decoding a block of one length takes, the same in every
// decoder.
type block struct {
	// window is the rising half of the sine window over two blocks.
	window []float32
	mdct   mdct
}

// blocks are those of the lengths a decoder has asked for.
var blocks [maxBlockBits - minBlockBits + 1]struct {
	once  sync.Once
	block block
}

// blockOf is the block of 1<<log2 samples.
func blockOf(log2 int) *block {
	b := &blocks[log2-minBlockBits]
	b.once.Do(func() { b.block = block{window: sineWindow(1 << log2), mdct: newMDCT(1 << log2)} })
	return &b.block
}

func sineWindow(n int) []float32 {
	w := make([]float32, n)
	for i := range w {
		w[i] = float32(gomath.Sin((float64(i) + 0.5) * math.Pi / float64(2*n)))
	}
	return w
}

// mdct is the inverse MDCT of n coefficients, by a complex FFT of n/2 points
// between two rotations.
type mdct struct {
	rotation []complex64
	reversed []uint16
	stages   [][]twiddles
}

// twiddles are the roots the second to fourth inputs of a radix-4 butterfly are
// turned by.
type twiddles [3]complex64

func newMDCT(n int) mdct {
	half := n / 2
	log2 := bits.TrailingZeros(uint(half))
	t := mdct{rotation: make([]complex64, half), reversed: make([]uint16, half)}
	for k := range half {
		t.rotation[k] = root((float64(k) + 0.125) / float64(2*n))
		t.reversed[k] = uint16(bits.Reverse(uint(k)) >> (bits.UintSize - log2))
	}
	for quarter := firstStage(log2); quarter < half; quarter *= 4 {
		stage := make([]twiddles, quarter)
		for k := range stage {
			turn := float64(k) / float64(4*quarter)
			stage[k] = twiddles{root(2 * turn), root(turn), root(3 * turn)}
		}
		t.stages = append(t.stages, stage)
	}
	return t
}

// firstStage is how many points the first butterflies of an FFT of 1<<log2
// points have, so that radix-4 ones make up the rest.
func firstStage(log2 int) int {
	if log2%2 == 0 {
		return 4
	}
	return 2
}

// root is the complex number of length one at the angle of so many turns.
func root(turns float64) complex64 {
	s, c := gomath.Sincos(2 * math.Pi * turns)
	return complex(float32(c), float32(s))
}

func times(a, b complex64) complex64 {
	return complex(
		float32(real(a)*real(b))-float32(imag(a)*imag(b)),
		float32(real(a)*imag(b))+float32(imag(a)*real(b)),
	)
}

// inverse turns the n coefficients into the middle n of the 2n samples of their
// inverse MDCT, negated and unscaled: the samples before and after mirror them,
// the ones before with the sign changed. work holds n/2 numbers.
func (t *mdct) inverse(samples, coefficients []float32, work []complex64) {
	half := len(t.rotation)
	z := work[:half]
	coefficients, samples = coefficients[:2*half], samples[:2*half]
	for k, w := range t.rotation {
		z[t.reversed[k]] = times(complex(coefficients[2*half-1-2*k], coefficients[2*k]), w)
	}
	t.transform(z)
	for k, w := range t.rotation {
		v := times(z[k], w)
		samples[2*k] = -real(v)
		samples[2*half-1-2*k] = imag(v)
	}
}

// transform is the FFT of z, in bit-reversed order, in place.
func (t *mdct) transform(z []complex64) {
	if len(t.stages) > 0 && len(t.stages[0]) == 2 {
		for i := 0; i+1 < len(z); i += 2 {
			z[i], z[i+1] = z[i]+z[i+1], z[i]-z[i+1]
		}
	} else {
		for i := 0; i+3 < len(z); i += 4 {
			p := z[i : i+4 : i+4]
			p[0], p[1], p[2], p[3] = butterfly(p[0], p[1], p[2], p[3])
		}
	}
	for _, stage := range t.stages {
		n := len(stage)
		for start := 0; start < len(z); start += 4 * n {
			p0, p1 := z[start:start+n], z[start+n:start+2*n]
			p2, p3 := z[start+2*n:start+3*n], z[start+3*n:start+4*n]
			p1, p2, p3 = p1[:len(p0)], p2[:len(p0)], p3[:len(p0)]
			for k := range stage {
				w := &stage[k]
				p0[k], p1[k], p2[k], p3[k] = butterfly(p0[k], times(p1[k], w[0]), times(p2[k], w[1]), times(p3[k], w[2]))
			}
		}
	}
}

// butterfly is the FFT of four points whose middle two are swapped.
func butterfly(a, c, b, d complex64) (complex64, complex64, complex64, complex64) {
	even, evenLess := a+c, a-c
	odd, turned := b+d, complex(imag(d)-imag(b), real(b)-real(d))
	return even + odd, evenLess + turned, even - odd, evenLess - turned
}
