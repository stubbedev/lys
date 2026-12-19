package style

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// cur is a cursor over a token range.
type cur struct {
	t     *css.Tokens
	i, hi int
}

func (c *cur) ws() {
	for c.i < c.hi && c.t.Kind(c.i) == css.Whitespace {
		c.i++
	}
}
func (c *cur) done() bool { c.ws(); return c.i >= c.hi }
func (c *cur) kind() css.Kind {
	if c.i >= c.hi {
		return css.EOF
	}
	return c.t.Kind(c.i)
}

// ident consumes an identifier and returns it folded to lower case.
func (c *cur) ident() (string, bool) {
	c.ws()
	if c.kind() != css.Ident {
		return "", false
	}
	s := asciiLower(c.t.Value(c.i))
	c.i++
	return s, true
}

// delim consumes the delimiter ch (e.g. '/').
func (c *cur) delim(ch byte) bool {
	c.ws()
	if c.i < c.hi && c.t.IsDelim(c.i, ch) {
		c.i++
		return true
	}
	return false
}

func (c *cur) comma() bool {
	c.ws()
	if c.kind() == css.Comma {
		c.i++
		return true
	}
	return false
}

// colorCtx is the environment of color parsing.
type colorCtx struct {
	math  mathCtx
	dark  bool
	depth int
	// current is what currentcolor stands for inside a colour function (the
	// element's color; its inherited color while color itself is computed).
	// hasCurrent is false where there is no element, as in the value probes.
	current    Color
	hasCurrent bool
}

const maxColorDepth = 16

// component reads one channel value: a number, percentage, dimension, the
// keyword none, a relative-color channel keyword or a math function.
func (cc *colorCtx) component(c *cur) (cv, bool) {
	c.ws()
	if c.i >= c.hi {
		return cv{}, false
	}
	if c.kind() == css.Function {
		if !isMathFn(c.t.Value(c.i)) {
			return cv{}, false
		}
		v, next, ok := cc.math.parse(c.t, c.i)
		if !ok {
			return cv{}, false
		}
		c.i = next
		return v, true
	}
	v, ok := cc.math.operand(c.t, c.i)
	if !ok || v.kw != "" || v.opaque() {
		return cv{}, false
	}
	c.i++
	return v, true
}

func (cc *colorCtx) alpha(c *cur) (a float64, miss, ok bool) {
	if !c.delim('/') {
		if o, ok := cc.math.env["alpha"]; ok {
			return o.v, o.none, true // relative syntax: the origin's alpha stays
		}
		return 1, false, true
	}
	v, ok := cc.component(c)
	if !ok {
		return 0, false, false
	}
	if v.none {
		return 0, true, true
	}
	switch {
	case v.pctOnly():
		a = v.pct / 100
	case v.kind == dkNum && !v.hasPct:
		a = v.v
	default:
		return 0, false, false
	}
	if math.IsNaN(a) {
		a = 0
	}
	return math.Max(0, math.Min(1, a)), false, true
}

type chanSpec struct {
	pctScale float64 // value of 100%
	hue      bool
	min, max float64 // clamp, when lo != hi
	clamp    bool
}

// channel resolves a component against its spec. missing reports none.
func channel(v cv, sp chanSpec) (val float64, missing, ok bool) {
	if v.none {
		return 0, true, true
	}
	switch {
	case v.pctOnly():
		val = v.pct / 100 * sp.pctScale
	case sp.hue && v.kind == dkAng && !v.hasPct:
		val = v.v
	case v.kind == dkNum && !v.hasPct:
		val = v.v
	default:
		return 0, false, false
	}
	if math.IsNaN(val) {
		val = 0
	}
	if math.IsInf(val, 0) && sp.hue {
		val = 0 // an infinite hue is meaningless (Color 4 §14.1)
	}
	if sp.clamp {
		val = math.Max(sp.min, math.Min(sp.max, val))
	}
	return val, false, true
}

func (cc *colorCtx) three(c *cur, specs [3]chanSpec) (vals [3]float64, miss uint8, ok bool) {
	for i := 0; i < 3; i++ {
		v, good := cc.component(c)
		if !good {
			return vals, 0, false
		}
		x, m, good := channel(v, specs[i])
		if !good {
			return vals, 0, false
		}
		vals[i] = x
		if m {
			miss |= 1 << i
		}
	}
	return vals, miss, true
}

func hueNorm(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	return h
}

// parseColor reads one <color> at the cursor.
func (cc *colorCtx) parseColor(c *cur) (Color, bool) {
	c.ws()
	if cc.depth > maxColorDepth || c.i >= c.hi {
		return Color{}, false
	}
	t := c.t
	switch t.Kind(c.i) {
	case css.Hash:
		col, ok := parseHex(t.Value(c.i))
		c.i++
		return col, ok
	case css.Ident:
		name := asciiLower(t.Value(c.i))
		c.i++
		if name == "transparent" {
			return Transparent, true
		}
		// currentcolor as an operand of color-mix() or the origin of a relative
		// colour is the element's color (Color 5 sections 3 and 4). Alone it is
		// a keyword the property handlers deal with, not a colour here.
		if name == "currentcolor" && cc.hasCurrent && cc.depth > 0 {
			return cc.current, true
		}
		if v, ok := namedColors[name]; ok {
			return rgb8(v), true
		}
		tab := systemLight
		if cc.dark {
			tab = systemDark
		}
		if v, ok := tab[name]; ok {
			return rgba8(v), true
		}
		return Color{}, false
	case css.Function:
		name := asciiLower(t.Value(c.i))
		lo, hi := t.Inner(c.i)
		next := t.Next(c.i)
		sub := &cur{t: t, i: lo, hi: hi}
		cc.depth++
		col, ok := cc.parseFunction(name, sub)
		cc.depth--
		if !ok || !sub.done() {
			return Color{}, false
		}
		c.i = next
		return col, true
	}
	return Color{}, false
}

func parseHex(h string) (Color, bool) {
	for i := 0; i < len(h); i++ {
		ch := h[i]
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' || ch >= 'A' && ch <= 'F') {
			return Color{}, false
		}
	}
	a := uint8(255)
	switch len(h) {
	case 4, 8:
		if len(h) == 4 {
			a = hexNib(h[3]) * 17
			h = h[:3]
		} else {
			a = hexNib(h[6])<<4 | hexNib(h[7])
			h = h[:6]
		}
		fallthrough
	case 3, 6:
		c := rgb8(hex2rgb(h))
		c.Alpha = float64(a) / 255
		return c, true
	}
	return Color{}, false
}

var hueSpec = chanSpec{pctScale: 360, hue: true}

func (cc *colorCtx) parseFunction(name string, c *cur) (Color, bool) {
	switch name {
	case "rgb", "rgba", "hsl", "hsla", "hwb", "lab", "lch", "oklab", "oklch":
		return cc.parseModern(name, c)
	case "color":
		return cc.parseColorFn(c)
	case "color-mix":
		return cc.parseMix(c)
	case "alpha":
		return cc.parseAlphaFn(c)
	case "light-dark":
		a, ok := cc.parseColor(c)
		if !ok || !c.comma() {
			return Color{}, false
		}
		b, ok := cc.parseColor(c)
		if !ok {
			return Color{}, false
		}
		if cc.dark {
			return b, true
		}
		return a, true
	}
	return Color{}, false
}

func spaceByName(s string) (Space, bool) {
	switch s {
	case "srgb":
		return SRGB, true
	case "srgb-linear":
		return SRGBLinear, true
	case "display-p3":
		return DisplayP3, true
	case "display-p3-linear":
		return DisplayP3Linear, true
	case "a98-rgb":
		return A98RGB, true
	case "prophoto-rgb":
		return ProPhotoRGB, true
	case "rec2020":
		return Rec2020, true
	case "xyz", "xyz-d65":
		return XYZD65, true
	case "xyz-d50":
		return XYZD50, true
	case "lab":
		return Lab, true
	case "lch":
		return LCH, true
	case "oklab":
		return OKLab, true
	case "oklch":
		return OKLCH, true
	case "hsl":
		return HSL, true
	case "hwb":
		return HWB, true
	}
	return 0, false
}

// relativeOrigin handles "from <color>": it binds the channel keywords of fn
// (in the space the function resolves to) and returns the origin's coordinates.
func (cc *colorCtx) relativeOrigin(c *cur, space Space, names [3]string, scale [3]float64) (restore func(), ok bool) {
	save := cc.math.env
	origin, good := cc.parseColor(c)
	if !good {
		return nil, false
	}
	o := origin.To(space)
	env := map[string]cv{"alpha": {v: o.Alpha, none: o.Missing&missingAlpha != 0}}
	for i, n := range names {
		// A keyword used alone keeps a missing component missing; inside calc() it is 0.
		env[n] = cv{v: o.C[i] * scale[i], none: o.Missing&(1<<i) != 0}
	}
	cc.math.env = env
	return func() { cc.math.env = save }, true
}

func (cc *colorCtx) parseModern(name string, c *cur) (Color, bool) {
	c.ws()
	// Detect the comma syntax and the relative syntax.
	var space Space
	var names [3]string
	var scale = [3]float64{1, 1, 1}
	var specs [3]chanSpec
	legacyOK := false
	switch name {
	case "rgb", "rgba":
		space, names, scale, legacyOK = SRGB, [3]string{"r", "g", "b"}, [3]float64{255, 255, 255}, true
		sp := chanSpec{pctScale: 255, clamp: true, min: 0, max: 255}
		specs = [3]chanSpec{sp, sp, sp}
	case "hsl", "hsla":
		space, names, legacyOK = HSL, [3]string{"h", "s", "l"}, true
		specs = [3]chanSpec{hueSpec, {pctScale: 100, clamp: true, min: 0, max: 100}, {pctScale: 100, clamp: true, min: 0, max: 100}}
	case "hwb":
		space, names = HWB, [3]string{"h", "w", "b"}
		specs = [3]chanSpec{hueSpec, {pctScale: 100, clamp: true, min: 0, max: 100}, {pctScale: 100, clamp: true, min: 0, max: 100}}
	case "lab":
		space, names = Lab, [3]string{"l", "a", "b"}
		specs = [3]chanSpec{{pctScale: 100, clamp: true, min: 0, max: 100}, {pctScale: 125}, {pctScale: 125}}
	case "lch":
		space, names = LCH, [3]string{"l", "c", "h"}
		specs = [3]chanSpec{{pctScale: 100, clamp: true, min: 0, max: 100}, {pctScale: 150, clamp: true, min: 0, max: math.Inf(1)}, hueSpec}
	case "oklab":
		space, names = OKLab, [3]string{"l", "a", "b"}
		specs = [3]chanSpec{{pctScale: 1, clamp: true, min: 0, max: 1}, {pctScale: 0.4}, {pctScale: 0.4}}
	case "oklch":
		space, names = OKLCH, [3]string{"l", "c", "h"}
		specs = [3]chanSpec{{pctScale: 1, clamp: true, min: 0, max: 1}, {pctScale: 0.4, clamp: true, min: 0, max: math.Inf(1)}, hueSpec}
	}
	relative := false
	if c.kind() == css.Ident && asciiLower(c.t.Value(c.i)) == "from" {
		c.i++
		relative = true
		restore, ok := cc.relativeOrigin(c, space, names, scale)
		if !ok {
			return Color{}, false
		}
		defer restore()
	}
	var vals [3]float64
	var miss uint8
	alpha, amiss := 1.0, false
	// comma syntax?
	save := c.i
	if _, ok := cc.component(c); ok && c.comma() && !relative {
		c.i = save
		if !legacyOK {
			return Color{}, false
		}
		return cc.parseLegacy(name, c)
	}
	c.i = save
	vals, miss, ok := cc.three(c, specs)
	if !ok {
		return Color{}, false
	}
	var good bool
	alpha, amiss, good = cc.alpha(c)
	if !good {
		return Color{}, false
	}
	col := Color{Space: space, C: vals, Alpha: alpha, Missing: miss}
	if amiss {
		col.Missing |= missingAlpha
	}
	switch space {
	case SRGB:
		for i := range col.C {
			col.C[i] /= 255
		}
		col.Legacy = !relative && miss == 0 && !amiss
		col.Legacy = col.Legacy || !relative && miss == 0
	case HSL, HWB:
		col.C[0] = hueNorm(col.C[0])
		if relative {
			if miss == 0 {
				col = Color{Space: SRGB, Alpha: alpha, Missing: col.Missing & missingAlpha}.withRGB(col)
			}
		} else if miss == 0 {
			col = col.To(SRGB)
			col.Legacy = true
		}
	case LCH, OKLCH:
		col.C[2] = hueNorm(col.C[2])
	}
	return col, true
}

// withRGB converts hsl/hwb coordinates of src to sRGB, filling c.
func (c Color) withRGB(src Color) Color {
	conv := src.To(SRGB)
	c.C = conv.C
	return c
}

// parseLegacy reads the comma-separated forms of rgb(), rgba(), hsl(), hsla().
func (cc *colorCtx) parseLegacy(name string, c *cur) (Color, bool) {
	isRGB := name == "rgb" || name == "rgba"
	var vals [3]float64
	pcts := 0
	for i := 0; i < 3; i++ {
		if i > 0 && !c.comma() {
			return Color{}, false
		}
		v, ok := cc.component(c)
		if !ok || v.none {
			return Color{}, false
		}
		if isRGB {
			if v.pctOnly() {
				pcts++
				vals[i] = math.Max(0, math.Min(255, v.pct/100*255))
			} else if v.kind == dkNum && !v.hasPct {
				vals[i] = math.Max(0, math.Min(255, v.v))
			} else {
				return Color{}, false
			}
			continue
		}
		switch {
		case i == 0:
			if v.kind == dkAng && !v.hasPct {
				vals[i] = v.v
			} else if v.kind == dkNum && !v.hasPct {
				vals[i] = v.v
			} else {
				return Color{}, false
			}
		case v.pctOnly():
			vals[i] = math.Max(0, math.Min(100, v.pct))
		default:
			return Color{}, false // legacy hsl() channels are percentages
		}
	}
	if isRGB && pcts != 0 && pcts != 3 {
		return Color{}, false
	}
	alpha := 1.0
	if c.comma() {
		v, ok := cc.component(c)
		if !ok || v.none {
			return Color{}, false
		}
		switch {
		case v.pctOnly():
			alpha = v.pct / 100
		case v.kind == dkNum && !v.hasPct:
			alpha = v.v
		default:
			return Color{}, false
		}
		if math.IsNaN(alpha) {
			alpha = 0
		}
		alpha = math.Max(0, math.Min(1, alpha))
	}
	col := Color{Space: SRGB, Alpha: alpha, Legacy: true}
	if isRGB {
		col.C = [3]float64{vals[0] / 255, vals[1] / 255, vals[2] / 255}
	} else {
		r, g, b := hslToRGB(vals[0], vals[1]/100, vals[2]/100)
		col.C = [3]float64{r, g, b}
	}
	return col, true
}

func (cc *colorCtx) parseColorFn(c *cur) (Color, bool) {
	c.ws()
	var origin *Color
	var restoreFn func()
	rel := false
	if c.kind() == css.Ident && asciiLower(c.t.Value(c.i)) == "from" {
		rel = true
		c.i++
		o, ok := cc.parseColor(c)
		if !ok {
			return Color{}, false
		}
		origin = &o
	}
	name, ok := c.ident()
	if !ok {
		return Color{}, false
	}
	space, ok := spaceByName(name)
	if !ok || space >= Lab {
		return Color{}, false
	}
	if rel {
		names := [3]string{"r", "g", "b"}
		if space == XYZD50 || space == XYZD65 {
			names = [3]string{"x", "y", "z"}
		}
		save := cc.math.env
		o := origin.To(space)
		env := map[string]cv{"alpha": {v: o.Alpha, none: o.Missing&missingAlpha != 0}}
		for i, n := range names {
			env[n] = cv{v: o.C[i], none: o.Missing&(1<<i) != 0}
		}
		cc.math.env = env
		restoreFn = func() { cc.math.env = save }
		defer restoreFn()
	}
	sp := chanSpec{pctScale: 1}
	vals, miss, ok := cc.three(c, [3]chanSpec{sp, sp, sp})
	if !ok {
		return Color{}, false
	}
	alpha, amiss, ok := cc.alpha(c)
	if !ok {
		return Color{}, false
	}
	col := Color{Space: space, C: vals, Alpha: alpha, Missing: miss}
	if amiss {
		col.Missing |= missingAlpha
	}
	return col, true
}

// parseMix reads color-mix() (Color 5 §3): the interpolation method, then two
// colors with optional percentages.
func (cc *colorCtx) parseMix(c *cur) (Color, bool) {
	if id, ok := c.ident(); !ok || id != "in" {
		return Color{}, false
	}
	name, ok := c.ident()
	if !ok {
		return Color{}, false
	}
	space, ok := spaceByName(name)
	if !ok {
		return Color{}, false
	}
	polar := space == LCH || space == OKLCH || space == HSL || space == HWB
	method := "shorter"
	c.ws()
	if c.kind() == css.Ident {
		m, _ := c.ident()
		h, ok := c.ident()
		if !polar || !ok || h != "hue" || (m != "shorter" && m != "longer" && m != "increasing" && m != "decreasing") {
			return Color{}, false
		}
		method = m
	}
	if !c.comma() {
		return Color{}, false
	}
	var cols [2]Color
	var pcts [2]float64
	var has [2]bool
	for i := 0; i < 2; i++ {
		if i == 1 && !c.comma() {
			return Color{}, false
		}
		c.ws()
		if c.kind() == css.Percentage {
			pcts[i], has[i] = c.t.Number(c.i), true
			c.i++
		}
		col, ok := cc.parseColor(c)
		if !ok {
			return Color{}, false
		}
		cols[i] = col
		c.ws()
		if !has[i] && c.kind() == css.Percentage {
			pcts[i], has[i] = c.t.Number(c.i), true
			c.i++
		}
	}
	for i := range pcts {
		if has[i] && (pcts[i] < 0 || pcts[i] > 100) {
			return Color{}, false
		}
	}
	switch {
	case !has[0] && !has[1]:
		pcts = [2]float64{50, 50}
	case !has[0]:
		pcts[0] = 100 - pcts[1]
	case !has[1]:
		pcts[1] = 100 - pcts[0]
	}
	sum := pcts[0] + pcts[1]
	if sum == 0 {
		return Color{}, false
	}
	mult := 1.0
	if sum < 100 {
		mult = sum / 100
	}
	w := [2]float64{pcts[0] / sum, pcts[1] / sum}
	return mix(cols, w, mult, space, method), true
}

// mix interpolates two colors in space (Color 5 §3.1, Color 4 §12): premultiplied
// alpha, missing components taken from the other color, and the hue methods.
func mix(cols [2]Color, w [2]float64, mult float64, space Space, method string) Color {
	var a, b = cols[0].To(space), cols[1].To(space)
	// keep own missing components: a legacy color authored in a polar space has none
	ca, cb := a.C, b.C
	alphas := [2]float64{a.Alpha, b.Alpha}
	am, bm := a.Missing&missingAlpha != 0, b.Missing&missingAlpha != 0
	var alpha float64
	switch {
	case am && bm:
		alpha = 0
	case am:
		alpha = alphas[1]
	case bm:
		alpha = alphas[0]
	default:
		alpha = float64(alphas[0]*w[0]) + float64(alphas[1]*w[1])
	}
	if am {
		alphas[0] = alphas[1]
	}
	if bm {
		alphas[1] = alphas[0]
	}
	out := Color{Space: space, Alpha: alpha}
	if am && bm {
		out.Missing |= missingAlpha
	}
	hueIdx := -1
	switch space {
	case HSL, HWB, LCH:
		hueIdx = map[Space]int{HSL: 0, HWB: 0, LCH: 2}[space]
	case OKLCH:
		hueIdx = 2
	}
	for i := 0; i < 3; i++ {
		ma, mb := a.Missing&(1<<i) != 0, b.Missing&(1<<i) != 0
		switch {
		case ma && mb:
			out.Missing |= 1 << i
			continue
		case ma:
			out.C[i] = cb[i]
			continue
		case mb:
			out.C[i] = ca[i]
			continue
		}
		if i == hueIdx {
			h1, h2 := hueNorm(ca[i]), hueNorm(cb[i])
			switch method {
			case "shorter":
				if d := h2 - h1; d > 180 {
					h1 += 360
				} else if d < -180 {
					h2 += 360
				}
			case "longer":
				if d := h2 - h1; d > 0 && d < 180 {
					h1 += 360
				} else if d > -180 && d <= 0 {
					h2 += 360
				}
			case "increasing":
				if h2 < h1 {
					h2 += 360
				}
			case "decreasing":
				if h1 < h2 {
					h1 += 360
				}
			}
			out.C[i] = hueNorm(float64(h1*w[0]) + float64(h2*w[1]))
			continue
		}
		out.C[i] = float64(ca[i]*alphas[0]*w[0]) + float64(cb[i]*alphas[1]*w[1])
		if alpha != 0 && !(am && bm) {
			out.C[i] /= alpha
		} else if alpha == 0 {
			out.C[i] = float64(ca[i]*w[0]) + float64(cb[i]*w[1])
		}
	}
	out.Alpha = alpha * mult
	if space == HSL || space == HWB {
		if out.Missing == 0 {
			out = out.To(SRGB)
		}
	}
	return out
}

// parseAlphaFn reads alpha(from <color> [/ <alpha>]), which keeps the origin
// color and replaces its alpha (Color 5 §4.3). The result is never a legacy color.
func (cc *colorCtx) parseAlphaFn(c *cur) (Color, bool) {
	if id, ok := c.ident(); !ok || id != "from" {
		return Color{}, false
	}
	origin, ok := cc.parseColor(c)
	if !ok {
		return Color{}, false
	}
	save := cc.math.env
	defer func() { cc.math.env = save }()
	cc.math.env = map[string]cv{"alpha": {v: origin.Alpha, none: origin.Missing&missingAlpha != 0}}
	alpha, miss, ok := cc.alpha(c)
	if !ok {
		return Color{}, false
	}
	out := origin
	out.Legacy = false
	out.Missing &^= missingAlpha
	out.Alpha = alpha
	if miss {
		out.Missing |= missingAlpha
	}
	return out, true
}
