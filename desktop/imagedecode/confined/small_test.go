package confined_test

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// channel is one of img's channels (0 red to 3 alpha), row by row, as
// SGI planes of bpc bytes.
func channel(img *image.NRGBA, c, bpc int) []uint16 {
	out := make([]uint16, len(img.Pix)/4)
	for i := range out {
		v := uint16(img.Pix[4*i+c])
		if bpc == 2 {
			v = v<<8 | v
		}
		out[i] = v
	}
	return out
}

// An SGI image decodes its channels as written, top row last in the
// file: grey, grey and alpha, RGB and RGBA, of one or two bytes,
// verbatim or run-length encoded.
func TestAnSGIImageDecodesItsChannels(t *testing.T) {
	img := imagedecodetest.Gradient(37, 11)
	grey := image.NewNRGBA(img.Bounds())
	for i := 0; i < len(img.Pix); i += 4 {
		copy(grey.Pix[i:], []byte{img.Pix[i], img.Pix[i], img.Pix[i], img.Pix[i+3]})
	}
	for _, c := range []struct {
		name     string
		bpc      int
		rle      bool
		channels []int
		want     *image.NRGBA
		alpha    bool
	}{
		{"RGB", 1, false, []int{0, 1, 2}, img, false},
		{"RGBA RLE", 1, true, []int{0, 1, 2, 3}, img, true},
		{"grey of two bytes RLE", 2, true, []int{0}, grey, false},
		{"grey and alpha", 1, false, []int{0, 3}, grey, true},
		{"RGBA of two bytes", 2, false, []int{0, 1, 2, 3}, img, true},
	} {
		var planes [][]uint16
		for _, ch := range c.channels {
			planes = append(planes, channel(img, ch, c.bpc))
		}
		got, err := confined.Decode(imagedecodetest.SGI(37, 11, c.bpc, c.rle, planes...), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		samePixels(t, c.name, got, c.want, c.alpha, 0)
	}
}

// A PCX image decodes its lines' planes: RGB and RGBA bytes, eight bits
// indexing its trailing palette, four planes of a bit indexing its
// header's 16 colours, two bits in a plane indexing them, one bit black
// and white.
func TestAPCXImageDecodesItsPlanes(t *testing.T) {
	img := imagedecodetest.Gradient(37, 11)
	var palette16 [][3]byte
	for i := range 16 {
		palette16 = append(palette16, [3]byte{byte(i * 16), byte(255 - i*16), byte(i * 7)})
	}
	var palette256 [][3]byte
	for i := range 256 {
		palette256 = append(palette256, [3]byte{byte(i), byte(i / 2), byte(255 - i)})
	}
	opaque := func(f func(x, y int) [3]byte) *image.NRGBA {
		out := image.NewNRGBA(img.Bounds())
		for y := range 11 {
			for x := range 37 {
				c := f(x, y)
				out.SetNRGBA(x, y, color.NRGBA{c[0], c[1], c[2], 255})
			}
		}
		return out
	}
	index := func(x, y, n int) int { return (x + 3*y) % n }
	for _, c := range []struct {
		name         string
		bits, planes int
		value        func(x, y, p int) int
		trailing     [][3]byte
		want         *image.NRGBA
		alpha        bool
	}{
		{"RGB", 8, 3, func(x, y, p int) int { return int(img.Pix[4*(y*37+x)+p]) }, nil, img, false},
		{"RGBA", 8, 4, func(x, y, p int) int { return int(img.Pix[4*(y*37+x)+p]) }, nil, img, true},
		{
			"8-bit palette", 8, 1, func(x, y, _ int) int { return index(x, y, 256) }, palette256,
			opaque(func(x, y int) [3]byte { return palette256[index(x, y, 256)] }), true,
		},
		{
			"16 colours in four planes", 1, 4, func(x, y, p int) int { return index(x, y, 16) >> p & 1 }, nil,
			opaque(func(x, y int) [3]byte { return palette16[index(x, y, 16)] }), true,
		},
		{
			"four colours in one plane", 2, 1, func(x, y, _ int) int { return index(x, y, 4) }, nil,
			opaque(func(x, y int) [3]byte { return palette16[index(x, y, 4)] }), true,
		},
		{
			"black and white", 1, 1, func(x, y, _ int) int { return index(x, y, 2) }, nil,
			opaque(func(x, y int) [3]byte {
				if index(x, y, 2) == 1 {
					return [3]byte{255, 255, 255}
				}
				return [3]byte{}
			}), false,
		},
	} {
		got, err := confined.Decode(imagedecodetest.PCX(37, 11, c.bits, c.planes, c.value, palette16, c.trailing), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		samePixels(t, c.name, got, c.want, c.alpha, 0)
	}
}

// An X bitmap shows its set bits black and the rest white, of bytes or
// X10's shorts; an X pixmap its colours by #hex of any digits a channel,
// X colour name (case and spaces ignored) or None, its colour key over
// the others, in version 3 or 2.
func TestAnXBitmapAndPixmapShowTheirPixels(t *testing.T) {
	set := func(x, y int) bool { return (x*y+x)%3 == 0 }
	for _, short := range []bool{false, true} {
		got, err := confined.Decode(imagedecodetest.XBM(21, 5, short, set), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		for y := range 5 {
			for x := range 21 {
				want := uint8(255)
				if set(x, y) {
					want = 0
				}
				if r, _, _, _ := got.At(x, y).RGBA(); uint8(r>>8) != want {
					t.Fatalf("short %v: (%d, %d) is %d, want %d", short, x, y, r>>8, want)
				}
			}
		}
	}
	xpm := imagedecodetest.XPM([][2]string{
		{"..", "c #ff0000"},
		{"a.", "c #00008000ffff"},
		{"b.", "m white c Medium Sea Green"},
		{"c.", "c None"},
		{"d.", "g gray50"},
	}, "..a.b.", "c.d...")
	got, err := confined.Decode(xpm, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[image.Point]color.NRGBA{
		{0, 0}: {255, 0, 0, 255}, {1, 0}: {0, 127, 255, 255}, {2, 0}: {60, 179, 113, 255},
		{0, 1}: {0, 0, 0, 0}, {1, 1}: {127, 127, 127, 255}, {2, 1}: {255, 0, 0, 255},
	} {
		if px := color.NRGBAModel.Convert(got.At(p.X, p.Y)); px != want {
			t.Errorf("the pixmap's %v is %v, want %v", p, px, want)
		}
	}
	xpm2 := []byte("! XPM2\n2 1 2 1\nx c #ffffff\no c black\nxo\n")
	got, err = confined.Decode(xpm2, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if px := color.NRGBAModel.Convert(got.At(1, 0)); px != (color.NRGBA{0, 0, 0, 255}) {
		t.Errorf("version 2's second pixel is %v, want black", px)
	}
}

// A QOI image decodes as it was encoded: runs, indices, differences and
// literal colours, with alpha.
func TestAQOIImageDecodesAsEncoded(t *testing.T) {
	img := imagedecodetest.Gradient(61, 17)
	for x := range 20 {
		img.SetNRGBA(x, 3, color.NRGBA{9, 9, 9, 255})
	}
	got, err := confined.Decode(imagedecodetest.QOI(img), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "qoi", got, img, true, 0)
}

// A small format's picture past the pixels allowed is too large; one of
// an SGI colour map or a PCX of planes it does not show is unsupported;
// one cut short, of no palette, or of a colour it does not define is
// damaged.
func TestABrokenSmallFormatPictureFails(t *testing.T) {
	plane := make([]uint16, 16)
	sgi := imagedecodetest.SGI(4, 4, 1, true, plane, plane, plane)
	pcx := imagedecodetest.PCX(4, 4, 8, 1, func(int, int, int) int { return 0 }, nil, make([][3]byte, 256))
	qoi := imagedecodetest.QOI(imagedecodetest.Gradient(4, 4))
	xpm := imagedecodetest.XPM([][2]string{{"a", "c red"}}, "aaaa", "aaaa", "aaaa", "aaaa")
	xbm := imagedecodetest.XBM(4, 4, false, func(int, int) bool { return true })
	for name, file := range map[string][]byte{"sgi": sgi, "pcx": pcx, "qoi": qoi, "xpm": xpm, "xbm": xbm} {
		if _, err := confined.Decode(file, 15); !errors.Is(err, confined.ErrTooLarge) {
			t.Errorf("%s past the pixels allowed = %v, want ErrTooLarge", name, err)
		}
	}
	colourMap := append([]byte{}, sgi...)
	colourMap[107] = 3
	for name, file := range map[string][]byte{
		"an SGI colour map":       colourMap,
		"a PCX of 8-bit 2 planes": imagedecodetest.PCX(4, 4, 8, 2, func(int, int, int) int { return 0 }, nil, nil),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("%s = %v, want ErrUnsupported", name, err)
		}
	}
	for name, file := range map[string][]byte{
		"an SGI cut short":              sgi[:len(sgi)-3],
		"a PCX of no palette":           pcx[:len(pcx)-769],
		"a QOI cut short":               qoi[:20],
		"an XPM of an undefined colour": imagedecodetest.XPM([][2]string{{"a", "c red"}}, "ab"),
		"an XPM of an unknown name":     imagedecodetest.XPM([][2]string{{"a", "c notacolour"}}, "a"),
		"an XBM of too few bits":        []byte("#define t_width 16\n#define t_height 2\nstatic char t_bits[] = { 0x01 };"),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
}

func FuzzSmallFormats(f *testing.F) {
	img := imagedecodetest.Gradient(9, 7)
	f.Add(imagedecodetest.SGI(9, 7, 1, true, channel(img, 0, 1), channel(img, 1, 1), channel(img, 2, 1)))
	f.Add(imagedecodetest.SGI(9, 7, 2, false, channel(img, 0, 2)))
	f.Add(imagedecodetest.PCX(9, 7, 8, 3, func(x, y, p int) int { return int(img.Pix[4*(y*9+x)+p]) }, nil, nil))
	f.Add(imagedecodetest.PCX(9, 7, 1, 4, func(x, _, p int) int { return x >> p & 1 }, nil, nil))
	f.Add(imagedecodetest.QOI(img))
	f.Add(imagedecodetest.XPM([][2]string{{"a", "c red"}, {"b", "c None"}}, "abab", "baba"))
	f.Add(imagedecodetest.XBM(9, 7, false, func(x, y int) bool { return x == y }))
	f.Fuzz(func(t *testing.T, data []byte) {
		img, err := confined.Decode(data, 1<<16)
		if err != nil {
			return
		}
		if b := img.Bounds(); b.Dx()*b.Dy() > 1<<16 {
			t.Fatalf("a %v picture past the %d pixels allowed", b, 1<<16)
		}
	})
}
