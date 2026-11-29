package obu

import "math/bits"

// GetBits is dav1d's GetBits: an MSB-first bit reader over one OBU. A read
// past the end sets Error and yields zero bits, as dav1d's does.
type GetBits struct {
	state    uint64
	bitsLeft int
	Error    bool
	data     []byte
	pos      int
}

// Init points the reader at data.
func (c *GetBits) Init(data []byte) {
	*c = GetBits{data: data}
}

// Remaining is the unread bytes once the reader is byte aligned.
func (c *GetBits) Remaining() []byte { return c.data[c.pos:] }

// SetEnd shortens the readable data to n bytes from the current byte.
func (c *GetBits) SetEnd(n int) { c.data = c.data[:c.pos+n] }

// BytePos is the index of the next unread byte.
func (c *GetBits) BytePos() int { return c.pos }

// Len is the length of the readable data.
func (c *GetBits) Len() int { return len(c.data) }

// BitPos is dav1d_get_bits_pos: the bit position from the start.
func (c *GetBits) BitPos() int { return c.pos*8 - c.bitsLeft }

// Bit is dav1d_get_bit.
func (c *GetBits) Bit() bool { return c.bit() != 0 }

func (c *GetBits) bit() uint32 {
	if c.bitsLeft == 0 {
		if c.pos >= len(c.data) {
			c.Error = true
		} else {
			state := uint32(c.data[c.pos])
			c.pos++
			c.bitsLeft = 7
			c.state = uint64(state) << 57
			return state >> 7
		}
	}
	state := c.state
	c.bitsLeft--
	c.state = state << 1
	return uint32(state >> 63)
}

func (c *GetBits) refill(n int) {
	var state uint32
	for {
		if c.pos >= len(c.data) {
			c.Error = true
			if state != 0 {
				break
			}
			return
		}
		state = state<<8 | uint32(c.data[c.pos])
		c.pos++
		c.bitsLeft += 8
		if n <= c.bitsLeft {
			break
		}
	}
	c.state |= uint64(state) << (64 - c.bitsLeft)
}

// Bits is dav1d_get_bits: n (1..32) bits, unsigned.
func (c *GetBits) Bits(n int) uint32 {
	if uint(n) > uint(c.bitsLeft) {
		c.refill(n)
	}
	state := c.state
	c.bitsLeft -= n
	c.state = state << n
	return uint32(state >> (64 - n))
}

// SBits is dav1d_get_sbits: n (1..32) bits, two's complement.
func (c *GetBits) SBits(n int) int32 {
	if uint(n) > uint(c.bitsLeft) {
		c.refill(n)
	}
	state := c.state
	c.bitsLeft -= n
	c.state = state << n
	return int32(int64(state) >> (64 - n))
}

// Uleb128 is dav1d_get_uleb128; a value past 32 bits sets Error.
func (c *GetBits) Uleb128() uint32 {
	var val uint64
	i := 0
	more := uint32(0)
	for {
		v := c.Bits(8)
		more = v & 0x80
		val |= uint64(v&0x7f) << i
		i += 7
		if more == 0 || i >= 56 {
			break
		}
	}
	if val > 0xffffffff || more != 0 {
		c.Error = true
		return 0
	}
	return uint32(val)
}

// Uniform is dav1d_get_uniform: a value in 0..max-1, max > 1.
func (c *GetBits) Uniform(max uint32) uint32 {
	l := bits.Len32(max)
	m := uint32(1)<<l - max
	v := c.Bits(l - 1)
	if v < m {
		return v
	}
	return v<<1 - m + c.bit()
}

// Vlc is dav1d_get_vlc; 32 leading zeros give 0xffffffff.
func (c *GetBits) Vlc() uint32 {
	if c.bit() != 0 {
		return 0
	}
	nBits := 0
	for {
		nBits++
		if nBits == 32 {
			return 0xffffffff
		}
		if c.bit() != 0 {
			break
		}
	}
	return (uint32(1)<<nBits - 1) + c.Bits(nBits)
}

func invRecenter(r, v uint32) uint32 {
	switch {
	case v > r<<1:
		return v
	case v&1 == 0:
		return v>>1 + r
	default:
		return r - (v+1)>>1
	}
}

func (c *GetBits) subexpU(ref, n uint32) uint32 {
	var v uint32
	for i := 0; ; i++ {
		b := 3
		if i != 0 {
			b = 3 + i - 1
		}
		if n < v+3*(1<<b) {
			v += c.Uniform(n - v + 1)
			break
		}
		if c.bit() == 0 {
			v += c.Bits(b)
			break
		}
		v += 1 << b
	}
	if ref*2 <= n {
		return invRecenter(ref, v)
	}
	return n - invRecenter(n-ref, v)
}

// Subexp is dav1d_get_bits_subexp.
func (c *GetBits) Subexp(ref int, n uint) int {
	return int(c.subexpU(uint32(ref+(1<<n)), 2<<n)) - (1 << n)
}

// ByteAlign is dav1d_bytealign_get_bits.
func (c *GetBits) ByteAlign() {
	c.bitsLeft = 0
	c.state = 0
}

// Aligned reports whether no bits of a started byte remain unread.
func (c *GetBits) Aligned() bool { return c.bitsLeft == 0 }
