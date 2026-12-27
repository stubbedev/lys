package mpeg2

import "encoding/binary"

// edgeBuffer holds a reference block that reaches outside its picture,
// padded with the samples at the edge, a line and a sample more than the
// largest prediction for its half samples.
type edgeBuffer [edgeStride * (mbSize + 1)]uint8

const edgeStride = mbSize + blockSize

// predict forms the macroblock's prediction from its vectors, 7.6: the
// average of both directions where it has two.
func (s *slice) predict() {
	average := false
	for dir, flag := range [...]int{forward: mbForward, backward: mbBackward} {
		if s.directions&flag == 0 {
			continue
		}
		if s.p.structure == frameStructure {
			s.predictFrame(dir, average)
		} else {
			s.predictField(dir, average)
		}
		average = true
	}
}

func (s *slice) predictFrame(dir int, average bool) {
	p := s.p
	const fieldLines = mbSize / 2
	y := s.row * fieldLines
	switch s.motion {
	case motionFrame:
		s.predictArea(p.dst, p.references[dir], s.row*mbSize, mbSize, s.pel(dir, s.vectors[0][dir]), average)
	case motionField:
		for i := range 2 {
			s.predictArea(fieldOf(p.dst.frame, i), p.fields[dir][s.selects[i][dir]], y, fieldLines, s.vectors[i][dir], average)
		}
	case motionDualPrime:
		v := s.vectors[0][dir]
		for parity := range 2 {
			dst := fieldOf(p.dst.frame, parity)
			// The other field of the reference is a field away from the
			// one shown first, and three from the one after it.
			distance := 3
			if p.topFieldFirst == (parity == 0) {
				distance = 1
			}
			s.predictArea(dst, p.fields[dir][parity], y, fieldLines, v, false)
			s.predictArea(dst, p.fields[dir][1-parity], y, fieldLines, s.derived(v, distance, parity), true)
		}
	}
}

func (s *slice) predictField(dir int, average bool) {
	p := s.p
	y, v := s.row*mbSize, s.vectors[0][dir]
	switch s.motion {
	case motionField:
		s.predictArea(p.dst, p.fields[dir][s.selects[0][dir]], y, mbSize, v, average)
	case motion16x8:
		const half = mbSize / 2
		for i := range 2 {
			s.predictArea(p.dst, p.fields[dir][s.selects[i][dir]], y+i*half, half, s.vectors[i][dir], average)
		}
	case motionDualPrime:
		parity := p.structure.parity()
		s.predictArea(p.dst, p.fields[dir][parity], y, mbSize, v, false)
		s.predictArea(p.dst, p.fields[dir][1-parity], y, mbSize, s.derived(v, 1, parity), true)
	}
}

// pel is a frame vector in half samples, which MPEG-1 may code in whole
// ones.
func (s *slice) pel(dir int, v vector) vector {
	if s.p.fullPel[dir] {
		return vector{2 * v.x, 2 * v.y}
	}
	return v
}

// derived is the dual prime vector into the field of the other parity
// than the one predicted, distance fields away, 7.6.3.6.
func (s *slice) derived(v vector, distance, parity int) vector {
	shift := -1
	if parity == 1 {
		shift = 1
	}
	return vector{
		x: halfAwayFromZero(v.x*distance) + s.differential.x,
		y: halfAwayFromZero(v.y*distance) + s.differential.y + shift,
	}
}

func halfAwayFromZero(v int) int {
	if v > 0 {
		v++
	}
	return v >> 1
}

// predictArea predicts height lines of the macroblock's column from line
// y of dst on, in all three planes, from ref displaced by v.
func (s *slice) predictArea(dst, ref area, y, height int, v vector, average bool) {
	l := s.p.layout
	s.predictPlane(0, dst, ref, s.col*mbSize, y, mbSize, height, v, average)
	shift := l.chromaShift()
	v.x /= 2
	if shift == 1 {
		v.y /= 2
	}
	for plane := 1; plane < len(dst.frame.planes); plane++ {
		s.predictPlane(plane, dst, ref, s.col*blockSize, y>>shift, blockSize, height>>shift, v, average)
	}
}

func (s *slice) predictPlane(plane int, dst, ref area, x, y, width, height int, v vector, average bool) {
	stride, lines := s.p.layout.plane(plane)
	to := dst.frame.planes[plane][(dst.first+y*dst.step)*stride+x:]
	fx, fy, halfX, halfY := x+v.x>>1, y+v.y>>1, v.x&1, v.y&1
	from, fromStride := ref.frame.planes[plane], stride*ref.step
	if lines /= ref.step; fx < 0 || fy < 0 || fx+width+halfX > stride || fy+height+halfY > lines {
		s.edge.pad(from[ref.first*stride:], fromStride, stride, lines, fx, fy, width+1, height+1)
		from, fromStride = s.edge[:], edgeStride
	} else {
		from = from[(ref.first+fy*ref.step)*stride+fx:]
	}
	for at := 0; at < width; at += blockSize {
		interpolate(to[at:], from[at:], stride*dst.step, fromStride, height, halfX, halfY, average)
	}
}

// pad copies the block at x, y of a plane, where a sample outside the
// plane is the one at its edge.
func (e *edgeBuffer) pad(from []uint8, fromStride, planeWidth, planeHeight, x, y, width, height int) {
	for j := range height {
		line := from[min(max(y+j, 0), planeHeight-1)*fromStride:][:planeWidth]
		for i := range width {
			e[j*edgeStride+i] = line[min(max(x+i, 0), planeWidth-1)]
		}
	}
}

// The samples are averaged eight at a time in a word: lowBits is the bits
// a halving would shift into the sample below, and the average of four
// is taken of their upper six bits and lower two apart.
const (
	lowBits   = 0xfefefefefefefefe
	upperSix  = 0xfcfcfcfcfcfcfcfc
	lowerTwo  = 0x0303030303030303
	roundFour = 0x0202020202020202
)

// average2 is (a+b+1)>>1 of each sample.
func average2(a, b uint64) uint64 { return (a | b) - (a^b)&lowBits>>1 }

// interpolate writes eight samples of each of height lines, displaced by
// half a sample across and down, over dst or averaged with it.
func interpolate(dst, src []uint8, dstStride, srcStride, height, halfX, halfY int, average bool) {
	switch {
	case halfX+halfY == 0:
		for ; height > 0; height-- {
			store(dst, binary.LittleEndian.Uint64(src), average)
			if height > 1 {
				dst, src = dst[dstStride:], src[srcStride:]
			}
		}
	case halfY == 0:
		for ; height > 0; height-- {
			store(dst, average2(binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[1:])), average)
			if height > 1 {
				dst, src = dst[dstStride:], src[srcStride:]
			}
		}
	case halfX == 0:
		above := binary.LittleEndian.Uint64(src)
		for ; height > 0; height-- {
			src = src[srcStride:]
			below := binary.LittleEndian.Uint64(src)
			store(dst, average2(above, below), average)
			above = below
			if height > 1 {
				dst = dst[dstStride:]
			}
		}
	default:
		high, low := pairSum(src)
		for ; height > 0; height-- {
			src = src[srcStride:]
			h, l := pairSum(src)
			store(dst, high+h+(low+l+roundFour)>>2&lowerTwo, average)
			high, low = h, l
			if height > 1 {
				dst = dst[dstStride:]
			}
		}
	}
}

// pairSum is the sum of each sample and the one after it: a quarter of
// their upper six bits', and their lower two bits'.
func pairSum(src []uint8) (high, low uint64) {
	a, b := binary.LittleEndian.Uint64(src), binary.LittleEndian.Uint64(src[1:])
	return a&upperSix>>2 + b&upperSix>>2, a&lowerTwo + b&lowerTwo
}

func store(dst []uint8, v uint64, average bool) {
	if average {
		v = average2(binary.LittleEndian.Uint64(dst), v)
	}
	binary.LittleEndian.PutUint64(dst, v)
}
