// Windows Media Audio Voice decoder.
// Copyright (c) 2009 Ronald S. Bultje
//
// The weighted sum of the excitation's parts:
// adaptive and fixed codebook vector operations for ACELP-based codecs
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
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// decodeSuperframe decodes the superframe at r, whose bits end at end, and
// appends its samples to dst; on an error it appends none.
func (d *Decoder) decodeSuperframe(dst []int16, r *msb.Reader, end int) ([]int16, error) {
	if len(dst)+superframeSize > d.limit {
		return dst, invalid("more than %d samples in a packet", maxPacketSamples)
	}
	if !r.Flag() {
		if r.Pos() > end {
			return dst, invalid("no bits left for a superframe")
		}
		return dst, unsupported("a superframe of Windows Media Audio Professional")
	}
	count := superframeSize
	if r.Flag() {
		if count = r.Int(12); count > superframeSize {
			return dst, invalid("a superframe of %d samples", count)
		}
	}
	var lsps [framesPerSuperframe][maxLSPs]float64
	if d.lsp.residual {
		d.lsp.readAll(r, &d.prevLSPs, &lsps)
	}
	prev := &d.prevLSPs
	for n := range lsps {
		if !d.lsp.residual {
			d.lsp.readOne(r, &lsps[n])
		}
		if err := d.decodeFrame(r, n, &lsps[n], prev); err != nil {
			return dst, err
		}
		prev = &lsps[n]
	}
	if r.Flag() {
		const statistic = 10
		r.Skip(uint(statistic * (r.Int(4) + 1)))
	}
	if r.Pos() > end {
		d.clear()
		return dst, invalid("a superframe cut short by %d bits", r.Pos()-end)
	}
	d.keep(prev)
	if !d.finite() {
		d.clear()
		return dst, invalid("a superframe of unbounded gain")
	}
	at := len(dst)
	dst = slices.Grow(dst, count)[:at+count]
	for i, v := range d.samples[:count] {
		dst[at+i] = pcm.FullScale(v)
	}
	return dst, nil
}

// keep makes the end of the superframe the history of the next one.
func (d *Decoder) keep(lsps *[maxLSPs]float64) {
	d.prevLSPs = *lsps
	copy(d.synth[:d.lsp.count], d.synth[superframeSize:])
	copy(d.excitation[:d.history], d.excitation[superframeSize:])
	if d.filter != nil {
		d.filter.keep()
	}
}

// finite reports whether the signal the next superframe goes on from is
// all numbers, which a damaged stream's gains can take it beyond.
func (d *Decoder) finite() bool {
	var zero float32
	for _, v := range d.excitation[:d.history] {
		zero += v - v
	}
	for _, v := range d.synth[:d.lsp.count] {
		zero += v - v
	}
	return zero == 0 && (d.filter == nil || d.filter.finite())
}

// decodeFrame decodes frame n of a superframe, whose LSPs at its end are
// lsps and at its start prev, to its place in samples.
func (d *Decoder) decodeFrame(r *msb.Reader, n int, lsps, prev *[maxLSPs]float64) error {
	kind, ok := d.types.read(r)
	if !ok {
		return invalid("a frame of no type")
	}
	var pitches [maxBlocks]int
	pitch := 0
	switch kind.excitation {
	case excitationSilence:
		d.silenceGain = silenceGains[r.Read(8)]
	case excitationNoise:
	case excitationWindow, excitationPulses:
		if kind.glides {
			pitch = d.readFramePitch(r, pitches[:kind.blocks])
		}
	}
	if kind.excitation == excitationWindow {
		d.window.read(r, pitches[0], pitches[1])
	}

	history := d.history + n*frameSize
	size := frameSize / kind.blocks
	quarters := 0
	coded := 0
	for block := range kind.blocks {
		switch {
		case kind.pitched() && !kind.glides:
			coded, quarters = d.pitch.readBlock(r, block, coded)
			pitches[block] = quarters >> 2
			pitch = pitches[block]
		case kind.pitched():
			quarters = pitches[block] << 2
		}
		excitation := d.excitation[:history+(block+1)*size]
		if kind.pitched() {
			d.excite(r, kind, block, size, quarters, d.excitation[:], history+block*size)
		} else {
			d.exciteNoise(r, kind, block, excitation[history+block*size:])
		}
		at := (float32(block) + 0.5) / float32(kind.blocks)
		var lpc [maxLSPs]float32
		d.lsp.coefficients(&lpc, prev, lsps, float64(at))
		synthesize(d.synth[n*frameSize+block*size:][:d.lsp.count+size], lpc[:d.lsp.count], excitation[history+block*size:])
	}

	synth := d.synth[n*frameSize:][:d.lsp.count+frameSize]
	samples := d.samples[n*frameSize:][:frameSize]
	if d.filter == nil {
		copy(samples, synth[d.lsp.count:])
	} else {
		for half := range frameSize / filterBlock {
			at := half * filterBlock
			var lpc [maxLSPs]float32
			d.lsp.coefficients(&lpc, prev, lsps, float64(half+1)/2)
			d.filter.run(samples[at:][:filterBlock], synth[at:][:d.lsp.count+filterBlock], lpc[:d.lsp.count], n*frameSize+at, kind.excitation, pitches[0])
		}
	}

	const cycle = 0xffff
	d.frames = (d.frames + 1) % cycle
	d.lastPitch, d.lastPitched = pitch, kind.pitched()
	return nil
}

// readFramePitch reads the pitch at the frame's end, which that of the
// frame before glides to, and sets those of the frame's blocks.
func (d *Decoder) readFramePitch(r *msb.Reader, pitches []int) int {
	pitch := d.pitch.readFrame(r)
	if jump := pitch - d.lastPitch; !d.lastPitched || 20*max(jump, -jump) > pitch+d.lastPitch {
		d.lastPitch = pitch
	}
	blocks := len(pitches)
	for n := range pitches {
		done := 2*n + 1
		pitches[n] = (done*pitch + (2*blocks-done)*d.lastPitch + blocks) / (2 * blocks)
	}
	d.pitchStep = (pitch - d.lastPitch) * (1 << 16) / frameSize
	return pitch
}

const (
	// gainMemory is how many of the last gains predict the next.
	gainMemory = 6

	framePitchSteps = 17
	framePitchTaps  = 9
	blockPitchSteps = 4
	blockPitchTaps  = 8
	// interpolationMargin is what the interpolation reads after the last
	// sample.
	interpolationMargin = 12
)

// noiseStart is where in noiseCodebook a block of size samples of a silent
// frame starts.
func (d *Decoder) noiseStart(block, size int) int {
	const cycle = 0xffff
	x := (block*1877 + d.frames) % cycle
	return int(uint16(49995*x/(x%9*5+6))) % (len(noiseCodebook) - size)
}

// exciteNoise fills a block's excitation from the noise codebook.
func (d *Decoder) exciteNoise(r *msb.Reader, kind frameType, block int, out []float32) {
	start, gain := 0, d.silenceGain
	if kind.excitation == excitationSilence {
		start = d.noiseStart(block, len(out))
	} else {
		start = r.Int(8)
		gain = noiseGains[r.Read(6)]
	}
	d.gainErrors = [gainMemory]float32{}
	scaleNoise(out, start, gain)
}

func scaleNoise(out []float32, start int, gain float32) {
	for i, v := range noiseCodebook[start:][:len(out)] {
		out[i] = v * gain
	}
}

// excite fills the block of size samples at start of signal from the
// signal a pitch earlier, given in quarters of a sample, and pulses.
func (d *Decoder) excite(r *msb.Reader, kind frameType, block, size, quarters int, signal []float32, start int) {
	out := signal[start:][:size]
	p := pulses{lag: quarters >> 2}
	if kind.excitation == excitationWindow {
		d.window.first(r, block, &p)
		if !d.window.second(r, block, &p) {
			const gains = 8
			r.Skip(gains)
			scaleNoise(out, d.noiseStart(block, size), d.silenceGain)
			return
		}
	} else {
		p.read(r, kind)
	}
	var fixed [frameSize / 2]float32
	p.add(fixed[:size])

	index := r.Read(7)
	pulseGain := d.predictGain(pulseGains[index], maxBlocks/kind.blocks)
	if kind.glides {
		d.interpolateGliding(signal, start, block, size)
	} else {
		interpolateBlock(signal, start, size, quarters)
	}
	pitchGain := pitchGains[index]
	for i, v := range out {
		out[i] = float32(pitchGain*v) + float32(pulseGain*fixed[i])
	}
}

// predictGain is the gain of the pulses for the logarithm coded of what
// the last gains miss it by, which then counts for weight of them.
func (d *Decoder) predictGain(coded float32, weight int) float32 {
	weights := [gainMemory]float32{0.8169, -0.06545, 0.1726, 0.0185, -0.0359, 0.0458}
	const (
		mean    = 5.2409161640
		minimum = -2.9957322736 // log(0.05)
		maximum = 1.6094379124  // log(5)
	)
	gain := float32(gomath.Exp(float64(float32(float64(dot(d.gainErrors[:], weights[:])) - mean + float64(coded)))))
	copy(d.gainErrors[weight:], d.gainErrors[:])
	missed := min(max(coded, minimum), maximum)
	for i := range d.gainErrors[:weight] {
		d.gainErrors[i] = missed
	}
	return gain
}

// interpolateGliding fills the block at start from the signal a pitch
// earlier that changes with every sample.
func (d *Decoder) interpolateGliding(signal []float32, start, block, size int) {
	const (
		one     = 1 << 16
		nearly  = 0x6fff
		steps   = 8
		centre  = 0x58000
		integer = one - 1
	)
	for n := 0; n < size; {
		exact := d.lastPitch*one + d.pitchStep*(block*size+n)
		pitch := (exact + nearly) >> 16
		position := (pitch*one-exact)*steps + centre
		run := size - n
		if d.pitchStep != 0 {
			next := position &^ integer
			if d.pitchStep < 0 {
				next = (position + one) &^ integer
			}
			run = min(max((position-next)/d.pitchStep/steps, 1), run)
		}
		interpolate(signal, start+n, run, pitch, framePitchFilter[:], framePitchSteps, position>>16)
		n += run
	}
}

// interpolateBlock fills the block at start from the signal quarters of a
// sample earlier.
func interpolateBlock(signal []float32, start, size, quarters int) {
	pitch, fraction := quarters>>2, quarters&3
	if fraction != 0 {
		interpolate(signal, start, size, pitch, blockPitchFilter[:], blockPitchSteps, fraction)
		return
	}
	from := signal[start-pitch:]
	for i := range size {
		signal[start+i] = from[i]
	}
}
