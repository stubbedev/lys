// Windows Media Audio Lossless decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
// Copyright (c) 2011 Andreas Öman
// Copyright (c) 2011 - 2012 Mashiat Sarker Shakkhar
//
// The dot product with update:
// Monkey's Audio lossless audio decoder
// Copyright (c) 2007 Benjamin Zores <ben@geexbox.org>
//  based upon libdemac from Dave Chapman.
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

package wmalossless

import (
	"math/bits"
)

const (
	// maxCascade is how many LMS filters a channel's residues go through,
	// maxOrder the most taps of one.
	maxCascade = 8
	maxOrder   = 256
	orderStep  = 8
	// wideStep is the multiple of taps the filters of 16-bit streams run
	// over; those past their order see samples and updates of zero.
	wideStep = 16

	maxMixOrder  = 32
	maxACOrder   = 16
	escapedRun   = 32
	maxPeekedRun = 32

	normalSpeed = 8
	highSpeed   = 2 * normalSpeed
)

// predictor turns the residues of a tile into samples. Its parameters
// come with a seekable tile, its filters adapt from one tile to the next.
type predictor struct {
	channels        int
	bitDepth        uint
	samplesPerFrame int
	v3RTM           bool
	// ready is set once a seekable tile gave the parameters.
	ready bool

	filterAC, stereo, mixChannels bool

	ac      acFilter
	mix     channelMix
	voices  [maxChannels]voice
	residue uint
	quant   int32

	// residues are the tile's, then its samples, by channel.
	residues [maxChannels][]int32
}

// voice is what a channel's residues adapt.
type voice struct {
	// filters are its LMS filters, the last to run first.
	filters [maxCascade]lms
	count   int
	speed   int16
	// mean is the residues' running mean, scaled.
	mean uint32
}

func (p *predictor) init(channels, samples int, bitDepth uint, v3RTM bool) {
	p.channels, p.samplesPerFrame, p.bitDepth, p.v3RTM = channels, samples, bitDepth, v3RTM
	all := make([]int32, channels*samples)
	for c := range channels {
		p.residues[c], all = all[:samples:samples], all[samples:]
	}
}

// readParameters reads the parameters of a seekable tile and starts the
// filters anew.
func (p *predictor) readParameters(r *window) error {
	p.ready = false
	p.clear()
	if r.Flag() {
		return unsupported("arithmetic coding")
	}
	p.filterAC, p.stereo, p.mixChannels = r.Flag(), r.Flag(), r.Flag()
	if p.filterAC {
		p.ac.read(r)
	}
	if p.mixChannels {
		p.mix.read(r, p.channels)
	}
	if err := p.readFilters(r); err != nil {
		return err
	}
	p.residue = uint(r.Read(3))
	p.quant = int32(r.Read(8)) + 1
	p.mix.recent = p.mix.width
	p.ready = true
	return nil
}

func (p *predictor) clear() {
	p.ac = acFilter{}
	p.mix.clear()
	for c := range p.channels {
		v := &p.voices[c]
		v.mean = 0
		for i := range v.filters[:v.count] {
			v.filters[i].clear()
		}
	}
}

func (p *predictor) readFilters(r *window) error {
	sent := r.Flag()
	for c := range p.channels {
		v := &p.voices[c]
		v.count = r.Int(3) + 1
		filters := v.filters[:v.count]
		for i := range filters {
			order := (r.Int(7) + 1) * orderStep
			if order > maxOrder {
				return invalid("a filter of %d taps", order)
			}
			filters[i].order, filters[i].recent = order, order
		}
		for i := range filters {
			filters[i].scale = uint(r.Read(4))
		}
		for i := range filters {
			if sent {
				filters[i].readCoefficients(r)
			}
			clear(filters[i].coefs[filters[i].order:][:orderStep])
		}
	}
	return nil
}

// ceilLog2 is the bits that number n values.
func ceilLog2(n int) uint { return uint(bits.Len(uint(n - 1))) }

// readRaw reads a tile of n samples of size bits that are not predicted.
func (p *predictor) readRaw(r *window, n int, size uint) {
	for c := range p.channels {
		for i := range p.residues[c][:n] {
			p.residues[c][i] = int32(r.Signed(size))
		}
	}
}

// decode reads the residues of a tile of n samples of the coded channels,
// those of the others being zero, and undoes the prediction.
func (p *predictor) decode(r *window, n int, coded []bool, seekable bool) error {
	for c, has := range coded {
		if !has {
			clear(p.residues[c][:n])
			continue
		}
		if err := p.readResidues(r, c, n, seekable); err != nil {
			return err
		}
		v := &p.voices[c]
		if seekable {
			v.setSpeed(highSpeed, p.v3RTM)
		} else {
			v.setSpeed(normalSpeed, p.v3RTM)
		}
		for i := v.count - 1; i >= 0; i-- {
			v.filters[i].run(p.residues[c][:n], v.speed, p.bitDepth)
		}
	}
	if p.mixChannels {
		p.mix.run(p.residues[:p.channels], n, coded, p.bitDepth)
	}
	if p.stereo && p.channels == 2 && (coded[0] || coded[1]) {
		undoStereo(p.residues[0][:n], p.residues[1][:n])
	}
	if p.filterAC {
		for c := range p.channels {
			p.ac.run(c, p.residues[c][:n])
		}
	}
	if p.quant != 1 {
		for c := range p.channels {
			for i := range p.residues[c][:n] {
				p.residues[c][i] *= p.quant
			}
		}
	}
	return nil
}

// readResidues reads the residues of a channel's tile, Golomb codes whose
// parameter follows the running mean. The first of a seekable tile is a
// sample.
func (p *predictor) readResidues(r *window, c, n int, seekable bool) error {
	if r.Flag() {
		// Where in the tile a transient starts.
		r.Skip(uint(bits.Len(uint(n))) - 1)
	}
	out, v, scale := p.residues[c][:n], &p.voices[c], p.residue
	if seekable {
		v.mean = uint32(r.Read(p.bitDepth)) << (scale + 1)
		size := p.bitDepth
		if p.stereo {
			size++
		}
		out[0] = int32(r.Signed(size))
		out = out[1:]
	}
	mean, half := v.mean, uint32(1)<<scale
	for i := range out {
		run, ok := readOnes(r)
		if !ok {
			return invalid("residues cut short at %d of %d samples", n-len(out)+i, n)
		}
		value := run
		if m := (mean + half) >> (scale + 1); m > 1 {
			size := uint(bits.Len32(m - 1))
			value = run<<size + uint32(r.Read(size))
		}
		mean += value - mean>>scale
		out[i] = int32(value>>1 ^ -(value & 1))
	}
	v.mean = mean
	return nil
}

// readOnes counts the one bits before the next zero, which it consumes; a
// run of 32 or more has the bits of a count to add behind it. It reports
// whether the bits lasted.
func readOnes(r *window) (uint32, bool) {
	run := uint32(0)
	for {
		ones := bits.LeadingZeros32(^uint32(r.Peek(maxPeekedRun)))
		run += uint32(ones)
		if ones < maxPeekedRun {
			r.Skip(uint(ones) + 1)
			break
		}
		r.Skip(maxPeekedRun)
		if r.left() <= 0 {
			return 0, false
		}
	}
	if run >= escapedRun {
		run += uint32(r.Read(uint(r.Read(5)) + 1))
	}
	return run, r.left() >= 0
}

func undoStereo(first, second []int32) {
	second = second[:len(first)]
	for i, side := range second {
		first[i] -= side >> 1
		second[i] += first[i]
	}
}

// sign is 1, 0 or -1.
func sign(v int32) int16 { return int16(v>>31) | int16(uint32(-v)>>31) }

// clip bounds v to the samples of bitDepth bits.
func clip(v int32, bitDepth uint) int32 {
	limit := int32(1) << (bitDepth - 1)
	return min(max(v, -limit), limit-1)
}

// setSpeed makes the filters of a voice adapt at speed.
func (v *voice) setSpeed(speed int16, v3RTM bool) {
	if v.speed == speed {
		return
	}
	v.speed = speed
	for i := range v.filters[:v.count] {
		f := &v.filters[i]
		steps := f.steps[:f.order]
		if v3RTM {
			steps = f.steps[f.recent:][:f.order]
		}
		for j := range steps {
			if speed == highSpeed {
				steps[j] *= 2
			} else {
				steps[j] /= 2
			}
		}
	}
}

// lms is a sign-sign LMS filter. The samples it predicts from and the
// steps its taps take lie from recent on, latest first, and move back to
// the arrays' second half when they reach the start.
type lms struct {
	order  int
	scale  uint
	recent int
	coefs  [maxOrder + orderStep]int16
	prev   [2*maxOrder + orderStep]int32
	steps  [2*maxOrder + orderStep]int16
}

func (f *lms) clear() {
	clear(f.coefs[:])
	clear(f.prev[:])
	clear(f.steps[:])
}

func (f *lms) readCoefficients(r *window) {
	count := r.Int(ceilLog2(f.order)) + 1
	size := uint(r.Read(ceilLog2(int(f.scale)+1))) + 2
	const wordBits, fraction = 32, 2
	for i := range f.coefs[:count] {
		f.coefs[i] = int16(uint32(r.Read(size)) << (wordBits - size) >> (wordBits - fraction - f.scale))
	}
}

// run adds to each residue its prediction and adapts to the sample.
func (f *lms) run(residues []int32, speed int16, bitDepth uint) {
	taps := f.order
	if bitDepth == 16 {
		taps = (taps + wideStep - 1) &^ (wideStep - 1)
	}
	coefs := f.coefs[:taps]
	rounding := int32(1) << f.scale >> 1
	for i, residue := range residues {
		prev, steps := f.prev[f.recent:][:taps], f.steps[f.recent:][:taps]
		var sum int32
		switch {
		case residue > 0:
			sum = dotAdd(coefs, prev, steps)
		case residue < 0:
			sum = dotSub(coefs, prev, steps)
		default:
			sum = dot(coefs, prev)
		}
		sample := residue + (sum+rounding)>>f.scale
		f.push(sample, speed, bitDepth)
		residues[i] = sample
	}
}

// push makes sample the latest.
func (f *lms) push(sample int32, speed int16, bitDepth uint) {
	order, at := f.order, f.recent
	fresh := at == order
	if at == 0 {
		copy(f.prev[order:], f.prev[:order])
		copy(f.steps[order:], f.steps[:order])
		at = order
	}
	at--
	f.recent = at
	f.prev[at] = clip(sample, bitDepth)
	f.steps[at] = sign(sample) * speed
	f.steps[at+order>>4] >>= 2
	f.steps[at+order>>3] >>= 1
	if fresh {
		clear(f.steps[at+order:])
	} else {
		f.steps[at+order] = 0
	}
}

// unrolled is how many taps a turn of the dot products' loops takes, a
// divisor of every filter's.
const unrolled = 8

func dot(coefs []int16, prev []int32) (sum int32) {
	for len(coefs) >= unrolled && len(prev) >= unrolled {
		c, p := coefs[:unrolled:unrolled], prev[:unrolled:unrolled]
		sum += int32(c[0])*p[0] + int32(c[1])*p[1] + int32(c[2])*p[2] + int32(c[3])*p[3] +
			int32(c[4])*p[4] + int32(c[5])*p[5] + int32(c[6])*p[6] + int32(c[7])*p[7]
		coefs, prev = coefs[unrolled:], prev[unrolled:]
	}
	return sum
}

// dotAdd is dot, the coefficients then taking their steps up.
func dotAdd(coefs []int16, prev []int32, steps []int16) (sum int32) {
	for len(coefs) >= unrolled && len(prev) >= unrolled && len(steps) >= unrolled {
		c, p, s := coefs[:unrolled:unrolled], prev[:unrolled:unrolled], steps[:unrolled:unrolled]
		c0, c1, c2, c3, c4, c5, c6, c7 := c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7]
		sum += int32(c0)*p[0] + int32(c1)*p[1] + int32(c2)*p[2] + int32(c3)*p[3] +
			int32(c4)*p[4] + int32(c5)*p[5] + int32(c6)*p[6] + int32(c7)*p[7]
		c[0], c[1], c[2], c[3] = c0+s[0], c1+s[1], c2+s[2], c3+s[3]
		c[4], c[5], c[6], c[7] = c4+s[4], c5+s[5], c6+s[6], c7+s[7]
		coefs, prev, steps = coefs[unrolled:], prev[unrolled:], steps[unrolled:]
	}
	return sum
}

// dotSub is dot, the coefficients then taking their steps down.
func dotSub(coefs []int16, prev []int32, steps []int16) (sum int32) {
	for len(coefs) >= unrolled && len(prev) >= unrolled && len(steps) >= unrolled {
		c, p, s := coefs[:unrolled:unrolled], prev[:unrolled:unrolled], steps[:unrolled:unrolled]
		c0, c1, c2, c3, c4, c5, c6, c7 := c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7]
		sum += int32(c0)*p[0] + int32(c1)*p[1] + int32(c2)*p[2] + int32(c3)*p[3] +
			int32(c4)*p[4] + int32(c5)*p[5] + int32(c6)*p[6] + int32(c7)*p[7]
		c[0], c[1], c[2], c[3] = c0-s[0], c1-s[1], c2-s[2], c3-s[3]
		c[4], c[5], c[6], c[7] = c4-s[4], c5-s[5], c6-s[6], c7-s[7]
		coefs, prev, steps = coefs[unrolled:], prev[unrolled:], steps[unrolled:]
	}
	return sum
}

// channelMix predicts each channel's sample from the last ones of all
// channels, latest first and wound back like those of lms, and from this
// one's of the channels before it.
type channelMix struct {
	scale uint
	// width is the taps of a channel: its order for each of the channels.
	width   int
	recent  int
	coefs   [maxChannels * maxChannels * maxMixOrder]int16
	current [maxChannels * maxChannels]int16
	prev    [2 * maxChannels * maxMixOrder]int32
	steps   [2 * maxChannels * maxMixOrder]int16
}

func (m *channelMix) clear() {
	clear(m.coefs[:])
	clear(m.current[:])
	clear(m.prev[:])
	clear(m.steps[:])
}

func (m *channelMix) read(r *window, channels int) {
	m.width = (r.Int(4) + 1) * 2 * channels
	m.scale = uint(r.Read(4))
	if !r.Flag() {
		return
	}
	size := uint(r.Read(ceilLog2(int(m.scale)+1))) + 2
	for i := range m.coefs[:m.width*channels] {
		m.coefs[i] = int16(r.Read(size))
	}
	for c := range channels {
		for before := range c {
			m.current[c*channels+before] = int16(r.Read(size))
		}
	}
}

// run undoes the mix of a tile of n samples. Channels that are not coded
// are not predicted.
func (m *channelMix) run(residues [][]int32, n int, coded []bool, bitDepth uint) {
	channels, width := len(residues), m.width
	var values [maxChannels]int32
	for i := range n {
		prev, steps := m.prev[m.recent:][:width], m.steps[m.recent:][:width]
		for c := range residues {
			values[c] = residues[c][i]
		}
		// The updates wait until every channel is predicted, but none
		// reads the coefficients of another.
		for c, value := range values[:channels] {
			if !coded[c] {
				m.adapt(c, value, values[:c], steps, channels)
				continue
			}
			coefs := m.coefs[c*width:][:width]
			sum := int32(1) << m.scale >> 1
			for j, v := range prev {
				sum += v * int32(coefs[j])
			}
			for before, v := range values[:c] {
				sum += v * int32(m.current[c*channels+before])
			}
			values[c] = value + sum>>m.scale
			residues[c][i] = values[c]
			m.adapt(c, value, values[:c], steps, channels)
		}
		for c := channels - 1; c >= 0; c-- {
			m.recent--
			m.prev[m.recent] = clip(values[c], bitDepth)
			m.steps[m.recent] = sign(values[c])
		}
		if m.recent == 0 {
			copy(m.prev[width:], m.prev[:width])
			copy(m.steps[width:], m.steps[:width])
			m.recent = width
		}
	}
}

// adapt moves the coefficients of channel c by the sign of what they
// missed its sample by.
func (m *channelMix) adapt(c int, missed int32, before []int32, steps []int16, channels int) {
	direction := sign(missed)
	if direction == 0 {
		return
	}
	coefs := m.coefs[c*len(steps):][:len(steps)]
	for i, step := range steps {
		coefs[i] += direction * step
	}
	current := m.current[c*channels:][:len(before)]
	for i, v := range before {
		current[i] += direction * sign(v)
	}
}

// acFilter predicts a channel's sample from its last ones by coefficients
// that stay as they were sent.
type acFilter struct {
	order int
	scale uint
	coefs [maxACOrder]int32
	// prev are the last samples of each channel's tile before, latest
	// first.
	prev [maxChannels][maxACOrder]int32
}

func (f *acFilter) read(r *window) {
	f.order = r.Int(4) + 1
	f.scale = uint(r.Read(4))
	for i := range f.coefs[:f.order] {
		f.coefs[i] = int32(int16(r.Read(f.scale) + 1))
	}
}

func (f *acFilter) run(c int, samples []int32) {
	prev := &f.prev[c]
	coefs := f.coefs[:f.order]
	for i := range samples {
		var sum int32
		if i < len(coefs) {
			for j, coef := range coefs {
				if j < i {
					sum += samples[i-1-j] * coef
				} else {
					sum += prev[j-i] * coef
				}
			}
		} else {
			before := samples[i-len(coefs) : i]
			for j, coef := range coefs {
				sum += before[len(before)-1-j] * coef
			}
		}
		samples[i] += sum >> f.scale
	}
	kept := min(len(samples), len(coefs))
	copy(prev[kept:len(coefs)], prev[:len(coefs)-kept])
	for j := range kept {
		prev[j] = samples[len(samples)-1-j]
	}
}
