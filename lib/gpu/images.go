package gpu

import (
	"cmp"
	"image"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// maxImages bounds the image textures kept, well inside the descriptor
// sets (maxSurfaces) the device's layers and targets share.
const maxImages = maxSurfaces / 2

// imageTexture is an uploaded *image.RGBA, the version its pixels were
// uploaded at and the frame it last drew.
type imageTexture struct {
	s       *surface
	version uint64
	used    uint64
	// readyAfter is the submission that uploads the pixels of a still a worker
	// copied, which draws once it has finished.
	readyAfter uint64
}

// images are the device's uploaded still and versioned images
// (render.StillImage, render.VersionedImage), keyed by their raster's
// identity and rect, so a sub-image drawn anew each frame finds its
// texture.
type images struct {
	byImage map[imageKey]*imageTexture
	stills  stillUploads
	frames  uint64
	swept   uint64
	// limit is the most textures kept, maxImages unless a test lowers
	// it.
	limit int
}

// imageKey is which raster's pixels within rect a texture holds: the
// raster's ImageID, or for a raster without one its first pixel's
// memory and its stride, which the key keeps reachable.
type imageKey struct {
	id     render.ImageID
	pix    *uint8
	stride int
	rect   image.Rectangle
}

// texels are a raster's premultiplied pixels as memory holds them,
// stride bytes a row from rect's first, and the format a texture of
// them takes: an *image.RGBA's R, G, B, A or a canvas's B, G, R, A.
type texels struct {
	pix    []byte
	stride int
	rect   image.Rectangle
	format vk.Format
}

// rgbaTexels are img's pixels.
func rgbaTexels(img *image.RGBA) texels {
	return texels{pix: img.Pix, stride: img.Stride, rect: img.Rect, format: stillTexels.format}
}

// retainedTexels are a retained canvas's pixels as frame drew them.
func retainedTexels(frame render.RetainedFrame) texels {
	pix, stride, area := frame.Pixels()
	return texels{pix: pix, stride: stride, rect: image.Rect(area.X, area.Y, area.X+area.W, area.Y+area.H), format: surfaceFormat}
}

// offset is where the pixel at (x, y) starts in pix.
func (t texels) offset(x, y int) int { return (y-t.rect.Min.Y)*t.stride + (x-t.rect.Min.X)*4 }

// key is the key of t's pixels, of raster identity id.
func (t texels) key(id render.ImageID) imageKey {
	if id != 0 {
		return imageKey{id: id, rect: t.rect}
	}
	return imageKey{pix: &t.pix[t.offset(t.rect.Min.X, t.rect.Min.Y)], stride: t.stride, rect: t.rect}
}

// imageTexture is t's pixels at version on the GPU, uploading them on
// their first draw and again when the version moves, then only dirty
// when the texture holds version dirtySince. id is the raster's
// identity, zero for one identified by its pixels' address. A texture
// this frame already drew at another version cannot change under that
// draw, so the image then has none.
func (f *frame) imageTexture(t texels, id render.ImageID, version, dirtySince uint64, dirty image.Rectangle) (*surface, bool) {
	b := t.rect
	if b.Empty() || len(t.pix) == 0 {
		return nil, false
	}
	ims := &f.d.images
	key := t.key(id)
	if tex, ok := ims.byImage[key]; ok {
		if tex.readyAfter > f.d.completed && !f.whole {
			f.d.incomplete = true
			return nil, true
		}
		if tex.version != version {
			if tex.used == ims.frames {
				return nil, false
			}
			area := b
			if tex.version == dirtySince && dirty.In(b) && !dirty.Empty() {
				area = dirty
			}
			tex.version = version
			f.stageImage(key, tex.s, t, area)
		}
		tex.used = ims.frames
		return tex.s, true
	}
	if version == 0 && id != 0 {
		upload, onItsWay := ims.stills.pending[key]
		if onItsWay && f.whole {
			upload.dropped = true
		} else if onItsWay || !f.affords(b.Dx()*b.Dy()*4) {
			f.d.incomplete = true
			f.d.startStillUpload(key, t)
			return nil, true
		}
	}
	if ims.limit == 0 {
		ims.limit = maxImages
	}
	if len(ims.byImage) >= ims.limit {
		f.d.evictLRU()
	}
	s, err := f.d.newSampledSurface(b.Dx(), b.Dy(), t.format)
	if err == nil {
		err = s.ready()
	}
	if err != nil {
		f.fail(err)
		return nil, false
	}
	if ims.byImage == nil {
		ims.byImage = map[imageKey]*imageTexture{}
	}
	ims.byImage[key] = &imageTexture{s: s, version: version, used: ims.frames}
	f.stageImage(key, s, t, b)
	return s, true
}

// stageImage uploads the pixels of area, within t's rect, into s, the
// texture of key.
func (f *frame) stageImage(key imageKey, s *surface, t texels, area image.Rectangle) {
	f.stagedImages = append(f.stagedImages, key)
	f.stats.textureUploads++
	n := area.Dx() * area.Dy() * 4
	f.stats.imageBytes += n
	out, off := f.stage(n)
	if out == nil {
		return
	}
	f.uploads = append(f.uploads, upload{dst: s, region: area.Sub(t.rect.Min), offset: off, rowLength: area.Dx()})
	copyRows(out, t, area)
}

// copyRows packs the rows of area, within t's rect, into out.
func copyRows(out []byte, t texels, area image.Rectangle) {
	row := area.Dx() * 4
	for y := area.Min.Y; y < area.Max.Y; y++ {
		at := t.offset(area.Min.X, y)
		copy(out[(y-area.Min.Y)*row:], t.pix[at:at+row])
	}
}

// evictLRU frees the least recently drawn quarter of the textures no
// draw of this frame refers to.
func (d *Device) evictLRU() {
	ims := &d.images
	keys := make([]imageKey, 0, len(ims.byImage))
	for key, t := range ims.byImage {
		if t.used != ims.frames {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b imageKey) int { return cmp.Compare(ims.byImage[a].used, ims.byImage[b].used) })
	for _, key := range keys[:min(len(keys), max(1, ims.limit/4))] {
		d.retire(ims.byImage[key].s)
		delete(ims.byImage, key)
	}
}

// Forget drops what the device keeps for the raster of identity id,
// its textures and its atlas slots, once the frame the device is
// drawing, or else its next one, is done: an owner that frees the
// raster (render.Retire) frees the GPU copy with it rather than leaving
// it to the maxImages bound or Trim, and a List recorded before the eviction still draws
// from the texture in that frame. A List still open after that frame
// that draws the raster uploads it again, from pixels Retire keeps
// until that List ends. It is safe from
// any goroutine. Zero, no identity, panics: a raster without one is
// kept by its pixels' address and is the garbage collector's to free.
func (d *Device) Forget(id render.ImageID) {
	if id == 0 {
		panic("gpu: Forget of a raster without an ImageID")
	}
	d.forgotten.put(id)
}

// forgetImages frees, once the work pending has finished, the
// textures and atlas slots of the rasters Forget named.
func (d *Device) forgetImages() {
	forgotten := d.forgotten.take()
	if len(forgotten) == 0 {
		return
	}
	gone := make(map[render.ImageID]struct{}, len(forgotten))
	for _, id := range forgotten {
		gone[id] = struct{}{}
	}
	d.masks.forget(gone)
	d.stills.forget(gone)
	d.images.stills.forget(gone)
	d.dropImages(func(key imageKey, _ *imageTexture) bool {
		_, ok := gone[key.id]
		return ok
	})
}

// sweepImages frees the textures no frame drew since the last sweep. A
// frame draws only what its damage touches, so frames alone say nothing
// about whether a raster is still on screen: this runs only from Trim.
func (d *Device) sweepImages() {
	ims := &d.images
	d.dropImages(func(_ imageKey, t *imageTexture) bool { return t.used <= ims.swept })
	ims.swept = ims.frames
}

// dropUnsubmitted drops, after a frame that failed, what it staged and did
// not submit, its pixels never written: the image textures its last segment
// uploads to, and the atlases, which the next frame fills again.
func (f *frame) dropUnsubmitted() {
	f.d.dropImages(func(key imageKey, _ *imageTexture) bool { return slices.Contains(f.stagedImages, key) })
	f.forgetStaged()
	f.d.dropAtlases()
}

func (f *frame) forgetStaged() {
	clear(f.stagedImages)
	f.stagedImages = f.stagedImages[:0]
}

// dropImages frees the textures drop picks.
func (d *Device) dropImages(drop func(imageKey, *imageTexture) bool) {
	ims := &d.images
	var picked []imageKey
	for key, t := range ims.byImage {
		if drop(key, t) {
			picked = append(picked, key)
		}
	}
	if len(picked) == 0 {
		return
	}
	for _, key := range picked {
		d.retire(ims.byImage[key].s)
		delete(ims.byImage, key)
	}
}

func (d *Device) closeImages() {
	for _, t := range d.images.byImage {
		t.s.close()
	}
	d.images = images{}
}
