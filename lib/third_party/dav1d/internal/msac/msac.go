// Package msac is dav1d 1.5.3's src/msac.c: the multi-symbol arithmetic
// decoder of AV1 tile data, with adaptive CDFs in Q15.
package msac

import "math/bits"

const (
	probShift = 6
	minProb   = 4
	winSize   = 64
)

// Context is dav1d's MsacContext.
type Context struct {
	buf            []byte
	pos            int
	dif            uint64
	rng            uint32
	cnt            int
	allowUpdateCDF bool
}

// Init is dav1d_msac_init.
func (s *Context) Init(data []byte, disableCDFUpdate bool) {
	*s = Context{buf: data, rng: 0x8000, cnt: -15, allowUpdateCDF: !disableCDFUpdate}
	s.refill()
}

// Pos is the number of bytes the decoder has consumed.
func (s *Context) Pos() int { return s.pos }

func (s *Context) refill() {
	c := winSize - s.cnt - 24
	dif := s.dif
	for {
		if s.pos >= len(s.buf) {
			dif |= ^(^uint64(0xff) << c)
			break
		}
		dif |= uint64(s.buf[s.pos]^0xff) << c
		s.pos++
		c -= 8
		if c < 0 {
			break
		}
	}
	s.dif = dif
	s.cnt = winSize - c - 24
}

func (s *Context) norm(dif uint64, rng uint32) {
	d := 15 ^ (31 ^ bits.LeadingZeros32(rng))
	cnt := s.cnt
	s.dif = dif << d
	s.rng = rng << d
	s.cnt = cnt - d
	if uint(cnt) < uint(d) {
		s.refill()
	}
}

// BoolEqui is dav1d_msac_decode_bool_equi: a bit of probability 1/2.
func (s *Context) BoolEqui() bool {
	r := s.rng
	dif := s.dif
	v := (r>>8)<<7 + minProb
	vw := uint64(v) << (winSize - 16)
	if dif >= vw {
		s.norm(dif-vw, r-v)
		return false
	}
	s.norm(dif, v)
	return true
}

// Bool is dav1d_msac_decode_bool: a bit that is one with probability f/32768.
func (s *Context) Bool(f uint32) bool {
	r := s.rng
	dif := s.dif
	v := ((r>>8)*(f>>probShift))>>(7-probShift) + minProb
	vw := uint64(v) << (winSize - 16)
	if dif >= vw {
		s.norm(dif-vw, r-v)
		return false
	}
	s.norm(dif, v)
	return true
}

// Bools is dav1d_msac_decode_bools: n equiprobable bits, MSB first.
func (s *Context) Bools(n uint) uint32 {
	var v uint32
	for range n {
		v <<= 1
		if s.BoolEqui() {
			v |= 1
		}
	}
	return v
}

// Uniform is dav1d_msac_decode_uniform: a value in 0..n-1, n > 1.
func (s *Context) Uniform(n uint32) uint32 {
	l := uint(bits.Len32(n))
	m := uint32(1)<<l - n
	v := s.Bools(l - 1)
	if v < m {
		return v
	}
	v = v<<1 - m
	if s.BoolEqui() {
		v++
	}
	return v
}

// SymbolAdapt is dav1d_msac_decode_symbol_adapt: one of nSymbols+1 symbols
// with the inverse CDF cdf[:nSymbols] and its adaptation count cdf[nSymbols].
func (s *Context) SymbolAdapt(cdf []uint16, nSymbols int) int {
	cdf = cdf[:nSymbols+1]
	c := uint32(s.dif >> (winSize - 16))
	r := s.rng >> 8
	u := s.rng
	v := s.rng
	val := 0
	for ; val < nSymbols; val++ {
		v = (r*uint32(cdf[val]>>probShift))>>(7-probShift) + minProb*uint32(nSymbols-val)
		if c >= v {
			break
		}
		u = v
	}
	if val == nSymbols {
		v = 0
	}
	s.norm(s.dif-uint64(v)<<(winSize-16), u-v)
	if s.allowUpdateCDF {
		count := cdf[nSymbols]
		rate := 4 + count>>4
		if nSymbols > 2 {
			rate++
		}
		for i := range cdf[:val] {
			cdf[i] += (32768 - cdf[i]) >> rate
		}
		for i := val; i < nSymbols; i++ {
			cdf[i] -= cdf[i] >> rate
		}
		if count < 32 {
			count++
		}
		cdf[nSymbols] = count
	}
	return val
}

// BoolAdapt is dav1d_msac_decode_bool_adapt over the two-entry CDF cdf.
func (s *Context) BoolAdapt(cdf []uint16) bool {
	bit := s.Bool(uint32(cdf[0]))
	if s.allowUpdateCDF {
		count := cdf[1]
		rate := 4 + count>>4
		if bit {
			cdf[0] += (32768 - cdf[0]) >> rate
		} else {
			cdf[0] -= cdf[0] >> rate
		}
		if count < 32 {
			count++
		}
		cdf[1] = count
	}
	return bit
}

// HiTok is dav1d_msac_decode_hi_tok: a coefficient token of 3 to 15.
func (s *Context) HiTok(cdf []uint16) int {
	tokBr := s.SymbolAdapt(cdf, 3)
	tok := 3 + tokBr
	if tokBr == 3 {
		tokBr = s.SymbolAdapt(cdf, 3)
		tok = 6 + tokBr
		if tokBr == 3 {
			tokBr = s.SymbolAdapt(cdf, 3)
			tok = 9 + tokBr
			if tokBr == 3 {
				tok = 12 + s.SymbolAdapt(cdf, 3)
			}
		}
	}
	return tok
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

// Subexp is dav1d_msac_decode_subexp; n>>k must be 8.
func (s *Context) Subexp(ref, n int, k uint) int {
	var a uint32
	if s.BoolEqui() {
		if s.BoolEqui() {
			k++
			if s.BoolEqui() {
				k++
			}
		}
		a = 1 << k
	}
	v := s.Bools(k) + a
	if ref*2 <= n {
		return int(invRecenter(uint32(ref), v))
	}
	return n - 1 - int(invRecenter(uint32(n-1-ref), v))
}

// Overread reports whether decoding read 15 or more bits past the end of the
// data, which dav1d treats as a corrupt tile.
func (s *Context) Overread() bool { return s.cnt <= -15 }
