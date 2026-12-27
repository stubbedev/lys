// WMA compatible codec
// Copyright (c) 2002-2007 The FFmpeg Project
//
// WMA compatible decoder
// Copyright (c) 2002 The FFmpeg Project
//
// Wmapro compatible decoder
// Copyright (c) 2007 Baptiste Coudurier, Benjamin Larsson, Ulion
// Copyright (c) 2008 - 2011 Sascha Sommer, Benjamin Larsson
//
// Translated to Go from FFmpeg 9.1's wma.h, wmadec.c and wmaprodec.c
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

// Package wma decodes Windows Media Audio 1 and 2 and Windows Media Audio
// Professional to interleaved signed 16-bit PCM in pure Go.
package wma

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// ErrInvalid is a malformed format or packet, wrapped with what was being
// decoded.
var ErrInvalid = errors.New("invalid Windows Media Audio data")

// maxPacketSamples is the most samples of a channel a packet may hold, over 20
// seconds at any rate. Silence takes so few bits that a small packet could hold
// gigabytes of it.
const maxPacketSamples = 1 << 21

func tooLong() error { return fmt.Errorf("over %d samples: %w", maxPacketSamples, ErrInvalid) }

// Version is which of the formats a stream is in.
type Version uint8

// The versions, WAVE formats 0x160, 0x161 and 0x162.
const (
	V1 Version = iota + 1
	V2
	Pro
)

func (v Version) String() string {
	switch v {
	case V1:
		return "Windows Media Audio 1"
	case V2:
		return "Windows Media Audio 2"
	case Pro:
		return "Windows Media Audio Pro"
	}
	return fmt.Sprintf("Windows Media Audio version %d", uint8(v))
}

// codec decodes the blocks of a packet, each as long as the format's
// BlockAlign.
type codec interface {
	decode(dst []int16, block []byte) ([]int16, error)
	flush(dst []int16) []int16
	reset()
}

// layout is what the samples of a stream are.
type layout struct {
	sampleRate, channels int
	speakers             uint32
}

// Decoder decodes one stream. It belongs to one goroutine.
//
// The frames of a stream overlap and, in most streams, continue from one
// packet in the next, so the output of a packet is not the sound the packet
// holds: it starts with the frame the packet completes, which is the one the
// time a container states for the packet belongs to. What the decoder cannot
// tell or decode of that frame it gives as silence.
type Decoder struct {
	layout
	codec      codec
	version    Version
	blockAlign int
}

// NewDecoder makes the decoder of a stream of the version in the format its
// container states. It fails with ErrInvalid for a format no stream has and
// with errors.ErrUnsupported for one outside what the decoder knows.
func NewDecoder(version Version, format ffmpeg.Sound) (*Decoder, error) {
	c, l, err := newCodec(version, format)
	if err != nil {
		return nil, fmt.Errorf("wma: %s of %d Hz, %d channels: %w", version, format.SampleRate, format.Channels, err)
	}
	return &Decoder{layout: l, codec: c, version: version, blockAlign: format.BlockAlign}, nil
}

func newCodec(version Version, format ffmpeg.Sound) (codec, layout, error) {
	if format.SampleRate <= 0 || format.Channels <= 0 || format.BlockAlign <= 0 {
		return nil, layout{}, fmt.Errorf("blocks of %d bytes: %w", format.BlockAlign, ErrInvalid)
	}
	switch version {
	case V1, V2:
		s, err := newStandard(version, format)
		return s, layout{sampleRate: format.SampleRate, channels: format.Channels}, err
	case Pro:
		p, err := newPro(format)
		if err != nil {
			return nil, layout{}, err
		}
		return p, layout{sampleRate: format.SampleRate, channels: len(p.channels), speakers: p.speakers}, nil
	}
	return nil, layout{}, errors.ErrUnsupported
}

// Channels is how many samples a frame of the output has.
func (d *Decoder) Channels() int { return d.channels }

// SampleRate is how many frames of the output a second lasts.
func (d *Decoder) SampleRate() int { return d.sampleRate }

// Speakers is the WAVE channel mask of the output's channels, which come in
// the order of its bits; zero when the stream states none, as versions 1 and 2
// never do.
func (d *Decoder) Speakers() uint32 { return d.speakers }

// Decode appends the samples of a packet, one media object of an ASF file or
// any other run of whole blocks, to dst.
//
// A damaged packet gives an error wrapping ErrInvalid, or errors.ErrUnsupported
// for a tool the decoder does not know, along with the samples of its sound
// blocks. The decoder goes on with the next packet. What of a frame continues
// from the damaged one is silent, and the first frame after it fades in.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	var failed error
	limit := len(dst) + maxPacketSamples*d.channels
	for block := range len(packet) / d.blockAlign {
		var err error
		start := block * d.blockAlign
		dst, err = d.codec.decode(dst, packet[start:start+d.blockAlign])
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("wma: %s block %d: %w", d.version, block, err))
		}
		if len(dst) > limit {
			d.codec.reset()
			return dst, errors.Join(failed, fmt.Errorf("wma: %s packet of %d bytes: %w", d.version, len(packet), tooLong()))
		}
	}
	if rest := len(packet) % d.blockAlign; rest != 0 {
		failed = errors.Join(failed, fmt.Errorf("wma: %s packet of %d bytes ends in the middle of a block of %d: %w", d.version, len(packet), d.blockAlign, ErrInvalid))
	}
	return dst, failed
}

// Flush appends what is left of the sound after the last packet, a frame that
// fades out in versions 1 and 2 and nothing in Pro. A packet decoded after it
// starts as after Reset.
func (d *Decoder) Flush(dst []int16) []int16 {
	dst = d.codec.flush(dst)
	d.codec.reset()
	return dst
}

// Reset forgets the packets decoded, for a seek. The next packet can be any of
// the stream: the frame that continues in it is silent and the one after it
// fades in, so the sound is whole from its third frame. When the frames of a
// Pro stream do not state their length the packet gives one silent frame for
// all those that end in it, and is shorter than it otherwise is.
func (d *Decoder) Reset() { d.codec.reset() }

// openingBytes is how much of a block tells it from the others.
const openingBytes = 32

// opening is the start of the block a stream opens with. A block in the middle
// of a stream can have the same header, but not the frames before the sound.
type opening struct {
	head  [openingBytes]byte
	known bool
}

// is reports whether a block that comes after a reset opens the stream, which
// it can when it is the first of sixteen and continues no frame. The first such
// block does.
func (o *opening) is(block []byte, number, continued int) bool {
	if number != 0 || continued != 0 {
		return false
	}
	var head [openingBytes]byte
	copy(head[:], block)
	if !o.known {
		o.head, o.known = head, true
	}
	return head == o.head
}

// appendPCM appends the samples from up to to of the planes, one a channel,
// interleaved.
func appendPCM(dst []int16, planes [][]float32, from, to int) []int16 {
	dst, out := extend(dst, len(planes)*(to-from))
	for c, plane := range planes {
		at := c
		for _, v := range plane[from:to] {
			out[at] = pcm.Int16(v)
			at += len(planes)
		}
	}
	return dst
}

// appendSilence appends n silent samples.
func appendSilence(dst []int16, n int) []int16 {
	dst, out := extend(dst, n)
	clear(out)
	return dst
}

// extend makes dst longer by n samples, which it also returns.
func extend(dst []int16, n int) (whole, added []int16) {
	start := len(dst)
	dst = slices.Grow(dst, n)[:start+n]
	return dst, dst[start:]
}
