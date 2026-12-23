package dbus

import (
	"errors"
	"io"
	"net"
	"sync/atomic"
	"syscall"
)

type unixTransport struct {
	*net.UnixConn
	frames     *frameReader
	dec        decoder
	enc        encoder
	hasUnixFDs bool
	closed     atomic.Bool
}

func newUnixTransportOn(conn *net.UnixConn) *unixTransport {
	return &unixTransport{
		UnixConn: conn,
		frames:   newFrameReader(conn),
		dec:      decoder{names: new(nameCache)},
		enc:      encoder{order: nativeEndian()},
	}
}

func newUnixTransportFromConn(conn *net.UnixConn) transport {
	t := newUnixTransportOn(conn)
	t.hasUnixFDs = true
	return t
}

func newUnixTransport(keys string) (transport, error) {
	abstract := getKey(keys, "abstract")
	path := getKey(keys, "path")
	switch {
	case abstract == "" && path == "":
		return nil, errors.New("dbus: invalid address (neither path nor abstract set)")
	case abstract != "" && path != "":
		return nil, errors.New("dbus: invalid address (both path and abstract set)")
	}
	name := path
	if abstract != "" {
		name = "@" + abstract
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: name, Net: "unix"})
	if err != nil {
		return nil, err
	}
	return newUnixTransportOn(conn), nil
}

func (t *unixTransport) EnableUnixFDs() {
	t.hasUnixFDs = true
}

// SendMessage writes msg from the buffer the transport keeps for it, which
// the connection's send lock guards.
func (t *unixTransport) SendMessage(msg *Message) error {
	defer t.enc.reset()
	if err := msg.encode(&t.enc); err != nil {
		return err
	}
	data := t.enc.buf
	if len(t.enc.fds) != 0 {
		if !t.hasUnixFDs {
			return errors.New("dbus: unix fd passing not enabled")
		}
		oob := syscall.UnixRights(t.enc.fds...)
		n, oobn, err := t.WriteMsgUnix(data, oob, nil)
		if err != nil {
			return err
		}
		if oobn != len(oob) {
			return io.ErrShortWrite
		}
		// lys-lib patch: the descriptors went out with the first byte, so
		// what a full socket buffer did not take follows on its own;
		// upstream gave up, leaving the peer half a message.
		data = data[n:]
		if len(data) == 0 {
			return nil
		}
	}
	_, err := t.Write(data)
	return err
}

func (t *unixTransport) SupportsUnixFDs() bool {
	return true
}
