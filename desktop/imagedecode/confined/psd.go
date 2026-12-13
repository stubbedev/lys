package confined

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The colour modes a Photoshop document's merged picture is in.
const (
	psdBitmap       = 0
	psdGrayscale    = 1
	psdIndexed      = 2
	psdRGB          = 3
	psdCMYK         = 4
	psdMultichannel = 7
	psdDuotone      = 8
	psdLab          = 9
)

// The ways a Photoshop document's merged picture is compressed.
const (
	psdRaw       = 0
	psdRLE       = 1
	psdZIP       = 2
	psdPredicted = 3
)

// span reads a file's bytes in order, never past their end.
type span struct {
	b   []byte
	off int
}

// take is the next n bytes.
func (s *span) take(n uint64) ([]byte, error) {
	if n > intconv.Must[uint64](len(s.b)-s.off) {
		return nil, fmt.Errorf("%w: %d bytes wanted at %d of %d", ErrDamaged, n, s.off, len(s.b))
	}
	k := intconv.Must[int](n)
	out := s.b[s.off : s.off+k]
	s.off += k
	return out, nil
}

func (s *span) u16() (uint16, error) {
	b, err := s.take(2)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(b), nil
}

// section is a length-prefixed section, its length size bytes wide.
func (s *span) section(size int) ([]byte, error) {
	b, err := s.take(intconv.Must[uint64](size))
	if err != nil {
		return nil, err
	}
	var n uint64
	for _, c := range b {
		n = n<<8 | uint64(c)
	}
	return s.take(n)
}

// psdHeader is a Photoshop document's header.
type psdHeader struct {
	big             bool
	channels, depth int
	mode            psdMode
	width, height   int
}

// psdPlanes are a merged picture's planes as its pixels are read from
// them: each sample depth bits, rows width samples long, an indexed
// picture's palette beside them.
type psdPlanes struct {
	planes       [][]byte
	depth, width int
	palette      []byte
}

// at is channel c's sample of pixel i, as a byte.
func (p psdPlanes) at(c, i int) uint8 { return sample(p.planes[c], i, p.depth) }

// psdMode is what a colour mode makes of a merged picture: how many of
// its channels hold colour, whether a palette comes with it, a pixel
// from its planes in sRGB, and, where an embedded profile applies to
// the mode, the shown picture converted through it.
type psdMode struct {
	id       int
	colours  int
	paletted bool
	pixel    func(p psdPlanes, i int) color.NRGBA
	profiled func(shown *image.NRGBA, p psdPlanes, profile []byte) image.Image
}

// psdModeOf is the colour mode a header's mode field names.
func psdModeOf(id int) (psdMode, bool) {
	grey := func(p psdPlanes, i int) color.NRGBA {
		v := p.at(0, i)
		return color.NRGBA{v, v, v, 255}
	}
	byProfile := func(shown *image.NRGBA, _ psdPlanes, profile []byte) image.Image {
		return convertByProfile(shown, profile)
	}
	switch id {
	case psdBitmap:
		return psdMode{id: id, colours: 1, pixel: func(p psdPlanes, i int) color.NRGBA {
			x, y := i%p.width, i/p.width
			bit := p.planes[0][y*((p.width+7)/8)+x/8] >> (7 - x%8) & 1
			v := 255 * (1 - bit)
			return color.NRGBA{v, v, v, 255}
		}}, true
	case psdGrayscale:
		return psdMode{id: id, colours: 1, pixel: grey, profiled: byProfile}, true
	case psdDuotone, psdMultichannel:
		return psdMode{id: id, colours: 1, pixel: grey}, true
	case psdIndexed:
		return psdMode{id: id, colours: 1, paletted: true, pixel: func(p psdPlanes, i int) color.NRGBA {
			k := int(p.at(0, i))
			return color.NRGBA{p.palette[k], p.palette[256+k], p.palette[512+k], 255}
		}, profiled: byProfile}, true
	case psdRGB:
		return psdMode{id: id, colours: 3, pixel: func(p psdPlanes, i int) color.NRGBA {
			return color.NRGBA{p.at(0, i), p.at(1, i), p.at(2, i), 255}
		}, profiled: byProfile}, true
	case psdCMYK:
		return psdMode{id: id, colours: 4, pixel: func(p psdPlanes, i int) color.NRGBA {
			k := uint32(p.at(3, i))
			ink := func(c int) uint8 { return uint8(uint32(p.at(c, i)) * k / 255) } //nolint:gosec // a product of two bytes over 255
			return color.NRGBA{ink(0), ink(1), ink(2), 255}
		}, profiled: func(shown *image.NRGBA, p psdPlanes, profile []byte) image.Image {
			cmyk := image.NewCMYK(shown.Rect)
			for i := range len(cmyk.Pix) / 4 {
				for c := range 4 {
					cmyk.Pix[4*i+c] = 255 - p.at(c, i)
				}
			}
			return convertCMYK(cmyk, profile, shown)
		}}, true
	case psdLab:
		return psdMode{id: id, colours: 3, pixel: func(p psdPlanes, i int) color.NRGBA {
			r, g, b := labToSRGB(p.at(0, i), p.at(1, i), p.at(2, i))
			return color.NRGBA{r, g, b, 255}
		}}, true
	}
	return psdMode{}, false
}

// decodePSD decodes a Photoshop document's (PSD) or large document's
// (PSB) merged picture, the composite it saves of its layers: in
// bitmap, grayscale, indexed, RGB, CMYK, duotone, multichannel or Lab
// colour, at 1, 8, 16 or 32 bits a channel, raw, RLE or ZIP compressed,
// its transparency where its layers have any. Its layers themselves are
// not read.
func decodePSD(data []byte, maxPixels int) (image.Image, error) {
	s := &span{b: data}
	h, err := readPSDHeader(s)
	if err != nil {
		return nil, err
	}
	if err := checkSize(h.width, h.height, maxPixels); err != nil {
		return nil, err
	}
	modeData, err := s.section(4)
	if err != nil {
		return nil, err
	}
	resources, err := s.section(4)
	if err != nil {
		return nil, err
	}
	profile, err := psdProfile(resources)
	if err != nil {
		return nil, err
	}
	layerSize := 4
	if h.big {
		layerSize = 8
	}
	layers, err := s.section(layerSize)
	if err != nil {
		return nil, err
	}
	colours, err := h.colourChannels()
	if err != nil {
		return nil, err
	}
	used := colours
	if mergedAlpha(layers, h.big) && h.channels > colours {
		used++
	}
	planes, err := readPlanes(s, h, used)
	if err != nil {
		return nil, err
	}
	src := psdPlanes{planes: planes, depth: h.depth, width: h.width}
	if h.mode.paletted {
		if len(modeData) < 768 {
			return nil, fmt.Errorf("%w: an indexed picture of a %d byte palette", ErrDamaged, len(modeData))
		}
		src.palette = modeData
	}
	shown := composite(h, src, colours, used > colours)
	if profile == nil || h.mode.profiled == nil {
		return shown, nil
	}
	return h.mode.profiled(shown, src, profile), nil
}

// psdICCProfile is the image resource that holds a document's ICC
// profile.
const psdICCProfile = 0x040F

// psdProfile is the ICC profile a document's image resources hold, nil
// for none: each resource 8BIM, its id, its Pascal name padded to even,
// and its size and data, padded to even.
func psdProfile(resources []byte) ([]byte, error) {
	s := &span{b: resources}
	for s.off < len(resources) {
		head, err := s.take(7)
		if err != nil {
			return nil, err
		}
		if string(head[:4]) != "8BIM" {
			return nil, fmt.Errorf("%w: an image resource signed %q", ErrDamaged, head[:4])
		}
		id := binary.BigEndian.Uint16(head[4:])
		name := int(head[6])
		if _, err := s.take(intconv.Must[uint64](name + (name+1)%2)); err != nil {
			return nil, err
		}
		size, err := s.take(4)
		if err != nil {
			return nil, err
		}
		n := uint64(binary.BigEndian.Uint32(size))
		data, err := s.take(n)
		if err != nil {
			return nil, err
		}
		if n%2 == 1 && s.off < len(resources) {
			if _, err := s.take(1); err != nil {
				return nil, err
			}
		}
		if id == psdICCProfile {
			return data, nil
		}
	}
	return nil, nil
}

// readPSDHeader reads a document's header: version 1 (PSD) or 2 (PSB),
// and what it holds within what the format allows.
func readPSDHeader(s *span) (psdHeader, error) {
	head, err := s.take(26)
	if err != nil {
		return psdHeader{}, err
	}
	be := binary.BigEndian
	version := be.Uint16(head[4:])
	h := psdHeader{
		big: version == 2, channels: int(be.Uint16(head[12:])), height: int(be.Uint32(head[14:])),
		width: int(be.Uint32(head[18:])), depth: int(be.Uint16(head[22:])),
	}
	modeID := int(be.Uint16(head[24:]))
	mode, ok := psdModeOf(modeID)
	if !ok {
		return psdHeader{}, fmt.Errorf("%w: colour mode %d", ErrDamaged, modeID)
	}
	h.mode = mode
	maxSide := 30000
	if h.big {
		maxSide = 300000
	}
	switch {
	case version != 1 && version != 2:
		return psdHeader{}, fmt.Errorf("%w: version %d", ErrDamaged, version)
	case h.channels < 1 || h.channels > 56:
		return psdHeader{}, fmt.Errorf("%w: %d channels", ErrDamaged, h.channels)
	case h.width > maxSide || h.height > maxSide:
		return psdHeader{}, fmt.Errorf("%w: %dx%d, past the format's %d", ErrDamaged, h.width, h.height, maxSide)
	case h.depth != 1 && h.depth != 8 && h.depth != 16 && h.depth != 32:
		return psdHeader{}, fmt.Errorf("%w: %d bits a channel", ErrDamaged, h.depth)
	case h.depth == 1 && h.mode.id != psdBitmap, h.mode.id == psdBitmap && h.depth != 1:
		return psdHeader{}, fmt.Errorf("%w: %d bits a channel in mode %d", ErrDamaged, h.depth, h.mode.id)
	}
	return h, nil
}

// colourChannels is how many of the merged picture's channels its
// colour mode takes.
func (h psdHeader) colourChannels() (int, error) {
	if n := h.mode.colours; h.channels < n {
		return 0, fmt.Errorf("%w: %d channels for colour mode %d", ErrDamaged, h.channels, h.mode.id)
	}
	return h.mode.colours, nil
}

// mergedAlpha reports a document whose layer section says its merged
// picture's first channel past its colours is its transparency: a
// negative layer count.
func mergedAlpha(layers []byte, big bool) bool {
	size := 4
	if big {
		size = 8
	}
	if len(layers) < size+2 {
		return false
	}
	return int16(binary.BigEndian.Uint16(layers[size:])) < 0 //nolint:gosec // the count's sign, as the format stores it
}

// readPlanes reads the first used channels of the merged picture, each a
// plane of rows of the header's depth.
func readPlanes(s *span, h psdHeader, used int) ([][]byte, error) {
	compression, err := s.u16()
	if err != nil {
		return nil, err
	}
	rowBytes := (h.width*h.depth + 7) / 8
	planeBytes := rowBytes * h.height
	switch compression {
	case psdRaw:
		planes := make([][]byte, used)
		for c := range planes {
			if planes[c], err = s.take(intconv.Must[uint64](planeBytes)); err != nil {
				return nil, err
			}
		}
		return planes, nil
	case psdRLE:
		return rlePlanes(s, h, used, rowBytes)
	case psdZIP, psdPredicted:
		return zipPlanes(s, h, used, rowBytes, compression == psdPredicted)
	}
	return nil, fmt.Errorf("%w: compression %d", ErrDamaged, compression)
}

// rlePlanes reads RLE (PackBits) planes: each row's byte count, for
// every channel's rows, then the rows.
func rlePlanes(s *span, h psdHeader, used, rowBytes int) ([][]byte, error) {
	countSize := uint64(2)
	if h.big {
		countSize = 4
	}
	counts, err := s.take(countSize * intconv.Must[uint64](h.channels) * intconv.Must[uint64](h.height))
	if err != nil {
		return nil, err
	}
	planes := make([][]byte, used)
	for c := range planes {
		plane := make([]byte, rowBytes*h.height)
		for y := range h.height {
			i := (c*h.height + y) * int(countSize)
			n := uint64(binary.BigEndian.Uint16(counts[i:]))
			if h.big {
				n = uint64(binary.BigEndian.Uint32(counts[i:]))
			}
			packed, err := s.take(n)
			if err != nil {
				return nil, err
			}
			if err := unpackBits(plane[y*rowBytes:(y+1)*rowBytes], packed); err != nil {
				return nil, fmt.Errorf("channel %d row %d: %w", c, y, err)
			}
		}
		planes[c] = plane
	}
	return planes, nil
}

// unpackBits fills row from PackBits data: a header n of 0..127 copies
// the n+1 bytes after it, one of -1..-127 repeats the next byte 1-n
// times, and -128 is nothing.
func unpackBits(row, packed []byte) error {
	at := 0
	for i := 0; i < len(packed); {
		n := int(int8(packed[i])) //nolint:gosec // PackBits' signed header byte
		i++
		switch {
		case n >= 0:
			if i+n+1 > len(packed) || at+n+1 > len(row) {
				return fmt.Errorf("%w: a literal run past its row", ErrDamaged)
			}
			at += copy(row[at:], packed[i:i+n+1])
			i += n + 1
		case n > -128:
			if i >= len(packed) || at+1-n > len(row) {
				return fmt.Errorf("%w: a repeat past its row", ErrDamaged)
			}
			for range 1 - n {
				row[at] = packed[i]
				at++
			}
			i++
		}
	}
	if at != len(row) {
		return fmt.Errorf("%w: a row of %d bytes, want %d", ErrDamaged, at, len(row))
	}
	return nil
}

// zipPlanes reads ZIP-compressed planes, all channels one zlib stream,
// each row's samples differences from the one before where predicted.
func zipPlanes(s *span, h psdHeader, used, rowBytes int, predicted bool) ([][]byte, error) {
	if predicted && h.depth != 8 && h.depth != 16 {
		return nil, fmt.Errorf("%w: predicted ZIP at %d bits", ErrDamaged, h.depth)
	}
	zr, err := zlib.NewReader(bytes.NewReader(s.b[s.off:]))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	defer zr.Close()
	planes := make([][]byte, used)
	for c := range planes {
		plane := make([]byte, rowBytes*h.height)
		if _, err := io.ReadFull(zr, plane); err != nil {
			return nil, fmt.Errorf("%w: channel %d: %w", ErrDamaged, c, err)
		}
		if predicted {
			unpredict(plane, rowBytes, h.depth)
		}
		planes[c] = plane
	}
	return planes, nil
}

// unpredict undoes a row's prediction: each sample is the sum of the
// ones before it in its row.
func unpredict(plane []byte, rowBytes, depth int) {
	for row := 0; row < len(plane); row += rowBytes {
		r := plane[row : row+rowBytes]
		if depth == 8 {
			for i := 1; i < len(r); i++ {
				r[i] += r[i-1]
			}
			continue
		}
		for i := 2; i+1 < len(r); i += 2 {
			v := binary.BigEndian.Uint16(r[i:]) + binary.BigEndian.Uint16(r[i-2:])
			binary.BigEndian.PutUint16(r[i:], v)
		}
	}
}

// sample is channel plane's sample at pixel i as 8 bits.
func sample(plane []byte, i, depth int) uint8 {
	switch depth {
	case 8:
		return plane[i]
	case 16:
		return uint8(binary.BigEndian.Uint16(plane[2*i:]) >> 8)
	case 32:
		f := math.Float32frombits(binary.BigEndian.Uint32(plane[4*i:]))
		return linearToSRGB(float64(f))
	}
	return 0
}

// coverage is an alpha plane's sample at pixel i as 8 bits: a 32-bit
// one, being coverage rather than colour, clamped, not encoded.
func coverage(plane []byte, i, depth int) uint8 {
	if depth != 32 {
		return sample(plane, i, depth)
	}
	return coverageOf(float64(math.Float32frombits(binary.BigEndian.Uint32(plane[4*i:]))))
}

// linearToSRGB is a linear sample, as 32-bit documents hold, encoded as
// sRGB's 8 bits.
func linearToSRGB(v float64) uint8 {
	switch {
	case !(v > 0):
		return 0
	case v >= 1:
		return 255
	case v <= 0.0031308:
		v = float64(v * 12.92)
	default:
		v = float64(1.055*gomath.Pow(v, 1/2.4)) - 0.055
	}
	return uint8(math.Round(float64(v * 255)))
}

// composite is the merged picture src holds, in sRGB with its
// transparency (alpha), the plane past its colours, where it has one.
func composite(h psdHeader, src psdPlanes, colours int, alpha bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, h.width, h.height))
	for i := range h.width * h.height {
		px := h.mode.pixel(src, i)
		if alpha {
			px.A = coverage(src.planes[colours], i, h.depth)
		}
		img.SetNRGBA(i%h.width, i/h.width, px)
	}
	return img
}

// labToSRGB is a Lab colour as a document stores it (L 0..255 for
// 0..100, a and b 0..255 for -128..127), relative to D50, in sRGB.
func labToSRGB(l8, a8, b8 uint8) (uint8, uint8, uint8) {
	l := float64(float64(float64(l8)*100) / 255)
	a, b := float64(a8)-128, float64(b8)-128
	fy := float64((l + 16) / 116)
	fx, fz := fy+float64(a/500), fy-float64(b/200)
	inv := func(t float64) float64 {
		if t > 6.0/29 {
			return float64(float64(t*t) * t)
		}
		return float64(3 * (6.0 / 29) * (6.0 / 29) * (t - 4.0/29))
	}
	x, y, z := float64(0.96422*inv(fx)), inv(fy), float64(0.82521*inv(fz))
	r := float64(3.1338561*x) - float64(1.6168667*y) - float64(0.4906146*z)
	g := float64(-0.9787684*x) + float64(1.9161415*y) + float64(0.0334540*z)
	bl := float64(0.0719453*x) - float64(0.2289914*y) + float64(1.4052427*z)
	return linearToSRGB(r), linearToSRGB(g), linearToSRGB(bl)
}
