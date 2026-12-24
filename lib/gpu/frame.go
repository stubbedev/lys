package gpu

import (
	"cmp"
	"fmt"
	"image"
	"iter"
	"math"
	"slices"
	"unsafe"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
)

// stepKind is what a recorded step does on the GPU.
type stepKind uint8

const (
	// stepDraw draws prims [first, first+count) into dst sampling tex.
	stepDraw stepKind = iota
	// stepCopy copies src's region into dst at the same place.
	stepCopy
	// stepDownload copies dst's region into the readback buffer at
	// offset.
	stepDownload
)

// step is one GPU operation of a frame, recorded in order.
type step struct {
	kind      stepKind
	dst, src  *surface
	tex, tex2 *surface
	pipe      pipe
	// only is the kind of every prim the draw holds, kindAny for
	// several.
	only         uint32
	first, count uint32
	offset       int
	region       image.Rectangle
	// pixels is how many the draw's prims cover of dst, overlaps counted
	// each time.
	pixels int
	covers bool
	// reads is the part of tex and tex2 the draws sample, when
	// readsKnown; otherwise they may sample anywhere.
	reads      image.Rectangle
	readsKnown bool
	// at, srcAt, texAt and tex2At are the device origins dst, src, tex
	// and tex2 stood at when the step was recorded: the regions name
	// device pixels, and a kept layer's surface, sized to its region,
	// holds them from its origin, which the layer readied again for
	// another region moves.
	at, srcAt, texAt, tex2At image.Point
	// round is the rounded clip the draws keep to.
	round render.RoundedClip
}

// upload copies staged bytes into a surface region. A segment's
// uploads run before its steps: their bytes never depend on drawing.
type upload struct {
	dst *surface
	// at is dst's device origin when the upload was staged; region
	// names device pixels.
	at        image.Point
	region    image.Rectangle
	offset    int
	rowLength int
}

// frame plays a render.List onto a target: the drawing calls the GPU
// does natively become primitives, the rest the CPU rasterizes into
// sprites the GPU draws, and the layer calls the GPU cannot do it runs
// on the CPU over the layer's pixels read back. It is a render.Player;
// the first error stops it, and Render reports it.
type frame struct {
	d      *Device
	target *Target
	scale  render.DeviceScale
	prims  []prim
	// words are the primitives' variable-length data: gradient stops.
	words   []uint32
	steps   []step
	uploads []upload
	// stagedImages are the image textures the segment uploads to.
	stagedImages []imageKey
	// moves are the copies of what outgrown atlas pages held onto the
	// pages in their place, ahead of the segment's uploads there.
	moves       []step
	carries     []Carry
	filterSteps []render.FilterStep
	fencing     fencing
	syncFile    int
	// whole is a frame that leaves no still out (CopyStills).
	whole       bool
	cpuCanvases []*render.Canvas
	pathScratch render.PathScratch
	// staged is how many bytes of the segment's staging buffer its
	// uploads fill.
	staged int
	// downloads is how many bytes the segment's downloads take.
	downloads int
	// stats counts what the frame drew how, for the gpu debug line.
	stats frameStats
	// sampled is what the next draw samples of its textures, when
	// sampledKnown (samples).
	sampled      image.Rectangle
	sampledKnown bool
	// held are the layers holding a mask not yet drawn in.
	held []*layerSurface
	// page is the sprite page being packed: x, y and the shelf height.
	px, py, shelf int
	err           error
}

// Render draws l onto t and hands t back to its consumer, without
// waiting for the GPU where the device can tell the consumer when it is
// done (publish). l is recorded at t's size; its layers keep their GPU
// surfaces on this device across frames. ErrBusy, before anything is
// done, means the GPU is too far behind for one more frame. carry is copied into t first, in
// the frame's own submission.
func (d *Device) Render(l *render.List, t *Target, carry ...Carry) error {
	return d.render(l, t, implicitFence, carry)
}

// fencing is how a frame tells its consumer it is done: through the
// target's implicit fence, or through a sync_file the caller takes.
type fencing uint8

const (
	implicitFence fencing = iota
	explicitFence
)

// RenderExplicit is Render for a consumer that takes its fence explicitly,
// never waiting for the GPU: the sync_file it returns, the caller's to close,
// signals when the frame is done, for wp_linux_drm_syncobj_surface_v1's acquire
// point (drm.Device.ImportSyncFile then SetAcquirePoint). -1 means it is done
// already. ErrNoSyncFile reports a device with no sync_files.
func (d *Device) RenderExplicit(l *render.List, t *Target, carry ...Carry) (int, error) {
	if !d.syncFiles {
		return -1, ErrNoSyncFile
	}
	if err := d.render(l, t, explicitFence, carry); err != nil {
		return -1, err
	}
	fd := d.frame.syncFile
	d.frame.syncFile = -1
	return fd, nil
}

func (d *Device) render(l *render.List, t *Target, fence fencing, carry []Carry) error {
	if t.s.vf != surfaceFormat {
		return fmt.Errorf("gpu: Render draws into ARGB8888 and XRGB8888 targets, not %s", t.buf.Format)
	}
	if err := d.checkCarries(t, carry); err != nil {
		return err
	}
	d.reapFinished()
	d.adoptTargets()
	if err := d.checkLost(); err != nil {
		return err
	}
	if d.framesBusy() {
		return ErrBusy
	}
	d.poolDeadLayers()
	clear(d.shares)
	d.shares = d.shares[:0]
	d.incomplete = false
	if err := d.adoptStills(); err != nil {
		return err
	}
	d.images.frames++
	defer d.forgetImages()
	if err := d.readyBlank(); err != nil {
		return err
	}
	if err := d.takeFrameBuffers(); err != nil {
		return err
	}
	if err := t.s.ready(); err != nil {
		return err
	}
	f := &d.frame
	f.d, f.target, f.scale, f.err, f.fencing = d, t, l.Scale(), nil, fence
	f.whole, d.copyStills = d.copyStills, false
	f.clear()
	f.mapSegment()
	f.carries = append(f.carries[:0], carry...)
	f.stats.reset()
	allocated := d.memoryAllocations.Load()
	d.framing = true
	defer d.endFraming()
	l.Play(f)
	if f.err != nil {
		f.dropUnsubmitted()
		return f.err
	}
	f.stats.prims += len(f.prims)
	f.drawHeldMasks()
	err := f.flushFinal()
	if err != nil {
		f.dropUnsubmitted()
	}
	f.stats.memoryAllocations = int(d.memoryAllocations.Load() - allocated)
	if debug.Enabled {
		debug.Log("gpu", "frame %dx%d: %d prims, %d drawn over %d pixels, %d segments, %d readbacks, %d texture uploads, sprite pixels %v, %d bytes of device memory held", t.s.w, t.s.h, f.stats.prims, f.stats.drawn, f.stats.shadedPixels, f.stats.segments, f.stats.readbacks, f.stats.textureUploads, f.stats.sprites, d.MemoryBytes())
	}
	return err
}

// frameStats is what a frame drew how: its primitives, those its draws
// recorded once the hidden were dropped, the segments it submitted in,
// its readbacks, the image textures and atlas masks it uploaded, and the
// pixels of CPU sprites, in all and, debugging, per call.
type frameStats struct {
	prims, drawn, segments, readbacks, textureUploads, imageBytes, maskBytes, carryBarriers, spritePixels int
	// shadedPixels is the pixels of the surfaces drawn into that the drawn
	// primitives cover.
	shadedPixels int
	// draws, passes, pipelineBinds and textureBinds are the commands
	// its draws recorded; memoryAllocations the device memory it
	// allocated.
	draws, passes, pipelineBinds, textureBinds, memoryAllocations int
	sprites                                                       map[string]int
}

// FrameStats is the work the last Render did for a frame: the
// primitives it was handed and those its draws recorded once the hidden
// were dropped, the instanced draw calls, render passes, pipeline binds
// and texture descriptor binds they took, the submission segments, the
// readbacks, the image textures and atlas masks uploaded and their
// bytes, the device memory allocations, and the pixels the CPU
// rasterized into sprites. A gate counts it.
//
// ShadedPixels is the pixels handed to the fragment shader: for each
// primitive drawn, the area of its quad within its clip and the surface it
// draws into, the target or a layer. A pixel under several primitives
// counts once for each, one the shader then leaves untouched counts too,
// and copies count none, so it over the target's area is how many times
// over the frame painted itself. It is computed from the quads as they are
// recorded, not measured on the GPU, and is the same on every device.
type FrameStats struct {
	Prims, Drawn, Draws, Passes, PipelineBinds, TextureBinds int
	Segments, Readbacks                                      int
	TextureUploads, ImageBytes, MaskBytes, MemoryAllocations int
	SpritePixels, ShadedPixels                               int
}

// LastFrameStats is what the last Render did.
func (d *Device) LastFrameStats() FrameStats {
	s := &d.frame.stats
	return FrameStats{
		Prims: s.prims, Drawn: s.drawn, Draws: s.draws, Passes: s.passes, PipelineBinds: s.pipelineBinds, TextureBinds: s.textureBinds,
		Segments: s.segments, Readbacks: s.readbacks,
		TextureUploads: s.textureUploads, ImageBytes: s.imageBytes, MaskBytes: s.maskBytes, MemoryAllocations: s.memoryAllocations,
		SpritePixels: s.spritePixels, ShadedPixels: s.shadedPixels,
	}
}

// reset empties the stats for a new frame, keeping the map.
func (s *frameStats) reset() {
	sprites := s.sprites
	if debug.Enabled {
		if sprites == nil {
			sprites = map[string]int{}
		}
		clear(sprites)
	}
	*s = frameStats{sprites: sprites}
}

// fail records the frame's first error.
func (f *frame) fail(err error) {
	if f.err == nil {
		f.err = err
	}
}

// stage reserves the next n bytes of the segment's staging buffer for
// an upload, returning them and their offset; nil after an error.
// Uploads write straight into the buffer the GPU copies from, which no
// submission holds while its segment records, so growing it copies only
// what this segment staged.
func (f *frame) stage(n int) ([]byte, int) {
	d, fb := f.d, f.d.current
	at := (f.staged + stagingAlign - 1) &^ (stagingAlign - 1)
	need := at + n
	if len(fb.staging.mapped) < need {
		grown, err := d.newBuffer(max(2*need, stagingMin), vk.BufferUsageTransferSrcBit)
		if err != nil {
			f.fail(fmt.Errorf("gpu: staging buffer of %d bytes: %w", need, err))
			return nil, 0
		}
		copy(grown.mapped, fb.staging.mapped[:at])
		fb.staging.close()
		fb.staging = grown
	}
	f.staged = need
	return fb.staging.mapped[at:need], at
}

func (f *frame) bounds() render.Rect { return render.Rect{W: f.target.s.w, H: f.target.s.h} }

// on is the surface s names: the target, or a layer's.
func (f *frame) on(s render.State) *surface {
	if s.Layer == nil {
		return &f.target.s
	}
	return f.layer(s.Layer)
}

// layer is the GPU surface backing the recorded l, any mask held over
// it drawn in.
func (f *frame) layer(l *render.Layer) *surface {
	ls := f.backing(l)
	f.drawMask(ls)
	return ls.s
}

// drawMask draws the mask held over ls into it, in place.
func (f *frame) drawMask(ls *layerSurface) {
	m := ls.mask
	if !m.held {
		return
	}
	ls.mask = heldMask{}
	f.inPlace(ls.s, m.region, nil, kindRRectMask, m.p)
}

// drawHeldMasks draws in the masks still held over the frame's layers,
// as a frame ends: a kept layer holds its masked pixels for the next.
func (f *frame) drawHeldMasks() {
	for _, ls := range f.held {
		f.drawMask(ls)
	}
	clear(f.held)
	f.held = f.held[:0]
}

// reach is the device rect the recorded l holds pixels for: what any
// call reading or reworking it keeps to, as a raster layer's canvas
// does.
func (f *frame) reach(l *render.Layer) render.Rect { return f.backing(l).area }

func (f *frame) backing(l *render.Layer) *layerSurface {
	s, ok := l.Backing().(*layerSurface)
	if !ok {
		panic(fmt.Sprintf("gpu: a recorded layer backed by %T, not a GPU surface", l.Backing()))
	}
	if s.s.d != f.d {
		panic("gpu: a recorded layer backed by another device's surface")
	}
	return s
}

// replace adds p, written as it is into dst sampling tex (nil for
// none), to the frame: a layer's or a filter surface's own work, which
// no call's state clips.
func (f *frame) replace(dst, tex *surface, p prim) {
	f.replace2(dst, tex, nil, p)
}

// replace2 is replace sampling a second surface, tex2, as well: an
// in-place layer call's other layer or mask.
func (f *frame) replace2(dst, tex, tex2 *surface, p prim) {
	f.drawRounded(dst, render.RoundedClip{}, tex, tex2, pipeReplace, p)
}

// drawOn is draw into the surface a recorded call's state s names,
// under its rounded clip.
func (f *frame) drawOn(s render.State, tex *surface, pp pipe, p prim) {
	f.drawOn2(s, tex, nil, pp, p)
}

// drawOn2 is drawOn sampling tex2 as well.
func (f *frame) drawOn2(s render.State, tex, tex2 *surface, pp pipe, p prim) {
	if s.Round.Active() && pp != pipeOver {
		panic("gpu: a call that does not blend source-over under a rounded clip")
	}
	f.drawRounded(f.on(s), s.Round, tex, tex2, pp, p)
}

// drawRounded adds p, drawn into dst sampling tex and tex2 (nil for
// none) through the pipe pp under the rounded clip round, to the frame,
// joining the previous draw when it shares all of them.
func (f *frame) drawRounded(dst *surface, round render.RoundedClip, tex, tex2 *surface, pp pipe, p prim) {
	reads, known := f.sampled, f.sampledKnown || tex == nil && tex2 == nil
	f.sampled, f.sampledKnown = image.Rectangle{}, false
	if f.err != nil {
		return
	}
	for _, t := range [2]*surface{tex, tex2} {
		if t == nil {
			continue
		}
		if err := t.ready(); err != nil {
			f.fail(err)
			return
		}
	}
	area := image.Rect(int(p.quad[0]), int(p.quad[1]), int(p.quad[2]), int(p.quad[3]))
	on := area.Intersect(dst.extent())
	if on.Empty() {
		return
	}
	pixels := on.Dx() * on.Dy()
	if !f.roomFor(1, 0) {
		return
	}
	f.prims = append(f.prims, p)
	covers := dst == &f.target.s && !round.Active() && p.covers(pp, dst.w, dst.h)
	if n := len(f.steps); n > 0 && !covers {
		last := &f.steps[n-1]
		if last.kind == stepDraw && last.dst == dst && last.at == dst.origin && last.pipe == pp && last.round == round && kindsJoin(last.only, p.info[0]) && samplesJoin(last.tex, last.texAt, tex) && samplesJoin(last.tex2, last.tex2At, tex2) {
			last.texAt, last.tex2At = originOr(last.tex, last.texAt, tex), originOr(last.tex2, last.tex2At, tex2)
			last.tex, last.tex2 = cmp.Or(last.tex, tex), cmp.Or(last.tex2, tex2)
			last.region = last.region.Union(area)
			last.reads, last.readsKnown = last.reads.Union(reads), last.readsKnown && known
			last.count++
			last.pixels += pixels
			if last.only != p.info[0] {
				last.only = kindAny
			}
			return
		}
	}
	f.steps = append(f.steps, step{kind: stepDraw, dst: dst, round: round, tex: tex, tex2: tex2, pipe: pp, only: p.info[0], first: count(f.prims) - 1, count: 1, region: area, pixels: pixels, covers: covers, reads: reads, readsKnown: known, at: dst.origin, texAt: originOr(nil, image.Point{}, tex), tex2At: originOr(nil, image.Point{}, tex2)})
}

// kindsJoin reports whether a prim of kind joins a draw of only (kindAny
// for several kinds): any kind joins one but a cross-fade, which blends
// two layers over the whole of a page and so draws alone, through the
// pipeline of its kind.
func kindsJoin(only, kind uint32) bool {
	return only == kind || !crossFade(only) && !crossFade(kind)
}

// crossFade reports whether kind is one of the cross-fades.
func crossFade(kind uint32) bool { return kind == kindCrossFade || kind == kindCrossFadeOver }

// copyStep copies the device rect r of src into dst, as far as both
// hold it: a surface stands only over its own extent.
func (f *frame) copyStep(src, dst *surface, r image.Rectangle) {
	if r = r.Intersect(src.extent()).Intersect(dst.extent()); r.Empty() {
		return
	}
	f.steps = append(f.steps, step{kind: stepCopy, src: src, dst: dst, region: r, at: dst.origin, srcAt: src.origin})
}

// originOr is the origin of the texture a step joining a texture bound
// as a, at aAt, with one b, binds: a's where it has one, else b's.
func originOr(a *surface, aAt image.Point, b *surface) image.Point {
	if a != nil || b == nil {
		return aAt
	}
	return b.origin
}

// samples tells the next draw the part of its textures it samples, so
// the schedule may move a write elsewhere in them past it.
func (f *frame) samples(r image.Rectangle) { f.sampled, f.sampledKnown = r, true }

func (f *frame) targetReach(st *step) reach {
	t := &f.target.s
	switch {
	case st.src == t, st.tex == t, st.tex2 == t, st.kind == stepDownload && st.dst == t:
		return readsSurface
	case st.dst == t:
		return writesSurface
	}
	return elsewhere
}

// samplesJoin reports whether draws sampling a, standing at aAt, and b
// can share a binding: nil is a kind of primitive that reads no texture.
func samplesJoin(a *surface, aAt image.Point, b *surface) bool {
	return a == nil || b == nil || a == b && aAt == b.origin
}

// sprite rasterizes one call on the CPU, within s's bounds, and draws
// the result: exact for the source-over calls, whose pixels blended
// onto transparency and then over the surface are the pixels blended
// over it directly.
func (f *frame) sprite(s render.State, call string, paint func(cv *render.Canvas)) {
	b := s.Bounds
	if f.err != nil || b.Empty() {
		return
	}
	f.stats.spritePixels += b.W * b.H
	if debug.Enabled {
		f.stats.sprites[call] += b.W * b.H
	}
	at, ok := f.pageSlot(b.W, b.H)
	if !ok {
		return
	}
	sc, err := f.d.scratchCanvas(0, f.target.s.w, f.target.s.h, f.scale)
	if err != nil {
		f.fail(err)
		return
	}
	sc.cv.ApplyState(render.State{Clip: b, Alpha: s.Alpha, Bright: s.Bright})
	paint(sc.cv)
	out, off := f.stage(b.W * b.H * 4)
	if out == nil {
		return
	}
	f.uploads = append(f.uploads, upload{dst: f.d.page, region: image.Rect(at.X, at.Y, at.X+b.W, at.Y+b.H), offset: off, rowLength: b.W})
	sc.take(out, b)
	p := prim{quad: quadOf(b), inner: [4]float32{float32(b.X - at.X), float32(b.Y - at.Y)}, info: [4]uint32{kindTexture, 255, 0, flagRaw}}
	f.drawOn(s, f.d.page, pipeOver, p)
}

// pageSlot is where a w x h upload goes on the sprite page this
// segment, growing a full page, or flushing the segment first when it
// grows no more; false after an error.
func (f *frame) pageSlot(w, h int) (image.Point, bool) {
	for f.err == nil {
		if at, ok := f.place(w, h); ok {
			return at, true
		}
		if !f.growPage(w, h) && f.err == nil {
			f.err = f.flushSegment()
		}
	}
	return image.Point{}, false
}

// spritePageMin is the side a sprite page starts at.
const spritePageMin = 256

// growPage doubles the sides of the sprite page, up to the target's, or to
// a w x h sprite past that, taking the segment's sprites along to where
// they stood; false for a page already as large and after an error.
func (f *frame) growPage(w, h int) bool {
	d, limit := f.d, f.bounds()
	var have image.Point
	if d.page != nil {
		have = image.Pt(d.page.w, d.page.h)
	}
	size := image.Pt(
		max(d.grown(have.X, w), min(max(2*have.X, spritePageMin), limit.W)),
		max(d.grown(have.Y, h), min(max(2*have.Y, spritePageMin), limit.H)),
	)
	if size == have {
		return false
	}
	grown, err := d.replaceSurface(d.page, size.X, size.Y)
	if err != nil {
		f.fail(err)
		return false
	}
	f.repoint(d.page, grown)
	d.page = grown
	return true
}

// repoint moves the segment's uploads and copies into old, and the draws
// sampling it, to grown, which holds the same at the same place.
func (f *frame) repoint(old, grown *surface) {
	if old == nil {
		return
	}
	for i := range f.uploads {
		if u := &f.uploads[i]; u.dst == old {
			u.dst = grown
		}
	}
	for i := range f.moves {
		if m := &f.moves[i]; m.dst == old {
			m.dst = grown
		}
	}
	for i := range f.steps {
		st := &f.steps[i]
		if st.tex == old {
			st.tex = grown
		}
		if st.tex2 == old {
			st.tex2 = grown
		}
	}
}

// place packs a w x h sprite onto the page, false when it has no room.
func (f *frame) place(w, h int) (image.Point, bool) {
	page := f.d.page
	if page == nil || w > page.w {
		return image.Point{}, false
	}
	if f.px+w > page.w {
		f.px, f.py, f.shelf = 0, f.py+f.shelf, 0
	}
	if f.py+h > page.h {
		return image.Point{}, false
	}
	at := image.Pt(f.px, f.py)
	f.px += w
	f.shelf = max(f.shelf, h)
	return at, true
}

// cpu runs fn, a layer call the GPU does not do, on the CPU: it reads
// back the regions of the surfaces fn reads (the first is the one it
// writes) into scratch canvases, runs fn over them, and uploads the
// written region back.
func (f *frame) cpu(region render.Rect, surfaces []*surface, fn func(cvs []*render.Canvas)) {
	region = region.Intersect(f.bounds())
	for _, s := range surfaces {
		e := s.extent()
		region = region.Intersect(render.Rect{X: e.Min.X, Y: e.Min.Y, W: e.Dx(), H: e.Dy()})
	}
	if f.err != nil || region.Empty() {
		return
	}
	r := rectOf(region)
	var offsets [2]int
	for i, s := range surfaces {
		offsets[i] = f.downloads
		f.steps = append(f.steps, step{kind: stepDownload, dst: s, region: r, offset: f.downloads, at: s.origin})
		f.downloads += r.Dx() * r.Dy() * 4
	}
	f.stats.readbacks++
	f.stats.prims += len(f.prims)
	if f.err = f.flushSegment(); f.err != nil {
		return
	}
	if f.err = f.d.idle(); f.err != nil {
		return
	}
	if f.err = f.d.readback.invalidate(); f.err != nil {
		return
	}
	f.cpuCanvases = f.cpuCanvases[:0]
	for i := range surfaces {
		sc, err := f.d.scratchCanvas(i, f.target.s.w, f.target.s.h, f.scale)
		if err != nil {
			f.fail(err)
			return
		}
		sc.put(region, f.d.readback.mapped[offsets[i]:])
		f.cpuCanvases = append(f.cpuCanvases, sc.cv)
	}
	fn(f.cpuCanvases)
	out, off := f.stage(r.Dx() * r.Dy() * 4)
	if out == nil {
		return
	}
	f.uploads = append(f.uploads, upload{dst: surfaces[0], at: surfaces[0].origin, region: r, offset: off, rowLength: r.Dx()})
	f.d.scratches[0].take(out, region)
	for _, sc := range f.d.scratches[1:len(surfaces)] {
		sc.clear(region)
	}
}

// flushSegment submits the recorded segment of a frame that goes on,
// without waiting for it, and starts the next.
func (f *frame) flushSegment() error {
	if err := f.submit(f.record, submission{}); err != nil {
		return err
	}
	if err := f.d.takeFrameBuffers(); err != nil {
		return err
	}
	f.mapSegment()
	return nil
}

// flushFinal submits the frame's last segment, without waiting for it,
// and hands the target back to its consumer.
func (f *frame) flushFinal() error {
	d := f.d
	publishes := f.fencing == explicitFence || d.publishes(f.target)
	err := f.submit(func(cb vk.CommandBuffer) {
		f.record(cb)
		f.target.release(cb)
	}, submission{signals: publishes})
	if err != nil {
		return err
	}
	if f.fencing == implicitFence {
		return d.publish(f.target, publishes)
	}
	fd, err := d.exportFrameSignal()
	if err != nil {
		return err
	}
	if fd < 0 {
		err = d.idle()
	}
	f.syncFile = fd
	return err
}

// submit submits the recorded segment through record, with the buffers
// it read handed to its submission.
func (f *frame) submit(record func(cb vk.CommandBuffer), sub submission) error {
	d, fb := f.d, f.d.current
	f.steps = occlude(f.steps, func(st *step) bool { return st.covers }, f.targetReach)
	if err := d.fitReadback(f.downloads); err != nil {
		return err
	}
	f.stats.segments++
	d.masks.segment++
	d.stills.segment++
	fb.staged = f.staged
	err := d.submitAsync(record, sub)
	f.clear()
	if err != nil {
		return err
	}
	d.inflight[len(d.inflight)-1].buffers = fb
	d.current = nil
	f.forgetStaged()
	return nil
}

// mapSegment points the segment's primitives and words at the buffers the
// GPU reads, so a draw writes them in place.
func (f *frame) mapSegment() {
	fb := f.d.current
	f.prims = unsafe.Slice((*prim)(unsafe.Pointer(unsafe.SliceData(fb.prims.mapped))), len(fb.prims.mapped)/primSize)[:0]
	f.words = unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(fb.words.mapped))), len(fb.words.mapped)/4)[:0]
}

// roomFor makes room for n more primitives and words in the segment's
// buffers, moving what it holds when they grow; false after an error.
func (f *frame) roomFor(prims, words int) bool {
	np, nw := len(f.prims), len(f.words)
	if np+prims <= cap(f.prims) && nw+words <= cap(f.words) {
		return true
	}
	d, fb := f.d, f.d.current
	if np+prims > cap(f.prims) {
		d.primBytes = max(d.primBytes, 2*(np+prims)*primSize)
		grown, err := d.newBuffer(d.primBytes, vk.BufferUsageStorageBufferBit)
		if err != nil {
			f.fail(fmt.Errorf("gpu: a segment's %d primitives: %w", np+prims, err))
			return false
		}
		copy(grown.mapped, fb.prims.mapped[:np*primSize])
		fb.prims.close()
		fb.prims = grown
	}
	if nw+words > cap(f.words) {
		d.wordBytes = max(d.wordBytes, 2*(nw+words)*4)
		grown, err := d.newBuffer(d.wordBytes, vk.BufferUsageStorageBufferBit)
		if err != nil {
			f.fail(fmt.Errorf("gpu: a segment's %d words: %w", nw+words, err))
			return false
		}
		copy(grown.mapped, fb.words.mapped[:nw*4])
		fb.words.close()
		fb.words = grown
	}
	d.bindPrims(fb)
	f.mapSegment()
	f.prims, f.words = f.prims[:np], f.words[:nw]
	return true
}

// clear empties the recorded segment, keeping its slices' capacity.
func (f *frame) clear() {
	f.prims, f.words = nil, nil
	f.steps, f.uploads, f.moves, f.staged = f.steps[:0], f.uploads[:0], f.moves[:0], 0
	f.px, f.py, f.shelf, f.downloads = 0, 0, 0, 0
}

// record records the segment: its moves, its uploads, then its steps,
// draws sharing a surface in one render pass.
func (f *frame) record(cb vk.CommandBuffer) {
	d := f.d
	f.target.acquire(cb, dmabuf.Write)
	d.carrier.start(d, f.target)
	for _, c := range f.carries {
		d.carrier.record(cb, c)
	}
	f.stats.carryBarriers += d.carrier.barriers
	clear(f.carries)
	f.carries = f.carries[:0]
	for i := range f.moves {
		f.recordCopy(cb, &f.moves[i])
		page := f.moves[i].dst
		fullBarrier(d, cb, page.image, page.layout, page.layout, vk.QueueFamilyIgnored, vk.QueueFamilyIgnored)
	}
	for _, u := range f.uploads {
		u.dst.upload(cb, u.region.Sub(u.at), d.current.staging, u.offset, u.rowLength)
	}
	for _, u := range f.uploads {
		u.dst.to(cb, vk.ImageLayoutShaderReadOnlyOptimal)
	}
	f.schedule()
	var pass *surface
	var pipe vk.Pipeline
	var tex, tex2 *surface
	end := func() {
		if pass != nil {
			d.cmds.CmdEndRenderPass(cb)
			pass = nil
		}
	}
	for i := range f.steps {
		st := &f.steps[i]
		switch st.kind {
		case stepCopy:
			end()
			f.recordCopy(cb, st)
		case stepDownload:
			end()
			st.dst.download(cb, st.region.Sub(st.at), d.readback, st.offset, 0)
		case stepDraw:
			sampled, sampled2 := st.tex, st.tex2
			if sampled == nil {
				sampled = d.blank
			}
			if sampled2 == nil {
				sampled2 = d.blank
			}
			for _, t := range [2]*surface{sampled, sampled2} {
				if t.layout != vk.ImageLayoutShaderReadOnlyOptimal {
					end()
					t.to(cb, vk.ImageLayoutShaderReadOnlyOptimal)
				}
			}
			if pass != st.dst {
				end()
				f.readyRun(cb, i)
				f.begin(cb, st.dst, f.passArea(i))
				pass, pipe, tex, tex2 = st.dst, 0, nil, nil
			}
			want := d.primPipeline(st.pipe, st.only)
			if pipe != want {
				d.cmds.CmdBindPipeline(cb, vk.PipelineBindPointGraphics, want)
				pipe = want
				f.stats.pipelineBinds++
			}
			if tex != sampled {
				d.cmds.CmdBindDescriptorSets(cb, vk.PipelineBindPointGraphics, d.layout, 1, 1, &sampled.set, 0, nil)
				tex = sampled
				f.stats.textureBinds++
			}
			if tex2 != sampled2 {
				d.cmds.CmdBindDescriptorSets(cb, vk.PipelineBindPointGraphics, d.layout, 2, 1, &sampled2.set, 0, nil)
				tex2 = sampled2
				f.stats.textureBinds++
			}
			if at := st.constants(); at != d.args.frame {
				d.args.frame = at
				f.pushFrame(cb)
			}
			d.cmds.CmdDraw(cb, 4, st.count, 0, st.first)
			f.stats.draws++
			f.stats.drawn += int(st.count)
			f.stats.shadedPixels += st.pixels
		}
	}
	end()
}

// recordCopy records the stepCopy st.
func (f *frame) recordCopy(cb vk.CommandBuffer, st *step) {
	d := f.d
	st.src.to(cb, vk.ImageLayoutTransferSrcOptimal)
	st.dst.to(cb, vk.ImageLayoutTransferDstOptimal)
	layers := vk.ImageSubresourceLayers{AspectMask: vk.ImageAspectFlags(vk.ImageAspectColorBit), LayerCount: 1}
	d.args.copy = vk.ImageCopy{
		SrcSubresource: layers, SrcOffset: offset3D(st.region.Min.Sub(st.srcAt)), DstSubresource: layers, DstOffset: offset3D(st.region.Min.Sub(st.at)),
		Extent: extent3D(st.region.Dx(), st.region.Dy()),
	}
	d.cmds.CmdCopyImage(cb, st.src.image, vk.ImageLayoutTransferSrcOptimal, st.dst.image, vk.ImageLayoutTransferDstOptimal, 1, &d.args.copy)
}

// schedule joins steps into one surface that other steps split apart,
// so the draws into a surface run in as few render passes as their
// order allows: each step moves back to the last step before it into its
// surface, then each forward to the next, when it commutes with every
// step it passes (they neither read nor write the part of a surface it
// writes, and it neither reads nor writes the parts they write). A layer
// a frame draws between its target's draws thereby runs ahead of the
// target's single pass. Steps into one surface keep their order, and
// downloads stay where they are.
func (f *frame) schedule() {
	steps := f.steps
	for i := range steps {
		if j, ok := joinAt(steps, i, -1); ok {
			st := steps[i]
			copy(steps[j+2:i+1], steps[j+1:i])
			steps[j+1] = st
		}
	}
	for i := range slices.Backward(steps) {
		if j, ok := joinAt(steps, i, 1); ok {
			st := steps[i]
			copy(steps[i:j-1], steps[i+1:j])
			steps[j-1] = st
		}
	}
}

// joinAt is the nearest step from i in direction dir (-1 back, 1 on)
// into the surface step i draws into, when step i commutes with every
// step between and at least one lies between.
func joinAt(steps []step, i, dir int) (int, bool) {
	if steps[i].kind == stepDownload {
		return 0, false
	}
	for j := i + dir; j >= 0 && j < len(steps); j += dir {
		if steps[j].dst == steps[i].dst {
			return j, j != i+dir
		}
		if steps[j].kind == stepDownload || !commute(&steps[j], &steps[i]) {
			return 0, false
		}
	}
	return 0, false
}

// commute reports whether steps a and b may run in either order: neither
// touches the part of the surface the other writes.
func commute(a, b *step) bool { return !clash(a, b, a.dst) && !clash(b, a, b.dst) }

// clash reports whether b touches the part of x that a writes there.
func clash(a, b *step, x *surface) bool {
	ra, oa, _ := a.area(x)
	rb, ob, touches := b.area(x)
	return touches && (oa != ob || rb.Overlaps(ra))
}

// everywhere is a part of a surface that overlaps every other.
var everywhere = image.Rectangle{Min: image.Point{X: math.MinInt32, Y: math.MinInt32}, Max: image.Point{X: math.MaxInt32, Y: math.MaxInt32}}

// area is the part of x the step reads or writes, and whether it touches
// x at all: its region where it draws or copies, what it samples where
// that is known, all of x where not.
func (s *step) area(x *surface) (r image.Rectangle, at image.Point, touches bool) {
	if x == nil {
		return image.Rectangle{}, image.Point{}, false
	}
	switch {
	case s.dst == x:
		r, at, touches = s.region, s.at, true
	case s.src == x:
		r, at, touches = s.region, s.srcAt, true
	}
	if s.tex == x || s.tex2 == x {
		reads := everywhere
		if s.readsKnown {
			reads = s.reads
		}
		at = s.texAt
		if s.tex != x {
			at = s.tex2At
		}
		r, touches = r.Union(reads), true
	}
	return r, at, touches
}

// readyRun moves every texture the draws from step i on into its
// surface sample to the layout sampling wants, before their render pass
// begins, so none ends the pass to change it.
func (f *frame) readyRun(cb vk.CommandBuffer, i int) {
	dst := f.steps[i].dst
	for j := i; j < len(f.steps) && f.steps[j].kind == stepDraw && f.steps[j].dst == dst; j++ {
		for _, t := range [2]*surface{f.steps[j].tex, f.steps[j].tex2} {
			if t != nil && t != dst {
				t.to(cb, vk.ImageLayoutShaderReadOnlyOptimal)
			}
		}
	}
}

// passArea is what the draws from step i on into its surface touch, in
// the surface's texels.
func (f *frame) passArea(i int) image.Rectangle {
	dst := f.steps[i].dst
	area := f.steps[i].region.Sub(f.steps[i].at)
	for j := i + 1; j < len(f.steps) && f.steps[j].kind == stepDraw && f.steps[j].dst == dst; j++ {
		area = area.Union(f.steps[j].region.Sub(f.steps[j].at))
	}
	return area
}

// begin opens a render pass on s over area with the frame's viewport and
// bindings.
func (f *frame) begin(cb vk.CommandBuffer, s *surface, area image.Rectangle) {
	d := f.d
	s.to(cb, vk.ImageLayoutColorAttachmentOptimal)
	d.args.scissor = rect2D(area.Intersect(image.Rect(0, 0, s.w, s.h)))
	d.args.passBegin = vk.RenderPassBeginInfo{SType: vk.StructureTypeRenderPassBeginInfo, RenderPass: d.pass, Framebuffer: s.fb, RenderArea: d.args.scissor}
	d.cmds.CmdBeginRenderPass(cb, &d.args.passBegin, vk.SubpassContentsInline)
	f.stats.passes++
	d.args.viewport = vk.Viewport{Width: float32(s.w), Height: float32(s.h), MaxDepth: 1}
	d.cmds.CmdSetViewport(cb, 0, 1, &d.args.viewport)
	d.cmds.CmdSetScissor(cb, 0, 1, &d.args.scissor)
	d.cmds.CmdBindDescriptorSets(cb, vk.PipelineBindPointGraphics, d.layout, 0, 1, &d.current.set, 0, nil)
	d.args.frame = frameConstants{}
}

// constants are the frame constants the draw step st runs under: its
// surface's size and the device origins its surface and textures stood
// at when it was recorded.
func (st *step) constants() frameConstants {
	return frameConstants{
		w: float32(st.dst.w), h: float32(st.dst.h),
		ox: float32(st.at.X), oy: float32(st.at.Y),
		t1x: float32(st.texAt.X), t1y: float32(st.texAt.Y),
		t2x: float32(st.tex2At.X), t2y: float32(st.tex2At.Y),
		round: st.round.Box, radii: st.round.Radii,
	}
}

// pushFrame hands the shaders the frame constants as they stand.
func (f *frame) pushFrame(cb vk.CommandBuffer) {
	d := f.d
	d.cmds.CmdPushConstants(cb, d.layout, vk.ShaderStageFlags(vk.ShaderStageVertexBit|vk.ShaderStageFragmentBit), 0, uint32(unsafe.Sizeof(d.args.frame)), unsafe.Pointer(&d.args.frame))
}

func (f *frame) ClearDevice(s render.State, r render.Rect, col render.Color) {
	p := prim{quad: quadOf(s.Bounds), cols: [4]uint32{uint32(col)}, info: [4]uint32{kindRect, 255, 0, flagRaw}}
	f.drawOn(s, nil, pipeReplace, p)
}

func (f *frame) FillRectDevice(s render.State, r render.Rect, col render.Color) {
	if col == 0 {
		return
	}
	p := shaded(kindRect, s, 0)
	p.quad, p.cols[0] = quadOf(s.Bounds), uint32(col)
	f.drawOn(s, nil, pipeOver, p)
}

func (f *frame) DrawRetained(s render.State, src render.RetainedFrame, x, y int) {
	if f.err != nil {
		return
	}
	d := src.Dirty
	tex, ok := f.imageTexture(retainedTexels(src), src.ID, src.Version, src.DirtySince, image.Rect(d.X, d.Y, d.X+d.W, d.Y+d.H))
	if !ok {
		f.sprite(s, "DrawRetained", func(cv *render.Canvas) { cv.DrawCanvasDevice(src.Canvas(), x, y) })
		return
	}
	p := shaded(kindTexture, s, flagOpaqueStores)
	p.quad, p.inner = quadOf(s.Bounds), [4]float32{float32(x), float32(y)}
	f.drawImageTex(s, texRef{s: tex}, p)
}

func (f *frame) DrawLayerAt(s render.State, src *render.Layer, x, y int) {
	p := shaded(kindTexture, s, flagOpaqueStores)
	reach := f.reach(src)
	reach.X, reach.Y = reach.X+x, reach.Y+y
	p.quad, p.inner = quadOf(s.Bounds.Intersect(reach)), [4]float32{float32(x), float32(y)}
	f.drawOn(s, f.layer(src), pipeOver, p)
}

func (f *frame) RoundedRect(s render.State, r render.Rect, radius int, col render.Color) {
	full := render.MapRect(r, f.scale)
	p := shaded(kindRounded, s, 0)
	p.quad, p.box, p.radii[0], p.cols[0] = quadOf(s.Bounds), quadOf(full), render.RoundedRadius(full, radius, f.scale), uint32(col)
	f.drawOn(s, nil, pipeOver, p)
}

func (f *frame) Line(s render.State, x0, y0, x1, y1, width int, col render.Color) {
	if width < 1 {
		return
	}
	g := render.LineOf(x0, y0, x1, y1, width, f.scale)
	p := shaded(kindLine, s, 0)
	p.cols[0] = uint32(col)
	p.box, p.radii = [4]float32{g.AX, g.AY, g.DX, g.DY}, [4]float32{g.InvLen2, g.Half}
	for q := range lineQuads(g, s.Bounds) {
		p.quad = quadOf(q)
		f.drawOn(s, nil, pipeOver, p)
	}
}

func lineQuads(g render.LineGeometry, b render.Rect) iter.Seq[render.Rect] {
	return func(yield func(render.Rect) bool) {
		strip := max(int(math.Ceil(float64(4*float64(g.Half))+2)), (b.H+maxLineStrips-1)/maxLineStrips)
		for y0 := b.Y; y0 < b.Y+b.H; y0 += strip {
			y1 := min(y0+strip, b.Y+b.H)
			from, to := b.X+b.W, b.X
			for y := y0; y < y1; y++ {
				a, z := g.RowSpan(y)
				from, to = min(from, max(a, b.X)), max(to, min(z, b.X+b.W))
			}
			if to > from && !yield(render.Rect{X: from, Y: y0, W: to - from, H: y1 - y0}) {
				return
			}
		}
	}
}

const maxLineStrips = 64

func (f *frame) Shadow(s render.State, r render.Rect, cornerRadius, blur int, col render.Color) {
	if f.err != nil || col.A() == 0 {
		return
	}
	area, n := around(s.Bounds, render.RectShadowHollow(r, cornerRadius, f.scale))
	if n == 0 {
		return
	}
	m, box, kw, kh, ok := render.RectShadow(r, cornerRadius, blur, f.scale)
	if !ok {
		return
	}
	if !f.stretched(s, area[:n], m, box, kw, kh, col) {
		f.sprite(s, "Shadow", func(cv *render.Canvas) { cv.Shadow(r, cornerRadius, blur, col) })
	}
}

// stretched draws col through m, the mask of a kw x kh core box, over
// the device box, within area; false when no atlas page holds m.
func (f *frame) stretched(s render.State, area []render.Rect, m *render.ShadowMask, box render.Rect, kw, kh int, col render.Color) bool {
	pos, ok := f.maskSlot(m)
	if !ok {
		return false
	}
	x0, y0 := m.Origin()
	p := shaded(kindStretch, s, 0)
	p.box, p.cols[0] = [4]float32{float32(box.X), float32(box.Y), float32(box.W), float32(box.H)}, uint32(col)
	p.radii, p.inner = [4]float32{float32(kw), float32(kh)}, [4]float32{float32(pos.X - x0), float32(pos.Y - y0)}
	f.drawWithin(s, area, f.d.masks.page, p)
	return true
}

// drawWithin draws p, sampling tex, over each rect of area.
func (f *frame) drawWithin(s render.State, area []render.Rect, tex *surface, p prim) {
	for _, r := range area {
		p.quad = quadOf(r)
		f.drawOn(s, tex, pipeOver, p)
	}
}

func (f *frame) DrawImage(s render.State, img image.Image, x, y int) {
	b := img.Bounds()
	f.scaledImage(s, img, render.MapRect(render.Rect{X: x, Y: y, W: b.Dx(), H: b.Dy()}, f.scale), func(cv *render.Canvas) { cv.DrawImage(img, x, y) })
}

// texRef is the texture an image's pixels are on and where they start
// on it: a texture of their own from its origin, or the still atlas page
// from their slot. A nil s is an image on its way, drawn by no one this
// frame.
type texRef struct {
	s  *surface
	at image.Point
}

// texture is img's texture when the GPU keeps one for it: a still or
// versioned image's.
func (f *frame) texture(img image.Image) (texRef, bool) {
	if f.err != nil {
		return texRef{}, false
	}
	switch v := img.(type) {
	case render.StillImage:
		if atlased(v) {
			at, ok := f.stillSlot(v)
			return texRef{s: f.d.stills.page, at: at}, ok
		}
		s, ok := f.imageTexture(rgbaTexels(v.RGBA), v.ID, 0, 0, image.Rectangle{})
		return texRef{s: s}, ok
	case render.VersionedImage:
		s, ok := f.imageTexture(rgbaTexels(v.RGBA), v.ID, v.Version, v.DirtySince, v.Dirty)
		return texRef{s: s}, ok
	}
	return texRef{}, false
}

// drawImageTex draws p, a primitive sampling an image's pixels, from t
// onto the surface s names.
func (f *frame) drawImageTex(s render.State, t texRef, p prim) {
	p.cols[2], p.cols[3] = intconv.Must[uint32](t.at.X), intconv.Must[uint32](t.at.Y)
	f.drawOn(s, t.s, pipeOver, p)
}

// scaledImage draws img nearest-sampled into the device rect full, as
// render's DrawImage and DrawImageRect map it: a pixel's texel is its
// offset into full scaled by the image's size over full's, in integers.
// An image the GPU keeps no texture for draws as a sprite through
// raster, from its visible pixels.
func (f *frame) scaledImage(s render.State, img image.Image, full render.Rect, raster func(cv *render.Canvas)) {
	tex, ok := f.texture(img)
	if !ok {
		f.sprite(s, "scaled image", raster)
		return
	}
	if tex.s == nil {
		return
	}
	b := img.Bounds()
	p := shaded(kindImage, s, 0)
	p.quad, p.box = quadOf(s.Bounds), [4]float32{float32(full.X), float32(full.Y), float32(full.W), float32(full.H)}
	p.radii = [4]float32{float32(b.Dx()), float32(b.Dy())}
	f.drawImageTex(s, tex, p)
}

func (f *frame) DrawImageCover(s render.State, img image.Image, r render.Rect, radii render.Corners) {
	if img.Bounds().Empty() || r.Empty() {
		return
	}
	tex, ok := f.texture(img)
	if !ok {
		f.sprite(s, "DrawImageCover", func(cv *render.Canvas) { cv.DrawImageCover(img, r, radii) })
		return
	}
	if tex.s == nil {
		return
	}
	g := render.CoverOf(img.Bounds(), r, radii, f.scale)
	p := shaded(kindCover, s, 0)
	p.quad, p.box = quadOf(s.Bounds), quadOf(g.Full)
	p.radii, p.inner = [4]float32{g.Rad, g.OffX, g.OffY, g.InvScale}, [4]float32{float32(g.W), float32(g.H)}
	f.drawImageTex(s, tex, p)
}

func (f *frame) DrawImageDevice(s render.State, img image.Image, x, y int) {
	tex, ok := f.texture(img)
	if !ok {
		f.sprite(s, "DrawImageDevice", func(cv *render.Canvas) { cv.DrawImageDevice(img, x, y) })
		return
	}
	if tex.s == nil {
		return
	}
	p := shaded(kindTexture, s, flagOpaqueStores)
	p.quad, p.inner = quadOf(s.Bounds), [4]float32{float32(x), float32(y)}
	f.drawImageTex(s, tex, p)
}

func (f *frame) DrawImageRect(s render.State, img image.Image, r render.Rect) {
	f.scaledImage(s, img, render.MapRect(r, f.scale), func(cv *render.Canvas) { cv.DrawImageRect(img, r) })
}

func (f *frame) DrawImageMapped(s render.State, img image.Image, src render.Rect, m render.Affine) {
	tex, ok := f.texture(img)
	if !ok {
		f.sprite(s, "DrawImageMapped", func(cv *render.Canvas) { cv.DrawImageMapped(img, src, m) })
		return
	}
	mp, invertible := render.ImageMap(img, m)
	b := img.Bounds()
	local := src.Intersect(render.Rect{X: b.Min.X, Y: b.Min.Y, W: b.Dx(), H: b.Dy()})
	if tex.s == nil || !invertible || local.Empty() {
		return
	}
	local.X, local.Y = local.X-b.Min.X, local.Y-b.Min.Y
	p := shaded(kindComposite, s, 0)
	p.quad, p.inner = quadOf(s.Bounds), quadOf(local)
	p.m0, p.m1, p.m2, p.widths = mappedRows(&mp)
	f.drawImageTex(s, tex, p)
}

func (f *frame) DrawIcon(s render.State, ic *render.Icon, x, y int, m render.Affine) {
	mp, invertible := render.MappedOf(ic.Xform(x, y, m, f.scale))
	img := ic.Still()
	var tex texRef
	ok := invertible
	if ok {
		tex, ok = f.texture(img)
	}
	if !ok {
		f.sprite(s, "DrawIcon", func(cv *render.Canvas) { ic.DrawXformed(cv, x, y, m) })
		return
	}
	if tex.s == nil {
		return
	}
	p := shaded(kindComposite, s, 0)
	p.quad, p.inner = quadOf(s.Bounds), [4]float32{0, 0, float32(img.Rect.Dx()), float32(img.Rect.Dy())}
	p.m0, p.m1, p.m2, p.widths = mappedRows(&mp)
	f.drawImageTex(s, tex, p)
}

func (f *frame) Arc(s render.State, cx, cy, radius, width, start, sweep float64, col render.Color) {
	if width <= 0 || radius <= 0 || sweep <= 0 || col == 0 {
		return
	}
	g := render.ArcOf(cx, cy, radius, width, start, sweep, f.scale)
	full := float32(0)
	if g.Full {
		full = 1
	}
	p := shaded(kindArc, s, 0)
	p.quad, p.cols[0] = quadOf(s.Bounds), uint32(col)
	p.box, p.radii, p.inner = [4]float32{g.CX, g.CY, g.R, g.Half}, [4]float32{g.Start, g.Sweep, full}, [4]float32{g.SX, g.SY, g.EX, g.EY}
	f.drawOn(s, nil, pipeOver, p)
}

func (f *frame) BoxShadow(s render.State, r render.Rect, radii render.Corners, sh render.BoxShadow) {
	if f.err != nil || sh.Color.A() == 0 {
		return
	}
	area, n := around(s.Bounds, render.BoxShadowHollow(r, radii, sh, f.scale))
	if n == 0 {
		return
	}
	m, box, kw, kh := render.BoxShadowMask(r, radii, sh, f.scale)
	if !f.stretched(s, area[:n], m, box, kw, kh, sh.Color) {
		f.sprite(s, "BoxShadow", func(cv *render.Canvas) { cv.BoxShadow(r, radii, sh) })
	}
}

func (f *frame) PaintGrain(s render.State, r render.Rect, radii render.Corners, opacity float64, ox, oy int) {
	if opacity <= 0 {
		return
	}
	box, rc := render.DeviceBox(r, radii, f.scale)
	o := render.MapRect(render.Rect{X: ox, Y: oy}, f.scale)
	p := shaded(kindGrain, s, 0)
	p.quad, p.box, p.radii = quadOf(s.Bounds), box, rc
	p.cols = [4]uint32{render.GrainStrength(opacity), intconv.Uint32Bits(intconv.Must[int32](o.X)), intconv.Uint32Bits(intconv.Must[int32](o.Y))}
	f.drawOn(s, nil, pipeOver, p)
}

func (f *frame) RoundedBorderSides(s render.State, r render.Rect, radii render.Corners, widths render.Insets, cols [4]render.Color) {
	if widths.Zero() {
		return
	}
	outer, oradii, inner, iradii, w := render.BorderRing(r, radii, widths, f.scale)
	area, n := around(s.Bounds, render.SolidOf(inner, iradii))
	p := shaded(kindBorder, s, 0)
	p.box, p.radii, p.inner, p.iradii, p.widths = outer, oradii, inner, iradii, render.SideReciprocals(w)
	p.cols = [4]uint32{uint32(cols[0]), uint32(cols[1]), uint32(cols[2]), uint32(cols[3])}
	f.drawWithin(s, area[:n], nil, p)
}

func (f *frame) RoundedRectCorners(s render.State, r render.Rect, radii render.Corners, col render.Color) {
	if col == 0 {
		return
	}
	box, rc := render.DeviceBox(r, radii, f.scale)
	p := shaded(kindRRect, s, 0)
	p.quad, p.box, p.radii, p.cols[0] = quadOf(s.Bounds), box, rc, uint32(col)
	f.drawOn(s, nil, pipeOver, p)
}

func (f *frame) PaintGradient(s render.State, r render.Rect, radii render.Corners, g render.Gradient) {
	if len(g.Stops) == 0 {
		return
	}
	m, ok := g.DeviceMap(r, radii, f.scale)
	if !ok {
		return
	}
	box, rc := render.DeviceBox(r, radii, f.scale)
	p := shaded(kindGradient, s, 0)
	p.quad, p.box, p.radii = quadOf(s.Bounds), box, rc
	f.gradientStops(&p, m, g)
	f.drawOn(s, nil, pipeOver, p)
}

// gradientStops sets p's gradient mapping m and appends g's stops to the
// frame's words, as the shader's gradientAt and sampleStops read them.
func (f *frame) gradientStops(p *prim, m render.GradientMap, g render.Gradient) {
	p.m0 = [4]float32{float32(m.CX), float32(m.CY), float32(m.DX), float32(m.DY)}
	p.m1 = [4]float32{m.InvLength, m.InvRX, m.InvRY, float32(m.From)}
	p.m2 = [4]float32{float32(m.Kind), float32(g.Extend), float32(len(f.words)), float32(len(g.Stops))}
	if !f.roomFor(0, 1+3*len(g.Stops)) {
		return
	}
	// The stops as the shader reads them: the stop range's reciprocal,
	// then each stop's position, color, and its segment's reciprocal.
	lo, hi := float32(g.Stops[0].Pos), float32(g.Stops[len(g.Stops)-1].Pos)
	f.words = append(f.words, math.Float32bits(render.Reciprocal(hi-lo)))
	prev := lo
	for _, st := range g.Stops {
		pos, inv := float32(st.Pos), float32(0)
		if pos-prev > 0 {
			inv = render.Reciprocal(pos - prev)
		}
		f.words = append(f.words, math.Float32bits(pos), uint32(st.Color), math.Float32bits(inv))
		prev = pos
	}
}

// tiled is a primitive of kind over g's tiles, as the shader's tileAt
// reads them.
func tiled(kind uint32, s render.State, g render.TileGeometry) prim {
	p := shaded(kind, s, 0)
	p.quad, p.box, p.radii = quadOf(s.Bounds), g.Box, g.Radii
	p.inner = [4]float32{g.X0, g.Y0, g.W, g.H}
	p.iradii = [4]float32{g.PeriodX, g.PeriodY, g.InvPeriodX, g.InvPeriodY}
	if g.RepeatX {
		p.widths[0] = 1
	}
	if g.RepeatY {
		p.widths[1] = 1
	}
	return p
}

func (f *frame) PaintGradientTiles(s render.State, g render.Gradient, t render.Tile, clip render.Rect, radii render.Corners) {
	if len(g.Stops) == 0 {
		return
	}
	m, ok := g.TileMap(t, f.scale)
	if !ok {
		return
	}
	tg, ok := render.TileGeometryOf(t, clip, radii, f.scale)
	if !ok {
		return
	}
	p := tiled(kindGradientTiles, s, tg)
	f.gradientStops(&p, m, g)
	f.drawOn(s, nil, pipeOver, p)
}

// PaintImageTiles samples a still or versioned image's texture over
// the tiles; any other image draws as a sprite.
func (f *frame) PaintImageTiles(s render.State, img image.Image, t render.Tile, clip render.Rect, radii render.Corners) {
	ib := img.Bounds()
	tg, ok := render.TileGeometryOf(t, clip, radii, f.scale)
	if ib.Empty() || !ok {
		return
	}
	tex, ok := f.texture(img)
	if !ok {
		f.sprite(s, "PaintImageTiles", func(cv *render.Canvas) { cv.PaintImageTiles(img, t, clip, radii) })
		return
	}
	if tex.s == nil {
		return
	}
	p := tiled(kindImageTiles, s, tg)
	p.widths[2], p.widths[3] = render.TexelScale(ib.Dx(), tg.W), render.TexelScale(ib.Dy(), tg.H)
	p.cols[0], p.cols[1] = intconv.Must[uint32](ib.Dx()), intconv.Must[uint32](ib.Dy())
	f.drawImageTex(s, tex, p)
}

func (f *frame) FillPath(s render.State, path *render.Path, col render.Color) {
	if f.err != nil || col == 0 {
		return
	}
	if r, radii, ok := path.RoundedRect(f.scale); ok {
		f.RoundedRectCorners(s, r, radii, col)
		return
	}
	if m, at, ok := render.PathCoverageMask(path, f.scale); ok {
		if pos, placed := f.maskSlot(m); placed {
			p := shaded(kindMask, s, 0)
			p.quad, p.inner, p.cols[0] = quadOf(s.Bounds.Intersect(at)), [4]float32{float32(at.X - pos.X), float32(at.Y - pos.Y)}, uint32(col)
			f.drawOn(s, f.d.masks.page, pipeOver, p)
			return
		}
	}
	mask, box := f.pathScratch.PathMask(path, s.Bounds, f.scale)
	if mask == nil {
		return
	}
	at, ok := f.maskUpload(mask, box)
	if !ok {
		return
	}
	p := shaded(kindMask, s, 0)
	p.quad, p.inner, p.cols[0] = quadOf(box), [4]float32{float32(box.X - at.X), float32(box.Y - at.Y)}, uint32(col)
	f.drawOn(s, f.d.page, pipeOver, p)
}

// maskUpload uploads mask, box's coverage, to the sprite page this
// segment and returns where; false after an error.
func (f *frame) maskUpload(mask *image.Alpha, box render.Rect) (image.Point, bool) {
	at, ok := f.pageSlot(box.W, box.H)
	if !ok {
		return image.Point{}, false
	}
	out, off := f.stage(box.W * box.H * 4)
	if out == nil {
		return image.Point{}, false
	}
	f.uploads = append(f.uploads, upload{dst: f.d.page, region: image.Rect(at.X, at.Y, at.X+box.W, at.Y+box.H), offset: off, rowLength: box.W})
	o := 0
	for y := range box.H {
		for _, c := range mask.Pix[y*mask.Stride : y*mask.Stride+box.W] {
			out[o], out[o+1], out[o+2], out[o+3] = c, c, c, c
			o += 4
		}
	}
	return at, true
}

func (f *frame) Glyph(s render.State, p render.GlyphPen, col render.Color, r render.GlyphRaster) {
	if f.err != nil || f.rasterGlyph(s, col, r) {
		return
	}
	f.sprite(s, "Glyph", func(cv *render.Canvas) { cv.DrawGlyph(p, col) })
}

// rasterGlyph draws a glyph from its raster: its mask from the mask
// atlas tinted with col, its color raster as the still it is, nothing
// for a blank glyph; false for a raster the GPU keeps no texture for.
func (f *frame) rasterGlyph(s render.State, col render.Color, r render.GlyphRaster) bool {
	if m, at, ok := r.Mask(); ok {
		pos, ok := f.maskSlot(m)
		if !ok {
			return false
		}
		p := shaded(kindMask, s, 0)
		p.quad, p.inner, p.cols[0] = quadOf(s.Bounds), [4]float32{float32(at.X - pos.X), float32(at.Y - pos.Y)}, uint32(col)
		f.drawOn(s, f.d.masks.page, pipeOver, p)
		return true
	}
	img, at, ok := r.Color()
	if !ok {
		return true
	}
	tex, ok := f.texture(img)
	if !ok {
		return false
	}
	if tex.s != nil {
		p := shaded(kindTexture, s, 0)
		p.quad, p.inner = quadOf(s.Bounds), [4]float32{float32(at.X), float32(at.Y)}
		f.drawImageTex(s, tex, p)
	}
	return true
}

func (f *frame) Layer(s render.State, l *render.Layer, region render.Rect) {
	f.readyLayer(l, region, keptLayer)
}

func (f *frame) ScratchLayer(s render.State, l *render.Layer, region render.Rect) {
	f.readyLayer(l, region, scratchLayer)
}

// layerUse is what a layer's surface serves: one kept layer, or the
// frame's scratch layers, which share one target-sized surface.
type layerUse uint8

const (
	keptLayer layerUse = iota
	scratchLayer
)

// readyLayer backs l with a surface, its own when it fits, else a
// pooled one or a new one, and clears region: a kept layer's
// is the size of region and stands where region does; a scratch layer's
// is the target's, where the frame's scratch layers stand apart in one
// surface and share its passes. A surface another device made is that
// device's to free.
func (f *frame) readyLayer(l *render.Layer, region render.Rect, use layerUse) {
	if f.err != nil {
		return
	}
	area := region.Intersect(f.bounds())
	at, size := image.Pt(area.X, area.Y), image.Pt(max(area.W, 1), max(area.H, 1))
	if use == scratchLayer {
		at, size = image.Point{}, image.Pt(f.target.s.w, f.target.s.h)
	}
	ls, _ := l.Backing().(*layerSurface)
	if ls != nil && ls.s.d != f.d {
		ls = nil
	}
	if ls != nil {
		f.drawMask(ls)
	}
	if ls == nil || !ls.fits(size.X, size.Y) {
		var have image.Point
		if ls != nil {
			have = image.Pt(ls.s.w, ls.s.h)
			f.d.dropLayer(ls)
		}
		var err error
		if use == scratchLayer {
			ls, err = f.d.takeScratchLayer(l, size, have, area)
		} else {
			ls, err = f.d.takeKeptLayer(l, size, have)
		}
		if err != nil {
			f.fail(err)
			return
		}
	}
	ls.w, ls.h, ls.area = f.target.s.w, f.target.s.h, area
	ls.s.origin = at
	if err := ls.s.ready(); err != nil {
		f.fail(err)
		return
	}
	if area.Empty() {
		return
	}
	f.replace(ls.s, nil, prim{quad: quadOf(area), info: [4]uint32{kindRect, 255, 0, flagRaw}})
}

func (f *frame) Snapshot(s render.State, l *render.Layer, region render.Rect) {
	r := region.Intersect(f.bounds()).Intersect(f.reach(l))
	if f.err != nil || r.Empty() {
		return
	}
	f.copyStep(f.on(s), f.layer(l), rectOf(r))
}

func (f *frame) Release(l *render.Layer) {
	ls, ok := l.Backing().(*layerSurface)
	if !ok {
		panic(fmt.Sprintf("gpu: Release of a layer backed by %T", l.Backing()))
	}
	ls.mask = heldMask{}
	f.d.releaseScratch(ls)
	l.SetBacking(nil)
}

func (f *frame) Composite(s render.State, l *render.Layer, src render.Rect, m render.Affine, alpha float64) {
	f.composite(s, l, src, render.Affine3(m), alpha)
}

func (f *frame) CompositeProjective(s render.State, l *render.Layer, src render.Rect, m render.M3, alpha float64) {
	f.composite(s, l, src, m, alpha)
}

// composite is Composite and CompositeProjective: each covered pixel
// inverse-maps into src, which is the layer's and may lie past the
// target's edge, and samples it bilinearly.
func (f *frame) composite(s render.State, l *render.Layer, src render.Rect, m render.M3, alpha float64) {
	ls := f.layer(l)
	src = src.Intersect(f.reach(l))
	mp, ok := render.MappedOf(m)
	a := s.Alpha * min(1, max(0, alpha))
	if src.Empty() || !ok || alphaScale(a) == 0 {
		return
	}
	s.Alpha = a
	p := shaded(kindComposite, s, 0)
	p.quad, p.inner = quadOf(s.Bounds.Intersect(f.bounds())), quadOf(src)
	p.m0, p.m1, p.m2, p.widths = mappedRows(&mp)
	f.samples(rectOf(src))
	f.drawOn(s, ls, pipeOver, p)
}

func (f *frame) DrawLayer(s render.State, l *render.Layer, src render.Rect, mode render.BlendMode) {
	if mode != render.BlendNormal {
		f.blendLayer(s, l, src, mode)
		return
	}
	p := shaded(kindTexture, s, flagNoBright)
	r := s.Bounds.Intersect(f.reach(l))
	p.quad = quadOf(r)
	if ls := f.backing(l); ls.mask.held && r.Intersect(ls.mask.region) == r {
		p.info[0] = kindTextureRRect
		p.box, p.radii = ls.mask.p.box, ls.mask.p.radii
		f.samples(rectOf(r))
		f.drawOn(s, ls.s, pipeOver, p)
		return
	}
	f.samples(rectOf(r))
	f.drawOn(s, f.layer(l), pipeOver, p)
}

// blendLayer draws l's src rect over the backdrop under mode in place,
// as render's DrawLayer blends: the backdrop region copied aside, then
// every pixel through the shader's blendPixel.
func (f *frame) blendLayer(s render.State, l *render.Layer, src render.Rect, mode render.BlendMode) {
	if s.Round.Active() {
		panic("gpu: DrawLayer by another blend mode than source-over under a rounded clip")
	}
	dst, ls := f.on(s), f.layer(l)
	r := s.Bounds.Intersect(src).Intersect(f.bounds()).Intersect(f.reach(l))
	a := alphaScale(s.Alpha)
	if r.Empty() || a == 0 || f.err != nil {
		return
	}
	var p prim
	p.cols[0], p.cols[2] = uint32(mode), a
	if mode == render.BlendSoftLight {
		if !f.roomFor(0, len(render.SoftLightTable)) {
			return
		}
		p.cols[1] = count(f.words)
		for _, v := range render.SoftLightTable {
			f.words = append(f.words, intconv.Uint32Bits(v))
		}
	}
	f.inPlace(dst, r, ls, kindBlend, p)
}

func (f *frame) CompositeCrossFade(s render.State, from, to *render.Layer, region render.Rect, t float64) {
	a, b := f.layer(from), f.layer(to)
	r := s.Bounds.Intersect(region).Intersect(f.bounds()).Intersect(f.reach(from)).Intersect(f.reach(to))
	if f.err != nil || r.Empty() || alphaScale(s.Alpha) == 0 {
		return
	}
	p := shaded(kindCrossFadeOver, s, 0)
	p.quad, p.cols[0] = quadOf(r), fadeWeight(t)
	f.samples(rectOf(r))
	f.drawOn2(s, a, b, pipeOver, p)
}

// fadeWeight is the 0..255 weight a cross-fade at t gives the layer it
// fades in, render's.
func fadeWeight(t float64) uint32 { return uint32(math.Round(min(1, max(0, t)) * 255)) }

func (f *frame) CrossFade(l, other *render.Layer, region render.Rect, t float64) {
	o := f.layer(other)
	var p prim
	p.cols[0] = fadeWeight(t)
	f.inPlace(f.layer(l), region.Intersect(f.bounds()).Intersect(f.reach(l)).Intersect(f.reach(other)), o, kindCrossFade, p)
}

func (f *frame) ApplyMaskLayer(l, mask *render.Layer, region render.Rect, mode render.MaskMode) {
	m := f.layer(mask)
	var p prim
	if mode == render.MaskLuminance {
		p.cols[0] = 1
	}
	f.inPlace(f.layer(l), region.Intersect(f.bounds()).Intersect(f.reach(l)).Intersect(f.reach(mask)), m, kindMaskLayer, p)
}

func (f *frame) ApplyPathMask(l *render.Layer, path *render.Path, region render.Rect) {
	s := f.layer(l)
	r := region.Intersect(f.bounds()).Intersect(f.reach(l))
	if f.err != nil || r.Empty() {
		return
	}
	var p prim
	if rr, radii, ok := path.RoundedRect(f.scale); ok {
		p.box, p.radii = render.DeviceBox(rr, radii, f.scale)
		ls := f.backing(l)
		ls.mask = heldMask{held: true, region: r, p: p}
		f.held = append(f.held, ls)
		return
	}
	if m, at, ok := render.PathCoverageMask(path, f.scale); ok {
		if pos, placed := f.maskSlot(m); placed {
			p.box, p.radii = quadOf(at), [4]float32{float32(pos.X), float32(pos.Y)}
			f.inPlace(s, r, f.d.masks.page, kindPathMask, p)
			return
		}
	}
	mask, box := f.pathScratch.PathMask(path, r, f.scale)
	var page *surface
	if mask != nil {
		at, ok := f.maskUpload(mask, box)
		if !ok {
			return
		}
		p.box, p.radii, page = quadOf(box), [4]float32{float32(at.X), float32(at.Y)}, f.d.page
	}
	f.inPlace(s, r, page, kindPathMask, p)
}

func (f *frame) ApplyFilters(l *render.Layer, region render.Rect, fl *render.Filters, shape render.FilterShape) {
	s := f.layer(l)
	region = region.Intersect(f.bounds()).Intersect(f.reach(l))
	f.filterSteps = fl.Steps(f.filterSteps[:0], shape, f.scale)
	if f.gpuSteps(f.filterSteps, region) {
		for i := range f.filterSteps {
			st := &f.filterSteps[i]
			//exhaustive:enforce
			switch st.Kind {
			case render.StepMatrix:
				f.matrixStep(s, region, st.Matrix)
			case render.StepBlur:
				f.blur(s, region, st.Blur)
			case render.StepShadow:
				f.dropShadow(s, region, st.Shadow)
			case render.StepRefract:
				f.refract(s, region, st.Refract)
			}
		}
		return
	}
	f.cpu(region, []*surface{s}, func(cvs []*render.Canvas) {
		render.ApplyFilters(render.LayerOf(cvs[0]), region, fl, shape)
	})
}

// gpuSteps reports whether the GPU runs steps on region: the
// shader's int32 fixed point holds every linear color step (a
// channel's three weighted products and the rounding half stay below
// 2^31), and the device makes a surface that holds every shadow's
// silhouette.
func (f *frame) gpuSteps(steps []render.FilterStep, region render.Rect) bool {
	for _, st := range steps {
		//exhaustive:enforce
		switch st.Kind {
		case render.StepBlur, render.StepRefract:
		case render.StepShadow:
			if w, h := st.Shadow.Size(region); w > f.d.maxDim || h > f.d.maxDim {
				return false
			}
		case render.StepMatrix:
			if !fixedPointHolds(&st.Matrix) {
				return false
			}
		}
	}
	return true
}

// fixedPointHolds reports whether the shader's int32 fixed point holds
// st: a channel's three weighted products and the rounding half stay
// below 2^31.
func fixedPointHolds(st *render.MatrixStep) bool {
	for row := range 3 {
		var sum int64
		for _, k := range st.K[row*3 : row*3+3] {
			sum += max(int64(k), -int64(k)) * 255
		}
		if sum+32768 >= 1<<31 {
			return false
		}
	}
	return true
}

// refract bends s's region in place on the GPU through p, as render's
// refractRegion does: the region copied aside, every bending pixel
// sampled bilinearly from the copy at its displacement.
func (f *frame) refract(s *surface, region render.Rect, p render.RefractPlan) {
	var pr prim
	pr.box, pr.radii = p.Box, p.Radii
	pr.inner = [4]float32{float32(region.X), float32(region.Y), float32(region.W), float32(region.H)}
	pr.m0 = [4]float32{p.InvBezel, p.Disp}
	f.inPlace(s, region, nil, kindRefract, pr)
}

// matrixStep applies one color matrix step to s's region in place on
// the GPU, as render's applyMatrixRegion computes it.
func (f *frame) matrixStep(s *surface, region render.Rect, st render.MatrixStep) {
	if st.Identity {
		return
	}
	var p prim
	m := st.M
	p.box, p.radii, p.inner, p.iradii, p.widths = [4]float32(m[0:4]), [4]float32(m[4:8]), [4]float32(m[8:12]), [4]float32(m[12:16]), [4]float32(m[16:20])
	if st.Linear {
		k := st.K
		p.m0 = [4]float32{float32(k[0]), float32(k[1]), float32(k[2]), 1}
		p.m1 = [4]float32{float32(k[3]), float32(k[4]), float32(k[5])}
		p.m2 = [4]float32{float32(k[6]), float32(k[7]), float32(k[8])}
	}
	p.m1[3] = render.Inv255
	f.inPlace(s, region, nil, kindMatrix, p)
}

// blur blurs s's region in place on the GPU by render's plan, step for
// step: at full resolution the region copies aside and the box passes
// ping-pong between the two filter surfaces before copying back; at
// 1/D the region area-averages into the first, the passes run there,
// and it samples back into s.
func (f *frame) blur(s *surface, region render.Rect, pl render.BlurPlan) {
	r := region.Intersect(f.bounds())
	if f.err != nil || r.Empty() {
		return
	}
	work := render.Rect{X: r.X, Y: r.Y, W: (r.W + pl.D - 1) / pl.D, H: (r.H + pl.D - 1) / pl.D}
	t1, t2 := f.working(&f.d.filterTemp, work.X+work.W, work.Y+work.H), f.working(&f.d.filterTemp2, work.X+work.W, work.Y+work.H)
	if f.err != nil {
		return
	}
	if pl.D == 1 {
		f.copyStep(s, t1, rectOf(r))
	} else {
		p := prim{quad: quadOf(work), box: quadOf(r), info: [4]uint32{kindDownsample, 255, 0, flagRaw}}
		p.radii[0] = float32(pl.D)
		f.replace(t1, s, p)
	}
	f.boxPasses(t1, t2, work, pl.Boxes)
	if pl.D == 1 {
		f.copyStep(t1, s, rectOf(r))
		return
	}
	p := prim{quad: quadOf(r), box: quadOf(work), info: [4]uint32{kindUpsample, 255, 0, flagRaw}}
	p.radii[0] = float32(pl.D)
	f.replace(s, t1, p)
}

// working is the working surface kept at s, holding w x h: grown when it
// did not, the one before staying until the segment that may still name it
// is done.
func (f *frame) working(s **surface, w, h int) *surface {
	if f.err == nil {
		*s, f.err = f.d.fitSurface(*s, w, h)
	}
	return *s
}

// dropShadow draws pl's shadow under s's region on the GPU, as
// render's dropShadowRegion does: the region's alpha silhouette goes
// into the second filter surface at the origin, the box passes
// ping-pong it with the first (an even count, so it ends where it
// started), and the region composites over it in place.
func (f *frame) dropShadow(s *surface, r render.Rect, pl render.ShadowPlan) {
	w, h := pl.Size(r)
	if f.err != nil || r.Empty() || w <= 0 || h <= 0 {
		return
	}
	work := render.Rect{W: w, H: h}
	p := prim{quad: quadOf(work), box: quadOf(r), info: [4]uint32{kindSilhouette, 255, 0, flagRaw}}
	p.radii[0] = float32(pl.Margin)
	t1, t2 := f.working(&f.d.filterTemp2, w, h), f.working(&f.d.filterTemp, max(w, r.X+r.W), max(h, r.Y+r.H))
	if f.err != nil {
		return
	}
	f.replace(t1, s, p)
	f.boxPasses(t1, t2, work, pl.Boxes)
	p = prim{box: quadOf(r), radii: [4]float32{float32(pl.Margin - pl.DX), float32(pl.Margin - pl.DY), float32(w), float32(h)}}
	p.cols[0] = uint32(pl.Tint)
	f.inPlace(s, r, t1, kindShadow, p)
}

// boxPasses runs render's box passes of radii over t1's work rect,
// ping-ponging through t2; each pass pair leaves the result in t1.
func (f *frame) boxPasses(t1, t2 *surface, work render.Rect, radii [3]int) {
	for _, rad := range radii {
		if rad < 1 {
			continue
		}
		half, recip := render.BoxDivisor(2*rad + 1)
		for _, kind := range [2]uint32{kindBoxH, kindBoxV} {
			p := prim{quad: quadOf(work), box: quadOf(work), cols: [4]uint32{half, recip}, info: [4]uint32{kind, 255, 0, flagRaw}}
			p.radii[0] = float32(rad)
			f.replace(t2, t1, p)
			t1, t2 = t2, t1
		}
	}
}

// inPlace reworks s's region r in place: it copies the region aside
// and draws a prim of kind over it that reads the copy (and tex2, the
// other layer, mask or coverage it combines with), writing as is.
func (f *frame) inPlace(s *surface, r render.Rect, tex2 *surface, kind uint32, p prim) {
	r = r.Intersect(f.bounds())
	if f.err != nil || r.Empty() {
		return
	}
	aside := f.working(&f.d.filterTemp, r.X+r.W, r.Y+r.H)
	if f.err != nil {
		return
	}
	f.copyStep(s, aside, rectOf(r))
	p.quad, p.info = quadOf(r), [4]uint32{kind, 255, 0, flagRaw}
	f.samples(rectOf(r))
	f.replace2(s, aside, tex2, p)
}
