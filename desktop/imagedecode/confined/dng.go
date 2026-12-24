package confined

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/parallel"
)

// The TIFF and DNG tags a DNG's raw image is developed by.
const (
	tagImageWidth             = 0x0100
	tagImageLength            = 0x0101
	tagBitsPerSample          = 0x0102
	tagPhotometric            = 0x0106
	tagSamplesPerPixel        = 0x0115
	tagRowsPerStrip           = 0x0116
	tagPlanarConfiguration    = 0x011C
	tagPredictor              = 0x013D
	tagTileWidth              = 0x0142
	tagTileLength             = 0x0143
	tagTileOffsets            = 0x0144
	tagTileByteCounts         = 0x0145
	tagCFARepeatPatternDim    = 0x828D
	tagCFAPattern             = 0x828E
	tagDNGVersion             = 0xC612
	tagCFAPlaneColor          = 0xC616
	tagLinearizationTable     = 0xC618
	tagBlackLevelRepeatDim    = 0xC619
	tagBlackLevel             = 0xC61A
	tagBlackLevelDeltaH       = 0xC61B
	tagBlackLevelDeltaV       = 0xC61C
	tagWhiteLevel             = 0xC61D
	tagDefaultCropOrigin      = 0xC61F
	tagDefaultCropSize        = 0xC620
	tagColorMatrix1           = 0xC621
	tagColorMatrix2           = 0xC622
	tagCameraCalibration1     = 0xC623
	tagCameraCalibration2     = 0xC624
	tagAnalogBalance          = 0xC627
	tagAsShotNeutral          = 0xC628
	tagAsShotWhiteXY          = 0xC629
	tagBaselineExposure       = 0xC62A
	tagCalibrationIllum1      = 0xC65A
	tagCalibrationIllum2      = 0xC65B
	tagActiveArea             = 0xC68D
	tagForwardMatrix1         = 0xC714
	tagForwardMatrix2         = 0xC715
	tagProfileToneCurve       = 0xC6FC
	tagBaselineExposureOffset = 0xC7A5
	tagDefaultBlackRender     = 0xC7A6
)

// The photometric interpretations of a DNG's raw image: a colour filter
// array of one sample a pixel, or linear samples already demosaiced.
const (
	photometricCFA    = 32803
	photometricLinear = 34892
)

// The compressions of a DNG's raw image that develop: none, lossless
// JPEG, and DNG 1.4's lossy JPEG.
const (
	compressionNone     = 1
	compressionLossless = 7
	compressionLossy    = 34892
)

// errNotDNG is a TIFF-structured raw file that is no DNG.
var errNotDNG = errors.New("confined: not a DNG")

// floats are an entry's values as numbers: integers, rationals and
// floats, signed or not.
func (t rawTIFF) floats(e ifdEntry) ([]float64, error) {
	b, err := t.bytesOf(e)
	if err != nil {
		return nil, err
	}
	size := typeSize(e.typ)
	out := make([]float64, 0, e.count)
	for i := range uint64(e.count) {
		v := b[i*size:]
		switch e.typ {
		case 1, 7:
			out = append(out, float64(v[0]))
		case 6:
			out = append(out, float64(int8(v[0]))) //nolint:gosec // a signed byte
		case 3:
			out = append(out, float64(t.bo.Uint16(v)))
		case 8:
			out = append(out, float64(int16(t.bo.Uint16(v)))) //nolint:gosec // a signed short
		case 4:
			out = append(out, float64(t.bo.Uint32(v)))
		case 9:
			out = append(out, float64(int32(t.bo.Uint32(v)))) //nolint:gosec // a signed long
		case 5, 10:
			n, d := float64(t.bo.Uint32(v)), float64(t.bo.Uint32(v[4:]))
			if e.typ == 10 {
				n, d = float64(int32(t.bo.Uint32(v))), float64(int32(t.bo.Uint32(v[4:]))) //nolint:gosec // signed rationals
			}
			if d == 0 {
				return nil, fmt.Errorf("%w: a rational of denominator 0", ErrDamaged)
			}
			out = append(out, n/d)
		case 11:
			out = append(out, float64(math.Float32frombits(t.bo.Uint32(v))))
		case 12:
			out = append(out, math.Float64frombits(t.bo.Uint64(v)))
		default:
			return nil, fmt.Errorf("%w: a number of type %d", ErrDamaged, e.typ)
		}
	}
	return out, nil
}

// numbers is a tag's values as numbers, or (where it has none) def.
func (t rawTIFF) numbers(entries map[uint16]ifdEntry, tag uint16, def ...float64) ([]float64, error) {
	e, ok := entries[tag]
	if !ok {
		return def, nil
	}
	return t.floats(e)
}

// dngIFDs are a DNG's IFD0 and the IFDs its SubIFDs lead to;
// errNotDNG for another raw file.
func (t rawTIFF) dngIFDs() (map[uint16]ifdEntry, []map[uint16]ifdEntry, error) {
	ifd0, subs, err := t.ifdTree()
	if err != nil {
		return nil, nil, err
	}
	if _, ok := ifd0[tagDNGVersion]; !ok {
		return nil, nil, errNotDNG
	}
	return ifd0, subs, nil
}

// ifdTree is a raw file's IFD0 and the IFDs its SubIFDs lead to.
func (t rawTIFF) ifdTree() (map[uint16]ifdEntry, []map[uint16]ifdEntry, error) {
	ifd0, _, err := t.ifd(t.bo.Uint32(t.b[4:]))
	if err != nil {
		return nil, nil, err
	}
	var subs []map[uint16]ifdEntry
	queue := []uint32{}
	if e, ok := ifd0[tagSubIFDs]; ok {
		if queue, err = t.uints(e); err != nil {
			return nil, nil, err
		}
	}
	seen := map[uint32]bool{}
	for len(queue) > 0 && len(seen) < maxIFDs {
		off := queue[0]
		queue = queue[1:]
		if seen[off] {
			continue
		}
		seen[off] = true
		entries, _, err := t.ifd(off)
		if err != nil {
			return nil, nil, err
		}
		subs = append(subs, entries)
		if e, ok := entries[tagSubIFDs]; ok {
			more, err := t.uints(e)
			if err != nil {
				return nil, nil, err
			}
			queue = append(queue, more...)
		}
	}
	return ifd0, subs, nil
}

// dngRawIFD is a DNG's IFD0 and the IFD of its full-size raw image
// (NewSubfileType 0, of a colour filter array or linear samples), in
// IFD0 or among its SubIFDs; errNotDNG for a raw file that is no DNG.
func (t rawTIFF) dngRawIFD() (map[uint16]ifdEntry, map[uint16]ifdEntry, error) {
	ifd0, subs, err := t.dngIFDs()
	if err != nil {
		return nil, nil, err
	}
	if ifd, ok := t.rawIFD(ifd0, subs); ok {
		return ifd0, ifd, nil
	}
	return nil, nil, fmt.Errorf("%w: a DNG of no raw image", ErrDamaged)
}

// rawIFD is the IFD of a raw file's full-size raw image: NewSubfileType
// 0, of a colour filter array or linear samples, IFD0 or a SubIFD.
func (t rawTIFF) rawIFD(ifd0 map[uint16]ifdEntry, subs []map[uint16]ifdEntry) (map[uint16]ifdEntry, bool) {
	for _, ifd := range append([]map[uint16]ifdEntry{ifd0}, subs...) {
		if kind, ok := t.first(ifd, tagNewSubfileType); ok && kind != 0 {
			continue
		}
		if p, ok := t.first(ifd, tagPhotometric); ok && (p == photometricCFA || p == photometricLinear) {
			return ifd, true
		}
	}
	return nil, false
}

// fullSize is the size a raw IFD develops to: its default crop's, else
// its active area's, else its own.
func (t rawTIFF) fullSize(ifd map[uint16]ifdEntry) (image.Point, error) {
	if size, err := t.numbers(ifd, tagDefaultCropSize); err != nil || len(size) == 2 {
		if err != nil {
			return image.Point{}, err
		}
		return image.Pt(int(size[0]), int(size[1])), nil
	}
	if area, err := t.numbers(ifd, tagActiveArea); err != nil || len(area) == 4 {
		if err != nil {
			return image.Point{}, err
		}
		return image.Pt(int(area[3]-area[1]), int(area[2]-area[0])), nil
	}
	w, okW := t.first(ifd, tagImageWidth)
	h, okH := t.first(ifd, tagImageLength)
	if !okW || !okH {
		return image.Point{}, fmt.Errorf("%w: a raw image of no size", ErrDamaged)
	}
	return image.Pt(int(w), int(h)), nil
}

// developRaw develops a DNG's raw image of at most maxPixels.
func (t rawTIFF) developRaw(ifd0, ifd map[uint16]ifdEntry, maxPixels int) (image.Image, error) {
	raw, err := t.readRaw(ifd, maxPixels)
	if err != nil {
		return nil, err
	}
	return t.develop(ifd0, ifd, raw)
}

// dngRaw is a raw image's samples, row by row, spp a pixel.
type dngRaw struct {
	w, h, spp int
	samples   []uint16
}

// readRaw reads an IFD's raw samples: its strips or tiles, each as it
// is (eight or 16 bits, or packed bits most significant first, rows
// whole bytes), lossless JPEG or (8 bits) lossy JPEG.
func (t rawTIFF) readRaw(ifd map[uint16]ifdEntry, maxPixels int) (dngRaw, error) {
	need := func(tag uint16) (int, error) {
		v, ok := t.first(ifd, tag)
		if !ok {
			return 0, fmt.Errorf("%w: no tag %#x", ErrDamaged, tag)
		}
		return int(v), nil
	}
	w, err := need(tagImageWidth)
	if err != nil {
		return dngRaw{}, err
	}
	h, err := need(tagImageLength)
	if err != nil {
		return dngRaw{}, err
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return dngRaw{}, err
	}
	spp := 1
	if v, ok := t.first(ifd, tagSamplesPerPixel); ok {
		spp = int(v)
	}
	bits := 16
	if v, ok := t.first(ifd, tagBitsPerSample); ok {
		bits = int(v)
	}
	compression, _ := t.first(ifd, tagCompression)
	if p, ok := t.first(ifd, tagPlanarConfiguration); ok && p != 1 {
		return dngRaw{}, fmt.Errorf("%w: planar configuration %d", ErrUnsupported, p)
	}
	if p, ok := t.first(ifd, tagPredictor); ok && p != 1 {
		return dngRaw{}, fmt.Errorf("%w: predictor %d", ErrUnsupported, p)
	}
	if spp != 1 && spp != 3 || bits < 1 || bits > 16 {
		return dngRaw{}, fmt.Errorf("%w: %d samples of %d bits", ErrUnsupported, spp, bits)
	}
	switch compression {
	case compressionNone, compressionLossless, compressionLossy:
	default:
		return dngRaw{}, fmt.Errorf("%w: compression %d", ErrUnsupported, compression)
	}
	segs, segW, segH, err := t.segments(ifd, w, h)
	if err != nil {
		return dngRaw{}, err
	}
	raw := dngRaw{w: w, h: h, spp: spp, samples: make([]uint16, w*h*spp)}
	for i, seg := range segs {
		if err := t.segment(&raw, seg.data, compression, bits, image.Rect(seg.x0, seg.y0, seg.x0+segW, seg.y0+segH)); err != nil {
			return dngRaw{}, fmt.Errorf("segment %d: %w", i, err)
		}
	}
	return raw, nil
}

// tiffSegment is one strip or tile of an IFD's picture: its bytes, and
// where its top left pixel lies.
type tiffSegment struct {
	data   []byte
	x0, y0 int
}

// segments are the strips or tiles of the w x h picture ifd describes,
// across then down, and the size of each.
func (t rawTIFF) segments(ifd map[uint16]ifdEntry, w, h int) ([]tiffSegment, int, int, error) {
	segW, segH := w, h
	var offsetsTag, countsTag uint16 = tagStripOffsets, tagStripCounts
	if tw, ok := t.first(ifd, tagTileWidth); ok {
		th, ok := t.first(ifd, tagTileLength)
		if !ok || tw == 0 || th == 0 {
			return nil, 0, 0, fmt.Errorf("%w: tiles of %dx%d", ErrDamaged, tw, th)
		}
		segW, segH, offsetsTag, countsTag = int(tw), int(th), tagTileOffsets, tagTileByteCounts
	} else if rps, ok := t.first(ifd, tagRowsPerStrip); ok && rps > 0 {
		segH = min(int(rps), h)
	}
	offsets, err := t.uintsOf(ifd, offsetsTag)
	if err != nil {
		return nil, 0, 0, err
	}
	counts, err := t.uintsOf(ifd, countsTag)
	if err != nil {
		return nil, 0, 0, err
	}
	across, down := (w+segW-1)/segW, (h+segH-1)/segH
	if len(offsets) != across*down || len(counts) != len(offsets) {
		return nil, 0, 0, fmt.Errorf("%w: %d segments, want %dx%d", ErrDamaged, len(offsets), across, down)
	}
	segs := make([]tiffSegment, len(offsets))
	for i, off := range offsets {
		data, ok := t.span(off, counts[i])
		if !ok {
			return nil, 0, 0, fmt.Errorf("%w: segment %d past the file", ErrDamaged, i)
		}
		segs[i] = tiffSegment{data, i % across * segW, i / across * segH}
	}
	return segs, segW, segH, nil
}

// segment decodes one strip or tile into raw at its place, area, what
// lies past the image's edge dropped.
func (t rawTIFF) segment(raw *dngRaw, data []byte, compression uint32, bits int, area image.Rectangle) error {
	x0, y0, segW, segH := area.Min.X, area.Min.Y, area.Dx(), area.Dy()
	put := func(x, y, c int, v uint16) {
		if x0+x < raw.w && y0+y < raw.h {
			raw.samples[((y0+y)*raw.w+x0+x)*raw.spp+c] = v
		}
	}
	rowValues := segW * raw.spp
	switch compression {
	case compressionLossless:
		j, err := decodeLJ92(data, rowValues*segH)
		if err != nil {
			return err
		}
		if len(j.samples) < rowValues*segH {
			return fmt.Errorf("%w: a lossless JPEG of %dx%dx%d for %dx%d", ErrDamaged, j.cols, j.rows, j.comps, segW, segH)
		}
		for i := range rowValues * segH {
			put(i%rowValues/raw.spp, i/rowValues, i%raw.spp, j.samples[i])
		}
	case compressionLossy:
		img, err := jpeg.Decode(bytes.NewReader(data))
		if err != nil {
			return fmt.Errorf("%w: its lossy JPEG: %w", ErrDamaged, err)
		}
		b := img.Bounds()
		for y := range min(segH, b.Dy()) {
			for x := range min(segW, b.Dx()) {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				for c, v := range []uint32{r, g, bl}[:raw.spp] {
					put(x, y, c, uint16(v>>8)) //nolint:gosec // eight bits
				}
			}
		}
	default:
		rowBytes := (rowValues*bits + 7) / 8
		rows := min(segH, len(data)/rowBytes)
		if rows < min(segH, raw.h-y0) {
			return fmt.Errorf("%w: %d bytes for %d rows of %d", ErrDamaged, len(data), segH, rowBytes)
		}
		for y := range rows {
			row := data[y*rowBytes:]
			for i := range rowValues {
				var v uint16
				switch bits {
				case 8:
					v = uint16(row[i])
				case 16:
					v = t.bo.Uint16(row[2*i:])
				default:
					v = packedBits(row, i*bits, bits)
				}
				put(i/raw.spp, y, i%raw.spp, v)
			}
		}
	}
	return nil
}

// packedBits is n bits from bit offset of b, most significant first.
func packedBits(b []byte, offset, n int) uint16 {
	v := 0
	for k := range n {
		bit := offset + k
		v = v<<1 | int(b[bit>>3]>>(7-bit&7)&1)
	}
	return uint16(v)
}

// develop renders raw as its DNG tags say: linearized, its black level
// taken off and scaled to its white level, cropped to its active area,
// then as render renders it, by the DNG's colour, CFA pattern (none for
// linear samples), default crop and IFD0's orientation.
func (t rawTIFF) develop(ifd0, ifd map[uint16]ifdEntry, raw dngRaw) (image.Image, error) {
	plane, err := t.linearize(ifd, raw)
	if err != nil {
		return nil, err
	}
	r := rendering{orientation: orientationOf(t, ifd0)}
	if r.colour, err = t.dngColour(ifd0, raw.spp); err != nil {
		return nil, err
	}
	if p, ok := t.first(ifd, tagPhotometric); raw.spp == 1 && (!ok || p != photometricLinear) {
		c, err := t.cfaPattern(ifd)
		if err != nil {
			return nil, err
		}
		r.cfa = &c
	}
	if r.crop, err = t.defaultCrop(ifd, plane.w, plane.h); err != nil {
		return nil, err
	}
	return render(plane, r)
}

// rendering is how a raw image's linear samples show: through its
// colour filter array's pattern (nil for samples of every colour, or
// one grey), cropped, rendered by its colour, turned as its
// orientation says.
type rendering struct {
	cfa         *cfa
	crop        image.Rectangle
	colour      dngColour
	orientation exif.Orientation
}

// render is plane as r shows it: demosaiced (or its grey or RGB
// samples as they are), cropped, each pixel rendered to sRGB, turned.
func render(plane samplePlane, r rendering) (image.Image, error) {
	var rgb rgbPlane
	switch {
	case r.cfa != nil:
		var err error
		if rgb, err = demosaic(plane, *r.cfa, r.colour.cameraToXYZ()); err != nil {
			return nil, err
		}
	case plane.spp == 1:
		rgb = greyPlane(plane)
	default:
		rgb = rgbPlane{w: plane.w, h: plane.h, v: plane.v}
	}
	crop := r.crop
	if !crop.In(image.Rect(0, 0, rgb.w, rgb.h)) || crop.Empty() {
		return nil, fmt.Errorf("%w: a crop %v of a %dx%d image", ErrDamaged, crop, rgb.w, rgb.h)
	}
	img := image.NewNRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	parallel.Each(crop.Dy(), func() func(int) {
		return func(row int) {
			y := crop.Min.Y + row
			for x := crop.Min.X; x < crop.Max.X; x++ {
				i := 3 * (y*rgb.w + x)
				out := r.colour.render([3]float64{float64(rgb.v[i]), float64(rgb.v[i+1]), float64(rgb.v[i+2])})
				o := 4 * (row*crop.Dx() + x - crop.Min.X)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = out[0], out[1], out[2], 255
			}
		}
	})
	return oriented(img, r.orientation)
}

// samplePlane is a raw image's samples as 0..1, cropped to its active
// area: w x h pixels of spp samples.
type samplePlane struct {
	w, h, spp int
	v         []float32
}

// linearize maps raw's samples through the linearization table, takes
// off the black level (its repeating pattern and its per-row and
// per-column deltas) and scales to the white level, clipped to 0..1,
// within the active area.
func (t rawTIFF) linearize(ifd map[uint16]ifdEntry, raw dngRaw) (samplePlane, error) {
	area, err := t.numbers(ifd, tagActiveArea, 0, 0, float64(raw.h), float64(raw.w))
	if err != nil {
		return samplePlane{}, err
	}
	if len(area) != 4 {
		return samplePlane{}, fmt.Errorf("%w: an active area of %d values", ErrDamaged, len(area))
	}
	top, left, bottom, right := int(area[0]), int(area[1]), int(area[2]), int(area[3])
	if top < 0 || left < 0 || bottom > raw.h || right > raw.w || top >= bottom || left >= right {
		return samplePlane{}, fmt.Errorf("%w: an active area %v of a %dx%d image", ErrDamaged, area, raw.w, raw.h)
	}
	table, err := t.numbers(ifd, tagLinearizationTable)
	if err != nil {
		return samplePlane{}, err
	}
	dim, err := t.numbers(ifd, tagBlackLevelRepeatDim, 1, 1)
	if err != nil || len(dim) != 2 || dim[0] < 1 || dim[1] < 1 || float64(dim[0]*dim[1]) > 64 {
		return samplePlane{}, fmt.Errorf("%w: a black level pattern of %v", ErrDamaged, dim)
	}
	dr, dc := int(dim[0]), int(dim[1])
	black, err := t.numbers(ifd, tagBlackLevel, 0)
	if err != nil {
		return samplePlane{}, err
	}
	if len(black) == 1 {
		black = slices.Repeat(black, dr*dc*raw.spp)
	}
	if len(black) != dr*dc*raw.spp {
		return samplePlane{}, fmt.Errorf("%w: %d black levels for a %dx%d pattern", ErrDamaged, len(black), dr, dc)
	}
	w, h := right-left, bottom-top
	deltaH, err := t.numbers(ifd, tagBlackLevelDeltaH)
	if err != nil || (deltaH != nil && len(deltaH) != w) {
		return samplePlane{}, fmt.Errorf("%w: %d column black deltas for %d columns", ErrDamaged, len(deltaH), w)
	}
	deltaV, err := t.numbers(ifd, tagBlackLevelDeltaV)
	if err != nil || (deltaV != nil && len(deltaV) != h) {
		return samplePlane{}, fmt.Errorf("%w: %d row black deltas for %d rows", ErrDamaged, len(deltaV), h)
	}
	bits := uint32(16)
	if v, ok := t.first(ifd, tagBitsPerSample); ok {
		bits = v
	}
	white, err := t.numbers(ifd, tagWhiteLevel, float64(uint32(1)<<bits-1))
	if err != nil {
		return samplePlane{}, err
	}
	if len(white) == 1 {
		white = slices.Repeat(white, raw.spp)
	}
	if len(white) != raw.spp {
		return samplePlane{}, fmt.Errorf("%w: %d white levels for %d samples", ErrDamaged, len(white), raw.spp)
	}
	out := samplePlane{w: w, h: h, spp: raw.spp, v: make([]float32, w*h*raw.spp)}
	for y := range h {
		for x := range w {
			for c := range raw.spp {
				v := float64(raw.samples[((y+top)*raw.w+x+left)*raw.spp+c])
				if len(table) > 0 {
					v = table[min(int(v), len(table)-1)]
				}
				b := black[((y%dr)*dc+x%dc)*raw.spp+c]
				if deltaH != nil {
					b += deltaH[x]
				}
				if deltaV != nil {
					b += deltaV[y]
				}
				span := white[c] - b
				if span <= 0 {
					return samplePlane{}, fmt.Errorf("%w: a white level %v at or below its black level %v", ErrDamaged, white[c], b)
				}
				out.v[(y*w+x)*raw.spp+c] = float32(min(max((v-b)/span, 0), 1))
			}
		}
	}
	return out, nil
}

// rgbPlane is w x h pixels of linear camera RGB.
type rgbPlane struct {
	w, h int
	v    []float32
}

// greyPlane is a plane of one sample a pixel as RGB alike.
func greyPlane(p samplePlane) rgbPlane {
	out := rgbPlane{w: p.w, h: p.h, v: make([]float32, 3*p.w*p.h)}
	for i, v := range p.v {
		out.v[3*i], out.v[3*i+1], out.v[3*i+2] = v, v, v
	}
	return out
}

// cfa is a colour filter array's pattern: its rows and columns, and
// each cell's colour (0 red, 1 green, 2 blue).
type cfa struct {
	rows, cols int
	colour     []int
}

// at is the colour of pixel (x, y).
func (c cfa) at(x, y int) int { return c.colour[(y%c.rows)*c.cols+x%c.cols] }

// cfaPattern reads an IFD's CFA pattern: its dimensions, and each
// cell's plane, mapped to red, green and blue by CFAPlaneColor.
func (t rawTIFF) cfaPattern(ifd map[uint16]ifdEntry) (cfa, error) {
	dim, err := t.numbers(ifd, tagCFARepeatPatternDim, 2, 2)
	if err != nil || len(dim) != 2 || dim[0] < 1 || dim[1] < 1 || float64(dim[0]*dim[1]) > 64 {
		return cfa{}, fmt.Errorf("%w: a CFA pattern of %v", ErrDamaged, dim)
	}
	pattern, err := t.numbers(ifd, tagCFAPattern)
	if err != nil {
		return cfa{}, err
	}
	planes, err := t.numbers(ifd, tagCFAPlaneColor, 0, 1, 2)
	if err != nil {
		return cfa{}, err
	}
	c := cfa{rows: int(dim[0]), cols: int(dim[1])}
	if len(pattern) != c.rows*c.cols {
		return cfa{}, fmt.Errorf("%w: a CFA pattern of %d cells for %dx%d", ErrDamaged, len(pattern), c.rows, c.cols)
	}
	seen := [3]bool{}
	for _, p := range pattern {
		if int(p) >= len(planes) || planes[int(p)] > 2 {
			return cfa{}, fmt.Errorf("%w: a CFA cell of plane %v", ErrUnsupported, p)
		}
		colour := int(planes[int(p)])
		c.colour = append(c.colour, colour)
		seen[colour] = true
	}
	if !seen[0] || !seen[1] || !seen[2] {
		return cfa{}, fmt.Errorf("%w: a CFA pattern lacking a colour", ErrUnsupported)
	}
	return c, nil
}

// defaultCrop is the default crop of an image of w x h, the active
// area's origin its origin.
func (t rawTIFF) defaultCrop(ifd map[uint16]ifdEntry, w, h int) (image.Rectangle, error) {
	origin, err := t.numbers(ifd, tagDefaultCropOrigin, 0, 0)
	if err != nil {
		return image.Rectangle{}, err
	}
	size, err := t.numbers(ifd, tagDefaultCropSize, float64(w), float64(h))
	if err != nil {
		return image.Rectangle{}, err
	}
	if len(origin) != 2 || len(size) != 2 {
		return image.Rectangle{}, fmt.Errorf("%w: a default crop of %v and %v", ErrDamaged, origin, size)
	}
	r := image.Rect(int(origin[0]), int(origin[1]), int(origin[0]+size[0]), int(origin[1]+size[1]))
	if r.Empty() || !r.In(image.Rect(0, 0, w, h)) {
		return image.Rectangle{}, fmt.Errorf("%w: a default crop %v of a %dx%d image", ErrDamaged, r, w, h)
	}
	return r, nil
}

// orientationOf is IFD0's orientation.
func orientationOf(t rawTIFF, ifd0 map[uint16]ifdEntry) exif.Orientation {
	if o, ok := t.first(ifd0, exif.TagOrientation); ok && exif.Orientation(o).Valid() { //nolint:gosec // a tag's small value
		return exif.Orientation(o) //nolint:gosec // checked valid
	}
	return exif.TopLeft
}
