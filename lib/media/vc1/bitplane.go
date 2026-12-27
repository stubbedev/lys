package vc1

import "github.com/stubbedev/lys/lib/media/internal/msb"

// bitplane is one bit per macroblock of a picture, coded in its header
// (8.7), or raw, in each macroblock.
type bitplane struct {
	raw  bool
	bits []uint8
}

// planeMode is how a bitplane is coded (table 69).
type planeMode uint8

const (
	planeRaw planeMode = iota
	planeNorm2
	planeNorm6
	planeRowSkip
	planeColSkip
	planeDiff2
	planeDiff6
)

func readPlaneMode(r *msb.Reader) planeMode {
	switch r.Read(2) {
	case 2:
		return planeNorm2
	case 3:
		return planeNorm6
	case 1:
		if r.Flag() {
			return planeColSkip
		}
		return planeRowSkip
	}
	if r.Flag() {
		return planeDiff2
	}
	if r.Flag() {
		return planeDiff6
	}
	return planeRaw
}

// clear makes every bit of a w x h plane zero.
func (p *bitplane) clear(w, h int) {
	p.raw = false
	p.bits = grow(p.bits, w*h)
	clear(p.bits)
}

// at is the bit of macroblock n, read from r where the plane is raw.
func (p *bitplane) at(r *msb.Reader, n int) bool {
	if p.raw {
		return r.Flag()
	}
	return p.bits[n] != 0
}

// read decodes a plane of w x h macroblocks.
func (p *bitplane) read(r *msb.Reader, t *vlcs, w, h int) error {
	p.clear(w, h)
	invert := uint8(r.Read(1)) //nolint:gosec // 1 bit
	mode := readPlaneMode(r)
	switch mode {
	case planeRaw:
		p.raw = true
		return nil
	case planeNorm2, planeDiff2:
		p.readPairs(r, w*h)
	case planeNorm6, planeDiff6:
		if err := p.readTiles(r, t, w, h); err != nil {
			return err
		}
	case planeRowSkip:
		p.readRows(r, 0, 0, w, h)
	case planeColSkip:
		p.readColumns(r, w, w, h)
	}
	switch {
	case mode == planeDiff2 || mode == planeDiff6:
		p.undoDifference(w, h, invert)
	case invert != 0:
		for i := range p.bits {
			p.bits[i] ^= 1
		}
	}
	return nil
}

// readPairs reads n symbols jointly by twos, the first alone when n is
// odd (8.7.3.2).
func (p *bitplane) readPairs(r *msb.Reader, n int) {
	i := n & 1
	if i == 1 {
		p.bits[0] = uint8(r.Read(1)) //nolint:gosec // 1 bit
	}
	for ; i < n; i += 2 {
		if !r.Flag() {
			continue
		}
		if r.Flag() {
			p.bits[i], p.bits[i+1] = 1, 1
			continue
		}
		second := uint8(r.Read(1)) //nolint:gosec // 1 bit
		p.bits[i], p.bits[i+1] = second^1, second
	}
}

// readTiles reads symbols jointly by sixes, tiles two wide where only the
// rows divide by three and three wide elsewhere, and what they leave at
// the left and the top by columns and a row (8.7.3.4).
func (p *bitplane) readTiles(r *msb.Reader, t *vlcs, w, h int) error {
	tileW, tileH := 3, 2
	if h%3 == 0 && w%3 != 0 {
		tileW, tileH = 2, 3
	}
	left, top := w%tileW, h%tileH
	for y := top; y < h; y += tileH {
		for x := left; x < w; x += tileW {
			k, ok := t.tile6.lookup(r)
			if !ok {
				return invalid("bits that are no tile of a bitplane")
			}
			for ty := range tileH {
				row := p.bits[(y+ty)*w+x:][:tileW]
				for tx := range row {
					row[tx] = uint8(k & 1)
					k >>= 1
				}
			}
		}
	}
	p.readColumns(r, left, w, h)
	p.readRows(r, left, 0, w, top)
	return nil
}

// readRows reads the symbols of rows top to bottom from column left on,
// a bit telling for each whether it has any set.
func (p *bitplane) readRows(r *msb.Reader, left, top, w, bottom int) {
	for y := top; y < bottom; y++ {
		if !r.Flag() {
			continue
		}
		row := p.bits[y*w:][:w]
		for x := left; x < w; x++ {
			row[x] = uint8(r.Read(1)) //nolint:gosec // 1 bit
		}
	}
}

// readColumns is readRows for the first n columns.
func (p *bitplane) readColumns(r *msb.Reader, n, w, h int) {
	for x := range n {
		if !r.Flag() {
			continue
		}
		for y := range h {
			p.bits[y*w+x] = uint8(r.Read(1)) //nolint:gosec // 1 bit
		}
	}
}

// undoDifference regenerates a plane from the differences of its symbols
// to their neighbours', corner where those leave the choice open
// (8.7.3.8).
func (p *bitplane) undoDifference(w, h int, corner uint8) {
	for y := range h {
		row := p.bits[y*w:][:w]
		for x := range row {
			var predicted uint8
			switch {
			case x == 0 && y == 0:
				predicted = corner
			case x == 0:
				predicted = p.bits[(y-1)*w]
			case y == 0:
				predicted = row[x-1]
			case p.bits[(y-1)*w+x] != row[x-1]:
				predicted = corner
			default:
				predicted = row[x-1]
			}
			row[x] ^= predicted
		}
	}
}

func grow[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n)
	}
	return s[:n]
}
