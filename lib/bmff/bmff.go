// Package bmff reads the boxes of an ISO base media file (ISO/IEC
// 14496-12), as HEIF, AVIF and Canon CR3 files are built, within the
// bytes it is given.
package bmff

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/intconv"
)

// ErrDamaged is a box whose size runs past the bytes holding it.
var ErrDamaged = errors.New("bmff: a damaged box")

// MaxBoxes bounds the boxes Boxes reads from one run of bytes.
const MaxBoxes = 4096

// Box is a box: its type, its body (the bytes after its header), where
// the body begins in the bytes it was read from, and whether its size
// of 0 ran it to their end.
type Box struct {
	Type  string
	Body  []byte
	Off   int
	ToEnd bool
}

// Header reads the header at the start of b: the box's type, the
// header's length (8, or 16 with a 64-bit size) and the box's whole
// size, 0 for a box that runs to the end of its file.
func Header(b []byte) (typ string, head, size uint64, err error) {
	if len(b) < 8 {
		return "", 0, 0, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(b))
	}
	typ, head, size = string(b[4:8]), 8, uint64(binary.BigEndian.Uint32(b))
	if size == 1 {
		if len(b) < 16 {
			return "", 0, 0, fmt.Errorf("%w: a %q box's 64-bit size cut short", ErrDamaged, typ)
		}
		head, size = 16, binary.BigEndian.Uint64(b[8:])
	}
	if size != 0 && size < head {
		return "", 0, 0, fmt.Errorf("%w: a %q box of %d bytes", ErrDamaged, typ, size)
	}
	return typ, head, size, nil
}

// Boxes are the boxes b holds one after another, a size of 0 running to
// its end. The boxes before a damaged one come with the error.
func Boxes(b []byte) ([]Box, error) {
	var out []Box
	for pos := 0; pos < len(b); {
		if len(out) == MaxBoxes {
			return out, fmt.Errorf("%w: more than %d boxes", ErrDamaged, MaxBoxes)
		}
		rest := b[pos:]
		typ, head, size, err := Header(rest)
		if err != nil {
			return out, fmt.Errorf("at offset %d: %w", pos, err)
		}
		toEnd := size == 0
		if toEnd {
			size = uint64(len(rest))
		}
		if size > uint64(len(rest)) {
			return out, fmt.Errorf("%w: a %q box of %d bytes in %d at offset %d", ErrDamaged, typ, size, len(rest), pos)
		}
		out = append(out, Box{Type: typ, Body: rest[head:size], Off: pos + intconv.Must[int](head), ToEnd: toEnd})
		pos += intconv.Must[int](size)
	}
	return out, nil
}

// Child is the first box of typ among bs, false for none.
func Child(bs []Box, typ string) (Box, bool) {
	for _, b := range bs {
		if b.Type == typ {
			return b, true
		}
	}
	return Box{}, false
}
