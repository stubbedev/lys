package archive

import (
	"encoding/binary"
	"math/bits"
)

// BLAKE2sp, the hash RAR 5 may check files with instead of CRC32:
// eight BLAKE2s leaves of fanout 8 and depth 2 hash the input's
// 64-byte blocks in turn, the last leaf marked as the last node, and
// a root of node depth 1, also the last node, hashes their digests.
// golang.org/x/crypto's blake2s sets no tree parameters, so the
// compression is written here.
const (
	blake2sBlock  = 64
	blake2sSize   = 32
	blake2spLeafs = 8
)

var blake2sIV = [8]uint32{0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19}

var blake2sSigma = [10][16]byte{
	{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
	{14, 10, 4, 8, 9, 15, 13, 6, 1, 12, 0, 2, 11, 7, 5, 3},
	{11, 8, 12, 0, 5, 2, 15, 13, 10, 14, 3, 6, 7, 1, 9, 4},
	{7, 9, 3, 1, 13, 12, 11, 14, 2, 6, 5, 10, 4, 0, 15, 8},
	{9, 0, 5, 7, 2, 4, 10, 15, 14, 1, 11, 12, 6, 8, 3, 13},
	{2, 12, 6, 10, 0, 11, 8, 3, 4, 13, 7, 5, 15, 14, 1, 9},
	{12, 5, 1, 15, 14, 13, 4, 10, 0, 7, 6, 3, 9, 2, 8, 11},
	{13, 11, 7, 14, 12, 1, 3, 9, 5, 0, 15, 4, 8, 6, 2, 10},
	{6, 15, 14, 9, 11, 3, 0, 8, 12, 2, 13, 7, 1, 4, 10, 5},
	{10, 2, 8, 4, 7, 6, 1, 5, 15, 11, 9, 14, 3, 12, 13, 0},
}

// blake2s is one BLAKE2s node: its chain value, the bytes it took, the
// block held back for the last compression, and whether it is the last
// node of its level.
type blake2s struct {
	h    [8]uint32
	t    uint64
	buf  [blake2sBlock]byte
	n    int
	last bool
}

// init starts the node of the tree parameters: fanout 8, depth 2, a
// 32-byte digest of 32-byte inner digests, at offset in its level of
// depth.
func (s *blake2s) init(offset uint32, depth byte, last bool) {
	s.h = blake2sIV
	s.h[0] ^= blake2sSize | blake2spLeafs<<16 | 2<<24
	s.h[2] ^= offset
	s.h[3] ^= uint32(depth)<<16 | blake2sSize<<24
	s.t, s.n, s.last = 0, 0, last
}

func (s *blake2s) write(p []byte) {
	for len(p) > 0 {
		if s.n == blake2sBlock {
			s.t += blake2sBlock
			s.compress(false)
			s.n = 0
		}
		k := copy(s.buf[s.n:], p)
		s.n += k
		p = p[k:]
	}
}

func (s *blake2s) sum() [blake2sSize]byte {
	s.t += uint64(s.n) //nolint:gosec // at most a block
	clear(s.buf[s.n:])
	s.compress(true)
	var out [blake2sSize]byte
	for i, v := range s.h {
		binary.LittleEndian.PutUint32(out[4*i:], v)
	}
	return out
}

func (s *blake2s) compress(final bool) {
	var m [16]uint32
	for i := range m {
		m[i] = binary.LittleEndian.Uint32(s.buf[4*i:])
	}
	v := [16]uint32{}
	copy(v[:8], s.h[:])
	copy(v[8:], blake2sIV[:])
	v[12] ^= uint32(s.t) //nolint:gosec // the counter's low word
	v[13] ^= uint32(s.t >> 32)
	if final {
		v[14] = ^v[14]
		if s.last {
			v[15] = ^v[15]
		}
	}
	g := func(a, b, c, d int, x, y uint32) {
		v[a] += v[b] + x
		v[d] = bits.RotateLeft32(v[d]^v[a], -16)
		v[c] += v[d]
		v[b] = bits.RotateLeft32(v[b]^v[c], -12)
		v[a] += v[b] + y
		v[d] = bits.RotateLeft32(v[d]^v[a], -8)
		v[c] += v[d]
		v[b] = bits.RotateLeft32(v[b]^v[c], -7)
	}
	for _, s := range blake2sSigma {
		g(0, 4, 8, 12, m[s[0]], m[s[1]])
		g(1, 5, 9, 13, m[s[2]], m[s[3]])
		g(2, 6, 10, 14, m[s[4]], m[s[5]])
		g(3, 7, 11, 15, m[s[6]], m[s[7]])
		g(0, 5, 10, 15, m[s[8]], m[s[9]])
		g(1, 6, 11, 12, m[s[10]], m[s[11]])
		g(2, 7, 8, 13, m[s[12]], m[s[13]])
		g(3, 4, 9, 14, m[s[14]], m[s[15]])
	}
	for i := range s.h {
		s.h[i] ^= v[i] ^ v[i+8]
	}
}

// blake2sp hashes what is written to it with BLAKE2sp.
type blake2sp struct {
	leaves [blake2spLeafs]blake2s
	// at is how far into the stripe of a block for each leaf the
	// input is.
	at int
}

func newBlake2sp() *blake2sp {
	h := &blake2sp{}
	for i := range h.leaves {
		h.leaves[i].init(uint32(i), 0, i == blake2spLeafs-1)
	}
	return h
}

func (h *blake2sp) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		leaf := h.at / blake2sBlock
		k := min(len(p), blake2sBlock-h.at%blake2sBlock)
		h.leaves[leaf].write(p[:k])
		p = p[k:]
		h.at = (h.at + k) % (blake2sBlock * blake2spLeafs)
	}
	return n, nil
}

func (h *blake2sp) Sum() [blake2sSize]byte {
	var root blake2s
	root.init(0, 1, true)
	for i := range h.leaves {
		d := h.leaves[i].sum()
		root.write(d[:])
	}
	return root.sum()
}
