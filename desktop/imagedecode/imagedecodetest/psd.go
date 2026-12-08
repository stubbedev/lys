package imagedecodetest

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The colour modes and compressions PSD writes.
const (
	PSDBitmap    = 0
	PSDGrayscale = 1
	PSDIndexed   = 2
	PSDRGB       = 3
	PSDCMYK      = 4
	PSDLab       = 9

	PSDRaw       = 0
	PSDRLE       = 1
	PSDZIP       = 2
	PSDPredicted = 3
)

// PSDOptions are how PSD writes a document: its colour mode, bits a
// channel (1, 8, 16 or 32), compression, whether it is a large document
// (PSB), and whether its layers say its merged picture's extra channel
// is its transparency.
type PSDOptions struct {
	Mode, Depth, Compression int
	Big, Alpha               bool
	// Profile, where set, is the ICC profile its image resources hold,
	// after a resource of an odd name and size.
	Profile []byte
}

// PSD is a Photoshop document whose merged picture is img: in RGB its
// colours; in grayscale and bitmap img's red; indexed, img's red the
// palette index of a palette of grays; CMYK stored so it decodes to
// img's colours (black ink none); Lab, img's red, green and blue as the
// stored L, a and b; and img's alpha its transparency where o says.
func PSD(img *image.NRGBA, o PSDOptions) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	colours := map[int]int{PSDBitmap: 1, PSDGrayscale: 1, PSDIndexed: 1, PSDRGB: 3, PSDCMYK: 4, PSDLab: 3}[o.Mode]
	channels := colours
	if o.Alpha {
		channels++
	}
	var out bytes.Buffer
	be := binary.BigEndian
	version := uint16(1)
	if o.Big {
		version = 2
	}
	out.WriteString("8BPS")
	out.Write(be.AppendUint16(nil, version))
	out.Write(make([]byte, 6))
	out.Write(be.AppendUint16(nil, uint16(channels))) //nolint:gosec // a test's few channels
	out.Write(be.AppendUint32(nil, uint32(h)))        //nolint:gosec // a test picture's side
	out.Write(be.AppendUint32(nil, uint32(w)))        //nolint:gosec // a test picture's side
	out.Write(be.AppendUint16(nil, uint16(o.Depth)))  //nolint:gosec // 1 to 32
	out.Write(be.AppendUint16(nil, uint16(o.Mode)))   //nolint:gosec // a colour mode
	if o.Mode == PSDIndexed {
		pal := make([]byte, 768)
		for i := range 256 {
			pal[i], pal[256+i], pal[512+i] = byte(i), byte(i), byte(i)
		}
		out.Write(be.AppendUint32(nil, 768))
		out.Write(pal)
	} else {
		out.Write(be.AppendUint32(nil, 0))
	}
	var resources []byte
	if o.Profile != nil {
		resources = append([]byte("8BIM\x04\x00\x02ab\x00"), 0, 0, 0, 3, 1, 2, 3, 0)
		resources = append(resources, "8BIM\x04\x0f\x00\x00"...)
		resources = be.AppendUint32(resources, intconv.Must[uint32](len(o.Profile)))
		resources = append(resources, o.Profile...)
		if len(o.Profile)%2 == 1 {
			resources = append(resources, 0)
		}
	}
	out.Write(be.AppendUint32(nil, intconv.Must[uint32](len(resources))))
	out.Write(resources)
	size := 4
	if o.Big {
		size = 8
	}
	layers := make([]byte, size+2)
	layers[size-1] = 2
	if o.Alpha {
		be.PutUint16(layers[size:], 0xFFFF)
	}
	sectionLen := make([]byte, size)
	sectionLen[size-1] = intconv.Must[byte](len(layers))
	out.Write(sectionLen)
	out.Write(layers)
	planes := make([][]byte, channels)
	for c := range planes {
		planes[c] = plane(img, o, c, colours)
	}
	out.Write(be.AppendUint16(nil, uint16(o.Compression))) //nolint:gosec // a compression
	rowBytes := (w*o.Depth + 7) / 8
	switch o.Compression {
	case PSDRaw:
		for _, p := range planes {
			out.Write(p)
		}
	case PSDRLE:
		var rows [][]byte
		for _, p := range planes {
			for y := range h {
				rows = append(rows, packBits(p[y*rowBytes:(y+1)*rowBytes]))
			}
		}
		for _, r := range rows {
			if o.Big {
				out.Write(be.AppendUint32(nil, uint32(len(r)))) //nolint:gosec // a row's bytes
			} else {
				out.Write(be.AppendUint16(nil, uint16(len(r)))) //nolint:gosec // a row's bytes
			}
		}
		for _, r := range rows {
			out.Write(r)
		}
	case PSDZIP, PSDPredicted:
		var raw bytes.Buffer
		for _, p := range planes {
			if o.Compression == PSDPredicted {
				p = predicted(p, rowBytes, o.Depth)
			}
			raw.Write(p)
		}
		zw := zlib.NewWriter(&out)
		if _, err := zw.Write(raw.Bytes()); err != nil {
			panic(err)
		}
		if err := zw.Close(); err != nil {
			panic(err)
		}
	}
	return out.Bytes()
}

// plane is channel c's samples, rows of the document's depth.
func plane(img *image.NRGBA, o PSDOptions, c, colours int) []byte {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	rowBytes := (w*o.Depth + 7) / 8
	p := make([]byte, rowBytes*h)
	for y := range h {
		for x := range w {
			px := img.NRGBAAt(b.Min.X+x, b.Min.Y+y)
			var v uint8
			switch {
			case c == colours:
				v = px.A
			case o.Mode == PSDCMYK && c == 3:
				v = 255
			default:
				v = [3]uint8{px.R, px.G, px.B}[c]
			}
			i := y*rowBytes + x*o.Depth/8
			switch o.Depth {
			case 1:
				if v < 128 {
					p[y*rowBytes+x/8] |= 0x80 >> (x % 8)
				}
			case 8:
				p[i] = v
			case 16:
				binary.BigEndian.PutUint16(p[i:], uint16(v)*257)
			case 32:
				f := float64(float64(v) / 255)
				if c != colours {
					f = srgbToLinear(f)
				}
				binary.BigEndian.PutUint32(p[i:], math.Float32bits(float32(f)))
			}
		}
	}
	return p
}

// srgbToLinear is an sRGB-encoded value made linear.
func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return float64(v / 12.92)
	}
	return gomath.Pow(float64((v+0.055)/1.055), 2.4)
}

// packBits is row as PackBits: runs of three or more equal bytes as
// repeats, the rest as literals, each at most 128 bytes.
func packBits(row []byte) []byte {
	var out []byte
	for i := 0; i < len(row); {
		run := 1
		for i+run < len(row) && run < 128 && row[i+run] == row[i] {
			run++
		}
		if run >= 3 {
			out = append(out, byte(1-run+256), row[i])
			i += run
			continue
		}
		start := i
		for i < len(row) && i-start < 128 && (i+2 >= len(row) || row[i] != row[i+1] || row[i] != row[i+2]) {
			i++
		}
		out = append(out, byte(i-start-1)) //nolint:gosec // a literal's length less one
		out = append(out, row[start:i]...)
	}
	return out
}

// predicted is a plane with each row's samples as differences from the
// one before.
func predicted(p []byte, rowBytes, depth int) []byte {
	out := bytes.Clone(p)
	for row := 0; row < len(out); row += rowBytes {
		r, src := out[row:row+rowBytes], p[row:row+rowBytes]
		if depth == 8 {
			for i := len(r) - 1; i > 0; i-- {
				r[i] = src[i] - src[i-1]
			}
			continue
		}
		for i := len(r) - 2; i >= 2; i -= 2 {
			binary.BigEndian.PutUint16(r[i:], binary.BigEndian.Uint16(src[i:])-binary.BigEndian.Uint16(src[i-2:]))
		}
	}
	return out
}

// Gradient is a w x h picture of every channel varying: red across,
// green down, blue both, alpha from opaque to half.
func Gradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(255 * x / max(w-1, 1)), G: uint8(255 * y / max(h-1, 1)), //nolint:gosec // within 0..255
				B: uint8((x + y) * 255 / max(w+h-2, 1)), A: uint8(255 - 127*x/max(w-1, 1)), //nolint:gosec // within 0..255
			})
		}
	}
	return img
}
