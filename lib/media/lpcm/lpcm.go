// Package lpcm decodes uncompressed audio samples to interleaved signed
// 16-bit PCM, in pure Go: linear PCM of 8, 16, 24 and 32-bit integers or
// 32 and 64-bit floats in either byte order, and the G.711 μ-law and
// A-law codings, as WAV, AIFF and CAF files store them. Samples deeper
// than 16 bits keep their 16 most significant (the truncation FFmpeg's
// conversion to 16 bits makes), floats are scaled from full scale 1 and
// rounded, and the G.711 codings expand as the standard's reference
// tables do.
//
//	d, err := lpcm.NewDecoder(lpcm.S24LE, 2)
//	pcm, err = d.Decode(pcm[:0], packet.Data)
package lpcm

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/media/internal/pcm"
)

// Format is how one sample is coded.
type Format uint8

// The sample codings. U8 is offset binary, the other integers two's
// complement.
const (
	U8 Format = iota + 1
	S8
	S16LE
	S16BE
	S24LE
	S24BE
	S32LE
	S32BE
	F32LE
	F32BE
	F64LE
	F64BE
	ULaw
	ALaw
)

var formats = [...]struct {
	name string
	size int
}{
	U8:    {"u8", 1},
	S8:    {"s8", 1},
	S16LE: {"s16le", 2},
	S16BE: {"s16be", 2},
	S24LE: {"s24le", 3},
	S24BE: {"s24be", 3},
	S32LE: {"s32le", 4},
	S32BE: {"s32be", 4},
	F32LE: {"f32le", 4},
	F32BE: {"f32be", 4},
	F64LE: {"f64le", 8},
	F64BE: {"f64be", 8},
	ULaw:  {"mulaw", 1},
	ALaw:  {"alaw", 1},
}

// Valid reports f one of the codings.
func (f Format) Valid() bool { return f >= U8 && int(f) < len(formats) }

func (f Format) String() string {
	if f.Valid() {
		return formats[f].name
	}
	return fmt.Sprintf("Format(%d)", uint8(f))
}

// Size is the bytes one sample takes.
func (f Format) Size() int {
	if f.Valid() {
		return formats[f].size
	}
	return 0
}

// ErrPartialFrame is a packet that does not hold whole frames.
var ErrPartialFrame = errors.New("lpcm: a packet of partial frames")

// Decoder decodes one stream's packets of whole frames. Packets are
// independent of each other; a Decoder belongs to one goroutine.
type Decoder struct {
	format   Format
	channels int
}

// NewDecoder decodes samples coded in format, channels of them a frame.
func NewDecoder(format Format, channels int) (*Decoder, error) {
	if !format.Valid() {
		return nil, fmt.Errorf("lpcm: sample coding %v", format)
	}
	if channels < 1 {
		return nil, fmt.Errorf("lpcm: %d channels", channels)
	}
	return &Decoder{format: format, channels: channels}, nil
}

// Channels is the samples in a frame.
func (d *Decoder) Channels() int { return d.channels }

// Decode appends the samples of packet, interleaved as it holds them,
// to dst.
func (d *Decoder) Decode(dst []int16, packet []byte) ([]int16, error) {
	size := d.format.Size()
	if frame := size * d.channels; len(packet)%frame != 0 {
		return dst, fmt.Errorf("%w: %d bytes in frames of %d", ErrPartialFrame, len(packet), frame)
	}
	for b := packet; len(b) > 0; b = b[size:] {
		dst = append(dst, d.sample(b))
	}
	return dst, nil
}

// Reset does nothing: no state carries from one packet to the next.
func (d *Decoder) Reset() {}

func (d *Decoder) sample(b []byte) int16 {
	switch d.format {
	case U8:
		return (int16(b[0]) - 0x80) << 8
	case S8:
		return int16(b[0]) << 8
	case S16LE, S24LE, S32LE:
		s := d.format.Size()
		return int16(b[s-1])<<8 | int16(b[s-2])
	case S16BE, S24BE, S32BE:
		return int16(b[0])<<8 | int16(b[1])
	case F32LE:
		return pcm.FullScale(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	case F32BE:
		return pcm.FullScale(math.Float32frombits(binary.BigEndian.Uint32(b)))
	case F64LE:
		return fullScale64(math.Float64frombits(binary.LittleEndian.Uint64(b)))
	case F64BE:
		return fullScale64(math.Float64frombits(binary.BigEndian.Uint64(b)))
	case ULaw:
		return expandULaw(b[0])
	case ALaw:
		return expandALaw(b[0])
	}
	panic(fmt.Sprintf("lpcm: a decoder of %v", d.format))
}

// fullScale64 is pcm.FullScale of a 64-bit float, saturated before it
// narrows so a value past float32's range clips instead of overflowing.
func fullScale64(v float64) int16 {
	return pcm.Int16(float32(max(min(v*32768, 32768), -32769)))
}

func expandULaw(u byte) int16 {
	u = ^u
	t := (int16(u&0x0f)<<3 + 0x84) << ((u & 0x70) >> 4)
	if u&0x80 != 0 {
		return 0x84 - t
	}
	return t - 0x84
}

func expandALaw(a byte) int16 {
	a ^= 0x55
	t := int16(a&0x0f)<<4 + 8
	if seg := (a & 0x70) >> 4; seg > 0 {
		t = (t + 0x100) << (seg - 1)
	}
	if a&0x80 != 0 {
		return t
	}
	return -t
}
