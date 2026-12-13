package gpu

import (
	"image"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// atlasSize is an atlas page's width and height.
const atlasSize = 2048

// atlasStillMax is the widest and tallest still image the still atlas
// holds; a bigger one gets a texture of its own.
const atlasStillMax = 256

// shelfStep rounds a shelf's height, so rasters of nearby heights share one.
const shelfStep = 4

// shelf is a row of the atlas page: rasters packed left to right, the
// ones it holds, and the segment that last drew from it.
type shelf struct {
	y, h, x int
	keys    []imageKey
	used    uint64
}

type atlasSlot struct {
	at    image.Point
	shelf int
}

// texelFormat is a sampled surface's format and the bytes of one of its
// texels.
type texelFormat struct {
	format vk.Format
	bytes  int
}

var (
	// maskTexels are coverage, one byte a pixel the shaders read as red.
	maskTexels = texelFormat{vk.FormatR8Unorm, 1}
	// stillTexels are R, G, B, A in memory as *image.RGBA holds them, so
	// an upload is a copy.
	stillTexels = texelFormat{vk.FormatR8g8b8a8Unorm, 4}
)

// atlas is a page of small rasters the device keeps across frames:
// each is uploaded once and drawn from where it was placed, keyed by its
// identity and rect, so draws of many of them share one texture and
// batch into one draw. A full page gives up its least recently drawn
// shelf, not everything on it. The device keeps one of coverage masks
// and one of still images.
type atlas struct {
	texels texelFormat
	// size is the page's width and height, atlasSize unless a test
	// shrinks it before the first raster.
	size    int
	page    *surface
	slots   map[imageKey]atlasSlot
	shelves []shelf
	bottom  int
	// segment numbers the segments recorded, for shelves' use, drawn
	// the last segment that drew from the page and swept the segment of
	// the last Trim; evictions and resets count what gave way.
	segment, drawn, swept uint64
	evictions, resets     int
}

// place packs a w x h raster, in a shelf of its height with room, a new
// one, or the least recently drawn one that fits, which it empties
// first; false when no shelf can take it. flush submits the segment
// recording, which must go first when the shelf it empties was drawn
// from by it.
func (a *atlas) place(key imageKey, w, h int, flush func() bool) (image.Point, bool) {
	sh := (h + shelfStep - 1) / shelfStep * shelfStep
	for i := range a.shelves {
		s := &a.shelves[i]
		if s.h == sh && s.x+w <= a.size {
			return a.put(i, key, w), true
		}
	}
	if a.bottom+sh <= a.size {
		a.shelves = append(a.shelves, shelf{y: a.bottom, h: sh})
		a.bottom += sh
		return a.put(len(a.shelves)-1, key, w), true
	}
	victim := -1
	for i := range a.shelves {
		s := &a.shelves[i]
		if s.h >= sh && s.h <= 2*sh && (victim < 0 || s.used < a.shelves[victim].used) {
			victim = i
		}
	}
	if victim < 0 {
		return image.Point{}, false
	}
	if a.segment == a.shelves[victim].used && !flush() {
		return image.Point{}, false
	}
	s := &a.shelves[victim]
	for _, gone := range s.keys {
		delete(a.slots, gone)
	}
	s.keys, s.x = s.keys[:0], 0
	a.evictions++
	return a.put(victim, key, w), true
}

func (a *atlas) put(i int, key imageKey, w int) image.Point {
	s := &a.shelves[i]
	at := image.Pt(s.x, s.y)
	s.x += w
	s.keys = append(s.keys, key)
	s.used = a.segment
	a.slots[key] = atlasSlot{at: at, shelf: i}
	return at
}

// reset empties the page; nothing drawn from it may still be pending.
func (a *atlas) reset() {
	a.resets++
	clear(a.slots)
	a.shelves, a.bottom = a.shelves[:0], 0
}

// forget drops the slots of the rasters whose identity gone holds.
func (a *atlas) forget(gone map[render.ImageID]struct{}) {
	for key, slot := range a.slots {
		if _, ok := gone[key.id]; !ok {
			continue
		}
		delete(a.slots, key)
		s := &a.shelves[slot.shelf]
		for i, have := range s.keys {
			if have == key {
				s.keys[i] = s.keys[len(s.keys)-1]
				s.keys = s.keys[:len(s.keys)-1]
				break
			}
		}
	}
}

// sweep frees the page when no frame drew from it since the last sweep,
// once nothing pending reads it.
func (a *atlas) sweep(d *Device) {
	if a.page != nil && a.drawn < a.swept {
		d.retire(a.page)
		a.page = nil
		a.reset()
	}
	a.swept = a.segment
}

func (a *atlas) close() {
	if a.page != nil {
		a.page.close()
		a.page = nil
	}
}

// slot is where the w x h raster of key sits on a's page, uploading it
// first, through fill writing its bytes, if it is new; false for a
// raster no page holds or after an error.
func (f *frame) slot(a *atlas, key imageKey, w, h int, fill func(out []byte)) (image.Point, bool) {
	if a.page == nil {
		if a.size == 0 {
			a.size = atlasSize
		}
		s, err := f.d.newSampledSurface(a.size, a.size, a.texels.format)
		if err == nil {
			err = s.ready()
		}
		if err != nil {
			f.fail(err)
			return image.Point{}, false
		}
		a.page = s
		if a.slots == nil {
			a.slots = map[imageKey]atlasSlot{}
		}
	}
	if slot, ok := a.slots[key]; ok {
		a.drawn = a.segment
		a.shelves[slot.shelf].used = a.segment
		return slot.at, true
	}
	if w > a.size || h > a.size {
		return image.Point{}, false
	}
	flush := func() bool {
		f.err = f.flushSegment()
		return f.err == nil
	}
	at, ok := a.place(key, w, h, flush)
	if !ok {
		if f.err != nil || !flush() {
			return image.Point{}, false
		}
		a.reset()
		if at, ok = a.place(key, w, h, flush); !ok {
			return image.Point{}, false
		}
	}
	a.drawn = a.segment
	f.stats.textureUploads++
	out, off := f.stage(w * h * a.texels.bytes)
	if out == nil {
		return image.Point{}, false
	}
	f.uploads = append(f.uploads, upload{dst: a.page, region: image.Rect(at.X, at.Y, at.X+w, at.Y+h), offset: off, rowLength: w})
	fill(out)
	return at, true
}

// maskSlot is where m sits on the mask atlas page, uploading it first if
// it is new; false for a mask no page holds or after an error.
func (f *frame) maskSlot(m render.CoverageMask) (image.Point, bool) {
	w, h := m.Size()
	return f.slot(&f.d.masks, imageKey{id: m.ID()}, w, h, func(out []byte) {
		f.stats.maskBytes += len(out)
		copy(out, m.Pix())
	})
}

// atlased reports whether img's pixels live on the still atlas: a still
// with an identity, no wider or taller than atlasStillMax.
func atlased(img render.StillImage) bool {
	b := img.Rect
	return img.ID != 0 && !b.Empty() && b.Dx() <= atlasStillMax && b.Dy() <= atlasStillMax
}

// stillSlot is where img, which atlased holds, sits on the still atlas
// page, uploading it first if it is new; false after an error.
func (f *frame) stillSlot(img render.StillImage) (image.Point, bool) {
	t := rgbaTexels(img.RGBA)
	b := t.rect
	return f.slot(&f.d.stills, t.key(img.ID), b.Dx(), b.Dy(), func(out []byte) {
		f.stats.imageBytes += len(out)
		copyRows(out, t, b)
	})
}
