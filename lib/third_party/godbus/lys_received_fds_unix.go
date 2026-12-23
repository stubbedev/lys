package dbus

import (
	"errors"
	"fmt"
	"syscall"
)

// ReadMessage reads one message and settles the descriptors that came
// with it (lys-lib patch): those the body names are the receiver's,
// and every other one is closed, as are all of them when the message
// is not delivered. Upstream closed none of these, so a peer could fill
// the receiver's descriptor table with messages that named no
// descriptor, were malformed, or declared none.
//
// After an InvalidMessageError the next message can be read; any other
// error is the connection's last.
func (t *unixTransport) ReadMessage() (*Message, error) {
	if t.closed.Load() {
		t.frames.discard()
	}
	received, err := t.frames.next()
	if err != nil {
		return nil, err
	}
	msg, err := t.decode(received)
	t.dec.in = nil
	t.frames.release()
	if err != nil {
		closeAll(received.fds)
		if _, skipped := err.(InvalidMessageError); !skipped {
			t.frames.fail(err)
		}
		return nil, err
	}
	t.dec.closeUnreferencedFDs()
	return msg, nil
}

// decode decodes a received message. One that came with another number of
// descriptors than it declares is invalid: upstream indexed what it had
// received by what the header promised, and panicked when there were
// fewer.
func (t *unixTransport) decode(received receivedFrame) (*Message, error) {
	msg, err := t.dec.decodeHeader(received.head, received.data)
	if err != nil {
		return nil, err
	}
	declared, _ := msg.Headers[FieldUnixFDs].value.(uint32)
	if declared != 0 && !t.hasUnixFDs {
		return nil, errors.New("dbus: got unix fds on unsupported transport")
	}
	if uint64(len(received.fds)) != uint64(declared) {
		return nil, InvalidMessageError(fmt.Sprintf("message declares %d unix fds and came with %d", declared, len(received.fds)))
	}
	if err := t.dec.decodeBody(msg, received.head, received.data, received.fds); err != nil {
		return nil, err
	}
	return msg, nil
}

// Close closes the connection. What it has received and not yet returned
// from ReadMessage is discarded there, as what the socket still holds is.
func (t *unixTransport) Close() error {
	t.closed.Store(true)
	return t.UnixConn.Close()
}

var errControlMessages = errors.New("dbus: received more than one socket control message")

// receivedFDs are the descriptors in oob, the control data of one read,
// all of them even when it is not what a message comes with.
func receivedFDs(oob []byte) (fds []int, err error) {
	controls, err := syscall.ParseSocketControlMessage(oob)
	if err != nil {
		return nil, fmt.Errorf("dbus: parse the control data of a read: %w", err)
	}
	if len(controls) > 1 {
		err = errControlMessages
	}
	for i := range controls {
		rights, rightsErr := syscall.ParseUnixRights(&controls[i])
		if rightsErr != nil {
			err = fmt.Errorf("dbus: parse the descriptors of a read: %w", rightsErr)
			continue
		}
		fds = append(fds, rights...)
	}
	return fds, err
}

func closeAll(fds []int) {
	for _, fd := range fds {
		_ = closeFD(UnixFD(fd))
	}
}
