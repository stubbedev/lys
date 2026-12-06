//go:build !linux

package wl

import (
	"fmt"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type socketIO struct {
	raw     syscall.RawConn
	pollFn  func(fd uintptr)
	pollFds [1]unix.PollFd
	pollErr error
}

func (ctx *Context) openSocket() error {
	raw, err := ctx.conn.SyscallConn()
	if err != nil {
		return fmt.Errorf("wl: the socket's raw connection: %w", err)
	}
	ctx.sock.raw = raw
	ctx.sock.pollFn = ctx.pollReadable
	return nil
}

func (ctx *Context) setReadDeadline(t time.Time) error { return ctx.conn.SetReadDeadline(t) }

func (ctx *Context) closeSocket() error { return nil }

func (ctx *Context) socketSend() (int, error) {
	n, _, err := ctx.conn.WriteMsgUnix(ctx.out, ctx.outOOB, nil)
	if err != nil {
		return n, fmt.Errorf("wl: sendmsg of %d bytes: %w", len(ctx.out), ctx.closedOr(err))
	}
	return n, nil
}

func (ctx *Context) pollReadable(fd uintptr) {
	s := &ctx.sock
	s.pollFds[0] = unix.PollFd{Fd: int32(fd), Events: unix.POLLIN}
	for {
		_, err := unix.Poll(s.pollFds[:], 0)
		if err != unix.EINTR {
			s.pollErr = err
			return
		}
	}
}

func (ctx *Context) socketRecv(b, control []byte, mode recvMode) (n, oobn, flags int, err error) {
	if mode == recvNow {
		if err := ctx.sock.raw.Control(ctx.sock.pollFn); err != nil {
			return 0, 0, 0, ctx.closedOr(err)
		}
		if ctx.sock.pollErr != nil {
			return 0, 0, 0, fmt.Errorf("wl: readiness poll: %w", ctx.sock.pollErr)
		}
		if ctx.sock.pollFds[0].Revents == 0 {
			return 0, 0, 0, errNothingToRead
		}
	}
	n, oobn, flags, _, err = ctx.conn.ReadMsgUnix(b, control)
	return n, oobn, flags, ctx.closedOr(err)
}
