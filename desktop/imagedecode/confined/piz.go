package confined

import (
	"encoding/binary"
	"fmt"

	"github.com/stubbedev/lys/lib/intconv"
)

// The sizes PIZ works in.
const (
	pizBitmapSize = 1 << 13
	pizRange      = 1 << 16
	hufEncSize    = pizRange + 1
	hufDecBits    = 14
	hufDecSize    = 1 << hufDecBits
	hufDecMask    = hufDecSize - 1

	hufShortZeroRun  = 59
	hufLongZeroRun   = 63
	hufShortestLong  = 2 + hufLongZeroRun - hufShortZeroRun
	hufMaxCodeLength = 58
)

// unPIZ fills dst, ny lines of the layout, from a chunk of PIZ,
// OpenEXR's wavelet compression: a bitmap of the 16-bit values the chunk
// uses, which a lookup table packs to small numbers; each channel's
// values (each 32-bit sample two of them) Haar wavelet transformed;
// then Huffman coded, a run-length symbol among the codes.
func unPIZ(dst, data []byte, l exrLayout, y, ny int) error {
	s := &span{b: data}
	head, err := s.take(4)
	if err != nil {
		return err
	}
	lo, hi := int(binary.LittleEndian.Uint16(head)), int(binary.LittleEndian.Uint16(head[2:]))
	if hi >= pizBitmapSize {
		return fmt.Errorf("%w: a bitmap to byte %d", ErrDamaged, hi)
	}
	bitmap := make([]byte, pizBitmapSize)
	if lo <= hi {
		b, err := s.take(intconv.Must[uint64](hi - lo + 1))
		if err != nil {
			return err
		}
		copy(bitmap[lo:], b)
	}
	lut := make([]uint16, pizRange)
	maxValue := reverseLUT(bitmap, lut)
	n, err := s.u32le()
	if err != nil {
		return err
	}
	coded, err := s.take(uint64(n))
	if err != nil {
		return err
	}
	words := make([]uint16, len(dst)/2)
	if err := hufUncompress(coded, words); err != nil {
		return err
	}
	starts := make([]int, len(l.channels))
	at := 0
	for i, c := range l.channels {
		nx, nyc, size := l.across(c), samples(y, ny, c.ys), c.size()/2
		starts[i] = at
		for j := range size {
			wav2Decode(words[at+j:], nx, size, nyc, nx*size, maxValue)
		}
		at += nx * nyc * size
	}
	out := 0
	for line := y; line < y+ny; line++ {
		for i, c := range l.channels {
			if floorDiv(line, c.ys)*c.ys != line {
				continue
			}
			n := l.across(c) * c.size() / 2
			for _, v := range words[starts[i] : starts[i]+n] {
				binary.LittleEndian.PutUint16(dst[out:], lut[v])
				out += 2
			}
			starts[i] += n
		}
	}
	return nil
}

// reverseLUT fills lut with the values the bitmap marks (zero always),
// in order, and is the last one's index.
func reverseLUT(bitmap []byte, lut []uint16) uint16 {
	k := 0
	for i := range pizRange {
		if i == 0 || bitmap[i>>3]&(1<<(i&7)) != 0 {
			lut[k] = uint16(i)
			k++
		}
	}
	return uint16(k - 1) //nolint:gosec // at most the 16-bit range
}

// wdec14 is the 14-bit Haar wavelet's inverse step.
func wdec14(l, h uint16) (uint16, uint16) {
	ls, hs := int(int16(l)), int(int16(h)) //nolint:gosec // the step's signed halves
	ai := ls + (hs & 1) + (hs >> 1)
	return uint16(int16(ai)), uint16(int16(ai - hs)) //nolint:gosec // the step works modulo 2^16
}

// wdec16 is the 16-bit Haar wavelet's inverse step.
func wdec16(l, h uint16) (uint16, uint16) {
	m, d := int(l), int(h)
	bb := (m - (d >> 1)) & 0xffff
	aa := (d + bb - 1<<15) & 0xffff
	return uint16(aa), uint16(bb)
}

// wav2Decode undoes the 2D Haar wavelet over nx by ny values of in, ox
// apart across and oy down, the 14-bit step where every value is under
// 2^14.
func wav2Decode(in []uint16, nx, ox, ny, oy int, mx uint16) {
	dec := wdec16
	if mx < 1<<14 {
		dec = wdec14
	}
	n := min(nx, ny)
	p := 1
	for p <= n {
		p <<= 1
	}
	p >>= 1
	p2 := p
	p >>= 1
	for p >= 1 {
		oy1, oy2, ox1, ox2 := oy*p, oy*p2, ox*p, ox*p2
		ey := oy * (ny - p2)
		py := 0
		for ; py <= ey; py += oy2 {
			ex := py + ox*(nx-p2)
			px := py
			for ; px <= ex; px += ox2 {
				p01, p10 := px+ox1, px+oy1
				p11 := p10 + ox1
				i00, i10 := dec(in[px], in[p10])
				i01, i11 := dec(in[p01], in[p11])
				in[px], in[p01] = dec(i00, i01)
				in[p10], in[p11] = dec(i10, i11)
			}
			if nx&p != 0 {
				p10 := px + oy1
				in[px], in[p10] = dec(in[px], in[p10])
			}
		}
		if ny&p != 0 {
			ex := py + ox*(nx-p2)
			for px := py; px <= ex; px += ox2 {
				p01 := px + ox1
				in[px], in[p01] = dec(in[px], in[p01])
			}
		}
		p2 = p
		p >>= 1
	}
}

// bitReader reads bits most significant first.
type bitReader struct {
	b  []byte
	at int
	c  uint64
	lc int
}

// bits is the next n bits, false past the data.
func (r *bitReader) bits(n int) (uint64, bool) {
	for r.lc < n {
		if r.at >= len(r.b) {
			return 0, false
		}
		r.c = r.c<<8 | uint64(r.b[r.at])
		r.at++
		r.lc += 8
	}
	r.lc -= n
	return r.c >> r.lc & (1<<n - 1), true
}

// hufDec is a slot of the decoding table: a short code's length and
// symbol, or the symbols of the long codes its bits begin.
type hufDec struct {
	length int
	symbol int
	long   []int
}

// hufUncompress decodes Huffman-coded data into out, wholly: its header
// (the first and last symbol coded, the table's size, the data's bits),
// its packed code lengths, then the codes, the last symbol a run of the
// one before.
func hufUncompress(data []byte, out []uint16) error {
	if len(data) < 20 {
		if len(out) == 0 {
			return nil
		}
		return fmt.Errorf("%w: Huffman data of %d bytes", ErrDamaged, len(data))
	}
	le := binary.LittleEndian
	im, iM, nBits := int(le.Uint32(data)), int(le.Uint32(data[4:])), uint64(le.Uint32(data[12:]))
	if im < 0 || iM >= hufEncSize || im > iM {
		return fmt.Errorf("%w: Huffman symbols %d to %d", ErrDamaged, im, iM)
	}
	r := &bitReader{b: data[20:]}
	codes := make([]uint64, hufEncSize)
	for i := im; i <= iM; i++ {
		l, ok := r.bits(6)
		if !ok {
			return fmt.Errorf("%w: a code table cut short", ErrDamaged)
		}
		codes[i] = l
		if l >= hufShortZeroRun {
			run := intconv.Must[int](l) - hufShortZeroRun + 2
			if l == hufLongZeroRun {
				extra, ok := r.bits(8)
				if !ok {
					return fmt.Errorf("%w: a code table cut short", ErrDamaged)
				}
				run = intconv.Must[int](extra) + hufShortestLong
			}
			if i+run > iM+1 {
				return fmt.Errorf("%w: a zero run past the code table", ErrDamaged)
			}
			for range run {
				codes[i] = 0
				i++
			}
			i--
		}
	}
	canonicalCodes(codes)
	table := make([]hufDec, hufDecSize)
	for i := im; i <= iM; i++ {
		c, l := codes[i]>>6, int(codes[i]&63)
		if l > 0 && c>>l != 0 {
			return fmt.Errorf("%w: a code past its length", ErrDamaged)
		}
		switch {
		case l > hufDecBits:
			d := &table[c>>(l-hufDecBits)]
			if d.length != 0 {
				return fmt.Errorf("%w: a long code over a short one", ErrDamaged)
			}
			d.long = append(d.long, i)
		case l > 0:
			start := c << (hufDecBits - l)
			for k := range uint64(1) << (hufDecBits - l) {
				d := &table[start+k]
				if d.length != 0 || d.long != nil {
					return fmt.Errorf("%w: codes overlap", ErrDamaged)
				}
				d.length, d.symbol = l, i
			}
		}
	}
	body := data[20+r.at:]
	if (nBits+7)/8 > uint64(len(body)) {
		return fmt.Errorf("%w: %d bits of codes past the data", ErrDamaged, nBits)
	}
	return hufDecode(codes, table, body[:(nBits+7)/8], nBits, iM, out)
}

// canonicalCodes turns code lengths into canonical codes, each its
// length in the low six bits and its code above.
func canonicalCodes(codes []uint64) {
	var n [hufMaxCodeLength + 1]uint64
	for _, l := range codes {
		if l <= hufMaxCodeLength {
			n[l]++
		}
	}
	c := uint64(0)
	for i := hufMaxCodeLength; i > 0; i-- {
		nc := (c + n[i]) >> 1
		n[i] = c
		c = nc
	}
	for i, l := range codes {
		if l > 0 && l <= hufMaxCodeLength {
			codes[i] = l | n[l]<<6
			n[l]++
		}
	}
}

// hufDecode decodes nBits of codes into out, rlc the run symbol.
func hufDecode(codes []uint64, table []hufDec, in []byte, nBits uint64, rlc int, out []uint16) error {
	o := 0
	emit := func(symbol int, r *bitReader) error {
		if symbol == rlc {
			cs, ok := r.bits(8)
			if !ok || o == 0 || o+intconv.Must[int](cs) > len(out) {
				return fmt.Errorf("%w: a run past the data", ErrDamaged)
			}
			v := out[o-1]
			for range cs {
				out[o] = v
				o++
			}
			return nil
		}
		if o >= len(out) {
			return fmt.Errorf("%w: more symbols than the data holds", ErrDamaged)
		}
		out[o] = uint16(symbol) //nolint:gosec // a symbol of the 16-bit range
		o++
		return nil
	}
	r := &bitReader{b: in}
	for r.at < len(in) {
		r.c = r.c<<8 | uint64(in[r.at])
		r.at++
		r.lc += 8
		for r.lc >= hufDecBits {
			d := table[r.c>>(r.lc-hufDecBits)&hufDecMask]
			if d.length > 0 {
				r.lc -= d.length
				if err := emit(d.symbol, r); err != nil {
					return err
				}
				continue
			}
			if d.long == nil {
				return fmt.Errorf("%w: a code of no symbol", ErrDamaged)
			}
			found := false
			for _, sym := range d.long {
				l := int(codes[sym] & 63)
				for r.lc < l && r.at < len(in) {
					r.c = r.c<<8 | uint64(in[r.at])
					r.at++
					r.lc += 8
				}
				if r.lc >= l && codes[sym]>>6 == r.c>>(r.lc-l)&(1<<l-1) {
					r.lc -= l
					if err := emit(sym, r); err != nil {
						return err
					}
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("%w: a long code of no symbol", ErrDamaged)
			}
		}
	}
	i := int((8 - nBits) & 7)
	if i > r.lc {
		return fmt.Errorf("%w: fewer bits than the data says", ErrDamaged)
	}
	r.c >>= i
	r.lc -= i
	for r.lc > 0 {
		d := table[r.c<<(hufDecBits-r.lc)&hufDecMask]
		if d.length == 0 || d.length > r.lc {
			return fmt.Errorf("%w: trailing bits of no code", ErrDamaged)
		}
		r.lc -= d.length
		if err := emit(d.symbol, r); err != nil {
			return err
		}
	}
	if o != len(out) {
		return fmt.Errorf("%w: %d of %d values decoded", ErrDamaged, o, len(out))
	}
	return nil
}
