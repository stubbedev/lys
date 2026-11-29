package mc

import (
	"math/bits"

	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

func avg[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	sh := ib + 1
	rnd := 1<<ib + prepBias[P]()*2
	for y := range h {
		t1, t2 := tmp1[y*w:y*w+w], tmp2[y*w:y*w+w]
		d := dst[y*dstStride : y*dstStride+w]
		for x := range d {
			d[x] = clipPixel[P]((int(t1[x])+int(t2[x])+rnd)>>sh, bitdepthMax)
		}
	}
}

func wAvg[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h, weight, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	sh := ib + 4
	rnd := 8<<ib + prepBias[P]()*16
	for y := range h {
		t1, t2 := tmp1[y*w:y*w+w], tmp2[y*w:y*w+w]
		d := dst[y*dstStride : y*dstStride+w]
		for x := range d {
			d[x] = clipPixel[P]((int(t1[x])*weight+int(t2[x])*(16-weight)+rnd)>>sh, bitdepthMax)
		}
	}
}

func mask[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	sh := ib + 6
	rnd := 32<<ib + prepBias[P]()*64
	for y := range h {
		t1, t2, m := tmp1[y*w:y*w+w], tmp2[y*w:y*w+w], mask[y*w:y*w+w]
		d := dst[y*dstStride : y*dstStride+w]
		for x := range d {
			mx := int(m[x])
			d[x] = clipPixel[P]((int(t1[x])*mx+int(t2[x])*(64-mx)+rnd)>>sh, bitdepthMax)
		}
	}
}

func wMask444[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, sign, bitdepthMax int) {
	wMask(dst, dstStride, tmp1, tmp2, w, h, mask, sign, false, false, bitdepthMax)
}

func wMask422[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, sign, bitdepthMax int) {
	wMask(dst, dstStride, tmp1, tmp2, w, h, mask, sign, true, false, bitdepthMax)
}

func wMask420[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, sign, bitdepthMax int) {
	wMask(dst, dstStride, tmp1, tmp2, w, h, mask, sign, true, true, bitdepthMax)
}

// wMask is dav1d's w_mask_c. With vertical subsampling an even row stores
// the sum of its horizontal pair of weights and the odd row below folds its
// own pair into it.
func wMask[P levels.Pixel](dst []P, dstStride int, tmp1, tmp2 []int16, w, h int, mask []uint8, sign int, ssHor, ssVer bool, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	bitdepth := bits.Len(uint(bitdepthMax))
	sh := ib + 6
	rnd := 32<<ib + prepBias[P]()*64
	maskSh := bitdepth + ib - 4
	maskRnd := 1 << (maskSh - 5)
	weight := func(t1, t2 int16) (diff, m int) {
		diff = int(t1) - int(t2)
		return diff, min(38+((abs(diff)+maskRnd)>>maskSh), 64)
	}
	px := func(diff, m int, t2 int16) P {
		return clipPixel[P]((diff*m+int(t2)*64+rnd)>>sh, bitdepthMax)
	}
	mw := w
	if ssHor {
		mw = w >> 1
	}
	moff := 0
	for y := range h {
		t1, t2 := tmp1[y*w:y*w+w], tmp2[y*w:y*w+w]
		d := dst[y*dstStride : y*dstStride+w]
		m := mask[moff : moff+mw]
		oddRow := (h-y)&1 == 1
		if !ssHor {
			for x := range d {
				diff, mv := weight(t1[x], t2[x])
				d[x] = px(diff, mv, t2[x])
				m[x] = uint8(mv)
			}
		} else {
			for x := 0; x < w; x += 2 {
				diff, mv := weight(t1[x], t2[x])
				d[x] = px(diff, mv, t2[x])
				diff, n := weight(t1[x+1], t2[x+1])
				d[x+1] = px(diff, n, t2[x+1])
				switch {
				case ssVer && oddRow:
					m[x>>1] = uint8((mv + n + int(m[x>>1]) + 2 - sign) >> 2)
				case ssVer:
					m[x>>1] = uint8(mv + n)
				default:
					m[x>>1] = uint8((mv + n + 1 - sign) >> 1)
				}
			}
		}
		if !ssVer || oddRow {
			moff += mw
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// blendPx is dav1d's blend_px: b over a, weighted m/64.
func blendPx[P levels.Pixel](a, b P, m int) P {
	return P((int(a)*(64-m) + int(b)*m + 32) >> 6)
}

func blend[P levels.Pixel](dst []P, dstStride int, tmp []P, w, h int, mask []uint8) {
	for y := range h {
		t, m := tmp[y*w:y*w+w], mask[y*w:y*w+w]
		d := dst[y*dstStride : y*dstStride+w]
		for x := range d {
			d[x] = blendPx(d[x], t[x], int(m[x]))
		}
	}
}

func blendV[P levels.Pixel](dst []P, dstStride int, tmp []P, w, h int) {
	ow := (w * 3) >> 2
	m := obmcMasks[w : w+ow]
	for y := range h {
		t := tmp[y*w : y*w+ow]
		d := dst[y*dstStride : y*dstStride+ow]
		for x := range d {
			d[x] = blendPx(d[x], t[x], int(m[x]))
		}
	}
}

func blendH[P levels.Pixel](dst []P, dstStride int, tmp []P, w, h int) {
	m := obmcMasks[h : h+(h*3)>>2]
	for y, my := range m {
		t := tmp[y*w : y*w+w]
		d := dst[y*dstStride : y*dstStride+w]
		for x := range d {
			d[x] = blendPx(d[x], t[x], int(my))
		}
	}
}
