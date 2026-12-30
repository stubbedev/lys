// Package eventstreamtest writes the messages that eventstream reads.
package eventstreamtest

import (
	"encoding/binary"
	"hash/crc32"
	"maps"
	"slices"

	"github.com/stubbedev/lys/agents/model/internal/eventstream"
)

const typeString = 7

// Frame is m as a stream carries it.
func Frame(m eventstream.Message) []byte {
	var headers []byte
	for _, name := range slices.Sorted(maps.Keys(m.Headers)) {
		value := m.Headers[name]
		headers = append(append(headers, byte(len(name))), name...)                                                //nolint:gosec // A test writes short names.
		headers = append(binary.BigEndian.AppendUint16(append(headers, typeString), uint16(len(value))), value...) //nolint:gosec // And short values.
	}
	return Raw(headers, m.Payload)
}

// Raw is a message with headers as they are, right or wrong.
func Raw(headers, payload []byte) []byte {
	out := binary.BigEndian.AppendUint32(nil, uint32(16+len(headers)+len(payload))) //nolint:gosec // A test writes short messages.
	out = binary.BigEndian.AppendUint32(out, uint32(len(headers)))                  //nolint:gosec // As above.
	out = WithPreludeChecksum(append(out, 0, 0, 0, 0))
	out = append(append(out, headers...), payload...)
	return binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out))
}

// WithPreludeChecksum is the beginning of a message with the checksum of its
// two lengths.
func WithPreludeChecksum(prelude []byte) []byte {
	binary.BigEndian.PutUint32(prelude[8:12], crc32.ChecksumIEEE(prelude[:8]))
	return prelude
}

// Event is an event of a service with its payload as JSON.
func Event(kind, payload string) []byte {
	return Frame(eventstream.Message{Headers: map[string]string{eventstream.MessageType: eventstream.TypeEvent, eventstream.EventType: kind}, Payload: []byte(payload)})
}
