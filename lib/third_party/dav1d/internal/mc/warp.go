package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

// warpTaps is the warp filter at 1/1024-pixel position m.
func warpTaps(m int) *[8]int8 {
	return &mcWarpFilter[64+((m+512)>>10)]
}

func warpDot(s *[8]int, f *[8]int8) int {
	return int(f[0])*s[0] + int(f[1])*s[1] + int(f[2])*s[2] + int(f[3])*s[3] +
		int(f[4])*s[4] + int(f[5])*s[5] + int(f[6])*s[6] + int(f[7])*s[7]
}

// warpMid is the horizontal pass of the 8×8 warps: the fifteen rows from
// three above the block, each sample with its own filter.
func warpMid[P levels.Pixel](mid *[15][8]int16, src []P, srcOff, srcStride int, abcd [4]int16, mx, ib int) {
	sh := 7 - ib
	rnd := (1 << sh) >> 1
	off := srcOff - 3*srcStride
	for y := range mid {
		s := src[off-3 : off+8+4]
		for x, tmx := 0, mx; x < 8; x, tmx = x+1, tmx+int(abcd[0]) {
			var v [8]int
			for k := range v {
				v[k] = int(s[x+k])
			}
			mid[y][x] = int16((warpDot(&v, warpTaps(tmx)) + rnd) >> sh)
		}
		off += srcStride
		mx += int(abcd[1])
	}
}

// warpV is the vertical filter of output sample (x, y) at position tmy.
func warpV(mid *[15][8]int16, x, y, tmy int) int {
	var v [8]int
	for k := range v {
		v[k] = int(mid[y+k][x])
	}
	return warpDot(&v, warpTaps(tmy))
}

func warpAffine8x8[P levels.Pixel](dst []P, dstStride int, src []P, srcOff, srcStride int, abcd [4]int16, mx, my, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	var mid [15][8]int16
	warpMid(&mid, src, srcOff, srcStride, abcd, mx, ib)
	sh := 7 + ib
	rnd := (1 << sh) >> 1
	for y := range 8 {
		d := dst[y*dstStride : y*dstStride+8]
		for x, tmy := 0, my; x < 8; x, tmy = x+1, tmy+int(abcd[2]) {
			d[x] = clipPixel[P]((warpV(&mid, x, y, tmy)+rnd)>>sh, bitdepthMax)
		}
		my += int(abcd[3])
	}
}

func warpAffine8x8t[P levels.Pixel](tmp []int16, tmpStride int, src []P, srcOff, srcStride int, abcd [4]int16, mx, my, bitdepthMax int) {
	ib := intermediateBits[P](bitdepthMax)
	bias := prepBias[P]()
	var mid [15][8]int16
	warpMid(&mid, src, srcOff, srcStride, abcd, mx, ib)
	for y := range 8 {
		t := tmp[y*tmpStride : y*tmpStride+8]
		for x, tmy := 0, my; x < 8; x, tmy = x+1, tmy+int(abcd[2]) {
			t[x] = int16((warpV(&mid, x, y, tmy)+64)>>7 - bias)
		}
		my += int(abcd[3])
	}
}
