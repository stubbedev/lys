// Package theorahead reads what the Theora decoder and the demuxer that
// times its packets share: the identification header (Theora I
// specification section 6.2) and what a packet's first bits say of it
// (sections 6.1 and 7.1).
package theorahead

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

// ErrInvalid is a header that breaks the format; errors wrap it with
// what was wrong.
var ErrInvalid = errors.New("malformed")

// Type is a header packet's first byte.
type Type byte

// The headers, in the order they lead a stream.
const (
	Identification Type = 0x80 + iota
	Comment
	Setup
)

const (
	signature = "theora"
	// commonSize is the type byte and signature every header opens with.
	commonSize = 1 + len(signature)
	idSize     = 42
	major      = 3
	minor      = 2
	macroblock = 16

	headerBit = 0x80
	interBit  = 0x40
)

// Magic is what an identification header opens with.
const Magic = "\x80" + signature

// Format is how a stream samples chroma, coded as the identification
// header's PF field.
type Format uint8

// The pixel formats.
const (
	Format420 Format = 0
	Format422 Format = 2
	Format444 Format = 3
)

// Shifts is the log2 of the horizontal and vertical chroma subsampling.
func (f Format) Shifts() (x, y uint) {
	switch f {
	case Format420:
		return 1, 1
	case Format422:
		return 1, 0
	}
	return 0, 0
}

// ColorSpace is the identification header's CS field.
type ColorSpace uint8

// The colour spaces the specification defines.
const (
	ColorUndefined ColorSpace = iota
	Color470M
	Color470BG
)

// Info is an identification header.
type Info struct {
	// Revision is the bitstream's 3.2.x revision.
	Revision uint8
	// CodedWidth and CodedHeight are the coded frame's size, whole
	// macro blocks; Width and Height the displayed picture region's,
	// Left and Top where in the coded frame it starts.
	CodedWidth, CodedHeight int
	Width, Height           int
	Left, Top               int
	// RateNum over RateDen is the frame rate, neither zero.
	RateNum, RateDen uint32
	// AspectNum over AspectDen is a pixel's width over its height;
	// either is zero when the encoder did not know it.
	AspectNum, AspectDen uint32
	ColorSpace           ColorSpace
	Format               Format
	// GranuleShift is the bits of a granule position that count the
	// frames since the keyframe the bits above them number.
	GranuleShift uint
}

// Body is what follows the type and signature of header packet p, which
// must be of type t.
func Body(p []byte, t Type) ([]byte, error) {
	if len(p) < commonSize || p[0] != byte(t) || string(p[1:commonSize]) != signature {
		return nil, fmt.Errorf("%w: %d bytes that open with %x, not a header of type %#x", ErrInvalid, len(p), p[:min(len(p), commonSize)], byte(t))
	}
	return p[commonSize:], nil
}

// Parse reads an identification header.
func Parse(p []byte) (Info, error) {
	b, err := Body(p, Identification)
	if err != nil {
		return Info{}, err
	}
	invalid := func(why string, args ...any) (Info, error) {
		return Info{}, fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(why, args...))
	}
	if len(p) < idSize {
		return invalid("an identification header of %d bytes", len(p))
	}
	var r msb.Reader
	r.Reset(b)
	vmaj, vmin, revision := r.Int(8), r.Int(8), uint8(r.Read(8)) //nolint:gosec // eight bits
	if vmaj != major || vmin != minor {
		return invalid("bitstream version %d.%d.%d, not %d.%d", vmaj, vmin, revision, major, minor)
	}
	i := Info{Revision: revision}
	i.CodedWidth, i.CodedHeight = r.Int(16)*macroblock, r.Int(16)*macroblock
	i.Width, i.Height = r.Int(24), r.Int(24)
	left, bottom := r.Int(8), r.Int(8)
	if i.Width == 0 || i.Height == 0 || left+i.Width > i.CodedWidth || bottom+i.Height > i.CodedHeight {
		return invalid("a picture of %dx%d at %d,%d of a %dx%d frame", i.Width, i.Height, left, bottom, i.CodedWidth, i.CodedHeight)
	}
	i.Left, i.Top = left, i.CodedHeight-bottom-i.Height
	i.RateNum, i.RateDen = uint32(r.Read(32)), uint32(r.Read(32)) //nolint:gosec // 32 bits each
	if i.RateNum == 0 || i.RateDen == 0 {
		return invalid("a rate of %d/%d frames per second", i.RateNum, i.RateDen)
	}
	i.AspectNum, i.AspectDen = uint32(r.Read(24)), uint32(r.Read(24)) //nolint:gosec // 24 bits each
	i.ColorSpace = ColorSpace(r.Read(8))                              //nolint:gosec // eight bits
	const bitrateBits, qualityBits = 24, 6
	r.Skip(bitrateBits + qualityBits)
	i.GranuleShift = uint(r.Read(5))
	i.Format = Format(r.Read(2)) //nolint:gosec // two bits
	if reserved := r.Read(3); reserved != 0 || i.Format != Format420 && i.Format != Format422 && i.Format != Format444 {
		return invalid("pixel format %d with reserved bits %03b", i.Format, reserved)
	}
	return i, nil
}

// IsHeader reports whether p is a header packet, which carries no frame.
func IsHeader(p []byte) bool { return len(p) > 0 && p[0]&headerBit != 0 }

// IsKeyframe reports whether p is an intra frame's packet. An empty
// packet repeats the frame before it.
func IsKeyframe(p []byte) bool { return len(p) > 0 && p[0]&(headerBit|interBit) == 0 }

// Frames is how many frames of the stream end at the granule position
// given. Revision 0 marked a page by its last frame's index, where later
// ones do by the count of frames after it (section A.2.3).
func (i Info) Frames(granule int64) int64 {
	n := granule>>i.GranuleShift + granule&(1<<i.GranuleShift-1)
	if i.Revision == 0 {
		n++
	}
	return n
}
