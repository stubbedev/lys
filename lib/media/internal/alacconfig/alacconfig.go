// Package alacconfig reads what the ALAC decoder and the demuxers
// carrying ALAC share: the ALACSpecificConfig, the magic cookie of an
// Apple Lossless stream, bare as an MP4 alac box holds it or after the
// frma and alac atoms that a CAF file's kuki chunk and a QuickTime wave
// box may put before it, which Apple's reference decoder skips.
package alacconfig

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

// ErrInvalid is a magic cookie that breaks the format or asks for what
// no ALAC stream holds; errors wrap it with what was wrong.
var ErrInvalid = errors.New("invalid ALAC config")

const (
	// Size is the ALACSpecificConfig's length.
	Size = 24
	// MaxChannels is the most channels a stream carries.
	MaxChannels = 8
	// MaxFrameLength bounds the samples of a channel a packet holds:
	// encoders write 4096, and the bound leaves room for the longest
	// run of zeros the coding holds with samples on both sides of it.
	MaxFrameLength = 1 << 17
	// atomHeaderSize is the frma atom whole, or the header of the alac
	// atom: its size, type and version.
	atomHeaderSize = 12
)

// bitDepths are the sample depths a stream codes.
var bitDepths = []int{16, 20, 24, 32}

// Config is a stream's ALACSpecificConfig.
type Config struct {
	// FrameLength is the samples of a channel a whole packet holds;
	// a packet may say it holds fewer.
	FrameLength int
	BitDepth    int
	// HistoryMult, InitialHistory and RiceLimit tune the adaptive
	// Golomb coding of the residuals (pb, mb and kb).
	HistoryMult, InitialHistory, RiceLimit uint32
	Channels                               int
	SampleRate                             int
}

// Parse reads a magic cookie: the 24-byte ALACSpecificConfig, after a
// frma atom and an alac atom's header where they lead it. Bytes past it
// (a channel layout) are ignored.
func Parse(cookie []byte) (Config, error) {
	b := skipAtom(cookie, "frma")
	b = skipAtom(b, "alac")
	if len(b) < Size {
		return Config{}, fmt.Errorf("a magic cookie of %d bytes, %d past its atoms, want %d: %w", len(cookie), len(b), Size, ErrInvalid)
	}
	if v := b[4]; v != 0 {
		return Config{}, fmt.Errorf("compatible version %d: %w", v, ErrInvalid)
	}
	c := Config{
		FrameLength:    int(binary.BigEndian.Uint32(b)),
		BitDepth:       int(b[5]),
		HistoryMult:    uint32(b[6]),
		InitialHistory: uint32(b[7]),
		RiceLimit:      uint32(b[8]),
		Channels:       int(b[9]),
		SampleRate:     int(binary.BigEndian.Uint32(b[20:])),
	}
	switch {
	case c.FrameLength < 1 || c.FrameLength > MaxFrameLength:
		return Config{}, fmt.Errorf("frames of %d samples, past 1 to %d: %w", c.FrameLength, MaxFrameLength, ErrInvalid)
	case !slices.Contains(bitDepths, c.BitDepth):
		return Config{}, fmt.Errorf("%d bits a sample: %w", c.BitDepth, ErrInvalid)
	case c.Channels < 1 || c.Channels > MaxChannels:
		return Config{}, fmt.Errorf("%d channels: %w", c.Channels, ErrInvalid)
	case c.RiceLimit == 0:
		return Config{}, fmt.Errorf("a Rice limit of 0: %w", ErrInvalid)
	case c.SampleRate == 0:
		return Config{}, fmt.Errorf("a sample rate of 0: %w", ErrInvalid)
	}
	return c, nil
}

// skipAtom is b past the atom of typ that leads it, b where none does.
func skipAtom(b []byte, typ string) []byte {
	if len(b) < atomHeaderSize || string(b[4:8]) != typ {
		return b
	}
	return b[atomHeaderSize:]
}
