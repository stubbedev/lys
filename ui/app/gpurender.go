package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/imgcache"
	"github.com/stubbedev/lys/ui/internal/popup"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

// rendererEnv picks how windows draw: "cpu" on the CPU into shared
// memory, "gpu" on the GPU into dmabufs (failing where it cannot),
// unset or "auto" on the GPU where the device and the compositor allow
// it, else on the CPU.
const rendererEnv = "LYS_UI_RENDERER"

// gpuRenderer draws an application's windows with Vulkan into dmabufs
// the compositor imports: one device for every window, so layers and
// glyph uploads are shared.
type gpuRenderer struct {
	dev       *gpu.Device
	name      string
	modifiers []fourcc.Modifier
	// rec is the recording canvas a frame paints into before the GPU
	// renders it; windows paint one at a time, on the loop.
	rec *render.Canvas
	// required is LYS_UI_RENDERER=gpu: a failed frame is fatal rather
	// than a switch to the CPU.
	required bool
	// failed is the first frame error; once set, every window draws on
	// the CPU from its next frame.
	failed error
	// refused is an import the compositor refused under
	// LYS_UI_RENDERER=gpu, where it fails the next buffer instead of
	// sending the windows to the CPU.
	refused error
	plan    rendererPlan
	// render draws a frame on the device, a seam for tests: explicit for a
	// consumer told when it is done through its sync_file, which never waits.
	render func(l *render.List, t *gpu.Target, carry []gpu.Carry, explicit bool) (gpuFrame, error)
	// stats is the device's LastFrameStats, a seam for tests.
	stats func() gpu.FrameStats
	// whole is the device's CopyStills, a seam for tests.
	whole func()
	// timelines are the device's timeline syncobjs where the compositor takes
	// explicit synchronization, nil where it does not.
	timelines syncTimelines
	// wake arms the loop to wake after a delay: the retry of a frame the
	// device refused, which no commit will call back for.
	wake func(time.Duration)
	// invoke runs a worker's answer on the loop.
	invoke func(func())
	lost   func(*gpuRenderer, error)
	// prepare is the device's PrepareTarget, a seam for tests.
	prepare func(w, h int, mods []fourcc.Modifier) (*gpu.Target, error)
	video   func(t *gpu.Target, whole []image.Rectangle, f *gpu.VideoFrame) (bool, error)
	videos  []*textureSurface

	unforget func()

	// workers are the target allocations running; closed marks the device
	// closed, after which a target landing is dropped.
	workers sync.WaitGroup
	closed  bool
	dmabufs *buffer.Dmabufs
	// drawn marks a frame since the buffer trim last looked, and
	// trimmed a device trimmed since its last frame (trimIdle).
	drawn, trimmed bool
}

type gpuFrame struct {
	incomplete bool
	syncFile   int
}

func (r *gpuRenderer) deviceFrame(l *render.List, t *gpu.Target, carry []gpu.Carry, explicit bool) (gpuFrame, error) {
	if explicit {
		fd, err := r.dev.RenderExplicit(l, t, carry...)
		return gpuFrame{incomplete: r.dev.FrameIncomplete(), syncFile: fd}, err
	}
	err := r.dev.Render(l, t, carry...)
	return gpuFrame{incomplete: r.dev.FrameIncomplete(), syncFile: -1}, err
}

func (r *gpuRenderer) deviceTarget(w, h int, mods []fourcc.Modifier) (*gpu.Target, error) {
	return r.dev.PrepareTarget(w, h, fourcc.ARGB8888, mods)
}

func (r *gpuRenderer) deviceVideo(t *gpu.Target, whole []image.Rectangle, f *gpu.VideoFrame) (bool, error) {
	return drawVideoFrame(r.dev, t, whole, f)
}

// prepareDraw queues on the device's worker every pipeline a frame it draws
// can need, for the ARGB8888 targets it draws into, so no draw compiles one
// where the loop records it. It runs before the renderer reaches a window,
// and again with every device reopened after one was lost.
func (r *gpuRenderer) prepareDraw() error {
	if err := r.dev.Prepare(fourcc.ARGB8888); err != nil {
		return fmt.Errorf("app: prepare the pipelines %s draws with: %w", r.name, err)
	}
	return nil
}

func (r *gpuRenderer) leaving() bool {
	return !r.required && errors.Is(r.failed, gpu.ErrDeviceLost)
}

// trimIdle trims the device once it has drawn nothing for a whole trim
// interval: its working surfaces, atlas pages, scratch canvases and
// oversized staging go back, which a device still drawing would only
// allocate again. It reports whether the device drew since the last look,
// so the trim timer keeps running until it has gone idle.
func (r *gpuRenderer) trimIdle() bool {
	if r.drawn {
		r.drawn = false
		return true
	}
	if !r.trimmed {
		r.trimmed = true
		if err := r.dev.Trim(); err != nil {
			r.fault(fmt.Errorf("app: trim the GPU device: %w", err))
		}
	}
	return false
}

func (r *gpuRenderer) fault(err error) {
	if errors.Is(err, gpu.ErrDeviceLost) && !r.required {
		r.lose(err)
		return
	}
	r.fail(err)
}

func (r *gpuRenderer) lose(err error) {
	if r.failed != nil {
		return
	}
	r.failed = err
	r.invoke(func() { r.lost(r, err) })
}

// fail records a frame error and reports the switch to the CPU, once.
func (r *gpuRenderer) fail(err error) {
	if r.failed != nil {
		return
	}
	r.failed = err
	logutil.L().Error("app: a GPU frame failed; every window draws on the CPU from now on", "device", r.name, "err", err)
}

// refuse takes a dmabuf import the compositor refused: every window
// goes to the CPU, or, under LYS_UI_RENDERER=gpu, the next buffer
// fails with it. Buffers of a device the compositor named are an error;
// a compositor that named none refusing the device guessed at is the
// expected end of that guess, a warning.
func (r *gpuRenderer) refuse(err error) {
	if r.required {
		r.refused = err
		return
	}
	if r.failed != nil {
		return
	}
	r.failed = err
	level := slog.LevelWarn
	if r.plan.hasNode {
		level = slog.LevelError
	}
	logutil.L().Log(context.Background(), level, "app: the compositor refused the GPU's buffers; every window draws on the CPU from now on",
		"device", r.name, "named_by_compositor", r.plan.hasNode, "err", err)
}

// renderer is the application's GPU renderer; nil draws on the CPU, its
// error the failure under LYS_UI_RENDERER=gpu. NewApplication starts it
// (startRendering); an Application built without it starts it here.
func (a *Application) renderer() (*gpuRenderer, error) {
	if !a.gpuTried {
		a.startRendering()
	}
	return a.gpu, a.gpuErr
}

// startRendering starts the GPU renderer once, as soon as the session
// names the compositor's dmabuf device: under LYS_UI_RENDERER=gpu the
// device opens here, and a GPU that cannot draw for this compositor is an
// error. Otherwise it opens on a worker, the windows drawing on the CPU
// until it is there (adoptRenderer).
func (a *Application) startRendering() {
	a.gpuTried = true
	mode := a.env(rendererEnv)
	switch mode {
	case "cpu":
		return
	case "", "auto":
		plan, err := a.rendererPlan()
		if err != nil {
			logutil.L().Info("app: no GPU renderer; every window draws on the CPU", "err", err)
			return
		}
		a.startRenderer(plan, openRenderer)
		return
	case "gpu":
	default:
		a.gpuErr = fmt.Errorf("app: %s=%q: want cpu, gpu or auto", rendererEnv, mode)
		return
	}
	plan, err := a.rendererPlan()
	var r *gpuRenderer
	if err == nil {
		r, err = openRenderer(plan)
	}
	if err != nil {
		a.gpuErr = fmt.Errorf("app: %s=gpu: %w", rendererEnv, err)
		return
	}
	r.required = true
	a.installRenderer(r)
}

// rendererSettleWait bounds how long WhenRendererSettled waits for the
// renderer opening on its worker.
const rendererSettleWait = 500 * time.Millisecond

// WhenRendererSettled runs fn on the loop once the GPU renderer opening on
// its worker has reached the windows or failed, and at the latest after
// rendererSettleWait; at once when none is opening. A surface whose
// entrance animates over a picture already on screen starts it here, so
// the windows move to the GPU before the animation and not halfway
// through it. Call it on the loop.
func (a *Application) WhenRendererSettled(fn func()) {
	if !a.gpuPending {
		fn()
		return
	}
	var stop func()
	settled := sync.OnceFunc(func() {
		stop()
		fn()
	})
	stop = a.Every(rendererSettleWait, settled)
	a.gpuWaiting = append(a.gpuWaiting, gpuWaiter{wake: settled})
}

type rendererPlan struct {
	node    uint64
	hasNode bool
	imports []fourcc.Modifier
	syncobj *wlr.WpDrmSyncobjManagerV1
	// now is the application's clock, which the renderer's let-go
	// buffers wait out their recycling on; env the environment the
	// device is opened under.
	now func() time.Time
	env xdg.Env
}

func (a *Application) rendererPlan() (rendererPlan, error) {
	if a.sess == nil || a.sess.Dmabuf() == nil {
		return rendererPlan{}, errors.New("the compositor has no linux-dmabuf")
	}
	node, hasNode := a.sess.DmabufDevice()
	return rendererPlan{node: node, hasNode: hasNode, imports: a.sess.DmabufModifiers(fourcc.ARGB8888), syncobj: a.sess.SyncobjManager(), now: a.anim.Now, env: a.env}, nil
}

func (a *Application) startRenderer(plan rendererPlan, open func(rendererPlan) (*gpuRenderer, error)) {
	a.gpuOpen, a.gpuPending = open, true
	sess := a.sess
	a.gpuOpening.Go(func() {
		r, err := open(plan)
		if err != nil {
			a.Invoke(func() {
				logutil.L().Info("app: no GPU renderer; every window draws on the CPU", "err", err)
				a.gpuPending = false
				a.wakeGPUWaiting()
			})
			return
		}
		a.gpuLanding.Store(r)
		a.Invoke(func() { a.adoptRenderer(sess) })
	})
}

func (a *Application) adoptRenderer(sess *wlsession.Session) {
	r := a.gpuLanding.Swap(nil)
	if r == nil {
		return
	}
	if sess != a.sess {
		r.dev.Close()
		a.gpuPending = false
		if plan, err := a.rendererPlan(); err == nil {
			a.startRenderer(plan, a.gpuOpen)
		}
		if !a.gpuPending {
			a.wakeGPUWaiting()
		}
		return
	}
	a.gpuPending = false
	a.installRenderer(r)
	for _, w := range a.windows {
		w.useRenderer(r)
	}
	a.wakeGPUWaiting()
}

func (a *Application) installRenderer(r *gpuRenderer) {
	r.wake, r.invoke, r.lost = func(d time.Duration) { a.wake(d) }, a.Invoke, a.loseRenderer
	if t, ok := r.timelines.(*drmTimelines); ok {
		t.setInvoke(a.Invoke)
	}
	debug.Log("gpu", "drawing on %s in %d modifier(s)", r.dev.Name(), len(r.modifiers))
	a.gpu = r
	// Evicted image rasters drop their textures with their pixels.
	r.unforget = imgcache.Default().SetForget(r.dev.Forget)
}

// openRenderer opens the GPU device and agrees on the dmabuf layouts it
// renders and the compositor imports. The device is the compositor's
// main device, the one whose memory it imports; a compositor that names
// none (linux-dmabuf before v4) gets the first device that exports. It
// returns once the worker has built the pipelines a frame draws with, so
// the renderer reaches a window with every one of them there.
func openRenderer(plan rendererPlan) (*gpuRenderer, error) {
	dev, err := openDevice(plan.env, plan.node, plan.hasNode)
	if err != nil {
		return nil, err
	}
	mods, err := agreeModifiers(dev, plan.imports)
	if err != nil {
		dev.Close()
		return nil, err
	}
	r := &gpuRenderer{dev: dev, name: dev.Name(), modifiers: mods, rec: render.NewRecorder(1, 1, render.DeviceScale{Num: 1, Denom: 1}), plan: plan, dmabufs: buffer.NewDmabufs(plan.now)}
	r.render, r.stats, r.whole = r.deviceFrame, dev.LastFrameStats, dev.CopyStills
	r.prepare, r.video = r.deviceTarget, r.deviceVideo
	if err := r.prepareDraw(); err != nil {
		dev.Close()
		return nil, err
	}
	if err := dev.AwaitPrepared(); err != nil {
		dev.Close()
		return nil, fmt.Errorf("app: build the pipelines %s draws with: %w", r.name, err)
	}
	if plan.syncobj != nil {
		r.timelines = explicitTimelines(dev)
	}
	return r, nil
}

// openDevice opens the Vulkan device behind the DRM node dev when the
// compositor named it, else the first that exports, under env.
func openDevice(env xdg.Env, dev uint64, named bool) (*gpu.Device, error) {
	if !named {
		return gpu.Open(env)
	}
	d, err := gpu.OpenNode(env, dev)
	if err != nil {
		return nil, fmt.Errorf("the compositor's main device %d:%d: %w", unix.Major(dev), unix.Minor(dev), err)
	}
	return d, nil
}

// agreeModifiers is the ARGB8888 layouts dev renders and a compositor
// imports.
func agreeModifiers(dev *gpu.Device, imports []fourcc.Modifier) ([]fourcc.Modifier, error) {
	mods, err := dev.Modifiers(fourcc.ARGB8888)
	if err != nil {
		return nil, err
	}
	mods = slices.DeleteFunc(mods, func(m fourcc.Modifier) bool { return !slices.Contains(imports, m) })
	if len(mods) == 0 {
		return nil, fmt.Errorf("%s renders ARGB8888 in no modifier the compositor imports", dev.Name())
	}
	return mods, nil
}

// reagreeRenderer agrees the renderer's layouts again with a new
// session's compositor, after a reconnect: a compositor that imports
// none the device renders sends the app to the CPU, logged, or, under
// LYS_UI_RENDERER=gpu, fails the reconnect.
func (a *Application) reagreeRenderer() error {
	r := a.gpu
	if r == nil {
		return nil
	}
	plan, err := a.rendererPlan()
	var mods []fourcc.Modifier
	if err == nil {
		mods, err = agreeModifiers(r.dev, plan.imports)
	}
	if err == nil && (plan.hasNode != r.plan.hasNode || plan.node != r.plan.node) {
		err = fmt.Errorf("the new compositor imports from device %d:%d, not the renderer's", unix.Major(plan.node), unix.Minor(plan.node))
	}
	if err == nil {
		r.modifiers, r.plan = mods, plan
		return nil
	}
	if r.required {
		return fmt.Errorf("app: %s=gpu after reconnecting: %w", rendererEnv, err)
	}
	logutil.L().Warn("app: the new compositor takes no GPU frames; drawing on the CPU", "device", r.name, "err", err)
	a.closeRenderer()
	return nil
}

// NewBuffer is a dmabuf buffer of r holding ext, with a timeline of its
// own where the compositor takes explicit synchronization.
func (r *gpuRenderer) NewBuffer(sess *wlsession.Session, ext buffer.Extent, scale int) (*buffer.Buffer, error) {
	return r.newBufferIn(sess, ext, scale, nil, r.refuse)
}

func (r *gpuRenderer) newBufferIn(sess *wlsession.Session, ext buffer.Extent, scale int, mods []fourcc.Modifier, rejected func(error)) (*buffer.Buffer, error) {
	if r.refused != nil {
		return nil, fmt.Errorf("app: %s=gpu: %w", rendererEnv, r.refused)
	}
	b, err := r.dmabufs.New(r.allocate, sess.Dmabuf(), ext, scale, mods, rejected)
	if err != nil || b.Timeline != nil || r.timelines == nil || r.plan.syncobj == nil {
		return b, err
	}
	if b.Timeline, err = r.newTimeline(); err != nil {
		return nil, err
	}
	b.Timeline.Released = b.Release
	return b, nil
}

func (r *gpuRenderer) newTimeline() (*buffer.Timeline, error) {
	s, fd, err := r.timelines.create()
	if err != nil {
		return nil, fmt.Errorf("app: a buffer's timeline: %w", err)
	}
	wlt, err := r.plan.syncobj.ImportTimeline(uintptr(fd))
	if cerr := unix.Close(fd); err == nil && cerr != nil {
		err = cerr
	}
	if err != nil {
		r.timelines.destroy(s)
		return nil, fmt.Errorf("app: import a buffer's timeline: %w", err)
	}
	timelines := r.timelines
	return buffer.NewTimeline(wlt, s, func() {
		_ = wlt.Destroy()
		timelines.destroy(s)
	}), nil
}

func (r *gpuRenderer) syncFrame(b *buffer.Buffer, syncFile int) error {
	t := b.Timeline
	acquire, release := t.Next()
	err := r.timelines.acquire(t.Syncobj, acquire, syncFile)
	if cerr := closeSyncFile(syncFile); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("app: a frame's acquire point %d: %w", acquire, err)
	}
	if err := r.timelines.watch(t.Syncobj, release, t.Released); err != nil {
		return fmt.Errorf("app: a frame's release point %d: %w", release, err)
	}
	return nil
}

// closeSyncFile closes a frame's sync_file, -1 for a frame done already.
func closeSyncFile(fd int) error {
	if fd < 0 {
		return nil
	}
	if err := unix.Close(fd); err != nil {
		return fmt.Errorf("app: close a frame's sync_file %d: %w", fd, err)
	}
	return nil
}

func (r *gpuRenderer) allocate(w, h int, mods []fourcc.Modifier, done func(*gpu.Target, error)) {
	if mods == nil {
		mods = r.modifiers
	}
	r.workers.Go(func() {
		t, err := r.prepare(w, h, mods)
		r.invoke(func() {
			if r.closed {
				done(nil, gpu.ErrDeviceClosed)
				return
			}
			done(t, err)
		})
	})
}

// refusedRetry is how soon the loop draws a refused frame again.
const refusedRetry = 4 * time.Millisecond

// maxHeld is how many frames in a row a surface is kept from for an image on
// its way to the device: about a tenth of a second of retries, past which
// the wait is seen more than a late frame.
const maxHeld = 25

// Frame renders paint into b's target at device scale num over
// render.FractionalDenom, after the copies carry makes into it (repaint.Region.Blit),
// in the same submission. A device too far behind refuses the frame, having
// done nothing, and the loop wakes to retry it: no commit went out, so
// no frame callback will. A frame drawn without an image still on its way
// to the device is held the same way, so a surface shows no frame without its
// images; after maxHeld of them the next copies its images itself, so none
// waits for good.
// A failed frame turns every surface to the CPU (fault), until a new
// device opens where the old one was lost; with the GPU required it is
// the error.
func (r *gpuRenderer) Frame(b *buffer.Buffer, num int, carry []gpu.Carry, paint func(cv *render.Canvas)) (buffer.FrameOutcome, error) {
	r.drawn, r.trimmed = true, false
	cv := r.rec.ResetRecorder(b.Width, b.Height, render.FractionalScale(num))
	paint(cv)
	if b.Held() >= maxHeld {
		r.whole()
	}
	drawn, err := r.render(cv.Recording(), b.Target, carry, b.Timeline != nil)
	held := err == nil && drawn.incomplete
	switch {
	case err != nil || b.Timeline == nil:
	case held:
		err = closeSyncFile(drawn.syncFile)
	default:
		err = r.syncFrame(b, drawn.syncFile)
	}
	if drawn.incomplete || (err != nil && !errors.Is(err, gpu.ErrBusy)) {
		widget.RepaintKeptLayers()
	}
	// The recording is done once drawn: ending it now releases the
	// rasters retired while it was open (render.Retire), which an idle
	// window would otherwise hold back until its next frame.
	cv.Recording().End()
	switch {
	case err == nil && held:
		b.Hold()
		r.wake(refusedRetry)
		return buffer.FrameRefused, nil
	case errors.Is(err, gpu.ErrBusy):
		r.wake(refusedRetry)
		return buffer.FrameRefused, nil
	case err == nil:
		return buffer.FrameDrawn, nil
	case r.required:
		return buffer.FrameLost, fmt.Errorf("app: GPU frame: %w", err)
	}
	r.fault(err)
	return buffer.FrameLost, nil
}

// FrameStats is what drawing the last frame took the device.
func (r *gpuRenderer) FrameStats() gpu.FrameStats { return r.stats() }

// Failed reports whether a frame failed, turning every surface to the
// CPU.
func (r *gpuRenderer) Failed() bool { return r.failed != nil }

// popupRenderer is what popups draw with: the GPU renderer while it
// draws, nil (the CPU) otherwise.
func (a *Application) popupRenderer() popup.Renderer {
	if a.gpu == nil || a.gpu.Failed() {
		return nil
	}
	return a.gpu
}

// ForgetImage drops the GPU's copy of the raster id names once the
// frame drawing it is done, instead of after it idles out: an owner
// that frees a raster's pixels (render.Retire), or stops showing a large
// one for good, calls it so the texture goes with them. Drawing on the
// CPU there is no copy to drop. Call it on the event-loop goroutine. A
// zero id, no identity, panics: such a raster is the garbage
// collector's to free.
func (a *Application) ForgetImage(id render.ImageID) {
	if id == 0 {
		panic("app: ForgetImage of a raster without an ImageID")
	}
	if a.gpu != nil {
		a.gpu.dev.Forget(id)
	}
}

func (a *Application) loseRenderer(r *gpuRenderer, err error) {
	if a.gpu != r {
		a.wakeGPUWaiting()
		return
	}
	for _, w := range a.windows {
		if w.renderer == r {
			w.renderer = nil
			w.reallocate()
		}
	}
	a.detachVideos(r)
	a.releaseRenderer()
	if !a.gpuLosses.Record(a.anim.Now(), err) {
		logutil.L().Error("app: the GPU device was lost too often; every window draws on the CPU from now on",
			"device", r.name, "losses", a.gpuLosses.Count(), "window", gpu.LossWindow, "err", a.gpuLosses.Err())
		a.wakeGPUWaiting()
		return
	}
	logutil.L().Warn("app: the GPU device was lost; drawing on the CPU until a new one opens",
		"device", r.name, "losses", a.gpuLosses.Count(), "err", err)
	a.startRenderer(r.plan, a.gpuOpen)
}

// closeRenderer releases the GPU once every window has gone.
func (a *Application) closeRenderer() {
	a.gpuOpening.Wait()
	if r := a.gpuLanding.Swap(nil); r != nil {
		r.dev.Close()
	}
	a.releaseRenderer()
}

func (a *Application) releaseRenderer() {
	r := a.gpu
	if r == nil {
		return
	}
	if r.unforget != nil {
		r.unforget()
	}
	r.closed = true
	r.failVideos()
	r.dmabufs.Close()
	r.dev.Close()
	r.workers.Wait()
	if r.timelines != nil {
		r.timelines.close()
	}
	a.gpu = nil
}
