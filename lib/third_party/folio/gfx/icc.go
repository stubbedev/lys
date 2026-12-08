package gfx

import (
	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/icc/lut"
)

// ICC is what an embedded profile says about the numbers of a color
// space: lys's icc package reads a matrix/TRC profile, its icc/lut
// package one of tables (folio runs only in the confined helper).
type ICC struct {
	p profile
}

// profile is a profile's conversion to sRGB.
type profile interface {
	Channels() int
	ToSRGB(c []float32) (r, g, b float32)
}

// Components is how many channels the profile takes.
func (p *ICC) Components() int { return p.p.Channels() }

// ParseICC reads a profile, and returns nil for one this cannot use or
// one whose transform is the one sRGB already is.
func ParseICC(data []byte) *ICC {
	if p, err := icc.Parse(data); err == nil {
		if p.Identity() {
			return nil
		}
		return &ICC{p}
	}
	t, err := lut.Parse(data)
	if err != nil {
		return nil
	}
	return &ICC{t}
}

// ToRGB converts one color to sRGB.
func (p *ICC) ToRGB(c []float32) (r, g, b float32) { return p.p.ToSRGB(c) }
