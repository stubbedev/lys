package confined

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"io"

	"github.com/klauspost/compress/zstd"

	"github.com/stubbedev/lys/lib/intconv"
)

// The identifiers KTX 1 and 2 files begin with.
var (
	ktx1Head = []byte("\xabKTX 11\xbb\r\n\x1a\n")
	ktx2Head = []byte("\xabKTX 20\xbb\r\n\x1a\n")
)

// isKTX reports the head of a KTX 1 or 2 file.
func isKTX(head []byte) bool {
	return bytes.HasPrefix(head, ktx1Head) || bytes.HasPrefix(head, ktx2Head)
}

// glCompressed are the compressed OpenGL internal formats a KTX 1 file
// names that show, ASTC's linear and sRGB by footprint.
var glCompressed = withASTC(map[uint32]levelFormat{
	0x83f0: formatBC1, 0x83f1: formatBC1, 0x8c4c: formatBC1, 0x8c4d: formatBC1,
	0x83f2: formatBC2, 0x8c4e: formatBC2,
	0x83f3: formatBC3, 0x8c4f: formatBC3,
	0x8dbb: formatBC4, 0x8dbc: formatBC4S, 0x8dbd: formatBC5, 0x8dbe: formatBC5S,
	0x8e8c: formatBC7, 0x8e8d: formatBC7, 0x8e8e: formatBC6S, 0x8e8f: formatBC6U,
	0x8d64: formatETC2, 0x9274: formatETC2, 0x9275: formatETC2,
	0x9276: formatETC2A1, 0x9277: formatETC2A1,
	0x9278: formatETC2EAC, 0x9279: formatETC2EAC,
	0x9270: formatEACR11, 0x9271: formatEACR11S, 0x9272: formatEACRG11, 0x9273: formatEACRG11S,
	0x8c00: pvrtcFormat{4}, 0x8c01: pvrtcFormat{2}, 0x8c02: pvrtcFormat{4}, 0x8c03: pvrtcFormat{2},
}, astcRun{0x93b0, 1}, astcRun{0x93d0, 1})

// glTexel is an OpenGL format and type of whole texels.
type glTexel struct{ format, typ uint32 }

// glTexels are the OpenGL texel formats a KTX 1 file names that show.
var glTexels = func() map[glTexel]texelFormat {
	const (
		red, rg, rgb, rgba, bgra, luminance, luminanceAlpha, alpha = 0x1903, 0x8227, 0x1907, 0x1908, 0x80e1, 0x1909, 0x190a, 0x1906
		ubyte, ushort, half, float                                 = 0x1401, 0x1403, 0x140b, 0x1406
	)
	m := map[glTexel]texelFormat{
		{bgra, ubyte}:           masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}, false),
		{luminance, ubyte}:      unormTexels(1, 1, true),
		{luminanceAlpha, ubyte}: masks(16, [4]uint32{0xff, 0, 0, 0xff00}, true),
		{alpha, ubyte}:          masks(8, [4]uint32{0xff}, true),
		{rgb, 0x8363}:           masks(16, [4]uint32{0xf800, 0x7e0, 0x1f, 0}, false),
		{rgba, 0x8033}:          masks(16, [4]uint32{0xf000, 0xf00, 0xf0, 0xf}, false),
		{rgba, 0x8034}:          masks(16, [4]uint32{0xf800, 0x7c0, 0x3e, 0x1}, false),
	}
	for n, f := range map[int]uint32{1: red, 2: rg, 3: rgb, 4: rgba} {
		m[glTexel{f, ubyte}] = unormTexels(n, 1, true)
		m[glTexel{f, ushort}] = unormTexels(n, 2, true)
		m[glTexel{f, half}] = floatTexels(n, 2)
		m[glTexel{f, float}] = floatTexels(n, 4)
	}
	return m
}()

// vkFormats are the Vulkan formats a KTX 2 file names that show, ASTC's
// UNORM, SRGB and SFLOAT by footprint.
var vkFormats = withASTC(map[uint32]levelFormat{
	4:   masks(16, [4]uint32{0xf800, 0x7e0, 0x1f, 0}, false),
	9:   unormTexels(1, 1, true),
	16:  unormTexels(2, 1, false),
	23:  unormTexels(3, 1, false),
	29:  unormTexels(3, 1, false),
	30:  masks(24, [4]uint32{0xff0000, 0xff00, 0xff, 0}, false),
	37:  unormTexels(4, 1, false),
	43:  unormTexels(4, 1, false),
	44:  masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}, false),
	50:  masks(32, [4]uint32{0xff0000, 0xff00, 0xff, 0xff000000}, false),
	64:  masks(32, [4]uint32{0x3ff, 0xffc00, 0x3ff00000, 0xc0000000}, false),
	70:  unormTexels(1, 2, true),
	76:  floatTexels(1, 2),
	77:  unormTexels(2, 2, false),
	83:  floatTexels(2, 2),
	91:  unormTexels(4, 2, false),
	97:  floatTexels(4, 2),
	100: floatTexels(1, 4),
	103: floatTexels(2, 4),
	106: floatTexels(3, 4),
	109: floatTexels(4, 4),
	122: texelFormat{bytes: 4, hdr: true, texel: r11g11b10},
	123: texelFormat{bytes: 4, hdr: true, texel: r9g9b9e5},
	131: formatBC1, 132: formatBC1, 133: formatBC1, 134: formatBC1,
	135: formatBC2, 136: formatBC2, 137: formatBC3, 138: formatBC3,
	139: formatBC4, 140: formatBC4S, 141: formatBC5, 142: formatBC5S,
	143: formatBC6U, 144: formatBC6S, 145: formatBC7, 146: formatBC7,
	147: formatETC2, 148: formatETC2, 149: formatETC2A1, 150: formatETC2A1,
	151: formatETC2EAC, 152: formatETC2EAC,
	153: formatEACR11, 154: formatEACR11S, 155: formatEACRG11, 156: formatEACRG11S,
	1000054000: pvrtcFormat{2}, 1000054001: pvrtcFormat{4}, 1000054004: pvrtcFormat{2}, 1000054005: pvrtcFormat{4},
}, astcRun{157, 2}, astcRun{158, 2}, astcRun{1000066000, 1})

// paddedRows is a texel format whose rows each begin at a multiple of
// four bytes, as KTX 1 lays them.
type paddedRows struct{ texelFormat }

func (f paddedRows) levelBytes(w, h int) int { return (w*f.bytes + 3) &^ 3 * h }

func (f paddedRows) draw(data []byte, w, h int) (image.Image, error) {
	stride := (w*f.bytes + 3) &^ 3
	if len(data) < stride*h {
		return nil, fmt.Errorf("%w: %d bytes of rows, want %d", ErrDamaged, len(data), stride*h)
	}
	packed := make([]byte, 0, w*h*f.bytes)
	for y := range h {
		packed = append(packed, data[y*stride:y*stride+w*f.bytes]...)
	}
	return f.texelFormat.draw(packed, w, h)
}

// decodeKTX decodes a KTX 1 or 2 file of at most maxPixels.
//
// Khronos textures: KTX 1 (OpenGL's formats, rows padded to four bytes)
// and KTX 2 (Vulkan's, rows packed, levels perhaps supercompressed with
// zstd or zlib). Each shows its largest level's first face, slice and
// layer.
func decodeKTX(data []byte, maxPixels int) (image.Image, error) {
	if bytes.HasPrefix(data, ktx2Head) {
		return decodeKTX2(data, maxPixels)
	}
	return decodeKTX1(data, maxPixels)
}

// decodeKTX1 decodes a little-endian KTX 1 file: after its header and
// key-value data, its largest level's size, then the level.
func decodeKTX1(data []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(data) < 64 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	if e := le.Uint32(data[12:]); e != 0x04030201 {
		return nil, fmt.Errorf("%w: endianness %#x", ErrUnsupported, e)
	}
	typ, format, internal := le.Uint32(data[16:]), le.Uint32(data[24:]), le.Uint32(data[28:])
	w, h := int(le.Uint32(data[36:])), max(int(le.Uint32(data[40:])), 1)
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	var f levelFormat
	if typ == 0 {
		c, ok := glCompressed[internal]
		if !ok {
			return nil, fmt.Errorf("%w: compressed format %#x", ErrUnsupported, internal)
		}
		f = c
	} else {
		t, ok := glTexels[glTexel{format, typ}]
		if !ok {
			return nil, fmt.Errorf("%w: format %#x of type %#x", ErrUnsupported, format, typ)
		}
		f = paddedRows{t}
	}
	s := &span{b: data, off: 64}
	if _, err := s.take(uint64(le.Uint32(data[60:]))); err != nil {
		return nil, err
	}
	size, err := s.u32le()
	if err != nil {
		return nil, err
	}
	body, err := s.take(uint64(size))
	if err != nil {
		return nil, err
	}
	return f.draw(body, w, h)
}

// The supercompressions of a KTX 2 file's levels.
const (
	ktx2None  = 0
	ktx2Basis = 1
	ktx2Zstd  = 2
	ktx2Zlib  = 3
)

// decodeKTX2 decodes a KTX 2 file: after its header and index, the
// level index, its largest level first (a level count of 0 still has
// that one), decompressed as far as the first image of it reaches.
func decodeKTX2(data []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(data) < 104 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	vk := le.Uint32(data[12:])
	w, h := int(le.Uint32(data[20:])), max(int(le.Uint32(data[24:])), 1)
	scheme := le.Uint32(data[44:])
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	f, ok := vkFormats[vk]
	if !ok {
		return nil, fmt.Errorf("%w: Vulkan format %d", ErrUnsupported, vk)
	}
	off, length := le.Uint64(data[80:]), le.Uint64(data[88:])
	if off > uint64(len(data)) || length > uint64(len(data))-off {
		return nil, fmt.Errorf("%w: a level of %d bytes at %d past the file", ErrDamaged, length, off)
	}
	body := data[off : off+length]
	want := f.levelBytes(w, h)
	switch scheme {
	case ktx2None:
	case ktx2Zstd:
		dec, err := zstd.NewReader(bytes.NewReader(body), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(intconv.Must[uint64](want)+1<<20))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
		}
		defer dec.Close()
		if body, err = readLevel(dec, want); err != nil {
			return nil, err
		}
	case ktx2Zlib:
		zr, err := zlib.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
		}
		defer zr.Close()
		if body, err = readLevel(zr, want); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("%w: supercompression %d", ErrUnsupported, scheme)
	}
	return f.draw(body, w, h)
}

// readLevel reads the n bytes of a level's first image.
func readLevel(r io.Reader, n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, fmt.Errorf("%w: a level cut short: %w", ErrDamaged, err)
	}
	return b, nil
}
