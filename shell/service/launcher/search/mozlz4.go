package search

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

// mozLz4Magic leads a Firefox .jsonlz4 file; a little-endian uint32 of
// the decompressed size follows it, then one LZ4 block.
const mozLz4Magic = "mozLz40\x00"

// mozLz4MaxSize bounds what a .jsonlz4 file may claim to hold: a session
// past it is not one this panel lists.
const mozLz4MaxSize = 256 << 20

var errLZ4Corrupt = errors.New("corrupt LZ4 block")

// decodeMozLz4 is the contents of a Firefox .jsonlz4 file.
func decodeMozLz4(raw []byte) ([]byte, error) {
	header := len(mozLz4Magic) + 4
	if len(raw) < header || !bytes.Equal(raw[:len(mozLz4Magic)], []byte(mozLz4Magic)) {
		return nil, errors.New("not a mozLz4 file")
	}
	size := binary.LittleEndian.Uint32(raw[len(mozLz4Magic):header])
	if size > mozLz4MaxSize {
		return nil, fmt.Errorf("a mozLz4 file claims %d bytes, more than %d", size, mozLz4MaxSize)
	}
	return decodeLZ4Block(raw[header:], int(size))
}

// decodeLZ4Block decompresses one LZ4 block (lz4_Block_format.md) of
// exactly size bytes: sequences of a token, literals and a match copied
// from what was decoded, the last sequence literals only.
func decodeLZ4Block(src []byte, size int) ([]byte, error) {
	dst := make([]byte, 0, size)
	for i := 0; ; {
		if i >= len(src) {
			return nil, errLZ4Corrupt
		}
		token := src[i]
		i++
		literals, next, err := lz4Length(src, i, int(token>>4))
		if err != nil {
			return nil, err
		}
		i = next
		if literals > len(src)-i || literals > size-len(dst) {
			return nil, errLZ4Corrupt
		}
		dst = append(dst, src[i:i+literals]...)
		i += literals
		if i == len(src) {
			if len(dst) != size {
				return nil, fmt.Errorf("an LZ4 block of %d bytes, not the %d claimed", len(dst), size)
			}
			return dst, nil
		}
		if len(src)-i < 2 {
			return nil, errLZ4Corrupt
		}
		offset := int(binary.LittleEndian.Uint16(src[i:]))
		i += 2
		if offset == 0 || offset > len(dst) {
			return nil, errLZ4Corrupt
		}
		match, next, err := lz4Length(src, i, int(token&0x0f))
		if err != nil {
			return nil, err
		}
		i = next
		match += lz4MinMatch
		if match > size-len(dst) {
			return nil, errLZ4Corrupt
		}
		from := len(dst) - offset
		for k := range match {
			dst = append(dst, dst[from+k])
		}
	}
}

// lz4MinMatch is the shortest match a sequence copies.
const lz4MinMatch = 4

// lz4Length is a length whose nibble is n, its extension bytes read from
// src at i when n is 15, and where reading goes on.
func lz4Length(src []byte, i, n int) (int, int, error) {
	if n != 0x0f {
		return n, i, nil
	}
	for {
		if i >= len(src) {
			return 0, 0, errLZ4Corrupt
		}
		b := src[i]
		i++
		n += int(b)
		if n > mozLz4MaxSize {
			return 0, 0, errLZ4Corrupt
		}
		if b != 0xff {
			return n, i, nil
		}
	}
}
