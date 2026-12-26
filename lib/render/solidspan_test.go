package render

import (
	"fmt"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// The per-pixel loops solidSpan shortcuts, kept as the reference.

func refPaintGradient(c *Canvas, r Rect, radii Corners, g Gradient) {
	b, rc := c.devBox(r, radii)
	m, ok := g.mapping(b, c.scale.float32())
	if !ok {
		return
	}
	b32, rc32 := b.array(), rc
	sp := c.span(b)
	for y := sp.Y; y < sp.Y+sp.H; y++ {
		for x := sp.X; x < sp.X+sp.W; x++ {
			px, py := float32(x)+0.5, float32(y)+0.5
			cov := EdgeCoverage(BoxDistance(px, py, b32, rc32))
			if cov <= 0 {
				continue
			}
			s := newStopSampler(g.Stops, g.Extend)
			blendCovF(c, x, y, s.sample(m.At(px, py)), cov)
		}
	}
}

func refRoundedMask(l *Layer, r Rect, radii Corners, region Rect) {
	b, rc := DeviceBox(r, radii, l.cv.scale)
	for y := region.Y; y < region.Y+region.H; y++ {
		py := float32(y) + 0.5
		for x := region.X; x < region.X+region.W; x++ {
			cov := CoverageByte(EdgeCoverage(BoxDistance(float32(x)+0.5, py, b, rc)))
			if cov == 255 {
				continue
			}
			if cov == 0 {
				l.cv.set(x, y, 0)
				continue
			}
			l.cv.set(x, y, l.cv.get(x, y).Scale(cov))
		}
	}
}

type boxCase struct {
	r     Rect
	radii Corners
	scale DeviceScale
	clip  Rect
}

func boxCases() []boxCase {
	var cases []boxCase
	for _, sc := range []DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}, {Num: 5, Denom: 4}, {Num: 2, Denom: 1}} {
		for _, r := range []Rect{{X: 3, Y: 2, W: 40, H: 30}, {X: 0, Y: 0, W: 1, H: 1}, {X: 5, Y: 7, W: 2, H: 20}, {X: -4, Y: 3, W: 30, H: 3}} {
			for _, radii := range []Corners{{}, {TopLeft: 4, TopRight: 4, BottomRight: 4, BottomLeft: 4}, {TopLeft: 9, BottomRight: 2}, {TopLeft: 50, TopRight: 50, BottomRight: 50, BottomLeft: 50}} {
				for _, clip := range []Rect{{W: 100, H: 80}, {X: 10, Y: 9, W: 13, H: 11}} {
					cases = append(cases, boxCase{r: r, radii: radii, scale: sc, clip: clip})
				}
			}
		}
	}
	return cases
}

func (bc boxCase) canvas() *Canvas {
	const w, h = 100, 80
	c := NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, bc.scale)
	c.ClearDevice(c.Rect(), RGB(20, 30, 40))
	c.clip = bc.clip
	return c
}

func TestPaintGradientMatchesThePerPixelCoverage(t *testing.T) {
	grads := []Gradient{
		Linear(135, GradientStop{Pos: 0, Color: RGBA(200, 100, 20, 0)}, GradientStop{Pos: 1, Color: RGBA(200, 100, 20, 120)}),
		Radial(GradientStop{Pos: 0, Color: RGB(255, 0, 0)}, GradientStop{Pos: 0.5, Color: RGBA(0, 0, 255, 90)}, GradientStop{Pos: 1, Color: RGB(0, 255, 0)}),
		Conic(30, GradientStop{Pos: 0, Color: RGB(10, 200, 10)}, GradientStop{Pos: 1, Color: RGBA(10, 10, 200, 200)}),
	}
	for i, bc := range boxCases() {
		for j, g := range grads {
			for _, alpha := range []float64{1, 0.5} {
				got, want := bc.canvas(), bc.canvas()
				got.PushAlpha(alpha)
				want.PushAlpha(alpha)
				got.PaintGradient(bc.r, bc.radii, g)
				refPaintGradient(want, bc.r, bc.radii, g)
				assertSamePixels(t, fmt.Sprintf("case %d %+v gradient %d alpha %v", i, bc, j, alpha), got, want)
			}
		}
	}
}

func TestRoundedMaskMatchesThePerPixelCoverage(t *testing.T) {
	for i, bc := range boxCases() {
		mk := func() *Layer {
			c := bc.canvas()
			l := c.Layer(nil, c.Rect())
			l.cv.ClearDevice(l.cv.Rect(), RGBA(90, 160, 220, 200))
			l.cv.touched = 0
			return l
		}
		got, want := mk(), mk()
		got.applyRoundedMask(bc.r, bc.radii, bc.clip)
		refRoundedMask(want, bc.r, bc.radii, bc.clip)
		assertSamePixels(t, fmt.Sprintf("case %d %+v", i, bc), got.cv, want.cv)
	}
}

func TestSolidSpanStaysInsideTheFullCoverage(t *testing.T) {
	for i, bc := range boxCases() {
		b, rc := DeviceBox(bc.r, bc.radii, bc.scale)
		sp := bc.canvas().Rect()
		solid := solidSpan(b, rc, sp)
		for y := solid.Y; y < solid.Y+solid.H; y++ {
			for x := solid.X; x < solid.X+solid.W; x++ {
				if cov := EdgeCoverage(BoxDistance(float32(x)+0.5, float32(y)+0.5, b, rc)); cov != 1 {
					t.Fatalf("case %d %+v: (%d,%d) in the solid span %+v has coverage %v", i, bc, x, y, solid, cov)
				}
			}
		}
		square := bc.radii == Corners{} && bc.r.W > 2 && bc.r.H > 2 && bc.scale.Num == bc.scale.Denom
		if square && solid != sp.Intersect(bc.r) {
			t.Errorf("case %d: a square box's solid span is %+v, want all of it, %+v", i, solid, sp.Intersect(bc.r))
		}
	}
}

func TestSolidSpanOfABoxTooThinIsEmpty(t *testing.T) {
	b := [4]float32{4, 4, 7, 40}
	if got := solidSpan(b, [4]float32{2, 2, 2, 2}, Rect{W: 100, H: 100}); !got.Empty() {
		t.Errorf("a 3 px wide box with 2 px corners has the solid span %+v, want none", got)
	}
}

func TestAStopSamplerCarriedAcrossPixelsSamplesAsAFreshOne(t *testing.T) {
	stops := []GradientStop{
		{Pos: 0.1, Color: RGB(200, 0, 0)},
		{Pos: 0.3, Color: RGBA(0, 120, 0, 120)},
		{Pos: 0.3, Color: RGB(0, 0, 220)},
		{Pos: 0.3, Color: RGB(10, 10, 10)},
		{Pos: 0.7, Color: RGBA(90, 90, 0, 90)},
		{Pos: 0.9, Color: RGB(255, 255, 255)},
	}
	ts := []float32{-1, 0.1, 0.2, 0.3, 0.30001, 0.6, 0.95, 0.5, 0.3, 0.29, 0.05, 0.7, 0.9, 2.4, 0.31, -0.2}
	for i := range 400 {
		ts = append(ts, float32((i*37)%400)/300-0.2)
	}
	for _, ext := range []Extend{ExtendPad, ExtendRepeat, ExtendReflect} {
		carried := newStopSampler(stops, ext)
		for _, v := range ts {
			fresh := newStopSampler(stops, ext)
			if got, want := carried.sample(v), fresh.sample(v); got != want {
				t.Errorf("extend %d at %v: the carried sampler gives %#08x, a fresh one %#08x", ext, v, uint32(got), uint32(want))
			}
		}
	}
}

func TestPaintGradientVisitsEachPixelOnceAndAllocatesNothing(t *testing.T) {
	const w, h = 120, 90
	c := New(make([]byte, Stride(w)*h), Stride(w), w, h)
	g := Linear(45, GradientStop{Pos: 0, Color: RGB(200, 40, 40)}, GradientStop{Pos: 0.4, Color: RGB(40, 200, 40)}, GradientStop{Pos: 1, Color: RGBA(20, 20, 160, 200)})
	box := Rect{X: 10, Y: 5, W: 100, H: 80}
	if n := testbuild.AllocsPerRun(3, func() { c.PaintGradient(box, Corners{}, g) }); n != 0 {
		t.Errorf("a gradient allocated %v times", n)
	}
	c.touched = 0
	c.PaintGradient(box, Corners{}, g)
	if c.Touched() != box.W*box.H {
		t.Errorf("a %dx%d gradient wrote %d pixels", box.W, box.H, c.Touched())
	}
	c.touched = 0
	c.PushAlpha(0)
	c.PaintGradient(box, Corners{}, g)
	if c.Touched() != 0 {
		t.Errorf("a gradient at no opacity wrote %d pixels", c.Touched())
	}
}
