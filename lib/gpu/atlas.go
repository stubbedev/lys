package gpu

import (
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// atlasStart is the width and height an atlas page starts at, and
// atlasLimit the most it doubles to.
const (
	atlasStart = 512
	atlasLimit = 2048
)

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

// atlas is a square page of small rasters the device keeps across
// frames: each is uploaded once and drawn from where it was placed, keyed
// by its identity and rect, so draws of many of them share one texture and
// batch into one draw. A full page doubles, its rasters copied to the same
// place on the bigger one, and at its limit gives up its least recently
// drawn shelf, not everything on it. Trim drops the page. The device keeps
// one of coverage masks and one of still images.
type atlas struct {
	texels texelFormat
	// limit is the most the page's side doubles to, atlasLimit unless a
	// test lowers it before the first raster.
	limit   int
	page    *surface
	slots   map[imageKey]atlasSlot
	shelves []shelf
	bottom  int
	// segment numbers the segments recorded, for shelves' use; evictions
	// and resets count what gave way.
	segment           uint64
	evictions, resets int
}

// newAtlas is an atlas of rasters in texels, with no page yet.
func newAtlas(texels texelFormat) atlas {
	return atlas{texels: texels, limit: atlasLimit, slots: map[imageKey]atlasSlot{}}
}

// shelfHeight is the height of the shelf a raster h high goes on.
func shelfHeight(h int) int { return (h + shelfStep - 1) / shelfStep * shelfStep }

// room is the shelf with room for a w x h raster on a page of side size,
// len(a.shelves) for a new one; false when it has none.
func (a *atlas) room(size, w, h int) (int, bool) {
	sh := shelfHeight(h)
	for i := range a.shelves {
		if s := &a.shelves[i]; s.h == sh && s.x+w <= size {
			return i, true
		}
	}
	return len(a.shelves), w <= size && a.bottom+sh <= size
}

// sideFor is the side the page takes for a w x h raster: its own while it
// has room, else doubled until it does, at most to limit.
func (a *atlas) sideFor(w, h int) int {
	side := min(atlasStart, a.limit)
	if a.page != nil {
		side = a.page.w
	}
	for side < a.limit {
		if _, ok := a.room(side, w, h); ok {
			break
		}
		side = min(2*side, a.limit)
	}
	return side
}

// place packs a w x h raster, in a shelf of its height with room, a new
// one, or the least recently drawn one that fits, which it empties
// first; false when no shelf can take it. flush submits the segment
// recording, which must go first when the shelf it empties was drawn
// from by it.
func (a *atlas) place(key imageKey, w, h int, flush func() bool) (image.Point, bool) {
	sh := shelfHeight(h)
	if i, ok := a.room(a.page.w, w, h); ok {
		if i == len(a.shelves) {
			a.shelves = append(a.shelves, shelf{y: a.bottom, h: sh})
			a.bottom += sh
		}
		return a.put(i, key, w), true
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
	a.clear()
}

func (a *atlas) clear() {
	clear(a.slots)
	a.shelves, a.bottom = a.shelves[:0], 0
}

// forget drops the slots of the rasters whose identity gone holds, and
// takes back a shelf left with none, so rasters that come and go do not
// grow the page. It runs between frames: a segment still recording may
// draw from what it takes back.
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
		if len(s.keys) == 0 {
			s.x = 0
		}
	}
}

// drop frees the page, once nothing pending reads it, and all it held:
// the next raster drawn starts a new one.
func (a *atlas) drop(d *Device) {
	if a.page == nil {
		return
	}
	d.retire(a.page)
	a.page = nil
	a.clear()
}

// dropAtlases drops both atlases.
func (d *Device) dropAtlases() {
	d.masks.drop(d)
	d.stills.drop(d)
}

func (a *atlas) close() {
	if a.page != nil {
		a.page.close()
		a.page = nil
	}
}

// fitAtlas gives a a page of the side a w x h raster takes: its own, or a
// new one, the rasters of a smaller one before it moved there. The
// segment's uploads go to the new page and its draws sample it, so a page
// that grows splits no draw, and one no submission wrote yet has nothing
// to copy; false after an error.
func (f *frame) fitAtlas(a *atlas, w, h int) bool {
	side, old := a.sideFor(w, h), a.page
	if old != nil && old.w == side {
		return true
	}
	page, err := f.d.newSampledSurface(side, side, a.texels.format)
	if err != nil {
		f.fail(fmt.Errorf("gpu: a %d-pixel atlas page: %w", side, err))
		return false
	}
	if err := page.ready(); err != nil {
		page.close()
		f.fail(fmt.Errorf("gpu: a %d-pixel atlas page: %w", side, err))
		return false
	}
	a.page = page
	if old == nil {
		return true
	}
	f.repoint(old, page)
	if old.layout != vk.ImageLayoutUndefined {
		f.moves = append(f.moves, step{kind: stepCopy, src: old, dst: page, region: image.Rect(0, 0, old.w, a.bottom)})
	}
	f.d.retire(old)
	return true
}

// slot is where the w x h raster of key sits on a's page, uploading it
// first, through fill writing its bytes, if it is new; false for a
// raster no page holds or after an error.
func (f *frame) slot(a *atlas, key imageKey, w, h int, fill func(out []byte)) (image.Point, bool) {
	if slot, ok := a.slots[key]; ok {
		a.shelves[slot.shelf].used = a.segment
		return slot.at, true
	}
	if w > a.limit || h > a.limit || !f.fitAtlas(a, w, h) {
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
