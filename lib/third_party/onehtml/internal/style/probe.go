package style

import (
	"math"
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// This file is the value layer seen on its own: the functions below parse a
// piece of text as one value, a colour, a shorthand or a declaration without
// a document, for the conformance tests and the tools built on them. Nothing
// here is used by the cascade.

// LengthContext supplies what relative lengths measure. A zero field takes
// the default: a 16px font, an em of 0.5 for ex and ch, 0.7 for cap, a line
// height of 1.2 em, a 1280 x 720 viewport; the large, small and dynamic
// viewports follow the viewport and the container follows the small viewport.
type LengthContext struct {
	FontSize, RootFontSize          float64
	LineHeight, RootLineHeight      float64
	ExRatio, CapRatio               float64
	RootExRatio, RootCapRatio       float64
	ViewportWidth, ViewportHeight   float64
	LargeWidth, LargeHeight         float64
	SmallWidth, SmallHeight         float64
	DynamicWidth, DynamicHeight     float64
	ContainerWidth, ContainerHeight float64
	VerticalWritingMode             bool
}

func orf(v, d float64) float64 {
	if v > 0 {
		return v
	}
	return d
}

func (c *LengthContext) lenCtx() *lenCtx {
	fs := orf(c.FontSize, 16)
	rfs := orf(c.RootFontSize, 16)
	vw, vh := orf(c.ViewportWidth, 1280), orf(c.ViewportHeight, 720)
	l := &lenCtx{fontSize: fs, rootFontSize: rfs, viewW: vw, viewH: vh,
		lineHeight: c.LineHeight, rootLineHeight: c.RootLineHeight,
		exRatio: orf(c.ExRatio, 0.5), capRatio: orf(c.CapRatio, 0.7),
		rootExRatio: orf(c.RootExRatio, 0.5), rootCapRatio: orf(c.RootCapRatio, 0.7),
		smallW: orf(c.SmallWidth, vw), smallH: orf(c.SmallHeight, vh),
		vertical: c.VerticalWritingMode, cq: true}
	l.largeW, l.largeH = orf(c.LargeWidth, vw), orf(c.LargeHeight, vh)
	l.dynW, l.dynH = orf(c.DynamicWidth, vw), orf(c.DynamicHeight, vh)
	l.contW, l.contH = orf(c.ContainerWidth, l.smallW), orf(c.ContainerHeight, l.smallH)
	return l
}

// QuantityOptions say what a value may be.
type QuantityOptions struct {
	// Allow lists the kinds accepted: "number", "integer", "length",
	// "percentage", "angle", "time", "frequency", "resolution", "flex" and the
	// combinations "length-percentage", "angle-percentage", "time-percentage",
	// "frequency-percentage". The flags "non-negative" and
	// "unitless-zero-length" refine them.
	Allow []string
	// PercentBase resolves percentages when set.
	PercentBase *float64
	Context     LengthContext
}

// Quantity is the result of ParseQuantity.
type Quantity struct {
	Valid bool
	// CSS is the serialization: a plain number or dimension as written
	// canonically, a calculation as calc(...).
	CSS string
	// Dimension is "number", "percent", "length", "angle", "time",
	// "frequency", "resolution" or "flex".
	Dimension string
	// Resolved is the value in the canonical unit (px, deg, s, Hz, dppx, fr),
	// with percentages resolved against PercentBase; HasResolved is false when
	// a percentage has no base.
	Resolved    float64
	HasResolved bool
	// ContainsPercentage reports a percentage in the value.
	ContainsPercentage bool
}

func dimName(k dimKind) string {
	switch k {
	case dkLen:
		return "length"
	case dkAng:
		return "angle"
	case dkTime:
		return "time"
	case dkFreq:
		return "frequency"
	case dkRes:
		return "resolution"
	case dkFlex:
		return "flex"
	}
	return "number"
}

func allowKind(allow map[string]bool, k dimKind) bool {
	switch k {
	case dkNum:
		return allow["number"] || allow["integer"]
	case dkLen:
		return allow["length"] || allow["length-percentage"]
	case dkAng:
		return allow["angle"] || allow["angle-percentage"]
	case dkTime:
		return allow["time"] || allow["time-percentage"]
	case dkFreq:
		return allow["frequency"] || allow["frequency-percentage"]
	case dkRes:
		return allow["resolution"]
	case dkFlex:
		return allow["flex"]
	}
	return false
}

func allowPercent(allow map[string]bool, k dimKind) bool {
	if allow["percentage"] {
		return true
	}
	switch k {
	case dkLen:
		return allow["length-percentage"]
	case dkAng:
		return allow["angle-percentage"]
	case dkTime:
		return allow["time-percentage"]
	case dkFreq:
		return allow["frequency-percentage"]
	}
	return false
}

// canonicalUnit is the unit as CSSOM writes it: lower case, except Q and the
// frequency units.
func canonicalUnit(u string) string {
	u = asciiLower(u)
	switch u {
	case "q":
		return "Q"
	case "hz":
		return "Hz"
	case "khz":
		return "kHz"
	}
	return u
}

// ParseQuantity parses text as one number, percentage, dimension or math
// function, and checks it against the kinds in o.
func ParseQuantity(text string, o QuantityOptions) Quantity {
	allow := map[string]bool{}
	for _, a := range o.Allow {
		allow[a] = true
	}
	t, err := css.Tokenize(text, nil)
	if err != nil {
		return Quantity{}
	}
	lo, hi := t.TrimWS(0, len(t.Toks))
	if hi <= lo {
		return Quantity{}
	}
	lc := o.Context.lenCtx()
	m := mathCtx{len: lc}
	var r cv
	isMath := false
	switch t.Kind(lo) {
	case css.Function:
		if !isMathFn(t.Value(lo)) {
			return Quantity{}
		}
		v, next, ok := m.parse(t, lo)
		if !ok || t.SkipWS(next, hi) < hi {
			return Quantity{}
		}
		r, isMath = v, true
	case css.Number, css.Percentage, css.Dimension:
		if hi != lo+1 {
			return Quantity{}
		}
		v, ok := m.operand(t, lo)
		if !ok {
			return Quantity{}
		}
		r = v
		if t.Kind(lo) == css.Number && !isMath && allow["integer"] && !allow["number"] && !t.IsInteger(lo) {
			return Quantity{}
		}
		if t.Kind(lo) == css.Number && t.Number(lo) == 0 && allow["unitless-zero-length"] {
			r = cv{kind: dkLen}
			return finishQuantity(r, "0", false, allow, o, nil)
		}
	default:
		return Quantity{}
	}
	if r.kw != "" || r.none {
		return Quantity{}
	}
	ser := ""
	if !isMath {
		tok := lo
		switch t.Kind(tok) {
		case css.Number:
			ser = fmtNum(t.Number(tok))
		case css.Percentage:
			ser = fmtNum(t.Number(tok)) + "%"
		default:
			ser = fmtNum(t.Number(tok)) + canonicalUnit(t.Unit(tok))
		}
	}
	resolve := func(k dimKind) (float64, bool) {
		if !isMath || o.PercentBase == nil {
			return 0, false
		}
		m2 := mathCtx{len: lc, pctBase: o.PercentBase, pctKind: k}
		v, _, ok := m2.parse(t, lo)
		return v.v, ok && !v.opaque()
	}
	return finishQuantity(r, ser, isMath, allow, o, resolve)
}

func finishQuantity(r cv, text string, isMath bool, allow map[string]bool, o QuantityOptions, resolve func(dimKind) (float64, bool)) Quantity {
	q := Quantity{ContainsPercentage: r.hasPct || r.text != "" && strings.Contains(r.text, "%")}
	switch {
	case r.pctOnly():
		if !allow["percentage"] && !allowPercent(allow, dkLen) && !allowPercent(allow, dkAng) &&
			!allowPercent(allow, dkTime) && !allowPercent(allow, dkFreq) {
			return Quantity{}
		}
		q.Dimension = "percent"
	default:
		if !allowKind(allow, r.kind) {
			return Quantity{}
		}
		if r.hasPct && !allowPercent(allow, r.kind) {
			return Quantity{}
		}
		q.Dimension = dimName(r.kind)
	}
	if allow["integer"] && !allow["number"] && r.kind == dkNum && !r.hasPct && r.v != math.Trunc(r.v) {
		return Quantity{}
	}
	if allow["non-negative"] && (r.v < 0 || r.pct < 0) {
		return Quantity{}
	}
	q.Valid = true
	// Resolved value.
	switch {
	case r.opaque():
		// A calculation a percentage keeps open resolves with the base: the
		// percentages become quantities of the kind the value is.
		if o.PercentBase != nil {
			q.Resolved, q.HasResolved = resolve(r.kind)
		}
	case r.hasPct:
		if o.PercentBase != nil {
			q.Resolved, q.HasResolved = r.v+float64(r.pct/100**o.PercentBase), true
		}
	default:
		q.Resolved, q.HasResolved = r.v, true
	}
	if isMath {
		if r.opaque() {
			q.CSS = "calc(" + r.text + ")"
		} else {
			q.CSS = "calc(" + r.rawString() + ")"
		}
	} else {
		q.CSS = text
	}
	return q
}

// --- colours ---

// ColorInfo describes a parsed colour.
type ColorInfo struct {
	Valid bool
	// Space is the colour space name ("srgb", "lab", ...); Components are its
	// three coordinates and Missing flags the ones written as none.
	Space      string
	Components [3]float64
	Missing    [3]bool
	Alpha      float64
	AlphaNone  bool
	// RGBA8 is the colour as four 8-bit sRGB channels, gamut mapped.
	RGBA8 [4]int
	// CurrentColor is set for the currentcolor keyword, which has no value of
	// its own; SystemName for a system colour keyword.
	CurrentColor bool
	SystemName   string
	// Converted is the colour in the space asked for.
	HasConverted bool
	Converted    struct {
		Space      string
		Components [3]float64
		Missing    [3]bool
		Alpha      float64
		AlphaNone  bool
	}
}

var spaceNames = map[string]Space{
	"srgb": SRGB, "srgb-linear": SRGBLinear, "display-p3": DisplayP3, "display-p3-linear": DisplayP3Linear,
	"a98-rgb": A98RGB, "prophoto-rgb": ProPhotoRGB, "rec2020": Rec2020, "xyz-d50": XYZD50, "xyz-d65": XYZD65,
	"xyz": XYZD65, "lab": Lab, "lch": LCH, "oklab": OKLab, "oklch": OKLCH, "hsl": HSL, "hwb": HWB,
}

// SpaceName returns the name of a colour space as CSS Color 4 writes it.
func (s Space) SpaceName() string {
	switch s {
	case Lab:
		return "lab"
	case LCH:
		return "lch"
	case OKLab:
		return "oklab"
	case OKLCH:
		return "oklch"
	case HSL:
		return "hsl"
	case HWB:
		return "hwb"
	}
	return spaceName(s)
}

// SpaceByName finds a colour space by its CSS name, ASCII case-insensitively;
// "xyz" is xyz-d65, as in CSS Color 4.
func SpaceByName(name string) (Space, bool) {
	sp, ok := spaceNames[asciiLower(name)]
	return sp, ok
}

// ParseColorValue parses text as one colour under the light or dark scheme.
// currentcolor has no value of its own and reports current; a system colour
// keyword reports its name.
func ParseColorValue(text string, dark bool) (col Color, current bool, system string, ok bool) {
	v, ok := textValue(text)
	if !ok || v.empty() {
		return Color{}, false, "", false
	}
	cc := &colorCtx{dark: dark}
	c := v.cursor()
	if id, ok := peekIdent(c); ok && id == "currentcolor" {
		c.ident()
		if !c.done() {
			return Color{}, false, "", false
		}
		return Color{}, true, "", true
	}
	if id, ok := peekIdent(c); ok {
		if _, sys := systemLight[id]; sys {
			system = id
		}
	}
	col, ok = cc.parseColor(c)
	if !ok || !c.done() {
		return Color{}, false, "", false
	}
	return col, false, system, true
}

// ParseColorInfo parses text as one colour under the light or dark scheme and,
// when convertTo names a space, converts it.
func ParseColorInfo(text string, dark bool, convertTo string) ColorInfo {
	col, current, system, ok := ParseColorValue(text, dark)
	if !ok {
		return ColorInfo{}
	}
	if current {
		return ColorInfo{Valid: true, CurrentColor: true}
	}
	info := ColorInfo{Valid: true, SystemName: system}
	fill := func(col Color, sp *string, comp *[3]float64, miss *[3]bool, alpha *float64, aNone *bool) {
		*sp = col.Space.SpaceName()
		for i := 0; i < 3; i++ {
			if col.Missing&(1<<i) != 0 {
				miss[i] = true
			} else {
				comp[i] = col.C[i]
			}
		}
		*alpha = col.Alpha
		*aNone = col.Missing&missingAlpha != 0
	}
	fill(col, &info.Space, &info.Components, &info.Missing, &info.Alpha, &info.AlphaNone)
	r, g, b, a := col.GamutMapped()
	info.RGBA8 = [4]int{int(r), int(g), int(b), int(math.Round(math.Max(0, math.Min(1, a)) * 255))}
	if convertTo != "" {
		sp, ok := SpaceByName(convertTo)
		if !ok {
			return ColorInfo{}
		}
		info.HasConverted = true
		out := col.To(sp)
		fill(out, &info.Converted.Space, &info.Converted.Components, &info.Converted.Missing, &info.Converted.Alpha, &info.Converted.AlphaNone)
	}
	return info
}

// GamutMapped returns the colour as 8-bit sRGB channels and an alpha, mapped
// into the sRGB gamut by the CSS Color 4 §14 algorithm (chroma reduction in
// OKLCH until the clipped colour is within a just noticeable difference).
func (c Color) GamutMapped() (r, g, b uint8, a float64) {
	m := c.mapToSRGB()
	return m.RGBA()
}

// inSRGB reports whether the sRGB coordinates are inside the gamut, with the
// tolerance of the specification's reference code.
func inSRGB(v [3]float64) bool {
	const eps = 0.000075
	for _, x := range v {
		if x < -eps || x > 1+eps || math.IsNaN(x) {
			return false
		}
	}
	return true
}

func clip01(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Max(0, math.Min(1, v[i]))
	}
	return v
}

// deltaEOK is the Euclidean distance in OKLab.
func deltaEOK(a, b Color) float64 {
	d0, d1, d2 := a.C[0]-b.C[0], a.C[1]-b.C[1], a.C[2]-b.C[2]
	return math.Sqrt(float64(d0*d0) + float64(d1*d1) + float64(d2*d2))
}

func (c Color) mapToSRGB() Color {
	s := c.To(SRGB)
	if inSRGB(s.C) || c.Space == SRGB || c.Space == HSL || c.Space == HWB {
		return s
	}
	ok := c.To(OKLCH)
	for i := range ok.C {
		if ok.Missing&(1<<i) != 0 {
			ok.C[i] = 0
		}
	}
	switch {
	case ok.C[0] >= 1:
		return Color{Space: SRGB, C: [3]float64{1, 1, 1}, Alpha: c.Alpha, Missing: c.Missing & missingAlpha}
	case ok.C[0] <= 0:
		return Color{Space: SRGB, C: [3]float64{0, 0, 0}, Alpha: c.Alpha, Missing: c.Missing & missingAlpha}
	}
	const jnd, eps = 0.02, 0.0001
	clipped := func(x Color) Color {
		y := x.To(SRGB)
		y.C = clip01(y.C)
		return y
	}
	cur := clipped(ok)
	if deltaEOK(cur.To(OKLab), ok.To(OKLab)) < jnd {
		cur.Alpha, cur.Missing = c.Alpha, c.Missing&missingAlpha
		return cur
	}
	lo, hi := 0.0, ok.C[1]
	minInGamut := true
	for hi-lo > eps {
		mid := (lo + hi) / 2
		cand := ok
		cand.C[1] = mid
		if minInGamut && inSRGB(cand.To(SRGB).C) {
			lo = mid
			continue
		}
		clip := clipped(cand)
		e := deltaEOK(clip.To(OKLab), cand.To(OKLab))
		if e < jnd {
			if jnd-e < eps {
				cur = clip
				break
			}
			minInGamut = false
			lo = mid
		} else {
			hi = mid
		}
		cur = clip
	}
	cur.Alpha, cur.Missing = c.Alpha, c.Missing&missingAlpha
	return cur
}

// --- shorthands, declarations, the property table, var() ---

// Longhand is one longhand of an expanded shorthand.
type Longhand struct{ Name, Value string }

// ExpandShorthand splits the value of a shorthand into its longhands. The
// status is "expanded", "not-expanded" (a shorthand this package has no
// grammar for), "invalid", "pending-substitution" (the value holds var()) or
// "not-shorthand".
func ExpandShorthand(property, text string) (status string, longhands []Longhand) {
	p, ok := Lookup(property)
	if !ok || !p.IsShorthand() {
		return "not-shorthand", nil
	}
	t, err := css.Tokenize(text, nil)
	if err != nil {
		return "invalid", nil
	}
	v := newValue(t, 0, len(t.Toks))
	if v.empty() {
		return "invalid", nil
	}
	if hasSubstFn(t, v.lo, v.hi) {
		return "pending-substitution", nil
	}
	if v.kw != wideNone {
		for _, l := range p.leaves(nil) {
			longhands = append(longhands, Longhand{l.Name(), []string{"", "initial", "inherit", "unset", "revert", "revert-layer"}[v.kw]})
		}
		return "expanded", longhands
	}
	exp, ok := expandShorthand(p, v)
	if !ok {
		return "invalid", nil
	}
	if exp == nil {
		return "not-expanded", nil
	}
	for _, l := range exp {
		val := "initial"
		if l.v.t != nil {
			val = l.v.text()
		}
		if l.p.IsShorthand() {
			// A nested shorthand stands for its own longhands.
			if st, sub := ExpandShorthand(l.p.Name(), val); st == "expanded" {
				longhands = append(longhands, sub...)
				continue
			}
		}
		longhands = append(longhands, Longhand{longhandName(l.p), val})
	}
	return "expanded", longhands
}

// longhandName is the name a longhand goes by in a style declaration: the
// legacy name where the table renamed the property (font-stretch for
// font-width), as browsers still write it.
func longhandName(p Prop) string {
	if p.Name() == "font-width" {
		return "font-stretch"
	}
	return p.Name()
}

// ValidDeclaration reports whether "property: text" is a valid declaration.
func ValidDeclaration(property, text string) bool {
	t, err := css.Tokenize(text, nil)
	if err != nil {
		return false
	}
	_, ok := NewDeclaration(property, t, 0, len(t.Toks), false)
	return ok
}

// PropertyInfo is a row of the property table.
type PropertyInfo struct {
	Known          bool
	Name           string
	AliasOf        string
	Shorthand      bool
	Longhands      []string
	ResetLonghands []string
	LogicalGroup   string
	// Inherited is 1 for yes, 0 for no and -1 when the source does not say.
	Inherited int
	Initial   string
}

// LookupProperty reads the property table by name, ASCII case-insensitively;
// legacy aliases answer with the alias's own row.
func LookupProperty(name string) PropertyInfo {
	name = asciiLower(name)
	i := sortSearch(name)
	if i < 0 {
		return PropertyInfo{}
	}
	in := &propTable[i]
	longhands := in.longhands
	if l, ok := specLonghands[in.name]; ok {
		longhands = l
	}
	out := PropertyInfo{Known: true, Name: in.name, AliasOf: in.alias, LogicalGroup: in.logical,
		Longhands: splitSpace(longhands), ResetLonghands: splitSpace(in.reset), Initial: in.initial}
	out.Shorthand = len(out.Longhands) > 0
	switch in.inherited {
	case 0:
		out.Inherited = 0
	case 1:
		out.Inherited = 1
	default:
		out.Inherited = -1
	}
	return out
}

func sortSearch(name string) int {
	lo, hi := 0, len(propTable)
	for lo < hi {
		m := (lo + hi) / 2
		if propTable[m].name < name {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(propTable) && propTable[lo].name == name {
		return lo
	}
	return -1
}

// SubstituteVar replaces the var() references in text using the custom
// properties in props (name to value text). It returns the substituted text,
// whether the result is valid at computed-value time, and the computed values
// of the custom properties themselves (a property in a cycle, or one whose
// own references fail, has none).
func SubstituteVar(text string, props map[string]string) (out string, valid bool, computed map[string]string) {
	const probe = "--onehtml-probe"
	var decls []*Declaration
	names := make([]string, 0, len(props))
	for n := range props {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		t, err := css.Tokenize(props[n], nil)
		if err != nil {
			continue
		}
		if d, ok := NewDeclaration(n, t, 0, len(t.Toks), false); ok {
			decls = append(decls, d)
		}
	}
	t, err := css.Tokenize(text, nil)
	if err != nil {
		return "", false, nil
	}
	d, ok := NewDeclaration(probe, t, 0, len(t.Toks), false)
	if !ok {
		return "", false, nil
	}
	decls = append(decls, d)
	s := Compute(nil, nil, decls)
	computed = map[string]string{}
	for _, n := range s.CustomNames() {
		if n != probe {
			computed[n] = s.Custom(n)
		}
	}
	if _, has := s.customs.vals[probe]; !has {
		return "", false, computed
	}
	return s.Custom(probe), true, computed
}

// EachProperty calls yield with every row of the property table in table
// (alphabetical) order, aliases included, until yield returns false.
func EachProperty(yield func(PropertyInfo) bool) {
	for i := range propTable {
		if !yield(LookupProperty(propTable[i].name)) {
			return
		}
	}
}
