// Package iccfile reads the structure of a colour profile (ISO
// 15076-1) within strict bounds: its header, its tags, and the curve
// and XYZ tags every kind of profile shares; and holds sRGB, the space
// lys converts to.
package iccfile

import (
	"fmt"
	"sync"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Error is a kind of profile not converted by.
type Error string

func (e Error) Error() string { return string(e) }

// ErrUnsupported is a profile of a kind not converted by, ErrDamaged one
// whose bytes do not hold what they say.
const (
	ErrUnsupported Error = "icc: a kind of profile it does not convert by"
	ErrDamaged     Error = "icc: a damaged profile"
)

// The bounds a profile is read within.
const (
	MaxProfile    = 4 << 20
	maxTags       = 256
	maxCurveTable = 1 << 16
)

// Header is what a profile's header says: the colour space of its
// device values and its connection space, each a four-letter
// signature.
type Header struct {
	Space, PCS string
}

// Read reads a profile's header and its tags, each its bytes by its
// signature.
func Read(data []byte) (Header, map[string][]byte, error) {
	if len(data) > MaxProfile {
		return Header{}, nil, fmt.Errorf("%w: a profile of %d bytes, past %d", ErrUnsupported, len(data), MaxProfile)
	}
	if len(data) < 132 || string(data[36:40]) != "acsp" {
		return Header{}, nil, fmt.Errorf("%w: no profile signature in %d bytes", ErrDamaged, len(data))
	}
	if size := BE32(data, 0); size > uint32(len(data)) || size < 132 { //nolint:gosec // len is under MaxProfile
		return Header{}, nil, fmt.Errorf("%w: a profile of %d bytes in %d", ErrDamaged, size, len(data))
	}
	n := BE32(data, 128)
	if n > maxTags || 132+12*int(n) > len(data) {
		return Header{}, nil, fmt.Errorf("%w: %d tags", ErrDamaged, n)
	}
	tags := make(map[string][]byte, n)
	for i := range int(n) {
		e := 132 + 12*i
		off, size := BE32(data, e+4), BE32(data, e+8)
		if uint64(off)+uint64(size) > uint64(len(data)) {
			return Header{}, nil, fmt.Errorf("%w: tag %q of %d bytes at %d past the profile", ErrDamaged, data[e:e+4], size, off)
		}
		tags[string(data[e:e+4])] = data[off : off+size]
	}
	return Header{Space: string(data[16:20]), PCS: string(data[20:24])}, tags, nil
}

// Curve is a transfer curve: a gamma, a sampled table, or the
// parametric form of ISO 15076-1 10.16.
type Curve struct {
	kind  curveKind
	gamma float32
	table []float32
	para  []float32
}

type curveKind int

const (
	curveGamma curveKind = iota
	curveTable
	curvePara
)

// At is the curve at v, clipped to 0..1.
func (c *Curve) At(v float32) float32 {
	v = Clamp01(v)
	switch c.kind {
	case curveTable:
		return Interp(c.table, v)
	case curvePara:
		return c.parametric(v)
	case curveGamma:
	}
	if c.gamma == 1 {
		return v
	}
	return Pow32(v, c.gamma)
}

// Interp is table, its entries spread evenly over 0..1, linearly
// interpolated at v in 0..1.
func Interp(table []float32, v float32) float32 {
	n := len(table)
	x := float32(v * float32(n-1))
	i := int(x)
	if i >= n-1 {
		return table[n-1]
	}
	f := x - float32(i)
	return float32(table[i]*(1-f)) + float32(table[i+1]*f)
}

// parametric is the five functions of ISO 15076-1 10.16, which differ
// only in how many of the seven parameters they use.
func (c *Curve) parametric(x float32) float32 {
	p := c.para
	g := p[0]
	var a, b, cc, d, e, f float32
	switch len(p) {
	case 3:
		a, b = p[1], p[2]
		d = -b / a
	case 4:
		a, b, cc = p[1], p[2], p[3]
		d, e = -b/a, cc
	case 5:
		a, b, cc, d = p[1], p[2], p[3], p[4]
	default:
		a, b, cc, d, e, f = p[1], p[2], p[3], p[4], p[5], p[6]
	}
	if x >= d {
		return Pow32(float32(a*x)+b, g) + e
	}
	if len(p) <= 4 {
		return e
	}
	return float32(cc*x) + f
}

// Identity is the curve that keeps every value.
func Identity() Curve { return Curve{kind: curveGamma, gamma: 1} }

// ReadCurve reads a curveType or a parametricCurveType tag; n is how
// many bytes it took, padded to four.
func ReadCurve(b []byte) (c Curve, n int, err error) {
	if len(b) < 12 {
		return Curve{}, 0, fmt.Errorf("%w: a curve of %d bytes", ErrDamaged, len(b))
	}
	switch string(b[:4]) {
	case "curv":
		count := BE32(b, 8)
		if count > maxCurveTable || 12+2*int(count) > len(b) {
			return Curve{}, 0, fmt.Errorf("%w: a curve of %d entries in %d bytes", ErrDamaged, count, len(b))
		}
		n = (12 + 2*int(count) + 3) &^ 3
		switch count {
		case 0:
			return Identity(), n, nil
		case 1:
			return Curve{kind: curveGamma, gamma: float32(float32(BE16(b, 12)) / 256)}, n, nil
		}
		t := make([]float32, count)
		for i := range t {
			t[i] = float32(float32(BE16(b, 12+2*i)) / 65535)
		}
		return Curve{kind: curveTable, table: t}, n, nil
	case "para":
		count, ok := paraCount(BE16(b, 8))
		if !ok || 12+4*count > len(b) {
			return Curve{}, 0, fmt.Errorf("%w: a parametric curve of function %d in %d bytes", ErrDamaged, BE16(b, 8), len(b))
		}
		p := make([]float32, count)
		for i := range p {
			p[i] = S15Fixed16(b, 12+4*i)
		}
		if p[0] == 0 || (len(p) > 1 && p[1] == 0) {
			return Curve{}, 0, fmt.Errorf("%w: a parametric curve of parameters %v", ErrDamaged, p)
		}
		n = 12 + 4*len(p)
		if len(p) == 1 {
			return Curve{kind: curveGamma, gamma: p[0]}, n, nil
		}
		return Curve{kind: curvePara, para: p}, n, nil
	}
	return Curve{}, 0, fmt.Errorf("%w: a curve of type %q", ErrDamaged, b[:4])
}

// paraCount is how many parameters a parametric curve of function fn
// takes, false for no function of ISO 15076-1.
func paraCount(fn uint16) (int, bool) {
	switch fn {
	case 0:
		return 1, true
	case 1:
		return 3, true
	case 2:
		return 4, true
	case 3:
		return 5, true
	case 4:
		return 7, true
	}
	return 0, false
}

// ReadXYZ reads an XYZType tag: three s15Fixed16 numbers.
func ReadXYZ(b []byte) ([3]float32, error) {
	var v [3]float32
	if len(b) < 20 || string(b[:4]) != "XYZ " {
		return v, fmt.Errorf("%w: an XYZ of %d bytes", ErrDamaged, len(b))
	}
	for i := range v {
		v[i] = S15Fixed16(b, 8+4*i)
	}
	return v, nil
}

// Matrix is a 3x3 matrix, row by row.
type Matrix [9]float32

// Mul is m times n.
func (m Matrix) Mul(n Matrix) Matrix {
	var out Matrix
	for r := range 3 {
		for c := range 3 {
			out[3*r+c] = float32(m[3*r]*n[c]) + float32(m[3*r+1]*n[3+c]) + float32(m[3*r+2]*n[6+c])
		}
	}
	return out
}

// Apply is m times the column v.
func (m Matrix) Apply(v [3]float32) [3]float32 {
	return [3]float32{
		float32(m[0]*v[0]) + float32(m[1]*v[1]) + float32(m[2]*v[2]),
		float32(m[3]*v[0]) + float32(m[4]*v[1]) + float32(m[5]*v[2]),
		float32(m[6]*v[0]) + float32(m[7]*v[1]) + float32(m[8]*v[2]),
	}
}

// XYZD50ToSRGB takes XYZ relative to D50, the connection space, to
// linear sRGB relative to D65, Bradford adapted.
var XYZD50ToSRGB = Matrix{
	3.1338561, -1.6168667, -0.4906146,
	-0.9787684, 1.9161415, 0.0334540,
	0.0719453, -0.2289914, 1.4052427,
}

// EncodeSRGB is linear light, clipped to 0..1, sRGB encoded in 0..1.
func EncodeSRGB(v float32) float32 {
	v = Clamp01(v)
	if v <= 0.0031308 {
		return float32(v * 12.92)
	}
	return Clamp01(float32(1.055*Pow32(v, 1/2.4)) - 0.055)
}

// DecodeSRGB is an sRGB encoded value in 0..1 as linear light.
func DecodeSRGB(v float32) float32 {
	if v <= 0.04045 {
		return float32(v / 12.92)
	}
	return Pow32(float32((v+0.055)/1.055), 2.4)
}

// encodeSteps are the steps of linear light EncodeByte looks sRGB up at.
const encodeSteps = 1 << 16

// encodeTable is sRGB's encoding as a byte at encodeSteps steps of
// 0..1, built on first use.
var encodeTable struct {
	once sync.Once
	t    [encodeSteps]uint8
}

// EncodeByte is linear light, clipped to 0..1, sRGB encoded as a byte.
func EncodeByte(v float32) uint8 {
	encodeTable.once.Do(func() {
		for i := range encodeTable.t {
			encodeTable.t[i] = UnitByte(EncodeSRGB(float32(float32(i) / (encodeSteps - 1))))
		}
	})
	return encodeTable.t[int(float32(Clamp01(v)*(encodeSteps-1))+0.5)]
}

// UnitByte is v in 0..1, clipped, as a byte.
func UnitByte(v float32) uint8 { return uint8(float32(Clamp01(v)*255) + 0.5) }

// Clamp01 is v clipped to 0..1, NaN as 0.
func Clamp01(v float32) float32 {
	switch {
	case !(v > 0):
		return 0
	case v > 1:
		return 1
	}
	return v
}

// Pow32 is v to the power e, 0 for v not above 0.
func Pow32(v, e float32) float32 {
	if v <= 0 {
		return 0
	}
	return float32(gomath.Pow(float64(v), float64(e)))
}

// BE16 is the big-endian uint16 at b[o:].
func BE16(b []byte, o int) uint16 { return uint16(b[o])<<8 | uint16(b[o+1]) }

// BE32 is the big-endian uint32 at b[o:].
func BE32(b []byte, o int) uint32 {
	return uint32(b[o])<<24 | uint32(b[o+1])<<16 | uint32(b[o+2])<<8 | uint32(b[o+3])
}

// S15Fixed16 is the s15Fixed16Number at b[o:].
func S15Fixed16(b []byte, o int) float32 {
	return float32(float32(int32(BE32(b, o))) / 65536) //nolint:gosec // the number's signed bits
}

// Shaper is a matrix/TRC profile: the curve each channel is encoded
// with and, for RGB, the matrix taking the linear channels to linear
// sRGB (through the D50 connection space, adapted to sRGB's D65).
type Shaper struct {
	Channels int
	TRC      [3]Curve
	M        Matrix
}

// ReadShaper reads the matrix/TRC profile of a profile read into h and
// tags, whatever tables it has besides: RGB (red, green and blue
// colorants and curves) or grey (a grey curve), its connection space
// XYZ.
func ReadShaper(h Header, tags map[string][]byte) (Shaper, error) {
	if h.PCS != "XYZ " {
		return Shaper{}, fmt.Errorf("%w: a matrix/TRC profile of connection space %q", ErrUnsupported, h.PCS)
	}
	var s Shaper
	switch h.Space {
	case "RGB ":
		s.Channels = 3
		var cols [3][3]float32
		for c, name := range []string{"rXYZ", "gXYZ", "bXYZ"} {
			v, err := ReadXYZ(tags[name])
			if err != nil {
				return Shaper{}, fmt.Errorf("its %s: %w", name, err)
			}
			cols[c] = v
		}
		s.M = XYZD50ToSRGB.Mul(Matrix{
			cols[0][0], cols[1][0], cols[2][0],
			cols[0][1], cols[1][1], cols[2][1],
			cols[0][2], cols[1][2], cols[2][2],
		})
		for i, name := range []string{"rTRC", "gTRC", "bTRC"} {
			c, _, err := ReadCurve(tags[name])
			if err != nil {
				return Shaper{}, fmt.Errorf("its %s: %w", name, err)
			}
			s.TRC[i] = c
		}
	case "GRAY":
		s.Channels = 1
		c, _, err := ReadCurve(tags["kTRC"])
		if err != nil {
			return Shaper{}, fmt.Errorf("its kTRC: %w", err)
		}
		s.TRC[0] = c
	default:
		return Shaper{}, fmt.Errorf("%w: a matrix/TRC profile of the colour space %q", ErrUnsupported, h.Space)
	}
	return s, nil
}

// Linear is one colour of the shaper's channels, each 0..1, as linear
// sRGB.
func (s *Shaper) Linear(c []float32) [3]float32 {
	if s.Channels == 1 {
		v := s.TRC[0].At(c[0])
		return [3]float32{v, v, v}
	}
	return s.M.Apply([3]float32{s.TRC[0].At(c[0]), s.TRC[1].At(c[1]), s.TRC[2].At(c[2])})
}
