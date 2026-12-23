package imagedecode

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
)

// allocated is how many bytes open allocates on the heap.
func allocated(t *testing.T, open func() error) int64 {
	t.Helper()
	runtime.GC()
	var err error
	a := testbuild.Allocated(func() { err = open() })
	if err != nil {
		t.Fatal(err)
	}
	return int64(a.Bytes)
}

// DecodeBytes covers what decoding the file allocates, up to the
// decoder's fixed buffers, without overstating it.
func TestDecodeBytesCoversTheDecode(t *testing.T) {
	const w, h = 1003, 701
	const slack = 128 << 10
	gradient := func(img interface{ Set(x, y int, c color.Color) }) {
		for y := range h {
			for x := range w {
				img.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x + y), 255})
			}
		}
	}
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	gradient(rgba)
	gray := image.NewGray(image.Rect(0, 0, w, h))
	gradient(gray)
	deep := image.NewNRGBA64(image.Rect(0, 0, w, h))
	gradient(deep)
	files := map[string]func(*bytes.Buffer) error{
		"color.jpg": func(b *bytes.Buffer) error { return jpeg.Encode(b, rgba, nil) },
		"gray.jpg":  func(b *bytes.Buffer) error { return jpeg.Encode(b, gray, nil) },
		"rgba.png":  func(b *bytes.Buffer) error { return png.Encode(b, rgba) },
		"deep.png":  func(b *bytes.Buffer) error { return png.Encode(b, deep) },
		"gray.png":  func(b *bytes.Buffer) error { return png.Encode(b, gray) },
	}
	for name, encode := range files {
		var buf bytes.Buffer
		if err := encode(&buf); err != nil {
			t.Fatal(err)
		}
		path := write(t, name, buf.Bytes())
		est, err := DecodeBytes(path)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := allocated(t, func() error { _, err := Open(path); return err })
		if est < got-slack || est > got {
			t.Errorf("%s: estimated %d bytes, the decode allocated %d", name, est, got)
		}
	}
	tga := append(tgaHeader(2, 32, 0, 300, 200), make([]byte, 300*200*4)...)
	path := write(t, "a.tga", tga)
	est, err := DecodeBytes(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := allocated(t, func() error { _, err := Open(path); return err }); est < got-slack || est > got {
		t.Errorf("a.tga: estimated %d bytes, the decode allocated %d", est, got)
	}
}

func TestDecodeBytesRefusesWhatIsNoImage(t *testing.T) {
	for name, data := range map[string][]byte{
		"garbage.png":   []byte("definitely not an image"),
		"headless.jpg":  {0xff, 0xd8, 0xff, 0xd9},
		"truncated.jpg": {0xff, 0xd8, 0xff, 0xe0, 0x00},
	} {
		if n, err := DecodeBytes(write(t, name, data)); err == nil {
			t.Errorf("%s sized at %d bytes", name, n)
		}
	}
	if _, err := DecodeBytes(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Error("a missing file sized")
	}
}

// OpenContext stops reading once its context is done, and decodes as
// Open does while it is not.
func TestOpenContextGivesUpWhenCancelled(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, sample()); err != nil {
		t.Fatal(err)
	}
	path := write(t, "a.png", buf.Bytes())
	if _, err := OpenContext(context.Background(), path); err != nil {
		t.Errorf("a live context: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if img, err := OpenContext(ctx, path); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled context = %v, %v, want context.Canceled", img, err)
	}
}

// Encoded bytes are sized as their file is, and named by the MIME type
// of their format; bytes that are no image are an error.
func TestMeasureDataNamesTheFormat(t *testing.T) {
	encoded := func(encode func(*bytes.Buffer) error) []byte {
		var b bytes.Buffer
		if err := encode(&b); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	for name, c := range map[string]struct {
		data     []byte
		mimeType string
	}{
		"png":  {encoded(func(b *bytes.Buffer) error { return png.Encode(b, sample()) }), mediatype.PNG},
		"jpeg": {encoded(func(b *bytes.Buffer) error { return jpeg.Encode(b, sample(), nil) }), mediatype.JPEG},
		"gif":  {gifOf(t, 8, 8, 2), mediatype.GIF},
		"tga":  {append(tgaHeader(2, 32, 0, 3, 2), make([]byte, 3*2*4)...), "image/x-tga"},
	} {
		mimeType, n, err := MeasureData(c.data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want, err := DecodeBytes(write(t, name, c.data))
		if err != nil {
			t.Fatal(err)
		}
		if mimeType != c.mimeType || n != want {
			t.Errorf("%s measures as %s of %d bytes, want %s of %d", name, mimeType, n, c.mimeType, want)
		}
	}
	if mimeType, n, err := MeasureData([]byte("definitely not an image")); err == nil {
		t.Errorf("garbage measures as %s of %d bytes", mimeType, n)
	}
}
