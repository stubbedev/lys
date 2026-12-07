package archive

import (
	"bufio"
	"errors"
	"fmt"
	"io"
)

// errDeflate64 is a deflate64 stream that does not decode.
var errDeflate64 = errors.New("deflate64")

// Deflate64 is deflate with a 64 KiB window: length code 285 takes
// sixteen extra bits, and distance codes 30 and 31 reach past 32 KiB.
const (
	deflate64Window = 1 << 16
	deflate64Ring   = 2 * deflate64Window
	maxCodeBits     = 15
	endOfBlock      = 256
)

var (
	lengthBase  = [29]uint16{3, 4, 5, 6, 7, 8, 9, 10, 11, 13, 15, 17, 19, 23, 27, 31, 35, 43, 51, 59, 67, 83, 99, 115, 131, 163, 195, 227, 3}
	lengthExtra = [29]uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 16}
	distBase    = [32]uint32{1, 2, 3, 4, 5, 7, 9, 13, 17, 25, 33, 49, 65, 97, 129, 193, 257, 385, 513, 769, 1025, 1537, 2049, 3073, 4097, 6145, 8193, 12289, 16385, 24577, 32769, 49153}
	distExtra   = [32]uint8{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14}
	clenOrder   = [19]uint8{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}
)

// huffman is a canonical Huffman code: how many codes each length has,
// and the symbols in code order.
type huffman struct {
	count  [maxCodeBits + 1]uint16
	symbol []uint16
}

// build makes the code of lengths, a symbol's length zero for unused;
// an over-subscribed set of lengths is an error, an incomplete one is
// allowed as deflate allows it.
func (h *huffman) build(lengths []uint8) error {
	h.count = [maxCodeBits + 1]uint16{}
	for _, l := range lengths {
		h.count[l]++
	}
	left := 1
	for l := 1; l <= maxCodeBits; l++ {
		left = left<<1 - int(h.count[l])
		if left < 0 {
			return fmt.Errorf("%w: an over-subscribed code", errDeflate64)
		}
	}
	var offs [maxCodeBits + 2]uint16
	for l := 1; l <= maxCodeBits; l++ {
		offs[l+1] = offs[l] + h.count[l]
	}
	h.symbol = make([]uint16, offs[maxCodeBits+1])
	for s, l := range lengths {
		if l != 0 {
			h.symbol[offs[l]] = uint16(s)
			offs[l]++
		}
	}
	return nil
}

// deflate64Reader inflates a deflate64 stream. What it decodes goes
// through a ring twice the window, the window behind what is unread.
type deflate64Reader struct {
	in    io.ByteReader
	bits  uint32
	nbits uint
	ring  [deflate64Ring]byte
	// w and r are how much was written to the ring and read from it.
	w, r uint64
	// The block being decoded: whether one is, whether it is the
	// last, how many stored bytes it has left, its codes, and the
	// copy it is part way through.
	inBlock, final bool
	stored         int
	isStored       bool
	lit, dist      huffman
	copyLen        int
	copyDist       uint64
	err            error
}

func newDeflate64Reader(r io.Reader) io.Reader {
	br, ok := r.(io.ByteReader)
	if !ok {
		br = bufio.NewReader(r)
	}
	return &deflate64Reader{in: br}
}

func (d *deflate64Reader) Read(p []byte) (int, error) {
	for d.w == d.r {
		if d.err != nil {
			return 0, d.err
		}
		d.err = d.fill()
	}
	start := d.r % deflate64Ring
	n := min(uint64(len(p)), d.w-d.r, deflate64Ring-start)
	copy(p, d.ring[start:start+n])
	d.r += n
	return int(n), nil
}

func (d *deflate64Reader) put(b byte) {
	d.ring[d.w%deflate64Ring] = b
	d.w++
}

func (d *deflate64Reader) need(n uint) error {
	for d.nbits < n {
		b, err := d.in.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return err
		}
		d.bits |= uint32(b) << d.nbits
		d.nbits += 8
	}
	return nil
}

func (d *deflate64Reader) take(n uint) (uint32, error) {
	if n == 0 {
		return 0, nil
	}
	if err := d.need(n); err != nil {
		return 0, err
	}
	v := d.bits & (1<<n - 1)
	d.bits >>= n
	d.nbits -= n
	return v, nil
}

// decode reads one symbol of h, a bit at a time.
func (d *deflate64Reader) decode(h *huffman) (uint16, error) {
	code, first, index := 0, 0, 0
	for l := 1; l <= maxCodeBits; l++ {
		b, err := d.take(1)
		if err != nil {
			return 0, err
		}
		code |= int(b)
		count := int(h.count[l])
		if code-count < first {
			return h.symbol[index+code-first], nil
		}
		index += count
		first = (first + count) << 1
		code <<= 1
	}
	return 0, fmt.Errorf("%w: a code past its table", errDeflate64)
}

// fill decodes until the ring holds a window unread, or the stream
// ends.
func (d *deflate64Reader) fill() error {
	for d.w-d.r < deflate64Window {
		switch {
		case d.copyLen > 0:
			d.put(d.ring[(d.w-d.copyDist)%deflate64Ring])
			d.copyLen--
		case !d.inBlock && d.final:
			return io.EOF
		case !d.inBlock:
			if err := d.header(); err != nil {
				return err
			}
		case d.isStored && d.stored == 0:
			d.inBlock = false
		case d.isStored:
			b, err := d.in.ReadByte()
			if err != nil {
				return io.ErrUnexpectedEOF
			}
			d.put(b)
			d.stored--
		default:
			if err := d.symbol(); err != nil {
				return err
			}
		}
	}
	return nil
}

// symbol decodes a literal, a copy or the block's end.
func (d *deflate64Reader) symbol() error {
	s, err := d.decode(&d.lit)
	if err != nil {
		return err
	}
	switch {
	case s < endOfBlock:
		d.put(byte(s))
		return nil
	case s == endOfBlock:
		d.inBlock = false
		return nil
	case int(s-257) >= len(lengthBase):
		return fmt.Errorf("%w: length code %d", errDeflate64, s)
	}
	extra, err := d.take(uint(lengthExtra[s-257]))
	if err != nil {
		return err
	}
	length := int(lengthBase[s-257]) + int(extra)
	ds, err := d.decode(&d.dist)
	if err != nil {
		return err
	}
	if int(ds) >= len(distBase) {
		return fmt.Errorf("%w: distance code %d", errDeflate64, ds)
	}
	dextra, err := d.take(uint(distExtra[ds]))
	if err != nil {
		return err
	}
	dist := uint64(distBase[ds]) + uint64(dextra)
	if dist > d.w || dist > deflate64Window {
		return fmt.Errorf("%w: a distance of %d after %d bytes", errDeflate64, dist, d.w)
	}
	d.copyLen, d.copyDist = length, dist
	return nil
}

// header reads a block's header and its codes.
func (d *deflate64Reader) header() error {
	h, err := d.take(3)
	if err != nil {
		return err
	}
	d.final, d.inBlock, d.isStored = h&1 != 0, true, false
	switch h >> 1 {
	case 0:
		d.bits, d.nbits = 0, 0
		var lens [4]byte
		for i := range lens {
			if lens[i], err = d.in.ReadByte(); err != nil {
				return io.ErrUnexpectedEOF
			}
		}
		n, nn := uint16(lens[0])|uint16(lens[1])<<8, uint16(lens[2])|uint16(lens[3])<<8
		if n != ^nn {
			return fmt.Errorf("%w: a stored block's length does not match its complement", errDeflate64)
		}
		d.isStored, d.stored = true, int(n)
		return nil
	case 1:
		return d.fixed()
	case 2:
		return d.dynamic()
	}
	return fmt.Errorf("%w: block type 3", errDeflate64)
}

func (d *deflate64Reader) fixed() error {
	var lengths [288 + 32]uint8
	for i := range 288 {
		switch {
		case i < 144:
			lengths[i] = 8
		case i < 256:
			lengths[i] = 9
		case i < 280:
			lengths[i] = 7
		default:
			lengths[i] = 8
		}
	}
	for i := 288; i < len(lengths); i++ {
		lengths[i] = 5
	}
	if err := d.lit.build(lengths[:288]); err != nil {
		return err
	}
	return d.dist.build(lengths[288:])
}

func (d *deflate64Reader) dynamic() error {
	h, err := d.take(14)
	if err != nil {
		return err
	}
	nlen, ndist, ncode := int(h&0x1f)+257, int(h>>5&0x1f)+1, int(h>>10)+4
	if nlen > 286 {
		return fmt.Errorf("%w: %d length codes", errDeflate64, nlen)
	}
	var clens [19]uint8
	for i := range ncode {
		v, err := d.take(3)
		if err != nil {
			return err
		}
		clens[clenOrder[i]] = uint8(v) //nolint:gosec // three bits
	}
	var cl huffman
	if err := cl.build(clens[:]); err != nil {
		return err
	}
	lengths := make([]uint8, nlen+ndist)
	for i := 0; i < len(lengths); {
		s, err := d.decode(&cl)
		if err != nil {
			return err
		}
		if s < 16 {
			lengths[i] = uint8(s)
			i++
			continue
		}
		var rep uint32
		var val uint8
		switch s {
		case 16:
			if i == 0 {
				return fmt.Errorf("%w: a repeat with nothing before it", errDeflate64)
			}
			val = lengths[i-1]
			rep, err = d.take(2)
			rep += 3
		case 17:
			rep, err = d.take(3)
			rep += 3
		default:
			rep, err = d.take(7)
			rep += 11
		}
		if err != nil {
			return err
		}
		if i+int(rep) > len(lengths) {
			return fmt.Errorf("%w: code lengths past their count", errDeflate64)
		}
		for range rep {
			lengths[i] = val
			i++
		}
	}
	if lengths[endOfBlock] == 0 {
		return fmt.Errorf("%w: a block without its end code", errDeflate64)
	}
	if err := d.lit.build(lengths[:nlen]); err != nil {
		return err
	}
	return d.dist.build(lengths[nlen:])
}
