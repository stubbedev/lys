package imagedecode

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/icc"
)

// fifo is a named pipe at a fresh path that writes data once, to the
// first open: a decode that opens it a second time, or reads it again
// at an offset, blocks or fails.
func fifo(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "picture")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		_, _ = f.Write(data)
		_ = f.Close()
	}()
	return path
}

// within fails the test when decode does not return in a few seconds,
// as it would not where it opened the pipe a second time.
func within(t *testing.T, what string, decode func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		decode()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not return: it opens or reads the pipe again", what)
	}
}

// A picture read from a pipe, which gives its bytes once, decodes in
// every decode that opens a file: its colour profile and EXIF
// orientation read from the bytes the decode reads, the pipe opened and
// read once.
func TestAPictureFromAPipeDecodesReadOnce(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i], src.Pix[i+1], src.Pix[i+2], src.Pix[i+3] = 51, 128, 204, 255
	}
	jpg := imagedecodetest.AfterSOI(imagedecodetest.OrientedJPEG(t, src, 6), imagedecodetest.ICCSegments(adobeProfile(), 1000)...)
	stored, err := Decode(bytes.Clone(jpg))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Decode(imagedecodetest.OrientedJPEG(t, src, 6))
	if err != nil {
		t.Fatal(err)
	}
	png := imagedecodetest.PNGWithICC(src, adobeProfile())
	adobe, err := icc.Parse(adobeProfile())
	if err != nil {
		t.Fatal(err)
	}
	r, g, b := adobe.Converter().RGB(51, 128, 204)
	converted := color.NRGBA{r, g, b, 255}
	var mem memory.Shared
	within(t, "OpenOffHeapOriented", func() {
		d, err := OpenOffHeapOriented(&mem, fifo(t, jpg))
		if err != nil {
			t.Errorf("OpenOffHeapOriented: %v", err)
			return
		}
		if size := d.Image.Bounds().Size(); size != image.Pt(16, 32) {
			t.Errorf("OpenOffHeapOriented is %v, want 16x32, turned", size)
		}
		if got, want := rgba(d.Image, 3, 3), rgba(stored, 3, 3); got != want || got == rgba(plain, 3, 3) {
			t.Errorf("OpenOffHeapOriented is %v, want %v converted from %v", got, want, rgba(plain, 3, 3))
		}
		if err := d.Free(); err != nil {
			t.Error(err)
		}
	})
	within(t, "Open", func() {
		img, err := Open(fifo(t, png))
		if err != nil {
			t.Errorf("Open: %v", err)
			return
		}
		if got := rgba(img, 3, 3); got != converted {
			t.Errorf("Open is %v, want %v", got, converted)
		}
	})
	within(t, "OpenWithOrientation", func() {
		img, o, err := OpenWithOrientation(fifo(t, jpg))
		if err != nil || o != 6 || img.Bounds().Size() != image.Pt(32, 16) {
			t.Errorf("OpenWithOrientation is %v, %v, %v; want the stored 32x16 and orientation 6", img.Bounds(), o, err)
		}
	})
	within(t, "OpenAtLeast", func() {
		scaled, err := OpenAtLeast(t.Context(), &mem, fifo(t, jpg), 8)
		if err != nil {
			t.Errorf("OpenAtLeast: %v", err)
			return
		}
		if err := scaled.Free(); err != nil {
			t.Error(err)
		}
	})
	within(t, "OpenOffHeap of a PNG", func() {
		d, err := OpenOffHeap(&mem, fifo(t, png))
		if err != nil {
			t.Errorf("OpenOffHeap: %v", err)
			return
		}
		if got := rgba(d.Image, 3, 3); got != converted {
			t.Errorf("OpenOffHeap is %v, want %v", got, converted)
		}
		if err := d.Free(); err != nil {
			t.Error(err)
		}
	})
	within(t, "OpenAtLeast of a PNG", func() {
		scaled, err := OpenAtLeast(t.Context(), &mem, fifo(t, png), 8)
		if err != nil {
			t.Errorf("OpenAtLeast: %v", err)
			return
		}
		if got := rgba(scaled.Image, 3, 3); got != converted || scaled.Image.Bounds().Dx() != 16 {
			t.Errorf("OpenAtLeast is %v in %v, want %v at half size", got, scaled.Image.Bounds(), converted)
		}
		if err := scaled.Free(); err != nil {
			t.Error(err)
		}
	})
	within(t, "NeedsHelperFile", func() {
		if NeedsHelperFile(fifo(t, imagedecodetest.PNGWithICC(src, tableProfile()))) != true {
			t.Error("a picture of a table from a pipe does not need the helper")
		}
	})
	wantNothingHeld(t, &mem)
}
