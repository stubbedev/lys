package lockview

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/rastercache"
)

type countedDecodes struct {
	decodes int
}

func (c *countedDecodes) backdrops(cache *rastercache.Cache) Backdrops {
	return Backdrops{Cache: cache, Decode: func(mem *memory.Shared, path string) (imagedecode.Decoded, error) {
		c.decodes++
		return imagedecode.OpenOffHeap(mem, path)
	}}
}

func copiedPhoto(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(progressivePhoto(t))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "background.jpeg")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadedPixels(t *testing.T, b Backdrops, path string, outputs ...image.Point) []byte {
	t.Helper()
	var mem memory.Shared
	bg, err := b.Load(&mem, path, 4, outputs)
	if err != nil {
		t.Fatal(err)
	}
	pix := bytes.Clone(bg.Image.Pix)
	if err := bg.Free(); err != nil {
		t.Fatal(err)
	}
	if st := mem.Stats(); st.Live != 0 {
		t.Errorf("%d allocations left once the backdrop is freed", st.Live)
	}
	return pix
}

func TestACachedBackdropIsReadNotMade(t *testing.T) {
	path := copiedPhoto(t)
	var c countedDecodes
	b := c.backdrops(rastercache.New(t.TempDir()))
	made := loadedPixels(t, b, path, image.Pt(256, 144))
	read := loadedPixels(t, b, path, image.Pt(256, 144))
	if c.decodes != 1 {
		t.Errorf("two loads decoded %d times, want once", c.decodes)
	}
	if !bytes.Equal(made, read) {
		t.Error("the cached backdrop differs from the one made")
	}
}

func TestABackdropIsMadeAgainForAnotherSourceOrShape(t *testing.T) {
	path := copiedPhoto(t)
	var c countedDecodes
	b := c.backdrops(rastercache.New(t.TempDir()))
	loadedPixels(t, b, path, image.Pt(256, 144))
	loadedPixels(t, b, path, image.Pt(320, 200))
	if c.decodes != 2 {
		t.Errorf("another output decoded %d times in all, want 2", c.decodes)
	}
	var mem memory.Shared
	bg, err := b.Load(&mem, path, 8, []image.Point{{256, 144}})
	if err != nil {
		t.Fatal(err)
	}
	if err := bg.Free(); err != nil {
		t.Fatal(err)
	}
	if c.decodes != 3 {
		t.Errorf("another blur decoded %d times in all, want 3", c.decodes)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	loadedPixels(t, b, path, image.Pt(256, 144))
	if c.decodes != 4 {
		t.Errorf("a changed file decoded %d times in all, want 4", c.decodes)
	}
	loadedPixels(t, b, path, image.Pt(256, 144))
	if c.decodes != 4 {
		t.Errorf("the changed file's new backdrop was not kept: %d decodes, want 4", c.decodes)
	}
}

func TestOutputsInAnyOrderShareTheCachedBackdrop(t *testing.T) {
	a := backdropKey("/a", 4, []image.Point{{1920, 1080}, {1080, 1920}})
	b := backdropKey("/a", 4, []image.Point{{1080, 1920}, {1920, 1080}})
	if !slices.Equal(a.Variant, b.Variant) {
		t.Errorf("keys %v and %v differ by the outputs' order", a, b)
	}
}

func TestWithoutACacheEveryLoadDecodes(t *testing.T) {
	path := copiedPhoto(t)
	var c countedDecodes
	b := c.backdrops(nil)
	loadedPixels(t, b, path, image.Pt(256, 144))
	loadedPixels(t, b, path, image.Pt(256, 144))
	if c.decodes != 2 {
		t.Errorf("two loads without a cache decoded %d times, want 2", c.decodes)
	}
}

func TestADamagedCachedBackdropIsMadeAgain(t *testing.T) {
	path := copiedPhoto(t)
	dir := t.TempDir()
	var c countedDecodes
	b := c.backdrops(rastercache.New(dir))
	made := loadedPixels(t, b, path, image.Pt(256, 144))
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("the cache holds %v, %v", entries, err)
	}
	if err := os.WriteFile(filepath.Join(dir, entries[0].Name()), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again := loadedPixels(t, b, path, image.Pt(256, 144)); !bytes.Equal(again, made) || c.decodes != 2 {
		t.Errorf("a damaged cache file: %d decodes, same pixels %v; want it made again", c.decodes, bytes.Equal(again, made))
	}
}

func imageLogin(path string) config.LoginConfig {
	l := config.DefaultsLogin()
	l.Background.Mode = config.BackgroundImage
	l.Background.Image = path
	return l
}

func TestAPendingBackdropIsTakenOnce(t *testing.T) {
	path := copiedPhoto(t)
	var c countedDecodes
	var mem memory.Shared
	p := c.backdrops(nil).Start(&mem, imageLogin(path), "", []image.Point{{256, 144}})
	bg, err := p.Take()
	if err != nil || bg == nil {
		t.Fatalf("took %v, %v", bg, err)
	}
	if again, err := p.Take(); again != nil || err != nil {
		t.Errorf("a second take got %v, %v", again, err)
	}
	if err := p.Discard(); err != nil {
		t.Fatal(err)
	}
	if st := mem.Stats(); st.Live != 1 {
		t.Errorf("discarding a taken backdrop left %d allocations, want the taken one", st.Live)
	}
	if err := bg.Free(); err != nil {
		t.Fatal(err)
	}
}

func TestAnUntakenPendingBackdropIsDiscarded(t *testing.T) {
	var c countedDecodes
	var mem memory.Shared
	p := c.backdrops(nil).Start(&mem, imageLogin(copiedPhoto(t)), "", []image.Point{{256, 144}})
	if err := p.Discard(); err != nil {
		t.Fatal(err)
	}
	if st := mem.Stats(); st.Live != 0 {
		t.Errorf("a discarded backdrop left %d allocations", st.Live)
	}
	if bg, err := p.Take(); bg != nil || err != nil {
		t.Errorf("took a discarded backdrop: %v, %v", bg, err)
	}
}

func TestAColorBackgroundPendsNothing(t *testing.T) {
	var c countedDecodes
	var mem memory.Shared
	p := c.backdrops(nil).Start(&mem, config.DefaultsLogin(), "/wallpaper.png", []image.Point{{256, 144}})
	if p != nil {
		t.Error("the color background started a backdrop")
	}
	if bg, err := p.Take(); bg != nil || err != nil || c.decodes != 0 {
		t.Errorf("took %v, %v after %d decodes from a color background", bg, err, c.decodes)
	}
}

func TestTheBandedResampleIsTheWholeOne(t *testing.T) {
	src := photo(1201, 799)
	for _, size := range []image.Point{{384, 256}, {131, 67}, {1200, 65}} {
		banded := image.NewRGBA(image.Rect(0, 0, size.X, size.Y))
		areaResample(banded, src)
		whole := image.NewRGBA(banded.Rect)
		r := areaResampler{dst: whole, src: src, cols: areaSpans(src.Rect.Dx(), size.X), lines: areaSpans(src.Rect.Dy(), size.Y), norm: float32(float64(size.X) * float64(size.Y) / (float64(src.Rect.Dx()) * float64(src.Rect.Dy())))}
		r.rows(r.scratch(), 0, size.Y)
		if !bytes.Equal(banded.Pix, whole.Pix) {
			t.Errorf("%v: the banded resample differs from one band", size)
		}
	}
}

func TestTheBandedBlurIsTheSameOnAnyNumberOfWorkers(t *testing.T) {
	src := photo(333, 211)
	blurred := func(procs int) []byte {
		old := runtime.GOMAXPROCS(procs)
		defer runtime.GOMAXPROCS(old)
		img := image.NewRGBA(src.Rect)
		copy(img.Pix, src.Pix)
		blur(img, make([]uint8, len(img.Pix)), 9)
		return img.Pix
	}
	if !bytes.Equal(blurred(1), blurred(8)) {
		t.Error("the blur on 7 workers differs from the blur on the caller alone")
	}
	if want := fullResolutionBlur(src, 9); !bytes.Equal(blurred(8), want.Pix) {
		t.Error("the banded blur differs from the full-resolution blur at the same size")
	}
}

func TestABackdropAtItsSourceSizeIsConvertedNotResampled(t *testing.T) {
	src := ycbcr(1920, 1080)
	var mem memory.Shared
	var bg Backdrop
	heap := testbuild.Allocated(func() { bg = newBackdrop(t, &mem, src, 0, image.Pt(1920, 1080)) }).Bytes
	if heap >= 4*1920 {
		t.Errorf("converting at scale 1 took %d bytes of Go heap, want less than one %d-byte row", heap, 4*1920)
	}
	want := image.NewRGBA(src.Rect)
	for y := range 1080 {
		for x := range 1920 {
			want.Set(x, y, src.At(x, y))
		}
	}
	if !bytes.Equal(bg.Image.Pix, want.Pix) {
		t.Error("the converted backdrop differs from its source")
	}
}

func ycbcr(w, h int) *image.YCbCr {
	img := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = byte(i * 7)
	}
	for i := range img.Cb {
		img.Cb[i], img.Cr[i] = byte(i*3), byte(i*5)
	}
	return img
}
