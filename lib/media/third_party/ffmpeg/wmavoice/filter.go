// Various filters for ACELP-based codecs
// Copyright (c) 2008 Vladimir Voroshilov
//
// The scalar product:
// Copyright 2005 Balatoni Denes
// Copyright 2006 Loren Merritt
//
// This file is part of FFmpeg.
//
// FFmpeg is free software; you can redistribute it and/or
// modify it under the terms of the GNU Lesser General Public
// License as published by the Free Software Foundation; either
// version 2.1 of the License, or (at your option) any later version.
//
// FFmpeg is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the GNU
// Lesser General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public
// License along with FFmpeg; if not, write to the Free Software
// Foundation, Inc., 51 Franklin Street, Fifth Floor, Boston, MA 02110-1301 USA
//
// Translated to Go and changed for lys in 2026.
//
// SPDX-License-Identifier: LGPL-2.1-or-later

package wmavoice

// dot is the scalar product of a and as much of b.
func dot(a, b []float32) (sum float32) {
	b = b[:len(a)]
	for i, v := range a {
		sum += float32(v * b[i])
	}
	return sum
}

// interpolate fills the n samples of signal at start from those pitch
// earlier, a fraction of a sample of one in steps further: filter is the
// one-sided filter at that resolution.
func interpolate(signal []float32, start, n, pitch int, filter []float32, steps, fraction int) {
	taps := len(filter) / steps
	for i := range n {
		at := start - pitch + i
		var v float32
		for tap := range taps {
			v += float32(signal[at+tap] * filter[tap*steps+fraction])
			v += float32(signal[at-tap-1] * filter[(tap+1)*steps-fraction])
		}
		signal[start+i] = v
	}
}

// synthesize filters in by the inverse of the linear prediction lpc to
// signal, which starts with as many samples of its past as lpc has
// coefficients. The number of samples is a multiple of four.
func synthesize(signal, lpc, in []float32) {
	order := len(lpc)
	l0, l1, l2, l3 := lpc[0], lpc[1], lpc[2], lpc[3]
	// Four samples at once are first predicted from those before them all,
	// then the later ones from the earlier.
	a, b, c := l0, l1, l2
	b -= float32(l0 * l0)
	c -= float32(l1 * l0)
	c -= float32(l0 * b)
	for n := 0; n+order < len(signal); n += 4 {
		past := signal[n:][:order+4]
		p0, p1, p2, p3 := past[order-4], past[order-3], past[order-2], past[order-1]
		x := in[n:][:4]
		o0, o1, o2, o3 := x[0], x[1], x[2], x[3]
		o0 -= float32(l2 * p1)
		o1 -= float32(l2 * p2)
		o2 -= float32(l2 * p3)
		o0 -= float32(l1 * p2)
		o1 -= float32(l1 * p3)
		o0 -= float32(l0 * p3)
		o0 -= float32(l3 * p0)
		o1 -= float32(l3 * p1)
		o2 -= float32(l3 * p2)
		o3 -= float32(l3 * p3)
		for i := 4; i+1 < order; i += 2 {
			p3 = past[order-1-i]
			v := lpc[i]
			o0 -= float32(v * p3)
			o1 -= float32(v * p0)
			o2 -= float32(v * p1)
			o3 -= float32(v * p2)
			p2 = past[order-2-i]
			v = lpc[i+1]
			o0 -= float32(v * p2)
			o1 -= float32(v * p3)
			o2 -= float32(v * p0)
			o3 -= float32(v * p1)
			p0, p2 = p2, p0
			p1 = p3
		}
		t0, t1, t2 := o0, o1, o2
		o3 -= float32(a * t2)
		o2 -= float32(a * t1)
		o1 -= float32(a * t0)
		o3 -= float32(b * t1)
		o2 -= float32(b * t0)
		o3 -= float32(c * t0)
		past[order], past[order+1], past[order+2], past[order+3] = o0, o1, o2, o3
	}
}

// predictionError sets out to what the linear prediction lpc misses signal
// by, which starts with as many samples of its past as lpc has
// coefficients.
func predictionError(out, lpc, signal []float32) {
	order := len(lpc)
	for n := range out {
		past := signal[n:][:order+1]
		v := past[order]
		for i, coef := range lpc {
			v += float32(coef * past[order-1-i])
		}
		out[n] = v
	}
}

// tilt subtracts from each of samples the one before it times factor.
func tilt(samples []float32, factor float32) {
	for i := len(samples) - 1; i > 0; i-- {
		samples[i] -= float32(factor * samples[i-1])
	}
}

// highPass removes what is slower than speech, with the memory given.
func highPass(samples []float32, memory *[2]float32) {
	const (
		zero0, zero1 = -1.99997, 1.0
		pole0, pole1 = -1.9330735188, 0.93589198496
		gain         = 0.93980580475
	)
	for i, v := range samples {
		t := float32(gain*v) - float32(pole0*memory[0]) - float32(pole1*memory[1])
		samples[i] = t + float32(zero0*memory[0]) + float32(zero1*memory[1])
		memory[1], memory[0] = memory[0], t
	}
}
