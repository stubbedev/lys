package render

import (
	"bytes"
	"testing"
)

// A long box's shadow repeats its core's straight middle: painting it
// from the core raster matches building the whole box's raster pixel
// for pixel, and the raster no longer depends on the box's length, so
// a resize rebuilds nothing.
func TestBoxShadowStretchesItsCore(t *testing.T) {
	box := Rect{X: 60, Y: 50, W: 300, H: 180}
	pill := Rect{X: 60, Y: 50, W: 300, H: 40}
	radii := Corners{TopLeft: 12, TopRight: 6, BottomRight: 18, BottomLeft: 0}
	for _, tc := range []struct {
		name  string
		box   Rect
		radii Corners
		s     BoxShadow
	}{
		{"outer", box, radii, BoxShadow{X: 0, Y: 4, Blur: 12, Spread: 2, Color: RGBA(0, 0, 0, 120)}},
		{"offset", box, radii, BoxShadow{X: -6, Y: 9, Blur: 6, Color: RGBA(20, 0, 60, 200)}},
		{"inset", box, radii, BoxShadow{X: 2, Y: 3, Blur: 8, Spread: 1, Color: RGBA(0, 0, 0, 160), Inset: true}},
		{"pill", pill, UniformCorners(999), BoxShadow{Y: 4, Blur: 12, Spread: 2, Color: RGBA(0, 0, 0, 120)}},
		{"inset pill", pill, Corners{TopLeft: 999, BottomLeft: 999, TopRight: 30, BottomRight: 10}, BoxShadow{X: 2, Y: 3, Blur: 8, Color: RGBA(0, 0, 0, 160), Inset: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const w, h = 420, 300
			box, radii := tc.box, tc.radii
			got := New(make([]byte, Stride(w)*h), Stride(w), w, h)
			got.BoxShadow(box, radii, tc.s)

			want := New(make([]byte, Stride(w)*h), Stride(w), w, h)
			kw, kh, rc := shadowCore(box, radii, tc.s, DeviceScale{Num: 1, Denom: 1})
			ras := buildBoxShadow(box.W, box.H, rc, tc.s, DeviceScale{Num: 1, Denom: 1})
			for y := range ras.h {
				for x := range ras.w {
					px, py := box.X+ras.x0+x, box.Y+ras.y0+y
					if q := ras.cov[y*ras.w+x]; q != 0 && want.clip.Contains(px, py) {
						want.blend(px, py, tc.s.Color.Scale(q))
					}
				}
			}
			if !bytes.Equal(got.data, want.data) {
				t.Error("the stretched shadow differs from the whole box's")
			}
			if kw >= box.W || kh > box.H {
				t.Errorf("core %dx%d, want one narrower than the %dx%d box", kw, kh, box.W, box.H)
			}
		})
	}
}

func TestABoxShadowThatEndsBeforeTheMiddleOfItsBoxPaintsTheRest(t *testing.T) {
	box, col := Rect{X: 20, Y: 20, W: 12, H: 12}, RGBA(0, 0, 0, 255)
	for _, tc := range []struct {
		name string
		s    BoxShadow
		want Rect
	}{
		{"left", BoxShadow{X: -8, Spread: -2, Color: col}, Rect{X: 14, Y: 22, W: 6, H: 8}},
		{"right", BoxShadow{X: 8, Spread: -2, Color: col}, Rect{X: 32, Y: 22, W: 6, H: 8}},
		{"away", BoxShadow{X: -20, Spread: -2, Color: col}, Rect{X: 2, Y: 22, W: 8, H: 8}},
		{"nothing left of it", BoxShadow{X: -8, Spread: -6, Color: col}, Rect{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const side = 60
			cv := New(make([]byte, Stride(side)*side), Stride(side), side, side)
			cv.BoxShadow(box, Corners{}, tc.s)
			for y := range side {
				for x := range side {
					if got := cv.get(x, y) != 0; got != tc.want.Contains(x, y) {
						t.Fatalf("(%d, %d) is shaded %v, want the shadow at %v", x, y, got, tc.want)
					}
				}
			}
		})
	}
}

func TestABoxShadowCacheHoldsMoreThanThirtyTwoLiveMasks(t *testing.T) {
	box := Rect{W: 60, H: 40}
	shadow := func(blur int) BoxShadow { return BoxShadow{Y: 2, Blur: blur, Color: RGBA(0, 0, 0, 90)} }
	for blur := range 40 {
		BoxShadowMask(box, UniformCorners(6), shadow(blur), DeviceScale{Num: 1, Denom: 1})
	}
	boxShadows.TakeCounts()
	t.Cleanup(func() { boxShadows.TakeCounts() })
	for range 3 {
		for blur := range 40 {
			BoxShadowMask(box, UniformCorners(6), shadow(blur), DeviceScale{Num: 1, Denom: 1})
		}
	}
	if hits, misses := boxShadows.TakeCounts(); misses != 0 || hits != 120 {
		t.Errorf("40 live shadows in rotation: %d hits, %d misses, want every lookup a hit", hits, misses)
	}
}

func TestAPillWhoseWidthAnimatesBuildsOneMask(t *testing.T) {
	boxShadows.TakeCounts()
	t.Cleanup(func() { boxShadows.TakeCounts() })
	s := BoxShadow{Y: 3, Blur: 10, Color: RGBA(0, 0, 0, 90)}
	first, _, _, _ := BoxShadowMask(Rect{W: 300, H: 40}, UniformCorners(999), s, DeviceScale{Num: 3, Denom: 2})
	for frame := 1; frame < 60; frame++ {
		if m, _, _, _ := BoxShadowMask(Rect{W: 300 + frame*3, H: 40}, UniformCorners(999), s, DeviceScale{Num: 3, Denom: 2}); m != first {
			t.Fatalf("frame %d built its own mask", frame)
		}
	}
	if hits, misses := boxShadows.TakeCounts(); misses != 1 || hits != 59 {
		t.Errorf("60 frames of a widening pill: %d hits, %d misses, want one build", hits, misses)
	}
}

func TestABoxShadowsMaskChangesWithItsRadiusOrBlur(t *testing.T) {
	box := Rect{W: 300, H: 40}
	s := BoxShadow{Y: 3, Blur: 10, Color: RGBA(0, 0, 0, 90)}
	base, _, _, _ := BoxShadowMask(box, UniformCorners(12), s, DeviceScale{Num: 1, Denom: 1})
	boxShadows.TakeCounts()
	t.Cleanup(func() { boxShadows.TakeCounts() })
	blurred := s
	blurred.Blur++
	if m, _, _, _ := BoxShadowMask(box, UniformCorners(13), s, DeviceScale{Num: 1, Denom: 1}); m == base {
		t.Error("a changed radius reused the old mask")
	}
	if m, _, _, _ := BoxShadowMask(box, UniformCorners(12), blurred, DeviceScale{Num: 1, Denom: 1}); m == base {
		t.Error("a changed blur reused the old mask")
	}
	if _, misses := boxShadows.TakeCounts(); misses != 2 {
		t.Errorf("a changed radius and a changed blur built %d masks, want 2", misses)
	}
}
