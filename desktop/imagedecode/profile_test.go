package imagedecode

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// adobeColorants are Adobe RGB (1998)'s colorants, adapted to D50.
var adobeColorants = [3][3]float64{{0.6097, 0.3111, 0.0195}, {0.2053, 0.6257, 0.0609}, {0.1492, 0.0632, 0.7446}}

func adobeProfile() []byte {
	c := adobeColorants
	return icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], icctest.Gamma(2.2))...)
}

func srgbProfile() []byte {
	c := icctest.SRGBColorants
	return icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], icctest.SRGBCurve())...)
}

func tableProfile() []byte {
	t := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[1], 0.5, 0.5} }}
	return icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: t.Lut16()})
}

func flat(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

// The profile of every format decoded in process that embeds one is
// found: a JPEG's chunks joined by their sequence numbers, whatever
// their order, a PNG's compressed iCCP chunk, a WebP's ICCP chunk, a
// TIFF's tag.
func TestEmbeddedProfilesAreFound(t *testing.T) {
	profile := adobeProfile()
	segs := imagedecodetest.ICCSegments(profile, 100)
	if len(segs) < 3 {
		t.Fatalf("the profile is %d chunks, want three or more to test their order", len(segs))
	}
	jpg := imagedecodetest.JPEG(8, 8, color.NRGBA{10, 20, 30, 255})
	exif := imagedecodetest.Segment(0xe1, bytes.Repeat([]byte{7}, 20000))
	reversed := make([][]byte, 0, len(segs)+1)
	reversed = append(reversed, exif)
	for _, s := range slices.Backward(segs) {
		reversed = append(reversed, s)
	}
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"a JPEG", imagedecodetest.AfterSOI(jpg, segs...)},
		{"a JPEG of its chunks reversed past its head", imagedecodetest.AfterSOI(jpg, reversed...)},
		{"a PNG", imagedecodetest.PNGWithICC(flat(4, 4, color.NRGBA{1, 2, 3, 255}), profile)},
		{"a WebP", imagedecodetest.WebP(imagedecodetest.WebPChunk("VP8X", make([]byte, 10)), imagedecodetest.WebPChunk("ICCP", profile), imagedecodetest.WebPChunk("VP8L", []byte{0x2f}))},
		{"a TIFF", imagedecodetest.TIFFWithICC(flat(4, 4, color.NRGBA{1, 2, 3, 255}), profile)},
	} {
		got, err := EmbeddedProfile(bytes.NewReader(c.data))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !bytes.Equal(got, profile) {
			t.Errorf("%s: a profile of %d bytes, want the %d embedded", c.name, len(got), len(profile))
		}
	}
}

// A picture embedding no profile, or one of its chunks missing, has
// none.
func TestPicturesWithoutAWholeProfileHaveNone(t *testing.T) {
	jpg := imagedecodetest.JPEG(8, 8, color.NRGBA{10, 20, 30, 255})
	segs := imagedecodetest.ICCSegments(adobeProfile(), 100)
	for _, c := range []struct {
		name string
		data []byte
	}{
		{"a JPEG", jpg},
		{"a JPEG of a chunk missing", imagedecodetest.AfterSOI(jpg, segs[0], segs[2])},
		{"a PNG", imagedecodetest.PNG(flat(4, 4, color.NRGBA{1, 2, 3, 255}))},
		{"a WebP", imagedecodetest.WebP(imagedecodetest.WebPChunk("VP8L", []byte{0x2f}))},
		{"a BMP", []byte("BM\x00\x00\x00\x00")},
		{"nothing", nil},
	} {
		if _, err := EmbeddedProfile(bytes.NewReader(c.data)); !errors.Is(err, ErrNoProfile) {
			t.Errorf("%s: EmbeddedProfile is %v, want ErrNoProfile", c.name, err)
		}
	}
}

// A picture's colours convert by a matrix profile it embeds, in every
// decode in process; an sRGB profile leaves them, and a profile of
// tables is left to the helper (ConvertsConfined).
func TestPicturesConvertByTheirMatrixProfile(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	adobe, err := icc.Parse(adobeProfile())
	if err != nil {
		t.Fatal(err)
	}
	r, g, b := adobe.Converter().RGB(in.R, in.G, in.B)
	converted := color.NRGBA{r, g, b, 255}
	if converted == in {
		t.Fatal("Adobe RGB leaves the colour where it is: the test proves nothing")
	}
	for _, c := range []struct {
		name    string
		profile []byte
		want    color.NRGBA
		routed  bool
	}{
		{"Adobe RGB", adobeProfile(), converted, false},
		{"sRGB", srgbProfile(), in, false},
		{"a table", tableProfile(), in, true},
		{"a damaged profile", adobeProfile()[:200], in, true},
	} {
		for _, f := range []struct {
			format string
			data   []byte
		}{
			{"PNG", imagedecodetest.PNGWithICC(flat(4, 4, in), c.profile)},
			{"TIFF", imagedecodetest.TIFFWithICC(flat(4, 4, in), c.profile)},
		} {
			if got := ConvertsConfined(bytes.NewReader(f.data)); got != c.routed {
				t.Errorf("%s %s: ConvertsConfined is %v, want %v", c.name, f.format, got, c.routed)
			}
			img, err := Decode(f.data)
			if err != nil {
				t.Fatalf("%s %s: %v", c.name, f.format, err)
			}
			if got := rgba(img, 1, 1); got != c.want {
				t.Errorf("%s %s: Decode is %v, want %v", c.name, f.format, got, c.want)
			}
			path := write(t, "picture", f.data)
			if ConvertsConfinedFile(path) != c.routed {
				t.Errorf("%s %s: ConvertsConfinedFile is %v, want %v", c.name, f.format, !c.routed, c.routed)
			}
			img, err = Open(path)
			if err != nil {
				t.Fatalf("%s %s: %v", c.name, f.format, err)
			}
			if got := rgba(img, 1, 1); got != c.want {
				t.Errorf("%s %s: Open is %v, want %v", c.name, f.format, got, c.want)
			}
		}
	}
}

// A JPEG decoded off the heap, whole or scaled, converts by its profile
// as its decode on the heap converts, into a raster off the heap, the
// stored one freed.
func TestJPEGsOffTheHeapConvertByTheirProfile(t *testing.T) {
	plain := photoJPEG(t, 256, 256)
	tagged := imagedecodetest.AfterSOI(plain, imagedecodetest.ICCSegments(adobeProfile(), 1000)...)
	stored, err := Decode(plain)
	if err != nil {
		t.Fatal(err)
	}
	adobe, err := icc.Parse(adobeProfile())
	if err != nil {
		t.Fatal(err)
	}
	conv := adobe.Converter()
	want := func(x, y int) color.NRGBA {
		c := rgba(stored, x, y)
		c.R, c.G, c.B = conv.RGB(c.R, c.G, c.B)
		return c
	}
	path := write(t, "photo.jpg", tagged)
	var mem memory.Shared
	d, err := OpenOffHeap(&mem, path)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []image.Point{{0, 0}, {100, 37}, {255, 255}} {
		if got := rgba(d.Image, p.X, p.Y); got != want(p.X, p.Y) {
			t.Errorf("OpenOffHeap at %v is %v, want %v", p, got, want(p.X, p.Y))
		}
	}
	if err := d.Free(); err != nil {
		t.Fatal(err)
	}
	scaled, err := OpenAtLeast(t.Context(), &mem, path, 64)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := scaled.Image.(*image.RGBA); !ok || scaled.Image.Bounds().Dx() != 64 {
		t.Errorf("OpenAtLeast is a %T of %v, want a converted 64 pixel RGBA", scaled.Image, scaled.Image.Bounds())
	}
	if err := scaled.Free(); err != nil {
		t.Fatal(err)
	}
	wantNothingHeld(t, &mem)
}
