// Package eventstream reads the frames of AWS's event stream encoding,
// application/vnd.amazon.eventstream.
package eventstream

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
)

const (
	preludeSize  = 12
	checksumSize = 4
	overhead     = preludeSize + checksumSize
	// maxHeaders and maxPayload are what the format allows a message.
	maxHeaders = 128 << 10
	maxPayload = 24 << 20

	typeString = 7
)

// fixed are the sizes of the values of headers whose type gives them one, by
// their types: true, false, byte, short, integer, long, timestamp and UUID.
var fixed = map[byte]int{0: 0, 1: 0, 2: 1, 3: 2, 4: 4, 5: 8, 8: 8, 9: 16}

// sized are the types of the headers that say how long their values are: bytes
// and string.
var sized = map[byte]bool{6: true, typeString: true}

// The headers that say what a message is, and the types of messages.
const (
	MessageType   = ":message-type"
	EventType     = ":event-type"
	ExceptionType = ":exception-type"
	ErrorCode     = ":error-code"
	ErrorMessage  = ":error-message"

	TypeEvent     = "event"
	TypeException = "exception"
	TypeError     = "error"
)

// Message is one message of a stream.
type Message struct {
	// Headers are those whose values are text.
	Headers map[string]string
	Payload []byte
}

// errMalformed is a stream that does not hold what the format says.
var errMalformed = errors.New("malformed event stream")

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errMalformed, fmt.Sprintf(format, args...))
}

// Read reads the next message. At the end of the stream it is io.EOF, and
// io.ErrUnexpectedEOF within a message.
func Read(r io.Reader) (Message, error) {
	var prelude [preludeSize]byte
	if _, err := io.ReadFull(r, prelude[:]); err != nil {
		return Message{}, err
	}
	if sum := binary.BigEndian.Uint32(prelude[8:]); sum != crc32.ChecksumIEEE(prelude[:8]) {
		return Message{}, malformed("the checksum of the lengths is wrong")
	}
	total, headers := uint64(binary.BigEndian.Uint32(prelude[:4])), uint64(binary.BigEndian.Uint32(prelude[4:8]))
	if headers > maxHeaders || total < overhead+headers || total-overhead-headers > maxPayload {
		return Message{}, malformed("a message of %d bytes with %d of headers", total, headers)
	}
	rest := make([]byte, total-preludeSize)
	if _, err := io.ReadFull(r, rest); err != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return Message{}, err
	}
	content := rest[:len(rest)-checksumSize]
	if sum := binary.BigEndian.Uint32(rest[len(content):]); sum != crc32.Update(crc32.ChecksumIEEE(prelude[:]), crc32.IEEETable, content) {
		return Message{}, malformed("the checksum of a message is wrong")
	}
	named, err := readHeaders(content[:headers])
	if err != nil {
		return Message{}, err
	}
	return Message{Headers: named, Payload: content[headers:]}, nil
}

func readHeaders(data []byte) (map[string]string, error) {
	out := map[string]string{}
	for len(data) > 0 {
		name, rest, ok := cut(data[1:], int(data[0]))
		if !ok || len(rest) == 0 {
			return nil, malformed("a header breaks off in its name")
		}
		kind := rest[0]
		rest = rest[1:]
		size, known := fixed[kind]
		switch {
		case sized[kind]:
			if len(rest) < 2 {
				return nil, malformed("the header %q breaks off", name)
			}
			size, rest = int(binary.BigEndian.Uint16(rest)), rest[2:]
		case !known:
			return nil, malformed("the header %q has the unknown type %d", name, kind)
		}
		value, after, ok := cut(rest, size)
		if !ok {
			return nil, malformed("the header %q breaks off", name)
		}
		if kind == typeString {
			out[string(name)] = string(value)
		}
		data = after
	}
	return out, nil
}

func cut(data []byte, size int) (head, rest []byte, ok bool) {
	if len(data) < size {
		return nil, nil, false
	}
	return data[:size], data[size:], true
}
