package sevenzip

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// branch undoes a branch filter: the targets of a processor's
// branches it made absolute go back to relative. Bytes go through a
// buffer, code converting what it can of it, at its position in the
// stream, and saying how much: the rest waits for more input, since an
// instruction may span the buffer's end. At the end the last few pass
// as they are.
type branch struct {
	in      io.Reader
	buf     []byte
	r, conv int
	w       int
	pos     uint32
	eof     bool
	err     error
	code    func(buf []byte, pos uint32) int
}

func newBranch(in io.Reader, start uint32, code func([]byte, uint32) int) *branch {
	return &branch{in: in, buf: make([]byte, readBuffer), pos: start, code: code}
}

// bcj is the x86 BCJ filter's state: the targets of the CALL and JMP
// instructions (E8 and E9) it made absolute go back to relative, as
// xz's simple x86 filter does.
type bcj struct {
	prevMask uint32
	prevPos  uint32
}

func newBCJ(in io.Reader) io.Reader {
	x := &bcj{prevPos: ^uint32(0) - 4}
	return newBranch(in, 0, x.x86)
}

func (b *branch) Read(p []byte) (int, error) {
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
func (b *branch) fill() {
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
	b.conv = b.code(b.buf[:b.w], b.pos)
	if b.eof {
		b.conv = b.w
	}
}

func testMSByte(b byte) bool { return b == 0 || b == 0xff }

var (
	maskToAllowed   = [8]bool{true, true, true, false, true, false, false, false}
	maskToBitNumber = [8]uint32{0, 1, 2, 2, 3, 3, 3, 3}
)

// x86 converts buf, which starts at now in the stream, and returns
// how much of it is done.
func (b *bcj) x86(buf []byte, now uint32) int {
	if len(buf) < 5 {
		return 0
	}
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

// arm undoes ARM's filter: BL targets, 24 bits of words, little
// endian, every four bytes.
func arm(buf []byte, pos uint32) int {
	i := 0
	for ; i+4 <= len(buf); i += 4 {
		if buf[i+3] != 0xeb {
			continue
		}
		v := (uint32(buf[i+2])<<16 | uint32(buf[i+1])<<8 | uint32(buf[i])) << 2
		v = (v - (pos + uint32(i) + 8)) >> 2
		buf[i], buf[i+1], buf[i+2] = byte(v), byte(v>>8), byte(v>>16) //nolint:gosec // wraps as the filter does
	}
	return i
}

// armThumb undoes the ARM Thumb filter: the two halves of BL pairs,
// every two bytes.
func armThumb(buf []byte, pos uint32) int {
	i := 0
	for ; i+4 <= len(buf); i += 2 {
		if buf[i+1]&0xf8 != 0xf0 || buf[i+3]&0xf8 != 0xf8 {
			continue
		}
		src := (uint32(buf[i+1])&7)<<19 | uint32(buf[i])<<11 | (uint32(buf[i+3])&7)<<8 | uint32(buf[i+2])
		dest := ((src << 1) - (pos + uint32(i) + 4)) >> 1
		buf[i+1] = 0xf0 | byte(dest>>19&7)
		buf[i] = byte(dest >> 11) //nolint:gosec // wraps as the filter does
		buf[i+3] = 0xf8 | byte(dest>>8&7)
		buf[i+2] = byte(dest) //nolint:gosec // wraps as the filter does
		i += 2
	}
	return i
}

// arm64 undoes the ARM64 filter: BL targets, and ADRP pages within
// 512 MiB, every four bytes.
func arm64(buf []byte, pos uint32) int {
	i := 0
	for ; i+4 <= len(buf); i += 4 {
		pc := pos + uint32(i)
		v := binary.LittleEndian.Uint32(buf[i:])
		switch {
		case v>>26 == 0x25:
			binary.LittleEndian.PutUint32(buf[i:], 0x94000000|(v-(pc>>2))&0x03ffffff)
		case v&0x9f000000 == 0x90000000:
			src := v>>29&3 | v>>3&0x001ffffc
			if (src+0x00020000)&0x001c0000 != 0 {
				continue
			}
			dest := src - (pc >> 12)
			v &= 0x9000001f
			v |= (dest & 3) << 29
			v |= (dest & 0x0003fffc) << 3
			v |= (0 - (dest & 0x00020000)) & 0x00e00000
			binary.LittleEndian.PutUint32(buf[i:], v)
		}
	}
	return i
}

// ppc undoes the PowerPC filter: big-endian "bl" targets.
func ppc(buf []byte, pos uint32) int {
	i := 0
	for ; i+4 <= len(buf); i += 4 {
		if buf[i]>>2 != 0x12 || buf[i+3]&3 != 1 {
			continue
		}
		src := (uint32(buf[i])&3)<<24 | uint32(buf[i+1])<<16 | uint32(buf[i+2])<<8 | uint32(buf[i+3])&^3
		dest := src - (pos + uint32(i))
		buf[i] = 0x48 | byte(dest>>24&3)
		buf[i+1] = byte(dest >> 16)           //nolint:gosec // wraps as the filter does
		buf[i+2] = byte(dest >> 8)            //nolint:gosec // wraps as the filter does
		buf[i+3] = buf[i+3]&3 | byte(dest)&^3 //nolint:gosec // wraps as the filter does
	}
	return i
}

// sparc undoes the SPARC filter: big-endian "call" targets.
func sparc(buf []byte, pos uint32) int {
	i := 0
	for ; i+4 <= len(buf); i += 4 {
		if (buf[i] != 0x40 || buf[i+1]&0xc0 != 0) && (buf[i] != 0x7f || buf[i+1]&0xc0 != 0xc0) {
			continue
		}
		src := binary.BigEndian.Uint32(buf[i:]) << 2
		dest := (src - (pos + uint32(i))) >> 2
		dest = ((0-(dest>>22&1))<<22)&0x3fffffff | dest&0x3fffff | 0x40000000
		binary.BigEndian.PutUint32(buf[i:], dest)
	}
	return i
}

// ia64Templates are the slots of each bundle template that hold
// branches, a bit each.
var ia64Templates = [32]byte{16: 4, 17: 4, 18: 6, 19: 6, 22: 7, 23: 7, 24: 4, 25: 4, 28: 4, 29: 4}

// ia64 undoes the Itanium filter: in each 16-byte bundle, the targets
// of the branches in the slots its template says.
func ia64(buf []byte, pos uint32) int {
	i := 0
	for ; i+16 <= len(buf); i += 16 {
		mask := ia64Templates[buf[i]&0x1f]
		for slot, bit := 0, uint(5); slot < 3; slot, bit = slot+1, bit+41 {
			if mask>>slot&1 == 0 {
				continue
			}
			at, shift := int(bit>>3), bit&7
			var inst uint64
			for j := range 6 {
				inst |= uint64(buf[i+at+j]) << (8 * j)
			}
			norm := inst >> shift
			if norm>>37&0xf != 5 || norm>>9&7 != 0 {
				continue
			}
			src := uint32(norm>>13&0xfffff) | uint32(norm>>36&1)<<20
			dest := ((src << 4) - (pos + uint32(i))) >> 4
			norm &^= uint64(0x8fffff) << 13
			norm |= uint64(dest&0xfffff) << 13
			norm |= uint64(dest&0x100000) << (36 - 20)
			inst = inst&(1<<shift-1) | norm<<shift
			for j := range 6 {
				buf[i+at+j] = byte(inst >> (8 * j)) //nolint:gosec // wraps as the filter does
			}
		}
	}
	return i
}

// riscv undoes the RISC-V filter, as xz and 7-Zip write it: JAL
// targets, and AUIPC with the instruction after it, which the filter
// packed into an AUIPC to x2 and the absolute address in big endian;
// an AUIPC pair it escaped goes back the same way.
func riscv(buf []byte, pos uint32) int {
	if len(buf) < 8 {
		return 0
	}
	last := len(buf) - 8
	i := 0
	for ; i <= last; i += 2 {
		inst := uint32(buf[i])
		if inst == 0xef {
			b1 := uint32(buf[i+1])
			if b1&0x0d != 0 {
				continue
			}
			b2, b3 := uint32(buf[i+2]), uint32(buf[i+3])
			addr := (b1&0xf0)<<13 | b2<<9 | b3<<1
			addr -= pos + uint32(i)
			buf[i+1] = byte(b1&0x0f | addr>>8&0xf0)                      //nolint:gosec // wraps as the filter does
			buf[i+2] = byte(addr>>16&0x0f | addr>>7&0x10 | addr<<4&0xe0) //nolint:gosec // wraps as the filter does
			buf[i+3] = byte(addr>>4&0x7f | addr>>13&0x80)                //nolint:gosec // wraps as the filter does
			i += 4 - 2
			continue
		}
		if inst&0x7f != 0x17 {
			continue
		}
		inst = binary.LittleEndian.Uint32(buf[i:])
		var inst2 uint32
		if inst&0xe80 != 0 {
			inst2 = binary.LittleEndian.Uint32(buf[i+4:])
			if ((inst<<8)^(inst2-3))&0xf8003 != 0 {
				i += 6 - 2
				continue
			}
			addr := inst&0xfffff000 + inst2>>20
			inst = 0x17 | 2<<7 | inst2<<12
			inst2 = addr
		} else {
			rs1 := inst >> 27
			if (inst-0x3117)<<18 >= rs1&0x1d {
				i += 4 - 2
				continue
			}
			addr := binary.BigEndian.Uint32(buf[i+4:]) - (pos + uint32(i))
			inst2 = inst>>12 | addr<<20
			inst = 0x17 | rs1<<7 | (addr+0x800)&0xfffff000
		}
		binary.LittleEndian.PutUint32(buf[i:], inst)
		binary.LittleEndian.PutUint32(buf[i+4:], inst2)
		i += 8 - 2
	}
	return i
}
