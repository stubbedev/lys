package archive

import (
	"fmt"
	"io"
)

// RAR 1.5's and RAR 2.0's compression, which RAR 1.5 and 2.x write:
// LZ77 matches over a window of at most 64 KiB, RAR 1.5 coding lengths,
// distances, literals and flag bytes with the tables of its own coder
// and the character sets it keeps in order, RAR 2.0 coding them with
// Huffman tables read at the start of a block and storing audio as the
// difference from a prediction. A solid stream runs from one file to
// the next, and from one of the two coders to the other, so one decoder
// keeps the window and the matches both remember.
type rarOldDecoder struct {
	win     []byte
	mask    uint64
	pos     uint64
	written uint64
	fileEnd uint64
	out     []byte
	err     error
	last    bool
	version int
	bits    rarBits

	oldDist    [4]uint64
	oldDistPtr int
	lastLen    uint32
	lastDist   uint64

	chSet, chSetA, chSetB, chSetC [256]uint16
	ntoPl, ntoPlB, ntoPlC         [256]byte
	avrPlc, avrPlcB               uint32
	avrLn1, avrLn2, avrLn3        uint32
	numHuf, buf60                 uint32
	maxDist3, nlzb, nhfb          uint32
	flagBuf                       uint32
	flagsCnt                      int
	stMode                        bool
	lCount                        int

	ld, dd, rd rarHuff
	md         [rar20MaxChannels]rarHuff
	old20      [rar20MC * 4]byte
	audio      bool
	channels   int
	channel    int
	aud        [rar20MaxChannels]rar20Audio
	delta      int
	tablesRead bool
}

// newRarOldDecoder decodes the file of size bytes packed holds, the
// first of its stream.
func newRarOldDecoder(packed io.Reader, dict, size uint64, version int) *rarOldDecoder {
	d := &rarOldDecoder{win: make([]byte, dict), mask: dict - 1}
	d.start(false, packed, size, version)
	return d
}

// next starts the file of size bytes packed holds, going on from the
// file before it.
func (d *rarOldDecoder) next(packed io.Reader, size uint64, version int) {
	d.start(true, packed, size, version)
}

// start starts the file of size bytes packed holds, going on from the
// file before it when solid.
func (d *rarOldDecoder) start(solid bool, packed io.Reader, size uint64, version int) {
	d.version = rarOldVersion(version)
	d.bits = newRarBits(packed)
	d.fileEnd = d.pos + size
	d.written = d.pos
	d.out = d.out[:0]
	d.err, d.last = nil, false
	if !solid {
		d.oldDist = [4]uint64{^uint64(0), ^uint64(0), ^uint64(0), ^uint64(0)}
		d.oldDistPtr, d.lastDist, d.lastLen = 0, ^uint64(0), 0
	}
	if d.version == rar4Version20 {
		d.start20(solid)
		return
	}
	d.start15(solid, size)
}

// rarOldVersion is the coder a file of version decodes with: version
// 26 is RAR 2.0's, the last of that coder, which codes it as 20 does.
func rarOldVersion(version int) int {
	if version == rar4Version26 {
		return rar4Version20
	}
	return version
}

func (d *rarOldDecoder) Read(p []byte) (int, error) {
	for len(d.out) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		d.err = d.step()
	}
	n := copy(p, d.out)
	d.out = d.out[n:]
	return n, nil
}

// step decodes a symbol, and takes what the window gained into out.
func (d *rarOldDecoder) step() error {
	for len(d.out) == 0 {
		if d.pos >= d.fileEnd {
			if d.last {
				return io.EOF
			}
			d.last = true
			if err := d.lastTables(); err != nil {
				return err
			}
			continue
		}
		if d.bits.overrun() {
			return fmt.Errorf("%w: RAR data cut short", ErrCorrupt)
		}
		var err error
		if d.version == rar4Version20 {
			err = d.symbol20()
		} else {
			err = d.symbol15()
		}
		if err != nil {
			return err
		}
		d.flush()
		if d.pos >= d.fileEnd && !d.last {
			d.last = true
			return d.lastTables()
		}
	}
	return nil
}

// flush takes what the window holds since the last flush into out, up
// to the file's end.
func (d *rarOldDecoder) flush() {
	to := min(d.pos, d.fileEnd)
	for d.written < to {
		i := d.written & d.mask
		n := min(to-d.written, uint64(len(d.win))-i)
		d.out = append(d.out, d.win[i:i+n]...)
		d.written += n
	}
}

// put writes c to the window.
func (d *rarOldDecoder) put(c byte) {
	d.win[d.pos&d.mask] = c
	d.pos++
}

// copy writes length bytes from dist back: a match of no distance, or
// one reaching before what the window holds, is ErrCorrupt.
func (d *rarOldDecoder) copy(length uint32, dist uint64) error {
	switch {
	case dist == 0:
		return fmt.Errorf("%w: a RAR match of no distance", ErrCorrupt)
	case dist > d.pos:
		return fmt.Errorf("%w: a RAR match %d back after %d bytes", ErrCorrupt, dist, d.pos)
	case dist > d.mask+1:
		return fmt.Errorf("%w: a RAR match %d back of its %d byte window", ErrCorrupt, dist, len(d.win))
	}
	for range length {
		d.win[d.pos&d.mask] = d.win[(d.pos-dist)&d.mask]
		d.pos++
	}
	return nil
}

// remember keeps dist and length as the match the codes after repeat,
// and among the last four distances.
func (d *rarOldDecoder) remember(dist uint64, length uint32) {
	d.lastDist, d.lastLen = dist, length
	d.oldDist[d.oldDistPtr] = dist
	d.oldDistPtr = (d.oldDistPtr + 1) & 3
}

// corrHuff puts a set of RAR 1.5's characters back in order: eight
// groups of 32, the first the highest, each with the place its first
// character is at.
func corrHuff(set *[256]uint16, ntoPl *[256]byte) {
	for i := range 8 {
		for j := range 32 {
			k := i*32 + j
			set[k] = set[k]&0xff00 | uint16(7-i) //nolint:gosec // a group of eight
		}
	}
	*ntoPl = [256]byte{}
	for i := range 7 {
		ntoPl[i] = byte((7 - i) * 32)
	}
}
