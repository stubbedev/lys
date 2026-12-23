package gpu

import (
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/render"
)

// restBytes bounds what a device holds besides its targets after a frame
// of shapes, and trimmedBytes after a Trim.
const (
	restBytes    = 4 * stagingMin
	trimmedBytes = 2 * stagingMin
)

var unscaled = render.DeviceScale{Num: 1, Denom: 1}

// renderFrame renders what paint draws onto tg and waits for it, returning
// what the frame did and the surfaces it made.
func renderFrame(t *testing.T, d *Device, tg *Target, paint func(cv *render.Canvas)) (FrameStats, uint64) {
	t.Helper()
	size := tg.Size()
	rec := render.NewRecorder(size.X, size.Y, unscaled)
	defer rec.Recording().End()
	paint(rec)
	before := d.surfacesMade.Load()
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	return d.LastFrameStats(), d.surfacesMade.Load() - before
}

func trim(t *testing.T, d *Device) {
	t.Helper()
	if err := d.Trim(); err != nil {
		t.Fatal(err)
	}
}

func paintShapes(cv *render.Canvas) {
	cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
	cv.RoundedRect(render.Rect{X: 5, Y: 5, W: 100, H: 50}, 4, render.RGB(200, 40, 50))
}

// paintSprite draws a w x h image without an identity at (x, y), which
// the CPU rasterizes into a sprite.
func paintSprite(cv *render.Canvas, x, y, w, h int) {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for py := range h {
		for px := range w {
			img.SetRGBA(px, py, color.RGBA{R: uint8(px), G: uint8(py), B: uint8(x + y), A: 255})
		}
	}
	cv.DrawImageDevice(img, x, y)
}

func paintBlurred(cv *render.Canvas, area render.Rect, amount float64) {
	var fl render.Filters
	fl.Append(render.FilterOp{Kind: render.FilterBlur, Amount: amount})
	l := cv.ScratchLayer(area)
	l.Canvas().RoundedRect(area, 9, render.RGBA(40, 90, 200, 255))
	render.ApplyFilters(l, area, &fl, render.FilterShape{})
	cv.DrawLayer(l, area, render.BlendNormal)
	l.Release()
}

func side(s *surface) image.Point {
	if s == nil {
		return image.Point{}
	}
	return image.Pt(s.w, s.h)
}

func TestAFrameMakesOnlyTheWorkingSurfacesItsDrawsNeed(t *testing.T) {
	const w, h = 1280, 800
	card := render.Rect{X: 40, Y: 60, W: 300, H: 200}
	reach := image.Pt(card.X+card.W, card.Y+card.H)
	for _, c := range []struct {
		name                          string
		paint                         func(cv *render.Canvas)
		page, filterTemp, filterTemp2 image.Point
	}{
		{name: "shapes", paint: paintShapes},
		{name: "a sprite", paint: func(cv *render.Canvas) { paintSprite(cv, 9, 9, 20, 20) }, page: image.Pt(spritePageMin, spritePageMin)},
		{name: "a sprite past the smallest page", paint: func(cv *render.Canvas) { paintSprite(cv, 9, 9, 700, 20) }, page: image.Pt(700, spritePageMin)},
		{name: "a blur", paint: func(cv *render.Canvas) { paintBlurred(cv, card, 1) }, filterTemp: reach, filterTemp2: reach},
		{name: "a blend", paint: func(cv *render.Canvas) {
			l := cv.ScratchLayer(card)
			l.Canvas().Clear(card, render.RGB(90, 90, 200))
			cv.DrawLayer(l, card, render.BlendMultiply)
			l.Release()
		}, filterTemp: reach},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := openDevice(t)
			tg := newTarget(t, d, w, h)
			renderFrame(t, d, tg, c.paint)
			if page, one, two := side(d.page), side(d.filterTemp), side(d.filterTemp2); page != c.page || one != c.filterTemp || two != c.filterTemp2 {
				t.Errorf("the sprite page is %v and the filter surfaces %v and %v, want %v, %v and %v", page, one, two, c.page, c.filterTemp, c.filterTemp2)
			}
			for i := range 20 {
				if st, made := renderFrame(t, d, tg, c.paint); made != 0 || st.MemoryAllocations != 0 || st.Segments != 1 {
					t.Fatalf("frame %d made %d surfaces and allocated %d times in %d segments, want none in one", i+1, made, st.MemoryAllocations, st.Segments)
				}
			}
		})
	}
}

func TestAFrameOfShapesHoldsItsTargetAndNoSurfaceItsSize(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 1920, 1080)
	before := d.MemoryBytes()
	renderFrame(t, d, tg, paintShapes)
	if got := d.MemoryBytes() - before; got > restBytes {
		t.Errorf("a frame of shapes raised the device memory held by %d bytes, want at most %d", got, restBytes)
	}
}

func TestSurfacesDrawnInTurnSettleOnTheirWorkingSurfaces(t *testing.T) {
	d := openDevice(t)
	bar, popover := newTarget(t, d, 1280, 40), newTarget(t, d, 300, 600)
	round := func() uint64 {
		var made uint64
		for _, tg := range []*Target{bar, popover} {
			size := tg.Size()
			_, n := renderFrame(t, d, tg, func(cv *render.Canvas) {
				paintBlurred(cv, render.Rect{W: size.X, H: size.Y}, 1)
				paintSprite(cv, 0, 0, size.X, size.Y)
			})
			made += n
		}
		return made
	}
	if round() == 0 {
		t.Fatal("the first round of a bar and a popover made no surface")
	}
	round()
	for i := range 10 {
		if n := round(); n != 0 {
			t.Fatalf("round %d of a bar and a popover drawn in turn made %d surfaces, want none", i+3, n)
		}
	}
}

func TestAWorkingSurfaceOutgrownMidFrameKeepsWhatWasDrawnThroughIt(t *testing.T) {
	d := openDevice(t)
	const w, h = 700, 500
	parity(t, d, w, h, unscaled, 3, func(cv *render.Canvas, _ int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		for i := range 5 {
			paintSprite(cv, 10+130*i, 10+60*i, 120, 120)
			paintBlurred(cv, render.Rect{X: 20 + 90*i, Y: 200 + 20*i, W: 60 + 40*i, H: 50 + 30*i}, float64(1+i))
		}
		paintSprite(cv, 0, 480, 700, 20)
	})
	if got := side(d.page); got.X < w || got.X > w*3/2 || got.Y > h*3/2 {
		t.Errorf("the sprite page grew to %v, want one as wide as the widest sprite, %d, and within half as much again of the %dx%d target", got, w, w, h)
	}
}

func TestSpritesPastATargetSizedPageFlushIt(t *testing.T) {
	d := openDevice(t)
	const w, h = 320, 300
	parity(t, d, w, h, unscaled, 2, func(cv *render.Canvas, _ int) {
		cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
		for i := range 4 {
			paintSprite(cv, 5*i, 5*i, 200, 200)
		}
	})
	if st := d.LastFrameStats(); st.Segments < 2 || st.MemoryAllocations != 0 {
		t.Errorf("sprites past the page took %d segments and %d allocations, want a flush and none", st.Segments, st.MemoryAllocations)
	}
	if got := side(d.page); got != image.Pt(w, h) {
		t.Errorf("the sprite page is %v, want the target's %dx%d", got, w, h)
	}
}

func TestACarryOntoItselfHoldsAsideOnlyWhatMoves(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 640, 400)
	runPass(t, d, tg, []image.Rectangle{{Max: tg.Size()}}, func(p *Pass) { slideScene(p, 640, 400, 0) })
	before := readTarget(t, tg)
	carry := func(r image.Rectangle) {
		t.Helper()
		p, err := d.Begin(tg, nil, Carry{From: tg, Rects: []image.Rectangle{r}, Offset: image.Pt(7, 0)})
		if err != nil {
			t.Fatal(err)
		}
		if err := p.End(); err != nil {
			t.Fatal(err)
		}
	}
	small, large := image.Rect(10, 10, 60, 40), image.Rect(80, 10, 200, 300)
	carry(small)
	if one, two := side(d.filterTemp), side(d.filterTemp2); one != small.Max || two != (image.Point{}) {
		t.Errorf("a carry of %v made filter surfaces %v and %v, want one of %v", small, one, two, small.Max)
	}
	carry(large)
	after := readTarget(t, tg)
	for _, r := range []image.Rectangle{small, large} {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				if got, want := after.RGBAAt(x, y), before.RGBAAt(x+7, y); got != want {
					t.Fatalf("(%d,%d) is %v after two carries in one batch, the second outgrowing the first's surface, want %v", x, y, got, want)
				}
			}
		}
	}
}

func TestTrimHandsBackTheWorkingSurfacesAndStaging(t *testing.T) {
	d := openDevice(t)
	const w, h = 640, 400
	tg := newTarget(t, d, w, h)
	target := d.MemoryBytes()
	paint := func(cv *render.Canvas) {
		paintShapes(cv)
		paintSprite(cv, 100, 100, 300, 280)
		paintBlurred(cv, render.Rect{W: w, H: h}, 3)
		var fl render.Filters
		fl.Append(render.FilterOp{Kind: render.FilterBrightness, Amount: 200})
		l := cv.ScratchLayer(render.Rect{W: w, H: h})
		l.Canvas().Clear(render.Rect{W: 300, H: 300}, render.RGBA(10, 20, 30, 255))
		render.ApplyFilters(l, render.Rect{W: w, H: h}, &fl, render.FilterShape{})
		cv.DrawLayer(l, render.Rect{W: w, H: h}, render.BlendNormal)
		l.Release()
	}
	tex, err := d.NewTexture(fourcc.ABGR8888, w, h)
	if err != nil {
		t.Fatal(err)
	}
	pix := make([]byte, w*h*4)
	upload := func() {
		t.Helper()
		if err := tex.Update(image.Rect(0, 0, w, h), w*4, pix); err != nil {
			t.Fatal(err)
		}
	}
	upload()
	_, first := renderFrame(t, d, tg, paint)
	want := readTarget(t, tg)
	if d.readback == nil || d.LastFrameStats().Readbacks == 0 || len(d.upload.mapped) <= stagingMin {
		t.Fatal("the frame and the upload left no readback or no large staging ring to trim")
	}
	tex.Close()
	waits := d.BlockingWaits()
	trim(t, d)
	if n := d.BlockingWaits() - waits; n != 0 {
		t.Errorf("a trim of an idle device waited for the GPU %d times", n)
	}
	if got := d.MemoryBytes() - target; got > trimmedBytes {
		t.Errorf("after Trim the device holds %d bytes past its target, want at most %d", got, trimmedBytes)
	}
	if _, again := renderFrame(t, d, tg, paint); again > first {
		t.Errorf("the first frame after a trim made %d surfaces, want no more than the %d of the first ever", again, first)
	}
	if got := readTarget(t, tg); string(got.Pix) != string(want.Pix) {
		t.Error("the frame after a trim draws other pixels")
	}
	if _, n := renderFrame(t, d, tg, paint); n != 0 {
		t.Errorf("the second frame after a trim made %d surfaces, want none", n)
	}
}

func TestTrimKeepsASmallStagingRing(t *testing.T) {
	d := openDevice(t)
	tex, err := d.NewTexture(fourcc.ABGR8888, 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	update := func() {
		t.Helper()
		if err := tex.Update(image.Rect(0, 0, 8, 8), 32, make([]byte, 8*8*4)); err != nil {
			t.Fatal(err)
		}
	}
	update()
	ring := d.upload
	trim(t, d)
	update()
	if d.upload != ring {
		t.Error("a trim replaced a staging ring of the smallest size")
	}
}
