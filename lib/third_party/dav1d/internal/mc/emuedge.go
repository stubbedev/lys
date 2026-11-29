package mc

import "github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"

func iclip(v, lo, hi int) int {
	return min(max(v, lo), hi)
}

func emuEdge[P levels.Pixel](bw, bh, iw, ih, x, y int, dst []P, dstStride int, ref []P, refStride int) {
	refOff := iclip(y, 0, ih-1)*refStride + iclip(x, 0, iw-1)

	leftExt := iclip(-x, 0, bw-1)
	rightExt := iclip(x+bw-iw, 0, bw-1)
	topExt := iclip(-y, 0, bh-1)
	bottomExt := iclip(y+bh-ih, 0, bh-1)
	centerW := bw - leftExt - rightExt
	centerH := bh - topExt - bottomExt

	blk := topExt * dstStride
	for range centerH {
		row := dst[blk : blk+bw]
		copy(row[leftExt:leftExt+centerW], ref[refOff:refOff+centerW])
		fill(row[:leftExt], row[leftExt])
		fill(row[leftExt+centerW:], row[leftExt+centerW-1])
		refOff += refStride
		blk += dstStride
	}

	top := dst[topExt*dstStride : topExt*dstStride+bw]
	for y := range topExt {
		copy(dst[y*dstStride:y*dstStride+bw], top)
	}

	last := (topExt + centerH - 1) * dstStride
	for y := topExt + centerH; y < bh; y++ {
		copy(dst[y*dstStride:y*dstStride+bw], dst[last:last+bw])
	}
}

func fill[P levels.Pixel](s []P, v P) {
	for i := range s {
		s[i] = v
	}
}
