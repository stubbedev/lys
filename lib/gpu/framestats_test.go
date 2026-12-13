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
		rec := render.NewRecorder(160, 120, render.DeviceScale{Num: 1, Denom: 1})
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
	rec := render.NewRecorder(160, 120, render.DeviceScale{Num: 1, Denom: 1})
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

// groupsFrame paints n opacity groups at disjoint places into a page
// layer, each through one scratch layer reused, and composites the page:
// a settings page's buttons under a Stack switch.
func groupsFrame(cv *render.Canvas, n int) {
	cv.Clear(cv.Rect(), render.RGB(240, 240, 240))
	whole := cv.Rect()
	page := cv.Layer(nil, whole)
	pc := page.Canvas()
	pc.FillRectDevice(whole, render.RGB(250, 250, 252))
	for i := range n {
		r := render.Rect{X: 8 + (i%5)*60, Y: 8 + (i/5)*50, W: 50, H: 40}
		g := pc.ScratchLayer(r)
		g.Canvas().RoundedRect(r, 6, render.RGB(30, 90, uint8(200-i*10)))
		g.Canvas().FillRectDevice(render.Rect{X: r.X + 10, Y: r.Y + 15, W: 30, H: 10}, render.RGB(250, 250, 250))
		prev := pc.PushAlpha(0.6)
		pc.DrawLayer(g, r, render.BlendNormal)
		pc.PopAlpha(prev)
		g.Release()
	}
	cv.Composite(page, whole, render.Identity, 1)
	page.Free()
}

func TestOpacityGroupsInALayerTakeAConstantNumberOfPasses(t *testing.T) {
	d := openDevice(t)
	const w, h = 320, 120
	tg := newTarget(t, d, w, h)
	for _, n := range []int{1, 10} {
		rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		groupsFrame(rec, n)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		got, err := tg.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if st := d.LastFrameStats(); st.Passes > 3 {
			t.Errorf("%d opacity groups in a page layer took %d render passes, want the groups', the page's and the target's, 3", n, st.Passes)
		}
		buf := make([]byte, render.Stride(w)*h)
		groupsFrame(render.New(buf, render.Stride(w), w, h), n)
		for y := 0; y < h; y += 3 {
			for x := 0; x < w; x += 3 {
				g := got.RGBAAt(x, y)
				want := render.ColorFromBytes(buf[y*render.Stride(w)+x*4:]).Straight()
				for i, ch := range [4]uint8{g.R, g.G, g.B, g.A} {
					if d := int(ch) - int(want[i]); d > 1 || d < -1 {
						t.Fatalf("%d groups: (%d,%d) is %v on the GPU, %v on the CPU", n, x, y, g, want)
					}
				}
			}
		}
	}
}

// maskedFrame paints a picture into a scratch layer, masks it to a
// rounded rect and draws it back, as a settings preview's screen does.
func maskedFrame(cv *render.Canvas, keepUsing bool) {
	cv.Clear(cv.Rect(), render.RGB(240, 240, 240))
	r := render.Rect{X: 20, Y: 10, W: 120, H: 80}
	l := cv.ScratchLayer(r)
	l.Canvas().FillRectDevice(r, render.RGB(30, 120, 200))
	l.Canvas().FillRectDevice(render.Rect{X: 40, Y: 30, W: 60, H: 30}, render.RGBA(250, 200, 20, 200))
	var shape render.Path
	render.RoundedRectPath(&shape, r, render.UniformCorners(14))
	l.ApplyPathMask(&shape, r)
	cv.DrawLayer(l, r, render.BlendNormal)
	if keepUsing {
		cv.Composite(l, r, render.Translate(30, 20), 0.5)
	}
	l.Release()
}

func TestARoundedMaskDrawsWithItsLayerInOnePass(t *testing.T) {
	d := openDevice(t)
	const w, h = 200, 140
	tg := newTarget(t, d, w, h)
	for _, keep := range []bool{false, true} {
		rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
		maskedFrame(rec, keep)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		got, err := tg.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if st := d.LastFrameStats(); !keep && st.Passes != 2 {
			t.Errorf("a layer masked to a rounded rect and drawn back took %d render passes, want the layer's and the target's, 2", st.Passes)
		}
		buf := make([]byte, render.Stride(w)*h)
		maskedFrame(render.New(buf, render.Stride(w), w, h), keep)
		for y := range h {
			for x := range w {
				g := got.RGBAAt(x, y)
				want := render.ColorFromBytes(buf[y*render.Stride(w)+x*4:]).Straight()
				for i, ch := range [4]uint8{g.R, g.G, g.B, g.A} {
					if d := int(ch) - int(want[i]); d > 1 || d < -1 {
						t.Fatalf("keep %v: (%d,%d) is %v on the GPU, %v on the CPU", keep, x, y, g, want)
					}
				}
			}
		}
	}
}

// twoGroupsFrame draws two opacity groups through scratch layers at
// apart places, one after the other or one inside the other's life.
func twoGroupsFrame(cv *render.Canvas, nested bool) {
	cv.Clear(cv.Rect(), render.RGB(240, 240, 240))
	a, b := render.Rect{X: 10, Y: 10, W: 60, H: 40}, render.Rect{X: 100, Y: 70, W: 50, H: 30}
	la := cv.ScratchLayer(a)
	la.Canvas().RoundedRect(a, 8, render.RGB(200, 40, 40))
	if !nested {
		cv.DrawLayer(la, a, render.BlendNormal)
		la.Release()
	}
	lb := cv.ScratchLayer(b)
	lb.Canvas().RoundedRect(b, 6, render.RGB(40, 40, 200))
	prev := cv.PushAlpha(0.5)
	cv.DrawLayer(lb, b, render.BlendNormal)
	cv.PopAlpha(prev)
	lb.Release()
	if nested {
		cv.DrawLayer(la, a, render.BlendNormal)
		la.Release()
	}
}

func TestScratchLayersApartShareOneSurfaceAndPass(t *testing.T) {
	d := openDevice(t)
	const w, h = 180, 120
	tg := newTarget(t, d, w, h)
	for _, nested := range []bool{false, true} {
		for range 2 {
			rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
			twoGroupsFrame(rec, nested)
			if err := d.Render(rec.Recording(), tg); err != nil {
				t.Fatal(err)
			}
			rec.Recording().End()
		}
		got, err := tg.ReadPixels()
		if err != nil {
			t.Fatal(err)
		}
		if st := d.LastFrameStats(); st.Passes != 2 {
			t.Errorf("nested %v: two scratch layers apart took %d render passes, want one surface's and the target's, 2", nested, st.Passes)
		}
		buf := make([]byte, render.Stride(w)*h)
		twoGroupsFrame(render.New(buf, render.Stride(w), w, h), nested)
		for y := range h {
			for x := range w {
				g := got.RGBAAt(x, y)
				want := render.ColorFromBytes(buf[y*render.Stride(w)+x*4:]).Straight()
				for i, ch := range [4]uint8{g.R, g.G, g.B, g.A} {
					if d := int(ch) - int(want[i]); d > 1 || d < -1 {
						t.Fatalf("nested %v: (%d,%d) is %v on the GPU, %v on the CPU", nested, x, y, g, want)
					}
				}
			}
		}
	}
}

// icons are n distinct w x w icons.
func icons(t *testing.T, n, w int) []*render.Icon {
	t.Helper()
	out := make([]*render.Icon, n)
	for i := range out {
		src := image.NewRGBA(image.Rect(0, 0, w, w))
		for p := 0; p < len(src.Pix); p += 4 {
			src.Pix[p], src.Pix[p+1], src.Pix[p+2], src.Pix[p+3] = uint8(i*6), uint8(p), 90, 255
		}
		ic, err := render.IconFromImage(src, w, w)
		if err != nil {
			t.Fatal(err)
		}
		out[i] = ic
	}
	return out
}

// renderIcons renders a frame of ics in a grid onto tg and is its stats.
func renderIcons(t *testing.T, d *Device, tg *Target, ics []*render.Icon) FrameStats {
	t.Helper()
	rec := render.NewRecorder(tg.s.w, tg.s.h, render.DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	for i, ic := range ics {
		ic.Draw(rec, (i%8)*80, (i/8)*80)
	}
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	st := d.LastFrameStats()
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	return st
}

// Icons shown for the first time upload into the still atlas page,
// allocating nothing once it exists, and a frame of them draws in one
// call.
func TestNewIconsShareTheAtlasPage(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 640, 400)
	for range maxFrameBuffers {
		renderIcons(t, d, tg, icons(t, 40, 72))
	}
	fresh := icons(t, 40, 72)
	if st := renderIcons(t, d, tg, fresh); st.MemoryAllocations != 0 || st.TextureUploads != 40 {
		t.Errorf("40 new icons allocated %d times with %d uploads, want 0 and 40: %+v", st.MemoryAllocations, st.TextureUploads, st)
	}
	if st := renderIcons(t, d, tg, fresh); st.Draws != 1 || st.TextureUploads != 0 || st.MemoryAllocations != 0 {
		t.Errorf("40 icons drawn again took %d draws, %d uploads and %d allocations, want 1, 0 and 0: %+v", st.Draws, st.TextureUploads, st.MemoryAllocations, st)
	}
	if n := len(d.images.byImage); n != 0 {
		t.Errorf("%d icons got a texture of their own", n)
	}
}

// A still too big for the atlas gets a texture of its own.
func TestAStillPastTheAtlasCapGetsItsOwnTexture(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 640, 400)
	renderIcons(t, d, tg, icons(t, 1, 72))
	big := icons(t, 1, atlasStillMax+1)
	if st := renderIcons(t, d, tg, big); st.MemoryAllocations == 0 || st.TextureUploads != 1 {
		t.Errorf("a %d-pixel still allocated %d times with %d uploads, want its own texture", atlasStillMax+1, st.MemoryAllocations, st.TextureUploads)
	}
	if _, ok := d.images.byImage[rgbaTexels(big[0].Image()).key(big[0].Still().ID)]; !ok {
		t.Error("the big still has no texture of its own")
	}
	if len(d.stills.slots) != 1 {
		t.Errorf("the atlas holds %d stills, want only the small icon", len(d.stills.slots))
	}
}

// A retained canvas draws from a texture it keeps: the first frame
// uploads it whole, a frame of the unchanged canvas uploads nothing, and
// one after a draw uploads only the draw's rect; none rasterizes a
// sprite.
func TestARetainedCanvasUploadsOnlyItsDamage(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 200, 120)
	src := render.NewRetainedCanvas(120, 80, render.DeviceScale{Num: 1, Denom: 1})
	src.Draw(src.Rect(), func(cv *render.Canvas) { cv.FillRect(cv.Rect(), render.RGB(30, 90, 200)) })
	dirty := render.Rect{X: 10, Y: 12, W: 14, H: 9}
	var stats []FrameStats
	for frame := range 3 {
		if frame == 2 {
			src.Draw(dirty, func(cv *render.Canvas) { cv.FillRect(cv.Rect(), render.RGB(240, 200, 20)) })
		}
		rec := render.NewRecorder(200, 120, render.DeviceScale{Num: 1, Denom: 1})
		rec.Clear(rec.Rect(), render.RGB(16, 16, 16))
		rec.DrawRetained(src, 30, 20)
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		stats = append(stats, d.LastFrameStats())
	}
	for i, want := range []struct{ uploads, bytes int }{{1, 120 * 80 * 4}, {0, 0}, {1, dirty.W * dirty.H * 4}} {
		if st := stats[i]; st.SpritePixels != 0 || st.TextureUploads != want.uploads || st.ImageBytes != want.bytes {
			t.Errorf("frame %d rasterized %d sprite pixels and uploaded %d textures of %d bytes, want none, %d and %d", i, st.SpritePixels, st.TextureUploads, st.ImageBytes, want.uploads, want.bytes)
		}
	}
}

// Color glyphs draw from their rasters' textures, never rasterized as
// sprites, and a frame drawing them again uploads nothing.
func TestColorGlyphsDrawFromTheirTextures(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 400, 200)
	face := fixtureFont(t, "color/twemoji_smiley-glyf_colr_1.ttf")
	smiley := face.Shape("\U0001F601", 32)
	var first, again FrameStats
	for frame := range 2 {
		rec := render.NewRecorder(400, 200, render.DeviceScale{Num: 3, Denom: 2})
		for i := range 20 {
			smiley.Draw(rec, (i%5)*48, 30+(i/5)*40, render.RGB(20, 20, 20))
		}
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if frame == 0 {
			first = d.LastFrameStats()
		}
		again = d.LastFrameStats()
	}
	if first.SpritePixels != 0 || first.TextureUploads == 0 {
		t.Errorf("the first frame of 20 color glyphs rasterized %d sprite pixels with %d uploads, want none and their rasters'", first.SpritePixels, first.TextureUploads)
	}
	if again.SpritePixels != 0 || again.TextureUploads != 0 || again.Draws != 1 {
		t.Errorf("drawing 20 color glyphs again rasterized %d sprite pixels with %d uploads in %d draws, want 0, 0 and 1", again.SpritePixels, again.TextureUploads, again.Draws)
	}
}

// Black-and-white bitmap strikes draw from the mask atlas, never
// rasterized as sprites, and a frame drawing them again uploads nothing.
func TestBlackAndWhiteStrikesDrawFromTheMaskAtlas(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 400, 200)
	line := fixtureFont(t, "bitmap/mono-strike.otb").Shape("WoWoW", 18)
	var first, again FrameStats
	for frame := range 2 {
		rec := render.NewRecorder(400, 200, render.DeviceScale{Num: 3, Denom: 2})
		for i := range 20 {
			line.Draw(rec, (i%4)*60, 30+(i/4)*30, render.RGB(20, 20, 20))
		}
		if err := d.Render(rec.Recording(), tg); err != nil {
			t.Fatal(err)
		}
		rec.Recording().End()
		if frame == 0 {
			first = d.LastFrameStats()
		}
		again = d.LastFrameStats()
	}
	if first.SpritePixels != 0 || first.MaskBytes == 0 {
		t.Errorf("the first frame of 100 strike glyphs rasterized %d sprite pixels with %d mask bytes, want none and their masks'", first.SpritePixels, first.MaskBytes)
	}
	if again.SpritePixels != 0 || again.MaskBytes != 0 || again.TextureUploads != 0 {
		t.Errorf("drawing 100 strike glyphs again rasterized %d sprite pixels with %d mask bytes and %d uploads, want none", again.SpritePixels, again.MaskBytes, again.TextureUploads)
	}
}

// A text color change uploads again only the color glyphs that paint
// the text color: the smiley's raster stays, U+F0B00 of the COLR test
// font, painted in the foreground, renders anew.
func TestATextColorChangeUploadsOnlyForegroundGlyphs(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 200, 80)
	for _, tc := range []struct {
		font, text string
		uploads    int
	}{
		{"twemoji_smiley-glyf_colr_1.ttf", "\U0001F601", 0},
		{"test_glyphs-glyf_colr_1.ttf", "\U000F0B00", 1},
	} {
		shaped := fixtureFont(t, "color/"+tc.font).Shape(tc.text, 32)
		for _, col := range []render.Color{render.RGB(240, 240, 240), render.RGB(200, 30, 30)} {
			rec := render.NewRecorder(200, 80, render.DeviceScale{Num: 1, Denom: 1})
			shaped.Draw(rec, 10, 50, col)
			if err := d.Render(rec.Recording(), tg); err != nil {
				t.Fatal(err)
			}
			rec.Recording().End()
		}
		if st := d.LastFrameStats(); st.TextureUploads != tc.uploads || st.SpritePixels != 0 {
			t.Errorf("%s in a new text color uploaded %d rasters and %d sprite pixels, want %d and none", tc.font, st.TextureUploads, st.SpritePixels, tc.uploads)
		}
	}
}
