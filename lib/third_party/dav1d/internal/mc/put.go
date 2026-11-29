package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// midStride is the row stride of dav1d's intermediates: the widest block.
const midStride = 128

// sample is what a filter reads: picture samples or intermediates.
type sample interface {
	~uint8 | ~uint16 | ~int16
}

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

// dot is FILTER_8TAP over eight consecutive samples.
func dot[T sample](s []T, f *taps) int {
	s = s[:8]
	return f[0]*int(s[0]) + f[1]*int(s[1]) + f[2]*int(s[2]) + f[3]*int(s[3]) +
		f[4]*int(s[4]) + f[5]*int(s[5]) + f[6]*int(s[6]) + f[7]*int(s[7])
}

// rows8 is the eight rows a vertical filter reads, each len w.
type rows8[T sample] [8][]T

func (r *rows8[T]) dot(x int, f *taps) int {
	return f[0]*int(r[0][x]) + f[1]*int(r[1][x]) + f[2]*int(r[2][x]) + f[3]*int(r[3][x]) +
		f[4]*int(r[4][x]) + f[5]*int(r[5][x]) + f[6]*int(r[6][x]) + f[7]*int(r[7][x])
}

// srcRows are the eight rows of src around row off, from three above.
func srcRows[P levels.Pixel](src []P, off, stride, w int) rows8[P] {
	var r rows8[P]
	off -= 3 * stride
	for k := range r {
		r[k] = src[off : off+w : off+w]
		off += stride
	}
	return r
}

// midRing is a vertical filter's window over intermediate rows: row y of
// the block's support lives in ring[y&7].
type midRing [8][midStride]int16

func (m *midRing) rows(y, w int) rows8[int16] {
	var r rows8[int16]
	for k := range r {
		r[k] = m[(y+k)&7][:w:w]
	}
	return r
}

// hRow filters the w samples of src from off horizontally into dst, rounded
// and shifted by sh.
func hRow[P levels.Pixel](dst []int16, src []P, off int, f *taps, sh int) {
	rnd := (1 << sh) >> 1
	s := src[off-3 : off+len(dst)+4]
	for x := range dst {
		dst[x] = int16((dot(s[x:], f) + rnd) >> sh)
	}
}

func put8tap[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, ft, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	switch {
	case mx != 0 && my != 0:
		fh, fv := subpelTaps(mx, w, ft&3), subpelTaps(my, h, ft>>2)
		var mid midRing
		off := srcOff - 3*srcStride
		for y := range 7 {
			hRow(mid[y][:w], src, off, &fh, 6-ib)
			off += srcStride
		}
		sh := 6 + ib
		rnd := (1 << sh) >> 1
		for y := range h {
			hRow(mid[(y+7)&7][:w], src, off, &fh, 6-ib)
			off += srcStride
			r := mid.rows(y, w)
			d := dst[y*dstStride : y*dstStride+w]
			for x := range d {
				d[x] = clipPixel[P]((r.dot(x, &fv)+rnd)>>sh, bitdepthMax)
			}
		}
	case mx != 0:
		fh := subpelTaps(mx, w, ft&3)
		rnd := 32 + ((1 << (6 - ib)) >> 1)
		for y := range h {
			s := src[srcOff-3 : srcOff+w+4]
			d := dst[y*dstStride : y*dstStride+w]
			for x := range d {
				d[x] = clipPixel[P]((dot(s[x:], &fh)+rnd)>>6, bitdepthMax)
			}
			srcOff += srcStride
		}
	case my != 0:
		fv := subpelTaps(my, h, ft>>2)
		for y := range h {
			r := srcRows(src, srcOff, srcStride, w)
			d := dst[y*dstStride : y*dstStride+w]
			for x := range d {
				d[x] = clipPixel[P]((r.dot(x, &fv)+32)>>6, bitdepthMax)
			}
			srcOff += srcStride
		}
	default:
		putCopy(dst, dstStride, src, srcOff, srcStride, w, h)
	}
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
	switch {
	case mx != 0 && my != 0:
		fh, fv := subpelTaps(mx, w, ft&3), subpelTaps(my, h, ft>>2)
		var mid midRing
		off := srcOff - 3*srcStride
		for y := range 7 {
			hRow(mid[y][:w], src, off, &fh, 6-ib)
			off += srcStride
		}
		for y := range h {
			hRow(mid[(y+7)&7][:w], src, off, &fh, 6-ib)
			off += srcStride
			r := mid.rows(y, w)
			t := tmp[y*w : y*w+w]
			for x := range t {
				t[x] = int16((r.dot(x, &fv)+32)>>6 - bias)
			}
		}
	case mx != 0:
		fh := subpelTaps(mx, w, ft&3)
		sh := 6 - ib
		rnd := (1 << sh) >> 1
		for y := range h {
			s := src[srcOff-3 : srcOff+w+4]
			t := tmp[y*w : y*w+w]
			for x := range t {
				t[x] = int16((dot(s[x:], &fh)+rnd)>>sh - bias)
			}
			srcOff += srcStride
		}
	case my != 0:
		fv := subpelTaps(my, h, ft>>2)
		sh := 6 - ib
		rnd := (1 << sh) >> 1
		for y := range h {
			r := srcRows(src, srcOff, srcStride, w)
			t := tmp[y*w : y*w+w]
			for x := range t {
				t[x] = int16((r.dot(x, &fv)+rnd)>>sh - bias)
			}
			srcOff += srcStride
		}
	default:
		prepCopy(tmp, src, srcOff, srcStride, w, h, ib, bias)
	}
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
