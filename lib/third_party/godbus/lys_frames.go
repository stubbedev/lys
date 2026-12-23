package dbus

import (
	"errors"
	"net"
	"slices"
	"syscall"
)

const (
	// receiveBufferLen is the buffer a connection reads its messages
	// into, many at a time.
	receiveBufferLen = 4 << 10
	// maxPassedFDs is the most descriptors one write passes, the kernel's
	// SCM_MAX_FD.
	maxPassedFDs = 253
	// controlLen is the space the control message holding them takes.
	controlLen = syscall.SizeofCmsghdr + (4*maxPassedFDs+7)&^7
)

// messageReader is how a frameReader reads: a *net.UnixConn.
type messageReader interface {
	ReadMsgUnix(b, oob []byte) (n, oobn, flags int, addr *net.UnixAddr, err error)
}

// receivedFrame is one message as it was received. data is valid until the
// frameReader's release.
type receivedFrame struct {
	head messageHead
	data []byte
	fds  []int
}

// attachment is what the control data of one read held, and why that read
// ends the connection, if it does.
type attachment struct {
	// lastByte is the index in the buffer of the last byte of the read.
	lastByte int
	fds      []int
	err      error
}

// frameReader cuts what a connection receives into messages (lys-lib
// patch). It reads as much as its buffer takes, where upstream read the
// fixed fields, the header and the body of each message on their own.
//
// Descriptors come with a read, not with a byte of it, so which message
// they belong to follows from how the kernel reads a stream socket
// (unix_stream_read_generic): it goes through the queued writes in order
// and stops after the first that carries descriptors, never past one. So
// a read holds the descriptors of one write at most, and its last byte is
// that write's, whatever writes without descriptors are glued in front.
// The descriptors therefore belong to the message holding the last byte of
// the read they came with. That is exact for a peer that writes a message
// with descriptors on its own, as dbus-daemon, dbus-broker, libdbus,
// sd-bus, GDBus and this package do; dbus-broker reads by the same rule.
// Of a peer that writes several messages at once with descriptors for
// another than the last, the messages do not come with the number of
// descriptors they declare, and are refused rather than given another's.
type frameReader struct {
	conn messageReader
	// buf holds the received bytes, those before start already returned.
	// It is small, or, while a message larger than that arrives, a buffer
	// of its own that never holds a byte past that message.
	buf   []byte
	start int
	// attached is in the order of its reads. The reader reads only when
	// the first message in buf is incomplete, so all of it but the last
	// read's belongs to that message, which may have one.
	attached []attachment
	failure  error

	small   [receiveBufferLen]byte
	control [controlLen]byte
}

func newFrameReader(conn messageReader) *frameReader {
	r := &frameReader{conn: conn}
	r.buf = r.small[:0]
	return r
}

// next is the next message. An error is final, though the one it is
// returned for first may be an InvalidMessageError: where the next message
// starts is lost with it.
func (r *frameReader) next() (receivedFrame, error) {
	if r.failure != nil {
		return receivedFrame{}, r.failure
	}
	received, err := r.cut()
	if err != nil {
		r.fail(headerError(err))
		return receivedFrame{}, err
	}
	return received, nil
}

func (r *frameReader) cut() (receivedFrame, error) {
	for {
		size := 0
		if pending := r.buf[r.start:]; len(pending) >= fixedHeaderLen {
			head, err := parseHead(pending)
			if err != nil {
				return receivedFrame{}, err
			}
			size = head.size()
			if len(pending) >= size {
				r.start += size
				fds, err := r.detach()
				return receivedFrame{head: head, data: pending[:size:size], fds: fds}, err
			}
		}
		if err := r.receive(size); err != nil {
			return receivedFrame{}, err
		}
	}
}

// detach takes the descriptors of the message that ends at start.
func (r *frameReader) detach() ([]int, error) {
	if len(r.attached) == 0 || r.attached[0].lastByte >= r.start {
		return nil, nil
	}
	if len(r.attached) > 1 && r.attached[1].lastByte < r.start {
		return nil, errControlMessages
	}
	if err := r.attached[0].err; err != nil {
		return nil, err
	}
	fds := r.attached[0].fds
	r.attached = slices.Delete(r.attached, 0, 1)
	return fds, nil
}

// receive reads once, behind the incomplete message in the buffer, of size
// bytes or, when 0, of a size not yet known.
func (r *frameReader) receive(size int) error {
	if len(r.attached) > 1 {
		return errControlMessages
	}
	if len(r.attached) == 1 && r.attached[0].err != nil {
		return r.attached[0].err
	}
	r.makeRoom(size)
	have := len(r.buf)
	n, oobn, flags, _, err := r.conn.ReadMsgUnix(r.buf[have:cap(r.buf)], r.control[:])
	// A read that failed says -1.
	r.buf = r.buf[:have+max(n, 0)]
	truncated := flags&syscall.MSG_CTRUNC != 0
	if oobn != 0 || truncated {
		a := attachment{lastByte: len(r.buf) - 1}
		a.fds, a.err = receivedFDs(r.control[:oobn])
		if truncated {
			a.err = errors.New("dbus: control data truncated (too many fds received)")
		}
		r.attached = append(r.attached, a)
	}
	return err
}

// makeRoom moves the incomplete message to the front of the buffer, or
// into a larger one when the buffer does not take it.
func (r *frameReader) makeRoom(size int) {
	pending := r.buf[r.start:]
	if size > cap(r.buf) && (len(pending) == cap(r.buf) || cap(r.buf) == receiveBufferLen) {
		r.buf = make([]byte, len(pending), frameCapacity(len(pending), size))
	} else {
		r.buf = r.buf[:len(pending)]
	}
	copy(r.buf, pending)
	for i := range r.attached {
		r.attached[i].lastByte -= r.start
	}
	r.start = 0
}

// release ends the use of the last message's data, and gives back the
// buffer of a large one.
func (r *frameReader) release() {
	if cap(r.buf) != receiveBufferLen {
		r.buf, r.start = r.small[:0], 0
	}
}

// discard drops what was received and not returned, and closes its
// descriptors.
func (r *frameReader) discard() {
	for _, a := range r.attached {
		closeAll(a.fds)
	}
	r.attached = nil
	r.buf, r.start = r.small[:0], 0
}

// fail makes err what every further next returns.
func (r *frameReader) fail(err error) {
	r.discard()
	r.failure = err
}
