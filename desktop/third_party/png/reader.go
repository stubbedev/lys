// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package png is image/png's decoder with its memory off the Go heap,
// and scaling down while it decodes. LYS_SHELL-PATCHES.md says what
// differs.
//
// The PNG specification is at https://www.w3.org/TR/PNG/.
package png

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"image"
	"image/color"
	"io"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
)

// Color type, as per the PNG spec.
const (
	ctGrayscale      = 0
	ctTrueColor      = 2
	ctPaletted       = 3
	ctGrayscaleAlpha = 4
	ctTrueColorAlpha = 6
)

// A cb is a combination of color type and bit depth.
const (
	cbInvalid = iota
	cbG1
	cbG2
	cbG4
	cbG8
	cbGA8
	cbTC8
	cbP1
	cbP2
	cbP4
	cbP8
	cbTCA8
	cbG16
	cbGA16
	cbTC16
	cbTCA16
)

func cbPaletted(cb int) bool {
	return cbP1 <= cb && cb <= cbP8
}

func cbTrueColor(cb int) bool {
	return cb == cbTC8 || cb == cbTC16
}

// Filter type, as per the PNG spec.
const (
	ftNone    = 0
	ftSub     = 1
	ftUp      = 2
	ftAverage = 3
	ftPaeth   = 4
	nFilter   = 5
)

// Interlace type.
const (
	itNone  = 0
	itAdam7 = 1
)

// interlaceScan defines the placement and size of a pass for Adam7 interlacing.
type interlaceScan struct {
	xFactor, yFactor, xOffset, yOffset int
}

// interlacing defines Adam7 interlacing, with 7 passes of reduced images.
// See https://www.w3.org/TR/PNG/#8Interlace
var interlacing = []interlaceScan{
	{8, 8, 0, 0},
	{8, 8, 4, 0},
	{4, 8, 0, 4},
	{4, 4, 2, 0},
	{2, 4, 0, 2},
	{2, 2, 1, 0},
	{1, 2, 0, 1},
}

// Decoding stage.
// The PNG specification says that the IHDR, PLTE (if present), tRNS (if
// present), IDAT and IEND chunks must appear in that order. There may be
// multiple IDAT chunks, and IDAT chunks must be sequential (i.e. they may not
// have any other chunks between them).
// https://www.w3.org/TR/PNG/#5ChunkOrdering
const (
	dsStart = iota
	dsSeenIHDR
	dsSeenPLTE
	dsSeentRNS
	dsSeenIDAT
	dsSeenIEND
)

const pngHeader = "\x89PNG\r\n\x1a\n"

// source reads r and keeps the first error it gives that is not its
// end, which the inflater's errors would otherwise pass for damage.
type source struct {
	r   io.Reader
	err error
}

func (s *source) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && err != io.EOF && s.err == nil {
		s.err = err
	}
	return n, err
}

type decoder struct {
	r     source
	mem   *memory.Shared
	shift uint
	// pix is the decoded image, whole the full size image an interlaced
	// one is scaled down from, rows the current and previous row and one
	// row of pixels, and sums a scaled row's channel sums.
	pix, whole, rows memory.Slice[byte]
	sums             memory.Slice[uint32]

	img           image.Image
	crc           hash.Hash32
	width, height int
	depth         int
	palette       color.Palette
	cb            int
	stage         int
	idatLength    uint32
	tmp           [3 * 256]byte
	interlace     int

	// useTransparent and transparent are used for grayscale and truecolor
	// transparency, as opposed to palette transparency.
	useTransparent bool
	transparent    [6]byte
}

// A FormatError reports that the input is not a valid PNG.
type FormatError string

func (e FormatError) Error() string { return "png: invalid format: " + string(e) }

var chunkOrderError = FormatError("chunk out of order")

// An UnsupportedError reports that the input uses a valid but unimplemented PNG feature.
type UnsupportedError string

func (e UnsupportedError) Error() string { return "png: unsupported feature: " + string(e) }

func (d *decoder) parseIHDR(length uint32) error {
	if length != 13 {
		return FormatError("bad IHDR length")
	}
	if _, err := io.ReadFull(&d.r, d.tmp[:13]); err != nil {
		return err
	}
	d.crc.Write(d.tmp[:13])
	if d.tmp[10] != 0 {
		return UnsupportedError("compression method")
	}
	if d.tmp[11] != 0 {
		return UnsupportedError("filter method")
	}
	if d.tmp[12] != itNone && d.tmp[12] != itAdam7 {
		return FormatError("invalid interlace method")
	}
	d.interlace = int(d.tmp[12])

	w := int32(binary.BigEndian.Uint32(d.tmp[0:4]))
	h := int32(binary.BigEndian.Uint32(d.tmp[4:8]))
	if w <= 0 || h <= 0 {
		return FormatError("non-positive dimension")
	}
	nPixels64 := int64(w) * int64(h)
	nPixels := int(nPixels64)
	if nPixels64 != int64(nPixels) {
		return UnsupportedError("dimension overflow")
	}
	// There can be up to 8 bytes per pixel, for 16 bits per channel RGBA.
	if nPixels != (nPixels*8)/8 {
		return UnsupportedError("dimension overflow")
	}

	d.cb = cbInvalid
	d.depth = int(d.tmp[8])
	switch d.depth {
	case 1:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG1
		case ctPaletted:
			d.cb = cbP1
		}
	case 2:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG2
		case ctPaletted:
			d.cb = cbP2
		}
	case 4:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG4
		case ctPaletted:
			d.cb = cbP4
		}
	case 8:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG8
		case ctTrueColor:
			d.cb = cbTC8
		case ctPaletted:
			d.cb = cbP8
		case ctGrayscaleAlpha:
			d.cb = cbGA8
		case ctTrueColorAlpha:
			d.cb = cbTCA8
		}
	case 16:
		switch d.tmp[9] {
		case ctGrayscale:
			d.cb = cbG16
		case ctTrueColor:
			d.cb = cbTC16
		case ctGrayscaleAlpha:
			d.cb = cbGA16
		case ctTrueColorAlpha:
			d.cb = cbTCA16
		}
	}
	if d.cb == cbInvalid {
		return UnsupportedError(fmt.Sprintf("bit depth %d, color type %d", d.tmp[8], d.tmp[9]))
	}
	d.width, d.height = int(w), int(h)
	return d.verifyChecksum()
}

func (d *decoder) parsePLTE(length uint32) error {
	np := int(length / 3) // The number of palette entries.
	if length%3 != 0 || np <= 0 || np > 256 || np > 1<<uint(d.depth) {
		return FormatError("bad PLTE length")
	}
	n, err := io.ReadFull(&d.r, d.tmp[:3*np])
	if err != nil {
		return err
	}
	d.crc.Write(d.tmp[:n])
	switch d.cb {
	case cbP1, cbP2, cbP4, cbP8:
		d.palette = make(color.Palette, 256)
		for i := 0; i < np; i++ {
			d.palette[i] = color.RGBA{d.tmp[3*i+0], d.tmp[3*i+1], d.tmp[3*i+2], 0xff}
		}
		for i := np; i < 256; i++ {
			// Initialize the rest of the palette to opaque black. The spec (section
			// 11.2.3) says that "any out-of-range pixel value found in the image data
			// is an error", but some real-world PNG files have out-of-range pixel
			// values. We fall back to opaque black, the same as libpng 1.5.13;
			// ImageMagick 6.5.7 returns an error.
			d.palette[i] = color.RGBA{0x00, 0x00, 0x00, 0xff}
		}
		d.palette = d.palette[:np]
	case cbTC8, cbTCA8, cbTC16, cbTCA16:
		// As per the PNG spec, a PLTE chunk is optional (and for practical purposes,
		// ignorable) for the ctTrueColor and ctTrueColorAlpha color types (section 4.1.2).
	default:
		return FormatError("PLTE, color type mismatch")
	}
	return d.verifyChecksum()
}

func (d *decoder) parsetRNS(length uint32) error {
	switch d.cb {
	case cbG1, cbG2, cbG4, cbG8, cbG16:
		if length != 2 {
			return FormatError("bad tRNS length")
		}
		n, err := io.ReadFull(&d.r, d.tmp[:length])
		if err != nil {
			return err
		}
		d.crc.Write(d.tmp[:n])

		copy(d.transparent[:], d.tmp[:length])
		switch d.cb {
		case cbG1:
			d.transparent[1] *= 0xff
		case cbG2:
			d.transparent[1] *= 0x55
		case cbG4:
			d.transparent[1] *= 0x11
		}
		d.useTransparent = true

	case cbTC8, cbTC16:
		if length != 6 {
			return FormatError("bad tRNS length")
		}
		n, err := io.ReadFull(&d.r, d.tmp[:length])
		if err != nil {
			return err
		}
		d.crc.Write(d.tmp[:n])

		copy(d.transparent[:], d.tmp[:length])
		d.useTransparent = true

	case cbP1, cbP2, cbP4, cbP8:
		if length > 256 {
			return FormatError("bad tRNS length")
		}
		n, err := io.ReadFull(&d.r, d.tmp[:length])
		if err != nil {
			return err
		}
		d.crc.Write(d.tmp[:n])

		if len(d.palette) < n {
			d.palette = d.palette[:n]
		}
		for i := 0; i < n; i++ {
			rgba := d.palette[i].(color.RGBA)
			d.palette[i] = color.NRGBA{rgba.R, rgba.G, rgba.B, d.tmp[i]}
		}

	default:
		return FormatError("tRNS, color type mismatch")
	}
	return d.verifyChecksum()
}

// Read presents one or more IDAT chunks as one continuous stream (minus the
// intermediate chunk headers and footers). If the PNG data looked like:
//
//	... len0 IDAT xxx crc0 len1 IDAT yy crc1 len2 IEND crc2
//
// then this reader presents xxxyy. For well-formed PNG data, the decoder state
// immediately before the first Read call is that d.r is positioned between the
// first IDAT and xxx, and the decoder state immediately after the last Read
// call is that d.r is positioned between yy and crc1.
func (d *decoder) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for d.idatLength == 0 {
		// We have exhausted an IDAT chunk. Verify the checksum of that chunk.
		if err := d.verifyChecksum(); err != nil {
			return 0, err
		}
		// Read the length and chunk type of the next chunk, and check that
		// it is an IDAT chunk.
		if _, err := io.ReadFull(&d.r, d.tmp[:8]); err != nil {
			return 0, err
		}
		d.idatLength = binary.BigEndian.Uint32(d.tmp[:4])
		if string(d.tmp[4:8]) != "IDAT" {
			return 0, FormatError("not enough pixel data")
		}
		d.crc.Reset()
		d.crc.Write(d.tmp[4:8])
	}
	if int(d.idatLength) < 0 {
		return 0, UnsupportedError("IDAT chunk length overflow")
	}
	n, err := d.r.Read(p[:min(len(p), int(d.idatLength))])
	d.crc.Write(p[:n])
	d.idatLength -= uint32(n)
	return n, err
}

// decode decodes the IDAT data into an image.
func (d *decoder) decode() (image.Image, error) {
	r, err := newInflater(d)
	if err != nil {
		return nil, err
	}
	defer r.free()

	src := d.wire()
	if d.shift == 0 {
		if err := d.decodeWhole(r, src, &d.pix); err != nil {
			return nil, err
		}
	} else if err := d.decodeScaled(r, src); err != nil {
		return nil, err
	}

	// Check for EOF, to verify the zlib checksum.
	n := 0
	for i := 0; n == 0 && err == nil; i++ {
		if i == 100 {
			return nil, io.ErrNoProgress
		}
		n, err = r.Read(d.tmp[:1])
	}
	if d.r.err != nil {
		return nil, d.r.err
	}
	if err != nil && err != io.EOF {
		return nil, FormatError(err.Error())
	}
	if n != 0 || d.idatLength != 0 {
		return nil, FormatError("too much pixel data")
	}

	if d.shift == 0 {
		return src.pixels.image(d.pix.Elems(), d.width, d.height, d.palette), nil
	}
	return src.pixels.scaled().image(d.pix.Elems(), scaledSide(d.width, d.shift), scaledSide(d.height, d.shift), nil), nil
}

// decodeWhole decodes the image at its full size into *dst, which it
// allocates.
func (d *decoder) decodeWhole(r io.Reader, src wire, dst *memory.Slice[byte]) error {
	pixelBytes := src.pixels.bytes()
	stride := d.width * pixelBytes
	if err := d.alloc(dst, stride*d.height); err != nil {
		return err
	}
	pix := dst.Elems()
	if d.interlace == itNone {
		if err := d.alloc(&d.rows, 2*src.rowSize(d.width)); err != nil {
			return err
		}
		return d.readRows(r, src, d.width, d.height, func(y int, cdat []byte) {
			d.expand(pix[y*stride:][:stride], cdat)
		})
	}
	if err := d.alloc(&d.rows, 2*src.rowSize(d.width)+stride); err != nil {
		return err
	}
	for _, p := range interlacing {
		// Add the multiplication factor and subtract one, effectively rounding up.
		width := (d.width - p.xOffset + p.xFactor - 1) / p.xFactor
		height := (d.height - p.yOffset + p.yFactor - 1) / p.yFactor
		// A PNG image can't have zero width or height, but for an interlaced
		// image, an individual pass might have zero width or height. If so, we
		// shouldn't even read a per-row filter type byte, so skip it.
		if width == 0 || height == 0 {
			continue
		}
		line := d.rows.Elems()[2*src.rowSize(d.width):][:width*pixelBytes]
		err := d.readRows(r, src, width, height, func(y int, cdat []byte) {
			d.expand(line, cdat)
			row := pix[(y*p.yFactor+p.yOffset)*stride:][:stride]
			for x := range width {
				copy(row[(x*p.xFactor+p.xOffset)*pixelBytes:], line[x*pixelBytes:][:pixelBytes])
			}
		})
		if err != nil {
			return err
		}
		clear(d.rows.Elems()[:2*src.rowSize(width)])
	}
	return nil
}

// decodeScaled decodes the image scaled down by 1<<d.shift into d.pix.
func (d *decoder) decodeScaled(r io.Reader, src wire) error {
	out := src.pixels.scaled()
	stride := scaledSide(d.width, d.shift) * out.bytes()
	height := scaledSide(d.height, d.shift)
	lineBytes := d.width * src.pixels.bytes()
	if d.interlace != itNone {
		if err := d.decodeWhole(r, src, &d.whole); err != nil {
			return err
		}
	}
	if err := d.alloc(&d.pix, stride*height); err != nil {
		return err
	}
	sums, err := memory.MakeSlice[uint32](d.mem, scaledSide(d.width, d.shift)*out.bytes())
	if err != nil {
		return d.allocError(4*stride, err)
	}
	d.sums = sums
	s := scaler{shift: d.shift, width: d.width, pixels: src.pixels, sums: sums.Elems()}
	if src.pixels == paletted {
		s.palette = premultiplied(d.palette)
	}
	pix := d.pix.Elems()
	add := func(y int, line []byte) {
		s.add(line)
		if end := y + 1; end&(1<<d.shift-1) == 0 || end == d.height {
			s.flush(pix[y>>d.shift*stride:][:stride])
		}
	}
	if d.interlace != itNone {
		whole := d.whole.Elems()
		for y := range d.height {
			add(y, whole[y*lineBytes:][:lineBytes])
		}
		return nil
	}
	if err := d.alloc(&d.rows, 2*src.rowSize(d.width)+lineBytes); err != nil {
		return err
	}
	line := d.rows.Elems()[2*src.rowSize(d.width):]
	return d.readRows(r, src, d.width, d.height, func(y int, cdat []byte) {
		d.expand(line, cdat)
		add(y, line)
	})
}

// alloc allocates n zeroed bytes in d.mem as *dst, which release frees.
func (d *decoder) alloc(dst *memory.Slice[byte], n int) error {
	buf, err := memory.MakeSlice[byte](d.mem, n)
	if err != nil {
		return d.allocError(n, err)
	}
	*dst = buf
	return nil
}

func (d *decoder) allocError(n int, err error) error {
	return fmt.Errorf("png: allocating %d bytes for a %dx%d image: %w", n, d.width, d.height, err)
}

// readRows reads the width x height rows of an image, or of a pass of an
// interlaced one, and hands each to emit with its filter undone. It
// works in the first two rows of d.rows, which are zero before it: the
// row above the first.
func (d *decoder) readRows(r io.Reader, src wire, width, height int, emit func(y int, cdat []byte)) error {
	bytesPerPixel := (src.bitsPerPixel + 7) / 8
	rowSize := src.rowSize(width)
	// cr and pr are the bytes for the current and previous row.
	cr, pr := d.rows.Elems()[:rowSize], d.rows.Elems()[rowSize:][:rowSize]

	for y := 0; y < height; y++ {
		// Read the decompressed bytes.
		_, err := io.ReadFull(r, cr)
		if err != nil {
			if err == io.EOF || err == io.ErrUnexpectedEOF {
				return FormatError("not enough pixel data")
			}
			return err
		}

		// Apply the filter.
		cdat := cr[1:]
		pdat := pr[1:]
		switch cr[0] {
		case ftNone:
			// No-op.
		case ftSub:
			for i := bytesPerPixel; i < len(cdat); i++ {
				cdat[i] += cdat[i-bytesPerPixel]
			}
		case ftUp:
			for i, p := range pdat {
				cdat[i] += p
			}
		case ftAverage:
			// The first column has no column to the left of it, so it is a
			// special case. We know that the first column exists because we
			// check above that width != 0, and so len(cdat) != 0.
			for i := 0; i < bytesPerPixel; i++ {
				cdat[i] += pdat[i] / 2
			}
			for i := bytesPerPixel; i < len(cdat); i++ {
				cdat[i] += uint8((int(cdat[i-bytesPerPixel]) + int(pdat[i])) / 2)
			}
		case ftPaeth:
			filterPaeth(cdat, pdat, bytesPerPixel)
		default:
			return FormatError("bad filter type")
		}

		emit(y, cdat)

		// The current row for y is the previous row for y+1.
		pr, cr = cr, pr
	}
	return nil
}

func (d *decoder) parseIDAT(length uint32) (err error) {
	d.idatLength = length
	d.img, err = d.decode()
	if err != nil {
		return err
	}
	return d.verifyChecksum()
}

func (d *decoder) parseIEND(length uint32) error {
	if length != 0 {
		return FormatError("bad IEND length")
	}
	return d.verifyChecksum()
}

func (d *decoder) parseChunk() error {
	// Read the length and chunk type.
	if _, err := io.ReadFull(&d.r, d.tmp[:8]); err != nil {
		return err
	}
	length := binary.BigEndian.Uint32(d.tmp[:4])
	d.crc.Reset()
	d.crc.Write(d.tmp[4:8])

	// Read the chunk data.
	switch string(d.tmp[4:8]) {
	case "IHDR":
		if d.stage != dsStart {
			return chunkOrderError
		}
		d.stage = dsSeenIHDR
		return d.parseIHDR(length)
	case "PLTE":
		if d.stage != dsSeenIHDR {
			return chunkOrderError
		}
		d.stage = dsSeenPLTE
		return d.parsePLTE(length)
	case "tRNS":
		if cbPaletted(d.cb) {
			if d.stage != dsSeenPLTE {
				return chunkOrderError
			}
		} else if cbTrueColor(d.cb) {
			if d.stage != dsSeenIHDR && d.stage != dsSeenPLTE {
				return chunkOrderError
			}
		} else if d.stage != dsSeenIHDR {
			return chunkOrderError
		}
		d.stage = dsSeentRNS
		return d.parsetRNS(length)
	case "IDAT":
		if d.stage < dsSeenIHDR || d.stage > dsSeenIDAT || (d.stage == dsSeenIHDR && cbPaletted(d.cb)) {
			return chunkOrderError
		} else if d.stage == dsSeenIDAT {
			// Ignore trailing zero-length or garbage IDAT chunks.
			//
			// This does not affect valid PNG images that contain multiple IDAT
			// chunks, since the first call to parseIDAT below will consume all
			// consecutive IDAT chunks required for decoding the image.
			break
		}
		d.stage = dsSeenIDAT
		return d.parseIDAT(length)
	case "IEND":
		if d.stage != dsSeenIDAT {
			return chunkOrderError
		}
		d.stage = dsSeenIEND
		return d.parseIEND(length)
	}
	if length > 0x7fffffff {
		return FormatError(fmt.Sprintf("Bad chunk length: %d", length))
	}
	// Ignore this chunk (of a known length).
	for length > 0 {
		n, err := io.ReadFull(&d.r, d.tmp[:min(len(d.tmp), int(length))])
		if err != nil {
			return err
		}
		d.crc.Write(d.tmp[:n])
		length -= uint32(n)
	}
	return d.verifyChecksum()
}

func (d *decoder) verifyChecksum() error {
	if _, err := io.ReadFull(&d.r, d.tmp[:4]); err != nil {
		return err
	}
	if binary.BigEndian.Uint32(d.tmp[:4]) != d.crc.Sum32() {
		return FormatError("invalid checksum")
	}
	return nil
}

func (d *decoder) checkHeader() error {
	_, err := io.ReadFull(&d.r, d.tmp[:len(pngHeader)])
	if err != nil {
		return err
	}
	if string(d.tmp[:len(pngHeader)]) != pngHeader {
		return FormatError("not a PNG file")
	}
	return nil
}

// decodeFile reads the file from its header to its IEND chunk.
func (d *decoder) decodeFile() error {
	if err := d.checkHeader(); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return err
	}
	for d.stage != dsSeenIEND {
		if err := d.parseChunk(); err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return err
		}
	}
	return nil
}

// release frees what the decode worked in, and the image too when
// withPix is set, and hands the pages back to the system.
func (d *decoder) release(withPix bool) error {
	work := []memory.Slice[byte]{d.rows, d.whole}
	if withPix {
		work = append(work, d.pix)
		d.pix = memory.Slice[byte]{}
	}
	sums := d.sums
	d.rows, d.whole, d.sums = memory.Slice[byte]{}, memory.Slice[byte]{}, memory.Slice[uint32]{}
	if err := errors.Join(offheap.Free(d.mem, sums), offheap.Free(d.mem, work...)); err != nil {
		return fmt.Errorf("png: releasing the decode's memory: %w", err)
	}
	return nil
}

// Decode reads a PNG image from r into memory mem holds and returns it,
// the image image/png's Decode gives, with the slice that frees its
// pixels. What the decode works in is freed before it returns, and on
// an error nothing stays allocated.
func Decode(r io.Reader, mem *memory.Shared) (image.Image, memory.Slice[byte], error) {
	return DecodeScaled(r, mem, 0)
}

// DecodeScaled is Decode scaled down by 1<<shift, 0 to MaxShift, while
// it decodes: the image is ceil(width/2^shift) x ceil(height/2^shift),
// each pixel the mean of the block of 2^shift x 2^shift it stands for,
// or of what of it lies inside the image, weighted by alpha. A scaled
// grayscale image without transparency is an *image.Gray, any other an
// *image.RGBA. It holds a row of sums besides the scaled image and never
// the whole one, but for an interlaced image, whose rows come in seven
// passes.
func DecodeScaled(r io.Reader, mem *memory.Shared, shift uint) (image.Image, memory.Slice[byte], error) {
	if shift > MaxShift {
		return nil, memory.Slice[byte]{}, fmt.Errorf("png: a scale-down by %d, past 1/%d", 1<<shift, 1<<MaxShift)
	}
	d := decoder{r: source{r: r}, crc: crc32.NewIEEE(), mem: mem, shift: shift}
	if err := d.decodeFile(); err != nil {
		return nil, memory.Slice[byte]{}, errors.Join(err, d.release(true))
	}
	if err := d.release(false); err != nil {
		return nil, memory.Slice[byte]{}, errors.Join(err, d.release(true))
	}
	return d.img, d.pix, nil
}
