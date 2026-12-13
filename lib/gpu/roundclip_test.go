package gpu

import (
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// roundedScene draws calls of every kind the GPU draws natively or as
// sprites, overlapping and translucent, under a rounded clip whose
// corners each round by their own radius, then a fill after it.
func roundedScene(t *testing.T) func(cv *render.Canvas, _ int) {
	t.Helper()
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 7, 5))
	for y := range 5 {
		for x := range 7 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(30 * x), G: uint8(40 * y), B: 90, A: 255})
		}
	}
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	grad := render.Linear(30, render.GradientStop{Color: blue}, render.GradientStop{Pos: 1, Color: render.RGBA(240, 240, 60, 120)})
	path := &render.Path{}
	path.MoveTo(0, 2)
	path.CubeTo(30, -10, 50, 50, 64, 40)
	path.LineTo(3, 44)
	path.Close()
	return func(cv *render.Canvas, _ int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		prev := cv.PushClipRounded(render.Rect{X: 3, Y: 2, W: 56, H: 42}, render.Corners{TopLeft: 10, TopRight: 4, BottomRight: 13})
		cv.FillRect(render.Rect{W: 64, H: 48}, render.RGBA(90, 90, 90, 255))
		cv.DrawImageCover(img, render.Rect{W: 64, H: 30}, render.Corners{})
		cv.PaintGradient(render.Rect{W: 64, H: 48}, render.Corners{}, grad)
		cv.RoundedRect(render.Rect{X: 1, Y: 1, W: 60, H: 44}, 5, blue)
		cv.RoundedBorder(render.Rect{W: 64, H: 48}, render.UniformCorners(6), render.UniformInsets(3), blue)
		cv.Line(0, 0, 63, 47, 3, red)
		cv.Arc(10, 10, 12, 4, 0, 6.2, blue)
		cv.FillPath(path, render.RGBA(240, 200, 40, 140))
		cv.BoxShadow(render.Rect{X: 30, Y: 20, W: 30, H: 24}, render.UniformCorners(4), render.BoxShadow{Y: 3, Blur: 8, Spread: 6, Color: render.RGBA(0, 0, 0, 160)})
		face.DrawAligned(cv, "Wg", render.Rect{X: -3, Y: -4, W: 40, H: 30}, 24, render.RGBA(240, 240, 240, 255), render.AlignStart)
		a := cv.PushAlpha(0.6)
		cv.FillRect(render.Rect{X: 40, W: 24, H: 48}, red)
		cv.PopAlpha(a)
		cv.PopClipRounded(prev)
		cv.FillRect(render.Rect{X: 50, Y: 36, W: 14, H: 12}, render.RGBA(255, 255, 255, 200))
	}
}

// A rounded clip draws on the GPU what the CPU draws, byte for byte,
// at whole and fractional scales.
func TestRenderRoundedClipMatchesTheCPU(t *testing.T) {
	d := openDevice(t)
	scene := roundedScene(t)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, {Num: 3, Denom: 2}} {
		parity(t, d, 64*sc.Num/sc.Denom, 48*sc.Num/sc.Denom, sc, 1, scene)
	}
}

// Drawing under a rounded clip takes no render pass of its own: what
// the clip keeps draws into the target in the target's one pass.
func TestARoundedClipDrawsInTheTargetsPass(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 96, 72)
	rec := render.NewRecorder(96, 72, render.DeviceScale{Num: 3, Denom: 2})
	rec.Clear(rec.Rect(), render.RGBA(16, 18, 24, 255))
	prev := rec.PushClipRounded(render.Rect{X: 3, Y: 2, W: 56, H: 42}, render.UniformCorners(9))
	rec.FillRect(render.Rect{W: 64, H: 48}, render.RGBA(90, 90, 90, 255))
	rec.PaintGradient(render.Rect{W: 64, H: 48}, render.Corners{}, render.Linear(30, render.GradientStop{Color: render.RGBA(30, 90, 220, 180)}, render.GradientStop{Pos: 1, Color: render.RGBA(240, 240, 60, 120)}))
	rec.PopClipRounded(prev)
	rec.FillRect(render.Rect{X: 50, Y: 36, W: 14, H: 12}, render.RGBA(255, 255, 255, 200))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	if got := d.LastFrameStats().Passes; got != 1 {
		t.Errorf("a frame drawing under a rounded clip took %d render passes, want 1", got)
	}
}
