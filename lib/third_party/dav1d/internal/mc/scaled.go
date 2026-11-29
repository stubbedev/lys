package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// sample is what a filter reads: picture samples or intermediates.
type sample interface {
	~uint8 | ~uint16 | ~int16
}

// dot is FILTER_8TAP over eight consecutive samples.
func dot[T sample](s []T, f *taps) int {
	s = s[:8]
	return f[0]*int(s[0]) + f[1]*int(s[1]) + f[2]*int(s[2]) + f[3]*int(s[3]) +
		f[4]*int(s[4]) + f[5]*int(s[5]) + f[6]*int(s[6]) + f[7]*int(s[7])
}

// rows8 is the eight rows a vertical filter reads.
type rows8[T sample] [8][]T

func (r *rows8[T]) dot(x int, f *taps) int {
	return f[0]*int(r[0][x]) + f[1]*int(r[1][x]) + f[2]*int(r[2][x]) + f[3]*int(r[3][x]) +
		f[4]*int(r[4][x]) + f[5]*int(r[5][x]) + f[6]*int(r[6][x]) + f[7]*int(r[7][x])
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

// scaledRow is the horizontal pass of the scaled 8-tap filters: the w
// samples of the source row at off, stepping dx from mx in 1/1024 pixels.
func scaledRow[P levels.Pixel](dst []int16, src []P, off, mx, dx, ft, ib int) {
	w := len(dst)
	sh := 6 - ib
	rnd := (1 << sh) >> 1
	imx, ioff := mx, off
	for x := range dst {
		if m := imx >> 6; m != 0 {
			f := subpelTaps(m, w, ft&3)
			dst[x] = int16((dot(src[ioff-3:], &f) + rnd) >> sh)
		} else {
			dst[x] = int16(int(src[ioff]) << ib)
		}
		imx += dx
		ioff += imx >> 10
		imx &= 0x3ff
	}
}

// scaledRing is the scaled filters' eight intermediate rows: when row y of
// the support is filtered, it lands in ring[y&7].
type scaledRing struct {
	mid  midRing
	inY  int
	next int
	off  int
}

// scaledAdvance filters source rows until the ring holds the eight rows of
// output position srcY's support, the last of them srcY+4.
func scaledAdvance[P levels.Pixel](r *scaledRing, src []P, srcStride, w, srcY, mx, dx, ft, ib int) {
	for r.inY < srcY {
		scaledRow(r.mid[r.next&7][:w], src, r.off, mx, dx, ft, ib)
		r.off += srcStride
		r.next++
		r.inY++
	}
}

func put8tapScaled[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, ft, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	irnd := (1 << ib) >> 1
	sh := 6 + ib
	rnd := (1 << sh) >> 1
	r := scaledRing{inY: -8, off: srcOff - 3*srcStride}
	for y := range h {
		srcY := my >> 10
		scaledAdvance(&r, src, srcStride, w, srcY, mx, dx, ft, ib)
		rows := r.mid.rows(r.next, w)
		d := dst[y*dstStride : y*dstStride+w]
		if m := (my & 0x3ff) >> 6; m != 0 {
			fv := subpelTaps(m, h, ft>>2)
			for x := range d {
				d[x] = clipPixel[P]((rows.dot(x, &fv)+rnd)>>sh, bitdepthMax)
			}
		} else {
			for x := range d {
				d[x] = clipPixel[P]((int(rows[3][x])+irnd)>>ib, bitdepthMax)
			}
		}
		my += dy
	}
}

func prep8tapScaled[P levels.Pixel](tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, ft, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	bias := prepBias[P]()
	r := scaledRing{inY: -8, off: srcOff - 3*srcStride}
	for y := range h {
		srcY := my >> 10
		scaledAdvance(&r, src, srcStride, w, srcY, mx, dx, ft, ib)
		rows := r.mid.rows(r.next, w)
		t := tmp[y*w : y*w+w]
		if m := (my & 0x3ff) >> 6; m != 0 {
			fv := subpelTaps(m, h, ft>>2)
			for x := range t {
				t[x] = int16((rows.dot(x, &fv)+32)>>6 - bias)
			}
		} else {
			for x := range t {
				t[x] = int16(int(rows[3][x]) - bias)
			}
		}
		my += dy
	}
}

// bilinScaledRow is the horizontal pass of the scaled bilinear filters.
func bilinScaledRow[P levels.Pixel](dst []int16, src []P, off, mx, dx, sh int) {
	rnd := (1 << sh) >> 1
	imx, ioff := mx, off
	for x := range dst {
		dst[x] = int16((bilin(int(src[ioff]), int(src[ioff+1]), imx>>6) + rnd) >> sh)
		imx += dx
		ioff += imx >> 10
		imx &= 0x3ff
	}
}

// bilinScaledRows filters source rows until mid holds rows y and y+1, in
// mid[y&1] and mid[(y+1)&1], and returns them.
func bilinScaledRows[P levels.Pixel](mid *[2][midStride]int16, inY *int, src []P, srcOff *int, srcStride, w, y, mx, dx, sh int) (m0, m1 []int16) {
	for *inY < y {
		bilinScaledRow(mid[*inY&1][:w], src, *srcOff, mx, dx, sh)
		*srcOff += srcStride
		*inY++
	}
	return mid[y&1][:w:w], mid[(y+1)&1][:w:w]
}

func putBilinScaled[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	sh := 4 + ib
	rnd := (1 << sh) >> 1
	var mid [2][midStride]int16
	inY := -2
	for y := range h {
		m0, m1 := bilinScaledRows(&mid, &inY, src, &srcOff, srcStride, w, my>>10, mx, dx, 4-ib)
		m := (my & 0x3ff) >> 6
		d := dst[y*dstStride : y*dstStride+w]
		for x := range d {
			d[x] = clipPixel[P]((bilin(int(m0[x]), int(m1[x]), m)+rnd)>>sh, bitdepthMax)
		}
		my += dy
	}
}

func prepBilinScaled[P levels.Pixel](tmp []int16, src []P, srcOff, srcStride, w, h, mx, my, dx, dy, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	bias := prepBias[P]()
	var mid [2][midStride]int16
	inY := -2
	for y := range h {
		m0, m1 := bilinScaledRows(&mid, &inY, src, &srcOff, srcStride, w, my>>10, mx, dx, 4-ib)
		m := (my & 0x3ff) >> 6
		t := tmp[y*w : y*w+w]
		for x := range t {
			t[x] = int16((bilin(int(m0[x]), int(m1[x]), m)+8)>>4 - bias)
		}
		my += dy
	}
}
