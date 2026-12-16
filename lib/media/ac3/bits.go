package ac3

import "fmt"

// bits reads a bit stream most significant bit first, recording the
// first overrun instead of panicking.
type bitReader struct {
	b   []byte
	pos int // in bits
	err error
}

func (r *bitReader) reset(b []byte) {
	r.b, r.pos, r.err = b, 0, nil
}

func (r *bitReader) fail() {
	if r.err == nil {
		r.err = fmt.Errorf("bit stream ends at bit %d of %d: %w", r.pos, len(r.b)*8, ErrInvalidPacket)
	}
}

// u reads n bits, 0..32, as an unsigned integer.
func (r *bitReader) u(n int) uint32 {
	if r.err != nil {
		return 0
	}
	if n == 0 {
		return 0
	}
	if r.pos+n > len(r.b)*8 {
		r.fail()
		return 0
	}
	var v uint32
	for range n {
		v = v<<1 | uint32(r.b[r.pos>>3]>>(7-r.pos&7)&1)
		r.pos++
	}
	return v
}

// flag reads one bit.
func (r *bitReader) flag() bool { return r.u(1) != 0 }

// skip advances n bits.
func (r *bitReader) skip(n int) {
	if r.err != nil {
		return
	}
	if n < 0 || r.pos+n > len(r.b)*8 {
		r.fail()
		return
	}
	r.pos += n
}
