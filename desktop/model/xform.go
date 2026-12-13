package model

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// xform is an affine transform: a 4x4 matrix, row by row, acting on
// column vectors.
type xform [16]float64

// identity moves nothing.
var identity = xform{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

// transposed is the matrix whose 16 values a file lists column by
// column (glTF), or row by row for row vectors (USD): the same order.
func transposed(v [16]float64) xform {
	var x xform
	for r := range 4 {
		for c := range 4 {
			x[r*4+c] = v[c*4+r]
		}
	}
	return x
}

// mul is a after b: b applied first.
func (a xform) mul(b xform) xform {
	var x xform
	for r := range 4 {
		for c := range 4 {
			var s float64
			for k := range 4 {
				s += float64(a[r*4+k] * b[k*4+c])
			}
			x[r*4+c] = s
		}
	}
	return x
}

func (a xform) point(p vec3) vec3 {
	return vec3{
		float64(a[0]*p[0]) + float64(a[1]*p[1]) + float64(a[2]*p[2]) + a[3],
		float64(a[4]*p[0]) + float64(a[5]*p[1]) + float64(a[6]*p[2]) + a[7],
		float64(a[8]*p[0]) + float64(a[9]*p[1]) + float64(a[10]*p[2]) + a[11],
	}
}

// normal is the direction n, normal to a surface, normal to it once the
// surface is moved: n by the matrix's cofactors, the inverse transposed
// but for its scale, turned back where the matrix mirrors.
func (a xform) normal(n vec3) vec3 {
	if n == (vec3{}) {
		return n
	}
	c := [9]float64{
		float64(a[5]*a[10]) - float64(a[6]*a[9]), float64(a[6]*a[8]) - float64(a[4]*a[10]), float64(a[4]*a[9]) - float64(a[5]*a[8]),
		float64(a[2]*a[9]) - float64(a[1]*a[10]), float64(a[0]*a[10]) - float64(a[2]*a[8]), float64(a[1]*a[8]) - float64(a[0]*a[9]),
		float64(a[1]*a[6]) - float64(a[2]*a[5]), float64(a[2]*a[4]) - float64(a[0]*a[6]), float64(a[0]*a[5]) - float64(a[1]*a[4]),
	}
	det := float64(a[0]*c[0]) + float64(a[1]*c[1]) + float64(a[2]*c[2])
	out := vec3{
		float64(c[0]*n[0]) + float64(c[1]*n[1]) + float64(c[2]*n[2]),
		float64(c[3]*n[0]) + float64(c[4]*n[1]) + float64(c[5]*n[2]),
		float64(c[6]*n[0]) + float64(c[7]*n[1]) + float64(c[8]*n[2]),
	}
	if det < 0 {
		out = out.scale(-1)
	}
	return out.normalized()
}

// finite reports every value of the matrix finite.
func (a xform) finite() bool {
	for _, v := range a {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

func translation(t vec3) xform {
	return xform{1, 0, 0, t[0], 0, 1, 0, t[1], 0, 0, 1, t[2], 0, 0, 0, 1}
}

func scaling(s vec3) xform {
	return xform{s[0], 0, 0, 0, 0, s[1], 0, 0, 0, 0, s[2], 0, 0, 0, 0, 1}
}

// rotation turns by the unit quaternion x, y, z, w.
func rotation(x, y, z, w float64) xform {
	return xform{
		1 - float64(2*(float64(y*y)+float64(z*z))), 2 * (float64(x*y) - float64(z*w)), 2 * (float64(x*z) + float64(y*w)), 0,
		2 * (float64(x*y) + float64(z*w)), 1 - float64(2*(float64(x*x)+float64(z*z))), 2 * (float64(y*z) - float64(x*w)), 0,
		2 * (float64(x*z) - float64(y*w)), 2 * (float64(y*z) + float64(x*w)), 1 - float64(2*(float64(x*x)+float64(y*y))), 0,
		0, 0, 0, 1,
	}
}

// turn turns by degrees about the axis 0 (X), 1 (Y) or 2 (Z).
func turn(axis int, degrees float64) xform {
	s, c := gomath.Sincos(degrees * math.Pi / 180)
	switch axis {
	case 0:
		return xform{1, 0, 0, 0, 0, c, -s, 0, 0, s, c, 0, 0, 0, 0, 1}
	case 1:
		return xform{c, 0, s, 0, 0, 1, 0, 0, -s, 0, c, 0, 0, 0, 0, 1}
	}
	return xform{c, -s, 0, 0, s, c, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
}

// inverse is the matrix undoing a, false for one that cannot be undone.
func (a xform) inverse() (xform, bool) {
	var inv xform
	inv[0] = float64(a[5]*a[10]*a[15]) - float64(a[5]*a[11]*a[14]) - float64(a[9]*a[6]*a[15]) + float64(a[9]*a[7]*a[14]) + float64(a[13]*a[6]*a[11]) - float64(a[13]*a[7]*a[10])
	inv[4] = float64(-a[4]*a[10]*a[15]) + float64(a[4]*a[11]*a[14]) + float64(a[8]*a[6]*a[15]) - float64(a[8]*a[7]*a[14]) - float64(a[12]*a[6]*a[11]) + float64(a[12]*a[7]*a[10])
	inv[8] = float64(a[4]*a[9]*a[15]) - float64(a[4]*a[11]*a[13]) - float64(a[8]*a[5]*a[15]) + float64(a[8]*a[7]*a[13]) + float64(a[12]*a[5]*a[11]) - float64(a[12]*a[7]*a[9])
	inv[12] = float64(-a[4]*a[9]*a[14]) + float64(a[4]*a[10]*a[13]) + float64(a[8]*a[5]*a[14]) - float64(a[8]*a[6]*a[13]) - float64(a[12]*a[5]*a[10]) + float64(a[12]*a[6]*a[9])
	inv[1] = float64(-a[1]*a[10]*a[15]) + float64(a[1]*a[11]*a[14]) + float64(a[9]*a[2]*a[15]) - float64(a[9]*a[3]*a[14]) - float64(a[13]*a[2]*a[11]) + float64(a[13]*a[3]*a[10])
	inv[5] = float64(a[0]*a[10]*a[15]) - float64(a[0]*a[11]*a[14]) - float64(a[8]*a[2]*a[15]) + float64(a[8]*a[3]*a[14]) + float64(a[12]*a[2]*a[11]) - float64(a[12]*a[3]*a[10])
	inv[9] = float64(-a[0]*a[9]*a[15]) + float64(a[0]*a[11]*a[13]) + float64(a[8]*a[1]*a[15]) - float64(a[8]*a[3]*a[13]) - float64(a[12]*a[1]*a[11]) + float64(a[12]*a[3]*a[9])
	inv[13] = float64(a[0]*a[9]*a[14]) - float64(a[0]*a[10]*a[13]) - float64(a[8]*a[1]*a[14]) + float64(a[8]*a[2]*a[13]) + float64(a[12]*a[1]*a[10]) - float64(a[12]*a[2]*a[9])
	inv[2] = float64(a[1]*a[6]*a[15]) - float64(a[1]*a[7]*a[14]) - float64(a[5]*a[2]*a[15]) + float64(a[5]*a[3]*a[14]) + float64(a[13]*a[2]*a[7]) - float64(a[13]*a[3]*a[6])
	inv[6] = float64(-a[0]*a[6]*a[15]) + float64(a[0]*a[7]*a[14]) + float64(a[4]*a[2]*a[15]) - float64(a[4]*a[3]*a[14]) - float64(a[12]*a[2]*a[7]) + float64(a[12]*a[3]*a[6])
	inv[10] = float64(a[0]*a[5]*a[15]) - float64(a[0]*a[7]*a[13]) - float64(a[4]*a[1]*a[15]) + float64(a[4]*a[3]*a[13]) + float64(a[12]*a[1]*a[7]) - float64(a[12]*a[3]*a[5])
	inv[14] = float64(-a[0]*a[5]*a[14]) + float64(a[0]*a[6]*a[13]) + float64(a[4]*a[1]*a[14]) - float64(a[4]*a[2]*a[13]) - float64(a[12]*a[1]*a[6]) + float64(a[12]*a[2]*a[5])
	inv[3] = float64(-a[1]*a[6]*a[11]) + float64(a[1]*a[7]*a[10]) + float64(a[5]*a[2]*a[11]) - float64(a[5]*a[3]*a[10]) - float64(a[9]*a[2]*a[7]) + float64(a[9]*a[3]*a[6])
	inv[7] = float64(a[0]*a[6]*a[11]) - float64(a[0]*a[7]*a[10]) - float64(a[4]*a[2]*a[11]) + float64(a[4]*a[3]*a[10]) + float64(a[8]*a[2]*a[7]) - float64(a[8]*a[3]*a[6])
	inv[11] = float64(-a[0]*a[5]*a[11]) + float64(a[0]*a[7]*a[9]) + float64(a[4]*a[1]*a[11]) - float64(a[4]*a[3]*a[9]) - float64(a[8]*a[1]*a[7]) + float64(a[8]*a[3]*a[5])
	inv[15] = float64(a[0]*a[5]*a[10]) - float64(a[0]*a[6]*a[9]) - float64(a[4]*a[1]*a[10]) + float64(a[4]*a[2]*a[9]) + float64(a[8]*a[1]*a[6]) - float64(a[8]*a[2]*a[5])
	det := float64(a[0]*inv[0]) + float64(a[1]*inv[4]) + float64(a[2]*inv[8]) + float64(a[3]*inv[12])
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return xform{}, false
	}
	for i := range inv {
		inv[i] /= det
	}
	return inv, true
}
