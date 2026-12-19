package onerender

import (
	"math"
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// parseTransform reads a computed transform list (CSS Transforms 1 section
// 2 and 3: the 2D functions, and 3D functions flattened to the plane) into a
// matrix. w and h resolve percentages in translate().
func parseTransform(s string, w, h float64) (affine, bool) {
	m := identityAffine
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
		depth := 0
		k := j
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
		args := splitArgs(s[j+1 : k])
		i = k + 1
		f, ok := transformFunc(name, args, w, h)
		if !ok {
			return m, false
		}
		m = m.mul(f)
	}
	return m, true
}

func splitArgs(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, trimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	out = append(out, trimSpace(s[start:]))
	return out
}

func angleOf(s string) (float64, bool) {
	units := []struct {
		suf string
		k   float64
	}{{"deg", math.Pi / 180}, {"grad", math.Pi / 200}, {"rad", 1}, {"turn", 2 * math.Pi}}
	for _, u := range units {
		if len(s) > len(u.suf) && s[len(s)-len(u.suf):] == u.suf {
			v, err := strconv.ParseFloat(s[:len(s)-len(u.suf)], 64)
			return v * u.k, err == nil
		}
	}
	if s == "0" {
		return 0, true
	}
	return 0, false
}

// scaleFactor reads a scale factor: a number, a calc() that comes out as one,
// or a percentage that stands for that number over a hundred (CSS Transforms 2
// section 14.1, scale()).
func scaleFactor(s string) (float64, bool) {
	s = trimSpace(s)
	if n := len(s); n > 1 && s[n-1] == '%' {
		v, err := strconv.ParseFloat(s[:n-1], 64)
		return v / 100, err == nil
	}
	v, err := strconv.ParseFloat(s, 64)
	if err == nil {
		return v, true
	}
	if indexOf(s, "(") >= 0 {
		p := calcParser{s: s}
		if n, ok := p.parseTop(); ok && !n.usesPercent() && unitlessCalc(s) {
			if f := n.eval(0); !math.IsNaN(f) && !math.IsInf(f, 0) {
				return f, true
			}
		}
	}
	return 0, false
}

// unitlessCalc reports whether the math expression s has no dimension in it:
// every word is a function name or one of the numeric constants.
func unitlessCalc(s string) bool {
	for i := 0; i < len(s); {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			// A number followed by letters is a dimension, except an exponent.
			if c >= '0' && c <= '9' || c == '.' {
				j := i
				for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
					j++
				}
				if j < len(s) && (s[j] == 'e' || s[j] == 'E') && j+1 < len(s) && (s[j+1] == '-' || s[j+1] == '+' || s[j+1] >= '0' && s[j+1] <= '9') {
					j++
					if s[j] == '-' || s[j] == '+' {
						j++
					}
					for j < len(s) && s[j] >= '0' && s[j] <= '9' {
						j++
					}
				}
				if j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] == '%') {
					return false
				}
				i = j
				continue
			}
			i++
			continue
		}
		j := i
		for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] == '-') {
			j++
		}
		if j < len(s) && s[j] == '(' {
			i = j
			continue
		}
		switch asciiLower(s[i:j]) {
		case "pi", "e", "infinity", "nan":
		default:
			return false
		}
		i = j
	}
	return true
}

func transformFunc(name string, a []string, w, h float64) (affine, bool) {
	num := func(i int, def float64) (float64, bool) {
		if i >= len(a) {
			return def, true
		}
		return scaleFactor(a[i])
	}
	lenOf := func(i int, basis float64) (float64, bool) {
		if i >= len(a) {
			return 0, true
		}
		l, ok := ParseLength(a[i])
		if !ok || !l.IsLengthPercentage() {
			return 0, false
		}
		return l.Resolve(basis), true
	}
	switch name {
	case "translate", "translate3d":
		x, ok1 := lenOf(0, w)
		y, ok2 := lenOf(1, h)
		return affine{1, 0, 0, 1, x, y}, ok1 && ok2
	case "translatex":
		x, ok := lenOf(0, w)
		return affine{1, 0, 0, 1, x, 0}, ok
	case "translatey":
		y, ok := lenOf(0, h)
		return affine{1, 0, 0, 1, 0, y}, ok
	case "translatez":
		return identityAffine, true
	case "scale", "scale3d":
		sx, ok1 := num(0, 1)
		sy, ok2 := num(1, sx)
		return affine{sx, 0, 0, sy, 0, 0}, ok1 && ok2
	case "scalex":
		sx, ok := num(0, 1)
		return affine{sx, 0, 0, 1, 0, 0}, ok
	case "scaley":
		sy, ok := num(0, 1)
		return affine{1, 0, 0, sy, 0, 0}, ok
	case "scalez":
		return identityAffine, true
	case "rotate", "rotatez":
		if len(a) < 1 {
			return identityAffine, false
		}
		r, ok := angleOf(a[0])
		return affine{gomath.Cos(r), gomath.Sin(r), -gomath.Sin(r), gomath.Cos(r), 0, 0}, ok
	case "rotate3d":
		if len(a) < 4 {
			return identityAffine, false
		}
		z, _ := num(2, 0)
		x, _ := num(0, 0)
		y, _ := num(1, 0)
		r, ok := angleOf(a[3])
		if x == 0 && y == 0 && z != 0 {
			if z < 0 {
				r = -r
			}
			return affine{gomath.Cos(r), gomath.Sin(r), -gomath.Sin(r), gomath.Cos(r), 0, 0}, ok
		}
		return identityAffine, ok
	case "rotatex", "rotatey":
		// flattened to the plane
		if len(a) < 1 {
			return identityAffine, false
		}
		r, ok := angleOf(a[0])
		c := gomath.Cos(r)
		if name == "rotatex" {
			return affine{1, 0, 0, c, 0, 0}, ok
		}
		return affine{c, 0, 0, 1, 0, 0}, ok
	case "skew":
		if len(a) < 1 {
			return identityAffine, false
		}
		ax, ok1 := angleOf(a[0])
		ay, ok2 := 0.0, true
		if len(a) > 1 {
			ay, ok2 = angleOf(a[1])
		}
		return affine{1, gomath.Tan(ay), gomath.Tan(ax), 1, 0, 0}, ok1 && ok2
	case "skewx":
		if len(a) < 1 {
			return identityAffine, false
		}
		ax, ok := angleOf(a[0])
		return affine{1, 0, gomath.Tan(ax), 1, 0, 0}, ok
	case "skewy":
		if len(a) < 1 {
			return identityAffine, false
		}
		ay, ok := angleOf(a[0])
		return affine{1, gomath.Tan(ay), 0, 1, 0, 0}, ok
	case "matrix":
		if len(a) != 6 {
			return identityAffine, false
		}
		var m affine
		for i := range m {
			v, err := strconv.ParseFloat(a[i], 64)
			if err != nil {
				return identityAffine, false
			}
			m[i] = v
		}
		return m, true
	case "matrix3d":
		if len(a) != 16 {
			return identityAffine, false
		}
		v := make([]float64, 16)
		for i := range v {
			f, err := strconv.ParseFloat(a[i], 64)
			if err != nil {
				return identityAffine, false
			}
			v[i] = f
		}
		return affine{v[0], v[1], v[4], v[5], v[12], v[13]}, true
	case "perspective":
		return identityAffine, true
	}
	return identityAffine, false
}

// composeTransform joins the individual transform properties and transform
// into one list in the order the spec applies them: translate, rotate, scale,
// then transform (CSS Transforms 2 section 3). "none" when nothing is set.
// validTransformList reports whether s is a transform list the engine can
// read: none, or functions it knows with arguments it accepts.
func validTransformList(s string) bool {
	s = trimSpace(s)
	if s == "" || s == "none" || indexOf(s, "var(") >= 0 {
		return true
	}
	if _, ok := parseTransform(s, 100, 100); ok {
		return true
	}
	_, ok := parseTransform4(s, 100, 100)
	return ok
}

func composeTransform(translate, rotate, scale, motion, transform string) string {
	var out []string
	fields := func(v string) []string {
		v = trimSpace(v)
		if v == "" || v == "none" {
			return nil
		}
		return fieldsTop(v)
	}
	if f := fields(translate); len(f) > 0 {
		switch len(f) {
		case 1:
			out = append(out, "translate("+f[0]+")")
		case 2:
			out = append(out, "translate("+f[0]+","+f[1]+")")
		case 3:
			out = append(out, "translate3d("+f[0]+","+f[1]+","+f[2]+")")
		}
	}
	if f := fields(rotate); len(f) > 0 {
		switch {
		case len(f) == 1:
			out = append(out, "rotate("+f[0]+")")
		case len(f) == 2 && (f[0] == "x" || f[0] == "y" || f[0] == "z"):
			out = append(out, "rotate"+string(f[0][0]-'a'+'A')+"("+f[1]+")")
		case len(f) == 4:
			out = append(out, "rotate3d("+f[0]+","+f[1]+","+f[2]+","+f[3]+")")
		}
	}
	if f := fields(scale); len(f) > 0 {
		switch len(f) {
		case 1:
			out = append(out, "scale("+f[0]+")")
		case 2:
			out = append(out, "scale("+f[0]+","+f[1]+")")
		case 3:
			out = append(out, "scale3d("+f[0]+","+f[1]+","+f[2]+")")
		}
	}
	if motion != "" {
		out = append(out, motion)
	}
	if t := trimSpace(transform); t != "" && t != "none" {
		out = append(out, t)
	}
	if len(out) == 0 {
		return ""
	}
	return joinSpace(out)
}

func joinSpace(a []string) string {
	n := len(a) - 1
	for _, s := range a {
		n += len(s)
	}
	b := make([]byte, 0, n)
	for i, s := range a {
		if i > 0 {
			b = append(b, ' ')
		}
		b = append(b, s...)
	}
	return string(b)
}
