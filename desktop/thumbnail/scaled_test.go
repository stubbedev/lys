package thumbnail

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stubbedev/lys/lib/testbuild"
)

// bigPhoto is a w x h JPEG photo in a fresh directory.
func bigPhoto(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = uint8(i)
	}
	path := filepath.Join(t.TempDir(), "photo.jpg")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// A large JPEG's thumbnail decodes scaled down off the Go heap, no
// smaller than the cache's size holds: the thumbnail allocates a
// fraction of the photo's pixels on the heap, frees what it decoded,
// and the cached thumbnail fills its size and names the photo's own.
func TestAJPEGThumbnailDecodesScaledOffTheHeap(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	const w, h = 4000, 3000
	path := bigPhoto(t, w, h)
	th := New(Config{})
	var got image.Point
	var err error
	heap := testbuild.Allocated(func() { got, err = square(t, th, path, "image/jpeg", 96) }).Bytes
	if err != nil {
		t.Fatal(err)
	}
	if got != image.Pt(96, 96) {
		t.Errorf("the thumbnail is %v, want 96x96", got)
	}
	if heap >= 4<<20 {
		t.Errorf("thumbnailing a %dx%d JPEG allocated %d bytes of Go heap, want under 4 MiB", w, h, heap)
	}
	if live := th.core.decodes.Stats().Live; live != 0 {
		t.Errorf("%d decodes live once the thumbnail was made, want every one freed", live)
	}
	file, err := th.File(context.Background(), path, "image/jpeg", 96)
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
		t.Errorf("the cached thumbnail is %v, want its long side %d", cached.Bounds(), px)
	}
	if gw, gh := pngText(data, "Thumb::Image::Width"), pngText(data, "Thumb::Image::Height"); gw != strconv.Itoa(w) || gh != strconv.Itoa(h) {
		t.Errorf("the cached thumbnail names a %sx%s source, want %dx%d", gw, gh, w, h)
	}
}
