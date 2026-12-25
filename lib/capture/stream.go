package capture

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// streamRing is the number of shm buffers a Stream rotates through:
// one being captured into, the just-published one the consumer reads,
// and a spare so a slow copy never races the next capture.
const streamRing = 3

// maxStreamFailures is how many copies in a row the compositor may
// fail before a Stream gives up.
const maxStreamFailures = 8

// StreamInfo is the geometry of a Stream's frames: what a consumer (a
// PipeWire producer, say) advertises. Width, Height, Stride and Format
// follow the source when it resizes.
type StreamInfo struct {
	Width, Height, Stride int
	Format                Format
	// RefreshMHz is the output's refresh rate when the stream opened, 0
	// for a window or the cast target, or if unknown.
	RefreshMHz int32
	// Transform is the output's transform when the stream opened.
	Transform Transform
}

// StreamFrame is one captured frame a Stream published, described by
// Latest or Read. Its pixels stay in a ring buffer the capture goroutine
// reuses a couple of frames later, so copy them out (Frame) promptly.
type StreamFrame struct {
	// Seq increments per published frame; an unchanged Seq means
	// nothing new was captured (the screen is static).
	Seq uint64
	FrameInfo
	// Width, Height and Stride are the frame's layout.
	Width, Height, Stride int

	stream  *streamCapture
	buf     *shmBuffer
	yInvert bool
	// pointer is the pointer the Stream that described the frame paints
	// over it, nil for one that paints none.
	pointer framePointer
}

// Frame copies the pixels out into a standalone Frame, with the pointer
// the Stream that described it paints blended in.
func (f *StreamFrame) Frame() (*Frame, error) {
	f.stream.memMu.RLock()
	defer f.stream.memMu.RUnlock()
	if f.stream.unmapped || f.buf.mapped == nil {
		return nil, ErrClosed
	}
	out := f.buf.frame()
	out.YInvert = f.yInvert
	out.Transform = f.Transform
	out.Damage = slices.Clone(f.Damage)
	if f.pointer != nil {
		newPointerPainter(f.pointer).paintFrame(out, f)
	}
	return out, nil
}

// Stream is a consumer's handle on the continuous capture of one source.
// The Streams of a source captured through an ext-image-copy-capture
// session — a window, the cast target, an output where the compositor
// offers it — share one capture in a process whatever they ask of the
// pointer: the capture is the compositor's one session on the source,
// which a still window's frame goes to alone, and it carries no pointer.
// A Stream that shows the pointer follows it through a cursor session of
// its own, opened with the first frame it reads, and paints it over the
// frames it reads (Read, Frame, SharedFill), so that each Stream shows the
// pointer it asked for and one whose frames nobody reads follows nothing. An
// output or a region of one captured through wlr-screencopy, whose frames
// are one request each and need no claim, is its Stream's own capture,
// with the pointer painted by the compositor when the Stream asked for
// it. The capture runs on its own connection and goroutine from the first
// Latest on, before which it holds nothing open on the source. Either way
// a frame's capture completes only when the source changed, so a static
// screen costs no copies at all, and a Stream that joins a running capture
// starts from its latest frame: a wlroots compositor (sway) gives a session
// that joins another on the same window no frame until the window changes,
// which is what one capture per source avoids. A source that resizes gets
// a ring of its new size, which Info then reports. Consumers poll Latest
// and copy the newest frame out, and copy it again when the pointer they
// paint moves (PointerMoves). Err says why the Stream ended on its own:
// ErrSessionStopped, ErrFailed after repeated refusals, a dispatch failure,
// or a pointer it could not follow.
type Stream struct {
	*streamCapture
	closed atomic.Bool
	// showPointer is whether the stream paints the pointer over a shared
	// capture's frames, following it from the first frame it reads on: follow
	// opens cursor then, and err is why that failed.
	showPointer bool
	follow      sync.Once
	err         error
	// ended closes once the stream ended: Close, its capture's end, or a
	// pointer it could not follow.
	ended   chan struct{}
	endOnce sync.Once
	// wake is told of each new frame and pointer change, nil until a
	// consumer asks (SharedFill.Notify).
	wake atomic.Pointer[func()]
	// cursor follows the pointer the stream paints over a shared capture's
	// frames, nil for a stream that paints none; the stream closes it.
	cursor *Cursor
	// pointer is the pointer the stream paints, and painter paints it over
	// the frames Read copies; both nil for a stream that paints none.
	pointer framePointer
	painter *pointerPainter
	// moves counts the changes of the pointer the stream paints.
	moves atomic.Uint64
	// reads counts the reads of the capture the stream holds open — its own,
	// from the first frame a consumer reads, and those of its fills
	// (SharedFill.Start) — and reading is whether its own is among them, both
	// under its capture's readMu; started is set once its own is counted, so
	// that later reads take no lock.
	reads   int
	reading bool
	started atomic.Bool
}

// streamCapture is the capture the Streams of one source share; refs
// counts them, under openStreams.mu.
type streamCapture struct {
	captureLoop
	source streamSource
	// key is the source's claim, which the Streams of it join under when
	// the frames are shared.
	key    claimKey
	frames streamFrames
	start  sync.Once
	// readMu guards readers, the reads of the capture its Streams hold open;
	// holding, whether its loop holds the source — its session open and its
	// claim taken — or is about to; closing, set once the capture closes; and
	// readChanged, closed and dropped whenever one of them changes. The loop
	// holds the source while anything reads the capture, and lets go of it
	// once nothing does, which frees the source for the zero-copy session of
	// a stream that filled its buffers from the capture until then
	// (SharedFill.Stop).
	readMu      sync.Mutex
	readers     int
	holding     bool
	closing     bool
	readChanged chan struct{}
	// claimed is whether the loop holds the source's shared claim; the
	// loop's alone.
	claimed bool
	// slots are each ring buffer's frame events and number, reused frame
	// after frame.
	slots []streamSlot

	// pubMu guards info, ring, latest and the published slot's events
	// against the capture goroutine, which captures into another slot
	// meanwhile.
	pubMu  sync.Mutex
	info   StreamInfo
	ring   []*shmBuffer
	latest int
	// reads is what changed in each buffer Read filled since it did,
	// under readGen, which a new ring or ForgetBuffers moves on.
	reads   bufferDamage[*byte]
	readGen uint64

	// memMu guards the ring mappings against Close or a resize unmapping
	// them under a consumer's copy.
	memMu    sync.RWMutex
	unmapped bool

	// watchMu guards streams, the Streams of the capture, and over, set
	// once its loop ended; wakes is the capture goroutine's scratch for the
	// consumers a published frame wakes.
	watchMu sync.Mutex
	streams map[*Stream]struct{}
	over    bool
	wakes   []func()
}

type streamSlot struct {
	events  frameState
	seq     uint64
	yInvert bool
}

// streamFrames is how a Stream captures its source's frames.
type streamFrames interface {
	// next captures the next frame into buf, recording it in fs, and
	// reports whether its rows are bottom-up. errInterrupted is a wait
	// the stream's stop ended, ErrReconfigured a source whose layout
	// changed, ErrSessionStopped a source that went away, and an
	// ErrFailed a refused copy.
	next(wait frameWait, buf *shmBuffer, fs *frameState) (yInvert bool, err error)
	// layout is the shm buffer the source's frames take now.
	layout() (shmParams, error)
	// pause closes what the frames hold open on the source, which next opens
	// again, and returns once the compositor processed it.
	pause() error
	destroy() error
	// shared is whether the frames are the source's one session, which the
	// source's Streams share and which claims the source: an
	// ext-image-copy-capture session. A screencopy stream's frames are a
	// request each, which needs no claim, and are their Stream's own.
	shared() bool
}

// streamSource is what a capture captures, on which compositor socket:
// the key its Streams share it under.
type streamSource struct {
	socket string
	kind   streamKind
	name   string
	region image.Rectangle
}

type streamKind uint8

const (
	streamOutput streamKind = iota
	streamRegion
	streamToplevel
	streamDynamic
)

// OpenOutputStream starts continuous capture of the output with the
// given connector name, showing the pointer when cursor is set: through
// ext-image-copy where the compositor offers it, else wlr-screencopy.
func OpenOutputStream(outputName string, cursor CursorMode) (*Stream, error) {
	return openStream(streamSource{kind: streamOutput, name: outputName}, cursor, func(c *Client) (streamFrames, StreamInfo, error) {
		o, err := outputNamed(c, outputName)
		if err != nil {
			return nil, StreamInfo{}, err
		}
		info := StreamInfo{RefreshMHz: o.RefreshMHz, Transform: o.Transform}
		if !c.HasOutputCapture() {
			f, err := c.screencopyFrames(o, nil, cursor)
			return f, info, err
		}
		f, err := c.sessionFrames(o)
		return f, info, err
	})
}

// OpenRegionStream starts continuous capture of a region of the output,
// in its logical coordinates, through wlr-screencopy, the compositor
// painting the pointer when cursor is set.
func OpenRegionStream(outputName string, region image.Rectangle, cursor CursorMode) (*Stream, error) {
	if region.Empty() {
		return nil, fmt.Errorf("capture: empty region %v", region)
	}
	return openStream(streamSource{kind: streamRegion, name: outputName, region: region}, cursor, func(c *Client) (streamFrames, StreamInfo, error) {
		o, err := outputNamed(c, outputName)
		if err != nil {
			return nil, StreamInfo{}, err
		}
		f, err := c.screencopyFrames(o, &region, cursor)
		return f, StreamInfo{RefreshMHz: o.RefreshMHz, Transform: o.Transform}, err
	})
}

// OpenToplevelStream starts continuous capture of the window with the
// given ext-foreign-toplevel identifier, showing the pointer when cursor
// is set.
func OpenToplevelStream(identifier string, cursor CursorMode) (*Stream, error) {
	return openStream(streamSource{kind: streamToplevel, name: identifier}, cursor, func(c *Client) (streamFrames, StreamInfo, error) {
		t, err := toplevelIdentified(c, identifier)
		if err != nil {
			return nil, StreamInfo{}, err
		}
		f, err := c.sessionFrames(t)
		return f, StreamInfo{}, err
	})
}

// OpenDynamicStream starts continuous capture of the compositor's cast
// target, following it to whatever it points at, and showing the pointer
// when cursor is set.
func OpenDynamicStream(cursor CursorMode) (*Stream, error) {
	return openStream(streamSource{kind: streamDynamic}, cursor, func(c *Client) (streamFrames, StreamInfo, error) {
		f, err := c.sessionFrames(Dynamic{})
		return f, StreamInfo{}, err
	})
}

// openStream is a Stream on the running shared capture of src on the
// compositor WAYLAND_DISPLAY names, or on a new one, which opens the source's
// frames with open on a connection of its own; a Stream that shows the
// pointer (cursor) over a shared capture follows it itself from its first
// read frame. It returns once Info is known; nothing is captured, and no
// pointer followed, until the first Latest.
func openStream(src streamSource, cursor CursorMode, open func(*Client) (streamFrames, StreamInfo, error)) (*Stream, error) {
	socket, err := wl.SocketPath("")
	if err != nil {
		return nil, fmt.Errorf("capture: connect: %w", err)
	}
	src.socket = socket
	s, err := joinOrOpen(src, open)
	if err != nil {
		return nil, err
	}
	s.showPointer = cursor == CursorPainted && s.frames.shared()
	return s, nil
}

// joinOrOpen is a Stream on the running shared capture of src, or on a new
// capture: the source's shared one when its frames are a session, else the
// Stream's own.
func joinOrOpen(src streamSource, open func(*Client) (streamFrames, StreamInfo, error)) (*Stream, error) {
	key := src.claimKey()
	if s := claims.join(key); s != nil {
		return s, nil
	}
	sc, err := newStreamCapture(src, open)
	if err != nil {
		return nil, err
	}
	if !sc.frames.shared() {
		return newStream(sc), nil
	}
	s := claims.adopt(key, sc)
	if s.streamCapture != sc {
		// Another stream opened the source's capture meanwhile: this one is
		// on the winner, and the session just opened is not needed.
		_ = sc.close()
	}
	return s, nil
}

// newStream is a Stream of sc, which ends it with its loop.
func newStream(sc *streamCapture) *Stream {
	s := &Stream{streamCapture: sc, ended: make(chan struct{})}
	sc.watchMu.Lock()
	defer sc.watchMu.Unlock()
	if sc.over {
		s.end()
		return s
	}
	if sc.streams == nil {
		sc.streams = make(map[*Stream]struct{})
	}
	sc.streams[s] = struct{}{}
	return s
}

// end closes the stream's Done, once.
func (s *Stream) end() { s.endOnce.Do(func() { close(s.ended) }) }

// Done is closed once the Stream ended: on Close, or on its own, which Err
// then says why.
func (s *Stream) Done() <-chan struct{} { return s.ended }

// Err is why the Stream ended on its own: its capture ended, or the pointer it
// paints could not be followed. nil while it runs and after Close.
func (s *Stream) Err() error {
	select {
	case <-s.ended:
	default:
		return nil
	}
	if s.err != nil {
		return s.err
	}
	return s.streamCapture.Err()
}

// usePointer has the stream follow the pointer it paints, the first time a
// consumer reads its frames, and reports false once that failed: the stream
// has ended.
func (s *Stream) usePointer() bool {
	s.follow.Do(func() {
		if !s.showPointer {
			return
		}
		if err := s.followPointer(); err != nil {
			s.err = err
			s.end()
		}
	})
	return s.err == nil
}

// notify tells the consumer that asked of a change of the stream's frames.
func (s *Stream) notify() {
	if wake := s.wake.Load(); wake != nil {
		(*wake)()
	}
}

// followPointer has the stream paint the pointer over the shared capture's
// frames, which carry none, following it through a cursor session on the
// source. A source the compositor reports no pointer over — the seat has no
// pointer, or the source takes no cursor session (a wlroots window source) —
// has none to paint, as a compositor painting the pointer into the frames
// would paint none there either.
func (s *Stream) followPointer() error {
	k, err := openCursorOn(s.source.socket, s.source.cursorSource)
	if errors.Is(err, ErrUnsupported) || errors.Is(err, ErrSessionStopped) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("capture: follow the pointer over %s: %w", s.key, err)
	}
	s.cursor = k
	k.OnChange(func() {
		s.moves.Add(1)
		s.notify()
	})
	s.paint(k)
	return nil
}

// cursorSource is the source a cursor session follows the pointer over: the
// one the capture captures.
func (src streamSource) cursorSource(c *Client) (Source, error) {
	//exhaustive:enforce
	switch src.kind {
	case streamOutput:
		return outputNamed(c, src.name)
	case streamToplevel:
		return toplevelIdentified(c, src.name)
	case streamDynamic:
		return Dynamic{}, nil
	case streamRegion:
	}
	return nil, fmt.Errorf("%w: a cursor session over %s", ErrUnsupported, src.claimKey())
}

// newStreamCapture connects, opens the source's frames with open, and
// allocates the ring for their layout.
func newStreamCapture(src streamSource, open func(*Client) (streamFrames, StreamInfo, error)) (*streamCapture, error) {
	client, err := ConnectTo(src.socket)
	if err != nil {
		return nil, err
	}
	frames, info, err := open(client)
	if err != nil {
		return nil, errors.Join(err, client.Close())
	}
	s := &streamCapture{captureLoop: newCaptureLoop(client), source: src, key: src.claimKey(), frames: frames, info: info, latest: -1, slots: make([]streamSlot, streamRing)}
	if err := s.allocRing(); err != nil {
		s.unmap()
		return nil, errors.Join(err, frames.destroy(), client.Close())
	}
	return s, nil
}

// allocRing replaces the ring with one of the frames' current layout.
// Frames published from the old ring read nothing afterwards.
func (s *streamCapture) allocRing() error {
	p, err := s.frames.layout()
	if err != nil {
		return err
	}
	ring := make([]*shmBuffer, 0, streamRing)
	for range streamRing {
		buf, err := newShmBuffer(s.client.shm, p.width, p.height, p.stride, p.format)
		if err != nil {
			for _, b := range ring {
				b.release()
			}
			return err
		}
		ring = append(ring, buf)
	}
	s.memMu.Lock()
	defer s.memMu.Unlock()
	s.pubMu.Lock()
	old := s.ring
	s.ring, s.latest = ring, -1
	s.readGen++
	s.info.Width, s.info.Height, s.info.Stride, s.info.Format = p.width, p.height, p.stride, p.format
	s.pubMu.Unlock()
	for _, b := range old {
		b.release()
	}
	return nil
}

// paint has the stream paint ptr over the frames it reads, in the buffer it
// reads them into: the pointer is the stream's, so the streams of one source
// each show the pointer they asked for over the one capture they share, which
// carries none. nil paints none.
func (s *Stream) paint(ptr framePointer) {
	s.pointer = ptr
	if ptr == nil {
		s.painter = nil
		return
	}
	s.painter = newPointerPainter(ptr)
}

// PointerMoves counts the changes of the pointer the stream paints, its place
// or its image: frames read before a change hold the pointer as it was, and a
// consumer that sent them sends them again. It stays 0 for a stream that
// paints none.
func (s *Stream) PointerMoves() uint64 { return s.moves.Load() }

// Info is the frames' geometry now.
func (s *streamCapture) Info() StreamInfo {
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	return s.info
}

// sessionFormats is a source's frames whose session constraints name the
// dmabuf layouts the source takes.
type sessionFormats interface {
	DmabufFormats() ([]DmabufFormat, error)
}

// DmabufFormats are the dmabuf layouts the source takes, from the
// constraints of the capture's own session: what a stream whose zero-copy
// claim this capture holds — the source is shared, or another stream copies
// it — allocates its buffers in, and fills from these frames by upload
// (SharedFill). ErrUnsupported means the source's capture has no session to
// name them, an output's or a region's screencopy.
func (s *streamCapture) DmabufFormats() ([]DmabufFormat, error) {
	f, ok := s.frames.(sessionFormats)
	if !ok {
		return nil, fmt.Errorf("%w: %s is captured without a session of its own", ErrUnsupported, s.key)
	}
	return f.DmabufFormats()
}

// Latest copies the most recent published frame into dst, reusing its
// Damage's storage, and reports false before the first. The first call
// starts the capture, which holds the source until the stream closes.
func (s *Stream) Latest(dst *StreamFrame) bool {
	s.startReading()
	if !s.usePointer() {
		return false
	}
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	if !s.latestLocked(dst) {
		return false
	}
	dst.pointer = s.pointer
	return true
}

// Read copies the most recent published frame upright, in Stride-byte rows,
// into dst and describes it in f as Latest does, painting the stream's pointer
// over it. Into a dst whose first byte a Read filled before, it copies
// only what changed since; a frame of a new size, a dst it never filled and
// one it forgot (ForgetBuffers) get the whole frame. It returns the bytes
// copied, and false before the first frame, once the stream is closed or
// ended, or when dst is too short for the frame. The first call starts the
// capture, which holds the source until the stream closes.
func (s *Stream) Read(dst []byte, f *StreamFrame) (int, bool) {
	s.startReading()
	if !s.usePointer() {
		return 0, false
	}
	_, n, ok := s.fill(dst, f, s.painter)
	f.pointer = s.pointer
	return n, ok
}

// fill copies into dst what changed for it since it was last filled — the
// frames published since, and the pointer's places, past and present, painted
// over them when p is not nil — describing the frame in f, whose Damage gains
// the rects the pointer changed. It reports the rects it wrote and the bytes
// it copied.
func (s *streamCapture) fill(dst []byte, f *StreamFrame, p *pointerPainter) ([]Rect, int, bool) {
	s.memMu.RLock()
	defer s.memMu.RUnlock()
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	if s.unmapped || !s.latestLocked(f) || f.buf == nil || f.Width <= 0 || f.Height <= 0 || len(dst) < f.Stride*f.Height {
		return nil, 0, false
	}
	whole := Rect{X: 0, Y: 0, Width: f.Width, Height: f.Height}
	key := &dst[0]
	// The capture tracks what each buffer of it is stale by, keyed by the
	// buffer's address: a fill's own buffers are its share of that.
	stale, all := s.reads.stale(key, s.readGen)
	stale = slices.Clone(stale)
	s.reads.current(key, s.readGen)
	var rects []Rect
	var n int
	if all || f.yInvert {
		n = f.buf.readInto(dst, f.yInvert)
		rects = append(rects, whole)
		all = true
		f.Damage = append(f.Damage[:0], whole)
	} else {
		n = f.buf.readRects(dst, stale)
		rects = append(rects, clipRects(stale, whole)...)
	}
	if p != nil {
		painted := p.paint(dst, f, key, rects, all)
		f.Damage = append(f.Damage, painted...)
		rects = append(rects, painted...)
	}
	return rects, n, true
}

// ForgetBuffers has every buffer's next Read copy the whole frame, those
// of the source's other Streams too: the buffers it filled were dropped,
// and whatever now lies at their address holds none of it.
func (s *streamCapture) ForgetBuffers() {
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	s.readGen++
}

func (s *streamCapture) latestLocked(dst *StreamFrame) bool {
	if s.latest < 0 {
		return false
	}
	sl, buf := &s.slots[s.latest], s.ring[s.latest]
	damage := append(dst.Damage[:0], sl.events.info.Damage...)
	*dst = StreamFrame{
		Seq: sl.seq, FrameInfo: sl.events.info,
		Width: buf.width, Height: buf.height, Stride: buf.stride,
		stream: s, buf: buf, yInvert: sl.yInvert,
	}
	dst.Damage = damage
	return true
}

// latestSeq is the number of the frame published last, false while there is
// none.
func (s *streamCapture) latestSeq() (uint64, bool) {
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	if s.latest < 0 {
		return 0, false
	}
	return s.slots[s.latest].seq, true
}

// startReading counts the stream's own read of the capture, from the first
// frame a consumer reads on.
func (s *Stream) startReading() {
	if s.started.Load() {
		return
	}
	s.addRead(&s.reading)
	s.started.Store(true)
}

// addRead counts a read of the capture the stream holds open, unless reading
// says it is counted already, and starts the capture loop, which holds the
// source while anything reads the capture. A closed stream reads nothing.
func (s *Stream) addRead(reading *bool) {
	sc := s.streamCapture
	sc.readMu.Lock()
	if *reading || s.closed.Load() {
		sc.readMu.Unlock()
		return
	}
	*reading = true
	s.reads++
	sc.readers++
	sc.changedLocked()
	sc.readMu.Unlock()
	sc.start.Do(func() { go sc.run() })
}

// dropRead drops the read addRead counted under reading, and when that leaves
// the capture none, waits until its loop let go of the source: a zero-copy
// session opened from then on is the source's only one, which a still source
// sends its frame to.
func (s *Stream) dropRead(reading *bool) {
	sc := s.streamCapture
	sc.readMu.Lock()
	defer sc.readMu.Unlock()
	if !*reading || s.closed.Load() {
		return
	}
	*reading = false
	s.reads--
	sc.dropReadsLocked(1)
	for sc.holding && sc.readers == 0 && !sc.closing {
		sc.awaitReadChangeLocked()
	}
}

// dropReads drops every read the stream holds open on its capture, which it
// no longer reads: it is closed.
func (s *Stream) dropReads() {
	sc := s.streamCapture
	sc.readMu.Lock()
	defer sc.readMu.Unlock()
	if s.reads == 0 {
		return
	}
	sc.dropReadsLocked(s.reads)
	s.reads = 0
}

// dropReadsLocked drops n reads of the capture, and when that leaves none,
// wakes the loop from the frame it waits for, to let go of the source. readMu
// is held.
func (s *streamCapture) dropReadsLocked(n int) {
	s.readers -= n
	s.changedLocked()
	if s.readers == 0 && s.holding {
		s.wake()
	}
}

// changedLocked wakes whatever waits for the state readMu guards to change.
// readMu is held.
func (s *streamCapture) changedLocked() {
	if s.readChanged != nil {
		close(s.readChanged)
		s.readChanged = nil
	}
}

// awaitReadChangeLocked waits for the state readMu guards to change, giving
// readMu up meanwhile. readMu is held.
func (s *streamCapture) awaitReadChangeLocked() {
	if s.readChanged == nil {
		s.readChanged = make(chan struct{})
	}
	changed := s.readChanged
	s.readMu.Unlock()
	<-changed
	s.readMu.Lock()
}

// Close ends the Stream. The last of a source's Streams stops the capture
// goroutine, waits for it, and drops the connection and the ring; frames
// already handed out read nothing afterwards. Closing twice is a no-op.
func (s *Stream) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	s.follow.Do(func() {})
	s.unwatch()
	s.end()
	s.dropReads()
	var err error
	if s.cursor != nil {
		err = s.cursor.Close()
	}
	if s.frames.shared() && !claims.release(s.streamCapture) {
		return err
	}
	return errors.Join(err, s.close())
}

// unwatch drops the stream from its capture's.
func (s *Stream) unwatch() {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	delete(s.streams, s)
}

// endStreams ends every Stream of the capture, whose loop ended.
func (s *streamCapture) endStreams() {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.over = true
	for st := range s.streams {
		st.end()
	}
}

// notifyStreams tells the consumers of the capture's Streams that asked of a
// new frame, outside watchMu: a consumer's wake may take locks of its own
// that it holds while it asks. It runs on the capture goroutine.
func (s *streamCapture) notifyStreams() {
	s.watchMu.Lock()
	for st := range s.streams {
		if wake := st.wake.Load(); wake != nil {
			s.wakes = append(s.wakes, *wake)
		}
	}
	s.watchMu.Unlock()
	for _, wake := range s.wakes {
		wake()
	}
	clear(s.wakes)
	s.wakes = s.wakes[:0]
}

func (s *streamCapture) close() error {
	s.readMu.Lock()
	s.closing = true
	s.changedLocked()
	s.readMu.Unlock()
	s.start.Do(func() { go s.run() })
	if !s.stop() {
		return nil
	}
	s.unmap()
	return s.client.Close()
}

func (s *streamCapture) unmap() {
	s.memMu.Lock()
	defer s.memMu.Unlock()
	for _, b := range s.ring {
		b.unmap()
	}
	s.unmapped = true
}

// run is the capture loop: round-robin a ring slot, capture one frame
// into it, publish it when ready, until the source goes away or Close;
// while nothing reads the capture, it holds nothing on the source.
func (s *streamCapture) run() {
	defer s.endStreams()
	defer close(s.done)
	defer s.releaseSource()
	var seq uint64
	slot, failures := 0, 0
	wait := s.wait()
	for !s.stopping.Load() {
		read, err := s.awaitReaders()
		if err != nil {
			s.fail(err)
			return
		}
		if !read {
			return
		}
		if err := s.claim(); err != nil {
			s.fail(err)
			return
		}
		sl := &s.slots[slot]
		yInvert, err := s.frames.next(wait, s.ring[slot], &sl.events)
		switch {
		case err == nil:
		case errors.Is(err, errInterrupted):
			continue
		case errors.Is(err, ErrReconfigured):
			if err := s.allocRing(); err != nil {
				s.fail(fmt.Errorf("capture: reallocate the stream's buffers for the source's new size: %w", err))
				return
			}
			continue
		case errors.Is(err, ErrSessionStopped):
			s.fail(err)
			return
		case errors.Is(err, ErrFailed):
			// A transient refusal is retried; a compositor that keeps
			// refusing would otherwise spin this loop hot.
			failures++
			if failures >= maxStreamFailures {
				s.fail(err)
				return
			}
			continue
		default:
			s.fail(err)
			return
		}
		failures = 0
		s.publish(slot, seq, yInvert)
		seq++
		slot = (slot + 1) % streamRing
	}
}

// awaitReaders parks the loop while nothing reads the capture, letting go of
// the source then, and reports false once the capture closes. A capture that
// is read on holds the source from here on. It runs on the capture goroutine.
func (s *streamCapture) awaitReaders() (bool, error) {
	s.readMu.Lock()
	defer s.readMu.Unlock()
	for s.readers == 0 && !s.closing {
		if s.holding {
			if err := s.letGo(); err != nil {
				return false, err
			}
		}
		s.awaitReadChangeLocked()
	}
	if s.closing {
		return false, nil
	}
	s.holding = true
	s.interrupt.Store(false)
	return true, nil
}

// letGo closes the capture's session and gives its claim up, as nothing reads
// it: the source is free for a stream's zero-copy session, which the
// compositor gives a still source's frame once it is alone on it. The frame
// published last goes stale while nothing captures, so no read finds it. It
// runs on the capture goroutine, readMu held.
func (s *streamCapture) letGo() error {
	err := s.frames.pause()
	if s.claimed {
		claims.unclaimShared(s)
		s.claimed = false
	}
	s.holding = false
	s.changedLocked()
	s.pubMu.Lock()
	s.latest = -1
	s.readGen++
	s.pubMu.Unlock()
	if err != nil {
		return fmt.Errorf("capture: let go of %s: %w", s.key, err)
	}
	return nil
}

// claim takes the source's shared claim for the capture's session unless it
// holds it: the capture is the source's one session while it holds it, which
// a still source sends its frame only to when it is alone on it, so a stream
// that holds the source zero-copy gives its claim up first, and fills its
// buffers from this capture instead. It runs on the capture goroutine.
func (s *streamCapture) claim() error {
	if s.claimed || !s.frames.shared() {
		return nil
	}
	s.claimed = true
	if revoked := claims.claimShared(s.key); revoked != nil {
		if err := revoked.revoke(); err != nil {
			return fmt.Errorf("capture: revoke the zero-copy session of %s: %w", s.key, err)
		}
	}
	return nil
}

// releaseSource ends the capture's session as its loop ends, and wakes a
// stream waiting for the loop to let go of the source.
func (s *streamCapture) releaseSource() {
	s.readMu.Lock()
	defer s.readMu.Unlock()
	_ = s.frames.destroy()
	s.holding = false
	s.changedLocked()
}

// publish makes the frame just captured into slot the latest, numbered
// seq.
func (s *streamCapture) publish(slot int, seq uint64, yInvert bool) {
	s.pubMu.Lock()
	s.slots[slot].seq, s.slots[slot].yInvert = seq, yInvert
	s.latest = slot
	s.reads.changed(s.slots[slot].events.info.Damage)
	s.pubMu.Unlock()
	s.notifyStreams()
}

// sessionStream is streamFrames over an ext-image-copy session on src.
// The session that negotiates the stream's first layout is closed again,
// and the one that captures opens with the first frame: a session held
// open while nothing reads it would claim the source (a window takes one
// session at a time on wlroots compositors) and cost the compositor its
// damage tracking for nothing.
type sessionStream struct {
	c   *Client
	src Source
	// first is the layout the negotiating session took, and known the
	// latest constraints a session of the source named, which the dmabuf
	// layouts of the source come from; cs is the capturing session, nil
	// until the first frame.
	first shmParams
	mu    sync.Mutex
	known constraints
	cs    *copySession
}

// sessionFrames are src's frames through a session that paints no pointer:
// the session is the source's one, which its Streams share whatever each asks
// of the pointer.
func (c *Client) sessionFrames(src Source) (*sessionStream, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cs, err := c.openSession(src, CursorHidden, Screencast)
	if err != nil {
		return nil, err
	}
	known := cs.state.current
	first, err := sessionLayout(known)
	if err := errors.Join(err, cs.destroy()); err != nil {
		return nil, err
	}
	return &sessionStream{c: c, src: src, first: first, known: known}, nil
}

func sessionLayout(k constraints) (shmParams, error) {
	format, stride, err := k.layout()
	if err != nil {
		return shmParams{}, err
	}
	return shmParams{width: k.width, height: k.height, stride: stride, format: format}, nil
}

func (f *sessionStream) open() error {
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	cs, err := f.c.openSession(f.src, CursorHidden, Screencast)
	if err != nil {
		return err
	}
	f.cs = cs
	f.mu.Lock()
	f.known = cs.state.current
	f.mu.Unlock()
	return nil
}

// DmabufFormats are the dmabuf layouts the session's constraints take: the
// ones a zero-copy session on the same source is offered. They are read off
// the constraints the capture kept, since a session's are only safe to read
// while it is not waiting on the compositor.
func (f *sessionStream) DmabufFormats() ([]DmabufFormat, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.known.dmabufFormats()
}

func (f *sessionStream) next(wait frameWait, buf *shmBuffer, fs *frameState) (bool, error) {
	if f.cs == nil {
		if err := f.open(); err != nil {
			return false, err
		}
		if k := f.cs.state.current; k.width != buf.width || k.height != buf.height {
			return false, fmt.Errorf("%w: the source is %dx%d since the stream opened", ErrReconfigured, k.width, k.height)
		}
	}
	if err := f.cs.captureFrame(wait, buf.wl, buf.wlWidth, buf.wlHeight, fs); err != nil {
		return false, err
	}
	if !fs.finished() && !f.cs.state.stopped {
		if err := f.pause(); err != nil {
			return false, err
		}
		return false, errInterrupted
	}
	err := f.cs.verdict(fs)
	if err == nil || errors.Is(err, ErrSessionStopped) {
		return false, err
	}
	if k := f.cs.state.current; k.width != buf.width || k.height != buf.height {
		return false, fmt.Errorf("%w: %w", ErrReconfigured, err)
	}
	return false, err
}

func (f *sessionStream) layout() (shmParams, error) {
	if f.cs == nil {
		return f.first, nil
	}
	return sessionLayout(f.cs.state.current)
}

func (f *sessionStream) pause() error {
	if f.cs == nil {
		return nil
	}
	f.c.mu.Lock()
	defer f.c.mu.Unlock()
	err := f.cs.destroy()
	f.cs = nil
	return errors.Join(err, f.c.roundtrip())
}

func (f *sessionStream) destroy() error {
	if f.cs == nil {
		return nil
	}
	return f.cs.destroy()
}

func (*sessionStream) shared() bool { return true }

// screencopyStream is streamFrames over wlr-screencopy, of an output or
// the region of it when one is set: one frame request per frame, the
// first copied at once, every later one with copy_with_damage.
type screencopyStream struct {
	c      *Client
	output Output
	region *image.Rectangle
	cursor CursorMode
	// params is the shm layout the compositor advertised last; fresh is
	// whether the next copy takes the frame at once.
	params shmParams
	fresh  bool
}

// screencopyFrames reads the layout the frames take from a frame
// request it then drops, without copying.
func (c *Client) screencopyFrames(o Output, region *image.Rectangle, cursor CursorMode) (*screencopyStream, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	st, frame, err := c.startScreencopy(o, region, cursor)
	if err != nil {
		return nil, err
	}
	err = c.awaitAdvertised(frameWait{client: c}, st)
	_ = frame.Destroy()
	if err != nil {
		return nil, err
	}
	if st.shm == nil {
		return nil, errNoBuffer
	}
	return &screencopyStream{c: c, output: o, region: region, cursor: cursor, params: *st.shm, fresh: true}, nil
}

func (f *screencopyStream) next(wait frameWait, buf *shmBuffer, fs *frameState) (bool, error) {
	st, frame, err := f.c.startScreencopy(f.output, f.region, f.cursor)
	if err != nil {
		return false, err
	}
	defer func() { _ = frame.Destroy() }()
	if err := f.c.awaitAdvertised(wait, st); err != nil {
		return false, f.c.screencopyFailed(f.output, err)
	}
	if st.shm == nil {
		return false, errNoBuffer
	}
	if *st.shm != f.params {
		f.params, f.fresh = *st.shm, true
		return false, fmt.Errorf("%w: the frames now take a %dx%d buffer", ErrReconfigured, st.shm.width, st.shm.height)
	}
	if err := f.c.copyIntoAs(wait, frame, st, buf.wl, !f.fresh && f.c.scVersion >= 2); err != nil {
		f.fresh = true
		return false, f.c.screencopyFailed(f.output, err)
	}
	f.fresh = false
	fs.reset()
	fs.info.Damage = append(fs.info.Damage, st.damage...)
	fs.ready = true
	return st.flags&screencopyYInvert != 0, nil
}

func (f *screencopyStream) layout() (shmParams, error) { return f.params, nil }

// pause has the next copy take the frame at once: the output changed
// unseen meanwhile.
func (f *screencopyStream) pause() error {
	f.fresh = true
	return nil
}

func (*screencopyStream) destroy() error { return nil }

func (*screencopyStream) shared() bool { return false }
