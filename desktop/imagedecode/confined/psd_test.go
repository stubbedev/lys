package confined_test

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/icc/icctest"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// samePixels fails unless got is want's pixels, each channel within tol,
// with opaque where want's alpha is not read (alpha false).
func samePixels(t *testing.T, name string, got image.Image, want *image.NRGBA, alpha bool, tol int) {
	t.Helper()
	if got.Bounds().Size() != want.Bounds().Size() {
		t.Fatalf("%s: a %v picture, want %v", name, got.Bounds().Size(), want.Bounds().Size())
	}
	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			g := color.NRGBAModel.Convert(got.At(x, y)).(color.NRGBA)
			w := want.NRGBAAt(x, y)
			if !alpha {
				w.A = 255
			}
			for i, d := range []int{int(g.R) - int(w.R), int(g.G) - int(w.G), int(g.B) - int(w.B), int(g.A) - int(w.A)} {
				if d > tol || d < -tol {
					t.Fatalf("%s: (%d,%d) channel %d is %v, want %v", name, x, y, i, g, w)
				}
			}
		}
	}
}

// A Photoshop document's merged picture decodes as it was saved, in
// RGB at 8, 16 and 32 bits a channel, raw, RLE, ZIP and predicted ZIP,
// as a PSD or a PSB, its transparency where its layers say it has one.
func TestAPhotoshopDocumentDecodesItsMergedPicture(t *testing.T) {
	img := imagedecodetest.Gradient(37, 11)
	for _, c := range []struct {
		depth, compression int
		big, alpha         bool
		tol                int
	}{
		{8, imagedecodetest.PSDRaw, false, false, 0},
		{8, imagedecodetest.PSDRLE, false, true, 0},
		{8, imagedecodetest.PSDZIP, false, true, 0},
		{8, imagedecodetest.PSDPredicted, false, false, 0},
		{8, imagedecodetest.PSDRLE, true, true, 0},
		{16, imagedecodetest.PSDRLE, false, true, 0},
		{16, imagedecodetest.PSDPredicted, true, false, 0},
		{32, imagedecodetest.PSDRaw, false, true, 1},
		{32, imagedecodetest.PSDZIP, false, false, 1},
	} {
		name := fmt.Sprintf("RGB %d bits, compression %d, big %v, alpha %v", c.depth, c.compression, c.big, c.alpha)
		data := imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: c.depth, Compression: c.compression, Big: c.big, Alpha: c.alpha})
		got, err := confined.Decode(data, 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		samePixels(t, name, got, img, c.alpha, c.tol)
	}
}

// A document in grayscale, indexed, CMYK, bitmap or Lab colour decodes
// to the colours it stores.
func TestAPhotoshopDocumentsColourModesDecode(t *testing.T) {
	img := imagedecodetest.Gradient(16, 4)
	gray := image.NewNRGBA(img.Bounds())
	bitmap := image.NewNRGBA(img.Bounds())
	for i := 0; i < len(img.Pix); i += 4 {
		v := img.Pix[i]
		copy(gray.Pix[i:], []byte{v, v, v, 255})
		b := byte(255)
		if v < 128 {
			b = 0
		}
		copy(bitmap.Pix[i:], []byte{b, b, b, 255})
	}
	for _, c := range []struct {
		name string
		mode int
		want *image.NRGBA
	}{
		{"grayscale", imagedecodetest.PSDGrayscale, gray},
		{"indexed", imagedecodetest.PSDIndexed, gray},
		{"cmyk", imagedecodetest.PSDCMYK, img},
	} {
		got, err := confined.Decode(imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: c.mode, Depth: 8, Compression: imagedecodetest.PSDRLE}), 1<<20)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		samePixels(t, c.name, got, c.want, false, 0)
	}
	got, err := confined.Decode(imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDBitmap, Depth: 1, Compression: imagedecodetest.PSDRaw}), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	samePixels(t, "bitmap", got, bitmap, false, 0)
	lab := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	lab.SetNRGBA(0, 0, color.NRGBA{255, 128, 128, 255})
	lab.SetNRGBA(1, 0, color.NRGBA{0, 128, 128, 255})
	lab.SetNRGBA(2, 0, color.NRGBA{138, 208, 195, 255})
	got, err = confined.Decode(imagedecodetest.PSD(lab, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDLab, Depth: 8, Compression: imagedecodetest.PSDRaw}), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	want := image.NewNRGBA(lab.Bounds())
	want.SetNRGBA(0, 0, color.NRGBA{255, 255, 255, 255})
	want.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 255})
	want.SetNRGBA(2, 0, color.NRGBA{255, 0, 0, 255})
	samePixels(t, "lab", got, want, false, 12)
}

// A document of more pixels than allowed is ErrTooLarge before its
// pixels are read; one cut short, of a bad version, depth or channel
// count, or whose RLE row counts do not match its rows, is ErrDamaged; bytes of
// no format are ErrUnknown.
func TestABrokenPhotoshopDocumentFails(t *testing.T) {
	img := imagedecodetest.Gradient(20, 10)
	good := imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: 8, Compression: imagedecodetest.PSDRLE})
	if _, err := confined.Decode(good, 199); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a 200 pixel picture allowed 199 = %v, want ErrTooLarge", err)
	}
	if _, err := confined.Decode(good, 200); err != nil {
		t.Errorf("a 200 pixel picture allowed 200 = %v", err)
	}
	damage := func(at int, b byte) []byte {
		d := append([]byte(nil), good...)
		d[at] = b
		return d
	}
	for name, data := range map[string][]byte{
		"cut short":   good[:len(good)-5],
		"version 3":   damage(5, 3),
		"depth 7":     damage(23, 7),
		"no channels": damage(13, 0),
		"header only": good[:26],
		"a row count": damage(59, 0x7f),
	} {
		if _, err := confined.Decode(data, 1<<20); !errors.Is(err, confined.ErrDamaged) {
			t.Errorf("%s = %v, want ErrDamaged", name, err)
		}
	}
	if _, err := confined.Decode([]byte("\x89PNG"), 1<<20); !errors.Is(err, confined.ErrUnknown) {
		t.Errorf("a PNG = %v, want ErrUnknown", err)
	}
	if !confined.Is(good) || confined.Is([]byte("8BP")) {
		t.Error("a Photoshop document's head is not told")
	}
}

func FuzzPSD(f *testing.F) {
	img := imagedecodetest.Gradient(5, 3)
	for _, o := range []imagedecodetest.PSDOptions{
		{Mode: imagedecodetest.PSDRGB, Depth: 8, Compression: imagedecodetest.PSDRLE, Alpha: true},
		{Mode: imagedecodetest.PSDCMYK, Depth: 16, Compression: imagedecodetest.PSDPredicted, Big: true},
		{Mode: imagedecodetest.PSDIndexed, Depth: 8, Compression: imagedecodetest.PSDZIP},
		{Mode: imagedecodetest.PSDBitmap, Depth: 1, Compression: imagedecodetest.PSDRaw},
		{Mode: imagedecodetest.PSDCMYK, Depth: 8, Compression: imagedecodetest.PSDRaw, Profile: icctest.Profile("CMYK", "Lab ", icctest.Tag{Sig: "A2B0", Body: icctest.Table{Inputs: 4, Grid: 2, Entries: 2, Points: func(in []float64) [3]float64 { return [3]float64{in[0], 0.5, 0.5} }}.Lut8()})},
	} {
		f.Add(imagedecodetest.PSD(img, o))
	}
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
