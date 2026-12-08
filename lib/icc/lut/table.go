package lut

import (
	"fmt"

	"github.com/stubbedev/lys/lib/icc/internal/iccfile"
)

// The bounds a table is read within.
const (
	maxTableEntries = 4096
	maxGridValues   = 1 << 22
)

// readTable reads an A-to-B table of n inputs, to three outputs
// encoding the connection space, Lab when lab, else XYZ.
func readTable(b []byte, n int, lab bool) (*Transform, error) {
	if len(b) < 12 {
		return nil, fmt.Errorf("%w: a table of %d bytes", ErrDamaged, len(b))
	}
	if in, out := int(b[8]), int(b[9]); in != n || out != 3 {
		return nil, fmt.Errorf("%w: a table of %d inputs and %d outputs for %d channels", ErrDamaged, in, out, n)
	}
	t := &Transform{channels: n, pcs: xyzEncoding}
	var err error
	switch string(b[:4]) {
	case "mft1":
		t.stages, err = readLut8(b, n)
		if lab {
			t.pcs = labV4
		}
	case "mft2":
		t.stages, err = readLut16(b, n)
		if lab {
			t.pcs = labLegacy
		}
	case "mAB ":
		t.stages, err = readLutAToB(b, n)
		if lab {
			t.pcs = labV4
		}
	default:
		return nil, fmt.Errorf("%w: a table of type %q", ErrUnsupported, b[:4])
	}
	if err != nil {
		return nil, err
	}
	return t, nil
}

// readLut8 reads a lut8Type: n input tables of 256 bytes, a grid, three
// output tables. Its matrix applies to XYZ input alone, which no device
// space is.
func readLut8(b []byte, n int) ([]stage, error) {
	g := int(b[10])
	grid, err := gridSize(n, g)
	if err != nil {
		return nil, err
	}
	need := 48 + 256*n + 3*grid + 256*3
	if len(b) < need {
		return nil, fmt.Errorf("%w: a lut8 of %d bytes, wanting %d", ErrDamaged, len(b), need)
	}
	byteAt := func(o int) float32 { return float32(float32(b[o]) / 255) }
	in := readTables(n, 256, 48, 1, byteAt)
	c := readGrid(n, g, 48+256*n, 1, byteAt)
	out := readTables(3, 256, 48+256*n+3*grid, 1, byteAt)
	return []stage{in, c, out}, nil
}

// readLut16 reads a lut16Type: n input tables, a grid, three output
// tables, of sixteen-bit values.
func readLut16(b []byte, n int) ([]stage, error) {
	if len(b) < 52 {
		return nil, fmt.Errorf("%w: a lut16 of %d bytes", ErrDamaged, len(b))
	}
	g := int(b[10])
	grid, err := gridSize(n, g)
	if err != nil {
		return nil, err
	}
	ins, outs := int(iccfile.BE16(b, 48)), int(iccfile.BE16(b, 50))
	if ins < 2 || ins > maxTableEntries || outs < 2 || outs > maxTableEntries {
		return nil, fmt.Errorf("%w: a lut16 of %d input and %d output entries", ErrDamaged, ins, outs)
	}
	need := 52 + 2*(ins*n+3*grid+outs*3)
	if len(b) < need {
		return nil, fmt.Errorf("%w: a lut16 of %d bytes, wanting %d", ErrDamaged, len(b), need)
	}
	wordAt := func(o int) float32 { return float32(float32(iccfile.BE16(b, o)) / 65535) }
	in := readTables(n, ins, 52, 2, wordAt)
	c := readGrid(n, g, 52+2*ins*n, 2, wordAt)
	out := readTables(3, outs, 52+2*(ins*n+3*grid), 2, wordAt)
	return []stage{in, c, out}, nil
}

// gridSize is how many points a grid of g points a side over n inputs
// has.
func gridSize(n, g int) (int, error) {
	if g < 2 {
		return 0, fmt.Errorf("%w: a grid of %d points a side", ErrDamaged, g)
	}
	size := 1
	for range n {
		size *= g
	}
	if 3*size > maxGridValues {
		return 0, fmt.Errorf("%w: a grid of %d points a side over %d inputs", ErrUnsupported, g, n)
	}
	return size, nil
}

// readTables reads count tables of entries values each, size bytes a
// value, from off.
func readTables(count, entries, off, size int, at func(int) float32) curves {
	c := make(curves, count)
	for i := range c {
		t := make([]float32, entries)
		for k := range t {
			t[k] = at(off + size*(i*entries+k))
		}
		c[i] = func(v float32) float32 { return iccfile.Interp(t, v) }
	}
	return c
}

// readGrid reads a grid of g points a side over n inputs, three values
// a point, size bytes a value, from off.
func readGrid(n, g, off, size int, at func(int) float32) *grid {
	sides := make([]int, n)
	for i := range sides {
		sides[i] = g
	}
	return newGrid(sides, off, size, at)
}

// readLutAToB reads a lutAToBType: A curves, a grid, M curves, a matrix
// and B curves, each but the B curves left out where its offset is 0.
func readLutAToB(b []byte, n int) ([]stage, error) {
	if len(b) < 32 {
		return nil, fmt.Errorf("%w: an A-to-B table of %d bytes", ErrDamaged, len(b))
	}
	offB, offMatrix, offM, offGrid, offA := iccfile.BE32(b, 12), iccfile.BE32(b, 16), iccfile.BE32(b, 20), iccfile.BE32(b, 24), iccfile.BE32(b, 28)
	for _, o := range []uint32{offB, offMatrix, offM, offGrid, offA} {
		if uint64(o) > uint64(len(b)) {
			return nil, fmt.Errorf("%w: an A-to-B element at %d past its %d bytes", ErrDamaged, o, len(b))
		}
	}
	if offB == 0 {
		return nil, fmt.Errorf("%w: an A-to-B table without B curves", ErrDamaged)
	}
	if (offA == 0) != (offGrid == 0) || (offGrid == 0 && n != 3) || (offM == 0) != (offMatrix == 0) {
		return nil, fmt.Errorf("%w: an A-to-B table of elements at %d, %d, %d, %d, %d", ErrDamaged, offA, offGrid, offM, offMatrix, offB)
	}
	var stages []stage
	if offA != 0 {
		a, err := readCurves(b[offA:], n)
		if err != nil {
			return nil, fmt.Errorf("its A curves: %w", err)
		}
		g, err := readGridAToB(b, int(offGrid), n)
		if err != nil {
			return nil, err
		}
		stages = append(stages, a, g)
	}
	if offM != 0 {
		m, err := readCurves(b[offM:], 3)
		if err != nil {
			return nil, fmt.Errorf("its M curves: %w", err)
		}
		if int(offMatrix)+48 > len(b) {
			return nil, fmt.Errorf("%w: an A-to-B matrix at %d past its %d bytes", ErrDamaged, offMatrix, len(b))
		}
		var mx affine
		for i := range mx {
			mx[i] = iccfile.S15Fixed16(b, int(offMatrix)+4*i)
		}
		stages = append(stages, m, mx)
	}
	bc, err := readCurves(b[offB:], 3)
	if err != nil {
		return nil, fmt.Errorf("its B curves: %w", err)
	}
	return append(stages, bc), nil
}

// readGridAToB reads an A-to-B table's grid at off: its points a side
// for each of n inputs, the bytes a value, then the values.
func readGridAToB(b []byte, off, n int) (*grid, error) {
	if off+20 > len(b) {
		return nil, fmt.Errorf("%w: an A-to-B grid at %d past its %d bytes", ErrDamaged, off, len(b))
	}
	sides := make([]int, n)
	size := 1
	for i := range sides {
		sides[i] = int(b[off+i])
		if sides[i] < 2 {
			return nil, fmt.Errorf("%w: an A-to-B grid of %d points a side", ErrDamaged, sides[i])
		}
		size *= sides[i]
		if 3*size > maxGridValues {
			return nil, fmt.Errorf("%w: an A-to-B grid of %v points a side", ErrUnsupported, b[off:off+n])
		}
	}
	precision := int(b[off+16])
	var at func(int) float32
	switch precision {
	case 1:
		at = func(o int) float32 { return float32(float32(b[o]) / 255) }
	case 2:
		at = func(o int) float32 { return float32(float32(iccfile.BE16(b, o)) / 65535) }
	default:
		return nil, fmt.Errorf("%w: an A-to-B grid of %d bytes a value", ErrDamaged, precision)
	}
	if off+20+3*size*precision > len(b) {
		return nil, fmt.Errorf("%w: an A-to-B grid of %d points past its %d bytes", ErrDamaged, size, len(b))
	}
	return newGrid(sides, off+20, precision, at), nil
}

// readCurves reads count curves one after another, each padded to four
// bytes.
func readCurves(b []byte, count int) (curves, error) {
	c := make(curves, count)
	for i := range c {
		curve, n, err := iccfile.ReadCurve(b)
		if err != nil {
			return nil, err
		}
		c[i] = curve.At
		b = b[min(n, len(b)):]
	}
	return c, nil
}

// curves are a curve for each value of a stage.
type curves []func(float32) float32

func (c curves) outputs() int { return len(c) }

func (c curves) apply(in, out []float32) {
	for i, f := range c {
		out[i] = f(in[i])
	}
}

// affine is a lutAToB's matrix: nine factors, row by row, then three
// offsets.
type affine [12]float32

func (affine) outputs() int { return 3 }

func (m affine) apply(in, out []float32) {
	for r := range 3 {
		out[r] = float32(m[3*r]*in[0]) + float32(m[3*r+1]*in[1]) + float32(m[3*r+2]*in[2]) + m[9+r]
	}
}
