package dv

import (
	"image"

	"github.com/stubbedev/lys/lib/media/internal/dct"
)

const (
	dcBits           = 9
	dcErrorCode      = -1 << (dcBits - 1)
	modeBits         = 1
	classBits        = 2
	staErrorFirst    = 0b0111
	staErrorSecond   = 0b1111
	macroblockBits   = (difBlockBytes - 4) * 8
	segmentSpareBits = segmentMacroblocks * macroblockBits
	sampleBias       = 128
	maxSample        = 255
)

type block struct {
	coef  [blockCoefficients]float32
	mode  dctMode
	field bool
	scale scale
	next  int
	done  bool
	carry tail
}

// scale maps coded order to natural order by scan; the coefficient at
// natural index i is its level times step[area[i]] times weight[i].
type scale struct {
	scan   *[blockCoefficients]uint8
	area   *[blockCoefficients]uint8
	weight *[blockCoefficients]float32
	step   [areas]float32
}

// coding is a compression's compressed-data areas and how a block
// starts from its DCI and its macroblock's first block's mode bit;
// start is false for a class and QNO with no quantization step.
type coding interface {
	areas() []blockArea
	start(b *block, pl plane, mode, firstMode bool, class, qno uint8) bool
}

type outcome uint8

const (
	ended outcome = iota
	pending
	broken
)

func (b *block) decode(r *bitReader) outcome {
	for {
		s, complete, valid := decodeSymbol(r.peek(), r.avail())
		switch {
		case !valid:
			return broken
		case !complete:
			b.carry = r.rest()
			r.pos, r.head = r.end, tail{}
			return pending
		}
		r.skip(s.bits)
		if s.endsBlock {
			b.done = true
			return ended
		}
		b.next += s.run
		if b.next >= blockCoefficients {
			return broken
		}
		if s.level != 0 {
			i := b.scale.scan[b.next]
			b.coef[i] = float32(s.level) * b.scale.step[b.scale.area[i]] * b.scale.weight[i]
		}
		b.next++
	}
}

type worker struct {
	blocks [segmentMacroblocks][maxBlocks]block
	spare  [segmentMacroblocks]bitBuffer
	rest   bitBuffer
	pixels [blockCoefficients]float32
}

func newWorker() *worker {
	w := &worker{rest: bitBuffer{b: make([]byte, segmentSpareBits/8+wordBytes)}}
	for i := range w.spare {
		w.spare[i] = bitBuffer{b: make([]byte, macroblockBits/8+wordBytes)}
	}
	return w
}

// BT.1618-1 § 2.6.
func (w *worker) segment(data []byte, seg []macroblock, c coding, dst *image.YCbCr) bool {
	areas := c.areas()
	for q, mb := range seg {
		cm := data[mb.offset : mb.offset+difBlockBytes]
		if sta := cm[headerDataByte] >> staShift; sta == staErrorFirst || sta == staErrorSecond {
			return false
		}
		if !w.first(q, mb, c, data) {
			return false
		}
	}
	w.rest.reset()
	for q := range seg {
		r := w.spare[q].reader()
		if !w.overflow(&r, q, len(areas)) {
			return false
		}
		w.rest.append(r.src, r.pos, r.end)
	}
	r := w.rest.reader()
	for q := range seg {
		if !w.overflow(&r, q, len(areas)) {
			return false
		}
	}
	for q, mb := range seg {
		for l, p := range mb.kind.blocks {
			w.put(&w.blocks[q][l], p, mb, dst)
		}
	}
	return true
}

func (w *worker) first(q int, mb macroblock, c coding, data []byte) bool {
	at := mb.offset * 8
	qno := data[mb.offset+headerDataByte] & qnoMask
	spare := &w.spare[q]
	spare.reset()
	firstMode := false
	for l, a := range c.areas() {
		b := &w.blocks[q][l]
		r := bitReader{src: data, pos: at + a.start*8, end: at + a.end*8}
		dc := int32(r.read(dcBits)<<(32-dcBits)) >> (32 - dcBits) //nolint:gosec // nine bits, sign-extended
		if dc == dcErrorCode {
			return false
		}
		mode := r.read(modeBits) != 0
		if l == 0 {
			firstMode = mode
		}
		class := uint8(r.read(classBits)) //nolint:gosec // two bits
		*b = block{next: 1}
		if !c.start(b, mb.kind.blocks[l].plane, mode, firstMode && mb.kind.fieldPairs, class, qno) {
			return false
		}
		b.coef[0] = float32(dc) * b.scale.weight[0]
		switch b.decode(&r) {
		case broken:
			return false
		case ended:
			spare.append(data, r.pos, r.end)
		case pending:
		}
		if a.extraEnd > a.extraStart {
			spare.append(data, at+a.extraStart*8, at+a.extraEnd*8)
		}
	}
	return true
}

func (w *worker) overflow(r *bitReader, q, blocks int) bool {
	for l := range blocks {
		b := &w.blocks[q][l]
		if b.done {
			continue
		}
		if r.avail() == 0 {
			return true
		}
		r.head = b.carry
		if b.decode(r) == broken {
			return false
		}
	}
	return true
}

func (w *worker) put(b *block, p placement, mb macroblock, dst *image.YCbCr) {
	w.pixels = b.coef
	if b.mode == mode248 {
		inverse248(&w.pixels)
	} else {
		dct.Inverse(&w.pixels)
	}
	plane, stride, x, y := dst.Y, dst.YStride, mb.x, mb.y
	if p.plane != planeY {
		plane, stride = dst.Cb, dst.CStride
		if p.plane == planeCr {
			plane = dst.Cr
		}
		x, y = chromaCorner(dst.SubsampleRatio, mb.x, mb.y)
	}
	x, top, step := x+p.dx, y+p.dy, 1
	if b.field {
		top, step = y+p.dy/blockSize, 2
	}
	for row := range blockSize {
		for col := range blockSize {
			px, py := x+col, top+row*step
			if p.folded && col >= blockSize/2 {
				px, py = x+col-blockSize/2, py+blockSize
			}
			plane[py*stride+px] = sample(w.pixels[row*blockSize+col])
		}
	}
}

func chromaCorner(ratio image.YCbCrSubsampleRatio, x, y int) (int, int) {
	switch ratio {
	case image.YCbCrSubsampleRatio411:
		return x / 4, y
	case image.YCbCrSubsampleRatio420:
		return x / 2, y / 2
	}
	return x / 2, y
}

func sample(v float32) uint8 {
	t := v + sampleBias + 0.5
	switch {
	case t <= 0:
		return 0
	case t >= maxSample:
		return maxSample
	}
	return uint8(t)
}

// BT.1618-1 § 2.2.1.
func inverse248(b *[blockCoefficients]float32) {
	for y := 0; y < blockCoefficients; y += blockSize {
		dct.Inverse8(b, y, 1)
	}
	const half = blockCoefficients / 2
	for x := range blockSize {
		s := inverse4(b[x], b[x+8], b[x+16], b[x+24])
		d := inverse4(b[half+x], b[half+x+8], b[half+x+16], b[half+x+24])
		for z := range 4 {
			b[x+16*z], b[x+16*z+8] = s[z]+d[z], s[z]-d[z]
		}
	}
}

func inverse4(x0, x1, x2, x3 float32) [4]float32 {
	e0, e1 := float32(dct.C4*(x0+x2)), float32(dct.C4*(x0-x2))
	o0, o1 := float32(dct.C2*x1)+float32(dct.C6*x3), float32(dct.C6*x1)-float32(dct.C2*x3)
	return [4]float32{e0 + o0, e1 + o1, e1 - o1, e0 - o0}
}
