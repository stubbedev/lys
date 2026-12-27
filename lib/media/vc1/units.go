package vc1

import "bytes"

// unitKind is the suffix of a start code, what the data unit behind it
// holds (table 256).
type unitKind uint8

const (
	unitSlice    unitKind = 0x0b
	unitField    unitKind = 0x0c
	unitFrame    unitKind = 0x0d
	unitEntry    unitKind = 0x0e
	unitSequence unitKind = 0x0f
)

const startCodeSize = 4

var (
	startCodePrefix = []byte{0, 0, 1}
	emulationPrefix = []byte{0, 0, 3}
)

// unit is one bitstream data unit, its payload free of emulation
// prevention.
type unit struct {
	kind unitKind
	data []byte
}

// splitter cuts packets of the Advanced profile into their units, in
// buffers of its own that the next split overwrites.
type splitter struct {
	units []unit
	buf   []byte
}

// split cuts b at its start codes. Bytes before the first are a unit of
// the kind bare, unless they are the lone byte ASF puts before a
// configuration's headers or zeros that pad the start code.
func (s *splitter) split(b []byte, bare unitKind) []unit {
	s.units = s.units[:0]
	if cap(s.buf) < len(b) {
		s.buf = make([]byte, 0, len(b))
	}
	s.buf = s.buf[:0]
	at := bytes.Index(b, startCodePrefix)
	if at < 0 {
		s.add(bare, b)
		return s.units
	}
	if at > 1 && len(bytes.TrimLeft(b[:at], "\x00")) > 0 {
		s.add(bare, b[:at])
	}
	for at >= 0 && len(b)-at >= startCodeSize {
		b = b[at:]
		kind, body := unitKind(b[startCodeSize-1]), b[startCodeSize:]
		if at = bytes.Index(body, startCodePrefix); at >= 0 {
			body = body[:at]
			at += startCodeSize
		}
		s.add(kind, body)
	}
	return s.units
}

// add appends a unit of b without its emulation prevention bytes: a 3
// after two zeros and before a byte of 3 or less (E.3).
func (s *splitter) add(kind unitKind, b []byte) {
	from := len(s.buf)
	for {
		i := bytes.Index(b, emulationPrefix)
		if i < 0 {
			break
		}
		i += len(emulationPrefix)
		keep := i - 1
		if i < len(b) && b[i] > emulationPrefix[2] {
			keep = i
		}
		s.buf = append(s.buf, b[:keep]...)
		b = b[i:]
	}
	s.buf = append(s.buf, b...)
	s.units = append(s.units, unit{kind: kind, data: s.buf[from:len(s.buf):len(s.buf)]})
}
