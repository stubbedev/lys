package model

import (
	"fmt"
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The tessellation of a round gprim: the segments around its axis and
// the rings from pole to pole of a sphere, a capsule's ends counting
// half each.
const (
	gprimSegments = 32
	gprimRings    = 16
)

// usdGprims are the gprim types drawn, tessellated: each one's
// attributes and their USD defaults.
var usdGprims = map[string]map[string]float64{
	"Cube":     {"size": 2},
	"Sphere":   {"radius": 1},
	"Cylinder": {"radius": 1, "height": 2},
	"Cone":     {"radius": 1, "height": 2},
	"Capsule":  {"radius": 0.5, "height": 1},
}

// profilePoint is a point of a profile turned about the Z axis: its
// distance from the axis, its height, and its normal's outward and
// upward parts.
type profilePoint struct{ r, z, nr, nz float64 }

// gprim adds the gprim p, of a type usdGprims names, under the
// transform xf: tessellated about its axis (Z unless it says X or Y),
// lit smooth on its round sides and flat on its flat ones, in its
// display colour and the material bound.
func (s *usdScene) gprim(p *usdPrim, xf xform, bound string) error {
	attrs := map[string]float64{}
	for name, def := range usdGprims[p.typeName] {
		attrs[name] = def
		if prop := p.props[name]; prop != nil && prop.value.kind == usdNumbers && len(prop.value.nums) == 1 {
			attrs[name] = prop.value.nums[0]
		}
		if v := attrs[name]; !(v > 0) || math.IsInf(v, 0) {
			return fmt.Errorf("%w: a %s of %s %v", ErrDamaged, p.typeName, name, v)
		}
	}
	switch p.text("axis") {
	case "X":
		xf = xf.mul(turn(1, 90))
	case "Y":
		xf = xf.mul(turn(0, -90))
	}
	col := white
	if dc, ok := p.primvar("primvars:displayColor", 3); ok {
		col = linear(dc.vals[0], dc.vals[1], dc.vals[2])
	}
	mat := s.material(bound).index
	r, h := attrs["radius"], attrs["height"]
	switch p.typeName {
	case "Cube":
		return s.cube(xf, attrs["size"]/2, col, mat)
	case "Sphere":
		return s.lathe(xf, col, mat, hemisphere(r, 0, -1), hemisphere(r, 0, 1)[1:])
	case "Cylinder":
		return s.lathe(xf, col, mat,
			[]profilePoint{{0, -h / 2, 0, -1}, {r, -h / 2, 0, -1}},
			[]profilePoint{{r, -h / 2, 1, 0}, {r, h / 2, 1, 0}},
			[]profilePoint{{r, h / 2, 0, 1}, {0, h / 2, 0, 1}})
	case "Cone":
		l := math.Sqrt(float64(h*h) + float64(r*r))
		return s.lathe(xf, col, mat,
			[]profilePoint{{0, -h / 2, 0, -1}, {r, -h / 2, 0, -1}},
			[]profilePoint{{r, -h / 2, h / l, r / l}, {0, h / 2, h / l, r / l}})
	}
	return s.lathe(xf, col, mat, append(hemisphere(r, -h/2, -1), hemisphere(r, h/2, 1)...))
}

// hemisphere is the profile of a half sphere of radius r about the
// height z, from its equator to its pole, up (dir 1) or down (-1), in
// half gprimRings steps; down runs from the pole.
func hemisphere(r, z, dir float64) []profilePoint {
	const rings = gprimRings / 2
	out := make([]profilePoint, rings+1)
	for i := range out {
		sin, cos := gomath.Sincos(math.Pi / 2 * float64(i) / float64(rings))
		out[i] = profilePoint{r * cos, z + float64(dir*r*sin), cos, dir * sin}
	}
	if dir < 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// lathe adds the surfaces the profiles make turned about the Z axis in
// gprimSegments segments, each profile its own surface, its normals as
// it gives them.
func (s *usdScene) lathe(xf xform, col rgb, mat uint32, profiles ...[]profilePoint) error {
	m := &s.r.m
	for _, prof := range profiles {
		rows := make([][]uint32, len(prof))
		for i, pt := range prof {
			rows[i] = make([]uint32, gprimSegments+1)
			for j := range gprimSegments + 1 {
				sin, cos := gomath.Sincos(2 * math.Pi * float64(j%gprimSegments) / gprimSegments)
				v, err := m.vertex(xf, attribs{pos: vec3{pt.r * cos, pt.r * sin, pt.z}, normal: vec3{pt.nr * cos, pt.nr * sin, pt.nz}, color: col})
				if err != nil {
					return err
				}
				rows[i][j] = v
			}
		}
		for i := 1; i < len(rows); i++ {
			for j := range gprimSegments {
				if err := m.polygon([]uint32{rows[i-1][j], rows[i-1][j+1], rows[i][j+1], rows[i][j]}, mat); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// cube adds a cube of half side half, its faces lit flat.
func (s *usdScene) cube(xf xform, half float64, col rgb, mat uint32) error {
	m := &s.r.m
	for _, f := range cubeFaces {
		var vs []uint32
		for _, i := range f {
			c := cubeCorners[i]
			v, err := m.vertex(xf, attribs{pos: c.scale(half), color: col})
			if err != nil {
				return err
			}
			vs = append(vs, v)
		}
		if err := m.polygon(vs, mat); err != nil {
			return err
		}
	}
	return nil
}

// cubeCorners are a cube's corners about the origin, of half side 1,
// and cubeFaces its faces, each four corners counter-clockwise from
// outside.
var (
	cubeCorners = [8]vec3{{-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1}, {-1, -1, 1}, {1, -1, 1}, {1, 1, 1}, {-1, 1, 1}}
	cubeFaces   = [6][4]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {3, 7, 6, 2}, {0, 4, 7, 3}, {1, 2, 6, 5}}
)
