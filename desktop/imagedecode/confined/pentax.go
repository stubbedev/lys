package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The tags of a Pentax maker note read to develop a PEF's raw image: the
// camera id, black levels and white balance (RGGB), and the Huffman
// table.
const (
	tagPentaxID    = 0x0005
	tagPentaxBlack = 0x0200
	tagPentaxWB    = 0x0201
	tagPentaxTable = 0x0220
)

// The compressions of a PEF's raw image: none, and Pentax's Huffman
// coding of differences.
const (
	pentaxUncompressed = 1
	pentaxHuffman      = 65535
)

// The bounds of Pentax's Huffman coding: the bits its codes are looked
// up by, the symbols its table may hold and the bytes before its codes.
const (
	pentaxLookup    = 12
	pentaxSymbols   = 16
	pentaxTableSkip = 12
)

// pentaxSource is a Pentax PEF file's raw image: its IFD0 and raw IFD,
// its model as LibRaw names it, and its maker note's TIFF and IFD.
type pentaxSource struct {
	t     rawTIFF
	ifd0  map[uint16]ifdEntry
	ifd   map[uint16]ifdEntry
	model string
	note  rawTIFF
	tags  map[uint16]ifdEntry
}

// isPentax reports a raw file LibRaw reads as Pentax's: of a maker
// PENTAX, or RICOH and a model PENTAX.
func isPentax(maker, model string) bool {
	return strings.HasPrefix(maker, "PENTAX") || strings.HasPrefix(maker, "RICOH") && strings.HasPrefix(model, "PENTAX")
}

// pentaxSource finds a PEF's raw image and reads its maker note, as
// LibRaw does: "AOC", its byte order and an IFD whose offsets are the
// file's; "PENTAX ", its byte order and an IFD whose offsets are the
// note's; or an IFD of the file's offsets.
func (t rawTIFF) pentaxSource(ifd0 map[uint16]ifdEntry, subs []map[uint16]ifdEntry) (rawSource, error) {
	ifd, ok := t.rawIFD(ifd0, subs)
	if !ok {
		return nil, fmt.Errorf("%w: a Pentax raw file of no raw image", ErrDamaged)
	}
	model := t.text(ifd0, tagModel)
	s := pentaxSource{t: t, ifd0: ifd0, ifd: ifd, model: strings.TrimPrefix(model, "PENTAX ")}
	exifAt, ok := t.first(ifd0, tagExifIFD)
	if !ok {
		return s, nil
	}
	exif, _, err := t.ifd(exifAt)
	if err != nil {
		return nil, err
	}
	e, ok := exif[tagMakerNote]
	if !ok || e.typ != 7 || e.count <= 4 {
		return s, nil
	}
	b, err := t.bytesOf(e)
	if err != nil {
		return nil, err
	}
	at := t.bo.Uint32(e.raw)
	switch {
	case bytes.HasPrefix(b, []byte("AOC\x00")):
		s.note, at = t, at+6
	case bytes.HasPrefix(b, []byte("PENTAX \x00")):
		if len(b) < 10 {
			return nil, fmt.Errorf("%w: a Pentax maker note of %d bytes", ErrDamaged, len(b))
		}
		switch string(b[8:10]) {
		case "II":
			s.note = rawTIFF{b: b, bo: binary.LittleEndian}
		case "MM":
			s.note = rawTIFF{b: b, bo: binary.BigEndian}
		default:
			return nil, fmt.Errorf("%w: a Pentax maker note of byte order %q", ErrDamaged, b[8:10])
		}
		at = 10
	default:
		s.note = t
	}
	if s.tags, _, err = s.note.ifd(at); err != nil {
		return nil, fmt.Errorf("the maker note: %w", err)
	}
	return s, nil
}

// id is the camera id the maker note gives, 0 for none.
func (s pentaxSource) id() uint64 {
	v, _ := s.note.first(s.tags, tagPentaxID)
	return uint64(v)
}

// rawSize is the raw image's size, its tags'.
func (s pentaxSource) rawSize() (w, h int, err error) {
	width, okW := s.t.first(s.ifd, tagImageWidth)
	height, okH := s.t.first(s.ifd, tagImageLength)
	if !okW || !okH {
		return 0, 0, fmt.Errorf("%w: a Pentax raw image of no size", ErrDamaged)
	}
	return int(width), int(height), nil
}

// crop is LibRaw's crop of the camera's raw image of its size, the zero
// crop (the whole raw image) for none.
func (s pentaxSource) crop() (libraw.Crop, error) {
	w, h, err := s.rawSize()
	if err != nil {
		return libraw.Crop{}, err
	}
	c, _ := libraw.PentaxCropOf(s.id(), w, h)
	return c, nil
}

// area is LibRaw's visible area of the raw image: its crop's, its left
// and top made even by a column and a row less; the whole raw image
// where it has none.
func (s pentaxSource) area() (image.Rectangle, error) {
	c, err := s.crop()
	if err != nil {
		return image.Rectangle{}, err
	}
	w, h, err := s.rawSize()
	if err != nil {
		return image.Rectangle{}, err
	}
	vw, vh := c.Size(w, h)
	left, top := c.Left, c.Top
	if top%2 == 1 {
		top, vh = top+1, vh-1
	}
	if left%2 == 1 {
		left, vw = left+1, vw-1
	}
	r := image.Rect(left, top, left+vw, top+vh)
	if r.Empty() {
		return image.Rectangle{}, fmt.Errorf("%w: a visible area %v of a %dx%d raw image", ErrDamaged, r, w, h)
	}
	return r, nil
}

func (s pentaxSource) size() (image.Point, error) {
	r, err := s.area()
	return r.Size(), err
}

// cfa is the raw image's CFA pattern: the one its crop sets at its left
// and top, else its IFD's, else RGGB, as LibRaw takes it.
func (s pentaxSource) cfa(c libraw.Crop) (cfa, error) {
	if c.CFA != libraw.PatternNone {
		return anchoredBayer(int(c.CFA-libraw.PatternRGGB), c.Left, c.Top), nil
	}
	if _, ok := s.ifd[tagCFAPattern]; ok {
		return s.t.cfaPattern(s.ifd)
	}
	return bayer(0), nil
}

// develop develops the raw image: its samples less the maker note's
// black levels (else the colour table's), scaled to the colour table's
// white level (else full scale for its bits), through its CFA pattern,
// white balanced as the maker note says it was shot, through the
// camera's matrix of LibRaw's colour table to sRGB, cropped to LibRaw's
// visible area, turned as IFD0 says. A camera the table does not list,
// or of a sensor of no colour filter, is ErrUnsupported.
func (s pentaxSource) develop(maxPixels int) (image.Image, error) {
	crop, err := s.crop()
	if err != nil {
		return nil, err
	}
	if crop.Monochrome {
		return nil, fmt.Errorf("%w: the monochrome Pentax %q", ErrUnsupported, s.model)
	}
	cam, ok := libraw.Lookup("Pentax", s.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Pentax %q", ErrUnsupported, s.model)
	}
	area, err := s.area()
	if err != nil {
		return nil, err
	}
	raw, bits, err := s.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	if !area.In(image.Rect(0, 0, raw.w, raw.h)) {
		return nil, fmt.Errorf("%w: a visible area %v of a %dx%d raw image", ErrDamaged, area, raw.w, raw.h)
	}
	c, err := s.cfa(crop)
	if err != nil {
		return nil, err
	}
	levels, err := s.levels(cam, bits)
	if err != nil {
		return nil, err
	}
	plane, err := levels.linearize(raw, c)
	if err != nil {
		return nil, err
	}
	return developCamera(plane, cam, s.balance(), rendering{cfa: &c, crop: area, orientation: orientationOf(s.t, s.ifd0)})
}

// levels are the raw image's levels: the maker note's black levels
// (RGGB), else the colour table's (its magnitude where it is negative);
// the table's white, else full scale for the bits.
func (s pentaxSource) levels(cam libraw.Camera, bits int) (rawLevels, error) {
	l := rawLevels{white: float64(int(1)<<bits - 1)}
	if cam.Maximum > 0 {
		l.white = float64(cam.Maximum)
	}
	e, ok := s.tags[tagPentaxBlack]
	if !ok {
		b := float64(max(cam.Black, -cam.Black))
		l.black = [4]float64{b, b, b, b}
		return l, nil
	}
	v, err := s.note.uints(e)
	if err != nil {
		return rawLevels{}, err
	}
	if len(v) != 4 {
		return rawLevels{}, fmt.Errorf("%w: Pentax black levels of %d values", ErrDamaged, len(v))
	}
	for i, b := range v {
		l.black[i] = float64(b)
	}
	return l, nil
}

// balance is the white balance as shot: the maker note's RGGB levels;
// false for none.
func (s pentaxSource) balance() shotBalance {
	e, ok := s.tags[tagPentaxWB]
	if !ok {
		return shotBalance{}
	}
	v, err := s.note.uints(e)
	if err != nil || len(v) != 4 || v[0] == 0 || v[1] == 0 || v[3] == 0 {
		return shotBalance{}
	}
	return recordedBalance([3]float64{float64(v[0]), float64(v[1]), float64(v[3])})
}

// samples reads the raw image by its compression: Pentax's Huffman
// coding; or uncompressed, 12-bit samples packed most significant bits
// first in rows of whole bytes, or 14- and 16-bit samples of 16 bits in
// the file's byte order; and its bits.
func (s pentaxSource) samples(maxPixels int) (dngRaw, int, error) {
	t, ifd := s.t, s.ifd
	w, okW := t.first(ifd, tagImageWidth)
	h, okH := t.first(ifd, tagImageLength)
	bits, okB := t.first(ifd, tagBitsPerSample)
	if !okW || !okH || !okB {
		return dngRaw{}, 0, fmt.Errorf("%w: a Pentax raw image of no size or bits", ErrDamaged)
	}
	if err := checkSize(int(w), int(h), maxPixels); err != nil {
		return dngRaw{}, 0, err
	}
	offs, errO := t.uintsOf(ifd, tagStripOffsets)
	counts, errC := t.uintsOf(ifd, tagStripCounts)
	if errO != nil || errC != nil || len(offs) != 1 || len(counts) != 1 {
		return dngRaw{}, 0, fmt.Errorf("%w: a Pentax raw image of no one strip", ErrUnsupported)
	}
	data, ok := t.span(offs[0], counts[0])
	if !ok {
		return dngRaw{}, 0, fmt.Errorf("%w: a Pentax raw image's %d bytes at %d past the file", ErrDamaged, counts[0], offs[0])
	}
	raw := dngRaw{w: int(w), h: int(h), spp: 1, samples: make([]uint16, int(w)*int(h))}
	compression, _ := t.first(ifd, tagCompression)
	switch {
	case compression == pentaxHuffman && bits >= 8 && bits <= 16:
		return raw, int(bits), s.decodeHuffman(raw, data)
	case compression == pentaxUncompressed && bits == 12 && 5*uint64(counts[0]) != 8*uint64(w)*uint64(h):
		return raw, 12, decodePacked12(raw, data)
	case compression == pentaxUncompressed && (bits == 14 || bits == 16):
		if len(data) < 2*len(raw.samples) {
			return dngRaw{}, 0, fmt.Errorf("%w: a Pentax raw image of %d bytes for %dx%d", ErrDamaged, len(data), w, h)
		}
		for i := range raw.samples {
			raw.samples[i] = t.bo.Uint16(data[2*i:])
		}
		return raw, int(bits), nil
	}
	return dngRaw{}, 0, fmt.Errorf("%w: a Pentax raw image of compression %d and %d bits", ErrUnsupported, compression, bits)
}

// decodePacked12 reads 12-bit samples packed most significant bits
// first, as LibRaw's packed_load_raw does: each row from a whole byte,
// as many bytes on as its samples' bits fill whole (an odd row's last
// half byte read again as the next row's first); data cut short is
// damaged.
func decodePacked12(raw dngRaw, data []byte) error {
	rowBits := raw.w * 12 / 8 * 8
	if (raw.h-1)*rowBits+raw.w*12 > 8*len(data) {
		return fmt.Errorf("%w: Pentax packed samples of %d bytes for %dx%d", ErrDamaged, len(data), raw.w, raw.h)
	}
	for row := range raw.h {
		for col := range raw.w {
			raw.samples[row*raw.w+col] = packedBits(data, row*rowBits+col*12, 12)
		}
	}
	return nil
}

// pentaxTable is the Huffman table of the maker note's tag 0x0220, as
// LibRaw's pentax_load_raw builds it: for each 12-bit look-ahead the
// code's length and symbol; covered false where no code covers it.
type pentaxTable struct {
	length, symbol [1 << pentaxLookup]uint8
	covered        [1 << pentaxLookup]bool
}

// table reads the Huffman table: a SHORT whose value plus 12, modulo 16,
// is how many symbols there are, 12 bytes, each symbol's code aligned
// to 12 bits (SHORTs), then each one's length (BYTEs, at most 12; one
// longer, which reads past the look-ahead, is damaged); each code covers
// the look-aheads from it on for as many as its length leaves.
func (s pentaxSource) table() (*pentaxTable, error) {
	e, ok := s.tags[tagPentaxTable]
	if !ok {
		return nil, fmt.Errorf("%w: a compressed Pentax raw image of no Huffman table", ErrDamaged)
	}
	b, err := s.note.bytesOf(e)
	if err != nil {
		return nil, err
	}
	if len(b) < 2 {
		return nil, fmt.Errorf("%w: a Pentax Huffman table of %d bytes", ErrDamaged, len(b))
	}
	bo := s.note.bo
	dep := (int(bo.Uint16(b)) + pentaxLookup) & (pentaxSymbols - 1)
	at := 2 + pentaxTableSkip
	if len(b) < at+3*dep {
		return nil, fmt.Errorf("%w: a Pentax Huffman table of %d symbols in %d bytes", ErrDamaged, dep, len(b))
	}
	tab := &pentaxTable{}
	for c := range dep {
		code, length := int(bo.Uint16(b[at+2*c:])), int(b[at+2*dep+c])
		if length > pentaxLookup {
			return nil, fmt.Errorf("%w: a Pentax Huffman code of %d bits", ErrDamaged, length)
		}
		last := (code + (1<<pentaxLookup)>>length - 1) & (1<<pentaxLookup - 1)
		for i := code; i <= last; i++ {
			tab.length[i], tab.symbol[i], tab.covered[i] = uint8(length), uint8(c), true
		}
	}
	return tab, nil
}

// decodeHuffman decodes Pentax's Huffman coding into raw, as LibRaw's
// pentax_load_raw does: each row's first two samples from the row of
// the same parity above (0 first), the others from two to the left,
// each a difference whose length the next code gives, then its bits,
// most significant first, no byte stuffed. A look-ahead no code covers,
// or a stream cut short, is damaged.
func (s pentaxSource) decodeHuffman(raw dngRaw, data []byte) error {
	tab, err := s.table()
	if err != nil {
		return err
	}
	r := &lj92Bits{b: data, raw: true}
	var vpred [2][2]uint16
	var hpred [2]uint16
	for row := range raw.h {
		for col := range raw.w {
			if r.n < pentaxLookup {
				r.fill()
			}
			look := int(r.acc >> (64 - pentaxLookup))
			if !tab.covered[look] {
				return fmt.Errorf("%w: row %d column %d: a Pentax code of no symbol", ErrDamaged, row, col)
			}
			r.bits(int(tab.length[look]))
			n := int(tab.symbol[look])
			diff := r.bits(n)
			if n > 0 && diff&(1<<(n-1)) == 0 {
				diff -= 1<<n - 1
			}
			if col < 2 {
				vpred[row&1][col&1] += uint16(diff) //nolint:gosec // wrapping as LibRaw's does
				hpred[col&1] = vpred[row&1][col&1]
			} else {
				hpred[col&1] += uint16(diff) //nolint:gosec // wrapping as LibRaw's does
			}
			raw.samples[row*raw.w+col] = hpred[col&1]
		}
		if r.over {
			return fmt.Errorf("%w: Pentax's Huffman coding runs past its data", ErrDamaged)
		}
	}
	return nil
}
