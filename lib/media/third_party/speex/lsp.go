// Copyright (C) 1993 David Rowe
// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's lsp.c, quant_lsp.c and math_approx.h
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

import "math"

// lspStage is a codebook the line spectral pairs from the one at first are
// refined by, of rows of the given width in steps of unit.
type lspStage struct {
	codebook     []int8
	first, width int
	unit         float64
}

// The steps of a stage: 1/256, 1/512 and 1/1024 as the reference rounds them.
const (
	lsp256  = 0.0039062
	lsp512  = 0.0019531
	lsp1024 = 0.00097656
)

// lspStageBits is how many bits choose the row of a stage.
const lspStageBits = 6

var (
	lspStagesNarrow = []lspStage{
		{lspNarrow, 0, 10, lsp256},
		{lspNarrowLow1, 0, 5, lsp512},
		{lspNarrowLow2, 0, 5, lsp1024},
		{lspNarrowHigh1, 5, 5, lsp512},
		{lspNarrowHigh2, 5, 5, lsp1024},
	}
	lspStagesNarrowLow = []lspStage{
		{lspNarrow, 0, 10, lsp256},
		{lspNarrowLow1, 0, 5, lsp512},
		{lspNarrowHigh1, 5, 5, lsp512},
	}
	lspStagesHigh = []lspStage{
		{lspHigh1, 0, 8, lsp256},
		{lspHigh2, 0, 8, lsp512},
	}
)

// readLSP reads line spectral pairs, which start out evenly spaced.
func readLSP(lsp []float32, first, spacing float32, stages []lspStage, l layer) {
	for i := range lsp {
		lsp[i] = float32(spacing*float32(i)) + first
	}
	for _, s := range stages {
		row := l.bits.Int(lspStageBits) * s.width
		for i, v := range s.codebook[row : row+s.width] {
			lsp[s.first+i] = float32(float64(lsp[s.first+i]) + float64(s.unit*float64(v)))
		}
	}
}

// interpolateLSP sets out to what lies between the line spectral pairs of the
// frame before and of this one at the subframe, at least margin apart so that
// their filter is stable.
func interpolateLSP(out, before, now []float32, subframe int, margin float32) {
	weight := float32(float32(subframe+1) / subframes)
	for i := range out {
		out[i] = float32((1-weight)*before[i]) + float32(weight*now[i])
	}
	last := len(out) - 1
	out[0] = max(out[0], margin)
	if most := math.Pi - float64(margin); float64(out[last]) > most {
		out[last] = float32(most)
	}
	for i := 1; i < last; i++ {
		if least := out[i-1] + margin; out[i] < least {
			out[i] = least
		}
		if out[i] > out[i+1]-margin {
			out[i] = .5 * (out[i] + out[i+1] - margin)
		}
	}
}

// cosine is the reference's approximation of the cosine of an angle up to pi.
func cosine(x float32) float32 {
	const halfPi = 1.5707963268
	if float64(x) < halfPi {
		return cosineToHalfPi(x)
	}
	return -cosineToHalfPi(float32(math.Pi - float64(x)))
}

func cosineToHalfPi(x float32) float32 {
	x *= x
	v := 0.0414877472 + float32(-0.0012712095*x)
	v = -0.4999124376 + float32(x*v)
	return 0.9999932946 + float32(x*v)
}

// lpcFromLSP sets lpc to the linear prediction of line spectral pairs, by
// multiplying out the two polynomials whose roots they are, a second-order
// section a pair.
func lpcFromLSP(lpc, lsp []float32) {
	// section is what a section of either polynomial has seen last.
	type section struct{ p1, p2, q1, q2 float32 }
	var (
		sections [maxOrder / 2]section
		x        [maxOrder]float32
		p0, q0   float32
	)
	for i, v := range lsp {
		x[i] = 2 * cosine(v)
	}
	p, q := float32(1), float32(1)
	for j := 0; j <= len(lsp); j++ {
		for i := range len(lsp) / 2 {
			s := &sections[i]
			nextP := p - float32(x[2*i]*s.p1) + s.p2
			nextQ := q - float32(x[2*i+1]*s.q1) + s.q2
			s.p1, s.p2, s.q1, s.q2 = p, s.p1, q, s.q1
			p, q = nextP, nextQ
		}
		if j > 0 {
			lpc[j-1] = ((p + p0) + (q - q0)) * .5
		}
		p0, q0 = p, q
		p, q = 0, 0
	}
}

// edgeGains are one over the gains of a linear prediction's filter at the start
// and the end of the spectrum.
func edgeGains(lpc []float32) (start, end float32) {
	start, end = 1, 1
	for i := 0; i < len(lpc); i += 2 {
		end += lpc[i+1] - lpc[i]
		start += lpc[i] + lpc[i+1]
	}
	return start, end
}
