package dochelper

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// A picture request reads back as written, a model's view among it; one
// without its paths, or of pixels, memory or a view out of range, is
// refused; a thumbnail request is no picture request.
func TestAPictureRequestReadsBackOrIsRefused(t *testing.T) {
	want := PictureRequest{Input: "-in.psd", Output: "/tmp/out", MaxPixels: 1 << 20, Memory: PictureMemory, View: ModelView{Yaw: -37.5, Pitch: 12.25}}
	got, ok, err := ParsePicture(want.Args())
	if !ok || err != nil || got != want {
		t.Fatalf("ParsePicture(%q) = %+v, %v, %v", want.Args(), got, ok, err)
	}
	for name, r := range map[string]PictureRequest{
		"no input":  {Output: "out", MaxPixels: 1, Memory: 1},
		"no pixels": {Input: "in", Output: "out", Memory: 1},
		"too many":  {Input: "in", Output: "out", MaxPixels: MaxPictureBytes/4 + 1, Memory: 1},
		"no memory": {Input: "in", Output: "out", MaxPixels: 1},
		"far yaw":   {Input: "in", Output: "out", MaxPixels: 1, Memory: 1, View: ModelView{Yaw: MaxModelTurn + 1}},
		"nan pitch": {Input: "in", Output: "out", MaxPixels: 1, Memory: 1, View: ModelView{Pitch: math.NaN()}},
	} {
		if _, ok, err := ParsePicture(r.Args()); !ok || err == nil {
			t.Errorf("%s: %q = %v, %v, want refused", name, r.Args(), ok, err)
		}
	}
	if _, ok, _ := ParsePicture(Request{Input: "in", Output: "out", Size: 1, Memory: 1, Now: reading}.Args()); ok {
		t.Error("a thumbnail request read as a picture request")
	}
}

// heapRaster makes a raster on the Go heap, as a test's alloc.
func heapRaster(w, h int) (*image.RGBA, error) { return image.NewRGBA(image.Rect(0, 0, w, h)), nil }

// Pixels written read back as they were, premultiplied; a file of more
// pixels than allowed, of no magic, cut short or with bytes after its
// pixels is a protocol error.
func TestPixelsReadBackOrAreRefused(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.SetNRGBA(2, 1, color.NRGBA{200, 100, 50, 128})
	img.SetNRGBA(0, 0, color.NRGBA{9, 8, 7, 255})
	var b bytes.Buffer
	if err := WritePixels(&b, img); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	got, err := ReadPixels(write("good", b.Bytes()), 6, heapRaster)
	if err != nil || got.Bounds() != img.Bounds() || got.RGBAAt(2, 1) != (color.RGBA{100, 50, 25, 128}) || got.RGBAAt(0, 0) != (color.RGBA{9, 8, 7, 255}) {
		t.Fatalf("the pixels read back as %v, %v", got, err)
	}
	for name, data := range map[string][]byte{
		"no magic": append([]byte("lyspix\x00\x02"), b.Bytes()[8:]...),
		"short":    b.Bytes()[:b.Len()-1],
		"long":     append(bytes.Clone(b.Bytes()), 0),
	} {
		if _, err := ReadPixels(write(name, data), 6, heapRaster); !errors.Is(err, errProtocol) {
			t.Errorf("%s = %v, want a protocol error", name, err)
		}
	}
	if _, err := ReadPixels(write("big", b.Bytes()), 5, heapRaster); !errors.Is(err, errProtocol) {
		t.Errorf("6 pixels allowed 5 = %v, want a protocol error", err)
	}
}

// Reading a picture's pixels holds no copy of them on the Go heap: a
// 1024 x 1024 picture, 4 MiB of pixels, reads into a raster made
// beforehand allocating less than its read buffer and one row besides.
func TestReadingPixelsHoldsNoCopyOfThem(t *testing.T) {
	const side = 1024
	src := image.NewNRGBA(image.Rect(0, 0, side, side))
	var b bytes.Buffer
	if err := WritePixels(&b, src); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "pixels")
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	raster := image.NewRGBA(image.Rect(0, 0, side, side))
	alloc := func(int, int) (*image.RGBA, error) { return raster, nil }
	var err error
	got := testbuild.Allocated(func() { _, err = ReadPixels(path, side*side, alloc) }).Bytes
	if err != nil {
		t.Fatal(err)
	}
	if limit := uint64(pixelsReadSize + 4*side + 64<<10); got > limit {
		t.Errorf("reading %d bytes of pixels allocated %d bytes, want at most %d", 4*side*side, got, limit)
	}
}
