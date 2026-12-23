package thumbnail

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/testbuild"
)

// bigPhoto is a w x h photo called name in a fresh directory, as encode
// writes it.
func bigPhoto(t *testing.T, name string, w, h int, encode func(io.Writer, image.Image) error) string {
	t.Helper()
	img := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = uint8(i)
	}
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// A large JPEG's or PNG's thumbnail decodes scaled down off the Go heap,
// no smaller than the cache's size holds: the thumbnail allocates a
// fraction of the photo's pixels on the heap, frees what it decoded, and
// the cached thumbnail fills its size and names the photo's own.
func TestALargePicturesThumbnailDecodesScaledOffTheHeap(t *testing.T) {
	const w, h = 4000, 3000
	for mimeType, encode := range map[string]func(io.Writer, image.Image) error{
		mediatype.JPEG: func(w io.Writer, img image.Image) error { return jpeg.Encode(w, img, &jpeg.Options{Quality: 80}) },
		mediatype.PNG:  (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode,
	} {
		path := bigPhoto(t, strings.Replace(mimeType, "/", ".", 1), w, h, encode)
		th := New(configIn(t.TempDir()))
		var got image.Point
		var err error
		heap := testbuild.Allocated(func() { got, err = square(t, th, path, mimeType, 96) }).Bytes
		if err != nil {
			t.Fatal(err)
		}
		if got != image.Pt(96, 96) {
			t.Errorf("%s: the thumbnail is %v, want 96x96", mimeType, got)
		}
		if heap >= 4<<20 {
			t.Errorf("%s: thumbnailing a %dx%d picture allocated %d bytes of Go heap, want under 4 MiB", mimeType, w, h, heap)
		}
		if live := th.core.decodes.Stats().Live; live != 0 {
			t.Errorf("%s: %d decodes live once the thumbnail was made, want every one freed", mimeType, live)
		}
		file, err := th.File(context.Background(), path, mimeType, 96)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		cached, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if px := flavorFor(96).px; max(cached.Bounds().Dx(), cached.Bounds().Dy()) != px {
			t.Errorf("%s: the cached thumbnail is %v, want its long side %d", mimeType, cached.Bounds(), px)
		}
		if gw, gh := pngText(data, "Thumb::Image::Width"), pngText(data, "Thumb::Image::Height"); gw != strconv.Itoa(w) || gh != strconv.Itoa(h) {
			t.Errorf("%s: the cached thumbnail names a %sx%s source, want %dx%d", mimeType, gw, gh, w, h)
		}
	}
}

// A thumbnail the cache holds is read and decoded off the Go heap, and
// nothing of it stays held once it is freed, nor of one that is stale or
// damaged.
func TestACachedThumbnailDecodesOffTheHeap(t *testing.T) {
	const w, h = 256, 171
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = uint8(i * i >> 3)
	}
	tc := cacheOf(t.TempDir(), "file:///home/x/a.jpg", time.Unix(1_700_000_000, 0), 5<<20)
	data, err := tc.encode(img, image.Rectangle{})
	if err != nil {
		t.Fatal(err)
	}
	path := tc.path("large")
	if err := storeThumbnail(path, data); err != nil {
		t.Fatal(err)
	}
	var mem memory.Shared
	heap := testbuild.Allocated(func() {
		thumb, file, err := tc.lookup(&mem, LargePx)
		if err != nil || file != path {
			t.Fatalf("looked up %q, %v, want %s", file, err, path)
		}
		if got, ok := thumb.Image.(*image.NRGBA); !ok || !bytes.Equal(got.Pix, img.Pix) {
			t.Errorf("the cached thumbnail decodes as another %T", thumb.Image)
		}
		if live := mem.Stats().Live; live != 1 {
			t.Errorf("%d allocations held, want the thumbnail's", live)
		}
		if err := thumb.Free(); err != nil {
			t.Fatal(err)
		}
	}).Bytes
	if heap > 64<<10 {
		t.Errorf("a cached thumbnail of %d bytes allocated %d on the Go heap, want at most 64 KiB", 4*w*h, heap)
	}
	stale := cacheOf(tc.root, tc.uri, time.Unix(1_700_000_001, 0), 5<<20)
	if thumb, _, err := stale.lookup(&mem, LargePx); !errors.Is(err, ErrNone) {
		t.Errorf("a stale thumbnail was looked up: %v, %v", thumb.Image, err)
	}
	for name, damaged := range map[string][]byte{"cut short": data[:len(data)/2], "empty": nil} {
		if err := storeThumbnail(path, damaged); err != nil {
			t.Fatal(err)
		}
		if thumb, _, err := tc.lookup(&mem, LargePx); !errors.Is(err, ErrNone) {
			t.Errorf("a thumbnail %s was looked up: %v, %v", name, thumb.Image, err)
		}
	}
	if st := mem.Stats(); st.Live != 0 {
		t.Errorf("%d allocations of %d bytes still held", st.Live, st.Bytes)
	}
}
