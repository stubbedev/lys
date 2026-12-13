package portal

import (
	"errors"
	"fmt"
	"image"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/pipewire"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/shell/shell/sharepicker"
)

// defaultFPS is the advertised capture rate, clamped to the output's
// refresh: 60 keeps a 60 Hz panel smooth without oversampling slower
// ones.
const defaultFPS = 60

// screenStream is one running ScreenCast stream. Ended closes when
// the stream can no longer produce: its source vanished.
type screenStream interface {
	NodeID() uint32
	Serial() uint64
	Size() (width, height int32)
	Ended() <-chan struct{}
	Close()
}

// pipewireStream is a producer fed from a capture source. It ends when
// the source does or when the producer is cut off from PipeWire.
type pipewireStream struct {
	producer      *pipewire.Producer
	source        pipewire.Source
	width, height int32
	ended         chan struct{}
	stop          chan struct{}
	watched       chan struct{}
	closeSource   func()
}

func newPipewireStream(p *pipewire.Producer, src pipewire.Source, width, height int32, sourceEnded <-chan struct{}, closeSource func()) *pipewireStream {
	s := &pipewireStream{
		producer: p, source: src, width: width, height: height, closeSource: closeSource,
		ended: make(chan struct{}), stop: make(chan struct{}), watched: make(chan struct{}),
	}
	go s.watch(sourceEnded)
	return s
}

// watch ends the stream on the first of its source ending and its
// producer losing PipeWire, until Close stops it.
func (s *pipewireStream) watch(sourceEnded <-chan struct{}) {
	defer close(s.watched)
	select {
	case <-sourceEnded:
	case <-s.producer.Done():
		warnf("screencast: the PipeWire stream of node %d ended: %v", s.producer.NodeID(), s.producer.Err())
	case <-s.stop:
		return
	}
	close(s.ended)
}

func (s *pipewireStream) NodeID() uint32              { return s.producer.NodeID() }
func (s *pipewireStream) Serial() uint64              { return s.producer.Serial() }
func (s *pipewireStream) Size() (width, height int32) { return s.width, s.height }
func (s *pipewireStream) Ended() <-chan struct{}      { return s.ended }

// vanishWatch closes ended the first time end is called: the target
// went away.
type vanishWatch struct {
	once  sync.Once
	ended chan struct{}
}

func newVanishWatch() *vanishWatch { return &vanishWatch{ended: make(chan struct{})} }

// end ends the stream, once.
func (v *vanishWatch) end() { v.once.Do(func() { close(v.ended) }) }

func (s *pipewireStream) Close() {
	close(s.stop)
	<-s.watched
	s.producer.Close()
	s.closeSource()
}

// screenStreams starts ScreenCast streams, allocating a whole output's
// zero-copy buffers through openDevice on the DRM device the compositor
// imports them on.
type screenStreams struct {
	openDevice func(dev uint64) (gpuAllocator, error)
	// now is the clock the producer and a still frame's refresh run on.
	now func() time.Time
}

// start opens the capture for target, the pointer when the cursor mode
// carries it beside the frames, and its PipeWire producer.
func (st screenStreams) start(target sharepicker.Target, mode cursorMode, fps uint32) (screenStream, error) {
	cur := castCursor{painted: mode.painted()}
	if mode == cursorMetadata {
		p, err := openCastPointer(target)
		if err != nil {
			return nil, err
		}
		cur.pointer = p
	}
	s, err := st.startCapture(target, cur, fps)
	if err != nil && cur.pointer != nil {
		cur.pointer.close()
	}
	return s, err
}

// castCursor is how a stream shows the pointer: painted into its frames,
// carried beside them by pointer, or neither.
type castCursor struct {
	painted capture.CursorMode
	pointer *castPointer
}

// startCapture opens the capture for target and its producer. Every
// target streams from a damage-driven capture: a frame goes out only
// when the target changed. A consumer of GPU buffers takes them
// zero-copy when the compositor and the GPU allow; else, logged with the
// reason, and for a consumer of shared memory, the frames come from a
// shared-memory capture.Stream, which starts capturing on the first
// frame such a consumer asks for.
func (st screenStreams) startCapture(target sharepicker.Target, cur castCursor, fps uint32) (screenStream, error) {
	shm, err := openTargetStream(target, cur.painted)
	if err != nil {
		return nil, fmt.Errorf("screencast: capture %s: %w", targetName(target), err)
	}
	info := shm.Info()
	g := producerGeometry{
		width: info.Width, height: info.Height, stride: info.Stride, format: info.Format,
		fps: effectiveFPS(fps, info.RefreshMHz), transform: uint32(info.Transform),
	}
	ext := &extSource{stream: shm, now: st.now}
	gpu, err := st.startGPU(target, cur, ext, capture.NewSharedFill(shm))
	if errors.Is(err, errNoDmabuf) {
		warnf("screencast: %s streams through shared memory: %v", targetName(target), err)
		return st.startProducer(g, ext, cur.pointer, shm.Done(), func() { _ = shm.Close() })
	}
	if err != nil {
		_ = shm.Close()
		return nil, err
	}
	return st.startProducer(g, gpu.src, cur.pointer, firstOf(shm.Done(), gpu.src.watch.ended), func() {
		gpu.close()
		_ = shm.Close()
	})
}

// openTargetStream opens the shared-memory capture of target, whose
// frames show the pointer when cursor is CursorPainted: painted by the
// stream itself over the target's shared capture, which carries none, or
// by the compositor into a region's own.
func openTargetStream(target sharepicker.Target, cursor capture.CursorMode) (*capture.Stream, error) {
	switch target.Kind {
	case sharepicker.TargetWindow:
		return capture.OpenToplevelStream(target.Name, cursor)
	case sharepicker.TargetDynamic:
		return capture.OpenDynamicStream(cursor)
	case sharepicker.TargetRegion:
		return capture.OpenRegionStream(target.Name, *regionOf(target), cursor)
	}
	return capture.OpenOutputStream(target.Name, cursor)
}

// targetName names a target in the log.
func targetName(t sharepicker.Target) string {
	switch t.Kind {
	case sharepicker.TargetWindow:
		return "window " + t.Name
	case sharepicker.TargetDynamic:
		return "the cast target"
	case sharepicker.TargetRegion:
		return "a region of output " + t.Name
	}
	return "output " + t.Name
}

// firstOf closes once a or b does.
func firstOf(a, b <-chan struct{}) <-chan struct{} {
	out := make(chan struct{})
	go func() {
		defer close(out)
		select {
		case <-a:
		case <-b:
		}
	}()
	return out
}

// producerGeometry is the stream's fixed layout, from its first frame.
type producerGeometry struct {
	width, height, stride int
	format                capture.Format
	fps, transform        uint32
}

// startProducer streams src, with pointer beside the frames when it is not
// nil. A producer that does not start closes the source, and leaves the
// pointer to the caller; a running stream closes both.
func (st screenStreams) startProducer(g producerGeometry, src pipewire.Source, pointer *castPointer, ended <-chan struct{}, closeSource func()) (screenStream, error) {
	width, errW := intconv.Exact[int32](g.width)
	height, errH := intconv.Exact[int32](g.height)
	uwidth, errUW := intconv.Exact[uint32](g.width)
	uheight, errUH := intconv.Exact[uint32](g.height)
	stride, errS := intconv.Exact[uint32](g.stride)
	if err := errors.Join(errW, errH, errUW, errUH, errS); err != nil {
		closeSource()
		return nil, fmt.Errorf("screencast: a %dx%d stream of stride %d: %w", g.width, g.height, g.stride, err)
	}
	cfg := pipewire.Config{
		Application: shellName, Name: screencastNode,
		Width: uwidth, Height: uheight, Stride: stride,
		Format: videoFormat(g.format), FPS: g.fps, Transform: g.transform, Source: src,
	}
	closeAll := closeSource
	if pointer != nil {
		pointer.fit(g.width, g.height)
		cfg.Cursor = pointer
		closeAll = func() {
			closeSource()
			pointer.close()
		}
	}
	p, err := pipewire.Start(xdg.OS, st.now, cfg)
	if err != nil {
		closeSource()
		return nil, err
	}
	return newPipewireStream(p, src, width, height, ended, closeAll), nil
}

// videoFormat maps the wl_shm format the compositor returned; an
// exotic one is offered as BGRx.
func videoFormat(f capture.Format) pipewire.VideoFormat {
	switch f {
	case capture.FormatARGB8888:
		return pipewire.VideoBGRA
	case capture.FormatXBGR8888:
		return pipewire.VideoRGBx
	case capture.FormatABGR8888:
		return pipewire.VideoRGBA
	// 24-bit: DRM BGR888 lays out R, G, B in memory, spa's RGB.
	case capture.FormatBGR888:
		return pipewire.VideoRGB
	case capture.FormatRGB888:
		return pipewire.VideoBGR
	}
	return pipewire.VideoBGRx
}

// extSource hands the producer the capture.Stream's newest frame, once
// each, again when the pointer the stream paints over it moves, and again
// after stillRefresh while the source stays still, copying into each
// buffer only what changed since it last filled it. Its
// frames follow the source's size: Size reports the stream's layout, the
// producer renegotiates to it, and a frame of another layout is skipped.
type extSource struct {
	stream *capture.Stream
	frame  capture.StreamFrame
	seq    uint64
	// moves is the stream's PointerMoves when it last sent a frame.
	moves uint64
	sent  bool
	at    time.Time
	// now is the clock a still frame's refresh is timed by.
	now func() time.Time
	// width, height and stride are the layout Size reported last, the
	// one the producer's buffers have.
	width, height, stride int
}

// Size is the stream's layout now.
func (e *extSource) Size() (width, height, stride uint32) {
	info := e.stream.Info()
	e.width, e.height, e.stride = info.Width, info.Height, info.Stride
	return intconv.Clamp[uint32](info.Width), intconv.Clamp[uint32](info.Height), intconv.Clamp[uint32](info.Stride)
}

// Restart has the next fill send the latest frame again, whole: a
// consumer's new buffers hold nothing, and a still source brings no newer
// one.
func (e *extSource) Restart() {
	e.sent = false
	e.stream.ForgetBuffers()
}

func (e *extSource) Fill(dst []byte) ([]pipewire.Rect, bool) {
	if !e.stream.Latest(&e.frame) {
		return nil, false
	}
	f := &e.frame
	if f.Width != e.width || f.Height != e.height || f.Stride != e.stride || len(dst) < f.Stride*f.Height {
		return nil, false
	}
	now := e.now()
	moves := e.stream.PointerMoves()
	if e.sent && f.Seq == e.seq && moves == e.moves && now.Sub(e.at) < stillRefresh {
		return nil, false
	}
	if _, ok := e.stream.Read(dst, f); !ok || f.Width != e.width || f.Height != e.height || f.Stride != e.stride {
		return nil, false
	}
	var damage []pipewire.Rect
	if e.sent && f.Seq == e.seq+1 && moves == e.moves {
		damage = rects(f.Damage)
	}
	e.seq, e.moves, e.sent, e.at = f.Seq, moves, true, now
	return damage, true
}

// castPointer is the pointer a metadata cursor mode stream carries: the
// capture cursor over its output or window, whose frames it is placed in
// as the compositor places it. A region's frames are the region of its
// output (in the output's buffer pixels, the logical region scaled as the
// frames are): the pointer is placed from the region's corner, and off the
// region it is not over the frames.
type castPointer struct {
	cursor *capture.Cursor
	// region is a region target's logical rectangle, nil for a whole
	// output or a window; crop is it in the cursor's coordinates, set by
	// fit.
	region, crop *image.Rectangle
}

// openCastPointer follows the pointer over target's output or window.
func openCastPointer(target sharepicker.Target) (*castPointer, error) {
	var k *capture.Cursor
	var err error
	switch target.Kind {
	case sharepicker.TargetWindow:
		k, err = capture.OpenToplevelCursor(target.Name)
	case sharepicker.TargetDynamic:
		k, err = capture.OpenDynamicCursor()
	default:
		k, err = capture.OpenOutputCursor(target.Name)
	}
	if err != nil {
		return nil, fmt.Errorf("screencast: follow the pointer over %s: %w", target.Payload(), err)
	}
	return &castPointer{cursor: k, region: regionOf(target)}, nil
}

// fit places a region's pointer in its frames of width x height.
func (p *castPointer) fit(width, height int) {
	r := p.region
	if r == nil || r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	crop := image.Rect(0, 0, width, height).Add(image.Pt(r.Min.X*width/r.Dx(), r.Min.Y*height/r.Dy()))
	p.crop = &crop
}

func (p *castPointer) CursorState() pipewire.CursorState {
	s := p.cursor.State()
	at := image.Pt(s.X, s.Y)
	if !s.Inside {
		return pipewire.CursorState{}
	}
	if c := p.crop; c != nil {
		if !at.In(*c) {
			return pipewire.CursorState{}
		}
		at = at.Sub(c.Min)
	}
	return pipewire.CursorState{
		Visible: true,
		X:       intconv.Clamp[int32](at.X), Y: intconv.Clamp[int32](at.Y),
		HotspotX: intconv.Clamp[int32](s.HotspotX), HotspotY: intconv.Clamp[int32](s.HotspotY),
		Shape: s.Shape,
	}
}

// CursorBitmap reads shape's image, whose layout is the state's while the
// state still numbers it: a shape's number is never reused.
func (p *castPointer) CursorBitmap(shape uint64, dst []byte, side int) (pipewire.CursorBitmap, bool) {
	s := p.cursor.State()
	if s.Shape != shape {
		return pipewire.CursorBitmap{}, false
	}
	w, h, ok := p.cursor.ReadImage(shape, dst, side, side)
	if !ok {
		return pipewire.CursorBitmap{}, false
	}
	return pipewire.CursorBitmap{
		Format: videoFormat(s.Format),
		Width:  intconv.Clamp[uint32](w), Height: intconv.Clamp[uint32](h),
		Stride: intconv.Clamp[uint32](w * s.Format.BytesPerPixel()),
	}, true
}

func (p *castPointer) NotifyCursor(wake func()) { p.cursor.OnChange(wake) }

func (p *castPointer) close() { _ = p.cursor.Close() }

func rects(damage []capture.Rect) []pipewire.Rect {
	out := make([]pipewire.Rect, len(damage))
	for i, r := range damage {
		out[i] = pipewire.Rect{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}
	}
	return out
}

func findOutput(c *capture.Client, name string) (capture.Output, bool) {
	for _, o := range c.Outputs() {
		if o.Name == name {
			return o, true
		}
	}
	return capture.Output{}, false
}

func findToplevel(c *capture.Client, id string) (capture.Toplevel, bool) {
	list, err := c.Toplevels()
	if err != nil {
		return capture.Toplevel{}, false
	}
	for _, t := range list {
		if t.Identifier == id {
			return t, true
		}
	}
	return capture.Toplevel{}, false
}

// regionOf is a region target's rectangle of its output; nil for a whole
// output.
func regionOf(t sharepicker.Target) *image.Rectangle {
	if t.Kind != sharepicker.TargetRegion {
		return nil
	}
	r := image.Rect(int(t.X), int(t.Y), int(t.X+t.Width), int(t.Y+t.Height))
	return &r
}

// deviceLayouts opens the device the compositor names for offered and
// lists the layouts to probe, the compositor's modifiers the device
// renders or exports.
func (st screenStreams) deviceLayouts(offered capture.DmabufFormat) (gpuAllocator, []dmabufprobe.Layout, error) {
	dev, err := st.openDevice(offered.Device)
	if err != nil {
		return nil, nil, err
	}
	rendered, err := dev.Modifiers(offered.Fourcc)
	if err != nil {
		dev.Close()
		return nil, nil, err
	}
	exported, err := dev.ExportModifiers(offered.Fourcc)
	if err != nil {
		dev.Close()
		return nil, nil, err
	}
	return dev, dmabufprobe.Layouts(offered.Modifiers, rendered, exported), nil
}

// gpuStream is a target's zero-copy source and what it holds open.
type gpuStream struct {
	src *gpuSource
	dev gpuAllocator
	c   *capture.Client
}

func (g gpuStream) close() {
	g.src.Close()
	g.dev.Close()
	_ = g.c.Close()
}

// startGPU readies target's zero-copy source on a capture connection of
// its own, beside shm, the source of its shared-memory consumers, and shared,
// the capture the stream's buffers are filled from when it cannot copy the
// target itself. Any failure is errNoDmabuf: the caller streams shm alone.
func (st screenStreams) startGPU(target sharepicker.Target, cur castCursor, shm shmSource, shared sharedFiller) (gpuStream, error) {
	c, err := capture.Connect()
	if err != nil {
		return gpuStream{}, fmt.Errorf("%w: %w", errNoDmabuf, err)
	}
	g, err := st.openGPU(c, target, cur.painted, shm, shared)
	if err == nil {
		return g, nil
	}
	_ = c.Close()
	if errors.Is(err, errNoDmabuf) {
		return gpuStream{}, err
	}
	return gpuStream{}, fmt.Errorf("%w: %w", errNoDmabuf, err)
}

func (st screenStreams) openGPU(c *capture.Client, target sharepicker.Target, cursor capture.CursorMode, shm shmSource, shared sharedFiller) (gpuStream, error) {
	open, probe, err := dmabufOpener(c, target, cursor)
	if err != nil {
		return gpuStream{}, err
	}
	offered, err := preferredDmabufFormat(open, shared)
	if err != nil {
		return gpuStream{}, err
	}
	dev, layouts, err := st.deviceLayouts(offered)
	if err != nil {
		return gpuStream{}, err
	}
	src, err := newGPUSource(shm, dev, &castCapture{c: c, open: open}, offered, layouts, probe)
	if err != nil {
		dev.Close()
		return gpuStream{}, err
	}
	src.shared = shared
	return gpuStream{src: src, dev: dev, c: c}, nil
}

// dmabufOpener opens target's captures into dmabufs on c, and says how
// a layout is probed: an ext-image-copy session on a window or the cast
// target, the output's capture for an output, and screencopy for a
// region.
func dmabufOpener(c *capture.Client, target sharepicker.Target, cursor capture.CursorMode) (func() (capture.DmabufCapture, error), copyProbe, error) {
	switch target.Kind {
	case sharepicker.TargetWindow:
		t, ok := findToplevel(c, target.Name)
		if !ok {
			return nil, 0, fmt.Errorf("window '%s' is gone", target.Name)
		}
		return sessionOpener(c, t, cursor), probeImport, nil
	case sharepicker.TargetDynamic:
		return sessionOpener(c, capture.Dynamic{}, cursor), probeImport, nil
	}
	o, ok := findOutput(c, target.Name)
	if !ok {
		return nil, 0, fmt.Errorf("output '%s' is gone", target.Name)
	}
	if r := regionOf(target); r != nil {
		return func() (capture.DmabufCapture, error) { return c.OpenRegionDmabufCapture(o, *r, cursor) }, probeFirstFrame, nil
	}
	return func() (capture.DmabufCapture, error) { return c.OpenOutputDmabufCapture(o, cursor) }, probeFirstFrame, nil
}

func sessionOpener(c *capture.Client, src capture.Source, cursor capture.CursorMode) func() (capture.DmabufCapture, error) {
	return func() (capture.DmabufCapture, error) {
		s, err := c.OpenDmabufSession(src, cursor)
		if err != nil {
			return nil, err
		}
		return s, nil
	}
}

// preferredDmabufFormat is the dmabuf layout the captures open prefers,
// read from one opened for it and closed again: the stream opens its own
// only once a consumer takes the GPU buffers. A probe the target's shared
// capture refuses — the target is shared, and the capture holds its one
// session — takes the layouts of that capture's own session instead, which
// the stream fills its buffers by upload into.
func preferredDmabufFormat(open func() (capture.DmabufCapture, error), shared sharedFiller) (capture.DmabufFormat, error) {
	formats, err := probedDmabufFormats(open, shared)
	if err != nil {
		return capture.DmabufFormat{}, err
	}
	if len(formats) == 0 {
		return capture.DmabufFormat{}, errors.New("the capture offers no dmabuf format")
	}
	return formats[0], nil
}

// probedDmabufFormats are the layouts the captures open take, in their
// preference order: from the probe, or from the target's shared capture when
// the probe is refused the target.
func probedDmabufFormats(open func() (capture.DmabufCapture, error), shared sharedFiller) ([]capture.DmabufFormat, error) {
	probe, err := open()
	if errors.Is(err, capture.ErrSourceClaimed) {
		return shared.DmabufFormats()
	}
	if err != nil {
		return nil, err
	}
	formats, err := probe.Formats()
	if err := errors.Join(err, probe.Close()); err != nil {
		return nil, err
	}
	return formats, nil
}
