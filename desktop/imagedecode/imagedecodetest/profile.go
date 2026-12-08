package imagedecodetest

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"image"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// ICCSegments are a JPEG's APP2 ICC_PROFILE segments carrying profile,
// chunk bytes of it each.
func ICCSegments(profile []byte, chunk int) [][]byte {
	parts := slices.Collect(slices.Chunk(profile, chunk))
	segs := make([][]byte, len(parts))
	for i, p := range parts {
		body := append([]byte("ICC_PROFILE\x00"), intconv.Must[byte](i+1), intconv.Must[byte](len(parts)))
		segs[i] = Segment(0xe2, append(body, p...))
	}
	return segs
}

// Segment is a JPEG marker segment of kind and body.
func Segment(kind byte, body []byte) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xff, kind}, intconv.Must[uint16](len(body)+2)), body...)
}

// AfterSOI is the JPEG jpeg with segments inserted after its
// start-of-image marker, in order.
func AfterSOI(jpeg []byte, segments ...[]byte) []byte {
	return slices.Concat(jpeg[:2], slices.Concat(segments...), jpeg[2:])
}

// PNGWithICC is a PNG of img whose iCCP chunk embeds profile.
func PNGWithICC(img image.Image, profile []byte) []byte {
	data := PNG(img)
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	if _, err := zw.Write(profile); err != nil {
		panic(err)
	}
	if err := zw.Close(); err != nil {
		panic(err)
	}
	ihdrEnd := 8 + 12 + 13
	return slices.Concat(data[:ihdrEnd], PNGChunk("iCCP", append([]byte("lys\x00\x00"), z.Bytes()...)), data[ihdrEnd:])
}

// PNGChunk is a PNG chunk of kind and body, its CRC computed.
func PNGChunk(kind string, body []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](len(body)))
	b = append(b, kind...)
	b = append(b, body...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

// WebP is a RIFF WebP file of chunks.
func WebP(chunks ...[]byte) []byte {
	body := slices.Concat(chunks...)
	b := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, intconv.Must[uint32](4+len(body)))...)
	return slices.Concat(b, []byte("WEBP"), body)
}

// WebPChunk is a RIFF chunk of fourcc and data, padded to even.
func WebPChunk(fourcc string, data []byte) []byte {
	b := append([]byte(fourcc), binary.LittleEndian.AppendUint32(nil, intconv.Must[uint32](len(data)))...)
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

// TIFFWithICC is an uncompressed eight-bit RGB TIFF of img whose
// InterColorProfile tag embeds profile.
func TIFFWithICC(img *image.NRGBA, profile []byte) []byte {
	b := img.Bounds()
	strip := make([]byte, 0, 3*b.Dx()*b.Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		strip = append(strip, img.Pix[i:i+3]...)
	}
	icc := make([]float64, len(profile))
	for i, v := range profile {
		icc[i] = float64(v)
	}
	return TIFFRaw("II*\x00", &RawIFD{Strip: strip, Tags: []TIFFTag{
		{0x0100, 4, []float64{float64(b.Dx())}},
		{0x0101, 4, []float64{float64(b.Dy())}},
		{0x0102, 3, []float64{8, 8, 8}},
		{0x0103, 3, []float64{1}},
		{0x0106, 3, []float64{2}},
		{0x0115, 3, []float64{3}},
		{0x0116, 4, []float64{float64(b.Dy())}},
		{34675, 7, icc},
	}})
}

// dcLuminance is the JPEG standard's luminance DC Huffman table: how many
// codes of each length 1 to 16, then the categories coded.
var dcLuminance = [16]byte{0, 1, 5, 1, 1, 1, 1, 1, 1}

// CMYKJPEG is a w x h baseline Adobe CMYK JPEG (w and h multiples of 8)
// each of whose 8x8 blocks is the ink ink gives at its top left corner:
// its values stored inverted, as Adobe's are, every block of its DC
// coefficient alone.
func CMYKJPEG(w, h int, ink func(x, y int) [4]uint8) []byte {
	var b []byte
	b = append(b, 0xff, 0xd8)
	b = append(b, Segment(0xee, []byte("Adobe\x00\x64\x00\x00\x00\x00\x00"))...)
	b = append(b, Segment(0xdb, append([]byte{0}, bytes.Repeat([]byte{1}, 64)...))...)
	sof := binary.BigEndian.AppendUint16([]byte{8}, intconv.Must[uint16](h))
	sof = binary.BigEndian.AppendUint16(sof, intconv.Must[uint16](w))
	sof = append(sof, 4)
	for c := range 4 {
		sof = append(sof, byte(c+1), 0x11, 0)
	}
	b = append(b, Segment(0xc0, sof)...)
	dc := append(dcLuminance[:], 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11)
	ac := append([]byte{0x10, 1}, make([]byte, 15)...)
	ac = append(ac, 0)
	b = append(b, Segment(0xc4, append([]byte{0x00}, dc...))...)
	b = append(b, Segment(0xc4, ac)...)
	sos := []byte{4}
	for c := range 4 {
		sos = append(sos, byte(c+1), 0)
	}
	b = append(b, Segment(0xda, append(sos, 0, 63, 0))...)
	codes := huffmanCodes(dcLuminance)
	var bits bitWriter
	var pred [4]int
	for by := 0; by < h; by += 8 {
		for bx := 0; bx < w; bx += 8 {
			v := ink(bx, by)
			for c := range 4 {
				dcValue := 8 * (int(255-v[c]) - 128)
				diff := dcValue - pred[c]
				pred[c] = dcValue
				cat, mag := category(diff)
				bits.put(codes[cat].length, uint64(codes[cat].code)) //nolint:gosec // a code of at most 16 bits
				bits.put(cat, uint64(mag))                           //nolint:gosec // at most 11 bits
				bits.put(1, 0)
			}
		}
	}
	if pad := (8 - bits.lc) % 8; pad != 0 {
		bits.put(pad, 1<<pad-1)
	}
	for _, v := range bits.flush() {
		b = append(b, v)
		if v == 0xff {
			b = append(b, 0)
		}
	}
	return append(b, 0xff, 0xd9)
}

// code is a Huffman code: its bits and their count.
type code struct{ code, length int }

// huffmanCodes are the canonical codes of a table of counts by length,
// by symbol 0, 1, ... in order.
func huffmanCodes(counts [16]byte) []code {
	var out []code
	c := 0
	for l, n := range counts {
		for range n {
			out = append(out, code{c, l + 1})
			c++
		}
		c <<= 1
	}
	return out
}

// category is a DC difference's magnitude category and its bits.
func category(v int) (int, int) {
	a := max(v, -v)
	cat := 0
	for a>>cat != 0 {
		cat++
	}
	if v < 0 {
		v += 1<<cat - 1
	}
	return cat, v
}
