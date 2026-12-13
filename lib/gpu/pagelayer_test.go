package gpu

import (
	"runtime"
	"testing"

	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
)

// A kept layer's surface is the size of the region it holds, wherever
// on the target that region stands, and draws and samples there as a
// target-sized one did: a kept layer moved, reused, composited and
// blended, beside a scratch layer filtered, matches the CPU, and at rest,
// the pool trimmed, the device holds the kept region's texels, not the
// target's. The scaled composite lands within the fixed-point sample's
// 1 per channel of the GPU's.
func TestALayersSurfaceHoldsItsRegion(t *testing.T) {
	d := openDevice(t)
	const w, h = 200, 150
	red, blue := render.RGBA(220, 40, 50, 255), render.RGBA(30, 90, 220, 180)
	keptBy := map[bool]*render.Layer{}
	regions := []render.Rect{{X: 50, Y: 40, W: 60, H: 30}, {X: 50, Y: 40, W: 60, H: 30}, {X: 90, Y: 70, W: 80, H: 50}}
	parityWithin(t, d, gputest.AxisSampleDiff, w, h, render.DeviceScale{Num: 1, Denom: 1}, len(regions), func(cv *render.Canvas, frame int) {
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
// a collection finds the layer: to the device's pool, which holds it for
// the next layer, and which Trim empties.
func TestAFreedLayersSurfaceGoesByTheNextFrame(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 100, 80)
	rec := render.NewRecorder(100, 80, render.DeviceScale{Num: 1, Denom: 1})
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
	rec.ResetRecorder(100, 80, render.DeviceScale{Num: 1, Denom: 1})
	rec.Clear(rec.Rect(), render.RGB(0, 0, 0))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	if n := len(d.freeKept); n != 1 {
		t.Errorf("a frame after its layer was freed the pool holds %d surfaces, want the layer's", n)
	}
	if err := d.Trim(); err != nil {
		t.Fatal(err)
	}
	if got := d.LayerBytes(); got != 0 {
		t.Errorf("after Trim the device holds %d of the freed layer's %d bytes", got, held)
	}
	runtime.KeepAlive(l)
}

// A page switch frees the layer of the page it leaves and makes one for
// the page it shows, as widget.Stack does: the new layer takes the
// surface the freed one left, so after the first a switch's frame
// allocates no device memory, and a scratch layer the frame draws over
// the whole target before it neither takes that surface nor drops it,
// allocating its own once. A layer far smaller than the surface the
// pool holds does not take it, which it would hold at many times its
// size for as long as it is kept, and allocates its own.
func TestASwitchsLayerTakesTheSurfaceTheLastOneLeft(t *testing.T) {
	d := openDevice(t)
	const w, h = 160, 120
	tg := newTarget(t, d, w, h)
	page := render.Rect{X: 20, W: w - 20, H: h}
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	var shown *render.Layer
	frame := func(region render.Rect, scratch bool) int {
		t.Helper()
		rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		if scratch {
			s := rec.ScratchLayer(rec.Rect())
			s.Canvas().FillRect(render.Rect{X: 4, Y: 4, W: 30, H: 20}, render.RGBA(200, 60, 40, 255))
			rec.DrawLayer(s, rec.Rect(), render.BlendNormal)
			s.Release()
		}
		if shown != nil {
			shown.Free()
		}
		shown = rec.Layer(nil, region)
		shown.Canvas().FillRect(region, render.RGBA(40, 120, 200, 255))
		rec.Composite(shown, region, render.Identity, 1)
		if err := d.AwaitRoom(); err != nil {
			t.Fatal(err)
		}
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		return d.LastFrameStats().MemoryAllocations
	}
	frame(page, false)
	for i := range 4 {
		if n := frame(page, false); n != 0 {
			t.Errorf("switch %d allocated device memory %d times, want none: the last page's surface", i, n)
		}
	}
	if n := frame(page, true); n != 1 {
		t.Errorf("the first switch drawing a scratch layer allocated device memory %d times, want once, the scratch layer's own", n)
	}
	for i := range 4 {
		if n := frame(page, true); n != 0 {
			t.Errorf("switch %d drawing a scratch layer allocated device memory %d times, want none", i, n)
		}
	}
	if n := frame(render.Rect{X: 20, W: 20, H: 20}, false); n != 1 {
		t.Errorf("a layer of a sixth of the pooled surface's width allocated device memory %d times, want its own surface, once", n)
	}
}

// Scratch layers and kept ones pool their surfaces apart: a frame
// making kept layers, a switch's first, takes no surface a scratch layer
// left, so the next frame's scratch layer finds its own and allocates
// no device memory.
func TestKeptLayersLeaveTheScratchSurfacesAlone(t *testing.T) {
	d := openDevice(t)
	const w, h = 160, 120
	tg := newTarget(t, d, w, h)
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	render1 := func() int {
		t.Helper()
		if err := d.AwaitRoom(); err != nil {
			t.Fatal(err)
		}
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		return d.LastFrameStats().MemoryAllocations
	}
	scratch := func() int {
		t.Helper()
		rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		s := rec.ScratchLayer(rec.Rect())
		s.Canvas().FillRect(render.Rect{X: 4, Y: 4, W: 30, H: 20}, render.RGBA(200, 60, 40, 255))
		rec.DrawLayer(s, rec.Rect(), render.BlendNormal)
		s.Release()
		return render1()
	}
	scratch()
	rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	page := render.Rect{X: 20, W: w - 20, H: h}
	var kept [2]*render.Layer
	for i := range kept {
		kept[i] = rec.Layer(nil, page)
		kept[i].Canvas().FillRect(page, render.RGBA(40, 120, 200, 255))
		rec.Composite(kept[i], page, render.Identity, 0.5)
	}
	render1()
	if n := scratch(); n != 0 {
		t.Errorf("a scratch layer after a frame of new kept layers allocated device memory %d times, want none: the surface the last scratch layer left", n)
	}
	runtime.KeepAlive(kept)
}
