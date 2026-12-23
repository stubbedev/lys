package wallpaper

import (
	"image"
	"log"
	"slices"
	"sync/atomic"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/rastercache"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/internal/handoff"
	"github.com/stubbedev/lys/ui/widget"
)

// rasterKey is what a raster is made for: one file at one fit on one
// device box. Outputs asking for the same key share one raster.
type rasterKey struct {
	path string
	fit  wallpapermode.FitMode
	box  target
}

// raster is a wallpaper ready to draw, its pixels off the Go heap, and
// the number of surfaces that hold it. At rest it keeps its size and
// identity and holds no pixels: again reads them back.
type raster struct {
	key     rasterKey
	image   render.StillImage
	scale   widget.ImageScale
	pix     memory.Slice[byte]
	refs    int
	unsaved *rastercache.Source
	// again reads the pixels once more; nil while memory holds the only
	// copy, which then never rests.
	again rastercache.Reader
	// readers are who waits for the pixels being read back.
	readers []func(ok bool)
}

// size is the raster's pixel size.
func (r *raster) size() image.Point { return r.image.Rect.Size() }

func (r *raster) atRest() bool { return r.image.Pix == nil }

func (r *raster) canRest() bool { return r.again != nil && !r.atRest() }

// rasterDeps are the effects the rasters run through.
type rasterDeps struct {
	// decode reads an image file, its pixels in mem where it can.
	decode func(mem *memory.Shared, path string) (imagedecode.Decoded, error)
	// spawn runs work off the loop.
	spawn func(func())
	// invoke runs fn on the loop.
	invoke func(fn func())
	// forget drops the renderer's copy of a raster nothing draws any
	// more, before its pixels are freed.
	forget func(render.ImageID)
	// every runs fn on the loop once per d until cancel.
	every func(d time.Duration, fn func()) (cancel func())
	cache *rastercache.Cache
	// program is the running program's file; "" when it is not known.
	program string
}

// restInterval is how long after the last frame that drew a wallpaper the
// rasters come to rest.
const restInterval = 5 * time.Second

// retryInterval is how long pixels that could not be made again are left
// before the next try.
const retryInterval = time.Second

type waiter struct {
	ready    func(*raster)
	failed   func()
	decoding func()
}

// rasters makes, shares and frees the wallpaper rasters. A file is
// decoded once for every key asked of it while the decode runs, each
// key is made once while anyone waits for it, and a raster lives while
// a surface holds it. Its methods run on the loop goroutine, close
// once the loop has ended.
type rasters struct {
	d   rasterDeps
	mem memory.Shared
	// work is the decodes and resamples off the loop, and the rasters
	// they made that the loop has not taken yet.
	work handoff.Handoffs
	// live are the rasters held now.
	live map[rasterKey]*raster
	// waiting are the keys being made and who waits for each.
	waiting map[rasterKey][]waiter
	// decoding are the files being decoded and the keys to make from
	// each.
	decoding map[string][]rasterKey
	// stopRest stops the timer the rasters come to rest at, nil while it
	// is not running.
	stopRest func()
}

func newRasters(d rasterDeps) *rasters {
	return &rasters{
		d:        d,
		live:     map[rasterKey]*raster{},
		waiting:  map[rasterKey][]waiter{},
		decoding: map[string][]rasterKey{},
	}
}

// acquire hands ready the raster for key, on the loop, once it is made:
// at once when it is live. ready holds one reference, which it gives
// back with release, whether it shows the raster or not. A file that
// cannot be decoded or rasterized is logged and failed runs instead.
func (rs *rasters) acquire(key rasterKey, ready func(*raster), failed, decoding func()) {
	if r, ok := rs.live[key]; ok {
		r.refs++
		rs.whenRead(r, func(ok bool) {
			if !ok {
				rs.release(r)
				failed()
				return
			}
			ready(r)
		})
		return
	}
	w := waiter{ready: ready, failed: failed, decoding: decoding}
	if waiters, ok := rs.waiting[key]; ok {
		rs.waiting[key] = append(waiters, w)
		if slices.Contains(rs.decoding[key.path], key) {
			decoding()
		}
		return
	}
	rs.waiting[key] = []waiter{w}
	if rs.d.cache == nil || !key.box.reported() {
		rs.compute(key)
		return
	}
	rs.work.Go(rs.d.spawn, func() {
		if rs.work.Closed() {
			return
		}
		r, err := loadRaster(rs.d.cache, &rs.mem, key, cacheKey(key, rs.d.program))
		if err != nil {
			log.Printf("wallpaper: decoding %s again: %v", key.path, err)
		}
		if r == nil {
			rs.d.invoke(func() { rs.compute(key) })
			return
		}
		rs.work.Deliver(rs.d.invoke, func() { rs.made(key, r, nil) }, func() { rs.drop(key, r) })
	})
}

// compute makes key's raster anew: drawn when it is the built-in
// wallpaper, decoded from its file otherwise.
func (rs *rasters) compute(key rasterKey) {
	if key.path != builtinWallpaper {
		rs.decode(key)
		return
	}
	rs.work.Go(rs.d.spawn, func() { rs.deliver(key, func() (*raster, error) { return rs.drawBuiltin(key) }) })
}

func (rs *rasters) drawBuiltin(key rasterKey) (*raster, error) {
	r, err := builtinRaster(&rs.mem, key.box)
	if err != nil {
		return nil, err
	}
	if source, ok := rastercache.StatSource(rs.d.program); ok && key.box.reported() {
		r.unsaved = &source
	}
	return r, nil
}

func (rs *rasters) decode(key rasterKey) {
	for _, w := range rs.waiting[key] {
		w.decoding()
	}
	if keys, ok := rs.decoding[key.path]; ok {
		rs.decoding[key.path] = append(keys, key)
		return
	}
	rs.decoding[key.path] = []rasterKey{key}
	rs.work.Go(rs.d.spawn, func() {
		if rs.work.Closed() {
			return
		}
		source, cacheable := rastercache.StatSource(key.path)
		src, err := rs.d.decode(&rs.mem, key.path)
		if err != nil {
			rs.d.invoke(func() { rs.undecodable(key.path, err) })
			return
		}
		var saved *rastercache.Source
		if cacheable {
			saved = &source
		}
		rs.work.Deliver(rs.d.invoke, func() { rs.decoded(key.path, src, saved) }, func() { freeSource(key.path, src) })
	})
}

// undecodable fails every key asked of path.
func (rs *rasters) undecodable(path string, err error) {
	log.Printf("wallpaper: cannot decode wallpaper %s: %v", path, err)
	keys := rs.decoding[path]
	delete(rs.decoding, path)
	for _, key := range keys {
		rs.fail(key)
	}
}

func (rs *rasters) fail(key rasterKey) {
	waiters := rs.waiting[key]
	delete(rs.waiting, key)
	for _, w := range waiters {
		w.failed()
	}
}

// decoded makes every key asked of path from its decoded image, each
// off the loop, and frees the image once the last of them is made or
// never starts.
func (rs *rasters) decoded(path string, src imagedecode.Decoded, source *rastercache.Source) {
	keys := rs.decoding[path]
	delete(rs.decoding, path)
	var users atomic.Int64
	users.Store(int64(len(keys)) + 1)
	done := func() {
		if users.Add(-1) == 0 {
			freeSource(path, src)
		}
	}
	for _, key := range keys {
		if !rs.work.Go(rs.d.spawn, func() {
			defer done()
			rs.make(key, src.Image, source)
		}) {
			done()
		}
	}
	done()
}

// freeSource frees the decoded image of path; nothing reads it any
// more.
func freeSource(path string, src imagedecode.Decoded) {
	if err := src.Free(); err != nil {
		log.Printf("wallpaper: freeing the decoded %s: %v", path, err)
	}
}

// make rasterizes key from img off the loop and hands the raster to
// the loop, which frees it instead when it never takes it. Nothing is
// made once the rasters are closing.
func (rs *rasters) make(key rasterKey, img image.Image, source *rastercache.Source) {
	rs.deliver(key, func() (*raster, error) {
		r, err := rasterize(&rs.mem, img, key.fit, key.box)
		if err == nil && key.box.reported() {
			r.unsaved = source
		}
		return r, err
	})
}

// deliver runs draw off the loop and hands its raster to the loop, which
// frees it instead when it never takes it.
func (rs *rasters) deliver(key rasterKey, draw func() (*raster, error)) {
	if rs.work.Closed() {
		return
	}
	r, err := draw()
	if err != nil {
		rs.d.invoke(func() { rs.made(key, nil, err) })
		return
	}
	rs.work.Deliver(rs.d.invoke, func() { rs.made(key, r, nil) }, func() { rs.drop(key, r) })
}

// made hands a new raster to everyone waiting for its key, and saves it
// when it came from a decode.
func (rs *rasters) made(key rasterKey, r *raster, err error) {
	if err != nil {
		log.Printf("wallpaper: cannot prepare wallpaper %s: %v", key.path, err)
		rs.fail(key)
		return
	}
	waiters := rs.waiting[key]
	delete(rs.waiting, key)
	r.key, r.refs = key, len(waiters)
	rs.live[key] = r
	rs.use()
	rs.save(r)
	for _, w := range waiters {
		w.ready(r)
	}
}

// save writes a decoded raster to the cache, which then reads it back
// when it has come to rest.
func (rs *rasters) save(r *raster) {
	if rs.d.cache == nil || r.unsaved == nil {
		return
	}
	source := *r.unsaved
	r.unsaved = nil
	r.refs++
	if !rs.work.Go(rs.d.spawn, func() {
		again, err := storeRaster(rs.d.cache, cacheKey(r.key, rs.d.program), r, source)
		if err != nil {
			log.Printf("wallpaper: next login decodes %s again: %v", r.key.path, err)
		}
		rs.work.Deliver(rs.d.invoke, func() {
			r.again = again
			rs.use()
			rs.release(r)
		}, func() {
			r.again = again
			rs.drop(r.key, r)
		})
	}) {
		rs.release(r)
	}
}

// release gives back a reference acquire handed out. The last one
// frees the raster: its holders no longer draw it, so the renderer
// forgets its texture, and its pixels are freed once every List
// recorded until now has ended.
func (rs *rasters) release(r *raster) {
	if r.refs <= 0 {
		panic("wallpaper: release of a raster nobody holds")
	}
	r.refs--
	if r.refs > 0 {
		return
	}
	delete(rs.live, r.key)
	rs.use()
	rs.d.forget(r.image.ID)
	render.Retire(func() { rs.drop(r.key, r) })
}

// drop frees key's raster r, its pixels and what reads them back;
// nothing may read them any more.
func (rs *rasters) drop(key rasterKey, r *raster) {
	rs.closeReader(key, r.again)
	if !r.atRest() {
		rs.free(key, r.size(), r.pix)
	}
}

func (rs *rasters) free(key rasterKey, size image.Point, pix memory.Slice[byte]) {
	if err := offheap.Free(&rs.mem, pix); err != nil {
		log.Printf("wallpaper: freeing the %v raster of %s: %v", size, key.path, err)
	}
}

func (rs *rasters) closeReader(key rasterKey, again rastercache.Reader) {
	if again == nil {
		return
	}
	if err := again.Close(); err != nil {
		log.Printf("wallpaper: closing the kept raster of %s: %v", key.path, err)
	}
}

// close ends the rasters once the loop has ended: no decode or
// resample starts any more, those running are waited for, and every
// raster they made that the loop never took is freed.
func (rs *rasters) close() {
	rs.cancelRest()
	rs.work.Close()
}
