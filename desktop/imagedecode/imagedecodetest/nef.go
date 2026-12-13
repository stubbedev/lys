package imagedecodetest

import (
	"encoding/binary"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
)

// The ways a NEF stores its raw image.
const (
	NEFLossless     = iota // Nikon's Huffman-coded differences, no curve
	NEFLossy               // the same through a curve, its trees split at a row
	NEFUncompressed        // 16 bits a sample, the file's byte order
)

// NEFTrees are Nikon's Huffman trees as dcraw gives them, each the count
// of its codes of each length then its symbols, padded with zeros to 32
// bytes as dcraw's are (the 12-bit lossy tree's last code is a 0 of the
// padding): 12-bit lossy, the same after the split, 12-bit lossless,
// then the three of 14 bits.
var NEFTrees = [6][32]byte{
	{0, 1, 5, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 0, 5, 4, 3, 6, 2, 7, 1, 0, 8, 9, 11, 10, 12},
	{0, 1, 5, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 0, 0x39, 0x5a, 0x38, 0x27, 0x16, 5, 4, 3, 2, 1, 0, 11, 12, 12},
	{0, 1, 4, 2, 3, 1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 4, 6, 3, 7, 2, 8, 1, 9, 0, 10, 11, 12},
	{0, 1, 4, 3, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 0, 5, 6, 4, 7, 8, 3, 9, 2, 1, 0, 10, 11, 12, 13, 14},
	{0, 1, 5, 1, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 8, 0x5c, 0x4b, 0x3a, 0x29, 7, 6, 5, 4, 3, 2, 1, 0, 13, 14},
	{0, 1, 4, 2, 2, 3, 1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 7, 6, 8, 5, 9, 4, 10, 3, 11, 12, 2, 0, 1, 13, 14},
}

// NEFOptions describe a Nikon NEF file: its model (as EXIF names it,
// "NIKON D850"), its raw image's storage, size and bits, the values its
// pixels code (curve indices for the compressed storages, samples for
// the uncompressed), the predictors its rows start from, the lossy
// curve's points and the row its trees split at, its maker note's black
// levels (RGGB) and red and blue white balance (each nil for none), its
// CFA pattern, a preview JPEG (nil none) and IFD0's orientation.
type NEFOptions struct {
	Model       string
	Storage     int
	W, H, Bits  int
	Values      []uint16
	Start       [4]uint16
	Curve       []uint16
	Split       int
	Black       []uint16
	WB          []float64
	CFA         [4]byte
	Preview     []byte
	Orientation uint16
}

// NEF is a Nikon NEF file as o describes it, big-endian: IFD0 (NIKON
// CORPORATION, the model, the preview, the Exif IFD and its maker note)
// and the raw image in a SubIFD; and the values its pixels decode to
// before the curve, which a lossy coding quantises past the split.
func NEF(o NEFOptions) ([]byte, []uint16) {
	bo := binary.BigEndian
	raw := &RawIFD{Tags: []TIFFTag{
		{0x00FE, 4, []float64{0}},
		{0x0100, 4, []float64{float64(o.W)}},
		{0x0101, 4, []float64{float64(o.H)}},
		{0x0102, 3, []float64{float64(o.Bits)}},
		{0x0106, 3, []float64{32803}},
		{0x0115, 3, []float64{1}},
		{0x828D, 3, []float64{2, 2}},
		{0x828E, 1, []float64{float64(o.CFA[0]), float64(o.CFA[1]), float64(o.CFA[2]), float64(o.CFA[3])}},
	}}
	decoded := o.Values
	switch o.Storage {
	case NEFUncompressed:
		raw.Compression = 1
		strip := make([]byte, 0, 2*len(o.Values))
		for _, v := range o.Values {
			strip = bo.AppendUint16(strip, v)
		}
		raw.Strip = strip
	default:
		raw.Compression = 34713
		raw.Strip, decoded = NikonEncode(o)
	}
	var note []nikonTag
	if o.WB != nil {
		note = append(note, nikonTag{0x000C, 5, rationals(bo, []float64{o.WB[0], o.WB[1], 1, 1})})
	}
	if o.Black != nil {
		var b []byte
		for _, v := range o.Black {
			b = bo.AppendUint16(b, v)
		}
		note = append(note, nikonTag{0x003D, 3, b})
	}
	if o.Storage != NEFUncompressed {
		note = append(note, nikonTag{0x0096, 7, nikonMeta(o)})
	}
	exifIFD := &RawIFD{Tags: []TIFFTag{{0x927C, 7, byteValues(nikonMakerNote(note))}}}
	ifd0 := &RawIFD{Orientation: o.Orientation, JPEG: o.Preview, Sub: []*RawIFD{raw}, Pointers: []IFDPointer{{0x8769, exifIFD}}, Tags: []TIFFTag{
		{0x010F, 2, ascii("NIKON CORPORATION")},
		{0x0110, 2, ascii(o.Model)},
	}}
	return TIFFRaw("MM\x00*", ifd0), decoded
}

// nikonVersion is the linearisation data's version: lossless (0x46) or
// lossy with a curve (0x44 0x20).
func nikonVersion(o NEFOptions) (byte, byte) {
	if o.Storage == NEFLossy {
		return 0x44, 0x20
	}
	return 0x46, 0x30
}

// nikonSplitAt is where the linearisation data holds the split row.
const nikonSplitAt = 562

// nikonMeta is the maker note's linearisation data (tag 0x0096): its
// version, the rows' starting predictors, and for a lossy coding the
// curve's points and the split row.
func nikonMeta(o NEFOptions) []byte {
	bo := binary.BigEndian
	v0, v1 := nikonVersion(o)
	b := []byte{v0, v1}
	for _, p := range o.Start {
		b = bo.AppendUint16(b, p)
	}
	b = bo.AppendUint16(b, intconv.Must[uint16](len(o.Curve)))
	for _, p := range o.Curve {
		b = bo.AppendUint16(b, p)
	}
	for len(b) < nikonSplitAt+2 {
		b = append(b, 0)
	}
	bo.PutUint16(b[nikonSplitAt:], intconv.Must[uint16](o.Split))
	return b
}

// nikonTag is a tag of the maker note's IFD and its value bytes.
type nikonTag struct {
	tag, typ uint16
	value    []byte
}

// nikonMakerNote is Nikon's maker note: "Nikon", its version, and a
// big-endian TIFF of its own whose offsets count from that TIFF's head.
func nikonMakerNote(tags []nikonTag) []byte {
	bo := binary.BigEndian
	tiff := []byte("MM\x00*\x00\x00\x00\x08")
	ifd := bo.AppendUint16(nil, intconv.Must[uint16](len(tags)))
	dataAt := 8 + 2 + 12*len(tags) + 4
	var data []byte
	for _, t := range tags {
		size := map[uint16]int{3: 2, 5: 8, 7: 1}[t.typ]
		ifd = bo.AppendUint16(ifd, t.tag)
		ifd = bo.AppendUint16(ifd, t.typ)
		ifd = bo.AppendUint32(ifd, intconv.Must[uint32](len(t.value)/size))
		if len(t.value) <= 4 {
			ifd = append(ifd, append(t.value, make([]byte, 4-len(t.value))...)...)
			continue
		}
		ifd = bo.AppendUint32(ifd, intconv.Must[uint32](dataAt+len(data)))
		data = append(data, t.value...)
		if len(data)%2 == 1 {
			data = append(data, 0)
		}
	}
	ifd = append(ifd, 0, 0, 0, 0)
	return append(append([]byte("Nikon\x00\x02\x10\x00\x00"), tiff...), append(ifd, data...)...)
}

func rationals(bo binary.AppendByteOrder, v []float64) []byte {
	var b []byte
	for _, x := range v {
		b = bo.AppendUint32(b, intconv.Must[uint32](int(x*1000000)))
		b = bo.AppendUint32(b, 1000000)
	}
	return b
}

func byteValues(b []byte) []float64 {
	out := make([]float64, len(b))
	for i, c := range b {
		out[i] = float64(c)
	}
	return out
}

// nikonCode is a symbol's Huffman code and length.
type nikonCode struct{ code, length int }

// nikonCodes are a tree's symbols' codes, canonical as JPEG's.
func nikonCodes(tree [32]byte) map[byte]nikonCode {
	codes := map[byte]nikonCode{}
	code, k := 0, 16
	for l := 1; l <= 16; l++ {
		for range tree[l-1] {
			if _, ok := codes[tree[k]]; !ok {
				codes[tree[k]] = nikonCode{code, l}
			}
			code++
			k++
		}
		code <<= 1
	}
	return codes
}

// nikonDiff is the difference a symbol and its bits decode to, as
// dcraw's nikon_load_raw decodes it.
func nikonDiff(sym byte, v int) int {
	n, shl := int(sym&15), int(sym>>4)
	if n == 0 {
		return 0
	}
	diff := ((v << 1) + 1) << shl >> 1
	if diff&(1<<(n-1)) == 0 {
		diff -= 1<<n - 1
		if shl > 0 {
			diff--
		}
	}
	return diff
}

// NikonEncode codes o's values in Nikon's Huffman coding, no byte
// stuffed after 0xff, the strip padded with as many bytes as a decoder
// may read ahead: each row's
// first two predicted from the row of the same parity above (o.Start
// first), the others from two to the left; each difference by the
// symbol and bits of the current tree (the lossy tree after the split)
// decoding nearest to it. It returns the strip and the values decoded.
func NikonEncode(o NEFOptions) ([]byte, []uint16) {
	tree := 0
	if o.Storage == NEFLossless {
		tree = 2
	}
	if o.Bits == 14 {
		tree += 3
	}
	codes := nikonCodes(NEFTrees[tree])
	symbols := NEFTrees[tree][16:]
	decoded := make([]uint16, len(o.Values))
	var w bitWriter
	vpred := [2][2]int{{int(o.Start[0]), int(o.Start[1])}, {int(o.Start[2]), int(o.Start[3])}}
	var hpred [2]int
	for row := range o.H {
		if o.Storage == NEFLossy && o.Split > 0 && row == o.Split {
			codes = nikonCodes(NEFTrees[tree+1])
			symbols = NEFTrees[tree+1][16:]
		}
		for col := range o.W {
			pred := hpred[col&1]
			if col < 2 {
				pred = vpred[row&1][col]
			}
			want := int(o.Values[row*o.W+col]) - pred
			bestSym, bestV, bestDiff := nikonSymbol(symbols, want)
			c := codes[bestSym]
			w.put(c.length, intconv.Must[uint64](c.code))
			n, shl := int(bestSym&15), int(bestSym>>4)
			w.put(n-shl, intconv.Must[uint64](bestV))
			got := (pred + bestDiff) & 0xffff
			hpred[col&1] = got
			if col < 2 {
				vpred[row&1][col] = got
			}
			decoded[row*o.W+col] = uint16(got)
		}
	}
	return append(w.flush(), make([]byte, 8)...), decoded
}

// nikonSymbol is the symbol, its bits and the difference they decode to
// nearest want: exactly by the symbol of want's length where the tree
// has it, else the nearest any symbol of the tree decodes to.
func nikonSymbol(symbols []byte, want int) (byte, int, int) {
	n := bits.Len(uint(abs(want)))
	for _, sym := range symbols {
		if int(sym) == n {
			v := want
			if want < 0 {
				v = want + 1<<n - 1
			}
			return sym, v, want
		}
	}
	bestSym, bestV, bestDiff := byte(0), 0, 0
	found := false
	for _, sym := range symbols {
		vbits := int(sym&15) - int(sym>>4)
		for v := range 1 << max(vbits, 0) {
			if d := nikonDiff(sym, v); !found || abs(d-want) < abs(bestDiff-want) {
				bestSym, bestV, bestDiff, found = sym, v, d, true
			}
		}
	}
	return bestSym, bestV, bestDiff
}
