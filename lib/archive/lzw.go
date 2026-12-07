package archive

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// Unix compress: "\x1f\x9d", a byte of the most bits a code takes and
// whether block mode lets a CLEAR code empty the table, then LZW codes
// of 9 bits and up, least significant bit first. Codes are read in
// groups of eight; when the code width grows or the table is cleared,
// the rest of the group is skipped, as compress(1) writes it.
const (
	compressMaxBits   = 0x1f
	compressBlockMode = 0x80
	compressInitBits  = 9
	compressClear     = 256
	compressFirst     = 257
)

// compressReader decodes a Unix compress stream.
type compressReader struct {
	in        *bufio.Reader
	bitbuf    uint64
	nbits     uint
	pos       uint64
	origin    uint64
	maxBits   uint
	blockMode bool
	width     uint
	maxCode   int
	freeEnt   int
	oldCode   int
	finChar   byte
	prefix    []uint16
	suffix    []byte
	stack     []byte
	out       []byte
	err       error
}

func newCompressReader(r io.Reader) (io.ReadCloser, error) {
	br := bufio.NewReader(r)
	var h [3]byte
	if _, err := io.ReadFull(br, h[:]); err != nil {
		return nil, corrupt(fmt.Errorf("a compress header: %w", err))
	}
	if h[0] != 0x1f || h[1] != 0x9d {
		return nil, fmt.Errorf("%w: no compress signature", ErrCorrupt)
	}
	maxBits := uint(h[2] & compressMaxBits)
	if maxBits < compressInitBits || maxBits > 16 {
		return nil, fmt.Errorf("%w: compress codes of %d bits", ErrUnsupported, maxBits)
	}
	z := &compressReader{
		in: br, maxBits: maxBits, blockMode: h[2]&compressBlockMode != 0, oldCode: -1,
		prefix: make([]uint16, 1<<maxBits), suffix: make([]byte, 1<<maxBits),
	}
	for c := range 256 {
		z.suffix[c] = byte(c)
	}
	z.reset()
	z.freeEnt = 256
	if z.blockMode {
		z.freeEnt = compressFirst
	}
	return z, nil
}

func (z *compressReader) Close() error { return nil }

// reset starts the codes at their first width.
func (z *compressReader) reset() {
	z.width = compressInitBits
	z.maxCode = 1<<z.width - 1
	if z.width == z.maxBits {
		z.maxCode = 1 << z.maxBits
	}
}

// skipGroup moves to the end of the group of eight codes being read,
// which starts a new one at the new width.
func (z *compressReader) skipGroup() error {
	group := uint64(z.width) * 8
	target := z.origin + (z.pos-z.origin+group-1)/group*group
	for z.pos < target {
		if _, ok, err := z.bits(uint(min(target-z.pos, 32))); err != nil || !ok {
			z.pos = target
			return err
		}
	}
	z.origin = target
	return nil
}

// bits reads n bits; false at the end of the input.
func (z *compressReader) bits(n uint) (uint32, bool, error) {
	for z.nbits < n {
		b, err := z.in.ReadByte()
		if errors.Is(err, io.EOF) {
			return 0, false, nil
		}
		if err != nil {
			return 0, false, err
		}
		z.bitbuf |= uint64(b) << z.nbits
		z.nbits += 8
	}
	v := uint32(z.bitbuf & (1<<n - 1)) //nolint:gosec // n is at most 32
	z.bitbuf >>= n
	z.nbits -= n
	z.pos += uint64(n)
	return v, true, nil
}

func (z *compressReader) Read(p []byte) (int, error) {
	for len(z.out) == 0 {
		if z.err != nil {
			return 0, z.err
		}
		z.err = z.code()
	}
	n := copy(p, z.out)
	z.out = z.out[n:]
	return n, nil
}

// code decodes the next code into out.
func (z *compressReader) code() error {
	if z.freeEnt > z.maxCode && z.width < z.maxBits {
		if err := z.skipGroup(); err != nil {
			return err
		}
		z.width++
		z.maxCode = 1<<z.width - 1
		if z.width == z.maxBits {
			z.maxCode = 1 << z.maxBits
		}
	}
	v, ok, err := z.bits(z.width)
	if err != nil {
		return err
	}
	if !ok {
		return io.EOF
	}
	code := int(v)
	if z.oldCode == -1 {
		if code >= 256 {
			return fmt.Errorf("%w: a compress stream starting with code %d", ErrCorrupt, code)
		}
		z.oldCode, z.finChar = code, byte(code)
		z.out = append(z.stack[:0], byte(code))
		return nil
	}
	if code == compressClear && z.blockMode {
		for i := range z.prefix[:256] {
			z.prefix[i] = 0
		}
		z.freeEnt = compressFirst - 1
		if err := z.skipGroup(); err != nil {
			return err
		}
		z.reset()
		return nil
	}
	in := code
	z.stack = z.stack[:0]
	if code >= z.freeEnt {
		if code > z.freeEnt {
			return fmt.Errorf("%w: compress code %d past the table's %d", ErrCorrupt, code, z.freeEnt)
		}
		z.stack = append(z.stack, z.finChar)
		code = z.oldCode
	}
	for code >= 256 {
		z.stack = append(z.stack, z.suffix[code])
		code = int(z.prefix[code])
	}
	z.finChar = z.suffix[code]
	z.stack = append(z.stack, z.finChar)
	for i, j := 0, len(z.stack)-1; i < j; i, j = i+1, j-1 {
		z.stack[i], z.stack[j] = z.stack[j], z.stack[i]
	}
	z.out = z.stack
	if z.freeEnt < 1<<z.maxBits {
		z.prefix[z.freeEnt] = uint16(z.oldCode) //nolint:gosec // a code fits 16 bits
		z.suffix[z.freeEnt] = z.finChar
		z.freeEnt++
	}
	z.oldCode = in
	return nil
}
