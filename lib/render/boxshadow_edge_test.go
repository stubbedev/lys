package render

import (
	"fmt"
	"math"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The tabulated blur edge is the Gaussian edge within a level of 255
// everywhere, and a plain antialiased edge for a blur under a pixel.
func TestTheTabulatedBlurEdgeIsTheGaussianOne(t *testing.T) {
	for _, sigma := range []float32{0.75, 2, 7.5, 24, 60} {
		e := newBlurEdge(sigma, 3*sigma)
		for d := -3*sigma - 4; d <= 3*sigma+4; d += 0.013 {
			want := float32(0.5 * gomath.Erfc(float64(d)/(float64(sigma)*math.Sqrt2)))
			if got := e.cov(d); math.Abs(float64(got-want)) > 0.5/255 {
				t.Fatalf("sigma %v at %v: %v, the Gaussian edge %v", sigma, d, got, want)
			}
		}
	}
	if e := newBlurEdge(0.4, 1.2); e.cov(0.2) != coverage(0.2) {
		t.Error("a blur under half a pixel is not the antialiased edge")
	}
}

// A box shadow's recorded bounds are its mask's span, worked out without
// building the mask, for outer and inset shadows, offsets, spreads and
// blurs at every scale.
func TestABoxShadowsBoundsAreItsMasksSpan(t *testing.T) {
	for _, num := range []int{120, 180, 240} {
		c := Canvas{num: num, denom: 120}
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
	boxShadows.counts()
	t.Cleanup(func() { boxShadows.counts() })
	rec := NewRecorder(400, 300, 180, 120)
	rec.BoxShadow(Rect{X: 40, Y: 30, W: 300, H: 200}, UniformCorners(16), BoxShadow{Y: 8, Blur: 32, Color: RGBA(0, 0, 0, 90)})
	l := rec.Recording()
	defer l.End()
	if hits, misses := boxShadows.counts(); hits+misses != 0 {
		t.Fatalf("recording the shadow looked its mask up %d times, want none", hits+misses)
	}
	l.Paint(New(make([]byte, Stride(600)*450), Stride(600), 600, 450))
	if _, misses := boxShadows.counts(); misses != 1 {
		t.Errorf("playing the shadow built %d masks, want 1", misses)
	}
}
