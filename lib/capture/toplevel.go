package capture

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/wlr"
)

// Toplevel is one window as ext-foreign-toplevel-list reports it. The
// list carries no focus or activation state, so the caller decides
// which toplevel to capture (typically by matching the compositor's
// active window on AppID and Title).
type Toplevel struct {
	// Title and AppID are the window's latest title and app id.
	Title, AppID string
	// Identifier is the compositor's stable identifier for the
	// window, unique for its lifetime.
	Identifier string

	handle *wlr.ForeignToplevelHandleV1
}

// toplevelState tracks one handle as its metadata arrives.
type toplevelState struct {
	tl     Toplevel
	client *Client
}

// HandleForeignToplevelListV1Toplevel implements the list's toplevel
// handler: start tracking a new handle.
func (c *Client) HandleForeignToplevelListV1Toplevel(ev wlr.ForeignToplevelListV1ToplevelEvent) {
	if ev.Toplevel == nil {
		return
	}
	st := &toplevelState{tl: Toplevel{handle: ev.Toplevel}, client: c}
	ev.Toplevel.AddTitleHandler(st)
	ev.Toplevel.AddAppIdHandler(st)
	ev.Toplevel.AddIdentifierHandler(st)
	ev.Toplevel.AddClosedHandler(st)
	c.toplevels = append(c.toplevels, st)
}

// HandleForeignToplevelHandleV1Title implements the title handler.
func (s *toplevelState) HandleForeignToplevelHandleV1Title(ev wlr.ForeignToplevelHandleV1TitleEvent) {
	s.tl.Title = ev.Title
}

// HandleForeignToplevelHandleV1AppId implements the app_id handler.
func (s *toplevelState) HandleForeignToplevelHandleV1AppId(ev wlr.ForeignToplevelHandleV1AppIdEvent) {
	s.tl.AppID = ev.AppId
}

// HandleForeignToplevelHandleV1Identifier implements the identifier
// handler.
func (s *toplevelState) HandleForeignToplevelHandleV1Identifier(ev wlr.ForeignToplevelHandleV1IdentifierEvent) {
	s.tl.Identifier = ev.Identifier
}

// HandleForeignToplevelHandleV1Closed implements the closed handler:
// the window is gone, so it leaves the list and its handle is freed.
func (s *toplevelState) HandleForeignToplevelHandleV1Closed(wlr.ForeignToplevelHandleV1ClosedEvent) {
	c := s.client
	if i := slices.Index(c.toplevels, s); i >= 0 {
		c.toplevels = slices.Delete(c.toplevels, i, i+1)
	}
	_ = s.tl.handle.Destroy()
}

// Toplevels lists the windows the compositor currently advertises, in
// arrival order, after a roundtrip that brings the list up to date.
func (c *Client) Toplevels() ([]Toplevel, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.usable(); err != nil {
		return nil, err
	}
	if c.toplevelList == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, ifaceToplevelList)
	}
	if err := c.roundtrip(); err != nil {
		return nil, err
	}
	out := make([]Toplevel, len(c.toplevels))
	for i, t := range c.toplevels {
		out[i] = t.tl
	}
	return out, nil
}

// toplevelIdentified finds the window with the ext-foreign-toplevel
// identifier on c.
func toplevelIdentified(c *Client, identifier string) (Toplevel, error) {
	list, err := c.Toplevels()
	if err != nil {
		return Toplevel{}, err
	}
	i := slices.IndexFunc(list, func(t Toplevel) bool { return t.Identifier == identifier })
	if i < 0 {
		return Toplevel{}, fmt.Errorf("capture: window %q not found", identifier)
	}
	return list[i], nil
}

// CaptureToplevel copies one frame of a window through
// ext-image-copy-capture: a capture source from the toplevel handle, a
// session whose constraints size the shm buffer, and one frame.
//
// It must not overlap a DmabufSession on the same window: on this
// Client that is ErrToplevelBusy; on another Client or in another
// process, which this one cannot see, wlroots compositors (sway) copy
// the frame only once the window's content next changes, so the call
// blocks until then.
func (c *Client) CaptureToplevel(t Toplevel, opts Options) (*Frame, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.captureSourceOnce(t, opts)
}

// imageSource implements Source: a foreign-toplevel capture source on
// the window's handle, claiming the window for the session's lifetime
// (ErrToplevelBusy).
func (t Toplevel) imageSource(c *Client) (*wlr.ImageCaptureSourceV1, func(), error) {
	if c.copyCapture == nil || c.toplevelSrc == nil {
		return nil, nil, fmt.Errorf("%w: %s + %s", ErrUnsupported, ifaceCopyCapture, ifaceToplevelSrc)
	}
	if t.handle == nil {
		return nil, nil, fmt.Errorf("capture: toplevel %q is not from this client", t.Title)
	}
	// A closed window's handle is destroyed; sending a request against
	// it would be a protocol error that kills the connection.
	if !slices.ContainsFunc(c.toplevels, func(s *toplevelState) bool { return s.tl.handle == t.handle }) {
		return nil, nil, fmt.Errorf("%w: the window %q closed", ErrFailed, t.Title)
	}
	if _, busy := c.sessionToplevels[t.handle]; busy {
		return nil, nil, fmt.Errorf("%w: %q", ErrToplevelBusy, t.Title)
	}
	source, err := c.toplevelSrc.CreateSource(t.handle)
	if err != nil {
		return nil, nil, fmt.Errorf("capture: toplevel %q source: %w", t.Title, err)
	}
	c.sessionToplevels[t.handle] = struct{}{}
	return source, func() { delete(c.sessionToplevels, t.handle) }, nil
}

// maxOneShotResizes is how many times a one-shot capture follows its
// source to new buffer constraints before it gives up: a window under a
// continuous drag may change size on every frame.
const maxOneShotResizes = 3

// captureSourceOnce opens a session on src, negotiates, and copies one
// frame into a fresh shm buffer. A frame the compositor fails because
// the source changed size, having sent the new constraints, is copied
// again into a buffer of the new size, up to maxOneShotResizes times;
// past that it is ErrReconfigured.
func (c *Client) captureSourceOnce(src Source, opts Options) (_ *Frame, err error) {
	cs, err := c.openSession(src, opts.Cursor, opts.Intent)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, cs.destroy()) }()
	for range maxOneShotResizes + 1 {
		gen := cs.state.generation
		out, fs, err := c.copyOnce(cs)
		switch {
		case err != nil:
			return nil, err
		case out != nil:
			return out, nil
		case cs.state.stopped || fs.reason != failureBufferConstraints || cs.state.generation == gen:
			return nil, cs.verdict(fs)
		}
	}
	k := cs.state.current
	return nil, fmt.Errorf("%w: the source changed size on each of %d frames, last to %dx%d", ErrReconfigured, maxOneShotResizes+1, k.width, k.height)
}

// copyOnce copies one frame of cs into a fresh shm buffer laid out by the
// session's current constraints: the frame when it is ready, else nil and
// the failed frame's events.
func (c *Client) copyOnce(cs *copySession) (*Frame, *frameState, error) {
	k := cs.state.current
	format, stride, err := k.layout()
	if err != nil {
		return nil, nil, err
	}
	buf, err := newShmBuffer(c.shm, k.width, k.height, stride, format)
	if err != nil {
		return nil, nil, err
	}
	defer buf.release()
	fs := &frameState{}
	if err := cs.captureFrame(frameWait{client: c}, buf.wl, buf.wlWidth, buf.wlHeight, fs); err != nil {
		return nil, nil, err
	}
	if !fs.ready {
		return nil, fs, nil
	}
	out := buf.frame()
	out.Transform = fs.info.Transform
	out.Damage = fs.info.Damage
	return out, fs, nil
}

// CaptureOutputOnce copies one frame of a whole output through
// ext-image-copy-capture - the compositor-neutral alternative to
// CaptureOutput for compositors without wlr-screencopy.
func (c *Client) CaptureOutputOnce(o Output, opts Options) (*Frame, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.captureSourceOnce(o, opts)
}
