package avif

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// ErrMalformed is a file whose structure breaks ISO/IEC 14496-12, HEIF
// or the AVIF specification; errors wrap it with what was being read
// and where.
var ErrMalformed = errors.New("malformed AVIF")

// ErrUnsupported is a well-formed file using something this package
// does not decode; errors wrap it with what.
var ErrUnsupported = errors.New("unsupported AVIF")

func malformed(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformed, fmt.Sprintf(format, args...))
}

func unsupported(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrUnsupported, fmt.Sprintf(format, args...))
}

// box is an ISO BMFF box: its four-character type, its payload and the
// payload's offset in the file, which errors name.
type box struct {
	typ  string
	body []byte
	off  int
}

// eachBox calls fn for each box the payload b, at offset off of the
// file, holds, in order. A box must fit what is left of b; a size of 0
// (to the end) is allowed at the file's top level only.
func eachBox(b []byte, off int, topLevel bool, fn func(box) error) error {
	for pos := 0; pos < len(b); {
		rest := b[pos:]
		if len(rest) < 8 {
			return malformed("%d bytes at offset %d, short of a box header", len(rest), off+pos)
		}
		size, hdr := uint64(binary.BigEndian.Uint32(rest)), 8
		typ := string(rest[4:8])
		switch size {
		case 0:
			if !topLevel {
				return malformed("box %q at offset %d runs to the end of its parent", typ, off+pos)
			}
			size = uint64(len(rest))
		case 1:
			if len(rest) < 16 {
				return malformed("box %q at offset %d is short of its 64-bit size", typ, off+pos)
			}
			size, hdr = binary.BigEndian.Uint64(rest[8:]), 16
		}
		if typ == "uuid" {
			hdr += 16
		}
		if size < uint64(hdr) || size > uint64(len(rest)) {
			return malformed("box %q at offset %d is %d bytes, in %d", typ, off+pos, size, len(rest))
		}
		if err := fn(box{typ: typ, body: rest[hdr:size], off: off + pos + hdr}); err != nil {
			return err
		}
		pos += intconv.Must[int](size)
	}
	return nil
}

// fields reads big-endian fields from a box payload. A read past the
// end sets the error the first such read describes and yields zeros;
// done reports it.
type fields struct {
	b   []byte
	box string
	err error
}

func newFields(bx box) *fields { return &fields{b: bx.body, box: bx.typ} }

func (f *fields) take(n int, what string) []byte {
	if f.err != nil {
		return nil
	}
	if n < 0 || n > len(f.b) {
		f.err = malformed("%s: %d bytes left, short of its %s", f.box, len(f.b), what)
		f.b = nil
		return nil
	}
	v := f.b[:n]
	f.b = f.b[n:]
	return v
}

func (f *fields) u8(what string) uint8 {
	if v := f.take(1, what); v != nil {
		return v[0]
	}
	return 0
}

func (f *fields) u16(what string) uint16 {
	if v := f.take(2, what); v != nil {
		return binary.BigEndian.Uint16(v)
	}
	return 0
}

func (f *fields) u32(what string) uint32 {
	if v := f.take(4, what); v != nil {
		return binary.BigEndian.Uint32(v)
	}
	return 0
}

func (f *fields) u64(what string) uint64 {
	if v := f.take(8, what); v != nil {
		return binary.BigEndian.Uint64(v)
	}
	return 0
}

// uint reads an unsigned field of n bytes: 0, 4 or 8, as iloc sizes
// fields.
func (f *fields) uint(n int, what string) uint64 {
	switch n {
	case 0:
		return 0
	case 4:
		return uint64(f.u32(what))
	}
	return f.u64(what)
}

// full reads a full box's version and flags.
func (f *fields) full() (uint8, uint32) {
	v := f.u32("version and flags")
	return uint8(v >> 24), v & 0xffffff
}

// fullVersion reads a full box's version and flags, the version one of
// versions.
func (f *fields) fullVersion(versions ...uint8) (uint8, uint32) {
	v, flags := f.full()
	if f.err != nil {
		return 0, 0
	}
	if slices.Contains(versions, v) {
		return v, flags
	}
	f.err = unsupported("%s version %d", f.box, v)
	return 0, 0
}

// cstring reads a NUL-terminated string.
func (f *fields) cstring(what string) string {
	if f.err != nil {
		return ""
	}
	for i, c := range f.b {
		if c == 0 {
			s := string(f.b[:i])
			f.b = f.b[i+1:]
			return s
		}
	}
	f.err = malformed("%s: its %s is not NUL-terminated", f.box, what)
	f.b = nil
	return ""
}

// done is the first short read's error, or one for bytes left over
// when exact.
func (f *fields) done(exact bool) error {
	if f.err == nil && exact && len(f.b) != 0 {
		return malformed("%s: %d bytes past its fields", f.box, len(f.b))
	}
	return f.err
}

// checkedSum is a + b, false when it overflows an int.
func checkedSum(a, b uint64) (int, bool) {
	if a > math.MaxInt || b > math.MaxInt-a {
		return 0, false
	}
	return intconv.Must[int](a + b), true
}
