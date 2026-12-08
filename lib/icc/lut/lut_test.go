package lut_test

import (
	"errors"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/icc/icctest"
	"github.com/stubbedev/lys/lib/icc/lut"
)

// xyzScale is the largest XYZ value a table's output encodes.
const xyzScale = 65535.0 / 32768

func labPoint(in []float64) [3]float64 {
	s := 0.0
	for _, v := range in {
		s += v
	}
	return [3]float64{1 - s/float64(len(in))*0.9, 0.5 + 0.2*(in[0]-in[len(in)-1]), 0.5 + 0.15*math.Sin(3*in[0]+2*in[len(in)/2])}
}

func xyzPoint(in []float64) [3]float64 {
	r, g, b := in[0], in[len(in)/2], in[len(in)-1]
	return [3]float64{(0.43*r + 0.38*g + 0.14*b) / xyzScale, (0.22*r + 0.72*g + 0.06*b) / xyzScale, (0.014*r + 0.097*g + 0.71*b*b) / xyzScale}
}

func cmykPoint(in []float64) [3]float64 {
	f := (1 - in[0]*0.8) * (1 - in[1]*0.7) * (1 - in[2]*0.3) * (1 - in[3]*0.9)
	return [3]float64{0.96 * f * (1 - 0.3*in[1]) / xyzScale, f / xyzScale, 0.82 * f * (1 - 0.6*in[2]) / xyzScale}
}

func a2b(space, pcs string, table []byte) []byte {
	return icctest.Profile(space, pcs, icctest.Tag{Sig: "A2B0", Body: table})
}

var (
	rgbIn  = [][]float32{{0, 0, 0}, {1, 1, 1}, {0.2, 0.5, 0.8}, {0.9, 0.1, 0.4}, {0.33, 0.66, 0.15}}
	cmykIn = [][]float32{{0, 0, 0, 0}, {1, 1, 1, 1}, {0.2, 0.5, 0.8, 0.1}, {0.9, 0.1, 0.4, 0.3}, {0.05, 0.7, 0.2, 0.6}}
	greyIn = [][]float32{{0}, {0.25}, {0.5}, {0.8}, {1}}
	affine = [12]float64{0.9, 0.1, 0, 0.05, 0.9, 0.05, 0, 0.1, 0.85, 0.01, -0.02, 0.03}
)

// Colours convert by every kind of table to where Little CMS 2.19.1
// puts them (transicc -t0 -c0 -n, perceptual, unoptimised, to Argyll's
// version 2 sRGB.icm): lut8, lut16 and lutAtoB, to Lab and XYZ, from
// one, three and four channels, through every element of an A-to-B
// table.
func TestTablesConvertAsLittleCMSDoes(t *testing.T) {
	g := icctest.Gamma
	for _, c := range []struct {
		name    string
		profile []byte
		in      [][]float32
		want    [][3]float64
	}{
		{"CMYK lut16 to Lab", a2b("CMYK", "Lab ", icctest.Table{Inputs: 4, Grid: 9, Entries: 256, In: func(x float64) float64 { return math.Pow(x, 0.8) }, Out: func(x float64) float64 { return math.Sqrt(x)*0.3 + 0.7*x }, Points: labPoint}.Lut16()), cmykIn, [][3]float64{
			{255, 244.685, 225.930}, {52.938, 32.708, 67.459}, {204.350, 140.121, 91.210}, {214.486, 120.381, 157.467}, {157.136, 163.681, 82.385},
		}},
		{"RGB lut8 to Lab", a2b("RGB ", "Lab ", icctest.Table{Inputs: 3, Grid: 17, In: func(x float64) float64 { return x * x }, Points: labPoint}.Lut8()), rgbIn, [][3]float64{
			{255, 255, 255}, {0, 29.413, 78.249}, {125.731, 192.054, 135.397}, {236.560, 148.891, 131.883}, {231.191, 202.537, 139.798},
		}},
		{"RGB lut16 to XYZ", a2b("RGB ", "XYZ ", icctest.Table{Inputs: 3, Grid: 11, Entries: 1024, Points: xyzPoint}.Lut16()), rgbIn, [][3]float64{
			{0, 0, 0}, {250.167, 255, 254.272}, {133.623, 188.062, 208.665}, {251.082, 87.794, 110.790}, {160.455, 212.926, 42.576},
		}},
		{"grey lut16 to Lab", a2b("GRAY", "Lab ", icctest.Table{Inputs: 1, Grid: 33, Entries: 4096, Points: func(in []float64) [3]float64 { return [3]float64{math.Pow(in[0], 0.7), 0.5, 0.5} }}.Lut16()), greyIn, [][3]float64{
			{0, 0, 0}, {89.521, 89.521, 89.521}, {149.257, 149.257, 149.257}, {214.681, 214.681, 214.681}, {255, 255, 255},
		}},
		{"RGB A-to-B of every element to Lab", a2b("RGB ", "Lab ", icctest.AToB{A: [][]byte{g(1.8), g(2.2), g(1.0)}, Sides: []int{5, 7, 9}, Precision: 2, Points: labPoint, M: [][]byte{g(1.2), icctest.Para(1, 2.0, 1.0, 0.0), g(0.9)}, Matrix: &affine, B: [][]byte{g(1), icctest.Sampled(64, math.Sqrt), g(1)}}.Tag(3)), rgbIn, [][3]float64{
			{252.101, 231.440, 232.202}, {0, 29.743, 64.214}, {90.996, 154.626, 114.257}, {179.420, 119.078, 96.949}, {198.323, 171.482, 125.389},
		}},
		{"CMYK A-to-B of a byte grid to XYZ", a2b("CMYK", "XYZ ", icctest.AToB{A: [][]byte{g(1), g(1.1), g(1), icctest.Para(2, 1.5, 1, 0, 0)}, Sides: []int{6, 6, 6, 6}, Precision: 1, Points: cmykPoint, B: [][]byte{g(1), g(1), g(1)}}.Tag(4)), cmykIn, [][3]float64{
			{251.759, 255, 254.623}, {0, 32.767, 0}, {154.685, 182.693, 117.887}, {126.599, 122.708, 105.619}, {101.549, 154.946, 133.969},
		}},
		{"RGB A-to-B of a matrix to XYZ", a2b("RGB ", "XYZ ", icctest.AToB{M: [][]byte{g(2.2), g(2.2), g(2.2)}, Matrix: &[12]float64{0.43 / xyzScale, 0.38 / xyzScale, 0.14 / xyzScale, 0.22 / xyzScale, 0.72 / xyzScale, 0.06 / xyzScale, 0.014 / xyzScale, 0.097 / xyzScale, 0.71 / xyzScale, 0, 0, 0}, B: [][]byte{g(1), g(1), g(1)}}.Tag(3)), rgbIn, [][3]float64{
			{0, 0, 0}, {250.163, 255, 254.276}, {38.654, 129.451, 204.704}, {228.580, 21.043, 101.953}, {78.654, 170.669, 32.591},
		}},
	} {
		tr, err := lut.Parse(c.profile)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if tr.Channels() != len(c.in[0]) {
			t.Errorf("%s: %d channels, want %d", c.name, tr.Channels(), len(c.in[0]))
		}
		for i, in := range c.in {
			r, g, b := tr.ToSRGB(in)
			for k, got := range []float32{r, g, b} {
				if d := math.Abs(float64(got*255) - c.want[i][k]); d > 0.15 {
					t.Errorf("%s %v: channel %d is %.3f, Little CMS %.3f", c.name, in, k, got*255, c.want[i][k])
				}
			}
		}
	}
}

// A profile without a table converts by its matrix and curves.
func TestAProfileWithoutATableConvertsByItsMatrix(t *testing.T) {
	s := icctest.SRGBColorants
	tr, err := lut.Parse(icctest.Profile("RGB ", "XYZ ", icctest.Shaper(s[0], s[1], s[2], icctest.SRGBCurve())...))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b := tr.ToSRGB([]float32{0.2, 0.5, 0.8}); math.Abs(float64(r)-0.2) > 0.002 || math.Abs(float64(g)-0.5) > 0.002 || math.Abs(float64(b)-0.8) > 0.002 {
		t.Errorf("sRGB 0.2 0.5 0.8 converts to %v %v %v", r, g, b)
	}
}

// Tables of a kind it does not convert by are ErrUnsupported, and ones
// whose bytes are wrong ErrDamaged.
func TestTablesItDoesNotConvertByAreRefused(t *testing.T) {
	rgb := icctest.Table{Inputs: 3, Grid: 3, Entries: 16, Points: labPoint}
	lut16 := rgb.Lut16()
	g1 := [][]byte{icctest.Gamma(1), icctest.Gamma(1), icctest.Gamma(1)}
	grid := func(sides []int, precision int) []byte {
		return icctest.AToB{A: g1, Sides: sides, Precision: precision, Points: labPoint, B: g1}.Tag(3)
	}
	set := func(b []byte, at int, v ...byte) []byte {
		out := append([]byte(nil), b...)
		copy(out[at:], v)
		return out
	}
	for _, c := range []struct {
		name    string
		profile []byte
		want    error
	}{
		{"a Lab device", a2b("Lab ", "XYZ ", lut16), lut.ErrUnsupported},
		{"a six-colour device", a2b("6CLR", "Lab ", lut16), lut.ErrUnsupported},
		{"a multi-process table", a2b("RGB ", "Lab ", append([]byte("mpet"), lut16[4:]...)), lut.ErrUnsupported},
		{"a grid past its bound", a2b("CMYK", "Lab ", icctest.Table{Inputs: 4, Grid: 255, Entries: 2}.LutHeaderOnly()), lut.ErrUnsupported},
		{"a CMYK device without a table", icctest.Profile("CMYK", "Lab "), lut.ErrUnsupported},
		{"a connection space of RGB", a2b("RGB ", "RGB ", lut16), lut.ErrDamaged},
		{"a table of four inputs for RGB", a2b("RGB ", "Lab ", set(lut16, 8, 4)), lut.ErrDamaged},
		{"a table of four outputs", a2b("RGB ", "Lab ", set(lut16, 9, 4)), lut.ErrDamaged},
		{"a grid of one point a side", a2b("RGB ", "Lab ", set(lut16, 10, 1)), lut.ErrDamaged},
		{"a lut16 of one entry a table", a2b("RGB ", "Lab ", set(lut16, 48, 0, 1)), lut.ErrDamaged},
		{"a lut16 cut short", a2b("RGB ", "Lab ", lut16[:len(lut16)-2]), lut.ErrDamaged},
		{"a lut8 cut short", a2b("RGB ", "Lab ", rgb.Lut8()[:300]), lut.ErrDamaged},
		{"a table of 10 bytes", a2b("RGB ", "Lab ", lut16[:10]), lut.ErrDamaged},
		{"an A-to-B without B curves", a2b("RGB ", "Lab ", set(grid([]int{2, 2, 2}, 2), 12, 0, 0, 0, 0)), lut.ErrDamaged},
		{"an A-to-B of A curves and no grid", a2b("RGB ", "Lab ", set(grid([]int{2, 2, 2}, 2), 24, 0, 0, 0, 0)), lut.ErrDamaged},
		{"an A-to-B element past its end", a2b("RGB ", "Lab ", set(grid([]int{2, 2, 2}, 2), 28, 0, 1, 0, 0)), lut.ErrDamaged},
		{"an A-to-B grid of one point a side", a2b("RGB ", "Lab ", grid([]int{2, 1, 2}, 2)), lut.ErrDamaged},
		{"an A-to-B grid of three bytes a value", a2b("RGB ", "Lab ", grid([]int{2, 2, 2}, 3)), lut.ErrDamaged},
		{"an A-to-B grid cut short", a2b("RGB ", "Lab ", grid([]int{9, 9, 9}, 2)[:200]), lut.ErrDamaged},
		{"an A-to-B curve of no type", a2b("RGB ", "Lab ", icctest.AToB{A: g1, Sides: []int{2, 2, 2}, Precision: 1, Points: labPoint, B: [][]byte{[]byte("text\x00\x00\x00\x00\x00\x00\x00\x00"), g1[0], g1[0]}}.Tag(3)), lut.ErrDamaged},
	} {
		if _, err := lut.Parse(c.profile); !errors.Is(err, c.want) {
			t.Errorf("%s: Parse is %v, want %v", c.name, err, c.want)
		}
	}
}

func FuzzParse(f *testing.F) {
	g1 := [][]byte{icctest.Gamma(1), icctest.Gamma(1), icctest.Gamma(1)}
	f.Add(a2b("CMYK", "Lab ", icctest.Table{Inputs: 4, Grid: 3, Entries: 4, Points: labPoint}.Lut16()))
	f.Add(a2b("RGB ", "XYZ ", icctest.Table{Inputs: 3, Grid: 3, Points: xyzPoint}.Lut8()))
	f.Add(a2b("RGB ", "Lab ", icctest.AToB{A: g1, Sides: []int{2, 3, 2}, Precision: 2, Points: labPoint, M: g1, Matrix: &affine, B: g1}.Tag(3)))
	f.Add(a2b("GRAY", "Lab ", icctest.Table{Inputs: 1, Grid: 4, Entries: 4, Points: labPoint}.Lut16()))
	f.Fuzz(func(t *testing.T, data []byte) {
		tr, err := lut.Parse(data)
		if err != nil {
			if !errors.Is(err, lut.ErrUnsupported) && !errors.Is(err, lut.ErrDamaged) {
				t.Fatalf("Parse failed with %v, neither unsupported nor damaged", err)
			}
			return
		}
		for _, in := range [][]float32{{0, 0, 0, 0}, {1, 1, 1, 1}, {0.3, 0.7, 0.1, 0.9}} {
			r, g, b := tr.ToSRGB(in[:tr.Channels()])
			for _, v := range []float32{r, g, b} {
				if !(v >= 0 && v <= 1) {
					t.Fatalf("a colour converts to %v, outside 0..1", v)
				}
			}
		}
	})
}
