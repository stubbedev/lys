package confined_test

import (
	"errors"
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/gomath"

	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// The camera a synthetic DNG is shot with: its XYZ to camera matrix
// under D65, and sRGB's linear RGB to XYZ (D65).
var (
	cameraMatrix = [9]float64{0.9, -0.3, -0.1, -0.4, 1.3, 0.1, -0.1, 0.2, 0.6}
	srgbToXYZ    = [9]float64{0.4124, 0.3576, 0.1805, 0.2126, 0.7152, 0.0722, 0.0193, 0.1192, 0.9505}
)

func apply3(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0]*v[0]) + float64(m[1]*v[1]) + float64(m[2]*v[2]),
		float64(m[3]*v[0]) + float64(m[4]*v[1]) + float64(m[5]*v[2]),
		float64(m[6]*v[0]) + float64(m[7]*v[1]) + float64(m[8]*v[2]),
	}
}

// scene is a smooth picture of linear sRGB light.
func scene(x, y, w, h int) [3]float64 {
	return [3]float64{0.05 + 0.6*float64(x)/float64(w), 0.1 + 0.5*float64(y)/float64(h), 0.4 - 0.3*float64(x+y)/float64(w+h)}
}

// sceneByte is a scene's light sRGB encoded.
func sceneByte(v float64) uint8 {
	v = min(max(v, 0), 1)
	if v <= 0.0031308 {
		return uint8(math.Round(float64(v * 12.92 * 255)))
	}
	return uint8(math.Round(float64((float64(1.055*gomath.Pow(v, 1/2.4)) - 0.055) * 255)))
}

// shot is a DNG of the scene as the camera records it under D65: each
// pixel's camera RGB (through a CFA of pattern, or all three where
// pattern is empty), the white half the white level above a black
// level of 256, of 12 bits; a baseline exposure of one stop brings it
// back.
func shot(w, h int, pattern string, o imagedecodetest.DNGOptions) imagedecodetest.DNGOptions {
	white := apply3(cameraMatrix, apply3(srgbToXYZ, [3]float64{1, 1, 1}))
	top := max(white[0], white[1], white[2])
	spp := 3
	if pattern != "" {
		spp = 1
	}
	o.W, o.H, o.Bits, o.CFA, o.Linear = w, h, 12, pattern, pattern == ""
	o.Black, o.White, o.BaselineExposure = 256, 4095, 1
	if o.ColorMatrix1 == nil {
		o.ColorMatrix1, o.Illuminant1 = cameraMatrix[:], 21
	}
	o.Neutral = []float64{white[0] / top, white[1] / top, white[2] / top}
	o.Samples = make([]uint16, w*h*spp)
	side := 2
	if len(pattern) == 36 {
		side = 6
	}
	for y := range h {
		for x := range w {
			cam := apply3(cameraMatrix, apply3(srgbToXYZ, scene(x, y, w, h)))
			for c := range spp {
				channel := c
				if pattern != "" {
					channel = map[byte]int{'R': 0, 'G': 1, 'B': 2}[pattern[(y%side)*side+x%side]]
				}
				o.Samples[(y*w+x)*spp+c] = uint16(math.Round(256 + float64(cam[channel]*0.5/top*(4095-256))))
			}
		}
	}
	return o
}

// developed checks a developed DNG against its scene, away from the
// edges, each channel within tol.
func developed(t *testing.T, name string, file []byte, w, h, tol int) image.Image {
	t.Helper()
	img, err := confined.Decode(file, 1<<20)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
		t.Fatalf("%s develops to %v, want %dx%d", name, b, w, h)
	}
	for y := 3; y < h-3; y++ {
		for x := 3; x < w-3; x++ {
			s := scene(x, y, w, h)
			got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			for i, v := range []uint8{got.R, got.G, got.B} {
				if d := int(v) - int(sceneByte(s[i])); d > tol || d < -tol {
					t.Fatalf("%s (%d, %d) is %v, want %d %d %d", name, x, y, got, sceneByte(s[0]), sceneByte(s[1]), sceneByte(s[2]))
				}
			}
		}
	}
	return img
}

// A DNG develops to the scene it recorded: its raw samples linearized,
// demosaiced (a Bayer pattern of any phase, an X-Trans one) or linear
// already, white balanced by its as-shot neutral, through its colour
// matrix to sRGB, its baseline exposure applied; stored as it is (12
// or 16 bits, strips or tiles) or as lossless JPEG.
func TestADNGDevelopsToItsScene(t *testing.T) {
	xtrans := "GGRGGBGGBGGRBRGRBGGGBGGRGGRGGBRBGBRG"
	for _, c := range []struct {
		name    string
		pattern string
		o       imagedecodetest.DNGOptions
		tol     int
	}{
		{"RGGB lossless", "RGGB", imagedecodetest.DNGOptions{Lossless: true}, 1},
		{"BGGR in strips", "BGGR", imagedecodetest.DNGOptions{}, 1},
		{"GRBG in tiles", "GRBG", imagedecodetest.DNGOptions{Tile: 16}, 1},
		{"GBRG lossless tiles", "GBRG", imagedecodetest.DNGOptions{Tile: 32, Lossless: true}, 1},
		{"X-Trans", xtrans, imagedecodetest.DNGOptions{}, 3},
		{"linear", "", imagedecodetest.DNGOptions{}, 1},
	} {
		developed(t, c.name, imagedecodetest.DNG(shot(64, 48, c.pattern, c.o)), 64, 48, c.tol)
	}
}

// A DNG's colour matrices are interpolated between their illuminants by
// the white's temperature: one calibrated under D65 alone renders a
// D65 shot as one matrix does, whatever the other (under illuminant A);
// a forward matrix renders it too.
func TestADNGsColourMatricesFollowTheWhite(t *testing.T) {
	other := []float64{1.2, -0.5, 0.1, -0.2, 1.1, 0.1, 0, 0.1, 0.5}
	developed(t, "two matrices", imagedecodetest.DNG(shot(64, 48, "RGGB", imagedecodetest.DNGOptions{
		ColorMatrix1: other, Illuminant1: 17, ColorMatrix2: cameraMatrix[:], Illuminant2: 21,
	})), 64, 48, 1)
	m := cameraMatrix
	cof := func(a, b, c, d int) float64 { return float64(m[a]*m[d]) - float64(m[b]*m[c]) }
	inv := [9]float64{cof(4, 5, 7, 8), -cof(1, 2, 7, 8), cof(1, 2, 4, 5), -cof(3, 5, 6, 8), cof(0, 2, 6, 8), -cof(0, 2, 3, 5), cof(3, 4, 6, 7), -cof(0, 1, 6, 7), cof(0, 1, 3, 4)}
	det := float64(m[0]*inv[0]) + float64(m[1]*inv[3]) + float64(m[2]*inv[6])
	white := apply3(cameraMatrix, apply3(srgbToXYZ, [3]float64{1, 1, 1}))
	d65ToD50 := [9]float64{1.0478112, 0.0228866, -0.0501270, 0.0295424, 0.9904844, -0.0170491, -0.0092345, 0.0150436, 0.7521316}
	var forward []float64
	for r := range 3 {
		for c := range 3 {
			v := 0.0
			for k := range 3 {
				v += float64(d65ToD50[3*r+k] * inv[3*k+c] / det)
			}
			forward = append(forward, float64(v*white[c]))
		}
	}
	developed(t, "forward matrix", imagedecodetest.DNG(shot(64, 48, "RGGB", imagedecodetest.DNGOptions{ForwardMatrix1: forward})), 64, 48, 1)
}

// A DNG's linearization table, active area and default crop apply, and
// its IFD0's orientation turns it.
func TestADNGIsLinearizedCroppedAndTurned(t *testing.T) {
	o := shot(64, 48, "RGGB", imagedecodetest.DNGOptions{})
	table := make([]float64, 4096)
	for i := range table {
		table[i] = float64(4095 - i)
	}
	for i, v := range o.Samples {
		o.Samples[i] = 4095 - v
	}
	o.Linearization = table
	developed(t, "linearized", imagedecodetest.DNG(o), 64, 48, 1)
	wide := shot(68, 50, "RGGB", imagedecodetest.DNGOptions{ActiveArea: []float64{2, 2, 50, 66}, DefaultCrop: []float64{4, 2, 40, 30}})
	img, err := confined.Decode(imagedecodetest.DNG(wide), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 40 || b.Dy() != 30 {
		t.Errorf("the cropped DNG is %v, want 40x30", b)
	}
	o = shot(64, 48, "RGGB", imagedecodetest.DNGOptions{Orientation: 6})
	img, err = confined.Decode(imagedecodetest.DNG(o), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 48 || b.Dy() != 64 {
		t.Errorf("the turned DNG is %v, want 48x64", b)
	}
}

// A DNG whose raw image is of a form it does not develop shows its
// preview; one damaged fails; one past the pixels allowed is too
// large.
func TestADNGItDoesNotDevelopShowsItsPreview(t *testing.T) {
	o := shot(16, 16, "RGGB", imagedecodetest.DNGOptions{Preview: imagedecodetest.JPEG(24, 16, color.NRGBA{200, 40, 40, 255})})
	o.Bits = 32
	img, err := confined.Decode(imagedecodetest.DNG(o), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 24 {
		t.Errorf("a DNG of 32-bit samples shows %v, want its 24x16 preview", b)
	}
	o = shot(16, 16, "RGGB", imagedecodetest.DNGOptions{})
	o.Black = 5000
	if _, err := confined.Decode(imagedecodetest.DNG(o), 1<<20); !errors.Is(err, confined.ErrDamaged) {
		t.Errorf("a black level above the white = %v, want ErrDamaged", err)
	}
	o = shot(16, 16, "RGGB", imagedecodetest.DNGOptions{})
	o.ColorMatrix1 = []float64{0, 0, 0, 0, 0, 0, 0, 0, 0}
	if _, err := confined.Decode(imagedecodetest.DNG(o), 1<<20); !errors.Is(err, confined.ErrDamaged) {
		t.Errorf("a colour matrix of no inverse = %v, want ErrDamaged", err)
	}
	if _, err := confined.Decode(imagedecodetest.DNG(shot(16, 16, "RGGB", imagedecodetest.DNGOptions{})), 255); !errors.Is(err, confined.ErrTooLarge) {
		t.Errorf("a DNG past the pixels allowed = %v, want ErrTooLarge", err)
	}
}

func FuzzDNG(f *testing.F) {
	f.Add(imagedecodetest.DNG(shot(8, 8, "RGGB", imagedecodetest.DNGOptions{Lossless: true})))
	f.Add(imagedecodetest.DNG(shot(8, 8, "GRBG", imagedecodetest.DNGOptions{Tile: 4})))
	f.Add(imagedecodetest.DNG(shot(8, 8, "", imagedecodetest.DNGOptions{})))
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
