package gpu

import (
	"fmt"
	"image"
	"runtime"
	"slices"
	"sync"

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

// newScratchCanvas allocates a w x h scratch canvas in pixels with room
// for a capW x capH one.
func newScratchCanvas(pixels memory.Allocator, w, h, capW, capH, num, denom int) (*scratchCanvas, error) {
	mem, err := memory.MakeSlice[byte](pixels, render.Stride(capW)*capH)
	if err != nil {
		return nil, fmt.Errorf("gpu: a %dx%d scratch canvas: %w", capW, capH, err)
	}
	buf := mem.Elems()[:render.Stride(w)*h]
	return &scratchCanvas{mem: mem, buf: buf, cv: render.NewScaled(buf, render.Stride(w), w, h, num, denom)}, nil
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

// scratch is the renderer's per-device working set, sized to the
// largest target drawn so far.
type scratch struct {
	// scratches are the CPU canvases; the first rasterizes sprites.
	scratches []*scratchCanvas
	// page holds a segment's sprites; blank is sampled by draws that
	// sample nothing.
	page, blank *surface
	// filterTemp and filterTemp2 hold a layer region an in-place
	// call reads while it writes the layer, a blur's passes and a
	// shadow's silhouette, filterW x filterH: at least the target, more
	// when a silhouette needed it.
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
	readback           *buffer
	scratchW, scratchH int
	filterW, filterH   int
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
	frame  frame
	deadMu sync.Mutex
	dead   []*layerSurface
	// forgotten are the raster identities Forget named, dropped at the
	// next frame's start.
	forgetMu  sync.Mutex
	forgotten []render.ImageID
}

func (d *Device) grown(have, need int) int {
	if need <= have {
		return have
	}
	return max(need, min(have*3/2, d.maxDim))
}

// ensureScratch sizes the working set for a w x h target.
func (d *Device) ensureScratch(w, h int) error {
	if d.blank == nil {
		var err error
		if d.blank, err = d.newSurface(1, 1); err != nil {
			return err
		}
		if err := d.blank.ready(); err != nil {
			return err
		}
		if d.readback, err = d.newReadBuffer(1<<16, vk.BufferUsageTransferDstBit, nil); err != nil {
			return err
		}
	}
	if w <= d.scratchW && h <= d.scratchH {
		return nil
	}
	d.scratchW, d.scratchH = d.grown(d.scratchW, w), d.grown(d.scratchH, h)
	if d.page != nil {
		d.retire(d.page)
	}
	var err error
	if d.page, err = d.newSurface(d.scratchW, d.scratchH); err != nil {
		return err
	}
	if err := d.fitFilters(w, h); err != nil {
		return err
	}
	if err := d.dropScratches(); err != nil {
		return err
	}
	return d.page.ready()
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
// surfaces no layer holds, the buffers of finished segments, and the
// image textures and atlas pages not drawn from since the last Trim. A device that draws
// again allocates them anew. Call it when the device has been idle a
// while, between frames, on the device's goroutine.
func (d *Device) Trim() error {
	if err := d.dropScratches(); err != nil {
		return err
	}
	d.trimLayers()
	if err := d.pixels.Trim(); err != nil {
		return fmt.Errorf("gpu: trim the scratch canvases: %w", err)
	}
	if err := d.idle(); err != nil {
		return err
	}
	d.closeFrameBuffers()
	d.sweepImages()
	d.masks.sweep(d)
	d.stills.sweep(d)
	return nil
}

// fitFilters grows the filter surfaces to hold w x h; the old ones go
// once nothing pending uses them.
func (d *Device) fitFilters(w, h int) error {
	if w <= d.filterW && h <= d.filterH {
		return nil
	}
	d.filterW, d.filterH = d.grown(d.filterW, w), d.grown(d.filterH, h)
	for _, t := range []**surface{&d.filterTemp, &d.filterTemp2} {
		if *t != nil {
			d.retire(*t)
		}
		var err error
		if *t, err = d.newSurface(d.filterW, d.filterH); err != nil {
			return fmt.Errorf("gpu: filter surface %dx%d: %w", d.filterW, d.filterH, err)
		}
		if err := (*t).ready(); err != nil {
			return err
		}
	}
	return nil
}

// scratchCanvas is scratch canvas i for a w x h canvas at num/denom.
// Its buffer is kept by capacity: transparent between calls, a bigger
// one serves any size, so a resize allocates only when it grows.
func (d *Device) scratchCanvas(i, w, h, num, denom int) (*scratchCanvas, error) {
	for len(d.scratches) <= i {
		d.scratches = append(d.scratches, nil)
	}
	sc := d.scratches[i]
	need := render.Stride(w) * h
	switch {
	case sc == nil || cap(sc.buf) < need:
		if sc != nil {
			if err := memory.FreeSlice(&d.pixels, sc.mem); err != nil {
				return nil, fmt.Errorf("gpu: free a scratch canvas: %w", err)
			}
		}
		grown, err := newScratchCanvas(&d.pixels, w, h, max(w, d.scratchW), max(h, d.scratchH), num, denom)
		if err != nil {
			d.scratches[i] = nil
			return nil, err
		}
		sc = grown
		d.scratches[i] = sc
	case len(sc.buf) != need || sc.cv.Rect().W != w || sc.cv.Rect().H != h:
		sc.buf = sc.buf[:need]
		sc.cv.Reset(sc.buf, render.Stride(w), w, h, num, denom)
	}
	if n, dn := sc.cv.DeviceScale(); n != num || dn != denom {
		sc.cv.Reset(sc.buf, render.Stride(w), w, h, num, denom)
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

// takeLayer backs l with a surface of at least w x h: for a scratch
// layer, a live scratch surface with region free in it, else the
// smallest that fits in its pool, the latest pooled of equals, so the
// frame's scratch layers in turn draw into one surface; for a kept
// layer, the smallest a freed kept layer left that fits it, so a page
// switch's layer takes the one the page it left freed; else a new one,
// 1.5 times what have or the pool it replaces held along a side that
// grows, so a resize makes a logarithmic number of them. Pooled scratch
// surfaces that no longer fit go: the new one serves all they served.
func (d *Device) takeLayer(l *render.Layer, w, h int, have image.Point, scratch bool, region render.Rect) (*layerSurface, error) {
	if scratch {
		for _, sh := range d.shares {
			if sh.owner.s.w >= w && sh.owner.s.h >= h && sh.room(region) {
				sh.live = append(sh.live, region)
				ls := d.guest()
				ls.s, ls.share = sh.owner.s, sh
				l.SetBacking(ls)
				return ls, nil
			}
		}
		if i := d.freeLayers.smallest(w, h, false); i >= 0 {
			ls := d.freeLayers.take(i)
			d.adopt(l, ls, scratch, region)
			return ls, nil
		}
		for _, ls := range d.freeLayers {
			have = image.Pt(max(have.X, ls.s.w), max(have.Y, ls.s.h))
			d.dropLayer(ls)
		}
		d.freeLayers = d.freeLayers[:0]
	} else if i := d.freeKept.smallest(w, h, true); i >= 0 {
		ls := d.freeKept.take(i)
		d.adopt(l, ls, scratch, region)
		return ls, nil
	}
	s, err := d.newSurface(d.grown(have.X, w), d.grown(have.Y, h))
	if err != nil {
		return nil, err
	}
	ls := &layerSurface{s: s}
	if d.layers == nil {
		d.layers = map[*layerSurface]struct{}{}
	}
	d.layers[ls] = struct{}{}
	d.adopt(l, ls, scratch, region)
	return ls, nil
}

// adopt makes ls l's backing: a scratch layer's, region in use in it, or
// a kept layer's, pooled again when l is freed or collected.
func (d *Device) adopt(l *render.Layer, ls *layerSurface, scratch bool, region render.Rect) {
	if scratch {
		d.share(ls, region)
	} else {
		ls.cleanup = runtime.AddCleanup(l, d.buryLayer, ls)
	}
	l.SetBacking(ls)
}

// layerPool is layer surfaces no layer holds, for the next to take.
type layerPool []*layerSurface

// smallest is the index of the smallest surface of at least w x h, the
// latest pooled of equals, within fits' waste when bounded; -1 for none.
func (p layerPool) smallest(w, h int, bounded bool) int {
	best := -1
	for i, ls := range p {
		if ls.s.w < w || ls.s.h < h || bounded && !ls.fits(w, h) {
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
	ls.s.d.buryLayer(ls)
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

// buryLayer queues a freed or collected layer's surface for the pool,
// on the device's goroutine; it runs on the runtime's for a collected
// one.
func (d *Device) buryLayer(ls *layerSurface) {
	d.deadMu.Lock()
	d.dead = append(d.dead, ls)
	d.deadMu.Unlock()
}

// poolDeadLayers pools the surfaces of freed and collected kept
// layers, for the next layer to take instead of allocating: a page
// switch frees the layer of the page it left and makes one for the page
// it shows next.
func (d *Device) poolDeadLayers() {
	d.deadMu.Lock()
	dead := d.dead
	d.dead = nil
	d.deadMu.Unlock()
	for _, ls := range dead {
		*ls = layerSurface{s: ls.s}
		d.poolSurface(&d.freeKept, ls)
	}
}

func (d *Device) closeScratch() {
	d.poolDeadLayers()
	d.closeImages()
	d.closeStills()
	d.masks.close()
	d.stills.close()
	for ls := range d.layers {
		ls.cleanup.Stop()
		ls.s.close()
	}
	for _, s := range []*surface{d.page, d.blank, d.filterTemp, d.filterTemp2} {
		if s != nil {
			s.close()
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
