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
}

// Frame copies the pixels out into a standalone Frame.
func (f *StreamFrame) Frame() (*Frame, error) {
	f.stream.memMu.RLock()
	defer f.stream.memMu.RUnlock()
	if f.stream.unmapped || f.buf.data == nil {
		return nil, ErrClosed
	}
	out := f.buf.frame()
	out.YInvert = f.yInvert
	out.Transform = f.Transform
	out.Damage = slices.Clone(f.Damage)
	return out, nil
}

// Stream is a consumer's handle on the continuous capture of one source.
// The Streams of a source open in a process share one capture whatever
// they ask of the pointer — the capture is the compositor's one session
// on a source, which a still window's frame goes to alone — and it
// runs on its own connection and goroutine from the first Latest on,
// before which it holds nothing open on the source: an output, a window
// or the cast target through an ext-image-copy-capture session, or an
// output or a region of one through wlr-screencopy where that is the
// protocol that can. Either way a frame's capture completes only when
// the source changed, so a static screen costs no copies at all, and a
// Stream that joins a running capture starts from its latest frame: a
// wlroots compositor (sway) gives a session that joins another on the
// same window no frame until the window changes, which is what one
// capture per source avoids. A source that resizes gets a ring of its
// new size, which Info then reports. Consumers poll Latest and copy the
// newest frame out. Err says why the capture ended
// on its own: ErrSessionStopped, ErrFailed after repeated refusals, or a
// dispatch failure.
type Stream struct {
	*streamCapture
	closed atomic.Bool
	// painter paints the pointer this stream asked for over the frames it
	// reads (Paint), nil for a stream that carries the pointer beside its
	// frames or hides it.
	painter *pointerPainter
}

// streamCapture is the capture the Streams of one source share; refs
// counts them, under openStreams.mu.
type streamCapture struct {
	captureLoop
	source streamSource
	// key is the source's claim, which the Streams of it join under, and
	// cursor whether its frames carry the pointer the first Stream of it
	// asked for.
	key    claimKey
	cursor bool
	frames streamFrames
	start  sync.Once
	// claiming is whether the loop a first Latest or Read starts is the
	// capture, which claims the source from its first frame; the loop a
	// Close of a capture that never started runs claims nothing.
	claiming atomic.Bool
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
	destroy() error
}

// streamSource is what a capture captures, on which compositor socket:
// the key its Streams share it under.
type streamSource struct {
	socket string
	kind   streamKind
	name   string
	region image.Rectangle
	cursor bool
}

type streamKind uint8

const (
	streamOutput streamKind = iota
	streamRegion
	streamToplevel
	streamDynamic
)

// OpenOutputStream starts continuous capture of the output with the
// given connector name, painting the cursor when cursor is set: through
// ext-image-copy where the compositor offers it, else wlr-screencopy.
func OpenOutputStream(outputName string, cursor bool) (*Stream, error) {
	return openStream(streamSource{kind: streamOutput, name: outputName, cursor: cursor}, func(c *Client) (streamFrames, StreamInfo, error) {
		o, err := outputNamed(c, outputName)
		if err != nil {
			return nil, StreamInfo{}, err
		}
		info := StreamInfo{RefreshMHz: o.RefreshMHz, Transform: o.Transform}
		if !c.HasOutputCapture() {
			f, err := c.screencopyFrames(o, nil, cursor)
			return f, info, err
		}
		f, err := c.sessionFrames(o, cursor)
		return f, info, err
	})
}

// OpenRegionStream starts continuous capture of a region of the output,
// in its logical coordinates, through wlr-screencopy.
func OpenRegionStream(outputName string, region image.Rectangle, cursor bool) (*Stream, error) {
	if region.Empty() {
		return nil, fmt.Errorf("capture: empty region %v", region)
	}
	return openStream(streamSource{kind: streamRegion, name: outputName, region: region, cursor: cursor}, func(c *Client) (streamFrames, StreamInfo, error) {
		o, err := outputNamed(c, outputName)
		if err != nil {
			return nil, StreamInfo{}, err
		}
		f, err := c.screencopyFrames(o, &region, cursor)
		return f, StreamInfo{RefreshMHz: o.RefreshMHz, Transform: o.Transform}, err
	})
}

// OpenToplevelStream starts continuous capture of the window with the
// given ext-foreign-toplevel identifier.
func OpenToplevelStream(identifier string, cursor bool) (*Stream, error) {
	return openStream(streamSource{kind: streamToplevel, name: identifier, cursor: cursor}, func(c *Client) (streamFrames, StreamInfo, error) {
		t, err := toplevelIdentified(c, identifier)
		if err != nil {
			return nil, StreamInfo{}, err
		}
		f, err := c.sessionFrames(t, cursor)
		return f, StreamInfo{}, err
	})
}

// OpenDynamicStream starts continuous capture of the compositor's cast
// target, following it to whatever it points at.
func OpenDynamicStream(cursor bool) (*Stream, error) {
	return openStream(streamSource{kind: streamDynamic, cursor: cursor}, func(c *Client) (streamFrames, StreamInfo, error) {
		f, err := c.sessionFrames(Dynamic{}, cursor)
		return f, StreamInfo{}, err
	})
}

// openStream is a Stream on the running shared capture of src on the
// compositor WAYLAND_DISPLAY names, or on a new one, which opens the source's
// frames with open on a connection of its own. It returns once Info is known;
// nothing is captured until the first Latest.
func openStream(src streamSource, open func(*Client) (streamFrames, StreamInfo, error)) (*Stream, error) {
	socket, err := wl.SocketPath("")
	if err != nil {
		return nil, fmt.Errorf("capture: connect: %w", err)
	}
	src.socket = socket
	key := src.claimKey()
	if s := claims.join(key); s != nil {
		return s, nil
	}
	sc, err := newStreamCapture(src, open)
	if err != nil {
		return nil, err
	}
	s := claims.adopt(key, sc)
	if s.streamCapture != sc {
		// Another stream opened the source's capture meanwhile: this one is
		// on the winner, and the session just opened is not needed.
		_ = sc.close()
	}
	return s, nil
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
	s := &streamCapture{captureLoop: newCaptureLoop(client), source: src, key: src.claimKey(), cursor: src.cursor, frames: frames, info: info, latest: -1, slots: make([]streamSlot, streamRing)}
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

// CursorPainted is whether the capture's frames carry the pointer: the first
// Stream of the source asked for it. A stream that paints the pointer itself
// (Paint) does so only over frames a capture without it sends.
func (s *Stream) CursorPainted() bool { return s.cursor }

// Paint has the stream paint ptr over the frames it reads, in the buffer it
// reads them into: the pointer is the stream's, so the streams of one source
// each show the pointer they asked for over the one capture they share, which
// paints at most the pointer its first stream asked for. nil paints none.
func (s *Stream) Paint(ptr Pointer) {
	if ptr == nil {
		s.painter = nil
		return
	}
	s.painter = newPointerPainter(ptr)
}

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
// starts the capture.
func (s *streamCapture) Latest(dst *StreamFrame) bool {
	s.startCapture()
	s.pubMu.Lock()
	defer s.pubMu.Unlock()
	return s.latestLocked(dst)
}

// Read copies the most recent published frame upright, in Stride-byte rows,
// into dst and describes it in f as Latest does, painting the stream's pointer
// over it (Paint). Into a dst whose first byte a Read filled before, it copies
// only what changed since; a frame of a new size, a dst it never filled and
// one it forgot (ForgetBuffers) get the whole frame. It returns the bytes
// copied, and false before the first frame, once the stream is closed, or
// when dst is too short for the frame. The first call starts the capture.
func (s *Stream) Read(dst []byte, f *StreamFrame) (int, bool) {
	s.startCapture()
	_, n, ok := s.fill(dst, f, s.painter)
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

// startCapture starts the capture loop, which claims the source.
func (s *streamCapture) startCapture() {
	s.claiming.Store(true)
	s.start.Do(func() { go s.run() })
}

// Close ends the Stream. The last of a source's Streams stops the capture
// goroutine, waits for it, and drops the connection and the ring; frames
// already handed out read nothing afterwards. Closing twice is a no-op.
func (s *Stream) Close() error {
	if s.closed.Swap(true) {
		return nil
	}
	if !claims.release(s.streamCapture) {
		return nil
	}
	return s.close()
}

func (s *streamCapture) close() error {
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
// into it, publish it when ready, until the source goes away or Close.
func (s *streamCapture) run() {
	defer close(s.done)
	defer func() { _ = s.frames.destroy() }()
	// The capture is the source's one session from its first frame on, which
	// a still source sends only to a session alone on it: a stream that holds
	// the source zero-copy gives the claim up first, and fills its buffers
	// from this capture instead.
	if s.claiming.Load() {
		if revoked := claims.claimShared(s.key); revoked != nil {
			if err := revoked.revoke(); err != nil {
				s.fail(fmt.Errorf("capture: revoke the zero-copy session of %s: %w", s.key, err))
				return
			}
		}
	}
	var seq uint64
	slot, failures := 0, 0
	wait := s.wait()
	for !s.stopping.Load() {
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

// publish makes the frame just captured into slot the latest, numbered
// seq.
func (s *streamCapture) publish(slot int, seq uint64, yInvert bool) {
	s.pubMu.Lock()
	s.slots[slot].seq, s.slots[slot].yInvert = seq, yInvert
	s.latest = slot
	s.reads.changed(s.slots[slot].events.info.Damage)
	s.pubMu.Unlock()
}

// sessionStream is streamFrames over an ext-image-copy session on src.
// The session that negotiates the stream's first layout is closed again,
// and the one that captures opens with the first frame: a session held
// open while nothing reads it would claim the source (a window takes one
// session at a time on wlroots compositors) and cost the compositor its
// damage tracking for nothing.
type sessionStream struct {
	c      *Client
	src    Source
	cursor bool
	// first is the layout the negotiating session took, and known the
	// latest constraints a session of the source named, which the dmabuf
	// layouts of the source come from; cs is the capturing session, nil
	// until the first frame.
	first shmParams
	mu    sync.Mutex
	known constraints
	cs    *copySession
}

func (c *Client) sessionFrames(src Source, cursor bool) (*sessionStream, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cs, err := c.openSession(src, cursor, Screencast)
	if err != nil {
		return nil, err
	}
	known := cs.state.current
	first, err := sessionLayout(known)
	if err := errors.Join(err, cs.destroy()); err != nil {
		return nil, err
	}
	return &sessionStream{c: c, src: src, cursor: cursor, first: first, known: known}, nil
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
	cs, err := f.c.openSession(f.src, f.cursor, Screencast)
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

func (f *sessionStream) destroy() error {
	if f.cs == nil {
		return nil
	}
	return f.cs.destroy()
}

// screencopyStream is streamFrames over wlr-screencopy, of an output or
// the region of it when one is set: one frame request per frame, the
// first copied at once, every later one with copy_with_damage.
type screencopyStream struct {
	c      *Client
	output Output
	region *image.Rectangle
	cursor bool
	// params is the shm layout the compositor advertised last; fresh is
	// whether the next copy takes the frame at once.
	params shmParams
	fresh  bool
}

// screencopyFrames reads the layout the frames take from a frame
// request it then drops, without copying.
func (c *Client) screencopyFrames(o Output, region *image.Rectangle, cursor bool) (*screencopyStream, error) {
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
		return false, f.c.screencopyFailed(f.output, err)
	}
	f.fresh = false
	fs.reset()
	fs.info.Damage = append(fs.info.Damage, st.damage...)
	fs.ready = true
	return st.flags&screencopyYInvert != 0, nil
}

func (f *screencopyStream) layout() (shmParams, error) { return f.params, nil }

func (*screencopyStream) destroy() error { return nil }
