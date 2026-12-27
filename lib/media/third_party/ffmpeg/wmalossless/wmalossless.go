// Windows Media Audio Lossless decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
// Copyright (c) 2011 Andreas Öman
// Copyright (c) 2011 - 2012 Mashiat Sarker Shakkhar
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

// Package wmalossless decodes Windows Media Audio 9 Lossless (WAVE format
// 0x0163) to interleaved signed 16-bit PCM, bit for bit as FFmpeg does:
// 16 and 24-bit samples of up to eight channels. Samples of 24 bits keep
// their 16 most significant. Channels come in the order of the bits of
// ChannelMask.
//
// A packet is one ASF media object: one or more blocks of BlockAlign
// bytes, the last of which may be shorter. A frame may start in one block
// and end in a later one, so the samples of a packet are those of the
// frames that end in it, the first of which can have started before the
// packet's time. A stream whose frames do not state their length is
// decoded one block late, and Flush gives its last frames.
//
//	d, err := wmalossless.NewDecoder(format)
//	pcm, err = d.Decode(pcm[:0], packet.Data)
//	pcm = d.Flush(pcm[:0]) // at the end of the stream
package wmalossless

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"

	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// ErrInvalid is a format or a packet that breaks the syntax; the errors of
// NewDecoder and Decode wrap it with what was wrong.
var ErrInvalid = errors.New("invalid Windows Media Audio Lossless")

const (
	maxChannels = 8
	// maxFrameBytes is the most a frame's bits take for each channel.
	maxFrameBytes = 32768
	maxBlockAlign = 1 << 21
	// maxPacketSamples bounds what one packet decodes to, which is nearly
	// nothing coded for digital silence.
	maxPacketSamples = 1 << 23

	// extraSize is the least extra data, extraBits, extraMask and
	// extraFlags where its fields lie.
	extraSize  = 18
	extraBits  = 0
	extraMask  = 2
	extraFlags = 14

	// The compression features of the extra data's flags.
	flagFrameLength   = 0x0006
	flagSubframes     = 0x0038
	flagSubframeShift = 3
	flagLengthPrefix  = 0x0040
	flagDynamicRange  = 0x0080
	flagV3RTM         = 0x0100

	sequenceBits = 4
	sequenceMask = 1<<sequenceBits - 1
)

// Decoder decodes one stream's packets in order; it belongs to one
// goroutine.
type Decoder struct {
	sampleRate, channels int
	channelMask          uint32
	blockAlign           int

	// bitDepth is 16 or 24.
	bitDepth uint
	// sizeBits is the bits of a frame's length.
	sizeBits        uint
	lengthPrefixed  bool
	dynamicRange    bool
	v3RTM           bool
	samplesPerFrame int
	maxSubframes    int
	minSubframe     int

	// lost is set while the next block's frames cannot continue the last
	// one's: at the start and once blocks or bits were lost.
	lost      bool
	sequence  int
	reservoir reservoir
	block     window
	frame     window
	// limit is the length dst must not pass in this Decode.
	limit int

	tiles [maxChannels]tiling
	pred  predictor
}

// NewDecoder reads the stream's format, whose Extra states the sample
// size, the channel mask and the features the stream uses.
func NewDecoder(format ffmpeg.Sound) (*Decoder, error) {
	d, err := newDecoder(format)
	if err != nil {
		return nil, fmt.Errorf("wmalossless: %w", err)
	}
	return d, nil
}

func invalid(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), ErrInvalid)
}

func unsupported(why string, args ...any) error {
	return fmt.Errorf("%s: %w", fmt.Sprintf(why, args...), errors.ErrUnsupported)
}

func newDecoder(format ffmpeg.Sound) (*Decoder, error) {
	switch {
	case format.BlockAlign <= 0 || format.BlockAlign > maxBlockAlign:
		return nil, invalid("blocks of %d bytes", format.BlockAlign)
	case format.SampleRate <= 0:
		return nil, invalid("a sample rate of %d", format.SampleRate)
	case len(format.Extra) < extraSize:
		return nil, unsupported("%d bytes of extra data", len(format.Extra))
	}
	bitDepth := uint(binary.LittleEndian.Uint16(format.Extra[extraBits:]))
	if bitDepth != 16 && bitDepth != 24 {
		return nil, invalid("samples of %d bits", bitDepth)
	}
	mask := binary.LittleEndian.Uint32(format.Extra[extraMask:])
	channels := format.Channels
	if mask != 0 {
		channels = bits.OnesCount32(mask)
	}
	if channels < 1 {
		return nil, invalid("%d channels", channels)
	}
	if channels > maxChannels {
		return nil, unsupported("%d channels", channels)
	}
	flags := binary.LittleEndian.Uint16(format.Extra[extraFlags:])
	samples := 1 << frameLengthBits(format.SampleRate, flags)
	subframes := 1 << (flags & flagSubframes >> flagSubframeShift)
	if subframes > maxSubframes {
		return nil, invalid("frames of %d subframes", subframes)
	}
	d := &Decoder{
		sampleRate:      format.SampleRate,
		channels:        channels,
		channelMask:     mask,
		blockAlign:      format.BlockAlign,
		bitDepth:        bitDepth,
		sizeBits:        uint(bits.Len(uint(format.BlockAlign))) + 3,
		lengthPrefixed:  flags&flagLengthPrefix != 0,
		dynamicRange:    flags&flagDynamicRange != 0,
		v3RTM:           flags&flagV3RTM != 0,
		samplesPerFrame: samples,
		maxSubframes:    subframes,
		minSubframe:     samples / subframes,
		reservoir:       reservoir{limit: channels * maxFrameBytes},
	}
	d.pred.init(channels, samples, bitDepth, d.v3RTM)
	d.Reset()
	return d, nil
}

// frameLengthBits is the log2 of the samples of a frame at a sample rate,
// which flags make longer or shorter.
func frameLengthBits(rate int, flags uint16) int {
	n := 13
	switch {
	case rate <= 16000:
		n = 9
	case rate <= 22050:
		n = 10
	case rate <= 48000:
		n = 11
	case rate <= 96000:
		n = 12
	}
	switch flags & flagFrameLength {
	case 2:
		n++
	case 4:
		n--
	case 6:
		n -= 2
	}
	return n
}

// SampleRate is the stream's rate in frames per second.
func (d *Decoder) SampleRate() int { return d.sampleRate }

// Channels is the stream's channel count: that of ChannelMask, or the
// format's where the mask is 0.
func (d *Decoder) Channels() int { return d.channels }

// ChannelMask is the speakers of the stream's channels as the extra data
// states them, the bits of a WAVEFORMATEXTENSIBLE channel mask; 0 for
// none stated.
func (d *Decoder) ChannelMask() uint32 { return d.channelMask }

// Reset forgets what came before, for a seek: the bits of a frame the
// next packet would end are passed over, and so are the predicted frames up
// to the first with a seekable tile, which starts the prediction anew.
// They decode to no samples and are no error.
func (d *Decoder) Reset() { d.lose() }

// lose makes the decoder start over at the next seekable tile.
func (d *Decoder) lose() {
	d.lost = true
	d.reservoir.clear()
	d.pred.ready = false
}

// Decode decodes one packet and appends the interleaved samples of the
// frames that end in it to dst. A frame that breaks the syntax ends the
// packet with an error, the samples of the frames before it appended;
// after it, and after a gap in the blocks' sequence numbers, which is no
// error, decoding goes on as after a Reset, so that what comes out is
// either lossless or missing.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	d.limit = len(dst) + maxPacketSamples
	for rest := packet; len(rest) > 0; {
		n := min(d.blockAlign, len(rest))
		var err error
		if dst, err = d.decodeBlock(dst, rest[:n]); err != nil {
			d.lose()
			return dst, fmt.Errorf("wmalossless: block at %d of a packet of %d bytes: %w", len(packet)-len(rest), len(packet), err)
		}
		rest = rest[n:]
	}
	return dst, nil
}

// Flush appends the frames still held at the end of the stream, which only
// a stream whose frames do not state their length has, and resets the
// decoder.
func (d *Decoder) Flush(dst []int16) []int16 {
	d.limit = len(dst) + maxPacketSamples
	if !d.lengthPrefixed && !d.lost {
		d.reservoir.open(&d.frame)
		dst, _ = d.reservoirFrames(dst)
	}
	d.Reset()
	return dst
}

// decodeBlock decodes the frames that end in block b and keeps the bits
// after them for the next.
func (d *Decoder) decodeBlock(dst []int16, b []byte) ([]int16, error) {
	r := &d.block
	r.open(b, 0, 8*len(b))
	sequence := r.Int(sequenceBits)
	const seekableAndSpliced = 2
	r.Skip(seekableAndSpliced)
	spill := r.Int(d.sizeBits)
	left := r.left()
	if left <= 0 {
		return dst, invalid("a block of %d bytes", len(b))
	}
	if !d.lost && sequence != (d.sequence+1)&sequenceMask {
		d.lose()
	}
	d.sequence = sequence
	if spill >= left {
		if d.lost {
			return dst, nil
		}
		return dst, d.reservoir.append(&r.Reader, left)
	}

	start := r.Pos() + spill
	if !d.lost && spill > 0 {
		if err := d.reservoir.append(&r.Reader, spill); err != nil {
			return dst, err
		}
	}
	d.reservoir.open(&d.frame)
	d.lost = false
	r.Seek(start)
	var err error
	if d.frame.left() > 0 && spill > 0 {
		if dst, _, err = d.decodeFrame(dst); err != nil && !errors.Is(err, errUnseekable) {
			return dst, err
		}
	}
	if d.lengthPrefixed {
		dst, err = d.blockFrames(dst, b)
	} else if err == nil {
		dst, err = d.reservoirFrames(dst)
	}
	if err != nil && !errors.Is(err, errUnseekable) {
		return dst, err
	}
	return dst, d.reservoir.set(b, r.Pos())
}

// blockFrames decodes the whole frames of block b, each behind its length.
func (d *Decoder) blockFrames(dst []int16, b []byte) ([]int16, error) {
	r := &d.block
	for more := true; more && r.left() > int(d.sizeBits); {
		size := int(r.Peek(d.sizeBits))
		if size == 0 || size > r.left() {
			break
		}
		end := r.Pos() + size
		d.frame.open(b, r.Pos(), end)
		var err error
		dst, more, err = d.decodeFrame(dst)
		if errors.Is(err, errUnseekable) {
			d.frame.Seek(end - 1)
			more, err = d.frame.Flag(), nil
		}
		if err != nil {
			return dst, err
		}
		r.Seek(end)
	}
	return dst, nil
}

// reservoirFrames decodes the frames left in the reservoir.
func (d *Decoder) reservoirFrames(dst []int16) ([]int16, error) {
	for more := true; more && d.frame.left() > 0; {
		var err error
		if dst, more, err = d.decodeFrame(dst); err != nil {
			return dst, err
		}
	}
	return dst, nil
}
