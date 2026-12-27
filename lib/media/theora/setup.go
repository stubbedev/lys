package theora

import (
	"fmt"
	"math/bits"

	"github.com/stubbedev/lys/lib/media/internal/msb"
)

const (
	qualities     = 64
	predictions   = 2
	huffmanTables = 80
	maxCodes      = 32
	maxCodeBits   = 32
	tokenBits     = 5
	lookupBits    = 8
)

// setup is the setup header (Theora I specification section 6.4), its
// quantization parameters worked into the matrices they stand for.
type setup struct {
	filterLimits [qualities]uint8
	quant        quantizers
	huffman      [huffmanTables]huffman
}

// matrix is a quantization matrix, in zig-zag order.
type matrix [blockCoeffs]uint16

// quantizers are the matrices by quality index, prediction (intra, then
// inter) and plane.
type quantizers [qualities][predictions][planes]matrix

// minimumQuantizers are the least a DC and an AC coefficient's divisor
// is, intra and inter (section 6.4.3).
var minimumQuantizers = [predictions][2]uint32{{16, 8}, {32, 16}}

// maxQuantizer is the most a divisor is (section 6.4.3).
const maxQuantizer = 4096

func (s *setup) parse(body []byte) error {
	var r msb.Reader
	r.Reset(body)
	width := uint(r.Read(3))
	for i := range s.filterLimits {
		s.filterLimits[i] = uint8(r.Read(width)) //nolint:gosec // at most seven bits
	}
	if err := s.quant.parse(&r); err != nil {
		return err
	}
	for i := range s.huffman {
		if err := s.huffman[i].parse(&r); err != nil {
			return fmt.Errorf("table %d of the Huffman codes: %w", i, err)
		}
	}
	if r.Overrun() {
		return fmt.Errorf("it ends inside its tables: %w", ErrInvalidHeader)
	}
	return nil
}

// quantRanges are the quality indices one base matrix each marks, those
// between them interpolated: QRSIZES and QRBMIS for one prediction and
// plane.
type quantRanges struct {
	n     int
	sizes [qualities - 1]int
	bases [qualities]int
}

func (q *quantizers) parse(r *msb.Reader) error {
	scales := func() (s [qualities]uint32) {
		width := uint(r.Read(4)) + 1
		for i := range s {
			s[i] = uint32(r.Read(width)) //nolint:gosec // at most 16 bits
		}
		return s
	}
	ac, dc := scales(), scales()
	bases := make([][blockCoeffs]uint8, r.Int(9)+1)
	if r.Left() < len(bases)*blockCoeffs*8 {
		return fmt.Errorf("%d base matrices in %d bits: %w", len(bases), r.Left(), ErrInvalidHeader)
	}
	for i := range bases {
		for c := range bases[i] {
			bases[i][c] = uint8(r.Read(8)) //nolint:gosec // eight bits
		}
	}
	var ranges [predictions * planes]quantRanges
	for i := range ranges {
		if i > 0 && !r.Flag() {
			from := i - 1
			if i >= planes && r.Flag() {
				from = i - planes
			}
			ranges[i] = ranges[from]
		} else if err := ranges[i].parse(r, len(bases)); err != nil {
			return fmt.Errorf("quantization ranges %d: %w", i, err)
		}
		prediction, plane := i/planes, i%planes
		ranges[i].each(func(qi, size, from, to, at int) {
			m := &q[qi][prediction][plane]
			for z := range m {
				c := zigzag[z]
				base := (2*(size-at)*int(bases[from][c]) + 2*at*int(bases[to][c]) + size) / (2 * size)
				scale, least := ac[qi], minimumQuantizers[prediction][1]
				if z == 0 {
					scale, least = dc[qi], minimumQuantizers[prediction][0]
				}
				m[z] = uint16(max(least, min(scale*uint32(base)/100*4, maxQuantizer))) //nolint:gosec // at most maxQuantizer
			}
		})
	}
	return nil
}

func (q *quantRanges) parse(r *msb.Reader, bases int) error {
	*q = quantRanges{}
	width := uint(bits.Len(uint(bases - 1)))
	base := func() (int, error) {
		b := r.Int(width)
		if b >= bases {
			return 0, fmt.Errorf("base matrix %d of %d: %w", b, bases, ErrInvalidHeader)
		}
		return b, nil
	}
	var err error
	if q.bases[0], err = base(); err != nil {
		return err
	}
	const last = qualities - 1
	for qi := 0; qi < last; q.n++ {
		size := r.Int(uint(bits.Len(uint(last-1-qi)))) + 1
		if qi += size; qi > last {
			return fmt.Errorf("ranges that reach quality %d: %w", qi, ErrInvalidHeader)
		}
		q.sizes[q.n] = size
		if q.bases[q.n+1], err = base(); err != nil {
			return err
		}
	}
	return nil
}

// each calls fn with every quality index, the size of its range, the
// base matrices at the range's ends and how far into the range it is.
func (q *quantRanges) each(fn func(qi, size, from, to, at int)) {
	qi := 0
	for i, size := range q.sizes[:q.n] {
		for at := range size {
			fn(qi, size, q.bases[i], q.bases[i+1], at)
			qi++
		}
	}
	fn(qi, q.sizes[q.n-1], q.bases[q.n-1], q.bases[q.n], q.sizes[q.n-1])
}

// huffman is a code of up to maxCodes tokens. lookup has what the next
// lookupBits bits lead to: a token with the bits its code takes, or, for
// a longer code, the node to go on from.
type huffman struct {
	lookup [1 << lookupBits]code
	nodes  [][2]code
}

// code is a token with the length of its code, or a node when bits is
// inner.
type code struct {
	value uint8
	bits  uint8
}

const inner = 0xff

func (h *huffman) parse(r *msb.Reader) error {
	h.nodes = make([][2]code, 0, maxCodes)
	leaves := 0
	var node func(depth int) (code, error)
	node = func(depth int) (code, error) {
		if r.Flag() {
			if leaves == maxCodes {
				return code{}, fmt.Errorf("more than %d codes: %w", maxCodes, ErrInvalidHeader)
			}
			leaves++
			return code{value: uint8(r.Read(tokenBits)), bits: uint8(depth)}, nil //nolint:gosec // five bits, and at most maxCodeBits
		}
		if depth == maxCodeBits || len(h.nodes) == maxCodes {
			return code{}, fmt.Errorf("a code tree past %d bits or %d codes: %w", maxCodeBits, maxCodes, ErrInvalidHeader)
		}
		n := len(h.nodes)
		h.nodes = append(h.nodes, [2]code{})
		for bit := range 2 {
			child, err := node(depth + 1)
			if err != nil {
				return code{}, err
			}
			h.nodes[n][bit] = child
		}
		return code{value: uint8(n), bits: inner}, nil //nolint:gosec // below maxCodes
	}
	root, err := node(0)
	if err != nil {
		return err
	}
	for i := range h.lookup {
		c := root
		for bit := lookupBits - 1; bit >= 0 && c.bits == inner; bit-- {
			c = h.nodes[c.value][i>>bit&1]
		}
		h.lookup[i] = c
	}
	return nil
}

func (h *huffman) token(r *msb.Reader) uint8 {
	c := h.lookup[r.Peek(lookupBits)]
	if c.bits != inner {
		r.Skip(uint(c.bits))
		return c.value
	}
	r.Skip(lookupBits)
	for c.bits == inner {
		c = h.nodes[c.value][r.Read(1)]
	}
	return c.value
}
