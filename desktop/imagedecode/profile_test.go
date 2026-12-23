package imagedecode

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"slices"
	"strings"
	"testing"

	"github.com/gen2brain/h265/heic"
	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/logtest"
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

// profiledFormats write a picture of one colour in each format decoded
// in process that embeds a profile, with profile (nil none).
var profiledFormats = []struct {
	name  string
	write func(t *testing.T, c color.NRGBA, profile []byte) []byte
}{
	{"PNG", func(_ *testing.T, c color.NRGBA, profile []byte) []byte {
		if profile == nil {
			return imagedecodetest.PNG(flat(8, 8, c))
		}
		return imagedecodetest.PNGWithICC(flat(8, 8, c), profile)
	}},
	{"TIFF", func(_ *testing.T, c color.NRGBA, profile []byte) []byte {
		return imagedecodetest.TIFFWithICC(flat(8, 8, c), profile)
	}},
	{"GIF", func(_ *testing.T, c color.NRGBA, profile []byte) []byte {
		img := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{c, color.NRGBA{0, 0, 0, 255}})
		return imagedecodetest.GIFWithICC(img, profile)
	}},
	{"JPEG", func(_ *testing.T, c color.NRGBA, profile []byte) []byte {
		jpg := imagedecodetest.JPEG(16, 16, c)
		if profile == nil {
			return jpg
		}
		return imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(profile, 1000)...)
	}},
	{"HEIF", func(t *testing.T, c color.NRGBA, profile []byte) []byte {
		var b bytes.Buffer
		if err := heic.Encode(&b, flat(16, 16, c), heic.EncodeOptions{Quality: 90, ICC: profile}); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}},
}

// A picture's colours convert by a matrix profile it embeds, in every
// format decoded in process that embeds one and every decode of it;
// an sRGB profile leaves them; a profile of tables is ErrNeedsHelper,
// known before its pixels decode (NeedsHelper); and a damaged profile
// leaves the picture as stored, its pixels whole, and is logged with
// the file.
func TestPicturesConvertByTheirProfile(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	adobe, err := icc.Parse(adobeProfile())
	if err != nil {
		t.Fatal(err)
	}
	conv := adobe.Converter()
	logged := logtest.Capture(t)
	for _, f := range profiledFormats {
		stored, err := Decode(f.write(t, in, nil))
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		plain := rgba(stored, 1, 1)
		converted := plain
		converted.R, converted.G, converted.B = conv.RGB(plain.R, plain.G, plain.B)
		if converted == plain {
			t.Fatalf("%s: Adobe RGB leaves the colour where it is: the test proves nothing", f.name)
		}
		for _, c := range []struct {
			name    string
			profile []byte
			want    color.NRGBA
			helper  bool
			damaged bool
		}{
			{"Adobe RGB", adobeProfile(), converted, false, false},
			{"sRGB", srgbProfile(), plain, false, false},
			{"a table", tableProfile(), color.NRGBA{}, true, false},
			{"a damaged profile", adobeProfile()[:200], plain, false, true},
		} {
			data := f.write(t, in, c.profile)
			if got := NeedsHelper(bytes.NewReader(data)); got != c.helper {
				t.Errorf("%s %s: NeedsHelper is %v, want %v", f.name, c.name, got, c.helper)
			}
			path := write(t, "picture", data)
			logged.Reset()
			for _, d := range []struct {
				how    string
				decode func() (image.Image, error)
			}{
				{"Decode", func() (image.Image, error) { return Decode(data) }},
				{"Open", func() (image.Image, error) { return Open(path) }},
			} {
				img, err := d.decode()
				if c.helper {
					if !errors.Is(err, ErrNeedsHelper) {
						t.Errorf("%s %s: %s is %v, want ErrNeedsHelper", f.name, c.name, d.how, err)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s %s: %s: %v", f.name, c.name, d.how, err)
				}
				if got := rgba(img, 1, 1); got != c.want {
					t.Errorf("%s %s: %s is %v, want %v", f.name, c.name, d.how, got, c.want)
				}
			}
			if said := logged.String(); c.damaged != strings.Contains(said, path+" shows uncorrected, as its colour profile is damaged") {
				t.Errorf("%s %s: the log says %q", f.name, c.name, said)
			}
		}
	}
}

// A CMYK TIFF, which only lys-docthumb decodes, is ErrNeedsHelper.
func TestACMYKTIFFNeedsTheHelper(t *testing.T) {
	cmyk := image.NewCMYK(image.Rect(0, 0, 4, 4))
	data := imagedecodetest.CMYKTIFF(cmyk, imagedecodetest.CMYKTIFFOptions{Compression: 1})
	if !NeedsHelper(bytes.NewReader(data)) {
		t.Error("a CMYK TIFF does not need the helper")
	}
	if _, err := Decode(data); !errors.Is(err, ErrNeedsHelper) {
		t.Errorf("Decode is %v, want ErrNeedsHelper", err)
	}
	if _, err := Open(write(t, "cmyk.tif", data)); !errors.Is(err, ErrNeedsHelper) {
		t.Errorf("Open is %v, want ErrNeedsHelper", err)
	}
}

// DecodeStored decodes a picture as stored, with the profile it embeds,
// that the helper converts by.
func TestDecodeStoredKeepsTheProfile(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	img, profile, err := DecodeStored(imagedecodetest.PNGWithICC(flat(4, 4, in), tableProfile()))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(profile, tableProfile()) || rgba(img, 1, 1) != in {
		t.Errorf("DecodeStored is %v with a profile of %d bytes, want %v with the table", rgba(img, 1, 1), len(profile), in)
	}
}

// A JPEG or PNG decoded off the heap, whole or scaled, converts by its profile
// as its decode on the heap converts, into a raster off the heap, the
// stored one freed.
func TestPicturesOffTheHeapConvertByTheirProfile(t *testing.T) {
	jpg := photoJPEG(t, 256, 256)
	convertsOffTheHeap(t, jpg, imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(adobeProfile(), 1000)...))
	for _, img := range []image.Image{photo(256, 256), deep(256, 256), paletted(256, 256)} {
		convertsOffTheHeap(t, imagedecodetest.PNG(img), imagedecodetest.PNGWithICC(img, adobeProfile()))
	}
}

// deep is photo at 16 bits a channel.
func deep(w, h int) *image.NRGBA64 {
	img := image.NewNRGBA64(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, photo(w, h), image.Point{}, draw.Src)
	return img
}

// paletted is photo in a palette of 216 colours.
func paletted(w, h int) *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, w, h), palette.WebSafe)
	draw.Draw(img, img.Rect, photo(w, h), image.Point{}, draw.Src)
	return img
}

// convertsOffTheHeap fails the test unless tagged, plain with
// adobeProfile embedded, decodes off the heap as plain's converted.
func convertsOffTheHeap(t *testing.T, plain, tagged []byte) {
	t.Helper()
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
	path := write(t, "photo", tagged)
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

func FuzzEmbeddedProfile(f *testing.F) {
	in := color.NRGBA{1, 2, 3, 255}
	for _, w := range profiledFormats {
		if w.name != "HEIF" {
			f.Add(w.write(nil, in, adobeProfile()[:300]))
		}
	}
	var b bytes.Buffer
	if err := heic.Encode(&b, flat(8, 8, in), heic.EncodeOptions{Quality: 50, ICC: adobeProfile()}); err != nil {
		f.Fatal(err)
	}
	f.Add(b.Bytes())
	f.Add(imagedecodetest.WebP(imagedecodetest.WebPChunk("VP8X", make([]byte, 10)), imagedecodetest.WebPChunk("ICCP", adobeProfile()[:300])))
	f.Add(imagedecodetest.CMYKTIFF(image.NewCMYK(image.Rect(0, 0, 2, 2)), imagedecodetest.CMYKTIFFOptions{Compression: 1}))
	f.Fuzz(func(t *testing.T, data []byte) {
		profile, err := EmbeddedProfile(bytes.NewReader(data))
		if err == nil && len(profile) > maxProfileBytes {
			t.Fatalf("a profile of %d bytes, past %d", len(profile), maxProfileBytes)
		}
		NeedsHelper(bytes.NewReader(data))
	})
}
