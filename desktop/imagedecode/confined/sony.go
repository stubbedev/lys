package confined

import (
	"encoding/binary"
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The tags of a Sony ARW file read to develop its raw image: its tone
// curve, the private IFD of its encrypted SR2 block and that block's
// place, length and key, and, within the block, its black levels,
// white balance (in two orders) and white level.
const (
	tagSonyCurve      = 0x7010
	tagDNGPrivateData = 0xC634
	tagSR2Offset      = 0x7200
	tagSR2Length      = 0x7201
	tagSR2Key         = 0x7221
	tagSR2Black       = 0x7300
	tagSR2WBGRBG      = 0x7303
	tagSR2BlackRGGB   = 0x7310
	tagSR2WBRGGB      = 0x7313
	tagSR2White       = 0x787F
)

// The compressions a Sony raw image is stored in: uncompressed, Sony's
// own (cRAW, 8 bits a pixel in blocks; or 16 bits a sample), and
// lossless JPEG in tiles.
const (
	sonyUncompressed = 1
	sonyLossless6    = 6
	sonyLossless7    = 7
	sonyCompressed   = 32767
)

// maxSR2 bounds the encrypted block read.
const maxSR2 = 1 << 20

// sonySource is a Sony ARW file's raw image: IFD0, its model, and the
// raw image's IFD.
type sonySource struct {
	t     rawTIFF
	ifd0  map[uint16]ifdEntry
	ifd   map[uint16]ifdEntry
	model string
}

// sonySource finds an ARW file's raw image among IFD0 and its SubIFDs.
func (t rawTIFF) sonySource(ifd0 map[uint16]ifdEntry, subs []map[uint16]ifdEntry) (rawSource, error) {
	ifd, ok := t.rawIFD(ifd0, subs)
	if !ok {
		return nil, fmt.Errorf("%w: a Sony raw file of no raw image", ErrDamaged)
	}
	return sonySource{t: t, ifd0: ifd0, ifd: ifd, model: t.text(ifd0, tagModel)}, nil
}

// size is the raw image's visible size: LibRaw's crop of the camera's
// raw image of its size where it has one (libraw.CropOf), else its
// default crop's, else its own.
func (s sonySource) size() (image.Point, error) {
	if c, ok := s.crop(); ok {
		return c.Size(), nil
	}
	return s.t.fullSize(s.ifd)
}

// crop is LibRaw's visible area of the raw image, false where it gives
// none.
func (s sonySource) crop() (image.Rectangle, bool) {
	w, okW := s.t.first(s.ifd, tagImageWidth)
	h, okH := s.t.first(s.ifd, tagImageLength)
	if !okW || !okH {
		return image.Rectangle{}, false
	}
	c, ok := libraw.CropOf("Sony", s.model, int(w), int(h))
	if !ok {
		return image.Rectangle{}, false
	}
	vw, vh := c.Size(int(w), int(h))
	return image.Rect(0, 0, vw, vh), true
}

// develop develops the raw image: its samples read as stored, its black
// level (the encrypted block's, else the colour table's or Sony's
// default) taken off and scaled to its white level, through its CFA
// pattern (RGGB where it names none), white balanced as shot, through
// the camera's matrix of LibRaw's colour table to sRGB, cropped to its
// default crop, turned as IFD0 says. A camera the table does not list
// is ErrUnsupported.
func (s sonySource) develop(maxPixels int) (image.Image, error) {
	cam, ok := libraw.Lookup("Sony", s.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Sony %q", ErrUnsupported, s.model)
	}
	raw, err := s.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	sr2, err := s.sr2()
	if err != nil {
		return nil, err
	}
	c := cfa{rows: 2, cols: 2, colour: []int{0, 1, 1, 2}}
	if _, ok := s.ifd[tagCFAPattern]; ok {
		if c, err = s.t.cfaPattern(s.ifd); err != nil {
			return nil, err
		}
	}
	levels := s.levels(raw, sr2, cam)
	plane, err := levels.linearize(raw, c)
	if err != nil {
		return nil, err
	}
	crop, ok := s.crop()
	if !ok {
		if crop, err = s.t.defaultCrop(s.ifd, plane.w, plane.h); err != nil {
			return nil, err
		}
	}
	return developCamera(plane, cam, sr2.balance(), rendering{cfa: &c, crop: crop, orientation: orientationOf(s.t, s.ifd0)})
}

// samples reads the raw image's samples by its compression: cRAW (a
// byte a pixel: decodeARW2, through the tone curve), 16 bits a sample
// little-endian (compression 32767 or uncompressed), or lossless JPEG
// tiles of 2x2 pixels a sample.
func (s sonySource) samples(maxPixels int) (dngRaw, error) {
	t, ifd := s.t, s.ifd
	w, okW := t.first(ifd, tagImageWidth)
	h, okH := t.first(ifd, tagImageLength)
	if !okW || !okH {
		return dngRaw{}, fmt.Errorf("%w: a Sony raw image of no size", ErrDamaged)
	}
	if err := checkSize(int(w), int(h), maxPixels); err != nil {
		return dngRaw{}, err
	}
	compression, _ := t.first(ifd, tagCompression)
	segs, segW, segH, err := t.segments(ifd, int(w), int(h))
	if err != nil {
		return dngRaw{}, err
	}
	raw := dngRaw{w: int(w), h: int(h), spp: 1, samples: make([]uint16, int(w)*int(h))}
	stored := 0
	for _, seg := range segs {
		stored += len(seg.data)
	}
	switch {
	case (compression == sonyCompressed || compression == sonyUncompressed) && stored == 2*raw.w*raw.h && len(segs) == 1:
		for i := range raw.samples {
			raw.samples[i] = binary.LittleEndian.Uint16(segs[0].data[2*i:])
		}
	case compression == sonyCompressed && stored == raw.w*raw.h && len(segs) == 1:
		curve, err := s.curve()
		if err != nil {
			return dngRaw{}, err
		}
		decodeARW2(raw, segs[0].data, curve)
	case compression == sonyLossless6 || compression == sonyLossless7:
		for i, seg := range segs {
			if err := sonyTile(raw, seg, segW, segH); err != nil {
				return dngRaw{}, fmt.Errorf("tile %d: %w", i, err)
			}
		}
	default:
		return dngRaw{}, fmt.Errorf("%w: a Sony raw image of compression %d in %d bytes for %dx%d", ErrUnsupported, compression, stored, raw.w, raw.h)
	}
	return raw, nil
}

// decodeARW2 decodes cRAW: each row in 16-byte blocks of 16 pixels of
// one colour, every other column, a block of even columns and one of
// odd covering 32 columns. A block holds its largest and smallest
// value (11 bits) and their places (4 bits), then the 14 others as
// 7-bit steps above the smallest, each shifted by as many bits as make
// the range fit, little-endian. A value is then looked up in the tone
// curve at twice itself.
func decodeARW2(raw dngRaw, data []byte, curve []uint16) {
	var pix [16]int
	for row := range raw.h {
		line := data[row*raw.w : (row+1)*raw.w]
		col := 0
		for b := 0; b+16 <= len(line) && col < raw.w-30; b += 16 {
			block := line[b : b+16]
			word := binary.LittleEndian.Uint32(block)
			top, bottom := int(word&0x7ff), int(word>>11&0x7ff)
			imax, imin := int(word>>22&0xf), int(word>>26&0xf)
			shift := 0
			for shift < 4 && 0x80<<shift <= top-bottom {
				shift++
			}
			bit := 30
			for i := range pix {
				switch i {
				case imax:
					pix[i] = top
				case imin:
					pix[i] = bottom
				default:
					word := int(block[bit>>3])
					if bit>>3+1 < len(block) {
						word |= int(block[bit>>3+1]) << 8
					}
					step := word >> (bit & 7) & 0x7f
					pix[i] = min(step<<shift+bottom, 0x7ff)
					bit += 7
				}
			}
			for _, v := range pix {
				raw.samples[row*raw.w+col] = curve[v<<1]
				col += 2
			}
			if col&1 == 1 {
				col--
			} else {
				col -= 31
			}
		}
	}
}

// sonyTile reads a lossless JPEG tile of Sony's: each sample four
// components, the 2x2 pixels at twice its place.
func sonyTile(raw dngRaw, seg tiffSegment, segW, segH int) error {
	j, err := decodeLJ92(seg.data, segW*segH)
	if err != nil {
		return err
	}
	if j.comps != 4 {
		return fmt.Errorf("%w: a Sony lossless tile of %d components", ErrUnsupported, j.comps)
	}
	for r := range j.rows {
		for c := range j.cols {
			for k := range 4 {
				x, y := seg.x0+2*c+k%2, seg.y0+2*r+k/2
				if x < raw.w && y < raw.h && 2*c < segW && 2*r < segH {
					raw.samples[y*raw.w+x] = j.samples[(r*j.cols+c)*4+k]
				}
			}
		}
	}
	return nil
}

// curve is the tone curve cRAW's values go through (tag 0x7010, in the
// raw IFD or IFD0): four knees, each of 12 bits, dividing 0..4095 into
// five spans whose steps double, 1 to 16; the identity where there is
// none.
func (s sonySource) curve() ([]uint16, error) {
	curve := make([]uint16, 1<<12)
	for i := range curve {
		curve[i] = uint16(i)
	}
	knees, err := s.t.numbers(s.ifd, tagSonyCurve)
	if err != nil {
		return nil, err
	}
	if knees == nil {
		if knees, err = s.t.numbers(s.ifd0, tagSonyCurve); err != nil {
			return nil, err
		}
	}
	if knees == nil {
		return curve, nil
	}
	if len(knees) != 4 {
		return nil, fmt.Errorf("%w: a Sony tone curve of %d knees", ErrDamaged, len(knees))
	}
	bounds := [6]int{0, 0, 0, 0, 0, 4095}
	for i, k := range knees {
		bounds[i+1] = int(k) >> 2 & 0xfff
	}
	for i := range 5 {
		for j := bounds[i] + 1; j <= bounds[i+1] && j < len(curve); j++ {
			curve[j] = curve[j-1] + 1<<i
		}
	}
	return curve, nil
}

// sr2Block is what an ARW's encrypted SR2 block says: its tags.
type sr2Block map[uint16][]uint16

// sr2 reads and decrypts the SR2 block IFD0's private data leads to,
// and reads its tags; none where the file has none.
func (s sonySource) sr2() (sr2Block, error) {
	priv, ok := s.t.first(s.ifd0, tagDNGPrivateData)
	if !ok {
		return sr2Block{}, nil
	}
	ifd, _, err := s.t.ifd(priv)
	if err != nil {
		return nil, err
	}
	off, okO := s.t.first(ifd, tagSR2Offset)
	n, okN := s.t.first(ifd, tagSR2Length)
	key, okK := s.t.first(ifd, tagSR2Key)
	if !okO || !okN || !okK {
		return sr2Block{}, nil
	}
	if n > maxSR2 || n%4 != 0 {
		return nil, fmt.Errorf("%w: an SR2 block of %d bytes", ErrDamaged, n)
	}
	enc, ok := s.t.span(off, n)
	if !ok {
		return nil, fmt.Errorf("%w: an SR2 block of %d bytes at %d past the file", ErrDamaged, n, off)
	}
	block := sonyDecrypt(enc, key)
	return readSR2(block, off, s.t.bo)
}

// sonyDecrypt is data, a whole number of 32-bit words, decrypted with
// Sony's key stream: 127 words seeded from key by a linear congruential
// generator and a shift-register mix, then each word of the stream the
// XOR of the ones 1 and 65 after it, applied big-endian.
func sonyDecrypt(data []byte, key uint32) []byte {
	var pad [128]uint32
	for p := range 4 {
		key = key*48828125 + 1
		pad[p] = key
	}
	pad[3] = pad[3]<<1 | (pad[0]^pad[2])>>31
	for p := 4; p < 127; p++ {
		pad[p] = (pad[p-4]^pad[p-2])<<1 | (pad[p-3]^pad[p-1])>>31
	}
	out := make([]byte, len(data))
	p := 127
	for i := 0; i+4 <= len(data); i += 4 {
		pad[p&127] = pad[(p+1)&127] ^ pad[(p+65)&127]
		binary.BigEndian.PutUint32(out[i:], binary.BigEndian.Uint32(data[i:])^pad[p&127])
		p++
	}
	return out
}

// readSR2 reads the decrypted block as an IFD whose offsets are the
// file's, the block lying at base: each tag's SHORT values.
func readSR2(block []byte, base uint32, bo binary.ByteOrder) (sr2Block, error) {
	if len(block) < 2 {
		return nil, fmt.Errorf("%w: an SR2 block of %d bytes", ErrDamaged, len(block))
	}
	n := int(bo.Uint16(block))
	if n > maxIFDEntries || 2+12*n > len(block) {
		return nil, fmt.Errorf("%w: an SR2 IFD of %d entries in %d bytes", ErrDamaged, n, len(block))
	}
	out := sr2Block{}
	for i := range n {
		e := block[2+12*i:]
		tag, typ, count := bo.Uint16(e), bo.Uint16(e[2:]), bo.Uint32(e[4:])
		if typ != 3 || count == 0 || count > 16 {
			continue
		}
		at := uint64(2 + 12*i + 8)
		if count > 2 {
			at = uint64(bo.Uint32(e[8:])) - uint64(base)
			if uint64(bo.Uint32(e[8:])) < uint64(base) {
				return nil, fmt.Errorf("%w: SR2 tag %#x before its block", ErrDamaged, tag)
			}
		}
		if at+2*uint64(count) > uint64(len(block)) {
			return nil, fmt.Errorf("%w: SR2 tag %#x past its block", ErrDamaged, tag)
		}
		v := make([]uint16, count)
		for k := range v {
			v[k] = bo.Uint16(block[at+2*uint64(k):])
		}
		out[tag] = v
	}
	return out, nil
}

// balance is the white balance as shot, red, green and blue
// multipliers: tag 0x7313's (RGGB) or 0x7303's (GRBG); false for none.
func (b sr2Block) balance() shotBalance {
	if v := b[tagSR2WBRGGB]; len(v) == 4 && v[0] > 0 && v[1] > 0 && v[3] > 0 {
		return recordedBalance([3]float64{float64(v[0]), float64(v[1]), float64(v[3])})
	}
	if v := b[tagSR2WBGRBG]; len(v) == 4 && v[0] > 0 && v[1] > 0 && v[2] > 0 {
		return recordedBalance([3]float64{float64(v[1]), float64(v[0]), float64(v[2])})
	}
	return shotBalance{}
}

// rawLevels are a raw image's black level by colour, red, green on
// red's rows, green on blue's, blue (RGGB order), or else by pixel, and
// its white level.
type rawLevels struct {
	black  [4]float64
	pixels blackBlock
	white  float64
}

// blackBlock is a black level for each pixel of a square block of side
// pixels (0 none), row by row, repeating from origin.
type blackBlock struct {
	side   int
	v      []float64
	origin image.Point
}

// at is the black level of pixel (x, y).
func (b blackBlock) at(x, y int) float64 {
	return b.v[((y-b.origin.Y)%b.side+b.side)%b.side*b.side+((x-b.origin.X)%b.side+b.side)%b.side]
}

// levels are the raw image's levels: the colour table's black where it
// gives a positive one, else LibRaw's for the camera's raw image of its
// size where it sets one, else the SR2 block's (0x7310 in RGGB order,
// 0x7300 in RGBG), else Sony's 512 for cRAW and 128 at 12 bits scaled to
// the bits for others, where the sensor is wider than 3888 pixels; the
// table's white, else the SR2 block's (0x787F), else full scale.
func (s sonySource) levels(raw dngRaw, sr2 sr2Block, cam libraw.Camera) rawLevels {
	var l rawLevels
	bits, _ := s.t.first(s.ifd, tagBitsPerSample)
	compression, _ := s.t.first(s.ifd, tagCompression)
	cRAW := compression == sonyCompressed && bits == 8
	if !cRAW && bits < 12 {
		bits = 14
	}
	crop, cropped := libraw.CropOf("Sony", s.model, raw.w, raw.h)
	switch v, w := sr2[tagSR2BlackRGGB], sr2[tagSR2Black]; {
	case cam.Black > 0:
		b := float64(cam.Black)
		l.black = [4]float64{b, b, b, b}
	case cropped && crop.SetsBlack:
		b := float64(crop.Black)
		l.black = [4]float64{b, b, b, b}
	case len(v) == 4:
		l.black = [4]float64{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}
	case len(w) == 4:
		l.black = [4]float64{float64(w[0]), float64(w[1]), float64(w[3]), float64(w[2])}
	case raw.w > 3888 && cRAW:
		l.black = [4]float64{512, 512, 512, 512}
	case raw.w > 3888:
		b := float64(int(128) << (bits - 12))
		l.black = [4]float64{b, b, b, b}
	}
	switch v := sr2[tagSR2White]; {
	case cam.Maximum > 0:
		l.white = float64(cam.Maximum)
	case len(v) >= 1:
		l.white = float64(v[0])
	case cRAW:
		l.white = 1<<14 - 1
	default:
		l.white = float64(int(1)<<bits - 1)
	}
	return l
}

// linearize is raw's samples less the black of their pixel, else of
// their colour (a green's of a 2x2 pattern by whether red or blue shares
// its row of c, of another the green on red's rows), scaled to the
// white, clipped to 0..1.
func (l rawLevels) linearize(raw dngRaw, c cfa) (samplePlane, error) {
	black := make([]float64, c.rows*c.cols)
	for y := range c.rows {
		redRow := false
		for x := range c.cols {
			redRow = redRow || c.at(x, y) == 0
		}
		for x := range c.cols {
			switch c.at(x, y) {
			case 0:
				black[y*c.cols+x] = l.black[0]
			case 2:
				black[y*c.cols+x] = l.black[3]
			default:
				black[y*c.cols+x] = l.black[1]
				if c.rows == 2 && c.cols == 2 && !redRow {
					black[y*c.cols+x] = l.black[2]
				}
			}
		}
	}
	out := samplePlane{w: raw.w, h: raw.h, spp: 1, v: make([]float32, len(raw.samples))}
	for y := range raw.h {
		for x := range raw.w {
			b := black[(y%c.rows)*c.cols+x%c.cols]
			if l.pixels.side > 0 {
				b = l.pixels.at(x, y)
			}
			span := l.white - b
			if !(span > 0) {
				return samplePlane{}, fmt.Errorf("%w: a white level %v at or below its black level %v", ErrDamaged, l.white, b)
			}
			v := (float64(raw.samples[y*raw.w+x]) - b) / span
			out.v[y*raw.w+x] = float32(math.Min(math.Max(v, 0), 1))
		}
	}
	return out, nil
}
