package alac

import (
	"encoding/binary"
	"math/bits"
)

// bitReader reads a packet's bits most significant first, by position,
// so a decoder can come back to bits it skipped. Reading past the end
// yields zeros; overrun tells the decoder to fail the packet.
type bitReader struct {
	b   []byte
	pos int
}

func (r *bitReader) reset(b []byte) { *r = bitReader{b: b} }

// peek is the next n bits, at most 32, without consuming them.
func (r *bitReader) peek(n uint) uint32 {
	i := r.pos >> 3
	var w uint64
	if i+8 <= len(r.b) {
		w = binary.BigEndian.Uint64(r.b[i:])
	} else {
		for k := range 8 {
			w <<= 8
			if i+k < len(r.b) {
				w |= uint64(r.b[i+k])
			}
		}
	}
	return uint32(w << (r.pos & 7) >> (64 - n)) //nolint:gosec // at most 32 bits are left
}

func (r *bitReader) skip(n int) { r.pos += n }

// read consumes and returns the next n bits, at most 32.
func (r *bitReader) read(n uint) uint32 {
	v := r.peek(n)
	r.skip(int(n))
	return v
}

// signed consumes the next n bits, at most 32, as a two's complement
// number.
func (r *bitReader) signed(n uint) int32 {
	return int32(r.read(n)<<(32-n)) >> (32 - n) //nolint:gosec // reinterpreting the sign-extended bits
}

// ones consumes the one bits that come next, up to most of them.
func (r *bitReader) ones(most uint) uint32 {
	v := r.peek(most) << (32 - most)
	n := min(uint32(bits.LeadingZeros32(^v)), uint32(most)) //nolint:gosec // at most 32
	r.skip(int(n))
	return n
}

// align moves to the next byte boundary.
func (r *bitReader) align() { r.pos = (r.pos + 7) &^ 7 }

// overrun reports whether the reads took bits past the packet's end.
func (r *bitReader) overrun() bool { return r.pos > 8*len(r.b) }

// atEnd reports whether no bit of the packet is left to read.
func (r *bitReader) atEnd() bool { return r.pos >= 8*len(r.b) }
