package portal

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/pipewire"
	"github.com/stubbedev/lys/lib/xdg"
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
	// Upload copies a frame's rects, rows stride bytes apart, into the
	// buffer: what fills it from the CPU when no copy into it reaches it.
	Upload(rects []image.Rectangle, stride int, pix []byte) error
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
	d, err := gpu.OpenNode(xdg.OS, dev)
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

// deviceAllocation is a gpu.Target or gpu.Buffer, the two things a device
// allocates and a stream uploads into.
type deviceAllocation interface {
	Dmabuf() dmabuf.Buffer
	Upload(rects []image.Rectangle, stride int, pix []byte) error
	Close()
}

// vulkanAllocation is a deviceAllocation used under its device's lock.
type vulkanAllocation struct {
	a *vulkanAllocator
	b deviceAllocation
}

func (v *vulkanAllocation) Dmabuf() dmabuf.Buffer {
	v.a.mu.Lock()
	defer v.a.mu.Unlock()
	return v.b.Dmabuf()
}

func (v *vulkanAllocation) Upload(rects []image.Rectangle, stride int, pix []byte) error {
	v.a.mu.Lock()
	defer v.a.mu.Unlock()
	if err := v.b.Upload(rects, stride, pix); err != nil {
		return fmt.Errorf("screencast: upload into a %s allocation on %s: %w", v.b.Dmabuf().Format, v.a.node, err)
	}
	return nil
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

// bufferShape is a stream buffer's size and pixel format.
type bufferShape struct {
	width, height uint32
	format        fourcc.Format
}

// allocImported allocates a buffer of shape in layout on dev and imports
// it on imp.
func allocImported(dev gpuAllocator, imp importer, shape bufferShape, layout dmabufprobe.Layout) (*gpuBuffer, error) {
	allocate := dev.NewBuffer
	if layout.Render {
		allocate = dev.NewTarget
	}
	t, err := allocate(int(shape.width), int(shape.height), shape.format, []fourcc.Modifier{layout.Modifier})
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
// frame. A target still for stillRefresh sends the frame its shared capture
// holds, which keeps a still share moving at about one frame a second without
// a session of its own per second, and goes on doing so while it stays still.
// The first frame the target changes in after that goes out zero-copy again:
// the stream stops reading the shared capture, which lets go of the target,
// and reopens a session of its own, the target's only one, whose first frame
// the compositor sends at once. So a stream leaves its own capture only after
// stillRefresh without a change, and comes back with the next change: once
// each way per refresh at most, with no frame sent twice and none skipped. A
// stream that another stream of the target pushed onto the shared capture
// comes back the same way, at the first change after that stream left and a
// refresh interval at least after it left its own capture.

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
	open dmabufOpen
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

// sharedFiller is a target's shared capture as the frames a stream uploads:
// the damage each of its buffers needs, the pixels to fill it with
// (capture.SharedFill), and what it takes to fill them at all.
type sharedFiller interface {
	Fill(dst []byte) ([]capture.Rect, bool)
	Info() capture.StreamInfo
	// DmabufFormats are the dmabuf layouts the target's capture session
	// takes, which a stream whose own session the capture refuses allocates
	// its buffers in.
	DmabufFormats() ([]capture.DmabufFormat, error)
	// Start has the capture take the target, so that its frames are there to
	// fill a buffer with.
	Start()
	// Stop ends what Start began, and returns once the capture let go of the
	// target, unless another stream reads it.
	Stop()
	// Changed reports whether the capture has a frame newer than the one the
	// last Fill filled from.
	Changed() bool
	// Alone reports whether the stream's fill is all that reads the capture.
	Alone() bool
	// Notify has wake called, without blocking, whenever a Fill may find
	// something new: a frame, or a move of the pointer it paints.
	Notify(wake func())
}

// frameSource is where a gpuSource's frames come from.
type frameSource uint8

const (
	// fromOwnCapture copies the target into the stream's buffers through a
	// capture of its own, zero-copy.
	fromOwnCapture frameSource = iota
	// fromStillRefresh uploads the target's shared frames into them: the
	// target went still for stillRefresh, and the stream's own capture has no
	// frame to send until it changes, when the stream copies it zero-copy
	// again.
	fromStillRefresh
	// fromSharedCapture uploads them while another stream of the target
	// reads its shared capture, which refused or revoked the stream's own
	// capture: the stream copies the target itself again at the first change
	// after that stream left, a refresh interval at least after it left its
	// own capture.
	fromSharedCapture
)

// errNoFrame reports an upload with nothing new to fill a buffer with: the
// target has not changed since the last one.
var errNoFrame = errors.New("screencast: no new frame")

// gpuSource is a pipewire.DmabufSource over a target's capture; a
// consumer that takes only shared memory is fed by the shm source, whose
// size it then reports.
type gpuSource struct {
	shm shmSource
	dev gpuAllocator
	cap gpuCapturer
	// shared is the target's shared capture, which the stream's buffers are
	// filled from by upload unless they are its own capture's.
	shared   sharedFiller
	format   fourcc.Format
	video    pipewire.VideoFormat
	modifier fourcc.Modifier
	render   bool
	// watch ends the stream: the target went away, or its new size
	// takes no buffer of the stream's.
	watch *vanishWatch

	// now is the clock that times when the stream left its own capture and
	// when it may go back.
	now func() time.Time

	mu sync.Mutex
	// from is where the stream's frames come from now, and leftOwn when they
	// last stopped coming from the stream's own capture.
	from    frameSource
	leftOwn time.Time
	// width and height are the session's buffer size; gpu is set once
	// the consumer took the GPU buffers.
	width, height uint32
	gpu           bool
	// fillStride is the row length of the shared capture's frames an upload
	// copies out, which the compositor may pad past the width.
	fillStride int
	// copied is whether the session took a copy, so that only a new
	// capture would fill new buffers from a still target.
	copied bool
	// refresh is how long a copy waits for the target to change before
	// a new session takes its frame anyway; refreshing is set while one
	// wakes the copy for that.
	refresh    time.Duration
	refreshing bool
	// changes counts what the shared capture told of — frames, moves of the
	// pointer it paints — and the consumer's buffers dropped; copyChanges is
	// the count the running copy started at, and sentChanges the one the
	// last upload that went out did, when sent. An upload sends only what
	// the consumer has not had: else it waits for the next change, or for
	// refreshTimer to set refreshDue, which sends the still frame again;
	// copyDue is whether the running copy started with it set.
	changes, copyChanges, sentChanges uint64
	sent                              bool
	refreshDue, copyDue               bool
	refreshTimer                      *time.Timer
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
	// staging is the frame an upload copies out of the source's shared
	// capture into the buffer, made when the first one is uploaded.
	staging []byte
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

// castFeeds is what a target's frames reach its consumers through besides
// a GPU source: shm, the source of its shared-memory consumers, and
// shared, the capture the GPU buffers are filled from by upload when the
// stream cannot capture the target itself.
type castFeeds struct {
	shm    shmSource
	shared sharedFiller
}

// gpuDeps is what a GPU source streams from and by: the target's feeds,
// the device its buffers are allocated on, the capture that fills them,
// and the clock it paces by.
type gpuDeps struct {
	castFeeds
	dev     gpuAllocator
	capture gpuCapturer
	now     func() time.Time
}

// dmabufOffer is what the zero-copy path is offered: the capture's
// preferred dmabuf format, the layouts to try in order, and how a
// layout is probed.
type dmabufOffer struct {
	format  capture.DmabufFormat
	layouts []dmabufprobe.Layout
	probe   copyProbe
}

// newGPUSource readies the zero-copy path for a target whose shm frames
// are deps.shm's: the offer's packed 32-bit format must have the shm
// frames' size (the format may differ: a GPU compositor's shm is
// 24-bit, its dmabufs 32-bit), and the first of the offer's layouts that
// probes sets the modifier the stream offers.
func newGPUSource(deps gpuDeps, offer dmabufOffer) (*gpuSource, error) {
	offered := offer.format
	format := capture.FormatFromFourcc(offered.Fourcc)
	width, errW := intconv.Exact[uint32](offered.Width)
	height, errH := intconv.Exact[uint32](offered.Height)
	if err := errors.Join(errW, errH); err != nil {
		return nil, fmt.Errorf("%w: a %dx%d dmabuf: %w", errNoDmabuf, offered.Width, offered.Height, err)
	}
	if shmWidth, shmHeight, _ := deps.shm.Size(); width != shmWidth || height != shmHeight || format.BytesPerPixel() != 4 {
		return nil, fmt.Errorf("%w: a %v %dx%d dmabuf for a %dx%d stream", errNoDmabuf, format, width, height, shmWidth, shmHeight)
	}
	s := &gpuSource{
		shm: deps.shm, shared: deps.shared, dev: deps.dev, cap: deps.capture, format: offered.Fourcc, video: videoFormat(format),
		width: width, height: height, watch: newVanishWatch(),
		ready: map[*streamBuffer][]pipewire.Rect{}, orphaned: map[*streamBuffer]bool{},
		refresh: stillRefresh, now: deps.now,
	}
	shape := bufferShape{width: width, height: height, format: s.format}
	modifier, layout, err := dmabufprobe.First(offer.layouts, func(l dmabufprobe.Layout) (fourcc.Modifier, error) {
		b, err := allocImported(deps.dev, deps.capture, shape, l)
		if err != nil {
			return 0, err
		}
		defer b.Release()
		if offer.probe == probeFirstFrame {
			if err := copyFirstFrame(deps.capture, b); err != nil {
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
func (s *gpuSource) AllocDmabuf() (*streamBuffer, error) {
	s.mu.Lock()
	if !s.gpu {
		if s.from == fromOwnCapture {
			err := s.cap.Open()
			if err != nil && !errors.Is(err, capture.ErrSourceClaimed) {
				s.mu.Unlock()
				return nil, err
			}
			if errors.Is(err, capture.ErrSourceClaimed) {
				// Another stream of the target holds its capture: the
				// buffers are filled from that capture instead.
				s.useFill(fromSharedCapture)
			}
		}
		s.gpu = true
		s.resize()
	}
	width, height := s.width, s.height
	s.mu.Unlock()
	b, err := allocImported(s.dev, s.cap, bufferShape{width: width, height: height, format: s.format}, dmabufprobe.Layout{Modifier: s.modifier, Render: s.render})
	if err != nil {
		return nil, err
	}
	return &streamBuffer{gpuBuffer: b, src: s, width: width, height: height}, nil
}

// FillDmabuf sends b once a copy into it landed, and otherwise starts
// one into it when none runs.
func (s *gpuSource) FillDmabuf(b *streamBuffer) ([]pipewire.Rect, bool) {
	if b.src != s {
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
func (s *gpuSource) PrepareDmabuf(b *streamBuffer) {
	if b.src != s {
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
	s.copyChanges, s.copyDue = s.changes, s.refreshDue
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
	s.changes++
	if !s.gpu || !s.copied || s.closed {
		return
	}
	s.copied = false
	if s.from != fromOwnCapture {
		// The uploads read the target's shared capture, which no buffer of
		// them holds: nothing to reopen.
		s.resize()
		return
	}
	if err := s.cap.Close(); err != nil {
		warnf("screencast: close the capture to restart it: %v", err)
	}
	err := s.cap.Open()
	if errors.Is(err, capture.ErrSourceClaimed) {
		// Another stream of the target took its capture meanwhile: the new
		// buffers are filled from that capture.
		s.useFill(fromSharedCapture)
		return
	}
	if err != nil {
		warnf("screencast: restart the capture: %v", err)
		s.watch.end()
		return
	}
	s.resize()
}

// wakeForRefresh ends the wait of a copy into b that is still running, for
// copyInto to fill it from the target's shared capture: the target has not
// changed, so its session has no frame to give, and the buffer is filled from
// the capture the target's streams share.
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

// capture copies the target into b, and reports whether the still target's
// refresh woke the copy: the target has shown nothing new for stillRefresh,
// so the copy has no frame of its own to send.
func (s *gpuSource) capture(b *streamBuffer) (info capture.FrameInfo, refreshed bool, err error) {
	s.mu.Lock()
	refresh, width, height := s.refresh, s.width, s.height
	s.mu.Unlock()
	if b.width != width || b.height != height {
		return capture.FrameInfo{}, false, fmt.Errorf("%w: a %dx%d buffer for a %dx%d target", capture.ErrReconfigured, b.width, b.height, width, height)
	}
	wake := time.AfterFunc(refresh, func() { s.wakeForRefresh(b) })
	info, err = s.cap.Capture(b.imported)
	wake.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	refreshed = s.refreshing && !s.closed && !s.orphaned[b]
	s.refreshing = false
	return info, refreshed, err
}

// copy fills b from the target: through the stream's own capture, or, once
// that is refused, revoked, or has gone still — another stream of the target
// takes its one capture session, or the refresh ended it for the frame the
// target's shared capture holds — by uploading the target's shared frames
// into it.
func (s *gpuSource) copy(b *streamBuffer) (capture.FrameInfo, error) {
	from, err := s.source()
	if err != nil {
		return capture.FrameInfo{}, err
	}
	if from == fromOwnCapture {
		info, refreshed, err := s.capture(b)
		switch {
		case errors.Is(err, capture.ErrRevoked), errors.Is(err, capture.ErrSourceClaimed):
			from = fromSharedCapture
		case refreshed:
			from = fromStillRefresh
		default:
			return info, err
		}
		s.mu.Lock()
		s.useFill(from)
		filling := s.from != fromOwnCapture
		s.mu.Unlock()
		if !filling {
			return capture.FrameInfo{}, errors.Join(err, fmt.Errorf("%w: no shared capture to fill the stream's buffers from", errNoDmabuf))
		}
	}
	return s.upload(b)
}

// source is where the next copy takes its frame from: the stream's own
// capture again, once settleSource says so.
func (s *gpuSource) source() (frameSource, error) {
	s.mu.Lock()
	from, back := s.from, s.settleSource()
	s.mu.Unlock()
	if !back {
		return from, nil
	}
	return s.returnToOwnCapture()
}

// settleSource reports whether the next copy goes back to the stream's own
// capture: the target changed since a frame last went out by upload, the
// stream has been off its own capture for a refresh interval at least — the
// still refresh spends one before it starts — and its fill is all that reads
// the shared capture, so its own session would be the target's only one. A
// still refresh whose shared capture another stream reads is on that capture
// from then on, as its session would be refused. So a stream leaves its own
// capture and comes back at most once a refresh interval. s.mu is held.
func (s *gpuSource) settleSource() bool {
	if s.from == fromOwnCapture || !s.sent || !s.shared.Changed() {
		return false
	}
	if s.from == fromSharedCapture && s.now().Sub(s.leftOwn) < s.refresh {
		return false
	}
	if !s.shared.Alone() {
		s.from = fromSharedCapture
		return false
	}
	return true
}

// returnToOwnCapture has the stream copy the target itself again: the target
// changed, and the session the stream opens sends the change at once,
// zero-copy, as the target's only one, since the stream's read of the shared
// capture ends first. A stream that began reading the shared capture
// meanwhile keeps it on the target, which refuses the session: the stream
// then uploads from that capture until settleSource finds it alone on it
// again.
func (s *gpuSource) returnToOwnCapture() (frameSource, error) {
	s.shared.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.from, fmt.Errorf("screencast: return to the stream's own capture: %w", capture.ErrClosed)
	}
	err := s.cap.Open()
	switch {
	case err == nil:
		s.from = fromOwnCapture
		s.resize()
	case errors.Is(err, capture.ErrSourceClaimed):
		s.from, s.leftOwn = fromSharedCapture, s.now()
		s.shared.Start()
	default:
		s.watch.end()
		return s.from, fmt.Errorf("screencast: reopen the capture of the changed target: %w", err)
	}
	return s.from, nil
}

// upload fills b from the target's shared capture: the rects of the newest
// frame that changed since b was last filled, copied out of the capture and
// uploaded into the buffer. Nothing the consumer has not had is errNoFrame,
// and b is left to catch up with the next change, unless the refresh is due.
func (s *gpuSource) upload(b *streamBuffer) (capture.FrameInfo, error) {
	s.mu.Lock()
	width, height, stride := s.width, s.height, s.fillStride
	news := !s.sent || s.copyChanges != s.sentChanges
	due := s.copyDue
	s.mu.Unlock()
	if !news && !due {
		return capture.FrameInfo{}, errNoFrame
	}
	if len(b.staging) < stride*int(height) {
		b.staging = make([]byte, stride*int(height))
	}
	if b.width != width || b.height != height {
		return capture.FrameInfo{}, fmt.Errorf("%w: a %dx%d buffer for a %dx%d target", capture.ErrReconfigured, b.width, b.height, width, height)
	}
	filled, ok := s.shared.Fill(b.staging[:stride*int(height)])
	if !ok {
		return capture.FrameInfo{}, errNoFrame
	}
	if len(filled) == 0 && !due {
		return capture.FrameInfo{}, errNoFrame
	}
	rects := make([]image.Rectangle, len(filled))
	for i, r := range filled {
		rects[i] = r.Rectangle()
	}
	if err := b.alloc.Upload(rects, stride, b.staging); err != nil {
		return capture.FrameInfo{}, err
	}
	return capture.FrameInfo{Damage: slices.Clone(filled)}, nil
}

// fillChanged has the producer fill again: the shared capture told of a new
// frame or a move of the pointer the stream paints over it.
func (s *gpuSource) fillChanged() {
	s.mu.Lock()
	s.changes++
	wake := s.wake
	closed := s.closed
	s.mu.Unlock()
	if wake != nil && !closed {
		wake()
	}
}

// refreshStill has the next upload send the still frame again.
func (s *gpuSource) refreshStill() {
	s.mu.Lock()
	s.refreshTimer = nil
	s.refreshDue = true
	wake := s.wake
	closed := s.closed
	s.mu.Unlock()
	if wake != nil && !closed {
		wake()
	}
}

// awaitChange files an upload that found nothing new: it reports whether to
// wake the producer at once, as the shared capture told of something new or
// the refresh came due while it ran, and otherwise has the refresh send the
// still frame again unless something new comes first. s.mu is held.
func (s *gpuSource) awaitChange() bool {
	if s.changes != s.copyChanges || s.refreshDue && !s.copyDue {
		return true
	}
	if s.refreshTimer == nil {
		s.refreshTimer = time.AfterFunc(s.refresh, s.refreshStill)
	}
	return false
}

// stopRefresh drops the refresh of a still frame: a frame went out. s.mu is
// held.
func (s *gpuSource) stopRefresh() {
	if s.refreshTimer != nil {
		s.refreshTimer.Stop()
		s.refreshTimer = nil
	}
	s.refreshDue = false
}

// useFill makes the target's shared capture the source of the stream's
// frames, from as from says, once the stream's own capture is gone, and ends
// the stream when the target has none. The capture takes the target here,
// which the stream's own session has by then given up. s.mu is held.
func (s *gpuSource) useFill(from frameSource) {
	if s.from != fromOwnCapture {
		return
	}
	if s.shared == nil {
		warnf("screencast: the stream's capture of the target is gone, and its shared capture with it")
		s.watch.end()
		return
	}
	s.from, s.leftOwn = from, s.now()
	s.sent = false
	s.resize()
	if err := s.cap.Close(); err != nil {
		warnf("screencast: close the stream's capture for the shared one: %v", err)
	}
	s.shared.Notify(s.fillChanged)
	s.shared.Start()
}

// copyInto runs one copy into b, files its outcome, and wakes the producer
// unless the copy found nothing new to send.
func (s *gpuSource) copyInto(b *streamBuffer) {
	defer s.copies.Done()
	if s.fileCopy(b) && s.wake != nil {
		s.wake()
	}
}

// fileCopy runs one copy into b and files its outcome, reporting whether the
// producer has a fill to make: a frame to send, or a copy to start again.
func (s *gpuSource) fileCopy(b *streamBuffer) bool {
	info, err := s.copy(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inflight = nil
	if s.orphaned[b] {
		delete(s.orphaned, b)
		b.gpuBuffer.Release()
		return true
	}
	switch {
	case err == nil:
		if s.failing {
			warnf("screencast: capture recovered")
			s.failing = false
		}
		s.stopRefresh()
		s.sent, s.sentChanges = true, s.copyChanges
		s.ready[b] = rects(info.Damage)
	case errors.Is(err, errNoFrame):
		// The target has not changed since this buffer was filled: what it
		// holds stands, and the shared capture's next change or the refresh
		// wakes the producer for the copy that sends it.
		return s.awaitChange()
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
	return true
}

// resize takes the frames' size: the shared capture's while the buffers are
// uploaded, else the session's, whose constraints taking no dmabuf of the
// stream's format end the stream, as nothing can be filled any more.
func (s *gpuSource) resize() {
	if s.from != fromOwnCapture {
		info := s.shared.Info()
		width, errW := intconv.Exact[uint32](info.Width)
		height, errH := intconv.Exact[uint32](info.Height)
		var errS error
		if info.Stride < info.Width*4 {
			errS = fmt.Errorf("rows of %d bytes are shorter than the width", info.Stride)
		}
		if err := errors.Join(errW, errH, errS); err != nil {
			warnf("screencast: the shared capture of a %dx%d target: %v", info.Width, info.Height, err)
			s.watch.end()
			return
		}
		s.width, s.height, s.fillStride = width, height, info.Stride
		return
	}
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
	s.stopRefresh()
	s.mu.Unlock()
	if err := s.cap.Close(); err != nil {
		warnf("screencast: close the capture: %v", err)
	}
	s.copies.Wait()
}
