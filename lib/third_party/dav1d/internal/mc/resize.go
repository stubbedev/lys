package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

func resize[P levels.Pixel](dst []P, dstStride int, src []P, srcStride, dstW, h, srcW, dx, mx0, bitdepthMax int) {
	for y := range h {
		s := src[y*srcStride : y*srcStride+srcW]
		d := dst[y*dstStride : y*dstStride+dstW]
		mx, srcX := mx0, -1
		for x := range d {
			f := &resizeFilter[mx>>8]
			sum := 0
			for k, c := range f {
				sum += int(c) * int(s[iclip(srcX+k-3, 0, srcW-1)])
			}
			d[x] = clipPixel[P]((-sum+64)>>7, bitdepthMax)
			mx += dx
			srcX += mx >> 14
			mx &= 0x3fff
		}
	}
}
