package widget

import (
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
)

var oddOrigins = [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {7, 10}, {13, 3}}

func patternRGBA(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 3), G: uint8(y * 3), B: 0x40, A: 0xff})
		}
	}
	return img
}

func paintBoxAt(w Widget, paint func(cv *render.Canvas), x, y int) []byte {
	stride := render.Stride(gridCanvas)
	data := make([]byte, stride*gridCanvas)
	cv := render.NewScaled(data, stride, gridCanvas, gridCanvas, render.DeviceScale{Num: gridNum, Denom: gridDenom})
	cv.Clear(cv.Rect(), render.RGB(0, 0, 0))
	SizeWithin(w, Size{W: gridSide, H: gridSide})
	w.Arrange(render.Rect{X: x, Y: y, W: gridSide, H: gridSide})
	paint(cv)
	return data
}

func checkOneToOne(t *testing.T, what string, at [2]int, src *image.RGBA, data []byte) {
	t.Helper()
	ox, oy := at[0]*gridNum/gridDenom, at[1]*gridNum/gridDenom
	for _, p := range [][2]int{{0, 0}, {gridDev - 1, 0}, {0, gridDev - 1}, {gridDev - 1, gridDev - 1}, {31, 17}} {
		c := src.RGBAAt(p[0], p[1])
		if got := px(data, gridCanvas, ox+p[0], oy+p[1]); got != render.RGBA(c.R, c.G, c.B, c.A) {
			t.Errorf("%s at %v: device pixel %d,%d = %v, want source pixel %v one to one", what, at, ox+p[0], oy+p[1], got, p)
		}
	}
	if got := px(data, gridCanvas, ox+gridDev, oy+gridDev); got != render.RGB(0, 0, 0) {
		t.Errorf("%s at %v: the raster reached past its %d device px", what, at, gridDev)
	}
}

func TestADeviceSizedVideoFrameDrawsOneToOneAtAnyLogicalOrigin(t *testing.T) {
	for _, at := range oddOrigins {
		resetImageCache(t)
		src := patternRGBA(gridDev, gridDev)
		s := streamOf(t, src, 1)
		v := NewVideo(TextFace{Font: testFace(t), Px: 13}, s)
		pumpUntil(t, func() bool { return s.Frame().RGBA != nil })
		_, before := cacheStats()
		data := paintBoxAt(v, v.view.Paint, at[0], at[1])
		if _, misses := cacheStats(); misses != before {
			t.Errorf("at %v: a %d px frame in a %d px video at scale %d/%d resampled", at, gridDev, gridSide, gridNum, gridDenom)
		}
		checkOneToOne(t, "video", at, src, data)
	}
}

func TestAVideoFrameOfAnotherSizeStillResamples(t *testing.T) {
	for _, at := range [][2]int{{0, 0}, {1, 1}} {
		resetImageCache(t)
		s := streamOf(t, patternRGBA(gridDev+1, gridDev+1), 1)
		v := NewVideo(TextFace{Font: testFace(t), Px: 13}, s)
		pumpUntil(t, func() bool { return s.Frame().RGBA != nil })
		_, before := cacheStats()
		paintBoxAt(v, v.view.Paint, at[0], at[1])
		if _, misses := cacheStats(); misses != before+1 {
			t.Errorf("at %v: a %d px frame: misses %d -> %d, want one resample into the %d px box", at, gridDev+1, before, misses, gridDev)
		}
	}
}

func TestADeviceSizedCaptureDrawsOneToOneInTheEyedropper(t *testing.T) {
	for _, at := range oddOrigins {
		src := patternRGBA(gridDev, gridDev)
		s := NewScreenPick(src)
		data := paintBoxAt(s, s.Paint, at[0], at[1])
		if s.scaled.RGBA != nil {
			t.Errorf("at %v: a %d px capture in a %d px pick view at scale %d/%d resampled", at, gridDev, gridSide, gridNum, gridDenom)
		}
		checkOneToOne(t, "eyedropper", at, src, data)
	}
}

func TestACaptureOfAnotherSizeStillResamplesInTheEyedropper(t *testing.T) {
	for _, at := range [][2]int{{0, 0}, {1, 1}} {
		s := NewScreenPick(patternRGBA(gridDev+1, gridDev+1))
		paintBoxAt(s, s.Paint, at[0], at[1])
		if s.scaled.RGBA == nil || s.scaled.Rect.Dx() != gridDev {
			t.Errorf("at %v: a %d px capture did not resample into the %d px box", at, gridDev+1, gridDev)
		}
	}
}

func TestAFittedDeviceSizedPictureFillsTheImageViewBoxOneToOne(t *testing.T) {
	for _, at := range oddOrigins {
		resetImageCache(t)
		src := patternRGBA(gridDev, gridDev)
		v := NewImageView(src, exif.TopLeft)
		data := paintBoxAt(v, v.Paint, at[0], at[1])
		checkOneToOne(t, "image view", at, src, data)
	}
}

func TestAFittedLargerPictureStillFillsTheImageViewBox(t *testing.T) {
	for _, at := range [][2]int{{0, 0}, {1, 1}, {13, 3}} {
		resetImageCache(t)
		v := NewImageView(patternRGBA(2*gridDev, 2*gridDev), exif.TopLeft)
		data := paintBoxAt(v, v.Paint, at[0], at[1])
		ox, oy := at[0]*gridNum/gridDenom, at[1]*gridNum/gridDenom
		for _, p := range [][2]int{{0, 0}, {gridDev - 1, gridDev - 1}} {
			if got := px(data, gridCanvas, ox+p[0], oy+p[1]); got == render.RGB(0, 0, 0) {
				t.Errorf("at %v: device pixel %v of the box is empty, want the picture scaled into it", at, p)
			}
		}
		if got := px(data, gridCanvas, ox+gridDev, oy+gridDev); got != render.RGB(0, 0, 0) {
			t.Errorf("at %v: the picture reached past the %d px box", at, gridDev)
		}
	}
}
