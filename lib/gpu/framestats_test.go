package gpu

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// steadyFrame draws rects, text-sized images and a kept layer, the mix
// of a settled window's repaint.
func steadyFrame(rec *render.Canvas, img render.StillImage, kept *render.Layer) *render.Layer {
	rec.Clear(rec.Rect(), render.RGB(240, 240, 240))
	for i := range 6 {
		rec.FillRectDevice(render.Rect{X: 4 + i*20, Y: 4, W: 16, H: 16}, render.RGB(uint8(i*30), 80, 120))
		rec.DrawImageDevice(img, 4+i*20, 30)
	}
	region := render.Rect{X: 10, Y: 60, W: 80, H: 40}
	if !rec.ReuseLayer(kept, region) {
		kept = rec.Layer(kept, region)
		kept.Canvas().RoundedRect(region, 6, render.RGBA(20, 60, 200, 200))
	}
	rec.Composite(kept, region, render.Identity, 1)
	return kept
}

func TestASteadyFrameUploadsAndAllocatesNothing(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 160, 120)
	img := render.NewStillImage(image.NewRGBA(image.Rect(0, 0, 12, 12)))
	var kept *render.Layer
	var first, steady FrameStats
	for i := range 4 {
		rec := render.NewRecorder(160, 120, 1, 1)
		kept = steadyFrame(rec, img, kept)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if i == 0 {
			first = d.LastFrameStats()
		}
		steady = d.LastFrameStats()
	}
	if first.TextureUploads == 0 {
		t.Fatalf("the first frame uploaded no texture: %+v", first)
	}
	if steady.TextureUploads != 0 || steady.ImageBytes != 0 || steady.MaskBytes != 0 || steady.MemoryAllocations != 0 {
		t.Errorf("a frame repeating the last one uploaded or allocated: %+v", steady)
	}
	if steady.PipelineBinds > steady.Draws || steady.TextureBinds > 2*steady.Draws {
		t.Errorf("a frame binds more than its draws need: %+v", steady)
	}
	if steady.Passes != 1 {
		t.Errorf("a frame compositing a kept layer onto its target took %d render passes, want 1", steady.Passes)
	}
}

func TestALayerDrawnMidFrameRunsBeforeTheTargetsPass(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 160, 120)
	rec := render.NewRecorder(160, 120, 1, 1)
	rec.Clear(rec.Rect(), render.RGB(240, 240, 240))
	rec.FillRectDevice(render.Rect{X: 4, Y: 4, W: 40, H: 20}, render.RGB(200, 20, 20))
	region := render.Rect{X: 50, Y: 40, W: 60, H: 40}
	l := rec.ScratchLayer(region)
	l.Canvas().RoundedRect(region, 6, render.RGBA(20, 60, 200, 200))
	rec.DrawLayer(l, region, render.BlendNormal)
	l.Release()
	rec.FillRectDevice(render.Rect{X: 4, Y: 90, W: 40, H: 20}, render.RGB(20, 200, 20))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	got, err := tg.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	rec.Recording().End()
	if st := d.LastFrameStats(); st.Passes != 2 {
		t.Errorf("a frame drawing one layer between its target's draws took %d render passes, want 2: the layer's, then the target's", st.Passes)
	}
	buf := make([]byte, render.Stride(160)*120)
	want := render.New(buf, render.Stride(160), 160, 120)
	want.Clear(want.Rect(), render.RGB(240, 240, 240))
	want.FillRectDevice(render.Rect{X: 4, Y: 4, W: 40, H: 20}, render.RGB(200, 20, 20))
	wl := want.ScratchLayer(region)
	wl.Canvas().RoundedRect(region, 6, render.RGBA(20, 60, 200, 200))
	want.DrawLayer(wl, region, render.BlendNormal)
	wl.Release()
	want.FillRectDevice(render.Rect{X: 4, Y: 90, W: 40, H: 20}, render.RGB(20, 200, 20))
	for _, p := range []image.Point{{20, 10}, {80, 60}, {52, 42}, {20, 100}, {150, 110}} {
		g := got.RGBAAt(p.X, p.Y)
		w := render.ColorFromBytes(buf[p.Y*render.Stride(160)+p.X*4:]).Straight()
		for i, ch := range [4]uint8{g.R, g.G, g.B, g.A} {
			if d := int(ch) - int(w[i]); d > 1 || d < -1 {
				t.Errorf("(%d,%d) is %v on the GPU, %v on the CPU", p.X, p.Y, g, w)
				break
			}
		}
	}
}
