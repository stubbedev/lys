package archive

import (
	"fmt"

	"github.com/stubbedev/lys/lib/ppmd"
)

// RAR's range decoder is carry-less: it renormalises whenever the top
// byte of its range settles, or the range falls below ppmdBot.
const (
	ppmdTop = 1 << 24
	ppmdBot = 1 << 15
)

// ppmdRange is RAR's carry-less range decoder over the LZ stream's
// bits, read a byte at a time.
type rarRange struct {
	bits           *rarBits
	low, code, rng uint32
}

func (r *rarRange) init() {
	r.low, r.code, r.rng = 0, 0, 0xffffffff
	for range 4 {
		r.code = r.code<<8 | r.bits.take(8)
	}
}

func (r *rarRange) Threshold(total uint32) uint32 {
	r.rng /= total
	return (r.code - r.low) / r.rng
}

func (r *rarRange) Decode(start, size uint32) {
	r.low += start * r.rng
	r.rng *= size
	for {
		if r.low^(r.low+r.rng) >= ppmdTop {
			if r.rng >= ppmdBot {
				return
			}
			r.rng = -r.low & (ppmdBot - 1)
		}
		r.code = r.code<<8 | r.bits.take(8)
		r.rng <<= 8
		r.low <<= 8
	}
}

// DecodeBit decodes a binary symbol through Threshold, as RAR does.
func (r *rarRange) DecodeBit(size0, total uint32) uint32 {
	if r.Threshold(total) < size0 {
		r.Decode(0, size0)
		return 0
	}
	r.Decode(size0, total-size0)
	return 1
}

// startPPM starts a PPMd block: a byte of flags and the order, the
// heap's size in MiB and the escape symbol when they say, then the
// range coder.
func (d *rar29Decoder) startPPM() error {
	flags := byte(d.bits.take(8)) //nolint:gosec // eight bits
	reset := flags&0x20 != 0
	var mb uint32
	if reset {
		mb = d.bits.take(8)
	} else if d.ppmd == nil {
		return fmt.Errorf("%w: a PPMd block without a model", ErrCorrupt)
	}
	if flags&0x40 != 0 {
		d.escape = byte(d.bits.take(8)) //nolint:gosec // eight bits
	}
	if d.ppmd == nil {
		d.ppmd = &ppmd.Model{}
	}
	d.rc.bits = &d.bits
	d.rc.init()
	if reset {
		order := int(flags&0x1f) + 1
		if order > 16 {
			order = 16 + (order-16)*3
		}
		if order == 1 {
			return fmt.Errorf("%w: a PPMd model of order 1", ErrCorrupt)
		}
		size := (mb + 1) << 20
		if uint64(size) > Window {
			return fmt.Errorf("%w: a PPMd model of %d bytes", ErrUnsupported, size)
		}
		d.ppmd.Start(size, order)
	}
	if d.bits.overrun() {
		return fmt.Errorf("%w: RAR data cut short", ErrCorrupt)
	}
	d.ppm, d.tables = true, true
	return nil
}

// ppmChar decodes a symbol of the PPMd stream, which must decode.
func (d *rar29Decoder) ppmChar() (byte, error) {
	c := d.ppmd.DecodeSymbol(&d.rc)
	if c < 0 || d.bits.overrun() {
		return 0, fmt.Errorf("%w: RAR PPMd data", ErrCorrupt)
	}
	return byte(c), nil //nolint:gosec // a symbol, below 256
}

// ppmSymbol decodes a symbol of the PPMd stream: a byte, or after the
// escape byte a command: new tables, the file's end, a filter, a copy
// or a run.
func (d *rar29Decoder) ppmSymbol() error {
	c, err := d.ppmChar()
	if err != nil {
		return err
	}
	if c != d.escape {
		d.put(c)
		return nil
	}
	cmd, err := d.ppmChar()
	if err != nil {
		return err
	}
	switch cmd {
	case 0:
		return d.readTables()
	case 2:
		d.finished = true
		return nil
	case 3:
		code, err := d.ppmVMCode()
		if err != nil {
			return err
		}
		return d.addVMCode(code)
	case 4:
		var b [4]byte
		for i := range b {
			if b[i], err = d.ppmChar(); err != nil {
				return err
			}
		}
		dist := uint64(b[0])<<16 | uint64(b[1])<<8 | uint64(b[2])
		return d.copy(uint32(b[3])+32, dist+2)
	case 5:
		n, err := d.ppmChar()
		if err != nil {
			return err
		}
		return d.copy(uint32(n)+4, 1)
	}
	d.put(c)
	return nil
}

// ppmVMCode reads a filter's code from the PPMd stream.
func (d *rar29Decoder) ppmVMCode() ([]byte, error) {
	first, err := d.ppmChar()
	if err != nil {
		return nil, err
	}
	n := uint32(first&7) + 1
	switch n {
	case 7:
		b, err := d.ppmChar()
		if err != nil {
			return nil, err
		}
		n = uint32(b) + 7
	case 8:
		hi, err := d.ppmChar()
		if err != nil {
			return nil, err
		}
		lo, err := d.ppmChar()
		if err != nil {
			return nil, err
		}
		n = uint32(hi)<<8 | uint32(lo)
	}
	code := make([]byte, 1+n)
	code[0] = first
	for i := range n {
		if code[1+i], err = d.ppmChar(); err != nil {
			return nil, err
		}
	}
	return code, nil
}
