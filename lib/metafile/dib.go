package metafile

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
)

// maxBitmapPixels bounds a bitmap a metafile draws.
const maxBitmapPixels = 1 << 24

// The bitmap compressions decoded (BI_*).
const (
	biRGB       = 0
	biRLE8      = 1
	biRLE4      = 2
	biBitfields = 3
)

// bitmap draws a device independent bitmap (its BITMAPINFO and bits)
// into the logical rectangle at x, y, w by h, as a PNG image.
func (p *player) bitmap(x, y, w, h float64, dib []byte) {
	img, ok := decodeDIB(dib)
	if !ok {
		return
	}
	href, ok := pngHref(img)
	if !ok {
		return
	}
	m := p.transform()
	a, z := m.apply(point{x, y}), m.apply(point{x + w, y + h})
	p.emit(`<image x="` + num(math.Min(a.x, z.x)) + `" y="` + num(math.Min(a.y, z.y)) + `" width="` + num(math.Abs(z.x-a.x)) +
		`" height="` + num(math.Abs(z.y-a.y)) + `" preserveAspectRatio="none" href="` + href + `"/>`)
}

// pngHref is an image as a PNG data URI.
func pngHref(img image.Image) (string, bool) {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return "", false
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), true
}

// dibHeader is what a bitmap's header says of it.
type dibHeader struct {
	w, h, bits  int
	compression uint32
	topDown     bool
	masks       [3]uint32
}

// decodeDIB decodes a device independent bitmap of 1, 4, 8, 16, 24 or
// 32 bits a pixel, uncompressed, with bit field masks or run-length
// encoded (RLE8, RLE4), bottom up or top down; false for any other.
func decodeDIB(dib []byte) (image.Image, bool) {
	if len(dib) < 40 {
		return nil, false
	}
	head := int(le32(dib))
	hd := dibHeader{w: int(s32(dib[4:])), h: int(s32(dib[8:])), bits: int(le16(dib[14:])), compression: le32(dib[16:])}
	if head < 40 || head > len(dib) || hd.w <= 0 || hd.h == 0 {
		return nil, false
	}
	if hd.h < 0 {
		hd.topDown, hd.h = true, -hd.h
	}
	if hd.w > maxBitmapPixels/hd.h {
		return nil, false
	}
	at := head
	switch {
	case hd.compression == biBitfields && head == 40:
		if at+12 > len(dib) {
			return nil, false
		}
		hd.masks = [3]uint32{le32(dib[at:]), le32(dib[at+4:]), le32(dib[at+8:])}
		at += 12
	case hd.compression == biBitfields:
		hd.masks = [3]uint32{le32(dib[40:]), le32(dib[44:]), le32(dib[48:])}
	case hd.bits == 16:
		hd.masks = [3]uint32{0x7C00, 0x03E0, 0x001F}
	case hd.bits == 32:
		hd.masks = [3]uint32{0xFF0000, 0x00FF00, 0x0000FF}
	}
	colors := int(le32(dib[32:]))
	if colors > (len(dib)-head)/4 {
		return nil, false
	}
	if colors == 0 && hd.bits <= 8 {
		colors = 1 << hd.bits
	}
	var palette []color.NRGBA
	if hd.bits <= 8 {
		palette = make([]color.NRGBA, 0, min(colors, 1<<hd.bits))
	}
	for i := 0; i < colors && at+4 <= len(dib); i++ {
		if hd.bits <= 8 && len(palette) < cap(palette) {
			palette = append(palette, color.NRGBA{dib[at+2], dib[at+1], dib[at], 255})
		}
		at += 4
	}
	img := image.NewNRGBA(image.Rect(0, 0, hd.w, hd.h))
	row := func(r int) int {
		if hd.topDown {
			return r
		}
		return hd.h - 1 - r
	}
	switch hd.compression {
	case biRLE8, biRLE4:
		if hd.bits != 8 && hd.bits != 4 {
			return nil, false
		}
		return img, decodeRLE(img, dib[min(at, len(dib)):], palette, hd, row)
	case biRGB, biBitfields:
	default:
		return nil, false
	}
	stride := (hd.w*hd.bits + 31) / 32 * 4
	if stride <= 0 || at+stride*hd.h > len(dib) {
		return nil, false
	}
	for r := range hd.h {
		src := dib[at+stride*r:]
		y := row(r)
		for x := range hd.w {
			var c color.NRGBA
			switch hd.bits {
			case 1, 4, 8:
				bit := x * hd.bits
				i := int(src[bit/8]>>(8-hd.bits-bit%8)) & (1<<hd.bits - 1)
				if i < len(palette) {
					c = palette[i]
				}
			case 16:
				c = masked(uint32(le16(src[2*x:])), hd.masks)
			case 24:
				c = color.NRGBA{src[3*x+2], src[3*x+1], src[3*x], 255}
			case 32:
				c = masked(le32(src[4*x:]), hd.masks)
			default:
				return nil, false
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img, true
}

// masked is a pixel's colour by its bit field masks, each channel scaled
// to eight bits.
func masked(v uint32, masks [3]uint32) color.NRGBA {
	channel := func(mask uint32) uint8 {
		if mask == 0 {
			return 0
		}
		shift := bits.TrailingZeros32(mask)
		width := bits.OnesCount32(mask)
		c := (v & mask) >> shift
		top := uint32(1)<<width - 1
		return intconv.Must[uint8](min(c*255/top, 255))
	}
	return color.NRGBA{channel(masks[0]), channel(masks[1]), channel(masks[2]), 255}
}

// decodeRLE decodes run-length encoded bits (RLE8 or RLE4) into img:
// runs of one index, absolute runs, ends of line, the end of the bitmap
// and deltas; false for a run that leaves the bitmap.
func decodeRLE(img *image.NRGBA, src []byte, palette []color.NRGBA, hd dibHeader, row func(int) int) bool {
	x, r := 0, 0
	put := func(i int) {
		if x < hd.w && r < hd.h && i < len(palette) {
			img.SetNRGBA(x, row(r), palette[i])
		}
		x++
	}
	nibbles := hd.bits == 4
	for at := 0; at+1 < len(src) && r < hd.h; {
		n, v := int(src[at]), src[at+1]
		at += 2
		if n > 0 {
			for k := range n {
				i := int(v)
				if nibbles {
					i = int(v>>4) & 15
					if k%2 == 1 {
						i = int(v) & 15
					}
				}
				put(i)
			}
			continue
		}
		switch v {
		case 0:
			x, r = 0, r+1
		case 1:
			return true
		case 2:
			if at+2 > len(src) {
				return false
			}
			x, r = x+int(src[at]), r+int(src[at+1])
			at += 2
		default:
			count := int(v)
			size := count
			if nibbles {
				size = (count + 1) / 2
			}
			if at+size > len(src) {
				return false
			}
			for k := range count {
				i := int(src[at+k])
				if nibbles {
					i = int(src[at+k/2]>>4) & 15
					if k%2 == 1 {
						i = int(src[at+k/2]) & 15
					}
				}
				put(i)
			}
			at += (size + 1) &^ 1
		}
	}
	return true
}
