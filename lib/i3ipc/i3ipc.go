// Package i3ipc is the wire format of i3's IPC socket, which sway speaks too:
// each message is a header of a magic string, the length of the payload and
// the message's type, and then the payload.
package i3ipc

import (
	"encoding/binary"
	"fmt"
	"io"

	"github.com/stubbedev/lys/lib/intconv"
)

const (
	magic      = "i3-ipc"
	lengthAt   = len(magic)
	typeAt     = lengthAt + 4
	headerSize = typeAt + 4
)

// Type is what a message asks for, and what its reply answers.
type Type uint32

// The types of messages. GetInputs is sway's own.
const (
	RunCommand    Type = 0
	GetWorkspaces Type = 1
	Subscribe     Type = 2
	GetTree       Type = 4
	GetVersion    Type = 7
	GetInputs     Type = 100
)

// Event is the bit that tells an event of a subscription from a reply.
const Event Type = 1 << 31

// IsEvent is whether t is of an event.
func (t Type) IsEvent() bool { return t&Event != 0 }

// Write sends one message.
func Write(w io.Writer, t Type, payload []byte) error {
	size, err := intconv.Exact[uint32](len(payload))
	if err != nil {
		return fmt.Errorf("i3ipc: the payload of message type %d: %w", t, err)
	}
	message := make([]byte, headerSize, headerSize+len(payload))
	copy(message, magic)
	binary.NativeEndian.PutUint32(message[lengthAt:], size)
	binary.NativeEndian.PutUint32(message[typeAt:], uint32(t))
	if _, err := w.Write(append(message, payload...)); err != nil {
		return fmt.Errorf("i3ipc: send message type %d: %w", t, err)
	}
	return nil
}

// Read is the next message. The error of an r that ends between two messages
// wraps io.EOF, and of one that ends inside a message io.ErrUnexpectedEOF.
func Read(r io.Reader) (Type, []byte, error) {
	var header [headerSize]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, fmt.Errorf("i3ipc: read a header: %w", err)
	}
	if got := header[:lengthAt]; string(got) != magic {
		return 0, nil, fmt.Errorf("i3ipc: a header starts with %q, want %q", got, magic)
	}
	t := Type(binary.NativeEndian.Uint32(header[typeAt:]))
	payload := make([]byte, binary.NativeEndian.Uint32(header[lengthAt:]))
	if _, err := io.ReadFull(r, payload); err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return 0, nil, fmt.Errorf("i3ipc: read the %d bytes of message type %d: %w", len(payload), t, err)
	}
	return t, payload, nil
}
