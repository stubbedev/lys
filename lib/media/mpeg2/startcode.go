package mpeg2

import "bytes"

// The start code values, Table 6-1.
const (
	pictureStart   = 0x00
	sliceStartMin  = 0x01
	sliceStartMax  = 0xaf
	sequenceStart  = 0xb3
	extensionStart = 0xb5
	groupStart     = 0xb8
)

// The extension start code identifiers, Table 6-2.
const (
	sequenceExtension        = 1
	sequenceDisplayExtension = 2
	quantMatrixExtension     = 3
	sequenceScalable         = 5
	pictureCodingExtension   = 8
)

var startCodePrefix = []byte{0, 0, 1}

// unitReader walks the start codes of a packet: code is a start code's
// value and data what follows it, to the next one.
type unitReader struct {
	b    []byte
	code byte
	data []byte
}

func (u *unitReader) next() bool {
	at := bytes.Index(u.b, startCodePrefix)
	if at < 0 || at+len(startCodePrefix) >= len(u.b) {
		return false
	}
	u.code = u.b[at+len(startCodePrefix)]
	u.data = u.b[at+len(startCodePrefix)+1:]
	if end := bytes.Index(u.data, startCodePrefix); end >= 0 {
		u.b = u.data[end:]
		u.data = u.data[:end]
	} else {
		u.b = nil
	}
	return true
}
