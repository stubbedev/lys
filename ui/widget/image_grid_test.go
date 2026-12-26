package widget

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/imgcache"
)

const (
	gridNum    = 3
	gridDenom  = 2
	gridSide   = 48
	gridDev    = gridSide * gridNum / gridDenom
	gridCanvas = 160
)

func paintImageAt(t *testing.T, im *Image, x, y int) []byte {
	t.Helper()
	stride := render.Stride(gridCanvas)
	direct := make([]byte, stride*gridCanvas)
	draw := func(cv *render.Canvas) {
		cv.Clear(cv.Rect(), render.RGB(0, 0, 0))
		im.Paint(cv)
	}
	SizeWithin(im, Size{W: gridSide, H: gridSide})
	im.Arrange(render.Rect{X: x, Y: y, W: gridSide, H: gridSide})
	draw(render.NewScaled(direct, stride, gridCanvas, gridCanvas, render.DeviceScale{Num: gridNum, Denom: gridDenom}))
	rec := render.NewRecorder(gridCanvas, gridCanvas, render.DeviceScale{Num: gridNum, Denom: gridDenom})
	defer rec.Recording().End()
	draw(rec)
	replayed := make([]byte, stride*gridCanvas)
	rec.Recording().Raster(render.NewScaled(replayed, stride, gridCanvas, gridCanvas, render.DeviceScale{Num: gridNum, Denom: gridDenom}))
	if !bytes.Equal(direct, replayed) {
		t.Fatalf("image at %d,%d: the recorded paint, replayed, differs from painting directly", x, y)
	}
	return direct
}

func TestADeviceSizedRasterDrawsOneToOneAtAnyLogicalOrigin(t *testing.T) {
	for _, fit := range []ImageScale{ImageFit, ImageCover, ImageStretch} {
		for _, at := range [][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}, {7, 10}, {13, 3}} {
			resetImageCache(t)
			src := rampImage(gridDev, gridDev)
			im := NewImage(src)
			im.SetScale(fit)
			_, before := cacheStats()
			data := paintImageAt(t, im, at[0], at[1])
			if _, misses := cacheStats(); misses != before {
				t.Errorf("fit %v at %v: a %d px raster in a %d px image at scale %d/%d resampled", fit, at, gridDev, gridSide, gridNum, gridDenom)
			}
			ox, oy := at[0]*gridNum/gridDenom, at[1]*gridNum/gridDenom
			for _, p := range [][2]int{{0, 0}, {gridDev - 1, 0}, {0, gridDev - 1}, {gridDev - 1, gridDev - 1}, {31, 17}} {
				c := src.NRGBAAt(p[0], p[1])
				if got := px(data, gridCanvas, ox+p[0], oy+p[1]); got != render.RGBA(c.R, c.G, c.B, c.A) {
					t.Errorf("fit %v at %v: device pixel %d,%d = %v, want source pixel %v one to one", fit, at, ox+p[0], oy+p[1], got, p)
				}
			}
			if got := px(data, gridCanvas, ox+gridDev, oy+gridDev); got != render.RGB(0, 0, 0) {
				t.Errorf("fit %v at %v: the raster reached past its %d device px", fit, at, gridDev)
			}
		}
	}
}

func TestARasterOfAnotherSizeStillResamplesToTheImageBox(t *testing.T) {
	for _, side := range []int{gridDev - 1, gridDev + 1, 96} {
		for _, at := range [][2]int{{0, 0}, {1, 1}} {
			resetImageCache(t)
			im := NewImage(solidImage(side, side, color.NRGBA{R: 0x30, G: 0xa0, B: 0x50, A: 0xff}))
			_, before := cacheStats()
			data := paintImageAt(t, im, at[0], at[1])
			if _, misses := cacheStats(); misses != before+1 {
				t.Errorf("%d px raster at %v: misses %d -> %d, want one resample into the %d px box", side, at, before, misses, gridDev)
			}
			key := imgcache.RasterKey{Source: im.src.key, Src: image.Rect(0, 0, side, side), W: gridDev, H: gridDev}
			if !imgcache.Default().HasRaster(key) {
				t.Errorf("%d px raster at %v: no %dx%d resample cached", side, at, gridDev, gridDev)
			}
			ox, oy := at[0]*gridNum/gridDenom, at[1]*gridNum/gridDenom
			if got := px(data, gridCanvas, ox+gridDev-1, oy+gridDev-1); got != render.RGB(0x30, 0xa0, 0x50) {
				t.Errorf("%d px raster at %v: the box's last device pixel = %v, want the image", side, at, got)
			}
			if got := px(data, gridCanvas, ox+gridDev, oy+gridDev); got != render.RGB(0, 0, 0) {
				t.Errorf("%d px raster at %v: the resample reached past the %d px box", side, at, gridDev)
			}
		}
	}
}
