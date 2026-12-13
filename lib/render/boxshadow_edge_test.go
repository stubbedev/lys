package render

import (
	"fmt"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The tabulated blur edge is the Gaussian edge truncated at the reach
// within a level of 255 everywhere: full from the reach inside, nothing
// from the reach outside, and a plain antialiased edge for a blur under
// a pixel.
func TestTheTabulatedBlurEdgeIsTheTruncatedGaussianOne(t *testing.T) {
	for _, reach := range []float32{1.5, 4, 15, 48, 120} {
		e := newBlurEdge(reach)
		scale := float64(reach) / 2 * math.Sqrt2
		cut := 0.5 * gomath.Erfc(float64(reach)/scale)
		for d := -reach - 4; d <= reach+4; d += 0.013 {
			want := float32(min(1, max(0, (0.5*gomath.Erfc(float64(d)/scale)-cut)/(1-2*cut))))
			if d <= -reach {
				want = 1
			}
			if d >= reach {
				want = 0
			}
			if got := e.cov(d); math.Abs(float64(got-want)) > 0.5/255 {
				t.Fatalf("reach %v at %v: %v, the truncated Gaussian edge %v", reach, d, got, want)
			}
		}
		if e.cov(reach) != 0 || e.cov(reach-0.01) == 0 {
			t.Errorf("reach %v: the edge does not end at its reach", reach)
		}
		if e.cov(-reach) != 1 || e.cov(-reach+0.01) == 1 {
			t.Errorf("reach %v: the edge does not fill from its reach in", reach)
		}
	}
	if e := newBlurEdge(0.8); e.cov(0.2) != EdgeCoverage(0.2) {
		t.Error("a blur under half a pixel of sigma is not the antialiased edge")
	}
}

// A box shadow's recorded bounds are its mask's span, worked out without
// building the mask, for outer and inset shadows, offsets, spreads and
// blurs at every scale.
func TestABoxShadowsBoundsAreItsMasksSpan(t *testing.T) {
	for _, num := range []int{120, 180, 240} {
		c := Canvas{scale: DeviceScale{Num: num, Denom: 120}}
		for _, s := range []BoxShadow{
			{Y: 8, Blur: 32, Color: RGBA(0, 0, 0, 90)},
			{X: -3, Y: 2, Blur: 6, Spread: 4, Color: RGBA(0, 0, 0, 90)},
			{Blur: 0, Spread: 2, Color: RGBA(0, 0, 0, 90)},
			{X: 2, Y: 3, Blur: 10, Spread: -3, Inset: true, Color: RGBA(0, 0, 0, 90)},
		} {
			for _, r := range []Rect{{X: 10, Y: 20, W: 400, H: 300}, {X: 3, Y: 4, W: 18, H: 12}} {
				name := fmt.Sprintf("%d/120 %+v %v", num, s, r)
				_, _, _, _, full := c.boxShadowRaster(r, UniformCorners(12), s)
				if got := c.boxShadowSpan(r, UniformCorners(12), s); got != full {
					t.Errorf("%s: bounds %v, the mask spans %v", name, got, full)
				}
			}
		}
	}
}

// Recording a box shadow builds no mask: its bounds come from its
// geometry, and the mask is made when the List plays, once.
func TestRecordingABoxShadowBuildsNoMask(t *testing.T) {
	boxShadows.TakeCounts()
	t.Cleanup(func() { boxShadows.TakeCounts() })
	rec := NewRecorder(400, 300, DeviceScale{Num: 180, Denom: 120})
	rec.BoxShadow(Rect{X: 40, Y: 30, W: 300, H: 200}, UniformCorners(16), BoxShadow{Y: 8, Blur: 32, Color: RGBA(0, 0, 0, 90)})
	l := rec.Recording()
	defer l.End()
	if hits, misses := boxShadows.TakeCounts(); hits+misses != 0 {
		t.Fatalf("recording the shadow looked its mask up %d times, want none", hits+misses)
	}
	l.Raster(New(make([]byte, Stride(600)*450), Stride(600), 600, 450))
	if _, misses := boxShadows.TakeCounts(); misses != 1 {
		t.Errorf("playing the shadow built %d masks, want 1", misses)
	}
}
