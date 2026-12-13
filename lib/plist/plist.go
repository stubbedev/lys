// Package plist reads Apple's property lists into Go values: binary ones
// (bplist00), their trailer and offset table and each object they lead
// to, and XML ones. It bounds what it reads by the file it reads: every
// offset and count must lie within it, and an object that refers to
// itself, at any depth, is refused.
package plist

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"time"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
)

// ErrInvalid is a property list that is not one, or is damaged.
var ErrInvalid = errors.New("plist: invalid property list")

// maxDepth bounds how deeply containers nest, and maxVisits the objects
// read in all, an object referred to from several places read at each.
const (
	maxDepth  = 512
	maxVisits = 1 << 20
)

// Dict is a dictionary's entries in the order its file holds them; a
// key a file repeats is kept each time.
type Dict []Entry

// Entry is a dictionary's key and its value.
type Entry struct {
	Key   string
	Value any
}

// Get is the value of the dictionary's first entry of key, false for
// none.
func (d Dict) Get(key string) (any, bool) {
	for _, e := range d {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

// UID is a keyed archiver's reference to an object.
type UID uint64

// epoch is the moment a property list's dates count from, 2001-01-01
// UTC, in Unix seconds.
const epoch = 978307200

// Parse reads a binary property list's top object: nil, a bool, an
// int64 (an unsigned 64-bit one as its bits), a float64, a time.Time, []byte, a
// string, a UID, []any (arrays and sets) or a Dict (whose keys
// must be strings).
func Parse(b []byte) (any, error) {
	if len(b) < 8+32 || string(b[:8]) != "bplist00" {
		return nil, fmt.Errorf("%w: no bplist00 header and trailer", ErrInvalid)
	}
	t := b[len(b)-32:]
	offSize, refSize := int(t[6]), int(t[7])
	count, top, table := binary.BigEndian.Uint64(t[8:]), binary.BigEndian.Uint64(t[16:]), binary.BigEndian.Uint64(t[24:])
	body := intconv.Must[uint64](len(b) - 32)
	if offSize < 1 || offSize > 8 || refSize < 1 || refSize > 8 || count == 0 || top >= count || table < 8 || table > body ||
		count > (body-table)/uint64(offSize) {
		return nil, fmt.Errorf("%w: a trailer of %d objects, top %d, table at %d, outside the file", ErrInvalid, count, top, table)
	}
	p := &parser{b: b[:body], offsets: b[table:body], offSize: offSize, refSize: refSize, count: count, open: map[uint64]bool{}}
	return p.object(top, 0)
}

// parser reads a property list's objects.
type parser struct {
	b                []byte
	offsets          []byte
	offSize, refSize int
	count            uint64
	open             map[uint64]bool
	visits           int
}

// beUint reads a big-endian unsigned integer of n bytes.
func beUint(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}

// object reads object i, depth containers deep.
func (p *parser) object(i uint64, depth int) (any, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("%w: containers nested past %d", ErrInvalid, maxDepth)
	}
	if i >= p.count {
		return nil, fmt.Errorf("%w: a reference to object %d of %d", ErrInvalid, i, p.count)
	}
	if p.visits++; p.visits > maxVisits {
		return nil, fmt.Errorf("%w: more than %d objects read", ErrInvalid, maxVisits)
	}
	size := intconv.Must[uint64](p.offSize)
	at, err := intconv.Exact[int](beUint(p.offsets[i*size : (i+1)*size]))
	if err != nil || at < 8 || at >= len(p.b) {
		return nil, fmt.Errorf("%w: object %d at an offset outside the file", ErrInvalid, i)
	}
	marker := p.b[at]
	kind, low := marker>>4, int(marker&0xF)
	rest := p.b[at+1:]
	switch kind {
	case 0x0:
		switch marker {
		case 0x00:
			return nil, nil
		case 0x08:
			return false, nil
		case 0x09:
			return true, nil
		}
		return nil, fmt.Errorf("%w: object %d of marker %#x", ErrInvalid, i, marker)
	case 0x1:
		n := 1 << low
		if n > 16 || n > len(rest) {
			return nil, fmt.Errorf("%w: object %d an integer of %d bytes", ErrInvalid, i, n)
		}
		if n == 16 {
			rest = rest[8:16]
			n = 8
		}
		return intconv.Int64Bits(beUint(rest[:n])), nil
	case 0x2, 0x3:
		n := 1 << low
		if kind == 0x3 {
			n = 8
		}
		if (n != 4 && n != 8) || n > len(rest) {
			return nil, fmt.Errorf("%w: object %d a real of %d bytes", ErrInvalid, i, n)
		}
		f := float64(math.Float32frombits(binary.BigEndian.Uint32(rest)))
		if n == 8 {
			f = math.Float64frombits(binary.BigEndian.Uint64(rest))
		}
		if kind == 0x3 {
			if math.IsNaN(f) || math.IsInf(f, 0) || math.Abs(f) > 1e15 {
				return nil, fmt.Errorf("%w: object %d a date out of range", ErrInvalid, i)
			}
			return time.Unix(epoch, 0).UTC().Add(time.Duration(float64(f * float64(time.Second)))), nil
		}
		return f, nil
	case 0x8:
		if low+1 > len(rest) {
			return nil, fmt.Errorf("%w: object %d a UID cut short", ErrInvalid, i)
		}
		return UID(beUint(rest[:low+1])), nil
	}
	n, rest, err := p.countOf(low, rest)
	if err != nil {
		return nil, fmt.Errorf("object %d: %w", i, err)
	}
	switch kind {
	case 0x4:
		if n > len(rest) {
			return nil, fmt.Errorf("%w: object %d data of %d bytes past the file", ErrInvalid, i, n)
		}
		return rest[:n], nil
	case 0x5:
		if n > len(rest) {
			return nil, fmt.Errorf("%w: object %d a string of %d bytes past the file", ErrInvalid, i, n)
		}
		return string(rest[:n]), nil
	case 0x6:
		if n > len(rest)/2 {
			return nil, fmt.Errorf("%w: object %d a string of %d units past the file", ErrInvalid, i, n)
		}
		units := make([]uint16, n)
		for k := range units {
			units[k] = binary.BigEndian.Uint16(rest[2*k:])
		}
		return string(utf16.Decode(units)), nil
	case 0xA, 0xC, 0xD:
		refs := n
		if kind == 0xD {
			refs = 2 * n
		}
		if refs > len(rest)/p.refSize {
			return nil, fmt.Errorf("%w: object %d a container of %d references past the file", ErrInvalid, i, refs)
		}
		if p.open[i] {
			return nil, fmt.Errorf("%w: object %d holds itself", ErrInvalid, i)
		}
		p.open[i] = true
		defer delete(p.open, i)
		ref := func(k int) uint64 { return beUint(rest[k*p.refSize : (k+1)*p.refSize]) }
		if kind != 0xD {
			out := make([]any, n)
			for k := range out {
				if out[k], err = p.object(ref(k), depth+1); err != nil {
					return nil, err
				}
			}
			return out, nil
		}
		out := make(Dict, n)
		for k := range n {
			key, err := p.object(ref(k), depth+1)
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("%w: object %d a dictionary of a key that is no string", ErrInvalid, i)
			}
			out[k].Key = name
			if out[k].Value, err = p.object(ref(n+k), depth+1); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: object %d of marker %#x", ErrInvalid, i, marker)
}

// countOf is a container's or a string's count: its marker's low nibble,
// or the integer object after it for 0xF; and what follows it.
func (p *parser) countOf(low int, rest []byte) (int, []byte, error) {
	if low != 0xF {
		return low, rest, nil
	}
	if len(rest) < 1 || rest[0]>>4 != 0x1 {
		return 0, nil, fmt.Errorf("%w: a count that is no integer", ErrInvalid)
	}
	n := 1 << (rest[0] & 0xF)
	if n > 8 || 1+n > len(rest) {
		return 0, nil, fmt.Errorf("%w: a count of %d bytes", ErrInvalid, n)
	}
	v, err := intconv.Exact[int](beUint(rest[1 : 1+n]))
	if err != nil || v > len(p.b) {
		return 0, nil, fmt.Errorf("%w: a count of %d past the file", ErrInvalid, beUint(rest[1:1+n]))
	}
	return v, rest[1+n:], nil
}
