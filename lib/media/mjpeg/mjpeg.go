// Package mjpeg decodes Motion JPEG frames in pure Go through
// image/jpeg, as AVI, MOV and Matroska files carry them: a frame of one
// picture, or of two fields one after the other (MJPEG-A, interlaced
// AVI), woven back into a frame with the first field on top. The
// standard Huffman tables are supplied to a picture that leaves them out,
// as many cameras' do.
//
// Each picture's size is read from its header and checked against the
// frame's before it decodes, so a damaged frame fails with
// ErrInvalidFrame instead of allocating for a picture it does not hold.
//
//	var d mjpeg.Decoder
//	err := d.Decode(rgba, packet.Data)
package mjpeg

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"slices"
	"sync"
)

// ErrInvalidFrame is a frame that is no picture or pair of fields of its
// size; Decode's errors wrap it with what was wrong.
var ErrInvalidFrame = errors.New("invalid Motion JPEG frame")

// The bounds of a frame a player should decode: as wide and tall as a
// JPEG picture is, and no more pixels than 8K UHD.
const (
	MaxWidth  = 65535
	MaxHeight = 65535
	MaxPixels = 8192 * 4320
)

// The JPEG markers the decoder looks for.
const (
	marker    = 0xff
	markerSOI = 0xd8
	markerEOI = 0xd9
	markerSOS = 0xda
	markerDHT = 0xc4
	markerRST = 0xd0
	stuffing  = 0x00
)

// standard holds a DHT segment of the four Huffman tables of the JPEG
// standard (Annex K), the ones image/jpeg encodes with: taken from an
// encoded picture rather than restated, on first use.
var standard struct {
	once sync.Once
	dht  []byte
	err  error
}

func standardDHT() ([]byte, error) {
	standard.once.Do(func() {
		var buf bytes.Buffer
		if standard.err = jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); standard.err != nil {
			return
		}
		seg, ok := dhtSegment(buf.Bytes())
		if !ok {
			standard.err = errors.New("mjpeg: image/jpeg wrote no DHT segment")
			return
		}
		standard.dht = seg
	})
	return standard.dht, standard.err
}

// dhtSegment is the first DHT segment before the scan of a picture,
// marker and length included.
func dhtSegment(b []byte) ([]byte, bool) {
	for i := 2; i+4 <= len(b) && b[i] == marker; {
		m := b[i+1]
		if m == markerSOS {
			return nil, false
		}
		end := i + 2 + int(binary.BigEndian.Uint16(b[i+2:]))
		if end > len(b) {
			return nil, false
		}
		if m == markerDHT {
			return b[i:end], true
		}
		i = end
	}
	return nil, false
}

// WithHuffmanTables is picture, a JPEG of its own, decodable on its own:
// with the standard Huffman tables where it leaves them out, and as it
// is where it has its own.
func WithHuffmanTables(picture []byte) ([]byte, error) {
	if len(picture) < 4 || picture[0] != marker || picture[1] != markerSOI {
		return nil, fmt.Errorf("a picture that does not start with a JPEG SOI marker: %w", ErrInvalidFrame)
	}
	if _, ok := dhtSegment(picture); ok {
		return picture, nil
	}
	dht, err := standardDHT()
	if err != nil {
		return nil, err
	}
	return slices.Concat(picture[:2], dht, picture[2:]), nil
}

// pictures splits a frame into the JPEG pictures it holds, the padding
// of zeros and fill bytes around them left out.
func pictures(frame []byte) ([][]byte, error) {
	var out [][]byte
	for b := frame; ; {
		at := bytes.Index(b, []byte{marker, markerSOI})
		pad := b
		if at >= 0 {
			pad = b[:at]
		}
		if len(bytes.Trim(pad, "\x00\xff")) > 0 {
			return nil, fmt.Errorf("%d bytes of no picture: %w", len(pad), ErrInvalidFrame)
		}
		if at < 0 {
			return out, nil
		}
		if len(out) == 2 {
			return nil, fmt.Errorf("more than two pictures in a frame: %w", ErrInvalidFrame)
		}
		pic, err := picture(b[at:])
		if err != nil {
			return nil, err
		}
		out = append(out, pic)
		b = b[at+len(pic):]
	}
}

// picture is the JPEG picture at the start of b, from its SOI to its
// EOI: its segments read by their lengths, each scan's entropy-coded
// data up to the first marker that is no stuffing, restart or fill.
func picture(b []byte) ([]byte, error) {
	for i := 2; ; {
		if i+2 > len(b) || b[i] != marker {
			return nil, fmt.Errorf("a JPEG picture cut short at byte %d of %d: %w", i, len(b), ErrInvalidFrame)
		}
		m := b[i+1]
		switch m {
		case marker:
			i++
			continue
		case markerEOI:
			return b[:i+2], nil
		}
		if i+4 > len(b) {
			return nil, fmt.Errorf("a JPEG segment cut short at byte %d of %d: %w", i, len(b), ErrInvalidFrame)
		}
		n := int(binary.BigEndian.Uint16(b[i+2:]))
		if n < 2 || i+2+n > len(b) {
			return nil, fmt.Errorf("a JPEG segment of marker %#x and %d bytes past the frame: %w", m, n, ErrInvalidFrame)
		}
		i += 2 + n
		if m != markerSOS {
			continue
		}
		for ; i+1 < len(b) && !segmentAt(b, i); i++ {
		}
	}
}

// segmentAt reports whether a marker that ends entropy-coded data lies
// at i of b: no stuffing, restart or fill byte.
func segmentAt(b []byte, i int) bool {
	if b[i] != marker {
		return false
	}
	m := b[i+1]
	return m != stuffing && m != marker && (m < markerRST || m >= markerRST+8)
}

// Decoder decodes frames, keeping the raster a field decodes into for
// the next. A Decoder belongs to one goroutine.
type Decoder struct {
	field *image.RGBA
}

// Decode decodes frame into dst, of the frame's size: one picture of
// that size, or two fields of half its height each, the first on top.
func (d *Decoder) Decode(dst *image.RGBA, frame []byte) error {
	if err := d.decode(dst, frame); err != nil {
		return fmt.Errorf("mjpeg: frame of %d bytes: %w", len(frame), err)
	}
	return nil
}

func (d *Decoder) decode(dst *image.RGBA, frame []byte) error {
	pics, err := pictures(frame)
	if err != nil {
		return err
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	switch len(pics) {
	case 0:
		return fmt.Errorf("no picture: %w", ErrInvalidFrame)
	case 1:
		return decodeInto(dst, pics[0], w, h)
	}
	for f, pic := range pics {
		rows := (h + 1 - f) / 2
		if d.field == nil || d.field.Rect.Dx() != w || d.field.Rect.Dy() != rows {
			d.field = image.NewRGBA(image.Rect(0, 0, w, rows))
		}
		if err := decodeInto(d.field, pic, w, rows); err != nil {
			return fmt.Errorf("field %d: %w", f, err)
		}
		for y := range rows {
			copy(dst.Pix[(2*y+f)*dst.Stride:(2*y+f)*dst.Stride+4*w], d.field.Pix[y*d.field.Stride:])
		}
	}
	return nil
}

// decodeInto decodes pic, which must be w x h, into dst.
func decodeInto(dst *image.RGBA, pic []byte, w, h int) error {
	pic, err := WithHuffmanTables(pic)
	if err != nil {
		return err
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(pic))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidFrame, err)
	}
	if cfg.Width != w || cfg.Height != h {
		return fmt.Errorf("a %dx%d picture where one of %dx%d belongs: %w", cfg.Width, cfg.Height, w, h, ErrInvalidFrame)
	}
	img, err := jpeg.Decode(bytes.NewReader(pic))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidFrame, err)
	}
	draw.Draw(dst, dst.Rect, img, img.Bounds().Min, draw.Src)
	return nil
}
