package archive

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/bits"
)

// The LZ4 frame format: a magic number, a descriptor of flags, the
// block size and an optional content size and dictionary id, blocks
// each led by its size (its high bit set when stored), each optionally
// followed by its checksum, an empty block ending the frame, and an
// optional checksum of the content. Skippable frames carry other data.
const (
	lz4Magic           = 0x184d2204
	lz4SkippableMask   = 0xfffffff0
	lz4Skippable       = 0x184d2a50
	lz4Window          = 64 << 10
	lz4FlagIndependent = 0x20
	lz4FlagBlockSum    = 0x10
	lz4FlagSize        = 0x08
	lz4FlagContentSum  = 0x04
	lz4FlagDict        = 0x01
	lz4StoredBit       = 1 << 31
	lz4MinMatch        = 4
)

// lz4Reader decodes LZ4 frames one after another, a block at a time,
// the 64 KiB before it kept for blocks that refer back past their own.
type lz4Reader struct {
	in       *bufio.Reader
	flags    byte
	maxBlock int
	// out holds the window then the block decoded, unread from r on.
	out     []byte
	r       int
	src     []byte
	sum     xxh32
	inFrame bool
	err     error
}

func newLz4Reader(r io.Reader) io.Reader { return &lz4Reader{in: bufio.NewReader(r)} }

func (z *lz4Reader) Read(p []byte) (int, error) {
	for z.r == len(z.out) {
		if z.err != nil {
			return 0, z.err
		}
		z.err = z.block()
	}
	n := copy(p, z.out[z.r:])
	z.r += n
	return n, nil
}

// block decodes the next block, starting a frame first when none is
// open; io.EOF once the input ends between frames.
func (z *lz4Reader) block() error {
	if !z.inFrame {
		if err := z.frame(); err != nil {
			return err
		}
	}
	var sz [4]byte
	if _, err := io.ReadFull(z.in, sz[:]); err != nil {
		return corrupt(fmt.Errorf("an LZ4 block size: %w", unexpectedEOF(err)))
	}
	size := binary.LittleEndian.Uint32(sz[:])
	if size == 0 {
		z.inFrame = false
		if z.flags&lz4FlagContentSum != 0 {
			if _, err := io.ReadFull(z.in, sz[:]); err != nil {
				return corrupt(fmt.Errorf("an LZ4 content checksum: %w", unexpectedEOF(err)))
			}
			if binary.LittleEndian.Uint32(sz[:]) != z.sum.sum() {
				return fmt.Errorf("%w: the LZ4 content checksum does not match", ErrCorrupt)
			}
		}
		return nil
	}
	stored := size&lz4StoredBit != 0
	size &^= lz4StoredBit
	if int(size) > z.maxBlock {
		return fmt.Errorf("%w: an LZ4 block of %d bytes past its %d", ErrCorrupt, size, z.maxBlock)
	}
	if cap(z.src) < int(size) {
		z.src = make([]byte, size)
	}
	data := z.src[:size]
	if _, err := io.ReadFull(z.in, data); err != nil {
		return corrupt(fmt.Errorf("an LZ4 block: %w", unexpectedEOF(err)))
	}
	if z.flags&lz4FlagBlockSum != 0 {
		if _, err := io.ReadFull(z.in, sz[:]); err != nil {
			return corrupt(fmt.Errorf("an LZ4 block checksum: %w", unexpectedEOF(err)))
		}
		var h xxh32
		h.write(data)
		if binary.LittleEndian.Uint32(sz[:]) != h.sum() {
			return fmt.Errorf("%w: an LZ4 block checksum does not match", ErrCorrupt)
		}
	}
	keep := 0
	if z.flags&lz4FlagIndependent == 0 {
		keep = min(len(z.out), lz4Window)
	}
	z.out = append(z.out[:0], z.out[len(z.out)-keep:]...)
	start := len(z.out)
	var err error
	if stored {
		z.out = append(z.out, data...)
	} else if z.out, err = lz4Block(z.out, data, z.maxBlock); err != nil {
		return err
	}
	z.r = start
	z.sum.write(z.out[start:])
	return nil
}

// frame reads a frame's descriptor, passing over skippable frames.
func (z *lz4Reader) frame() error {
	for {
		var m [4]byte
		if _, err := io.ReadFull(z.in, m[:]); err != nil {
			if errors.Is(err, io.EOF) {
				return io.EOF
			}
			return corrupt(fmt.Errorf("an LZ4 frame: %w", err))
		}
		magic := binary.LittleEndian.Uint32(m[:])
		if magic&lz4SkippableMask == lz4Skippable {
			if _, err := io.ReadFull(z.in, m[:]); err != nil {
				return corrupt(fmt.Errorf("a skippable LZ4 frame: %w", unexpectedEOF(err)))
			}
			if _, err := z.in.Discard(int(binary.LittleEndian.Uint32(m[:]))); err != nil {
				return corrupt(fmt.Errorf("a skippable LZ4 frame: %w", unexpectedEOF(err)))
			}
			continue
		}
		if magic != lz4Magic {
			return fmt.Errorf("%w: an LZ4 frame of magic %#x", ErrUnsupported, magic)
		}
		break
	}
	var d [2]byte
	if _, err := io.ReadFull(z.in, d[:]); err != nil {
		return corrupt(fmt.Errorf("an LZ4 frame descriptor: %w", unexpectedEOF(err)))
	}
	if d[0]>>6 != 1 {
		return fmt.Errorf("%w: LZ4 frame version %d", ErrUnsupported, d[0]>>6)
	}
	if d[0]&lz4FlagDict != 0 {
		return fmt.Errorf("%w: an LZ4 frame needing a dictionary", ErrUnsupported)
	}
	bs := d[1] >> 4 & 7
	if bs < 4 {
		return fmt.Errorf("%w: LZ4 block size code %d", ErrCorrupt, bs)
	}
	extra := 1
	if d[0]&lz4FlagSize != 0 {
		extra += 8
	}
	if _, err := z.in.Discard(extra); err != nil {
		return corrupt(fmt.Errorf("an LZ4 frame descriptor: %w", unexpectedEOF(err)))
	}
	z.flags, z.maxBlock, z.inFrame = d[0], 1<<(8+2*bs), true
	z.sum = xxh32{}
	z.out, z.r = z.out[:0], 0
	return nil
}

// lz4Block appends to out what the LZ4 block src decodes to, at most
// limit bytes, its matches reaching back into out.
func lz4Block(out, src []byte, limit int) ([]byte, error) {
	start := len(out)
	for i := 0; i < len(src); {
		token := src[i]
		i++
		lit := int(token >> 4)
		if lit == 15 {
			n, next, err := lz4Length(src, i)
			if err != nil {
				return nil, err
			}
			lit, i = lit+n, next
		}
		if lit > len(src)-i || len(out)-start+lit > limit {
			return nil, fmt.Errorf("%w: LZ4 literals past their block", ErrCorrupt)
		}
		out = append(out, src[i:i+lit]...)
		i += lit
		if i == len(src) {
			return out, nil
		}
		if i+2 > len(src) {
			return nil, fmt.Errorf("%w: an LZ4 offset cut short", ErrCorrupt)
		}
		off := int(binary.LittleEndian.Uint16(src[i:]))
		i += 2
		match := int(token&15) + lz4MinMatch
		if token&15 == 15 {
			n, next, err := lz4Length(src, i)
			if err != nil {
				return nil, err
			}
			match, i = match+n, next
		}
		if off == 0 || off > len(out) || len(out)-start+match > limit {
			return nil, fmt.Errorf("%w: an LZ4 match at %d of %d", ErrCorrupt, off, len(out))
		}
		from := len(out) - off
		for k := range match {
			out = append(out, out[from+k])
		}
	}
	return out, nil
}

// lz4Length reads the bytes adding to a length: each adds itself, and
// 255 says another follows.
func lz4Length(src []byte, i int) (int, int, error) {
	n := 0
	for {
		if i == len(src) {
			return 0, 0, fmt.Errorf("%w: an LZ4 length cut short", ErrCorrupt)
		}
		b := src[i]
		i++
		n += int(b)
		if n > 1<<30 {
			return 0, 0, fmt.Errorf("%w: an LZ4 length past its block", ErrCorrupt)
		}
		if b != 255 {
			return n, i, nil
		}
	}
}

func unexpectedEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

// xxh32 is the 32-bit xxHash of seed 0, which LZ4 checks frames and
// blocks with, written in pieces.
type xxh32 struct {
	v     [4]uint32
	buf   [16]byte
	nbuf  int
	total uint64
	init  bool
}

const (
	xxPrime1 = 2654435761
	xxPrime2 = 2246822519
	xxPrime3 = 3266489917
	xxPrime4 = 668265263
	xxPrime5 = 374761393
)

func xxRound(acc, input uint32) uint32 {
	return bits.RotateLeft32(acc+input*xxPrime2, 13) * xxPrime1
}

func (h *xxh32) write(p []byte) {
	if !h.init {
		p1, p2 := uint32(xxPrime1), uint32(xxPrime2)
		h.v = [4]uint32{p1 + p2, p2, 0, -p1}
		h.init = true
	}
	h.total += uint64(len(p))
	if h.nbuf > 0 {
		n := copy(h.buf[h.nbuf:], p)
		h.nbuf += n
		p = p[n:]
		if h.nbuf < 16 {
			return
		}
		h.stripe(h.buf[:])
		h.nbuf = 0
	}
	for len(p) >= 16 {
		h.stripe(p[:16])
		p = p[16:]
	}
	h.nbuf = copy(h.buf[:], p)
}

func (h *xxh32) stripe(p []byte) {
	for i := range h.v {
		h.v[i] = xxRound(h.v[i], binary.LittleEndian.Uint32(p[4*i:]))
	}
}

func (h *xxh32) sum() uint32 {
	var acc uint32
	if h.total >= 16 {
		acc = bits.RotateLeft32(h.v[0], 1) + bits.RotateLeft32(h.v[1], 7) + bits.RotateLeft32(h.v[2], 12) + bits.RotateLeft32(h.v[3], 18)
	} else {
		acc = xxPrime5
	}
	acc += uint32(h.total) //nolint:gosec // xxHash adds the length modulo 2^32
	p := h.buf[:h.nbuf]
	for len(p) >= 4 {
		acc = bits.RotateLeft32(acc+binary.LittleEndian.Uint32(p)*xxPrime3, 17) * xxPrime4
		p = p[4:]
	}
	for _, b := range p {
		acc = bits.RotateLeft32(acc+uint32(b)*xxPrime5, 11) * xxPrime1
	}
	acc ^= acc >> 15
	acc *= xxPrime2
	acc ^= acc >> 13
	acc *= xxPrime3
	acc ^= acc >> 16
	return acc
}
