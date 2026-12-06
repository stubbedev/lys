package app

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// An image's premultiplied RGBA pixels land in the buffer as ARGB8888's
// little-endian BGRA, read from the image's own rect and written at the
// buffer's stride, with nothing allocated.
func TestARGBFromRGBA(t *testing.T) {
	full := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for i := range full.Pix {
		full.Pix[i] = byte(i)
	}
	img := full.SubImage(image.Rect(1, 1, 3, 3)).(*image.RGBA)
	const stride = 12
	dst := make([]byte, stride*2)
	argbFromRGBA(dst, stride, img)
	for y := range 2 {
		for x := range 2 {
			src := img.Pix[img.PixOffset(1+x, 1+y):]
			got := dst[y*stride+4*x:][:4]
			if want := [4]byte{src[2], src[1], src[0], src[3]}; [4]byte(got) != want {
				t.Errorf("pixel (%d,%d) = %v, want %v", x, y, got, want)
			}
		}
		if pad := dst[y*stride+8 : (y+1)*stride]; pad[0] != 0 || pad[3] != 0 {
			t.Errorf("row %d wrote past the image into the stride: %v", y, pad)
		}
	}
	if allocs := testing.AllocsPerRun(10, func() { argbFromRGBA(dst, stride, img) }); testbuild.AllocBudgetsHold && allocs != 0 {
		t.Errorf("converting allocates %v times, want none", allocs)
	}
}
