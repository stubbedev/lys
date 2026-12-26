package wl

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	stdos "os"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"github.com/stubbedev/lys/lib/third_party/wayland/os"
)

// ErrContextSendRequestUnix is raised in case sending wl request fails
var ErrContextSendRequestUnix = errors.New("unable to send request using unix")

// ErrContextSendRequestConn is raised in case sending wl request fails
var ErrContextSendRequestConn = errors.New("unable to send request using conn")

// ErrContextSendRequestUnixLength is raised in case sending wl request fails
var ErrContextSendRequestUnixLength = errors.New("unable to send request using unix, WriteMsgUnix length check failed")

// maxBufferedRequests is how many bytes of requests wait for a flush
// before one goes out regardless, and maxBufferedFDs how many fds: libwayland
// takes no more with one read.
const (
	maxBufferedRequests = 4096
	maxBufferedFDs      = 28
)

// maxBacklog bounds the requests a compositor that stopped reading can pile
// up in the client. Past it a request fails with ErrContextBacklogFull.
const maxBacklog = 1 << 20

// ErrContextBacklogFull is why writing ended when maxBacklog bytes already
// waited for a compositor that is not reading.
var ErrContextBacklogFull = errors.New("wl: the compositor is not reading: request backlog full")

// CommitDeferred is implemented by a proxy with requests whose only
// effect is on state a later request applies: nothing can wait on them,
// so they stay in the context's buffer and travel in one write with the
// request that applies them instead of waking the compositor for each.
type CommitDeferred interface {
	DeferredRequest(opcode uint32) bool
}

const (
	surfaceDestroy uint32 = 0
	surfaceCommit  uint32 = 6
)

// DeferredRequest is true of all a wl_surface's requests but commit, which
// applies their double-buffered state, and destroy.
func (p *Surface) DeferredRequest(opcode uint32) bool {
	return opcode != surfaceCommit && opcode != surfaceDestroy
}

// SendRequest (Context SendRequest) sends a specific request with arguments to
// the compositor. A protocol stream with a request missing means nothing, so
// the first request that fails ends writing on the connection for good: Err and
// Flush return its error at once, and every read once it has dispatched what
// the compositor had sent.
func (ctx *Context) SendRequest(proxy Proxy, opcode uint32, args ...interface{}) {
	ctx.sendMu.Lock()
	defer ctx.sendMu.Unlock()
	ctx.sendLocked(proxy, opcode, args)
}

func (ctx *Context) sendLocked(proxy Proxy, opcode uint32, args []interface{}) {
	if ctx.conn == nil {
		ctx.failSendLocked(ErrContextConnNil)
	}
	if len(ctx.out) >= maxBacklog {
		ctx.flushLocked()
		if len(ctx.out) >= maxBacklog {
			ctx.failSendLocked(fmt.Errorf("%w: %d bytes to object %d's opcode %d", ErrContextBacklogFull, len(ctx.out), proxy.Id(), opcode))
		}
	}
	// A new id may only go out once every smaller id is on the wire; see
	// the comment on Context.sendMu. Requests without a new id never wait.
	if len(ctx.unsent) > 0 {
		for _, arg := range args {
			p, ok := arg.(Proxy)
			if !ok || isNil(p) {
				continue
			}
			id := p.Id()
			if _, pending := ctx.unsent[id]; pending {
				for ctx.sendErr == nil && ctx.smallerUnsentLocked(id) {
					ctx.sendCond.Wait()
				}
			}
		}
	}
	if ctx.sendErr != nil {
		return
	}
	if err := ctx.encodeRequest(proxy.Id(), opcode, args); err != nil {
		ctx.failSendLocked(err)
		return
	}
	if len(ctx.unsent) > 0 {
		for _, arg := range args {
			if p, ok := arg.(Proxy); ok && !isNil(p) {
				ctx.forgetUnsentLocked(p.Id())
			}
		}
	}
	if len(ctx.out) < maxBufferedRequests && len(ctx.outFDs) < maxBufferedFDs {
		if ctx.buffered {
			return
		}
		if d, ok := proxy.(CommitDeferred); ok && d.DeferredRequest(opcode) {
			return
		}
	}
	ctx.flushLocked()
}

// encodeRequest appends the request to the buffer, which a bad argument leaves
// with part of one.
func (ctx *Context) encodeRequest(id ProxyId, opcode uint32, args []interface{}) error {
	start := len(ctx.out)
	ctx.out = binary.NativeEndian.AppendUint32(ctx.out, uint32(id))
	ctx.out = binary.NativeEndian.AppendUint32(ctx.out, 0)
	for _, arg := range args {
		if err := ctx.encodeArgument(arg); err != nil {
			return fmt.Errorf("wl: encode a request to object %d's opcode %d: %w", id, opcode, err)
		}
	}
	size := len(ctx.out) - start
	if size > math.MaxUint16 {
		return fmt.Errorf("wl: a request of %d bytes to object %d exceeds the wire's 16-bit size", size, id)
	}
	binary.NativeEndian.PutUint32(ctx.out[start+4:], uint32(size)<<16|opcode&0xffff)
	return nil
}

// MaxString is the longest string any compositor takes: libwayland refuses a
// message of more than 4096 bytes and ends the connection that sent it.
const MaxString = 4000

// CheckStrings fails when the strings of one request, together longer than
// MaxString, would end the connection.
func CheckStrings(ss ...string) error {
	n := 0
	for _, s := range ss {
		n += len(s)
	}
	if n > MaxString {
		return fmt.Errorf("wl: %d bytes of text in one request, the most is %d", n, MaxString)
	}
	return nil
}

// ClipString is s cut to MaxString at the end of a character, for text whose
// length its author chose.
func ClipString(s string) string {
	if len(s) <= MaxString {
		return s
	}
	end := MaxString
	for !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

func (ctx *Context) encodeArgument(arg interface{}) error {
	switch t := arg.(type) {
	case Proxy:
		var id uint32
		if !isNil(t) {
			id = uint32(t.Id())
		}
		ctx.out = binary.NativeEndian.AppendUint32(ctx.out, id)
	case uint32:
		ctx.out = binary.NativeEndian.AppendUint32(ctx.out, t)
	case int32:
		ctx.out = binary.NativeEndian.AppendUint32(ctx.out, uint32(t))
	case float32:
		ctx.out = binary.NativeEndian.AppendUint32(ctx.out, uint32(FloatToFixed(float64(t))))
	case string:
		ctx.out = binary.NativeEndian.AppendUint32(ctx.out, uint32(len(t)+1))
		ctx.out = append(ctx.out, t...)
		ctx.out = append(ctx.out, make([]byte, 4-len(t)&3)...)
	case []int32:
		ctx.out = binary.NativeEndian.AppendUint32(ctx.out, uint32(len(t)*4))
		for _, e := range t {
			ctx.out = binary.NativeEndian.AppendUint32(ctx.out, uint32(e))
		}
	case uintptr:
		fd, _, errno := syscall.Syscall(syscall.SYS_FCNTL, t, syscall.F_DUPFD_CLOEXEC, 0)
		if errno != 0 {
			return fmt.Errorf("hold fd %d until it is sent: %w", t, errno)
		}
		ctx.outFDs = append(ctx.outFDs, int(fd))
		ctx.outOOB = append(ctx.outOOB, os.UnixRights(int(fd))...)
	default:
		return fmt.Errorf("invalid Wayland request parameter type %T", arg)
	}
	return nil
}

// isNil reports a nil proxy, typed or not. Every proxy is a pointer, so
// the interface's data word says; the generated requests pass nil
// objects as typed pointers.
func isNil(p Proxy) bool {
	return (*[2]unsafe.Pointer)(unsafe.Pointer(&p))[1] == nil
}

// Flush makes one non-blocking try at writing the buffered requests and
// reports whether some are left: the socket is full because the compositor
// has not read it, and WaitWritable says when to try again. It never blocks.
// Its error is Err's.
func (ctx *Context) Flush() (pending bool, err error) {
	ctx.sendMu.Lock()
	defer ctx.sendMu.Unlock()
	ctx.flushLocked()
	return len(ctx.out) > 0, ctx.sendErr
}

// Err is the error of the first request that failed, which ended writing on
// the connection: every request since was dropped. It is nil while requests go
// out, and ErrContextClosed after a Close that ended a working connection.
func (ctx *Context) Err() error {
	ctx.sendMu.Lock()
	defer ctx.sendMu.Unlock()
	return ctx.sendErr
}

// failSendLocked ends writing for good, unless it already ended: the first
// error stays, nothing queued will ever go, and whoever waits on id order or
// on the socket is let go to find the error.
func (ctx *Context) failSendLocked(err error) {
	if ctx.sendErr != nil {
		return
	}
	ctx.sendErr = err
	ctx.closeSentFDs()
	ctx.out = ctx.out[:0]
	if ctx.sendCond != nil {
		ctx.sendCond.Broadcast()
	}
	if ctx.conn != nil {
		ctx.wakeSocketWaits()
	}
}

func (ctx *Context) flushLocked() {
	if len(ctx.out) == 0 {
		return
	}
	n, err := ctx.socketSend()
	ctx.sends++
	if err != nil {
		ctx.failSendLocked(combinedError{ErrContextSendRequestConn, err})
		return
	}
	if n == 0 {
		return
	}
	ctx.closeSentFDs()
	ctx.out = ctx.out[:copy(ctx.out, ctx.out[n:])]
}

func (ctx *Context) closeSentFDs() {
	for _, fd := range ctx.outFDs {
		_ = syscall.Close(fd)
	}
	ctx.outFDs = ctx.outFDs[:0]
	ctx.outOOB = ctx.outOOB[:0]
}

// Backlog is how many bytes of requests wait for the socket. A frame loop
// that finds some left after Flush skips its frame instead of queueing more
// behind a compositor that is not reading.
func (ctx *Context) Backlog() int {
	ctx.sendMu.Lock()
	defer ctx.sendMu.Unlock()
	return len(ctx.out)
}

// SetBuffered makes every request wait in the buffer for Flush, a read that
// may block or the buffer filling, so a burst of requests costs the compositor
// one wakeup. A caller setting it flushes before it parks anywhere else than
// Run, ReadReady or WaitReadable, which flush themselves.
func (ctx *Context) SetBuffered(buffered bool) {
	ctx.sendMu.Lock()
	ctx.buffered = buffered
	ctx.sendMu.Unlock()
}

// WaitWritable blocks until the socket may take more requests, a request
// fails or the context is closed; a wakeup with no room is possible.
func (ctx *Context) WaitWritable() error {
	if err := ctx.unusable(); err != nil {
		return err
	}
	err := ctx.sock.raw.Write(writable)
	if errors.Is(err, stdos.ErrDeadlineExceeded) {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("wl: wait for room in the socket: %w", ctx.closedOr(err))
	}
	return nil
}
