package confined

import (
	"encoding/binary"
	"fmt"
	"image"
	"math"
)

// A DirectDraw Surface: "DDS ", a 124-byte header, a DX10 header where
// its pixel format's four-character code says DX10, then its surfaces,
// the first face's (or slice's) largest level first.

// The DDS pixel format's flags.
const (
	ddsAlphaPixels = 0x1
	ddsAlpha       = 0x2
	ddsFourCC      = 0x4
	ddsRGB         = 0x40
	ddsYUV         = 0x200
	ddsLuminance   = 0x20000
)

// ddsLevel is how a level of a format draws.
type ddsLevel interface {
	draw(data []byte, w, h int) (image.Image, error)
}

// dxgiFormats are the DXGI formats a DX10 header names that show, by
// number.
var dxgiFormats = map[uint32]ddsLevel{
	2:  floatTexels(4, 4),
	6:  floatTexels(3, 4),
	10: floatTexels(4, 2),
	11: unormTexels(4, 2, false),
	16: floatTexels(2, 4),
	24: masks(32, [4]uint32{0x3ff, 0xffc00, 0x3ff00000, 0xc0000000}, false),
	26: texelFormat{bytes: 4, hdr: true, texel: r11g11b10},
	28: unormTexels(4, 1, false),
	29: unormTexels(4, 1, false),
	34: floatTexels(2, 2),
	35: unormTexels(2, 2, false),
	41: floatTexels(1, 4),
	49: unormTexels(2, 1, false),
	54: floatTexels(1, 2),
	56: unormTexels(1, 2, true),
	61: unormTexels(1, 1, true),
	65: masks(8, [4]uint32{0xff}, true),
	67: texelFormat{bytes: 4, hdr: true, texel: r9g9b9e5},
	71: formatBC1, 72: formatBC1,
	74: formatBC2, 75: formatBC2,
	77: formatBC3, 78: formatBC3,
	80: formatBC4, 81: formatBC4S,
	83: formatBC5, 84: formatBC5S,
	85: masks(16, [4]uint32{0xf800, 0x7e0, 0x1f, 0}, false),
	86: masks(16, [4]uint32{0x7c00, 0x3e0, 0x1f, 0x8000}, false),
	87: masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}, false),
	88: masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0}, false),
	91: masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}, false),
	93: masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0}, false),
	95: formatBC6U, 96: formatBC6S,
	98: formatBC7, 99: formatBC7,
	115: masks(16, [4]uint32{0xf00, 0xf0, 0xf, 0xf000}, false),
}

// fourCCFormats are the formats a legacy four-character code names: the
// block formats, and Direct3D 9's numbered formats as their DXGI ones.
var fourCCFormats = map[string]ddsLevel{
	"DXT1": formatBC1, "DXT2": formatBC2, "DXT3": formatBC2, "DXT4": formatBC3, "DXT5": formatBC3,
	"ATI1": formatBC4, "BC4U": formatBC4, "BC4S": formatBC4S,
	"ATI2": formatBC5, "BC5U": formatBC5, "BC5S": formatBC5S,
	"\x24\x00\x00\x00": dxgiFormats[11],
	"\x6f\x00\x00\x00": dxgiFormats[54],
	"\x70\x00\x00\x00": dxgiFormats[34],
	"\x71\x00\x00\x00": dxgiFormats[10],
	"\x72\x00\x00\x00": dxgiFormats[41],
	"\x73\x00\x00\x00": dxgiFormats[16],
	"\x74\x00\x00\x00": dxgiFormats[2],
}

// r11g11b10 is a texel of two 11-bit and one 10-bit unsigned floats.
func r11g11b10(b []byte) [4]float32 {
	v := binary.LittleEndian.Uint32(b)
	small := func(bits uint32, mantissa uint32) float32 {
		exp, mant := bits>>mantissa, bits&(1<<mantissa-1)
		return halfToFloat(uint16(exp<<10 | mant<<(10-mantissa))) //nolint:gosec // within 16 bits
	}
	return [4]float32{small(v&0x7ff, 6), small(v>>11&0x7ff, 6), small(v>>22, 5), 1}
}

// r9g9b9e5 is a texel of three 9-bit mantissas sharing a 5-bit exponent.
func r9g9b9e5(b []byte) [4]float32 {
	v := binary.LittleEndian.Uint32(b)
	scale := float32(math.Ldexp(1, int(v>>27)-15-9))
	return [4]float32{float32(float32(v&0x1ff) * scale), float32(float32(v>>9&0x1ff) * scale), float32(float32(v>>18&0x1ff) * scale), 1}
}

// isDDS reports the head of a DirectDraw Surface.
func isDDS(head []byte) bool { return len(head) >= 4 && string(head[:4]) == "DDS " }

// decodeDDS decodes a DirectDraw Surface's largest level of its first
// face (a cube map's +X, a volume's or array's first slice).
func decodeDDS(data []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(data) < 128 || le.Uint32(data[4:]) != 124 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	h, w := int(le.Uint32(data[12:])), int(le.Uint32(data[16:]))
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	pf := data[76:108]
	flags, fourCC, bits := le.Uint32(pf[4:]), string(pf[8:12]), int(le.Uint32(pf[12:]))
	body := data[128:]
	var level ddsLevel
	switch {
	case flags&ddsFourCC != 0 && fourCC == "DX10":
		if len(data) < 148 {
			return nil, fmt.Errorf("%w: a DX10 header cut short", ErrDamaged)
		}
		dxgi := le.Uint32(data[128:])
		body = data[148:]
		var ok bool
		if level, ok = dxgiFormats[dxgi]; !ok {
			return nil, fmt.Errorf("%w: DXGI format %d", ErrUnsupported, dxgi)
		}
	case flags&ddsFourCC != 0:
		var ok bool
		if level, ok = fourCCFormats[fourCC]; !ok {
			return nil, fmt.Errorf("%w: the format %q", ErrUnsupported, fourCC)
		}
	case flags&ddsYUV != 0:
		return nil, fmt.Errorf("%w: a YUV surface", ErrUnsupported)
	case flags&(ddsRGB|ddsLuminance|ddsAlpha) != 0:
		if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
			return nil, fmt.Errorf("%w: %d bits a texel", ErrDamaged, bits)
		}
		var m [4]uint32
		for k := range m {
			m[k] = le.Uint32(pf[16+4*k:])
		}
		switch {
		case flags&(ddsRGB|ddsLuminance) == 0:
			m = [4]uint32{m[3]}
		case flags&ddsAlphaPixels == 0:
			m[3] = 0
		}
		level = masks(bits, m, flags&ddsRGB == 0)
	default:
		return nil, fmt.Errorf("%w: a pixel format of flags %#x", ErrDamaged, flags)
	}
	return level.draw(body, w, h)
}
