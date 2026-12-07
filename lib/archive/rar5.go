package archive

import (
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

	rar5MaxFilter = 0x400000
	// rar5Slack is room past the dictionary for what is decoded but
	// not yet written: a filter's range, and a chunk beyond it.
	rar5Slack = rar5MaxFilter + 1<<20

	rar5FilterDelta = 0
	rar5FilterE8    = 1
	rar5FilterE8E9  = 2
	rar5FilterARM   = 3
)

// rar5Decoder decodes RAR 5's compression for one file after another
// of a solid stream.
type rar5Decoder struct {
	lzWindow
	bits    rarBits
	version int
	oldDist [4]uint64
	lastLen uint32
	ld, dd  rarHuff
	ldd, rd rarHuff
	tables  bool
	// The block being decoded: where its data ends, in bits, and
	// whether it is the file's last.
	blockEnd  uint64
	lastBlock bool
	inBlock   bool
}

func newRar5Decoder(packed io.Reader, dict, size uint64, version int) *rar5Decoder {
	d := &rar5Decoder{lzWindow: newLZWindow(dict, rar5Slack)}
	for i := range d.oldDist {
		d.oldDist[i] = ^uint64(0)
	}
	d.next(packed, size, version)
	return d
}

// next starts the file of size bytes packed holds, going on from the
// file before it.
func (d *rar5Decoder) next(packed io.Reader, size uint64, version int) {
	d.bits = newRarBits(packed)
	d.version = version
	d.inBlock = false
	d.startFile(size)
}

func (d *rar5Decoder) Read(p []byte) (int, error) { return d.read(p, d.symbol) }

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
	var bd rarHuff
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
		h      *rarHuff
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
	channels := 0
	if typ == rar5FilterDelta {
		channels = int(d.bits.take(5)) + 1
	}
	f := lzFilter{start: d.pos + uint64(start), length: length, apply: func(data []byte, offset uint32) []byte { return rar5Apply(typ, channels, data, offset) }}
	switch {
	case typ > rar5FilterARM:
		return fmt.Errorf("%w: RAR filter type %d", ErrCorrupt, typ)
	case length > rar5MaxFilter || length == 0:
		return nil
	}
	return d.addFilter(f)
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

// rar5Apply filters data, a filter's range of the type typ at offset
// in the file, and returns the result.
func rar5Apply(typ byte, channels int, data []byte, offset uint32) []byte {
	switch typ {
	case rar5FilterE8, rar5FilterE8E9:
		const fileSize = 0x1000000
		cmp := byte(0xe8)
		if typ == rar5FilterE8E9 {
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
	for ch := range channels {
		var prev byte
		for i := ch; i < len(data); i += channels {
			prev -= data[src]
			out[i] = prev
			src++
		}
	}
	return out
}
