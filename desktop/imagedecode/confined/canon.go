package confined

import (
	"bytes"
	"fmt"
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/libraw"
)

// The tags of a Canon CR2 file read to develop its raw image: its raw
// IFD's slices, the Exif IFD's maker note, and within the maker note
// the sensor's size and visible area and the colour data holding the
// white balance as shot.
const (
	tagCR2Slices       = 0xC640
	tagMakerNote       = 0x927C
	tagCanonSensorInfo = 0x00E0
	tagCanonColorData  = 0x4001
)

// The compression of a CR2's raw image: lossless JPEG, under the old
// JPEG tag.
const cr2Compression = 6

// The places in Canon's sensor info: the sensor's width and height, and
// the visible area's left, top, right and bottom, inclusive.
const (
	sensorWidth  = 1
	sensorHeight = 2
	sensorLeft   = 5
	sensorTop    = 6
	sensorRight  = 7
	sensorBottom = 8
)

// canonSource is a Canon CR2 file's raw image: IFD0, the raw image's
// IFD, its model as LibRaw names it, and its maker note.
type canonSource struct {
	t     rawTIFF
	ifd0  map[uint16]ifdEntry
	ifd   map[uint16]ifdEntry
	note  map[uint16]ifdEntry
	model string
}

// canonSource finds a CR2's raw image: the IFD of the chain from IFD0
// whose strip is lossless JPEG; and its maker note, an IFD whose
// offsets are the file's.
func (t rawTIFF) canonSource(ifd0 map[uint16]ifdEntry) (rawSource, error) {
	s := canonSource{t: t, ifd0: ifd0, model: strings.TrimPrefix(t.text(ifd0, tagModel), "Canon ")}
	_, next, err := t.ifd(t.bo.Uint32(t.b[4:]))
	if err != nil {
		return nil, err
	}
	seen := map[uint32]bool{}
	for next != 0 && !seen[next] && len(seen) < maxIFDs {
		seen[next] = true
		ifd, after, err := t.ifd(next)
		if err != nil {
			return nil, err
		}
		if c, ok := t.first(ifd, tagCompression); ok && c == cr2Compression && t.lj92Strip(ifd) {
			s.ifd = ifd
		}
		next = after
	}
	if s.ifd == nil {
		return nil, errNoRawSource
	}
	if exif, ok := t.first(ifd0, tagExifIFD); ok {
		entries, _, err := t.ifd(exif)
		if err != nil {
			return nil, err
		}
		if e, ok := entries[tagMakerNote]; ok && e.typ == 7 && e.count >= 2 {
			if s.note, _, err = t.ifd(t.bo.Uint32(e.raw)); err != nil {
				return nil, fmt.Errorf("the maker note: %w", err)
			}
		}
	}
	return s, nil
}

// lj92Strip reports whether an IFD's one strip is lossless JPEG.
func (t rawTIFF) lj92Strip(ifd map[uint16]ifdEntry) bool {
	off, okO := t.first(ifd, tagStripOffsets)
	n, okN := t.first(ifd, tagStripCounts)
	b, ok := t.span(off, n)
	return okO && okN && ok && bytes.HasPrefix(b, []byte{0xFF, 0xD8}) && bytes.Contains(b[:min(len(b), 1024)], []byte{0xFF, 0xC3})
}

// sensorInfo is the maker note's sensor info, nil where it has none or
// one of too few values.
func (s canonSource) sensorInfo() []uint32 {
	e, ok := s.note[tagCanonSensorInfo]
	if !ok {
		return nil
	}
	v, err := s.t.uints(e)
	if err != nil || len(v) <= sensorBottom {
		return nil
	}
	return v
}

// visible is the raw image's visible area within w x h, as the sensor
// info gives it where it gives one that fits, else the whole.
func (s canonSource) visible(w, h int) image.Rectangle {
	all := image.Rect(0, 0, w, h)
	v := s.sensorInfo()
	if v == nil || int(v[sensorWidth]) != w || int(v[sensorHeight]) != h {
		return all
	}
	r := image.Rect(int(v[sensorLeft]), int(v[sensorTop]), int(v[sensorRight])+1, int(v[sensorBottom])+1)
	if r.Empty() || !r.In(all) {
		return all
	}
	return r
}

// size is the raw image's visible size: its sensor's visible area,
// the lossless JPEG's size read from its frame header.
func (s canonSource) size() (image.Point, error) {
	off, _ := s.t.first(s.ifd, tagStripOffsets)
	n, _ := s.t.first(s.ifd, tagStripCounts)
	data, _ := s.t.span(off, n)
	f, err := lj92Frame(data)
	if err != nil {
		return image.Point{}, err
	}
	w, h, err := s.layout(f.rows * f.cols * f.comps)
	if err != nil {
		return image.Point{}, err
	}
	return s.visible(w, h).Size(), nil
}

// layout is the raw image's width and height for total samples: the
// slices' widths summed where it has slices, else the lossless JPEG's
// samples a row, halved with its rows doubled where a row is over four
// times the rows (as LibRaw lays it out); the rows the samples fill.
func (s canonSource) layout(total int) (int, int, error) {
	slices, err := s.slices()
	if err != nil {
		return 0, 0, err
	}
	w := slices[0]*slices[1] + slices[2]
	if w <= 0 {
		return 0, 0, fmt.Errorf("%w: a raw image of no width", ErrDamaged)
	}
	if total%w != 0 {
		return 0, 0, fmt.Errorf("%w: %d samples in rows of %d", ErrDamaged, total, w)
	}
	return w, total / w, nil
}

// slices are the raw image's slices: how many of the first width, that
// width, and the last's width; for a raw image of none, one slice of the
// lossless JPEG's row.
func (s canonSource) slices() ([3]int, error) {
	e, ok := s.ifd[tagCR2Slices]
	if !ok {
		off, _ := s.t.first(s.ifd, tagStripOffsets)
		n, _ := s.t.first(s.ifd, tagStripCounts)
		data, _ := s.t.span(off, n)
		f, err := lj92Frame(data)
		if err != nil {
			return [3]int{}, err
		}
		w := f.cols * f.comps
		if w > 4*f.rows && f.comps%2 == 0 {
			w /= 2
		}
		return [3]int{0, 0, w}, nil
	}
	v, err := s.t.uints(e)
	if err != nil {
		return [3]int{}, err
	}
	if len(v) != 3 || v[2] == 0 || v[0] > 0 && v[1] == 0 || v[0] > 1<<10 || v[1] > 1<<16 || v[2] > 1<<16 {
		return [3]int{}, fmt.Errorf("%w: CR2 slices of %v", ErrDamaged, v)
	}
	if v[0] == 0 {
		return [3]int{0, 0, int(v[2])}, nil
	}
	return [3]int{int(v[0]), int(v[1]), int(v[2])}, nil
}

// samples reads the raw image: its lossless JPEG decoded, its samples,
// which run through each slice in turn row by row, laid out as LibRaw
// lays them.
func (s canonSource) samples(maxPixels int) (dngRaw, int, error) {
	off, okO := s.t.first(s.ifd, tagStripOffsets)
	n, okN := s.t.first(s.ifd, tagStripCounts)
	data, ok := s.t.span(off, n)
	if !okO || !okN || !ok {
		return dngRaw{}, 0, fmt.Errorf("%w: a CR2 strip past the file", ErrDamaged)
	}
	f, err := lj92Frame(data)
	if err != nil {
		return dngRaw{}, 0, err
	}
	total := f.rows * f.cols * f.comps
	w, h, err := s.layout(total)
	if err != nil {
		return dngRaw{}, 0, err
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return dngRaw{}, 0, err
	}
	j, err := decodeLJ92(data, total)
	if err != nil {
		return dngRaw{}, 0, err
	}
	slices, err := s.slices()
	if err != nil {
		return dngRaw{}, 0, err
	}
	raw := dngRaw{w: w, h: h, spp: 1, samples: make([]uint16, w*h)}
	first := slices[1] * h
	for i, v := range j.samples {
		slice, at, width := 0, i, slices[2]
		if slices[0] > 0 {
			slice = i / first
			if slice >= slices[0] {
				slice = slices[0]
			} else {
				width = slices[1]
			}
			at -= slice * first
		}
		row, col := at/width, at%width+slice*slices[1]
		if row < h && col < w {
			raw.samples[row*w+col] = v
		}
	}
	return raw, j.precision, nil
}

// develop develops the raw image: its samples less the black level of
// the masked columns left of the visible area (by colour of the RGGB
// pattern), scaled to the colour table's white level (else full scale
// for its bits), white balanced as the colour data says it was shot,
// through the camera's matrix of LibRaw's colour table to sRGB, cropped
// to the visible area, turned as IFD0 says. A camera the table does not
// list is ErrUnsupported.
func (s canonSource) develop(maxPixels int) (image.Image, error) {
	cam, ok := libraw.Lookup("Canon", s.model)
	if !ok || cam.Colours() != 3 {
		return nil, fmt.Errorf("%w: no colour matrix for the Canon %q", ErrUnsupported, s.model)
	}
	raw, bits, err := s.samples(maxPixels)
	if err != nil {
		return nil, err
	}
	c := cfa{rows: 2, cols: 2, colour: []int{0, 1, 1, 2}}
	visible := s.visible(raw.w, raw.h)
	levels := maskedBlack(raw, c, visible)
	if cam.Black > 0 && visible.Min.X == 0 {
		b := float64(cam.Black)
		levels.black = [4]float64{b, b, b, b}
	}
	levels.white = float64(int(1)<<bits - 1)
	if cam.Maximum > 0 {
		levels.white = float64(cam.Maximum)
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
	r := rendering{cfa: &c, crop: visible, orientation: orientationOf(s.t, s.ifd0)}
	if r.colour, err = spec.colour(); err != nil {
		return nil, err
	}
	return render(plane, r)
}

// maskedBlack is the black level of the masked columns left of visible,
// within its rows, by the colour of each one's cell of c (RGGB order);
// 0 where nothing is masked.
func maskedBlack(raw dngRaw, c cfa, visible image.Rectangle) rawLevels {
	var sum, n [2][2]float64
	for y := visible.Min.Y; y < visible.Max.Y; y++ {
		for x := range visible.Min.X {
			sum[y%2][x%2] += float64(raw.samples[y*raw.w+x])
			n[y%2][x%2]++
		}
	}
	var l rawLevels
	for cy := range 2 {
		for cx := range 2 {
			if n[cy][cx] == 0 {
				continue
			}
			b := sum[cy][cx] / n[cy][cx]
			switch c.at(cx, cy) {
			case 0:
				l.black[0] = b
			case 2:
				l.black[3] = b
			default:
				l.black[1+cy] = b
			}
		}
	}
	return l
}

// balance is the white balance as shot: the RGGB levels Canon's colour
// data holds where its length names a version of known layout; false
// for none.
func (s canonSource) balance() ([3]float64, bool) {
	e, ok := s.note[tagCanonColorData]
	if !ok {
		return [3]float64{}, false
	}
	v, err := s.t.uints(e)
	if err != nil {
		return [3]float64{}, false
	}
	at := colorDataAsShot(len(v))
	if at < 0 || at+4 > len(v) || v[at] == 0 || v[at+1] == 0 || v[at+3] == 0 {
		return [3]float64{}, false
	}
	return [3]float64{float64(v[at]), float64(v[at+1]), float64(v[at+3])}, true
}

// colorDataAsShot is where Canon's colour data of count values holds the
// white balance as shot (RGGB levels), by its version's length as LibRaw
// reads it; -1 for a length of no version it knows.
func colorDataAsShot(count int) int {
	switch count {
	case 582:
		return 25
	case 653:
		return 34
	case 796, 674, 692, 702, 1227, 1250, 1251, 1337, 1338, 1346, 1273, 1275, 1312, 1313, 1316, 1506, 1560, 1592, 1353, 1602:
		return 63
	case 5120, 1816, 1820, 1824:
		return 71
	case 2024, 3656:
		return 85
	case 3973, 3778:
		return 105
	}
	return -1
}
