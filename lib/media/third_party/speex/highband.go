// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's sb_celp.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

import "github.com/stubbedev/lys/lib/third_party/gomath"

const (
	highOrder  = 8
	highMargin = .05
	// silent is an excitation that is nothing but keeps the filters from
	// slowing down.
	silent = 1e-15
)

// highband decodes the upper half of a band whose lower half is decoded.
type highband struct {
	band
	// folding is the gain of the lower band when it is folded up.
	folding float32
	// excitation is that of the last subframe, which is played with the next:
	// the lower band is as late.
	excitation [maxLowSamples / subframes]float32
	lsp        [highOrder]float32
	lpc        [highOrder]float32
	synthesis  [highOrder]float32
	join       joiner
	noise      noise
	// loudness is that of the last frame's excitation.
	loudness float32
	fresh    bool
}

func (h *highband) reset(folding float32) {
	*h = highband{folding: folding, noise: noiseSeed, fresh: true}
}

// decode decodes a frame to out, whose first half is the lower band, of which
// low tells more. comfortNoise says that silence is noise.
func (h *highband) decode(out []float32, low *band, l layer, comfortNoise bool) {
	upper := out[len(out)/2:]
	if l.submode == silenceSubmode {
		h.decodeSilence(upper, comfortNoise)
	} else {
		h.decodeSound(upper, low, l)
	}
	h.join.join(out)
}

func (h *highband) decodeSilence(out []float32, comfortNoise bool) {
	for i := range out {
		out[i] = silent
		if comfortNoise {
			out[i] = h.noise.next(h.loudness)
		}
	}
	h.fresh = true
	clear(h.innovation[:])
	synthesize(out, out, h.lpc[:], h.synthesis[:])
}

func (h *highband) decodeSound(out []float32, low *band, l layer) {
	var lsp [highOrder]float32
	readLSP(lsp[:], .75, .3125, lspStagesHigh, l)
	if h.fresh {
		h.lsp, h.fresh = lsp, false
	}
	clear(h.innovation[:])
	size := len(out) / subframes
	var energy float32
	for sub := range subframes {
		var between, lpc [highOrder]float32
		interpolateLSP(between[:], h.lsp[:], lsp[:], sub, highMargin)
		lpcFromLSP(lpc[:], between[:])
		// The band is coded upside down: the end of its spectrum meets the
		// lower band.
		var inner float32
		h.edgeGain[sub], inner = edgeGains(lpc[:])
		ratio := float32((float64(low.edgeGain[sub]) + .01) / (float64(inner) + .01))

		start := sub * size
		var excitation [maxLowSamples / subframes]float32
		h.readExcitation(excitation[:size], low.innovation[start:start+size], low.excitationRMS[sub], ratio, l)
		if 2*len(out) <= len(h.innovation) {
			for i, v := range excitation[:size] {
				h.innovation[2*(start+i)] = v
			}
		}
		synthesize(out[start:start+size], h.excitation[:size], h.lpc[:], h.synthesis[:])
		h.excitation, h.lpc = excitation, lpc
		loudness := rms(excitation[:size])
		h.excitationRMS[sub] = loudness
		energy += float32(float32(loudness*loudness) / subframes)
	}
	h.loudness = sqrt(energy)
	h.lsp = lsp
}

// readExcitation reads the excitation of a subframe, for a filter whose gain
// where it meets the lower band is ratio times that band's.
func (h *highband) readExcitation(out, lowInnovation []float32, lowLoudness, ratio float32, l layer) {
	mode := &highSubmodes[l.submode]
	if mode.innovation.codebook == nil {
		const gainBits, step, least = 5, .125, 10
		gain := float32(gomath.Exp(step*float64(l.bits.Int(gainBits)-least))) / ratio
		for i, v := range lowInnovation {
			out[i] = float32(h.folding*v) * gain
			if i%2 == 1 {
				out[i] = -out[i]
			}
		}
		return
	}
	const gainBits, scale, second = 4, 0.87360, .4
	gain := float32(scale * float64(highGains[l.bits.Int(gainBits)]))
	mode.innovation.readScaled(out, float32(gain*lowLoudness)/ratio, mode.twice, second, l)
}

// highGains are the gains of a subframe over the lower band.
var highGains = [16]float32{
	0.97979, 1.28384, 1.68223, 2.20426, 2.88829, 3.78458, 4.95900, 6.49787,
	8.51428, 11.15642, 14.61846, 19.15484, 25.09895, 32.88761, 43.09325, 56.46588,
}
