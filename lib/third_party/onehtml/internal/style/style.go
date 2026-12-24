package style

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Context is what computing a style needs from outside: the viewport that
// viewport units measure, the default font size, and the color scheme that
// light-dark() and the system colors follow. The zero value is a 1280 x 720
// light-scheme screen with a 16px default font size. Container query units
// need layout and are not supported.
// FontSpec is the font a measurement is asked for.
type FontSpec struct {
	Families        []string
	Weight          float64
	Style           string
	Stretch         float64
	WritingMode     string
	TextOrientation string
}

type Context struct {
	ViewportWidth, ViewportHeight float64
	DefaultFontSize               float64
	DarkScheme                    bool
	// Registered holds the @property registrations by name. It must not
	// change once styles are computed from the context.
	Registered map[string]*Registration
	// Metrics measures a font for the ex, ch, cap and ic units: it gets the
	// computed font-family list, weight, style, stretch, writing mode and text
	// orientation, and returns the
	// x-height, the advance of "0", the cap height and the advance of an
	// ideograph, each in em, with 0 for what it does not know. Nil means no
	// font is measured. It must be safe for concurrent use.
	Metrics func(FontSpec) [4]float64

	metricsMu    sync.Mutex
	metricsCache map[string][4]float64

	prepOnce sync.Once
	names    []string // registered names, sorted
	noInh    []string // those that do not inherit
}

func (c *Context) viewW() float64 {
	if c != nil && c.ViewportWidth > 0 {
		return c.ViewportWidth
	}
	return 1280
}

func (c *Context) viewH() float64 {
	if c != nil && c.ViewportHeight > 0 {
		return c.ViewportHeight
	}
	return 720
}

func (c *Context) defaultFS() float64 {
	if c != nil && c.DefaultFontSize > 0 {
		return c.DefaultFontSize
	}
	return 16
}

func (c *Context) dark() bool { return c != nil && c.DarkScheme }

// hentry is one cascaded value of a property, with the one it displaced, so a
// revert can step back to what a lower level of the cascade gave.
type hentry struct {
	d       *Declaration
	v       value
	prev    int32
	pending bool // value of a shorthand holding var(): longhands are known only after substitution
}

// Style is the computed style of one element. It is built from the element's
// winning declarations and its parent's Style; typed values are computed on
// first read and cached. A Style is safe for concurrent reads.
type Style struct {
	// id is a sequence number in the low 56 bits; the top byte holds the
	// element's writing mode and direction (see mode), which decide what its
	// logical properties stand for. Sharing the word keeps a Style within
	// its allocation size class.
	id           uint64
	ctx          *Context
	parent, root *Style
	el           *Element // what the element's attributes and containers answer; nil reads none

	hist       []hentry
	last       map[Prop]int32
	lastCustom map[string]int32

	customs *customSet
	// badCustom names registered custom properties whose declared value
	// did not match their syntax.
	badCustom map[string]bool
	// fontSize is the computed font-size in px and color the computed color,
	// resolved when the style is built: em units and currentcolor need them
	// everywhere, and holding them here keeps inheritance from walking the
	// parent chain.
	fontSize   float64
	mono       bool // font-family is the generic monospace alone
	dark       bool // the used color scheme is dark
	fontWeight float64
	color      Color

	lc atomic.Pointer[lenCtx]

	mu    sync.Mutex
	cache map[Prop]string
	// kwc holds, for the properties whose computed value can keep the keyword
	// currentcolor (keywordForm), the form that children inherit; "" says there
	// is none. It is read where the plain cache would give a colour already
	// resolved against this element.
	kwc map[Prop]string
}

// Compute builds the style of an element. decls are its winning declarations in
// ascending precedence: where two set the same property, the later one wins,
// shorthands expanding into their longhands in place. parent is the parent
// element's style, nil for the root element (or when styling a detached
// element). ctx may be nil.
func Compute(ctx *Context, parent *Style, decls []*Declaration) *Style {
	return ComputeElement(ctx, parent, decls, nil)
}

// Element is what a style reads from the element it is computed for besides
// its declarations and its parent's style.
type Element struct {
	// Attrs gives the element's attributes to attr(). Nil reads none.
	Attrs AttrFunc
	// Containers gives the size of the element's query containers to the
	// container query units. Nil means there are none, so the units use the
	// small viewport.
	Containers ContainerFunc
}

// ComputeElement is Compute for an element with attributes or containers.
func ComputeElement(ctx *Context, parent *Style, decls []*Declaration, el *Element) *Style {
	s := &Style{id: styleIDs.Add(1), ctx: ctx, parent: parent, el: el}
	if parent != nil {
		s.root = parent.root
	} else {
		s.root = s
	}
	s.setMode(modeOf(parent, decls))
	s.fontSize = s.parentFontSize() // registered lengths in em resolve against it until the real size is known
	for _, d := range decls {
		s.add(d)
	}
	registered := s.ctx != nil && len(s.ctx.Registered) > 0
	if registered {
		// A registered <color> computes light-dark() while custom properties
		// are resolved, so the used color scheme has to be known by then. A
		// color-scheme that reads a custom property is settled below.
		s.initScheme()
	}
	pre := s.dark
	s.initCustoms()
	s.initFontSize()
	if s.ctx != nil && len(s.ctx.Registered) > 0 && s.fontSize != s.parentFontSize() {
		// Registered lengths in em were resolved against the parent's size
		// because font-size itself may read a custom property; now the
		// element's own size is known, resolve them again.
		s.initCustoms()
	}
	s.initScheme()
	if registered && s.dark != pre {
		s.initCustoms()
	}
	s.initColor()
	s.initFontWeight()
	s.GetProp(pDisplay) // cached now so a child never recurses up the tree for it
	return s
}

func (s *Style) push(p Prop, e hentry) {
	wm, rtl := s.mode()
	p = physical(p, wm, rtl)
	if s.last == nil {
		s.last = make(map[Prop]int32, 8)
	}
	if i, ok := s.last[p]; ok {
		e.prev = i
	} else {
		e.prev = -1
	}
	s.hist = append(s.hist, e)
	s.last[p] = int32(len(s.hist) - 1)
}

func (s *Style) add(d *Declaration) {
	if d.Custom != "" {
		if s.lastCustom == nil {
			s.lastCustom = make(map[string]int32, 4)
		}
		e := hentry{d: d, v: d.val, prev: -1}
		if i, ok := s.lastCustom[d.Custom]; ok {
			e.prev = i
		}
		s.hist = append(s.hist, e)
		s.lastCustom[d.Custom] = int32(len(s.hist) - 1)
		return
	}
	p := d.Prop
	if p == pAll {
		// all resets every property but direction and unicode-bidi (Cascade 5 §3.1).
		for q := Prop(1); int(q) < NumProps; q++ {
			if n := q.Name(); n != "direction" && n != "unicode-bidi" && !q.IsShorthand() {
				s.push(q, hentry{d: d, v: d.val})
			}
		}
		return
	}
	if !p.IsShorthand() {
		s.push(p, hentry{d: d, v: d.val})
		return
	}
	if d.val.kw != wideNone {
		for _, l := range p.leaves(nil) {
			s.push(l, hentry{d: d, v: d.val})
		}
		if keepsText(p) {
			s.push(p, hentry{d: d, v: d.val}) // read back under its own name
		}
		return
	}
	if d.hasVar {
		for _, l := range p.leaves(nil) {
			s.push(l, hentry{d: d, v: d.val, pending: true})
		}
		if keepsText(p) {
			// No longhands are known for it: the shorthand reads back the
			// substituted text under its own name.
			s.push(p, hentry{d: d, v: d.val, pending: true})
		}
		return
	}
	if d.exp == nil {
		// A shorthand without a grammar here: keep the value under its own name.
		s.push(p, hentry{d: d, v: d.val})
		return
	}
	for _, l := range d.exp {
		s.push(l.p, hentry{d: d, v: l.v})
	}
	if textKept[p.Name()] {
		s.push(p, hentry{d: d, v: d.val}) // and under its own name, as before it had a grammar
	}
}

type resKind uint8

const (
	resInitial resKind = iota
	resInherit
	resValue
)

type resolved struct {
	kind resKind
	e    *hentry
	idx  int32 // hist index of e
}

func lowerRank(a, b *Declaration, layerToo bool) bool {
	if a.Group != b.Group {
		return a.Group < b.Group
	}
	return layerToo && a.Layer < b.Layer
}

// revertTarget finds the entry a revert or revert-layer at e gives way to: the
// next older one of the same property at a lower level of the cascade (Cascade
// 5 §7.3, §7.4). It is -1 when there is none.
func (s *Style) revertTarget(e *hentry, layerToo bool) int32 {
	j := e.prev
	for j >= 0 && !lowerRank(s.hist[j].d, e.d, layerToo) {
		j = s.hist[j].prev
	}
	return j
}

// resolveHist finds the cascaded value at hist index idx, following revert and
// revert-layer to the value a lower level gave. With sub set, a value that holds
// var() is substituted to see whether it came out as one of those keywords, as
// it can through a fallback (Cascade 5 §7.3, Variables 1 §3.1).
func (s *Style) resolveHist(idx int32, inherited, sub bool) resolved {
	unset := resolved{kind: resInitial}
	if inherited {
		unset.kind = resInherit
	}
	for steps := 0; idx >= 0 && steps <= len(s.hist); steps++ {
		e := &s.hist[idx]
		kw := e.v.kw
		if kw == wideNone && sub && e.mayBeKeyword() {
			if v, ok := s.substValue(e); ok {
				kw = v.kw
			}
		}
		switch kw {
		case wideNone:
			return resolved{resValue, e, idx}
		case wideInitial:
			return resolved{kind: resInitial}
		case wideInherit:
			return resolved{kind: resInherit}
		case wideUnset:
			return unset
		case wideRevert, wideRevertLayer:
			idx = s.revertTarget(e, kw == wideRevertLayer)
		}
	}
	return unset
}

func (s *Style) resolve(p Prop) resolved {
	idx, ok := s.last[p]
	if !ok {
		if p.Inherited() {
			return resolved{kind: resInherit}
		}
		return resolved{kind: resInitial}
	}
	r := s.resolveHist(idx, p.Inherited(), true)
	if p == pColor && r.kind == resValue && !r.e.pending && r.e.v.hi == r.e.v.lo+1 &&
		r.e.v.t.Kind(r.e.v.lo) == css.Ident && asciiEq(r.e.v.t.Value(r.e.v.lo), "currentcolor") {
		return resolved{kind: resInherit} // color: currentcolor inherits (Color 4 §4.4)
	}
	return r
}

// Get returns the computed value of the property as the CSSOM serializes it
// (getComputedStyle(el).getPropertyValue(name)). Custom properties are read by
// their "--name"; the empty string means an unset or invalid custom property or
// an unknown property.
func (s *Style) Get(name string) string {
	if len(name) >= 2 && name[0] == '-' && name[1] == '-' {
		return s.Custom(name)
	}
	p, ok := Lookup(name)
	if !ok {
		return ""
	}
	v := s.GetProp(p)
	if p == pLineHeight && v != "" && v != "normal" && v[len(v)-1] >= '0' && v[len(v)-1] <= '9' {
		// Browsers report a number as the length it multiplies out to under
		// this element's font size. GetProp keeps the number, which is what
		// descendants inherit.
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return pxString(f * s.fontSize)
		}
	}
	return v
}

// GetProp is Get for a known property.
func (s *Style) GetProp(p Prop) string {
	wm, rtl := s.mode()
	p = physical(p, wm, rtl)
	if bgLayerProps[p] {
		return fitLayers(s.getProp(p), s.getProp(pBackgroundImage))
	}
	v := s.getProp(p)
	if v == "" && p == pBackgroundPosition {
		// Set through the background shorthand, the position is held only as
		// its two axes; the shorthand reads as the pair of them, layer by layer
		// (Backgrounds 3 section 3.6).
		return s.joinBackgroundPosition()
	}
	return v
}

// joinBackgroundPosition writes the x and y position lists as one list of
// "x y" layers; "" when either axis has no value.
func (s *Style) joinBackgroundPosition() string {
	bgImages := s.getProp(pBackgroundImage)
	xs := splitTopLevel(fitLayers(s.getProp(pBackgroundPositionX), bgImages))
	ys := splitTopLevel(fitLayers(s.getProp(pBackgroundPositionY), bgImages))
	if len(xs) == 0 || len(xs) != len(ys) {
		return ""
	}
	out := make([]string, len(xs))
	for i := range xs {
		out[i] = xs[i] + " " + ys[i]
	}
	return strings.Join(out, ", ")
}

// getProp computes a property's value without cutting layer lists.
func (s *Style) getProp(p Prop) string {
	s.mu.Lock()
	if v, ok := s.cache[p]; ok {
		s.mu.Unlock()
		return v
	}
	s.mu.Unlock()
	var out string
	if p == pFontSize {
		// Resolved when the style was built, with the monospace basis in it.
		out = pxString(s.fontSize)
		s.mu.Lock()
		if s.cache == nil {
			s.cache = make(map[Prop]string, 8)
		}
		s.cache[p] = out
		s.mu.Unlock()
		return out
	}
	if p == pAnimationDelay {
		// Browsers have animation-delay as a longhand holding the delay list;
		// here it is a shorthand of the start and end delays, and the list is
		// the start delays.
		out = s.GetProp(pAnimationDelayStart)
		s.mu.Lock()
		if s.cache == nil {
			s.cache = make(map[Prop]string, 8)
		}
		s.cache[p] = out
		s.mu.Unlock()
		return out
	}
	if p.IsShorthand() {
		out = s.shorthandString(p)
		s.mu.Lock()
		if s.cache == nil {
			s.cache = make(map[Prop]string, 8)
		}
		s.cache[p] = out
		s.mu.Unlock()
		return out
	}
	// An inherited value is the parent's computed value, so the walk up the
	// ancestors stops at the first style that has it cached and leaves the
	// answer in every style it passed: without that, reading an inherited
	// property on every element of a deeply nested page is quadratic.
	st := s
	var walked []*Style
	kwForm := ""
	for {
		if st != s {
			st.mu.Lock()
			v, ok := st.cache[p]
			form, hasForm := st.kwc[p]
			st.mu.Unlock()
			if hasForm && form != "" {
				kwForm = form
				out = strings.ReplaceAll(form, "currentcolor", s.color.String())
				break
			}
			if ok && (hasForm || !keepsKeyword(p)) {
				out = v
				break
			}
		}
		r := st.resolve(p)
		if len(walked) > 0 {
			// The keyword is what inherits (Color 4 4.4): each element in
			// the chain resolves it against its own color.
			if form := st.keywordForm(p, r); form != "" {
				kwForm = form
				out = strings.ReplaceAll(form, "currentcolor", s.color.String())
				break
			}
		}
		if r.kind == resInherit && st.parent != nil && handlers[p].kind == hBorderWidth && p != pOutlineWidth {
			// Inheriting a border width takes the parent's width before it is
			// dropped for want of a style; the child's own style decides again.
			out = "3px"
			if st.parent != nil {
				out = st.parent.inheritedBorderWidth(p)
			}
			if !st.borderDrawn(p) {
				out = "0px"
			}
			break
		}
		if r.kind == resInherit && st.parent != nil {
			walked = append(walked, st)
			st = st.parent
			continue
		}
		if r.kind == resValue {
			if str, ok := st.finalString(p, r.e); ok {
				out = str
				break
			}
			// invalid at computed-value time: behaves as unset
			if p.Inherited() && st.parent != nil {
				walked = append(walked, st)
				st = st.parent
				continue
			}
		}
		out = st.initialString(p)
		break
	}
	for _, w := range walked {
		if w == s {
			continue
		}
		wout := out
		if kwForm != "" {
			wout = strings.ReplaceAll(kwForm, "currentcolor", w.color.String())
		}
		w.mu.Lock()
		if w.cache == nil {
			w.cache = make(map[Prop]string, 8)
		}
		w.cache[p] = wout
		w.mu.Unlock()
	}
	s.mu.Lock()
	if s.cache == nil {
		s.cache = make(map[Prop]string, 8)
	}
	s.cache[p] = out
	s.mu.Unlock()
	if keepsKeyword(p) {
		// Remember the form children inherit: this element's own value when
		// it has one, else the form it inherited.
		form := kwForm
		if len(walked) == 0 {
			form = s.keywordForm(p, s.resolve(p))
		}
		for _, w := range append(walked, s) {
			w.mu.Lock()
			if w.kwc == nil {
				w.kwc = make(map[Prop]string, 2)
			}
			w.kwc[p] = form
			w.mu.Unlock()
		}
	}
	return out
}

// HasCustom reports whether the custom property has a value, however empty:
// a custom property set to nothing is not the guaranteed-invalid value.
func (s *Style) HasCustom(name string) bool {
	if s.customs == nil {
		return false
	}
	_, ok := s.customs.vals[name]
	return ok
}

// Parent returns the parent element's style (nil for the root).
func (s *Style) Parent() *Style { return s.parent }

// FontSize returns the computed font-size in px.
func (s *Style) FontSize() float64 { return s.fontSize }

// Color returns the computed color property.
func (s *Style) Color() Color { return s.color }

// DeclaredProps returns the properties some declaration set on this element
// (not inherited ones), in table order.
func (s *Style) DeclaredProps() []Prop {
	out := make([]Prop, 0, len(s.last))
	for p := range s.last {
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

var (
	valStyle     *Style
	valStyleOnce sync.Once
)

// validationStyle is a root style with no declarations, used to check typed
// values when a declaration is built.
func validationStyle() *Style {
	valStyleOnce.Do(func() {
		valStyle = Compute(nil, nil, nil)
	})
	return valStyle
}

// initialString is the computed value of p when nothing sets it.
func (s *Style) initialString(p Prop) string {
	switch p {
	case pColor:
		return s.systemColor("canvastext").String()
	}
	txt := p.Initial()
	if p.Name() == "font-family" {
		txt = "serif"
	}
	if isProse(txt) {
		return ""
	}
	v := initialValue(p, txt)
	if v.t == nil {
		return ""
	}
	if str, ok := s.computeValue(p, v); ok {
		return str
	}
	return ""
}

var initialValues = make([]atomic.Pointer[value], len(propTable)+1)

func initialValue(p Prop, txt string) value {
	if v := initialValues[p].Load(); v != nil {
		return *v
	}
	v, ok := textValue(txt)
	if !ok {
		v = value{}
	}
	initialValues[p].Store(&v)
	return v
}

// isProse reports whether a table "initial value" is a sentence rather than a value.
func isProse(s string) bool {
	if s == "" {
		return true
	}
	for _, pre := range []string{"see ", "depends", "n/a", "N/A", "per ", "same ", "as ", "not ", "missing", "computed", "the ", "implementation", "UA", "user agent", "(none)", "varies", "specified"} {
		if strings.HasPrefix(s, pre) {
			return true
		}
	}
	return strings.Contains(s, " the ") || strings.Contains(s, "depends")
}

// shorthandString serializes a shorthand from its longhands' computed values the
// way CSSOM does for the shorthands with a grammar here: box shorthands in their
// shortest 1-4 value form, pairs as one value when both are equal. For a
// shorthand without a grammar it reports the text as declared, if any.
func (s *Style) shorthandString(p Prop) string {
	name := p.Name()
	ls := p.Longhands()
	switch {
	case box4[name] && len(ls) >= 4:
		a, b, c, d := s.GetProp(ls[0]), s.GetProp(ls[1]), s.GetProp(ls[2]), s.GetProp(ls[3])
		switch {
		case a == b && b == c && c == d:
			return a
		case b == d && a == c:
			return a + " " + b
		case b == d:
			return a + " " + b + " " + c
		}
		return a + " " + b + " " + c + " " + d
	case isGapShorthand(name) && len(ls) >= 2:
		return s.gapShorthandString(p)
	case pair2[name] && len(ls) >= 2:
		a, b := s.GetProp(ls[0]), s.GetProp(ls[1])
		if a == b {
			return a
		}
		return a + " " + b
	case name == "white-space" && len(ls) >= 2:
		return serializeWhiteSpace(s.GetProp(ls[0]), s.GetProp(ls[1]))
	case name == "text-wrap" && len(ls) >= 2:
		mode, sty := s.GetProp(ls[0]), s.GetProp(ls[1])
		switch {
		case sty == "auto":
			return mode
		case mode == "wrap":
			return sty
		}
		return mode + " " + sty
	case (name == "line-clamp" || name == "-webkit-line-clamp") && len(ls) >= 3:
		return lineClampString(name[0] == '-', s.GetProp(ls[0]), s.GetProp(ls[1]), s.GetProp(ls[2]))
	case name == "border-radius" && len(ls) >= 4:
		return s.radiusString(ls)
	case name == "grid-lanes" && len(ls) >= 4:
		// The longhands in table order: rows, columns, areas, orientation.
		return lanesString(s.GetProp(ls[0]), s.GetProp(ls[1]), s.GetProp(ls[2]), s.GetProp(ls[3]))
	}
	st := s
	seen := false
	for st != nil {
		i, ok := st.last[p]
		if !ok {
			if !p.Inherited() {
				break
			}
			st = st.parent
			continue
		}
		seen = true
		r := st.resolveHist(i, p.Inherited(), true)
		switch r.kind {
		case resValue:
			if st != s && p == pBoxShadow && !r.e.needsSubst() {
				// An inherited shadow list keeps currentcolor, which this
				// element's own color resolves (Color 4 section 4.4).
				if form, ok := st.shadowString(r.e.v, true, true); ok {
					return strings.ReplaceAll(form, "currentcolor", s.color.String())
				}
			}
			if !r.e.needsSubst() {
				return st.shorthandText(p, r.e.v)
			}
			if v, ok := st.substValue(r.e); ok {
				return st.shorthandText(p, v)
			}
			// Invalid at computed-value time: the property behaves as unset.
			if p.Inherited() {
				st = st.parent
				continue
			}
			return s.initialString(p)
		case resInherit:
			st = st.parent
			continue
		}
		return s.initialString(p)
	}
	if seen {
		return s.initialString(p)
	}
	return ""
}

// shorthandText serializes the value of a shorthand that has no grammar here;
// box-shadow, which Borders 4 made a shorthand, reads back as a computed shadow.
func (s *Style) shorthandText(p Prop, v value) string {
	if p.Name() == "box-shadow" {
		if str, ok := s.shadowValue(v, true); ok {
			return str
		}
	}
	return serializeTokens(v.t, v.lo, v.hi)
}

// Winner says where the computed value of a property came from: the
// declaration that supplied it, or inherited when it is the parent's value,
// or initial when nothing sets it. ok is false for an unknown property and
// for a shorthand, which has no value of its own.
func (s *Style) Winner(name string) (d *Declaration, inherited, initial, ok bool) {
	if len(name) >= 2 && name[0] == '-' && name[1] == '-' {
		if i, has := s.lastCustom[name]; has {
			return s.hist[i].d, false, false, true
		}
		for st := s.parent; st != nil; st = st.parent {
			if _, has := st.lastCustom[name]; has {
				return nil, true, false, true
			}
		}
		return nil, false, true, true
	}
	p, found := Lookup(name)
	if !found || p.IsShorthand() {
		return nil, false, false, false
	}
	wm, rtl := s.mode()
	r := s.resolve(physical(p, wm, rtl))
	switch r.kind {
	case resValue:
		return r.e.d, false, false, true
	case resInherit:
		if s.parent != nil {
			return nil, true, false, true
		}
	}
	return nil, false, true, true
}

// serializeWhiteSpace gives the shortest form of the white-space shorthand for
// the values of its longhands (Text 4 section 3.1).
func serializeWhiteSpace(collapse, wrap string) string {
	switch {
	case collapse == "collapse" && wrap == "wrap":
		return "normal"
	case collapse == "collapse":
		return wrap
	case wrap == "wrap" && collapse == "break-spaces":
		return collapse
	case collapse == "preserve" && wrap == "nowrap":
		return "pre"
	case collapse == "preserve":
		return "pre-wrap"
	case collapse == "preserve-breaks" && wrap == "wrap":
		return "pre-line"
	case wrap == "wrap":
		return collapse
	}
	return collapse + " " + wrap
}

// radiusString serializes border-radius from its four corner longhands: each
// side's horizontal radii, then, after a slash, the vertical ones when any
// differ, every list in its shortest 1-4 value form (Backgrounds 3 section 5.5).
func (s *Style) radiusString(ls []Prop) string {
	var h, v [4]string
	same := true
	for i := 0; i < 4; i++ {
		parts := splitSpace(s.GetProp(ls[i]))
		switch len(parts) {
		case 1:
			h[i], v[i] = parts[0], parts[0]
		case 2:
			h[i], v[i] = parts[0], parts[1]
			same = same && parts[0] == parts[1]
		default:
			return ""
		}
	}
	short := func(a [4]string) string {
		switch {
		case a[0] == a[1] && a[1] == a[2] && a[2] == a[3]:
			return a[0]
		case a[1] == a[3] && a[0] == a[2]:
			return a[0] + " " + a[1]
		case a[1] == a[3]:
			return a[0] + " " + a[1] + " " + a[2]
		}
		return a[0] + " " + a[1] + " " + a[2] + " " + a[3]
	}
	if same {
		return short(h)
	}
	return short(h) + " / " + short(v)
}

// keepsKeyword reports whether the computed value of p can keep the keyword
// currentcolor for its children to inherit: the colour properties, the colour
// lists of the gap rules and text-shadow.
func keepsKeyword(p Prop) bool {
	return keepsCurrentColor(p) || handlers[p].kind == hTextShadow
}

// keywordForm returns the form of this element's cascaded value r of p that
// children inherit, with currentcolor kept as the keyword, or "" when the
// value has none (Color 4 section 4.4).
func (s *Style) keywordForm(p Prop, r resolved) string {
	switch {
	case keepsCurrentColor(p):
		if s.isCurrentColor(p, r) {
			return "currentcolor"
		}
		if r.kind == resValue && !r.e.pending && handlers[p].kind == hGapList {
			if form, ok := s.gapListString(p, r.e.v, true); ok && strings.Contains(form, "currentcolor") {
				return form
			}
		}
	case handlers[p].kind == hTextShadow:
		if r.kind == resValue && !r.e.pending {
			if form, ok := s.shadowString(r.e.v, false, true); ok && strings.Contains(form, "currentcolor") {
				return form
			}
		}
	}
	return ""
}

// keepsCurrentColor reports whether p is a colour property other than color
// itself whose computed value can be the keyword currentcolor.
func keepsCurrentColor(p Prop) bool {
	k := handlers[p].kind
	return (k == hColor || k == hGapList && gapHandlers[p.Name()] == gapColor) && p != pColor
}

// IsCurrentColor reports whether the computed value of a colour property is the
// keyword currentcolor, the element's own or an inherited one.
func (s *Style) IsCurrentColor(name string) bool {
	p, ok := Lookup(name)
	if !ok || !keepsCurrentColor(p) {
		return false
	}
	wm, rtl := s.mode()
	p = physical(p, wm, rtl)
	for st := s; ; st = st.parent {
		r := st.resolve(p)
		if r.kind != resInherit || st.parent == nil {
			return st.isCurrentColor(p, r)
		}
	}
}

// isCurrentColor reports whether the cascaded result r for p on this element
// is the keyword currentcolor: written out, or the property's initial value.
func (s *Style) isCurrentColor(p Prop, r resolved) bool {
	switch r.kind {
	case resInitial:
		// outline-color: auto draws in currentcolor (UI 4), so it inherits as such.
		return p.Initial() == "currentcolor" || p == pOutlineColor
	case resValue:
		v := r.e.v
		return !r.e.pending && v.hi == v.lo+1 && v.t.Kind(v.lo) == css.Ident && asciiEq(v.t.Value(v.lo), "currentcolor")
	}
	return false
}
