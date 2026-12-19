package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// individualTransformText writes rotate, scale and translate in computed form
// (CSS Transforms 2 section 3): angles in degrees, scale factors as numbers,
// default components left out.
func individualTransformText(name, v string, c unitCtx) string {
	if v == "none" {
		return v
	}
	toks := splitTokens(v)
	switch name {
	case "rotate":
		if len(toks) == 0 {
			return v
		}
		ang, ok := angleText(toks[len(toks)-1], c)
		if !ok {
			return v
		}
		axis := toks[:len(toks)-1]
		if len(axis) == 1 && axis[0] == "z" {
			return ang
		}
		if len(axis) == 3 && axis[0] == "0" && axis[1] == "0" && axis[2] != "0" {
			if f, err := strconv.ParseFloat(axis[2], 64); err == nil && f > 0 {
				return ang
			}
		}
		if len(axis) == 0 {
			return ang
		}
		return strings.Join(append(axis, ang), " ")
	case "scale":
		var nums []string
		for _, t := range toks {
			if strings.HasSuffix(t, "%") {
				f, err := strconv.ParseFloat(t[:len(t)-1], 64)
				if err != nil {
					return v
				}
				nums = append(nums, fmtCSS(f/100))
			} else if m, ok := evalMath(t, c); ok && m.dim == dimNumber {
				nums = append(nums, fmtCSS(m.v))
			} else {
				return v
			}
		}
		if len(nums) == 3 && nums[2] == "1" {
			nums = nums[:2]
		}
		if len(nums) == 2 && nums[0] == nums[1] {
			nums = nums[:1]
		}
		return strings.Join(nums, " ")
	case "translate":
		for i, t := range toks {
			toks[i] = lengthText(t, c)
		}
		for len(toks) > 1 && toks[len(toks)-1] == "0px" {
			toks = toks[:len(toks)-1]
		}
		return strings.Join(toks, " ")
	}
	return v
}

// cssMat is a 4x4 transform in column-major order, as CSS Transforms 1
// section 21 writes matrix3d().
type cssMat [16]float64

func cssIdentity() cssMat {
	return cssMat{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
}

// mul returns a·b: the result applies b first, then a.
func (a cssMat) mul(b cssMat) cssMat {
	var r cssMat
	for col := 0; col < 4; col++ {
		for row := 0; row < 4; row++ {
			var s float64
			for k := 0; k < 4; k++ {
				s += float64(a[k*4+row] * b[col*4+k])
			}
			r[col*4+row] = s
		}
	}
	return r
}

func (m cssMat) is2D() bool {
	return m[2] == 0 && m[3] == 0 && m[6] == 0 && m[7] == 0 && m[8] == 0 && m[9] == 0 && m[10] == 1 && m[11] == 0 && m[14] == 0 && m[15] == 1
}

func (m cssMat) text() string {
	f := func(v float64) string { return fmtCSS(v) }
	if m.is2D() {
		return "matrix(" + f(m[0]) + ", " + f(m[1]) + ", " + f(m[4]) + ", " + f(m[5]) + ", " + f(m[12]) + ", " + f(m[13]) + ")"
	}
	parts := make([]string, 16)
	for i, v := range m {
		parts[i] = f(v)
	}
	return "matrix3d(" + strings.Join(parts, ", ") + ")"
}

// transformMatrix composes a transform function list (CSS Transforms 1
// section 13) into one matrix. Percentages in translate resolve against the
// reference box w by h. It reports false for anything it does not read.
func transformMatrix(v string, w, h float64, c unitCtx) (cssMat, bool) {
	m := cssIdentity()
	toks := splitTokens(v)
	if len(toks) > 256 {
		return m, false
	}
	for _, t := range toks {
		k := strings.IndexByte(t, '(')
		if k <= 0 || !strings.HasSuffix(t, ")") {
			return m, false
		}
		name := asciiLower(t[:k])
		args := splitTopCommas(t[k+1 : len(t)-1])
		for i := range args {
			args[i] = trimSpace(args[i])
		}
		f, ok := transformFn(name, args, w, h, c)
		if !ok {
			return m, false
		}
		m = m.mul(f)
	}
	return m, true
}

func transformFn(name string, a []string, w, h float64, c unitCtx) (cssMat, bool) {
	m := cssIdentity()
	num := func(i int, def float64) (float64, bool) {
		if i >= len(a) {
			return def, true
		}
		v, ok := evalMath(a[i], c)
		return v.v, ok && v.dim == dimNumber
	}
	ang := func(i int) (float64, bool) {
		if i >= len(a) {
			return 0, false
		}
		v, ok := evalMath(a[i], c)
		if !ok || v.dim != dimAngle && !(v.dim == dimNumber && v.v == 0) {
			return 0, false
		}
		return v.v * math.Pi / 180, true
	}
	lenPx := func(i int, basis float64) (float64, bool) {
		if i >= len(a) {
			return 0, true
		}
		l, ok := ParseLength(pxify(a[i], c, true))
		if !ok || !l.IsLengthPercentage() {
			return 0, false
		}
		return l.Resolve(basis), true
	}
	switch name {
	case "matrix":
		if len(a) != 6 {
			return m, false
		}
		var n [6]float64
		for i := range n {
			var ok bool
			if n[i], ok = num(i, 0); !ok {
				return m, false
			}
		}
		return cssMat{n[0], n[1], 0, 0, n[2], n[3], 0, 0, 0, 0, 1, 0, n[4], n[5], 0, 1}, true
	case "matrix3d":
		if len(a) != 16 {
			return m, false
		}
		for i := range m {
			var ok bool
			if m[i], ok = num(i, 0); !ok {
				return m, false
			}
		}
		return m, true
	case "translate", "translatex", "translatey", "translatez", "translate3d":
		var x, y, z float64
		var ok1, ok2, ok3 bool = true, true, true
		switch name {
		case "translate":
			x, ok1 = lenPx(0, w)
			y, ok2 = lenPx(1, h)
		case "translatex":
			x, ok1 = lenPx(0, w)
		case "translatey":
			y, ok2 = lenPx(0, h)
		case "translatez":
			z, ok3 = lenPx(0, 0)
		default:
			if len(a) != 3 {
				return m, false
			}
			x, ok1 = lenPx(0, w)
			y, ok2 = lenPx(1, h)
			z, ok3 = lenPx(2, 0)
		}
		m[12], m[13], m[14] = x, y, z
		return m, ok1 && ok2 && ok3 && len(a) > 0
	case "scale", "scalex", "scaley", "scalez", "scale3d":
		x, y, z := 1.0, 1.0, 1.0
		var ok1, ok2, ok3 bool = true, true, true
		switch name {
		case "scale":
			x, ok1 = num(0, 1)
			y, ok2 = num(1, x)
		case "scalex":
			x, ok1 = num(0, 1)
		case "scaley":
			y, ok2 = num(0, 1)
		case "scalez":
			z, ok3 = num(0, 1)
		default:
			if len(a) != 3 {
				return m, false
			}
			x, ok1 = num(0, 1)
			y, ok2 = num(1, 1)
			z, ok3 = num(2, 1)
		}
		m[0], m[5], m[10] = x, y, z
		return m, ok1 && ok2 && ok3 && len(a) > 0
	case "rotate", "rotatez", "rotatex", "rotatey", "rotate3d":
		var x, y, z, th float64
		var ok bool
		switch name {
		case "rotate", "rotatez":
			x, y, z = 0, 0, 1
			th, ok = ang(0)
		case "rotatex":
			x = 1
			th, ok = ang(0)
		case "rotatey":
			y = 1
			th, ok = ang(0)
		default:
			if len(a) != 4 {
				return m, false
			}
			var o1, o2, o3 bool
			x, o1 = num(0, 0)
			y, o2 = num(1, 0)
			z, o3 = num(2, 0)
			var o4 bool
			th, o4 = ang(3)
			ok = o1 && o2 && o3 && o4
		}
		if !ok {
			return m, false
		}
		return rotationMatrix(x, y, z, th), true
	case "skew", "skewx", "skewy":
		var ax, ay float64
		var ok bool = true
		switch name {
		case "skew":
			ax, ok = ang(0)
			if ok && len(a) > 1 {
				ay, ok = ang(1)
			}
		case "skewx":
			ax, ok = ang(0)
		default:
			ay, ok = ang(0)
		}
		m[4] = gomath.Tan(ax)
		m[1] = gomath.Tan(ay)
		return m, ok
	case "perspective":
		if len(a) != 1 {
			return m, false
		}
		if a[0] == "none" {
			return m, true
		}
		d, ok := lenPx(0, 0)
		if !ok || d <= 0 {
			return m, ok && d == 0 && false
		}
		m[11] = -1 / d
		return m, true
	}
	return m, false
}

// rotationMatrix is rotate3d(x, y, z, th) (CSS Transforms 2 section 13.3).
func rotationMatrix(x, y, z, th float64) cssMat {
	m := cssIdentity()
	n := math.Sqrt(float64(x*x) + float64(y*y) + float64(z*z))
	if n == 0 {
		return m
	}
	x, y, z = x/n, y/n, z/n
	s, cs := gomath.Sin(th), gomath.Cos(th)
	t := 1 - cs
	m[0] = cs + float64(x*x*t)
	m[1] = float64(y*x*t) + float64(z*s)
	m[2] = float64(z*x*t) - float64(y*s)
	m[4] = float64(x*y*t) - float64(z*s)
	m[5] = cs + float64(y*y*t)
	m[6] = float64(z*y*t) + float64(x*s)
	m[8] = float64(x*z*t) + float64(y*s)
	m[9] = float64(y*z*t) - float64(x*s)
	m[10] = cs + float64(z*z*t)
	return m
}

// transformOriginText writes a transform-origin or perspective-origin as the
// used px pair (and z), resolving percentages against the box w by h (CSS
// Transforms 1 section 6).
func transformOriginText(v string, w, h float64, c unitCtx) (string, bool) {
	toks := splitTokens(v)
	if len(toks) == 0 {
		return v, false
	}
	z := ""
	if len(toks) == 3 {
		z = lengthText(toks[2], c)
		toks = toks[:2]
	}
	pos := positionText(strings.Join(toks, " "), c)
	parts := splitTokens(pos)
	if len(parts) != 2 {
		return v, false
	}
	var out [2]string
	for i, basis := range [2]float64{w, h} {
		l, ok := ParseLength(parts[i])
		if !ok || !l.IsLengthPercentage() {
			return v, false
		}
		out[i] = formatPx(l.Resolve(basis))
	}
	s := out[0] + " " + out[1]
	if z != "" {
		s += " " + z
	}
	return s, true
}

// clipPathText writes a clip-path in computed form (CSS Shapes 1 section 3,
// CSS Masking 1 section 5.1): coordinates with units, position keywords as
// percentages, the geometry box last, rect() and xywh() as inset().
func clipPathText(v string, c unitCtx) string {
	toks := splitTokens(v)
	var shape, box string
	for _, t := range toks {
		switch t {
		case "content-box", "padding-box", "border-box", "margin-box", "fill-box", "stroke-box", "view-box":
			box = t
		default:
			if shape != "" {
				return v
			}
			shape = t
		}
	}
	if shape == "" {
		return v
	}
	k := strings.IndexByte(shape, '(')
	if k <= 0 || !strings.HasSuffix(shape, ")") {
		return v
	}
	name := asciiLower(shape[:k])
	inner := trimSpace(shape[k+1 : len(shape)-1])
	switch name {
	case "polygon":
		args := splitTopCommas(inner)
		for i, a := range args {
			a = trimSpace(a)
			if a == "evenodd" || a == "nonzero" {
				args[i] = a
				continue
			}
			pts := splitTokens(a)
			for j, p := range pts {
				pts[j] = lengthText(p, c)
			}
			args[i] = strings.Join(pts, " ")
		}
		shape = "polygon(" + joinComma(args) + ")"
	case "path":
		shape = "path(" + pathText(inner) + ")"
	case "circle", "ellipse":
		at := ""
		rad := inner
		if i := strings.Index(inner, " at "); i >= 0 {
			rad, at = trimSpace(inner[:i]), trimSpace(inner[i+4:])
		} else if strings.HasPrefix(inner, "at ") {
			rad, at = "", trimSpace(inner[3:])
		}
		var rs []string
		for _, r := range splitTokens(rad) {
			if r == "closest-side" && name == "circle" || r == "closest-side closest-side" {
				continue
			}
			if r == "closest-side" && name == "ellipse" {
				rs = append(rs, r)
				continue
			}
			rs = append(rs, lengthText(r, c))
		}
		if name == "ellipse" && len(rs) == 2 && rs[0] == "closest-side" && rs[1] == "closest-side" {
			rs = nil
		}
		s := strings.Join(rs, " ")
		if at != "" {
			// An explicit position is kept, even the default one.
			if s != "" {
				s += " "
			}
			s += "at " + positionText(at, c)
		}
		shape = name + "(" + s + ")"
	case "xywh", "rect":
		if s, ok := insetFromRect(name, inner, c); ok {
			shape = s
		}
	}
	if box != "" {
		if box == "border-box" && false {
			return shape
		}
		return shape + " " + box
	}
	return shape
}

func pathText(inner string) string {
	// path("M0 0 L10 10 Z"): commands are separated from their numbers by a
	// space in the serialization.
	var b strings.Builder
	q := byte(0)
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if q == 0 && (ch == '"' || ch == '\'') {
			q = ch
			b.WriteByte('"')
			continue
		}
		if ch == q {
			q = 0
			b.WriteByte('"')
			continue
		}
		if q != 0 && isAlpha(ch) && !(ch == 'e' || ch == 'E') && i > 0 && inner[i-1] != ' ' && inner[i-1] != '"' && inner[i-1] != '\'' {
			b.WriteByte(' ')
		}
		b.WriteByte(ch)
		if q != 0 && isAlpha(ch) && i+1 < len(inner) && inner[i+1] != ' ' && inner[i+1] != q {
			b.WriteByte(' ')
		}
	}
	return b.String()
}

// insetFromRect writes xywh(x y w h) and rect(t r b l) as the inset() they
// stand for (CSS Shapes 1 sections 3.1.1 and 3.1.2).
func insetFromRect(name, inner string, c unitCtx) (string, bool) {
	a := splitTokens(inner)
	if len(a) != 4 {
		return "", false
	}
	for i, t := range a {
		a[i] = lengthText(t, c)
	}
	neg := func(l string) string {
		if strings.HasSuffix(l, "%") {
			f, err := strconv.ParseFloat(l[:len(l)-1], 64)
			if err == nil {
				return fmtCSS(100-f) + "%"
			}
		}
		return "calc(100% - " + l + ")"
	}
	var t, r, b, l string
	if name == "xywh" {
		// inset(y calc(100% - (x + w)) calc(100% - (y + h)) x), written with
		// the simple forms when a value is zero.
		x, y, w, h := a[0], a[1], a[2], a[3]
		t, l = y, x
		r = sumEdge(x, w)
		b = sumEdge(y, h)
	} else {
		t, r, b, l = a[0], neg(a[1]), neg(a[2]), a[3]
		if a[1] == "auto" || a[1] == "0px" && false {
			r = "0px"
		}
	}
	return "inset(" + t + " " + r + " " + b + " " + l + ")", true
}

func sumEdge(a, d string) string {
	pa, oka := ParseLength(a)
	pd, okd := ParseLength(d)
	if oka && okd && pa.Kind == LengthPx && pd.Kind == LengthPx {
		return "calc(100% - " + formatPx(pa.Px+pd.Px) + ")"
	}
	if oka && okd && pa.Kind == LengthPercent && pd.Kind == LengthPercent {
		return fmtCSS(100-pa.Pct-pd.Pct) + "%"
	}
	if oka && okd && pa.Kind == LengthPx && pa.Px == 0 && pd.Kind == LengthPercent {
		return fmtCSS(100-pd.Pct) + "%"
	}
	return "calc(100% - (" + a + " + " + d + "))"
}
