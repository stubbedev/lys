package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math/bits"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The tags of an Olympus ORF file read to develop its raw image: the
// Exif IFD's CFA pattern; in its maker note the camera type and the
// image processing IFD; and in that IFD the white balance (red and
// blue), black levels, valid bits and the coding's parameters.
const (
	tagExifCFAPattern    = 0xA302
	tagOlympusCamera     = 0x0207
	tagOlympusProcessing = 0x2040
	tagOlympusWB         = 0x0100
	tagOlympusBlack      = 0x0600
	tagOlympusValidBits  = 0x0611
)

// olympusParamTags are the tags of the coding's parameters, in
// olympusParams' order.
var olympusParamTags = [...]uint16{0x0640, 0x0641, 0x0642, 0x0643, 0x0644, 0x0645, 0x0646, 0x0647, 0x0648, 0x0649, 0x0650, 0x0651, 0x0652, 0x0653}

// The bounds of an Olympus raw image: its bits, and the most bits its
// coding reads for a part of a value.
const (
	olympusDefaultBits = 12
	olympusMaxBits     = 16
	olympusMaxPart     = 15
)

// olympusParams are the parameters of Olympus's coding, as the image
// processing IFD gives them (tags 0x0640 to 0x0649 and 0x0650 to
// 0x0653), each 0 where it gives none, as LibRaw takes it.
type olympusParams struct {
	lowBits      int32 // 0x0640: low bits of each value, written apart
	threshold    int32 // 0x0641: log2 of the predictor's threshold
	edge         int32 // 0x0642: the predictor at the image's edges
	fraction     int32 // 0x0643: bits coding a value's fraction of 4
	carryShift   int32 // 0x0644: the carry's shift (15 none)
	small        int32 // 0x0645: log2 of a small coded value
	run          int32 // 0x0646: small values in a row that switch bit counts
	runFloor     int32 // 0x0647: the least low bits past a run
	runOffset    int32 // 0x0648: the high bits a run's low bits ignore
	floor        int32 // 0x0649: the least low bits
	offset       int32 // 0x0650: the high bits the low bits ignore
	maxBits      int32 // 0x0651: the most low bits
	maxZeros     int32 // 0x0652: the zeros that end a high part's count
	headerLength int32 // 0x0653: the bytes of the header before the coding
}

// olympusSource is an Olympus ORF file's raw image (IFD0), its model as
// LibRaw names it, its maker note's camera type and image processing
// IFD, and its Exif IFD.
type olympusSource struct {
	t          rawTIFF
	ifd0       map[uint16]ifdEntry
	exif       map[uint16]ifdEntry
	model      string
	cameraType string
	note       rawTIFF
	processing map[uint16]ifdEntry
}

// olympusSource reads an ORF's maker note: "OLYMPUS" and its byte order
// and version, or "OM SYSTEM" and three bytes more, then an IFD whose
// offsets count from the note's head.
func (t rawTIFF) olympusSource(ifd0 map[uint16]ifdEntry) (rawSource, error) {
	s := olympusSource{t: t, ifd0: ifd0, model: libraw.NormalizedModel("Olympus", t.text(ifd0, tagModel))}
	exifAt, ok := t.first(ifd0, tagExifIFD)
	if !ok {
		return s, nil
	}
	var err error
	if s.exif, _, err = t.ifd(exifAt); err != nil {
		return nil, err
	}
	e, ok := s.exif[tagMakerNote]
	if !ok || e.typ != 7 {
		return s, nil
	}
	b, err := t.bytesOf(e)
	if err != nil {
		return nil, err
	}
	var orderAt, ifdAt int
	switch {
	case bytes.HasPrefix(b, []byte("OLYMPUS\x00")):
		orderAt, ifdAt = 8, 12
	case bytes.HasPrefix(b, []byte("OM SYSTEM\x00")):
		orderAt, ifdAt = 12, 16
	default:
		return s, nil
	}
	if len(b) < ifdAt+2 {
		return nil, fmt.Errorf("%w: an Olympus maker note of %d bytes", ErrDamaged, len(b))
	}
	switch string(b[orderAt : orderAt+2]) {
	case "II":
		s.note = rawTIFF{b: b, bo: binary.LittleEndian}
	case "MM":
		s.note = rawTIFF{b: b, bo: binary.BigEndian}
	default:
		return nil, fmt.Errorf("%w: an Olympus maker note of byte order %q", ErrDamaged, b[orderAt:orderAt+2])
	}
	main, _, err := s.note.ifd(uint32(ifdAt))
	if err != nil {
		return nil, fmt.Errorf("the maker note: %w", err)
	}
	s.cameraType = s.note.cameraType(main)
	if e, ok := main[tagOlympusProcessing]; ok {
		if len(e.raw) < 4 {
			return nil, fmt.Errorf("%w: an Olympus image processing IFD of no offset", ErrDamaged)
		}
		if s.processing, _, err = s.note.ifd(s.note.bo.Uint32(e.raw)); err != nil {
			return nil, fmt.Errorf("the maker note's image processing IFD: %w", err)
		}
	}
	return s, nil
}

// cameraType is the camera type a maker note's IFD names, as LibRaw
// reads it: its first five characters up to a NUL or a space; "" for
// none.
func (t rawTIFF) cameraType(ifd map[uint16]ifdEntry) string {
	e, ok := ifd[tagOlympusCamera]
	if !ok || (e.typ != 2 && e.typ != 7) {
		return ""
	}
	b, err := t.bytesOf(e)
	if err != nil {
		return ""
	}
	b = b[:min(len(b), 5)]
	if i := bytes.IndexAny(b, "\x00 \t\n\v\f\r"); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// value is the first value of the image processing IFD's tag, false for
// none.
func (s olympusSource) value(tag uint16) (uint32, bool) {
	return s.note.first(s.processing, tag)
}

// olympusRows is how many rows the raw image is decoded to: its height made
// even, as LibRaw makes it.
func olympusRows(h uint32) int { return int(h + h&1) }

func (s olympusSource) size() (image.Point, error) {
	w, okW := s.t.first(s.ifd0, tagImageWidth)
	h, okH := s.t.first(s.ifd0, tagImageLength)
	if !okW || !okH {
		return image.Point{}, fmt.Errorf("%w: an Olympus raw image of no size", ErrDamaged)
	}
	return s.crop(int(w), olympusRows(h)).Size(), nil
}

// crop is LibRaw's visible area of a w x h raw image: its raw width's
// trim and its camera type's.
func (s olympusSource) crop(w, h int) image.Rectangle {
	vw, vh := libraw.OlympusCrop(s.cameraType, w, h)
	return image.Rect(0, 0, vw, vh)
}

// develop develops the raw image: its samples less the maker note's
// black levels (the colour table's where it gives one), scaled to the
// colour table's white level (else full scale for its valid bits),
// through its EXIF CFA pattern (RGGB where it gives none), white
// balanced as the maker note says it was shot, through the camera's
// matrix of LibRaw's colour table to sRGB, cropped to LibRaw's visible
// area, turned as IFD0 says. A camera the table does not list is
// ErrUnsupported.
func (s olympusSource) develop(maxPixels int) (image.Image, error) {
	cam, ok := libraw.Lookup("Olympus", s.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Olympus %q", ErrUnsupported, s.model)
	}
	raw, err := s.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	c, err := s.cfa()
	if err != nil {
		return nil, err
	}
	levels, err := s.levels(cam)
	if err != nil {
		return nil, err
	}
	plane, err := levels.linearize(raw, c)
	if err != nil {
		return nil, err
	}
	return developCamera(plane, cam, s.balance(), rendering{cfa: &c, crop: s.crop(raw.w, raw.h), orientation: orientationOf(s.t, s.ifd0)})
}

// cfa is the Exif IFD's CFA pattern where it is one of 2x2 cells of
// red, green and blue; RGGB where there is none, or one of another
// size, as LibRaw takes it.
func (s olympusSource) cfa() (cfa, error) {
	c := cfa{rows: 2, cols: 2, colour: []int{0, 1, 1, 2}}
	e, ok := s.exif[tagExifCFAPattern]
	if !ok {
		return c, nil
	}
	b, err := s.t.bytesOf(e)
	if err != nil {
		return cfa{}, err
	}
	if len(b) < 8 || s.t.bo.Uint32(b) != 0x20002 {
		return c, nil
	}
	seen := [3]bool{}
	c.colour = make([]int, 4)
	for i, v := range b[4:8] {
		if v > 2 {
			return cfa{}, fmt.Errorf("%w: a CFA cell of colour %d", ErrUnsupported, v)
		}
		c.colour[i] = int(v)
		seen[v] = true
	}
	if !seen[0] || !seen[1] || !seen[2] {
		return cfa{}, fmt.Errorf("%w: a CFA pattern lacking a colour", ErrUnsupported)
	}
	return c, nil
}

// validBits are the bits the raw image's values take: the image
// processing IFD's, 12 where it gives none.
func (s olympusSource) validBits() (int, error) {
	v, ok := s.value(tagOlympusValidBits)
	switch {
	case !ok || v == 0:
		return olympusDefaultBits, nil
	case v > olympusMaxBits:
		return 0, fmt.Errorf("%w: an Olympus raw image of %d bits", ErrUnsupported, v)
	}
	return int(v), nil
}

// levels are the raw image's levels: the colour table's black where it
// gives a positive one, else the image processing IFD's (RGGB, at 12
// bits, four times that at 14), else none; the table's white, else full
// scale for the valid bits.
func (s olympusSource) levels(cam libraw.Camera) (rawLevels, error) {
	bits, err := s.validBits()
	if err != nil {
		return rawLevels{}, err
	}
	l := rawLevels{white: float64(int(1)<<bits - 1)}
	if cam.Maximum > 0 {
		l.white = float64(cam.Maximum)
	}
	if cam.Black > 0 {
		b := float64(cam.Black)
		l.black = [4]float64{b, b, b, b}
		return l, nil
	}
	e, ok := s.processing[tagOlympusBlack]
	if !ok {
		return l, nil
	}
	v, err := s.note.uints(e)
	if err != nil {
		return rawLevels{}, err
	}
	if len(v) != 4 {
		return rawLevels{}, fmt.Errorf("%w: Olympus black levels of %d values", ErrDamaged, len(v))
	}
	scale := 1.0
	if bits == 14 {
		scale = 4
	}
	for i, b := range v {
		l.black[i] = float64(b) * scale
	}
	return l, nil
}

// balance is the white balance as shot: the image processing IFD's red
// and blue multipliers, in 256ths of green; false for none.
func (s olympusSource) balance() shotBalance {
	e, ok := s.processing[tagOlympusWB]
	if !ok {
		return shotBalance{}
	}
	v, err := s.note.uints(e)
	if err != nil || len(v) < 2 || v[0] == 0 || v[1] == 0 {
		return shotBalance{}
	}
	return recordedBalance([3]float64{float64(v[0]) / 256, 1, float64(v[1]) / 256})
}

// params reads the coding's parameters; ErrUnsupported where the image
// processing IFD gives no header length, and so none.
func (s olympusSource) params() (olympusParams, error) {
	var v [len(olympusParamTags)]int32
	for i, tag := range olympusParamTags {
		x, _ := s.value(tag)
		v[i] = int32(x & 0xffff)
	}
	if _, ok := s.value(olympusParamTags[len(olympusParamTags)-1]); !ok {
		return olympusParams{}, fmt.Errorf("%w: an Olympus raw image of no coding parameters", ErrUnsupported)
	}
	p := olympusParams{v[0], v[1], v[2], v[3], v[4], v[5], v[6], v[7], v[8], v[9], v[10], v[11], max(1, v[12]), v[13]}
	if p.lowBits > olympusMaxPart || p.fraction > olympusMaxPart || p.threshold > 30 || p.carryShift > 31 {
		return olympusParams{}, fmt.Errorf("%w: Olympus coding parameters %+v", ErrDamaged, p)
	}
	return p, nil
}

// samples reads the raw image (IFD0's one strip of 14 or 16 bits a
// sample, uncompressed as its tags say) in Olympus's coding, as many rows
// as olympusRows says.
func (s olympusSource) samples(maxPixels int) (dngRaw, error) {
	t, ifd := s.t, s.ifd0
	w, okW := t.first(ifd, tagImageWidth)
	h, okH := t.first(ifd, tagImageLength)
	stored, okB := t.first(ifd, tagBitsPerSample)
	if !okW || !okH || !okB {
		return dngRaw{}, fmt.Errorf("%w: an Olympus raw image of no size or bits", ErrDamaged)
	}
	raw := dngRaw{w: int(w), h: olympusRows(h), spp: 1}
	if err := checkSize(raw.w, raw.h, maxPixels); err != nil {
		return dngRaw{}, err
	}
	compression, _ := t.first(ifd, tagCompression)
	offs, errO := t.uintsOf(ifd, tagStripOffsets)
	counts, errC := t.uintsOf(ifd, tagStripCounts)
	if errO != nil || errC != nil || len(offs) != 1 || len(counts) != 1 {
		return dngRaw{}, fmt.Errorf("%w: an Olympus raw image of no one strip", ErrUnsupported)
	}
	if compression > 1 || (stored != 14 && stored != 16) || 7*uint64(counts[0]) <= uint64(w)*uint64(h) {
		return dngRaw{}, fmt.Errorf("%w: an Olympus raw image of compression %d, %d bits and %d bytes for %dx%d", ErrUnsupported, compression, stored, counts[0], w, h)
	}
	data, ok := t.span(offs[0], counts[0])
	if !ok {
		return dngRaw{}, fmt.Errorf("%w: an Olympus raw image's %d bytes at %d past the file", ErrDamaged, counts[0], offs[0])
	}
	p, err := s.params()
	if err != nil {
		return dngRaw{}, err
	}
	raw.samples = make([]uint16, raw.w*raw.h)
	return raw, decodeOlympus(raw, data, p)
}

// decodeOlympus decodes Olympus's coding into raw, as LibRaw's
// olympus_load_raw does: past a header (headerLength bytes holding 1,
// then two zero bytes), each value a sign bit, the fraction's and the
// low bits, a high part as a count of zeros ended by a one (or, at
// maxZeros zeros, in the bits left to 15 and a bit skipped) and its low
// part in as many bits as the coded value two columns back (and the run
// of small ones before it) give, a difference from the neighbours two
// left, two up and two up and left, the carry of the column two back
// added. Data cut short, a header of another value, or a part of 16 bits
// or more, is damaged.
func decodeOlympus(raw dngRaw, data []byte, p olympusParams) error {
	n := int(p.headerLength)
	if n == 0 || n+2 > len(data) {
		return fmt.Errorf("%w: an Olympus coding header of %d bytes in %d", ErrDamaged, n, len(data))
	}
	var head uint64
	for _, b := range data[:n] {
		head = head<<8 | uint64(b)
	}
	if head != 1 || data[n] != 0 || data[n+1] != 0 {
		return fmt.Errorf("%w: an Olympus coding header of %x", ErrDamaged, data[:n+2])
	}
	r := &lj92Bits{b: data[n+2:], raw: true}
	var context [4]int32
	var lpred, pred1, glc, older int32
	for row := range raw.h {
		for col := range raw.w {
			prev := older
			older = glc
			psel := int32(0)
			if col > 1 && int32(1)<<(p.small&31) >= prev {
				psel = context[3] + 1
			}
			context[3], context[2] = context[2], psel
			wbits := p.floor
			if col > 1 {
				t1, t2 := p.offset, p.floor
				if psel >= p.run {
					t1, t2 = p.runOffset, p.runFloor
				}
				wbits = t2 + max(int32(bits.Len32(uint32(prev)&0xffff))-t1, -1) + 1 //nolint:gosec // a coded value's bits, as LibRaw counts them
			}
			wbits = min(wbits, p.maxBits)
			if wbits >= olympusMaxPart+1 {
				return fmt.Errorf("%w: row %d column %d: an Olympus value of %d low bits", ErrDamaged, row, col, wbits)
			}
			var code, fraction, low int32
			var err error
			if code, glc, fraction, low, err = olympusCode(r, wbits, p); err != nil {
				return fmt.Errorf("row %d column %d: %w", row, col, err)
			}
			var vbits int32
			v := pred1
			if col < 2 {
				v = 0
			}
			switch p.fraction {
			case 0:
			case 1:
				code = fraction + 2*(v+code)
				vbits = v + code>>1
			default:
				code = fraction + 4*(v+code)
				vbits = (code>>1)&^1 + v + code>>2
			}
			pred1 = context[0]
			context[0] = 0
			if p.carryShift != 15 {
				context[0] = vbits >> p.carryShift
			}
			w, nPred, nw := p.edge, p.edge, p.edge
			if col >= 2 {
				w = context[1]
			}
			if row >= 2 {
				nPred = int32(raw.samples[(row-2)*raw.w+col] >> p.lowBits)
				if col >= 2 {
					nw = int32(raw.samples[(row-2)*raw.w+col-2] >> p.lowBits)
				}
			}
			context[1] = lpred
			pred := olympusPredict(w, nPred, nw, int32(1)<<p.threshold)
			lpred = code + pred
			raw.samples[row*raw.w+col] = uint16(low + (code+pred)<<p.lowBits) //nolint:gosec // truncated to 16 bits, as LibRaw stores it
		}
	}
	return nil
}

// olympusCode reads a value's code: its sign bit, its fraction's bits,
// its low bits, its high part (a count of zeros ended by a one, or at
// maxZeros zeros the bits left to 15 and a bit skipped) and wbits bits
// below it; the code (the value, its bits flipped for a negative sign),
// the value, the fraction and the low bits. Data cut short is damaged.
func olympusCode(r *lj92Bits, wbits int32, p olympusParams) (code, glc, fraction, low int32, err error) {
	sign := int32(r.bits(1))                  //nolint:gosec // a bit
	fraction = int32(r.bits(int(p.fraction))) //nolint:gosec // at most 15 bits
	low = int32(r.bits(int(p.lowBits)))       //nolint:gosec // at most 15 bits
	high := int32(0)
	for r.bits(1) == 0 {
		if r.over {
			return 0, 0, 0, 0, fmt.Errorf("%w: Olympus's coding runs past its data", ErrDamaged)
		}
		if high++; high == p.maxZeros {
			high = int32(r.bits(int(olympusMaxPart - wbits))) //nolint:gosec // at most 15 bits
			r.bits(1)
			break
		}
	}
	glc = high<<wbits | int32(r.bits(int(wbits))) //nolint:gosec // at most 15 bits
	if r.over {
		return 0, 0, 0, 0, fmt.Errorf("%w: Olympus's coding runs past its data", ErrDamaged)
	}
	return glc ^ -sign, glc, fraction, low, nil
}

// olympusPredict is the prediction from the neighbours two left (w),
// two up (n) and two up and left (nw), as LibRaw's olympus_load_raw
// makes it with threshold t: n where w is between them, else w where n
// is at or below both, else an edge's gradient (n + w - nw) or, where
// both differ from nw by at most t, their mean.
func olympusPredict(w, n, nw, t int32) int32 {
	switch {
	case w >= n && nw >= w:
		return n
	case nw <= n && w >= n:
		return w
	case nw < n || w >= n:
		if nw <= w && w < n {
			return n
		}
		if abs32(n-nw) > t || abs32(w-nw) > t {
			return n + w - nw
		}
		return (n + w) >> 1
	}
	return w
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// isOlympus reports a maker LibRaw reads as Olympus's: OLYMPUS, or OM
// Digital Solutions.
func isOlympus(maker string) bool {
	return strings.HasPrefix(maker, "OLYMPUS") || strings.HasPrefix(maker, "OM Digi")
}
