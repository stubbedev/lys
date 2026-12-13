package html

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/folio/font"
)

// The flags of an Embedded OpenType font this reader acts on: its font
// data compressed with MicroType Express, and XORed with eotXORKey.
const (
	eotCompressed = 0x4
	eotXORed      = 0x10000000
	eotXORKey     = 0x50
	eotMagic      = 0x504c
	eotMagicAt    = 34
)

// errEOT says an Embedded OpenType font cannot be read.
var errEOT = errors.New("not an Embedded OpenType font lys reads")

// eotFont is the OpenType font program an Embedded OpenType font (W3C
// submission SUBM-EOT-20080305; a presentation's .fntdata, ECMA-376
// Part 1 15.2.13) carries: the font data its header ends with, un-XORed
// and decompressed from MicroType Express (font.MTXFont) where its flags
// say; an error for no such font.
func eotFont(b []byte) ([]byte, error) {
	if len(b) < eotMagicAt+2 {
		return nil, fmt.Errorf("%w: %d bytes", errEOT, len(b))
	}
	size, dataSize := binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:])
	flags := binary.LittleEndian.Uint32(b[12:])
	switch {
	case binary.LittleEndian.Uint16(b[eotMagicAt:]) != eotMagic:
		return nil, fmt.Errorf("%w: no magic number", errEOT)
	case uint64(size) > uint64(len(b)) || dataSize == 0 || uint64(dataSize) > uint64(size)-eotMagicAt-2:
		return nil, fmt.Errorf("%w: %d bytes of font data in %d of %d", errEOT, dataSize, size, len(b))
	}
	out := append([]byte(nil), b[size-dataSize:size]...)
	if flags&eotXORed != 0 {
		for i := range out {
			out[i] ^= eotXORKey
		}
	}
	if flags&eotCompressed != 0 {
		ttf, err := font.MTXFont(out)
		if err != nil {
			return nil, fmt.Errorf("%w: its MicroType Express font data: %w", errEOT, err)
		}
		return ttf, nil
	}
	return out, nil
}
