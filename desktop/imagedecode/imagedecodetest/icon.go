package imagedecodetest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"

	"github.com/stubbedev/lys/lib/intconv"
)

// PNG is img as a PNG.
func PNG(img image.Image) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// ICO is a Windows icon (cursor where cursor) of pictures, each a PNG or
// a bitmap (DIB), at its picture's size in its directory entry.
func ICO(cursor bool, pictures ...[]byte) []byte {
	le := binary.LittleEndian
	kind := uint16(1)
	if cursor {
		kind = 2
	}
	head := le.AppendUint16(le.AppendUint16(le.AppendUint16(nil, 0), kind), intconv.Must[uint16](len(pictures)))
	at := len(head) + 16*len(pictures)
	var dir, body []byte
	for _, p := range pictures {
		w, h, bits := pictureSize(p)
		e := []byte{intconv.Must[byte](w % 256), intconv.Must[byte](h % 256), 0, 0}
		e = le.AppendUint16(e, 1)
		e = le.AppendUint16(e, intconv.Must[uint16](bits))
		e = le.AppendUint32(e, intconv.Must[uint32](len(p)))
		e = le.AppendUint32(e, intconv.Must[uint32](at+len(body)))
		dir = append(dir, e...)
		body = append(body, p...)
	}
	return append(append(head, dir...), body...)
}

// pictureSize is a PNG's or a DIB's size and bits a pixel.
func pictureSize(p []byte) (int, int, int) {
	if bytes.HasPrefix(p, []byte("\x89PNG")) {
		cfg, err := png.DecodeConfig(bytes.NewReader(p))
		if err != nil {
			panic(err)
		}
		return cfg.Width, cfg.Height, 32
	}
	le := binary.LittleEndian
	return int(le.Uint32(p[4:])), int(le.Uint32(p[8:])) / 2, int(le.Uint16(p[14:]))
}

// DIB is img as an icon's device-independent bitmap of bits a pixel (32,
// 24, 8 or 1; 8 and 1 a palette of grays from img's red), bottom row
// first, then its mask: a pixel of alpha under 128 transparent.
func DIB(img *image.NRGBA, bits int) []byte {
	le := binary.LittleEndian
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	head := make([]byte, 40)
	le.PutUint32(head, 40)
	le.PutUint32(head[4:], intconv.Must[uint32](w))
	le.PutUint32(head[8:], intconv.Must[uint32](2*h))
	le.PutUint16(head[12:], 1)
	le.PutUint16(head[14:], intconv.Must[uint16](bits))
	out := head
	if bits <= 8 {
		colours := 1 << bits
		for i := range colours {
			v := intconv.Must[byte](i * 255 / (colours - 1))
			out = append(out, v, v, v, 0)
		}
	}
	stride := (w*bits + 31) / 32 * 4
	for y := h - 1; y >= 0; y-- {
		row := make([]byte, stride)
		for x := range w {
			c := img.NRGBAAt(x, y)
			switch bits {
			case 32:
				copy(row[4*x:], []byte{c.B, c.G, c.R, c.A})
			case 24:
				copy(row[3*x:], []byte{c.B, c.G, c.R})
			case 8:
				row[x] = c.R
			case 1:
				if c.R >= 128 {
					row[x/8] |= 0x80 >> (x % 8)
				}
			}
		}
		out = append(out, row...)
	}
	maskStride := (w + 31) / 32 * 4
	for y := h - 1; y >= 0; y-- {
		row := make([]byte, maskStride)
		for x := range w {
			if img.NRGBAAt(x, y).A < 128 {
				row[x/8] |= 0x80 >> (x % 8)
			}
		}
		out = append(out, row...)
	}
	return out
}

// ICNSElement is an Apple icon file's element: its type and its data.
type ICNSElement struct {
	Type string
	Data []byte
}

// ICNS is an Apple icon file of elements, in order.
func ICNS(elements ...ICNSElement) []byte {
	var body []byte
	for _, e := range elements {
		body = append(body, e.Type...)
		body = binary.BigEndian.AppendUint32(body, intconv.Must[uint32](8+len(e.Data)))
		body = append(body, e.Data...)
	}
	out := append([]byte("icns"), binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](8+len(body)))...)
	return append(out, body...)
}

// ICNSRLE is img's red, green and blue planes packed as an icon file's
// RGB element packs them (four zero bytes first where side is 128), and
// its alpha as the 8-bit mask.
func ICNSRLE(img *image.NRGBA) (rgb, mask []byte) {
	n := img.Bounds().Dx() * img.Bounds().Dy()
	if img.Bounds().Dx() == 128 {
		rgb = make([]byte, 4)
	}
	for c := range 3 {
		plane := make([]byte, n)
		for i := range n {
			plane[i] = img.Pix[4*i+c]
		}
		for i := 0; i < n; {
			run := 1
			for i+run < n && run < 130 && plane[i+run] == plane[i] {
				run++
			}
			if run >= 3 {
				rgb = append(rgb, intconv.Must[byte](run+125), plane[i])
				i += run
				continue
			}
			start := i
			for i < n && i-start < 128 && (i+2 >= n || plane[i] != plane[i+1] || plane[i] != plane[i+2]) {
				i++
			}
			rgb = append(rgb, intconv.Must[byte](i-start-1))
			rgb = append(rgb, plane[start:i]...)
		}
	}
	mask = make([]byte, n)
	for i := range n {
		mask[i] = img.Pix[4*i+3]
	}
	return rgb, mask
}
