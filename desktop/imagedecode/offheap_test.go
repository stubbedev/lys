package imagedecode

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/exif"
)

func photoJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, photo(w, h), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func wantNothingHeld(t *testing.T, mem *memory.Shared) {
	t.Helper()
	if st := mem.Stats(); st.Live != 0 {
		t.Errorf("%d allocations of %d bytes still held", st.Live, st.Bytes)
	}
}

// photo is a w x h picture whose every pixel differs from the next.
func photo(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	return img
}

// offHeapPictures are w x h pictures of the formats decoded off the
// heap, and what a decode of each allocates on it at most: its read
// buffer, and for a PNG the inflater's window and tables.
func offHeapPictures(t *testing.T, w, h int) []offHeapPicture {
	t.Helper()
	return []offHeapPicture{
		{"JPEG", photoJPEG(t, w, h), 64 << 10},
		{"PNG", imagedecodetest.PNG(photo(w, h)), 96 << 10},
	}
}

type offHeapPicture struct {
	name string
	data []byte
	heap int64
}

func TestOpenOffHeapKeepsPixelsOffTheHeap(t *testing.T) {
	const w, h = 1024, 768
	for _, p := range offHeapPictures(t, w, h) {
		path := write(t, "photo", p.data)
		want, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		onHeap := allocated(t, func() error { _, err := Open(path); return err })
		if onHeap < w*h*3/2 {
			t.Fatalf("%s: Open allocated %d bytes, less than the %dx%d image: the measurement is off", p.name, onHeap, w, h)
		}
		var mem memory.Shared
		var got Decoded
		offHeap := allocated(t, func() error {
			var err error
			got, err = OpenOffHeap(&mem, path)
			return err
		})
		if offHeap > p.heap {
			t.Errorf("%s: OpenOffHeap allocated %d bytes on the heap, want at most %d (Open: %d)", p.name, offHeap, p.heap, onHeap)
		}
		if !reflect.DeepEqual(got.Image, want) {
			t.Errorf("%s: OpenOffHeap decodes other pixels than Open", p.name)
		}
		if st := mem.Stats(); st.Live != 1 {
			t.Errorf("%s: %d allocations held, want the image's", p.name, st.Live)
		}
		if err := got.Free(); err != nil {
			t.Fatal(err)
		}
		wantNothingHeld(t, &mem)
	}
}

// A picture wanted small decodes scaled down, its pixels off the heap
// and never the whole picture's, and stops once its context is done.
func TestOpenAtLeastScalesOffTheHeap(t *testing.T) {
	const w, h, side = 1024, 768, 96
	for _, p := range offHeapPictures(t, w, h) {
		path := write(t, "photo", p.data)
		var mem memory.Shared
		var got Scaled
		heap := allocated(t, func() error {
			var err error
			got, err = OpenAtLeast(t.Context(), &mem, path, side)
			return err
		})
		if limit := p.heap + 64<<10; heap > limit {
			t.Errorf("%s: OpenAtLeast allocated %d bytes on the heap, want at most %d", p.name, heap, limit)
		}
		if size := got.Image.Bounds().Size(); got.Size != image.Pt(w, h) || size != image.Pt(w/8, h/8) {
			t.Errorf("%s: a %v picture for %d pixels decodes as %v, want an eighth", p.name, got.Size, side, size)
		}
		if st := mem.Stats(); st.Live != 1 || st.Bytes > 4*w/8*h/8+4096 {
			t.Errorf("%s: %d allocations of %d bytes held, want the scaled image's", p.name, st.Live, st.Bytes)
		}
		if err := got.Free(); err != nil {
			t.Fatal(err)
		}
		wantNothingHeld(t, &mem)
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := OpenAtLeast(ctx, &mem, path, side); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: a cancelled context: %v, want context.Canceled", p.name, err)
		}
		wantNothingHeld(t, &mem)
	}
}

func TestOpenOffHeapDecodesOtherFormatsAsOpenDoes(t *testing.T) {
	var buf bytes.Buffer
	if err := gif.Encode(&buf, sample(), nil); err != nil {
		t.Fatal(err)
	}
	path := write(t, "a.gif", buf.Bytes())
	var mem memory.Shared
	got, err := OpenOffHeap(&mem, path)
	if err != nil {
		t.Fatal(err)
	}
	if rgba(got.Image, 1, 0) != (color.NRGBA{B: 255, A: 255}) {
		t.Errorf("pixel 1 = %v", rgba(got.Image, 1, 0))
	}
	wantNothingHeld(t, &mem)
	if err := got.Free(); err != nil {
		t.Errorf("freeing a heap image: %v", err)
	}
}

func TestOpenOffHeapRefusesWhatIsNoImageAndHoldsNothing(t *testing.T) {
	data := photoJPEG(t, 64, 64)
	png := imagedecodetest.PNG(photo(64, 64))
	dir := t.TempDir()
	for name, path := range map[string]string{
		"truncated PNG":  write(t, "cut.png", png[:len(png)/2]),
		"headless PNG":   write(t, "head.png", png[:8]),
		"truncated JPEG": write(t, "cut.jpg", data[:len(data)/2]),
		"garbage":        write(t, "garbage", []byte("not an image at all")),
		"missing":        filepath.Join(dir, "missing.jpg"),
	} {
		var mem memory.Shared
		got, err := OpenOffHeap(&mem, path)
		if err == nil {
			t.Errorf("%s: decoded a %v image", name, got.Image.Bounds())
		}
		if got.Image != nil {
			t.Errorf("%s: an image came back with the error", name)
		}
		wantNothingHeld(t, &mem)
	}
}

// asShown is img turned whole as o shows it, on the heap.
func asShown(t *testing.T, img image.Image, o exif.Orientation) *image.RGBA {
	t.Helper()
	b := img.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Rect, img, b.Min, draw.Src)
	w, h := o.Size(b.Dx(), b.Dy())
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := o.Draw(dst, src); err != nil {
		t.Fatal(err)
	}
	return dst
}

// A picture whose EXIF block records a turn or a mirror decodes upright,
// pixel for pixel as turning the whole stored picture shows it, over
// more rows than one band; only the shown raster stays held, and Free
// lets it go. A picture stored as it shows decodes as OpenOffHeap does.
func TestOpenOffHeapOrientedTurnsThePictureAsItShows(t *testing.T) {
	const w, h = 150, 97
	plain := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			plain.Set(x, y, color.RGBA{uint8(x), uint8(y), uint8(x ^ y), 255})
		}
	}
	for o := exif.TopLeft; o <= exif.LeftBottom; o++ {
		path := write(t, "photo.jpg", imagedecodetest.OrientedJPEG(t, plain, uint16(o)))
		stored, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		var mem memory.Shared
		got, err := OpenOffHeapOriented(&mem, path)
		if err != nil {
			t.Fatalf("orientation %d: %v", o, err)
		}
		if st := mem.Stats(); st.Live != 1 {
			t.Errorf("orientation %d: %d allocations held, want the shown raster's", o, st.Live)
		}
		if o == exif.TopLeft {
			if !reflect.DeepEqual(got.Image, stored) {
				t.Error("a picture stored as it shows decodes other pixels than OpenOffHeap")
			}
		} else if want := asShown(t, stored, o); !reflect.DeepEqual(got.Image, want) {
			t.Errorf("orientation %d shows a %v raster unlike the stored picture turned whole, %v", o, got.Image.Bounds(), want.Rect)
		}
		if err := got.Free(); err != nil {
			t.Fatal(err)
		}
		wantNothingHeld(t, &mem)
	}
}

// A turned picture that does not decode is an error, and holds nothing.
func TestOpenOffHeapOrientedRefusesWhatIsNoImage(t *testing.T) {
	data := imagedecodetest.OrientedJPEG(t, sample(), uint16(exif.RightTop))
	var mem memory.Shared
	got, err := OpenOffHeapOriented(&mem, write(t, "cut.jpg", data[:len(data)/2]))
	if err == nil || got.Image != nil {
		t.Errorf("a truncated turned JPEG decoded to %v, error %v", got.Image, err)
	}
	wantNothingHeld(t, &mem)
}
