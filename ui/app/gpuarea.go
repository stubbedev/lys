package app

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/dmabufwl"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/framepace"
	"github.com/stubbedev/lys/ui/internal/presentpace"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

var (
	// ErrNoSubsurfaces reports a compositor without wl_subcompositor,
	// where a GPUArea cannot have a surface of its own.
	ErrNoSubsurfaces = errors.New("app: the compositor has no wl_subcompositor")
	// ErrNoDmabuf reports a compositor without zwp_linux_dmabuf_v1
	// (version 2 or later): GPUArea imports no dmabufs and presents CPU
	// images only.
	ErrNoDmabuf = errors.New("app: the compositor has no linux-dmabuf")
	// ErrDmabufLayout reports a format and modifier pair the compositor
	// did not advertise; importing it would be a fatal protocol error.
	ErrDmabufLayout = errors.New("app: the compositor does not import this dmabuf format and modifier")
	// ErrDmabufRejected reports a dmabuf the compositor failed to
	// import.
	ErrDmabufRejected = errors.New("app: the compositor rejected the dmabuf")
	// ErrGPUSurfaceGone reports a buffer imported for a surface that
	// has since closed (the area left the screen or the window closed):
	// import it again in the next OnFrame.
	ErrGPUSurfaceGone = errors.New("app: the GPUArea surface this buffer belonged to is gone")
	// ErrGPUImagesHeld reports a PresentImage while the compositor
	// still reads every image buffer the area rotates: present the
	// next image from the next OnFrame.
	ErrGPUImagesHeld = errors.New("app: the compositor holds every GPUArea image buffer")

	errForeignBuffer   = errors.New("app: the buffer was imported by another GPUArea")
	errBufferDestroyed = errors.New("app: the GPUArea buffer was destroyed")
)

func (a *Application) gpuSurfaceFor(area *widget.GPUArea) (widget.GPUSurface, error) {
	hw := a.windowOf(area)
	if hw == nil || hw.host == nil {
		return nil, errors.New("app: the GPUArea is not in a window")
	}
	sub := a.sess.Subcompositor()
	if sub == nil {
		return nil, ErrNoSubsurfaces
	}
	parent := hw.host.HostSurface()
	ss, err := a.newSubsurface(sub, parent, subsurfaceDesync)
	if err != nil {
		return nil, fmt.Errorf("app: GPUArea: %w", err)
	}
	sc, err := scale.Over(ss.surf, ss.vp)
	if err != nil {
		ss.destroy()
		return nil, fmt.Errorf("app: GPUArea: %w", err)
	}
	s := &gpuSurface{app: a, hw: hw, area: area, subsurface: ss, scale: sc, pacing: presentpace.NewSurface(hw.anim.Now)}
	s.pacing.Follow(a.sess, ss.surf)
	hw.gpu = append(hw.gpu, s)
	debug.Log("frame", "GPUArea surface %d below %d", ss.surf.Id(), parent.Id())
	return s, nil
}

type gpuSurface struct {
	app  *Application
	hw   *hostWindow
	area *widget.GPUArea
	subsurface
	// scale publishes the window's device scale on the area's surface.
	scale   scaleApplier
	bounds  render.Rect
	armed   bool
	owed    bool
	waiting *gpuBuffer
	buffers []*gpuBuffer
	closed  bool
	// pacing places the area's frames before the vblank as the window
	// does its own: held is a frame its callback granted that waits for
	// the pacer's start, and plan the frame OnFrame is drawing.
	pacing  presentpace.Surface
	held    bool
	plan    framepace.Frame
	planned bool
	// images rotates the shared-memory buffers PresentImage fills, of
	// imageSize.
	images    *buffer.Pool
	imageSize buffer.Size
}

// gpuImageBuffers is how many image buffers a GPUArea rotates: one on
// screen, one the compositor may still read, one to fill.
const gpuImageBuffers = 3

func (s *gpuSurface) deviceSize() widget.Size {
	if s.vp == nil {
		k := scale.IntegerScale(s.hw.frac120)
		return widget.Size{W: s.bounds.W * k, H: s.bounds.H * k}
	}
	return widget.Size{W: scale.DeviceSize(s.bounds.W, s.hw.frac120), H: scale.DeviceSize(s.bounds.H, s.hw.frac120)}
}

func (s *gpuSurface) Place(r render.Rect) {
	if s.closed || r == s.bounds {
		return
	}
	moved, resized := r.X != s.bounds.X || r.Y != s.bounds.Y, r.W != s.bounds.W || r.H != s.bounds.H
	s.bounds = r
	if moved {
		s.check(s.sub.SetPosition(intconv.Clamp[int32](r.X), intconv.Clamp[int32](r.Y)))
	}
	if resized {
		s.applyScale()
		s.check(s.surf.Commit())
		s.RequestFrame()
	}
}

// scaleApplier publishes a surface's device scale (scale.Applier).
type scaleApplier interface {
	Apply(frac120 uint32, w, h int) error
}

func (s *gpuSurface) applyScale() {
	s.check(s.scale.Apply(s.hw.frac120, s.bounds.W, s.bounds.H))
}

func (s *gpuSurface) rescaled() {
	if s.closed || s.bounds.Empty() {
		return
	}
	s.applyScale()
	s.check(s.surf.Commit())
	s.RequestFrame()
}

func (s *gpuSurface) check(err error) {
	if err != nil {
		debug.Log("frame", "GPUArea surface %d: %v", s.surf.Id(), err)
	}
}

func (s *gpuSurface) RequestFrame() {
	if s.closed || s.armed || s.owed {
		return
	}
	s.owed = true
	s.app.Invoke(s.deliver)
}

func (s *gpuSurface) deliver() {
	s.owed, s.held = false, false
	if s.closed || s.bounds.Empty() || s.area.OnFrame == nil {
		return
	}
	s.plan, s.planned = s.pacing.Pacer.Begin(s.hw.anim.Now()), true
	s.area.OnFrame(widget.GPUFrame{Size: s.deviceSize()})
}

// offer hands the area the frame its callback granted, once the pacer's
// start before the next vblank came; until then the frame is held and
// the loop wakes for it (paceDeadline).
func (s *gpuSurface) offer(now time.Time) {
	if _, wait := s.pacing.Pacer.Wake(now); wait {
		s.held = true
		return
	}
	s.deliver()
}

// heldUntil is when a held frame starts.
func (s *gpuSurface) heldUntil() (time.Time, bool) {
	if !s.held {
		return time.Time{}, false
	}
	return s.pacing.Pacer.Armed()
}

func (s *gpuSurface) HandleCallbackDone(ev wl.CallbackDoneEvent) {
	ev.C.Unregister()
	s.armed = false
	if !s.owed {
		s.offer(s.hw.anim.Now())
	}
}

func (s *gpuSurface) commit(b *wl.Buffer, w, h int) error {
	if err := s.surf.Attach(b, 0, 0); err != nil {
		return fmt.Errorf("app: GPUArea attach: %w", err)
	}
	if err := s.surf.DamageBuffer(0, 0, intconv.Clamp[int32](w), intconv.Clamp[int32](h)); err != nil {
		return fmt.Errorf("app: GPUArea damage: %w", err)
	}
	if !s.armed {
		cb, err := s.surf.Frame()
		if err != nil {
			return fmt.Errorf("app: GPUArea frame callback: %w", err)
		}
		cb.AddDoneHandler(s)
		s.armed = true
	}
	feedback := s.pacing.Commit(nil)
	switch err := feedback.Request(s.app.sess, s.surf); {
	case errors.Is(err, presentpace.ErrNoPresentation):
		s.pacing.Release(feedback)
		feedback = nil
	case err != nil:
		s.pacing.Release(feedback)
		return fmt.Errorf("app: GPUArea presentation feedback: %w", err)
	}
	if err := s.surf.Commit(); err != nil {
		return fmt.Errorf("app: GPUArea commit: %w", err)
	}
	if s.planned {
		s.planned = false
		s.pacing.Pacer.Committed(&s.plan, s.hw.anim.Now())
		if feedback != nil {
			feedback.Plan(s.plan)
		}
	}
	debug.Log("frame", "GPUArea frame committed %dx%d", w, h)
	return nil
}

func (s *gpuSurface) PresentImage(img *image.RGBA) error {
	if s.closed {
		return ErrGPUSurfaceGone
	}
	size := buffer.Size{W: img.Rect.Dx(), H: img.Rect.Dy()}
	if size.W <= 0 || size.H <= 0 {
		return fmt.Errorf("app: GPUArea image %v is empty", img.Rect)
	}
	b, err := s.imageBuffer(size)
	if errors.Is(err, buffer.ErrBusy) {
		return ErrGPUImagesHeld
	}
	if err != nil {
		return fmt.Errorf("app: GPUArea image buffer %dx%d: %w", size.W, size.H, err)
	}
	argbFromRGBA(b.Data, b.Stride, img)
	if err := s.commit(b.WL, size.W, size.H); err != nil {
		b.Release()
		return err
	}
	return nil
}

// imageBuffer is a free image buffer of size, the rotation rebuilt at
// that size when the images changed size.
func (s *gpuSurface) imageBuffer(size buffer.Size) (*buffer.Buffer, error) {
	if s.images == nil || size != s.imageSize {
		create := func() (*buffer.Buffer, error) { return s.app.sess.Arena().Acquire(size.W, size.H, 1) }
		if s.images == nil {
			s.images = buffer.New(create, gpuImageBuffers)
		} else {
			s.images.Resize(create, buffer.DropContent)
		}
		s.imageSize = size
	}
	return s.images.Acquire()
}

// argbFromRGBA writes img, premultiplied RGBA bytes, into dst, rows of
// stride bytes in wl_shm's ARGB8888: little-endian BGRA bytes.
func argbFromRGBA(dst []byte, stride int, img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := range h {
		src := img.Pix[img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y):][:4*w]
		row := dst[y*stride:][:4*w]
		for x := 0; x < len(src); x += 4 {
			v := binary.LittleEndian.Uint32(src[x:])
			binary.LittleEndian.PutUint32(row[x:], v&0xff00ff00|v>>16&0xff|v&0xff<<16)
		}
	}
}

func (s *gpuSurface) Import(d dmabuf.Buffer) (widget.GPUBuffer, error) {
	if s.closed {
		return nil, ErrGPUSurfaceGone
	}
	mgr := s.app.sess.Dmabuf()
	if mgr == nil {
		return nil, ErrNoDmabuf
	}
	if !s.app.sess.DmabufImports(wlsession.DmabufLayout{Format: d.Format, Modifier: d.Modifier}) {
		return nil, fmt.Errorf("%w: format %s modifier %s", ErrDmabufLayout, d.Format, d.Modifier)
	}
	params, err := dmabufwl.Params(mgr, d)
	if err != nil {
		return nil, fmt.Errorf("app: %w", err)
	}
	b := &gpuBuffer{s: s, desc: d, params: params}
	params.AddCreatedHandler(b)
	params.AddFailedHandler(b)
	w, err := intconv.Exact[int32](d.Width)
	if err != nil {
		_ = params.Destroy()
		return nil, fmt.Errorf("app: dmabuf width: %w", err)
	}
	h, err := intconv.Exact[int32](d.Height)
	if err != nil {
		_ = params.Destroy()
		return nil, fmt.Errorf("app: dmabuf height: %w", err)
	}
	if err := params.Create(w, h, uint32(d.Format), 0); err != nil {
		_ = params.Destroy()
		return nil, fmt.Errorf("app: dmabuf create: %w", err)
	}
	s.buffers = append(s.buffers, b)
	return b, nil
}

func (s *gpuSurface) Present(gb widget.GPUBuffer) error {
	b, ok := gb.(*gpuBuffer)
	if !ok || b.s != s {
		return errForeignBuffer
	}
	if err := b.Err(); err != nil {
		return err
	}
	if b.wl == nil {
		s.waiting = b
		return nil
	}
	if err := s.commit(b.wl, b.desc.Width, b.desc.Height); err != nil {
		return err
	}
	b.busy = true
	return nil
}

func (s *gpuSurface) Close() {
	if s.closed {
		return
	}
	s.closed, s.held = true, false
	s.pacing.Close()
	for _, b := range s.buffers {
		b.drop()
	}
	s.buffers, s.waiting = nil, nil
	if s.images != nil {
		s.images.Close()
	}
	s.destroy()
	s.hw.gpu = slices.DeleteFunc(s.hw.gpu, func(o *gpuSurface) bool { return o == s })
	s.hw.dirty = true
}

type gpuBuffer struct {
	s      *gpuSurface
	desc   dmabuf.Buffer
	params *wlr.ZwpBufferParamsV1
	wl     *wl.Buffer
	busy   bool
	err    error
}

func (b *gpuBuffer) HandleZwpBufferParamsV1Created(ev wlr.ZwpBufferParamsV1CreatedEvent) {
	b.finishImport()
	b.wl = ev.Buffer
	b.wl.AddReleaseHandler(b)
	if b.err != nil {
		_ = b.wl.Destroy()
		b.wl = nil
		return
	}
	if b.s.waiting == b {
		b.s.waiting = nil
		if err := b.s.Present(b); err != nil {
			b.err = err
		}
	}
}

func (b *gpuBuffer) HandleZwpBufferParamsV1Failed(wlr.ZwpBufferParamsV1FailedEvent) {
	b.finishImport()
	if b.err == nil {
		b.err = fmt.Errorf("%w: %dx%d format %s modifier %s", ErrDmabufRejected, b.desc.Width, b.desc.Height, b.desc.Format, b.desc.Modifier)
	}
	if b.s.waiting == b {
		b.s.waiting = nil
	}
}

func (b *gpuBuffer) finishImport() {
	if b.params != nil {
		_ = b.params.Destroy()
		b.params = nil
	}
}

func (b *gpuBuffer) HandleBufferRelease(wl.BufferReleaseEvent) { b.busy = false }

func (b *gpuBuffer) Ready() bool { return b.wl != nil && b.err == nil }

func (b *gpuBuffer) Busy() bool { return b.busy }

func (b *gpuBuffer) Err() error { return b.err }

func (b *gpuBuffer) Destroy() {
	if b.err == nil {
		b.err = errBufferDestroyed
	}
	b.drop()
	b.s.buffers = slices.DeleteFunc(b.s.buffers, func(o *gpuBuffer) bool { return o == b })
	if b.s.waiting == b {
		b.s.waiting = nil
	}
}

func (b *gpuBuffer) drop() {
	if b.err == nil {
		b.err = ErrGPUSurfaceGone
	}
	if b.wl != nil {
		_ = b.wl.Destroy()
		b.wl = nil
	}
	b.busy = false
}
