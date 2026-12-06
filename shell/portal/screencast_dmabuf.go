package portal

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/pipewire"
	"golang.org/x/sys/unix"
)

// The zero-copy path: a target's frames land straight in buffers
// lys-lib's Vulkan device allocates on the DRM device the compositor
// names, in a modifier it imports, one bound to each PipeWire buffer,
// which the consumer imports as dmabufs. A compositor that names no
// device or modifier, no Vulkan device behind it, a format offered only
// as shm, no modifier both sides take, an allocation the compositor
// refuses: the stream stays on shared memory (errNoDmabuf, logged by
// screenStreams.startCapture).

// gpuAllocator is the device the source allocates from.
type gpuAllocator interface {
	Modifiers(format fourcc.Format) ([]fourcc.Modifier, error)
	ExportModifiers(format fourcc.Format) ([]fourcc.Modifier, error)
	NewTarget(width, height int, format fourcc.Format, modifiers []fourcc.Modifier) (gpuAllocation, error)
	NewBuffer(width, height int, format fourcc.Format, modifiers []fourcc.Modifier) (gpuAllocation, error)
	Close()
}

// gpuAllocation is one allocated buffer; its plane fds are open until Close.
type gpuAllocation interface {
	Dmabuf() dmabuf.Buffer
	Close()
}

// vulkanAllocator is a gpu.Device on the compositor's DRM device. A
// device belongs to one goroutine at a time, and the PipeWire loop
// allocates and releases buffers on its own thread while the stream
// opens and closes it on another: mu serializes every call.
type vulkanAllocator struct {
	mu   sync.Mutex
	dev  *gpu.Device
	node string
}

// openVulkanAllocator opens the Vulkan device behind the DRM device
// numbered dev, the one the compositor imports buffers on.
func openVulkanAllocator(dev uint64) (gpuAllocator, error) {
	node := fmt.Sprintf("DRM device %d:%d", unix.Major(dev), unix.Minor(dev))
	d, err := gpu.OpenNode(dev)
	if err != nil {
		return nil, fmt.Errorf("screencast: open the Vulkan device behind %s: %w", node, err)
	}
	return &vulkanAllocator{dev: d, node: node}, nil
}

func (a *vulkanAllocator) Modifiers(format fourcc.Format) ([]fourcc.Modifier, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	mods, err := a.dev.Modifiers(format)
	if err != nil {
		return nil, fmt.Errorf("screencast: the modifiers %s renders %v in: %w", a.node, format, err)
	}
	return mods, nil
}

func (a *vulkanAllocator) ExportModifiers(format fourcc.Format) ([]fourcc.Modifier, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	mods, err := a.dev.ExportModifiers(format)
	if err != nil {
		return nil, fmt.Errorf("screencast: the modifiers %s exports %v in: %w", a.node, format, err)
	}
	return mods, nil
}

func (a *vulkanAllocator) NewTarget(width, height int, format fourcc.Format, modifiers []fourcc.Modifier) (gpuAllocation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t, err := a.dev.NewTarget(width, height, format, modifiers)
	if err != nil {
		return nil, fmt.Errorf("screencast: allocate a %dx%d %v render target on %s: %w", width, height, format, a.node, err)
	}
	return &vulkanAllocation{a: a, b: t}, nil
}

func (a *vulkanAllocator) NewBuffer(width, height int, format fourcc.Format, modifiers []fourcc.Modifier) (gpuAllocation, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, err := a.dev.NewBuffer(width, height, format, modifiers)
	if err != nil {
		return nil, fmt.Errorf("screencast: allocate a %dx%d %v buffer on %s: %w", width, height, format, a.node, err)
	}
	return &vulkanAllocation{a: a, b: b}, nil
}

// Close frees the device and any buffer still open on it.
func (a *vulkanAllocator) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dev.Close()
}

// vulkanAllocation is a gpu.Target or gpu.Buffer, used under its
// device's lock.
type vulkanAllocation struct {
	a *vulkanAllocator
	b gpuAllocation
}

func (v *vulkanAllocation) Dmabuf() dmabuf.Buffer {
	v.a.mu.Lock()
	defer v.a.mu.Unlock()
	return v.b.Dmabuf()
}

func (v *vulkanAllocation) Close() {
	v.a.mu.Lock()
	defer v.a.mu.Unlock()
	v.b.Close()
}

// importedBuffer is the compositor's import of one buffer.
type importedBuffer interface{ Destroy() }

// gpuBuffer is one bound buffer: the allocation, its single plane and
// modifier, and the compositor's import of it.
type gpuBuffer struct {
	alloc    gpuAllocation
	plane    dmabuf.Plane
	modifier fourcc.Modifier
	imported importedBuffer
}

func (b *gpuBuffer) Fd() int        { return b.plane.FD }
func (b *gpuBuffer) Offset() uint32 { return b.plane.Offset }
func (b *gpuBuffer) Stride() uint32 { return b.plane.Stride }

func (b *gpuBuffer) Release() {
	b.imported.Destroy()
	b.alloc.Close()
}

// importer is the capture connection a buffer is imported on.
type importer interface {
	Import(dmabuf.Buffer) (importedBuffer, error)
}

// allocImported allocates a width x height buffer in layout on dev and
// imports it on imp.
func allocImported(dev gpuAllocator, imp importer, width, height uint32, format fourcc.Format, layout dmabufprobe.Layout) (*gpuBuffer, error) {
	allocate := dev.NewBuffer
	if layout.Render {
		allocate = dev.NewTarget
	}
	t, err := allocate(int(width), int(height), format, []fourcc.Modifier{layout.Modifier})
	if err != nil {
		return nil, err
	}
	d := t.Dmabuf()
	// Packed formats only: one plane is what the stream describes.
	if len(d.Planes) != 1 {
		t.Close()
		return nil, fmt.Errorf("screencast: a %d-plane buffer", len(d.Planes))
	}
	imported, err := imp.Import(d)
	if err != nil {
		t.Close()
		return nil, fmt.Errorf("screencast: import a %dx%d buffer of modifier %s: %w", d.Width, d.Height, d.Modifier, err)
	}
	return &gpuBuffer{alloc: t, plane: d.Planes[0], modifier: d.Modifier, imported: imported}, nil
}

// errNoDmabuf is a stream the zero-copy path does not take.
var errNoDmabuf = errors.New("screencast: no dmabuf path")

// A target streams zero-copy over a capture of its own into the
// stream's GPU buffers (capture.DmabufCapture: an ext-image-copy session
// for an output, a window or the cast target, wlr-screencopy for a
// region), opened once the consumer takes the GPU buffers. The buffers
// are allocated on the device and in a modifier the capture names. The
// capture waits for the target to change before it copies, so the copies
// run on a goroutine of their own and never on PipeWire's: a buffer
// handed to the source starts a copy into it, and goes out the next time
// it is handed over once the copy landed. The buffers follow the
// target's size: a resize ends the copy with capture.ErrReconfigured,
// Size reports the new size, and the producer renegotiates and allocates
// anew. Only a capture's first frame is copied without waiting, so when a
// consumer drops its buffers (a preview handing over to the real share),
// the next ones get a new capture, or a still target would never fill
// them: Electron takes a window with two consumers in turn, a
// thumbnail's and the share's, and the first took the capture's only
// frame. A target still for stillRefresh gets a new capture too, which
// keeps a still share moving at about one frame a second.

// stillRefresh is how often a still source sends its frame again.
const stillRefresh = time.Second

// gpuCapturer is the target's capture on its connection.
type gpuCapturer interface {
	importer
	// Open opens the capture unless one is open; Formats and Capture
	// need it.
	Open() error
	Formats() ([]capture.DmabufFormat, error)
	Capture(importedBuffer) (capture.FrameInfo, error)
	// Close ends the capture if open, waking a Capture that waits; Open
	// starts a new one, whose first frame is copied at once.
	Close() error
}

// castCapture is the gpuCapturer over a capture client, opening its
// captures with open. mu guards s only: a Capture waits without it, and
// Close wakes that wait.
type castCapture struct {
	c    *capture.Client
	open func() (capture.DmabufCapture, error)
	mu   sync.Mutex
	s    capture.DmabufCapture
}

func (w *castCapture) Import(d dmabuf.Buffer) (importedBuffer, error) { return w.c.ImportDmabuf(d) }

func (w *castCapture) Open() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.s != nil {
		return nil
	}
	s, err := w.open()
	if err != nil {
		return fmt.Errorf("screencast: open the capture: %w", err)
	}
	w.s = s
	return nil
}

func (w *castCapture) session() (capture.DmabufCapture, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.s == nil {
		return nil, fmt.Errorf("screencast: the capture: %w", capture.ErrClosed)
	}
	return w.s, nil
}

func (w *castCapture) Formats() ([]capture.DmabufFormat, error) {
	s, err := w.session()
	if err != nil {
		return nil, err
	}
	return s.Formats()
}

func (w *castCapture) Capture(buf importedBuffer) (capture.FrameInfo, error) {
	b, ok := buf.(*capture.DmabufBuffer)
	if !ok {
		return capture.FrameInfo{}, errors.New("screencast: a buffer the capture's client did not import")
	}
	s, err := w.session()
	if err != nil {
		return capture.FrameInfo{}, err
	}
	return s.Capture(b)
}

func (w *castCapture) Close() error {
	w.mu.Lock()
	s := w.s
	w.s = nil
	w.mu.Unlock()
	if s == nil {
		return nil
	}
	return s.Close()
}

// shmSource is the shared-memory source a gpuSource feeds a consumer that
// takes no dmabufs from, and tells of dropped buffers.
type shmSource interface {
	pipewire.Resizable
	pipewire.Restarter
}

// gpuSource is a pipewire.DmabufSource over a target's capture; a
// consumer that takes only shared memory is fed by the shm source, whose
// size it then reports.
type gpuSource struct {
	shm      shmSource
	dev      gpuAllocator
	cap      gpuCapturer
	format   fourcc.Format
	video    pipewire.VideoFormat
	modifier fourcc.Modifier
	render   bool
	// watch ends the stream: the target went away, or its new size
	// takes no buffer of the stream's.
	watch *vanishWatch

	mu sync.Mutex
	// width and height are the session's buffer size; gpu is set once
	// the consumer took the GPU buffers.
	width, height uint32
	gpu           bool
	// copied is whether the session took a copy, so that only a new
	// capture would fill new buffers from a still target.
	copied bool
	// refresh is how long a copy waits for the target to change before
	// a new session takes its frame anyway; refreshing is set while one
	// wakes the copy for that.
	refresh    time.Duration
	refreshing bool
	// inflight is the buffer a copy is running into; ready are the
	// buffers whose copy landed, with its damage; orphaned are buffers
	// the producer released while their copy ran, freed when it ends.
	inflight *streamBuffer
	ready    map[*streamBuffer][]pipewire.Rect
	orphaned map[*streamBuffer]bool
	closed   bool
	// failing is whether copies fail, logged when that starts and stops.
	failing bool
	copies  sync.WaitGroup
	// wake tells the producer a copy ended, so it need not poll; nil until
	// it asks.
	wake func()
}

// streamBuffer is one of the stream's GPU buffers.
type streamBuffer struct {
	*gpuBuffer
	src           *gpuSource
	width, height uint32
}

// Release frees the buffer, or, while a copy runs into it, has the copy
// free it when it ends.
func (b *streamBuffer) Release() {
	s := b.src
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ready, b)
	if s.inflight == b {
		s.orphaned[b] = true
		return
	}
	b.gpuBuffer.Release()
}

// copyProbe is whether a layout's probe copies a frame into its buffer.
type copyProbe uint8

const (
	// probeImport takes the first layout that allocates and imports: a
	// window's or the cast target's capture may copy its first frame
	// only once the target next changes (a wlroots compositor holding a
	// joining session back), which a still one may not do for a long
	// time.
	probeImport copyProbe = iota
	// probeFirstFrame also has a capture of its own copy its first frame
	// into the buffer, which an output's and a region's do at once: a
	// compositor may import a layout it cannot render into (linear on
	// NVIDIA).
	probeFirstFrame
)

// copyFirstFrame copies the first frame of a capture of its own into b.
func copyFirstFrame(c gpuCapturer, b *gpuBuffer) error {
	if err := c.Open(); err != nil {
		return err
	}
	_, err := c.Capture(b.imported)
	return errors.Join(err, c.Close())
}

// newGPUSource readies the zero-copy path for a target whose shm frames
// are shm's: the capture's preferred packed 32-bit format must have the
// shm frames' size (the format may differ: a GPU compositor's shm is
// 24-bit, its dmabufs 32-bit), and the first of layouts that probe sets
// the modifier the stream offers.
func newGPUSource(shm shmSource, dev gpuAllocator, c gpuCapturer, offered capture.DmabufFormat, layouts []dmabufprobe.Layout, probe copyProbe) (*gpuSource, error) {
	format := capture.FormatFromFourcc(offered.Fourcc)
	width, errW := intconv.Exact[uint32](offered.Width)
	height, errH := intconv.Exact[uint32](offered.Height)
	if err := errors.Join(errW, errH); err != nil {
		return nil, fmt.Errorf("%w: a %dx%d dmabuf: %w", errNoDmabuf, offered.Width, offered.Height, err)
	}
	if shmWidth, shmHeight, _ := shm.Size(); width != shmWidth || height != shmHeight || format.BytesPerPixel() != 4 {
		return nil, fmt.Errorf("%w: a %v %dx%d dmabuf for a %dx%d stream", errNoDmabuf, format, width, height, shmWidth, shmHeight)
	}
	s := &gpuSource{
		shm: shm, dev: dev, cap: c, format: offered.Fourcc, video: videoFormat(format),
		width: width, height: height, watch: newVanishWatch(),
		ready: map[*streamBuffer][]pipewire.Rect{}, orphaned: map[*streamBuffer]bool{},
		refresh: stillRefresh,
	}
	modifier, layout, err := dmabufprobe.First(layouts, func(l dmabufprobe.Layout) (fourcc.Modifier, error) {
		b, err := allocImported(dev, c, width, height, s.format, l)
		if err != nil {
			return 0, err
		}
		defer b.Release()
		if probe == probeFirstFrame {
			if err := copyFirstFrame(c, b); err != nil {
				return 0, fmt.Errorf("copy a frame into the probe buffer: %w", err)
			}
		}
		return b.modifier, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v: %w", errNoDmabuf, format, err)
	}
	s.modifier, s.render = modifier, layout.Render
	return s, nil
}

func (s *gpuSource) Fill(dst []byte) ([]pipewire.Rect, bool) { return s.shm.Fill(dst) }

func (s *gpuSource) Modifier() fourcc.Modifier { return s.modifier }

func (s *gpuSource) DmabufVideoFormat() pipewire.VideoFormat { return s.video }

// Size is the layout of the frames the consumer takes: the session's
// buffer size once it took the GPU buffers, else the shm frames'.
func (s *gpuSource) Size() (width, height, stride uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.gpu {
		return s.shm.Size()
	}
	return s.width, s.height, s.width * 4
}

// AllocDmabuf opens the session if this is the first GPU buffer, and
// allocates and imports one buffer of the session's current size at the
// probed modifier.
func (s *gpuSource) AllocDmabuf() (pipewire.Dmabuf, error) {
	s.mu.Lock()
	if !s.gpu {
		if err := s.cap.Open(); err != nil {
			s.mu.Unlock()
			return nil, err
		}
		s.gpu = true
		s.resize()
	}
	width, height := s.width, s.height
	s.mu.Unlock()
	b, err := allocImported(s.dev, s.cap, width, height, s.format, dmabufprobe.Layout{Modifier: s.modifier, Render: s.render})
	if err != nil {
		return nil, err
	}
	return &streamBuffer{gpuBuffer: b, src: s, width: width, height: height}, nil
}

// FillDmabuf sends d once a copy into it landed, and otherwise starts
// one into it when none runs.
func (s *gpuSource) FillDmabuf(d pipewire.Dmabuf) ([]pipewire.Rect, bool) {
	b, ok := d.(*streamBuffer)
	if !ok || b.src != s {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if damage, ok := s.ready[b]; ok {
		delete(s.ready, b)
		return damage, true
	}
	s.startCopy(b)
	return nil, false
}

// PrepareDmabuf starts the next copy as the last frame goes out, so a
// changing target has a frame ready every cycle.
func (s *gpuSource) PrepareDmabuf(d pipewire.Dmabuf) {
	b, ok := d.(*streamBuffer)
	if !ok || b.src != s {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.startCopy(b)
}

// startCopy runs a copy into b unless one runs, the source closed, or b
// is of a size the session left behind. s.mu is held.
func (s *gpuSource) startCopy(b *streamBuffer) {
	if s.inflight != nil || s.closed || b.width != s.width || b.height != s.height {
		return
	}
	s.inflight = b
	s.copied = true
	s.copies.Add(1)
	go s.copyInto(b)
}

// NotifyFrames has each ended copy wake the producer.
func (s *gpuSource) NotifyFrames(wake func()) { s.wake = wake }

// Restart tells the shm source of the dropped buffers and gives the
// buffers that follow them a session of their own, once the session in
// use has taken a copy; it wakes a copy waiting on the old one.
func (s *gpuSource) Restart() {
	s.shm.Restart()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.gpu || !s.copied || s.closed {
		return
	}
	s.copied = false
	if err := s.cap.Close(); err != nil {
		warnf("screencast: close the capture to restart it: %v", err)
	}
	if err := s.cap.Open(); err != nil {
		warnf("screencast: restart the capture: %v", err)
		s.watch.end()
		return
	}
	s.resize()
}

// wakeForRefresh ends the wait of a copy into b that is still running,
// for copyInto to take the target's frame from a new capture.
func (s *gpuSource) wakeForRefresh(b *streamBuffer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight != b || s.closed || s.orphaned[b] {
		return
	}
	s.refreshing = true
	if err := s.cap.Close(); err != nil {
		warnf("screencast: close the still target's capture: %v", err)
	}
}

// capture copies the target into b, refreshing while it does not change.
func (s *gpuSource) capture(b *streamBuffer) (capture.FrameInfo, error) {
	for {
		s.mu.Lock()
		refresh := s.refresh
		s.mu.Unlock()
		wake := time.AfterFunc(refresh, func() { s.wakeForRefresh(b) })
		info, err := s.cap.Capture(b.imported)
		wake.Stop()
		s.mu.Lock()
		refreshing := s.refreshing && !s.closed && !s.orphaned[b]
		s.refreshing = false
		if !refreshing {
			s.mu.Unlock()
			return info, err
		}
		openErr := s.cap.Open()
		s.mu.Unlock()
		if openErr != nil {
			return capture.FrameInfo{}, fmt.Errorf("reopen the still target's capture: %w", openErr)
		}
		if err == nil {
			return info, nil
		}
	}
}

// copyInto runs one copy into b and files its outcome.
func (s *gpuSource) copyInto(b *streamBuffer) {
	defer s.copies.Done()
	defer func() {
		if s.wake != nil {
			s.wake()
		}
	}()
	info, err := s.capture(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inflight = nil
	if s.orphaned[b] {
		delete(s.orphaned, b)
		b.gpuBuffer.Release()
		return
	}
	switch {
	case err == nil:
		if s.failing {
			warnf("screencast: capture recovered")
			s.failing = false
		}
		s.ready[b] = rects(info.Damage)
	case errors.Is(err, capture.ErrClosed):
	case errors.Is(err, capture.ErrSessionStopped):
		s.watch.end()
	case errors.Is(err, capture.ErrReconfigured):
		s.resize()
	default:
		if !s.failing {
			warnf("screencast: capture failing: %v", err)
			s.failing = true
		}
	}
}

// resize takes the session's buffer size; a session whose constraints
// take no dmabuf of the stream's format ends the stream, as nothing can
// be copied into it any more.
func (s *gpuSource) resize() {
	formats, err := s.cap.Formats()
	if err == nil {
		for _, f := range formats {
			if f.Fourcc != s.format {
				continue
			}
			width, errW := intconv.Exact[uint32](f.Width)
			height, errH := intconv.Exact[uint32](f.Height)
			if err = errors.Join(errW, errH); err == nil {
				s.width, s.height = width, height
				return
			}
		}
		if err == nil {
			err = fmt.Errorf("no %v format among %d", s.format, len(formats))
		}
	}
	warnf("screencast: the resized target takes no buffer of the stream's: %v", err)
	s.watch.end()
}

// Close ends the session, waits for the copy it wakes, and frees what
// that copy held. The producer must have released its buffers first.
func (s *gpuSource) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	if err := s.cap.Close(); err != nil {
		warnf("screencast: close the capture: %v", err)
	}
	s.copies.Wait()
}
