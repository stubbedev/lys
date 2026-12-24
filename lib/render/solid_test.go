package render

import (
	"math/rand/v2"
	"testing"
)

func (s Solid) each(f func(x, y int)) {
	for _, r := range [3]Rect{s.Wide, s.Square, s.Tall} {
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				f(x, y)
			}
		}
	}
}

func randomRadii(rng *rand.Rand, most int) Corners {
	return Corners{TopLeft: rng.IntN(most), TopRight: rng.IntN(most), BottomRight: rng.IntN(most), BottomLeft: rng.IntN(most)}
}

func TestSolidOfIsWhatEachShapeAllows(t *testing.T) {
	box := [4]float32{10, 20, 110, 100}
	for _, tc := range []struct {
		name string
		box  [4]float32
		rc   [4]float32
		want Solid
	}{
		{"square corners", box, [4]float32{}, Solid{Wide: Rect{10, 20, 100, 80}, Square: Rect{10, 20, 100, 80}, Tall: Rect{10, 20, 100, 80}}},
		{"edges between pixels", [4]float32{10.25, 20.75, 30.5, 40}, [4]float32{}, Solid{Wide: Rect{11, 21, 19, 19}, Square: Rect{11, 21, 19, 19}, Tall: Rect{11, 21, 19, 19}}},
		{"round corners", box, [4]float32{20, 20, 20, 20}, Solid{Wide: Rect{10, 40, 100, 40}, Square: Rect{16, 26, 88, 68}, Tall: Rect{30, 20, 60, 80}}},
		{"one round corner", box, [4]float32{0, 20, 0, 0}, Solid{Wide: Rect{10, 40, 100, 60}, Square: Rect{10, 26, 94, 74}, Tall: Rect{10, 20, 80, 80}}},
		{"a circle", [4]float32{0, 0, 40, 40}, [4]float32{20, 20, 20, 20}, Solid{Square: Rect{6, 6, 28, 28}}},
		{"turned inside out", [4]float32{30, 0, 10, 40}, [4]float32{}, Solid{}},
	} {
		if got := SolidOf(tc.box, tc.rc); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestSolidOfHoldsOnlyPixelsCoveredWhole(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 400 {
		num := 90 + rng.IntN(200)
		box, rc := DeviceBox(Rect{X: rng.IntN(20), Y: rng.IntN(20), W: rng.IntN(70), H: rng.IntN(70)}, randomRadii(rng, 50), FractionalScale(num))
		for i := range box {
			box[i] += rng.Float32()
		}
		SolidOf(box, rc).each(func(x, y int) {
			if cov := CoverageByte(EdgeCoverage(BoxDistance(float32(x)+0.5, float32(y)+0.5, box, rc))); cov != 255 {
				t.Fatalf("box %v radii %v: the solid pixel (%d,%d) is covered %d/255", box, rc, x, y, cov)
			}
		})
	}
}

// What a border or a shadow is said to leave untouched is untouched on the
// CPU, whatever its radii, widths, offsets and scale, and a box larger than
// both has such a part.
func TestNothingPaintsInAHollow(t *testing.T) {
	const w, h = 330, 300
	rng := rand.New(rand.NewPCG(3, 4))
	buf := make([]byte, Stride(w)*h)
	white := RGB(255, 255, 255)
	check := func(name string, hollow Solid, sc DeviceScale, paint func(cv *Canvas)) int {
		t.Helper()
		clear(buf)
		paint(NewScaled(buf, Stride(w), w, h, sc))
		n := 0
		hollow.each(func(x, y int) {
			n++
			if x >= 0 && y >= 0 && x < w && y < h && ColorFromBytes(buf[y*Stride(w)+x*4:]) != 0 {
				t.Fatalf("%s painted (%d,%d) in its hollow %+v", name, x, y, hollow)
			}
		})
		return n
	}
	for i := range 300 {
		sc := FractionalScale(90 + rng.IntN(170))
		r := Rect{X: 20 + rng.IntN(20), Y: 20 + rng.IntN(20), W: 26 + rng.IntN(65), H: 26 + rng.IntN(65)}
		if i%10 == 0 {
			r.W, r.H = 100, 90
		}
		radii := randomRadii(rng, 30)
		large := r.W == 100

		in := Insets{Top: rng.IntN(5), Right: rng.IntN(5), Bottom: rng.IntN(5), Left: rng.IntN(5)}
		_, _, inner, iradii, _ := BorderRing(r, radii, in, sc)
		if n := check("a border", SolidOf(inner, iradii), sc, func(cv *Canvas) { cv.RoundedBorder(r, radii, in, white) }); large && n == 0 {
			t.Errorf("a border %+v around %+v has no hollow", in, r)
		}

		radius, blur := rng.IntN(20), 1+rng.IntN(20)
		if n := check("a shadow", RectShadowHollow(r, radius, sc), sc, func(cv *Canvas) { cv.Shadow(r, radius, blur, white) }); large && n == 0 {
			t.Errorf("a shadow around %+v has no hollow", r)
		}

		sh := BoxShadow{X: rng.IntN(13) - 6, Y: rng.IntN(13) - 6, Blur: rng.IntN(16), Spread: rng.IntN(13) - 6, Color: white, Inset: i%2 == 0}
		if n := check("a box shadow", BoxShadowHollow(r, radii, sh, sc), sc, func(cv *Canvas) { cv.BoxShadow(r, radii, sh) }); large && n == 0 {
			t.Errorf("a box shadow %+v around %+v has no hollow", sh, r)
		}
	}
}

func TestAnInsetShadowWhoseBlurMeetsHasNoHollow(t *testing.T) {
	sh := BoxShadow{Blur: 30, Color: RGB(0, 0, 0), Inset: true}
	if got := BoxShadowHollow(Rect{W: 60, H: 200}, Corners{}, sh, DeviceScale{Num: 1, Denom: 1}); got != (Solid{}) {
		t.Errorf("a blur reaching the middle leaves %+v untouched", got)
	}
}
