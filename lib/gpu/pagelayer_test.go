package gpu

import (
	"runtime"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// A kept layer's surface is the size of the region it holds, wherever
// on the target that region stands, and draws and samples there as a
// target-sized one did: a kept layer moved, reused, composited and
// blended, beside a scratch layer filtered, matches the CPU, and at rest,
// the pool trimmed, the device holds the kept region's texels, not the
// target's.
func TestALayersSurfaceHoldsItsRegion(t *testing.T) {
	d := openDevice(t)
	const w, h = 200, 150
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	keptBy := map[bool]*render.Layer{}
	regions := []render.Rect{{X: 50, Y: 40, W: 60, H: 30}, {X: 50, Y: 40, W: 60, H: 30}, {X: 90, Y: 70, W: 80, H: 50}}
	parity(t, d, w, h, 1, 1, len(regions), func(cv *render.Canvas, frame int) {
		recorded := cv.Recording() != nil
		region := regions[frame]
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		kept := keptBy[recorded]
		if !cv.ReuseLayer(kept, region) {
			kept = cv.Layer(kept, region)
			keptBy[recorded] = kept
			kc := kept.Canvas()
			kc.Clear(kc.Rect(), render.RGBA(200, 200, 40, 120))
			kc.RoundedRect(render.Rect{X: region.X + 4, Y: region.Y + 4, W: region.W - 8, H: region.H - 8}, 6, red)
		}
		cv.Composite(kept, region, render.Translate(-30, 20), 1)
		cv.Composite(kept, region, render.Scale(1.2, 0.9).About(float64(region.X), float64(region.Y)), 0.7)
		cv.DrawLayer(kept, region, render.BlendMultiply)
		area := render.Rect{X: 10, Y: 100, W: 40, H: 30}
		a := cv.ScratchLayer(area)
		a.Canvas().FillRect(render.Rect{X: 14, Y: 104, W: 20, H: 14}, blue)
		var fl render.Filters
		fl.Append(render.FilterOp{Kind: render.FilterBlur, Amount: 2})
		render.ApplyFilters(a, area, &fl, render.FilterShape{})
		cv.DrawLayer(a, area, render.BlendNormal)
		a.Release()
	})
	if err := d.Trim(); err != nil {
		t.Fatal(err)
	}
	if got, limit := d.LayerBytes(), 4*w*h/4; got > limit {
		t.Errorf("at rest the kept layer of a %dx%d target holds %d bytes, want its region's, under a quarter of a target, %d", w, h, got, limit)
	}
}

// A kept layer freed hands its surface back by the next frame, not when
// a collection finds the layer.
func TestAFreedLayersSurfaceGoesByTheNextFrame(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 100, 80)
	rec := render.NewRecorder(100, 80, 1, 1)
	l := rec.Layer(nil, render.Rect{X: 10, Y: 10, W: 40, H: 30})
	rec.DrawLayer(l, render.Rect{X: 10, Y: 10, W: 40, H: 30}, render.BlendNormal)
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	held := d.LayerBytes()
	if held == 0 {
		t.Fatal("the kept layer holds no surface")
	}
	l.Free()
	rec.ResetRecorder(100, 80, 1, 1)
	rec.Clear(rec.Rect(), render.RGB(0, 0, 0))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	if got := d.LayerBytes(); got != 0 {
		t.Errorf("a frame after its layer was freed the device holds %d of its %d bytes", got, held)
	}
	runtime.KeepAlive(l)
}
