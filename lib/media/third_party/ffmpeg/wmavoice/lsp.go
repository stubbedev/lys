// Windows Media Audio Voice decoder.
// Copyright (c) 2009 Ronald S. Bultje
//
// The conversion of LSPs to linear prediction:
// LSP routines for ACELP-based codecs
// Copyright (c) 2007 Reynaldo H. Verdejo Pinochet (QCELP decoder)
// Copyright (c) 2008 Vladimir Voroshilov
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

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// lspCoding is how a stream codes its line spectral pairs, the spectrum of
// the speech as angles that grow from 0 to pi: 10 or 16 of them.
type lspCoding struct {
	count int
	mean  [maxLSPs]float64
	// quantizer picks the interpolation of residual ones.
	quantizer int
	// residual is set while those of a superframe's three frames are coded
	// together, each frame having its own otherwise.
	residual bool
}

func newLSPCoding(flags uint32) lspCoding {
	c := lspCoding{count: 10}
	if flags&flagLSPQuantizer != 0 {
		c.quantizer = 1
	}
	defaults := 0
	if flags&flagLSPDefaults != 0 {
		defaults = 1
	}
	if flags&flagLSP16 != 0 {
		c.count = 16
		copy(c.mean[:], lsp16Mean[defaults][:])
	} else {
		copy(c.mean[:], lsp10Mean[defaults][:])
	}
	return c
}

// even are LSPs evenly apart, those of no signal.
func (c *lspCoding) even() (lsps [maxLSPs]float64) {
	for n := range lsps[:c.count] {
		lsps[n] = math.Pi * float64(n+1) / float64(c.count+1)
	}
	return lsps
}

// stage is one codebook of several whose entries add up: which one a code
// of size bits picks, times scale and plus base.
type stage struct {
	size        uint
	scale, base float64
}

// readCodebook reads the values out, the sum of an entry of each stage of
// table.
func readCodebook(r *msb.Reader, out []float64, table []uint8, stages ...stage) {
	clear(out)
	for _, s := range stages {
		entry := table[r.Int(s.size)*len(out):][:len(out)]
		for i, v := range entry {
			out[i] += s.base + float64(s.scale*float64(v))
		}
		table = table[len(out)<<s.size:]
	}
}

// readFirst reads the LSPs of one frame, less their mean.
func (c *lspCoding) readFirst(r *msb.Reader, lsps *[maxLSPs]float64) {
	if c.count == 10 {
		readCodebook(r, lsps[:10], lsp10First[:],
			stage{8, 5.2187144800e-3, math.Pi * -2.15522e-1},
			stage{6, 1.4626986422e-3, math.Pi * -6.1646e-2},
			stage{5, 9.6179549166e-4, math.Pi * -3.3486e-2},
			stage{5, 1.1325736225e-3, math.Pi * -5.7408e-2})
		return
	}
	readCodebook(r, lsps[:5], lsp16FirstLow[:],
		stage{8, 3.3439586280e-3, math.Pi * -1.27576e-1},
		stage{6, 6.9908173703e-4, math.Pi * -2.4292e-2})
	readCodebook(r, lsps[5:10], lsp16FirstMiddle[:],
		stage{7, 3.3216608306e-3, math.Pi * -1.28094e-1},
		stage{6, 1.0334960326e-3, math.Pi * -3.2128e-2})
	readCodebook(r, lsps[10:16], lsp16FirstHigh[:],
		stage{7, 3.1899104283e-3, math.Pi * -1.29816e-1})
}

// readOne reads the LSPs of one frame.
func (c *lspCoding) readOne(r *msb.Reader, lsps *[maxLSPs]float64) {
	c.readFirst(r, lsps)
	c.centre(lsps)
}

// centre adds the mean and makes the LSPs those of a stable filter.
func (c *lspCoding) centre(lsps *[maxLSPs]float64) {
	for n, mean := range c.mean[:c.count] {
		lsps[n] += mean
	}
	stabilize(lsps[:c.count])
}

// readAll reads the LSPs of a superframe's frames: those of the last, and
// what those of the others differ by from what lies between them and prev,
// those of the superframe before.
func (c *lspCoding) readAll(r *msb.Reader, prev *[maxLSPs]float64, lsps *[framesPerSuperframe][maxLSPs]float64) {
	last := &lsps[framesPerSuperframe-1]
	c.readFirst(r, last)
	index := r.Read(5)
	var weights [2][]float32
	for frame := range weights {
		if c.count == 10 {
			weights[frame] = lsp10Interpolation[c.quantizer][index][frame][:]
		} else {
			weights[frame] = lsp16Interpolation[c.quantizer][index][frame][:]
		}
	}
	var residual [2 * maxLSPs]float64
	c.readResidual(r, &residual)
	for frame, weights := range weights {
		for n, weight := range weights {
			base := last[n]
			between := float64(float64(weight)*(prev[n]-c.mean[n]-base)) + base
			lsps[frame][n] = between - residual[2*n+frame]
		}
		c.centre(&lsps[frame])
	}
	c.centre(last)
}

// readResidual reads the residuals of the first two frames in turn.
func (c *lspCoding) readResidual(r *msb.Reader, out *[2 * maxLSPs]float64) {
	if c.count == 10 {
		readCodebook(r, out[:20], lsp10Residual[:],
			stage{7, 2.5807601174e-3, math.Pi * -1.07448e-1},
			stage{6, 1.2354460219e-3, math.Pi * -5.2706e-2},
			stage{6, 1.1763821673e-3, math.Pi * -5.1634e-2})
		return
	}
	readCodebook(r, out[:10], lsp16ResidualLow[:], stage{7, 1.2232979501e-3, math.Pi * -5.5830e-2})
	readCodebook(r, out[10:20], lsp16ResidualMiddle[:], stage{7, 1.4062241527e-3, math.Pi * -5.2908e-2})
	readCodebook(r, out[20:32], lsp16ResidualHigh[:], stage{7, 1.6114744851e-3, math.Pi * -5.4776e-2})
}

// stabilize puts LSPs in order, some way apart and from 0 and pi.
func stabilize(lsps []float64) {
	const (
		lowest  = 0.0015 * math.Pi
		apart   = 0.0125 * math.Pi
		highest = 0.9985 * math.Pi
	)
	lsps[0] = max(lsps[0], lowest)
	for n := range lsps[1:] {
		lsps[n+1] = max(lsps[n+1], lsps[n]+apart)
	}
	last := len(lsps) - 1
	lsps[last] = min(lsps[last], highest)
	if lsps[last] >= lsps[last-1] {
		return
	}
	// Only the last can be out of order.
	v, n := lsps[last], last
	for ; n > 0 && lsps[n-1] > v; n-- {
		lsps[n] = lsps[n-1]
	}
	lsps[n] = v
}

// coefficients sets lpc to the linear prediction of the LSPs part of the
// way from those of from to those of to.
func (c *lspCoding) coefficients(lpc *[maxLSPs]float32, from, to *[maxLSPs]float64, part float64) {
	var even, odd [maxLSPs / 2]float64
	half := c.count / 2
	for n := range c.count {
		v := gomath.Cos(from[n] + float64(part*(to[n]-from[n])))
		if n&1 == 0 {
			even[n/2] = v
		} else {
			odd[n/2] = v
		}
	}
	var p, q [maxLSPs/2 + 1]float64
	expand(p[:half+1], even[:half])
	expand(q[:half+1], odd[:half])
	for n := range half {
		sum, difference := p[n+1]+p[n], q[n+1]-q[n]
		lpc[n] = float32(0.5 * (sum + difference))
		lpc[c.count-1-n] = float32(0.5 * (sum - difference))
	}
}

// expand sets f to the first coefficients of the product of the
// polynomials 1 - 2*root*z + z*z of roots.
func expand(f, roots []float64) {
	f[0] = 1
	f[1] = -2 * roots[0]
	for i := 2; i < len(f); i++ {
		v := float64(-2 * roots[i-1])
		f[i] = float64(v*f[i-1]) + float64(2*f[i-2])
		for j := i - 1; j > 1; j-- {
			f[j] += float64(f[j-1]*v) + f[j-2]
		}
		f[1] += v
	}
}
