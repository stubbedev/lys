package mjpeg

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }

// pattern is a w x h picture of a gradient and a check, its row y of
// colour of its own.
func pattern(w, h, seed int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 255 / w), uint8((y*7 + seed*40) % 256), uint8((x/8 + y/8 + seed) % 2 * 200), 255})
		}
	}
	return img
}

func encode(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// decoded is pic as image/jpeg decodes it, in RGBA.
func decoded(t testing.TB, pic []byte) *image.RGBA {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(pic))
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Rect, img, img.Bounds().Min, draw.Src)
	return out
}

// withoutDHT is pic with its Huffman table segment left out, as cameras
// write their frames.
func withoutDHT(t testing.TB, pic []byte) []byte {
	t.Helper()
	seg, ok := dhtSegment(pic)
	if !ok {
		t.Fatal("image/jpeg wrote no DHT segment")
	}
	at := bytes.Index(pic, seg)
	return slices.Concat(pic[:at], pic[at+len(seg):])
}

// field is rows from of img, every other one.
func field(img *image.RGBA, from int) *image.RGBA {
	h := (img.Rect.Dy() + 1 - from) / 2
	out := image.NewRGBA(image.Rect(0, 0, img.Rect.Dx(), h))
	for y := range h {
		copy(out.Pix[y*out.Stride:(y+1)*out.Stride], img.Pix[(2*y+from)*img.Stride:])
	}
	return out
}

// A frame of one picture decodes as image/jpeg decodes it, and so does
// one without its Huffman tables; a frame of two fields, padded between
// them or not, weaves them with the first on top.
func TestDecodesFramesAndFields(t *testing.T) {
	const w, h = 48, 31
	pic := encode(t, pattern(w, h, 1))
	want := decoded(t, pic)
	top, bottom := encode(t, field(pattern(w, h, 2), 0)), encode(t, field(pattern(w, h, 2), 1))
	woven := image.NewRGBA(image.Rect(0, 0, w, h))
	for f, half := range []*image.RGBA{decoded(t, top), decoded(t, bottom)} {
		for y := range half.Rect.Dy() {
			copy(woven.Pix[(2*y+f)*woven.Stride:], half.Pix[y*half.Stride:(y+1)*half.Stride])
		}
	}
	var d Decoder
	for _, c := range []struct {
		name  string
		frame []byte
		want  *image.RGBA
	}{
		{"a picture", pic, want},
		{"a picture without its tables", withoutDHT(t, pic), want},
		{"a picture padded", slices.Concat(pic, make([]byte, 7)), want},
		{"two fields", slices.Concat(top, bottom), woven},
		{"two fields padded, without tables", slices.Concat(withoutDHT(t, top), make([]byte, 5), []byte{0xff, 0xff}, withoutDHT(t, bottom)), woven},
	} {
		got := image.NewRGBA(image.Rect(0, 0, w, h))
		if err := d.Decode(got, c.frame); err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !slices.Equal(got.Pix, c.want.Pix) {
			t.Errorf("%s decodes otherwise than image/jpeg", c.name)
		}
	}
}

// A frame of no picture, of junk between pictures, of three pictures,
// of a picture cut short or of another size than the frame's, of fields
// not half its height, or of a picture image/jpeg cannot read, fails
// with ErrInvalidFrame.
func TestDamagedFramesFail(t *testing.T) {
	const w, h = 32, 16
	pic := encode(t, pattern(w, h, 3))
	half := encode(t, field(pattern(w, h, 3), 0))
	garbled := bytes.Clone(pic)
	copy(garbled[len(garbled)/2:], bytes.Repeat([]byte{0xff, 0xc0}, 8))
	for name, frame := range map[string][]byte{
		"nothing":                 nil,
		"zeros":                   make([]byte, 64),
		"no SOI":                  pic[2:],
		"cut short":               pic[:len(pic)/2],
		"junk between pictures":   slices.Concat(half, []byte("junk"), half),
		"three pictures":          slices.Concat(half, half, half),
		"a picture of 32x8":       half,
		"a picture of 16x16":      encode(t, pattern(16, 16, 0)),
		"fields of the full size": slices.Concat(pic, pic),
		"a garbled picture":       garbled,
	} {
		var d Decoder
		if err := d.Decode(image.NewRGBA(image.Rect(0, 0, w, h)), frame); !errors.Is(err, ErrInvalidFrame) {
			t.Errorf("%s: %v, want ErrInvalidFrame", name, err)
		}
	}
}

// A picture claiming a huge size fails before it is decoded.
func TestAHugePictureAllocatesNothing(t *testing.T) {
	pic := encode(t, pattern(16, 16, 0))
	sof := bytes.Index(pic, []byte{0xff, 0xc0})
	copy(pic[sof+5:], []byte{0xff, 0xf0, 0xff, 0xf0})
	var d Decoder
	var err error
	a := testbuild.Allocated(func() { err = d.Decode(image.NewRGBA(image.Rect(0, 0, 16, 16)), pic) })
	if !errors.Is(err, ErrInvalidFrame) || a.Bytes > 1<<20 {
		t.Errorf("a 65520x65520 picture: %v after %d bytes allocated", err, a.Bytes)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(encode(f, pattern(32, 16, 1)))
	f.Add(slices.Concat(encode(f, field(pattern(32, 16, 1), 0)), encode(f, field(pattern(32, 16, 1), 1))))
	f.Fuzz(func(t *testing.T, frame []byte) {
		var d Decoder
		if err := d.Decode(image.NewRGBA(image.Rect(0, 0, 32, 16)), frame); err != nil && !errors.Is(err, ErrInvalidFrame) {
			t.Fatalf("%v, want ErrInvalidFrame", err)
		}
	})
}
