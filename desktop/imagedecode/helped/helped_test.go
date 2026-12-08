package helped

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/icc/lut"

	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

func TestMain(m *testing.M) {
	dochelpertest.RunIfServing()
	os.Exit(m.Run())
}

func flat(c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return img
}

func at(img image.Image) color.NRGBA {
	c, _ := color.NRGBAModel.Convert(img.At(1, 1)).(color.NRGBA)
	return c
}

func near(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return max(x, y)-min(x, y) <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

// A picture of a profile of tables decodes through the helper, from a
// file or from bytes, converted by its table; one that does not need the
// helper decodes here without looking for it; and without the helper
// the first fails, naming it.
func TestPicturesThatNeedTheHelperDecodeThroughIt(t *testing.T) {
	in := color.NRGBA{51, 128, 204, 255}
	table := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[1], 0.5, 0.5} }}
	profile := icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: table.Lut16()})
	tr, err := lut.Parse(profile)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b := tr.Converter().RGB([4]uint8{in.R, in.G, in.B})
	want := color.NRGBA{r, g, b, 255}
	data := imagedecodetest.PNGWithICC(flat(in), profile)
	path := filepath.Join(t.TempDir(), "table.png")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	installed := dochelpertest.Installed(t)
	helper := func(string) (string, error) { return installed, nil }
	for name, decode := range map[string]func() (image.Image, error){
		"Open":   func() (image.Image, error) { return open(helper, path) },
		"Decode": func() (image.Image, error) { return decode(helper, data) },
	} {
		img, err := decode()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := at(img); !near(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	never := func(string) (string, error) {
		t.Error("a picture that needs no helper looked for it")
		return "", errors.New("no helper")
	}
	plain := imagedecodetest.PNG(flat(in))
	if img, err := decode(never, plain); err != nil || at(img) != in {
		t.Errorf("a plain picture is %v, %v", err, in)
	}
	missing := func(string) (string, error) { return "", os.ErrNotExist }
	if _, err := open(missing, path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without the helper the picture is %v, want it not found", err)
	}
}

// Every picture comes turned as its EXIF orientation shows it, from a
// file or from bytes, decoded here or through the helper; one stored
// as it shows is not redrawn.
func TestPicturesComeTurnedAsTheyShow(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 200, 30, 30, 255
	}
	for x := range 8 {
		for y := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{20, 200, 20, 255})
		}
	}
	table := icctest.Table{Inputs: 3, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[1], 0.5, 0.5} }}
	profile := icctest.Profile("RGB ", "Lab ", icctest.Tag{Sig: "A2B0", Body: table.Lut16()})
	plain := imagedecodetest.OrientedJPEG(t, src, 6)
	tagged := imagedecodetest.AfterSOI(plain, imagedecodetest.ICCSegments(profile, 1000)...)
	installed := dochelpertest.Installed(t)
	helper := func(string) (string, error) { return installed, nil }
	dir := t.TempDir()
	for name, data := range map[string][]byte{"here": plain, "through the helper": tagged} {
		path := filepath.Join(dir, name+".jpg")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		for how, decode := range map[string]func() (image.Image, error){
			"Open":   func() (image.Image, error) { return open(helper, path) },
			"Decode": func() (image.Image, error) { return decode(helper, data) },
		} {
			img, err := decode()
			if err != nil {
				t.Fatalf("%s %s: %v", name, how, err)
			}
			b := img.Bounds()
			if b.Dx() != 16 || b.Dy() != 32 {
				t.Fatalf("%s %s: %v, want 16x32, turned a quarter", name, how, b)
			}
			if c, _ := color.NRGBAModel.Convert(img.At(b.Max.X-3, b.Min.Y+3)).(color.NRGBA); c.G < 100 {
				t.Errorf("%s %s: the stored top left corner is not at the top right: %v", name, how, c)
			}
		}
	}
	stored := image.NewRGBA(image.Rect(0, 0, 6, 3))
	if same, err := shown(stored, exif.TopLeft); err != nil || same != image.Image(stored) {
		t.Errorf("a picture stored as it shows was redrawn: %v", err)
	}
}
