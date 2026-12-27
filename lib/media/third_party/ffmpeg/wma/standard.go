// WMA compatible codec
// Copyright (c) 2002-2007 The FFmpeg Project
//
// WMA compatible decoder
// Copyright (c) 2002 The FFmpeg Project
//
// Translated to Go from FFmpeg 9.1's wma.c and wmadec.c
// and changed for lys in 2026.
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
// SPDX-License-Identifier: LGPL-2.1-or-later

package wma

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// standardTables are the codes and curves the decoders of versions 1 and 2
// share.
type standardTables struct {
	exponents *lookup
	highGain  *lookup
	spectral  [len(spectralCodebooks)][len(spectralCodebooks[0])]*lookup
	// powers are the values of the coded exponents.
	powers [exponentCount]float32
}

var sharedStandard struct {
	once   sync.Once
	tables standardTables
}

func standardTablesOnce() *standardTables {
	sharedStandard.once.Do(func() {
		t := &sharedStandard.tables
		symbols := make([]uint32, len(exponentCodes))
		for i := range symbols {
			symbols[i] = uint32(i)
		}
		t.exponents = newLookup(exponentCodes, exponentLengths, symbols)
		t.highGain = newLengthLookup(highGainCodes, symbolValue)
		for i := range spectralCodebooks {
			for j := range spectralCodebooks[i] {
				t.spectral[i][j] = spectralCodebooks[i][j].lookup()
			}
		}
		for i := range t.powers {
			t.powers[i] = float32(gomath.Pow(10, float64(i+lowestExponent)/exponentsDecade))
		}
	})
	return &sharedStandard.tables
}

// standardChannel is a channel of a stream of version 1 or 2.
type standardChannel struct {
	exponents exponents
	coded     bool
	// bands are those of the block that may be noise.
	bands []noiseBand
	// levels are the coefficients of the block as coded, spectrum as scaled.
	levels, spectrum []float32
	// output is the frame being decoded and what it adds to the next.
	output []float32
}

// standard decodes versions 1 and 2.
type standard struct {
	standardFormat
	tables *standardTables
	curve  *curveTables
	noise  *noise

	channels []standardChannel
	// planes are the outputs of the channels.
	planes [][]float32

	bits     msb.Reader
	saved    reservoir
	opening  opening
	sequence blockSequence
	// midSide says the two channels of the block are their sum and difference.
	midSide bool
	// samples is a block out of the transform and work what that takes.
	samples []float32
	work    []complex64
	// fresh says no block was decoded since the reset, lost that the start of the
	// frame that continues is missing and overlaps that the next frame overlaps
	// sound.
	fresh, lost, overlaps bool
}

// blockSequence is the sizes, as indices, of the block before, the block being
// decoded and the one after it.
type blockSequence struct {
	previous, current, next int
	// restart has the next block state all three.
	restart bool
}

func newStandard(version Version, sound ffmpeg.Sound) (*standard, error) {
	format, err := parseStandard(version, sound)
	if err != nil {
		return nil, err
	}
	frame := format.frameLength()
	s := &standard{
		standardFormat: format,
		tables:         standardTablesOnce(),
		channels:       make([]standardChannel, format.channelCount),
		samples:        make([]float32, frame),
		work:           make([]complex64, frame/2),
		sequence:       blockSequence{restart: true},
		fresh:          true,
		lost:           true,
	}
	if format.noisy {
		s.noise = newNoise(format.codedExponents)
	}
	if !format.codedExponents {
		s.curve = newCurveTables(frame)
	}
	if format.reservoir {
		s.saved = newReservoir()
	}
	bands := 0
	for _, size := range format.sizes {
		bands = max(bands, len(size.noiseBands))
	}
	for i := range s.channels {
		s.channels[i] = standardChannel{
			exponents: exponents{values: make([]float32, frame), highest: 1},
			bands:     make([]noiseBand, bands),
			levels:    make([]float32, frame),
			spectrum:  make([]float32, frame),
			output:    make([]float32, 2*frame),
		}
		s.planes = append(s.planes, s.channels[i].output)
	}
	return s, nil
}

func (s *standard) reset() {
	s.lose()
	s.fresh = true
	for i := range s.channels {
		s.channels[i].exponents.valid = false
	}
	if s.noise != nil {
		s.noise.next = 0
	}
}

// lose forgets the frame that continues and the sound the next one overlaps.
func (s *standard) lose() {
	s.saved.clear()
	s.lost, s.overlaps = true, false
	for _, plane := range s.planes {
		clear(plane)
	}
}

func (s *standard) flush(dst []int16) []int16 {
	if !s.overlaps {
		return dst
	}
	return s.appendFrame(dst)
}

func (s *standard) decode(dst []int16, block []byte) ([]int16, error) {
	s.bits.Reset(block)
	defer func() { s.fresh = false }()
	if s.reservoir {
		return s.decodeFrames(dst, block)
	}
	if err := s.decodeFrame(); err != nil {
		s.lose()
		return s.appendSilentFrames(dst, 1), err
	}
	return s.appendFrame(dst), nil
}

// decodeFrames decodes the frames that end in the block, which counts them, and
// keeps the start of the one that does not.
func (s *standard) decodeFrames(dst []int16, block []byte) ([]int16, error) {
	number, frames, offset := s.bits.Int(4), s.bits.Int(4), s.bits.Int(s.offsetBits)
	if frames == 0 {
		return dst, s.continueFrame()
	}
	if offset > s.bits.Left() {
		s.lose()
		return s.appendSilentFrames(dst, frames), fmt.Errorf("frame at bit %d of %d bytes: %w", offset, len(block), ErrInvalid)
	}
	// The first block counts a frame before it that no block has, and its own
	// first frame only fades in, before the sound.
	starts := s.fresh && s.opening.is(block, number, offset)
	first := s.bits.Pos() + offset
	var failed error
	if !starts {
		dst, failed = s.finishFrame(dst, offset)
	}
	s.bits.Reset(block)
	s.bits.Seek(first)
	s.sequence.restart = true
	for i := 1; i < frames; i++ {
		if err := s.decodeFrame(); err != nil {
			s.lose()
			return s.appendSilentFrames(dst, frames-i), errors.Join(failed, err)
		}
		if starts && i == 1 {
			s.advance()
			continue
		}
		dst = s.appendFrame(dst)
	}
	if s.bits.Overrun() {
		s.lose()
		return dst, errors.Join(failed, fmt.Errorf("frames of over %d bytes: %w", len(block), ErrInvalid))
	}
	s.lost = false
	return dst, errors.Join(failed, s.saved.keep(block, s.bits.Pos()))
}

// continueFrame adds the block, which no frame ends in, to the frame that
// continues.
func (s *standard) continueFrame() error {
	if s.saved.empty() || s.bits.Left() <= 0 {
		return nil
	}
	err := s.saved.join(&s.bits, s.bits.Left())
	if err != nil {
		s.lose()
	}
	return err
}

// finishFrame decodes the frame that ends with the next n bits, which is silent
// when its start is missing. There is none when the last block ended with one.
func (s *standard) finishFrame(dst []int16, n int) ([]int16, error) {
	switch {
	case s.lost:
		return s.appendSilentFrames(dst, 1), nil
	case s.saved.empty():
		return dst, nil
	}
	err := s.saved.join(&s.bits, n)
	if err == nil {
		s.saved.read(&s.bits)
		err = s.decodeFrame()
	}
	if err != nil {
		s.lose()
		return s.appendSilentFrames(dst, 1), err
	}
	return s.appendFrame(dst), nil
}

func (s *standard) appendSilentFrames(dst []int16, n int) []int16 {
	return appendSilence(dst, n*s.frameLength()*len(s.channels))
}

// appendFrame appends the frame decoded and makes way for the next.
func (s *standard) appendFrame(dst []int16) []int16 {
	dst = appendPCM(dst, s.planes, 0, s.frameLength())
	s.advance()
	return dst
}

// advance moves what the frame decoded adds to the next to the front.
func (s *standard) advance() {
	frame := s.frameLength()
	written := (frame + s.sizes[s.sequence.current].length) / 2
	for _, plane := range s.planes {
		copy(plane, plane[frame:frame+written])
		clear(plane[written:frame])
	}
	s.overlaps = true
}

// decodeFrame decodes the blocks of a frame into the outputs of the channels.
func (s *standard) decodeFrame() error {
	frame := s.frameLength()
	for at := 0; at < frame; {
		if err := s.readSizes(); err != nil {
			return err
		}
		size := &s.sizes[s.sequence.current]
		if at+size.length > frame {
			return fmt.Errorf("block of %d samples at %d of %d: %w", size.length, at, frame, ErrInvalid)
		}
		if err := s.decodeBlock(size); err != nil {
			return err
		}
		s.addBlock(size, (frame-size.length)/2+at)
		at += size.length
	}
	return nil
}

// readSizes moves on to the next block.
func (s *standard) readSizes() error {
	if s.sizeBits == 0 {
		return nil
	}
	q := &s.sequence
	q.previous, q.current = q.current, q.next
	if q.restart {
		q.restart = false
		q.previous, q.current = s.bits.Int(s.sizeBits), s.bits.Int(s.sizeBits)
	}
	q.next = s.bits.Int(s.sizeBits)
	if last := max(q.previous, q.current, q.next); last >= len(s.sizes) {
		*q = blockSequence{}
		return fmt.Errorf("block size %d of %d: %w", last, len(s.sizes), ErrInvalid)
	}
	return nil
}

// decodeBlock decodes a block into the spectra of the channels.
func (s *standard) decodeBlock(size *blockSize) error {
	r := &s.bits
	s.midSide = len(s.channels) == 2 && r.Flag()
	coded := false
	for i := range s.channels {
		s.channels[i].coded = r.Flag()
		coded = coded || s.channels[i].coded
	}
	if !coded {
		return nil
	}
	gain, err := readGain(r)
	if err != nil {
		return err
	}
	if s.noise != nil {
		s.readNoiseBands(size)
	}
	if err := s.readEnvelopes(size); err != nil {
		return err
	}
	if err := s.readLevels(size, levelBits(gain)); err != nil {
		return err
	}
	s.scale(size, gain)
	if first, second := &s.channels[0], &s.channels[len(s.channels)-1]; s.midSide && second.coded {
		if !first.coded {
			clear(first.spectrum[:size.length])
			first.coded = true
		}
		unmix(first.spectrum[:size.length], second.spectrum[:size.length])
	}
	return nil
}

// unmix turns a sum and a difference into the two channels.
func unmix(a, b []float32) {
	b = b[:len(a)]
	for i := range a {
		a[i], b[i] = a[i]+b[i], a[i]-b[i]
	}
}

// readGain reads the gain of a block, in decibels.
func readGain(r *msb.Reader) (int, error) {
	const more = 127
	gain := 1
	for {
		if r.Left() < 7 {
			return 0, fmt.Errorf("gain past the end: %w", ErrInvalid)
		}
		v := r.Int(7)
		gain += v
		if v != more {
			return gain, nil
		}
	}
}

// levelBits is the size of an escaped coefficient under the gain.
func levelBits(gain int) uint {
	switch {
	case gain < 15:
		return 13
	case gain < 32:
		return 12
	case gain < 40:
		return 11
	case gain < 45:
		return 10
	}
	return 9
}

// readNoiseBands reads which bands are noise and how loud.
func (s *standard) readNoiseBands(size *blockSize) {
	const lowestGain = -19
	r := &s.bits
	for i := range s.channels {
		if c := &s.channels[i]; c.coded {
			for j := range size.noiseBands {
				c.bands[j].noise = r.Flag()
			}
		}
	}
	for i := range s.channels {
		c := &s.channels[i]
		if !c.coded {
			continue
		}
		gain, any := 0, false
		for j := range size.noiseBands {
			band := &c.bands[j]
			switch {
			case !band.noise:
				continue
			case !any:
				gain, any = r.Int(7)+lowestGain, true
			default:
				gain += int(s.tables.highGain.read(r)) - highGainBias
			}
			band.gain = gain
		}
	}
}

// readEnvelopes reads the exponents of the coded channels, unless a block
// shorter than a frame keeps those before it.
func (s *standard) readEnvelopes(size *blockSize) error {
	shift := s.sequence.current
	sent := shift == 0 || s.bits.Flag()
	for i := range s.channels {
		c := &s.channels[i]
		if !c.coded {
			continue
		}
		e := &c.exponents
		if sent {
			if err := s.readExponents(e, size); err != nil {
				e.valid = false
				return err
			}
			e.shift, e.valid = shift, true
		}
		if !e.valid {
			return fmt.Errorf("first block without exponents: %w", ErrInvalid)
		}
	}
	return nil
}

// standardEscape is an escaped coefficient of versions 1 and 2.
type standardEscape struct{ levelBits, runBits uint }

func (e standardEscape) read(r *msb.Reader) (level uint32, run int, err error) {
	return uint32(r.Read(e.levelBits)), r.Int(e.runBits), nil
}

// readLevels reads the coefficients of the coded channels but those of the
// bands that are noise.
func (s *standard) readLevels(size *blockSize, levelBits uint) error {
	escaped := standardEscape{levelBits: levelBits, runBits: uint(s.frameBits)}
	for i := range s.channels {
		if c := &s.channels[i]; c.coded {
			n := size.end - s.start
			if s.noise != nil {
				for j, width := range size.noiseBands {
					if c.bands[j].noise {
						n -= width
					}
				}
			}
			book := s.tables.spectral[s.codebook][0]
			if i == 1 && s.midSide {
				book = s.tables.spectral[s.codebook][1]
			}
			clear(c.levels[:n])
			if err := readSpectrum(&s.bits, book, escaped, c.levels[:n], 0); err != nil {
				return err
			}
		}
		if s.version == V1 && len(s.channels) == 2 {
			s.bits.Align()
		}
	}
	return nil
}

// scale turns the levels of the coded channels into their spectra.
func (s *standard) scale(size *blockSize, gain int) {
	half := size.length / 2
	norm := 1 / float32(half)
	if s.version == V1 {
		norm = float32(float64(norm) * math.Sqrt(float64(half)))
	}
	for i := range s.channels {
		c := &s.channels[i]
		if !c.coded {
			continue
		}
		scale := float32(decibels(gain)/float64(c.exponents.highest)) * norm
		if s.noise != nil {
			s.noise.fill(c, size, s.envelopeOf(c), s.start, scale, norm)
			continue
		}
		coded := c.spectrum[s.start:size.end]
		clear(c.spectrum[:s.start])
		s.envelopeOf(c).scale(coded, c.levels, scale)
		clear(c.spectrum[size.end:size.length])
	}
}

func (s *standard) envelopeOf(c *standardChannel) envelope {
	return envelope{values: c.exponents.values, up: uint(s.sequence.current), down: uint(c.exponents.shift)}
}

// decibels is the factor a gain is.
func decibels(gain int) float64 { return exp10(float64(gain) * 0.05) }

func exp10(x float64) float64 { return gomath.Exp2(float64(x * (math.Ln10 / math.Ln2))) }

// addBlock transforms the spectra of a block and adds it to the outputs from
// sample at.
func (s *standard) addBlock(size *blockSize, at int) {
	rise := s.sizes[max(s.sequence.previous, s.sequence.current)].window
	fall := s.sizes[max(s.sequence.next, s.sequence.current)].window
	samples := s.samples[:size.length]
	for i := range s.channels {
		c := &s.channels[i]
		switch {
		case c.coded:
			size.mdct.inverse(samples, c.spectrum, s.work)
		case i == 0 || !s.midSide:
			clear(samples)
		}
		out := c.output[at : at+2*size.length]
		addRise(out[:size.length], samples, rise)
		setFall(out[size.length:], samples, fall)
	}
}

// addRise adds the first half of a block to what the one before left in out,
// from the middle of its samples. The window may be shorter than the block,
// which then starts late and is whole after it.
func addRise(out, samples, window []float32) {
	middle, half := len(out)/2, len(window)/2
	before, after := out[middle-half:middle], out[middle:middle+half]
	low, high := window[:half], window[half:]
	for i, v := range samples[:half] {
		j := half - 1 - i
		before[j] -= float32(v * low[j])
		after[i] += float32(v * high[i])
	}
	copy(out[middle+half:], samples[half:middle])
}

// setFall sets out to the second half of a block, which a window shorter than
// it ends early.
func setFall(out, samples, window []float32) {
	middle, half := len(out)/2, len(window)/2
	samples = samples[middle:]
	early := middle - half
	copy(out[:early], samples[:early])
	before, after := out[early:middle], out[middle:middle+half]
	low, high := window[:half], window[half:]
	for i, v := range samples[early : early+half] {
		j := half - 1 - i
		before[i] = v * high[j]
		after[j] = v * low[i]
	}
	clear(out[middle+half:])
}
