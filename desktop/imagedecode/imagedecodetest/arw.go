package imagedecodetest

import (
	"encoding/binary"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// The ways an ARW stores its raw image.
const (
	ARWCompressed   = iota // cRAW: 16-pixel blocks of a byte a pixel
	ARWUncompressed        // 16 bits a sample, little-endian, compression 32767
	ARWLossless            // lossless JPEG tiles, 2x2 pixels a sample, compression 7
)

// ARWOptions describe a Sony ARW file: its model, its raw image's
// storage and size, its samples (11-bit values for cRAW, which its
// encoding may round within a block of a wide range; the stored value
// otherwise), its tone curve's four knees (nil for none), its SR2
// block's black levels (RGGB), white balance (RGGB) and white level
// (each nil for none) and the key it is encrypted with, a preview JPEG
// (nil none) and IFD0's orientation.
type ARWOptions struct {
	Model       string
	Storage     int
	W, H        int
	Samples     []uint16
	Curve       []uint16
	Black, WB   []uint16
	White       []uint16
	Key         uint32
	Preview     []byte
	Orientation uint16
}

// ARW is a Sony ARW file as o describes it: IFD0 (SONY, the model, the
// preview, the SR2 private data) and its raw image in a SubIFD, an RGGB
// colour filter array.
func ARW(o ARWOptions) []byte {
	raw := &RawIFD{Tags: []TIFFTag{
		{0x00FE, 4, []float64{0}},
		{0x0100, 4, []float64{float64(o.W)}},
		{0x0101, 4, []float64{float64(o.H)}},
		{0x0106, 3, []float64{32803}},
		{0x0115, 3, []float64{1}},
		{0x828D, 3, []float64{2, 2}},
		{0x828E, 1, []float64{0, 1, 1, 2}},
	}}
	switch o.Storage {
	case ARWCompressed:
		raw.Compression = 32767
		raw.Strip = ARW2Encode(o.Samples, o.W, o.H)
		raw.Tags = append(raw.Tags, TIFFTag{0x0102, 3, []float64{8}}, TIFFTag{0x0116, 4, []float64{float64(o.H)}})
	case ARWUncompressed:
		raw.Compression = 32767
		strip := make([]byte, 0, 2*len(o.Samples))
		for _, v := range o.Samples {
			strip = binary.LittleEndian.AppendUint16(strip, v)
		}
		raw.Strip = strip
		raw.Tags = append(raw.Tags, TIFFTag{0x0102, 3, []float64{14}}, TIFFTag{0x0116, 4, []float64{float64(o.H)}})
	case ARWLossless:
		raw.Compression = 7
		raw.Tiled = true
		const tile = 32
		for ty := 0; ty < o.H; ty += tile {
			for tx := 0; tx < o.W; tx += tile {
				var quads []uint16
				for r := 0; r < tile; r += 2 {
					for c := 0; c < tile; c += 2 {
						for k := range 4 {
							x, y := tx+c+k%2, ty+r+k/2
							v := uint16(0)
							if x < o.W && y < o.H {
								v = o.Samples[y*o.W+x]
							}
							quads = append(quads, v)
						}
					}
				}
				raw.Segments = append(raw.Segments, LJ92(quads, tile/2, tile/2, 4, 14))
			}
		}
		raw.Tags = append(raw.Tags, TIFFTag{0x0102, 3, []float64{14}}, TIFFTag{0x0142, 4, []float64{tile}}, TIFFTag{0x0143, 4, []float64{tile}})
	}
	if o.Curve != nil {
		raw.Tags = append(raw.Tags, TIFFTag{0x7010, 3, u16s(o.Curve)})
	}
	ifd0 := &RawIFD{Orientation: o.Orientation, JPEG: o.Preview, Sub: []*RawIFD{raw}, Tags: []TIFFTag{
		{0x010F, 2, ascii("SONY")},
		{0x0110, 2, ascii(o.Model)},
	}}
	var sr2 []TIFFTag
	for _, t := range []struct {
		tag uint16
		v   []uint16
	}{{0x7310, o.Black}, {0x7313, o.WB}, {0x787F, o.White}} {
		if t.v != nil {
			sr2 = append(sr2, TIFFTag{t.tag, 3, u16s(t.v)})
		}
	}
	if sr2 != nil {
		key := o.Key
		ifd0.Pointers = []IFDPointer{{0xC634, &RawIFD{
			Tags: []TIFFTag{{0x7221, 4, []float64{float64(key)}}},
			Placed: []PlacedData{{0x7200, 0x7201, func(off uint32) []byte {
				return SonyEncrypt(sr2Block(sr2, off), key)
			}}},
		}}}
	}
	return TIFFRaw("II*\x00", ifd0)
}

// sr2Block is an IFD of tags, little-endian, its values past four bytes
// after it, its offsets the file's for a block at off, padded to whole
// 32-bit words.
func sr2Block(tags []TIFFTag, off uint32) []byte {
	b := binary.LittleEndian.AppendUint16(nil, intconv.Must[uint16](len(tags)))
	dataAt := 2 + 12*len(tags) + 4
	var data []byte
	for _, t := range tags {
		b = binary.LittleEndian.AppendUint16(b, t.Tag)
		b = binary.LittleEndian.AppendUint16(b, 3)
		b = binary.LittleEndian.AppendUint32(b, intconv.Must[uint32](len(t.Values)))
		var v []byte
		for _, x := range t.Values {
			v = binary.LittleEndian.AppendUint16(v, uint16(x))
		}
		if len(v) <= 4 {
			b = append(b, append(v, make([]byte, 4-len(v))...)...)
			continue
		}
		b = binary.LittleEndian.AppendUint32(b, off+intconv.Must[uint32](dataAt+len(data)))
		data = append(data, v...)
	}
	b = append(b, 0, 0, 0, 0)
	b = append(b, data...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// SonyEncrypt is data, whole 32-bit words, encrypted (or decrypted) with
// Sony's SR2 key stream seeded by key.
func SonyEncrypt(data []byte, key uint32) []byte {
	var pad [128]uint32
	for p := range 4 {
		key = key*48828125 + 1
		pad[p] = key
	}
	pad[3] = pad[3]<<1 | (pad[0]^pad[2])>>31
	for p := 4; p < 127; p++ {
		pad[p] = (pad[p-4]^pad[p-2])<<1 | (pad[p-3]^pad[p-1])>>31
	}
	out := slices.Clone(data)
	for i, p := 0, 127; i+4 <= len(out); i, p = i+4, p+1 {
		pad[p&127] = pad[(p+1)&127] ^ pad[(p+65)&127]
		binary.BigEndian.PutUint32(out[i:], binary.BigEndian.Uint32(out[i:])^pad[p&127])
	}
	return out
}

// ARW2Encode is samples (11-bit, w x h) as cRAW rows: in each run of 32
// columns a block of the even columns' 16 values, then one of the odd
// columns', each its largest and smallest value and their places, and
// the others as 7-bit steps above the smallest, shifted down by as many
// bits as fit the block's range. Columns past the last whole run are
// left 0.
func ARW2Encode(samples []uint16, w, h int) []byte {
	out := make([]byte, w*h)
	for row := range h {
		line := out[row*w : (row+1)*w]
		b := 0
		for base := 0; base+32 <= w; base += 32 {
			for odd := range 2 {
				var vals [16]int
				for i := range vals {
					vals[i] = int(samples[row*w+base+odd+2*i] & 0x7ff)
				}
				encodeARW2Block(line[b:b+16], vals)
				b += 16
			}
		}
	}
	return out
}

// encodeARW2Block writes one 16-byte cRAW block of vals.
func encodeARW2Block(block []byte, vals [16]int) {
	imax, imin := 0, 0
	for i, v := range vals {
		if v > vals[imax] {
			imax = i
		}
		if v < vals[imin] {
			imin = i
		}
	}
	if imin == imax {
		imin = (imax + 1) % 16
	}
	top, bottom := vals[imax], vals[imin]
	shift := 0
	for shift < 4 && 0x80<<shift <= top-bottom {
		shift++
	}
	bits := make([]byte, 17)
	word := intconv.Must[uint32](top | bottom<<11 | imax<<22 | imin<<26)
	binary.LittleEndian.PutUint32(bits, word)
	bit := 30
	for i, v := range vals {
		if i == imax || i == imin {
			continue
		}
		step := min((v-bottom)>>shift, 0x7f)
		for k := range 7 {
			if step>>k&1 == 1 {
				bits[(bit+k)>>3] |= 1 << ((bit + k) & 7)
			}
		}
		bit += 7
	}
	copy(block, bits[:16])
}

func u16s(v []uint16) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = float64(x)
	}
	return out
}

func ascii(s string) []float64 {
	out := make([]float64, 0, len(s)+1)
	for _, c := range []byte(s) {
		out = append(out, float64(c))
	}
	return append(out, 0)
}
