package archive

import "fmt"

// RAR 1.5's coder: a flag byte read eight symbols at a time says which
// of the three follows, a match of a distance the last four hold, a
// match whose length and distance slots it codes at lengths the average
// of the last decides, or a literal whose place among the characters
// the coder keeps in order it codes the same way.
const (
	rar15StartL1  = 2
	rar15StartL2  = 3
	rar15StartHF0 = 4
	rar15StartHF1 = 5
	rar15StartHF2 = 5
	rar15StartHF3 = 6
	rar15StartHF4 = 8
)

var (
	rar15DecL1  = []uint32{0x8000, 0xa000, 0xc000, 0xd000, 0xe000, 0xea00, 0xee00, 0xf000, 0xf200, 0xf200, 0xffff}
	rar15PosL1  = []uint32{0, 0, 0, 2, 3, 5, 7, 11, 16, 20, 24, 32, 32}
	rar15DecL2  = []uint32{0xa000, 0xc000, 0xd000, 0xe000, 0xea00, 0xee00, 0xf000, 0xf200, 0xf240, 0xffff}
	rar15PosL2  = []uint32{0, 0, 0, 0, 5, 7, 9, 13, 18, 22, 26, 34, 36}
	rar15DecHF0 = []uint32{0x8000, 0xc000, 0xe000, 0xf200, 0xf200, 0xf200, 0xf200, 0xf200, 0xffff}
	rar15PosHF0 = []uint32{0, 0, 0, 0, 0, 8, 16, 24, 33, 33, 33, 33, 33}
	rar15DecHF1 = []uint32{0x2000, 0xc000, 0xe000, 0xf000, 0xf200, 0xf200, 0xf7e0, 0xffff}
	rar15PosHF1 = []uint32{0, 0, 0, 0, 0, 0, 4, 44, 60, 76, 80, 80, 127}
	rar15DecHF2 = []uint32{0x1000, 0x2400, 0x8000, 0xc000, 0xfa00, 0xffff, 0xffff, 0xffff}
	rar15PosHF2 = []uint32{0, 0, 0, 0, 0, 0, 2, 7, 53, 117, 233, 0, 0}
	rar15DecHF3 = []uint32{0x800, 0x2400, 0xee00, 0xfe80, 0xffff, 0xffff, 0xffff}
	rar15PosHF3 = []uint32{0, 0, 0, 0, 0, 0, 0, 2, 16, 218, 251, 0, 0}
	rar15DecHF4 = []uint32{0xff00, 0xffff, 0xffff, 0xffff, 0xffff, 0xffff}
	rar15PosHF4 = []uint32{0, 0, 0, 0, 0, 0, 0, 0, 0, 255, 0, 0, 0}

	rar15ShortLen1 = [16]uint32{1, 3, 4, 4, 5, 6, 7, 8, 8, 4, 4, 5, 6, 6, 4, 0}
	rar15ShortXor1 = [16]uint32{0, 0xa0, 0xd0, 0xe0, 0xf0, 0xf8, 0xfc, 0xfe, 0xff, 0xc0, 0x80, 0x90, 0x98, 0x9c, 0xb0, 0}
	rar15ShortLen2 = [16]uint32{2, 3, 3, 3, 4, 4, 5, 6, 6, 4, 4, 5, 6, 6, 4, 0}
	rar15ShortXor2 = [16]uint32{0, 0x40, 0x60, 0xa0, 0xd0, 0xe0, 0xf0, 0xf8, 0xfc, 0xc0, 0x80, 0x90, 0x98, 0x9c, 0xb0, 0}
)

// start15 starts a RAR 1.5 file, the characters and averages reset when
// it opens the stream.
func (d *rarOldDecoder) start15(solid bool, size uint64) {
	d.flagsCnt, d.flagBuf, d.stMode, d.lCount = 0, 0, false, 0
	if !solid {
		d.avrPlcB, d.avrLn1, d.avrLn2, d.avrLn3, d.numHuf, d.buf60 = 0, 0, 0, 0, 0, 0
		d.avrPlc, d.maxDist3 = 0x3500, 0x2001
		d.nlzb, d.nhfb = 0x80, 0x80
		d.initHuff()
	}
	if size > 0 {
		d.err = d.getFlagsBuf()
		d.flagsCnt = 8
	}
}

// initHuff puts the characters of RAR 1.5's four sets in the order a
// new stream starts with.
func (d *rarOldDecoder) initHuff() {
	for i := range 256 {
		d.chSet[i], d.chSetB[i] = uint16(i)<<8, uint16(i)<<8
		d.chSetA[i] = uint16(i)
		d.chSetC[i] = uint16(byte(-i)) << 8 //nolint:gosec // the character the set wraps to
	}
	d.ntoPl, d.ntoPlB, d.ntoPlC = [256]byte{}, [256]byte{}, [256]byte{}
	corrHuff(&d.chSetB, &d.ntoPlB)
}

// symbol15 decodes one symbol of the stream, a symbol the flags and the
// averages of the symbols before choose the code of.
func (d *rarOldDecoder) symbol15() error {
	if d.stMode {
		return d.huffDecode()
	}
	if d.flagsCnt--; d.flagsCnt < 0 {
		if err := d.getFlagsBuf(); err != nil {
			return err
		}
		d.flagsCnt = 7
	}
	if d.flagBuf&0x80 != 0 {
		d.flagBuf <<= 1
		if d.nlzb > d.nhfb {
			return d.longLZ()
		}
		return d.huffDecode()
	}
	d.flagBuf <<= 1
	if d.flagsCnt--; d.flagsCnt < 0 {
		if err := d.getFlagsBuf(); err != nil {
			return err
		}
		d.flagsCnt = 7
	}
	if d.flagBuf&0x80 != 0 {
		d.flagBuf <<= 1
		if d.nlzb > d.nhfb {
			return d.huffDecode()
		}
		return d.longLZ()
	}
	d.flagBuf <<= 1
	return d.shortLZ()
}

// getFlagsBuf reads the byte of flags the next symbols are chosen by.
func (d *rarOldDecoder) getFlagsBuf() error {
	place := rar15Num(&d.bits, rar15StartHF2, rar15DecHF2, rar15PosHF2)
	if place >= uint32(len(d.chSetC)) {
		return fmt.Errorf("%w: a RAR flag place of %d", ErrCorrupt, place)
	}
	for {
		flags := d.chSetC[place]
		d.flagBuf = uint32(flags >> 8)
		next := d.ntoPlC[byte(flags)] //nolint:gosec // the place is the byte")
		d.ntoPlC[byte(flags)]++       //nolint:gosec // the place is the byte
		flags++
		if flags&0xff == 0 {
			corrHuff(&d.chSetC, &d.ntoPlC)
			continue
		}
		d.chSetC[place], d.chSetC[next] = d.chSetC[next], flags
		return nil
	}
}

// shortLZ decodes a match of one of the last four distances, or of one
// of the first 255, whose length a slot of its own codes, or the length
// the symbol before coded, or a match 32 KiB or more back, which the
// last four distances do not take in.
func (d *rarOldDecoder) shortLZ() error {
	d.numHuf = 0
	field := d.bits.peek(16)
	if d.lCount == 2 {
		d.bits.skip(1)
		if field >= 0x8000 {
			return d.copy(d.lastLen, d.lastDist)
		}
		d.lCount = 0
		field = d.bits.peek(16)
	}
	field >>= 8
	length := uint32(0)
	for {
		var xor, bits uint32
		if d.avrLn1 < 37 {
			xor, bits = rar15ShortXor1[length], d.shortLen1(length)
		} else {
			xor, bits = rar15ShortXor2[length], d.shortLen2(length)
		}
		if (field^xor)&^(0xff>>bits) == 0 {
			d.bits.skip(uint(bits))
			break
		}
		length++
	}
	if length >= 9 {
		switch length {
		case 9:
			d.lCount++
			return d.copy(d.lastLen, d.lastDist)
		case 14:
			d.lCount = 0
			length = rar15Num(&d.bits, rar15StartL2, rar15DecL2, rar15PosL2) + 5
			dist := uint64(d.bits.peek(16)>>1) | 0x8000
			d.bits.skip(15)
			d.lastDist, d.lastLen = dist, length
			return d.copy(length, dist)
		}
		d.lCount = 0
		saved := length
		dist := d.oldDist[(d.oldDistPtr-(int(length)-9))&3]
		length = rar15Num(&d.bits, rar15StartL1, rar15DecL1, rar15PosL1) + 2
		if length == 0x101 && saved == 10 {
			d.buf60 ^= 1
			return nil
		}
		if dist > 256 {
			length++
		}
		if dist >= uint64(d.maxDist3) {
			length++
		}
		d.remember(dist, length)
		return d.copy(length, dist)
	}
	d.lCount = 0
	d.avrLn1 += length
	d.avrLn1 -= d.avrLn1 >> 4
	place := int(rar15Num(&d.bits, rar15StartHF2, rar15DecHF2, rar15PosHF2)) & 0xff
	dist := uint64(d.chSetA[place])
	if place--; place != -1 {
		d.chSetA[place+1], d.chSetA[place] = d.chSetA[place], uint16(dist) //nolint:gosec // a character is a byte
	}
	d.remember(dist+1, length+2)
	return d.copy(length+2, dist+1)
}

// shortLen1 and shortLen2 are how many bits the length the position
// stands for takes, one of them a byte the stream turned around.
func (d *rarOldDecoder) shortLen1(pos uint32) uint32 {
	if pos == 1 {
		return d.buf60 + 3
	}
	return rar15ShortLen1[pos]
}

func (d *rarOldDecoder) shortLen2(pos uint32) uint32 {
	if pos == 3 {
		return d.buf60 + 3
	}
	return rar15ShortLen2[pos]
}

// longLZ decodes a match whose length and distance slots the averages
// of the last decide, over one of the last four distances.
func (d *rarOldDecoder) longLZ() error {
	d.numHuf = 0
	d.nlzb += 16
	if d.nlzb > 0xff {
		d.nlzb, d.nhfb = 0x90, d.nhfb>>1
	}
	avr2 := d.avrLn2
	var length uint32
	switch {
	case d.avrLn2 >= 122:
		length = rar15Num(&d.bits, rar15StartL2, rar15DecL2, rar15PosL2)
	case d.avrLn2 >= 64:
		length = rar15Num(&d.bits, rar15StartL1, rar15DecL1, rar15PosL1)
	default:
		if field := d.bits.peek(16); field < 0x100 {
			length = field
			d.bits.skip(16)
		} else {
			for length = 0; (field<<length)&0x8000 == 0; length++ {
			}
			d.bits.skip(uint(length) + 1)
		}
	}
	d.avrLn2 += length
	d.avrLn2 -= d.avrLn2 >> 5
	var place uint32
	switch {
	case d.avrPlcB > 0x28ff:
		place = rar15Num(&d.bits, rar15StartHF2, rar15DecHF2, rar15PosHF2)
	case d.avrPlcB > 0x6ff:
		place = rar15Num(&d.bits, rar15StartHF1, rar15DecHF1, rar15PosHF1)
	default:
		place = rar15Num(&d.bits, rar15StartHF0, rar15DecHF0, rar15PosHF0)
	}
	d.avrPlcB += place
	d.avrPlcB -= d.avrPlcB >> 8
	dist, next := uint32(0), byte(0)
	for {
		dist = uint32(d.chSetB[place&0xff])
		next = d.ntoPlB[byte(dist)] //nolint:gosec // the place is the byte
		d.ntoPlB[byte(dist)]++      //nolint:gosec // the place is the byte
		dist++
		if dist&0xff != 0 {
			break
		}
		corrHuff(&d.chSetB, &d.ntoPlB)
	}
	d.chSetB[place&0xff], d.chSetB[next] = d.chSetB[next], uint16(dist) //nolint:gosec // a distance of two bytes
	dist = (dist&0xff00 | d.bits.peek(16)>>8) >> 1
	d.bits.skip(7)
	avr3 := d.avrLn3
	if length != 1 && length != 4 {
		if length == 0 && uint64(dist) <= uint64(d.maxDist3) {
			d.avrLn3++
			d.avrLn3 -= d.avrLn3 >> 8
		} else if d.avrLn3 > 0 {
			d.avrLn3--
		}
	}
	length += 3
	if uint64(dist) >= uint64(d.maxDist3) {
		length++
	}
	if dist <= 256 {
		length += 8
	}
	if avr3 > 0xb0 || d.avrPlc >= 0x2a00 && avr2 < 0x40 {
		d.maxDist3 = 0x7f00
	} else {
		d.maxDist3 = 0x2001
	}
	d.remember(uint64(dist), length)
	return d.copy(length, uint64(dist))
}

// huffDecode decodes one literal: its place among the characters the
// coder keeps in order, by the table the average of the places before
// decides, or in stationary mode the escape that ends it or codes a
// match after it.
func (d *rarOldDecoder) huffDecode() error {
	field := d.bits.peek(16)
	var place uint32
	switch {
	case d.avrPlc > 0x75ff:
		place = rar15Num(&d.bits, rar15StartHF4, rar15DecHF4, rar15PosHF4)
	case d.avrPlc > 0x5dff:
		place = rar15Num(&d.bits, rar15StartHF3, rar15DecHF3, rar15PosHF3)
	case d.avrPlc > 0x35ff:
		place = rar15Num(&d.bits, rar15StartHF2, rar15DecHF2, rar15PosHF2)
	case d.avrPlc > 0x0dff:
		place = rar15Num(&d.bits, rar15StartHF1, rar15DecHF1, rar15PosHF1)
	default:
		place = rar15Num(&d.bits, rar15StartHF0, rar15DecHF0, rar15PosHF0)
	}
	at := int(place) & 0xff
	if d.stMode {
		if at == 0 && field > 0xfff {
			at = 0x100
		}
		if at--; at == -1 {
			field = d.bits.peek(16)
			d.bits.skip(1)
			if field&0x8000 != 0 {
				d.numHuf, d.stMode = 0, false
				return nil
			}
			length := uint32(3)
			if field&0x4000 != 0 {
				length = 4
			}
			d.bits.skip(1)
			dist := rar15Num(&d.bits, rar15StartHF2, rar15DecHF2, rar15PosHF2)
			dist = dist<<5 | d.bits.peek(16)>>11
			d.bits.skip(5)
			return d.copy(length, uint64(dist))
		}
	} else {
		n := d.numHuf
		d.numHuf++
		if n >= 16 && d.flagsCnt == 0 {
			d.stMode = true
		}
	}
	if at < 0 || at > 0xff {
		return fmt.Errorf("%w: a RAR literal place of %d", ErrCorrupt, at)
	}
	d.avrPlc += uint32(at)
	d.avrPlc -= d.avrPlc >> 8
	d.nhfb += 16
	if d.nhfb > 0xff {
		d.nlzb, d.nhfb = d.nlzb>>1, 0x90
	}
	d.put(byte(d.chSet[at] >> 8))
	for {
		cur := uint32(d.chSet[at])
		next := d.ntoPl[byte(cur)] //nolint:gosec // the place is the byte
		d.ntoPl[byte(cur)]++       //nolint:gosec // the place is the byte
		cur++
		if cur&0xff > 0xa1 {
			corrHuff(&d.chSet, &d.ntoPl)
			continue
		}
		d.chSet[at], d.chSet[next] = d.chSet[next], uint16(cur) //nolint:gosec // a character and its place
		return nil
	}
}

// rar15Num reads a number of one of RAR 1.5's tables: the length of its
// code is the slot it falls in, and its code says the number on top of
// the first that slot stands for.
func rar15Num(b *rarBits, start uint32, dec, pos []uint32) uint32 {
	v := b.peek(16) & 0xfff0
	slot := 0
	for dec[slot] <= v {
		slot++
	}
	start += uint32(slot)
	b.skip(uint(start))
	if slot == 0 {
		return v>>(16-start) + pos[start]
	}
	return (v-dec[slot-1])>>(16-start) + pos[start]
}
