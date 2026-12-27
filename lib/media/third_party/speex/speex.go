// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's speex.c, nb_celp.c and sb_celp.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

// Package speex decodes Speex, narrowband, wideband and ultra-wideband, to
// interleaved signed 16-bit PCM in pure Go. What a demuxer needs to know of a
// stream is in its package speexhead.
package speex

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/internal/pcm"
	"github.com/stubbedev/lys/lib/media/third_party/speex/speexhead"
)

// maxFrameSamples is speexhead.UltraWideband.FrameSamples().
const maxFrameSamples = 640

// Decoder decodes one stream. It belongs to one goroutine.
type Decoder struct {
	header speexhead.Header
	bits   msb.Reader
	narrow narrowband
	high   [speexhead.UltraWideband]highband
	stereo stereo
	out    [maxFrameSamples]float32
}

// NewDecoder makes the decoder of a stream from the header it opens with in
// Ogg, which other containers keep as the codec's private data. It fails as
// speexhead.ParseHeader does.
func NewDecoder(header []byte) (*Decoder, error) {
	h, err := speexhead.ParseHeader(header)
	if err != nil {
		return nil, err
	}
	return newDecoder(h), nil
}

// NewFlashDecoder makes the decoder of a stream of Flash Video.
func NewFlashDecoder() *Decoder { return newDecoder(speexhead.Flash()) }

func newDecoder(h speexhead.Header) *Decoder {
	d := &Decoder{header: h}
	d.Reset()
	return d
}

// Channels is how many samples a frame of the output has.
func (d *Decoder) Channels() int { return d.header.Channels }

// SampleRate is how many frames of the output a second lasts.
func (d *Decoder) SampleRate() int { return d.header.SampleRate }

// Delay is how many samples of a channel the output is late by, beyond what
// the time stamps of the container account for.
func (d *Decoder) Delay() int { return d.header.Mode.Delay() }

// Decode appends the samples of the frames of a packet to dst.
//
// For a packet that is damaged or cut short it gives those of the frames
// before the damage and an error that wraps speexhead.ErrInvalid. The decoder
// goes on with the next packet.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	d.bits.Reset(packet)
	frames := d.header.Frames(packet)
	for {
		frame, err := frames.Next()
		if errors.Is(err, io.EOF) {
			return dst, nil
		}
		if err == nil {
			dst, err = d.appendFrame(dst, &frame)
		}
		if err != nil {
			return dst, fmt.Errorf("speex: a %s packet of %d bytes: %w", d.header.Mode, len(packet), err)
		}
	}
}

func (d *Decoder) appendFrame(dst []int16, frame *speexhead.Frame) ([]int16, error) {
	if frame.HasStereo {
		d.stereo.set(frame.Stereo)
	}
	out := d.out[:d.header.Mode.FrameSamples()]
	d.narrow.decode(out[:speexhead.Narrowband.FrameSamples()], d.layer(frame, speexhead.Narrowband), d.header.Mode != speexhead.Narrowband)
	low := &d.narrow.band
	for mode := speexhead.Wideband; mode <= d.header.Mode; mode++ {
		h := &d.high[mode-1]
		h.decode(out[:mode.FrameSamples()], low, d.layer(frame, mode), d.narrow.comfortNoise)
		low = &h.band
	}
	if last := float64(out[len(out)-1]); math.IsNaN(last) || math.IsInf(last, 0) {
		d.Reset()
		return dst, fmt.Errorf("its sound grows without bounds: %w", speexhead.ErrInvalid)
	}
	start := len(dst)
	dst = slices.Grow(dst, len(out)*d.header.Channels)[:start+len(out)*d.header.Channels]
	if d.header.Channels == 1 {
		for i, v := range out {
			dst[start+i] = pcm.Int16(v)
		}
		return dst, nil
	}
	d.stereo.spread(dst[start:], out)
	return dst, nil
}

// layer goes to the parameters of a layer of the frame.
func (d *Decoder) layer(frame *speexhead.Frame, mode speexhead.Mode) layer {
	l := frame.Layers[mode]
	d.bits.Seek(l.At)
	return layer{submode: l.Submode, bits: &d.bits}
}

// Reset forgets the packets decoded, for a seek.
func (d *Decoder) Reset() {
	d.narrow.reset()
	d.high[speexhead.Wideband-1].reset(0.9)
	d.high[speexhead.UltraWideband-1].reset(0.7)
	d.stereo = newStereo()
}

// layer is the part of a frame that codes a band: how, and the reader at its
// parameters.
type layer struct {
	submode int
	bits    *msb.Reader
}

// subframes is how many parts of a frame have an excitation of their own.
const subframes = 4

// maxLowSamples is how many samples the widest band another is built on has.
const maxLowSamples = maxFrameSamples / 2

// band is what the band above needs to know of one.
type band struct {
	// edgeGain is one over the gain of each subframe's prediction filter at the
	// band's upper edge, and excitationRMS the loudness of what goes into it.
	edgeGain, excitationRMS [subframes]float32
	// innovation is the part of the excitation the frame codes, without that
	// repeated from the past.
	innovation [maxLowSamples]float32
}
