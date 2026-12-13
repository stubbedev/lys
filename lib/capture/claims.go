package capture

import (
	"errors"
	"fmt"
	"sync"
)

// A wlroots compositor renders a window's capture source only when the
// window's content changes, and the damage a source's first session enables
// is the only damage a still source ever has: only the first session on a
// source gets a frame from it, and a session that joins waits for the source
// to change (types/ext_image_capture_source_v1/scene.c and
// types/wlr_ext_image_copy_capture_v1.c). So every capture of a source goes
// through one claim per (socket, source) in this package:
//
//   - an exclusive claim is a DmabufSession: one stream's zero-copy capture,
//     held while nothing else captures the source;
//   - a shared claim is the source's shared-memory capture, which the
//     Streams of the source share. Opening one takes no claim: a Stream holds
//     nothing open on the source until its first frame is asked for, and the
//     claim is the capture's from then on, until nothing reads it any more
//     (SharedFill.Stop).
//
// A shared claim revokes an exclusive one: the session is destroyed, which is
// what lets the shared capture be the source's one session and have a still
// source's frame, and the revoked stream fills its buffers from the shared
// capture instead (SharedFill). A stream that wants the source zero-copy
// after that uploads too, since the shared capture holds the source; see
// ErrSourceClaimed.
//
// wlr-screencopy takes no claim, and needs none: a zwlr_screencopy_frame_v1 is
// one frame request on the requesting client's own connection, and the first
// copy of one is a plain copy the compositor serves at once, whatever else
// captures the output. So a second ScreencopySession of an output or a region
// is legitimate, and its first frame does not wait for the source to change
// (TestHeadlessTwoScreencopySessionsOfOneRegion).

// ErrSourceClaimed reports a stream that cannot take the source's zero-copy
// claim: another stream holds it, or the source's capture is shared, which a
// compositor serves from the one session a joined one gets no frame from. Its
// caller fills the stream's buffers from the shared capture instead.
var ErrSourceClaimed = errors.New("capture: the source is captured by another stream")

// ErrRevoked reports a DmabufSession whose claim a shared capture of the
// source revoked: a second stream of the source needed the source's capture
// session for itself. The session's buffers stay the caller's, every later
// Capture is ErrRevoked, and the revoked stream fills them from the shared
// capture instead (SharedFill).
var ErrRevoked = errors.New("capture: the source's dmabuf claim was revoked")

// claimKey names the capture of a source on a compositor socket: what the
// process claims once, whatever the streams of it ask for. The cursor is not
// part of it: a source's capture is one and carries no pointer, and a stream
// that shows the pointer paints it in its own copy of the frames (Stream).
type claimKey streamSource

// String names the source in a message.
func (k claimKey) String() string {
	switch k.kind {
	case streamToplevel:
		return fmt.Sprintf("window %q", k.name)
	case streamRegion:
		return fmt.Sprintf("a region of output %q", k.name)
	case streamDynamic:
		return "the cast target"
	}
	return fmt.Sprintf("output %q", k.name)
}

// claimKey is s's key.
func (s streamSource) claimKey() claimKey {
	return claimKey(s)
}

// claimKeyOf is the key of src, the one its shared capture opens under: the
// same source named as a Stream names it.
func claimKeyOf(socket string, src Source) (claimKey, error) {
	switch s := src.(type) {
	case Output:
		return claimKey{socket: socket, kind: streamOutput, name: s.Name}, nil
	case Toplevel:
		return claimKey{socket: socket, kind: streamToplevel, name: s.Identifier}, nil
	case Dynamic:
		return claimKey{socket: socket, kind: streamDynamic}, nil
	}
	return claimKey{}, fmt.Errorf("capture: no capture claim for a %T source", src)
}

// claims are the source claims open in the process.
var claims claimRegistry

// revocable is the zero-copy claim a shared capture revokes: a DmabufSession.
type revocable interface {
	revoke() error
}

// claimRegistry is the claims of every source in the process, one record
// each, and the shared capture a source's Streams share.
type claimRegistry struct {
	mu    sync.Mutex
	byKey map[claimKey]*claim
}

// claim is what one source's claims say: the capture its Streams share, the
// count of them, and the zero-copy session a stream holds the source with.
type claim struct {
	// capture is the source's shared capture while one runs, and refs the
	// Streams of it; capturing is whether that capture claimed the source,
	// which it does with its first frame and gives up while nothing reads it.
	capture   *streamCapture
	refs      int
	capturing bool
	// exclusive is the DmabufSession that holds the source's zero-copy claim,
	// nil until its session is open; held is whether the claim is taken, an
	// opening session included.
	exclusive revocable
	held      bool
}

// record is key's claim, made when the source has none.
func (r *claimRegistry) record(key claimKey) *claim {
	c, ok := r.byKey[key]
	if !ok {
		if r.byKey == nil {
			r.byKey = make(map[claimKey]*claim)
		}
		c = &claim{}
		r.byKey[key] = c
	}
	return c
}

// forget drops a record no claim holds.
func (r *claimRegistry) forget(key claimKey, c *claim) {
	if c.capture == nil && !c.capturing && !c.held && c.exclusive == nil {
		delete(r.byKey, key)
	}
}

// join is a new Stream on the running shared capture of key, nil when the
// source has none to join.
func (r *claimRegistry) join(key claimKey) *Stream {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byKey[key]
	if !ok || c.capture == nil || c.capture.ended() {
		return nil
	}
	c.refs++
	return newStream(c.capture)
}

// adopt makes sc the shared capture of key, which its Streams then share. A
// capture that opened meanwhile wins, and sc is not in the record: the Stream
// returned is on the winner.
func (r *claimRegistry) adopt(key claimKey, sc *streamCapture) *Stream {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.record(key)
	if c.capture != nil && !c.capture.ended() {
		c.refs++
		return newStream(c.capture)
	}
	c.capture, c.refs = sc, 1
	return newStream(sc)
}

// release drops one Stream of sc, reporting whether it was the last: the
// caller closes the capture then.
func (r *claimRegistry) release(sc *streamCapture) (last bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byKey[sc.key]
	if !ok || c.capture != sc {
		return false
	}
	c.refs--
	if last = c.refs <= 0; last {
		c.capture, c.refs, c.capturing = nil, 0, false
		r.forget(sc.key, c)
	}
	return last
}

// claimShared takes key's shared claim, for the capture that is opening the
// source's session now, and returns the zero-copy session it revokes: a still
// source's frame goes to the first session alone on it, so the shared capture
// needs the source to itself. nil while no session holds it.
func (r *claimRegistry) claimShared(key claimKey) revocable {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.record(key)
	c.capturing = true
	revoked := c.exclusive
	c.exclusive, c.held = nil, false
	return revoked
}

// unclaimShared gives up the shared claim sc took: nothing reads the capture,
// whose session is closed, so the source is free for a zero-copy session.
func (r *claimRegistry) unclaimShared(sc *streamCapture) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byKey[sc.key]
	if !ok || c.capture != sc {
		return
	}
	c.capturing = false
}

// exclusive takes key's zero-copy claim for a session that is about to open.
// ErrSourceClaimed means the source's capture is shared, or another stream
// holds the claim: a session opened then would only wait for the source to
// change.
func (r *claimRegistry) exclusive(key claimKey) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.record(key)
	if c.held || c.capturing {
		return fmt.Errorf("%w: %s", ErrSourceClaimed, key)
	}
	c.held = true
	return nil
}

// hold names s the session of key's claim, and reports whether it still holds
// it: a shared capture that opened meanwhile revoked the claim.
func (r *claimRegistry) hold(key claimKey, s revocable) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byKey[key]
	if !ok || !c.held {
		return false
	}
	c.exclusive = s
	return true
}

// abandon drops a claim taken by a session that failed to open.
func (r *claimRegistry) abandon(key claimKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byKey[key]
	if !ok {
		return
	}
	c.held = false
	r.forget(key, c)
}

// releaseExclusive drops s's zero-copy claim on key, unless a revoke dropped
// it first.
func (r *claimRegistry) releaseExclusive(key claimKey, s revocable) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.byKey[key]
	if !ok || c.exclusive != s {
		return
	}
	c.exclusive, c.held = nil, false
	r.forget(key, c)
}
