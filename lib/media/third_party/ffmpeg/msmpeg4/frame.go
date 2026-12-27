// SPDX-License-Identifier: LGPL-2.1-or-later

package msmpeg4

import "github.com/stubbedev/lys/lib/media/yuv"

// plane is a component of a picture, of whole macroblocks.
type plane struct {
	pix          []uint8
	w, h, stride int
}

// frame is a decoded picture.
type frame struct {
	planes [3]plane
	out    yuv.Picture
}

// componentSize is how many samples of a component a macroblock has each
// way.
func componentSize(component int) int {
	if component > 0 {
		return mbSize / 2
	}
	return mbSize
}

// layout sizes a frame, once.
func (f *frame) layout(p *picture) {
	if f.planes[0].pix != nil {
		return
	}
	for i := range f.planes {
		size := componentSize(i)
		pl := plane{w: p.mbw * size, h: p.mbh * size, stride: p.mbw * size}
		pl.pix = make([]uint8, pl.stride*pl.h)
		f.planes[i] = pl
	}
	f.out = yuv.Picture{
		Width: p.width, Height: p.height,
		Y: f.planes[0].pix, Cb: f.planes[1].pix, Cr: f.planes[2].pix,
		StrideY: f.planes[0].stride, StrideC: f.planes[1].stride,
		ChromaX: 1, ChromaY: 1,
	}
}

// at is the plane of block n of macroblock (x, y), and where it starts.
func (f *frame) at(x, y, n int) (*plane, int) {
	if n >= lumaBlocks {
		pl := &f.planes[n-lumaBlocks+1]
		return pl, (y*pl.stride + x) * blockSize
	}
	pl := &f.planes[0]
	return pl, ((2*y+n>>1)*pl.stride + 2*x + n&1) * blockSize
}

// block is the samples of block n of macroblock (x, y) on, and their stride.
func (f *frame) block(x, y, n int) ([]uint8, int) {
	pl, at := f.at(x, y, n)
	return pl.pix[at:], pl.stride
}
