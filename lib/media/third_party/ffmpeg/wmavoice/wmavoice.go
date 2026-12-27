// Windows Media Audio Voice decoder.
// Copyright (c) 2009 Ronald S. Bultje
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

// Package wmavoice decodes Windows Media Audio 9 Voice (WAVE format
// 0x000a) to signed 16-bit PCM of its one channel, as FFmpeg does up to
// the rounding of its transforms.
//
// A packet is one ASF media object: one or more blocks of BlockAlign
// bytes. A block holds superframes of at most 480 samples, the last of
// which goes on in the next block, so that every block's last superframe
// comes out with the next one's, and Flush gives the last of the stream.
//
//	d, err := wmavoice.NewDecoder(format)
//	pcm, err = d.Decode(pcm[:0], packet.Data)
//	pcm = d.Flush(pcm[:0]) // at the end of the stream
package wmavoice

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"

	"github.com/stubbedev/lys/lib/media/internal/msb"
	"github.com/stubbedev/lys/lib/media/third_party/ffmpeg"
)

// ErrInvalid is a format or a packet that breaks the syntax; the errors of
// NewDecoder and Decode wrap it with what was wrong.
var ErrInvalid = errors.New("invalid Windows Media Audio Voice")

const (
	framesPerSuperframe = 3
	frameSize           = 160
	superframeSize      = framesPerSuperframe * frameSize
	maxBlocks           = 8
	maxLSPs             = 16
	// maxHistory is the most samples of excitation the pitch reaches back
	// to, historyMargin what the interpolation around it takes.
	maxHistory    = 416
	historyMargin = 8

	maxBlockAlign = 1 << 22
	maxSampleRate = math.MaxInt32 / (256 * 37)
	// maxPacketSamples bounds what one packet decodes to.
	maxPacketSamples = 1 << 22
	// maxSpillBits is the most bits of a superframe cut by a block's end.
	maxSpillBits = 2048

	// extraSize is the size of the extra data, extraFlags and extraTree
	// where its flags and its frame types by code lie.
	extraSize  = 46
	extraFlags = 18
	extraTree  = 22

	// The flags of the extra data.
	flagPostfilter   = 0x0001
	flagDenoiseShift = 2
	flagDenoiseMask  = 0xf
	flagDenoiseTilt  = 0x0040
	flagDCShift      = 7
	flagDCMask       = 0xf
	flagLSP16        = 0x1000
	flagLSPQuantizer = 0x2000
	flagLSPDefaults  = 0x4000

	// firstPitch is the pitch before the first frame.
	firstPitch = 40
)

// Decoder decodes one stream's packets in order; it belongs to one
// goroutine.
type Decoder struct {
	sampleRate, blockAlign int
	// spillSize is the bits of the count of bits before a block's first
	// whole superframe.
	spillSize uint
	types     typeCodes
	pitch     pitchCoding
	// history is the samples of excitation kept between superframes.
	history int
	lsp     lspCoding
	filter  *postfilter

	r     msb.Reader
	spill spill
	// limit is the length dst must not pass in this Decode.
	limit int

	// prevLSPs are those of the superframe before's last frame.
	prevLSPs [maxLSPs]float64
	// lastPitch and lastPitched are the pitch at the end of the frame
	// before and whether it had one.
	lastPitch   int
	lastPitched bool
	// pitchStep is what a gliding pitch grows by each sample, in 16.16.
	pitchStep   int
	silenceGain float32
	window      pulseWindow
	// frames counts the frames, which picks the noise of silence.
	frames     int
	gainErrors [gainMemory]float32

	// excitation and synth start with what the superframes before left.
	excitation [maxHistory + superframeSize + interpolationMargin]float32
	synth      [maxLSPs + superframeSize]float32
	samples    [superframeSize]float32
}

// spill is the start of a superframe cut by the end of its block.
type spill struct {
	b    [maxSpillBits / 8]byte
	bits int
}

// append adds the next n bits of r, unless it lacks them or they are too
// many.
func (s *spill) append(r *msb.Reader, n int) {
	if n > r.Left() || n > maxSpillBits-s.bits {
		return
	}
	for n > 0 {
		at, used := s.bits>>3, s.bits&7
		k := min(8-used, n)
		if used == 0 {
			s.b[at] = 0
		}
		s.b[at] |= byte(r.Read(uint(k)) << (8 - used - k))
		s.bits += k
		n -= k
	}
}

// NewDecoder reads the stream's format, whose Extra states the frame types
// and the postfilter. The sound has one channel whatever the format says.
func NewDecoder(format ffmpeg.Sound) (*Decoder, error) {
	d, err := newDecoder(format)
	if err != nil {
		return nil, fmt.Errorf("wmavoice: %w", err)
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
	case len(format.Extra) != extraSize:
		return nil, invalid("%d bytes of extra data", len(format.Extra))
	case format.BlockAlign <= 0 || format.BlockAlign > maxBlockAlign:
		return nil, invalid("blocks of %d bytes", format.BlockAlign)
	case format.SampleRate <= 0 || format.SampleRate >= maxSampleRate:
		return nil, invalid("a sample rate of %d", format.SampleRate)
	}
	flags := binary.LittleEndian.Uint32(format.Extra[extraFlags:])
	types, err := readTypeCodes(format.Extra[extraTree:])
	if err != nil {
		return nil, err
	}
	pitch, err := newPitchCoding(format.SampleRate)
	if err != nil {
		return nil, err
	}
	d := &Decoder{
		sampleRate: format.SampleRate,
		blockAlign: format.BlockAlign,
		spillSize:  3 + ceilLog2(format.BlockAlign),
		types:      types,
		pitch:      pitch,
		history:    pitch.max + historyMargin,
		lsp:        newLSPCoding(flags),
	}
	if flags&flagPostfilter != 0 {
		strength := int(flags >> flagDenoiseShift & flagDenoiseMask)
		if strength >= len(denoisePowers) {
			return nil, invalid("a denoising strength of %d", strength)
		}
		d.filter = newPostfilter(d.lsp.count, pitch, strength, flags&flagDenoiseTilt != 0, int(flags>>flagDCShift&flagDCMask))
	}
	d.Reset()
	return d, nil
}

// ceilLog2 is the bits that number n values.
func ceilLog2(n int) uint { return uint(bits.Len(uint(n - 1))) }

// SampleRate is the stream's rate in samples per second.
func (d *Decoder) SampleRate() int { return d.sampleRate }

// Channels is the stream's channel count, always one.
func (d *Decoder) Channels() int { return 1 }

// Reset forgets what came before, for a seek, as if d were new: the
// superframe the next packet would end is left out, and the sound after it
// takes some frames to converge on that of the whole stream.
func (d *Decoder) Reset() {
	d.clear()
	d.lastPitch, d.lastPitched, d.pitchStep = firstPitch, false, 0
	d.silenceGain, d.frames = 0, 0
	d.window = pulseWindow{}
}

// clear forgets the signal so far.
func (d *Decoder) clear() {
	d.spill.bits = 0
	d.prevLSPs = d.lsp.even()
	d.gainErrors = [gainMemory]float32{}
	clear(d.excitation[:])
	clear(d.synth[:])
	if d.filter != nil {
		d.filter.clear()
	}
}

// Decode decodes one packet and appends the samples of the superframes
// that end in it to dst. Where a superframe breaks the syntax those after
// it in the packet are lost, but for one cut by a block's start, which
// alone is; the samples of the others are appended with the error, and
// decoding goes on with the next packet.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	if len(packet)%d.blockAlign != 0 {
		return dst, fmt.Errorf("wmavoice: %w", invalid("a packet of %d bytes, not of blocks of %d", len(packet), d.blockAlign))
	}
	d.limit = len(dst) + maxPacketSamples
	var cut error
	for at := 0; at < len(packet); at += d.blockAlign {
		var spilled, err error
		dst, spilled, err = d.decodeBlock(dst, packet[at:][:d.blockAlign])
		if cut == nil {
			cut = spilled
		}
		if err != nil {
			return dst, fmt.Errorf("wmavoice: block at %d of a packet of %d bytes: %w", at, len(packet), err)
		}
	}
	if cut != nil {
		return dst, fmt.Errorf("wmavoice: a superframe cut by a block of a packet of %d bytes: %w", len(packet), cut)
	}
	return dst, nil
}

// Flush appends the superframe still held at the end of the stream and
// resets the decoder.
func (d *Decoder) Flush(dst []int16) []int16 {
	d.limit = len(dst) + maxPacketSamples
	if d.spill.bits > 0 {
		dst, _ = d.spilled(dst)
	}
	d.Reset()
	return dst
}

// spilled decodes the superframe that spill holds.
func (d *Decoder) spilled(dst []int16) ([]int16, error) {
	var r msb.Reader
	r.Reset(d.spill.b[:])
	end := d.spill.bits
	d.spill.bits = 0
	return d.decodeSuperframe(dst, &r, end)
}

// decodeBlock decodes the superframe that ends in block b, whose error is
// cut, and those that lie in it, whose error is err, and keeps the start of
// the last one for the next block.
func (d *Decoder) decodeBlock(dst []int16, b []byte) (_ []int16, cut, err error) {
	r := &d.r
	r.Reset(b)
	const sequence = 4
	r.Skip(sequence)
	d.lsp.residual = r.Flag()
	count, err := d.readCount(r)
	if err != nil {
		return dst, nil, err
	}
	spill := r.Int(d.spillSize)
	start := r.Pos() + spill
	if start > 8*len(b) {
		return dst, nil, invalid("%d bits of the superframe before in a block of %d bytes", spill, len(b))
	}
	if d.spill.bits > 0 {
		d.spill.append(r, spill)
		dst, cut = d.spilled(dst)
	}
	r.Seek(start)
	d.spill.bits = 0
	if count == 0 {
		return dst, cut, nil
	}
	for range count - 1 {
		if dst, err = d.decodeSuperframe(dst, r, 8*len(b)); err != nil {
			return dst, cut, err
		}
	}
	d.spill.append(r, r.Left())
	return dst, cut, nil
}

// readCount reads how many superframes start in a block: six bits, and six
// more after each time they are all ones.
func (d *Decoder) readCount(r *msb.Reader) (int, error) {
	const size, more = 6, 0x3f
	for count := 0; ; {
		if r.Left() < size+int(d.spillSize) {
			return 0, invalid("a block of %d bytes too short for its header", d.blockAlign)
		}
		n := r.Int(size)
		count += n
		if n != more {
			return count, nil
		}
	}
}
