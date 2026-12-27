package vp6

import "github.com/stubbedev/lys/lib/media/yuv"

const (
	macroblockSize = 16
	blockSize      = 8
	planes         = 3
)

// plane is a plane of a frame. Its first coded row starts at origin, and
// each row after it stride on: back, where the picture is coded bottom
// up.
type plane struct {
	pix            []uint8
	origin, stride int
	width, height  int
}

func newPlane(width, height int, bottomUp bool) plane {
	p := plane{pix: make([]uint8, width*height), stride: width, width: width, height: height}
	if bottomUp {
		p.origin, p.stride = (height-1)*width, -width
	}
	return p
}

// frame is a decoded frame: Y', Cb and Cr.
type frame [planes]plane

func newFrame(width, height int, bottomUp bool) *frame {
	return &frame{
		newPlane(width, height, bottomUp),
		newPlane(width/2, height/2, bottomUp),
		newPlane(width/2, height/2, bottomUp),
	}
}

func (f *frame) picture() yuv.Picture {
	return yuv.Picture{
		Width: f[0].width, Height: f[0].height,
		Y: f[0].pix, Cb: f[1].pix, Cr: f[2].pix,
		StrideY: f[0].width, StrideC: f[1].width,
		ChromaX: 1, ChromaY: 1,
	}
}

func clip(v int32) uint8 { return uint8(min(max(v, 0), 255)) }

// samples is an 8x8 block of a plane: at is where its first is.
type samples struct {
	pix        []uint8
	at, stride int
}

func (p *plane) block(x, y int) samples {
	return samples{p.pix, p.origin + y*p.stride + x, p.stride}
}

func (s samples) row(y int) *[blockSize]uint8 {
	return (*[blockSize]uint8)(s.pix[s.at+y*s.stride:])
}

// add adds v to every sample.
func (s samples) add(v int32) {
	if v == 0 {
		return
	}
	for y := range blockSize {
		row := s.row(y)
		for x := range row {
			row[x] = clip(int32(row[x]) + v)
		}
	}
}

func (s samples) addResidual(r *residual) {
	for y := range blockSize {
		row := s.row(y)
		diff := (*[blockSize]int32)(r[y*blockSize:])
		for x := range row {
			row[x] = clip(int32(row[x]) + diff[x])
		}
	}
}

func (s samples) fill(v uint8) {
	for y := range blockSize {
		row := s.row(y)
		for x := range row {
			row[x] = v
		}
	}
}

func (s samples) copy(from samples) {
	for y := range blockSize {
		*s.row(y) = *from.row(y)
	}
}
