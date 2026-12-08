package confined

import (
	"encoding/binary"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/intconv"
)

// isSGI reports the head of an SGI image: its magic, and storage,
// channel size and dimensions it can have.
func isSGI(head []byte) bool {
	return len(head) >= 6 && binary.BigEndian.Uint16(head) == 474 && head[2] <= 1 && (head[3] == 1 || head[3] == 2) &&
		binary.BigEndian.Uint16(head[4:]) >= 1 && binary.BigEndian.Uint16(head[4:]) <= 3
}

// decodeSGI decodes an SGI image of one to four channels (grey, grey and
// alpha, RGB, RGBA) of normal colour.
//
// An SGI image (.sgi, .rgb, .bw): a 512-byte header (magic 474, verbatim
// or RLE storage, one or two bytes a channel, its size and channels),
// then each channel's rows, bottom row first, as they are or run-length
// encoded through a table of each row's offset.
func decodeSGI(data []byte, maxPixels int) (image.Image, error) {
	be := binary.BigEndian
	if len(data) < 512 {
		return nil, fmt.Errorf("%w: a header of %d bytes", ErrDamaged, len(data))
	}
	rle, bpc := data[2] == 1, int(data[3])
	dims := int(be.Uint16(data[4:]))
	w, h, z := int(be.Uint16(data[6:])), int(be.Uint16(data[8:])), int(be.Uint16(data[10:]))
	switch dims {
	case 1:
		h, z = 1, 1
	case 2:
		z = 1
	}
	if colormap := be.Uint32(data[104:]); colormap != 0 {
		return nil, fmt.Errorf("%w: colour map %d", ErrUnsupported, colormap)
	}
	if z < 1 || z > 4 {
		return nil, fmt.Errorf("%w: %d channels", ErrUnsupported, z)
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	row := make([]byte, w*bpc)
	for c := range z {
		for y := range h {
			if err := sgiRow(data, row, rle, bpc, c*h+y, z*h); err != nil {
				return nil, fmt.Errorf("channel %d row %d: %w", c, y, err)
			}
			line := img.Pix[(h-1-y)*img.Stride:]
			for x := range w {
				v := row[x*bpc]
				px := line[4*x : 4*x+4]
				switch {
				case z <= 2 && c == 0:
					px[0], px[1], px[2] = v, v, v
				case z == 2 || c == 3:
					px[3] = v
				default:
					px[c] = v
				}
				if c == 0 && (z == 1 || z == 3) {
					px[3] = 255
				}
			}
		}
	}
	return img, nil
}

// sgiRow reads row index (of rows, channel by channel) into row: its
// bytes at their place, or decoded from the run-length table's offset:
// each count's low seven bits that many values copied (its top bit set)
// or one value repeated, a count of 0 ending the row. Of two bytes a
// value, the high byte shows.
func sgiRow(data, row []byte, rle bool, bpc, index, rows int) error {
	if !rle {
		at := 512 + index*len(row)
		if at+len(row) > len(data) {
			return fmt.Errorf("%w: a row past the file", ErrDamaged)
		}
		copy(row, data[at:at+len(row)])
		return nil
	}
	table := 512 + 4*index
	if table+4 > len(data) || 512+8*rows > len(data) {
		return fmt.Errorf("%w: a row table past the file", ErrDamaged)
	}
	at := int(binary.BigEndian.Uint32(data[table:]))
	value := func() (int, error) {
		if at+bpc > len(data) {
			return 0, fmt.Errorf("%w: a run past the file", ErrDamaged)
		}
		v := int(data[at])
		if bpc == 2 {
			v = int(binary.BigEndian.Uint16(data[at:]))
		}
		at += bpc
		return v, nil
	}
	for x := 0; ; {
		count, err := value()
		if err != nil {
			return err
		}
		n := count & 0x7f
		if n == 0 {
			if x != len(row)/bpc {
				return fmt.Errorf("%w: a row of %d of %d values", ErrDamaged, x, len(row)/bpc)
			}
			return nil
		}
		if x+n > len(row)/bpc {
			return fmt.Errorf("%w: a run past its row", ErrDamaged)
		}
		v := 0
		if count&0x80 == 0 {
			if v, err = value(); err != nil {
				return err
			}
		}
		for range n {
			if count&0x80 != 0 {
				if v, err = value(); err != nil {
					return err
				}
			}
			row[x*bpc] = intconv.Must[byte](v >> (8 * (bpc - 1)) & 0xff)
			x++
		}
	}
}
