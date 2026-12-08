package gpu

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
)

// uploadFrame is a width x height frame of one opaque color in ARGB8888's
// memory order: blue, green, red, alpha.
func uploadFrame(width, height int, r, g, b uint8) []byte {
	pix := make([]byte, width*height*4)
	for at := 0; at+4 <= len(pix); at += 4 {
		pix[at], pix[at+1], pix[at+2], pix[at+3] = b, g, r, 0xff
	}
	return pix
}

// wantUploadedPixel reads one pixel of an uploaded image as red, green and
// blue.
func wantUploadedPixel(t *testing.T, img *image.RGBA, x, y int, r, g, b uint8) {
	t.Helper()
	at := img.PixOffset(x, y)
	if got := [3]uint8{img.Pix[at], img.Pix[at+1], img.Pix[at+2]}; got != [3]uint8{r, g, b} {
		t.Fatalf("pixel %d,%d = %v, want %v", x, y, got, [3]uint8{r, g, b})
	}
}

// A buffer the device exports but may not render into takes a frame from
// memory, and what it was given reads back: a stream whose target no copy
// reaches is filled this way.
func TestBufferUploadFillsItFromMemory(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.ExportModifiers(fourcc.ARGB8888)
	if err != nil || len(mods) == 0 {
		t.Skipf("the device exports ARGB8888 in no modifier: %v %v", mods, err)
	}
	const width, height = 16, 8
	buf, err := d.NewBuffer(width, height, fourcc.ARGB8888, mods)
	if err != nil {
		t.Fatal(err)
	}
	defer buf.Close()
	const stride = width * 4

	if err := buf.Upload([]image.Rectangle{image.Rect(0, 0, width, height)}, stride, uploadFrame(width, height, 0x00, 0xff, 0x00)); err != nil {
		t.Fatal(err)
	}
	img, err := buf.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	wantUploadedPixel(t, img, 0, 0, 0x00, 0xff, 0x00)
	wantUploadedPixel(t, img, width-1, height-1, 0x00, 0xff, 0x00)

	// A second upload reaches its rects only: the rest keeps the frame before.
	changed := image.Rect(3, 2, 7, 5)
	if err := buf.Upload([]image.Rectangle{changed}, stride, uploadFrame(width, height, 0xff, 0x00, 0x00)); err != nil {
		t.Fatal(err)
	}
	img, err = buf.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	wantUploadedPixel(t, img, 3, 2, 0xff, 0x00, 0x00)
	wantUploadedPixel(t, img, 6, 4, 0xff, 0x00, 0x00)
	wantUploadedPixel(t, img, 2, 2, 0x00, 0xff, 0x00)
	wantUploadedPixel(t, img, 7, 4, 0x00, 0xff, 0x00)

	t.Run("a rect outside the buffer is refused", func(t *testing.T) {
		if err := buf.Upload([]image.Rectangle{image.Rect(width-1, 0, width+2, 2)}, stride, uploadFrame(width, height, 0, 0, 0)); err == nil {
			t.Fatal("an upload outside the buffer was taken")
		}
	})
	t.Run("a frame too short for its rects is refused", func(t *testing.T) {
		short := uploadFrame(width, height, 0, 0, 0)[:stride*height-1]
		if err := buf.Upload([]image.Rectangle{image.Rect(0, 0, width, height)}, stride, short); err == nil {
			t.Fatal("an upload from a short frame was taken")
		}
	})
}

// A target takes an uploaded frame as it takes a drawn one.
func TestTargetUploadFillsItFromMemory(t *testing.T) {
	d := exportingDevice(t)
	mods, err := d.Modifiers(fourcc.ARGB8888)
	if err != nil || len(mods) == 0 {
		t.Skipf("the device renders ARGB8888 in no modifier: %v %v", mods, err)
	}
	const width, height = 8, 8
	tg, err := d.NewTarget(width, height, fourcc.ARGB8888, mods)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	if err := tg.Upload([]image.Rectangle{image.Rect(2, 2, 6, 6)}, width*4, uploadFrame(width, height, 0x10, 0x20, 0x30)); err != nil {
		t.Fatal(err)
	}
	img, err := tg.ReadRect(image.Rect(2, 2, 6, 6))
	if err != nil {
		t.Fatal(err)
	}
	wantUploadedPixel(t, img, 2, 2, 0x10, 0x20, 0x30)
	wantUploadedPixel(t, img, 5, 5, 0x10, 0x20, 0x30)
}
