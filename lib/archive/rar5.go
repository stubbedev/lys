package archive

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
)

// RAR 5's compression: LZ77 over a window of up to the dictionary's
// size, coded in blocks of Huffman-coded symbols, each block's header
// saying its size and whether new code tables lead it; filters
// (Delta, x86 E8 and E8E9, ARM) undo what was done to ranges of the
// output before it is written. A solid file goes on from the window,
// tables and distances the file before it left.
const (
	rar5NC  = 306
	rar5DC  = 64
	rar5DCX = 80
	rar5LDC = 16
	rar5RC  = 44
	rar5BC  = 20

	rar5MaxFilter   = 0x400000
	rar5MaxFilters  = 8192
	rar5MaxCodeBits = 15
	rar5QuickBits   = 10
	// rar5Slack is room past the dictionary for what is decoded but
	// not yet written: a filter's range, and a chunk beyond it.
	rar5Slack = rar5MaxFilter + 1<<20
	rar5Chunk = 256 << 10

	rar5FilterDelta = 0
	rar5FilterE8    = 1
	rar5FilterE8E9  = 2
	rar5FilterARM   = 3
)

// rar5Huff is a canonical Huffman code: the symbols in code order, how
// many codes each length has and the first code of each, and a table
// of the codes rar5QuickBits long or shorter.
type rar5Huff struct {
	count [rar5MaxCodeBits + 1]uint32
	first [rar5MaxCodeBits + 1]uint32
	offs  [rar5MaxCodeBits + 1]uint32
	syms  []uint16
	quick [1 << rar5QuickBits]uint32
}

func (h *rar5Huff) build(lengths []byte) error {
	h.count = [rar5MaxCodeBits + 1]uint32{}
	for _, l := range lengths {
		h.count[l&0xf]++
	}
	h.count[0] = 0
	code, left := uint32(0), 1
	var offs uint32
	for l := 1; l <= rar5MaxCodeBits; l++ {
		code = (code + h.count[l-1]) << 1
		h.first[l], h.offs[l] = code, offs
		offs += h.count[l]
		left = left<<1 - int(h.count[l])
		if left < 0 {
			return fmt.Errorf("%w: an over-subscribed RAR code", ErrCorrupt)
		}
	}
	h.syms = make([]uint16, offs)
	next := h.offs
	for s, l := range lengths {
		if l&0xf != 0 {
			h.syms[next[l&0xf]] = uint16(s)
			next[l&0xf]++
		}
	}
	h.quick = [1 << rar5QuickBits]uint32{}
	for l := 1; l <= rar5QuickBits; l++ {
		for i := range h.count[l] {
			c := (h.first[l] + i) << (rar5QuickBits - l)
			v := (uint32(h.syms[h.offs[l]+i])+1)<<4 | uint32(l)
			for k := range uint32(1) << (rar5QuickBits - l) {
				h.quick[c+k] = v
			}
		}
	}
	return nil
}

// decode reads one symbol.
func (h *rar5Huff) decode(b *rarBits) (uint16, error) {
	v := b.peek(rar5MaxCodeBits)
	if q := h.quick[v>>(rar5MaxCodeBits-rar5QuickBits)]; q != 0 {
		b.skip(uint(q & 0xf))
		return uint16(q>>4) - 1, nil //nolint:gosec // a symbol
	}
	for l := rar5QuickBits + 1; l <= rar5MaxCodeBits; l++ {
		code := v >> (rar5MaxCodeBits - l)
		if code >= h.first[l] && code-h.first[l] < h.count[l] {
			b.skip(uint(l))
			return h.syms[h.offs[l]+code-h.first[l]], nil
		}
	}
	return 0, fmt.Errorf("%w: a RAR code past its table", ErrCorrupt)
}

// rarBits reads bits most significant first, zeros past the end of
// the input, counting how many were taken.
type rarBits struct {
	in   io.ByteReader
	buf  uint64
	n    uint
	pos  uint64
	end  bool
	over uint
}

func (b *rarBits) fill() {
	for b.n <= 56 {
		c, err := b.in.ReadByte()
		if err != nil {
			b.end = true
			b.over += 8
			c = 0
		}
		b.buf |= uint64(c) << (56 - b.n)
		b.n += 8
	}
}

// peek is the next n bits, at most 32.
func (b *rarBits) peek(n uint) uint32 {
	if b.n < n {
		b.fill()
	}
	return uint32(b.buf >> (64 - n)) //nolint:gosec // n is at most 32
}

func (b *rarBits) skip(n uint) {
	if b.n < n {
		b.fill()
	}
	b.buf <<= n
	b.n -= n
	b.pos += uint64(n)
}

func (b *rarBits) take(n uint) uint32 {
	if n == 0 {
		return 0
	}
	v := b.peek(n)
	b.skip(n)
	return v
}

// overrun reports whether more bits were taken than the input held.
func (b *rarBits) overrun() bool { return b.end && b.over > b.n }

// rar5Filter is a filter to apply to the output's range from start,
// length bytes long, at positions counted from the stream's start.
type rar5Filter struct {
	start    uint64
	length   uint32
	typ      byte
	channels int
}

// rar5Decoder decodes RAR 5's compression for one file after another
// of a solid stream.
type rar5Decoder struct {
	bits     rarBits
	version  int
	win      []byte
	dict     uint64
	pos      uint64
	written  uint64
	fileFrom uint64
	fileEnd  uint64
	oldDist  [4]uint64
	lastLen  uint32
	ld, dd   rar5Huff
	ldd, rd  rar5Huff
	tables   bool
	// The block being decoded: where its data ends, in bits, and
	// whether it is the file's last.
	blockEnd  uint64
	lastBlock bool
	inBlock   bool
	finished  bool
	filters   []rar5Filter
	filtered  []byte
	out       []byte
	err       error
}

func newRar5Decoder(packed io.Reader, dict, size uint64, version int) *rar5Decoder {
	d := &rar5Decoder{dict: dict, win: make([]byte, dict+rar5Slack)}
	for i := range d.oldDist {
		d.oldDist[i] = ^uint64(0)
	}
	d.next(packed, size, version)
	return d
}

// next starts the file of size bytes packed holds, going on from the
// file before it.
func (d *rar5Decoder) next(packed io.Reader, size uint64, version int) {
	br, ok := packed.(io.ByteReader)
	if !ok {
		br = bufio.NewReader(packed)
	}
	d.bits = rarBits{in: br}
	d.version = version
	d.fileFrom, d.fileEnd = d.pos, d.pos+size
	d.written = d.pos
	d.filters = d.filters[:0]
	d.inBlock, d.finished, d.out, d.err = false, false, nil, nil
}

func (d *rar5Decoder) Read(p []byte) (int, error) {
	for len(d.out) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		if d.written == d.fileEnd {
			return 0, io.EOF
		}
		d.err = d.step()
	}
	n := copy(p, d.out)
	d.out = d.out[n:]
	return n, nil
}

// step decodes a chunk, the whole range of a filter starting in it,
// then makes ready what can be written.
func (d *rar5Decoder) step() error {
	target := d.written + rar5Chunk
	if len(d.filters) > 0 && d.filters[0].start < target {
		target = max(target, d.filters[0].start+uint64(d.filters[0].length))
	}
	for !d.finished && d.pos < target && d.pos < d.fileEnd {
		if err := d.symbol(); err != nil {
			return err
		}
	}
	if d.pos > d.fileEnd {
		return fmt.Errorf("%w: RAR data past the file's end", ErrCorrupt)
	}
	d.ready()
	if len(d.out) == 0 && (d.finished || d.pos == d.fileEnd) {
		if d.written < d.fileEnd {
			return fmt.Errorf("%w: RAR data ending after %d of %d bytes", ErrCorrupt, d.written-d.fileFrom, d.fileEnd-d.fileFrom)
		}
		return io.EOF
	}
	return nil
}

// ready puts in out what can be written: up to the first filter's
// range, or that range filtered once it is decoded whole.
func (d *rar5Decoder) ready() {
	limit := d.pos
	if len(d.filters) > 0 {
		f := d.filters[0]
		if d.written == f.start && d.pos >= f.start+uint64(f.length) {
			d.filtered = d.window(f.start, uint64(f.length), d.filtered[:0])
			d.out = d.apply(f, d.filtered)
			d.written += uint64(f.length)
			d.filters = d.filters[1:]
			return
		}
		limit = min(limit, f.start)
	}
	if limit <= d.written {
		return
	}
	d.out = d.window(d.written, limit-d.written, d.out[:0])
	d.written = limit
}

// window appends to dst the n bytes decoded from the stream position
// at.
func (d *rar5Decoder) window(at, n uint64, dst []byte) []byte {
	w := uint64(len(d.win))
	for n > 0 {
		i := at % w
		k := min(n, w-i)
		dst = append(dst, d.win[i:i+k]...)
		at, n = at+k, n-k
	}
	return dst
}

func (d *rar5Decoder) put(c byte) {
	d.win[d.pos%uint64(len(d.win))] = c
	d.pos++
}

// symbol decodes one symbol, reading a block's header first when the
// block before ended.
func (d *rar5Decoder) symbol() error {
	if !d.inBlock || d.bits.pos >= d.blockEnd {
		if d.inBlock && d.lastBlock {
			d.finished = true
			return nil
		}
		if err := d.blockHeader(); err != nil {
			return err
		}
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR data cut short", ErrCorrupt)
	}
	slot, err := d.ld.decode(&d.bits)
	if err != nil {
		return err
	}
	switch {
	case slot < 256:
		d.put(byte(slot))
		return nil
	case slot >= 262:
		length := d.slotLength(uint32(slot) - 262)
		dist, err := d.distance()
		if err != nil {
			return err
		}
		switch {
		case dist > 0x40000:
			length += 3
		case dist > 0x2000:
			length += 2
		case dist > 0x100:
			length++
		}
		d.oldDist = [4]uint64{dist, d.oldDist[0], d.oldDist[1], d.oldDist[2]}
		d.lastLen = length
		return d.copy(length, dist)
	case slot == 256:
		return d.readFilter()
	case slot == 257:
		if d.lastLen == 0 {
			return nil
		}
		return d.copy(d.lastLen, d.oldDist[0])
	}
	n := int(slot - 258)
	dist := d.oldDist[n]
	copy(d.oldDist[1:n+1], d.oldDist[:n])
	d.oldDist[0] = dist
	ls, err := d.rd.decode(&d.bits)
	if err != nil {
		return err
	}
	d.lastLen = d.slotLength(uint32(ls))
	return d.copy(d.lastLen, dist)
}

// slotLength is the length a length slot and the bits after it give.
func (d *rar5Decoder) slotLength(slot uint32) uint32 {
	if slot < 8 {
		return 2 + slot
	}
	bits := slot/4 - 1
	return 2 + (4|slot&3)<<bits + d.bits.take(uint(bits))
}

// distance reads a distance: its slot, and the bits after it, the low
// four of long ones coded apart.
func (d *rar5Decoder) distance() (uint64, error) {
	slot, err := d.dd.decode(&d.bits)
	if err != nil {
		return 0, err
	}
	if slot < 4 {
		return 1 + uint64(slot), nil
	}
	bits := uint(slot/2 - 1)
	dist := 1 + uint64(2|slot&1)<<bits
	if bits < 4 {
		return dist + uint64(d.bits.take(bits)), nil
	}
	if bits > 4 {
		hi := bits - 4
		if hi > 32 {
			dist += uint64(d.bits.take(hi-32)) << 36
			hi = 32
		}
		dist += uint64(d.bits.take(hi)) << 4
	}
	low, err := d.ldd.decode(&d.bits)
	if err != nil {
		return 0, err
	}
	return dist + uint64(low), nil
}

// copy repeats length bytes from dist back.
func (d *rar5Decoder) copy(length uint32, dist uint64) error {
	if dist > d.pos || dist > d.dict || dist == 0 {
		return fmt.Errorf("%w: a RAR match %d back after %d bytes", ErrCorrupt, dist, d.pos)
	}
	w := uint64(len(d.win))
	for range length {
		d.win[d.pos%w] = d.win[(d.pos-dist)%w]
		d.pos++
	}
	return nil
}

// blockHeader reads a block's header, and its tables when it has them.
func (d *rar5Decoder) blockHeader() error {
	d.bits.skip(uint((8 - d.bits.pos%8) % 8))
	flags := d.bits.take(8)
	sum := d.bits.take(8)
	n := (flags>>3)&3 + 1
	if n == 4 {
		return fmt.Errorf("%w: a RAR block header", ErrCorrupt)
	}
	var size uint32
	for i := range n {
		size |= d.bits.take(8) << (8 * i)
	}
	if byte(0x5a^flags^size^size>>8^size>>16) != byte(sum) { //nolint:gosec // the checksum is the low byte
		return fmt.Errorf("%w: a RAR block header's checksum does not match", ErrCorrupt)
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR data cut short", ErrCorrupt)
	}
	start := d.bits.pos
	d.blockEnd = start + uint64(size)*8
	if size > 0 {
		d.blockEnd -= 8 - uint64(flags&7+1)
	}
	d.lastBlock, d.inBlock = flags&0x40 != 0, true
	if flags&0x80 != 0 {
		if err := d.readTables(); err != nil {
			return err
		}
	}
	if !d.tables {
		return fmt.Errorf("%w: a RAR block without its tables", ErrCorrupt)
	}
	return nil
}

// readTables reads the code lengths of the four tables, themselves
// coded with a table of twenty.
func (d *rar5Decoder) readTables() error {
	var bl [rar5BC]byte
	for i := 0; i < rar5BC; i++ {
		l := byte(d.bits.take(4)) //nolint:gosec // four bits
		if l != 15 {
			bl[i] = l
			continue
		}
		zeros := d.bits.take(4)
		if zeros == 0 {
			bl[i] = 15
			continue
		}
		for range zeros + 2 {
			if i >= rar5BC {
				break
			}
			bl[i] = 0
			i++
		}
		i--
	}
	var bd rar5Huff
	if err := bd.build(bl[:]); err != nil {
		return err
	}
	dc := rar5DC
	if d.version == 1 {
		dc = rar5DCX
	}
	size := rar5NC + dc + rar5LDC + rar5RC
	table := make([]byte, size)
	for i := 0; i < size; {
		n, err := bd.decode(&d.bits)
		if err != nil {
			return err
		}
		switch {
		case n < 16:
			table[i] = byte(n)
			i++
		case n < 18:
			count := d.repeat(n == 17)
			if i == 0 {
				return fmt.Errorf("%w: a RAR table repeating nothing", ErrCorrupt)
			}
			for ; count > 0 && i < size; count-- {
				table[i] = table[i-1]
				i++
			}
		default:
			count := d.repeat(n == 19)
			for ; count > 0 && i < size; count-- {
				table[i] = 0
				i++
			}
		}
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR tables cut short", ErrCorrupt)
	}
	for _, t := range []struct {
		h      *rar5Huff
		lo, hi int
	}{{&d.ld, 0, rar5NC}, {&d.dd, rar5NC, rar5NC + dc}, {&d.ldd, rar5NC + dc, rar5NC + dc + rar5LDC}, {&d.rd, rar5NC + dc + rar5LDC, size}} {
		if err := t.h.build(table[t.lo:t.hi]); err != nil {
			return err
		}
	}
	d.tables = true
	return nil
}

// repeat reads how many times a table's length code repeats: three
// bits and three, or, long, seven and eleven.
func (d *rar5Decoder) repeat(long bool) uint32 {
	if long {
		return d.bits.take(7) + 11
	}
	return d.bits.take(3) + 3
}

// readFilter reads a filter and keeps it for its range.
func (d *rar5Decoder) readFilter() error {
	start := d.filterNumber()
	length := d.filterNumber()
	typ := byte(d.bits.take(3)) //nolint:gosec // three bits
	f := rar5Filter{start: d.pos + uint64(start), length: length, typ: typ}
	if typ == rar5FilterDelta {
		f.channels = int(d.bits.take(5)) + 1
	}
	switch {
	case typ > rar5FilterARM:
		return fmt.Errorf("%w: RAR filter type %d", ErrCorrupt, typ)
	case length > rar5MaxFilter || length == 0:
		return nil
	case len(d.filters) >= rar5MaxFilters:
		return fmt.Errorf("%w: more than %d RAR filters waiting", ErrCorrupt, rar5MaxFilters)
	case len(d.filters) > 0 && f.start < d.filters[len(d.filters)-1].start+uint64(d.filters[len(d.filters)-1].length):
		return fmt.Errorf("%w: RAR filters overlapping", ErrCorrupt)
	}
	d.filters = append(d.filters, f)
	return nil
}

// filterNumber reads a filter's start or length: two bits counting
// the bytes after them, low first.
func (d *rar5Decoder) filterNumber() uint32 {
	n := d.bits.take(2) + 1
	var v uint32
	for i := range n {
		v |= d.bits.take(8) << (8 * i)
	}
	return v
}

// apply filters data, the range of f, and returns the result.
func (d *rar5Decoder) apply(f rar5Filter, data []byte) []byte {
	offset := uint32(f.start - d.fileFrom) //nolint:gosec // positions wrap at 32 bits as the filters' do
	switch f.typ {
	case rar5FilterE8, rar5FilterE8E9:
		const fileSize = 0x1000000
		cmp := byte(0xe8)
		if f.typ == rar5FilterE8E9 {
			cmp = 0xe9
		}
		for i := 0; i+4 < len(data); {
			c := data[i]
			i++
			if c != 0xe8 && c != cmp {
				continue
			}
			off := (uint32(i) + offset) % fileSize
			addr := binary.LittleEndian.Uint32(data[i:])
			switch {
			case addr&0x80000000 != 0:
				if (addr+off)&0x80000000 == 0 {
					binary.LittleEndian.PutUint32(data[i:], addr+fileSize)
				}
			case (addr-fileSize)&0x80000000 != 0:
				binary.LittleEndian.PutUint32(data[i:], addr-off)
			}
			i += 4
		}
		return data
	case rar5FilterARM:
		for i := 0; i+3 < len(data); i += 4 {
			if data[i+3] != 0xeb {
				continue
			}
			v := uint32(data[i]) | uint32(data[i+1])<<8 | uint32(data[i+2])<<16
			v -= (offset + uint32(i)) / 4
			data[i], data[i+1], data[i+2] = byte(v), byte(v>>8), byte(v>>16) //nolint:gosec // the low three bytes
		}
		return data
	}
	out := make([]byte, len(data))
	src := 0
	for ch := range f.channels {
		var prev byte
		for i := ch; i < len(data); i += f.channels {
			prev -= data[src]
			out[i] = prev
			src++
		}
	}
	return out
}
