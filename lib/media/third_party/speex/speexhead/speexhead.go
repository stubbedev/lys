// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's speex_header.c, modes.c and modes_wb.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

// Package speexhead reads what the Speex decoder and the demuxers that time
// its packets share: the header an Ogg stream opens with, what Flash Video has
// in its place, and where the frames of a packet are.
package speexhead

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrInvalid is a header or packet that breaks the format; errors wrap it with
// what was wrong.
var ErrInvalid = errors.New("invalid Speex data")

// Mode is a stream's bandwidth, as the header codes it.
type Mode uint8

// The modes. Wideband adds a layer to a narrowband stream and ultra-wideband
// one to that.
const (
	Narrowband Mode = iota
	Wideband
	UltraWideband
	modes
)

func (m Mode) String() string {
	switch m {
	case Narrowband:
		return "narrowband"
	case Wideband:
		return "wideband"
	case UltraWideband:
		return "ultra-wideband"
	}
	return fmt.Sprintf("mode %d", uint8(m))
}

// FrameSamples is how many samples a channel has in a frame, 20 ms at the
// sample rate the mode is made for.
func (m Mode) FrameSamples() int { return 160 << m }

// Delay is how many samples of a channel the decoder's output is late by,
// beyond the encoder's own delay, which the time stamps of Ogg account for.
func (m Mode) Delay() int { return 40 << m }

// EncoderDelay is how many samples of a channel libspeex's encoder is late
// by, which is how long before zero an Ogg stream begins.
func (m Mode) EncoderDelay() int { return [modes]int{40, 143, 349}[m] }

// Header is what a decoder and a demuxer have to know of a stream.
type Header struct {
	Mode Mode
	// SampleRate is the rate to play the stream at, which need not be the one
	// the mode is made for.
	SampleRate int
	// Channels is one or two. A stereo stream is a mono one that says how
	// loud it is in either channel.
	Channels int
	// PacketFrames is the most frames a packet holds, past which is padding;
	// zero when the stream does not say.
	PacketFrames int
	// ExtraHeaders is how many packets there are between the comments, the
	// second packet of an Ogg stream, and the sound.
	ExtraHeaders int
}

// The sound of Flash Video, which has no header.
const (
	FlashMode       = Wideband
	FlashSampleRate = 16000
	FlashChannels   = 1
)

// Flash is the header of Flash Video's streams.
func Flash() Header {
	return Header{Mode: FlashMode, SampleRate: FlashSampleRate, Channels: FlashChannels}
}

// Magic is what a header opens with.
const Magic = "Speex   "

// HeaderSize is the length of a header.
const HeaderSize = 80

const (
	versionOffset      = 28
	sampleRateOffset   = 36
	modeOffset         = 40
	bitstreamOffset    = 44
	channelsOffset     = 48
	packetFramesOffset = 64
	extraHeadersOffset = 68

	version          = 1
	bitstreamVersion = 4
	maxChannels      = 2
	// maxPacketFrames is over five seconds, and more than a packet has that
	// is not made to be large: a silent frame takes five bits.
	maxPacketFrames = 256
)

// ParseHeader reads the header b opens with. It fails with ErrInvalid for one
// no stream has and with errors.ErrUnsupported for another version of the
// format.
func ParseHeader(b []byte) (Header, error) {
	if len(b) < HeaderSize || string(b[:len(Magic)]) != Magic {
		return Header{}, fmt.Errorf("speex: a header of %d bytes that starts %q: %w", len(b), b[:min(len(b), len(Magic))], ErrInvalid)
	}
	field := func(offset int) int { return int(int32(binary.LittleEndian.Uint32(b[offset:]))) }
	if v := field(versionOffset); v > version {
		return Header{}, fmt.Errorf("speex: version %d of the format: %w", v, errors.ErrUnsupported)
	}
	mode := field(modeOffset)
	if mode < 0 || mode >= int(modes) {
		return Header{}, fmt.Errorf("speex: a header of mode %d: %w", mode, ErrInvalid)
	}
	if v := field(bitstreamOffset); v != bitstreamVersion {
		return Header{}, fmt.Errorf("speex: version %d of the %s bitstream: %w", v, Mode(mode), errors.ErrUnsupported)
	}
	h := Header{
		Mode:         Mode(mode),
		SampleRate:   field(sampleRateOffset),
		Channels:     max(1, min(field(channelsOffset), maxChannels)),
		PacketFrames: max(field(packetFramesOffset), 1),
		ExtraHeaders: field(extraHeadersOffset),
	}
	if h.SampleRate <= 0 || h.PacketFrames > maxPacketFrames || h.ExtraHeaders < 0 {
		return Header{}, fmt.Errorf("speex: a header of %d Hz, %d frames a packet and %d more headers: %w", h.SampleRate, h.PacketFrames, h.ExtraHeaders, ErrInvalid)
	}
	return h, nil
}
