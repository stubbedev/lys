package confined

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"image"
	"io"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
)

// The pixel types of an EXR channel.
const (
	exrUint  = 0
	exrHalf  = 1
	exrFloat = 2
)

// The compressions an EXR picture's chunks are read in.
const (
	exrNone = 0
	exrRLE  = 1
	exrZIPS = 2
	exrZIP  = 3
	exrPIZ  = 4
)

// exrLines is how many scan lines a chunk of each compression holds.
var exrLines = map[byte]int{exrNone: 1, exrRLE: 1, exrZIPS: 1, exrZIP: 16, exrPIZ: 32}

// exrChannel is a channel of an EXR picture: its name, pixel type and
// sampling (a sample at every xs-th column and ys-th line).
type exrChannel struct {
	name   string
	typ    int32
	xs, ys int
}

// size is the bytes a sample of the channel takes.
func (c exrChannel) size() int {
	if c.typ == exrHalf {
		return 2
	}
	return 4
}

// value is the channel's sample b begins.
func (c exrChannel) value(b []byte) float32 {
	switch c.typ {
	case exrHalf:
		return halfToFloat(binary.LittleEndian.Uint16(b))
	case exrFloat:
		return math.Float32frombits(binary.LittleEndian.Uint32(b))
	}
	return float32(binary.LittleEndian.Uint32(b))
}

// floorDiv is a / b rounded toward negative infinity, b positive.
func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// samples is how many of the n coordinates from lo on are multiples of
// s, as a channel sampled every s-th one has samples among them.
func samples(lo, n, s int) int {
	return floorDiv(lo+n-1, s) - floorDiv(lo-1, s)
}

// maxEXRPixelBytes is the most bytes a pixel of an EXR picture's
// channels may take: 64 channels of 32 bits.
const maxEXRPixelBytes = 256

// exrLayout is where an EXR picture's channels lie in a chunk: each line
// holds, of every channel sampled on it, its samples in turn.
type exrLayout struct {
	channels []exrChannel
	x0, w    int
}

// newEXRLayout is the layout of channels w pixels wide from column x0,
// refused past maxEXRPixelBytes a pixel.
func newEXRLayout(channels []exrChannel, x0, w int) (exrLayout, error) {
	pixelBytes := 0
	for _, c := range channels {
		pixelBytes += c.size()
	}
	if pixelBytes > maxEXRPixelBytes {
		return exrLayout{}, fmt.Errorf("%w: %d channels of %d bytes a pixel, past %d", ErrTooLarge, len(channels), pixelBytes, maxEXRPixelBytes)
	}
	return exrLayout{channels: channels, x0: x0, w: w}, nil
}

// across is how many samples channel c has on a line it is sampled on.
func (l exrLayout) across(c exrChannel) int { return samples(l.x0, l.w, c.xs) }

// lineBytes is the most bytes a line takes: every channel's samples.
func (l exrLayout) lineBytes() int {
	total := 0
	for _, c := range l.channels {
		total += l.across(c) * c.size()
	}
	return total
}

// bytes is the bytes the n lines from line y take.
func (l exrLayout) bytes(y, n int) int {
	total := 0
	for _, c := range l.channels {
		total += samples(y, n, c.ys) * l.across(c) * c.size()
	}
	return total
}

// exrHeader is what decoding an EXR picture needs of its header.
type exrHeader struct {
	channels    []exrChannel
	compression byte
	window      [4]int32
	primaries   chromaticities
}

// readEXRHeader reads the header of a single-part scan line picture,
// leaving s at its chunk offsets.
func readEXRHeader(s *span) (exrHeader, error) {
	head, err := s.take(8)
	if err != nil {
		return exrHeader{}, err
	}
	if v := binary.LittleEndian.Uint32(head[4:]); v&0xff != 2 || v&0x1a00 != 0 {
		return exrHeader{}, fmt.Errorf("%w: version %#x: only single-part scan line pictures are read", ErrUnsupported, v)
	}
	h := exrHeader{compression: 255, primaries: rec709}
	haveWindow := false
	for range maxIFDEntries {
		name, err := s.cstring()
		if err != nil || name == "" {
			if err == nil && (!haveWindow || h.channels == nil) {
				err = fmt.Errorf("%w: a header of no data window or channels", ErrDamaged)
			}
			return h, err
		}
		typ, err := s.cstring()
		if err != nil {
			return exrHeader{}, err
		}
		size, err := s.u32le()
		if err != nil {
			return exrHeader{}, err
		}
		value, err := s.take(uint64(size))
		if err != nil {
			return exrHeader{}, err
		}
		switch {
		case name == "channels" && typ == "chlist":
			if h.channels, err = exrChannels(value); err != nil {
				return exrHeader{}, err
			}
		case name == "chromaticities" && typ == "chromaticities" && len(value) == 32:
			for i := range h.primaries {
				h.primaries[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(value[4*i:])))
			}
		case name == "compression" && len(value) == 1:
			h.compression = value[0]
		case name == "dataWindow" && typ == "box2i" && len(value) == 16:
			for i := range h.window {
				h.window[i] = int32(binary.LittleEndian.Uint32(value[4*i:])) //nolint:gosec // the box's signed corners
			}
			haveWindow = true
		}
	}
	return exrHeader{}, fmt.Errorf("%w: a header of no end", ErrDamaged)
}

// decodeEXR decodes a single-part scan line OpenEXR picture, tone mapped.
func decodeEXR(data []byte, maxPixels int) (image.Image, error) {
	p, err := exrLight(data, maxPixels)
	if err != nil {
		return nil, err
	}
	return p.toneMapped(), nil
}

// exrLight is the light of a single-part scan line OpenEXR picture of
// half, float or uint channels, uncompressed or RLE, ZIPS, ZIP or PIZ
// compressed, read chunk by chunk, every chunk once: its R, G and B
// channels (or its Y and chroma, or its Y) and A.
func exrLight(data []byte, maxPixels int) (floatPicture, error) {
	s := &span{b: data}
	hd, err := readEXRHeader(s)
	if err != nil {
		return floatPicture{}, err
	}
	lines, ok := exrLines[hd.compression]
	if !ok {
		return floatPicture{}, fmt.Errorf("%w: compression %d", ErrUnsupported, hd.compression)
	}
	w, h := int(hd.window[2])-int(hd.window[0])+1, int(hd.window[3])-int(hd.window[1])+1
	if err := checkSize(w, h, maxPixels); err != nil {
		return floatPicture{}, err
	}
	for _, c := range hd.channels {
		if int(hd.window[0])%c.xs != 0 || int(hd.window[1])%c.ys != 0 || w%c.xs != 0 || h%c.ys != 0 {
			return floatPicture{}, fmt.Errorf("%w: channel %s sampled %dx%d over a window %v not on its samples", ErrDamaged, c.name, c.xs, c.ys, hd.window)
		}
	}
	layout, err := newEXRLayout(hd.channels, int(hd.window[0]), w)
	if err != nil {
		return floatPicture{}, err
	}
	y0 := int(hd.window[1])
	p, puts, finish, err := newEXRPicture(hd, w, h)
	if err != nil {
		return floatPicture{}, err
	}
	chunks := (h + lines - 1) / lines
	offsets, err := s.take(intconv.Must[uint64](8 * chunks))
	if err != nil {
		return floatPicture{}, err
	}
	done := make([]bool, chunks)
	buf := make([]byte, layout.lineBytes()*min(lines, h))
	for i := range chunks {
		off := binary.LittleEndian.Uint64(offsets[8*i:])
		if off > uint64(len(data))-8 {
			return floatPicture{}, fmt.Errorf("%w: chunk %d at %d past the file", ErrDamaged, i, off)
		}
		y := int(int32(binary.LittleEndian.Uint32(data[off:]))) - y0 //nolint:gosec // the chunk's signed first line
		n := uint64(binary.LittleEndian.Uint32(data[off+4:]))
		if y < 0 || y >= h || y%lines != 0 || done[y/lines] || n > uint64(len(data))-off-8 {
			return floatPicture{}, fmt.Errorf("%w: chunk %d of line %d and %d bytes", ErrDamaged, i, y, n)
		}
		done[y/lines] = true
		ny := min(lines, h-y)
		chunk := buf[:layout.bytes(y0+y, ny)]
		if err := exrChunk(chunk, data[off+8:off+8+n], hd.compression, layout, y0+y, ny); err != nil {
			return floatPicture{}, fmt.Errorf("chunk %d: %w", i, err)
		}
		layout.scatter(chunk, y0, y0+y, ny, puts)
	}
	finish()
	return p, nil
}

// scatter hands each sample of the ny lines from line y a chunk holds to
// its channel's put, by its column and line among the channel's
// samples (counted from the picture's first line, top).
func (l exrLayout) scatter(chunk []byte, top, y, ny int, puts []func(sx, sy int, v float32)) {
	at := 0
	for line := y; line < y+ny; line++ {
		for i, c := range l.channels {
			if floorDiv(line, c.ys)*c.ys != line {
				continue
			}
			n := l.across(c) * c.size()
			if put := puts[i]; put != nil {
				sy := samples(top, line-top, c.ys)
				for sx := range l.across(c) {
					put(sx, sy, c.value(chunk[at+sx*c.size():]))
				}
			}
			at += n
		}
	}
}

// cstring is the next NUL-terminated string, of at most 255 bytes.
func (s *span) cstring() (string, error) {
	rest := s.b[s.off:min(len(s.b), s.off+256)]
	n := bytes.IndexByte(rest, 0)
	if n < 0 {
		return "", fmt.Errorf("%w: a name with no end at %d", ErrDamaged, s.off)
	}
	b, _ := s.take(intconv.Must[uint64](n + 1))
	return string(b[:n]), nil
}

// u32le is the next little-endian uint32.
func (s *span) u32le() (uint32, error) {
	b, err := s.take(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

// exrChannels reads a channel list: each name, pixel type, linearity,
// reserved bytes and sampling, to an empty name.
func exrChannels(v []byte) ([]exrChannel, error) {
	s := &span{b: v}
	var out []exrChannel
	for range maxIFDEntries {
		name, err := s.cstring()
		if err != nil {
			return nil, err
		}
		if name == "" {
			return out, nil
		}
		b, err := s.take(16)
		if err != nil {
			return nil, err
		}
		typ := int32(binary.LittleEndian.Uint32(b)) //nolint:gosec // the type's enumeration
		xs, ys := binary.LittleEndian.Uint32(b[8:]), binary.LittleEndian.Uint32(b[12:])
		if typ < exrUint || typ > exrFloat || xs < 1 || ys < 1 || xs > 1<<16 || ys > 1<<16 {
			return nil, fmt.Errorf("%w: channel %s of type %d sampled %dx%d", ErrDamaged, name, typ, xs, ys)
		}
		out = append(out, exrChannel{name: name, typ: typ, xs: int(xs), ys: int(ys)})
	}
	return nil, fmt.Errorf("%w: a channel list of no end", ErrDamaged)
}

// exrChunk fills dst, the ny lines from line y as the layout lays them
// out, from a chunk's data in compression; data of as many bytes as dst
// was stored as it is.
func exrChunk(dst, data []byte, compression byte, l exrLayout, y, ny int) error {
	if len(data) == len(dst) {
		copy(dst, data)
		return nil
	}
	switch compression {
	case exrRLE:
		raw, err := unRLE(data, len(dst))
		if err != nil {
			return err
		}
		unpredictInterleave(dst, raw)
	case exrZIPS, exrZIP:
		raw, err := inflate(data, len(dst))
		if err != nil {
			return err
		}
		unpredictInterleave(dst, raw)
	case exrPIZ:
		return unPIZ(dst, data, l, y, ny)
	default:
		return fmt.Errorf("%w: chunk data of %d bytes uncompressed", ErrDamaged, len(data))
	}
	return nil
}

// inflate is the n bytes zlib data holds.
func inflate(data []byte, n int) ([]byte, error) {
	zr, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	defer zr.Close()
	raw := make([]byte, n)
	if _, err := io.ReadFull(zr, raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	return raw, nil
}

// unRLE undoes EXR's run-length encoding into n bytes: a negative count
// copies that many bytes, another repeats the next byte one more time
// than it says.
func unRLE(data []byte, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for i := 0; i < len(data); {
		c := int(int8(data[i])) //nolint:gosec // the run's signed count
		i++
		if c < 0 {
			if i-c > len(data) || len(out)-c > n {
				return nil, fmt.Errorf("%w: a literal run past its chunk", ErrDamaged)
			}
			out = append(out, data[i:i-c]...)
			i -= c
			continue
		}
		if i >= len(data) || len(out)+c+1 > n {
			return nil, fmt.Errorf("%w: a repeat past its chunk", ErrDamaged)
		}
		for range c + 1 {
			out = append(out, data[i])
		}
		i++
	}
	if len(out) != n {
		return nil, fmt.Errorf("%w: %d of %d bytes", ErrDamaged, len(out), n)
	}
	return out, nil
}

// unpredictInterleave undoes the predictor (each byte the one before it
// plus it, less 128) and the split of the bytes into their even and odd
// halves, from raw into dst.
func unpredictInterleave(dst, raw []byte) {
	for i := 1; i < len(raw); i++ {
		raw[i] = raw[i-1] + raw[i] - 128
	}
	half := (len(raw) + 1) / 2
	for i := range dst {
		if i%2 == 0 {
			dst[i] = raw[i/2]
		} else {
			dst[i] = raw[half+i/2]
		}
	}
}

// newEXRPicture is a picture of linear light for the header's R, G and
// B channels; or its Y with its RY and BY, luminance and chroma, the
// chroma upsampled; or its Y alone as gray; and its A. It is filled by
// each channel's put (nil for a channel it does not show), then
// finished.
func newEXRPicture(hd exrHeader, w, h int) (floatPicture, []func(sx, sy int, v float32), func(), error) {
	at := map[string]int{}
	for i, c := range hd.channels {
		at[c.name] = i
	}
	full := func(name string) (int, bool, error) {
		i, ok := at[name]
		if ok && (hd.channels[i].xs != 1 || hd.channels[i].ys != 1) {
			return 0, false, fmt.Errorf("%w: channel %s sampled %dx%d", ErrUnsupported, name, hd.channels[i].xs, hd.channels[i].ys)
		}
		return i, ok, nil
	}
	var idx [5]int
	var ok [5]bool
	for k, name := range []string{"R", "G", "B", "Y", "A"} {
		var err error
		if idx[k], ok[k], err = full(name); err != nil {
			return floatPicture{}, nil, nil, err
		}
	}
	p := floatPicture{w: w, h: h, rgb: make([]float32, 3*w*h)}
	puts := make([]func(sx, sy int, v float32), len(hd.channels))
	into := func(c int) func(sx, sy int, v float32) {
		return func(sx, sy int, v float32) { p.rgb[3*(sy*w+sx)+c] = v }
	}
	finish := func() {}
	ry, okRY := at["RY"]
	by, okBY := at["BY"]
	switch {
	case ok[0] && ok[1] && ok[2]:
		puts[idx[0]], puts[idx[1]], puts[idx[2]] = into(0), into(1), into(2)
	case ok[3] && okRY && okBY:
		c, err := newChroma(hd, w, h, hd.channels[ry], hd.channels[by])
		if err != nil {
			return floatPicture{}, nil, nil, err
		}
		puts[idx[3]], puts[ry], puts[by] = into(1), c.put(0), c.put(1)
		finish = func() { c.toRGB(p) }
	case ok[3]:
		puts[idx[3]] = func(sx, sy int, v float32) {
			i := 3 * (sy*w + sx)
			p.rgb[i], p.rgb[i+1], p.rgb[i+2] = v, v, v
		}
	default:
		return floatPicture{}, nil, nil, fmt.Errorf("%w: no R, G and B or Y channels", ErrDamaged)
	}
	if ok[4] {
		p.alpha = make([]float32, w*h)
		puts[idx[4]] = func(sx, sy int, v float32) { p.alpha[sy*w+sx] = v }
	}
	return p, puts, finish, nil
}

// chromaTaps are the weights OpenEXR's RgbaInputFile upsamples chroma
// with: a missing sample is the sum of those 1, 3, ... 13 samples
// either side of it times these, nearest first.
var chromaTaps = [...]float64{0.627123, -0.186077, 0.087929, -0.043159, 0.019597, -0.007540, 0.002128}

// chroma is a picture's RY and BY, sampled every xs-th column and ys-th
// line from its window's corner (x0, y0), and the luminance weights
// they are told against.
type chroma struct {
	xs, ys, x0, y0 int
	cw, ch, w, h   int
	planes         [2][]float32
	yw             [3]float64
}

// newChroma is the chroma of RY and BY, sampled alike every one or two
// columns and lines, told against the header's primaries.
func newChroma(hd exrHeader, w, h int, ry, by exrChannel) (*chroma, error) {
	if ry.xs != by.xs || ry.ys != by.ys || ry.xs > 2 || ry.ys > 2 {
		return nil, fmt.Errorf("%w: chroma sampled %dx%d and %dx%d", ErrUnsupported, ry.xs, ry.ys, by.xs, by.ys)
	}
	yw := hd.primaries.luminanceWeights()
	for _, v := range yw {
		if math.IsNaN(v) || math.IsInf(v, 0) || yw[1] == 0 {
			return nil, fmt.Errorf("%w: chromaticities %v of no luminance", ErrDamaged, hd.primaries)
		}
	}
	x0, y0 := int(hd.window[0]), int(hd.window[1])
	c := &chroma{xs: ry.xs, ys: ry.ys, x0: x0, y0: y0, w: w, h: h, cw: samples(x0, w, ry.xs), ch: samples(y0, h, ry.ys), yw: yw}
	c.planes[0] = make([]float32, c.cw*c.ch)
	c.planes[1] = make([]float32, c.cw*c.ch)
	return c, nil
}

// put stores plane k's samples.
func (c *chroma) put(k int) func(sx, sy int, v float32) {
	return func(sx, sy int, v float32) { c.planes[k][sy*c.cw+sx] = v }
}

// upsample is n values from a sampled every s-th coordinate from lo on,
// one for each coordinate: a sample's own value where it has one, else
// chromaTaps over the samples either side, the nearest repeated past
// the ends.
func upsample(out []float32, n, lo, s int, at func(k int) float32, count int) {
	first := floorDiv(lo+s-1, s) * s
	for i := range n {
		v := lo + i
		if s == 1 {
			out[i] = at(i)
			continue
		}
		if floorDiv(v, s)*s == v {
			out[i] = at((v - first) / s)
			continue
		}
		sum := 0.0
		for t, weight := range chromaTaps {
			left := min(max(floorDiv(v-2*t-1-first, s), 0), count-1)
			right := min(max(floorDiv(v+2*t+1-first, s), 0), count-1)
			sum += float64(weight * float64(at(left)+at(right)))
		}
		out[i] = float32(sum)
	}
}

// toRGB turns p's luminance, in its green, and the chroma into red,
// green and blue: R = (RY+1)Y, B = (BY+1)Y, and G what of Y they leave.
func (c *chroma) toRGB(p floatPicture) {
	rows := [2][]float32{make([]float32, c.w*c.ch), make([]float32, c.w*c.ch)}
	for k := range 2 {
		for sy := range c.ch {
			upsample(rows[k][sy*c.w:(sy+1)*c.w], c.w, c.x0, c.xs, func(i int) float32 { return c.planes[k][sy*c.cw+i] }, c.cw)
		}
	}
	col := [2][]float32{make([]float32, c.h), make([]float32, c.h)}
	for x := range c.w {
		for k := range 2 {
			upsample(col[k], c.h, c.y0, c.ys, func(i int) float32 { return rows[k][i*c.w+x] }, c.ch)
		}
		for y := range c.h {
			i := 3 * (y*c.w + x)
			lum := float64(p.rgb[i+1])
			ry, by := float64(col[0][y]), float64(col[1][y])
			if ry == 0 && by == 0 {
				p.rgb[i], p.rgb[i+2] = p.rgb[i+1], p.rgb[i+1]
				continue
			}
			r := float64((ry + 1) * lum)
			b := float64((by + 1) * lum)
			g := (lum - float64(r*c.yw[0]) - float64(b*c.yw[2])) / c.yw[1]
			p.rgb[i], p.rgb[i+1], p.rgb[i+2] = float32(r), float32(g), float32(b)
		}
	}
	c.fixSaturation(p)
}

// saturation is 1 less a colour's least channel over its greatest, 0
// for black.
func saturation(r, g, b float32) float64 {
	hi, lo := max(r, g, b), min(r, g, b)
	if !(hi > 0) {
		return 0
	}
	return 1 - float64(lo)/float64(hi)
}

// fixSaturation tames the colour fringes chroma upsampling leaves, as
// OpenEXR's RgbaInputFile does: a pixel more saturated than the mean of
// its four diagonal neighbours allows (sMax, a quarter of the way from
// that mean to 1) is desaturated to sMax, its luminance kept. Past the
// edges the nearest column repeats, the first row above the top and
// the last but one below the bottom, as RgbaInputFile reads them.
func (c *chroma) fixSaturation(p floatPicture) {
	sat := make([]float32, c.w*c.h)
	for i := range sat {
		sat[i] = float32(saturation(p.rgb[3*i], p.rgb[3*i+1], p.rgb[3*i+2]))
	}
	at := func(x, y int) float64 {
		if y >= c.h {
			y = c.h - 2
		}
		return float64(sat[max(y, 0)*c.w+min(max(x, 0), c.w-1)])
	}
	for y := range c.h {
		for x := range c.w {
			mean := min(1, float64(0.25*float64(at(x-1, y-1)+at(x+1, y-1)+at(x-1, y+1)+at(x+1, y+1))))
			s := float64(sat[y*c.w+x])
			limit := min(1, 1-float64((1-mean)*0.25))
			if s <= mean || s <= limit {
				continue
			}
			c.desaturate(p.rgb[3*(y*c.w+x):3*(y*c.w+x)+3], limit/s)
		}
	}
}

// desaturate draws a colour f of the way from its greatest channel back
// toward itself, then scales it to the luminance it had.
func (c *chroma) desaturate(rgb []float32, f float64) {
	hi := float64(max(rgb[0], rgb[1], rgb[2]))
	lum := func(r, g, b float64) float64 {
		return float64(r*c.yw[0]) + float64(g*c.yw[1]) + float64(b*c.yw[2])
	}
	in := lum(float64(rgb[0]), float64(rgb[1]), float64(rgb[2]))
	var out [3]float64
	for k := range 3 {
		out[k] = max(hi-float64((hi-float64(rgb[k]))*f), 0)
	}
	scale := 1.0
	if l := lum(out[0], out[1], out[2]); l > 0 {
		scale = in / l
	}
	for k := range 3 {
		rgb[k] = float32(float64(out[k] * scale))
	}
}

// chromaticities are a picture's primaries and white point: red, green,
// blue and white, each x then y.
type chromaticities [8]float64

// rec709 are the primaries and D65 white OpenEXR takes where a picture
// names none.
var rec709 = chromaticities{0.64, 0.33, 0.30, 0.60, 0.15, 0.06, 0.3127, 0.3290}

// luminanceWeights are how much each primary at full strength adds to
// luminance, together 1: the Y row of the primaries' RGB to XYZ matrix,
// scaled so white is 1, found by Cramer's rule.
func (c chromaticities) luminanceWeights() [3]float64 {
	var m [3][3]float64
	for k := range 3 {
		x, y := c[2*k], c[2*k+1]
		m[0][k], m[1][k], m[2][k] = x/y, 1, (1-x-y)/y
	}
	wx, wy := c[6], c[7]
	white := [3]float64{wx / wy, 1, (1 - wx - wy) / wy}
	det := func(m [3][3]float64) float64 {
		a := float64(m[0][0] * float64(float64(m[1][1]*m[2][2])-float64(m[1][2]*m[2][1])))
		b := float64(m[0][1] * float64(float64(m[1][0]*m[2][2])-float64(m[1][2]*m[2][0])))
		d := float64(m[0][2] * float64(float64(m[1][0]*m[2][1])-float64(m[1][1]*m[2][0])))
		return a - b + d
	}
	d := det(m)
	var out [3]float64
	for k := range 3 {
		mk := m
		for r := range 3 {
			mk[r][k] = white[r]
		}
		out[k] = det(mk) / d
	}
	return out
}

// halfToFloat is an IEEE 754 half's value.
func halfToFloat(h uint16) float32 {
	sign := uint32(h>>15) << 31
	exp := int(h>>10) & 0x1f
	mant := uint32(h) & 0x3ff
	switch {
	case exp == 0 && mant == 0:
		return math.Float32frombits(sign)
	case exp == 0:
		for mant&0x400 == 0 {
			mant <<= 1
			exp--
		}
		exp++
		mant &= 0x3ff
	case exp == 31:
		return math.Float32frombits(sign | 0x7f800000 | mant<<13)
	}
	return math.Float32frombits(sign | intconv.Must[uint32](exp+112)<<23 | mant<<13)
}
