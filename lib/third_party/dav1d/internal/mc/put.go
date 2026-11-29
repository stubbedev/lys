package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// midStride is the row stride of dav1d's intermediates: the widest block.
const midStride = 128

// taps is a filter's coefficients, widened once per block.
type taps [8]int

// subpelTaps is dav1d's GET_H_FILTER and GET_V_FILTER for a nonzero position
// m: the 8-tap filter of type typ, or its 4-tap variant for a block of four
// or fewer samples in that direction.
func subpelTaps(m, size, typ int) taps {
	set := typ
	if size <= 4 {
		set = 3 + typ&1
	}
	var t taps
	for i, c := range &mcSubpelFilters[set][m-1] {
		t[i] = int(c)
	}
	return t
}

// filter8tap runs the 8-tap filter of the w×h block at (mx, my) of src
// into out: the horizontal sums of the rows, plus rndH, shifted by shH
// into intermediates and filtered vertically with rndV, or the sums of
// either filter alone, plus rnd1.
func filter8tap[P levels.Pixel](out *sink[P], src []P, srcOff, srcStride, w, h, mx, my, ft, rndH int, shH uint, rndV, rnd1 int) {
	switch {
	case my == 0:
		fh := subpelTaps(mx, w, ft&3)
		ph := pairTapsOf(&fh)
		var buf [midStride / 2]uint64
		row := buf[:w/2]
		for y := range h {
			hSums(row, src[srcOff-3:], &ph, rnd1)
			out.row(y, row)
			srcOff += srcStride
		}
	case mx == 0 || w <= narrow:
		filter8tapColumns(out, src, srcOff, srcStride, w, h, mx, my, ft, rndH, shH, rndV, rnd1)
	case w <= 16:
		var buf [9 * 8]uint64
		filter8tapRows(buf[:], out, src, srcOff, srcStride, w, h, mx, my, ft, rndH, shH, rndV)
	default:
		var buf [9 * midStride / 2]uint64
		filter8tapRows(buf[:], out, src, srcOff, srcStride, w, h, mx, my, ft, rndH, shH, rndV)
	}
}

// narrow is the widest block whose two-dimensional filter runs by columns:
// the rows of a wider one are long enough to share the packing of their
// samples between outputs. The vertical filter alone always runs by
// columns.
const narrow = 8

// filter8tapColumns is filter8tap for a vertical filter, alone or after
// the horizontal one: two columns at a time, the vertical window in
// registers.
func filter8tapColumns[P levels.Pixel](out *sink[P], src []P, srcOff, srcStride, w, h, mx, my, ft, rndH int, shH uint, rndV, rnd1 int) {
	fv := subpelTaps(my, h, ft>>2)
	pv := pairTapsOf(&fv)
	v0, v1, v2, v3, v4, v5, v6, v7 := pv[0], pv[1], pv[2], pv[3], pv[4], pv[5], pv[6], pv[7]
	var col [midStride]uint64
	sums := col[:h]
	if mx == 0 {
		rv := uint64(rnd1) * lanes
		for i := range w / 2 {
			off := srcOff - 3*srcStride + 2*i
			m0, m1, m2, m3 := packAt(src, off), packAt(src, off+srcStride), packAt(src, off+2*srcStride), packAt(src, off+3*srcStride)
			m4, m5, m6 := packAt(src, off+4*srcStride), packAt(src, off+5*srcStride), packAt(src, off+6*srcStride)
			off += 7 * srcStride
			for y := range sums {
				m7 := packAt(src, off)
				off += srcStride
				sums[y] = v0*m0 + v1*m1 + v2*m2 + v3*m3 + v4*m4 + v5*m5 + v6*m6 + v7*m7 + rv
				m0, m1, m2, m3, m4, m5, m6 = m1, m2, m3, m4, m5, m6, m7
			}
			out.column(i, sums)
		}
		return
	}
	fh := subpelTaps(mx, w, ft&3)
	ph := pairTapsOf(&fh)
	h0, h1, h2, h3, h4, h5, h6, h7 := ph[0], ph[1], ph[2], ph[3], ph[4], ph[5], ph[6], ph[7]
	rh, rv := uint64(rndH)*lanes, uint64(rndV)*lanes
	sh := shH & 63
	for i := range w / 2 {
		off := srcOff - 3*srcStride - 3 + 2*i
		var m0, m1, m2, m3, m4, m5, m6 uint64
		for y := range h + 7 {
			p := src[off : off+9 : off+9]
			off += srcStride
			a0, a1, a2, a3, a4 := uint64(p[0]), uint64(p[1]), uint64(p[2]), uint64(p[3]), uint64(p[4])
			a5, a6, a7, a8 := uint64(p[5]), uint64(p[6]), uint64(p[7]), uint64(p[8])
			lo, hi := unpack(h0*(a0|a1<<32) + h1*(a1|a2<<32) + h2*(a2|a3<<32) + h3*(a3|a4<<32) +
				h4*(a4|a5<<32) + h5*(a5|a6<<32) + h6*(a6|a7<<32) + h7*(a7|a8<<32) + rh)
			m7 := pack(int(int16(lo>>sh)), int(int16(hi>>sh)))
			if y >= 7 {
				sums[y-7] = v0*m0 + v1*m1 + v2*m2 + v3*m3 + v4*m4 + v5*m5 + v6*m6 + v7*m7 + rv
			}
			m0, m1, m2, m3, m4, m5, m6 = m1, m2, m3, m4, m5, m6, m7
		}
		out.column(i, sums)
	}
}

// filter8tapRows is filter8tap's two-dimensional filter by rows, buf
// holding nine rows of w/2 pairs: the window of eight rows of
// intermediates and the output row. Narrower blocks get a smaller buf, so
// that clearing it costs them little.
func filter8tapRows[P levels.Pixel](buf []uint64, out *sink[P], src []P, srcOff, srcStride, w, h, mx, my, ft, rndH int, shH uint, rndV int) {
	n := w / 2
	ring := pairRing{buf: buf[:8*n], n: n}
	row := buf[8*n : 9*n]
	fh, fv := subpelTaps(mx, w, ft&3), subpelTaps(my, h, ft>>2)
	ph, pv := pairTapsOf(&fh), pairTapsOf(&fv)
	off := srcOff - 3*srcStride - 3
	for y := range h + 7 {
		m := ring.row(y)
		hSums(m, src[off:], &ph, rndH)
		sumsToMid(m, shH)
		off += srcStride
		if y >= 7 {
			r := ring.rows(y - 7)
			vSums(row, &r, &pv, rndV)
			out.row(y-7, row)
		}
	}
}

func put8tap[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, ft, bitdepthMax int) {
	if mx == 0 && my == 0 {
		putCopy(dst, dstStride, src, srcOff, srcStride, w, h)
		return
	}
	ib := intermediateBits[P](bitdepthMax)
	shH, shV := uint(6-ib), uint(6+ib)
	out := sink[P]{dst: dst, dstStride: dstStride, sh: 6, bitdepthMax: bitdepthMax}
	rnd1 := 32
	switch {
	case my == 0:
		rnd1 += (1 << (6 - ib)) >> 1
	case mx != 0:
		out.sh = shV
	}
	filter8tap(&out, src, srcOff, srcStride, w, h, mx, my, ft, (1<<shH)>>1, shH, (1<<shV)>>1, rnd1)
}

func putCopy[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride, w, h int) {
	for y := range h {
		copy(dst[y*dstStride:y*dstStride+w], src[srcOff:srcOff+w])
		srcOff += srcStride
	}
}

func prep8tap[P levels.Pixel](tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, ft, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	bias := prepBias[P]()
	if mx == 0 && my == 0 {
		prepCopy(tmp, src, srcOff, srcStride, w, h, ib, bias)
		return
	}
	sh1 := uint(6 - ib)
	out := sink[P]{tmp: tmp, w: w, sh: sh1, bias: bias}
	if mx != 0 && my != 0 {
		out.sh = 6
	}
	filter8tap(&out, src, srcOff, srcStride, w, h, mx, my, ft, (1<<sh1)>>1, sh1, 32, (1<<sh1)>>1)
}

func prepCopy[P levels.Pixel](tmp []int16, src []P, srcOff, srcStride, w, h, ib, bias int) {
	for y := range h {
		s := src[srcOff : srcOff+w]
		t := tmp[y*w : y*w+w]
		for x := range t {
			t[x] = int16(int(s[x])<<ib - bias)
		}
		srcOff += srcStride
	}
}

// bilin is FILTER_BILIN: a + m/16 of the way to b, times 16.
func bilin(a, b, m int) int {
	return 16*a + m*(b-a)
}

// bilinRow filters the w samples of src from off horizontally into dst with
// the bilinear filter at position m, rounded and shifted by sh.
func bilinRow[P levels.Pixel](dst []int16, src []P, off, m, sh int) {
	rnd := (1 << sh) >> 1
	s := src[off : off+len(dst)+1]
	for x := range dst {
		dst[x] = int16((bilin(int(s[x]), int(s[x+1]), m) + rnd) >> sh)
	}
}

func putBilin[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	switch {
	case mx != 0 && my != 0:
		var mid [2][midStride]int16
		bilinRow(mid[0][:w], src, srcOff, mx, 4-ib)
		sh := 4 + ib
		rnd := (1 << sh) >> 1
		for y := range h {
			srcOff += srcStride
			m0, m1 := mid[y&1][:w:w], mid[(y+1)&1][:w:w]
			bilinRow(m1, src, srcOff, mx, 4-ib)
			d := dst[y*dstStride : y*dstStride+w]
			for x := range d {
				d[x] = clipPixel[P]((bilin(int(m0[x]), int(m1[x]), my)+rnd)>>sh, bitdepthMax)
			}
		}
	case mx != 0:
		sh := 4 - ib
		rnd := (1 << sh) >> 1
		irnd := (1 << ib) >> 1
		for y := range h {
			s := src[srcOff : srcOff+w+1]
			d := dst[y*dstStride : y*dstStride+w]
			for x := range d {
				px := (bilin(int(s[x]), int(s[x+1]), mx) + rnd) >> sh
				d[x] = clipPixel[P]((px+irnd)>>ib, bitdepthMax)
			}
			srcOff += srcStride
		}
	case my != 0:
		for y := range h {
			s0 := src[srcOff : srcOff+w]
			s1 := src[srcOff+srcStride : srcOff+srcStride+w]
			d := dst[y*dstStride : y*dstStride+w]
			for x := range d {
				d[x] = clipPixel[P]((bilin(int(s0[x]), int(s1[x]), my)+8)>>4, bitdepthMax)
			}
			srcOff += srcStride
		}
	default:
		putCopy(dst, dstStride, src, srcOff, srcStride, w, h)
	}
}

func prepBilin[P levels.Pixel](tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	bias := prepBias[P]()
	sh := 4 - ib
	rnd := (1 << sh) >> 1
	switch {
	case mx != 0 && my != 0:
		var mid [2][midStride]int16
		bilinRow(mid[0][:w], src, srcOff, mx, sh)
		for y := range h {
			srcOff += srcStride
			m0, m1 := mid[y&1][:w:w], mid[(y+1)&1][:w:w]
			bilinRow(m1, src, srcOff, mx, sh)
			t := tmp[y*w : y*w+w]
			for x := range t {
				t[x] = int16((bilin(int(m0[x]), int(m1[x]), my)+8)>>4 - bias)
			}
		}
	case mx != 0:
		for y := range h {
			s := src[srcOff : srcOff+w+1]
			t := tmp[y*w : y*w+w]
			for x := range t {
				t[x] = int16((bilin(int(s[x]), int(s[x+1]), mx)+rnd)>>sh - bias)
			}
			srcOff += srcStride
		}
	case my != 0:
		for y := range h {
			s0 := src[srcOff : srcOff+w]
			s1 := src[srcOff+srcStride : srcOff+srcStride+w]
			t := tmp[y*w : y*w+w]
			for x := range t {
				t[x] = int16((bilin(int(s0[x]), int(s1[x]), my)+rnd)>>sh - bias)
			}
			srcOff += srcStride
		}
	default:
		prepCopy(tmp, src, srcOff, srcStride, w, h, ib, bias)
	}
}
