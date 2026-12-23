package lockview

import (
	"bytes"
	"errors"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/rastercache"
	"github.com/stubbedev/lys/lib/testbuild"
)

const testSigma = 4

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
	bg, err := b.Load(&mem, path, testSigma, outputs)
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
	if err := os.WriteFile(cachedFile(t, dir), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if again := loadedPixels(t, b, path, image.Pt(256, 144)); !bytes.Equal(again, made) || c.decodes != 2 {
		t.Errorf("a damaged cache file: %d decodes, same pixels %v; want it made again", c.decodes, bytes.Equal(again, made))
	}
}

func standBy(t *testing.T, b Backdrops, mem *memory.Shared, path string) *PendingBackdrop {
	t.Helper()
	p := b.StandBy(mem, imageLogin(path), "", []image.Point{{256, 144}})
	<-p.done
	if p.err != nil {
		t.Fatal(p.err)
	}
	return p
}

func takenPixels(t *testing.T, p *PendingBackdrop) []byte {
	t.Helper()
	bg, err := p.Take()
	if err != nil || bg == nil {
		t.Fatalf("took %v, %v", bg, err)
	}
	pix := bytes.Clone(bg.Image.Pix)
	if err := bg.Free(); err != nil {
		t.Fatal(err)
	}
	return pix
}

func requireNothingHeld(t *testing.T, mem *memory.Shared, when string) {
	t.Helper()
	if st := mem.Stats(); st != (memory.Stats{}) {
		t.Errorf("%s: %+v held off the heap, want nothing", when, st)
	}
}

func cachedFile(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("the cache holds %v, %v", entries, err)
	}
	return filepath.Join(dir, entries[0].Name())
}

func TestAStandingByBackdropHoldsNoPixels(t *testing.T) {
	path := copiedPhoto(t)
	var c countedDecodes
	b := c.backdrops(rastercache.New(t.TempDir()))
	var mem memory.Shared
	var pixels [2][]byte
	for i, when := range []string{"the backdrop just made", "the backdrop from the cache"} {
		p := standBy(t, b, &mem, path)
		requireNothingHeld(t, &mem, when)
		pixels[i] = takenPixels(t, p)
		requireNothingHeld(t, &mem, when+", freed")
	}
	if c.decodes != 1 {
		t.Errorf("two standbys decoded %d times, want once", c.decodes)
	}
	if want := loadedPixels(t, c.backdrops(nil), path, image.Pt(256, 144)); !bytes.Equal(pixels[0], want) || !bytes.Equal(pixels[1], want) {
		t.Error("a backdrop that stood by differs from the one made")
	}
}

func TestAStandingByBackdropOutlivesItsFiles(t *testing.T) {
	path, dir := copiedPhoto(t), t.TempDir()
	var c countedDecodes
	b := c.backdrops(rastercache.New(dir))
	want := loadedPixels(t, b, path, image.Pt(256, 144))
	var mem memory.Shared
	for name, change := range map[string]func(file string) error{
		"pruned": os.Remove,
		"replaced": func(file string) error {
			next := filepath.Join(t.TempDir(), "next")
			if err := os.WriteFile(next, []byte("another raster"), 0o600); err != nil {
				return err
			}
			return os.Rename(next, file)
		},
	} {
		loadedPixels(t, b, path, image.Pt(256, 144))
		p := standBy(t, b, &mem, path)
		decodes := c.decodes
		if err := change(cachedFile(t, dir)); err != nil {
			t.Fatal(err)
		}
		if got := takenPixels(t, p); !bytes.Equal(got, want) || c.decodes != decodes {
			t.Errorf("%s: same pixels %v after %d more decodes, want them unchanged", name, bytes.Equal(got, want), c.decodes-decodes)
		}
	}
}

func TestAStandingByBackdropCutShortIsMadeAgain(t *testing.T) {
	path, dir := copiedPhoto(t), t.TempDir()
	var c countedDecodes
	var mem memory.Shared
	b := c.backdrops(rastercache.New(dir))
	want := loadedPixels(t, b, path, image.Pt(256, 144))
	p := standBy(t, b, &mem, path)
	if err := os.Truncate(cachedFile(t, dir), 4096); err != nil {
		t.Fatal(err)
	}
	if got := takenPixels(t, p); !bytes.Equal(got, want) || c.decodes != 2 {
		t.Errorf("same pixels %v after %d decodes, want it made again", bytes.Equal(got, want), c.decodes)
	}

	p = standBy(t, b, &mem, path)
	if err := errors.Join(os.Truncate(cachedFile(t, dir), 4096), os.Remove(path)); err != nil {
		t.Fatal(err)
	}
	if bg, err := p.Take(); bg != nil || err == nil {
		t.Errorf("took %v, %v with neither the cache nor the source readable; want an error", bg, err)
	}
	requireNothingHeld(t, &mem, "nothing readable")
}

func TestWithoutACachedCopyABackdropStandsByInMemory(t *testing.T) {
	path := copiedPhoto(t)
	for name, cache := range map[string]*rastercache.Cache{
		"no cache":         nil,
		"unwritable cache": rastercache.New(filepath.Join(t.TempDir(), "missing")),
	} {
		var c countedDecodes
		var mem memory.Shared
		p := standBy(t, c.backdrops(cache), &mem, path)
		if live := mem.Stats().Live; live != 1 {
			t.Errorf("%s: %d allocations while standing by, want the backdrop", name, live)
		}
		if len(takenPixels(t, p)) == 0 || c.decodes != 1 {
			t.Errorf("%s: decoded %d times, want the backdrop made once", name, c.decodes)
		}
	}
}

func TestAStandingByBackdropIsDiscardedUnread(t *testing.T) {
	var c countedDecodes
	var mem memory.Shared
	p := standBy(t, c.backdrops(rastercache.New(t.TempDir())), &mem, copiedPhoto(t))
	if err := p.Discard(); err != nil {
		t.Fatal(err)
	}
	if err := p.parked.stored.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("closing the discarded raster again: %v, want it closed already", err)
	}
	if bg, err := p.Take(); bg != nil || err != nil {
		t.Errorf("took a discarded backdrop: %v, %v", bg, err)
	}
	if p := c.backdrops(nil).StandBy(&mem, config.DefaultsLogin(), "/wallpaper.png", nil); p != nil {
		t.Error("the color background stands a backdrop by")
	}
}

type hungRaster struct {
	answer chan struct{}
	closed bool
}

func (h *hungRaster) Read(mem *memory.Shared) (*image.RGBA, memory.Slice[byte], error) {
	<-h.answer
	return offheap.NewRGBA(mem, 4, 4)
}

func (h *hungRaster) Close() error { h.closed = true; return nil }

func TestACachedBackdropThatIsNeverReadDoesNotHoldTheLockUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var mem memory.Shared
		hung := &hungRaster{answer: make(chan struct{})}
		p := pend(func(p *PendingBackdrop) {
			p.parked = &parkedBackdrop{path: "/a", stored: hung, mem: &mem, remake: func() (*Backdrop, error) {
				t.Error("made the backdrop again from a disk that does not answer")
				return nil, nil
			}}
		})
		if bg, err := p.Take(); bg != nil || err == nil {
			t.Errorf("took %v, %v from a disk that does not answer; want an error", bg, err)
		}
		close(hung.answer)
		synctest.Wait()
		requireNothingHeld(t, &mem, "the answer came too late")
		if !hung.closed {
			t.Error("the raster read too late is still open")
		}
	})
}

func imageLogin(path string) config.LoginConfig {
	l := config.DefaultsLogin()
	blur, err := config.NewLockBlur(testSigma)
	if err != nil {
		panic(err)
	}
	l.Blur = blur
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
