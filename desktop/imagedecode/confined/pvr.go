package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"

	"github.com/stubbedev/lys/desktop/dochelper"
)

// isPVR reports the head of a version 3 PowerVR texture.
func isPVR(head []byte) bool { return bytes.HasPrefix(head, []byte(dochelper.PVRMagic)) }

// pvrCompressed are the compressed formats by number that show (and the
// ASTC ones, 27 to 40, by footprint).
var pvrCompressed = withASTC(map[uint32]levelFormat{
	6: formatETC2, 7: formatBC1, 8: formatBC2, 9: formatBC2, 10: formatBC3, 11: formatBC3,
	12: formatBC4, 13: formatBC5, 14: formatBC6U, 15: formatBC7,
	22: formatETC2, 23: formatETC2EAC, 24: formatETC2A1, 25: formatEACR11, 26: formatEACRG11,
	0: pvrtcFormat{2}, 1: pvrtcFormat{2}, 2: pvrtcFormat{4}, 3: pvrtcFormat{4},
}, astcRun{27, 1})

// The channel types of a PowerVR texture's texels that show: unsigned
// normalised bytes or shorts (or unsigned integers of those sizes, shown
// as normalised), and floats.
const (
	pvrUnorm8  = 0
	pvrUint8   = 2
	pvrUnorm16 = 4
	pvrUint16  = 6
	pvrFloat   = 12
)

// decodePVR decodes a version 3 PowerVR texture of at most maxPixels.
//
// A PowerVR texture, version 3: a 52-byte header, its metadata, then
// its surfaces, the largest level's first surface, face and slice
// first. Its pixel format is a compressed one by number (where the
// format's top 32 bits are zero), or up to four named channels of the
// bits its top bytes give.
func decodePVR(data []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(data) < 52 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	format, channelType := le.Uint64(data[8:]), le.Uint32(data[20:])
	h, w := int(le.Uint32(data[24:])), int(le.Uint32(data[28:]))
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	var f levelFormat
	if format>>32 == 0 {
		c, ok := pvrCompressed[uint32(format)]
		if !ok {
			return nil, fmt.Errorf("%w: compressed format %d", ErrUnsupported, format)
		}
		f = c
	} else {
		t, err := pvrTexels(format, channelType)
		if err != nil {
			return nil, err
		}
		f = t
	}
	s := &span{b: data, off: 52}
	if _, err := s.take(uint64(le.Uint32(data[48:]))); err != nil {
		return nil, err
	}
	return f.draw(data[s.off:], w, h)
}

// pvrTexels is the texel format of named channels (red, green, blue,
// alpha, luminance or intensity; others unused): each a byte, a short
// or a float, in their order, or packed into a byte, short or word of
// channels under eight bits (5:6:5, 4:4:4:4, 5:5:5:1), the first
// channel highest.
func pvrTexels(format uint64, channelType uint32) (texelFormat, error) {
	var names []byte
	var bits []int
	total := 0
	for i := range 4 {
		n, b := intconv.Must[byte](format>>(8*i)&0xff), int(format>>(32+8*i)&0xff)
		if n == 0 || b == 0 {
			break
		}
		names, bits = append(names, n), append(bits, b)
		total += b
	}
	slot := func(n byte) (int, bool) {
		switch n {
		case 'r', 'l', 'i':
			return 0, true
		case 'g':
			return 1, true
		case 'b':
			return 2, true
		case 'a':
			return 3, true
		}
		return 0, false
	}
	every := func(want ...int) bool {
		for _, b := range bits {
			if !slices.Contains(want, b) || b != bits[0] {
				return false
			}
		}
		return len(bits) > 0
	}
	bytesType := channelType == pvrUnorm8 || channelType == pvrUint8
	grey := len(names) > 0 && (names[0] == 'l' || names[0] == 'i')
	size := 0
	switch {
	case every(8) && bytesType:
		size = 1
	case every(16) && (channelType == pvrUnorm16 || channelType == pvrUint16):
		size = 2
	case every(16, 32) && channelType == pvrFloat:
		size = bits[0] / 8
	case bytesType && (total == 8 || total == 16 || total == 32) && slices.Max(bits) < 8:
		var m [4]uint32
		shift := total
		for i, n := range names {
			shift -= bits[i]
			if k, ok := slot(n); ok {
				m[k] = (1<<bits[i] - 1) << shift
			}
		}
		return masks(total, m, grey), nil
	default:
		return texelFormat{}, fmt.Errorf("%w: channels %q of %v bits of type %d", ErrUnsupported, names, bits, channelType)
	}
	hdr := channelType == pvrFloat
	return texelFormat{bytes: size * len(names), hdr: hdr, texel: func(b []byte) [4]float32 {
		p := [4]float32{0, 0, 0, 1}
		for i, n := range names {
			k, ok := slot(n)
			if !ok {
				continue
			}
			v := b[i*size:]
			switch {
			case hdr && size == 2:
				p[k] = halfToFloat(binary.LittleEndian.Uint16(v))
			case hdr:
				p[k] = math.Float32frombits(binary.LittleEndian.Uint32(v))
			case size == 1:
				p[k] = float32(float32(v[0]) / 255)
			default:
				p[k] = float32(float32(binary.LittleEndian.Uint16(v)) / 65535)
			}
		}
		if grey {
			p[1], p[2] = p[0], p[0]
		}
		return p
	}}, nil
}
