package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The places of a RAF header: its length read, and where it places its
// preview, its Fujifilm directory and its raw block (each an offset and
// a length, big-endian).
const (
	rafHeader  = 108
	rafPreview = 84
	rafDir     = 92
	rafBlock   = 100
	rafEXIF    = 12
	// rafMaxSide bounds a raw image's sides, as LibRaw's 64000 does.
	rafMaxSide = 64000
)

// The tags of a RAF's Fujifilm directory read to develop its raw image:
// the raw image's size, its crop's origin and size, the image's size,
// the sensor's layout, an X-Trans pattern, the white balance as shot
// and black levels (GRGB), and RAFData.
const (
	tagFujiRawSize    = 0x0100
	tagFujiCropOrigin = 0x0110
	tagFujiCropSize   = 0x0111
	tagFujiImageSize  = 0x0121
	tagFujiLayout     = 0x0130
	tagFujiXTrans     = 0x0131
	tagFujiWB         = 0x2FF0
	tagFujiBlack      = 0x4000
	tagFujiRAFData    = 0xC000
)

// The tags of a RAF's raw block, a TIFF whose tag 0xF000 leads to
// Fujifilm's raw IFD: its width, height, bits, packing, strip, length,
// black levels and white balance as shot (GRB).
const (
	tagFujiRawIFD = 0xF000
	tagFujiWidth  = 0xF001
	tagFujiHeight = 0xF002
	tagFujiBits   = 0xF003
	tagFujiPacked = 0xF006
	tagFujiStrip  = 0xF007
	tagFujiBytes  = 0xF008
	tagFujiLevels = 0xF00A
	tagFujiAsShot = 0xF00E
)

// The tag of a Fujifilm maker note giving its crop mode, and the modes
// LibRaw sizes the image by: none, the GFX's full-frame crop, and the
// electronic shutter's.
const (
	tagFujiCropMode    = 0x104D
	fujiCropNone       = 0
	fujiCropFullFrame  = 1
	fujiCropElectronic = 4
)

// The RAFData generations LibRaw tells apart: none, those of a size table
// (1 to 4), and the X-A line's 4096 bytes of white balances.
const (
	rafDataNone = 0
	rafData4096 = 4096
	// rafDataTable is the least length of a RAFData of a size table.
	rafDataTable = 20000
	// rafDataWRTS marks generation 4's header.
	rafDataWRTS = 0x53545257
)

// The levels LibRaw gives a RAF: the white level of a Bayer camera not
// of the X series, and of the GFX 100's 16 bits.
const (
	rafNonXWhite = 0x3e00
	rafWhite16   = 0xffff
)

// rafStoring is how a RAF stores its raw samples, as LibRaw tells them
// apart: bit-packed (the raw IFD's tag 0xF006), 16
// bits each (a strip of two bytes a sample), 14 bits each packed (of
// seven bytes for four samples), compressed (a strip of neither, led by
// a compressed header), or another way lys does not read.
type rafStoring int

const (
	rafBitPacked rafStoring = iota
	rafUnpacked
	rafPacked14
	rafCompressed
	rafOther
)

// rafRaw is a RAF's raw image, as LibRaw reads it: its maker note's crop
// mode, model as LibRaw names it, the Fujifilm directory's sizes, crop,
// layout, X-Trans pattern from the raw image's origin (none of a Bayer
// sensor), levels and RAFData, and the raw IFD's.
type rafRaw struct {
	b           []byte
	model       string
	order       binary.ByteOrder
	cropMode    int
	rawW, rawH  int
	bits        int
	strip       []byte
	storing     rafStoring
	compressed  fujiHeader
	width       int
	height      int
	insetTop    int
	insetLeft   int
	insetW      int
	insetH      int
	sensorFlags [2]byte
	xtrans      cfa
	generation  int
	sizes       [2]int
	black       [4]int
	hasBlack    bool
	levels      []uint32
	wb          [3]float64
	hasWB       bool
}

// rafSource is a RAF's raw image, read from its header, its preview's
// EXIF block (at 12 bytes into the preview, as LibRaw reads it: a TIFF
// naming the maker, the model and the byte order of the raw samples,
// and holding the maker note), its Fujifilm directory and its raw
// block; errNoRawSource for one whose preview names no FUJIFILM.
func rafSource(data, preview []byte) (rawSource, error) {
	if len(preview) < rafEXIF+8 {
		return nil, errNoRawSource
	}
	block := preview[rafEXIF:]
	var t rawTIFF
	switch string(block[:2]) {
	case "II":
		t = rawTIFF{b: block, bo: binary.LittleEndian}
	case "MM":
		t = rawTIFF{b: block, bo: binary.BigEndian}
	default:
		return nil, errNoRawSource
	}
	ifd0, _, err := t.ifd(t.bo.Uint32(block[4:]))
	if err != nil || strings.TrimSpace(t.text(ifd0, tagMake)) != "FUJIFILM" {
		return nil, errNoRawSource
	}
	r := rafRaw{b: data, order: t.bo, model: fujiModel(t.text(ifd0, tagModel))}
	if r.cropMode, err = t.fujiCropMode(ifd0); err != nil {
		return nil, err
	}
	be := binary.BigEndian
	if err := r.readDir(be.Uint32(data[rafDir:])); err != nil {
		return nil, fmt.Errorf("the Fujifilm directory: %w", err)
	}
	if err := r.readBlock(be.Uint32(data[rafBlock:])); err != nil {
		return nil, fmt.Errorf("the raw block: %w", err)
	}
	return r, nil
}

// fujiModel is LibRaw's name of a Fujifilm camera of EXIF model model:
// without its maker's name, nor FinePix.
func fujiModel(model string) string {
	if len(model) > 9 && strings.EqualFold(model[:9], "FUJIFILM ") {
		model = model[9:]
	}
	if m, ok := strings.CutPrefix(model, "FinePix"); ok {
		model = strings.TrimPrefix(m, " ")
	}
	return model
}

// fujiCropMode is the crop mode of the maker note of the Exif IFD
// ifd0 leads to: "FUJIFILM", then an IFD 12 bytes in whose offsets are
// the note's, little-endian; none where there is no such note.
func (t rawTIFF) fujiCropMode(ifd0 map[uint16]ifdEntry) (int, error) {
	at, ok := t.first(ifd0, tagExifIFD)
	if !ok {
		return fujiCropNone, nil
	}
	exifIFD, _, err := t.ifd(at)
	if err != nil {
		return 0, err
	}
	e, ok := exifIFD[tagMakerNote]
	if !ok || e.typ != 7 {
		return fujiCropNone, nil
	}
	b, err := t.bytesOf(e)
	if err != nil {
		return 0, err
	}
	if !bytes.HasPrefix(b, []byte("FUJIFILM")) {
		return fujiCropNone, nil
	}
	note := rawTIFF{b: b, bo: binary.LittleEndian}
	tags, _, err := note.ifd(12)
	if err != nil {
		return 0, fmt.Errorf("the maker note: %w", err)
	}
	v, _ := note.first(tags, tagFujiCropMode)
	return int(v), nil
}

// readDir reads the Fujifilm directory at off, as LibRaw's parse_fuji
// does: a count of entries (none past 255), each a tag, a length and
// that many bytes, big-endian.
func (r *rafRaw) readDir(off uint32) error {
	be := binary.BigEndian
	if uint64(off)+4 > uint64(len(r.b)) {
		return fmt.Errorf("%w: a Fujifilm directory at %d past the file", ErrDamaged, off)
	}
	n := be.Uint32(r.b[off:])
	if n > 255 {
		return nil
	}
	at := uint64(off) + 4
	hasRawSize := false
	var err error
	for range n {
		if at+4 > uint64(len(r.b)) {
			return fmt.Errorf("%w: a Fujifilm directory entry at %d past the file", ErrDamaged, at)
		}
		tag, size := be.Uint16(r.b[at:]), uint64(be.Uint16(r.b[at+2:]))
		if at+4+size > uint64(len(r.b)) {
			return fmt.Errorf("%w: Fujifilm tag %#x of %d bytes past the file", ErrDamaged, tag, size)
		}
		v := r.b[at+4 : at+4+size]
		at += 4 + size
		short := func(i int) int {
			if 2*i+2 > len(v) {
				return 0
			}
			return int(be.Uint16(v[2*i:]))
		}
		switch tag {
		case tagFujiRawSize:
			hasRawSize = true
		case tagFujiCropOrigin:
			if hasRawSize {
				r.insetTop, r.insetLeft = short(0), short(1)
			}
		case tagFujiCropSize:
			if hasRawSize {
				r.insetH, r.insetW = short(0), short(1)
			}
		case tagFujiImageSize:
			r.height, r.width = short(0), short(1)
			if r.width == 4284 {
				r.width += 3
			}
		case tagFujiLayout:
			if len(v) >= 2 {
				r.sensorFlags = [2]byte{v[0], v[1]}
			}
		case tagFujiXTrans:
			if r.xtrans, err = xtransPattern(v); err != nil {
				return err
			}
		case tagFujiWB:
			grgb := [4]int{short(0), short(1), short(2), short(3)}
			if size == 16 {
				for i := range grgb {
					grgb[i] = (grgb[i] + short(4+i)) / 2
				}
			}
			r.wb, r.hasWB = [3]float64{float64(grgb[1]), float64(grgb[0]), float64(grgb[3])}, true
		case tagFujiBlack:
			if size != 8 && size != 16 {
				continue
			}
			grgb := [4]int{short(0), short(1), short(2), short(3)}
			if size == 16 {
				for i := range grgb {
					grgb[i] = (grgb[i] + short(4+i)) / 2
				}
			}
			r.black, r.hasBlack = [4]int{grgb[1], grgb[0], grgb[2], grgb[3]}, true
		case tagFujiRAFData:
			r.readRAFData(v)
		}
	}
	return nil
}

// xtransPattern is the 6x6 X-Trans pattern of the directory's tag
// 0x0131, as LibRaw reads it: its 36 colours last first, each clipped
// to 0..2; damaged unless of 36 and a pattern Markesteijn's demosaic
// takes (isXTrans), as LibRaw's xtrans_interpolate throws.
func xtransPattern(v []byte) (cfa, error) {
	if len(v) != 36 {
		return cfa{}, fmt.Errorf("%w: an X-Trans pattern of %d colours", ErrDamaged, len(v))
	}
	c := cfa{rows: 6, cols: 6, colour: make([]int, 36)}
	for i, b := range v {
		c.colour[35-i] = min(int(b), 2)
	}
	if !isXTrans(c) {
		return cfa{}, fmt.Errorf("%w: an X-Trans pattern %v Markesteijn's demosaic does not take", ErrDamaged, c.colour)
	}
	return c, nil
}

// readRAFData reads RAFData as LibRaw does: of 4096 bytes, the X-A
// line's; of more than 20000, a size table whose generation its head
// gives (1: a count, 2: a version and 0, 3: 0 and a version, 4: that and
// WRTS), the table's first pair the image's size, little-endian.
func (r *rafRaw) readRAFData(v []byte) {
	le := binary.LittleEndian
	switch {
	case len(v) == rafData4096:
		r.generation = rafData4096
		return
	case len(v) <= rafDataTable:
		return
	}
	b01, b23 := le.Uint16(v), le.Uint16(v[2:])
	at := 0
	switch {
	case b01 != 0 && b23 == 0 && b01 < 10000:
		r.generation, at = 1, 0
	case b01 > 10000 && b23 == 0:
		r.generation, at = 2, 4
	case b01 == 0 && le.Uint32(v[4:]) != rafDataWRTS:
		r.generation, at = 3, 4
	case b01 == 0:
		r.generation, at = 4, 8
	}
	r.sizes = [2]int{int(le.Uint32(v[at:])), int(le.Uint32(v[at+4:]))}
}

// readBlock reads the raw block at off, a TIFF whose tag 0xF000 leads
// to Fujifilm's raw IFD, its offsets the block's.
func (r *rafRaw) readBlock(off uint32) error {
	if uint64(off)+8 > uint64(len(r.b)) {
		return fmt.Errorf("%w: a raw block at %d past the file", ErrDamaged, off)
	}
	block := r.b[off:]
	var t rawTIFF
	switch string(block[:2]) {
	case "II":
		t = rawTIFF{b: block, bo: binary.LittleEndian}
	case "MM":
		t = rawTIFF{b: block, bo: binary.BigEndian}
	default:
		return fmt.Errorf("%w: a raw block of no TIFF raw IFD", ErrUnsupported)
	}
	ifd0, _, err := t.ifd(t.bo.Uint32(block[4:]))
	if err != nil {
		return err
	}
	sub, ok := t.first(ifd0, tagFujiRawIFD)
	if !ok {
		return fmt.Errorf("%w: a raw block of no Fujifilm raw IFD", ErrUnsupported)
	}
	ifd, _, err := t.ifd(sub)
	if err != nil {
		return err
	}
	w, okW := t.first(ifd, tagFujiWidth)
	h, okH := t.first(ifd, tagFujiHeight)
	bits, okB := t.first(ifd, tagFujiBits)
	at, okS := t.first(ifd, tagFujiStrip)
	n, okN := t.first(ifd, tagFujiBytes)
	if !okW || !okH || !okB || !okS || !okN {
		return fmt.Errorf("%w: a Fujifilm raw IFD of no size, bits or strip", ErrDamaged)
	}
	if w > rafMaxSide || h > rafMaxSide {
		return fmt.Errorf("%w: a Fujifilm raw image of %dx%d", ErrDamaged, w, h)
	}
	r.rawW, r.rawH, r.bits = int(w), int(h), int(bits)
	_, packed := ifd[tagFujiPacked]
	if r.strip, ok = t.span(at, n); !ok {
		return r.readMisSizedStrip(block, at, n)
	}
	r.storing = rafStoringOf(packed, len(r.strip), r.rawW, r.rawH)
	if r.storing == rafOther {
		r.compressed, ok = fujiHeaderOf(r.strip)
		if ok {
			r.storing = rafCompressed
		}
	}
	if e, ok := ifd[tagFujiLevels]; ok {
		if r.levels, err = t.uints(e); err != nil {
			return err
		}
	}
	if e, ok := ifd[tagFujiAsShot]; ok {
		v, err := t.uints(e)
		if err != nil {
			return err
		}
		if len(v) >= 3 {
			r.wb, r.hasWB = [3]float64{float64(v[1]), float64(v[0]), float64(v[2])}, true
		}
	}
	return nil
}

// readMisSizedStrip reads a strip of n bytes at at of the raw block
// that reaches past the file: the X-H2S's, whose strip of two bytes a
// sample may be compressed, as LibRaw reads it, its compressed header
// from at to the file's end; else damaged.
func (r *rafRaw) readMisSizedStrip(block []byte, at, n uint32) error {
	if r.model == "X-H2S" && int64(n) == 2*int64(r.rawW)*int64(r.rawH) && int64(at) < int64(len(block)) {
		if h, ok := fujiHeaderOf(block[at:]); ok {
			r.strip, r.storing, r.compressed = block[at:], rafCompressed, h
			return nil
		}
	}
	return fmt.Errorf("%w: a raw strip of %d bytes at %d past the file", ErrDamaged, n, at)
}

// rafStoringOf is how a strip of n bytes stores a w x h raw image, as
// LibRaw tells: bit-packed where the raw IFD says so, else by the
// strip's length.
func rafStoringOf(packed bool, n, w, h int) rafStoring {
	switch {
	case packed:
		return rafBitPacked
	case n == 2*w*h:
		return rafUnpacked
	case n == w*h*7/4:
		return rafPacked14
	}
	return rafOther
}

// rafArea is a RAF's visible area, the CFA pattern of its raw image from
// its origin, and the crop table's entry for it.
type rafArea struct {
	rect image.Rectangle
	cfa  cfa
	crop libraw.FujiCrop
}

// area is LibRaw's visible area, its CFA pattern and the crop table's
// entry: the image size (the directory's,
// the size table's where RAFData has one and no crop mode, the raw
// image's in the full-frame crop, its height in the electronic shutter's)
// centred in the raw image on even margins; then the crop table's
// adjustment for its raw width, crop mode and model; else, of a file of
// no RAFData, the directory's crop. Of an X-Trans sensor (where the crop
// table sets no Bayer pattern) its left and top are made multiples of
// six by as many columns and rows less, its pattern the directory's;
// else they are made even by a column and a row less, its pattern the
// crop table's (RGGB where it sets none) at the area's origin before.
func (r rafRaw) area() (rafArea, error) {
	w, h := r.width, r.height
	if w == 0 {
		w = r.rawW
	}
	if h == 0 {
		h = r.rawH
	}
	switch {
	case r.cropMode == fujiCropNone && r.generation != rafDataNone && r.generation != rafData4096:
		w, h = r.sizes[0], r.sizes[1]
	case r.cropMode == fujiCropFullFrame:
		w, h = r.rawW, r.rawH
	case r.cropMode == fujiCropElectronic:
		h = r.rawH
	}
	top, left := 0, 0
	if r.rawH >= h {
		top = (r.rawH - h) >> 2 << 1
	}
	if r.rawW >= w {
		left = (r.rawW - w) >> 2 << 1
	}
	var crop libraw.FujiCrop
	if r.generation != rafData4096 {
		var ok bool
		crop, ok = libraw.FujiCropOf(libraw.FujiRaw{RAFData: r.generation != rafDataNone, Width: r.rawW, InsetLeft: r.insetLeft, CropMode: r.cropMode, Model: r.model})
		switch {
		case ok:
			if crop.Unsupported {
				return rafArea{}, fmt.Errorf("%w: a Fujifilm raw image of %d columns", ErrUnsupported, r.rawW)
			}
			if crop.SetsLeft {
				left = crop.Left
			}
			if crop.SetsTop {
				top = crop.Top
			}
			if crop.Width > 0 {
				w = crop.Width
			}
			if crop.Height > 0 {
				h = crop.Height
			}
			if crop.FullHeight {
				h = r.rawH
			}
			if crop.TrimWidth > 0 {
				w = r.rawW - crop.TrimWidth
			}
			if crop.TrimHeight > 0 {
				h = r.rawH - crop.TrimHeight
			}
			h -= crop.HeightLess
			if crop.Inset && r.insetFits() {
				top, left, w, h = r.insetTop, r.insetLeft, r.insetW, r.insetH
			}
		case r.generation == rafDataNone && !strings.HasPrefix(r.model, "S6000") && !strings.HasPrefix(r.model, "S6500") && r.insetFits():
			top, left, w, h = r.insetTop, r.insetLeft, r.insetW, r.insetH
		}
	}
	area := rafArea{crop: crop}
	step := 2
	if r.xtrans.rows != 0 && crop.CFA == libraw.PatternNone {
		step, area.cfa = 6, r.xtrans
	} else {
		area.cfa = rafCFA(crop, image.Pt(left, top))
	}
	if d := (step - top%step) % step; d > 0 {
		top, h = top+d, h-d
	}
	if d := (step - left%step) % step; d > 0 {
		left, w = left+d, w-d
	}
	area.rect = image.Rect(left, top, left+w, top+h)
	if area.rect.Empty() || !area.rect.In(image.Rect(0, 0, r.rawW, r.rawH)) {
		return rafArea{}, fmt.Errorf("%w: a visible area %v of a %dx%d raw image", ErrDamaged, area.rect, r.rawW, r.rawH)
	}
	return area, nil
}

// insetFits reports whether the directory's crop is of a size within
// the raw image's, as LibRaw takes it.
func (r rafRaw) insetFits() bool {
	return r.insetW > 0 && r.insetW <= r.rawW && r.insetH > 0 && r.insetH <= r.rawH
}

// rafCFA is the CFA pattern LibRaw anchors at anchor: crop's, else
// RGGB.
func rafCFA(crop libraw.FujiCrop, anchor image.Point) cfa {
	pattern := 0
	if crop.CFA != libraw.PatternNone {
		pattern = int(crop.CFA - libraw.PatternRGGB)
	}
	return anchoredBayer(pattern, anchor.X, anchor.Y)
}

func (r rafRaw) size() (image.Point, error) {
	if err := r.supported(); err != nil {
		return image.Point{}, err
	}
	a, err := r.area()
	return a.rect.Size(), err
}

// supported is ErrUnsupported for a raw image lys does not develop: a
// SuperCCD's (its layout's second byte lacking bit 3, or its first's top
// bit set), bit-packed or lossy compressed samples, or compressed
// samples of another size than the raw IFD's; ErrDamaged for compressed
// samples of another layout than the directory's.
func (r rafRaw) supported() error {
	switch c := r.compressed; {
	case r.sensorFlags[0]>>7 != 0 || r.sensorFlags[1]&8 == 0:
		return fmt.Errorf("%w: a SuperCCD raw image", ErrUnsupported)
	case r.storing == rafBitPacked:
		return fmt.Errorf("%w: a Fujifilm raw image of bit-packed samples", ErrUnsupported)
	case r.storing == rafOther:
		return fmt.Errorf("%w: a Fujifilm raw image of %d bytes for %dx%d", ErrUnsupported, len(r.strip), r.rawW, r.rawH)
	case r.storing != rafCompressed:
	case !c.lossless:
		return fmt.Errorf("%w: a lossy compressed Fujifilm raw image", ErrUnsupported)
	case c.w != r.rawW || c.h != r.rawH:
		return fmt.Errorf("%w: a compressed Fujifilm raw image of %dx%d for %dx%d", ErrUnsupported, c.w, c.h, r.rawW, r.rawH)
	case c.xtrans != (r.xtrans.rows != 0):
		return fmt.Errorf("%w: a compressed Fujifilm raw image of another layout than its directory's", ErrDamaged)
	}
	return nil
}

// develop develops the raw image: its samples (rafRaw.samples) less their black levels
// (the raw IFD's, else the directory's, else the colour table's), scaled
// to their white level (0x3e00 for a camera not of the X series, full
// scale for the bits for one of it; 0xffff for the GFX 100's 16 bits;
// the colour table's where it gives one), through the visible area's
// CFA pattern (area), white balanced as shot, through the
// camera's matrix of LibRaw's colour table to sRGB, cropped to the
// visible area. A camera the table does not list is ErrUnsupported.
func (r rafRaw) develop(maxPixels int) (image.Image, error) {
	if err := r.supported(); err != nil {
		return nil, err
	}
	cam, ok := libraw.Lookup("Fujifilm", r.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Fujifilm %q", ErrUnsupported, r.model)
	}
	area, err := r.area()
	if err != nil {
		return nil, err
	}
	raw, err := r.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	levels, err := r.levelsOf(cam, area)
	if err != nil {
		return nil, err
	}
	plane, err := levels.linearize(raw, area.cfa)
	if err != nil {
		return nil, err
	}
	return developCamera(plane, area.cfa, cam, r.wb, r.hasWB && r.wb[0] > 0 && r.wb[1] > 0 && r.wb[2] > 0, area.rect, exif.TopLeft)
}

// samples are the raw image's samples: 16 bits each in the byte order
// of the preview's EXIF block, 14 bits each packed (fuji14Bit), or
// compressed (fujiDecompress), its pixels' colours by the visible
// area's CFA pattern, X-Trans or Bayer.
func (r rafRaw) samples(maxPixels int) (dngRaw, error) {
	if err := r.supported(); err != nil {
		return dngRaw{}, err
	}
	if err := checkSize(r.rawW, r.rawH, maxPixels); err != nil {
		return dngRaw{}, err
	}
	raw := dngRaw{w: r.rawW, h: r.rawH, spp: 1, samples: make([]uint16, r.rawW*r.rawH)}
	switch r.storing {
	case rafPacked14:
		fuji14Bit(raw.samples, r.strip, r.rawW, r.rawH)
	case rafCompressed:
		area, err := r.area()
		if err != nil {
			return dngRaw{}, err
		}
		var layout fujiLayout = fujiBayer{area.cfa}
		if r.compressed.xtrans {
			layout = fujiXTrans{area.cfa}
		}
		if err := fujiDecompress(raw.samples, r.strip, r.compressed, layout); err != nil {
			return dngRaw{}, err
		}
	default:
		for i := range raw.samples {
			raw.samples[i] = r.order.Uint16(r.strip[2*i:])
		}
	}
	return raw, nil
}

// fuji14Bit unpacks Fujifilm's 14-bit samples of a w x h raw image from
// strip into dst, as LibRaw's fuji_14bit_load_raw does: each row w*7/4
// bytes, read with the bytes of each whole four of it reversed, as
// samples of 14 bits most significant first, in fours of seven bytes;
// a row's samples past its last whole four stay 0.
func fuji14Bit(dst []uint16, strip []byte, w, h int) {
	line := w * 7 / 4
	words := line &^ 3
	for y := range h {
		row := strip[y*line : (y+1)*line]
		at := func(i int) uint16 {
			if i < words {
				return uint16(row[i^3])
			}
			return uint16(row[i])
		}
		out := dst[y*w : (y+1)*w]
		for sp, dp := 0, 0; dp+3 < w && sp+6 < line; sp, dp = sp+7, dp+4 {
			b0, b1, b2, b3, b4, b5, b6 := at(sp), at(sp+1), at(sp+2), at(sp+3), at(sp+4), at(sp+5), at(sp+6)
			out[dp] = b0<<6 | b1>>2
			out[dp+1] = (b1&0x3)<<12 | b2<<4 | b3>>4
			out[dp+2] = (b3&0xf)<<10 | b4<<2 | b5>>6
			out[dp+3] = (b5&0x3f)<<8 | b6
		}
	}
}

// levelsOf are the raw image's levels: the raw IFD's black levels (one
// for all, added to the directory's; or one for each pixel of a 2x2
// block from the visible area's origin, of a Bayer sensor by their
// colours; or one for each of a 6x6 block from it), else the
// directory's (GRGB), else the colour table's (its magnitude where it is
// negative); the white level develop names.
func (r rafRaw) levelsOf(cam libraw.Camera, area rafArea) (rawLevels, error) {
	crop, c, origin := area.crop, area.cfa, area.rect.Min
	var l rawLevels
	switch {
	case !strings.HasPrefix(r.model, "X-"):
		l.white = rafNonXWhite
	default:
		l.white = float64(int(1)<<min(max(r.bits, 1), 16) - 1)
	}
	if crop.White16 && r.bits == 16 {
		l.white = rafWhite16
	}
	if cam.Maximum > 0 {
		l.white = float64(cam.Maximum)
	}
	if r.hasBlack {
		l.black = [4]float64{float64(r.black[0]), float64(r.black[1]), float64(r.black[2]), float64(r.black[3])}
	} else {
		b := float64(max(cam.Black, -cam.Black))
		l.black = [4]float64{b, b, b, b}
	}
	switch n := len(r.levels); {
	case n == 0:
	case n == 1:
		for i := range l.black {
			l.black[i] += float64(r.levels[0])
		}
	case n == 6*6 || n == 2*2 && c.rows == 6:
		side := 2
		if n == 6*6 {
			side = 6
		}
		l.black, l.pixels = [4]float64{}, blackBlock{side: side, v: make([]float64, n), origin: origin}
		for k, v := range r.levels {
			l.pixels.v[k] = float64(v)
		}
	case n == 2*2:
		l.black = [4]float64{}
		for k, v := range r.levels {
			x, y := origin.X+k%2, origin.Y+k/2
			switch c.at(x, y) {
			case 0:
				l.black[0] = float64(v)
			case 2:
				l.black[3] = float64(v)
			default:
				if c.at(x+1, y) == 0 {
					l.black[1] = float64(v)
				} else {
					l.black[2] = float64(v)
				}
			}
		}
	default:
		return rawLevels{}, fmt.Errorf("%w: Fujifilm black levels of %d values", ErrUnsupported, len(r.levels))
	}
	return l, nil
}
