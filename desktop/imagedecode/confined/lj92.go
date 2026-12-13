package confined

import (
	"encoding/binary"
	"fmt"

	"github.com/stubbedev/lys/lib/intconv"
)

// lj92 is a lossless JPEG (ITU T.81's process 14, SOF3) decoded: rows
// of cols samples of comps components each, interleaved.
type lj92 struct {
	rows, cols, comps, precision int
	samples                      []uint16
}

// lj92Table is a Huffman table: the code of each length's first symbol
// and where its symbols begin, and the symbols.
type lj92Table struct {
	maxCode [18]int32
	valPtr  [17]int32
	minCode [17]int32
	values  []byte
}

// newLJ92Table builds a table from its count of codes of each length
// and its symbols.
func newLJ92Table(counts []byte, values []byte) lj92Table {
	var t lj92Table
	t.values = values
	code, k := int32(0), int32(0)
	for l := 1; l <= 16; l++ {
		n := int32(counts[l-1])
		t.valPtr[l], t.minCode[l] = k, code
		code += n
		k += n
		t.maxCode[l] = code - 1
		if n == 0 {
			t.maxCode[l] = -1
		}
		code <<= 1
	}
	t.maxCode[17] = 1 << 30
	return t
}

// lj92Bits reads entropy-coded bits, skipping the zero byte stuffed
// after 0xff and stopping at a marker (or, raw, neither); past them, it
// reads zeros and notes, in over, that the data ran short.
type lj92Bits struct {
	b []byte
	// raw reads every byte as data, no zero stuffed after 0xff and no
	// marker, as Nikon's Huffman coding is written.
	raw  bool
	at   int
	acc  uint64
	n    int
	stop bool
	// pad is how many of the cache's last bits are zeros past the data.
	pad  int
	over bool
}

func (r *lj92Bits) fill() {
	for r.n <= 56 {
		var c byte
		data := false
		if !r.stop && r.at < len(r.b) {
			c, data = r.b[r.at], true
			if c == 0xff && !r.raw {
				if r.at+1 < len(r.b) && r.b[r.at+1] == 0 {
					r.at += 2
				} else {
					r.stop, c, data = true, 0, false
				}
			} else {
				r.at++
			}
		}
		if !data {
			r.pad += 8
		}
		r.acc |= uint64(c) << (56 - r.n)
		r.n += 8
	}
}

func (r *lj92Bits) bits(n int) int {
	if n == 0 {
		return 0
	}
	if r.n < n {
		r.fill()
	}
	v := intconv.Must[int](r.acc >> (64 - n))
	r.acc <<= n
	r.n -= n
	r.over = r.over || r.pad > r.n
	return v
}

// decode reads one Huffman-coded symbol of t.
func (r *lj92Bits) decode(t *lj92Table) (int, error) {
	code := int32(0)
	for l := 1; l <= 16; l++ {
		code = code<<1 | intconv.Must[int32](r.bits(1))
		if code <= t.maxCode[l] {
			i := t.valPtr[l] + code - t.minCode[l]
			if int(i) >= len(t.values) {
				break
			}
			return int(t.values[i]), nil
		}
	}
	return 0, fmt.Errorf("%w: a lossless JPEG code of no symbol", ErrDamaged)
}

// restart moves past a restart marker, if one comes next.
func (r *lj92Bits) restart() {
	isRestart := func(i int) bool { return r.b[i] == 0xff && r.b[i+1] >= 0xd0 && r.b[i+1] <= 0xd7 }
	for r.at+1 < len(r.b) && !isRestart(r.at) {
		r.at++
	}
	if r.at+1 < len(r.b) {
		r.at += 2
	}
	if r.pad > r.n {
		r.over = true
	}
	r.acc, r.n, r.stop, r.pad = 0, 0, false, 0
}

// lj92Segments calls fn with each segment of a lossless JPEG before its
// scan, its marker, its payload and where the data after it begins,
// until fn stops; a scan or the end before that is an error.
func lj92Segments(data []byte, fn func(marker byte, seg []byte, next int) (bool, error)) error {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return fmt.Errorf("%w: no lossless JPEG", ErrDamaged)
	}
	for at := 2; at+4 <= len(data); {
		if data[at] != 0xff {
			return fmt.Errorf("%w: a lossless JPEG out of step at %d", ErrDamaged, at)
		}
		marker := data[at+1]
		length := int(binary.BigEndian.Uint16(data[at+2:]))
		if length < 2 || at+2+length > len(data) {
			return fmt.Errorf("%w: a segment of %d bytes past the data", ErrDamaged, length)
		}
		seg := data[at+4 : at+2+length]
		at += 2 + length
		stop, err := fn(marker, seg, at)
		if err != nil || stop {
			return err
		}
	}
	return fmt.Errorf("%w: a lossless JPEG of no scan", ErrDamaged)
}

// readFrame reads a frame (SOF3) segment into j.
func (j *lj92) readFrame(seg []byte) error {
	be := binary.BigEndian
	if len(seg) < 6 {
		return fmt.Errorf("%w: a frame cut short", ErrDamaged)
	}
	j.precision, j.rows, j.cols, j.comps = int(seg[0]), int(be.Uint16(seg[1:])), int(be.Uint16(seg[3:])), int(seg[5])
	if j.precision < 2 || j.precision > 16 || j.comps < 1 || j.comps > 4 || len(seg) < 6+3*j.comps {
		return fmt.Errorf("%w: a frame of %d bits and %d components", ErrDamaged, j.precision, j.comps)
	}
	if j.rows < 1 || j.cols < 1 {
		return fmt.Errorf("%w: a frame of %dx%d", ErrDamaged, j.cols, j.rows)
	}
	for c := range j.comps {
		if sampling := seg[6+3*c+1]; sampling != 0x11 {
			return fmt.Errorf("%w: a lossless JPEG of component %d sampled %#x (as Canon's sRAW and mRAW are)", ErrUnsupported, c, sampling)
		}
	}
	return nil
}

// lj92Frame is a lossless JPEG's frame: its rows, columns, components
// and precision, read from its header alone.
func lj92Frame(data []byte) (lj92, error) {
	var j lj92
	err := lj92Segments(data, func(marker byte, seg []byte, _ int) (bool, error) {
		if marker != 0xc3 {
			return false, nil
		}
		return true, j.readFrame(seg)
	})
	return j, err
}

// decodeLJ92 decodes a lossless JPEG of at most maxSamples samples: its
// frame (SOF3), Huffman tables, restart interval and scan, each sample
// its predictor's prediction from the samples left of, above and above
// left of it plus a Huffman-coded difference.
func decodeLJ92(data []byte, maxSamples int) (lj92, error) {
	be := binary.BigEndian
	var tables [4]lj92Table
	var restart int
	var out lj92
	var compTable [4]int
	scanned := false
	err := lj92Segments(data, func(marker byte, seg []byte, next int) (bool, error) {
		switch marker {
		case 0xc3:
			if err := out.readFrame(seg); err != nil {
				return false, err
			}
			if out.rows*out.cols*out.comps > maxSamples {
				return false, fmt.Errorf("%w: a frame of %dx%dx%d", ErrTooLarge, out.cols, out.rows, out.comps)
			}
		case 0xc0, 0xc1, 0xc2, 0xc5, 0xc6, 0xc7, 0xc9, 0xca, 0xcb, 0xcd, 0xce, 0xcf:
			return false, fmt.Errorf("%w: a JPEG frame of process %#x", ErrUnsupported, marker)
		case 0xc4:
			for len(seg) >= 17 {
				class := seg[0] & 0xf
				n := 0
				for _, c := range seg[1:17] {
					n += int(c)
				}
				if class > 3 || len(seg) < 17+n {
					return false, fmt.Errorf("%w: a Huffman table cut short", ErrDamaged)
				}
				tables[class] = newLJ92Table(seg[1:17], seg[17:17+n])
				seg = seg[17+n:]
			}
		case 0xdd:
			if len(seg) < 2 {
				return false, fmt.Errorf("%w: a restart interval cut short", ErrDamaged)
			}
			restart = int(be.Uint16(seg))
		case 0xda:
			if out.comps == 0 || len(seg) < 1+2*out.comps+3 || int(seg[0]) != out.comps {
				return false, fmt.Errorf("%w: a scan of no frame, or not of every component", ErrDamaged)
			}
			for c := range out.comps {
				compTable[c] = int(seg[2+2*c] >> 4 & 3)
			}
			predictor, pt := int(seg[1+2*out.comps]), int(seg[3+2*out.comps]&0xf)
			if predictor < 1 || predictor > 7 || pt >= out.precision {
				return false, fmt.Errorf("%w: predictor %d, point transform %d of %d bits", ErrDamaged, predictor, pt, out.precision)
			}
			scanned = true
			return true, out.scan(data[next:], tables, compTable, out.precision, predictor, pt, restart)
		}
		return false, nil
	})
	if err != nil {
		return lj92{}, err
	}
	if !scanned {
		return lj92{}, fmt.Errorf("%w: a lossless JPEG of no scan", ErrDamaged)
	}
	return out, nil
}

// scan decodes the scan's samples: the first of the image or of a
// restart interval (which begins a row) predicted from the middle of
// the range, the rest of that row from the left, a row's first sample
// from above, the others by the predictor; then shifted by the point
// transform.
func (j *lj92) scan(data []byte, tables [4]lj92Table, compTable [4]int, precision, predictor, pt, restart int) error {
	if restart > 0 && restart%j.cols != 0 {
		return fmt.Errorf("%w: a restart interval of %d samples in rows of %d", ErrUnsupported, restart, j.cols)
	}
	j.samples = make([]uint16, j.rows*j.cols*j.comps)
	r := &lj92Bits{b: data}
	mask := 1<<(precision-pt) - 1
	stride := j.cols * j.comps
	initial := 1 << (precision - pt - 1)
	firstLine := true
	for y := range j.rows {
		if restart > 0 && y > 0 && (y*j.cols)%restart == 0 {
			r.restart()
			firstLine = true
		}
		for x := range j.cols {
			for c := range j.comps {
				i := y*stride + x*j.comps + c
				s, err := r.decode(&tables[compTable[c]])
				if err != nil {
					return fmt.Errorf("row %d column %d: %w", y, x, err)
				}
				diff := 0
				switch {
				case s == 16:
					diff = 32768
				case s > 16:
					return fmt.Errorf("%w: a difference of %d bits", ErrDamaged, s)
				case s > 0:
					diff = r.bits(s)
					if diff < 1<<(s-1) {
						diff -= 1<<s - 1
					}
				}
				var pred int
				switch {
				case firstLine && x == 0:
					pred = initial
				case firstLine:
					pred = int(j.samples[i-j.comps])
				case x == 0:
					pred = int(j.samples[i-stride])
				default:
					a, b, cc := int(j.samples[i-j.comps]), int(j.samples[i-stride]), int(j.samples[i-stride-j.comps])
					switch predictor {
					case 1:
						pred = a
					case 2:
						pred = b
					case 3:
						pred = cc
					case 4:
						pred = a + b - cc
					case 5:
						pred = a + (b-cc)>>1
					case 6:
						pred = b + (a-cc)>>1
					default:
						pred = (a + b) / 2
					}
				}
				j.samples[i] = uint16((pred + diff) & mask) //nolint:gosec // masked to the precision
			}
		}
		firstLine = false
	}
	if r.over {
		return fmt.Errorf("%w: a lossless JPEG's scan runs past its data", ErrDamaged)
	}
	if pt > 0 {
		for i, v := range j.samples {
			j.samples[i] = v << pt
		}
	}
	return nil
}
