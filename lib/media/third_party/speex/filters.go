// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's filters.c, ltp.c and math_approx.h
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

import "math"

// Every product that is added to something is converted to its own type first,
// which keeps an arm64 from rounding the two as one, and so is every quotient by
// a power of two, which is a product to the compiler. What is computed in
// float64 here the reference computes in double.

// dot is the scalar product of a and as much of b, a multiple of four long. It
// sums as the reference does with SSE, which is how it is built for x86-64.
func dot(a, b []float32) float32 {
	b = b[:len(a)]
	var s0, s1, s2, s3 float32
	for i := 0; i+4 <= len(a); i += 4 {
		s0 += float32(a[i] * b[i])
		s1 += float32(a[i+1] * b[i+1])
		s2 += float32(a[i+2] * b[i+2])
		s3 += float32(a[i+3] * b[i+3])
	}
	return (s0 + s2) + (s1 + s3)
}

// rms is the root mean square of samples, never quite zero.
func rms(samples []float32) float32 {
	var sum float32
	for _, v := range samples {
		sum += float32(v * v)
	}
	return float32(math.Sqrt(.1 + float64(sum/float32(len(samples)))))
}

func sqrt(v float32) float32 { return float32(math.Sqrt(float64(v))) }

// synthesize filters in by the inverse of the linear prediction lpc to out,
// which may be in, with the memory of the samples before.
func synthesize(out, in, lpc, memory []float32) {
	last := len(lpc) - 1
	memory = memory[:last+1]
	for i, x := range in {
		y := x + memory[0]
		for j, c := range lpc[:last] {
			memory[j] = memory[j+1] - float32(c*y)
		}
		memory[last] = float32(lpc[last] * -y)
		out[i] = y
	}
}

// damp sets out to the linear prediction lpc with its poles moved towards the
// origin by the factor.
func damp(out, lpc []float32, factor float32) {
	f := factor
	for i, c := range lpc {
		out[i] = f * c
		f *= factor
	}
}

// highPass is a filter that removes what is slower than speech.
type highPass struct{ zeros, poles [3]float32 }

var (
	narrowHighPass = highPass{
		zeros: [3]float32{0.96446, -1.92879, 0.96446},
		poles: [3]float32{1, -1.92683, 0.93071},
	}
	wideHighPass = highPass{
		zeros: [3]float32{0.98645, -1.97277, 0.98645},
		poles: [3]float32{1, -1.97226, 0.97332},
	}
)

func (f *highPass) filter(samples []float32, memory *[2]float32) {
	for i, x := range samples {
		y := float32(f.zeros[0]*x) + memory[0]
		memory[0] = memory[1] + float32(f.zeros[1]*x) + float32(-f.poles[1]*y)
		memory[1] = float32(f.zeros[2]*x) + float32(-f.poles[2]*y)
		samples[i] = y
	}
}

// noise is a generator of random numbers.
type noise uint32

const noiseSeed noise = 1000

// next is a sample of noise as loud as the given root mean square.
func (n *noise) next(rms float32) float32 {
	*n = 1664525**n + 1013904223
	v := math.Float32frombits(0x3f800000 | uint32(*n)&0x007fffff)
	return float32(3.4642 * float64(rms) * float64(v-1.5))
}
