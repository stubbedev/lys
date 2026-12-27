// Copyright (C) 2002-2006 Jean-Marc Valin
//
// Translated to Go from libspeex 1.2.1's nb_celp.c, sb_celp.c and speex_callbacks.c
// and changed for lys in 2026. The licence is in LICENSE.
//
// SPDX-License-Identifier: BSD-3-Clause

package speexhead

import (
	"errors"
	"fmt"
	"io"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// submodeBits is how many bits a frame's layer of each submode takes, its
// submode included; zero where there is no such submode. The first submode of
// either is silence.
type submodeBits [16]int

var (
	narrowBits = submodeBits{5, 43, 119, 160, 220, 300, 364, 492, 79}
	highBits   = submodeBits{4, 36, 112, 192, 352}
	// ultraBits is highBits for the layer of ultra-wideband, which has the
	// first two submodes only.
	ultraBits = submodeBits{4, 36}
)

const (
	narrowSubmodeBits = 4
	highSubmodeBits   = 3
	// layerSubmodeBits is a high layer's submode and the flag before it.
	layerSubmodeBits = 1 + highSubmodeBits
	// leastFrameBits is the shortest frame; less is the padding of a packet.
	leastFrameBits = 1 + narrowSubmodeBits

	// Submodes that are not of a frame: messages of the user's and of the
	// codec's own, and the end of the packet.
	userMessage  = 13
	codecMessage = 14
	terminator   = 15

	// stereoMessage is the codec's message of how loud the channels are.
	stereoMessage = 9
)

// messageBits is the length of each of the codec's messages.
var messageBits = [16]uint{1, 1, 4, 4, 4, 4, 4, 4, 8, 8, 16, 16, 32, 32, 64, 64}

// Layer is the part of a frame that codes one of its bands.
type Layer struct {
	// Submode is how the band is coded; zero is silence, which has no
	// parameters.
	Submode int
	// At is the bit of the packet the layer's parameters start at.
	At int
}

// Frame is where a frame of a packet is.
type Frame struct {
	// Layers are the bands of each Mode up to the stream's. One the packet
	// leaves out is silent.
	Layers [modes]Layer
	// Stereo is the message before the frame that says how loud it is in
	// either channel, when HasStereo.
	Stereo    uint8
	HasStereo bool
}

// Frames goes through the frames of a packet.
type Frames struct {
	bits   msb.Reader
	mode   Mode
	number int
	// most is the header's PacketFrames.
	most int
}

// Frames goes through the frames of a packet of the stream.
func (h Header) Frames(packet []byte) Frames {
	f := Frames{mode: h.Mode, most: h.PacketFrames}
	f.bits.Reset(packet)
	return f
}

// PacketSamples is how many samples of a channel a packet decodes to.
func (h Header) PacketSamples(packet []byte) int {
	frames := h.Frames(packet)
	for {
		if _, err := frames.Next(); err != nil {
			return frames.number * h.Mode.FrameSamples()
		}
	}
}

// Next is the next frame, io.EOF after the last one and an error that wraps
// ErrInvalid for one that is damaged or cut short.
func (f *Frames) Next() (Frame, error) {
	frame, err := f.next()
	if err == nil {
		f.number++
		return frame, nil
	}
	if !errors.Is(err, io.EOF) {
		err = fmt.Errorf("frame %d: %w", f.number, err)
	}
	return Frame{}, err
}

func (f *Frames) next() (Frame, error) {
	var frame Frame
	if f.most != 0 && f.number == f.most {
		return frame, io.EOF
	}
	submode, err := f.findNarrow(&frame)
	if err != nil {
		return frame, err
	}
	if f.number == maxPacketFrames {
		return frame, fmt.Errorf("a packet of over %d frames: %w", maxPacketFrames, ErrInvalid)
	}
	if frame.Layers[Narrowband], err = f.layer(Narrowband, submode, narrowBits[submode]-leastFrameBits); err != nil {
		return frame, err
	}
	for band := Wideband; band <= f.mode; band++ {
		if f.bits.Left() == 0 || f.bits.Peek(1) == 0 {
			break
		}
		f.bits.Skip(1)
		submode := f.bits.Int(highSubmodeBits)
		bits := &highBits
		if band == UltraWideband {
			bits = &ultraBits
		}
		if frame.Layers[band], err = f.layer(band, submode, bits[submode]-layerSubmodeBits); err != nil {
			return frame, err
		}
	}
	return frame, nil
}

// layer goes past the parameters of a layer, which take the bits given,
// negative when its submode does not exist.
func (f *Frames) layer(band Mode, submode, bits int) (Layer, error) {
	if bits < 0 {
		return Layer{}, fmt.Errorf("the %s layer has submode %d: %w", band, submode, ErrInvalid)
	}
	l := Layer{Submode: submode, At: f.bits.Pos()}
	if f.bits.Left() < bits {
		return Layer{}, fmt.Errorf("the %s layer of submode %d has %d bits of %d: %w", band, submode, max(f.bits.Left(), 0), bits, ErrInvalid)
	}
	f.bits.Skip(uint(bits))
	return l, nil
}

// findNarrow goes to the parameters of the next narrowband layer, whose
// submode it returns, past the messages before it and the layers of a wider
// band than the stream says it has.
func (f *Frames) findNarrow(frame *Frame) (submode int, err error) {
	wider := 0
	for f.bits.Left() >= leastFrameBits {
		if f.bits.Flag() {
			if wider++; wider >= int(modes) {
				return 0, fmt.Errorf("%d layers past the narrowband one: %w", wider, ErrInvalid)
			}
			submode := f.bits.Int(highSubmodeBits)
			if _, err := f.layer(Narrowband+Mode(wider), submode, highBits[submode]-layerSubmodeBits); err != nil {
				return 0, err
			}
			continue
		}
		switch submode := f.bits.Int(narrowSubmodeBits); submode {
		case terminator:
			return 0, io.EOF
		case codecMessage:
			f.codecMessage(frame)
		case userMessage:
			const sizeBits, headBits = 4, 5
			f.bits.Skip(headBits + 8*uint(f.bits.Int(sizeBits)))
		default:
			return submode, nil
		}
		wider = 0
	}
	return 0, io.EOF
}

func (f *Frames) codecMessage(frame *Frame) {
	id := f.bits.Int(4)
	if id != stereoMessage {
		f.bits.Skip(messageBits[id])
		return
	}
	frame.Stereo, frame.HasStereo = uint8(f.bits.Int(messageBits[id])), true
}
