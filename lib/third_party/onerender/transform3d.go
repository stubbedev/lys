package onerender

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// mat4 is a 4x4 transform in the order CSS lists matrix3d(): element [4*c+r]
// is row r of column c, and a point is a column vector multiplied from the
// left. Read as a row-major matrix it is the row-vector form a
// [Matrix3D] holds.
type mat4 [16]float64

var identity4 = mat4{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

// mul returns m*n: n applies first.
func (m mat4) mul(n mat4) mat4 {
	var o mat4
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			s := 0.0
			for k := 0; k < 4; k++ {
				s += float64(m[4*k+r] * n[4*c+k])
			}
			o[4*c+r] = s
		}
	}
	return o
}

func translate4(x, y, z float64) mat4 {
	m := identity4
	m[12], m[13], m[14] = x, y, z
	return m
}

// point maps (x, y, 0) and returns the projected x and y; ok is false when
// the point goes behind the viewer (w <= 0).
func (m mat4) point(x, y float64) (px, py float64, ok bool) {
	w := float64(m[3]*x) + float64(m[7]*y) + m[15]
	if !(w > 1e-9) {
		return 0, 0, false
	}
	return (float64(m[0]*x) + float64(m[4]*y) + m[12]) / w, (float64(m[1]*x) + float64(m[5]*y) + m[13]) / w, true
}

// point3 maps a point with a depth through m and divides by w, keeping the
// mapped depth.
func (m mat4) point3(x, y, z float64) (px, py, pz float64, ok bool) {
	w := float64(m[3]*x) + float64(m[7]*y) + float64(m[11]*z) + m[15]
	if !(w > 1e-9) {
		return 0, 0, 0, false
	}
	return (float64(m[0]*x) + float64(m[4]*y) + float64(m[8]*z) + m[12]) / w,
		(float64(m[1]*x) + float64(m[5]*y) + float64(m[9]*z) + m[13]) / w,
		(float64(m[2]*x) + float64(m[6]*y) + float64(m[10]*z) + m[14]) / w, true
}

// flat returns the 2D matrix equivalent to m for points in the z = 0 plane
// when m has no perspective part (the w row is constant).
func (m mat4) flat() (affine, bool) {
	if m[3] != 0 || m[7] != 0 || !(m[15] > 1e-9) {
		return identityAffine, false
	}
	w := m[15]
	return affine{m[0] / w, m[1] / w, m[4] / w, m[5] / w, m[12] / w, m[13] / w}, true
}

func rotate4(x, y, z, a float64) mat4 {
	n := math.Sqrt(float64(x*x) + float64(y*y) + float64(z*z))
	if n == 0 {
		return identity4
	}
	x, y, z = x/n, y/n, z/n
	s, c := gomath.Sincos(a)
	t := 1 - c
	// CSS Transforms 2 section 15.2 (the rotation about an arbitrary axis)
	return mat4{
		c + float64(x*x*t), float64(y*x*t) + float64(z*s), float64(z*x*t) - float64(y*s), 0,
		float64(x*y*t) - float64(z*s), c + float64(y*y*t), float64(z*y*t) + float64(x*s), 0,
		float64(x*z*t) + float64(y*s), float64(y*z*t) - float64(x*s), c + float64(z*z*t), 0,
		0, 0, 0, 1,
	}
}

// parseTransform4 reads a computed transform list into a 4x4 matrix with the
// 3D functions kept (CSS Transforms 2 sections 13 to 15). w and h resolve
// percentages in translate().
func parseTransform4(s string, w, h float64) (mat4, bool) {
	m := identity4
	s = trimSpace(s)
	if s == "" || s == "none" {
		return m, true
	}
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == ',') {
			i++
		}
		if i >= len(s) {
			break
		}
		j := i
		for j < len(s) && s[j] != '(' {
			j++
		}
		if j >= len(s) {
			return m, false
		}
		name := asciiLower(s[i:j])
		depth, k := 0, j
		for ; k < len(s); k++ {
			if s[k] == '(' {
				depth++
			} else if s[k] == ')' {
				depth--
				if depth == 0 {
					break
				}
			}
		}
		if k >= len(s) {
			return m, false
		}
		f, ok := transformFunc4(name, splitArgs(s[j+1:k]), w, h)
		if !ok {
			return m, false
		}
		m = m.mul(f)
		i = k + 1
	}
	return m, true
}

func transformFunc4(name string, a []string, w, h float64) (mat4, bool) {
	num := func(i int, def float64) float64 {
		if i >= len(a) {
			return def
		}
		v, ok := scaleFactor(a[i])
		if !ok {
			return def
		}
		return v
	}
	lenOf := func(i int, basis float64) float64 {
		if i >= len(a) {
			return 0
		}
		l, ok := ParseLength(a[i])
		if !ok || !l.IsLengthPercentage() {
			return 0
		}
		return l.Resolve(basis)
	}
	angle := func(i int) (float64, bool) {
		if i >= len(a) {
			return 0, false
		}
		return angleOf(a[i])
	}
	switch name {
	case "translate":
		return translate4(lenOf(0, w), lenOf(1, h), 0), true
	case "translate3d":
		return translate4(lenOf(0, w), lenOf(1, h), lenOf(2, 0)), true
	case "translatex":
		return translate4(lenOf(0, w), 0, 0), true
	case "translatey":
		return translate4(0, lenOf(0, h), 0), true
	case "translatez":
		return translate4(0, 0, lenOf(0, 0)), true
	case "scale":
		sx := num(0, 1)
		m := identity4
		m[0], m[5] = sx, num(1, sx)
		return m, true
	case "scale3d":
		m := identity4
		m[0], m[5], m[10] = num(0, 1), num(1, 1), num(2, 1)
		return m, true
	case "scalex":
		m := identity4
		m[0] = num(0, 1)
		return m, true
	case "scaley":
		m := identity4
		m[5] = num(0, 1)
		return m, true
	case "scalez":
		m := identity4
		m[10] = num(0, 1)
		return m, true
	case "rotate", "rotatez":
		r, ok := angle(0)
		return rotate4(0, 0, 1, r), ok
	case "rotatex":
		r, ok := angle(0)
		return rotate4(1, 0, 0, r), ok
	case "rotatey":
		r, ok := angle(0)
		return rotate4(0, 1, 0, r), ok
	case "rotate3d":
		r, ok := angle(3)
		return rotate4(num(0, 0), num(1, 0), num(2, 0), r), ok
	case "skew", "skewx", "skewy":
		m := identity4
		ax, ok := angle(0)
		if name == "skewy" {
			m[1] = gomath.Tan(ax)
			return m, ok
		}
		m[4] = gomath.Tan(ax)
		if name == "skew" && len(a) > 1 {
			ay, ok2 := angle(1)
			m[1] = gomath.Tan(ay)
			ok = ok && ok2
		}
		return m, ok
	case "matrix":
		if len(a) != 6 {
			return identity4, false
		}
		v := [6]float64{}
		for i := range v {
			f, err := strconv.ParseFloat(a[i], 64)
			if err != nil {
				return identity4, false
			}
			v[i] = f
		}
		m := identity4
		m[0], m[1], m[4], m[5], m[12], m[13] = v[0], v[1], v[2], v[3], v[4], v[5]
		return m, true
	case "matrix3d":
		if len(a) != 16 {
			return identity4, false
		}
		var m mat4
		for i := range m {
			f, err := strconv.ParseFloat(a[i], 64)
			if err != nil {
				return identity4, false
			}
			m[i] = f
		}
		return m, true
	case "perspective":
		m := identity4
		if len(a) > 0 && a[0] != "none" {
			// CSS Transforms 2 section 13: a depth below 1px is used as 1px.
			if d := lenOf(0, 0); d >= 0 {
				m[11] = -1 / math.Max(d, 1)
			}
		}
		return m, true
	}
	return identity4, false
}

// uses3D reports whether a computed transform list holds a function that
// leaves the plane or a perspective.
func uses3D(s string) bool {
	s = asciiLower(s)
	for _, k := range []string{"perspective", "rotatex", "rotatey", "rotate3d", "translatez", "translate3d", "scale3d", "scalez", "matrix3d"} {
		if indexOf(s, k) >= 0 {
			return true
		}
	}
	return false
}

// boxMatrix is the full matrix of a box's transform about its
// transform-origin for a border box at (x, y), with the perspective of its
// parent element folded in (CSS Transforms 2 section 13: perspective applies
// to the children of the element that sets it, about perspective-origin).
func boxMatrix(f *Fragment, x, y float64) (mat4, bool) {
	st := f.Box.Style
	rx, ry, rw, rh := 0.0, 0.0, f.W, f.H
	switch st.Paint.TransformBox {
	case AreaContent:
		rx, ry, rw, rh = f.padL, f.padT, f.contW, f.contH
	case AreaPadding:
		l, t := borderUsed(st, EdgeLeft), borderUsed(st, EdgeTop)
		rx, ry, rw, rh = l, t, f.W-l-borderUsed(st, EdgeRight), f.H-t-borderUsed(st, EdgeBottom)
	}
	m, ok := parseTransform4(motionResolve(f, st, rx, ry, rw, rh), rw, rh)
	if !ok {
		return identity4, false
	}
	ox := x + rx + st.TransformOrigin[0].Resolve(rw)
	oy := y + ry + st.TransformOrigin[1].Resolve(rh)
	oz := st.TransformOriginZ
	full := translate4(ox, oy, oz).mul(m).mul(translate4(-ox, -oy, -oz))
	if p := perspectiveParent(f); p != nil {
		if d := p.Box.Style.Paint.Perspective; d > 0 {
			po := p.Box.Style.Paint.PerspectiveOrigin
			px := x - f.X + po[0].Resolve(p.W)
			py := y - f.Y + po[1].Resolve(p.H)
			pm := identity4
			pm[11] = -1 / d
			full = translate4(px, py, 0).mul(pm).mul(translate4(-px, -py, 0)).mul(full)
		}
	}
	return full, true
}

// perspectiveParent returns the fragment whose perspective applies to f: the
// one of its parent element, which a positioned box does not take from its
// containing block (CSS Transforms 2 section 13: perspective affects the
// element's children). It is nil when f has no such parent.
func perspectiveParent(f *Fragment) *Fragment {
	p := f.parent
	if p == nil || p.Box == nil || p.Kind != FragBox {
		return nil
	}
	if p.Box.Style.Paint.Perspective <= 0 {
		return nil
	}
	if f.Box != nil && (f.Box.Style.Position == PositionAbsolute || f.Box.Style.Position == PositionFixed) {
		a := f.Box.Parent
		for a != nil && a.Node == NoNode {
			a = a.Parent
		}
		if a != nil && a != p.Box {
			return nil
		}
	}
	return p
}

// backFacing reports whether the border box shows its back under m: its
// corners, projected, run against the usual winding (CSS Transforms 2
// section 12, backface-visibility).
func backFacing(m mat4, x, y, w, h float64) bool {
	x0, y0, ok0 := m.point(x, y)
	x1, y1, ok1 := m.point(x+w, y)
	x2, y2, ok2 := m.point(x, y+h)
	if !ok0 || !ok1 || !ok2 {
		return false
	}
	return float64((x1-x0)*(y2-y0))-float64((x2-x0)*(y1-y0)) < 0
}
