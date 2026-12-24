// The per-frame paint pipeline for a popup surface, driven by the
// application loop: a surface never dispatches itself (see
// docs/threading.md: one event-loop goroutine owns the connection).
package popup

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/blursync"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/framepace"
	"github.com/stubbedev/lys/ui/internal/presentpace"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// Renderer draws a popup's frames on the GPU, as its window's are: the
// buffers it renders into, the frame a paint becomes there, and the
// copy that brings a reused buffer forward. A frame that fails reports
// false, after which Failed holds and the popup draws on the CPU; an
// error ends the popup.
type Renderer interface {
	NewBuffer(sess *wlsession.Session, ext buffer.Extent, scale int) (*buffer.Buffer, error)
	Frame(b *buffer.Buffer, num int, carry []gpu.Carry, paint func(cv *render.Canvas)) (buffer.FrameOutcome, error)
	// FrameStats is what drawing the last frame took.
	FrameStats() gpu.FrameStats
	Failed() bool
}

// Painter owns one popup surface's buffer pool and frame pacing.
// Pass drives at most one frame per call; the owning loop calls it
// once per pass and parks however it likes between passes.
type Painter struct {
	p      *Popup
	clock  *anim.Clock
	unhost func()

	sess    *wlsession.Session
	gpu     Renderer // nil draws on the CPU
	pool    *buffer.Pool
	surf    *wl.Surface
	sync    buffer.SurfaceSync
	frac120 uint32
	bg      render.Color
	noPlate bool          // Config.NoPlate: the content paints its own look
	gutter  int           // the shadow margin the content is inset by
	visual  widget.Widget // the morph wrapper around the content, plate included
	// w, h is the size the pool's buffers have, so a resize retires
	// them.
	w, h int
	// sc shows a corner of the buffers; nil without a viewport.
	sc cropper
	// streaming is the owner's word that the popup's size moves from
	// frame to frame (SetStreaming); cropping is set while the pool may
	// hold buffers it allocated rounded up (buffer.Bucketed), which its
	// end replaces with exact ones.
	streaming, cropping bool
	warmErr             error
	// damage is what the visual owes the next frame.
	damage repaint.Region

	frameDone    wlsession.FrameDone
	framePending bool
	// pacing places the popup's frames before its output's vblanks, as
	// its window's are.
	pacing presentpace.Surface
	mapped bool
	dirty  atomic.Bool
	// blur is the compositor blur behind the content; fade is the
	// surface opacity last sent and fading set whether one went out.
	blur   blursync.Sync
	fade   float64
	fading bool
	// stateOwed is set while surface state waits for a commit: an opacity
	// sent, or what an owner sent (OweState).
	stateOwed bool
	// watcher hears the popup's frame passes (Watch), nil without one.
	watcher repaint.Observer
	// contentFade is the fade the content hands the compositor
	// (SetContentFade), 1 until it does.
	contentFade float64
}

// blurSurface is the popup surface's wire half for blursync.
type blurSurface struct {
	sess *wlsession.Session
	surf *wl.Surface
}

// BlurAvailable implements blursync.Surface.
func (b blurSurface) BlurAvailable() bool { return b.sess.BlurAvailable() }

// SetBlurRegion implements blursync.Surface.
func (b blurSurface) SetBlurRegion(rects []render.Rect) error {
	return b.sess.SetBlurRegion(b.surf, rects)
}

// NewPainter wraps root in the tween view (seeded from the
// coordinator, so the first frame is the hidden or offset one, never a
// flash of the finished surface) and returns the frame driver. A
// non-nil gpu draws the frames on the GPU, and its first buffer is
// allocated here, while the popup waits for its configure; a failure
// to is the first Pass's error.
func (p *Popup) NewPainter(sess *wlsession.Session, gpu Renderer, frac120 uint32, root widget.Widget, bg render.Color) *Painter {
	if frac120 == 0 {
		frac120 = render.FractionalDenom
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	pc := &Painter{
		p:       p,
		clock:   p.clock,
		pacing:  presentpace.NewSurface(p.clock.Now),
		sess:    sess,
		gpu:     gpu,
		surf:    p.WLSurface,
		frac120: frac120,
		bg:      bg,
		noPlate: p.cfg.NoPlate,
		gutter:  p.gutter,

		contentFade: 1,
	}
	if p.sc != nil {
		pc.sc = p.sc
	}
	pc.pool = buffer.New(pc.create, buffer.SurfaceBuffers)
	pc.pacing.Follow(sess, pc.surf)
	reveal, visual := p.fx.Visual()
	p.anim = newAnimView(root, reveal, visual, p.gravity, p.gutter, pc.paintPlate)
	p.anim.morph.SetPlateOpaque(!pc.noPlate && bg.A() == 0xff)
	pc.visual = p.anim.morph
	pc.unhost = widget.Host(pc.visual, pc.clock)
	pc.w, pc.h = p.Size()
	pc.dirty.Store(true)
	if gpu != nil {
		pc.warmErr = pc.pool.Warm()
	}
	p.painter = pc
	return pc
}

// create allocates a buffer at the popup's current size, in storage
// rounded up to buckets while its size streams (bucketing): a GPU
// target while the popup draws on the GPU, shared memory otherwise.
func (pc *Painter) create() (*buffer.Buffer, error) {
	s := scale.IntegerScale(pc.frac120)
	ext := buffer.Exact(pc.content())
	if pc.bucketing() {
		ext = buffer.Bucketed(pc.content())
	}
	if pc.gpu == nil {
		return pc.sess.Arena().AcquireExtent(ext, s)
	}
	return pc.gpu.NewBuffer(pc.sess, ext, s)
}

// content is the popup's size in device pixels: what its buffers show.
func (pc *Painter) content() buffer.Size {
	w, h := pc.p.Size()
	return buffer.Size{W: scale.DeviceSize(w, pc.frac120), H: scale.DeviceSize(h, pc.frac120)}
}

// SetStreaming tells the painter the popup's size moves from frame to
// frame, as a size transition in its content moves it: with a surface
// that shows a corner of its buffers, the buffers it allocates then are
// rounded up to buckets, and a size their storage holds reuses them in
// place (buffer.Pool.Reshape).
func (pc *Painter) SetStreaming(on bool) { pc.streaming = on }

// cropper is the surface's wp_viewport source half (scale.Controller).
type cropper interface {
	Crops() bool
	Crop(w, h int) error
}

func (pc *Painter) bucketing() bool {
	return pc.streaming && pc.sc != nil && pc.sc.Crops()
}

// followSize readies the pool for the popup's size: buffers whose
// storage holds it take it in place while its size streams, else the
// old ones retire as they come back. A new size owes the whole surface.
func (pc *Painter) followSize() {
	w, h := pc.p.Size()
	bucketing := pc.bucketing()
	if w == pc.w && h == pc.h && bucketing == pc.cropping {
		return
	}
	if bucketing != pc.cropping || !bucketing || !pc.pool.Reshape(pc.content()) {
		pc.pool.Resize(pc.create, buffer.DropContent)
	}
	pc.w, pc.h, pc.cropping = w, h, bucketing
	pc.damage.Full(render.Rect{W: w, H: h})
}

// crop shows the content's corner of a bucketed buffer, the whole of
// an exact one. p.mu is held.
func (pc *Painter) crop(b *buffer.Buffer) error {
	if pc.sc == nil || !pc.sc.Crops() {
		return nil
	}
	w, h := 0, 0
	if b.Cropped() {
		w, h = b.Width, b.Height
	}
	if err := pc.sc.Crop(w, h); err != nil {
		return fmt.Errorf("popup: show the %dx%d corner of the buffer: %w", b.Width, b.Height, err)
	}
	return nil
}

// dropGPU turns the popup to the CPU after a GPU frame failed: the pool
// retires its targets for shared-memory buffers.
func (pc *Painter) dropGPU() {
	pc.gpu = nil
	pc.pool.Resize(pc.create, buffer.DropContent)
	pc.damage.Full(render.Rect{W: pc.w, H: pc.h})
}

// Collect drains the visual's invalidations into what the next frame
// owes and reports whether it owed any: the owner refits the popup to
// its content then and marks the frame.
func (pc *Painter) Collect() bool {
	w, h := pc.p.Size()
	return pc.collect(render.Rect{W: w, H: h})
}

// collect is Collect within bounds, logging under LYS_DEBUG=damage
// what owed its whole bounds.
func (pc *Painter) collect(bounds render.Rect) bool {
	if !pc.damage.Collect(pc.visual, bounds) {
		return false
	}
	if report := widget.DamageReport(); report != "" {
		debug.Log("damage", "%dx%d popup owes bounds: %s", bounds.W, bounds.H, report)
	}
	return true
}

// Owes reports whether the painter has a frame to paint: a tween
// callback or content change marked it. Owners skip the Pass call
// while it reads false, the popover-style gate.
func (pc *Painter) Owes() bool { return pc.dirty.Load() }

// TakeFrame reports the frame callback that came back since the last call, by
// the compositor's timestamp, and whether one is still awaited.
func (pc *Painter) TakeFrame() (ms uint32, arrived, pending bool) {
	if pc.frameDone.Ready {
		pc.frameDone.Ready = false
		pc.framePending = false
		return pc.frameDone.MS, true, false
	}
	return 0, false, pc.framePending
}

// Pass paints at most one frame: when a repaint is owed, the
// compositor has taken the previous one and the pacer's start before
// the next vblank came (Deadline is when it comes), measure, arrange,
// paint what
// the visual owes under the current reveal (plus what the reused
// buffer is stale in), commit, and arm the next frame callback. The
// whole wire sequence holds p.mu, serialized against the dismissal
// state machine's SealInput and Destroy. While the popup waits on its
// first configure the frame stays owed and nothing goes out. It returns
// false when the popup is destroyed and the painter is spent.
func (pc *Painter) Pass(now time.Time) (bool, error) {
	if pc.p.Destroyed() {
		return false, nil
	}
	if err := pc.warmErr; err != nil {
		return false, err
	}
	if !pc.p.configured {
		return true, nil
	}
	if pc.p.dirty.CompareAndSwap(true, false) {
		pc.dirty.Store(true)
	}
	pc.TakeFrame()
	if !pc.dirty.Load() || pc.framePending {
		return true, nil
	}
	if _, wait := pc.pacing.Pacer.Wake(now); wait {
		return true, nil
	}
	pc.dirty.Store(false)
	pc.p.flushMotion()
	if pc.gpu != nil && pc.gpu.Failed() {
		pc.dropGPU()
	}
	pc.followSize()
	pc.p.enterIfDue()
	committed, live, err := pc.frame()
	if !committed || err != nil {
		return live, err
	}
	if !pc.mapped {
		pc.mapped = true
		_, h := pc.p.Size()
		pc.p.checkSide(intconv.Clamp[int32](h))
	}
	return true, nil
}

// frame is Pass's wire sequence under p.mu: lay out, paint what is
// owed, and commit. It reports whether a frame went out, and live as
// Pass does.
func (pc *Painter) frame() (committed, live bool, err error) {
	plan := pc.pacing.Pacer.Begin(pc.clock.Now())
	p := pc.p
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.Destroyed() {
		return false, false, nil
	}
	w, h := p.Size()
	_ = p.sc.Apply(pc.frac120, w, h)
	pc.arrange(w, h)
	pc.syncSurface()
	bounds := render.Rect{W: w, H: h}
	pc.collect(bounds)
	if !pc.mapped {
		pc.damage.Full(bounds)
	}
	if pc.damage.Empty() {
		if pc.watcher != nil {
			pc.watcher.Passed(repaint.Pass{})
		}
		if !pc.stateOwed {
			return false, true, nil
		}
		return pc.commitState()
	}

	b, err := pc.pool.Acquire()
	if errors.Is(err, buffer.ErrBusy) {
		// The release event (dispatched by the owning loop) wakes it;
		// the owed region waits in damage.
		debug.Log("frame", "popup frame deferred: pool busy (a buffer held, or its import pending)")
		pc.dirty.Store(true)
		return false, true, nil
	}
	if err != nil {
		return false, false, err
	}
	start := time.Now()
	front := pc.pool.MoveSource(b)
	pc.damage.PlanBlits(b, front, int(pc.frac120))
	pc.damage.DropCovered(b, int(pc.frac120))
	carryFrom := pc.pool.CopyForward(b)
	carry := pc.damage.Blit(b, front, carryFrom)
	rects, changed, regions := pc.damage.Plan(b, int(pc.frac120), buffer.Carried(b, carryFrom))
	if pc.watcher != nil {
		pc.watcher.Painting()
	}
	outcome, err := pc.paint(b, carry, regions)
	if err != nil {
		return false, false, err
	}
	if outcome != buffer.FrameDrawn {
		pc.dirty.Store(true)
		return false, true, nil
	}

	if err := pc.surf.Attach(b.WL, 0, 0); err != nil {
		return false, false, err
	}
	if err := pc.crop(b); err != nil {
		return false, false, err
	}
	if err := pc.sync.Points(pc.sess.SyncobjManager(), pc.surf, b); err != nil {
		return false, false, err
	}
	for _, r := range rects {
		if err := pc.surf.DamageBuffer(intconv.Clamp[int32](r.X), intconv.Clamp[int32](r.Y), intconv.Clamp[int32](r.W), intconv.Clamp[int32](r.H)); err != nil {
			return false, false, err
		}
	}
	// The frame request is double-buffered state: it must precede the
	// commit it rides on. Requested after, it would wait for a commit
	// that never comes - this pass only commits again once the callback
	// it is waiting for has fired.
	cb, err := pc.surf.Frame()
	if err != nil {
		return false, false, err
	}
	wlclient.CallbackAddListener(cb, &pc.frameDone)
	feedback := pc.pacing.Commit(nil)
	switch err := feedback.Request(pc.sess, pc.surf); {
	case errors.Is(err, presentpace.ErrNoPresentation):
		pc.pacing.Release(feedback)
		feedback = nil
	case err != nil:
		pc.pacing.Release(feedback)
		return false, false, err
	}
	if err := pc.surf.Commit(); err != nil {
		return false, false, err
	}
	pc.pacing.Pacer.Committed(&plan, pc.clock.Now())
	if feedback != nil {
		feedback.Plan(plan)
	}
	pc.stateOwed = false
	if err := pc.presented(b, changed); err != nil {
		return false, false, err
	}
	if pc.watcher != nil {
		pc.watcher.Passed(repaint.DrawnPass(b, pc.gpu, rects, repaint.Area(regions)))
	}
	if debug.Enabled {
		painted := 0
		for _, r := range regions {
			painted += r.W * r.H
		}
		debug.Log("frame", "popup %d committed %dx%d: %d region(s), %d px in %v", pc.surf.Id(), b.Width, b.Height, len(regions), painted, time.Since(start))
	}
	return true, true, nil
}

// arrange lays the visual out over a w by h surface and limits the
// surface's input to the content as it shows. p.mu is held.
func (pc *Painter) arrange(w, h int) {
	widget.ArrangeOwn(pc.visual, render.Rect{W: w, H: h})
	pc.p.sealInput(pc.p.anim.morph.ShownContent(), w, h)
}

func (pc *Painter) presented(b *buffer.Buffer, changed *buffer.Region) error {
	pc.pool.Presented(b, changed)
	pc.framePending = true
	if pc.clock.Active() {
		return pc.pool.Prepare()
	}
	return nil
}

// syncSurface publishes the blur and the surface opacity for this
// frame, on the commit that shows them, so the first paint and every
// motion frame carry their own. The opacity is the content's own fade
// (SetContentFade) and, while the blur is on, the motion's too: the
// compositor then fades the blur along with the surface, where it can.
// Elsewhere the paint fades and the blur shows from the frame the shape
// does.
func (pc *Painter) syncSurface() {
	morph := pc.p.anim.morph
	blurred := pc.p.cfg.BackgroundBlur
	if blurred {
		pc.blur.Update(blurSurface{pc.sess, pc.surf}, true, pc.p.cfg.BlurRoot, morph.BackdropRegion)
	}
	motionFades := blurred && pc.sess.BlurAvailable()
	if fade, send := surfaceFade(pc.contentFade, morph.Fade(), motionFades, pc.fade, pc.fading); send {
		if err := pc.sess.SetSurfaceAlpha(pc.surf, fade); err != nil {
			debug.Log("frame", "popup fade: %v", err)
			morph.SetCompositorFade(false)
			return
		}
		pc.fade, pc.fading, pc.stateOwed = fade, true, true
	}
	morph.SetCompositorFade(motionFades)
}

// surfaceFade is the surface opacity a frame shows and whether it goes
// on the wire: the content's own fade, times the motion's where the
// motion fades through the compositor, sent when it differs from the
// last one sent (sent, last) - and a surface the compositor never faded
// that shows whole needs nothing sent, unless its motion fades through
// the compositor and so starts the fade.
func surfaceFade(content, motion float64, motionFades bool, last float64, sent bool) (fade float64, send bool) {
	fade = content
	if motionFades {
		fade *= motion
	}
	switch {
	case sent:
		return fade, fade != last
	case motionFades:
		return fade, true
	}
	return fade, fade != 1
}

// SetContentFade hands the compositor the content's own fade, alpha 0
// to 1 - a Revealer at the content's root - to apply to the whole
// surface with the next frame, so a blur behind the popup fades along
// with it. It reports false where the compositor cannot fade surfaces:
// the content then paints its fade itself.
func (pc *Painter) SetContentFade(alpha float64) bool {
	if !pc.sess.SurfaceAlphaAvailable() {
		return false
	}
	if pc.contentFade != alpha {
		pc.contentFade = alpha
		pc.dirty.Store(true)
	}
	return true
}

// Watch has o hear the popup's frame passes, nil no one.
func (pc *Painter) Watch(o repaint.Observer) { pc.watcher = o }

// OweState has the next pass commit surface state sent from outside the
// painter, such as where a subsurface stands, though nothing repaints.
func (pc *Painter) OweState() {
	pc.stateOwed = true
	pc.dirty.Store(true)
}

// commitState commits the surface state frame owes with no new
// buffer: an opacity that changed while nothing repainted.
func (pc *Painter) commitState() (committed, live bool, err error) {
	if !pc.mapped {
		return false, true, nil
	}
	cb, err := pc.surf.Frame()
	if err != nil {
		return false, false, err
	}
	wlclient.CallbackAddListener(cb, &pc.frameDone)
	if err := pc.surf.Commit(); err != nil {
		return false, false, err
	}
	pc.stateOwed = false
	pc.framePending = true
	return true, true, nil
}

// paint draws the visual into b within the device region: through the
// GPU renderer into a target, after the copies carry makes into it,
// onto shared memory otherwise. A GPU frame that did not go out never
// reaches the compositor and b goes back: a refused one stays owed for
// the renderer's retry, and after a failed one the popup turns to the
// CPU, for the next pass to repaint.
func (pc *Painter) paint(b *buffer.Buffer, carry []gpu.Carry, regions []render.Rect) (buffer.FrameOutcome, error) {
	// The region raw-clears to transparent: with a shadow gutter the
	// falloff must blend over whatever the popup floats above, and a
	// recycled buffer must not leak its last frame through. The morph
	// paints shadow, plate and content together, so the motion carries
	// the elevation with the popup.
	draw := func(cv *render.Canvas) {
		for _, region := range regions {
			prev := cv.PushClipDevice(region)
			cv.ClearDevice(region, render.Color(0))
			widget.PaintRoot(cv, pc.visual)
			cv.PopClip(prev)
		}
	}
	if b.Target == nil {
		draw(render.NewScaled(b.Data, b.Stride, b.Width, b.Height, render.FractionalScale(int(pc.frac120))))
		return buffer.FrameDrawn, nil
	}
	outcome, err := pc.gpu.Frame(b, int(pc.frac120), carry, draw)
	if err != nil {
		return outcome, err
	}
	switch outcome {
	case buffer.FrameRefused:
		debug.Log("frame", "popup frame deferred: the GPU is busy or an image is on its way there")
		b.Release()
		pc.damage.Refuse()
	case buffer.FrameLost:
		b.Release()
		pc.dropGPU()
	case buffer.FrameDrawn:
	}
	return outcome, nil
}

// Shown reports whether the popup has committed its first frame.
func (pc *Painter) Shown() bool { return pc.mapped }

// Deadline is when a frame the pacer holds starts, false while none is
// held.
func (pc *Painter) Deadline() (time.Time, bool) {
	if !pc.dirty.Load() || pc.framePending {
		return time.Time{}, false
	}
	return pc.pacing.Pacer.Armed()
}

// PaceStats reports how the popup's frames met the vblanks they aimed at.
func (pc *Painter) PaceStats() framepace.Stats { return pc.pacing.Pacer.Stats() }

// Close releases the painter's pool storage back to the session arena.
func (pc *Painter) Close() {
	pc.pacing.Close()
	pc.unhost()
	if err := pc.sync.Close(); err != nil {
		debug.Log("frame", "popup: destroy the explicit sync object: %v", err)
	}
	pc.pool.Close()
}

// paintPlate fills the content rect with the popup background and,
// when the theme reserves a shadow gutter, paints the elevation around
// it first - unless the content paints its own (Config.NoPlate) — the shared elevation look every popup carries, content
// kind aside. The plate rounds at the theme radius, matching the
// shadow silhouette and the menu plates painted on top of it.
func (pc *Painter) paintPlate(cv *render.Canvas, content render.Rect) {
	if pc.noPlate {
		return
	}
	t := widget.Current()
	if pc.gutter > 0 {
		t.DrawShadow(cv, content, t.Radius)
		cv.RoundedRect(content, t.Radius, pc.bg)
		return
	}
	cv.FillRect(content, pc.bg)
}
