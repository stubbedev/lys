// Package fonttest writes font files for tests.
package fonttest

import (
	"encoding/binary"
	"fmt"

	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/intconv"
)

// Collection is a TrueType or OpenType collection (TTC, OTC) of fonts,
// each a whole TTF or OTF file, in order: each font's bytes copied
// whole after the collection's header, four-byte aligned, the offsets in
// its table directory moved to where its tables now lie.
func Collection(fonts ...[]byte) ([]byte, error) {
	count, err := intconv.Exact[uint32](len(fonts))
	if err != nil {
		return nil, fmt.Errorf("fonttest: a collection of %d fonts: %w", len(fonts), err)
	}
	out := make([]byte, 12+4*len(fonts))
	copy(out, filemagic.FontCollection)
	binary.BigEndian.PutUint32(out[4:], 0x00010000)
	binary.BigEndian.PutUint32(out[8:], count)
	for i, f := range fonts {
		if len(f) < 12 {
			return nil, fmt.Errorf("fonttest: font %d is %d bytes, shorter than an sfnt header", i, len(f))
		}
		tables := int(binary.BigEndian.Uint16(f[4:]))
		if len(f) < 12+16*tables {
			return nil, fmt.Errorf("fonttest: font %d is %d bytes, shorter than its %d table records", i, len(f), tables)
		}
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
		at, err := intconv.Exact[uint32](len(out))
		if err != nil {
			return nil, fmt.Errorf("fonttest: font %d at byte %d: %w", i, len(out), err)
		}
		binary.BigEndian.PutUint32(out[12+4*i:], at)
		out = append(out, f...)
		for t := range tables {
			rec := out[int(at)+12+16*t+8:]
			binary.BigEndian.PutUint32(rec, binary.BigEndian.Uint32(rec)+at)
		}
	}
	return out, nil
}
