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

// exrChannel is a channel of an EXR picture: its name and pixel type.
type exrChannel struct {
	name string
	typ  int32
}

// size is the bytes a sample of the channel takes.
func (c exrChannel) size() int {
	if c.typ == exrHalf {
		return 2
	}
	return 4
}

// maxEXRPixelBytes is the most bytes a pixel of an EXR picture's
// channels may take: 64 channels of 32 bits.
const maxEXRPixelBytes = 256

// exrLayout is where an EXR picture's channels lie in a chunk's lines:
// each channel's samples of a line in turn.
type exrLayout struct {
	channels []exrChannel
	starts   []int
	w        int
	rowBytes int
}

// newEXRLayout is the layout of channels w pixels wide, refused past
// maxEXRPixelBytes a pixel.
func newEXRLayout(channels []exrChannel, w int) (exrLayout, error) {
	l := exrLayout{channels: channels, starts: make([]int, len(channels)), w: w}
	pixelBytes := 0
	for i, c := range channels {
		l.starts[i] = w * pixelBytes
		pixelBytes += c.size()
	}
	if pixelBytes > maxEXRPixelBytes {
		return exrLayout{}, fmt.Errorf("%w: %d channels of %d bytes a pixel, past %d", ErrTooLarge, len(channels), pixelBytes, maxEXRPixelBytes)
	}
	l.rowBytes = w * pixelBytes
	return l, nil
}

// sample is channel i's value at x of the line row holds.
func (l exrLayout) sample(row []byte, i, x int) float32 {
	c := l.channels[i]
	b := row[l.starts[i]+x*c.size():]
	switch c.typ {
	case exrHalf:
		return halfToFloat(binary.LittleEndian.Uint16(b))
	case exrFloat:
		return math.Float32frombits(binary.LittleEndian.Uint32(b))
	}
	return float32(binary.LittleEndian.Uint32(b))
}

// exrHeader is what decoding an EXR picture needs of its header.
type exrHeader struct {
	channels    []exrChannel
	compression byte
	window      [4]int32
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
	h := exrHeader{compression: 255}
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

// decodeEXR decodes a single-part scan line OpenEXR picture of half,
// float or uint channels, uncompressed or RLE, ZIPS, ZIP or PIZ
// compressed, chunk by chunk, every chunk once: its R, G and B channels
// (or its Y) and A, tone mapped.
func decodeEXR(data []byte, maxPixels int) (image.Image, error) {
	s := &span{b: data}
	hd, err := readEXRHeader(s)
	if err != nil {
		return nil, err
	}
	lines, ok := exrLines[hd.compression]
	if !ok {
		return nil, fmt.Errorf("%w: compression %d", ErrUnsupported, hd.compression)
	}
	w, h := int(hd.window[2])-int(hd.window[0])+1, int(hd.window[3])-int(hd.window[1])+1
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	layout, err := newEXRLayout(hd.channels, w)
	if err != nil {
		return nil, err
	}
	p, fill, err := newEXRPicture(layout, h)
	if err != nil {
		return nil, err
	}
	chunks := (h + lines - 1) / lines
	offsets, err := s.take(intconv.Must[uint64](8 * chunks))
	if err != nil {
		return nil, err
	}
	done := make([]bool, chunks)
	buf := make([]byte, layout.rowBytes*min(lines, h))
	for i := range chunks {
		off := binary.LittleEndian.Uint64(offsets[8*i:])
		if off > uint64(len(data))-8 {
			return nil, fmt.Errorf("%w: chunk %d at %d past the file", ErrDamaged, i, off)
		}
		y := int(int32(binary.LittleEndian.Uint32(data[off:]))) - int(hd.window[1]) //nolint:gosec // the chunk's signed first line
		n := uint64(binary.LittleEndian.Uint32(data[off+4:]))
		if y < 0 || y >= h || y%lines != 0 || done[y/lines] || n > uint64(len(data))-off-8 {
			return nil, fmt.Errorf("%w: chunk %d of line %d and %d bytes", ErrDamaged, i, y, n)
		}
		done[y/lines] = true
		ny := min(lines, h-y)
		chunk := buf[:ny*layout.rowBytes]
		if err := exrChunk(chunk, data[off+8:off+8+n], hd.compression, layout, ny); err != nil {
			return nil, fmt.Errorf("chunk %d: %w", i, err)
		}
		for k := range ny {
			fill(y+k, chunk[k*layout.rowBytes:(k+1)*layout.rowBytes])
		}
	}
	return p.toneMapped(), nil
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
// reserved bytes and sampling, to an empty name; a channel sampled past
// every pixel is not read.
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
		if typ < exrUint || typ > exrFloat || xs != 1 || ys != 1 {
			return nil, fmt.Errorf("%w: channel %s of type %d sampled %dx%d", ErrDamaged, name, typ, xs, ys)
		}
		out = append(out, exrChannel{name: name, typ: typ})
	}
	return nil, fmt.Errorf("%w: a channel list of no end", ErrDamaged)
}

// exrChunk fills dst, ny lines of the picture's rows (each channel's
// samples of a line in turn), from a chunk's data in compression; data
// of as many bytes as dst was stored as it is.
func exrChunk(dst, data []byte, compression byte, l exrLayout, ny int) error {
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
		return unPIZ(dst, data, l, ny)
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

// newEXRPicture is a picture of linear light for the layout's R, G and
// B channels, or its Y as gray, and its A, and how a line of it is
// filled from a line of the channels.
func newEXRPicture(l exrLayout, h int) (floatPicture, func(y int, row []byte), error) {
	at := map[string]int{}
	for i, c := range l.channels {
		at[c.name] = i
	}
	r, okR := at["R"]
	g, okG := at["G"]
	b, okB := at["B"]
	if !okR || !okG || !okB {
		y, okY := at["Y"]
		if !okY {
			return floatPicture{}, nil, fmt.Errorf("%w: no R, G and B or Y channels", ErrDamaged)
		}
		r, g, b = y, y, y
	}
	p := floatPicture{w: l.w, h: h, rgb: make([]float32, 3*l.w*h)}
	a, okA := at["A"]
	if okA {
		p.alpha = make([]float32, l.w*h)
	}
	fill := func(y int, row []byte) {
		for x := range l.w {
			i := y*l.w + x
			p.rgb[3*i] = l.sample(row, r, x)
			p.rgb[3*i+1] = l.sample(row, g, x)
			p.rgb[3*i+2] = l.sample(row, b, x)
			if okA {
				p.alpha[i] = l.sample(row, a, x)
			}
		}
	}
	return p, fill, nil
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
