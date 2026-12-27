// Package screenhead reads what the Screen Video decoder and a demuxer
// share: the four bytes every packet of both versions opens with (SWF File
// Format Specification 19, chapter 14).
package screenhead

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrInvalid is a packet that breaks the format; errors wrap it with what
// was wrong.
var ErrInvalid = errors.New("malformed Screen Video packet")

const (
	// Size is how many bytes of a packet its head is.
	Size = 4
	// MaxSide is the largest width and height a packet can state.
	MaxSide = 1<<sideBits - 1

	sideBits  = 12
	blockUnit = 16
)

// Head is the size of a packet's picture and of the blocks it is coded in.
type Head struct {
	Width, Height           int
	BlockWidth, BlockHeight int
}

// Parse reads the head of packet, which may be cut short after it.
func Parse(packet []byte) (Head, error) {
	if len(packet) < Size {
		return Head{}, fmt.Errorf("%w: %d bytes, less than its %d-byte head", ErrInvalid, len(packet), Size)
	}
	var h Head
	h.BlockWidth, h.Width = side(packet)
	h.BlockHeight, h.Height = side(packet[2:])
	if h.Width == 0 || h.Height == 0 {
		return Head{}, fmt.Errorf("%w: a %dx%d picture", ErrInvalid, h.Width, h.Height)
	}
	return h, nil
}

func side(b []byte) (block, picture int) {
	v := int(binary.BigEndian.Uint16(b))
	return (v>>sideBits + 1) * blockUnit, v & MaxSide
}
