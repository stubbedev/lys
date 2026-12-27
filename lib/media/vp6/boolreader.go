package vp6

import (
	"encoding/binary"
	"math/bits"
)

// evenOdds is the probability of a bit that is as likely one as zero.
const evenOdds = 128

// boolReader reads the BoolCoder's bits (section 7.3). Past its bytes it
// reads zeros.
type boolReader struct {
	b []byte
	// window holds the bits not yet consumed from its top down, held of
	// them the stream's; held is negative once more were consumed than
	// there are.
	window uint64
	held   int
	span   uint32
}

func newBoolReader(b []byte) boolReader {
	return boolReader{b: b, span: 0xff}
}

// fill tops the window up to more than the eight bits a decision takes.
func (r *boolReader) fill() {
	if len(r.b) >= 8 {
		r.window |= binary.BigEndian.Uint64(r.b) >> uint(r.held)
		n := (63 - r.held) >> 3
		r.b = r.b[n:]
		r.held += n << 3
		return
	}
	for len(r.b) > 0 && r.held <= 56 {
		r.window |= uint64(r.b[0]) << uint(56-r.held)
		r.b = r.b[1:]
		r.held += 8
	}
}

// bit reads a bit that is zero with probability p of 256.
func (r *boolReader) bit(p uint8) bool {
	if r.held < 8 && len(r.b) > 0 {
		r.fill()
	}
	split := 1 + (r.span-1)*uint32(p)>>8
	top := uint64(split) << 56
	one := r.window >= top
	if one {
		r.window -= top
		r.span -= split
	} else {
		r.span = split
	}
	shift := bits.LeadingZeros8(uint8(r.span)) //nolint:gosec // a span is at most 255
	r.span <<= uint(shift)
	r.window <<= uint(shift)
	r.held -= shift
	return one
}

// digit is bit as a number.
func (r *boolReader) digit(p uint8) int32 {
	if r.bit(p) {
		return 1
	}
	return 0
}

func (r *boolReader) flag() bool { return r.bit(evenOdds) }

// number reads n even bits, the most significant first.
func (r *boolReader) number(n int) int32 {
	var v int32
	for range n {
		v = v<<1 | r.digit(evenOdds)
	}
	return v
}

// probability reads a new probability, coded as its upper seven bits.
func (r *boolReader) probability() uint8 {
	return uint8(max(1, r.number(7)<<1)) //nolint:gosec // seven bits doubled
}

// update replaces p by a new probability where a bit of probability
// odds says so, and reports whether it did.
func (r *boolReader) update(p *uint8, odds uint8) bool {
	if !r.bit(odds) {
		return false
	}
	*p = r.probability()
	return true
}

// overrun reports whether the bits read were more than there are.
func (r *boolReader) overrun() bool { return r.held < 0 }
