package capture

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/dmabufwl"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"
)

// DmabufFormat is a dmabuf layout the compositor takes capture frames
// in - an output's screencopy frames (Client.DmabufFormat) or a capture
// session's (DmabufSession.Formats): a DRM fourcc and the buffer size.
type DmabufFormat struct {
	Fourcc        fourcc.Format
	Width, Height int
	// Modifiers are the explicit modifiers the compositor imports
	// Fourcc in, in its preference order: allocate in one of them.
	Modifiers []fourcc.Modifier
	// Device is the dev_t of the DRM device the compositor wants the
	// buffer allocated on (gpu.OpenNode).
	Device uint64
}

// DmabufBuffer is an imported dmabuf, ready to receive screencopy and
// capture session frames.
type DmabufBuffer struct {
	wl     *wl.Buffer
	client *Client
	// Attrs is the imported description.
	Attrs dmabuf.Buffer
}

// ErrDmabufRejected reports that the compositor refused a dmabuf
// import (the params failed event): the format, modifier, or device
// does not suit it.
var ErrDmabufRejected = errors.New("capture: the compositor rejected the dmabuf import")

// probeTarget is what a dmabuf probe answers for: an output, whole (a zero
// region) or a region of it.
type probeTarget struct {
	output *wl.Output
	region image.Rectangle
}

// dmabufProbe caches one target's probe result: the offered format, or
// the fact that none is offered.
type dmabufProbe struct {
	format  DmabufFormat
	offered bool
}

// DmabufFormat reports the dmabuf layout the compositor offers for the
// output's screencopy frames (wlr-screencopy v3's linux_dmabuf event),
// with the modifiers and device its linux-dmabuf v4 default feedback
// names, probing once per output with a frame that is never copied and
// caching the answer (the format is stable per output). ErrUnsupported
// means the compositor offers only shm here, lacks linux-dmabuf v4
// feedback or screencopy v3, or imports the format in no explicit
// modifier - stay on the shm path.
func (c *Client) DmabufFormat(o Output, cursor CursorMode) (DmabufFormat, error) {
	return c.dmabufFormat(o, nil, cursor)
}

// DmabufRegionFormat is DmabufFormat for the frames of a region of the
// output, in its logical coordinates: the size is the region's in buffer
// pixels. Whether a compositor takes a region's frames in a dmabuf is its
// own to say, so each region is asked: ErrUnsupported stays on the shm path.
func (c *Client) DmabufRegionFormat(o Output, region image.Rectangle, cursor CursorMode) (DmabufFormat, error) {
	if region.Empty() {
		return DmabufFormat{}, fmt.Errorf("capture: empty region %v", region)
	}
	return c.dmabufFormat(o, &region, cursor)
}

// dmabufFormat probes the output, or the region of it when one is given.
func (c *Client) dmabufFormat(o Output, region *image.Rectangle, cursor CursorMode) (DmabufFormat, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dmabuf == nil {
		return DmabufFormat{}, fmt.Errorf("%w: %s", ErrUnsupported, wlr.DmabufInterface)
	}
	if c.screencopy != nil && c.scVersion < 3 {
		return DmabufFormat{}, fmt.Errorf("%w: %s v3 (linux_dmabuf event)", ErrUnsupported, ifaceScreencopy)
	}
	target := probeTarget{output: o.wl}
	if region != nil {
		target.region = *region
	}
	if p, ok := c.dmabufProbe[target]; ok {
		if !p.offered {
			return DmabufFormat{}, fmt.Errorf("%w: no dmabuf format for output %q", ErrUnsupported, o.Name)
		}
		return p.format, nil
	}
	st, frame, err := c.startScreencopy(o, region, cursor)
	if err != nil {
		return DmabufFormat{}, err
	}
	err = c.awaitAdvertised(frameWait{client: c}, st)
	_ = frame.Destroy()
	if err != nil {
		// A failed probe is transient: do not cache it.
		return DmabufFormat{}, err
	}
	p := dmabufProbe{offered: st.dmabuf != nil}
	if p.offered {
		p.format = *st.dmabuf
		fb, err := c.dmabufFeedback()
		if err != nil {
			return DmabufFormat{}, err
		}
		p.format.Device = fb.Device
		p.format.Modifiers = slices.Clone(fb.Modifiers[p.format.Fourcc])
		if len(p.format.Modifiers) == 0 {
			return DmabufFormat{}, fmt.Errorf("%w: the compositor imports DRM format %s in no explicit modifier", ErrUnsupported, p.format.Fourcc)
		}
	}
	c.dmabufProbe[target] = p
	if !p.offered {
		return DmabufFormat{}, fmt.Errorf("%w: no dmabuf format for output %q", ErrUnsupported, o.Name)
	}
	return p.format, nil
}

// dmabufFeedback is the compositor's linux-dmabuf default feedback,
// read once: a compositor whose linux-dmabuf predates feedback (v4)
// names no modifiers or device, which is ErrUnsupported, not a guess.
func (c *Client) dmabufFeedback() (dmabufwl.Feedback, error) {
	if c.feedback != nil {
		return *c.feedback, nil
	}
	fb, err := dmabufwl.DefaultFeedback(c.dmabuf, c.dmabufVersion, c.roundtrip)
	if err != nil {
		return dmabufwl.Feedback{}, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	c.feedback = &fb
	return fb, nil
}

// paramsState records a zwp_linux_buffer_params_v1 import's verdict:
// the created buffer or the failure.
type paramsState struct {
	buf    *wlr.Buffer
	failed bool
}

// HandleZwpBufferParamsV1Created takes the imported buffer.
func (p *paramsState) HandleZwpBufferParamsV1Created(ev wlr.ZwpBufferParamsV1CreatedEvent) {
	p.buf = ev.Buffer
}

// HandleZwpBufferParamsV1Failed implements the failed handler.
func (p *paramsState) HandleZwpBufferParamsV1Failed(wlr.ZwpBufferParamsV1FailedEvent) {
	p.failed = true
}

// ImportDmabuf imports a caller-allocated dmabuf as a wl_buffer and
// waits one roundtrip for the compositor's verdict. The import uses
// the asynchronous create, whose failure is an event: a rejected
// import surfaces here as ErrDmabufRejected with the connection intact,
// where create_immed's failure is a fatal protocol error.
func (c *Client) ImportDmabuf(d dmabuf.Buffer) (*DmabufBuffer, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.usable(); err != nil {
		return nil, err
	}
	if c.dmabuf == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, wlr.DmabufInterface)
	}
	params, err := dmabufwl.Params(c.dmabuf, d)
	if err != nil {
		return nil, fmt.Errorf("capture: %w", err)
	}
	defer func() { _ = params.Destroy() }()
	st := &paramsState{}
	params.AddCreatedHandler(st)
	params.AddFailedHandler(st)
	size, err := int32s(d.Width, d.Height)
	if err != nil {
		return nil, fmt.Errorf("capture: dmabuf %dx%d: %w", d.Width, d.Height, err)
	}
	if err := params.Create(size[0], size[1], uint32(d.Format), 0); err != nil {
		return nil, fmt.Errorf("capture: dmabuf create: %w", err)
	}
	if err := c.roundtrip(); err != nil {
		return nil, err
	}
	switch {
	case st.failed:
		return nil, ErrDmabufRejected
	case st.buf == nil:
		return nil, fmt.Errorf("capture: the compositor answered a %dx%d dmabuf import with neither created nor failed", d.Width, d.Height)
	}
	return &DmabufBuffer{wl: st.buf, client: c, Attrs: d}, nil
}

// Destroy releases the compositor-side buffer. The caller's plane fds
// are untouched.
func (b *DmabufBuffer) Destroy() {
	b.client.mu.Lock()
	defer b.client.mu.Unlock()
	if b.wl != nil && !b.client.closed {
		_ = b.wl.Destroy()
	}
	b.wl = nil
}

// DmabufCapture copies a source's frames into dmabufs the caller
// imports on its Client: a DmabufSession, or a ScreencopySession where
// ext-image-copy cannot capture the source. Its first frame is copied at
// once; every later Capture waits until the source changes. Close wakes
// a waiting Capture, from any goroutine.
type DmabufCapture interface {
	Formats() ([]DmabufFormat, error)
	Capture(buf *DmabufBuffer) (FrameInfo, error)
	Close() error
}

// OpenOutputDmabufCapture opens the capture of a whole output into
// dmabufs: an ext-image-copy session where the compositor offers one,
// else wlr-screencopy.
func (c *Client) OpenOutputDmabufCapture(o Output, cursor CursorMode) (DmabufCapture, error) {
	if c.HasOutputCapture() {
		return asCapture(c.OpenDmabufSession(o, cursor))
	}
	return asCapture(c.openScreencopySession(o, nil, cursor))
}

// asCapture is an opened capture as a DmabufCapture, nil with its error.
func asCapture[T DmabufCapture](s T, err error) (DmabufCapture, error) {
	if err != nil {
		return nil, err
	}
	return s, nil
}

// OpenRegionDmabufCapture opens the capture of a region of an output, in
// its logical coordinates, into dmabufs through wlr-screencopy, the one
// protocol that copies a region.
func (c *Client) OpenRegionDmabufCapture(o Output, region image.Rectangle, cursor CursorMode) (DmabufCapture, error) {
	if region.Empty() {
		return nil, fmt.Errorf("capture: empty region %v", region)
	}
	return asCapture(c.openScreencopySession(o, &region, cursor))
}

// ScreencopySession is a DmabufCapture over wlr-screencopy, of an output
// or of the region of it when one is set. Its frames after the first are
// copied with copy_with_damage (screencopy v2+), which waits until the
// output changes and reports what did; on screencopy v1 every frame is
// copied at once. It holds no claim of the source (see claims.go): a session
// of its own is one frame request per frame, whose first copy lands at once,
// so a second stream of the output or the region may open one too.
type ScreencopySession struct {
	client *Client
	output Output
	region *image.Rectangle
	cursor CursorMode
	// format is the dmabuf layout the frames take now; fresh is whether
	// the next frame is the session's first, copied at once.
	format  DmabufFormat
	fresh   bool
	closing atomic.Bool
}

func (c *Client) openScreencopySession(o Output, region *image.Rectangle, cursor CursorMode) (*ScreencopySession, error) {
	format, err := c.dmabufFormat(o, region, cursor)
	if err != nil {
		return nil, err
	}
	return &ScreencopySession{client: c, output: o, region: region, cursor: cursor, format: format, fresh: true}, nil
}

// Formats is the one dmabuf layout the frames take now: it changes when
// Capture reports ErrReconfigured.
func (s *ScreencopySession) Formats() ([]DmabufFormat, error) {
	s.client.mu.Lock()
	defer s.client.mu.Unlock()
	if err := s.usable(); err != nil {
		return nil, err
	}
	f := s.format
	f.Modifiers = slices.Clone(f.Modifiers)
	return []DmabufFormat{f}, nil
}

func (s *ScreencopySession) usable() error {
	if s.closing.Load() {
		return fmt.Errorf("%w: the screencopy session is closed", ErrClosed)
	}
	return s.client.usable()
}

// Capture copies the next frame into buf, an import of a dmabuf in
// Formats, and reports what changed. ErrReconfigured means the output
// changed mode and the frames take another size, ErrSessionStopped that
// the output went away, ErrFailed that the compositor refused the copy,
// and ErrClosed that Close ended the wait.
func (s *ScreencopySession) Capture(buf *DmabufBuffer) (FrameInfo, error) {
	c := s.client
	if buf == nil || buf.client != c {
		return FrameInfo{}, errors.New("capture: the dmabuf buffer is not from the session's client")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := s.usable(); err != nil {
		return FrameInfo{}, err
	}
	if buf.wl == nil {
		return FrameInfo{}, errors.New("capture: the dmabuf buffer was destroyed")
	}
	st, frame, err := c.startScreencopy(s.output, s.region, s.cursor)
	if err != nil {
		return FrameInfo{}, err
	}
	defer func() { _ = frame.Destroy() }()
	wait := frameWait{client: c, yield: true, quit: &s.closing}
	if err := c.awaitAdvertised(wait, st); err != nil {
		return FrameInfo{}, c.screencopyFailed(s.output, err)
	}
	if st.dmabuf == nil {
		return FrameInfo{}, fmt.Errorf("%w: the compositor no longer offers output %q's frames in a dmabuf", ErrFailed, s.output.Name)
	}
	if st.dmabuf.Width != s.format.Width || st.dmabuf.Height != s.format.Height {
		s.resized(st.dmabuf.Width, st.dmabuf.Height)
		return FrameInfo{}, fmt.Errorf("%w: the frames now take %dx%d buffers", ErrReconfigured, st.dmabuf.Width, st.dmabuf.Height)
	}
	if buf.Attrs.Width != s.format.Width || buf.Attrs.Height != s.format.Height {
		return FrameInfo{}, fmt.Errorf("capture: a %dx%d dmabuf does not fit the %dx%d frames; allocate against Formats", buf.Attrs.Width, buf.Attrs.Height, s.format.Width, s.format.Height)
	}
	if err := c.copyIntoAs(wait, frame, st, buf.wl, !s.fresh && c.scVersion >= 2); err != nil {
		s.fresh = true
		return FrameInfo{}, c.screencopyFailed(s.output, err)
	}
	s.fresh = false
	return FrameInfo{Damage: st.damage}, nil
}

// resized takes the frames' new size, for this session and for the
// client's later probes of the target.
func (s *ScreencopySession) resized(width, height int) {
	s.format.Width, s.format.Height = width, height
	target := probeTarget{output: s.output.wl}
	if s.region != nil {
		target.region = *s.region
	}
	s.client.dmabufProbe[target] = dmabufProbe{format: s.format, offered: true}
}

// Close ends the session, waking a Capture waiting for the output to
// change. The imported buffers stay the caller's to destroy. Closing
// twice is a no-op.
func (s *ScreencopySession) Close() error {
	if s.closing.Swap(true) {
		return nil
	}
	if _, err := s.client.display.Sync(); err != nil {
		return fmt.Errorf("capture: wake the screencopy session's capture: %w", err)
	}
	return nil
}
