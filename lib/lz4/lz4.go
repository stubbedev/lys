// Package lz4 decodes LZ4 blocks: the sequences of literals and matches
// an LZ4 frame's blocks hold, and what other formats (USD's crate files)
// store as they are.
package lz4

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ErrCorrupt is a block that does not decode.
var ErrCorrupt = errors.New("lz4: a corrupt block")

// minMatch is the length a match's token counts from.
const minMatch = 4

// Block appends to out what the LZ4 block src decodes to, at most limit
// bytes, its matches reaching back into out.
func Block(out, src []byte, limit int) ([]byte, error) {
	start := len(out)
	for i := 0; i < len(src); {
		token := src[i]
		i++
		lit := int(token >> 4)
		if lit == 15 {
			n, next, err := length(src, i)
			if err != nil {
				return nil, err
			}
			lit, i = lit+n, next
		}
		if lit > len(src)-i || len(out)-start+lit > limit {
			return nil, fmt.Errorf("%w: literals past their block", ErrCorrupt)
		}
		out = append(out, src[i:i+lit]...)
		i += lit
		if i == len(src) {
			return out, nil
		}
		if i+2 > len(src) {
			return nil, fmt.Errorf("%w: an offset cut short", ErrCorrupt)
		}
		off := int(binary.LittleEndian.Uint16(src[i:]))
		i += 2
		match := int(token&15) + minMatch
		if token&15 == 15 {
			n, next, err := length(src, i)
			if err != nil {
				return nil, err
			}
			match, i = match+n, next
		}
		if off == 0 || off > len(out) || len(out)-start+match > limit {
			return nil, fmt.Errorf("%w: a match at %d of %d", ErrCorrupt, off, len(out))
		}
		from := len(out) - off
		for k := range match {
			out = append(out, out[from+k])
		}
	}
	return out, nil
}

// length reads the bytes adding to a length: each adds itself, and 255
// says another follows.
func length(src []byte, i int) (int, int, error) {
	n := 0
	for {
		if i == len(src) {
			return 0, 0, fmt.Errorf("%w: a length cut short", ErrCorrupt)
		}
		b := src[i]
		i++
		n += int(b)
		if n > 1<<30 {
			return 0, 0, fmt.Errorf("%w: a length past its block", ErrCorrupt)
		}
		if b != 255 {
			return n, i, nil
		}
	}
}
