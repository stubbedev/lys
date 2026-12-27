package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/media/demux"
)

// rawVideoCodec decodes QuickTime's uncompressed video sample entries:
// "raw " (packed RGB or ARGB), "2vuy" (UYVY 4:2:2), "yuv2" (component
// Y'CbCr 4:2:2) and "v210" (10-bit 4:2:2).
var rawVideoCodec = cpuCodec{
	open:      newUncompressedDecoder,
	maxWidth:  qtMaxWidth,
	maxHeight: qtMaxHeight,
	maxPixels: qtMaxPixels,
}

type uncompressedKind uint8

const (
	rawRGB uncompressedKind = iota
	raw2vuy
	rawYuv2
	rawV210
)

type uncompressedDecoder struct {
	kind                 uncompressedKind
	width, height, depth int
	rowBytes, expected   int
	matrix               yuvMatrix
}

// The 8-bit Y'CbCr matrices, limited video range and wide full range,
// keyed by a colr matrix_coefficients code.
var (
	bt709Limited  = yuvMatrix{ky: 76309, yoff: 16, rv: 117489, gu: 13975, gv: 34925, bu: 138438}
	bt709Full     = yuvMatrix{ky: 65536, yoff: 0, rv: 103206, gu: 12276, gv: 30679, bu: 121609}
	bt2020Limited = yuvMatrix{ky: 76309, yoff: 16, rv: 110014, gu: 12277, gv: 42626, bu: 140363}
	bt2020Full    = yuvMatrix{ky: 65536, yoff: 0, rv: 96639, gu: 10784, gv: 37444, bu: 123299}
)

func uncompressedMatrix8(code uint16, full bool) yuvMatrix {
	switch code {
	case 1:
		if full {
			return bt709Full
		}
		return bt709Limited
	case 9, 10:
		if full {
			return bt2020Full
		}
		return bt2020Limited
	default:
		if full {
			return bt601Full
		}
		return bt601Limited
	}
}

var (
	bt601Full10  = yuvMatrix{ky: 16336, yoff: 0, rv: 22970, gu: 5639, gv: 11701, bu: 29033}
	bt709Full10  = yuvMatrix{ky: 16336, yoff: 0, rv: 25802, gu: 3069, gv: 7670, bu: 30402}
	bt2020Full10 = yuvMatrix{ky: 16336, yoff: 0, rv: 24160, gu: 2696, gv: 9361, bu: 30825}
)

func uncompressedMatrix10(code uint16, full bool) yuvMatrix {
	switch code {
	case 1:
		if full {
			return bt709Full10
		}
		return bt709Limited10
	case 9, 10:
		if full {
			return bt2020Full10
		}
		return bt2020Limited10
	default:
		if full {
			return bt601Full10
		}
		return bt601Limited10
	}
}

// trackColr reports whether a track's container named any colour
// signalling.
func trackColr(t demux.Track) bool {
	return t.ColorPrimaries != 0 || t.TransferCharacteristics != 0 || t.MatrixCoefficients != 0 || t.FullRange
}

func newUncompressedDecoder(t demux.Track) (packetDecoder, error) {
	if t.Width < 1 || t.Height < 1 {
		return nil, fmt.Errorf("media: %s frame size %dx%d is not positive", t.CodecName, t.Width, t.Height)
	}
	d := &uncompressedDecoder{width: t.Width, height: t.Height, depth: t.Depth}
	switch t.CodecName {
	case "raw ":
		switch t.Depth {
		case 16, 24, 32:
		default:
			return nil, fmt.Errorf("media: %s depth %d is not supported: %w", t.CodecName, t.Depth, errors.ErrUnsupported)
		}
		d.kind = rawRGB
		d.rowBytes = t.Width * (t.Depth / 8)
		if d.rowBytes%2 != 0 {
			d.rowBytes++
		}
	case "2vuy":
		if t.Width%2 != 0 {
			return nil, fmt.Errorf("media: %s width %d is not even: %w", t.CodecName, t.Width, errors.ErrUnsupported)
		}
		d.kind, d.rowBytes = raw2vuy, t.Width*2
		d.matrix = uncompressedMatrix8(t.MatrixCoefficients, trackColr(t) && t.FullRange)
	case "yuv2":
		if t.Width%2 != 0 {
			return nil, fmt.Errorf("media: %s width %d is not even: %w", t.CodecName, t.Width, errors.ErrUnsupported)
		}
		d.kind, d.rowBytes = rawYuv2, t.Width*2
		d.matrix = uncompressedMatrix8(t.MatrixCoefficients, !trackColr(t) || t.FullRange)
	case "v210":
		if t.Width%2 != 0 {
			return nil, fmt.Errorf("media: %s width %d is not even: %w", t.CodecName, t.Width, errors.ErrUnsupported)
		}
		d.kind = rawV210
		d.rowBytes = ((t.Width + 47) / 48) * 128
		d.matrix = uncompressedMatrix10(t.MatrixCoefficients, t.FullRange)
	default:
		return nil, fmt.Errorf("media: uncompressed video format %q is not supported: %w", t.CodecName, errors.ErrUnsupported)
	}
	d.expected = d.rowBytes * t.Height
	return d, nil
}

func (d *uncompressedDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	if err := checkFrameBuffer(dst, d.width, d.height); err != nil {
		return err
	}
	if len(frame.data) < d.expected {
		return fmt.Errorf("%w: %s frame of %d bytes, want %d", ErrInvalidFrame, d.kind, len(frame.data), d.expected)
	}
	for y := range d.height {
		row := dst.Pix[dst.PixOffset(dst.Rect.Min.X, dst.Rect.Min.Y+y):]
		src := frame.data[y*d.rowBytes:]
		switch d.kind {
		case rawRGB:
			d.decodeRGB(row, src)
		case raw2vuy:
			d.decode2vuy(row, src)
		case rawYuv2:
			d.decodeYuv2(row, src)
		case rawV210:
			d.decodeV210(row, src)
		}
	}
	return nil
}

func (d *uncompressedDecoder) decodeRGB(row, src []byte) {
	for x := range d.width {
		switch d.depth {
		case 16:
			v := binary.BigEndian.Uint16(src[2*x:])
			setRGB(row, x, expand5(uint32(v>>10)), expand5(uint32(v>>5)), expand5(uint32(v)), 255)
		case 24:
			o := 3 * x
			setRGB(row, x, src[o], src[o+1], src[o+2], 255)
		case 32:
			o := 4 * x
			a := src[o]
			setRGB(row, x, premultiply8(src[o+1], a), premultiply8(src[o+2], a), premultiply8(src[o+3], a), a)
		}
	}
}

func (d *uncompressedDecoder) decode2vuy(row, src []byte) {
	for x := 0; x < d.width; x += 2 {
		o := 2 * x
		cb, cr := int32(src[o])-128, int32(src[o+2])-128
		r, g, b := yuvPixel(int32(src[o+1]), cb, cr, d.matrix)
		setRGB(row, x, r, g, b, 255)
		r, g, b = yuvPixel(int32(src[o+3]), cb, cr, d.matrix)
		setRGB(row, x+1, r, g, b, 255)
	}
}

func (d *uncompressedDecoder) decodeYuv2(row, src []byte) {
	for x := 0; x < d.width; x += 2 {
		o := 2 * x
		cb, cr := signedByte(src[o+1]), signedByte(src[o+3])
		r, g, b := yuvPixel(int32(src[o]), cb, cr, d.matrix)
		setRGB(row, x, r, g, b, 255)
		r, g, b = yuvPixel(int32(src[o+2]), cb, cr, d.matrix)
		setRGB(row, x+1, r, g, b, 255)
	}
}

func (d *uncompressedDecoder) decodeV210(row, src []byte) {
	pos := 0
	for x := 0; x < d.width; x += 6 {
		w0 := binary.LittleEndian.Uint32(src[pos:])
		w1 := binary.LittleEndian.Uint32(src[pos+4:])
		w2 := binary.LittleEndian.Uint32(src[pos+8:])
		w3 := binary.LittleEndian.Uint32(src[pos+12:])
		pos += 16
		y := [6]int32{
			int32((w0 >> 10) & 0x3ff),
			int32(w1 & 0x3ff),
			int32((w1 >> 20) & 0x3ff),
			int32((w2 >> 10) & 0x3ff),
			int32(w3 & 0x3ff),
			int32((w3 >> 20) & 0x3ff),
		}
		cb := [3]int32{
			int32(w0&0x3ff) - 512,
			int32((w1>>10)&0x3ff) - 512,
			int32((w2>>20)&0x3ff) - 512,
		}
		cr := [3]int32{
			int32((w0>>20)&0x3ff) - 512,
			int32(w2&0x3ff) - 512,
			int32((w3>>10)&0x3ff) - 512,
		}
		for k := range 6 {
			if x+k >= d.width {
				break
			}
			r, g, b := yuvPixel(y[k], cb[k/2], cr[k/2], d.matrix)
			setRGB(row, x+k, r, g, b, 255)
		}
	}
}

func (k uncompressedKind) String() string {
	switch k {
	case rawRGB:
		return "RGB"
	case raw2vuy:
		return "2vuy"
	case rawYuv2:
		return "yuv2"
	case rawV210:
		return "v210"
	}
	return "uncompressed"
}
