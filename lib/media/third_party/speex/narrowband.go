// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's nb_celp.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speex

import "github.com/stubbedev/lys/lib/third_party/gomath"

// subframeSamples is how many samples a subframe of the narrow band has, and
// of the band above it.
const subframeSamples = 40

const (
	narrowSamples = subframes * subframeSamples
	narrowOrder   = 10
	// maxOrder is the most coefficients a linear prediction has.
	maxOrder = narrowOrder

	// enhancerReach is how much further than twice the longest pitch the
	// enhancer's interpolation reads into the past.
	enhancerReach = 6
	// pastSamples is how much of the excitation before a frame is kept.
	pastSamples = 2*maxPitch + subframeSamples + enhancerReach

	narrowMargin = .002
)

// narrowband decodes the lowest band, 0 to 4 kHz.
type narrowband struct {
	band
	// excitation is what the prediction filter is fed, that of the frame
	// after that of the past, and room for the enhancer to read past it.
	excitation [pastSamples + narrowSamples + enhancerReach]float32
	lsp        [narrowOrder]float32
	lpc        [narrowOrder]float32
	synthesis  [narrowOrder]float32
	highPass   [2]float32
	noise      noise
	// fresh says that there is no frame before to interpolate from.
	fresh bool
	// comfortNoise says that silence is noise like that of the last frame.
	comfortNoise bool
	vocoder      vocoder
}

func (n *narrowband) reset() { *n = narrowband{noise: noiseSeed, fresh: true} }

// frame is the excitation of the frame.
func (n *narrowband) frame() []float32 {
	return n.excitation[pastSamples : pastSamples+narrowSamples]
}

// decode decodes a frame to out, which is the low band of a wider one or not.
func (n *narrowband) decode(out []float32, l layer, low bool) {
	copy(n.excitation[:], n.excitation[narrowSamples:])
	if l.submode == silenceSubmode {
		n.decodeSilence(out)
	} else {
		n.decodeSound(out, l)
		filter := &narrowHighPass
		if low {
			filter = &wideHighPass
		}
		filter.filter(out, &n.highPass)
	}
	for i := range n.excitationRMS {
		n.excitationRMS[i] = rms(n.frame()[i*subframeSamples:][:subframeSamples])
	}
}

// decodeSilence lets the sound fade into noise.
func (n *narrowband) decodeSilence(out []float32) {
	var lpc [narrowOrder]float32
	damp(lpc[:], n.lpc[:], 0.93)
	loudness := rms(n.frame())
	for i := range n.frame() {
		n.frame()[i] = n.noise.next(loudness)
	}
	clear(n.innovation[:narrowSamples])
	n.fresh = true
	synthesize(out, n.frame(), lpc[:], n.synthesis[:])
}

func (n *narrowband) decodeSound(out []float32, l layer) {
	mode := &narrowSubmodes[l.submode]
	var lsp [narrowOrder]float32
	readLSP(lsp[:], .25, .25, mode.lsp, l)
	if n.fresh {
		n.lsp, n.fresh = lsp, false
	}
	pitch := n.readExcitation(mode, l)
	if mode.enhance > 0 {
		half := narrowSamples / 2
		for start := 0; start < narrowSamples; start += half {
			enhance(out[start:start+half], n.excitation[:], pastSamples-subframeSamples+start, pitch, mode.enhance)
		}
	} else {
		copy(out, n.excitation[pastSamples-subframeSamples:])
	}
	for sub := range subframes {
		var between, lpc [narrowOrder]float32
		interpolateLSP(between[:], n.lsp[:], lsp[:], sub, narrowMargin)
		lpcFromLSP(lpc[:], between[:])
		_, n.edgeGain[sub] = edgeGains(lpc[:])
		part := out[sub*subframeSamples:][:subframeSamples]
		synthesize(part, part, n.lpc[:], n.synthesis[:])
		n.lpc = lpc
	}
	n.lsp = lsp
}

// readExcitation reads the excitation and the innovation of the frame. It
// returns the pitch the enhancer is to emphasize.
func (n *narrowband) readExcitation(mode *narrowSubmode, l layer) (pitch int) {
	var framePitch pitchPeriod
	if mode.longTerm.framePitch {
		framePitch.period = minPitch + l.bits.Int(pitchBits)
	}
	if mode.longTerm.gains == nil {
		const gainBits, step = 4, 0.066667
		framePitch.gain = float32(step * float64(l.bits.Int(gainBits)))
	}
	frameGain := float32(gomath.Exp(float64(l.bits.Int(5)) / 3.5))
	if l.submode == vocoderSubmode {
		const extraBits, comfortNoise = 4, 15
		n.comfortNoise = l.bits.Int(extraBits) == comfortNoise
	} else {
		n.comfortNoise = false
	}
	best := pitchPeriod{period: 40}
	for sub := range subframes {
		start := pastSamples + sub*subframeSamples
		past := n.excitation[:start+subframeSamples]
		excitation := past[start:]
		var repeated [subframeSamples]float32
		var period pitchPeriod
		if mode.longTerm.gains == nil {
			period = pitchPeriod{framePitch.period, min(framePitch.gain, .99)}
			repeatOne(past, start, period)
			copy(repeated[:], excitation)
		} else {
			period = mode.longTerm.read(repeated[:], past, start, framePitch.period, l)
		}
		limit(repeated[:])
		best = best.better(period)

		gain := frameGain
		if mode.gainBits > 0 {
			gain *= mode.subframeGains[l.bits.Int(mode.gainBits)]
		}
		innovation := n.innovation[sub*subframeSamples:][:subframeSamples]
		if l.submode == vocoderSubmode {
			for i := range innovation {
				innovation[i] = gain * n.noise.next(1)
			}
			n.vocoder.excite(excitation, innovation, framePitch, frameGain)
			continue
		}
		const second = 0.454545
		mode.innovation.readScaled(innovation, gain, mode.twice, second, l)
		for i, v := range innovation {
			excitation[i] = repeated[i] + v
		}
	}
	return best.period
}

// vocoder makes the excitation of a frame out of pulses at its pitch and noise.
type vocoder struct {
	// next is how many samples after the last one the next pulse is.
	next int
	// pulse and noise are the last sample of either and mean the excitation's
	// slow part.
	pulse, noise, mean float32
}

// excite sets excitation to a mix of the noise and pulses of the pitch, more of
// these the stronger it is.
func (v *vocoder) excite(excitation, noise []float32, pitch pitchPeriod, gain float32) {
	voiced := max(0, min(1.5*(pitch.gain-.2), 1))
	clear(excitation)
	for ; v.next < len(excitation); v.next += pitch.period {
		excitation[v.next] = sqrt(float32(2*pitch.period)) * float32(voiced*gain)
	}
	v.next -= len(excitation)
	noisy := 1 - float32(.85*voiced)
	for i, pulse := range excitation {
		mixed := float32(.7*pulse) + float32(.3*v.pulse) +
			(float32(noisy*noise[i]) - float32(float32(.15*voiced)*v.noise))
		v.pulse, v.noise = pulse, noise[i]
		v.mean = float32(.8*v.mean) + float32(.2*mixed)
		excitation[i] = mixed - v.mean
	}
}
