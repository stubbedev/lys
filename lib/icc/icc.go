// Package icc converts the colours of a picture or a document to sRGB
// by the colour profile (ISO 15076-1) it embeds, where a matrix and
// curves describe the profile: RGB or grey.
//
// It is the small parser lys runs on untrusted profiles in process. A
// profile of tables (lut8, lut16, A-to-B), CMYK or Lab, or one with a
// matrix and tables both (whose tables a colour management system
// converts by), is ErrUnsupported: package icc/lut converts by those,
// and only the confined helper links it.
package icc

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

// tableTags are the tags whose tables a colour management system
// converts a device's colours by, before a matrix and curves.
var tableTags = []string{"A2B0", "A2B1", "A2B2", "D2B0", "D2B1", "D2B2"}

// Profile is a matrix/TRC profile.
type Profile struct {
	s iccfile.Shaper
}

// Parse reads a profile of RGB (red, green and blue colorants and
// curves) or grey (a grey curve), its connection space XYZ, with no
// tables.
func Parse(data []byte) (*Profile, error) {
	h, tags, err := iccfile.Read(data)
	if err != nil {
		return nil, err
	}
	for _, t := range tableTags {
		if _, ok := tags[t]; ok {
			return nil, fmt.Errorf("%w: a profile of an %s table", ErrUnsupported, t)
		}
	}
	s, err := iccfile.ReadShaper(h, tags)
	if err != nil {
		return nil, err
	}
	return &Profile{s}, nil
}

// Channels is how many channels the profile takes: 3 or 1.
func (p *Profile) Channels() int { return p.s.Channels }

// Identity reports that the profile puts every colour where sRGB
// already does, as an sRGB profile, the one most files embed, does.
func (p *Profile) Identity() bool {
	const tol = 1.0 / 512
	if p.s.Channels == 3 {
		for i, want := range (iccfile.Matrix{1, 0, 0, 0, 1, 0, 0, 0, 1}) {
			if abs32(p.s.M[i]-want) > 8*tol {
				return false
			}
		}
	}
	for i := range p.s.Channels {
		for s := range 17 {
			v := float32(float32(s) / 16)
			if abs32(p.s.TRC[i].At(v)-iccfile.DecodeSRGB(v)) > tol {
				return false
			}
		}
	}
	return true
}

// ToSRGB converts one colour of the profile's channels, each 0..1, to
// sRGB: the curves make the channels linear, the matrix takes them to
// linear sRGB, and sRGB's transfer function encodes them again.
func (p *Profile) ToSRGB(c []float32) (r, g, b float32) {
	l := p.s.Linear(c)
	return iccfile.EncodeSRGB(l[0]), iccfile.EncodeSRGB(l[1]), iccfile.EncodeSRGB(l[2])
}

// Converter converts eight-bit colours of a profile to sRGB through
// tables: each channel's byte to its linear value, the matrix, then
// sRGB's encoding of the linear result.
type Converter struct {
	channels int
	linear   [3][256]float32
	m        iccfile.Matrix
}

// Converter is the profile's eight-bit converter.
func (p *Profile) Converter() *Converter {
	c := &Converter{channels: p.s.Channels, m: p.s.M}
	for k := range p.s.Channels {
		for v := range 256 {
			c.linear[k][v] = p.s.TRC[k].At(float32(float32(v) / 255))
		}
	}
	return c
}

// Channels is how many channels the converter takes: 3 or 1.
func (c *Converter) Channels() int { return c.channels }

// RGB converts one eight-bit colour; grey takes r alone.
func (c *Converter) RGB(r, g, b uint8) (uint8, uint8, uint8) {
	if c.channels == 1 {
		v := iccfile.EncodeByte(c.linear[0][r])
		return v, v, v
	}
	l := c.m.Apply([3]float32{c.linear[0][r], c.linear[1][g], c.linear[2][b]})
	return iccfile.EncodeByte(l[0]), iccfile.EncodeByte(l[1]), iccfile.EncodeByte(l[2])
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
