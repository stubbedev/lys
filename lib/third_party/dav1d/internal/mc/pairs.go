package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// The 8-tap filters of even-width blocks compute two adjacent outputs per
// multiplication: a pair holds one in each 32-bit half of a uint64, and
// since the products and sums wrap modulo 2^64, the sum of a pair is the
// pair of the sums, the high half off by the low half's borrow, which
// unpack takes back. Every sum dav1d's filters form fits in 31 bits.

// lanes multiplies a value into both halves of a pair.
const lanes = 1<<32 | 1

func pack(lo, hi int) uint64 {
	return uint64(lo) + uint64(hi)<<32
}

func unpack(t uint64) (lo, hi int) {
	l := int32(uint32(t))
	return int(l), int(int64(t-uint64(int64(l))) >> 32)
}

// pairTaps is a filter's coefficients as the wrapping multipliers of pairs.
type pairTaps [8]uint64

func pairTapsOf(f *taps) pairTaps {
	var p pairTaps
	for i, c := range f {
		p[i] = uint64(c)
	}
	return p
}

// pairRing is a vertical filter's window over rows of n pairs: row y of
// the block's support lives in buf at (y&7)·n.
type pairRing struct {
	buf []uint64
	n   int
}

func (m *pairRing) row(y int) []uint64 {
	o := (y & 7) * m.n
	return m.buf[o : o+m.n : o+m.n]
}

func (m *pairRing) rows(y int) [8][]uint64 {
	var r [8][]uint64
	for k := range r {
		r[k] = m.row(y + k)
	}
	return r
}

// hSums sets each of dst to the pair of horizontal filter sums, plus rnd,
// of two outputs from s, whose first sample is three left of the first
// output's. A window of packed sample pairs slides along s, so that each
// is packed once.
func hSums[P levels.Pixel](dst []uint64, s []P, f *pairTaps, rnd int) {
	f0, f1, f2, f3, f4, f5, f6, f7 := f[0], f[1], f[2], f[3], f[4], f[5], f[6], f[7]
	r := uint64(rnd) * lanes
	s = s[:2*len(dst)+7]
	q0, q1, q2, q3 := packAt(s, 0), packAt(s, 1), packAt(s, 2), packAt(s, 3)
	q4, q5, q6 := packAt(s, 4), packAt(s, 5), packAt(s, 6)
	for i := range dst {
		p := s[2*i+7 : 2*i+10 : 2*i+10]
		a7, a8, a9 := uint64(p[0]), uint64(p[1]), uint64(p[2])
		q7, q8 := a7|a8<<32, a8|a9<<32
		dst[i] = f0*q0 + f1*q1 + f2*q2 + f3*q3 + f4*q4 + f5*q5 + f6*q6 + f7*q7 + r
		q0, q1, q2, q3, q4, q5, q6 = q2, q3, q4, q5, q6, q7, q8
	}
}

func packAt[P levels.Pixel](s []P, i int) uint64 {
	return uint64(s[i]) | uint64(s[i+1])<<32
}

// vSums sets each of dst to the pair of vertical filter sums, plus rnd, of
// the pairs of the eight rows r.
func vSums(dst []uint64, r *[8][]uint64, f *pairTaps, rnd int) {
	f0, f1, f2, f3, f4, f5, f6, f7 := f[0], f[1], f[2], f[3], f[4], f[5], f[6], f[7]
	rr := uint64(rnd) * lanes
	n := len(dst)
	r0, r1, r2, r3, r4, r5, r6, r7 := r[0][:n], r[1][:n], r[2][:n], r[3][:n], r[4][:n], r[5][:n], r[6][:n], r[7][:n]
	for i := range dst {
		dst[i] = f0*r0[i] + f1*r1[i] + f2*r2[i] + f3*r3[i] + f4*r4[i] + f5*r5[i] + f6*r6[i] + f7*r7[i] + rr
	}
}

// sumsToMid shifts pairs of sums into pairs of intermediates in place.
func sumsToMid(sums []uint64, sh uint) {
	for i, t := range sums {
		lo, hi := unpack(t)
		sums[i] = pack(int(int16(lo>>(sh&63))), int(int16(hi>>(sh&63))))
	}
}

// sink takes the pairs of sums of the 8-tap filters' outputs, shifted by
// sh: into the pixels of dst, clipped to bitdepthMax, or, with dst nil,
// into the intermediates of tmp less bias, w to a row.
type sink[P levels.Pixel] struct {
	dst               []P
	dstStride         int
	tmp               []int16
	w                 int
	sh                uint
	bitdepthMax, bias int
}

// store takes sums whose first output is at index at, each next pair
// step after the last.
func (k *sink[P]) store(sums []uint64, at, step int) {
	sh := k.sh & 63
	if d := k.dst; d != nil {
		bitdepthMax := k.bitdepthMax
		for _, t := range sums {
			lo, hi := unpack(t)
			o := d[at : at+2 : at+2]
			o[0] = P(min(max(lo>>sh, 0), bitdepthMax))
			o[1] = P(min(max(hi>>sh, 0), bitdepthMax))
			at += step
		}
		return
	}
	tmp, bias := k.tmp, k.bias
	for _, t := range sums {
		lo, hi := unpack(t)
		o := tmp[at : at+2 : at+2]
		o[0] = int16(lo>>sh - bias)
		o[1] = int16(hi>>sh - bias)
		at += step
	}
}

// row takes the pairs of sums of output row y.
func (k *sink[P]) row(y int, sums []uint64) {
	if k.dst != nil {
		k.store(sums, y*k.dstStride, 2)
		return
	}
	k.store(sums, y*k.w, 2)
}

// column takes the pairs of sums of outputs 2i and 2i+1 of each row.
func (k *sink[P]) column(i int, sums []uint64) {
	if k.dst != nil {
		k.store(sums, 2*i, k.dstStride)
		return
	}
	k.store(sums, 2*i, k.w)
}
