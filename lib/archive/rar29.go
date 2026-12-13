package archive

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"

	"github.com/stubbedev/lys/lib/ppmd"
)

// RAR 2.9's compression, which RAR 3 and 4 write: LZ77 coded with
// Huffman tables read at the start and at each block's end, or a PPMd
// model (variant H) over the same window, and standard filters of the
// RAR virtual machine (x86 E8 and E8E9, Itanium, Delta, RGB and audio),
// recognised by the checksum of their code, over ranges of the output.
const (
	rar29NC  = 299
	rar29DC  = 60
	rar29LDC = 17
	rar29RC  = 28
	rar29BC  = 20

	rar29LowDistRepeat = 16
	rar29VMMemory      = 0x40000
	rar29Slack         = rar29VMMemory + 1<<20
	rar29MaxChannels   = 1024
)

var (
	rar29LDecode  = [28]uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 14, 16, 20, 24, 28, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224}
	rar29LBits    = [28]uint{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5}
	rar29SDDecode = [8]uint64{0, 4, 8, 16, 32, 64, 128, 192}
	rar29SDBits   = [8]uint{2, 2, 3, 4, 5, 6, 6, 6}
	// rar29DDecode and rar29DBits are each distance slot's base and extra
	// bits: slots of 0 bits 4 times, of 1 to 15 bits twice each, of 16 bits
	// 14 times and of 18 bits 12 times, each base the last plus its span.
	rar29DDecode = [rar29DC]uint64{
		0, 1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128, 192, 256, 384, 512, 768,
		1024, 1536, 2048, 3072, 4096, 6144, 8192, 12288, 16384, 24576, 32768, 49152, 65536, 98304, 131072, 196608,
		262144, 327680, 393216, 458752, 524288, 589824, 655360, 720896, 786432, 851968, 917504, 983040,
		1048576, 1310720, 1572864, 1835008, 2097152, 2359296, 2621440, 2883584, 3145728, 3407872, 3670016, 3932160,
	}
	rar29DBits = [rar29DC]uint{
		0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15,
		16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18, 18,
	}
)

// The standard filters, by the length and CRC32 of their VM code.
type rar29Filter uint8

const (
	rar29E8 rar29Filter = iota + 1
	rar29E8E9
	rar29Itanium
	rar29Delta
	rar29RGB
	rar29Audio
)

// rar29Standard are the standard filters by the length and CRC32 of
// their VM code.
var rar29Standard = [...]struct {
	size, crc uint32
	filter    rar29Filter
}{
	{53, 0xad576887, rar29E8},
	{57, 0x3cd7e57e, rar29E8E9},
	{120, 0x3769893f, rar29Itanium},
	{29, 0x0e06077d, rar29Delta},
	{149, 0x1c2c5dc8, rar29RGB},
	{216, 0xbc85e701, rar29Audio},
}

// rar29StandardFilter is the standard filter whose VM code is size bytes
// with the CRC32 crc; false for code of its own.
func rar29StandardFilter(size, crc uint32) (rar29Filter, bool) {
	for _, f := range rar29Standard {
		if f.size == size && f.crc == crc {
			return f.filter, true
		}
	}
	return 0, false
}

// rar29Program is a filter's code as last given, and the length of the
// range it last ran over.
type rar29Program struct {
	typ    rar29Filter
	length uint32
}

// rar29Decoder decodes RAR 2.9's compression for one file after
// another of a solid stream.
type rar29Decoder struct {
	lzWindow
	bits       rarBits
	ld, dd     rarHuff
	ldd, rd    rarHuff
	oldTable   [rar29NC + rar29DC + rar29LDC + rar29RC]byte
	tables     bool
	ppm        bool
	ppmd       *ppmd.Model
	rc         rarRange
	escape     byte
	oldDist    [4]uint64
	lastLen    uint32
	prevLow    uint64
	lowRepeat  int
	programs   []rar29Program
	lastFilter int
}

func newRar29Decoder(packed io.Reader, dict, size uint64) *rar29Decoder {
	d := &rar29Decoder{lzWindow: newLZWindow(dict, rar29Slack), escape: 2}
	d.next(packed, size, 0)
	return d
}

// next starts the file of size bytes packed holds, going on from the
// file before it.
func (d *rar29Decoder) next(packed io.Reader, size uint64, _ int) {
	d.bits = newRarBits(packed)
	d.startFile(size)
	d.rc.bits = &d.bits
}

func (d *rar29Decoder) Read(p []byte) (int, error) { return d.read(p, d.symbol) }

// symbol decodes one symbol of the LZ or PPMd stream, reading the
// tables first when the file starts without them.
func (d *rar29Decoder) symbol() error {
	if !d.tables {
		if err := d.readTables(); err != nil {
			return err
		}
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR data cut short", ErrCorrupt)
	}
	if d.ppm {
		return d.ppmSymbol()
	}
	n, err := d.ld.decode(&d.bits)
	if err != nil {
		return err
	}
	switch {
	case n < 256:
		d.put(byte(n))
		return nil
	case n >= 271:
		n -= 271
		length := rar29LDecode[n] + 3 + d.bits.take(rar29LBits[n])
		dist, err := d.distance()
		if err != nil {
			return err
		}
		if dist >= 0x2000 {
			length++
			if dist >= 0x40000 {
				length++
			}
		}
		d.insertDist(dist)
		d.lastLen = length
		return d.copy(length, dist)
	case n == 256:
		return d.endOfBlock()
	case n == 257:
		code, err := d.lzVMCode()
		if err != nil {
			return err
		}
		return d.addVMCode(code)
	case n == 258:
		if d.lastLen == 0 {
			return nil
		}
		return d.copy(d.lastLen, d.oldDist[0])
	case n < 263:
		i := int(n - 259)
		dist := d.oldDist[i]
		copy(d.oldDist[1:i+1], d.oldDist[:i])
		d.oldDist[0] = dist
		ls, err := d.rd.decode(&d.bits)
		if err != nil {
			return err
		}
		if int(ls) >= len(rar29LDecode) {
			return fmt.Errorf("%w: RAR length slot %d", ErrCorrupt, ls)
		}
		d.lastLen = rar29LDecode[ls] + 2 + d.bits.take(rar29LBits[ls])
		return d.copy(d.lastLen, dist)
	}
	n -= 263
	dist := rar29SDDecode[n] + 1 + uint64(d.bits.take(rar29SDBits[n]))
	d.insertDist(dist)
	d.lastLen = 2
	return d.copy(2, dist)
}

func (d *rar29Decoder) insertDist(dist uint64) {
	d.oldDist = [4]uint64{dist, d.oldDist[0], d.oldDist[1], d.oldDist[2]}
}

// distance reads a match's distance: its slot, the bits after it, and
// for far ones the low four coded apart, or repeated.
func (d *rar29Decoder) distance() (uint64, error) {
	slot, err := d.dd.decode(&d.bits)
	if err != nil {
		return 0, err
	}
	if int(slot) >= rar29DC {
		return 0, fmt.Errorf("%w: RAR distance slot %d", ErrCorrupt, slot)
	}
	dist := rar29DDecode[slot] + 1
	bits := rar29DBits[slot]
	if bits == 0 {
		return dist, nil
	}
	if slot <= 9 {
		return dist + uint64(d.bits.take(bits)), nil
	}
	if bits > 4 {
		dist += uint64(d.bits.take(bits-4)) << 4
	}
	if d.lowRepeat > 0 {
		d.lowRepeat--
		return dist + d.prevLow, nil
	}
	low, err := d.ldd.decode(&d.bits)
	if err != nil {
		return 0, err
	}
	if low == 16 {
		d.lowRepeat = rar29LowDistRepeat - 1
		return dist + d.prevLow, nil
	}
	d.prevLow = uint64(low)
	return dist + d.prevLow, nil
}

// endOfBlock reads what ends a block: new tables, or the file's end,
// after which the next file reads tables first when it says so.
func (d *rar29Decoder) endOfBlock() error {
	v := d.bits.peek(2)
	if v&2 != 0 {
		d.bits.skip(1)
		return d.readTables()
	}
	d.bits.skip(2)
	d.tables = v&1 == 0
	d.finished = true
	return nil
}

// readTables reads the code lengths of the four tables, each added to
// the last when the block says so, or starts a PPMd block.
func (d *rar29Decoder) readTables() error {
	d.bits.skip(uint((8 - d.bits.pos%8) % 8))
	v := d.bits.peek(2)
	if v&2 != 0 {
		return d.startPPM()
	}
	d.ppm, d.prevLow, d.lowRepeat = false, 0, 0
	if v&1 == 0 {
		d.oldTable = [len(d.oldTable)]byte{}
	}
	d.bits.skip(2)
	var bl [rar29BC]byte
	for i := 0; i < rar29BC; i++ {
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
			if i >= rar29BC {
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
	var table [len(d.oldTable)]byte
	for i := 0; i < len(table); {
		n, err := bd.decode(&d.bits)
		if err != nil {
			return err
		}
		switch {
		case n < 16:
			table[i] = (byte(n) + d.oldTable[i]) & 0xf
			i++
		case n < 18:
			count := d.repeat(n == 17)
			if i == 0 {
				return fmt.Errorf("%w: a RAR table repeating nothing", ErrCorrupt)
			}
			for ; count > 0 && i < len(table); count-- {
				table[i] = table[i-1]
				i++
			}
		default:
			count := d.repeat(n == 19)
			for ; count > 0 && i < len(table); count-- {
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
	}{{&d.ld, 0, rar29NC}, {&d.dd, rar29NC, rar29NC + rar29DC}, {&d.ldd, rar29NC + rar29DC, rar29NC + rar29DC + rar29LDC}, {&d.rd, rar29NC + rar29DC + rar29LDC, len(table)}} {
		if err := t.h.build(table[t.lo:t.hi]); err != nil {
			return err
		}
	}
	d.oldTable, d.tables = table, true
	return nil
}

// repeat reads how many times a table's length code repeats.
func (d *rar29Decoder) repeat(long bool) uint32 {
	if long {
		return d.bits.take(7) + 11
	}
	return d.bits.take(3) + 3
}

// lzVMCode reads a filter's code from the LZ stream: a byte of flags,
// its length, and the code.
func (d *rar29Decoder) lzVMCode() ([]byte, error) {
	first := d.bits.take(8)
	n := first&7 + 1
	switch n {
	case 7:
		n = d.bits.take(8) + 7
	case 8:
		n = d.bits.take(16)
	}
	code := make([]byte, 1+n)
	code[0] = byte(first) //nolint:gosec // eight bits
	for i := range n {
		code[1+i] = byte(d.bits.take(8)) //nolint:gosec // eight bits
	}
	if d.bits.overrun() {
		return nil, fmt.Errorf("%w: RAR filter code cut short", ErrCorrupt)
	}
	return code, nil
}

// addVMCode reads a filter from code (its flags byte, then its data)
// and keeps it for its range.
func (d *rar29Decoder) addVMCode(code []byte) error {
	first := code[0]
	in := newRarBits(bytes.NewReader(code[1:]))
	r := &in
	pos := d.lastFilter
	if first&0x80 != 0 {
		p := vmData(r)
		if p == 0 {
			d.programs, d.lastFilter = d.programs[:0], 0
			pos = 0
		} else {
			pos = int(p) - 1
		}
	}
	if pos > len(d.programs) || pos > rarMaxFilters {
		return fmt.Errorf("%w: RAR filter %d of %d", ErrCorrupt, pos, len(d.programs))
	}
	d.lastFilter = pos
	newProgram := pos == len(d.programs)
	if newProgram {
		d.programs = append(d.programs, rar29Program{})
	}
	start := uint64(vmData(r))
	if first&0x40 != 0 {
		start += 258
	}
	length := d.programs[pos].length
	if first&0x20 != 0 {
		length = vmData(r)
		d.programs[pos].length = length
	}
	var regs [7]uint32
	regs[4] = length
	if first&0x10 != 0 {
		mask := r.take(7)
		for i := range regs {
			if mask&(1<<i) != 0 {
				regs[i] = vmData(r)
			}
		}
	}
	if newProgram {
		size := vmData(r)
		if size == 0 || size >= 0x10000 || uint64(size) > uint64(len(code)) {
			return fmt.Errorf("%w: RAR filter code of %d bytes", ErrCorrupt, size)
		}
		prog := make([]byte, size)
		for i := range prog {
			prog[i] = byte(r.take(8)) //nolint:gosec // eight bits
		}
		typ, ok := rar29StandardFilter(size, crc32.ChecksumIEEE(prog))
		if !ok {
			return fmt.Errorf("%w: a RAR filter of its own code", ErrUnsupported)
		}
		d.programs[pos].typ = typ
	}
	if r.overrun() {
		return fmt.Errorf("%w: RAR filter data cut short", ErrCorrupt)
	}
	typ := d.programs[pos].typ
	if typ == 0 {
		return fmt.Errorf("%w: a RAR filter never given its code", ErrCorrupt)
	}
	if length == 0 || length > rar29VMMemory {
		return nil
	}
	return d.addFilter(lzFilter{start: d.pos + start, length: length, apply: func(data []byte, offset uint32) []byte {
		return rar29Apply(typ, regs, data, offset)
	}})
}

// vmData reads a number of the VM's: two bits saying whether it is
// four bits, eight (or a negative byte), sixteen or thirty-two.
func vmData(r *rarBits) uint32 {
	v := r.peek(16)
	switch v & 0xc000 {
	case 0:
		r.skip(6)
		return v >> 10 & 0xf
	case 0x4000:
		if v&0x3c00 == 0 {
			r.skip(14)
			return 0xffffff00 | v>>2&0xff
		}
		r.skip(10)
		return v >> 6 & 0xff
	case 0x8000:
		r.skip(2)
		return r.take(16)
	}
	r.skip(2)
	return r.take(16)<<16 | r.take(16)
}

// rar29Apply runs the standard filter typ, its registers regs, over
// data, a range at offset in its file, and returns the result.
func rar29Apply(typ rar29Filter, regs [7]uint32, data []byte, offset uint32) []byte {
	//exhaustive:enforce
	switch typ {
	case rar29E8, rar29E8E9:
		return e8(data, offset, typ == rar29E8E9)
	case rar29Itanium:
		return itanium(data, offset)
	case rar29Delta:
		return rar5Apply(rar5FilterDelta, int(min(max(regs[0], 1), rar29MaxChannels)), data, offset)
	case rar29RGB:
		return rgb(data, int(regs[0])-3, int(regs[1]))
	case rar29Audio:
		return audio(data, int(min(max(regs[0], 1), rar29MaxChannels)))
	}
	panic(fmt.Sprintf("archive: RAR 2.9 standard filter %d", typ))
}

// e8 undoes the x86 filter of RAR 2.9: the targets of CALLs, and of
// JMPs when e9, made absolute within a 16 MiB file go back to relative.
func e8(data []byte, offset uint32, e9 bool) []byte {
	const fileSize = 0x1000000
	for i := 0; i+4 < len(data); {
		c := data[i]
		i++
		if c != 0xe8 && (!e9 || c != 0xe9) {
			continue
		}
		off := uint32(i) + offset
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
}

// itanium undoes the Itanium filter: the targets of branches in each
// 16-byte bundle the template says hold them go back to relative.
func itanium(data []byte, offset uint32) []byte {
	masks := [16]byte{4, 4, 6, 6, 0, 0, 7, 7, 4, 4, 0, 0, 4, 4, 0, 0}
	block := offset >> 4
	for at := 0; at+21 < len(data); at += 16 {
		if b := int(data[at]&0x1f) - 0x10; b >= 0 {
			mask := masks[b]
			for i := range 3 {
				if mask&(1<<i) == 0 {
					continue
				}
				start := uint(i*41 + 5)
				if bitsAt(data[at:], start+37, 4) == 5 {
					off := bitsAt(data[at:], start+13, 20)
					setBitsAt(data[at:], (off-block)&0xfffff, start+13, 20)
				}
			}
		}
		block++
	}
	return data
}

func bitsAt(data []byte, pos, n uint) uint32 {
	v := binary.LittleEndian.Uint32(data[pos/8:]) >> (pos & 7)
	return v & (0xffffffff >> (32 - n))
}

func setBitsAt(data []byte, v uint32, pos, n uint) {
	at, shift := pos/8, pos&7
	keep := ^((0xffffffff >> (32 - n)) << shift)
	v <<= shift
	for i := range uint(4) {
		data[at+i] &= byte(keep >> (8 * i)) //nolint:gosec // a byte of the mask
		data[at+i] |= byte(v >> (8 * i))    //nolint:gosec // a byte of the bits
	}
}

// rgb undoes the RGB filter: three channels of a picture width bytes
// wide predicted from their neighbours, green added back to red and
// blue from posR on.
func rgb(data []byte, width, posR int) []byte {
	n := len(data)
	if n < 3 || width < 0 || width > n || posR < 0 || posR > 2 {
		return data
	}
	out := make([]byte, n)
	src := 0
	for ch := range 3 {
		var prev int
		for i := ch; i < n; i += 3 {
			predicted := prev
			if i >= width+3 {
				upper, upperLeft := int(out[i-width]), int(out[i-width-3])
				predicted = prev + upper - upperLeft
				pa, pb, pc := abs(predicted-prev), abs(predicted-upper), abs(predicted-upperLeft)
				switch {
				case pa <= pb && pa <= pc:
					predicted = prev
				case pb <= pc:
					predicted = upper
				default:
					predicted = upperLeft
				}
			}
			out[i] = byte(predicted - int(data[src])) //nolint:gosec // the byte the filter keeps
			prev = int(out[i])
			src++
		}
	}
	for i := posR; i < n-2; i += 3 {
		g := out[i+1]
		out[i] += g
		out[i+2] += g
	}
	return out
}

// audio undoes the audio filter: each channel predicted from its last
// samples with weights adapted every 32 bytes.
func audio(data []byte, channels int) []byte {
	out := make([]byte, len(data))
	src := 0
	for ch := range channels {
		var prev uint32
		var dif [7]uint32
		var prevDelta, d1, d2, d3, k1, k2, k3 int
		for i, count := ch, 0; i < len(data); i, count = i+channels, count+1 {
			d3, d2, d1 = d2, prevDelta-d1, prevDelta
			predicted := uint32(8*int(prev)+k1*d1+k2*d2+k3*d3) >> 3 & 0xff //nolint:gosec // wraps as the filter's does
			cur := uint32(data[src])
			src++
			predicted -= cur
			out[i] = byte(predicted)
			prevDelta = int(int8(predicted - prev))
			prev = predicted & 0xff
			d := int(int8(cur)) * 8 //nolint:gosec // the sample is signed
			for j, v := range [7]int{d, d - d1, d + d1, d - d2, d + d2, d - d3, d + d3} {
				dif[j] += uint32(abs(v)) //nolint:gosec // non-negative
			}
			if count&0x1f != 0 {
				continue
			}
			best, bestAt := dif[0], 0
			dif[0] = 0
			for j := 1; j < len(dif); j++ {
				if dif[j] < best {
					best, bestAt = dif[j], j
				}
				dif[j] = 0
			}
			switch bestAt {
			case 1:
				if k1 >= -16 {
					k1--
				}
			case 2:
				if k1 < 16 {
					k1++
				}
			case 3:
				if k2 >= -16 {
					k2--
				}
			case 4:
				if k2 < 16 {
					k2++
				}
			case 5:
				if k3 >= -16 {
					k3--
				}
			case 6:
				if k3 < 16 {
					k3++
				}
			}
		}
	}
	return out
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
