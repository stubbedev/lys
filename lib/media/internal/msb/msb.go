// Package msb reads bits most significant first, what the AAC, FLAC,
// MP3 and ALAC decoders share, through a 64-bit cache. Past the end of
// its bytes a Reader reads zeros and its position counts on, so a
// decoder reads without checking each read and asks Overrun at its own
// boundaries.
package msb

import (
	"encoding/binary"
	"math/bits"
)

// MaxPeek is the most bits one Peek or Read takes.
const MaxPeek = 56

// Reader reads a byte slice's bits. The zero Reader reads nothing but
// zeros; Reset gives it bytes. A Reader belongs to one goroutine.
type Reader struct {
	b []byte
	// next is the byte the cache loads next, n the bits it holds from
	// its top; the bits under them are the stream's or zero.
	next  int
	cache uint64
	n     uint
}

// Reset reads b from its start.
func (r *Reader) Reset(b []byte) { *r = Reader{b: b} }

// Seek moves to bit pos, which may lie past the end.
func (r *Reader) Seek(pos int) {
	r.next, r.cache, r.n = pos>>3, 0, 0
	r.refill()
	r.Skip(uint(pos & 7))
}

// refill loads the cache with at least MaxPeek bits.
func (r *Reader) refill() {
	if r.next >= 0 && r.next+8 <= len(r.b) {
		r.cache |= binary.BigEndian.Uint64(r.b[r.next:]) >> r.n
		k := (63 - r.n) >> 3
		r.next += int(k)
		r.n += k << 3
		return
	}
	for r.n <= MaxPeek {
		var c byte
		if r.next >= 0 && r.next < len(r.b) {
			c = r.b[r.next]
		}
		r.next++
		r.cache |= uint64(c) << (MaxPeek - r.n)
		r.n += 8
	}
}

// Peek is the next k bits, k at most MaxPeek, without consuming them.
func (r *Reader) Peek(k uint) uint64 {
	if r.n < k {
		r.refill()
	}
	return r.cache >> (64 - k)
}

// Skip consumes k bits, any number of them.
func (r *Reader) Skip(k uint) {
	if k > r.n {
		r.skipFar(k)
		return
	}
	r.cache <<= k
	r.n -= k
}

// skipFar consumes more bits than the cache holds, out of line so Skip
// inlines.
//
//go:noinline
func (r *Reader) skipFar(k uint) { r.Seek(r.Pos() + int(k)) }

// Read consumes and returns the next k bits, k at most MaxPeek.
func (r *Reader) Read(k uint) uint64 {
	if r.n < k {
		r.refill()
	}
	v := r.cache >> (64 - k)
	r.cache <<= k
	r.n -= k
	return v
}

// Signed consumes the next k bits, k at most MaxPeek, as a two's
// complement number.
func (r *Reader) Signed(k uint) int64 {
	if k == 0 {
		return 0
	}
	return int64(r.Read(k)<<(64-k)) >> (64 - k) //nolint:gosec // reinterpreting the sign-extended bits
}

// Int is Read as an int.
func (r *Reader) Int(k uint) int { return int(r.Read(k)) } //nolint:gosec // at most MaxPeek bits

// Flag consumes one bit and reports whether it is set.
func (r *Reader) Flag() bool { return r.Read(1) == 1 }

// Unary counts the zero bits before the next one bit, which it
// consumes. Past the end there is no one bit: it stops there, Overrun
// set, and returns the zeros it counted.
func (r *Reader) Unary() int {
	count := 0
	for {
		if r.n == 0 {
			if r.next >= len(r.b) {
				r.next = max(r.next, len(r.b)+1)
				return count
			}
			r.refill()
		}
		if z := uint(bits.LeadingZeros64(r.cache)); z < r.n {
			r.cache <<= z + 1
			r.n -= z + 1
			return count + int(z)
		}
		count += int(r.n)
		r.cache, r.n = 0, 0
	}
}

// Align moves to the next byte boundary.
func (r *Reader) Align() { r.Skip(uint(-r.Pos() & 7)) }

// Pos is the position of the next bit.
func (r *Reader) Pos() int { return r.next*8 - int(r.n) }

// Left is the bits not yet read, negative past the end.
func (r *Reader) Left() int { return len(r.b)*8 - r.Pos() }

// Overrun reports whether the reads took bits past the end.
func (r *Reader) Overrun() bool { return r.Left() < 0 }
