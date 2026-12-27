// Power of two FFT and the half-complex transforms:
// Copyright (c) Lynne
// Copyright (c) 2008 Loren Merritt
// Copyright (c) 2002 Fabrice Bellard
// Partly based on libdjbfft by D. J. Bernstein
//
// The angles of the filter tables and the use of the transforms:
// Copyright (c) 2009 Reimar Döffinger <Reimar.Doeffinger@gmx.de>
// Copyright (c) 2009 Ronald S. Bultje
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

import (
	"math"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

const (
	transformSize = 128
	fftSize       = transformSize / 2
	// fftStages is how many stages of four the FFT has.
	fftStages = 3
)

// bin is a complex number of a spectrum.
type bin struct{ re, im float32 }

// spectrum is that of transformSize real samples, from 0 to half their
// rate.
type spectrum [transformSize/2 + 1]bin

func (a bin) times(b bin) bin {
	return bin{
		re: float32(a.re*b.re) - float32(a.im*b.im),
		im: float32(a.re*b.im) + float32(a.im*b.re),
	}
}

func (a bin) plus(b bin) bin  { return bin{a.re + b.re, a.im + b.im} }
func (a bin) minus(b bin) bin { return bin{a.re - b.re, a.im - b.im} }

// realTransform is the Fourier transform of transformSize real samples, by
// one of half as many complex ones.
type realTransform struct {
	order [fftSize]uint8
	// roots are the first powers of exp(-2*pi*i/transformSize).
	roots [transformSize]bin
}

func newRealTransform() *realTransform {
	t := &realTransform{}
	for i := range t.order {
		for v, stage := i, 0; stage < fftStages; stage++ {
			t.order[i] = t.order[i]<<2 | uint8(v&3)
			v >>= 2
		}
	}
	for i := range t.roots {
		sin, cos := gomath.Sincos(2 * math.Pi * float64(i) / transformSize)
		t.roots[i] = bin{float32(cos), float32(-sin)}
	}
	return t
}

// fft transforms x, which is in t.order.
func (t *realTransform) fft(x *[fftSize]bin) {
	for size := 1; size < fftSize; size *= 4 {
		stride := transformSize / (4 * size)
		for k := range size {
			w1, w2, w3 := t.roots[k*stride], t.roots[2*k*stride], t.roots[3*k*stride]
			for i := k; i < fftSize; i += 4 * size {
				a, b := x[i], x[i+size].times(w1)
				c, d := x[i+2*size].times(w2), x[i+3*size].times(w3)
				ac, bd := a.plus(c), b.plus(d)
				e, f := a.minus(c), b.minus(d)
				x[i], x[i+2*size] = ac.plus(bd), ac.minus(bd)
				x[i+size] = bin{e.re + f.im, e.im - f.re}
				x[i+3*size] = bin{e.re - f.im, e.im + f.re}
			}
		}
	}
}

// forward sets out to the spectrum of in.
func (t *realTransform) forward(out *spectrum, in *[transformSize]float32) {
	var x [fftSize]bin
	for i, from := range t.order {
		x[i] = bin{in[2*from], in[2*from+1]}
	}
	t.fft(&x)
	out[0] = bin{re: x[0].re + x[0].im}
	out[fftSize] = bin{re: x[0].re - x[0].im}
	out[fftSize/2] = bin{x[fftSize/2].re, -x[fftSize/2].im}
	for i := 1; i < fftSize/2; i++ {
		a, b := x[i], x[fftSize-i]
		even := bin{float32(0.5 * (a.re + b.re)), float32(0.5 * (a.im - b.im))}
		odd := bin{0.5 * (a.im + b.im), -0.5 * (a.re - b.re)}.times(t.roots[i])
		out[i] = even.plus(odd)
		out[fftSize-i] = bin{even.re - odd.re, odd.im - even.im}
	}
}

// inverse sets out to transformSize times the samples of the spectrum in.
func (t *realTransform) inverse(out *[transformSize]float32, in *spectrum) {
	var x [fftSize]bin
	// The inverse FFT is the FFT with the parts of the numbers swapped.
	first, last := in[0].re, in[fftSize].re
	x[0] = bin{first - last, first + last}
	for i := 1; i < fftSize; i++ {
		a, b := in[i], in[fftSize-i]
		b.im = -b.im
		even, odd := a.plus(b), a.minus(b)
		root := t.roots[i]
		odd = odd.times(bin{root.re, -root.im})
		z := bin{even.re - odd.im, even.im + odd.re}
		at := t.order[i]
		x[at] = bin{z.im, z.re}
	}
	t.fft(&x)
	for i, v := range x {
		out[2*i], out[2*i+1] = v.im, v.re
	}
}

const (
	// angleSteps is how many steps there are from an angle of 0 to one of
	// half a turn.
	angleSteps = 255
	// hilbertSize is how many angles go into the Hilbert transform.
	hilbertSize = 64
)

// filterTables are what every postfilter shares.
type filterTables struct {
	transform *realTransform
	turns     [2*angleSteps + 1]bin
	// hilbert are the rows of the matrix that shift applies.
	hilbert [hilbertSize + 1][hilbertSize]float32
}

// computed is the tables, built when the first postfilter needs them.
var computed struct {
	once   sync.Once
	tables *filterTables
}

func sharedTables() *filterTables {
	computed.once.Do(func() { computed.tables = newFilterTables() })
	return computed.tables
}

func newFilterTables() *filterTables {
	t := &filterTables{transform: newRealTransform()}
	for i := range angleSteps + 1 {
		v := float32(gomath.Sin(float64(float32((float64(i) + 0.5) * (math.Pi / 512)))))
		t.turns[i].re, t.turns[2*angleSteps-i].re = v, v
		t.turns[angleSteps+i].im = v
	}
	for i := range angleSteps {
		t.turns[i].im = -t.turns[2*angleSteps-i].im
	}
	var column [hilbertSize]float64
	for i := range column {
		column = [hilbertSize]float64{}
		column[i] = 1
		for row, v := range sineTransform(cosineTransform(column[:]))[:hilbertSize+1] {
			t.hilbert[row][i] = float32(v)
		}
	}
	return t
}

// turn is the cosine and sine of an angle in steps, cut off at half a turn.
func (t *filterTables) turn(angle float32) bin {
	switch {
	case angle >= angleSteps:
		return t.turns[2*angleSteps]
	case angle > -angleSteps:
		return t.turns[angleSteps+int(angle)]
	default:
		return t.turns[0]
	}
}

// shift replaces the angles of a filter's frequencies by those its Hilbert
// transform gives.
func (t *filterTables) shift(angles *[hilbertSize + 1]float32) {
	var in [hilbertSize]float32
	copy(in[:], angles[:])
	for i := range t.hilbert {
		angles[i] = dot(t.hilbert[i][:], in[:])
	}
}

// cosineTransform and sineTransform are FFmpeg's DCT-I and DST-I of 64
// samples by a half-complex transform of lengths, 126 and 130, that are no
// multiple of four. For those FFmpeg scales two of the values before the
// transform needs them, and one of the cosine transform's after, and WMA
// Voice reads a value the sine transform leaves behind its output; all of
// that shapes the sound, so all of it is kept.
func cosineTransform(in []float64) []float64 {
	last := len(in) - 1
	x := make([]float64, 2*last)
	copy(x, in)
	for i := 1; i < last; i++ {
		x[len(x)-i] = in[i]
	}
	const scale = 1.0 / hilbertSize
	half, quarter := len(x)/2, len(x)/4
	first, highest := halfTransform(x, scale)
	pair := func(i int) (sum, turned float64) {
		a, b := x[2*i:], x[2*(half-i):]
		sin, cos := gomath.Sincos(2 * math.Pi * float64(i) / float64(len(x)))
		return float64(scale / 2 * (a[0] + b[0])), float64(scale / 2 * (float64((a[1]+b[1])*cos) - float64((a[0]-b[0])*sin)))
	}
	out := make([]float64, half+1)
	for i := 1; i <= quarter; i++ {
		sum, turned := pair(i)
		out[i], out[half-i] = sum+turned, sum-turned
	}
	out[0], out[half] = first, highest
	out[quarter+1] /= scale
	return out
}

func sineTransform(in []float64) []float64 {
	n := len(in) + 1
	x := make([]float64, 2*n)
	for i, v := range in {
		x[i+1], x[len(x)-1-i] = -v, v
	}
	const scale = 1.0 / hilbertSize
	halfTransform(x, scale)
	quarter := len(x) / 4
	out := make([]float64, n)
	for i := 1; i <= quarter; i++ {
		a, b := x[2*i:], x[2*(n-i):]
		sin, cos := gomath.Sincos(2 * math.Pi * float64(i) / float64(len(x)))
		difference := float64(-scale / 2 * (a[1] - b[1]))
		turned := float64(-scale / 2 * (float64((a[1]+b[1])*sin) + float64((a[0]-b[0])*cos)))
		out[i-1], out[n-i-1] = turned-difference, difference+turned
	}
	out[n-1] = x[len(x)-1]
	return out
}

// halfTransform replaces x by the Fourier transform of its samples taken as
// complex pairs, and returns the transform of x itself at 0 and at half the
// sample rate.
func halfTransform(x []float64, scale float64) (first, last float64) {
	n := len(x) / 2
	out := make([]float64, len(x))
	for i := range n {
		for j := range n {
			sin, cos := gomath.Sincos(2 * math.Pi * float64(i*j%n) / float64(n))
			re, im := x[2*j], x[2*j+1]
			out[2*i] += float64(re*cos) + float64(im*sin)
			out[2*i+1] += float64(im*cos) - float64(re*sin)
		}
	}
	copy(x, out)
	first, last = scale*(x[0]+x[1]), scale*(x[0]-x[1])
	x[2*(len(x)/4)] *= scale
	return first, last
}
