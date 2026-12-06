// Package imgcache caches decoded raster images and the resampled
// rasters widget.Image paints from, under one shared LRU budget. It is
// the raster-image counterpart of internal/icons: same shape (a keyed
// map with sticky decode failures), but entries evict
// least-recently-used under a byte budget, because media widgets swap
// album art and avatars far more often than themes move.
package imgcache

import (
	"fmt"
	"image"
	"image/draw"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render"
	memory "github.com/stubbedev/memory-go"
)

// DefaultByteLimit is the process-wide budget: 64 MiB of decoded and
// resampled pixels.
const DefaultByteLimit = 64 << 20

// RasterKey identifies one resampled raster: the source it was derived
// from (and which frame of an animated source), the source rectangle
// that was sampled, and the device-pixel size it was resampled into.
// The device scale is implied by W and H: identical keys want
// identical pixels. InvalidateSource drops every frame of a source. A
// raster that never changes may name its source by Image, its identity,
// instead of Source and Frame.
type RasterKey struct {
	Source string
	Frame  int
	Image  render.ImageID
	Src    image.Rectangle
	W, H   int
}

// entryKey is a cache key: a string for decoded sources, a RasterKey
// for resampled rasters. Both are comparable, so one map holds both.
type entryKey = any

type entry struct {
	img image.Image // decoded source, or the resampled still image
	err error       // sticky decode failure (sources only)
	// mem holds a resampled raster's pixels off the Go heap, in the
	// cache's pixels; empty for a source.
	mem memory.Slice[byte]
}

// Cache memoizes decoded sources and resampled rasters under one
// byte-budget LRU (lib/lru). It is safe for concurrent use: the decode
// goroutine of an async image load consults it off the loop goroutine,
// while paints read it on the loop.
//
// Failures stick: a source that failed to decode keeps its error until
// InvalidateSource, Reset, or eviction drops it, so a corrupt file
// costs one decode attempt, not one per frame.
type Cache struct {
	entries *lru.Cache[entryKey, entry]

	// pixels holds the resampled rasters off the Go heap: the cache
	// owns them outright (a widget draws one per paint and keeps
	// none), so eviction hands their pages back rather than leaving
	// them to raise the GC's heap goal.
	pixels memory.Shared
	// forget drops an evicted raster's GPU texture (SetForget).
	forget atomic.Pointer[func(render.ImageID)]

	hits, misses atomic.Int64
}

// New returns a cache with the default budget.
func New() *Cache { return newWithBudget(DefaultByteLimit) }

func newWithBudget(budget int) *Cache {
	c := &Cache{}
	c.entries = lru.NewEvicting(budget, func(_ entryKey, e entry) { c.release(e) })
	return c
}

var (
	defaultCache *Cache
	defaultOnce  sync.Once
)

// Default returns the process-wide cache widget.Image resolves through.
func Default() *Cache {
	defaultOnce.Do(func() { defaultCache = New() })
	return defaultCache
}

// Source returns the decoded form of the source called key, calling
// decode once on a miss. Whatever decode returns is normalized into an
// *image.RGBA (premultiplied, the canvas's format) so the byte
// accounting is exact and every consumer blends uniformly. An empty key
// skips the cache and decodes every call. A failure costs its key's
// length, so failures alone still fill the budget.
func (c *Cache) Source(key string, decode func() (image.Image, error)) (image.Image, error) {
	if key == "" {
		return decode()
	}
	if e, ok := c.entries.Get(key); ok {
		c.hits.Add(1)
		return e.img, e.err
	}
	c.misses.Add(1)
	img, err := decode()
	rgba, size := normalize(img)
	if rgba == nil {
		size = len(key)
	}
	kept, _ := c.entries.Add(key, entry{img: rgba, err: err}, size)
	return kept.img, kept.err
}

// Raster returns the resampled raster for key, key.W x key.H, as a
// still image with its own identity, so every widget drawing it shares
// one GPU texture. On a miss fill writes the pixels into the cache's
// own memory, off the Go heap. A raster is valid for the frame that
// draws it: eviction frees it once every recording that might draw it
// has ended (render.Retire), so a caller draws it and keeps nothing.
func (c *Cache) Raster(key RasterKey, fill func(dst *image.RGBA) error) (render.StillImage, error) {
	if raster, ok := c.Peek(key); ok {
		return raster, nil
	}
	c.misses.Add(1)
	mem, err := memory.MakeSlice[byte](&c.pixels, 4*key.W*key.H)
	if err != nil {
		return render.StillImage{}, fmt.Errorf("imgcache: a %dx%d raster: %w", key.W, key.H, err)
	}
	dst := &image.RGBA{Pix: mem.Elems(), Stride: 4 * key.W, Rect: image.Rect(0, 0, key.W, key.H)}
	if err := fill(dst); err != nil {
		c.free(mem)
		return render.StillImage{}, fmt.Errorf("imgcache: resample %s into %dx%d: %w", key.Source, key.W, key.H, err)
	}
	img := render.NewStillImage(dst)
	kept, added := c.entries.Add(key, entry{img: img, mem: mem}, pixelBytes(img.Rect))
	if !added {
		c.free(mem)
	}
	raster, _ := kept.img.(render.StillImage)
	return raster, nil
}

// Peek returns the raster cached for key, resampling nothing: false
// on a miss, which Raster fills.
func (c *Cache) Peek(key RasterKey) (render.StillImage, bool) {
	e, ok := c.entries.Get(key)
	if !ok {
		return render.StillImage{}, false
	}
	c.hits.Add(1)
	raster, _ := e.img.(render.StillImage)
	return raster, true
}

// SetForget sets what drops an evicted raster's GPU texture, nil for
// nothing: the GPU renderer's device, while one draws. It is called on
// whichever goroutine evicts. The returned function removes this one and
// leaves a later install in place.
func (c *Cache) SetForget(forget func(render.ImageID)) (remove func()) {
	if forget == nil {
		c.forget.Store(nil)
		return func() {}
	}
	installed := &forget
	c.forget.Store(installed)
	return func() { c.forget.CompareAndSwap(installed, nil) }
}

// free hands mem back once no recording can draw it.
func (c *Cache) free(mem memory.Slice[byte]) {
	render.Retire(func() {
		if err := memory.FreeSlice(&c.pixels, mem); err != nil {
			panic(fmt.Sprintf("imgcache: free a raster: %v", err))
		}
	})
}

// InvalidateSource drops the decoded source called key and every
// raster derived from it. SetImage calls it so a swapped source cannot
// leave stale pixels behind.
func (c *Cache) InvalidateSource(key string) {
	c.removeWhere(func(k entryKey) bool {
		rk, raster := k.(RasterKey)
		return k == entryKey(key) || raster && rk.Source == key
	})
}

// Reset drops every entry.
func (c *Cache) Reset() { c.removeWhere(func(entryKey) bool { return true }) }

func (c *Cache) removeWhere(doomed func(entryKey) bool) {
	var keys []entryKey
	c.entries.Each(func(k entryKey, _ entry) {
		if doomed(k) {
			keys = append(keys, k)
		}
	})
	for _, k := range keys {
		if e, ok := c.entries.Remove(k); ok {
			c.release(e)
		}
	}
}

// HasSource reports whether the source called key is cached (tests).
func (c *Cache) HasSource(key string) bool { return c.has(key) }

// HasRaster reports whether the raster key is cached (tests).
func (c *Cache) HasRaster(key RasterKey) bool { return c.has(key) }

func (c *Cache) has(key entryKey) bool {
	found := false
	c.entries.Each(func(k entryKey, _ entry) { found = found || k == key })
	return found
}

// Stats returns the cumulative hit and miss counts. A paint that hits
// the cache must not re-resample; tests read the miss counter to pin
// that.
func (c *Cache) Stats() (hits, misses int) {
	return int(c.hits.Load()), int(c.misses.Load())
}

// Len returns the number of cached sources and rasters (tests).
func (c *Cache) Len() (sources, rasters int) {
	c.entries.Each(func(k entryKey, _ entry) {
		if _, ok := k.(RasterKey); ok {
			rasters++
			return
		}
		sources++
	})
	return sources, rasters
}

// Bytes returns the budgeted byte total of everything cached (tests).
func (c *Cache) Bytes() int { return c.entries.Cost() }

// release frees an evicted raster's pixels and drops its texture; a
// source's are the Go heap's to collect.
func (c *Cache) release(e entry) {
	if e.mem.Len() == 0 {
		return
	}
	if raster, ok := e.img.(render.StillImage); ok {
		if forget := c.forget.Load(); forget != nil {
			(*forget)(raster.ID)
		}
	}
	c.free(e.mem)
}

// normalize converts a decoded image into a premultiplied still image
// with an identity, which every widget showing it shares, and reports
// its byte cost. A nil input (a decode failure) costs zero. An image
// that reports its own cost (an animation's frames) is kept as is:
// flattening it would drop all but its first frame.
func normalize(img image.Image) (image.Image, int) {
	if img == nil {
		return nil, 0
	}
	if c, ok := img.(interface{ PixelBytes() int }); ok {
		return img, c.PixelBytes()
	}
	switch v := img.(type) {
	case render.StillImage:
		if v.ID == 0 {
			v.ID = render.NewImageID()
		}
		return v, pixelBytes(v.Rect)
	case *image.RGBA:
		return render.NewStillImage(v), pixelBytes(v.Rect)
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return render.NewStillImage(rgba), pixelBytes(rgba.Rect)
}

func pixelBytes(r image.Rectangle) int {
	if r.Empty() {
		return 0
	}
	// RGBA packs 4 bytes per pixel, Dx per row.
	return r.Dy() * 4 * r.Dx()
}
