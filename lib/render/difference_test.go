package render

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// differingPair is two 200x120 layers alike but at the pixels set.
func differingPair(set ...[2]int) (*Canvas, *Layer, *Layer) {
	const w, h = 200, 120
	c := New(make([]byte, Stride(w)*h), Stride(w), w, h)
	a, b := c.Layer(nil, c.Rect()), c.Layer(nil, c.Rect())
	for _, l := range []*Layer{a, b} {
		l.Canvas().ClearDevice(l.Canvas().Rect(), RGB(240, 240, 240))
	}
	for _, p := range set {
		b.cv.set(p[0], p[1], RGBA(10, 20, 30, 200))
	}
	return c, a, b
}

func TestDifferencesCoverTheTilesWhereTheLayersDiffer(t *testing.T) {
	tests := []struct {
		name   string
		set    [][2]int
		region Rect
		want   []Rect
	}{
		{"alike", nil, Rect{W: 200, H: 120}, nil},
		{"one pixel", [][2]int{{40, 70}}, Rect{W: 200, H: 120}, []Rect{{X: 32, Y: 64, W: 32, H: 32}}},
		{"a run along a band", [][2]int{{100, 5}, {139, 5}}, Rect{W: 200, H: 120}, []Rect{{X: 96, Y: 0, W: 64, H: 32}}},
		{"down a column", [][2]int{{5, 5}, {5, 40}, {5, 70}, {5, 119}}, Rect{W: 200, H: 120}, []Rect{{X: 0, Y: 0, W: 32, H: 120}}},
		{"apart", [][2]int{{5, 5}, {199, 119}}, Rect{W: 200, H: 120}, []Rect{{X: 0, Y: 0, W: 32, H: 32}, {X: 192, Y: 96, W: 8, H: 24}}},
		{"outside the region", [][2]int{{5, 5}, {150, 100}}, Rect{X: 100, Y: 50, W: 100, H: 70}, []Rect{{X: 132, Y: 82, W: 32, H: 32}}},
	}
	for _, tt := range tests {
		_, a, b := differingPair(tt.set...)
		got, ok := a.Differences(b, tt.region, nil)
		if !ok || !slices.Equal(got, tt.want) {
			t.Errorf("%s: %v, %v, want %v", tt.name, got, ok, tt.want)
		}
	}
}

// Whatever the layers hold, the rects cover every pixel at which they
// differ, overlap nowhere, and hold only tiles where they differ.
func TestDifferencesCoverEveryDifferingPixelOnce(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 5))
	for range 20 {
		var set [][2]int
		for range r.IntN(40) {
			set = append(set, [2]int{r.IntN(200), r.IntN(120)})
		}
		c, a, b := differingPair(set...)
		got, ok := a.Differences(b, c.Rect(), nil)
		if !ok {
			t.Fatal("raster layers did not compare")
		}
		for y := range 120 {
			for x := range 200 {
				n := 0
				for _, g := range got {
					if g.Contains(x, y) {
						n++
					}
				}
				if a.cv.get(x, y) != b.cv.get(x, y) && n != 1 {
					t.Fatalf("differing pixel (%d,%d) is in %d of %v", x, y, n, got)
				}
				if n > 1 {
					t.Fatalf("pixel (%d,%d) is in %d of %v", x, y, n, got)
				}
			}
		}
		for _, g := range got {
			for ty := g.Y; ty < g.Y+g.H; ty += differenceTile {
				for tx := g.X; tx < g.X+g.W; tx += differenceTile {
					tile := Rect{X: tx, Y: ty, W: differenceTile, H: differenceTile}.Intersect(g)
					if !a.differsIn(b, tile) {
						t.Fatalf("%v holds tile %v, where the layers are alike", got, tile)
					}
				}
			}
		}
	}
}

func TestDifferencesOfRecordedLayersAreUnknown(t *testing.T) {
	rec := NewRecorder(64, 64, DeviceScale{Num: 120, Denom: 120})
	a, b := rec.Layer(nil, rec.Rect()), rec.Layer(nil, rec.Rect())
	if got, ok := a.Differences(b, rec.Rect(), nil); ok || got != nil {
		t.Errorf("recorded layers compared: %v, %v", got, ok)
	}
}

func TestUnmapRectCoversTheDevicePixels(t *testing.T) {
	r := rand.New(rand.NewPCG(9, 1))
	for _, num := range []int{120, 150, 180, 240} {
		c := NewScaled(make([]byte, Stride(8)*8), Stride(8), 8, 8, DeviceScale{Num: num, Denom: 120})
		for range 200 {
			dev := Rect{X: r.IntN(500) - 50, Y: r.IntN(500) - 50, W: 1 + r.IntN(300), H: 1 + r.IntN(300)}
			logical := c.UnmapRect(dev)
			if back := c.MapRect(logical); back.Intersect(dev) != dev {
				t.Fatalf("at %d/120 %v unmaps to %v, which maps to %v, not covering it", num, dev, logical, back)
			}
		}
	}
}
