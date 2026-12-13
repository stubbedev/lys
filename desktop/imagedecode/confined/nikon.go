package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The tags of a Nikon NEF file's maker note read to develop its raw
// image: its white balance (red and blue), black levels and
// linearisation data.
const (
	tagNikonWB     = 0x000C
	tagNikonBlack  = 0x003D
	tagNikonLinear = 0x0096
)

// The compressions of a NEF's raw image: none, and Nikon's Huffman
// coding of differences.
const (
	nikonUncompressed = 1
	nikonCompressed   = 34713
)

// The linearisation data's versions: lossless (no curve) and lossy with
// a curve of points and a split; and the ones whose data begins 2110
// bytes on.
const (
	nikonLossless    = 0x46
	nikonLossy0      = 0x44
	nikonLossy1      = 0x20
	nikonSkipped0    = 0x49
	nikonSkipped1    = 0x58
	nikonSkip        = 2110
	nikonSplitAt     = 562
	nikonMaxCurve    = 0x4001
	nikonCurveSize   = 0x10000
	nikonIndexMax    = 0x3fff
	nikonMakerHeader = 10
)

// nikonTrees are Nikon's Huffman trees as dcraw gives them, each its
// count of codes of each length then its symbols, padded with zeros to
// 32 bytes as dcraw's are: 12-bit lossy, the same after the split,
// 12-bit lossless, then the three of 14 bits.
var nikonTrees = [6][32]byte{
	{0, 1, 5, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 0, 5, 4, 3, 6, 2, 7, 1, 0, 8, 9, 11, 10, 12},
	{0, 1, 5, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 0, 0x39, 0x5a, 0x38, 0x27, 0x16, 5, 4, 3, 2, 1, 0, 11, 12, 12},
	{0, 1, 4, 2, 3, 1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 4, 6, 3, 7, 2, 8, 1, 9, 0, 10, 11, 12},
	{0, 1, 4, 3, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 0, 5, 6, 4, 7, 8, 3, 9, 2, 1, 0, 10, 11, 12, 13, 14},
	{0, 1, 5, 1, 1, 1, 1, 1, 1, 1, 2, 0, 0, 0, 0, 0, 8, 0x5c, 0x4b, 0x3a, 0x29, 7, 6, 5, 4, 3, 2, 1, 0, 13, 14},
	{0, 1, 4, 2, 2, 3, 1, 2, 0, 0, 0, 0, 0, 0, 0, 0, 7, 6, 8, 5, 9, 4, 10, 3, 11, 12, 2, 0, 1, 13, 14},
}

// nikonSource is a Nikon NEF file's raw image: IFD0, the raw image's
// IFD, its model as LibRaw names it, and its maker note's TIFF and IFD.
type nikonSource struct {
	t     rawTIFF
	ifd0  map[uint16]ifdEntry
	ifd   map[uint16]ifdEntry
	model string
	note  rawTIFF
	tags  map[uint16]ifdEntry
}

// nikonSource finds a NEF's raw image among IFD0 and its SubIFDs, and
// its maker note: "Nikon", its version, and a TIFF of its own whose
// offsets count from that TIFF's head.
func (t rawTIFF) nikonSource(ifd0 map[uint16]ifdEntry, subs []map[uint16]ifdEntry) (rawSource, error) {
	ifd, ok := t.rawIFD(ifd0, subs)
	if !ok {
		return nil, fmt.Errorf("%w: a Nikon raw file of no raw image", ErrDamaged)
	}
	s := nikonSource{t: t, ifd0: ifd0, ifd: ifd, model: strings.TrimPrefix(t.text(ifd0, tagModel), "NIKON ")}
	exif, ok := t.first(ifd0, tagExifIFD)
	if !ok {
		return s, nil
	}
	entries, _, err := t.ifd(exif)
	if err != nil {
		return nil, err
	}
	e, ok := entries[tagMakerNote]
	if !ok || e.typ != 7 {
		return s, nil
	}
	b, err := t.bytesOf(e)
	if err != nil {
		return nil, err
	}
	if len(b) < nikonMakerHeader+8 || !bytes.HasPrefix(b, []byte("Nikon\x00")) {
		return s, nil
	}
	tiff := b[nikonMakerHeader:]
	switch string(tiff[:2]) {
	case "II":
		s.note = rawTIFF{b: tiff, bo: binary.LittleEndian}
	case "MM":
		s.note = rawTIFF{b: tiff, bo: binary.BigEndian}
	default:
		return nil, fmt.Errorf("%w: a Nikon maker note of byte order %q", ErrDamaged, tiff[:2])
	}
	if s.tags, _, err = s.note.ifd(s.note.bo.Uint32(tiff[4:])); err != nil {
		return nil, fmt.Errorf("the maker note: %w", err)
	}
	return s, nil
}

func (s nikonSource) size() (image.Point, error) { return s.t.fullSize(s.ifd) }

// develop develops the raw image: its samples (through the curve of a
// lossy coding) less the maker note's black levels, scaled to the
// colour table's white level (else the curve's top, else full scale),
// through its CFA pattern, white balanced as the maker note says it was
// shot, through the camera's matrix of LibRaw's colour table to sRGB,
// cropped to its default crop, turned as IFD0 says. A camera the table
// does not list is ErrUnsupported.
func (s nikonSource) develop(maxPixels int) (image.Image, error) {
	cam, ok := libraw.Lookup("Nikon", s.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Nikon %q", ErrUnsupported, s.model)
	}
	raw, top, err := s.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	c := cfa{rows: 2, cols: 2, colour: []int{0, 1, 1, 2}}
	if _, ok := s.ifd[tagCFAPattern]; ok {
		if c, err = s.t.cfaPattern(s.ifd); err != nil {
			return nil, err
		}
	}
	levels, err := s.levels(cam, top)
	if err != nil {
		return nil, err
	}
	plane, err := levels.linearize(raw, c)
	if err != nil {
		return nil, err
	}
	var matrix mat3
	for i := range matrix {
		matrix[i] = float64(float64(cam.XYZ[i]) / 10000)
	}
	spec := colourSpec{shadows: 5, curve: acr3At, cm: [2]mat3{matrix}, cc: [2]mat3{identity3, identity3}, ab: [3]float64{1, 1, 1}}
	if wb, ok := s.balance(); ok {
		top := max(1/wb[0], 1/wb[1], 1/wb[2])
		spec.neutral = []float64{1 / wb[0] / top, 1 / wb[1] / top, 1 / wb[2] / top}
	}
	r := rendering{cfa: &c, orientation: orientationOf(s.t, s.ifd0)}
	if r.colour, err = spec.colour(); err != nil {
		return nil, err
	}
	if r.crop, err = s.t.defaultCrop(s.ifd, plane.w, plane.h); err != nil {
		return nil, err
	}
	return render(plane, r)
}

// levels are the raw image's levels: the colour table's black where it
// gives a positive one, else the maker note's (RGGB, at 14 bits, scaled
// to the raw image's), else none; the table's white, else top.
func (s nikonSource) levels(cam libraw.Camera, top float64) (rawLevels, error) {
	l := rawLevels{white: top}
	if cam.Maximum > 0 {
		l.white = float64(cam.Maximum)
	}
	if cam.Black > 0 {
		b := float64(cam.Black)
		l.black = [4]float64{b, b, b, b}
		return l, nil
	}
	e, ok := s.tags[tagNikonBlack]
	if !ok {
		return l, nil
	}
	v, err := s.note.uints(e)
	if err != nil {
		return rawLevels{}, err
	}
	if len(v) != 4 {
		return rawLevels{}, fmt.Errorf("%w: Nikon black levels of %d values", ErrDamaged, len(v))
	}
	bits, _ := s.t.first(s.ifd, tagBitsPerSample)
	shift := 14 - min(max(int(bits), 8), 14)
	for i, b := range v {
		l.black[i] = float64(b >> shift)
	}
	return l, nil
}

// balance is the white balance as shot: the maker note's red and blue
// multipliers, green 1; false for none.
func (s nikonSource) balance() ([3]float64, bool) {
	e, ok := s.tags[tagNikonWB]
	if !ok {
		return [3]float64{}, false
	}
	v, err := s.note.floats(e)
	if err != nil || len(v) < 2 || !(v[0] > 0) || !(v[1] > 0) {
		return [3]float64{}, false
	}
	return [3]float64{v[0], 1, v[1]}, true
}

// samples reads the raw image's samples by its compression: 16 bits a
// sample in the file's byte order, or Nikon's Huffman coding; and the
// top value a sample takes.
func (s nikonSource) samples(maxPixels int) (dngRaw, float64, error) {
	t, ifd := s.t, s.ifd
	w, okW := t.first(ifd, tagImageWidth)
	h, okH := t.first(ifd, tagImageLength)
	bits, okB := t.first(ifd, tagBitsPerSample)
	if !okW || !okH || !okB {
		return dngRaw{}, 0, fmt.Errorf("%w: a Nikon raw image of no size or bits", ErrDamaged)
	}
	if err := checkSize(int(w), int(h), maxPixels); err != nil {
		return dngRaw{}, 0, err
	}
	if bits != 12 && bits != 14 {
		return dngRaw{}, 0, fmt.Errorf("%w: a Nikon raw image of %d bits", ErrUnsupported, bits)
	}
	compression, _ := t.first(ifd, tagCompression)
	segs, _, _, err := t.segments(ifd, int(w), int(h))
	if err != nil {
		return dngRaw{}, 0, err
	}
	if len(segs) != 1 {
		return dngRaw{}, 0, fmt.Errorf("%w: a Nikon raw image in %d strips", ErrUnsupported, len(segs))
	}
	raw := dngRaw{w: int(w), h: int(h), spp: 1, samples: make([]uint16, int(w)*int(h))}
	data := segs[0].data
	full := float64(int(1)<<bits - 1)
	switch {
	case compression == nikonUncompressed && len(data) == 2*raw.w*raw.h:
		for i := range raw.samples {
			raw.samples[i] = t.bo.Uint16(data[2*i:])
		}
		return raw, full, nil
	case compression == nikonCompressed:
		top, err := s.decodeHuffman(raw, data, int(bits))
		return raw, top, err
	}
	return dngRaw{}, 0, fmt.Errorf("%w: a Nikon raw image of compression %d in %d bytes for %dx%d", ErrUnsupported, compression, len(data), raw.w, raw.h)
}

// nikonLinear is the maker note's linearisation data, read: the tree
// to start with, the rows' starting predictors, the curve and the row
// the trees split at (0 none).
type nikonLinear struct {
	tree  int
	vpred [2][2]uint16
	curve []uint16
	last  int
	split int
}

// linear reads the linearisation data as dcraw's nikon_load_raw reads
// it, its values in the file's byte order: its version picks the
// lossless tree or the lossy one, its curve of points spaced evenly
// over the bits' range and interpolated with the split row past it, or
// a whole curve; the identity curve otherwise.
func (s nikonSource) linear(bits int) (nikonLinear, error) {
	l := nikonLinear{curve: make([]uint16, nikonCurveSize)}
	for i := range l.curve {
		l.curve[i] = uint16(i)
	}
	e, ok := s.tags[tagNikonLinear]
	if !ok {
		return nikonLinear{}, fmt.Errorf("%w: a compressed Nikon raw image of no linearisation data", ErrDamaged)
	}
	b, err := s.note.bytesOf(e)
	if err != nil {
		return nikonLinear{}, err
	}
	short := fmt.Errorf("%w: Nikon linearisation data of %d bytes", ErrDamaged, len(b))
	if len(b) < 2 {
		return nikonLinear{}, short
	}
	ver0, ver1 := b[0], b[1]
	at := 2
	if ver0 == nikonSkipped0 || ver1 == nikonSkipped1 {
		at += nikonSkip
	}
	if ver0 == nikonLossless {
		l.tree = 2
	}
	if bits == 14 {
		l.tree += 3
	}
	if len(b) < at+10 {
		return nikonLinear{}, short
	}
	bo := s.t.bo
	l.vpred = [2][2]uint16{{bo.Uint16(b[at:]), bo.Uint16(b[at+2:])}, {bo.Uint16(b[at+4:]), bo.Uint16(b[at+6:])}}
	top := 1 << bits & 0x7fff
	csize := int(bo.Uint16(b[at+8:]))
	at += 10
	l.last = top - 1
	step := 0
	if csize > 1 {
		step = top / (csize - 1)
	}
	switch {
	case ver0 == nikonLossy0 && ver1 == nikonLossy1 && step > 0:
		if len(b) < at+2*csize || len(b) < nikonSplitAt+2 {
			return nikonLinear{}, short
		}
		for i := range csize {
			l.curve[i*step] = bo.Uint16(b[at+2*i:])
		}
		for i := range top {
			base := i - i%step
			l.curve[i] = uint16((int(l.curve[base])*(step-i%step) + int(l.curve[base+step])*(i%step)) / step) //nolint:gosec // between two curve values
		}
		l.split = int(bo.Uint16(b[nikonSplitAt:]))
	case ver0 != nikonLossless && csize <= nikonMaxCurve:
		if len(b) < at+2*csize {
			return nikonLinear{}, short
		}
		for i := range csize {
			l.curve[i] = bo.Uint16(b[at+2*i:])
		}
		l.last = max(csize-1, 0)
	}
	return l, nil
}

// decodeHuffman decodes Nikon's Huffman coding into raw, as dcraw's
// nikon_load_raw does: each row's first two samples from the row of the
// same parity above (the linearisation data's predictors first), the
// others from two to the left, each a difference coded by the current
// tree (the next one past the split row), through the curve; and the
// top value the curve gives. A stream cut short, or of a code of no
// symbol, is damaged.
func (s nikonSource) decodeHuffman(raw dngRaw, data []byte, bits int) (float64, error) {
	l, err := s.linear(bits)
	if err != nil {
		return 0, err
	}
	tree := nikonTrees[l.tree]
	table := newLJ92Table(tree[:16], tree[16:])
	r := &lj92Bits{b: data, raw: true}
	vpred := l.vpred
	var hpred [2]uint16
	for row := range raw.h {
		if l.split > 0 && row == l.split {
			tree = nikonTrees[l.tree+1]
			table = newLJ92Table(tree[:16], tree[16:])
		}
		for col := range raw.w {
			sym, err := r.decode(&table)
			if err != nil {
				return 0, fmt.Errorf("row %d column %d: %w", row, col, err)
			}
			diff := nikonDiff(sym, r)
			if col < 2 {
				vpred[row&1][col&1] += uint16(diff) //nolint:gosec // wrapping as dcraw's does
				hpred[col&1] = vpred[row&1][col&1]
			} else {
				hpred[col&1] += uint16(diff) //nolint:gosec // wrapping as dcraw's does
			}
			raw.samples[row*raw.w+col] = l.curve[min(max(int(int16(hpred[col&1])), 0), nikonIndexMax)] //nolint:gosec // a signed predictor's bits
		}
	}
	if r.over {
		return 0, fmt.Errorf("%w: Nikon's Huffman coding runs past its data", ErrDamaged)
	}
	return float64(l.curve[min(l.last, nikonIndexMax)]), nil
}

// nikonDiff is the difference a symbol codes, its bits read from r: the
// symbol's low nibble its length and its high nibble a shift that
// quantises it.
func nikonDiff(sym int, r *lj92Bits) int {
	n, shl := sym&15, sym>>4
	if n == 0 {
		return 0
	}
	diff := ((r.bits(max(n-shl, 0)) << 1) + 1) << shl >> 1
	if diff&(1<<(n-1)) == 0 {
		diff -= 1<<n - 1
		if shl > 0 {
			diff--
		}
	}
	return diff
}
