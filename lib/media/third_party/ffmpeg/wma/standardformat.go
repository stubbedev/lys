// WMA compatible codec
// Copyright (c) 2002-2007 The FFmpeg Project
//
// WMA compatible decoder
// Copyright (c) 2002 The FFmpeg Project
//
// common code shared by all WMA variants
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
//
// Translated to Go from FFmpeg 9.1's wma.c, wmadec.c, wma_common.c and wma_freqs.c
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

// The bounds of versions 1 and 2.
const (
	maxStandardRate     = 50000
	maxStandardChannels = 2
	minStandardBits     = 7
	// maxOffsetBits is the widest a block states the end of the frame it
	// continues in.
	maxOffsetBits = 25
	// lowestCoefficient is the first coefficient version 1 codes.
	lowestCoefficient = 3
	// uncodedPercent is the share of a block's coefficients, the highest, that is
	// never coded.
	uncodedPercent = 9
)

// The bits of the flags in the extra data of versions 1 and 2.
const (
	flagCodedExponents = 1 << iota
	flagReservoir
	flagBlockLengths
	blockLengthsShift = iota
	blockLengthsMask  = 3
)

// brokenFlags are the flags of streams that state varying block lengths and
// have none.
const brokenFlags = 0xd

// criticalFrequencies bound the bands of the ear, in Hz.
var criticalFrequencies = [...]int{
	100, 200, 300, 400, 510, 630, 770, 920, 1080, 1270, 1480, 1720, 2000, 2320, 2700, 3150, 3700, 4400, 5300, 6400,
	7700, 9500, 12000, 15500, 24500,
}

// blockSize is the layout of the blocks of one length.
type blockSize struct {
	*block
	length int
	// bands are the widths of the runs of coefficients that share an exponent.
	bands []int
	// noiseStart is where the bands that may be all noise start, noiseBands
	// their widths and end where the coded coefficients do.
	noiseStart, end int
	noiseBands      []int
}

// standardFormat is what the header of a stream of version 1 or 2 sets up.
type standardFormat struct {
	version      Version
	channelCount int
	// codedExponents has exponents coded one by one, not as the coefficients of
	// a filter.
	codedExponents bool
	reservoir      bool
	// noisy fills what is not coded with noise.
	noisy bool
	// start is the first coded coefficient.
	start      int
	frameBits  int
	offsetBits uint
	// sizes are the lengths a block may have, each half the one before, the
	// first a frame's, and sizeBits the bits that choose one, none when all
	// blocks are frames.
	sizes    []blockSize
	sizeBits uint
	// codebook indexes spectralCodebooks.
	codebook int
}

func (f *standardFormat) frameLength() int { return 1 << f.frameBits }

func parseStandard(version Version, sound ffmpeg.Sound) (standardFormat, error) {
	switch {
	case sound.SampleRate > maxStandardRate || sound.Channels > maxStandardChannels:
		return standardFormat{}, errors.ErrUnsupported
	case sound.ByteRate <= 0:
		return standardFormat{}, fmt.Errorf("%d bytes a second: %w", sound.ByteRate, ErrInvalid)
	}
	flags := standardFlags(version, sound.Extra)
	f := standardFormat{
		version:        version,
		channelCount:   sound.Channels,
		codedExponents: flags&flagCodedExponents != 0,
		reservoir:      flags&flagReservoir != 0,
		frameBits:      frameBits(sound.SampleRate, version),
	}
	if version == V1 {
		f.start = lowestCoefficient
	}
	rate := newBitRate(sound)
	f.offsetBits = uint(log2(int(float64(float64(rate.perSample*float32(f.frameLength()))/8)+0.5))) + 2 + 3
	if f.offsetBits > maxOffsetBits {
		return standardFormat{}, fmt.Errorf("%d bytes a second: %w", sound.ByteRate, errors.ErrUnsupported)
	}
	var noiseFrequency float32
	noiseFrequency, f.noisy = rate.noise(version, sound)
	f.codebook = rate.codebook(sound.SampleRate)

	sizes := 1
	if flags&flagBlockLengths != 0 {
		sizes += blockLengths(flags, 8*sound.ByteRate/sound.Channels, f.frameBits)
		f.sizeBits = uint(bits.Len(uint(sizes - 1)))
	}
	for shift := range sizes {
		f.sizes = append(f.sizes, f.newBlockSize(shift, sound.SampleRate, noiseFrequency))
	}
	return f, nil
}

// standardFlags is the flags of the extra data, none when it is too short.
func standardFlags(version Version, extra []byte) uint16 {
	at := 2
	if version == V2 {
		at = 4
	}
	if len(extra) < at+2 {
		return 0
	}
	flags := binary.LittleEndian.Uint16(extra[at:])
	if version == V2 && len(extra) >= 8 && flags == brokenFlags {
		flags &^= flagBlockLengths
	}
	return flags
}

// blockLengths is how many times the flags let a frame's length be halved.
func blockLengths(flags uint16, channelBitRate, frameBits int) int {
	const highBitRate = 32000
	n := int(flags>>blockLengthsShift&blockLengthsMask) + 1
	if channelBitRate >= highBitRate {
		n += 2
	}
	return min(n, frameBits-minStandardBits)
}

// frameBits is the logarithm of the frame length.
func frameBits(sampleRate int, version Version) int {
	switch {
	case sampleRate <= 16000:
		return 9
	case sampleRate <= 22050 || sampleRate <= 32000 && version == V1:
		return 10
	case sampleRate <= 48000 || version < Pro:
		return 11
	case sampleRate <= 96000:
		return 12
	}
	return 13
}

func log2(n int) int { return bits.Len(uint(n|1)) - 1 }

// bitRate is the bits a stream spends on a sample, weighted for what the two
// channels of stereo share.
type bitRate struct {
	perSample, weighted float32
}

func newBitRate(sound ffmpeg.Sound) bitRate {
	const stereoWeight = 1.6
	r := bitRate{perSample: float32(8*sound.ByteRate) / float32(sound.Channels*sound.SampleRate)}
	r.weighted = r.perSample
	if sound.Channels == 2 {
		r.weighted = float32(float64(r.perSample) * stereoWeight)
	}
	return r
}

func (r bitRate) codebook(sampleRate int) int {
	switch {
	case sampleRate >= 32000 && float64(r.weighted) < 0.72:
		return 0
	case sampleRate >= 32000 && float64(r.weighted) < 1.16:
		return 1
	}
	return 2
}

// noise is the frequency from which bands may be noise and whether noise fills
// what is not coded at all.
func (r bitRate) noise(version Version, sound ffmpeg.Sound) (frequency float32, noisy bool) {
	share, noisy := r.noiseShare(nominalRate(version, sound.SampleRate))
	return float32(float64(float32(float64(sound.SampleRate)*0.5)) * share), noisy
}

func (r bitRate) noiseShare(nominal int) (share float64, noisy bool) {
	perSample, weighted := float64(r.perSample), float64(r.weighted)
	switch nominal {
	case 44100:
		if weighted >= 0.61 {
			return 1, false
		}
		return 0.4, true
	case 22050:
		switch {
		case weighted >= 1.16:
			return 1, false
		case weighted >= 0.72:
			return 0.7, true
		}
		return 0.6, true
	case 16000:
		if perSample > 0.5 {
			return 0.5, true
		}
		return 0.3, true
	case 11025:
		return 0.7, true
	case 8000:
		switch {
		case perSample <= 0.625:
			return 0.5, true
		case perSample > 0.75:
			return 1, false
		}
		return 0.65, true
	}
	switch {
	case perSample >= 0.8:
		return 0.75, true
	case perSample >= 0.6:
		return 0.6, true
	}
	return 0.5, true
}

// nominalRate is the sample rate the noise of a stream goes by, which version 2
// rounds down to a usual one.
func nominalRate(version Version, sampleRate int) int {
	if version == V2 {
		for _, usual := range [...]int{44100, 22050, 16000, 11025, 8000} {
			if sampleRate >= usual {
				return usual
			}
		}
	}
	return sampleRate
}

func (f *standardFormat) newBlockSize(shift, sampleRate int, noiseFrequency float32) blockSize {
	frame := f.frameLength()
	length := frame >> shift
	s := blockSize{
		block:      blockOf(f.frameBits - shift),
		length:     length,
		bands:      f.exponentBands(length, sampleRate),
		noiseStart: int(float64(float32(float32(2*length)*noiseFrequency)/float32(sampleRate)) + 0.5),
		end:        (frame - frame*uncodedPercent/100) >> shift,
	}
	start := 0
	for _, width := range s.bands {
		end := start + width
		if coded := min(end, s.end) - max(start, s.noiseStart); coded > 0 {
			s.noiseBands = append(s.noiseBands, coded)
		}
		start = end
	}
	return s
}

// exponentBands are the widths of the exponent bands of a block, which cover
// it.
func (f *standardFormat) exponentBands(length, sampleRate int) []int {
	if f.version == V2 {
		if fixed := fixedExponentBands(log2(length)-minStandardBits, sampleRate); fixed != nil {
			bands := make([]int, len(fixed))
			for i, width := range fixed {
				bands[i] = int(width)
			}
			return bands
		}
	}
	var bands []int
	last := 0
	for _, frequency := range criticalFrequencies {
		end := min(f.bandEnd(2*length*frequency, sampleRate), length)
		if end > last {
			bands = append(bands, end-last)
			last = end
		}
	}
	if last < length {
		bands = append(bands, length-last)
	}
	return bands
}

// bandEnd rounds the quotient to a coefficient, in version 2 to every fourth.
func (f *standardFormat) bandEnd(n, sampleRate int) int {
	if f.version == V1 {
		return (n + sampleRate/2) / sampleRate
	}
	return (n + 2*sampleRate) / (4 * sampleRate) * 4
}

// fixedExponentBands are the bands of version 2 for the shorter blocks of the
// higher sample rates, nil for any other.
func fixedExponentBands(size, sampleRate int) []uint8 {
	switch {
	case size >= len(exponentBands44100):
		return nil
	case sampleRate >= 44100:
		return exponentBands44100[size]
	case sampleRate >= 32000:
		return exponentBands32000[size]
	case sampleRate >= 22050:
		return exponentBands22050[size]
	}
	return nil
}
