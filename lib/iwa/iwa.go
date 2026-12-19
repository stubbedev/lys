// Package iwa reads the archives Apple's iWork applications (Pages,
// Numbers, Keynote) keep a document's objects in, the .iwa files of a
// document's Index: their chunks of Snappy-compressed data, and the
// stream of objects those hold, each an identifier and the protocol
// buffer messages it is stored as (Decompress, Objects, Walk). Read
// turns a document's objects into what it shows: a Pages document's
// styled body text, a Numbers document's tables, a Keynote document's
// slides.
//
// Provenance: Apple publishes no schema for these messages, and the
// package carries none of Apple's files or schemas. The object types
// and field numbers it reads are facts recorded in libetonyek
// (https://git.libreoffice.org/libetonyek, MPL-2.0; IWAObjectType.h,
// IWAObjectIndex.cpp, IWAParser.cpp, IWAText.cpp, PAG5Parser.cpp,
// NUM3Parser.cpp and KEY6Parser.cpp), which reverse engineered them
// from documents; the package was written from those facts, and no
// code of libetonyek is copied into it. Where a table's cells are
// merged (its merge owner's formulas, the calculation engine's merge
// owner range dependencies and owner ID map, its merge region map) is a
// fact recorded in numbers-parser 4.24.0, commit f72e754
// (https://github.com/masaccio/numbers-parser, MIT; src/numbers_parser/
// model.py, numbers_uuid.py, constants.py, generated/mapping.py and the
// message definitions in src/protos), from which no code is copied
// either. Its tests' documents are written by package
// iwatest from the same facts.
package iwa

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/intconv"
)

// ErrInvalid is an archive, a chunk or a message that is not what the
// format says.
var ErrInvalid = errors.New("iwa: invalid archive")

// ErrTooLarge is an archive that decompresses past the limit it is
// read within.
var ErrTooLarge = errors.New("iwa: archive larger than its limit")

// Decompress is an archive's data: each chunk (a zero byte, a 24-bit
// little-endian length, and that many bytes of a raw Snappy block)
// decompressed in turn, at most limit bytes in all.
func Decompress(b []byte, limit int) ([]byte, error) {
	var out []byte
	for at := 0; at < len(b); {
		if at+4 > len(b) || b[at] != 0 {
			return nil, fmt.Errorf("%w: no chunk header at %d", ErrInvalid, at)
		}
		n := int(b[at+1]) | int(b[at+2])<<8 | int(b[at+3])<<16
		at += 4
		if n > len(b)-at {
			return nil, fmt.Errorf("%w: a chunk of %d bytes at %d runs past the archive's end", ErrInvalid, n, at)
		}
		var err error
		if out, err = snappyBlock(out, b[at:at+n], limit); err != nil {
			return nil, fmt.Errorf("decompressing the chunk at %d: %w", at-4, err)
		}
		at += n
	}
	return out, nil
}

// snappyBlock appends the data of a raw Snappy block to out, which it
// keeps within limit bytes: its length, then literals and copies of
// what it has already written.
func snappyBlock(out, b []byte, limit int) ([]byte, error) {
	n, k := binary.Uvarint(b)
	if k <= 0 {
		return nil, fmt.Errorf("%w: a Snappy block of no length", ErrInvalid)
	}
	size, err := intconv.Exact[int](n)
	if err != nil || size > limit-len(out) {
		return nil, fmt.Errorf("%w: a block of %d bytes after %d, past %d", ErrTooLarge, n, len(out), limit)
	}
	start, end := len(out), len(out)+size
	b = b[k:]
	for len(b) > 0 {
		tag := b[0]
		var length, offset int
		switch tag & 3 {
		case 0:
			length = int(tag>>2) + 1
			b = b[1:]
			if extra := length - 60; extra > 0 {
				if extra > 4 || len(b) < extra {
					return nil, fmt.Errorf("%w: a literal's length cut short", ErrInvalid)
				}
				length = 0
				for i := range extra {
					length |= int(b[i]) << (8 * i)
				}
				length++
				b = b[extra:]
			}
			if length <= 0 || length > len(b) || length > end-len(out) {
				return nil, fmt.Errorf("%w: a literal of %d bytes past its block", ErrInvalid, length)
			}
			out = append(out, b[:length]...)
			b = b[length:]
			continue
		case 1:
			if len(b) < 2 {
				return nil, fmt.Errorf("%w: a copy cut short", ErrInvalid)
			}
			length, offset = int(tag>>2&7)+4, int(tag>>5)<<8|int(b[1])
			b = b[2:]
		case 2:
			if len(b) < 3 {
				return nil, fmt.Errorf("%w: a copy cut short", ErrInvalid)
			}
			length, offset = int(tag>>2)+1, int(binary.LittleEndian.Uint16(b[1:]))
			b = b[3:]
		case 3:
			if len(b) < 5 {
				return nil, fmt.Errorf("%w: a copy cut short", ErrInvalid)
			}
			length, offset = int(tag>>2)+1, int(binary.LittleEndian.Uint32(b[1:]))
			b = b[5:]
		}
		if offset <= 0 || offset > len(out)-start || length > end-len(out) {
			return nil, fmt.Errorf("%w: a copy of %d bytes from %d back, outside its block", ErrInvalid, length, offset)
		}
		for range length {
			out = append(out, out[len(out)-offset])
		}
	}
	if len(out) != end {
		return nil, fmt.Errorf("%w: a block of %d bytes says %d", ErrInvalid, len(out)-start, n)
	}
	return out, nil
}

// Message is one of an object's messages: its type, which names its
// schema, and its encoded fields.
type Message struct {
	Type uint32
	Data []byte
}

// Object is an object of an archive: its identifier and its messages.
type Object struct {
	ID       uint64
	Messages []Message
}

// Objects reads the objects of an archive's data: each an ArchiveInfo
// (its length a varint before it) naming the object's identifier and
// each of its messages' type and length, the messages after it.
func Objects(data []byte) ([]Object, error) {
	var out []Object
	for len(data) > 0 {
		n, k := binary.Uvarint(data)
		size, err := intconv.Exact[int](n)
		if k <= 0 || err != nil || size > len(data)-k {
			return nil, fmt.Errorf("%w: an ArchiveInfo of %d bytes past the data's end", ErrInvalid, n)
		}
		info := data[k : k+size]
		data = data[k+size:]
		var o Object
		var infos [][2]uint64
		err = Walk(info, func(f Field) error {
			switch {
			case f.Number == 1 && f.Wire == Varint:
				o.ID = f.Value
			case f.Number == 2 && f.Wire == Bytes:
				var typ, length uint64
				if err := Walk(f.Data, func(g Field) error {
					switch {
					case g.Number == 1 && g.Wire == Varint:
						typ = g.Value
					case g.Number == 3 && g.Wire == Varint:
						length = g.Value
					}
					return nil
				}); err != nil {
					return err
				}
				infos = append(infos, [2]uint64{typ, length})
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("reading the ArchiveInfo of the object after %d: %w", len(out), err)
		}
		for _, mi := range infos {
			typ, terr := intconv.Exact[uint32](mi[0])
			length, lerr := intconv.Exact[int](mi[1])
			if terr != nil || lerr != nil || length > len(data) {
				return nil, fmt.Errorf("%w: object %d's message of type %d and %d bytes past the data's end", ErrInvalid, o.ID, mi[0], mi[1])
			}
			o.Messages = append(o.Messages, Message{Type: typ, Data: data[:length]})
			data = data[length:]
		}
		out = append(out, o)
	}
	return out, nil
}

// Wire is how a field is encoded.
type Wire uint8

// The wire types of protocol buffers.
const (
	Varint  Wire = 0
	Fixed64 Wire = 1
	Bytes   Wire = 2
	Fixed32 Wire = 5
)

// Field is a field of a message: its number, its wire type, and its
// value, a varint's or a fixed width's in Value, a length-delimited
// one's in Data.
type Field struct {
	Number int
	Wire   Wire
	Value  uint64
	Data   []byte
}

// Walk calls fn with each field of an encoded message in turn, ending
// at the first error fn returns; a message that is not well formed is
// ErrInvalid. Groups, which protocol buffers dropped, are not read.
func Walk(msg []byte, fn func(Field) error) error {
	for len(msg) > 0 {
		key, k := binary.Uvarint(msg)
		if k <= 0 || key>>3 == 0 || key>>3 > 1<<29-1 {
			return fmt.Errorf("%w: a field key cut short or out of range", ErrInvalid)
		}
		msg = msg[k:]
		f := Field{Number: int(key >> 3), Wire: Wire(key & 7)}
		switch f.Wire {
		case Varint:
			v, n := binary.Uvarint(msg)
			if n <= 0 {
				return fmt.Errorf("%w: field %d's varint cut short", ErrInvalid, f.Number)
			}
			f.Value, msg = v, msg[n:]
		case Fixed64:
			if len(msg) < 8 {
				return fmt.Errorf("%w: field %d's 64 bits cut short", ErrInvalid, f.Number)
			}
			f.Value, msg = binary.LittleEndian.Uint64(msg), msg[8:]
		case Fixed32:
			if len(msg) < 4 {
				return fmt.Errorf("%w: field %d's 32 bits cut short", ErrInvalid, f.Number)
			}
			f.Value, msg = uint64(binary.LittleEndian.Uint32(msg)), msg[4:]
		case Bytes:
			v, n := binary.Uvarint(msg)
			size, err := intconv.Exact[int](v)
			if n <= 0 || err != nil || size > len(msg)-n {
				return fmt.Errorf("%w: field %d's bytes past the message's end", ErrInvalid, f.Number)
			}
			f.Data, msg = msg[n:n+size], msg[n+size:]
		default:
			return fmt.Errorf("%w: field %d of wire type %d", ErrInvalid, f.Number, f.Wire)
		}
		if err := fn(f); err != nil {
			return err
		}
	}
	return nil
}
