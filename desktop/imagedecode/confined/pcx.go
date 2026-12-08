package confined

import (
	"encoding/binary"
	"fmt"
	"image"
)

// isPCX reports the head of a PCX image: its manufacturer byte, and a
// version, encoding and bits a pixel it can have.
func isPCX(head []byte) bool {
	return len(head) >= 4 && head[0] == 0x0a && head[1] <= 5 && head[1] != 1 && head[2] <= 1 &&
		(head[3] == 1 || head[3] == 2 || head[3] == 4 || head[3] == 8)
}

// decodePCX decodes a PCX image: one bit black and white, colours of a
// palette (one to four bits in one plane, one bit in two to four, eight
// bits indexing the trailing 256 colours), or 8-bit RGB or RGBA in
// three or four planes.
//
// A ZSoft PCX image: a 128-byte header (its window, bits a pixel,
// planes, bytes a plane's line, and a 16-colour palette), then its
// lines run-length encoded (a byte of the top two bits set repeats the
// next byte its low six bits times), each plane's bytes of a line in
// turn; an 8-bit image's 256-colour palette after 0x0c at its end.
func decodePCX(data []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(data) < 128 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	bits, planes, stride := int(data[3]), int(data[65]), int(le.Uint16(data[66:]))
	w := int(le.Uint16(data[8:])) - int(le.Uint16(data[4:])) + 1
	h := int(le.Uint16(data[10:])) - int(le.Uint16(data[6:])) + 1
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	if stride*8 < w*bits {
		return nil, fmt.Errorf("%w: lines of %d bytes for %d pixels of %d bits", ErrDamaged, stride, w, bits)
	}
	direct := bits == 8 && (planes == 3 || planes == 4)
	if !direct && (planes < 1 || bits*planes > 8 || (bits > 1 && planes > 1)) {
		return nil, fmt.Errorf("%w: %d planes of %d bits", ErrUnsupported, planes, bits)
	}
	palette := pcxPalette(data, bits, planes)
	if palette == nil {
		return nil, fmt.Errorf("%w: an 8-bit image of no palette at its end", ErrDamaged)
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	line := make([]byte, planes*stride)
	at := 128
	for y := range h {
		for i := 0; i < len(line); {
			if at >= len(data) {
				return nil, fmt.Errorf("%w: line %d cut short", ErrDamaged, y)
			}
			b := data[at]
			at++
			n := 1
			if data[2] == 1 && b >= 0xc0 {
				if at >= len(data) {
					return nil, fmt.Errorf("%w: line %d cut short", ErrDamaged, y)
				}
				n, b = int(b&0x3f), data[at]
				at++
			}
			for ; n > 0 && i < len(line); n-- {
				line[i] = b
				i++
			}
		}
		px := img.Pix[y*img.Stride:]
		for x := range w {
			if direct {
				for c := range planes {
					px[4*x+c] = line[c*stride+x]
				}
				if planes == 3 {
					px[4*x+3] = 255
				}
				continue
			}
			index := 0
			for p := range planes {
				shift := 8 - bits - (x*bits)%8
				v := int(line[p*stride+x*bits/8]>>shift) & (1<<bits - 1)
				index |= v << p
			}
			c := palette[index]
			copy(px[4*x:], []byte{c[0], c[1], c[2], 255})
		}
	}
	return img, nil
}

// pcxPalette is an image's palette: black and white for one bit, the
// header's 16 colours for up to four bits, else the 256 colours after
// the 0x0c marker 769 bytes from its end (nil where it has none).
func pcxPalette(data []byte, bits, planes int) [][3]byte {
	switch {
	case bits == 8 && planes > 1:
		return [][3]byte{}
	case bits == 1 && planes == 1:
		return [][3]byte{{0, 0, 0}, {255, 255, 255}}
	case bits*planes <= 4:
		out := make([][3]byte, 16)
		for i := range out {
			copy(out[i][:], data[16+3*i:])
		}
		return out
	}
	at := len(data) - 769
	if at < 128 || data[at] != 0x0c {
		return nil
	}
	out := make([][3]byte, 256)
	for i := range out {
		copy(out[i][:], data[at+1+3*i:])
	}
	return out
}
