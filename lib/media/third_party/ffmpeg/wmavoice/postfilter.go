// Windows Media Audio Voice decoder.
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

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

const (
	// filterBlock is how many samples the postfilter takes at once,
	// filterTail how many its denoising reaches past them.
	filterBlock = 80
	filterTail  = transformSize - 1 - filterBlock
	// highPassLevel is the level of slow noise from which it is removed.
	highPassLevel = 9
)

// postfilter makes the synthesized speech sound better: it smoothens it at
// its pitch, denoises it by a filter made from the speech's own spectrum
// and brings it back to its level.
type postfilter struct {
	order    int
	pitch    pitchCoding
	powers   *[64]float32
	tilt     bool
	highPass bool
	tables   *filterTables

	// excitation starts with the end of that of the superframe before.
	excitation [maxHistory + superframeSize]float32
	history    int
	// speech starts with the end of the smoothened block before; the rest
	// is where a block is denoised.
	speech [maxLSPs + transformSize]float32
	// tail is what the denoising of the block before adds to this one.
	tail       [filterTail]float32
	gain       float32
	slow       [2]float32
	response   [transformSize]float32
	spectrum   spectrum
	responseAt spectrum
}

func newPostfilter(order int, pitch pitchCoding, strength int, tilt bool, slowNoise int) *postfilter {
	return &postfilter{
		order:    order,
		pitch:    pitch,
		powers:   &denoisePowers[strength],
		tilt:     tilt,
		highPass: slowNoise >= highPassLevel,
		tables:   sharedTables(),
		history:  pitch.max + historyMargin,
	}
}

func (f *postfilter) clear() {
	clear(f.excitation[:])
	clear(f.speech[:])
	clear(f.tail[:])
	f.gain = 0
	f.slow = [2]float32{}
}

// keep makes the end of a superframe the history of the next one.
func (f *postfilter) keep() {
	copy(f.excitation[:f.history], f.excitation[superframeSize:])
}

func (f *postfilter) finite() bool {
	zero := f.gain - f.gain
	for _, v := range f.speech[:f.order] {
		zero += v - v
	}
	for _, v := range f.tail {
		zero += v - v
	}
	for _, v := range f.slow {
		zero += v - v
	}
	return zero == 0
}

// run filters the block of a superframe at sample at to out. synth starts
// with as many samples of its past as lpc, the block's linear prediction,
// has coefficients.
func (f *postfilter) run(out, synth, lpc []float32, at int, kind excitationKind, pitch int) {
	at += f.history
	excitation := f.excitation[at:][:filterBlock]
	predictionError(excitation, lpc, synth)
	var smooth [filterBlock]float32
	if kind >= excitationWindow && f.smoothen(smooth[:], at, pitch) {
		excitation = smooth[:]
	}
	signal := f.speech[:f.order+filterBlock]
	synthesize(signal, lpc, excitation)
	speech := (*[transformSize]float32)(f.speech[f.order:])
	var past [maxLSPs]float32
	copy(past[:f.order], signal[filterBlock:])

	if kind != excitationSilence {
		f.denoise(speech, lpc, kind)
	}
	for i, v := range f.tail {
		speech[i] += v
	}
	if kind != excitationSilence {
		copy(f.tail[:], speech[filterBlock:])
	} else {
		clear(f.tail[:])
	}
	f.level(out, speech[:filterBlock], synth[f.order:])
	copy(f.speech[:f.order], past[:f.order])
	if f.highPass {
		highPass(out, &f.slow)
	}
}

// smoothen sets out to the block of the excitation at at drawn to that
// about a pitch earlier it is most like. It returns false where there is
// none like it.
func (f *postfilter) smoothen(out []float32, at, pitch int) bool {
	const around = 3
	in := f.excitation[at:][:len(out)]
	var best float32
	from := -1
	for lag := max(f.pitch.min, pitch-around); lag <= min(f.pitch.max, pitch+around); lag++ {
		if like := dot(in, f.excitation[at-lag:]); like > best {
			best, from = like, at-lag
		}
	}
	if from < 0 {
		return false
	}
	earlier := f.excitation[from:][:len(out)]
	energy := dot(earlier, earlier)
	if energy <= 0 {
		return false
	}
	weight := float32(0.625)
	if best <= energy {
		weight = float32(float64(energy) / (float64(energy) + float64(0.6*float64(best))))
	}
	for i, v := range earlier {
		out[i] = v + float32(weight*(in[i]-v))
	}
	return true
}

// level sets out to in at the level of the speech before the filter, which
// it follows slowly.
func (f *postfilter) level(out, in, before []float32) {
	const slowness = float32(0.99)
	var want, have float32
	for i, v := range in {
		want += abs(before[i])
		have += abs(v)
	}
	var scale float32
	if have != 0 {
		scale = float32((1 - float64(slowness)) * float64(want) / float64(have))
	}
	gain := f.gain
	for i, v := range in {
		gain = float32(slowness*gain) + scale
		out[i] = v * gain
	}
	f.gain = gain
}

func abs(v float32) float32 { return math.Float32frombits(math.Float32bits(v) &^ (1 << 31)) }

// tiltOf is how much more of the slow than of the fast the filter of
// coefficients after a leading 1 lets through.
func tiltOf(coefs []float32) float32 {
	energy := float32(1 + float64(dot(coefs, coefs)))
	return (coefs[0] + dot(coefs[:len(coefs)-1], coefs[1:])) / energy
}

// denoise filters a block of speech by the response made from its linear
// prediction; what is past the block is the tail of the filtering.
func (f *postfilter) denoise(speech *[transformSize]float32, lpc []float32, kind excitationKind) {
	var tilted [transformSize]float32
	tilted[0] = 1
	copy(tilted[1:], lpc)
	tilt(tilted[:len(lpc)+2], float32(0.7*float64(tiltOf(lpc))))
	f.respond(&tilted, kind)

	clear(speech[filterBlock:])
	t := f.tables.transform
	t.forward(&f.spectrum, speech)
	t.forward(&f.responseAt, &f.response)
	for i, by := range f.responseAt {
		v := f.spectrum[i]
		f.spectrum[i] = bin{
			re: float32(v.re*by.re) - float32(v.im*by.im),
			im: float32(v.im*by.re) + float32(v.re*by.im),
		}
	}
	t.inverse(speech, &f.spectrum)
}

// respond sets response to the filter that keeps the frequencies strong in
// the speech of the linear prediction given and weakens the others.
func (f *postfilter) respond(lpc *[transformSize]float32, kind excitationKind) {
	const half = transformSize / 2
	t := f.tables.transform
	t.forward(&f.spectrum, lpc)

	var powers [half + 1]float32
	least, most := float32(15), float32(-15)
	for i := range powers {
		v := f.spectrum[i]
		if i == half {
			// FFmpeg takes the power of the middle frequency's real part
			// for that of the highest.
			v = bin{re: f.spectrum[half/2].re}
		}
		powers[i] = float32(gomath.Log10(float64(float32(v.re*v.re) + float32(v.im*v.im))))
		least, most = min(least, powers[i]), max(most, powers[i])
	}

	const (
		quarterAngle = 8 * math.Ln10 / math.Pi
		gainStep     = 70.570526123 // 1/log10(1.0331663)
	)
	span := most - least
	steps := 64 / span
	strength := 5 / 14.7
	if kind == excitationNoise {
		strength = 5.0 / 13
	}
	scale := float32(float64(span) * strength)
	angle := float32(float64(scale) * quarterAngle)
	var gains, angles [half + 1]float32
	for i, power := range powers {
		v := f.powers[index(math.RoundToEven(float64(float32((most-power)*steps)-1)), len(f.powers))]
		angles[i] = angle * v
		gains[i] = denoiseGain((float64(float32(v*scale)) - 0.0295) * gainStep)
	}
	f.tables.shift(&angles)

	f.spectrum = spectrum{}
	last := angles[half]
	f.spectrum[0].re = gains[0] * f.tables.turn(last).re
	for i := 1; i < half; i++ {
		by := last
		if i&1 != 0 {
			by = -last
		}
		by -= 2 * angles[i-1]
		turn := f.tables.turn(by)
		f.spectrum[i] = bin{re: gains[i] * turn.re, im: gains[i] * turn.im}
	}
	// FFmpeg puts the highest frequency's gain at the middle one, too.
	f.spectrum[half/2].re = gains[half] * f.tables.turn(last-2*angles[half-1]).re
	t.inverse(&f.response, &f.spectrum)
	f.normalize()
}

// normalize cuts the response to the tail it may have and gives it the
// energy that keeps the level.
func (f *postfilter) normalize() {
	clear(f.response[filterTail:])
	kept := f.response[:filterTail]
	if f.tilt {
		kept[filterTail-1] = 0
		tilt(kept, float32(-1.8*float64(tiltOf(kept[:filterTail-1]))))
	}
	scale := float32(1.0 / 64 * math.Sqrt(float64(1/dot(kept, kept))))
	for i := range kept {
		kept[i] *= scale
	}
}

// denoiseGain is the gain of a step of the denoising.
func denoiseGain(step float64) float32 {
	const base = float32(1.0331663)
	last := len(denoiseGains) - 1
	if step >= float64(last+1) {
		beyond := math.Trunc(min(step, math.MaxInt32/2)) - float64(last)
		return denoiseGains[last] * float32(gomath.Pow(float64(base), beyond))
	}
	return denoiseGains[index(step, len(denoiseGains))]
}

// index is v as an index of n, cut off towards zero; it is 0 for what is no
// number.
func index(v float64, n int) int {
	if v >= float64(n) {
		return n - 1
	}
	if v > 0 {
		return int(v)
	}
	return 0
}
