package sevenzip

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// bcj undoes the x86 BCJ filter: the targets of the CALL and JMP
// instructions (E8 and E9) it made absolute go back to relative, as
// xz's simple x86 filter does. Bytes go through a buffer, of which the
// last four wait for more input, since an instruction may span them.
type bcj struct {
	in       io.Reader
	buf      []byte
	r, conv  int
	w        int
	pos      uint32
	prevMask uint32
	prevPos  uint32
	eof      bool
	err      error
}

func newBCJ(in io.Reader) io.Reader {
	return &bcj{in: in, buf: make([]byte, readBuffer), prevPos: ^uint32(0) - 4}
}

func (b *bcj) Read(p []byte) (int, error) {
	for b.r == b.conv {
		if b.eof {
			if b.err != nil {
				return 0, b.err
			}
			return 0, io.EOF
		}
		b.fill()
	}
	n := copy(p, b.buf[b.r:b.conv])
	b.r += n
	return n, nil
}

// fill moves what is unread to the buffer's start, reads more, and
// converts what is followed by enough bytes; at the end it passes
// the last few as they are.
func (b *bcj) fill() {
	b.pos += uint32(b.r) //nolint:gosec // at most the buffer's length
	b.w = copy(b.buf, b.buf[b.r:b.w])
	b.r, b.conv = 0, 0
	for b.w < len(b.buf) && !b.eof {
		n, err := b.in.Read(b.buf[b.w:])
		b.w += n
		if err != nil {
			b.eof = true
			if !errors.Is(err, io.EOF) {
				b.err = err
			}
		}
		if n == 0 && err == nil {
			break
		}
	}
	b.conv = b.x86(b.buf[:b.w])
	if b.eof {
		b.conv = b.w
	}
}

func testMSByte(b byte) bool { return b == 0 || b == 0xff }

var (
	maskToAllowed   = [8]bool{true, true, true, false, true, false, false, false}
	maskToBitNumber = [8]uint32{0, 1, 2, 2, 3, 3, 3, 3}
)

// x86 converts buf, which starts at b.pos in the stream, and returns
// how much of it is done.
func (b *bcj) x86(buf []byte) int {
	if len(buf) < 5 {
		return 0
	}
	now := b.pos
	prevMask, prevPos := b.prevMask, b.prevPos
	if now-prevPos > 5 {
		prevPos = now - 5
	}
	limit := len(buf) - 5
	i := 0
	for i <= limit {
		c := buf[i]
		if c != 0xe8 && c != 0xe9 {
			i++
			continue
		}
		at := now + uint32(i)
		offset := at - prevPos
		prevPos = at
		if offset > 5 {
			prevMask = 0
		} else {
			for range offset {
				prevMask &= 0x77
				prevMask <<= 1
			}
		}
		c = buf[i+4]
		if testMSByte(c) && maskToAllowed[(prevMask>>1)&7] && prevMask>>1 < 0x10 {
			src := binary.LittleEndian.Uint32(buf[i+1:])
			var dest uint32
			for {
				dest = src - (at + 5)
				if prevMask == 0 {
					break
				}
				j := maskToBitNumber[prevMask>>1]
				c = byte(dest >> (24 - j*8)) //nolint:gosec // the byte j counts from the top
				if !testMSByte(c) {
					break
				}
				src = dest ^ (1<<(32-j*8) - 1)
			}
			dest &= 0x01ffffff
			if dest&0x01000000 != 0 {
				dest |= 0xff000000
			}
			binary.LittleEndian.PutUint32(buf[i+1:], dest)
			i += 5
			prevMask = 0
		} else {
			i++
			prevMask |= 1
			if testMSByte(c) {
				prevMask |= 0x10
			}
		}
	}
	b.prevMask, b.prevPos = prevMask, prevPos
	return i
}

// The range coder BCJ2 decodes its jump flags with.
const (
	topValue      = 1 << 24
	bitModelTotal = 1 << 11
	moveBits      = 5
)

// bcj2 undoes the BCJ2 filter: its main stream with the targets of
// CALL (E8), JMP (E9) and Jcc (0F 8x) instructions taken out, those of
// CALLs in the call stream and of the others in the jump stream, big
// endian and absolute, and a range-coded flag per instruction saying
// whether its target was taken out.
type bcj2 struct {
	main, call, jump *bufio.Reader
	rc               *bufio.Reader
	probs            [256 + 2]uint16
	rng, code        uint32
	started          bool
	prev             byte
	out, size        uint64
	pending          [4]byte
	npending, at     int
	err              error
}

func newBCJ2(inputs []io.Reader, size uint64) io.Reader {
	b := &bcj2{size: size, rng: 0xffffffff}
	b.main, b.call, b.jump, b.rc = buffered(inputs[0]), buffered(inputs[1]), buffered(inputs[2]), buffered(inputs[3])
	for i := range b.probs {
		b.probs[i] = bitModelTotal >> 1
	}
	return b
}

func buffered(r io.Reader) *bufio.Reader {
	if br, ok := r.(*bufio.Reader); ok {
		return br
	}
	return bufio.NewReaderSize(r, readBuffer)
}

func (b *bcj2) Read(p []byte) (int, error) {
	if b.err != nil {
		return 0, b.err
	}
	if !b.started {
		for range 5 {
			c, err := b.rc.ReadByte()
			if err != nil {
				b.err = fmt.Errorf("%w: BCJ2's range coder: %w", ErrMalformed, unexpected(err))
				return 0, b.err
			}
			b.code = b.code<<8 | uint32(c)
		}
		b.started = true
	}
	n := 0
	for n < len(p) && b.out < b.size {
		if b.at < b.npending {
			p[n] = b.pending[b.at]
			b.at++
			n++
			b.out++
			continue
		}
		c, err := b.main.ReadByte()
		if err != nil {
			b.err = fmt.Errorf("%w: BCJ2's main stream: %w", ErrMalformed, unexpected(err))
			return n, b.err
		}
		p[n] = c
		n++
		b.out++
		if !isJump(b.prev, c) {
			b.prev = c
			continue
		}
		if b.out == b.size {
			break
		}
		if err := b.jumped(c); err != nil {
			b.err = err
			return n, err
		}
	}
	if n == 0 && b.out == b.size {
		return 0, io.EOF
	}
	return n, nil
}

// jumped decodes whether the instruction opcode c ends had its target
// taken out, and when it had, puts it back.
func (b *bcj2) jumped(c byte) error {
	prob := &b.probs[257]
	switch c {
	case 0xe8:
		prob = &b.probs[b.prev]
	case 0xe9:
		prob = &b.probs[256]
	}
	bound := (b.rng >> 11) * uint32(*prob)
	if b.code < bound {
		b.rng = bound
		*prob += (bitModelTotal - *prob) >> moveBits
		b.prev = c
		return b.normalize()
	}
	b.rng -= bound
	b.code -= bound
	*prob -= *prob >> moveBits
	if err := b.normalize(); err != nil {
		return err
	}
	src := b.jump
	if c == 0xe8 {
		src = b.call
	}
	var v [4]byte
	if _, err := io.ReadFull(src, v[:]); err != nil {
		return fmt.Errorf("%w: BCJ2's jump targets: %w", ErrMalformed, unexpected(err))
	}
	dest := binary.BigEndian.Uint32(v[:]) - uint32(b.out+4) //nolint:gosec // positions wrap at 32 bits as the filter's do
	binary.LittleEndian.PutUint32(b.pending[:], dest)
	b.npending, b.at = 4, 0
	b.prev = byte(dest >> 24)
	return nil
}

func (b *bcj2) normalize() error {
	if b.rng >= topValue {
		return nil
	}
	c, err := b.rc.ReadByte()
	if err != nil {
		return fmt.Errorf("%w: BCJ2's range coder: %w", ErrMalformed, unexpected(err))
	}
	b.rng <<= 8
	b.code = b.code<<8 | uint32(c)
	return nil
}

// isJump reports whether c, after prev, ends the opcode of a CALL, a
// JMP or a Jcc.
func isJump(prev, c byte) bool { return c&0xfe == 0xe8 || prev == 0x0f && c&0xf0 == 0x80 }

func unexpected(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

// delta undoes the Delta filter: each byte had the one dist bytes
// before it subtracted.
type delta struct {
	in      io.Reader
	dist    int
	history [256]byte
	pos     byte
}

func newDelta(in io.Reader, dist int) io.Reader { return &delta{in: in, dist: dist} }

func (d *delta) Read(p []byte) (int, error) {
	n, err := d.in.Read(p)
	for i := range p[:n] {
		p[i] += d.history[(d.dist+int(d.pos))&0xff]
		d.history[d.pos] = p[i]
		d.pos--
	}
	return n, err
}
