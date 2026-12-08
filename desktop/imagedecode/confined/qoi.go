package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
)

// isQOI reports the head of a QOI image.
func isQOI(head []byte) bool { return bytes.HasPrefix(head, []byte("qoif")) }

// decodeQOI decodes a QOI image.
//
// A QOI image ("Quite OK Image"): "qoif", its width and height, its
// channels and colour space, then its pixels as runs, indices into 64
// seen colours, small differences from the previous pixel, or literal
// RGB or RGBA, ending in seven zero bytes and a one.
func decodeQOI(data []byte, maxPixels int) (image.Image, error) {
	if len(data) < 14 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	w, h := binary.BigEndian.Uint32(data[4:]), binary.BigEndian.Uint32(data[8:])
	if w > 1<<30 || h > 1<<30 {
		return nil, fmt.Errorf("%w: %dx%d", ErrTooLarge, w, h)
	}
	if err := checkSize(int(w), int(h), maxPixels); err != nil {
		return nil, err
	}
	if data[12] != 3 && data[12] != 4 {
		return nil, fmt.Errorf("%w: %d channels", ErrDamaged, data[12])
	}
	img := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	var seen [64][4]byte
	px := [4]byte{0, 0, 0, 255}
	at, run := 14, 0
	for i := 0; i < len(img.Pix); i += 4 {
		if run > 0 {
			run--
		} else {
			if at >= len(data) {
				return nil, fmt.Errorf("%w: pixel %d past the data", ErrDamaged, i/4)
			}
			b := data[at]
			at++
			need := 0
			switch {
			case b == 0xfe:
				need = 3
			case b == 0xff:
				need = 4
			case b>>6 == 2:
				need = 1
			}
			if at+need > len(data) {
				return nil, fmt.Errorf("%w: pixel %d cut short", ErrDamaged, i/4)
			}
			switch {
			case b == 0xfe:
				copy(px[:3], data[at:at+3])
			case b == 0xff:
				copy(px[:], data[at:at+4])
			case b>>6 == 0:
				px = seen[b]
			case b>>6 == 1:
				px[0] += b>>4&3 - 2
				px[1] += b>>2&3 - 2
				px[2] += b&3 - 2
			case b>>6 == 2:
				dg := b&0x3f - 32
				d := data[at]
				px[0] += dg + d>>4 - 8
				px[1] += dg
				px[2] += dg + d&0xf - 8
			default:
				run = int(b & 0x3f)
			}
			at += need
			seen[(int(px[0])*3+int(px[1])*5+int(px[2])*7+int(px[3])*11)%64] = px
		}
		copy(img.Pix[i:], px[:])
	}
	return img, nil
}
