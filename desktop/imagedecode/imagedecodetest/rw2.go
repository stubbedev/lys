package imagedecodetest

import (
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// The ways an RW2 stores its raw image, by its RawFormat tag (0x002D).
const (
	RW2Bitstream = 4 // Panasonic's 14-pixel blocks of 128 bits, in rotated 16 KiB pages
	RW2Packed    = 5 // 16-byte blocks of packed samples, in rotated 16 KiB pages
	RW2Blocks    = 6 // 16-byte blocks of differences, rows in turn
	RW2Plain     = 7 // 16-byte blocks of packed samples, rows in turn
)

// RW2Options describe a Panasonic RW2 file: its model, its raw image's
// storage, bits (12 or 14), size and the values its pixels code (the
// samples, which a lossy storage quantises), its sensor borders (top,
// left, bottom, right; all 0 for none), its CFA pattern (1 RGGB, 2
// GRBG, 3 GBRG, 4 BGGR; 0 none), black levels and linearity limits (red,
// green, blue; zeros none), its white balance levels (red, green, blue;
// nil none) or red and blue balance in 256ths (RedBlue, nil none), a
// preview JPEG (nil none) and its orientation.
type RW2Options struct {
	Model                    string
	Storage, Bits            int
	W, H                     int
	Values                   []uint16
	Top, Left, Bottom, Right int
	CFA                      int
	Black, Linear            [3]uint16
	WB                       []uint16
	RedBlue                  []uint16
	Preview                  []byte
	Orientation              uint16
}

// rw2Page is the size of the pages the bitstream and packed storages
// are read in, and where each page is cut and its halves swapped.
const (
	rw2Page = 0x4000
	rw2Cut  = 0x2008
)

// RW2 is a Panasonic RW2 file as o describes it, little-endian and
// beginning IIU: IFD0 of Panasonic's own tags (its version first, which
// makes the others Panasonic's), the raw data where tag 0x0118 says,
// and the values its pixels decode to.
func RW2(o RW2Options) ([]byte, []uint16) {
	var data []byte
	decoded := slices.Clone(o.Values)
	switch o.Storage {
	case RW2Bitstream:
		data, decoded = rw2Bitstream(o)
	case RW2Packed:
		data = rw2Pages(rw2PackedBlocks(o))
	case RW2Blocks:
		data, decoded = rw2Differences(o)
	case RW2Plain:
		data = rw2PackedBlocks(o)
	default:
		panic("imagedecodetest: an RW2 storage of no coding written")
	}
	tags := []TIFFTag{
		{0x0001, 7, []float64{'0', '4', '7', '0'}},
		{0x0002, 3, []float64{float64(o.W)}},
		{0x0003, 3, []float64{float64(o.H)}},
		{0x000A, 3, []float64{float64(o.Bits)}},
		{0x000B, 3, []float64{34316}},
		{0x002D, 3, []float64{float64(o.Storage)}},
		{0x010F, 2, ascii("Panasonic")},
		{0x0110, 2, ascii(o.Model)},
	}
	if o.Right > 0 {
		tags = append(tags, TIFFTag{0x0004, 3, []float64{float64(o.Top)}}, TIFFTag{0x0005, 3, []float64{float64(o.Left)}}, TIFFTag{0x0006, 3, []float64{float64(o.Bottom)}}, TIFFTag{0x0007, 3, []float64{float64(o.Right)}})
	}
	if o.CFA > 0 {
		tags = append(tags, TIFFTag{0x0009, 3, []float64{float64(o.CFA)}})
	}
	for i := range 3 {
		if o.Linear[i] > 0 {
			tags = append(tags, TIFFTag{intconv.Must[uint16](0x000E + i), 3, []float64{float64(o.Linear[i])}})
		}
		if o.Black[i] > 0 {
			tags = append(tags, TIFFTag{intconv.Must[uint16](0x001C + i), 3, []float64{float64(o.Black[i])}})
		}
		if o.WB != nil {
			tags = append(tags, TIFFTag{intconv.Must[uint16](0x0024 + i), 3, []float64{float64(o.WB[i])}})
		}
	}
	if o.RedBlue != nil {
		tags = append(tags, TIFFTag{0x0011, 3, []float64{float64(o.RedBlue[0])}}, TIFFTag{0x0012, 3, []float64{float64(o.RedBlue[1])}})
	}
	ifd0 := &RawIFD{Orientation: o.Orientation, RW2: o.Preview, Tags: tags, Placed: []PlacedData{{0x0118, 0x0117, func(uint32) []byte { return data }}}}
	return TIFFRaw("IIU\x00", ifd0), decoded
}

// rw2Pages is data as the bitstream and packed storages lay it out: in
// pages of 16 KiB (the last padded), each stored from its cut to its
// end, then from its head to its cut.
func rw2Pages(data []byte) []byte {
	var out []byte
	for at := 0; at < len(data); at += rw2Page {
		page := make([]byte, rw2Page)
		copy(page, data[at:])
		out = append(append(out, page[rw2Cut:]...), page[:rw2Cut]...)
	}
	return out
}

// rw2PackedBlocks are o's values packed in 16-byte blocks, each of ten
// 12-bit or nine 14-bit samples, least significant bits first.
func rw2PackedBlocks(o RW2Options) []byte {
	per := 10
	if o.Bits == 14 {
		per = 9
	}
	if o.W%per != 0 {
		panic("imagedecodetest: a packed RW2 row of no whole blocks")
	}
	var out []byte
	for at := 0; at < len(o.Values); at += per {
		var block [16]byte
		for k, v := range o.Values[at : at+per] {
			for b := range o.Bits {
				bit := k*o.Bits + b
				block[bit/8] |= byte(v>>b&1) << (bit % 8)
			}
		}
		out = append(out, block[:]...)
	}
	return out
}

// rw2Writer writes the bitstream storage's bits as LibRaw's pana_data
// reads them: each read of nb bits moves back nb bits through a 16 KiB
// page whose 16-byte groups are reversed, little-endian within them, a
// new page begun where the position comes back to 0.
type rw2Writer struct {
	pages []byte
	page  [rw2Page + 2]byte
	vpos  int
	begun bool
}

func (w *rw2Writer) put(nb, v int) {
	if w.vpos == 0 {
		if w.begun {
			w.pages = append(w.pages, w.page[:rw2Page]...)
		}
		w.page, w.begun = [rw2Page + 2]byte{}, true
	}
	w.vpos = (w.vpos - nb) & 0x1ffff
	at := w.vpos>>3 ^ 0x3ff0
	for t := range nb {
		bit := w.vpos&7 + t
		w.page[at+bit/8] |= byte(v>>t&1) << (bit % 8)
	}
}

func (w *rw2Writer) flush() []byte {
	return rw2Pages(append(w.pages, w.page[:rw2Page]...))
}

// rw2Step is the value a bitstream pixel decodes to from pred by the
// 8 bits j at shift sh, as LibRaw's panasonic_load_raw decodes it.
func rw2Step(pred, j, sh int) int {
	if j == 0 {
		return pred
	}
	if pred -= 0x80 << sh; pred < 0 || sh == 4 {
		pred &= 1<<sh - 1
	}
	return pred + j<<sh
}

// rw2Nearest is the 8 bits nearest want from pred at shift sh, and the
// value they decode to.
func rw2Nearest(pred, want, sh int) (int, int) {
	bestJ, best := 0, pred
	for j := 1; j < 256; j++ {
		if v := rw2Step(pred, j, sh); abs(v-want) < abs(best-want) {
			bestJ, best = j, v
		}
	}
	return bestJ, best
}

// rw2Bitstream codes o's 12-bit values in Panasonic's bitstream: rows
// of 14-pixel blocks, each pixel's first of its parity in a block its
// value's high 8 bits and low 4, the others 8 bits stepping from the
// one before of their parity at the shift each three's 2 bits give,
// the shift chosen nearest the values. A block's first values must be
// at least 16, as a 0 high part means none. It returns the data and the
// values decoded.
func rw2Bitstream(o RW2Options) ([]byte, []uint16) {
	if o.W%14 != 0 {
		panic("imagedecodetest: a bitstream RW2 row of no whole blocks")
	}
	var w rw2Writer
	decoded := make([]uint16, len(o.Values))
	shifts := [4]int{0, 1, 2, 4}
	for row := range o.H {
		for block := 0; block < o.W; block += 14 {
			want := o.Values[row*o.W+block : row*o.W+block+14]
			var pred [2]int
			sh := 0
			for i := range 14 {
				if i%3 == 2 {
					bestR, bestErr := 0, -1
					for r, s := range shifts {
						p, e := pred, 0
						for k := i; k < min(i+3, 14); k++ {
							_, v := rw2Nearest(p[k&1], int(want[k]), s)
							p[k&1], e = v, e+abs(v-int(want[k]))
						}
						if bestErr < 0 || e < bestErr {
							bestR, bestErr = r, e
						}
					}
					w.put(2, bestR)
					sh = shifts[bestR]
				}
				if i < 2 {
					v := int(want[i])
					if v>>4 == 0 || v>>4 > 255 {
						panic("imagedecodetest: a bitstream block opening on a value of no high part")
					}
					w.put(8, v>>4)
					w.put(4, v&15)
					pred[i&1] = v
				} else {
					j, v := rw2Nearest(pred[i&1], int(want[i]), sh)
					w.put(8, j)
					pred[i&1] = v
				}
				decoded[row*o.W+block+i] = uint16(pred[i&1]) //nolint:gosec // a decoded value
			}
		}
	}
	return w.flush(), decoded
}

// rw2DiffValue is the sample a difference block's field f gives, after
// the field before of its parity left nonzero, at base b, as LibRaw's
// panasonicC6_load_raw decodes it; and the new nonzero.
func rw2DiffValue(f, nonzero, b int, bits12 bool) (int, int) {
	base, compare, spixMax, mask := 0x200, 0x2000, 0xffff, 0x3fff
	if bits12 {
		base, compare, spixMax, mask = 0x80, 0x800, 0x3fff, 0xfff
	}
	pixelBase, pmul := base<<b, 1<<b
	e := f * pmul
	if pixelBase < compare && nonzero > pixelBase {
		e += nonzero - pixelBase
	}
	return rw2DiffSample(e, spixMax, mask), e
}

// rw2DiffSample is the sample an expanded value e gives: e less 15,
// 0 below, saturated past spixMax.
func rw2DiffSample(e, spixMax, mask int) int {
	switch s := e - 15; {
	case s < 0:
		return 0
	case s <= spixMax:
		return s & spixMax
	}
	return mask
}

// rw2Differences codes o's values in the difference blocks of 11
// 14-bit or 14 12-bit pixels: each block 128 bits read from its last
// byte to its first, most significant bits first, a pixel's first of
// its parity its value plus 15 whole, the others a field scaled by the
// base each three's 2 bits give and added to what the one before left,
// the base chosen nearest the values. It returns the data and the
// values decoded.
func rw2Differences(o RW2Options) ([]byte, []uint16) {
	bits12 := o.Bits == 12
	per, first, field := 11, 14, 10
	if bits12 {
		per, first, field = 14, 12, 8
	}
	if o.W%per != 0 || o.H%16 != 0 {
		panic("imagedecodetest: a difference RW2 of no whole blocks or row groups")
	}
	decoded := make([]uint16, len(o.Values))
	spixMax, mask := 0xffff, 0x3fff
	if bits12 {
		spixMax, mask = 0x3fff, 0xfff
	}
	var out []byte
	for row := range o.H {
		for block := 0; block < o.W; block += per {
			want := o.Values[row*o.W+block : row*o.W+block+per]
			var sw bitWriter
			var nonzero [2]int
			b := 0
			for pix := range per {
				if pix%3 == 2 {
					bestR, bestErr := 0, -1
					for r := range 4 {
						s := r
						if r == 3 {
							s = 4
						}
						nz, e := nonzero, 0
						for k := pix; k < min(pix+3, per); k++ {
							v, n := rw2NearestField(nz[k%2], int(want[k]), s, field, bits12)
							nz[k%2], e = n, e+abs(v-int(want[k]))
						}
						if bestErr < 0 || e < bestErr {
							bestR, bestErr = r, e
						}
					}
					sw.put(2, uint64(bestR))
					b = bestR
					if b == 3 {
						b = 4
					}
				}
				if pix < 2 {
					e := int(want[pix]) + 15
					sw.put(first, uint64(e))
					nonzero[pix%2] = e
					decoded[row*o.W+block+pix] = uint16(rw2DiffSample(e, spixMax, mask)) //nolint:gosec // a sample
					continue
				}
				f := rw2BestField(nonzero[pix%2], int(want[pix]), b, field, bits12)
				sw.put(field, uint64(f)) //nolint:gosec // a field within its bits
				v, n := rw2DiffValue(f, nonzero[pix%2], b, bits12)
				nonzero[pix%2] = n
				decoded[row*o.W+block+pix] = uint16(v) //nolint:gosec // a sample
			}
			stream := append(sw.flush(), make([]byte, 16)...)[:16]
			slices.Reverse(stream)
			out = append(out, stream...)
		}
	}
	return out, decoded
}

// rw2BestField is the field of its bits nearest want after nonzero at
// base b.
func rw2BestField(nonzero, want, b, field int, bits12 bool) int {
	best, bestErr := 0, -1
	for f := range 1 << field {
		v, _ := rw2DiffValue(f, nonzero, b, bits12)
		if e := abs(v - want); bestErr < 0 || e < bestErr {
			best, bestErr = f, e
		}
	}
	return best
}

// rw2NearestField is the sample and new nonzero of the field nearest
// want.
func rw2NearestField(nonzero, want, b, field int, bits12 bool) (int, int) {
	return rw2DiffValue(rw2BestField(nonzero, want, b, field, bits12), nonzero, b, bits12)
}
