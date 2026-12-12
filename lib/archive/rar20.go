package archive

import "fmt"

// RAR 2.0's coder: a block starts with a bit saying whether it holds
// audio, the four bits of channels it holds when it does, and a Huffman
// table of lengths read against the last one, then literals, matches
// and matches repeating a distance of the last four, at lengths and
// distances of their own sets of slots. Audio is the differences from
// what each channel's own prediction and the differences before make of
// it, with the weights of every channel's more than one of them
// correcting every 32 samples.
const (
	rar20NC          = 298
	rar20DC          = 48
	rar20RC          = 28
	rar20BC          = 19
	rar20MC          = 257
	rar20MaxChannels = 4
)

var (
	rar20LDecode  = [28]uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 12, 14, 16, 20, 24, 28, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224}
	rar20LBits    = [28]uint{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5}
	rar20DDecode  = [48]uint32{0, 1, 2, 3, 4, 6, 8, 12, 16, 24, 32, 48, 64, 96, 128, 192, 256, 384, 512, 768, 1024, 1536, 2048, 3072, 4096, 6144, 8192, 12288, 16384, 24576, 32768, 49152, 65536, 98304, 131072, 196608, 262144, 327680, 393216, 458752, 524288, 589824, 655360, 720896, 786432, 851968, 917504, 983040}
	rar20DBits    = [48]uint{0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8, 8, 9, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16, 16}
	rar20SDDecode = [8]uint32{0, 4, 8, 16, 32, 64, 128, 192}
	rar20SDBits   = [8]uint{2, 2, 3, 4, 5, 6, 6, 6}
)

// rar20Audio is what one channel of RAR 2.0's audio keeps between
// samples: the weights of the differences before, those differences,
// the last one, and the prediction's error of every way of predicting
// the sample.
type rar20Audio struct {
	k         [5]int
	d         [4]int
	lastDelta int
	dif       [11]uint32
	count     uint32
	last      int
}

// start20 starts a RAR 2.0 file, its tables and audio reset when it
// opens the stream.
func (d *rarOldDecoder) start20(solid bool) {
	if solid {
		return
	}
	d.tablesRead, d.audio = false, false
	d.channels, d.channel, d.delta = 1, 0, 0
	d.aud = [rar20MaxChannels]rar20Audio{}
	d.old20 = [rar20MC * 4]byte{}
	d.md = [rar20MaxChannels]rarHuff{}
}

// symbol20 decodes one symbol of the stream, of the tables its block
// starts with or, when it holds audio, of its channels'.
func (d *rarOldDecoder) symbol20() error {
	if !d.tablesRead {
		if err := d.readTables20(); err != nil {
			return err
		}
	}
	if d.audio {
		n, err := d.md[d.channel].decode(&d.bits)
		if err != nil {
			return err
		}
		if n == 256 {
			return d.readTables20()
		}
		d.put(d.decodeAudio(int(n)))
		if d.channel++; d.channel == d.channels {
			d.channel = 0
		}
		return nil
	}
	n, err := d.ld.decode(&d.bits)
	if err != nil {
		return err
	}
	switch {
	case n < 256:
		d.put(byte(n))
		return nil
	case n > 269:
		i := int(n) - 270
		length := rar20LDecode[i] + 3 + d.bits.take(rar20LBits[i])
		slot, err := d.dd.decode(&d.bits)
		if err != nil {
			return err
		}
		if int(slot) >= rar20DC {
			return fmt.Errorf("%w: RAR distance slot %d", ErrCorrupt, slot)
		}
		dist := rar20DDecode[slot] + 1 + d.bits.take(rar20DBits[slot])
		if dist >= 0x2000 {
			length++
			if dist >= 0x40000 {
				length++
			}
		}
		d.remember(uint64(dist), length)
		return d.copy(length, uint64(dist))
	case n == 269:
		return d.readTables20()
	case n == 256:
		d.remember(d.lastDist, d.lastLen)
		return d.copy(d.lastLen, d.lastDist)
	case n < 261:
		dist := d.oldDist[(d.oldDistPtr-(int(n)-256))&3]
		slot, err := d.rd.decode(&d.bits)
		if err != nil {
			return err
		}
		if int(slot) >= len(rar20LDecode) {
			return fmt.Errorf("%w: RAR length slot %d", ErrCorrupt, slot)
		}
		length := rar20LDecode[slot] + 2 + d.bits.take(rar20LBits[slot])
		if dist >= 0x101 {
			length++
			if dist >= 0x2000 {
				length++
				if dist >= 0x40000 {
					length++
				}
			}
		}
		d.remember(dist, length)
		return d.copy(length, dist)
	}
	i := int(n) - 261
	dist := rar20SDDecode[i] + 1 + d.bits.take(rar20SDBits[i])
	d.remember(uint64(dist), 2)
	return d.copy(2, uint64(dist))
}

// lastTables reads what a file's data may end with: the symbol that
// opens the tables the file after it codes with, which the file itself
// has no room for. What it reads is no part of this file, so a symbol
// the tables do not hold, or none at all, is no failure of it.
func (d *rarOldDecoder) lastTables() error {
	if d.version != rar4Version20 || d.bits.remaining() < 5 {
		return nil
	}
	var n uint16
	var err error
	if d.audio {
		n, err = d.md[d.channel].decode(&d.bits)
	} else {
		n, err = d.ld.decode(&d.bits)
	}
	if err != nil || d.audio && n != 256 || !d.audio && n != 269 {
		return nil
	}
	if err := d.readTables20(); err != nil {
		return nil
	}
	return nil
}

// readTables20 reads the lengths of the symbols a block codes, added to
// the last block's, and builds the tables of the channels an audio
// block holds or of the lengths, distances and distances repeated it
// codes.
func (d *rarOldDecoder) readTables20() error {
	field := d.bits.peek(16)
	d.audio = field&0x8000 != 0
	if field&0x4000 == 0 {
		d.old20 = [rar20MC * 4]byte{}
	}
	d.bits.skip(2)
	size := rar20NC + rar20DC + rar20RC
	if d.audio {
		d.channels = int(field>>12&3) + 1
		if d.channel >= d.channels {
			d.channel = 0
		}
		d.bits.skip(2)
		size = rar20MC * d.channels
	}
	var bl [rar20BC]byte
	for i := range bl {
		bl[i] = byte(d.bits.take(4)) //nolint:gosec // four bits
	}
	var bd rarHuff
	if err := bd.build(bl[:]); err != nil {
		return err
	}
	var table [rar20MC * 4]byte
	for i := 0; i < size; {
		n, err := bd.decode(&d.bits)
		if err != nil {
			return err
		}
		switch {
		case n < 16:
			table[i] = (byte(n) + d.old20[i]) & 0xf
			i++
		case n == 16:
			count := int(d.bits.take(2)) + 3
			if i == 0 {
				return fmt.Errorf("%w: a RAR table repeating nothing", ErrCorrupt)
			}
			for ; count > 0 && i < size; count-- {
				table[i] = table[i-1]
				i++
			}
		case n == 17:
			count := int(d.bits.take(3)) + 3
			for ; count > 0 && i < size; count-- {
				table[i] = 0
				i++
			}
		default:
			count := int(d.bits.take(7)) + 11
			for ; count > 0 && i < size; count-- {
				table[i] = 0
				i++
			}
		}
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR tables cut short", ErrCorrupt)
	}
	if d.audio {
		for i := range d.channels {
			if err := d.md[i].build(table[i*rar20MC : (i+1)*rar20MC]); err != nil {
				return err
			}
		}
	} else {
		for _, t := range []struct {
			h      *rarHuff
			lo, hi int
		}{{&d.ld, 0, rar20NC}, {&d.dd, rar20NC, rar20NC + rar20DC}, {&d.rd, rar20NC + rar20DC, size}} {
			if err := t.h.build(table[t.lo:t.hi]); err != nil {
				return err
			}
		}
	}
	copy(d.old20[:], table[:size])
	d.tablesRead = true
	return nil
}

// decodeAudio is the sample of the channel the difference delta makes:
// what its weights predict, less the difference, with the weights of
// whichever way of predicting it erred least every 32 samples
// correcting.
func (d *rarOldDecoder) decodeAudio(delta int) byte {
	v := &d.aud[d.channel]
	v.count++
	v.d[3], v.d[2], v.d[1] = v.d[2], v.d[1], v.lastDelta-v.d[0]
	v.d[0] = v.lastDelta
	predicted := (8*v.last + v.k[0]*v.d[0] + v.k[1]*v.d[1] + v.k[2]*v.d[2] + v.k[3]*v.d[3] + v.k[4]*d.delta) >> 3 & 0xff
	ch := predicted - delta
	diff := int(int8(byte(delta))) << 3 //nolint:gosec // the sample is signed
	diffs := [11]int{diff, diff - v.d[0], diff + v.d[0], diff - v.d[1], diff + v.d[1], diff - v.d[2], diff + v.d[2], diff - v.d[3], diff + v.d[3], diff - d.delta, diff + d.delta}
	for i, x := range diffs {
		v.dif[i] += uint32(abs(x)) //nolint:gosec // non-negative
	}
	d.delta = int(int8(byte(ch - v.last))) //nolint:gosec // the sample's byte
	v.lastDelta, v.last = d.delta, ch
	if v.count&0x1f != 0 {
		return byte(ch) //nolint:gosec // the byte the sample keeps
	}
	best, bestAt := v.dif[0], 0
	v.dif[0] = 0
	for i := 1; i < len(v.dif); i++ {
		if v.dif[i] < best {
			best, bestAt = v.dif[i], i
		}
		v.dif[i] = 0
	}
	if bestAt == 0 {
		return byte(ch) //nolint:gosec // the byte the sample keeps
	}
	which, up := (bestAt-1)/2, bestAt%2 == 0
	k := &v.k[which]
	switch {
	case up && *k < 16:
		*k++
	case !up && *k >= -16:
		*k--
	}
	return byte(ch) //nolint:gosec // the byte the sample keeps
}
