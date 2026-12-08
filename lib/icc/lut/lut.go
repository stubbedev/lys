// Package lut converts colours to sRGB by any colour profile (ISO
// 15076-1) of the kinds pictures embed: the perceptual A-to-B table of
// an RGB, grey, CMY or CMYK device (lut8, lut16 or lutAtoB, to an XYZ
// or Lab connection space), or else its matrix and curves.
//
// It parses untrusted tables: only the confined helper links it, never
// a long-running process, which converts by package icc's matrix/TRC
// profiles alone.
package lut

import (
	"fmt"

	"github.com/stubbedev/lys/lib/icc/internal/iccfile"
)

// ErrUnsupported is a profile this package does not convert by,
// ErrDamaged one whose bytes do not hold what they say.
const (
	ErrUnsupported = iccfile.ErrUnsupported
	ErrDamaged     = iccfile.ErrDamaged
)

// Transform converts the colours of a profile's device to sRGB.
type Transform struct {
	channels int
	shaper   *iccfile.Shaper
	stages   []stage
	pcs      encoding
}

// stage is one step of an A-to-B table, from the values of one stage to
// the next, each 0..1.
type stage interface {
	apply(in, out []float32)
	outputs() int
}

// encoding is how a table's last stage encodes the connection space.
type encoding int

const (
	xyzEncoding encoding = iota
	labLegacy
	labV4
)

// deviceChannels is how many channels a device of colour space space
// takes, false for a space not converted from.
func deviceChannels(space string) (int, bool) {
	switch space {
	case "GRAY":
		return 1, true
	case "RGB ", "CMY ":
		return 3, true
	case "CMYK":
		return 4, true
	}
	return 0, false
}

// Parse reads a profile, converting by its perceptual table (A2B0)
// where it has one, else by its matrix and curves.
func Parse(data []byte) (*Transform, error) {
	h, tags, err := iccfile.Read(data)
	if err != nil {
		return nil, err
	}
	n, ok := deviceChannels(h.Space)
	if !ok {
		return nil, fmt.Errorf("%w: the colour space %q", ErrUnsupported, h.Space)
	}
	if h.PCS != "XYZ " && h.PCS != "Lab " {
		return nil, fmt.Errorf("%w: the connection space %q", ErrDamaged, h.PCS)
	}
	table, ok := tags["A2B0"]
	if !ok {
		s, err := iccfile.ReadShaper(h, tags)
		if err != nil {
			return nil, err
		}
		return &Transform{channels: s.Channels, shaper: &s}, nil
	}
	t, err := readTable(table, n, h.PCS == "Lab ")
	if err != nil {
		return nil, fmt.Errorf("its A2B0: %w", err)
	}
	return t, nil
}

// Channels is how many channels the transform takes.
func (t *Transform) Channels() int { return t.channels }

// maxStageWidth bounds the values passed between stages.
const maxStageWidth = 4

// ToSRGB converts one colour of the device's channels, each 0..1, to
// sRGB, each 0..1.
func (t *Transform) ToSRGB(c []float32) (r, g, b float32) {
	var in [maxStageWidth]float32
	for i := range t.channels {
		in[i] = iccfile.Clamp01(c[i])
	}
	l := t.linear(in, t.stages)
	return iccfile.EncodeSRGB(l[0]), iccfile.EncodeSRGB(l[1]), iccfile.EncodeSRGB(l[2])
}

// linear is the device colour in, run through stages, as linear sRGB.
func (t *Transform) linear(in [maxStageWidth]float32, stages []stage) [3]float32 {
	if t.shaper != nil {
		return t.shaper.Linear(in[:t.channels])
	}
	var out [maxStageWidth]float32
	v := in[:t.channels]
	for _, s := range stages {
		o := out[:s.outputs()]
		s.apply(v, o)
		copy(in[:], o)
		v = in[:len(o)]
	}
	return iccfile.XYZD50ToSRGB.Apply(t.pcs.xyz([3]float32{v[0], v[1], v[2]}))
}

// Converter converts eight-bit colours by a transform, its first curves
// looked up by byte and sRGB's encoding by table.
type Converter struct {
	t      *Transform
	first  [maxStageWidth][256]float32
	stages []stage
}

// Converter is the transform's eight-bit converter.
func (t *Transform) Converter() *Converter {
	c := &Converter{t: t, stages: t.stages}
	var first curves
	if len(t.stages) > 0 {
		first, _ = t.stages[0].(curves)
	}
	if first != nil {
		c.stages = t.stages[1:]
	}
	for k := range t.channels {
		for v := range 256 {
			x := float32(float32(v) / 255)
			if first != nil {
				x = first[k](x)
			}
			c.first[k][v] = x
		}
	}
	return c
}

// RGB converts one eight-bit colour of the device's channels, its first
// Channels values.
func (c *Converter) RGB(dev [4]uint8) (r, g, b uint8) {
	var in [maxStageWidth]float32
	for k := range c.t.channels {
		in[k] = c.first[k][dev[k]]
	}
	l := c.t.linear(in, c.stages)
	return iccfile.EncodeByte(l[0]), iccfile.EncodeByte(l[1]), iccfile.EncodeByte(l[2])
}

// d50 is the connection space's white.
var d50 = [3]float32{0.9642, 1, 0.8249}

// xyz is the connection space's colour that values encode.
func (e encoding) xyz(v [3]float32) [3]float32 {
	if e == xyzEncoding {
		const scale = 65535.0 / 32768
		return [3]float32{float32(v[0] * scale), float32(v[1] * scale), float32(v[2] * scale)}
	}
	var l, a, b float32
	if e == labLegacy {
		const scale = 65535.0 / 65280
		l = float32(float32(v[0]*scale) * 100)
		a = float32(float32(v[1]*scale)*255) - 128
		b = float32(float32(v[2]*scale)*255) - 128
	} else {
		l = float32(v[0] * 100)
		a = float32(v[1]*255) - 128
		b = float32(v[2]*255) - 128
	}
	fy := float32((l + 16) / 116)
	fx := fy + float32(a/500)
	fz := fy - float32(b/200)
	return [3]float32{float32(d50[0] * labInverse(fx)), labInverse(fy), float32(d50[2] * labInverse(fz))}
}

// labInverse is the inverse of CIELAB's compression of a ratio to white.
func labInverse(f float32) float32 {
	const delta = 6.0 / 29
	if f > delta {
		return float32(float32(f*f) * f)
	}
	return float32(float32(3*delta*delta) * (f - 4.0/29))
}
