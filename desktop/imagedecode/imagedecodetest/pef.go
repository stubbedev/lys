package imagedecodetest

import (
	"encoding/binary"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
)

// The ways a PEF stores its raw image.
const (
	PEFHuffman  = iota // Pentax's Huffman-coded differences (compression 65535)
	PEFPacked          // 12-bit samples packed most significant bits first, rows whole bytes
	PEFUnpacked        // 16 bits a sample, the file's byte order
)

// The heads of a Pentax maker note: "AOC" and its byte order, offsets
// the file's; or "PENTAX " and its byte order, offsets the note's own.
const (
	PEFNoteAOC = iota
	PEFNotePentax
)

// PEFTree is the Huffman tree of Pentax's coding the encoder writes into
// the maker note: the count of codes of each length, then the symbols
// (the differences' lengths), dcraw's 12-bit tree with its last code
// split for the lengths 13 and 14.
var PEFTree = [31]byte{0, 2, 3, 1, 1, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 3, 4, 2, 5, 1, 6, 0, 7, 8, 9, 10, 11, 12, 13, 14}

// PEFOptions describe a Pentax PEF file: its maker and model (as EXIF
// names them, "PENTAX Corporation" and "PENTAX K-5"), its maker note's
// head and camera id (0 none), its raw image's storage, size, bits and
// samples, its maker note's black levels and white balance (RGGB; nil
// none), its CFA pattern (nil none), a preview JPEG (nil none) and
// IFD0's orientation.
type PEFOptions struct {
	Make, Model string
	Note        int
	ID          uint32
	Storage     int
	W, H, Bits  int
	Values      []uint16
	Black, WB   []uint16
	CFA         []byte
	Preview     []byte
	Orientation uint16
}

// PEF is a Pentax PEF file as o describes it, big-endian: IFD0 is the
// raw image (Make, Model, CFA pattern, the preview), its Exif IFD's
// maker note holding the camera id, black levels, white balance and,
// for the Huffman storage, its tree.
func PEF(o PEFOptions) []byte {
	bo := binary.BigEndian
	tags := []TIFFTag{
		{0x00FE, 4, []float64{0}},
		{0x0100, 4, []float64{float64(o.W)}},
		{0x0101, 4, []float64{float64(o.H)}},
		{0x0102, 3, []float64{float64(o.Bits)}},
		{0x0106, 3, []float64{32803}},
		{0x010F, 2, ascii(o.Make)},
		{0x0110, 2, ascii(o.Model)},
		{0x0115, 3, []float64{1}},
	}
	if o.CFA != nil {
		tags = append(tags, TIFFTag{0x828D, 3, []float64{2, 2}}, TIFFTag{0x828E, 1, byteValues(o.CFA)})
	}
	var note []noteTag
	shorts := func(v []uint16) []byte {
		var b []byte
		for _, x := range v {
			b = bo.AppendUint16(b, x)
		}
		return b
	}
	if o.ID != 0 {
		note = append(note, noteTag{0x0005, 4, bo.AppendUint32(nil, o.ID)})
	}
	if o.Black != nil {
		note = append(note, noteTag{0x0200, 3, shorts(o.Black)})
	}
	if o.WB != nil {
		note = append(note, noteTag{0x0201, 3, shorts(o.WB)})
	}
	raw := &RawIFD{Orientation: o.Orientation, JPEG: o.Preview, Tags: tags}
	switch o.Storage {
	case PEFHuffman:
		raw.Compression = 65535
		raw.Strip = PentaxEncode(o)
		note = append(note, noteTag{0x0220, 7, pentaxTable()})
	case PEFPacked:
		raw.Compression = 1
		var w bitWriter
		pad := (8 - o.W*12%8) % 8
		for row := range o.H {
			for _, v := range o.Values[row*o.W : (row+1)*o.W] {
				w.put(12, uint64(v))
			}
			w.put(pad, 0)
		}
		raw.Strip = w.flush()
	case PEFUnpacked:
		raw.Compression = 1
		raw.Strip = shorts(o.Values)
	}
	exif := &RawIFD{}
	switch o.Note {
	case PEFNoteAOC:
		var ifdTags []TIFFTag
		for _, t := range note {
			ifdTags = append(ifdTags, noteTIFFTag(t))
		}
		exif.MakerNotes = []MakerNote{{0x927C, &RawIFD{Tags: ifdTags, Prefix: []byte("AOC\x00MM")}}}
	case PEFNotePentax:
		const head = 10
		ifd := noteIFD(bo, note, head+2+12*len(note)+4)
		exif.Tags = []TIFFTag{{0x927C, 7, byteValues(append([]byte("PENTAX \x00MM"), ifd...))}}
	}
	raw.Pointers = []IFDPointer{{0x8769, exif}}
	return TIFFRaw("MM\x00*", raw)
}

// noteTIFFTag is a maker note tag as a TIFFTag of the writer, its value
// bytes as BYTEs of its type's count.
func noteTIFFTag(t noteTag) TIFFTag {
	bo := binary.BigEndian
	var v []float64
	switch t.typ {
	case 3:
		for i := 0; i < len(t.value); i += 2 {
			v = append(v, float64(bo.Uint16(t.value[i:])))
		}
	case 4:
		for i := 0; i < len(t.value); i += 4 {
			v = append(v, float64(bo.Uint32(t.value[i:])))
		}
	default:
		v = byteValues(t.value)
	}
	return TIFFTag{t.tag, t.typ, v}
}

// pentaxCodes are PEFTree's symbols' codes and lengths, canonical.
func pentaxCodes() ([15]int, [15]int) {
	var codes, lengths [15]int
	code, k := 0, 16
	for l := 1; l <= 16; l++ {
		for range PEFTree[l-1] {
			codes[PEFTree[k]], lengths[PEFTree[k]] = code, l
			code++
			k++
		}
		code <<= 1
	}
	return codes, lengths
}

// pentaxTable is the maker note's tree (tag 0x0220) as LibRaw reads it:
// a SHORT whose value plus 12, modulo 16, is how many symbols there are,
// 12 bytes, each symbol's code aligned to 12 bits (SHORTs), then each
// one's length (BYTEs).
func pentaxTable() []byte {
	bo := binary.BigEndian
	codes, lengths := pentaxCodes()
	b := bo.AppendUint16(nil, intconv.Must[uint16]((len(codes)-12)&15))
	b = append(b, make([]byte, 12)...)
	for c := range codes {
		b = bo.AppendUint16(b, intconv.Must[uint16](codes[c]<<(12-lengths[c])))
	}
	for _, l := range lengths {
		b = append(b, intconv.Must[byte](l))
	}
	return b
}

// PentaxEncode codes o's values in Pentax's Huffman coding: each row's
// first two predicted from the row of the same parity above (0 first),
// the others from two to the left, each difference its length's code
// then its bits (a negative one less one, in its length), most
// significant bits first, no byte stuffed; padded with as many bytes as
// a decoder may read ahead.
func PentaxEncode(o PEFOptions) []byte {
	codes, lengths := pentaxCodes()
	var w bitWriter
	var vpred [2][2]int
	var hpred [2]int
	for row := range o.H {
		for col := range o.W {
			pred := hpred[col&1]
			if col < 2 {
				pred = vpred[row&1][col]
			}
			v := int(o.Values[row*o.W+col])
			diff := v - pred
			n := bits.Len(uint(abs(diff)))
			w.put(lengths[n], uint64(codes[n])) //nolint:gosec // a code
			bitsOf := diff
			if diff < 0 {
				bitsOf = diff + 1<<n - 1
			}
			w.put(n, uint64(bitsOf)) //nolint:gosec // non-negative within n bits
			hpred[col&1] = v
			if col < 2 {
				vpred[row&1][col] = v
			}
		}
	}
	return append(w.flush(), make([]byte, 8)...)
}
