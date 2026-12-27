// Wmapro compatible decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
//
// Translated to Go from FFmpeg 9.1's wmaprodec.c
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

// proTables are the codes and the rotations the Pro decoders share.
type proTables struct {
	scaleFactors    *lookup
	scaleFactorRuns *lookup
	spectral        [len(proSpectralCodes)]*lookup
	quads           *lookup
	pairs           *lookup
	singles         *lookup
	// sines are those of the first quarter of a turn.
	sines [quarterTurn + 1]float32
}

var sharedPro struct {
	once   sync.Once
	tables proTables
}

func proTablesOnce() *proTables {
	sharedPro.once.Do(func() {
		t := &sharedPro.tables
		t.scaleFactors = newLengthLookup(scaleFactorCodes, symbolValue)
		t.scaleFactorRuns = newLengthLookup(scaleFactorRunCodes, func(symbol uint16) uint32 {
			return runLevel(symbol, uint16(scaleFactorRuns[symbol]), scaleFactorLevels[symbol])
		})
		for i := range t.spectral {
			t.spectral[i] = newLengthLookup(proSpectralCodes[i], func(symbol uint16) uint32 {
				return runLevel(symbol, proSpectralRuns[i][symbol], proSpectralLevels[i][symbol])
			})
		}
		t.quads = newLengthLookup(quadCodes, symbolValue)
		t.pairs = newLengthLookup(pairCodes, symbolValue)
		t.singles = newLengthLookup(singleCodes, symbolValue)
		for i := range t.sines {
			t.sines[i] = float32(gomath.Sin(float64(i) * math.Pi / (2 * quarterTurn)))
		}
	})
	return &sharedPro.tables
}

// runLevel is the value of a code of a run and a level, the first two symbols
// of whose codebook are the escape and the end.
func runLevel(symbol, run uint16, level uint8) uint32 {
	switch symbol {
	case 0:
		return spectralEscape
	case 1:
		return spectralEnd
	}
	return uint32(run)<<spectralRunShift | uint32(level)
}

// proChannel is a channel of a Pro stream.
type proChannel struct {
	// subframes are the sizes, as indices, of the count subframes of the frame,
	// next the one to select, which starts at sample at of the frame.
	subframes [maxSubframes]uint8
	count     int
	next      int
	at        int
	// first says the subframe selected is the first of the frame.
	first bool
	// before is the length of the subframe before.
	before int

	// output is half a frame of the one before, then the frame. The subframe
	// decoded is a part of it, first as coefficients.
	output   []float32
	subframe []float32

	grouped bool
	// coded says the subframe has coefficients of the channel, vectors of them
	// in fours.
	coded   bool
	vectors int
	scale   scaleFactors
	// step is the quantiser step of the subframe, in decibels.
	step int
}

// pro decodes Windows Media Audio Pro.
type pro struct {
	proFormat
	tables   *proTables
	channels []proChannel
	// planes are the outputs of the channels.
	planes [][]float32

	block msb.Reader
	frame msb.Reader
	// end is where the bits of frame end.
	end   int
	saved reservoir

	opening opening
	// number is that of the block before.
	number int
	// lost says that the block is not the one after the last decoded, and
	// fresh that none was since the reset.
	lost, fresh bool
	// leading says the next frame is that before the sound.
	leading bool

	// current are the channels the subframe selected has, shift its size as an
	// index, and groups those that are mixed.
	current []int
	shift   int
	groups  []channelGroup
	// vectorsStated says the subframe states how many of its coefficients come
	// in vectors.
	vectorsStated bool
	// spectrum is a subframe going into the transform and work what that takes.
	spectrum []float32
	work     []complex64
}

func newPro(sound ffmpeg.Sound) (*pro, error) {
	format, err := parsePro(sound)
	if err != nil {
		return nil, err
	}
	frame := format.frameLength()
	p := &pro{
		proFormat: format,
		tables:    proTablesOnce(),
		channels:  make([]proChannel, format.channelCount),
		saved:     newReservoir(),
		current:   make([]int, 0, format.channelCount),
		groups:    make([]channelGroup, 0, format.channelCount),
		spectrum:  make([]float32, frame),
		work:      make([]complex64, frame/2),
	}
	for i := range p.channels {
		p.channels[i].output = make([]float32, frame+frame/2)
		p.channels[i].before = frame
		p.planes = append(p.planes, p.channels[i].output)
	}
	p.reset()
	return p, nil
}

func (p *pro) reset() {
	p.lose()
	p.fresh = true
}

// lose forgets the frame that continues and the sound the next one overlaps.
func (p *pro) lose() {
	p.lost, p.leading = true, false
	p.saved.clear()
	for _, plane := range p.planes {
		clear(plane)
	}
}

func (p *pro) flush(dst []int16) []int16 { return dst }

// decode decodes the frame that ends in the block and those it holds whole, and
// keeps the start of the last.
func (p *pro) decode(dst []int16, block []byte) ([]int16, error) {
	r := &p.block
	r.Reset(block)
	number := r.Int(4)
	r.Skip(2)
	n := r.Int(p.sizeBits)
	if number != (p.number+1)%16 && !p.lost {
		p.lose()
	}
	// The time of the first block is two frames before the sound: one that no
	// block has, and one that only fades in.
	starts := p.fresh && p.opening.is(block, number, n)
	p.leading = p.leading || starts
	p.number, p.fresh = number, false
	if left := r.Left(); n > left {
		if p.lost {
			return dst, nil
		}
		return dst, p.join(left)
	}
	var failed error
	if p.lost {
		p.lost = false
		r.Skip(uint(n))
		if n > 0 || starts {
			dst = p.appendSilentFrame(dst)
		}
	} else if failed = p.join(n); failed == nil {
		dst, failed = p.decodeSaved(dst, n)
	}
	limit := len(dst) + maxPacketSamples*len(p.channels)
	for more := p.lengthPrefix; more && r.Left() > int(p.sizeBits); {
		size := int(r.Peek(p.sizeBits))
		if size == 0 || size > r.Left() {
			break
		}
		p.frame.Reset(block)
		p.frame.Seek(r.Pos())
		p.end = r.Pos() + size
		var err error
		if dst, more, err = p.decodeFrame(dst); err != nil {
			p.lose()
			return p.appendSilentFrame(dst), errors.Join(failed, err)
		}
		if len(dst) > limit {
			p.lose()
			return dst, errors.Join(failed, tooLong())
		}
		r.Skip(uint(size))
	}
	return dst, errors.Join(failed, p.keep(block))
}

// join adds the next n bits of the block to the frame that continues.
func (p *pro) join(n int) error {
	err := p.saved.join(&p.block, n)
	if err != nil {
		p.lose()
	}
	return err
}

// keep saves the rest of the block for the next.
func (p *pro) keep(block []byte) error {
	if p.block.Left() <= 0 {
		p.saved.clear()
		return nil
	}
	err := p.saved.keep(block, p.block.Pos())
	if err != nil {
		p.lose()
	}
	return err
}

// decodeSaved decodes the frame the last n bits joined end or, when frames do
// not state their length, all of those kept.
func (p *pro) decodeSaved(dst []int16, n int) ([]int16, error) {
	if p.saved.empty() || p.lengthPrefix && n == 0 {
		return dst, nil
	}
	p.saved.read(&p.frame)
	p.end = p.saved.end
	limit := len(dst) + maxPacketSamples*len(p.channels)
	for more := true; more && p.frame.Pos() < p.end; {
		var err error
		if dst, more, err = p.decodeFrame(dst); err == nil && len(dst) > limit {
			err = tooLong()
		}
		if err != nil {
			p.lose()
			p.lost = false
			return p.appendSilentFrame(dst), err
		}
		if p.lengthPrefix {
			break
		}
	}
	return dst, nil
}

func (p *pro) appendSilentFrame(dst []int16) []int16 {
	return appendSilence(dst, p.frameLength()*len(p.channels))
}

// decodeFrame decodes a frame and reports whether another follows it.
func (p *pro) decodeFrame(dst []int16) (out []int16, more bool, err error) {
	r := &p.frame
	start, length := r.Pos(), 0
	if p.lengthPrefix {
		length = r.Int(p.sizeBits)
	}
	if err := p.readTiles(); err != nil {
		return dst, false, err
	}
	p.skipPostProcessing()
	if p.dynamicRange {
		r.Skip(dynamicRangeBits)
	}
	first, last := p.readTrim()
	for i := range p.channels {
		c := &p.channels[i]
		c.next, c.at, c.scale.sent = 0, 0, false
	}
	for p.selectSubframe() {
		if err := p.decodeSubframe(); err != nil {
			return dst, false, err
		}
	}
	if p.lengthPrefix {
		// A bit no version uses and the flag end the frame.
		if used := r.Pos() - start + 2; used != length {
			return dst, false, fmt.Errorf("frame of %d bits of which %d are used: %w", length, used, ErrInvalid)
		}
		r.Skip(1)
	} else {
		for r.Pos() < p.end && !r.Flag() {
		}
	}
	switch {
	case p.leading:
		p.leading = false
		dst = p.appendSilentFrame(dst)
	case first < last:
		dst = appendPCM(dst, p.planes, first, last)
	}
	for _, plane := range p.planes {
		copy(plane, plane[p.frameLength():])
	}
	return dst, r.Flag(), nil
}

const (
	dynamicRangeBits   = 8
	postProcessingBits = 4
)

// skipPostProcessing skips the matrix a player may mix the channels by.
func (p *pro) skipPostProcessing() {
	if n := len(p.channels); n > 1 && p.frame.Flag() && p.frame.Flag() {
		p.frame.Skip(uint(postProcessingBits * n * n))
	}
}

// readTrim reads which samples of the frame are of the stream, those from first
// up to last.
func (p *pro) readTrim() (first, last int) {
	r, frame := &p.frame, p.frameLength()
	if !r.Flag() {
		return 0, frame
	}
	size := uint(p.frameBits + 1)
	if r.Flag() {
		first = r.Int(size)
	}
	if r.Flag() {
		last = r.Int(size)
	}
	return first, frame - last
}
