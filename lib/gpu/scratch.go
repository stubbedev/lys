package gpu

import (
	"fmt"
	"image"
	"runtime"
	"slices"

	memory "github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// scratchCanvas is a target-sized CPU canvas the renderer rasterizes
// into: a sprite, or a layer's pixels read back. Outside a call it is
// transparent throughout, so a call's pixels are its own.
type scratchCanvas struct {
	// mem holds buf, off the Go heap in the device's pixels.
	mem memory.Slice[byte]
	buf []byte
	cv  *render.Canvas
}

// newScratchCanvas allocates a w x h scratch canvas in pixels, in a
// buffer of capacity bytes.
func newScratchCanvas(pixels memory.Allocator, w, h, capacity int, scale render.DeviceScale) (*scratchCanvas, error) {
	mem, err := memory.MakeSlice[byte](pixels, capacity)
	if err != nil {
		return nil, fmt.Errorf("gpu: a %dx%d scratch canvas in %d bytes: %w", w, h, capacity, err)
	}
	buf := mem.Elems()[:render.Stride(w)*h]
	return &scratchCanvas{mem: mem, buf: buf, cv: render.NewScaled(buf, render.Stride(w), w, h, scale)}, nil
}

// take copies r's rows into dst, tight, and clears them.
func (sc *scratchCanvas) take(dst []byte, r render.Rect) {
	stride := render.Stride(sc.cv.Rect().W)
	for y := r.Y; y < r.Y+r.H; y++ {
		row := sc.buf[y*stride+r.X*4 : y*stride+(r.X+r.W)*4]
		copy(dst[(y-r.Y)*r.W*4:], row)
		clear(row)
	}
}

// put copies tight rows of src into r.
func (sc *scratchCanvas) put(r render.Rect, src []byte) {
	stride := render.Stride(sc.cv.Rect().W)
	for y := range r.H {
		copy(sc.buf[(r.Y+y)*stride+r.X*4:(r.Y+y)*stride+(r.X+r.W)*4], src[y*r.W*4:(y+1)*r.W*4])
	}
}

// clear zeroes r.
func (sc *scratchCanvas) clear(r render.Rect) {
	stride := render.Stride(sc.cv.Rect().W)
	for y := r.Y; y < r.Y+r.H; y++ {
		clear(sc.buf[y*stride+r.X*4 : y*stride+(r.X+r.W)*4])
	}
}

// scratch is the renderer's per-device working set: each part made by the
// first draw that needs it, grown to the most one has needed since, and
// handed back by Trim.
type scratch struct {
	// scratches are the CPU canvases; the first rasterizes sprites.
	scratches []*scratchCanvas
	// page holds a segment's sprites (frame.growPage); blank is sampled
	// by draws that sample nothing.
	page, blank *surface
	// filterTemp holds a region an in-place call reads while it writes
	// its surface, at the region's place, and with filterTemp2 a blur's
	// passes and a shadow's silhouette.
	filterTemp, filterTemp2 *surface
	// current is the buffers of the segment recording, spareFrameBuffers
	// those of finished segments, and frameBufferCount how many exist.
	current           *frameBuffers
	spareFrameBuffers []*frameBuffers
	frameBufferCount  int
	// primBytes and wordBytes are the most a segment's primitives and
	// words have needed: a segment's buffers are made, or grow, to hold
	// them at once, so a heavy frame on buffers that only held light
	// ones since costs no allocation, or one, not one per doubling.
	primBytes, wordBytes int
	// readback holds the downloads of a segment, which is waited for
	// before they are read.
	readback *buffer
	// freeLayers are the surfaces released scratch layers left, the
	// target's size, and freeKept those freed kept layers left, the size
	// of a region: each serves its own kind, so neither grows or drops
	// the other's.
	freeLayers, freeKept layerPool
	// shares are the scratch surfaces live scratch layers stand in, and
	// guests the spare layer surfaces that stand in another's.
	shares []*scratchShare
	guests []*layerSurface
	// layers are the live layer surfaces, pooled ones included, freed
	// with the device.
	layers map[*layerSurface]struct{}
	// masks and stills are the atlases of coverage masks and small
	// still images.
	masks, stills atlas
	images        images
	// frame is the frame Render plays into, kept so its slices keep
	// their capacity from frame to frame.
	frame frame
}

// grown is the side a surface grows to from have to hold need: half as
// much again, so a side that grows a little a frame makes a logarithmic
// number of surfaces.
func (d *Device) grown(have, need int) int {
	if need <= have {
		return have
	}
	return max(need, min(have*3/2, d.maxDim))
}

// workingSurface is a new w x h surface ready to draw into and sample.
func (d *Device) workingSurface(w, h int) (*surface, error) {
	s, err := d.newSurface(w, h)
	if err != nil {
		return nil, err
	}
	if err := s.ready(); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

// fitSurface is s when it holds w x h, else a new surface grown from s
// that does, nothing of s's in it, s retired; a nil s is made. It never
// shrinks one, so uses of different sizes in turn settle on one surface.
// After an error it is s as it was.
func (d *Device) fitSurface(s *surface, w, h int) (*surface, error) {
	var have image.Point
	if s != nil {
		have = image.Pt(s.w, s.h)
	}
	if w <= have.X && h <= have.Y {
		return s, nil
	}
	return d.replaceSurface(s, d.grown(have.X, w), d.grown(have.Y, h))
}

// replaceSurface is a new w x h surface in place of s, if any, which is
// retired; after an error it is s as it was.
func (d *Device) replaceSurface(s *surface, w, h int) (*surface, error) {
	replacement, err := d.workingSurface(w, h)
	if err != nil {
		return s, fmt.Errorf("gpu: a %dx%d working surface: %w", w, h, err)
	}
	if s != nil {
		d.retire(s)
	}
	return replacement, nil
}

// workingSurfaces are where the device keeps the surfaces a draw makes
// when it needs them.
func (d *Device) workingSurfaces() []**surface {
	return []**surface{&d.page, &d.filterTemp, &d.filterTemp2}
}

// readyBlank makes the surface draws that sample nothing bind.
func (d *Device) readyBlank() error {
	if d.blank != nil {
		return nil
	}
	var err error
	d.blank, err = d.workingSurface(1, 1)
	return err
}

// fitReadback makes the readback hold a segment's n bytes of downloads.
func (d *Device) fitReadback(n int) error {
	var err error
	switch {
	case n == 0:
	case d.readback == nil:
		d.readback, err = d.newReadBuffer(max(n, stagingMin), vk.BufferUsageTransferDstBit, nil)
	default:
		d.readback, err = d.readback.fit(n)
	}
	return err
}

// stagingMin is the staging buffer a segment starts with and shrinks
// back to.
const stagingMin = 1 << 16

// dropScratches frees the scratch canvases; the next frame that needs
// one allocates it again.
func (d *Device) dropScratches() error {
	for _, sc := range d.scratches {
		if sc == nil {
			continue
		}
		if err := memory.FreeSlice(&d.pixels, sc.mem); err != nil {
			return fmt.Errorf("gpu: free a scratch canvas: %w", err)
		}
	}
	d.scratches = nil
	return nil
}

// Trim hands back what the device keeps only for speed: the CPU
// scratch canvases, freed off the Go heap and unmapped, the layer
// surfaces no layer holds, the sprite page and filter surfaces, the
// readback, a staging ring past its smallest, the buffers of finished
// segments, the atlas pages, whose rasters upload again as frames draw
// them, and the image textures not drawn from since the last Trim: a large
// one drawn again is left out of a frame while it uploads. A device that
// draws again allocates what its frames then need. Call it when the device
// has been idle a while, between frames, on the device's goroutine: it
// waits for whatever the GPU still runs.
func (d *Device) Trim() error {
	if err := d.dropScratches(); err != nil {
		return err
	}
	d.trimLayers()
	if err := d.pixels.Trim(); err != nil {
		return fmt.Errorf("gpu: trim the scratch canvases: %w", err)
	}
	d.reapFinished()
	if err := d.idle(); err != nil {
		return err
	}
	d.closeFrameBuffers()
	for _, s := range d.workingSurfaces() {
		if *s != nil {
			d.retire(*s)
			*s = nil
		}
	}
	if d.readback != nil {
		d.retire(d.readback)
		d.readback = nil
	}
	d.trimUpload()
	d.sweepImages()
	d.dropAtlases()
	return nil
}

// scratchCanvas is scratch canvas i for a w x h canvas at scale.
// Its buffer is kept by capacity: transparent between calls, a bigger
// one serves any size, so a resize allocates only when it grows.
func (d *Device) scratchCanvas(i, w, h int, scale render.DeviceScale) (*scratchCanvas, error) {
	for len(d.scratches) <= i {
		d.scratches = append(d.scratches, nil)
	}
	sc := d.scratches[i]
	need := render.Stride(w) * h
	switch {
	case sc == nil || cap(sc.buf) < need:
		capacity := need
		if sc != nil {
			capacity = max(need, cap(sc.buf)*3/2)
			if err := memory.FreeSlice(&d.pixels, sc.mem); err != nil {
				return nil, fmt.Errorf("gpu: free a scratch canvas: %w", err)
			}
		}
		grown, err := newScratchCanvas(&d.pixels, w, h, capacity, scale)
		if err != nil {
			d.scratches[i] = nil
			return nil, err
		}
		sc = grown
		d.scratches[i] = sc
	case len(sc.buf) != need || sc.cv.Rect().W != w || sc.cv.Rect().H != h:
		sc.buf = sc.buf[:need]
		sc.cv.Reset(sc.buf, render.Stride(w), w, h, scale)
	}
	if sc.cv.DeviceScale() != scale {
		sc.cv.Reset(sc.buf, render.Stride(w), w, h, scale)
	}
	return sc, nil
}

// layerSurface is a recorded layer's GPU surface for a w x h target: a
// kept layer's the size of the region it last held, area, standing
// where area does; a scratch layer's the target's, where its draws of
// one frame stand apart, so they share its passes. A region that moves
// or a resize reuses it until it outgrows it. A kept layer's goes back
// to the pool when the layer is freed or collected, a scratch layer's on
// Release.
type layerSurface struct {
	s       *surface
	w, h    int
	area    render.Rect
	cleanup runtime.Cleanup
	// share is the frame's scratch surface this scratch layer stands
	// in beside others, each in its own region; nil for a kept layer.
	share *scratchShare
	// own is the share a scratch layer's surface opens when it is taken
	// for one, kept with it so a frame allocates none.
	own scratchShare
	// mask is a rounded-rect mask applied to the layer but not yet drawn
	// into it (frame.ApplyPathMask): a draw of the layer inside its
	// region samples through it instead, and any other use draws it in
	// place first.
	mask heldMask
}

// scratchShare is a scratch surface the frame's live scratch layers
// share, each drawing only its own region of it, so their draws run in
// the same render passes: the layer it was taken for (pooled once the
// last leaves) and the regions in use.
type scratchShare struct {
	owner *layerSurface
	live  []render.Rect
}

// room reports whether region lies apart from every region in use.
func (sh *scratchShare) room(region render.Rect) bool {
	for _, r := range sh.live {
		if !r.Intersect(region).Empty() {
			return false
		}
	}
	return true
}

// heldMask is a rounded-rect mask held over a layer, when held: the
// region it reworks and the kindRRectMask primitive that draws it there.
type heldMask struct {
	held   bool
	region render.Rect
	p      prim
}

func (ls *layerSurface) fits(w, h int) bool {
	const maxWaste = 4
	return ls.s.w >= w && ls.s.h >= h && ls.s.w*ls.s.h <= maxWaste*w*h
}

// Holds reports whether the surface still holds what its layer last
// drew of region for a w x h target, for render.Canvas.ReuseLayer: not
// freed with its device, nor readied since for another size or a region
// that leaves part of this one out.
func (ls *layerSurface) Holds(w, h int, region render.Rect) bool {
	region = region.Intersect(render.Rect{W: w, H: h})
	return ls.s.memory != 0 && ls.w == w && ls.h == h && (region.Empty() || ls.area.Intersect(region) == region)
}

// takeScratchLayer backs the scratch layer l with a surface of at least
// size: a live scratch surface with region free in it, else the smallest
// that fits in its pool, the latest pooled of equals, so the frame's
// scratch layers in turn draw into one surface; else a new one, grown
// from have and the pooled surfaces, which go: the new one serves all
// they served.
func (d *Device) takeScratchLayer(l *render.Layer, size, have image.Point, region render.Rect) (*layerSurface, error) {
	for _, sh := range d.shares {
		if sh.owner.s.w >= size.X && sh.owner.s.h >= size.Y && sh.room(region) {
			sh.live = append(sh.live, region)
			ls := d.guest()
			ls.s, ls.share = sh.owner.s, sh
			l.SetBacking(ls)
			return ls, nil
		}
	}
	if i := d.freeLayers.smallest(size); i >= 0 {
		ls := d.freeLayers.take(i)
		d.adoptScratch(l, ls, region)
		return ls, nil
	}
	for _, ls := range d.freeLayers {
		have = image.Pt(max(have.X, ls.s.w), max(have.Y, ls.s.h))
		d.dropLayer(ls)
	}
	d.freeLayers = d.freeLayers[:0]
	ls, err := d.newLayerSurface(size, have)
	if err != nil {
		return nil, err
	}
	d.adoptScratch(l, ls, region)
	return ls, nil
}

// takeKeptLayer backs the kept layer l with a surface of at least size:
// the smallest a freed kept layer left that fits it, so a page switch's
// layer takes the one the page it left freed; else a new one.
func (d *Device) takeKeptLayer(l *render.Layer, size, have image.Point) (*layerSurface, error) {
	var ls *layerSurface
	if i := d.freeKept.smallestFitting(size); i >= 0 {
		ls = d.freeKept.take(i)
	} else {
		var err error
		if ls, err = d.newLayerSurface(size, have); err != nil {
			return nil, err
		}
	}
	ls.cleanup = runtime.AddCleanup(l, d.dead.put, ls)
	l.SetBacking(ls)
	return ls, nil
}

// newLayerSurface is a new layer surface of at least size, 1.5 times what
// have held along a side that grows, so a resize makes a logarithmic
// number of them.
func (d *Device) newLayerSurface(size, have image.Point) (*layerSurface, error) {
	s, err := d.newSurface(d.grown(have.X, size.X), d.grown(have.Y, size.Y))
	if err != nil {
		return nil, err
	}
	ls := &layerSurface{s: s}
	if d.layers == nil {
		d.layers = map[*layerSurface]struct{}{}
	}
	d.layers[ls] = struct{}{}
	return ls, nil
}

// adoptScratch makes ls the scratch layer l's backing, region in use in
// it.
func (d *Device) adoptScratch(l *render.Layer, ls *layerSurface, region render.Rect) {
	d.share(ls, region)
	l.SetBacking(ls)
}

// layerPool is layer surfaces no layer holds, for the next to take.
type layerPool []*layerSurface

// smallest is the index of the smallest surface of at least size, the
// latest pooled of equals; -1 for none.
func (p layerPool) smallest(size image.Point) int {
	return p.smallestWhere(size, func(*layerSurface) bool { return true })
}

// smallestFitting is smallest among the surfaces whose waste over size is
// within fits'.
func (p layerPool) smallestFitting(size image.Point) int {
	return p.smallestWhere(size, func(ls *layerSurface) bool { return ls.fits(size.X, size.Y) })
}

func (p layerPool) smallestWhere(size image.Point, ok func(*layerSurface) bool) int {
	best := -1
	for i, ls := range p {
		if ls.s.w < size.X || ls.s.h < size.Y || !ok(ls) {
			continue
		}
		if best < 0 || ls.s.w*ls.s.h <= p[best].s.w*p[best].s.h {
			best = i
		}
	}
	return best
}

// take removes surface i from the pool and returns it.
func (p *layerPool) take(i int) *layerSurface {
	ls := (*p)[i]
	*p = slices.Delete(*p, i, i+1)
	return ls
}

// share opens ls's surface to the frame's other scratch layers, region
// in use by ls.
func (d *Device) share(ls *layerSurface, region render.Rect) {
	ls.own.owner, ls.own.live = ls, append(ls.own.live[:0], region)
	ls.share = &ls.own
	d.shares = append(d.shares, ls.share)
}

// guest is a layer surface to stand in another's shared surface, kept
// from the last frame's when it has one.
func (d *Device) guest() *layerSurface {
	if n := len(d.guests); n > 0 {
		ls := d.guests[n-1]
		d.guests = d.guests[:n-1]
		return ls
	}
	return &layerSurface{}
}

// releaseScratch is a scratch layer leaving its shared surface: its
// region frees, and the surface goes back to the pool with the last.
func (d *Device) releaseScratch(ls *layerSurface) {
	sh := ls.share
	ls.share = nil
	if sh == nil {
		d.poolSurface(&d.freeLayers, ls)
		return
	}
	if i := slices.Index(sh.live, ls.area); i >= 0 {
		sh.live = slices.Delete(sh.live, i, i+1)
	}
	if ls != sh.owner {
		*ls = layerSurface{}
		d.guests = append(d.guests, ls)
	}
	if len(sh.live) > 0 {
		return
	}
	d.shares = slices.DeleteFunc(d.shares, func(o *scratchShare) bool { return o == sh })
	d.poolSurface(&d.freeLayers, sh.owner)
}

// poolSurface returns a layer's surface to p: a released scratch
// layer's to freeLayers, a freed kept layer's to freeKept. A full pool
// keeps its largest.
func (d *Device) poolSurface(p *layerPool, ls *layerSurface) {
	ls.cleanup.Stop()
	*p = append(*p, ls)
	if len(*p) <= render.MaxPooledLayers {
		return
	}
	smallest := 0
	for i, f := range *p {
		if f.s.w*f.s.h < (*p)[smallest].s.w*(*p)[smallest].s.h {
			smallest = i
		}
	}
	d.dropLayer(p.take(smallest))
}

func (d *Device) trimLayers() {
	for _, p := range [2]*layerPool{&d.freeLayers, &d.freeKept} {
		for _, ls := range *p {
			d.dropLayer(ls)
		}
		*p = nil
	}
}

// Free hands a kept layer's surface back to the pool by the next frame,
// for render.Layer.Free: its layer is done with it before a collection
// would find it.
func (ls *layerSurface) Free() {
	ls.cleanup.Stop()
	ls.s.d.dead.put(ls)
}

// LayerBytes is what the surfaces of the layers the device holds, kept
// or pooled, take: four bytes a texel.
func (d *Device) LayerBytes() int {
	n := 0
	for ls := range d.layers {
		n += 4 * ls.s.w * ls.s.h
	}
	return n
}

// dropLayer frees a surface its layer outgrew.
func (d *Device) dropLayer(ls *layerSurface) {
	ls.cleanup.Stop()
	delete(d.layers, ls)
	d.retire(ls.s)
}

// poolDeadLayers pools the surfaces of freed and collected kept
// layers, for the next layer to take instead of allocating: a page
// switch frees the layer of the page it left and makes one for the page
// it shows next.
func (d *Device) poolDeadLayers() {
	for _, ls := range d.dead.take() {
		*ls = layerSurface{s: ls.s}
		d.poolSurface(&d.freeKept, ls)
	}
}

func (d *Device) closeScratch() {
	d.dead.close()
	d.forgotten.close()
	d.closeStills()
	d.closeImages()
	d.masks.close()
	d.stills.close()
	for ls := range d.layers {
		ls.cleanup.Stop()
		ls.s.close()
	}
	for _, s := range append(d.workingSurfaces(), &d.blank) {
		if *s != nil {
			(*s).close()
		}
	}
	if d.current != nil {
		d.spareFrameBuffers = append(d.spareFrameBuffers, d.current)
		d.current = nil
	}
	d.closeFrameBuffers()
	if d.readback != nil {
		d.readback.close()
	}
	d.scratch = scratch{}
	if err := d.pixels.Close(); err != nil {
		panic(fmt.Sprintf("gpu: unmap the scratch canvases: %v", err))
	}
}
