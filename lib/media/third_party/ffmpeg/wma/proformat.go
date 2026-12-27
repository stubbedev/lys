// Wmapro compatible decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
//
// WMA 9/3/PRO compatible decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2009 Sascha Sommer
//
// Translated to Go from FFmpeg 9.1's wmaprodec.c and wmaprodata.h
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
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// The bounds of Pro.
const (
	maxProChannels   = 8
	maxSubframes     = 32
	maxFrameSizeBits = 25
	maxBitsPerSample = 32
	proExtraSize     = 18
	bandAlign        = 4
)

// The flags in the extra data of Pro.
const (
	flagFrameLengthMask = 0x6
	flagLongerFrames    = 0x2
	flagShorterFrames   = 0x4
	flagShortestFrames  = 0x6
	flagSubframesShift  = 3
	flagSubframesMask   = 7
	flagLengthPrefix    = 0x40
	flagDynamicRange    = 0x80
)

// proCriticalFrequencies bound the scale factor bands, in Hz.
var proCriticalFrequencies = [...]int{
	100, 200, 300, 400, 510, 630, 770, 920, 1080, 1270, 1480, 1720, 2000, 2320, 2700, 3150, 3700, 4400, 5300, 6400,
	7700, 9500, 12000, 15500, 20675, 28575, 41375, 63875,
}

// maxBands is the most scale factor bands a subframe has.
const maxBands = len(proCriticalFrequencies) + 1

// subframeSize is the layout of the subframes of one length.
type subframeSize struct {
	*block
	length int
	// edges are where the scale factor bands start and the last ends.
	edges []int
	// sources has for each size the band of it each band takes the scale factor
	// of when it keeps that size's.
	sources [][]uint8
}

// proFormat is what the header of a Pro stream sets up.
type proFormat struct {
	channelCount  int
	speakers      uint32
	bitsPerSample int
	frameBits     int
	// sizeBits is the size of a frame's length in bits, and lengthPrefix says
	// each frame starts with it.
	sizeBits     uint
	lengthPrefix bool
	dynamicRange bool
	// sizes are the lengths a subframe may have, each half the one before, the
	// first a frame's.
	sizes []subframeSize
}

func (f *proFormat) frameLength() int { return 1 << f.frameBits }

func parsePro(sound ffmpeg.Sound) (proFormat, error) {
	if len(sound.Extra) < proExtraSize {
		return proFormat{}, fmt.Errorf("%d bytes of extra data: %w", len(sound.Extra), errors.ErrUnsupported)
	}
	flags := int(binary.LittleEndian.Uint16(sound.Extra[14:]))
	f := proFormat{
		bitsPerSample: int(binary.LittleEndian.Uint16(sound.Extra)),
		speakers:      binary.LittleEndian.Uint32(sound.Extra[2:]),
		channelCount:  sound.Channels,
		frameBits:     proFrameBits(sound.SampleRate, flags),
		sizeBits:      uint(log2(sound.BlockAlign)) + 4,
		lengthPrefix:  flags&flagLengthPrefix != 0,
		dynamicRange:  flags&flagDynamicRange != 0,
	}
	if f.speakers != 0 {
		f.channelCount = bits.OnesCount32(f.speakers)
	}
	halvings := flags >> flagSubframesShift & flagSubframesMask
	switch {
	case f.bitsPerSample < 1 || f.bitsPerSample > maxBitsPerSample:
		return proFormat{}, fmt.Errorf("%d bits a sample: %w", f.bitsPerSample, errors.ErrUnsupported)
	case f.sizeBits > maxFrameSizeBits:
		return proFormat{}, fmt.Errorf("blocks of %d bytes: %w", sound.BlockAlign, errors.ErrUnsupported)
	case f.frameBits > maxBlockBits:
		return proFormat{}, fmt.Errorf("frames of %d samples: %w", f.frameLength(), errors.ErrUnsupported)
	case f.channelCount > maxProChannels || f.channelCount > sound.Channels:
		return proFormat{}, fmt.Errorf("speakers %#x: %w", f.speakers, errors.ErrUnsupported)
	case 1<<halvings > maxSubframes || f.frameBits-halvings < minBlockBits:
		return proFormat{}, fmt.Errorf("%d subframes of a frame of %d samples: %w", 1<<halvings, f.frameLength(), ErrInvalid)
	}
	for shift := range halvings + 1 {
		size := subframeSize{block: blockOf(f.frameBits - shift), length: f.frameLength() >> shift}
		size.edges = bandEdges(size.length, sound.SampleRate)
		if len(size.edges) < 2 {
			return proFormat{}, fmt.Errorf("no bands in %d samples: %w", size.length, ErrInvalid)
		}
		f.sizes = append(f.sizes, size)
	}
	for shift := range f.sizes {
		f.sizes[shift].sources = bandSources(f.sizes, shift)
	}
	return f, nil
}

// proFrameBits is the logarithm of the frame length.
func proFrameBits(sampleRate, flags int) int {
	n := frameBits(sampleRate, Pro)
	switch flags & flagFrameLengthMask {
	case flagLongerFrames:
		return n + 1
	case flagShorterFrames:
		return n - 1
	case flagShortestFrames:
		return n - 2
	}
	return n
}

// bandEdges are where the scale factor bands of a subframe start and the last
// ends.
func bandEdges(length, sampleRate int) []int {
	edges := make([]int, 1, maxBands)
	for _, frequency := range proCriticalFrequencies {
		edge := (2*length*frequency/sampleRate + 2) / bandAlign * bandAlign
		if edge > edges[len(edges)-1] {
			edges = append(edges, edge)
		}
		if edge >= length {
			break
		}
	}
	if len(edges) > 1 {
		edges[len(edges)-1] = length
	}
	return edges
}

// bandSources are the sources of the size at shift: the bands that hold the
// middle of each of its own.
func bandSources(sizes []subframeSize, shift int) [][]uint8 {
	edges := sizes[shift].edges
	sources := make([][]uint8, len(sizes))
	for other := range sizes {
		source := make([]uint8, len(edges)-1)
		for b := range source {
			middle := (edges[b] + edges[b+1] - 1) << shift >> 1
			for sizes[other].edges[int(source[b])+1]<<other < middle {
				source[b]++
			}
		}
		sources[other] = source
	}
	return sources
}
