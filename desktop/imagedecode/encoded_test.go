package imagedecode

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"testing"

	"github.com/stubbedev/memory-go"
	"golang.org/x/image/bmp"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/testbuild"
)

func halves(w, h int, left, right color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, image.Rect(0, 0, w/2, h), image.NewUniform(left), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(w/2, 0, w, h), image.NewUniform(right), image.Point{}, draw.Src)
	return img
}

func jpegOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func read(t *testing.T, data []byte) Encoded {
	t.Helper()
	e, err := ReadEncoded(data)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

var (
	opaqueRed    = color.NRGBA{R: 0xff, A: 0xff}
	halfBlue     = color.NRGBA{B: 0xff, A: 0x80}
	errNotSize   = errors.New("a header that cannot be read")
	offHeapSides = [...]image.Point{{X: 90, Y: 60}, {X: 40, Y: 27}, {X: 7, Y: 5}, {X: 1, Y: 1}}
)

func TestAnEncodedPictureIsKnownByItsHeader(t *testing.T) {
	photo := halves(90, 60, opaqueRed, opaqueRed)
	turned := imagedecodetest.OrientedJPEG(t, photo, uint16(exif.RightTop))
	for name, c := range map[string]struct {
		data []byte
		size image.Point
		o    exif.Orientation
		err  error
	}{
		"png":                {imagedecodetest.PNG(photo), image.Pt(90, 60), exif.TopLeft, nil},
		"jpeg":               {jpegOf(t, photo), image.Pt(90, 60), exif.TopLeft, nil},
		"a turned jpeg":      {turned, image.Pt(90, 60), exif.RightTop, nil},
		"gif":                {gifOf(t, 8, 6, 2), image.Pt(8, 6), exif.TopLeft, nil},
		"bmp":                {bmpOf(t, photo), image.Pt(90, 60), exif.TopLeft, nil},
		"tga":                {append(tgaHeader(2, 32, 0, 3, 2), make([]byte, 24)...), image.Point{}, 0, ErrNotEmbeddable},
		"svg":                {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), image.Point{}, 0, ErrNotEmbeddable},
		"nothing":            {nil, image.Point{}, 0, ErrNotEmbeddable},
		"another RIFF":       {[]byte("RIFF\x04\x00\x00\x00WAVE"), image.Point{}, 0, ErrNotEmbeddable},
		"a cut RIFF":         {[]byte("RIFF"), image.Point{}, 0, ErrNotEmbeddable},
		"a png without size": {[]byte("\x89PNG\r\n\x1a\n"), image.Point{}, 0, errNotSize},
		"a gif of no size":   {append([]byte("GIF89a"), make([]byte, 7)...), image.Point{}, 0, errNotSize},
	} {
		e, err := ReadEncoded(c.data)
		if c.err != nil {
			if err == nil || errors.Is(c.err, ErrNotEmbeddable) != errors.Is(err, ErrNotEmbeddable) {
				t.Errorf("%s: %v, want %v", name, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		_, bytes, err := MeasureData(c.data)
		if err != nil {
			t.Fatal(err)
		}
		if e.Size != c.size || e.Orientation != c.o || e.DecodeBytes != bytes {
			t.Errorf("%s reads as %v turned %d in %d bytes, want %v turned %d in %d", name, e.Size, e.Orientation, e.DecodeBytes, c.size, c.o, bytes)
		}
	}
}

func TestAnEncodedPictureDecodesAtTheSizeAskedStraightAndOffTheHeap(t *testing.T) {
	var mem memory.Shared
	photo := halves(90, 60, opaqueRed, halfBlue)
	paletted := image.NewPaletted(photo.Rect, color.Palette{opaqueRed, color.NRGBA{}, color.NRGBA{B: 0xff, A: 0xff}})
	draw.Draw(paletted, paletted.Rect, photo, image.Point{}, draw.Src)
	var asGIF bytes.Buffer
	if err := gif.Encode(&asGIF, paletted, nil); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		data  []byte
		right color.NRGBA
	}{
		"png":  {imagedecodetest.PNG(photo), halfBlue},
		"jpeg": {jpegOf(t, halves(90, 60, opaqueRed, color.NRGBA{B: 0xff, A: 0xff})), color.NRGBA{B: 0xff, A: 0xff}},
		"gif":  {asGIF.Bytes(), color.NRGBAModel.Convert(paletted.At(80, 30)).(color.NRGBA)},
	} {
		for _, size := range offHeapSides {
			d, img, err := read(t, c.data).Decode(context.Background(), &mem, exif.TopLeft, size)
			if err != nil {
				t.Fatalf("%s at %v: %v", name, size, err)
			}
			if img.Rect.Size() != size || img.Stride != 4*size.X {
				t.Errorf("%s asked for %v decodes %v at a stride of %d", name, size, img.Rect, img.Stride)
			}
			if size.X > 4 {
				if l, r := img.NRGBAAt(0, size.Y/2), img.NRGBAAt(size.X-1, size.Y/2); !alike(l, opaqueRed) || !alike(r, c.right) {
					t.Errorf("%s at %v is %v beside %v, want %v beside %v", name, size, l, r, opaqueRed, c.right)
				}
			}
			if held := mem.Stats(); held.Live != 1 {
				t.Errorf("%s at %v leaves %d allocations, want its pixels alone", name, size, held.Live)
			}
			if err := d.Free(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := mem.Close(); err != nil {
		t.Fatal(err)
	}
}

func alike(a, b color.NRGBA) bool {
	for _, c := range [...][2]uint8{{a.R, b.R}, {a.G, b.G}, {a.B, b.B}, {a.A, b.A}} {
		if max(c[0], c[1])-min(c[0], c[1]) > 6 {
			return false
		}
	}
	return true
}

func TestAnEncodedPictureTurnsAsAsked(t *testing.T) {
	var mem memory.Shared
	e := read(t, imagedecodetest.PNG(halves(90, 60, opaqueRed, halfBlue)))
	d, img, err := e.Decode(context.Background(), &mem, exif.RightTop, image.Pt(20, 30))
	if err != nil {
		t.Fatal(err)
	}
	if top, bottom := img.NRGBAAt(10, 2), img.NRGBAAt(10, 27); !alike(top, opaqueRed) || !alike(bottom, halfBlue) {
		t.Errorf("a quarter turn shows %v over %v", top, bottom)
	}
	if err := errors.Join(d.Free(), mem.Close()); err != nil {
		t.Fatal(err)
	}
}

// A GIF whose first frame covers a part of it is transparent around that.
func TestAGIFsFirstFrameLiesWhereItIsPlaced(t *testing.T) {
	var mem memory.Shared
	frame := image.NewPaletted(image.Rect(20, 10, 40, 30), color.Palette{opaqueRed})
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{frame}, Delay: []int{0}, Config: image.Config{Width: 80, Height: 40, ColorModel: frame.Palette}}); err != nil {
		t.Fatal(err)
	}
	d, img, err := read(t, b.Bytes()).Decode(context.Background(), &mem, exif.TopLeft, image.Pt(40, 20))
	if err != nil {
		t.Fatal(err)
	}
	if in, out := img.NRGBAAt(15, 10), img.NRGBAAt(30, 10); !alike(in, opaqueRed) || out.A != 0 {
		t.Errorf("the frame draws %v and the canvas beside it %v", in, out)
	}
	if err := errors.Join(d.Free(), mem.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestAnEncodedPictureConvertsByItsProfileElseShowsAsStored(t *testing.T) {
	var mem memory.Shared
	in := color.NRGBA{R: 40, G: 200, B: 90, A: 0xff}
	flatPNG := imagedecodetest.PNGWithICC(flat(16, 16, in), adobeProfile())
	plain := jpegOf(t, flat(16, 16, in))
	flatJPEG := imagedecodetest.AfterSOI(plain, imagedecodetest.ICCSegments(adobeProfile(), 1000)...)
	for name, c := range map[string]struct {
		data, stored []byte
		converts     bool
	}{
		"png":                      {flatPNG, imagedecodetest.PNG(flat(16, 16, in)), true},
		"jpeg":                     {flatJPEG, plain, true},
		"only the helper converts": {imagedecodetest.PNGWithICC(flat(16, 16, in), tableProfile()), imagedecodetest.PNG(flat(16, 16, in)), false},
	} {
		want := in
		if c.converts {
			img, err := Decode(c.data)
			if err != nil {
				t.Fatal(err)
			}
			want = color.NRGBAModel.Convert(img.At(8, 8)).(color.NRGBA)
			if alike(want, in) {
				t.Fatalf("%s: the profile changes nothing", name)
			}
		}
		d, img, err := read(t, c.data).Decode(context.Background(), &mem, exif.TopLeft, image.Pt(8, 8))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := img.NRGBAAt(4, 4); !alike(got, want) {
			t.Errorf("%s shows %v, want %v", name, got, want)
		}
		if err := d.Free(); err != nil {
			t.Fatal(err)
		}
	}
	if err := mem.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestADecodeThatFailsLeavesNothing(t *testing.T) {
	var mem memory.Shared
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	photo := halves(300, 200, opaqueRed, halfBlue)
	for name, whole := range map[string][]byte{"png": imagedecodetest.PNG(photo), "jpeg": jpegOf(t, photo), "gif": gifOf(t, 300, 200, 1)} {
		for why, c := range map[string]struct {
			ctx  context.Context
			data []byte
			size image.Point
		}{
			"cancelled":           {cancelled, whole, image.Pt(30, 20)},
			"cut short":           {context.Background(), whole[:len(whole)*2/3], image.Pt(30, 20)},
			"larger than it is":   {context.Background(), whole, image.Pt(301, 200)},
			"at no size":          {context.Background(), whole, image.Pt(30, 0)},
			"wider than it turns": {context.Background(), whole, image.Pt(30, 201)},
		} {
			if name == "jpeg" && why == "cut short" {
				continue
			}
			d, _, err := read(t, c.data).Decode(c.ctx, &mem, exif.TopLeft, c.size)
			if err == nil {
				t.Errorf("%s %s decodes", name, why)
				if err := d.Free(); err != nil {
					t.Fatal(err)
				}
			}
			if held := mem.Stats(); held.Live != 0 {
				t.Fatalf("%s %s leaves %+v", name, why, held)
			}
		}
	}
	if err := mem.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestDecodingAnEncodedPictureAllocatesTheSameAtAnySize(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	const budget = 400
	var mem memory.Shared
	e := read(t, imagedecodetest.PNG(halves(900, 600, opaqueRed, halfBlue)))
	for _, size := range []image.Point{{X: 900, Y: 600}, {X: 450, Y: 300}, {X: 100, Y: 67}} {
		n := testbuild.AllocsPerRun(3, func() {
			d, _, err := e.Decode(context.Background(), &mem, exif.TopLeft, size)
			if err := errors.Join(err, d.Free()); err != nil {
				t.Fatal(err)
			}
		})
		if n > budget {
			t.Errorf("decoding 900x600 at %v allocates %v times, past %d", size, n, budget)
		}
	}
	if err := mem.Close(); err != nil {
		t.Fatal(err)
	}
}

func bmpOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := bmp.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
