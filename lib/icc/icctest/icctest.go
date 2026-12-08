// Package icctest writes colour profiles (ISO 15076-1) for tests: a
// header and tags, the tag types lys's icc packages read, and the
// matrix/TRC and table profiles built of them.
package icctest

import (
	"encoding/binary"
	"math"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// Tag is one tag of a profile: its signature and its bytes.
type Tag struct {
	Sig  string
	Body []byte
}

// Profile is a profile of device colour space space (a four-letter
// signature, "RGB ", "GRAY", "CMYK") and connection space pcs ("XYZ ",
// "Lab "), of version 4.3, holding tags in order.
func Profile(space, pcs string, tags ...Tag) []byte {
	header := make([]byte, 128)
	copy(header[4:], "lys ")
	header[8], header[9] = 4, 0x30
	copy(header[12:], "mntr")
	copy(header[16:], space)
	copy(header[20:], pcs)
	copy(header[36:], "acsp")
	binary.BigEndian.PutUint32(header[68:], s15(0.9642))
	binary.BigEndian.PutUint32(header[72:], s15(1))
	binary.BigEndian.PutUint32(header[76:], s15(0.8249))
	dir := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](len(tags)))
	off := 128 + 4 + 12*len(tags)
	var body []byte
	for _, t := range tags {
		dir = append(dir, t.Sig...)
		dir = binary.BigEndian.AppendUint32(dir, intconv.Must[uint32](off+len(body)))
		dir = binary.BigEndian.AppendUint32(dir, intconv.Must[uint32](len(t.Body)))
		body = append(body, pad4(t.Body)...)
	}
	out := slices.Concat(header, dir, body)
	binary.BigEndian.PutUint32(out, intconv.Must[uint32](len(out)))
	return out
}

// Shaper is the tags of an RGB matrix/TRC profile: the XYZ of its
// red, green and blue colorants (the columns of its matrix to the D50
// connection space) and the curve each channel shares.
func Shaper(red, green, blue [3]float64, trc []byte) []Tag {
	return []Tag{
		{"rXYZ", XYZ(red)},
		{"gXYZ", XYZ(green)},
		{"bXYZ", XYZ(blue)},
		{"rTRC", trc},
		{"gTRC", trc},
		{"bTRC", trc},
	}
}

// SRGBColorants are sRGB's colorants, adapted to D50, as sRGB profiles
// hold them.
var SRGBColorants = [3][3]float64{
	{0.4360747, 0.2225045, 0.0139322},
	{0.3850649, 0.7168786, 0.0971045},
	{0.1430804, 0.0606169, 0.7141733},
}

// SRGBCurve is sRGB's transfer curve as a parametric curve.
func SRGBCurve() []byte { return Para(3, 2.4, 1/1.055, 0.055/1.055, 1/12.92, 0.04045) }

// XYZ is an XYZType tag.
func XYZ(v [3]float64) []byte {
	b := append([]byte("XYZ "), 0, 0, 0, 0)
	for _, c := range v {
		b = binary.BigEndian.AppendUint32(b, s15(c))
	}
	return b
}

// Gamma is a curveType tag of one gamma.
func Gamma(g float64) []byte {
	b := append([]byte("curv"), 0, 0, 0, 0, 0, 0, 0, 1)
	return binary.BigEndian.AppendUint16(b, uint16(math.Round(float64(g*256))))
}

// Sampled is a curveType tag of n samples of f over 0..1.
func Sampled(n int, f func(float64) float64) []byte {
	b := binary.BigEndian.AppendUint32(append([]byte("curv"), 0, 0, 0, 0), intconv.Must[uint32](n))
	for i := range n {
		b = binary.BigEndian.AppendUint16(b, unit16(f(float64(i)/float64(n-1))))
	}
	return b
}

// Para is a parametricCurveType tag of function fn (0 to 4) and its
// parameters.
func Para(fn int, params ...float64) []byte {
	b := binary.BigEndian.AppendUint16(append([]byte("para"), 0, 0, 0, 0), intconv.Must[uint16](fn))
	b = append(b, 0, 0)
	for _, p := range params {
		b = binary.BigEndian.AppendUint32(b, s15(p))
	}
	return b
}

// Table is an A-to-B table of a grid of Grid points a side over Inputs
// channels, its points Points's three outputs at each, each 0..1; the
// input and output curves of a lut8 or lut16 are In and Out (nil for
// none), sampled at Entries points in a lut16.
type Table struct {
	Inputs, Grid, Entries int
	In, Out               func(float64) float64
	Points                func(in []float64) [3]float64
}

// Lut8 is the table as a lut8Type tag.
func (t Table) Lut8() []byte {
	b := t.lutHeader("mft1")
	put := func(v float64) { b = append(b, uint8(math.Round(float64(clamp(v)*255)))) }
	t.tables(t.Inputs, 256, t.In, put)
	t.points(put)
	t.tables(3, 256, t.Out, put)
	return b
}

// Lut16 is the table as a lut16Type tag.
func (t Table) Lut16() []byte {
	b := t.lutHeader("mft2")
	b = binary.BigEndian.AppendUint16(b, intconv.Must[uint16](t.Entries))
	b = binary.BigEndian.AppendUint16(b, intconv.Must[uint16](t.Entries))
	put := func(v float64) { b = binary.BigEndian.AppendUint16(b, unit16(v)) }
	t.tables(t.Inputs, t.Entries, t.In, put)
	t.points(put)
	t.tables(3, t.Entries, t.Out, put)
	return b
}

// lutHeader is a lut8 or lut16's type, channels, grid and identity
// matrix.
func (t Table) lutHeader(typ string) []byte {
	b := append([]byte(typ), 0, 0, 0, 0, intconv.Must[byte](t.Inputs), 3, intconv.Must[byte](t.Grid), 0)
	for i := range 9 {
		v := 0.0
		if i%4 == 0 {
			v = 1
		}
		b = binary.BigEndian.AppendUint32(b, s15(v))
	}
	return b
}

// tables puts count tables of n samples of f (nil the identity).
func (Table) tables(count, n int, f func(float64) float64, put func(float64)) {
	for range count {
		for i := range n {
			x := float64(i) / float64(n-1)
			if f != nil {
				x = f(x)
			}
			put(x)
		}
	}
}

// points puts the grid's points' outputs, the first input slowest.
func (t Table) points(put func(float64)) {
	sides := make([]int, t.Inputs)
	for i := range sides {
		sides[i] = t.Grid
	}
	gridPoints(sides, t.Points, put)
}

// gridPoints puts the outputs at each point of a grid of sides, the
// first input slowest.
func gridPoints(sides []int, f func([]float64) [3]float64, put func(float64)) {
	idx := make([]int, len(sides))
	in := make([]float64, len(sides))
	for {
		for i, k := range idx {
			in[i] = float64(k) / float64(sides[i]-1)
		}
		for _, v := range f(in) {
			put(v)
		}
		d := len(idx) - 1
		for d >= 0 {
			idx[d]++
			if idx[d] < sides[d] {
				break
			}
			idx[d] = 0
			d--
		}
		if d < 0 {
			return
		}
	}
}

// AToB is a lutAToBType table: A curves, a grid of Sides points (its
// values Precision bytes each), M curves, an affine Matrix and B
// curves, each but the B curves left out when nil.
type AToB struct {
	A, M, B   [][]byte
	Sides     []int
	Precision int
	Points    func(in []float64) [3]float64
	Matrix    *[12]float64
}

// Tag is the table as a lutAToBType tag of inputs channels.
func (t AToB) Tag(inputs int) []byte {
	b := append([]byte("mAB "), 0, 0, 0, 0, intconv.Must[byte](inputs), 3, 0, 0)
	b = append(b, make([]byte, 20)...)
	var offsets [][2]int
	at := func(slot int) { offsets = append(offsets, [2]int{slot, len(b)}) }
	curves := func(cs [][]byte) {
		for _, c := range cs {
			b = append(b, pad4(c)...)
		}
	}
	if t.B != nil {
		at(12)
		curves(t.B)
	}
	if t.Matrix != nil {
		at(16)
		for _, v := range t.Matrix {
			b = binary.BigEndian.AppendUint32(b, s15(v))
		}
	}
	if t.M != nil {
		at(20)
		curves(t.M)
	}
	if t.Points != nil {
		at(24)
		g := make([]byte, 20)
		copy(g, toBytes(t.Sides))
		g[16] = intconv.Must[byte](t.Precision)
		b = append(b, g...)
		gridPoints(t.Sides, t.Points, func(v float64) {
			if t.Precision == 1 {
				b = append(b, uint8(math.Round(float64(clamp(v)*255))))
				return
			}
			b = binary.BigEndian.AppendUint16(b, unit16(v))
		})
		b = pad4(b)
	}
	if t.A != nil {
		at(28)
		curves(t.A)
	}
	for _, o := range offsets {
		binary.BigEndian.PutUint32(b[o[0]:], intconv.Must[uint32](o[1]))
	}
	return b
}

func toBytes(v []int) []byte {
	b := make([]byte, len(v))
	for i, x := range v {
		b[i] = intconv.Must[byte](x)
	}
	return b
}

func pad4(b []byte) []byte {
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func clamp(v float64) float64 { return min(max(v, 0), 1) }

func unit16(v float64) uint16 { return uint16(math.Round(float64(clamp(v) * 65535))) }

func s15(v float64) uint32 { return uint32(int32(math.Round(float64(v * 65536)))) } //nolint:gosec // a test's s15Fixed16 numbers

// LutHeaderOnly is a lut16Type tag of the table's sizes and no values.
func (t Table) LutHeaderOnly() []byte {
	b := t.lutHeader("mft2")
	b = binary.BigEndian.AppendUint16(b, intconv.Must[uint16](t.Entries))
	return binary.BigEndian.AppendUint16(b, intconv.Must[uint16](t.Entries))
}
