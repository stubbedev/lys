package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/media/demux"
)

// rleVideoCodec decodes Apple QuickTime Animation ("rle ") frames of
// 16, 24 or 32 bits per pixel; paletted depths need the sample entry's
// colour table and are not decoded.
var rleVideoCodec = cpuCodec{
	open:      newRLEDecoder,
	maxWidth:  qtMaxWidth,
	maxHeight: qtMaxHeight,
	maxPixels: qtMaxPixels,
}

type rleVideoDecoder struct {
	width, height, depth int
	canvas               []byte
	have                 bool
}

func newRLEDecoder(t demux.Track) (packetDecoder, error) {
	switch t.Depth {
	case 16, 24, 32:
	default:
		return nil, fmt.Errorf("media: %s depth %d is not supported: %w", t.CodecName, t.Depth, errors.ErrUnsupported)
	}
	if t.Width < 1 || t.Height < 1 {
		return nil, fmt.Errorf("media: QuickTime Animation frame size %dx%d is not positive", t.Width, t.Height)
	}
	return &rleVideoDecoder{
		width:  t.Width,
		height: t.Height,
		depth:  t.Depth,
		canvas: make([]byte, 4*t.Width*t.Height),
	}, nil
}

// decode updates the persistent frame and copies it to dst: a chunk
// shorter than eight bytes is a NOP that repeats the previous picture,
// and a chunk with the start-line header updates only its lines.
func (d *rleVideoDecoder) decode(dst *image.RGBA, frame codedFrame) error {
	if err := checkFrameBuffer(dst, d.width, d.height); err != nil {
		return err
	}
	if err := d.apply(frame.data); err != nil {
		return err
	}
	for y := range d.height {
		off := dst.PixOffset(dst.Rect.Min.X, dst.Rect.Min.Y+y)
		copy(dst.Pix[off:off+4*d.width], d.canvas[y*4*d.width:(y+1)*4*d.width])
	}
	return nil
}

func (d *rleVideoDecoder) apply(packet []byte) error {
	if len(packet) < 8 {
		return d.repeat()
	}
	size := int(binary.BigEndian.Uint32(packet) & 0x3fffffff)
	if size < 8 {
		return d.repeat()
	}
	if size > len(packet) {
		return fmt.Errorf("%w: Animation chunk of %d bytes in a %d-byte frame", ErrInvalidFrame, size, len(packet))
	}
	b := packet[:size]
	header := binary.BigEndian.Uint16(b[4:])
	pos, start, lines := 6, 0, d.height
	if header&0x0008 != 0 {
		if len(b) < 14 {
			return fmt.Errorf("%w: Animation header of %d bytes", ErrInvalidFrame, len(b))
		}
		start = int(binary.BigEndian.Uint16(b[6:]))
		lines = int(binary.BigEndian.Uint16(b[10:]))
		if start > d.height || lines > d.height-start {
			return fmt.Errorf("%w: Animation lines %d..%d of %d", ErrInvalidFrame, start, start+lines, d.height)
		}
		pos = 14
	}
	r := rleReader{b: b, pos: pos}
	for line := start; line < start+lines; line++ {
		skip, ok := r.byte()
		if !ok {
			return fmt.Errorf("%w: Animation line %d cut short", ErrInvalidFrame, line)
		}
		if skip == 0 {
			break
		}
		x := int(skip) - 1
		if x > d.width {
			return fmt.Errorf("%w: Animation line %d skips %d of %d pixels", ErrInvalidFrame, line, x, d.width)
		}
		for {
			raw, ok := r.byte()
			if !ok {
				return fmt.Errorf("%w: Animation line %d cut short", ErrInvalidFrame, line)
			}
			code := int(signedByte(raw))
			switch {
			case code == -1:
				// End of the line.
			case code == 0:
				more, ok := r.byte()
				if !ok {
					return fmt.Errorf("%w: Animation line %d cut short", ErrInvalidFrame, line)
				}
				if more == 0 {
					d.have = true
					return nil
				}
				x += int(more) - 1
				if x < 0 || x > d.width {
					return fmt.Errorf("%w: Animation line %d skips past its %d pixels", ErrInvalidFrame, line, d.width)
				}
				continue
			case code > 0:
				if x+code > d.width {
					return fmt.Errorf("%w: Animation line %d writes past its %d pixels", ErrInvalidFrame, line, d.width)
				}
				for range code {
					if err := d.readPixel(&r, line, x); err != nil {
						return err
					}
					x++
				}
				continue
			default:
				run := -code
				if x+run > d.width {
					return fmt.Errorf("%w: Animation line %d repeats past its %d pixels", ErrInvalidFrame, line, d.width)
				}
				var px [4]byte
				if err := d.readPixelBytes(&r, &px); err != nil {
					return err
				}
				for range run {
					d.setPixel(line, x, px)
					x++
				}
				continue
			}
			break
		}
	}
	d.have = true
	return nil
}

func (d *rleVideoDecoder) repeat() error {
	if !d.have {
		return fmt.Errorf("%w: Animation NOP frame before any frame", ErrInvalidFrame)
	}
	return nil
}

type rleReader struct {
	b   []byte
	pos int
}

func (r *rleReader) byte() (byte, bool) {
	if r.pos >= len(r.b) {
		return 0, false
	}
	v := r.b[r.pos]
	r.pos++
	return v, true
}

func (r *rleReader) bytes(n int) ([]byte, bool) {
	if n < 0 || r.pos+n > len(r.b) {
		return nil, false
	}
	v := r.b[r.pos : r.pos+n]
	r.pos += n
	return v, true
}

func (d *rleVideoDecoder) readPixel(r *rleReader, line, x int) error {
	var px [4]byte
	if err := d.readPixelBytes(r, &px); err != nil {
		return err
	}
	d.setPixel(line, x, px)
	return nil
}

func (d *rleVideoDecoder) readPixelBytes(r *rleReader, px *[4]byte) error {
	switch d.depth {
	case 16:
		b, ok := r.bytes(2)
		if !ok {
			return fmt.Errorf("%w: Animation pixel cut short", ErrInvalidFrame)
		}
		v := binary.BigEndian.Uint16(b)
		px[0], px[1], px[2], px[3] = expand5(uint32(v>>10)), expand5(uint32(v>>5)), expand5(uint32(v)), 255
	case 24:
		b, ok := r.bytes(3)
		if !ok {
			return fmt.Errorf("%w: Animation pixel cut short", ErrInvalidFrame)
		}
		px[0], px[1], px[2], px[3] = b[0], b[1], b[2], 255
	case 32:
		b, ok := r.bytes(4)
		if !ok {
			return fmt.Errorf("%w: Animation pixel cut short", ErrInvalidFrame)
		}
		a := b[0]
		px[0], px[1], px[2], px[3] = premultiply8(b[1], a), premultiply8(b[2], a), premultiply8(b[3], a), a
	}
	return nil
}

func (d *rleVideoDecoder) setPixel(line, x int, px [4]byte) {
	off := (line*d.width + x) * 4
	copy(d.canvas[off:off+4], px[:])
}
