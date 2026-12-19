package onerender

import (
	"math"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Interpolation of transforms (CSS Transforms 1 section 9, CSS Transforms 2
// sections 15 and 17): function lists that match are mixed function by
// function, the others through matrix decomposition.

// tfn is one transform function in a canonical form: translate(x, y),
// translate3d(x, y, z), scale(x, y), scale3d(x, y, z), rotate(a),
// rotate3d(x, y, z, a), skew(ax, ay), perspective(d), matrix(...). Angles are
// degrees.
type tfn struct {
	name string
	a    []lp
}

func parseTransformList(s string, u unitCtx) ([]tfn, bool) {
	s = trimSpace(s)
	if asciiLower(s) == "none" || s == "" {
		return nil, true
	}
	var out []tfn
	for _, tok := range animSplit(s, ' ') {
		open := strings.IndexByte(tok, '(')
		if open < 0 || tok[len(tok)-1] != ')' {
			return nil, false
		}
		name := tok[:open]
		raw := animSplit(tok[open+1:len(tok)-1], ',')
		f, ok := canonTransform(name, raw, u)
		if !ok {
			return nil, false
		}
		out = append(out, f)
		if len(out) > 64 {
			return nil, false
		}
	}
	return out, true
}

func canonTransform(name string, raw []string, u unitCtx) (tfn, bool) {
	ln := func(i int) (lp, bool) {
		if i >= len(raw) {
			return lp{}, true
		}
		return parseLP(raw[i], u)
	}
	num := func(i int, def float64) (float64, bool) {
		if i >= len(raw) {
			return def, true
		}
		return parseNum(raw[i])
	}
	// scale factors also take percentages and calc() numbers.
	snum := func(i int, def float64) (float64, bool) {
		if i >= len(raw) {
			return def, true
		}
		return scaleFactor(raw[i])
	}
	ang := func(i int) (float64, bool) {
		if i >= len(raw) {
			return 0, true
		}
		r, ok := angleOf(trimSpace(raw[i]))
		return r * 180 / math.Pi, ok
	}
	n := len(raw)
	switch name {
	case "translate", "translateX", "translateY", "translateZ", "translate3d":
		var x, y, z lp
		var ok bool
		switch name {
		case "translate":
			if n < 1 || n > 2 {
				return tfn{}, false
			}
			if x, ok = ln(0); !ok {
				return tfn{}, false
			}
			if y, ok = ln(1); !ok {
				return tfn{}, false
			}
			return tfn{"translate", []lp{x, y}}, true
		case "translateX":
			if x, ok = ln(0); !ok || n != 1 {
				return tfn{}, false
			}
			return tfn{"translate", []lp{x, {}}}, true
		case "translateY":
			if y, ok = ln(0); !ok || n != 1 {
				return tfn{}, false
			}
			return tfn{"translate", []lp{{}, y}}, true
		case "translateZ":
			if z, ok = ln(0); !ok || n != 1 || z.pct != 0 {
				return tfn{}, false
			}
			return tfn{"translate3d", []lp{{}, {}, z}}, true
		}
		if n != 3 {
			return tfn{}, false
		}
		var v [3]lp
		for i := range v {
			if v[i], ok = ln(i); !ok {
				return tfn{}, false
			}
		}
		if v[2].pct != 0 {
			return tfn{}, false
		}
		return tfn{"translate3d", v[:]}, true
	case "scale", "scaleX", "scaleY", "scaleZ", "scale3d":
		switch name {
		case "scale":
			x, ok := snum(0, 1)
			if !ok || n < 1 || n > 2 {
				return tfn{}, false
			}
			y, ok := snum(1, x)
			if !ok {
				return tfn{}, false
			}
			return tfn{"scale", []lp{{px: x}, {px: y}}}, true
		case "scaleX", "scaleY", "scaleZ":
			x, ok := snum(0, 1)
			if !ok || n != 1 {
				return tfn{}, false
			}
			switch name {
			case "scaleX":
				return tfn{"scale", []lp{{px: x}, {px: 1}}}, true
			case "scaleY":
				return tfn{"scale", []lp{{px: 1}, {px: x}}}, true
			}
			return tfn{"scale3d", []lp{{px: 1}, {px: 1}, {px: x}}}, true
		}
		if n != 3 {
			return tfn{}, false
		}
		var v [3]lp
		for i := range v {
			x, ok := snum(i, 1)
			if !ok {
				return tfn{}, false
			}
			v[i] = lp{px: x}
		}
		return tfn{"scale3d", v[:]}, true
	case "rotate", "rotateZ":
		a, ok := ang(0)
		if !ok || n != 1 {
			return tfn{}, false
		}
		return tfn{"rotate", []lp{{px: a}}}, true
	case "rotateX", "rotateY":
		a, ok := ang(0)
		if !ok || n != 1 {
			return tfn{}, false
		}
		x, y := 1.0, 0.0
		if name == "rotateY" {
			x, y = 0, 1
		}
		return tfn{"rotate3d", []lp{{px: x}, {px: y}, {px: 0}, {px: a}}}, true
	case "rotate3d":
		if n != 4 {
			return tfn{}, false
		}
		var v [4]lp
		for i := 0; i < 3; i++ {
			x, ok := num(i, 0)
			if !ok {
				return tfn{}, false
			}
			v[i] = lp{px: x}
		}
		a, ok := ang(3)
		if !ok {
			return tfn{}, false
		}
		v[3] = lp{px: a}
		return tfn{"rotate3d", v[:]}, true
	case "skew", "skewX", "skewY":
		a, ok := ang(0)
		if !ok {
			return tfn{}, false
		}
		var b float64
		if name == "skew" && n == 2 {
			if b, ok = ang(1); !ok {
				return tfn{}, false
			}
		}
		switch name {
		case "skewY":
			return tfn{"skew", []lp{{}, {px: a}}}, true
		case "skewX":
			return tfn{"skew", []lp{{px: a}, {}}}, true
		}
		return tfn{"skew", []lp{{px: a}, {px: b}}}, true
	case "perspective":
		d, ok := ln(0)
		if !ok || n != 1 || d.pct != 0 {
			return tfn{}, false
		}
		return tfn{"perspective", []lp{d}}, true
	case "matrix":
		if n != 6 {
			return tfn{}, false
		}
		v := make([]lp, 6)
		for i := range v {
			x, ok := num(i, 0)
			if !ok {
				return tfn{}, false
			}
			v[i] = lp{px: x}
		}
		return tfn{"matrix", v}, true
	case "matrix3d":
		if n != 16 {
			return tfn{}, false
		}
		v := make([]lp, 16)
		for i := range v {
			x, ok := num(i, 0)
			if !ok {
				return tfn{}, false
			}
			v[i] = lp{px: x}
		}
		return tfn{"matrix3d", v}, true
	}
	return tfn{}, false
}

func (f tfn) String() string {
	parts := make([]string, len(f.a))
	for i, a := range f.a {
		switch {
		case f.name == "rotate" || f.name == "rotate3d" && i == 3 || f.name == "skew":
			parts[i] = fmtNum(a.px) + "deg"
		case f.name == "scale" || f.name == "scale3d" || f.name == "matrix" || f.name == "matrix3d" || f.name == "rotate3d":
			parts[i] = fmtNum(a.px)
		default:
			parts[i] = a.String()
		}
	}
	return f.name + "(" + strings.Join(parts, ", ") + ")"
}

func transformListText(l []tfn) string {
	if len(l) == 0 {
		return "none"
	}
	parts := make([]string, len(l))
	for i, f := range l {
		parts[i] = f.String()
	}
	return strings.Join(parts, " ")
}

// tfIdentity is the function of the same kind that does nothing.
func tfIdentity(f tfn) (tfn, bool) {
	z := make([]lp, len(f.a))
	switch f.name {
	case "translate", "translate3d", "rotate", "skew":
	case "scale", "scale3d":
		for i := range z {
			z[i] = lp{px: 1}
		}
	case "rotate3d":
		copy(z, f.a)
		z[3] = lp{}
	default:
		return tfn{}, false
	}
	return tfn{f.name, z}, true
}

func mixTransforms(a, b string, t float64, c animCtx) (string, bool) {
	la, ok1 := parseTransformList(a, c.u)
	lb, ok2 := parseTransformList(b, c.u)
	if !ok1 || !ok2 {
		return "", false
	}
	if r, ok := mixTfLists(la, lb, t); ok {
		return transformListText(r), true
	}
	// Anything else goes through matrices, which cannot hold percentages.
	if strings.Contains(a, "%") || strings.Contains(b, "%") {
		return "", false
	}
	ma, ok1 := parseTransform4(transformListText(la), 0, 0)
	mb, ok2 := parseTransform4(transformListText(lb), 0, 0)
	if !ok1 || !ok2 {
		return "", false
	}
	return mixMatrices(ma, mb, t)
}

func mixTfLists(la, lb []tfn, t float64) ([]tfn, bool) {
	n := len(la)
	if len(lb) > n {
		n = len(lb)
	}
	out := make([]tfn, n)
	for i := 0; i < n; i++ {
		var x, y tfn
		var ok bool
		switch {
		case i < len(la) && i < len(lb):
			x, y = la[i], lb[i]
		case i < len(la):
			x = la[i]
			if y, ok = tfIdentity(x); !ok {
				return nil, false
			}
		default:
			y = lb[i]
			if x, ok = tfIdentity(y); !ok {
				return nil, false
			}
		}
		if x.name != y.name || len(x.a) != len(y.a) {
			return nil, false
		}
		switch x.name {
		case "matrix", "matrix3d", "perspective":
			return nil, false
		case "rotate3d":
			for k := 0; k < 3; k++ {
				if x.a[k].px != y.a[k].px {
					// Axes that differ need quaternion mixing: use matrices.
					if !(x.a[3].px == 0 || y.a[3].px == 0) {
						return nil, false
					}
				}
			}
		}
		r := tfn{x.name, make([]lp, len(x.a))}
		for k := range x.a {
			r.a[k] = mixLP(x.a[k], y.a[k], t)
		}
		if x.name == "rotate3d" {
			// A zero angle takes the other side's axis.
			ax := x.a
			if x.a[3].px == 0 && y.a[3].px != 0 {
				ax = y.a
			}
			for k := 0; k < 3; k++ {
				r.a[k] = ax[k]
			}
		}
		out[i] = r
	}
	return out, true
}

// ---- matrix decomposition ----

type decomposed struct {
	persp [4]float64
	trans [3]float64
	scale [3]float64
	skew  [3]float64 // xy, xz, yz
	quat  [4]float64 // x, y, z, w
}

type m44 [4][4]float64 // m[col][row]

func toM44(m mat4) m44 {
	var r m44
	for c := 0; c < 4; c++ {
		for k := 0; k < 4; k++ {
			r[c][k] = m[4*c+k]
		}
	}
	return r
}

func fromM44(m m44) mat4 {
	var r mat4
	for c := 0; c < 4; c++ {
		for k := 0; k < 4; k++ {
			r[4*c+k] = m[c][k]
		}
	}
	return r
}

func vlen(v [3]float64) float64 {
	return math.Sqrt(float64(v[0]*v[0]) + float64(v[1]*v[1]) + float64(v[2]*v[2]))
}
func vdot(a, b [3]float64) float64 {
	return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2])
}
func vnorm(v [3]float64) [3]float64 {
	l := vlen(v)
	if l == 0 {
		return v
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}
func vcomb(a [3]float64, k float64, b [3]float64) [3]float64 {
	return [3]float64{a[0] - float64(k*b[0]), a[1] - float64(k*b[1]), a[2] - float64(k*b[2])}
}
func vcross(a, b [3]float64) [3]float64 {
	return [3]float64{float64(a[1]*b[2]) - float64(a[2]*b[1]), float64(a[2]*b[0]) - float64(a[0]*b[2]), float64(a[0]*b[1]) - float64(a[1]*b[0])}
}

func det4(m m44) float64 {
	// Laplace expansion along the first column; small and exact enough.
	var d float64
	for r := 0; r < 4; r++ {
		var s [3][3]float64
		for c := 1; c < 4; c++ {
			rr := 0
			for k := 0; k < 4; k++ {
				if k == r {
					continue
				}
				s[c-1][rr] = m[c][k]
				rr++
			}
		}
		minor := float64(s[0][0]*(float64(s[1][1]*s[2][2])-float64(s[2][1]*s[1][2]))) -
			float64(s[1][0]*(float64(s[0][1]*s[2][2])-float64(s[2][1]*s[0][2]))) +
			float64(s[2][0]*(float64(s[0][1]*s[1][2])-float64(s[1][1]*s[0][2])))
		if r%2 == 1 {
			minor = -minor
		}
		d += float64(m[0][r] * minor)
	}
	return d
}

func inv4(m m44) (m44, bool) {
	// Gauss-Jordan on an augmented matrix.
	var a [4][8]float64
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			a[r][c] = m[c][r]
		}
		a[r][4+r] = 1
	}
	for i := 0; i < 4; i++ {
		p := i
		for r := i + 1; r < 4; r++ {
			if math.Abs(a[r][i]) > math.Abs(a[p][i]) {
				p = r
			}
		}
		if math.Abs(a[p][i]) < 1e-12 {
			return m, false
		}
		a[i], a[p] = a[p], a[i]
		d := a[i][i]
		for c := 0; c < 8; c++ {
			a[i][c] /= d
		}
		for r := 0; r < 4; r++ {
			if r == i {
				continue
			}
			f := a[r][i]
			for c := 0; c < 8; c++ {
				a[r][c] -= float64(f * a[i][c])
			}
		}
	}
	var o m44
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			o[c][r] = a[r][4+c]
		}
	}
	return o, true
}

// decompose follows CSS Transforms 2 section 15.1 (unmatrix).
func decompose(mat mat4) (d decomposed, ok bool) {
	m := toM44(mat)
	if m[3][3] == 0 {
		return d, false
	}
	for c := 0; c < 4; c++ {
		for r := 0; r < 4; r++ {
			m[c][r] /= m[3][3]
		}
	}
	pm := m
	pm[0][3], pm[1][3], pm[2][3], pm[3][3] = 0, 0, 0, 1
	if det4(pm) == 0 {
		return d, false
	}
	if m[0][3] != 0 || m[1][3] != 0 || m[2][3] != 0 {
		rhs := [4]float64{m[0][3], m[1][3], m[2][3], m[3][3]}
		inv, ok := inv4(pm)
		if !ok {
			return d, false
		}
		// perspective = transpose(inverse(pm)) * rhs
		for i := 0; i < 4; i++ {
			s := 0.0
			for k := 0; k < 4; k++ {
				s += float64(inv[i][k] * rhs[k])
			}
			d.persp[i] = s
		}
		m[0][3], m[1][3], m[2][3], m[3][3] = 0, 0, 0, 1
	} else {
		d.persp = [4]float64{0, 0, 0, 1}
	}
	d.trans = [3]float64{m[3][0], m[3][1], m[3][2]}
	m[3][0], m[3][1], m[3][2] = 0, 0, 0
	var row [3][3]float64
	for i := 0; i < 3; i++ {
		row[i] = [3]float64{m[i][0], m[i][1], m[i][2]}
	}
	d.scale[0] = vlen(row[0])
	row[0] = vnorm(row[0])
	d.skew[0] = vdot(row[0], row[1])
	row[1] = vcomb(row[1], d.skew[0], row[0])
	d.scale[1] = vlen(row[1])
	row[1] = vnorm(row[1])
	if d.scale[1] != 0 {
		d.skew[0] /= d.scale[1]
	}
	d.skew[1] = vdot(row[0], row[2])
	row[2] = vcomb(row[2], d.skew[1], row[0])
	d.skew[2] = vdot(row[1], row[2])
	row[2] = vcomb(row[2], d.skew[2], row[1])
	d.scale[2] = vlen(row[2])
	row[2] = vnorm(row[2])
	if d.scale[2] != 0 {
		d.skew[1] /= d.scale[2]
		d.skew[2] /= d.scale[2]
	}
	if vdot(row[0], vcross(row[1], row[2])) < 0 {
		for i := 0; i < 3; i++ {
			d.scale[i] = -d.scale[i]
			for k := 0; k < 3; k++ {
				row[i][k] = -row[i][k]
			}
		}
	}
	// row[i] is column i of the rotation matrix R: R[r][c] = row[c][r].
	r := func(rr, cc int) float64 { return row[cc][rr] }
	tr := r(0, 0) + r(1, 1) + r(2, 2)
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		d.quat = [4]float64{(r(2, 1) - r(1, 2)) / s, (r(0, 2) - r(2, 0)) / s, (r(1, 0) - r(0, 1)) / s, s / 4}
	case r(0, 0) > r(1, 1) && r(0, 0) > r(2, 2):
		s := math.Sqrt(1+r(0, 0)-r(1, 1)-r(2, 2)) * 2
		d.quat = [4]float64{s / 4, (r(0, 1) + r(1, 0)) / s, (r(0, 2) + r(2, 0)) / s, (r(2, 1) - r(1, 2)) / s}
	case r(1, 1) > r(2, 2):
		s := math.Sqrt(1+r(1, 1)-r(0, 0)-r(2, 2)) * 2
		d.quat = [4]float64{(r(0, 1) + r(1, 0)) / s, s / 4, (r(1, 2) + r(2, 1)) / s, (r(0, 2) - r(2, 0)) / s}
	default:
		s := math.Sqrt(1+r(2, 2)-r(0, 0)-r(1, 1)) * 2
		d.quat = [4]float64{(r(0, 2) + r(2, 0)) / s, (r(1, 2) + r(2, 1)) / s, s / 4, (r(1, 0) - r(0, 1)) / s}
	}
	return d, true
}

func recompose(d decomposed) mat4 {
	var m m44
	for i := 0; i < 4; i++ {
		m[i][i] = 1
	}
	m[0][3], m[1][3], m[2][3], m[3][3] = d.persp[0], d.persp[1], d.persp[2], d.persp[3]
	mul := func(a, b m44) m44 { return toM44(fromM44(a).mul(fromM44(b))) }
	var tm m44
	for i := 0; i < 4; i++ {
		tm[i][i] = 1
	}
	tm[3][0], tm[3][1], tm[3][2] = d.trans[0], d.trans[1], d.trans[2]
	m = mul(m, tm)
	x, y, z, w := d.quat[0], d.quat[1], d.quat[2], d.quat[3]
	var rm m44
	rm[0][0] = 1 - 2*(float64(y*y)+float64(z*z))
	rm[1][0] = 2 * (float64(x*y) - float64(z*w))
	rm[2][0] = 2 * (float64(x*z) + float64(y*w))
	rm[0][1] = 2 * (float64(x*y) + float64(z*w))
	rm[1][1] = 1 - 2*(float64(x*x)+float64(z*z))
	rm[2][1] = 2 * (float64(y*z) - float64(x*w))
	rm[0][2] = 2 * (float64(x*z) - float64(y*w))
	rm[1][2] = 2 * (float64(y*z) + float64(x*w))
	rm[2][2] = 1 - 2*(float64(x*x)+float64(y*y))
	rm[3][3] = 1
	m = mul(m, rm)
	for _, sk := range [...]struct {
		v    float64
		c, r int
	}{{d.skew[2], 2, 1}, {d.skew[1], 2, 0}, {d.skew[0], 1, 0}} {
		if sk.v != 0 {
			var s m44
			for i := 0; i < 4; i++ {
				s[i][i] = 1
			}
			s[sk.c][sk.r] = sk.v
			m = mul(m, s)
		}
	}
	var sc m44
	sc[0][0], sc[1][1], sc[2][2], sc[3][3] = d.scale[0], d.scale[1], d.scale[2], 1
	m = mul(m, sc)
	return fromM44(m)
}

func mixMatrices(a, b mat4, t float64) (string, bool) {
	da, ok1 := decompose(a)
	db, ok2 := decompose(b)
	if !ok1 || !ok2 {
		return "", false
	}
	var r decomposed
	for i := 0; i < 4; i++ {
		r.persp[i] = lerp(da.persp[i], db.persp[i], t)
	}
	for i := 0; i < 3; i++ {
		r.trans[i] = lerp(da.trans[i], db.trans[i], t)
		r.scale[i] = lerp(da.scale[i], db.scale[i], t)
		r.skew[i] = lerp(da.skew[i], db.skew[i], t)
	}
	r.quat = slerp(da.quat, db.quat, t)
	return matrixText(recompose(r)), true
}

func slerp(a, b [4]float64, t float64) [4]float64 {
	dot := float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2]) + float64(a[3]*b[3])
	if dot < 0 {
		for i := range b {
			b[i] = -b[i]
		}
		dot = -dot
	}
	if dot > 1 {
		dot = 1
	}
	if dot > 0.9995 {
		var o [4]float64
		var n float64
		for i := range o {
			o[i] = lerp(a[i], b[i], t)
			n += float64(o[i] * o[i])
		}
		n = math.Sqrt(n)
		if n == 0 {
			return a
		}
		for i := range o {
			o[i] /= n
		}
		return o
	}
	th := gomath.Acos(dot)
	s := gomath.Sin(th)
	wa, wb := gomath.Sin((1-t)*th)/s, gomath.Sin(t*th)/s
	var o [4]float64
	for i := range o {
		o[i] = float64(wa*a[i]) + float64(wb*b[i])
	}
	return o
}

// matrixText writes a 4x4 matrix as matrix() when it is flat, else matrix3d().
func matrixText(m mat4) string {
	if m[2] == 0 && m[3] == 0 && m[6] == 0 && m[7] == 0 && m[8] == 0 && m[9] == 0 && m[10] == 1 && m[11] == 0 && m[14] == 0 && m[15] == 1 {
		return "matrix(" + fmtNum(m[0]) + ", " + fmtNum(m[1]) + ", " + fmtNum(m[4]) + ", " + fmtNum(m[5]) + ", " + fmtNum(m[12]) + ", " + fmtNum(m[13]) + ")"
	}
	parts := make([]string, 16)
	for i, v := range m {
		parts[i] = fmtNum(v)
	}
	return "matrix3d(" + strings.Join(parts, ", ") + ")"
}

// ---- translate, rotate and scale properties ----

func mixIndividual(kind valKind, a, b string, t float64, c animCtx) (string, bool) {
	switch kind {
	case vkTranslate:
		x, ok1 := parseTranslateProp(a, c.u)
		y, ok2 := parseTranslateProp(b, c.u)
		if !ok1 || !ok2 {
			return "", false
		}
		r := [3]lp{mixLP(x[0], y[0], t), mixLP(x[1], y[1], t), mixLP(x[2], y[2], t)}
		switch {
		case r[2].px != 0:
			return r[0].String() + " " + r[1].String() + " " + r[2].String(), true
		case r[1] == (lp{}):
			return r[0].String(), true
		}
		return r[0].String() + " " + r[1].String(), true
	case vkScale:
		x, ok1 := parseScaleProp(a)
		y, ok2 := parseScaleProp(b)
		if !ok1 || !ok2 {
			return "", false
		}
		var r [3]float64
		for i := range r {
			r[i] = lerp(x[i], y[i], t)
		}
		switch {
		case r[2] != 1:
			return fmtNum(r[0]) + " " + fmtNum(r[1]) + " " + fmtNum(r[2]), true
		case r[0] == r[1]:
			return fmtNum(r[0]), true
		}
		return fmtNum(r[0]) + " " + fmtNum(r[1]), true
	case vkRotate:
		x, ok1 := parseRotateProp(a)
		y, ok2 := parseRotateProp(b)
		if !ok1 || !ok2 {
			return "", false
		}
		ax := x
		if x[3] == 0 && y[3] != 0 {
			ax = y
		}
		for i := 0; i < 3; i++ {
			if x[i] != y[i] && x[3] != 0 && y[3] != 0 {
				return "", false
			}
		}
		ang := lerp(x[3], y[3], t)
		if ax[0] == 0 && ax[1] == 0 && ax[2] == 1 {
			return fmtNum(ang) + "deg", true
		}
		return fmtNum(ax[0]) + " " + fmtNum(ax[1]) + " " + fmtNum(ax[2]) + " " + fmtNum(ang) + "deg", true
	}
	return "", false
}

func parseTranslateProp(s string, u unitCtx) ([3]lp, bool) {
	var r [3]lp
	s = trimSpace(s)
	if asciiLower(s) == "none" || s == "" {
		return r, true
	}
	f := animSplit(s, ' ')
	if len(f) > 3 {
		return r, false
	}
	for i, x := range f {
		v, ok := parseLP(x, u)
		if !ok || i == 2 && v.pct != 0 {
			return r, false
		}
		r[i] = v
	}
	return r, true
}

func parseScaleProp(s string) ([3]float64, bool) {
	r := [3]float64{1, 1, 1}
	s = trimSpace(s)
	if asciiLower(s) == "none" || s == "" {
		return r, true
	}
	f := animSplit(s, ' ')
	if len(f) > 3 {
		return r, false
	}
	for i, x := range f {
		v, ok := scaleFactor(x)
		if !ok {
			return r, false
		}
		r[i] = v
	}
	if len(f) == 1 {
		r[1] = r[0]
	}
	return r, true
}

// parseRotateProp reads rotate: an angle, an axis name and an angle, or an
// axis vector and an angle. It returns x, y, z and the angle in degrees.
func parseRotateProp(s string) ([4]float64, bool) {
	r := [4]float64{0, 0, 1, 0}
	s = trimSpace(s)
	if asciiLower(s) == "none" || s == "" {
		return r, true
	}
	f := animSplit(s, ' ')
	ang := func(x string) (float64, bool) {
		v, ok := angleOf(x)
		return v * 180 / math.Pi, ok
	}
	var ok bool
	switch len(f) {
	case 1:
		r[3], ok = ang(f[0])
		return r, ok
	case 2:
		a, ax := f[1], asciiLower(f[0])
		if _, isAng := angleOf(f[0]); isAng {
			a, ax = f[0], asciiLower(f[1])
		}
		switch ax {
		case "x":
			r = [4]float64{1, 0, 0, 0}
		case "y":
			r = [4]float64{0, 1, 0, 0}
		case "z":
		default:
			return r, false
		}
		r[3], ok = ang(a)
		return r, ok
	case 4:
		for i := 0; i < 3; i++ {
			if r[i], ok = parseNum(f[i]); !ok {
				return r, false
			}
		}
		r[3], ok = ang(f[3])
		return r, ok
	}
	return r, false
}
