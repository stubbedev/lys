package wallpaper

import (
	"fmt"
	"image"
	"log"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/rastercache"
	"github.com/stubbedev/lys/lib/render"
)

// A wallpaper on screen is in the buffer the compositor shows, and a
// frame draws it again only when something changes. In between its
// pixels, 33 MB for a 3840x2160 output, have no reader, so once no frame
// has drawn a wallpaper for a while the rasters come to rest: their
// pixels are freed. The next frame waits for them (prepare), the surface
// keeping the one it shows, while they are read back off the loop. They
// are read and not mapped, so a file cut short or a disk that fails is an
// error the raster is made again after, not a SIGBUS that ends the shell.

// prepare reports whether the pixels of r are there to draw, and starts
// reading them back when they are not.
func (rs *rasters) prepare(r *raster) bool {
	rs.use()
	if !r.atRest() {
		return true
	}
	if len(r.readers) == 0 {
		rs.whenRead(r, func(bool) {})
	}
	return false
}

// use puts the rest off by a whole restInterval. The timer fires once
// after the last use, and not at all when no raster can rest.
func (rs *rasters) use() {
	rs.cancelRest()
	for _, r := range rs.live {
		if r.canRest() {
			rs.stopRest = rs.d.every(restInterval, rs.rest)
			return
		}
	}
}

func (rs *rasters) after(d time.Duration, fn func()) {
	var stop func()
	stop = rs.d.every(d, func() {
		stop()
		fn()
	})
}

func (rs *rasters) cancelRest() {
	if rs.stopRest != nil {
		rs.stopRest()
		rs.stopRest = nil
	}
}

// rest frees the pixels of every raster that can read them back.
func (rs *rasters) rest() {
	rs.cancelRest()
	for _, r := range rs.live {
		if !r.canRest() {
			continue
		}
		pix := r.pix
		r.pix, r.image.Pix = memory.Slice[byte]{}, nil
		render.Retire(func() { rs.free(r.key, r.size(), pix) })
	}
}

// whenRead runs then once the pixels of r are in memory: at once when
// they are, else when they have been read back, with false when there was
// no memory even to make them again, a retryInterval later, so that a
// surface that asks again does not do so in a loop. r is held for as long
// as that takes.
func (rs *rasters) whenRead(r *raster, then func(ok bool)) {
	if !r.atRest() {
		rs.use()
		then(true)
		return
	}
	r.readers = append(r.readers, then)
	if len(r.readers) > 1 {
		return
	}
	r.refs++
	again, size := r.again, r.size()
	if !rs.work.Go(rs.d.spawn, func() {
		back, err := rs.readBack(r.key, size, again)
		if err != nil {
			rs.d.invoke(func() {
				log.Printf("wallpaper: the raster of %s cannot be made again yet: %v", r.key.path, err)
				rs.after(retryInterval, func() { rs.answer(r, false) })
			})
			return
		}
		rs.work.Deliver(rs.d.invoke, func() { rs.wake(r, back) }, func() {
			if back.again != again {
				rs.closeReader(r.key, back.again)
			}
			rs.free(r.key, size, back.pix)
			rs.drop(r.key, r)
		})
	}) {
		rs.answer(r, false)
	}
}

// answer runs the readers of r and gives back the reference its read
// held.
func (rs *rasters) answer(r *raster, ok bool) {
	readers := r.readers
	r.readers = nil
	for _, then := range readers {
		then(ok)
	}
	rs.release(r)
}

// wake gives r the pixels of back, which has its size, and saves them
// when they were decoded again.
func (rs *rasters) wake(r, back *raster) {
	if back.again != r.again {
		rs.closeReader(r.key, r.again)
	}
	r.pix, r.image.Pix = back.pix, back.image.Pix
	r.again, r.unsaved = back.again, back.unsaved
	rs.use()
	rs.save(r)
	rs.answer(r, true)
}

// readBack is key's raster of size once more: from again, else from its
// file, else the built-in wallpaper, so that a surface waiting for it is
// never left waiting by a file that is gone.
func (rs *rasters) readBack(key rasterKey, size image.Point, again rastercache.Reader) (*raster, error) {
	img, pix, err := again.Read(&rs.mem)
	if err == nil {
		return &raster{image: render.StillImage{RGBA: img}, pix: pix, again: again}, nil
	}
	log.Printf("wallpaper: decoding %s again: %v", key.path, err)
	r, err := rs.remake(key, size)
	if err == nil {
		return r, nil
	}
	log.Printf("wallpaper: showing the built-in wallpaper for %s: %v", key.path, err)
	return builtinRaster(&rs.mem, target{w: size.X, h: size.Y, scale: key.box.scale})
}

func (rs *rasters) remake(key rasterKey, size image.Point) (*raster, error) {
	if key.path == builtinWallpaper {
		return rs.drawBuiltin(key)
	}
	source, cacheable := rastercache.StatSource(key.path)
	src, err := rs.d.decode(&rs.mem, key.path)
	if err != nil {
		return nil, err
	}
	defer freeSource(key.path, src)
	r, err := rasterize(&rs.mem, src.Image, key.fit, key.box)
	if err != nil {
		return nil, err
	}
	if r.size() != size {
		rs.drop(key, r)
		return nil, fmt.Errorf("%s makes a %v raster now, not the %v one on screen", key.path, r.size(), size)
	}
	if cacheable {
		r.unsaved = &source
	}
	return r, nil
}
