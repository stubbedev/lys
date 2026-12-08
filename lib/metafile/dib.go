package metafile

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
)

// maxBitmapPixels bounds a bitmap a metafile draws.
const maxBitmapPixels = 1 << 24

// bitmap draws a device independent bitmap (its BITMAPINFO and bits)
// into the logical rectangle at x, y, w by h, as a PNG image.
func (p *player) bitmap(x, y, w, h float64, dib []byte) {
	img, ok := decodeDIB(dib)
	if !ok {
		return
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return
	}
	m := p.transform()
	a, z := m.apply(point{x, y}), m.apply(point{x + w, y + h})
	p.out.WriteString(`<image x="` + num(math.Min(a.x, z.x)) + `" y="` + num(math.Min(a.y, z.y)) + `" width="` + num(math.Abs(z.x-a.x)) +
		`" height="` + num(math.Abs(z.y-a.y)) + `" preserveAspectRatio="none" href="data:image/png;base64,` +
		base64.StdEncoding.EncodeToString(b.Bytes()) + `"/>`)
}

// decodeDIB decodes an uncompressed device independent bitmap of 1, 4,
// 8, 24 or 32 bits a pixel, bottom up or top down; false for any other.
func decodeDIB(dib []byte) (image.Image, bool) {
	if len(dib) < 40 {
		return nil, false
	}
	head := int(le32(dib))
	w, h := int(s32(dib[4:])), int(s32(dib[8:]))
	bits, compression := int(le16(dib[14:])), le32(dib[16:])
	if head < 40 || head > len(dib) || w <= 0 || h == 0 || compression != 0 && compression != 3 {
		return nil, false
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	if w > maxBitmapPixels/h {
		return nil, false
	}
	colors := int(le32(dib[32:]))
	if colors > (len(dib)-head)/4 {
		return nil, false
	}
	if colors == 0 && bits <= 8 {
		colors = 1 << bits
	}
	at := head
	if compression == 3 && head == 40 {
		at += 12
	}
	var palette []color.NRGBA
	if bits <= 8 {
		palette = make([]color.NRGBA, 0, min(colors, 1<<bits))
	}
	for i := 0; i < colors && at+4 <= len(dib); i++ {
		if bits <= 8 && len(palette) < cap(palette) {
			palette = append(palette, color.NRGBA{dib[at+2], dib[at+1], dib[at], 255})
		}
		at += 4
	}
	stride := (w*bits + 31) / 32 * 4
	if at+stride*h > len(dib) {
		return nil, false
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for row := range h {
		src := dib[at+stride*row:]
		y := h - 1 - row
		if topDown {
			y = row
		}
		for x := range w {
			var c color.NRGBA
			switch bits {
			case 1, 4, 8:
				bit := x * bits
				i := int(src[bit/8]>>(8-bits-bit%8)) & (1<<bits - 1)
				if i < len(palette) {
					c = palette[i]
				}
			case 24:
				c = color.NRGBA{src[3*x+2], src[3*x+1], src[3*x], 255}
			case 32:
				c = color.NRGBA{src[4*x+2], src[4*x+1], src[4*x], 255}
			default:
				return nil, false
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img, true
}
