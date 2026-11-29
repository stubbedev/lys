package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/obu"
)

// picture is dav1d's Dav1dPicture with its reference count: the planes of
// one frame, shared by the reference slots and the caller's output until
// the last one lets go of it, when the planes go back to the pool.
type picture[P levels.Pixel] struct {
	data     [3][]P
	stride   [2]int
	w, h     int
	layout   levels.PixelLayout
	bpc      int
	seqHdr   *obu.SequenceHeader
	frameHdr *obu.FrameHeader
	visible  bool
	showable bool
	refs     int
	pool     *picturePool[P]
	buf      []P
}

func (p *picture[P]) ref() *picture[P] {
	p.refs++
	return p
}

func (p *picture[P]) unref() {
	p.refs--
	if p.refs == 0 && p.pool != nil {
		p.pool.put(p.buf)
		p.buf = nil
		p.data = [3][]P{}
	}
}

// picturePool recycles plane buffers by size.
type picturePool[P levels.Pixel] struct {
	free [][]P
}

func (pp *picturePool[P]) get(n int) []P {
	for i, b := range pp.free {
		if cap(b) >= n {
			last := len(pp.free) - 1
			pp.free[i] = pp.free[last]
			pp.free = pp.free[:last]
			return b[:n]
		}
	}
	return make([]P, n)
}

func (pp *picturePool[P]) put(b []P) {
	if b == nil {
		return
	}
	if len(pp.free) >= 16 {
		pp.free = pp.free[1:]
	}
	pp.free = append(pp.free, b)
}

// alloc is dav1d_default_picture_alloc: planes of w×h, padded to 128 in
// both directions as dav1d pads them.
func (pp *picturePool[P]) alloc(w, h int, seq *obu.SequenceHeader, hdr *obu.FrameHeader) *picture[P] {
	alignedW := (w + 127) &^ 127
	alignedH := (h + 127) &^ 127
	layout := seq.Layout
	hasChroma := layout != levels.PixelLayoutI400
	ssVer := b2i(layout == levels.PixelLayoutI420)
	ssHor := b2i(layout != levels.PixelLayoutI444)
	yStride := alignedW
	uvStride := 0
	if hasChroma {
		uvStride = yStride >> ssHor
	}
	ySz := yStride * alignedH
	uvSz := uvStride * (alignedH >> ssVer)
	buf := pp.get(ySz + 2*uvSz)
	clear(buf)
	p := &picture[P]{
		w: w, h: h, layout: layout, bpc: seq.BitDepth(), seqHdr: seq, frameHdr: hdr,
		stride: [2]int{yStride, uvStride}, refs: 1, pool: pp, buf: buf,
	}
	p.data[0] = buf[:ySz]
	if hasChroma {
		p.data[1] = buf[ySz : ySz+uvSz]
		p.data[2] = buf[ySz+uvSz : ySz+2*uvSz]
	}
	return p
}
