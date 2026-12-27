// Package vp6head reads what the VP6 decoder and the demuxers that hand
// it packets share: the flavours a container stores VP6 in, and the
// uncoded bytes a frame opens with (section 9 of On2's VP6 Bitstream &
// Decoder Specification).
package vp6head

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrInvalid is a frame head that breaks the format; errors wrap it with
// what was wrong.
var ErrInvalid = errors.New("malformed VP6 frame head")

// Flavour is how a container stores VP6.
type Flavour uint8

const (
	// BottomUp is the VP60, VP61 and VP62 of AVI, coded from the
	// picture's last row up.
	BottomUp Flavour = iota
	// Flash is Flash's VP6F, coded from the first row down.
	Flash
	// FlashAlpha is Flash's VP6A: the size of a Flash frame in three
	// bytes, that frame, and one of its alpha plane.
	FlashAlpha
)

// fourCCs are the codes containers name VP6 by, a flavour's own first.
var fourCCs = [...]struct {
	code    string
	flavour Flavour
}{
	{"VP62", BottomUp},
	{"VP61", BottomUp},
	{"VP60", BottomUp},
	{"VP6F", Flash},
	{"FLV4", Flash},
	{"VP6A", FlashAlpha},
}

// FourCC is the code that names the flavour, VP62 for each version of
// BottomUp.
func (f Flavour) FourCC() string {
	for _, c := range fourCCs {
		if c.flavour == f {
			return c.code
		}
	}
	return ""
}

// FlavourOf is the flavour an upper-case FourCC names, false when it is
// not one of VP6.
func FlavourOf(fourcc string) (Flavour, bool) {
	for _, c := range fourCCs {
		if c.code == fourcc {
			return c.flavour, true
		}
	}
	return 0, false
}

// alphaSize is the bytes of a FlashAlpha packet that size its colour.
const alphaSize = 3

// Version is the format's revision a keyframe names.
type Version uint8

// The versions, by their code in the bitstream.
const (
	VP60 Version = 6 + iota
	VP61
	VP62
)

// Profile is the set of coding tools a keyframe names.
type Profile uint8

// The profiles, by their code in the bitstream.
const (
	Simple   Profile = 0
	Advanced Profile = 3
)

// Key is what only a keyframe's head says, for the frames up to the next
// one too.
type Key struct {
	Version Version
	Profile Profile
	// Width and Height are the coded size, whole macroblocks.
	Width, Height int
}

// macroblock is the side of the luma a macroblock covers, what the head
// counts sizes in.
const macroblock = 16

// MaxSide is the longest side a head can code.
const MaxSide = 0xff * macroblock

const (
	interBit   = 0x80
	streamsBit = 1

	offsetSize = 2
	// sidesSize is the coded and the scaled size of a keyframe.
	sidesSize = 4
)

// Head is the uncoded bytes of a frame.
type Head struct {
	Keyframe  bool
	Quantizer uint8
	// Key is a keyframe's own, or that of the keyframe before.
	Key Key
	// First is the first partition, and Second the one the coefficients
	// have to themselves, nil when they are in the first.
	First, Second []byte
}

// colour splits a packet before the frame that decodes to colour, and
// is that frame's size too, which a cut packet falls short of.
func (f Flavour) colour(packet []byte) (from []byte, size int, err error) {
	if f != FlashAlpha || len(packet) == 0 {
		return packet, len(packet), nil
	}
	if len(packet) < alphaSize {
		return nil, 0, fmt.Errorf("%d bytes for the %d that size the colour: %w", len(packet), alphaSize, ErrInvalid)
	}
	return packet[alphaSize:], int(packet[0])<<16 | int(packet[1])<<8 | int(packet[2]), nil
}

// Frame is the frame of a packet that decodes to colour: all of it but
// in FlashAlpha.
func (f Flavour) Frame(packet []byte) ([]byte, error) {
	from, size, err := f.colour(packet)
	if err != nil {
		return nil, err
	}
	if size > len(from) {
		return nil, fmt.Errorf("%d bytes of colour in the %d after their size: %w", size, len(from), ErrInvalid)
	}
	return from[:size], nil
}

// frameStart is what start, the first bytes of a packet, has of its
// Frame.
func (f Flavour) frameStart(start []byte) ([]byte, error) {
	from, size, err := f.colour(start)
	if err != nil {
		return nil, err
	}
	return from[:min(size, len(from))], nil
}

// IsKeyframeStart reports whether the packet that opens with start, which
// may be cut short, decodes without the ones before it.
func (f Flavour) IsKeyframeStart(start []byte) bool {
	frame, err := f.frameStart(start)
	return err == nil && len(frame) > 0 && isKeyframe(frame[0])
}

// KeyframeStart is what the head of a keyframe says, from the first bytes
// of its packet: the head itself must be whole, the rest may be cut short.
func (f Flavour) KeyframeStart(start []byte) (Key, error) {
	frame, err := f.frameStart(start)
	if err != nil {
		return Key{}, err
	}
	h, err := parseFields(frame, Key{})
	switch {
	case err != nil:
		return Key{}, err
	case !h.keyframe:
		return Key{}, fmt.Errorf("an inter frame for a keyframe: %w", ErrInvalid)
	}
	return h.key, nil
}

// Parse reads the head of a frame, before being the Key of the last
// keyframe.
func Parse(frame []byte, before Key) (Head, error) {
	f, err := parseFields(frame, before)
	if err != nil {
		return Head{}, err
	}
	h := Head{Keyframe: f.keyframe, Quantizer: frame[0] >> 1 & 0x3f, Key: f.key, First: frame[f.size:]}
	if f.second != 0 {
		if f.second > len(frame) {
			return Head{}, fmt.Errorf("a second partition at %d of a frame of %d bytes: %w", f.second, len(frame), ErrInvalid)
		}
		h.First, h.Second = frame[f.size:f.second], frame[f.second:]
	}
	return h, nil
}

func isKeyframe(first byte) bool { return first&interBit == 0 }

// fields are what a head says without the partitions after it.
type fields struct {
	keyframe bool
	key      Key
	// size is the bytes of the head.
	size int
	// second is where the second partition starts, 0 without one.
	second int
}

func parseFields(frame []byte, before Key) (fields, error) {
	if len(frame) == 0 {
		return fields{}, fmt.Errorf("no bytes: %w", ErrInvalid)
	}
	f := fields{keyframe: isKeyframe(frame[0]), key: before, size: 1}
	if f.keyframe {
		if len(frame) < 2 {
			return fields{}, fmt.Errorf("a keyframe of one byte: %w", ErrInvalid)
		}
		f.key = Key{Version: Version(frame[1] >> 3), Profile: Profile(frame[1] >> 1 & 3)}
		if v := f.key.Version; v < VP60 || v > VP62 {
			return fields{}, fmt.Errorf("version %d, not %d to %d: %w", v, VP60, VP62, ErrInvalid)
		}
		if p := f.key.Profile; p != Simple && p != Advanced {
			return fields{}, fmt.Errorf("profile %d, neither %d nor %d: %w", p, Simple, Advanced, ErrInvalid)
		}
		f.size++
	}
	if frame[0]&streamsBit != 0 || f.key.Profile == Simple {
		if len(frame) < f.size+offsetSize {
			return fields{}, fmt.Errorf("a frame of %d bytes without its second partition's offset: %w", len(frame), ErrInvalid)
		}
		f.second = int(binary.BigEndian.Uint16(frame[f.size:]))
		f.size += offsetSize
	}
	if f.keyframe {
		if len(frame) < f.size+sidesSize {
			return fields{}, fmt.Errorf("a keyframe of %d bytes without its size: %w", len(frame), ErrInvalid)
		}
		f.key.Width, f.key.Height = int(frame[f.size+1])*macroblock, int(frame[f.size])*macroblock
		if f.key.Width == 0 || f.key.Height == 0 {
			return fields{}, fmt.Errorf("a %dx%d frame: %w", f.key.Width, f.key.Height, ErrInvalid)
		}
		f.size += sidesSize
	}
	if f.second != 0 && f.second < f.size {
		return fields{}, fmt.Errorf("a second partition at %d, in the head of %d bytes: %w", f.second, f.size, ErrInvalid)
	}
	return f, nil
}
