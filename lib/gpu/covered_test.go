package gpu

import (
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
)

func TestRenderFramesWhoseFillsCoverOneAnotherMatchTheCPU(t *testing.T) {
	d := openDevice(t)
	for _, sc := range []render.DeviceScale{{Num: 1, Denom: 1}, render.FractionalScale(150)} {
		parity(t, d, 120*sc.Num/sc.Denom, 90*sc.Num/sc.Denom, sc, 40, func(cv *render.Canvas, frame int) {
			gputest.PaintCovered(cv, uint64(frame))
		})
	}
}

func TestWhatAWindowStacksIsDrawnWhereItShows(t *testing.T) {
	d := openDevice(t)
	const w, h = 400, 300
	tg := newTarget(t, d, w, h)
	white, grey, ink := render.RGB(255, 255, 255), render.RGB(240, 240, 240), render.RGB(20, 20, 20)
	marks := func(cv *render.Canvas, r render.Rect) {
		for i := range 10 {
			cv.RoundedRect(render.Rect{X: r.X + 10 + i*20, Y: r.Y + 10, W: 16, H: 12}, 3, ink)
		}
	}
	window, card, row := render.Rect{W: w, H: h}, render.Rect{X: 20, Y: 20, W: 360, H: 260}, render.Rect{X: 40, Y: 60, W: 320, H: 40}
	stack := func(fill render.Color) func(cv *render.Canvas) {
		return func(cv *render.Canvas) {
			cv.FillRect(window, grey)
			marks(cv, card)
			cv.RoundedRectCorners(card, render.UniformCorners(12), fill)
			marks(cv, row)
			cv.FillRect(row, fill)
			marks(cv, row)
		}
	}
	for _, tc := range []struct {
		name          string
		paint         func(cv *render.Canvas)
		drawn, pixels int
	}{
		{"opaque", stack(white), 3 + 10, w*h + 360*260 + 320*40 + 10*16*12},
		{"translucent", stack(render.RGBA(255, 255, 255, 250)), 3 + 30, w*h + 360*260 + 320*40 + 30*16*12},
	} {
		rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		tc.paint(rec)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if st := d.LastFrameStats(); st.Drawn != tc.drawn || st.ShadedPixels != tc.pixels {
			t.Errorf("%s: %d primitives over %d pixels, want %d over %d", tc.name, st.Drawn, st.ShadedPixels, tc.drawn, tc.pixels)
		}
	}
}

func TestABackdropBlurSeesWhatIsCoveredAfterIt(t *testing.T) {
	d := openDevice(t)
	const w, h = 80, 60
	tg := newTarget(t, d, w, h)
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	black, red := render.RGB(0, 0, 0), render.RGB(255, 0, 0)
	rec.Clear(rec.Rect(), black)
	mark, region := render.Rect{X: 30, Y: 20, W: 20, H: 20}, render.Rect{X: 15, Y: 5, W: 50, H: 50}
	rec.FillRect(mark, red)
	var blur render.Filters
	blur.Append(render.FilterOp{Kind: render.FilterBlur, Amount: 6})
	l := rec.ScratchSnapshot(region)
	render.ApplyFilters(l, region, &blur, render.FilterShape{Box: region})
	rec.DrawLayer(l, region, render.BlendNormal)
	l.Release()
	rec.FillRect(mark, black)
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	img := readTarget(t, tg)
	if got := img.RGBAAt(28, 30); got.R == 0 {
		t.Errorf("the blur beside the covered rect reads %v, without the red it blurred", got)
	}
	if got := img.RGBAAt(40, 30); got != (color.RGBA{A: 255}) {
		t.Errorf("the cover reads %v", got)
	}
}
