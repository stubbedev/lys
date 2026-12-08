package confined

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
)

// isICO reports the head of a Windows icon (type 1) or cursor (type 2).
func isICO(head []byte) bool {
	return len(head) >= 6 && head[0] == 0 && head[1] == 0 && head[2] < 3 && head[2] > 0 && head[3] == 0 &&
		binary.LittleEndian.Uint16(head[4:]) > 0
}

// decodeICO decodes a Windows icon or cursor's largest picture, the one
// of most pixels, then most bits a pixel: a PNG, or a device-independent
// bitmap with its transparency mask.
//
// An icon file holds one picture at several sizes; it shows as its
// largest.
func decodeICO(data []byte, maxPixels int) (image.Image, error) {
	n := int(binary.LittleEndian.Uint16(data[4:]))
	if 6+16*n > len(data) {
		return nil, fmt.Errorf("%w: a directory of %d icons past the file", ErrDamaged, n)
	}
	best, bestArea, bestBits := -1, 0, 0
	for i := range n {
		e := data[6+16*i:]
		w, h := int(e[0]), int(e[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		bits := int(binary.LittleEndian.Uint16(e[6:]))
		if a := w * h; a > bestArea || a == bestArea && bits > bestBits {
			best, bestArea, bestBits = i, a, bits
		}
	}
	e := data[6+16*best:]
	size, off := uint64(binary.LittleEndian.Uint32(e[8:])), uint64(binary.LittleEndian.Uint32(e[12:]))
	if off+size > uint64(len(data)) || size < 8 {
		return nil, fmt.Errorf("%w: an icon of %d bytes at %d past the file", ErrDamaged, size, off)
	}
	img := data[off : off+size]
	if bytes.HasPrefix(img, []byte("\x89PNG")) {
		return decodePNG(img, maxPixels)
	}
	return decodeDIB(img, maxPixels)
}

// decodePNG decodes a PNG within maxPixels, its size read first.
func decodePNG(b []byte, maxPixels int) (image.Image, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%w: its PNG: %w", ErrDamaged, err)
	}
	if err := checkSize(cfg.Width, cfg.Height, maxPixels); err != nil {
		return nil, err
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, fmt.Errorf("%w: its PNG: %w", ErrDamaged, err)
	}
	return img, nil
}

// decodeDIB decodes an icon's device-independent bitmap: a
// BITMAPINFOHEADER of twice the picture's height, its colours (1, 4 or 8
// bits a pixel through its palette, 24 or 32 bits as BGR(A)), bottom row
// first, then the 1-bit mask whose set bits are transparent, used where
// the colours carry no alpha.
func decodeDIB(b []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(b) < 40 {
		return nil, fmt.Errorf("%w: a bitmap header of %d bytes", ErrDamaged, len(b))
	}
	headSize := int(le.Uint32(b))
	w, h2 := int(int32(le.Uint32(b[4:]))), int(int32(le.Uint32(b[8:]))) //nolint:gosec // the header's signed sides
	bits, compression := int(le.Uint16(b[14:])), le.Uint32(b[16:])
	h := h2 / 2
	if headSize < 40 || headSize > len(b) || compression != 0 {
		return nil, fmt.Errorf("%w: a bitmap header of %d bytes, compression %d", ErrDamaged, headSize, compression)
	}
	if err := checkSize(w, h, maxPixels); err != nil {
		return nil, err
	}
	var palette []color.NRGBA
	at := headSize
	if bits <= 8 {
		if bits != 1 && bits != 4 && bits != 8 {
			return nil, fmt.Errorf("%w: %d bits a pixel", ErrDamaged, bits)
		}
		colours := int(le.Uint32(b[32:]))
		if colours == 0 || colours > 1<<bits {
			colours = 1 << bits
		}
		if at+4*colours > len(b) {
			return nil, fmt.Errorf("%w: a palette past the bitmap", ErrDamaged)
		}
		for i := range colours {
			p := b[at+4*i:]
			palette = append(palette, color.NRGBA{p[2], p[1], p[0], 255})
		}
		at += 4 * colours
	} else if bits != 24 && bits != 32 {
		return nil, fmt.Errorf("%w: %d bits a pixel", ErrDamaged, bits)
	}
	stride := (w*bits + 31) / 32 * 4
	maskStride := (w + 31) / 32 * 4
	if at+stride*h > len(b) {
		return nil, fmt.Errorf("%w: pixels past the bitmap", ErrDamaged)
	}
	pix := b[at : at+stride*h]
	var mask []byte
	if m := at + stride*h; m+maskStride*h <= len(b) {
		mask = b[m : m+maskStride*h]
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false
	for y := range h {
		row := pix[(h-1-y)*stride:]
		for x := range w {
			var c color.NRGBA
			switch bits {
			case 32:
				c = color.NRGBA{row[4*x+2], row[4*x+1], row[4*x], row[4*x+3]}
				anyAlpha = anyAlpha || c.A != 0
			case 24:
				c = color.NRGBA{row[3*x+2], row[3*x+1], row[3*x], 255}
			default:
				per := 8 / bits
				v := int(row[x/per]>>(8-bits*(x%per+1))) & (1<<bits - 1)
				if v >= len(palette) {
					return nil, fmt.Errorf("%w: colour %d of a %d colour palette", ErrDamaged, v, len(palette))
				}
				c = palette[v]
			}
			img.SetNRGBA(x, y, c)
		}
	}
	if bits == 32 && anyAlpha || mask == nil {
		return img, nil
	}
	for y := range h {
		row := mask[(h-1-y)*maskStride:]
		for x := range w {
			if row[x/8]>>(7-x%8)&1 == 1 {
				img.Pix[img.PixOffset(x, y)+3] = 0
			} else if bits == 32 {
				img.Pix[img.PixOffset(x, y)+3] = 255
			}
		}
	}
	return img, nil
}

// isICNS reports the head of an Apple icon file.
func isICNS(head []byte) bool { return bytes.HasPrefix(head, []byte("icns")) }

// icnsRGB are an Apple icon file's RLE-packed RGB pictures, by type: the
// side of each, and the mask type its transparency comes from.
var icnsRGB = map[string]struct {
	side int
	mask string
}{"is32": {16, "s8mk"}, "il32": {32, "l8mk"}, "ih32": {48, "h8mk"}, "it32": {128, "t8mk"}}

// decodeICNS decodes an Apple icon file's largest picture: a PNG
// element (ic07 to ic14, icp4 to icp6), or an RLE-packed RGB one with
// its 8-bit mask. JPEG 2000 elements are passed over.
func decodeICNS(data []byte, maxPixels int) (image.Image, error) {
	be := binary.BigEndian
	if len(data) < 8 {
		return nil, fmt.Errorf("%w: an icon file of %d bytes", ErrDamaged, len(data))
	}
	elems := map[string][]byte{}
	var pictures [][]byte
	end := min(uint64(be.Uint32(data[4:])), uint64(len(data)))
	for at := uint64(8); at+8 <= end && len(elems) < maxIFDEntries; {
		kind, size := string(data[at:at+4]), uint64(be.Uint32(data[at+4:]))
		if size < 8 || at+size > end {
			return nil, fmt.Errorf("%w: an element of %d bytes at %d past the file", ErrDamaged, size, at)
		}
		body := data[at+8 : at+size]
		elems[kind] = body
		if bytes.HasPrefix(body, []byte("\x89PNG")) || isJP2(body) {
			pictures = append(pictures, body)
		}
		at += size
	}
	var best image.Image
	area := 0
	for _, b := range pictures {
		w, h, err := icnsPictureSize(b)
		if err != nil || w*h <= area || checkSize(w, h, maxPixels) != nil {
			continue
		}
		decode := decodePNG
		if isJP2(b) {
			decode = decodeJP2
		}
		img, err := decode(b, maxPixels)
		if err != nil {
			continue
		}
		best, area = img, w*h
	}
	for kind, spec := range icnsRGB {
		body, ok := elems[kind]
		if !ok || spec.side*spec.side <= area {
			continue
		}
		img, err := icnsRLE(body, spec.side, elems[spec.mask])
		if err != nil {
			continue
		}
		best, area = img, spec.side*spec.side
	}
	if best == nil {
		return nil, fmt.Errorf("%w: no picture it decodes", ErrDamaged)
	}
	return best, nil
}

// icnsPictureSize is the size of an element holding a PNG or a JPEG
// 2000 picture.
func icnsPictureSize(b []byte) (int, int, error) {
	if !isJP2(b) {
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		return cfg.Width, cfg.Height, err
	}
	cs, _, err := jp2Boxes(b)
	if err != nil {
		return 0, 0, err
	}
	w, h, _, err := j2kSize(cs)
	return w, h, err
}

// icnsRLE decodes an RLE-packed RGB element of side x side pixels: its
// red, green and blue planes each packed (a header byte under 128 copies
// that many plus one bytes, one from 128 repeats the next byte that many
// less 125 times), it32 after four zero bytes; opaque, or as mask says.
func icnsRLE(body []byte, side int, mask []byte) (image.Image, error) {
	if side == 128 && len(body) >= 4 {
		body = body[4:]
	}
	n := side * side
	planes := make([]byte, 0, 3*n)
	for i := 0; i < len(body) && len(planes) < 3*n; {
		c := int(body[i])
		i++
		if c < 128 {
			if i+c+1 > len(body) || len(planes)+c+1 > 3*n {
				return nil, fmt.Errorf("%w: a literal run past its picture", ErrDamaged)
			}
			planes = append(planes, body[i:i+c+1]...)
			i += c + 1
			continue
		}
		if i >= len(body) || len(planes)+c-125 > 3*n {
			return nil, fmt.Errorf("%w: a repeat past its picture", ErrDamaged)
		}
		for range c - 125 {
			planes = append(planes, body[i])
		}
		i++
	}
	if len(planes) != 3*n {
		return nil, fmt.Errorf("%w: %d of %d bytes of planes", ErrDamaged, len(planes), 3*n)
	}
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for i := range n {
		a := uint8(255)
		if len(mask) == n {
			a = mask[i]
		}
		copy(img.Pix[4*i:], []byte{planes[i], planes[n+i], planes[2*n+i], a})
	}
	return img, nil
}
