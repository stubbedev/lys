package confined

import (
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The tags of a Panasonic RW2 file's IFD0 read to develop its raw
// image, Panasonic's own once its version tag comes first: the raw
// image's size, its sensor borders (left, bottom, right), CFA pattern,
// bits, linearity limits (red, green, blue), red and blue balance, black
// levels (red, green, blue), white balance levels (red, green, blue),
// storage and where its data begins.
const (
	tagPanaVersion   = 0x0001
	tagPanaWidth     = 0x0002
	tagPanaHeight    = 0x0003
	tagPanaLeft      = 0x0005
	tagPanaBottom    = 0x0006
	tagPanaRight     = 0x0007
	tagPanaCFA       = 0x0009
	tagPanaBits      = 0x000A
	tagPanaLinear    = 0x000E
	tagPanaRed       = 0x0011
	tagPanaBlue      = 0x0012
	tagPanaBlack     = 0x001C
	tagPanaWBLevels  = 0x0024
	tagPanaFormat    = 0x002D
	tagPanaRawOffset = 0x0118
)

// The storages of an RW2's raw image, by its RawFormat tag: Panasonic's
// 128-bit blocks of 14 pixels (the black levels it gives 15 short), 16
// bytes of packed samples, both in rotated pages; 16 bytes of
// differences and 16 bytes of packed samples, rows in turn, in groups
// of 16; and the coding of the DC-GH6's, which lys does not read.
const (
	panaBitstream = 4
	panaPacked    = 5
	panaBlocks    = 6
	panaPlain     = 7
	panaCoded     = 8
)

// The pages the bitstream and packed storages are read in: their size,
// where each is cut (its part from the cut to its end stored first),
// and the position its bits are read back from.
const (
	panaPage    = 0x4000
	panaCut     = 0x2008
	panaBitMask = 0x1ffff
	panaGroups  = 0x3ff0
	panaRows    = 16
)

// panaPatterns are the CFA patterns Panasonic's CFA tag names, from its
// value less one: RGGB, GRBG, GBRG and BGGR.
var panaPatterns = [4][]int{{0, 1, 1, 2}, {1, 0, 2, 1}, {1, 2, 0, 1}, {2, 1, 1, 0}}

// panasonicSource is a Panasonic RW2 file's raw image: its IFD0 and its
// model as LibRaw names it.
type panasonicSource struct {
	t     rawTIFF
	ifd0  map[uint16]ifdEntry
	model string
}

// panasonicSource is an RW2's raw image; ErrUnsupported for a Panasonic
// file whose IFD0 is not Panasonic's own (no version of 4 bytes first).
func (t rawTIFF) panasonicSource(ifd0 map[uint16]ifdEntry) (rawSource, error) {
	if e, ok := ifd0[tagPanaVersion]; !ok || e.count != 4 {
		return nil, fmt.Errorf("%w: a Panasonic file of no RW2 IFD", ErrUnsupported)
	}
	return panasonicSource{t: t, ifd0: ifd0, model: libraw.NormalizedModel("Panasonic", t.text(ifd0, tagModel))}, nil
}

// value is IFD0's first value of tag, 0 for none.
func (s panasonicSource) value(tag uint16) int {
	v, _ := s.t.first(s.ifd0, tag)
	return int(v)
}

// rawSize is the raw image's size, its tags'.
func (s panasonicSource) rawSize() (int, int, error) {
	w, h := s.value(tagPanaWidth), s.value(tagPanaHeight)
	if w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("%w: a Panasonic raw image of no size", ErrDamaged)
	}
	return w, h, nil
}

// area is LibRaw's visible area: as wide as the left and right sensor
// borders add up to (the raw image's width where they are none), as
// high as the bottom border and 12 rows (at most the raw image's
// height), moved and grown by the margins of its raw size, its left and
// top made even by a column and a row less.
func (s panasonicSource) area() (image.Rectangle, error) {
	rawW, rawH, err := s.rawSize()
	if err != nil {
		return image.Rectangle{}, err
	}
	w, h := rawW, rawH
	_, hasLeft := s.ifd0[tagPanaLeft]
	_, hasRight := s.ifd0[tagPanaRight]
	if hasLeft || hasRight {
		w = s.value(tagPanaLeft) + s.value(tagPanaRight)
	}
	if _, ok := s.ifd0[tagPanaBottom]; ok {
		h = min(s.value(tagPanaBottom)+12, rawH)
	}
	left, top := 0, 0
	if m, ok := libraw.PanasonicMarginOf(rawW, rawH); ok {
		left, top, w, h = m.Left, m.Top, w+m.Width, h+m.Height
	}
	if top%2 == 1 {
		top, h = top+1, h-1
	}
	if left%2 == 1 {
		left, w = left+1, w-1
	}
	r := image.Rect(left, top, left+w, top+h)
	if r.Empty() || !r.In(image.Rect(0, 0, rawW, rawH)) {
		return image.Rectangle{}, fmt.Errorf("%w: a visible area %v of a %dx%d raw image", ErrDamaged, r, rawW, rawH)
	}
	return r, nil
}

func (s panasonicSource) size() (image.Point, error) {
	r, err := s.area()
	return r.Size(), err
}

// develop develops the raw image: its samples less their black levels
// (the file's, else the colour table's), scaled to its white level,
// through its CFA pattern, white balanced as shot, through the camera's
// matrix of LibRaw's colour table to sRGB, cropped to LibRaw's visible
// area, turned as IFD0 says. A camera the table does not list is
// ErrUnsupported.
func (s panasonicSource) develop(maxPixels int) (image.Image, error) {
	cam, ok := libraw.Lookup("Panasonic", s.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Panasonic %q", ErrUnsupported, s.model)
	}
	area, err := s.area()
	if err != nil {
		return nil, err
	}
	raw, err := s.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	levels, err := s.levels(cam)
	if err != nil {
		return nil, err
	}
	c := s.cfa(raw.w, raw.h)
	plane, err := levels.linearize(raw, c)
	if err != nil {
		return nil, err
	}
	wb, asShot := s.balance()
	return developCamera(plane, c, cam, wb, asShot, area, orientationOf(s.t, s.ifd0))
}

// cfa is the CFA pattern the CFA tag names (GBRG where it names none),
// as LibRaw takes it: of the sensor, which the visible area's even
// origin keeps; the DC-LX100M2's 3 of its 4816x3568 raw image read as 4.
func (s panasonicSource) cfa(w, h int) cfa {
	v := s.value(tagPanaCFA)
	if v == 3 && w == 4816 && h == 3568 && s.t.text(s.ifd0, tagModel) == "DC-LX100M2" {
		v = 4
	}
	i := 2
	if v != 0 {
		i = (v - 1) & 3
	}
	return cfa{rows: 2, cols: 2, colour: panaPatterns[i]}
}

// bits are the raw image's bits as its tag gives them, within 8 to 16.
func (s panasonicSource) bits() int { return min(max(s.value(tagPanaBits), 8), 16) }

// levels are the raw image's levels by its storage. Of the differences
// and plain storages: the black levels the file gives, and the highest
// linearity limit (16383 read as 16319 and 4095 as 4079) as white. Of
// the others: the black levels the file gives where it gives all three
// (15 more for the bitstream), else the colour table's (its magnitude
// where it is negative); the colour table's white, else full scale for
// the bits (12 where they are not 12 to 14).
func (s panasonicSource) levels(cam libraw.Camera) (rawLevels, error) {
	var black [3]int
	for i := range black {
		black[i] = s.value(tagPanaBlack + uint16(i))
	}
	format := s.value(tagPanaFormat)
	var l rawLevels
	if format == panaBlocks || format == panaPlain {
		top := 0
		for i := range 3 {
			v := s.value(tagPanaLinear + uint16(i))
			switch v {
			case 16383:
				v -= 64
			case 4095:
				v -= 16
			}
			top = max(top, v)
		}
		if top == 0 {
			return rawLevels{}, fmt.Errorf("%w: a Panasonic raw image of no linearity limits", ErrDamaged)
		}
		l.white = float64(top)
		l.black = [4]float64{float64(black[0]), float64(black[1]), float64(black[1]), float64(black[2])}
		return l, nil
	}
	bits := s.bits()
	if bits < 12 || bits > 14 {
		bits = 12
	}
	l.white = float64(int(1)<<bits - 1)
	if cam.Maximum > 0 {
		l.white = float64(cam.Maximum)
	}
	switch {
	case black[0] > 0 && black[1] > 0 && black[2] > 0:
		add := 0
		if format == panaBitstream {
			add = 15
		}
		l.black = [4]float64{float64(black[0] + add), float64(black[1] + add), float64(black[1] + add), float64(black[2] + add)}
	case cam.Black != 0:
		b := float64(max(cam.Black, -cam.Black))
		l.black = [4]float64{b, b, b, b}
	}
	return l, nil
}

// balance is the white balance as shot: the white balance levels (red,
// green and blue), else the red and blue balance in 256ths of green;
// false for none.
func (s panasonicSource) balance() ([3]float64, bool) {
	wb := [3]float64{float64(s.value(tagPanaRed)) / 256, 1, float64(s.value(tagPanaBlue)) / 256}
	for i := range 3 {
		if _, ok := s.ifd0[tagPanaWBLevels+uint16(i)]; ok {
			wb[i] = float64(s.value(tagPanaWBLevels + uint16(i)))
		}
	}
	if wb[0] > 0 && wb[1] > 0 && wb[2] > 0 {
		return wb, true
	}
	return [3]float64{}, false
}

// samples reads the raw image by its storage, its data from where tag
// 0x0118 says to the file's end; the coding of the DC-GH6's, and packed
// samples of other than 12 or 14 bits, are ErrUnsupported.
func (s panasonicSource) samples(maxPixels int) (dngRaw, error) {
	w, h, err := s.rawSize()
	if err != nil {
		return dngRaw{}, err
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return dngRaw{}, err
	}
	e, ok := s.ifd0[tagPanaRawOffset]
	if !ok || e.typ != 4 {
		return dngRaw{}, fmt.Errorf("%w: a Panasonic raw image of no RW2 data offset", ErrUnsupported)
	}
	off := uint64(s.t.bo.Uint32(e.raw))
	if off > uint64(len(s.t.b)) {
		return dngRaw{}, fmt.Errorf("%w: Panasonic raw data at %d past the file", ErrDamaged, off)
	}
	data := s.t.b[off:]
	size := s.value(tagStripCounts)
	raw := dngRaw{w: w, h: h, spp: 1, samples: make([]uint16, w*h)}
	bits := s.bits()
	switch format := s.value(tagPanaFormat); format {
	case panaPacked:
		if bits != 12 && bits != 14 {
			return dngRaw{}, fmt.Errorf("%w: packed Panasonic samples of %d bits", ErrUnsupported, bits)
		}
		return raw, decodePanaPacked(raw, data, bits)
	case panaBlocks:
		if size == 0 {
			size = len(data)
		}
		return raw, decodePanaBlocks(raw, data, size, bits == 12)
	case panaPlain:
		if bits != 12 && bits != 14 {
			return dngRaw{}, fmt.Errorf("%w: plain Panasonic samples of %d bits", ErrUnsupported, bits)
		}
		return raw, decodePanaPlain(raw, data, size, bits)
	case panaCoded:
		return dngRaw{}, fmt.Errorf("%w: a Panasonic raw image of storage %d", ErrUnsupported, format)
	}
	return raw, decodePanaBitstream(raw, data)
}

// panaPages reads the bitstream and packed storages' pages: each 16 KiB
// of data, its first part the page from its cut to its end, then its
// head.
type panaPages struct {
	data []byte
	at   int
	page [panaPage + 2]byte
}

// next reads the next page; data cut short of it is damaged.
func (p *panaPages) next() error {
	if len(p.data)-p.at < panaPage {
		return fmt.Errorf("%w: Panasonic raw data cut short of a page at %d", ErrDamaged, p.at)
	}
	copy(p.page[panaCut:panaPage], p.data[p.at:])
	copy(p.page[:panaCut], p.data[p.at+panaPage-panaCut:])
	p.at += panaPage
	return nil
}

// panaBits reads the bitstream storage's bits as LibRaw's pana_data
// does: each read of nb bits moving back nb bits through the page from
// its end, its 16-byte groups reversed and little-endian within, a page
// read where the position comes back to its start.
type panaBits struct {
	pages panaPages
	vpos  int
}

func (r *panaBits) bits(nb int) (int, error) {
	if r.vpos == 0 {
		if err := r.pages.next(); err != nil {
			return 0, err
		}
	}
	r.vpos = (r.vpos - nb) & panaBitMask
	at := r.vpos>>3 ^ panaGroups
	return (int(r.pages.page[at]) | int(r.pages.page[at+1])<<8) >> (r.vpos & 7) & (1<<nb - 1), nil
}

// decodePanaBitstream decodes the bitstream storage, as LibRaw's
// panasonic_load_raw does: rows of blocks of 14 pixels, a pixel's first
// of its parity in a block its high 8 bits (a 0 meaning none yet, before
// the last two) and low 4, the others 8 bits stepping from the one
// before at the shift each three's 2 bits give.
func decodePanaBitstream(raw dngRaw, data []byte) error {
	r := &panaBits{pages: panaPages{data: data}}
	var pred, nonz [2]int
	sh := 0
	for row := range raw.h {
		for col := range raw.w {
			i := col % 14
			if i == 0 {
				pred, nonz = [2]int{}, [2]int{}
			}
			if i%3 == 2 {
				v, err := r.bits(2)
				if err != nil {
					return err
				}
				sh = 4 >> (3 - v)
			}
			if nonz[i&1] != 0 {
				j, err := r.bits(8)
				if err != nil {
					return err
				}
				if j != 0 {
					if pred[i&1] -= 0x80 << sh; pred[i&1] < 0 || sh == 4 {
						pred[i&1] &= 1<<sh - 1
					}
					pred[i&1] += j << sh
				}
			} else {
				v, err := r.bits(8)
				if err != nil {
					return err
				}
				if nonz[i&1] = v; v != 0 || i > 11 {
					low, err := r.bits(4)
					if err != nil {
						return err
					}
					pred[i&1] = v<<4 | low
				}
			}
			raw.samples[row*raw.w+col] = uint16(pred[col&1]) //nolint:gosec // at most 12 bits and a step
		}
	}
	return nil
}

// decodePanaPacked decodes the packed storage: each row in 16-byte
// blocks, of ten 12-bit or nine 14-bit samples least significant bits
// first, from the pages; a row's last block running on into the next
// row, which overwrites it, as LibRaw's does.
func decodePanaPacked(raw dngRaw, data []byte, bits int) error {
	pages := panaPages{data: data}
	per := panaPerBlock(bits)
	vpos := 0
	var block [16]byte
	for row := range raw.h {
		for col := 0; col < raw.w; col += per {
			if vpos == 0 {
				if err := pages.next(); err != nil {
					return err
				}
			}
			copy(block[:], pages.page[vpos:vpos+16])
			vpos = (vpos + 16) & (panaPage - 1)
			for k := range per {
				if at := row*raw.w + col + k; at < len(raw.samples) {
					raw.samples[at] = packedLE(block[:], k*bits, bits)
				}
			}
		}
	}
	return nil
}

// panaPerBlock is how many samples of bits a 16-byte block packs.
func panaPerBlock(bits int) int {
	if bits == 14 {
		return 9
	}
	return 10
}

// packedLE is the n bits of b from bit offset, least significant first.
func packedLE(b []byte, offset, n int) uint16 {
	var v uint32
	for i := range n {
		bit := offset + i
		v |= uint32(b[bit/8]>>(bit%8)&1) << i
	}
	return uint16(v)
}

// decodePanaPlain decodes the plain storage, as LibRaw's
// panasonicC7_load_raw does: rows in groups of 16, each row as many
// 16-byte blocks of packed samples (decodePanaPacked's) as fit; its
// data exactly that many bytes for every row, as LibRaw requires, the
// rows past the last whole group left 0.
func decodePanaPlain(raw dngRaw, data []byte, size, bits int) error {
	per := panaPerBlock(bits)
	rowBytes := raw.w / per * 16
	if raw.w%per != 0 || raw.h*rowBytes != size || size > len(data) {
		return fmt.Errorf("%w: plain Panasonic data of %d bytes for %dx%d", ErrDamaged, size, raw.w, raw.h)
	}
	for row := range raw.h / panaRows * panaRows {
		line := data[row*rowBytes:]
		for col := 0; col+per <= raw.w; col += per {
			block := line[col/per*16:]
			for k := range per {
				raw.samples[row*raw.w+col+k] = packedLE(block, k*bits, bits)
			}
		}
	}
	return nil
}

// decodePanaBlocks decodes the differences storage, as LibRaw's
// panasonicC6_load_raw does: its data (of size bytes, a whole number of
// rows of 16-byte blocks of 11 or 14 pixels, as LibRaw requires) in
// groups of 16 rows, each row as many blocks as fit of 11 14-bit or 14
// 12-bit pixels, each block's 128 bits read from its last byte back,
// most significant first, its first two pixels' fields wide and the
// others narrow; a pixel's first of its parity whole, the others a field
// scaled by the base each three's 2 bits give and added
// to what the one before left; each sample its value less 15. Rows past
// the last whole group, and columns past the last whole block, are 0.
func decodePanaBlocks(raw dngRaw, data []byte, size int, bits12 bool) error {
	fits := func(per int) bool { return raw.w%per == 0 && raw.h*(raw.w/per*16) == size }
	if !fits(11) && !fits(14) || size > len(data) {
		return fmt.Errorf("%w: Panasonic difference data of %d bytes for %dx%d", ErrDamaged, size, raw.w, raw.h)
	}
	per, first, field := 11, 14, 10
	base0, compare, spixMax, mask := 0x200, 0x2000, 0xffff, 0x3fff
	if bits12 {
		per, first, field = 14, 12, 8
		base0, compare, spixMax, mask = 0x80, 0x800, 0x3fff, 0xfff
	}
	rowBytes := raw.w / per * 16
	if (raw.h/panaRows*panaRows)*rowBytes > len(data) {
		return fmt.Errorf("%w: Panasonic difference data cut short", ErrDamaged)
	}
	for row := range raw.h / panaRows * panaRows {
		for b := range raw.w / per {
			var stream [16]byte
			for i := range 16 {
				stream[i] = data[row*rowBytes+b*16+15-i]
			}
			r := &lj92Bits{b: stream[:], raw: true}
			var oddeven, nonzero [2]int
			pmul, pixelBase := 0, 0
			for pix := range per {
				if pix%3 == 2 {
					base := r.bits(2)
					if base == 3 {
						base = 4
					}
					pixelBase, pmul = base0<<base, 1<<base
				}
				n := field
				if pix < 2 {
					n = first
				}
				e := r.bits(n)
				if oddeven[pix%2] != 0 {
					e *= pmul
					if pixelBase < compare && nonzero[pix%2] > pixelBase {
						e += nonzero[pix%2] - pixelBase
					}
					nonzero[pix%2] = e
				} else {
					oddeven[pix%2] = e
					if e != 0 {
						nonzero[pix%2] = e
					} else {
						e = nonzero[pix%2]
					}
				}
				raw.samples[row*raw.w+b*per+pix] = uint16(panaSample(e, spixMax, mask)) //nolint:gosec // within its mask
			}
		}
	}
	return nil
}

// panaSample is the sample of an expanded value: it less 15, 0 below,
// saturated to mask past spixMax.
func panaSample(e, spixMax, mask int) int {
	switch s := e - 15; {
	case s < 0:
		return 0
	case s <= spixMax:
		return s & spixMax
	}
	return mask
}
