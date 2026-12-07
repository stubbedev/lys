package sevenzip

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/stubbedev/lys/lib/ppmd"
)

// 7z's PPMd: PPMd variant H of the order and memory its properties
// give, coded with 7z's range coder, which starts with a zero byte and
// renormalises a byte at a time while its range is below 2^24.
const (
	ppmdTop       = 1 << 24
	ppmdMaxMemory = 1 << 30
	ppmdMinOrder  = 2
	ppmdMaxOrder  = 64
)

// ppmdRange is 7z's range decoder.
type ppmdRange struct {
	in        io.ByteReader
	code, rng uint32
	err       error
}

func (r *ppmdRange) byte() uint32 {
	c, err := r.in.ReadByte()
	if err != nil && r.err == nil {
		r.err = err
	}
	return uint32(c)
}

func (r *ppmdRange) normalize() {
	for r.rng < ppmdTop {
		r.code = r.code<<8 | r.byte()
		r.rng <<= 8
	}
}

func (r *ppmdRange) Threshold(total uint32) uint32 {
	r.rng /= total
	return r.code / r.rng
}

func (r *ppmdRange) Decode(start, size uint32) {
	r.code -= start * r.rng
	r.rng *= size
	r.normalize()
}

func (r *ppmdRange) DecodeBit(size0, total uint32) uint32 {
	bound := r.rng / total * size0
	if r.code < bound {
		r.rng = bound
		r.normalize()
		return 0
	}
	r.code -= bound
	r.rng -= bound
	r.normalize()
	return 1
}

// ppmdReader decodes the n bytes of a PPMd stream.
type ppmdReader struct {
	model *ppmd.Model
	rc    ppmdRange
	left  uint64
}

func newPPMd(props []byte, src io.Reader, n uint64) (io.Reader, error) {
	if len(props) != 5 {
		return nil, fmt.Errorf("%w: PPMd properties of %d bytes", ErrMalformed, len(props))
	}
	order, mem := int(props[0]), binary.LittleEndian.Uint32(props[1:])
	if order < ppmdMinOrder || order > ppmdMaxOrder || mem < 1<<11 {
		return nil, fmt.Errorf("%w: a PPMd model of order %d and %d bytes", ErrMalformed, order, mem)
	}
	if mem > ppmdMaxMemory {
		return nil, fmt.Errorf("%w: a PPMd model of %d bytes, past the %d allowed", ErrUnsupported, mem, ppmdMaxMemory)
	}
	br, ok := src.(io.ByteReader)
	if !ok {
		br = bufio.NewReaderSize(src, readBuffer)
	}
	r := &ppmdReader{model: &ppmd.Model{}, rc: ppmdRange{in: br, rng: 0xffffffff}, left: n}
	if r.rc.byte() != 0 {
		return nil, fmt.Errorf("%w: a PPMd stream not starting with zero", ErrMalformed)
	}
	for range 4 {
		r.rc.code = r.rc.code<<8 | r.rc.byte()
	}
	if r.rc.err != nil || r.rc.code == 0xffffffff {
		return nil, fmt.Errorf("%w: a PPMd stream's start", ErrMalformed)
	}
	r.model.Start(mem, order)
	return r, nil
}

func (r *ppmdReader) Read(p []byte) (int, error) {
	if r.left == 0 {
		return 0, io.EOF
	}
	n := 0
	for n < len(p) && r.left > 0 {
		c := r.model.DecodeSymbol(&r.rc)
		if c < 0 || r.rc.err != nil && !errors.Is(r.rc.err, io.EOF) {
			return n, fmt.Errorf("%w: a PPMd stream ends %d bytes short", ErrMalformed, r.left)
		}
		p[n] = byte(c) //nolint:gosec // a symbol, below 256
		n++
		r.left--
	}
	return n, nil
}
