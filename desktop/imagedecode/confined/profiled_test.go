package confined_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/icc/lut"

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
	if !imagedecode.ConvertsConfined(bytes.NewReader(data)) {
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

// A picture whose profile the table transform refuses fails as the
// helper's unsupported or damaged, one of a profile of another device
// than its pixels as damaged, and one past its pixels as too large.
func TestPicturesOfProfilesItCannotConvertByFail(t *testing.T) {
	jpg := imagedecodetest.CMYKJPEG(16, 16, cmykInk)
	labDevice := icctest.Profile("Lab ", "XYZ ", icctest.Tag{Sig: "A2B0", Body: icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func([]float64) [3]float64 { return [3]float64{} }}.Lut16()})
	dir := t.TempDir()
	for _, c := range []struct {
		name      string
		data      []byte
		maxPixels int
		want      error
	}{
		{"lab.jpg", imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(labDevice, 1000)...), 1 << 20, dochelper.ErrUnsupported},
		{"cut.jpg", imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(cmykProfile()[:300], 1000)...), 1 << 20, dochelper.ErrDamaged},
		{"rgb.jpg", imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(rgbTableProfile(), 1000)...), 1 << 20, dochelper.ErrDamaged},
		{"large.jpg", imagedecodetest.AfterSOI(jpg, imagedecodetest.ICCSegments(cmykProfile(), 1000)...), 255, dochelper.ErrTooLarge},
	} {
		path := filepath.Join(dir, c.name)
		if err := os.WriteFile(path, c.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := confined.DecodeFile(path, c.maxPixels, 0); !errors.Is(err, c.want) {
			t.Errorf("%s = %v, want %v", c.name, err, c.want)
		}
	}
}
