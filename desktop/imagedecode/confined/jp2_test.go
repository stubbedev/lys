package confined_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// planes are img's red, green, blue and alpha as JPEG 2000 components
// of bits a sample, the first n of them.
func planes(img *image.NRGBA, n, bits int) [][]int {
	out := make([][]int, n)
	for k := range out {
		out[k] = make([]int, len(img.Pix)/4)
		for i := range out[k] {
			v := int(img.Pix[4*i+k])
			out[k][i] = v<<(bits-8) | v>>(16-bits)
		}
	}
	return out
}

// A JPEG 2000 picture decodes as it was coded, losslessly: as a JP2 or
// JPX file or a bare codestream, over levels of the wavelet, with the
// colour transform, of samples past eight bits, at an origin of the
// reference grid odd or past a code block, its opacity where its
// channel definitions name one (or a bare codestream of four
// components has one).
func TestAJPEG2000PictureDecodesAsItWasCoded(t *testing.T) {
	img := imagedecodetest.Gradient(150, 70)
	opaque := imagedecodetest.Gradient(150, 70)
	for i := 3; i < len(opaque.Pix); i += 4 {
		opaque.Pix[i] = 255
	}
	alpha := []imagedecodetest.JP2Channel{{Type: 0, Assoc: 1}, {Type: 0, Assoc: 2}, {Type: 0, Assoc: 3}, {Type: 1, Assoc: 0}}
	for _, c := range []struct {
		name  string
		comps int
		o     imagedecodetest.JP2Options
		want  *image.NRGBA
	}{
		{"jp2", 3, imagedecodetest.JP2Options{Colour: 16}, opaque},
		{"jpx", 3, imagedecodetest.JP2Options{Colour: 16, Brand: "jpx ", Levels: 3, RCT: true}, opaque},
		{"jp2 of 12 bits", 3, imagedecodetest.JP2Options{Colour: 16, Precision: 12, Levels: 2, RCT: true}, opaque},
		{"jp2 with opacity", 4, imagedecodetest.JP2Options{Colour: 16, Levels: 1, Channels: alpha}, img},
		{"jp2 of an ICC profile", 3, imagedecodetest.JP2Options{Levels: 2}, opaque},
		{"codestream", 3, imagedecodetest.JP2Options{Codestream: true, Levels: 2}, opaque},
		{"codestream of four", 4, imagedecodetest.JP2Options{Codestream: true, Levels: 4, RCT: true}, img},
		{"jp2 at an odd origin", 3, imagedecodetest.JP2Options{Colour: 16, Levels: 3, Origin: image.Pt(7, 3)}, opaque},
		{"jp2 at a far origin", 4, imagedecodetest.JP2Options{Codestream: true, Levels: 2, Origin: image.Pt(101, 64)}, img},
	} {
		bits := max(c.o.Precision, 8)
		got, err := confined.Decode(imagedecodetest.JP2(150, 70, planes(img, c.comps, bits), c.o), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		samePixels(t, c.name, got, c.want, true, 0)
	}
}

// A grey, sYCC, CMYK or palette picture shows in red, green and blue: a
// grey alike in each, YCbCr turned, ink over white, each pixel its
// palette entry; a colour premultiplied by its opacity is divided out.
func TestAJPEG2000PictureShowsInItsColourSpace(t *testing.T) {
	one := func(vs ...int) [][]int {
		out := make([][]int, len(vs))
		for k, v := range vs {
			out[k] = []int{v, v, v, v}
		}
		return out
	}
	for _, c := range []struct {
		name  string
		comps [][]int
		o     imagedecodetest.JP2Options
		want  color.NRGBA
	}{
		{"grey", one(90), imagedecodetest.JP2Options{Colour: 17}, color.NRGBA{90, 90, 90, 255}},
		{"sYCC", one(76, 85, 255), imagedecodetest.JP2Options{Colour: 18}, color.NRGBA{254, 0, 0, 255}},
		{"CMYK", one(255, 0, 0, 0), imagedecodetest.JP2Options{Colour: 12}, color.NRGBA{0, 255, 255, 255}},
		{"CMYK with black", one(0, 0, 0, 255), imagedecodetest.JP2Options{Colour: 12}, color.NRGBA{0, 0, 0, 255}},
		{"palette", one(2), imagedecodetest.JP2Options{Colour: 16, Palette: [][]byte{{0, 0, 0}, {9, 9, 9}, {10, 200, 30}}}, color.NRGBA{10, 200, 30, 255}},
		{"premultiplied", one(50, 25, 0, 100), imagedecodetest.JP2Options{Colour: 16, Channels: []imagedecodetest.JP2Channel{{Type: 0, Assoc: 1}, {Type: 0, Assoc: 2}, {Type: 0, Assoc: 3}, {Type: 2, Assoc: 0}}}, color.NRGBA{127, 63, 0, 100}},
		{"colours in another order", one(1, 2, 3), imagedecodetest.JP2Options{Colour: 16, Channels: []imagedecodetest.JP2Channel{{Type: 0, Assoc: 3}, {Type: 0, Assoc: 1}, {Type: 0, Assoc: 2}}}, color.NRGBA{2, 3, 1, 255}},
	} {
		got, err := confined.Decode(imagedecodetest.JP2(2, 2, c.comps, c.o), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if px := color.NRGBAModel.Convert(got.At(1, 1)); px != c.want {
			t.Errorf("%s shows as %v, want %v", c.name, px, c.want)
		}
	}
}

// A JPEG 2000 picture past the pixels allowed is too large; one of a
// colour space or palette it does not show, or whose codestream lies
// in fragments, is unsupported; one cut
// short, of no codestream, whose palette lacks its mapping, whose
// channels leave a colour out or whose pixel indexes past its palette
// is damaged.
func TestABrokenJPEG2000PictureFails(t *testing.T) {
	gray := [][]int{{1, 2, 3, 4}}
	rgb := [][]int{{1, 2, 3, 4}, {1, 2, 3, 4}, {1, 2, 3, 4}}
	jp2 := imagedecodetest.JP2(2, 2, rgb, imagedecodetest.JP2Options{Colour: 16})
	if _, err := confined.Decode(jp2, 3); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a picture past the pixels allowed = %v, want ErrTooLarge", err)
	}
	big := make([][]byte, 300)
	for i := range big {
		big[i] = []byte{1, 2, 3}
	}
	for name, file := range map[string][]byte{
		"a Lab picture":                 imagedecodetest.JP2(2, 2, rgb, imagedecodetest.JP2Options{Colour: 14}),
		"a palette of 300 entries":      imagedecodetest.JP2(2, 2, gray, imagedecodetest.JP2Options{Colour: 16, Palette: big}),
		"an ICC profile of two colours": imagedecodetest.JP2(2, 2, [][]int{gray[0], gray[0]}, imagedecodetest.JP2Options{}),
		"a codestream in fragments":     append(bytes.Clone(jp2[:len(jp2)-len(imagedecodetest.JP2(2, 2, rgb, imagedecodetest.JP2Options{Codestream: true}))-8]), 0, 0, 0, 8, 'f', 't', 'b', 'l'),
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrUnsupported) {
			t.Errorf("%s = %v, want ErrUnsupported", name, err)
		}
	}
	for name, file := range map[string][]byte{
		"a file cut short":          jp2[:len(jp2)-30],
		"a file of no codestream":   jp2[:len(jp2)-len(imagedecodetest.JP2(2, 2, rgb, imagedecodetest.JP2Options{Codestream: true}))-8],
		"a colour left out":         imagedecodetest.JP2(2, 2, rgb, imagedecodetest.JP2Options{Colour: 16, Channels: []imagedecodetest.JP2Channel{{Type: 0, Assoc: 1}, {Type: 0, Assoc: 2}, {Type: 1, Assoc: 0}}}),
		"an index past its palette": imagedecodetest.JP2(2, 2, gray, imagedecodetest.JP2Options{Colour: 16, Palette: [][]byte{{1, 2, 3}, {4, 5, 6}}}),
		"a codestream cut short":    imagedecodetest.JP2(2, 2, rgb, imagedecodetest.JP2Options{Codestream: true})[:30],
	} {
		if _, err := confined.Decode(file, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
}

func FuzzJP2(f *testing.F) {
	img := imagedecodetest.Gradient(9, 7)
	for i, o := range []imagedecodetest.JP2Options{
		{Colour: 16, Levels: 2, RCT: true},
		{Codestream: true, Levels: 1},
		{Colour: 18, Brand: "jpx "},
		{Colour: 16, Channels: []imagedecodetest.JP2Channel{{Type: 0, Assoc: 1}, {Type: 0, Assoc: 2}, {Type: 0, Assoc: 3}, {Type: 2, Assoc: 0}}},
	} {
		f.Add(imagedecodetest.JP2(9, 7, planes(img, 3+i%2, 8), o))
	}
	f.Add(imagedecodetest.JP2(9, 7, planes(img, 1, 8), imagedecodetest.JP2Options{Colour: 16, Palette: [][]byte{{1, 2, 3}, {4, 5, 6}}}))
	f.Add(imagedecodetest.JP2(9, 7, planes(img, 4, 8), imagedecodetest.JP2Options{Profile: cmykProfile()}))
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
