package confined_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gen2brain/h265/heic"
	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/icc/lut"
	"github.com/stubbedev/lys/lib/logtest"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

func cmykProfile() []byte {
	t := icctest.Table{Inputs: 4, Grid: 9, Entries: 256, In: func(x float64) float64 { return math.Pow(x, 0.8) }, Points: func(in []float64) [3]float64 {
		return [3]float64{1 - (in[0]+in[1]+in[2]+2*in[3])/5*0.9, 0.5 + 0.2*(in[0]-in[3]), 0.5 + 0.15*math.Sin(3*in[0]+2*in[2])}
	}}
	return icctest.Profile("CMYK", "Lab ", icctest.Tag{Sig: "A2B0", Body: t.Lut16()})
}

func rgbTableProfile() []byte {
	t := icctest.Table{Inputs: 3, Grid: 5, Entries: 64, Points: func(in []float64) [3]float64 {
		return [3]float64{0.2 + 0.7*in[1], 0.5 + 0.3*(in[0]-in[1]), 0.5 + 0.3*(in[1]-in[2])}
	}}
	return icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: t.Lut16()})
}

func cmykInk(x, y int) [4]uint8 {
	return [4]uint8{uint8(x * 4), uint8(y * 4), uint8((x + y) * 2), uint8(x * y % 256)}
}

// byTable is c converted by profile's table, as a byte colour.
func byTable(t *testing.T, profile []byte, c ...uint8) color.NRGBA {
	t.Helper()
	tr, err := lut.Parse(profile)
	if err != nil {
		t.Fatal(err)
	}
	in := make([]float32, len(c))
	for i, v := range c {
		in[i] = float32(v) / 255
	}
	r, g, b := tr.ToSRGB(in)
	unit := func(v float32) uint8 { return uint8(math.Round(float64(v) * 255)) }
	return color.NRGBA{unit(r), unit(g), unit(b), 255}
}

func colourAt(img image.Image, x, y int) color.NRGBA {
	c, _ := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	return c
}

func near(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

// An Adobe CMYK JPEG converts by its CMYK profile's table: each block
// is the ink written, its Adobe inversion undone, converted as the
// table converts it. (A JPEG of Ghostscript's default_cmyk.icc
// converted within one level of Little CMS 2.19.1, through jpgicc and
// ImageMagick.)
func TestACMYKJPEGConvertsByItsProfile(t *testing.T) {
	profile := cmykProfile()
	data := imagedecodetest.AfterSOI(imagedecodetest.CMYKJPEG(64, 64, cmykInk), imagedecodetest.ICCSegments(profile, 1000)...)
	if !imagedecode.NeedsHelper(bytes.NewReader(data)) {
		t.Fatal("a JPEG of a CMYK profile is not left to the helper")
	}
	img, err := confined.Decode(data, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for by := 0; by < 64; by += 8 {
		for bx := 0; bx < 64; bx += 8 {
			ink := cmykInk(bx, by)
			if got, want := colourAt(img, bx+3, by+5), byTable(t, profile, ink[:]...); !near(got, want) {
				t.Errorf("the block at %d,%d of ink %v is %v, want %v", bx, by, ink, got, want)
			}
		}
	}
}

// An RGB picture of a profile of tables converts by its table, a PNG
// and a TIFF alike, the TIFF not taken for a camera raw file; one of a
// matrix profile that reaches the helper converts once, as in process.
func TestRGBPicturesConvertByTheirProfileInTheHelper(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	pic := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(pic.Pix); i += 4 {
		pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2], pic.Pix[i+3] = in.R, in.G, in.B, in.A
	}
	table := rgbTableProfile()
	c := icctest.SRGBColorants
	matrix := icctest.Profile("RGB ", "XYZ ", icctest.Shaper(c[0], c[1], c[2], icctest.Gamma(1.8))...)
	m, err := icc.Parse(matrix)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b := m.Converter().RGB(in.R, in.G, in.B)
	for _, tc := range []struct {
		name string
		data []byte
		want color.NRGBA
	}{
		{"a PNG of a table", imagedecodetest.PNGWithICC(pic, table), byTable(t, table, in.R, in.G, in.B)},
		{"a TIFF of a table", imagedecodetest.TIFFWithICC(pic, table), byTable(t, table, in.R, in.G, in.B)},
		{"a PNG of a matrix", imagedecodetest.PNGWithICC(pic, matrix), color.NRGBA{r, g, b, 255}},
	} {
		img, err := confined.Decode(tc.data, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := colourAt(img, 2, 2); !near(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A picture whose profile does not convert (of a device lut does not
// convert from, damaged, of another device than its pixels) shows as
// stored, as without its profile, its pixels whole, and what is wrong is
// logged; one past its pixels is too large.
func TestPicturesOfProfilesThatDoNotConvertShowAsStored(t *testing.T) {
	jpg := imagedecodetest.CMYKJPEG(16, 16, cmykInk)
	plain, err := confined.Decode(jpg, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	labDevice := icctest.Profile("Lab ", "XYZ ", icctest.Tag{Sig: "A2B0", Body: icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func([]float64) [3]float64 { return [3]float64{} }}.Lut16()})
	cut := icctest.Profile("CMYK", "Lab ", icctest.Tag{Sig: "A2B0", Body: icctest.Table{Inputs: 4, Grid: 9, Entries: 256}.LutHeaderOnly()})
	logged := logtest.Capture(t)
	for _, c := range []struct {
		name, said string
		profile    []byte
	}{
		{"a Lab device", `the colour space "Lab "`, labDevice},
		{"a table cut short", "a lut16 of", cut},
		{"an RGB table", "a colour profile of 3 channels for a *image.CMYK picture", rgbTableProfile()},
	} {
		logged.Reset()
		img, err := confined.Decode(imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(c.profile, 1000)...), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got, want := colourAt(img, 9, 9), colourAt(plain, 9, 9); got != want {
			t.Errorf("%s: shows %v, want %v as stored", c.name, got, want)
		}
		if said := logged.String(); !strings.Contains(said, "shows uncorrected") || !strings.Contains(said, c.said) {
			t.Errorf("%s: the log says %q, want what is wrong (%s)", c.name, said, c.said)
		}
	}
	path := filepath.Join(t.TempDir(), "large.jpg")
	if err := os.WriteFile(path, imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(cmykProfile(), 1000)...), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := confined.DecodeFile(path, 255, 0); !errors.Is(err, dochelper.ErrTooLarge) {
		t.Errorf("a picture past its pixels is %v, want too large", err)
	}
}

func cmykPicture(w, h int) *image.CMYK {
	img := image.NewCMYK(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			ink := cmykInk(x, y)
			copy(img.Pix[img.PixOffset(x, y):], ink[:])
		}
	}
	return img
}

// A CMYK TIFF decodes in every storage it is read in, converted by its
// CMYK profile where it embeds one and else as ink over white.
func TestACMYKTIFFDecodes(t *testing.T) {
	src := cmykPicture(37, 21)
	profile := cmykProfile()
	for _, o := range []imagedecodetest.CMYKTIFFOptions{
		{Compression: 1},
		{Compression: 8, RowsPerStrip: 4},
		{Compression: 32773, RowsPerStrip: 5},
		{Compression: 8, Differencing: true},
		{Compression: 1, Wide: true, Differencing: true, RowsPerStrip: 7},
		{Compression: 8, Profile: profile},
	} {
		img, err := confined.Decode(imagedecodetest.CMYKTIFF(src, o), 1<<20)
		if err != nil {
			t.Fatalf("%+v: %v", o, err)
		}
		for _, p := range []image.Point{{0, 0}, {36, 20}, {17, 9}} {
			ink := cmykInk(p.X, p.Y)
			want := colourAt(&image.CMYK{Pix: ink[:], Stride: 4, Rect: image.Rect(0, 0, 1, 1)}, 0, 0)
			if o.Profile != nil {
				want = byTable(t, profile, ink[:]...)
			}
			if got := colourAt(img, p.X, p.Y); !near(got, want) {
				t.Errorf("%+v at %v: %v, want %v", o, p, got, want)
			}
		}
	}
}

// A Photoshop document and a JPEG 2000 file convert by the ICC profile
// they carry, RGB and CMYK alike.
func TestDocumentsConvertByTheirProfile(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	pic := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(pic.Pix); i += 4 {
		copy(pic.Pix[i:], []uint8{in.R, in.G, in.B, in.A})
	}
	rgbTable, cmyk := rgbTableProfile(), cmykProfile()
	ink := [4]uint8{40, 90, 160, 30}
	jp2CMYK := [][]int{make([]int, 16), make([]int, 16), make([]int, 16), make([]int, 16)}
	for c := range 4 {
		for i := range 16 {
			jp2CMYK[c][i] = int(ink[c])
		}
	}
	rgbComponents := [][]int{make([]int, 16), make([]int, 16), make([]int, 16)}
	for i := range 16 {
		rgbComponents[0][i], rgbComponents[1][i], rgbComponents[2][i] = int(in.R), int(in.G), int(in.B)
	}
	psdCMYK := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(psdCMYK.Pix); i += 4 {
		copy(psdCMYK.Pix[i:], []uint8{255 - ink[0], 255 - ink[1], 255 - ink[2], 255})
	}
	for _, c := range []struct {
		name string
		data []byte
		want color.NRGBA
	}{
		{"an RGB document", imagedecodetest.PSD(pic, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: 8, Profile: rgbTable}), byTable(t, rgbTable, in.R, in.G, in.B)},
		{"a CMYK document", imagedecodetest.PSD(psdCMYK, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDCMYK, Depth: 8, Profile: cmyk}), byTable(t, cmyk, ink[0], ink[1], ink[2], 0)},
		{"an RGB JPEG 2000", imagedecodetest.JP2(4, 4, rgbComponents, imagedecodetest.JP2Options{Profile: rgbTable}), byTable(t, rgbTable, in.R, in.G, in.B)},
		{"a CMYK JPEG 2000", imagedecodetest.JP2(4, 4, jp2CMYK, imagedecodetest.JP2Options{Profile: cmyk}), byTable(t, cmyk, ink[:]...)},
	} {
		img, err := confined.Decode(c.data, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := colourAt(img, 2, 2); !near(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// A HEIF or GIF picture of a profile of tables converts by its table in
// the helper.
func TestHEIFAndGIFConvertByTheirTableInTheHelper(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	pic := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for i := 0; i < len(pic.Pix); i += 4 {
		copy(pic.Pix[i:], []uint8{in.R, in.G, in.B, in.A})
	}
	table := rgbTableProfile()
	var plain, tagged bytes.Buffer
	for _, b := range []struct {
		buf     *bytes.Buffer
		profile []byte
	}{{&plain, nil}, {&tagged, table}} {
		if err := heic.Encode(b.buf, pic, heic.EncodeOptions{Quality: 90, ICC: b.profile}); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := imagedecode.Decode(plain.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	s := colourAt(stored, 5, 5)
	gif := imagedecodetest.GIFWithICC(image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{in}), table)
	for _, c := range []struct {
		name string
		data []byte
		want color.NRGBA
	}{
		{"HEIF", tagged.Bytes(), byTable(t, table, s.R, s.G, s.B)},
		{"GIF", gif, byTable(t, table, in.R, in.G, in.B)},
	} {
		if !imagedecode.NeedsHelper(bytes.NewReader(c.data)) {
			t.Errorf("%s: a picture of a table does not need the helper", c.name)
		}
		img, err := confined.Decode(c.data, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := colourAt(img, 5, 5); !near(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// The helper's thumbnail of a picture of a format decoded in process is
// turned as its EXIF orientation shows it.
func TestAProfiledThumbnailIsTurnedAsItShows(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for i := 0; i < len(src.Pix); i += 4 {
		copy(src.Pix[i:], []uint8{200, 30, 30, 255})
	}
	jpg := imagedecodetest.OrientedJPEG(t, src, 6)
	data := imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(rgbTableProfile(), 1000)...)
	dir := t.TempDir()
	in, out := filepath.Join(dir, "turned.jpg"), filepath.Join(dir, "thumb.png")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := confined.Thumbnail(dochelper.Request{Input: in, Output: out, Size: 64}); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != 16 || cfg.Height != 32 {
		t.Errorf("the thumbnail is %dx%d, want 16x32, turned", cfg.Width, cfg.Height)
	}
}

func FuzzProfiled(f *testing.F) {
	small := icctest.Profile("CMYK", "Lab ", icctest.Tag{Sig: "A2B0", Body: icctest.Table{Inputs: 4, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[3], 0.5, 0.5} }}.Lut16()})
	jpg := imagedecodetest.CMYKJPEG(16, 8, cmykInk)
	f.Add(imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(small, 600)...))
	for _, o := range []imagedecodetest.CMYKTIFFOptions{
		{Compression: 8, Differencing: true, Profile: small},
		{Compression: 32773, Wide: true, RowsPerStrip: 3},
	} {
		f.Add(imagedecodetest.CMYKTIFF(cmykPicture(9, 7), o))
	}
	f.Add(imagedecodetest.GIFWithICC(image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black}), rgbTableProfile()))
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
