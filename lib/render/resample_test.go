package render

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"math"
	"runtime"
	"testing"

	xdraw "golang.org/x/image/draw"

	"github.com/stubbedev/lys/lib/testbuild"
)

// wallpaper is a 3840x2880 4:2:0 YCbCr gradient, the shape a decoded
// photo JPEG has.
func wallpaper() *image.YCbCr {
	img := image.NewYCbCr(image.Rect(0, 0, 3840, 2880), image.YCbCrSubsampleRatio420)
	for y := range 2880 {
		for x := range 3840 {
			img.Y[img.YOffset(x, y)] = uint8((x + y) / 27)
		}
	}
	for i := range img.Cb {
		img.Cb[i], img.Cr[i] = 100, 160
	}
	return img
}

// Scaling a 4K photo to a 1440p output stays within a few rows of
// working memory: x/image's kernel scaler held a srcW x dstH float64
// temporary, 177 MB a call, which every output and re-raster repeated.
func TestResampleOfAPhotoIsMemoryBounded(t *testing.T) {
	src := wallpaper()
	runtime.GC()
	var dst *image.RGBA
	allocated := testbuild.Allocated(func() { dst = Resample(src, src.Bounds(), 2560, 1440) })
	out := uint64(len(dst.Pix))
	if got := allocated.Bytes; got > out+4<<20 {
		t.Errorf("resampling allocated %d MB beyond its %d MB output, want under 4 MB", (got-out)>>20, out>>20)
	}
	if allocs := testbuild.AllocsPerRun(1, func() { Resample(src, src.Bounds(), 2560, 1440) }); allocs > 3000 {
		t.Errorf("%v allocations a call, want them per output pixel row at most", allocs)
	}
}

// The resampler agrees with x/image's CatmullRom, which it replaced, on
// a smooth photo-like field: no visible change in quality.
func TestResampleMatchesTheCatmullRomItReplaced(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for y := range 200 {
		for x := range 300 {
			src.SetRGBA(x, y, color.RGBA{R: uint8(x * 255 / 299), G: uint8(y * 255 / 199), B: uint8((x + y) % 256 / 2), A: 0xff})
		}
	}
	for _, size := range [][2]int{{120, 80}, {450, 300}, {97, 61}} {
		got := Resample(src, src.Bounds(), size[0], size[1])
		want := image.NewRGBA(image.Rect(0, 0, size[0], size[1]))
		xdraw.CatmullRom.Scale(want, want.Bounds(), src, src.Bounds(), xdraw.Src, nil)
		var sum float64
		for i := range got.Pix {
			sum += math.Abs(float64(got.Pix[i]) - float64(want.Pix[i]))
		}
		if mean := sum / float64(len(got.Pix)); mean > 1.5 {
			t.Errorf("%dx%d: mean channel difference %.2f from x/image's CatmullRom, want under 1.5", size[0], size[1], mean)
		}
	}
}

// A translucent NRGBA source comes out premultiplied, never brighter
// than its alpha.
func TestResamplePremultipliesNRGBA(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 0xff, 0x80, 0, 0x80
	}
	got := Resample(src, src.Bounds(), 4, 4).RGBAAt(1, 1)
	if got.A != 0x80 || got.R != 0x80 || got.G != 0x40 {
		t.Errorf("resampled %v, want the premultiplied {128 64 0 128}", got)
	}
}

// onlyAt is an image read through At alone.
type onlyAt struct{ image.Image }

// A source of a model with no reader of its own resamples as reading each
// of its pixels through At does, without allocating for each.
func TestResampleReadsEveryStandardModelWithoutAllocatingAPixel(t *testing.T) {
	r := image.Rect(0, 0, 60, 40)
	photo := wallpaper()
	for name, src := range map[string]draw.Image{
		"NRGBA64": image.NewNRGBA64(r), "RGBA64": image.NewRGBA64(r), "Gray16": image.NewGray16(r), "CMYK": image.NewCMYK(r),
		"Paletted": image.NewPaletted(r, color.Palette{color.NRGBA{R: 0xff, A: 0x80}, color.Gray{Y: 0x40}}),
	} {
		draw.Draw(src, r, photo, image.Point{}, draw.Src)
		got, want := Resample(src, r, 20, 14), Resample(onlyAt{src}, r, 20, 14)
		if !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("%s resamples otherwise than through At", name)
		}
		dst := image.NewRGBA(image.Rect(0, 0, 20, 14))
		n := testbuild.AllocsPerRun(3, func() {
			if err := ResampleTo(dst, src, r); err != nil {
				t.Fatal(err)
			}
		})
		if n > 60 {
			t.Errorf("%s of %d pixels resamples in %v allocations", name, r.Dx()*r.Dy(), n)
		}
	}
}

func BenchmarkResamplePhotoToOutput(b *testing.B) {
	src := wallpaper()
	b.ReportAllocs()
	for b.Loop() {
		Resample(src, src.Bounds(), 2560, 1440)
	}
}

// A clipped image keeps its scale and loses its clipped part: the
// source mapping is the whole destination's, not the visible part's.
func TestDrawImageClipsWithoutSquashing(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for x := range 4 {
		img.SetRGBA(x, 0, color.RGBA{R: uint8(60 * (x + 1)), A: 0xff})
	}
	cv := New(make([]byte, Stride(8)*2), Stride(8), 8, 2)
	prev := cv.PushClip(Rect{X: 2, W: 6, H: 2})
	cv.DrawImage(img, 0, 0)
	cv.PopClip(prev)
	for x, want := range map[int]uint8{2: 180, 3: 240} {
		if got := cv.get(x, 0).R(); got != want {
			t.Errorf("pixel %d is %d, want source column %d's %d", x, got, x, want)
		}
	}
	if cv.get(1, 0) != 0 || cv.get(4, 0) != 0 {
		t.Error("the image painted outside its own or the clip's bounds")
	}
}

// ResampleTo writes the bytes Resample would, for every source model,
// into the caller's image at its own stride and origin: a sub-image of
// a larger raster, whose pixels around it stay as they were. A source
// rect off the source clears it, and a destination its pixels cannot
// hold is refused.
func TestResampleToMatchesResample(t *testing.T) {
	const sw, sh, dw, dh = 37, 23, 15, 11
	rgba := image.NewRGBA(image.Rect(0, 0, sw, sh))
	for i := range rgba.Pix {
		rgba.Pix[i] = uint8(i * 7)
	}
	nrgba := image.NewNRGBA(rgba.Rect)
	copy(nrgba.Pix, rgba.Pix)
	gray := image.NewGray(rgba.Rect)
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i * 3)
	}
	ycc := image.NewYCbCr(rgba.Rect, image.YCbCrSubsampleRatio420)
	for i := range ycc.Y {
		ycc.Y[i] = uint8(i * 5)
	}
	pal := image.NewPaletted(rgba.Rect, color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 0, 255, 128}})
	for i := range pal.Pix {
		pal.Pix[i] = uint8(i % 2)
	}
	for _, src := range []image.Image{rgba, nrgba, gray, ycc, pal} {
		srcRect := image.Rect(2, 3, 33, 21)
		want := Resample(src, srcRect, dw, dh)
		big := image.NewRGBA(image.Rect(0, 0, dw+4, dh+4))
		for i := range big.Pix {
			big.Pix[i] = 0xaa
		}
		dst, ok := big.SubImage(image.Rect(2, 2, 2+dw, 2+dh)).(*image.RGBA)
		if !ok {
			t.Fatal("an RGBA sub-image is not an RGBA")
		}
		if err := ResampleTo(dst, src, srcRect); err != nil {
			t.Fatalf("%T: %v", src, err)
		}
		for y := range dh {
			for x := range dw {
				if got, w := dst.RGBAAt(2+x, 2+y), want.RGBAAt(x, y); got != w {
					t.Fatalf("%T: pixel (%d,%d) = %v, Resample's %v", src, x, y, got, w)
				}
			}
		}
		if big.RGBAAt(1, 1) != (color.RGBA{0xaa, 0xaa, 0xaa, 0xaa}) || big.RGBAAt(2+dw, 2+dh) != (color.RGBA{0xaa, 0xaa, 0xaa, 0xaa}) {
			t.Errorf("%T: ResampleTo wrote outside its destination", src)
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range dst.Pix {
		dst.Pix[i] = 0xff
	}
	if err := ResampleTo(dst, rgba, image.Rect(100, 100, 120, 120)); err != nil || dst.RGBAAt(3, 3).A != 0 {
		t.Errorf("a source rect off the source left %v (%v), want a cleared destination", dst.RGBAAt(3, 3), err)
	}
	if err := ResampleTo(&image.RGBA{}, rgba, rgba.Rect); err == nil {
		t.Error("resampled into an empty image")
	}
	if err := ResampleTo(&image.RGBA{Pix: make([]byte, 8), Stride: 16, Rect: image.Rect(0, 0, 4, 4)}, rgba, rgba.Rect); err == nil {
		t.Error("resampled into an image its pixels cannot hold")
	}
}

// A still or versioned image, which every image widget draws, resamples
// from its pixels in place as a plain RGBA does: the same bytes, and no
// allocation per source pixel.
func TestResampleReadsStillAndVersionedPixelsInPlace(t *testing.T) {
	rgba := image.NewRGBA(image.Rect(0, 0, 500, 4000))
	for i := range rgba.Pix {
		rgba.Pix[i] = uint8(i * 13)
	}
	want := Resample(rgba, rgba.Rect, 40, 320)
	plain := testbuild.AllocsPerRun(1, func() { Resample(rgba, rgba.Rect, 40, 320) })
	for _, src := range []image.Image{NewStillImage(rgba), VersionedImage{RGBA: rgba, ID: NewImageID(), Version: 1}} {
		if got := Resample(src, rgba.Rect, 40, 320); string(got.Pix) != string(want.Pix) {
			t.Errorf("%T resampled to other pixels than its RGBA's", src)
		}
		if allocs := testbuild.AllocsPerRun(1, func() { Resample(src, rgba.Rect, 40, 320) }); allocs > plain {
			t.Errorf("%T: %v allocations a call, its RGBA's %v", src, allocs, plain)
		}
	}
}

func TestSharedChromaConvertsAsYCbCrToRGB(t *testing.T) {
	for cb := range 256 {
		for cr := range 256 {
			c := newYCbCrChroma(uint8(cb), uint8(cr))
			for y := range 256 {
				r, g, b := c.rgb(uint8(y))
				wr, wg, wb := color.YCbCrToRGB(uint8(y), uint8(cb), uint8(cr))
				if r != wr || g != wg || b != wb {
					t.Fatalf("Y %d Cb %d Cr %d: %d %d %d, color.YCbCrToRGB %d %d %d", y, cb, cr, r, g, b, wr, wg, wb)
				}
			}
		}
	}
}
