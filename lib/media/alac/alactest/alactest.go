// Package alactest encodes Apple Lossless packets for tests, as Apple's
// reference encoder (ALACEncoder.cpp, ag_enc.c, dp_enc.c, matrix_enc.c)
// codes them, written from that encoder's side so a decoder's reading
// is checked against it: escaped (uncompressed) frames, and compressed
// frames of a chosen predictor, coefficients, stereo mixing and bytes
// shifted out, their residuals in the adaptive Golomb coding.
package alactest

import (
	"encoding/binary"
	"fmt"
	"math/bits"

	"github.com/stubbedev/lys/lib/intconv"
)

// The Golomb coding's parameters Apple's encoder writes, and its
// constants.
const (
	historyMult    = 40
	initialHistory = 10
	riceLimit      = 14
	maxRun         = 255
	qbShift        = 9
	qb             = 1 << qbShift
	mmulShift      = 2
	mdenShift      = qbShift - mmulShift - 1
	moff           = 1 << (mdenShift - 2)
	bitOff         = 24
	maxPrefix      = 9
	runBits        = 16
	maxCodeBits    = 25
	meanClamp      = 0xffff
	maxZeroRun     = 65535
	firstOrder     = 31
)

// The element types the encoder writes.
const (
	elemSingle = 0
	elemPair   = 1
	elemLFE    = 3
	elemData   = 4
	elemFill   = 6
	elemEnd    = 7
)

// Stream is what the magic cookie says of a stream.
type Stream struct {
	FrameLength, BitDepth, Channels, SampleRate int
}

// Cookie is the stream's ALACSpecificConfig, its Golomb parameters
// Apple's.
func Cookie(s Stream) []byte {
	b := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](s.FrameLength))
	b = append(b, 0, intconv.Must[byte](s.BitDepth), historyMult, initialHistory, riceLimit, intconv.Must[byte](s.Channels))
	b = binary.BigEndian.AppendUint16(b, maxRun)
	b = binary.BigEndian.AppendUint32(b, 0)
	b = binary.BigEndian.AppendUint32(b, 0)
	return binary.BigEndian.AppendUint32(b, intconv.Must[uint32](s.SampleRate))
}

// Coding is how a packet's elements are coded.
type Coding struct {
	// Verbatim escapes the elements: their samples as they are.
	Verbatim bool
	// Order is the predictor's order, Coefs its starting coefficients
	// and DenShift their fractional bits; FirstOrder integrates the
	// residuals once more before it.
	Order      int
	Coefs      []int16
	DenShift   int
	FirstOrder bool
	// PBFactor scales the history multiplier, by quarters.
	PBFactor int
	// MixBits and MixRes mix a pair's channels.
	MixBits, MixRes int
	// ShiftBytes is the low bytes of each sample sent apart.
	ShiftBytes int
	// Fill and Data put a fill element and a data stream element of
	// that many bytes before the first audio element.
	Fill, Data int
}

// elements are the element types of a stream of each channel count, in
// Apple's order.
var elements = [...][]int{
	1: {elemSingle},
	2: {elemPair},
	3: {elemSingle, elemPair},
	4: {elemSingle, elemPair, elemSingle},
	5: {elemSingle, elemPair, elemPair},
	6: {elemSingle, elemPair, elemPair, elemLFE},
	7: {elemSingle, elemPair, elemPair, elemSingle, elemLFE},
	8: {elemSingle, elemPair, elemPair, elemPair, elemLFE},
}

// Encode codes the frames of samples, interleaved at the stream's
// depth, as one packet: a partial frame where they are fewer than the
// stream's frame length.
func Encode(s Stream, c Coding, samples []int32) ([]byte, error) {
	if len(samples)%s.Channels != 0 {
		return nil, fmt.Errorf("alactest: %d samples of %d channels", len(samples), s.Channels)
	}
	n := len(samples) / s.Channels
	if n > s.FrameLength {
		return nil, fmt.Errorf("alactest: %d frames past the frame length %d", n, s.FrameLength)
	}
	var w bitWriter
	if c.Fill > 0 {
		w.put(elemFill, 3)
		if c.Fill >= 15 {
			w.put(15, 4)
			w.put(uint64(c.Fill-15+1), 8)
		} else {
			w.put(uint64(c.Fill), 4)
		}
		w.put(0, 8*c.Fill)
	}
	if c.Data > 0 {
		w.put(elemData, 3)
		w.put(0, 4)
		w.put(1, 1)
		w.put(uint64(c.Data), 8)
		w.align()
		w.put(0, 8*c.Data)
	}
	ch := 0
	for _, typ := range elements[s.Channels] {
		width := 1
		if typ == elemPair {
			width = 2
		}
		chans := make([][]int32, width)
		for i := range chans {
			chans[i] = make([]int32, n)
			for j := range n {
				chans[i][j] = samples[j*s.Channels+ch+i]
			}
		}
		element(&w, s, c, typ, chans, n)
		ch += width
	}
	w.put(elemEnd, 3)
	w.align()
	return w.b, nil
}

func element(w *bitWriter, s Stream, c Coding, typ int, chans [][]int32, n int) {
	width := len(chans)
	w.put(uint64(typ), 3) //nolint:gosec // an element type
	w.put(0, 4)
	w.put(0, 12)
	partial := n < s.FrameLength
	w.put(bit(partial), 1)
	shiftBytes := c.ShiftBytes
	if c.Verbatim {
		shiftBytes = 0
	}
	w.put(uint64(shiftBytes), 2)
	w.put(bit(c.Verbatim), 1)
	if partial {
		w.put(uint64(n), 32) //nolint:gosec // a frame count
	}
	if c.Verbatim {
		for j := range n {
			for _, x := range chans {
				w.put(uint64(uint32(x[j])), s.BitDepth) //nolint:gosec // a sample's two's complement bits
			}
		}
		return
	}
	shift := 8 * shiftBytes
	high := make([][]int32, width)
	for i, x := range chans {
		high[i] = make([]int32, n)
		for j, v := range x {
			high[i][j] = v >> shift
		}
	}
	if width == 2 {
		high[0], high[1] = mix(high[0], high[1], c.MixBits, c.MixRes)
	}
	chanBits := s.BitDepth - shift + width - 1
	w.put(uint64(c.MixBits), 8)             //nolint:gosec // a test's mix bits
	w.put(uint64(uint8(int8(c.MixRes))), 8) //nolint:gosec // a signed byte
	residuals := make([][]int32, width)
	mode := 0
	if c.FirstOrder {
		mode = 1
	}
	for i, x := range high {
		w.put(uint64(mode<<4|c.DenShift), 8)    //nolint:gosec // a test's mode and shift
		w.put(uint64(c.PBFactor<<5|c.Order), 8) //nolint:gosec // a test's factor and order
		coefs := make([]int16, c.Order)
		copy(coefs, c.Coefs)
		for _, k := range coefs {
			w.put(uint64(uint16(k)), 16) //nolint:gosec // a coefficient's two's complement bits
		}
		residuals[i] = predict(x, coefs, c.Order, chanBits, c.DenShift)
		if c.FirstOrder {
			residuals[i] = predict(residuals[i], nil, firstOrder, chanBits, 0)
		}
	}
	for j := range n {
		for _, x := range chans {
			w.put(uint64(uint32(x[j])&(1<<shift-1)), shift) //nolint:gosec // the low bits of a sample
		}
	}
	pb := uint32(historyMult * c.PBFactor / 4) //nolint:gosec // a test's factor
	for _, r := range residuals {
		compress(w, r, pb, chanBits)
	}
}

// mix is matrix_enc.c's mixing of a pair: u the weighted mean of left
// and right, v their difference.
func mix(l, r []int32, mixBits, mixRes int) (u, v []int32) {
	u, v = make([]int32, len(l)), make([]int32, len(l))
	m2 := int32(1<<mixBits - mixRes) //nolint:gosec // a test's mix
	for j := range l {
		if mixRes == 0 {
			u[j], v[j] = l[j], r[j]
			continue
		}
		u[j] = (int32(mixRes)*l[j] + m2*r[j]) >> mixBits //nolint:gosec // a test's mix
		v[j] = l[j] - r[j]
	}
	return u, v
}

// predict is dp_enc.c's pc_block: the residuals of in against its
// adaptive linear predictor of the order given, which adapts coefs.
func predict(in []int32, coefs []int16, order, chanBits, denShift int) []int32 {
	num := len(in)
	pc := make([]int32, num)
	if num == 0 {
		return pc
	}
	shift := 32 - chanBits
	wrap := func(v int32) int32 { return v << shift >> shift }
	pc[0] = in[0]
	if order == 0 {
		copy(pc, in)
		return pc
	}
	if order == firstOrder {
		for j := 1; j < num; j++ {
			pc[j] = wrap(in[j] - in[j-1])
		}
		return pc
	}
	for j := 1; j <= order && j < num; j++ {
		pc[j] = wrap(in[j] - in[j-1])
	}
	lim := order + 1
	denHalf := int32(1) << (denShift - 1)
	for j := lim; j < num; j++ {
		top := in[j-lim]
		var sum int32
		for k := range order {
			sum += int32(coefs[k]) * (in[j-1-k] - top)
		}
		del := wrap(in[j] - top - (sum+denHalf)>>denShift)
		pc[j] = del
		del0 := del
		switch {
		case del > 0:
			for k := order - 1; k >= 0; k-- {
				dd := top - in[j-1-k]
				sgn := sign(dd)
				coefs[k] -= int16(sgn)                            //nolint:gosec // -1, 0 or 1
				del0 -= int32(order-k) * ((sgn * dd) >> denShift) //nolint:gosec // order under 31
				if del0 <= 0 {
					break
				}
			}
		case del < 0:
			for k := order - 1; k >= 0; k-- {
				dd := top - in[j-1-k]
				sgn := sign(dd)
				coefs[k] += int16(sgn)                             //nolint:gosec // -1, 0 or 1
				del0 -= int32(order-k) * ((-sgn * dd) >> denShift) //nolint:gosec // order under 31
				if del0 >= 0 {
					break
				}
			}
		}
	}
	return pc
}

func sign(v int32) int32 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

// compress is ag_enc.c's dyn_comp: the residuals in the adaptive Golomb
// coding, runs of zeros where the history falls low.
func compress(w *bitWriter, pc []int32, pb uint32, chanBits int) {
	mb := uint32(initialHistory)
	wb := uint32(1)<<riceLimit - 1
	zmode := uint32(0)
	for c := 0; c < len(pc); {
		k := min(lg3a(mb>>qbShift), riceLimit)
		m := uint32(1)<<k - 1
		del := pc[c]
		c++
		mapped := uint32(2 * abs(del)) //nolint:gosec // a residual of at most 32 bits
		if del < 0 {
			mapped--
		}
		n := mapped - zmode
		code(w, n, m, k, maxCodeBits, chanBits)
		mb = pb*(n+zmode) + mb - (pb*mb)>>qbShift
		if n > meanClamp {
			mb = meanClamp
		}
		zmode = 0
		if mb<<mmulShift >= qb || c >= len(pc) {
			continue
		}
		zmode = 1
		nz := uint32(0)
		for c < len(pc) && pc[c] == 0 {
			c++
			nz++
			if nz >= maxZeroRun {
				zmode = 0
				break
			}
		}
		rk := uint32(bits.LeadingZeros32(mb)-bitOff) + (mb+moff)>>mdenShift //nolint:gosec // the history is under 128 here
		code(w, nz, (uint32(1)<<rk-1)&wb, rk, maxPrefix+runBits, runBits)
		mb = 0
	}
}

// code writes n in the Golomb code of k and m, escaped to maxPrefix ones
// and escapeBits plain bits where its quotient reaches maxPrefix or its
// code would take more than most bits.
func code(w *bitWriter, n, m, k uint32, most, escapeBits int) {
	if div := n / m; div < maxPrefix {
		mod := n - m*div
		de := uint32(0)
		if mod == 0 {
			de = 1
		}
		numBits := div + k + 1 - de
		if int(numBits) <= most {
			w.put(uint64((1<<div-1)<<(k+1-de)+mod+1-de), int(numBits))
			return
		}
	}
	w.put(1<<maxPrefix-1, maxPrefix)
	w.put(uint64(n), escapeBits)
}

func lg3a(x uint32) uint32 { return uint32(bits.Len32(x+3)) - 1 } //nolint:gosec // at most 32

func abs(v int32) int64 {
	if v < 0 {
		return -int64(v)
	}
	return int64(v)
}

func bit(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// bitWriter writes bits most significant first.
type bitWriter struct {
	b []byte
	n int
}

// put writes the low k bits of v, k at most 64.
func (w *bitWriter) put(v uint64, k int) {
	for i := k - 1; i >= 0; i-- {
		if w.n%8 == 0 {
			w.b = append(w.b, 0)
		}
		if v>>i&1 == 1 {
			w.b[len(w.b)-1] |= 0x80 >> (w.n % 8)
		}
		w.n++
	}
}

func (w *bitWriter) align() { w.n = (w.n + 7) &^ 7 }
