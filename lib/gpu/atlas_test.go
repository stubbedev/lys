package gpu

import (
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// stills are n distinct size x size stills.
func stills(n, size int) []render.StillImage {
	out := make([]render.StillImage, n)
	for i := range out {
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		for y := range size {
			for x := range size {
				img.SetRGBA(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 3), B: uint8(i * 17), A: 255})
			}
		}
		out[i] = render.NewStillImage(img)
	}
	return out
}

func paintStills(cv *render.Canvas, imgs []render.StillImage) {
	cv.Clear(cv.Rect(), render.RGBA(16, 18, 24, 255))
	columns := cv.Rect().W / imgs[0].Rect.Dx()
	for i, img := range imgs {
		cv.DrawImageDevice(img, i%columns*img.Rect.Dx(), i/columns*img.Rect.Dy())
	}
}

func pageBytes(side int, texels texelFormat) int { return side * side * texels.bytes }

func TestAWordAndAnIconTakeTheSmallestAtlasPages(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 640, 400)
	face, err := render.NewFixtureTypeface()
	if err != nil {
		t.Fatal(err)
	}
	word, icon := face.Shape("hello", 14), stills(1, 24)
	paint := func(cv *render.Canvas) {
		paintStills(cv, icon)
		word.Draw(cv, 40, 30, render.RGB(240, 240, 240))
	}
	before := d.MemoryBytes()
	if _, made := renderFrame(t, d, tg, paint); made != 3 {
		t.Errorf("the first word and icon made %d surfaces, want the two pages and the blank one", made)
	}
	want := pageBytes(atlasStart, maskTexels) + pageBytes(atlasStart, stillTexels)
	if held := d.MemoryBytes() - before; held < want || held > want+restBytes {
		t.Errorf("a word and an icon hold %d bytes, want the smallest pages' %d and at most %d more", held, want, restBytes)
	}
	for range 20 {
		if st, made := renderFrame(t, d, tg, paint); made != 0 || st.TextureUploads != 0 || st.MemoryAllocations != 0 {
			t.Fatalf("the same frame again made %d surfaces, uploaded %d rasters and allocated %d times", made, st.TextureUploads, st.MemoryAllocations)
		}
	}
}

func TestAnAtlasPageGrowsAndKeepsWhatItHeld(t *testing.T) {
	const size = 100
	imgs := stills(80, size)
	first, grown := imgs[:20], imgs
	d := openDevice(t)
	const w, h = 1000, 800
	parity(t, d, w, h, unscaled, 3, func(cv *render.Canvas, frame int) {
		if frame == 0 {
			paintStills(cv, first)
			return
		}
		paintStills(cv, grown)
	})
	if side := d.stills.page.w; side != 2*atlasStart {
		t.Errorf("80 stills of %d pixels are on a page of side %d, want %d", size, side, 2*atlasStart)
	}
	d.stills.drop(d)
	tg := newTarget(t, d, w, h)
	base := d.MemoryBytes()
	if st, made := renderFrame(t, d, tg, func(cv *render.Canvas) { paintStills(cv, first) }); st.TextureUploads != len(first) || made != 1 {
		t.Errorf("the first %d stills took %d uploads and %d pages", len(first), st.TextureUploads, made)
	}
	st, made := renderFrame(t, d, tg, func(cv *render.Canvas) { paintStills(cv, grown) })
	if want := len(grown) - len(first); st.TextureUploads != want || made != 1 || st.Segments != 1 {
		t.Errorf("growing the page took %d uploads, %d pages and %d segments, want the %d new stills', one and one", st.TextureUploads, made, st.Segments, want)
	}
	if st.Draws > 2 {
		t.Errorf("a frame that grew the page took %d draws, want the clear's and the stills'", st.Draws)
	}
	if held, want := d.MemoryBytes()-base, pageBytes(2*atlasStart, stillTexels); held > want+restBytes {
		t.Errorf("the grown page holds %d bytes, want %d with the old one gone", held, want)
	}
	if d.stills.evictions != 0 || d.stills.resets != 0 {
		t.Errorf("%d evictions and %d resets on a page that could grow", d.stills.evictions, d.stills.resets)
	}
}

func TestAnAtlasPageOutgrownBeforeItsFirstSubmissionCopiesNothing(t *testing.T) {
	d := openDevice(t)
	imgs := stills(130, 120)
	parity(t, d, 1920, 1080, unscaled, 2, func(cv *render.Canvas, _ int) { paintStills(cv, imgs) })
	if side := d.stills.page.w; side != atlasLimit {
		t.Errorf("130 stills of 120 pixels are on a page of side %d, want %d", side, atlasLimit)
	}
	if st := d.LastFrameStats(); st.TextureUploads != 0 || st.MemoryAllocations != 0 {
		t.Errorf("the frame after uploaded %d stills and allocated %d times", st.TextureUploads, st.MemoryAllocations)
	}
}

func TestARasterTheSmallestPageCannotHoldTakesOneThatDoes(t *testing.T) {
	a := newAtlas(maskTexels)
	for _, c := range []struct{ w, h, side int }{
		{1, 1, atlasStart}, {atlasStart, atlasStart, atlasStart}, {atlasStart + 1, 1, 2 * atlasStart}, {1, atlasStart + 1, 2 * atlasStart}, {atlasLimit, atlasLimit, atlasLimit},
	} {
		if side := a.sideFor(c.w, c.h); side != c.side {
			t.Errorf("a %dx%d raster takes a page of side %d, want %d", c.w, c.h, side, c.side)
		}
	}
}

func TestStillsThatComeAndGoDoNotGrowTheAtlas(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 640, 400)
	for range 30 {
		imgs := stills(3, 100)
		renderFrame(t, d, tg, func(cv *render.Canvas) { paintStills(cv, imgs) })
		for _, img := range imgs {
			d.Forget(img.ID)
		}
	}
	if side := d.stills.page.w; side != atlasStart {
		t.Errorf("stills forgotten as they left grew the page to %d, want %d", side, atlasStart)
	}
}

func TestATrimmedAtlasUploadsOnlyWhatTheNextFrameDraws(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 1000, 800)
	imgs := stills(80, 100)
	target := d.MemoryBytes()
	paint := func(cv *render.Canvas) { paintStills(cv, imgs) }
	renderFrame(t, d, tg, paint)
	want := readTarget(t, tg)
	trim(t, d)
	if held := d.MemoryBytes() - target; held > trimmedBytes {
		t.Errorf("a trimmed device holds %d bytes past its target, want at most %d", held, trimmedBytes)
	}
	st, made := renderFrame(t, d, tg, func(cv *render.Canvas) { cv.DrawImageDevice(imgs[0], 0, 0) })
	if st.TextureUploads != 1 || made != 1 || d.stills.page.w != atlasStart {
		t.Errorf("one still after a trim took %d uploads, %d pages and a side of %d, want one, one and %d", st.TextureUploads, made, d.stills.page.w, atlasStart)
	}
	if st, _ := renderFrame(t, d, tg, paint); st.TextureUploads != len(imgs)-1 {
		t.Errorf("the whole frame after it uploaded %d stills, want the other %d", st.TextureUploads, len(imgs)-1)
	}
	if got := readTarget(t, tg); string(got.Pix) != string(want.Pix) {
		t.Error("the frame after a trim draws other pixels")
	}
	if st, made := renderFrame(t, d, tg, paint); st.TextureUploads != 0 || made != 0 {
		t.Errorf("the frame after uploaded %d stills and made %d surfaces, want none", st.TextureUploads, made)
	}
}

func TestAFrameThatFailsAsItGrowsTheAtlasLosesNothingItHeld(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 1000, 800)
	imgs := stills(80, 100)
	whole := func(cv *render.Canvas) { paintStills(cv, imgs) }
	renderFrame(t, d, tg, whole)
	want := readTarget(t, tg)
	trim(t, d)
	renderFrame(t, d, tg, func(cv *render.Canvas) { paintStills(cv, imgs[:20]) })
	rec := render.NewRecorder(tg.s.w, tg.s.h, unscaled)
	defer rec.Recording().End()
	whole(rec)
	d.fault = vk.ErrorOutOfDeviceMemory
	if err := d.Render(rec.Recording(), tg); err == nil {
		t.Fatal("a frame vkQueueSubmit refuses succeeded")
	}
	renderFrame(t, d, tg, whole)
	if got := readTarget(t, tg); string(got.Pix) != string(want.Pix) {
		t.Error("the frame after a failed one draws other pixels")
	}
}
