package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// The compositor path: an element whose running transitions and animations
// touch only opacity, transform, translate, rotate and scale gets numeric
// tracks, so a frame can move its transform and opacity items in a retained
// display list without laying anything out and without allocating
// (CSS Transforms 1 section 13, CSS Animations 1 section 3, Compositing 1).
// Anything the numeric form cannot hold (a transform list that does not
// match its neighbour, 3D functions, matrices, other properties) leaves the
// element on the general path, which repaints.

type cfKind uint8

const (
	cfOpacity   cfKind = iota // v[0]
	cfTranslate               // v: x px, x %, y px, y %
	cfScale                   // v: x, y
	cfRotate                  // v[0] degrees
	cfSkew                    // v: x, y degrees
)

// cfn is one function of a transform list, or an opacity.
type cfn struct {
	k cfKind
	v [4]float64
}

const maxCF = 8

// cfList is a short function list held in place.
type cfList struct {
	n int
	f [maxCF]cfn
}

// cfIdentity is the function of the same kind that does nothing.
func cfIdentity(k cfKind) cfn {
	switch k {
	case cfScale:
		return cfn{k: k, v: [4]float64{1, 1}}
	case cfOpacity:
		return cfn{k: k, v: [4]float64{1}}
	}
	return cfn{k: k}
}

func cfFromTfn(f tfn) (cfn, bool) {
	switch f.name {
	case "translate":
		if len(f.a) != 2 {
			return cfn{}, false
		}
		return cfn{k: cfTranslate, v: [4]float64{f.a[0].px, f.a[0].pct, f.a[1].px, f.a[1].pct}}, true
	case "scale":
		if len(f.a) != 2 {
			return cfn{}, false
		}
		return cfn{k: cfScale, v: [4]float64{f.a[0].px, f.a[1].px}}, true
	case "rotate":
		if len(f.a) != 1 {
			return cfn{}, false
		}
		return cfn{k: cfRotate, v: [4]float64{f.a[0].px}}, true
	case "rotate3d":
		if len(f.a) == 4 && f.a[0].px == 0 && f.a[1].px == 0 && f.a[2].px == 1 {
			return cfn{k: cfRotate, v: [4]float64{f.a[3].px}}, true
		}
	case "skew":
		if len(f.a) != 2 {
			return cfn{}, false
		}
		return cfn{k: cfSkew, v: [4]float64{f.a[0].px, f.a[1].px}}, true
	}
	return cfn{}, false
}

func cfListOf(l []tfn) (cfList, bool) {
	var o cfList
	if len(l) > maxCF {
		return o, false
	}
	for _, f := range l {
		c, ok := cfFromTfn(f)
		if !ok {
			return o, false
		}
		o.f[o.n] = c
		o.n++
	}
	return o, true
}

// cfMatch pads the shorter of two lists with identities of the other's kinds
// (CSS Transforms 1 section 9.1) and reports whether the lists then match
// function by function.
func cfMatch(a, b cfList) (cfList, cfList, bool) {
	for i := a.n; i < b.n; i++ {
		a.f[i] = cfIdentity(b.f[i].k)
	}
	for i := b.n; i < a.n; i++ {
		b.f[i] = cfIdentity(a.f[i].k)
	}
	if b.n > a.n {
		a.n = b.n
	}
	b.n = a.n
	for i := 0; i < a.n; i++ {
		if a.f[i].k != b.f[i].k {
			return a, b, false
		}
	}
	return a, b, true
}

func cfMix(a, b *cfList, t float64) cfList {
	var o cfList
	o.n = a.n
	for i := 0; i < a.n; i++ {
		o.f[i].k = a.f[i].k
		for j := 0; j < 4; j++ {
			o.f[i].v[j] = lerp(a.f[i].v[j], b.f[i].v[j], t)
		}
	}
	return o
}

// cIvl is the span between two keyframes of one property.
type cIvl struct {
	off0, off1 float64
	ease       Easing
	a, b       cfList
}

// cTrack is one effect's values for one property.
type cTrack struct {
	eff  *effect
	ivls []cIvl
}

// eval gives the effect's value of the property at host time now, and false
// when the effect gives none (CSS Animations 1 section 3, fill modes).
func (t *cTrack) eval(now float64) (cfList, bool) {
	e := t.eff
	phase, _, p, applies := e.progressAt(e.localTime(now))
	if e.trans {
		iv := &t.ivls[0]
		switch phase {
		case phaseBefore:
			return iv.a, true
		case phaseAfter:
			return iv.b, true
		}
		return cfMix(&iv.a, &iv.b, iv.ease.At(p, false)), true
	}
	if !applies {
		return cfList{}, false
	}
	if len(t.ivls) == 1 && t.ivls[0].off1 < 0 {
		return t.ivls[0].a, true
	}
	// The interval around p, as frameValue picks it.
	i := 0
	for i < len(t.ivls)-1 && t.ivls[i].off1 <= p {
		i++
	}
	iv := &t.ivls[i]
	span := iv.off1 - iv.off0
	local := 0.0
	if span > 0 {
		local = (p - iv.off0) / span
	}
	if p >= 1 && iv.off1 >= 1 {
		local = 1
	}
	return cfMix(&iv.a, &iv.b, iv.ease.At(local, phase == phaseBefore)), true
}

const (
	cpOpacity = iota
	cpTranslate
	cpRotate
	cpScale
	cpTransform
	cpCount
)

var compProps = [cpCount]string{"opacity", "translate", "rotate", "scale", "transform"}

type compProp struct {
	base   cfList
	tracks []cTrack
}

// compRec is what the last paint recorded about the element, the facts the
// patch needs: where its box was and which scopes the painter pushed.
type compRec struct {
	valid  bool
	plain  bool // a 2D transform with no perspective and one fragment
	f      *Fragment
	x, y   float64
	hasT   bool // a transform scope was pushed
	hasG   bool // an opacity group was pushed
	gOther bool // the group exists for a reason other than opacity
	// What the list holds now, to skip patches that change nothing.
	patched bool
	lastM   Matrix
	lastO   float64
}

// compNode is the numeric form of an element's effects.
type compNode struct {
	ok    bool
	props [cpCount]compProp
	rec   compRec
}

// compile builds the numeric tracks of an element, or marks it ineligible.
func (e *animEngine) compile(an *animNode) {
	c := &compNode{}
	old := an.comp
	an.comp = c
	if old != nil {
		c.rec = old.rec
	}
	if an.cs == nil || an.base == nil || an.hidden {
		return
	}
	ctx := e.ctxFor(an.id, an.base, an.cs)
	// Every animated property must be one of the five.
	check := func(name string) (int, bool) {
		for i, n := range compProps {
			if n == name {
				return i, true
			}
		}
		return 0, false
	}
	for pi := range c.props {
		b, ok := compParse(pi, an.cs.Get(compProps[pi]), ctx.u)
		if !ok {
			return
		}
		c.props[pi].base = b
	}
	add := func(x *effect) bool {
		if x.removed {
			return true
		}
		if x.trans {
			pi, ok := check(x.name)
			if !ok {
				return false
			}
			a, ok1 := compParse(pi, x.from, x.ctx.u)
			b, ok2 := compParse(pi, x.to, x.ctx.u)
			if !ok1 || !ok2 {
				return false
			}
			a, b, ok = cfMatch(a, b)
			if !ok {
				return false
			}
			c.props[pi].tracks = append(c.props[pi].tracks, cTrack{eff: x, ivls: []cIvl{{0, 1, x.ease, a, b}}})
			return true
		}
		for _, name := range x.props {
			pi, ok := check(name)
			if !ok {
				return false
			}
			fr := x.frames[name]
			if len(fr) == 0 {
				continue
			}
			lists := make([]cfList, len(fr))
			for i, k := range fr {
				l, ok := compParse(pi, k.val, x.ctx.u)
				if !ok {
					return false
				}
				lists[i] = l
			}
			tr := cTrack{eff: x}
			if len(fr) == 1 {
				tr.ivls = []cIvl{{0, -1, Easing{}, lists[0], lists[0]}}
			} else {
				for i := 0; i+1 < len(fr); i++ {
					a, b, ok := cfMatch(lists[i], lists[i+1])
					if !ok {
						return false
					}
					tr.ivls = append(tr.ivls, cIvl{fr[i].off, fr[i+1].off, fr[i].ease, a, b})
				}
			}
			c.props[pi].tracks = append(c.props[pi].tracks, tr)
		}
		return true
	}
	for _, t := range an.trans {
		if !add(t) {
			return
		}
	}
	for _, x := range an.anims {
		if !add(x) {
			return
		}
	}
	c.ok = true
}

// compParse reads the computed text of one of the five properties.
func compParse(pi int, s string, u unitCtx) (cfList, bool) {
	var o cfList
	s = trimSpace(s)
	switch pi {
	case cpOpacity:
		v, ok := parseNum(s)
		o.n, o.f[0] = 1, cfn{k: cfOpacity, v: [4]float64{v}}
		return o, ok
	case cpTransform:
		l, ok := parseTransformList(s, u)
		if !ok {
			return o, false
		}
		return cfListOf(l)
	case cpTranslate:
		if asciiLower(s) == "none" || s == "" {
			return o, true
		}
		v, ok := parseTranslateProp(s, u)
		if !ok || v[2] != (lp{}) {
			return o, false
		}
		o.n, o.f[0] = 1, cfn{k: cfTranslate, v: [4]float64{v[0].px, v[0].pct, v[1].px, v[1].pct}}
		return o, true
	case cpScale:
		if asciiLower(s) == "none" || s == "" {
			return o, true
		}
		v, ok := parseScaleProp(s)
		if !ok || v[2] != 1 {
			return o, false
		}
		o.n, o.f[0] = 1, cfn{k: cfScale, v: [4]float64{v[0], v[1]}}
		return o, true
	case cpRotate:
		if asciiLower(s) == "none" || s == "" {
			return o, true
		}
		v, ok := parseRotateProp(s)
		if !ok || (v[3] != 0 && (v[0] != 0 || v[1] != 0 || v[2] != 1)) {
			return o, false
		}
		o.n, o.f[0] = 1, cfn{k: cfRotate, v: [4]float64{v[3]}}
		return o, true
	}
	return o, false
}

// value gives a property's list at host time now: the last effect that gives
// one wins, as in evalProp, else the element's own value.
func (c *compNode) value(pi int, now float64) cfList {
	pr := &c.props[pi]
	v := pr.base
	for i := range pr.tracks {
		if x, ok := pr.tracks[i].eval(now); ok {
			v = x
		}
	}
	// A property whose own value is none still needs the identity function
	// when another list is mixed against it; value only reports lists.
	return v
}

// cfAffine multiplies a list's functions into m, percentages against rw, rh.
func cfAffine(m affine, l *cfList, rw, rh float64) affine {
	for i := 0; i < l.n; i++ {
		f := &l.f[i]
		var a affine
		switch f.k {
		case cfTranslate:
			a = affine{1, 0, 0, 1, float64(f.v[1]*rw)/100 + f.v[0], float64(f.v[3]*rh)/100 + f.v[2]}
		case cfScale:
			a = affine{f.v[0], 0, 0, f.v[1], 0, 0}
		case cfRotate:
			r := f.v[0] * math.Pi / 180
			s, c := gomath.Sincos(r)
			a = affine{c, s, -s, c, 0, 0}
		case cfSkew:
			ax, ay := f.v[0]*math.Pi/180, f.v[1]*math.Pi/180
			a = affine{1, gomath.Tan(ay), gomath.Tan(ax), 1, 0, 0}
		default:
			continue
		}
		m = m.mul(a)
	}
	return m
}

// transformAt is the element's translate, rotate, scale and transform
// composed (CSS Transforms 2 section 3), and whether they hold no function
// at all (the element then has no transform).
func (c *compNode) transformAt(now, rw, rh float64) (affine, bool) {
	m := identityAffine
	n := 0
	for _, pi := range [...]int{cpTranslate, cpRotate, cpScale, cpTransform} {
		l := c.value(pi, now)
		n += l.n
		m = cfAffine(m, &l, rw, rh)
	}
	return m, n == 0
}

func (c *compNode) opacityAt(now float64) float64 {
	l := c.value(cpOpacity, now)
	return l.f[0].v[0]
}

// ---- keeping the typed style in step ----

// installStyle puts d, an element's style with its effects applied, in the
// tree. When the element is on the compositor path and d differs from the
// style it has only in transform and opacity, and whether it has a transform
// at all is unchanged (a transform makes the box a containing block for
// fixed descendants, which layout needs), the style is changed in place: no
// node is marked dirty, so no layout follows. Opacity never affects layout.
func (e *animEngine) installStyle(an *animNode, d *Style) {
	p := e.p
	if an.comp == nil {
		e.compile(an)
	}
	cur := p.tree.Style(an.id)
	if an.comp.ok && an.instOK && cur != nil && cur != d && (cur.Transform != "") == (d.Transform != "") &&
		cur.Paint.Perspective == d.Paint.Perspective {
		if cur.Transform != d.Transform || cur.Opacity != d.Opacity {
			cur.Transform, cur.Opacity = d.Transform, d.Opacity
			if b := p.boxOfNode(an.id); b != nil && b.Style != cur {
				b.Style.Transform, b.Style.Opacity = d.Transform, d.Opacity
			}
		}
		return
	}
	an.instOK = an.comp.ok
	p.tree.SetStyle(an.id, d)
}

// ---- patching a display list ----

// recordPaint notes where an animated element was painted. The painter
// calls it for every stacking context.
func (e *animEngine) recordPaint(f *Fragment, x, y float64, plain, hasT, hasG, gOther bool) {
	an := e.nodes[f.Node]
	if an == nil {
		return
	}
	if an.comp == nil {
		e.compile(an)
	}
	r := &an.comp.rec
	if r.valid {
		// Painted twice (a fragmented box): its items cannot be patched by id.
		r.plain = false
		return
	}
	*r = compRec{valid: true, plain: plain, f: f, x: x, y: y, hasT: hasT, hasG: hasG, gOther: gOther}
}

// beginPaint clears the records before a paint.
func (e *animEngine) beginPaint() {
	for _, an := range e.list {
		if an.comp != nil {
			an.comp.rec = compRec{}
		}
	}
}

// endPaint marks every list item current: the paint read the styles at the
// page time.
func (e *animEngine) endPaint() {
	e.paintLayouts = e.p.layouts
	e.paintScroll = e.p.scrollGen
	e.painted = true
	for _, an := range e.list {
		an.listStale = false
	}
}

// PatchAnimations brings the transform and opacity items of l, a list this
// page painted, to the page time without laying anything out: for every
// animated element it replaces the matrix of the element's transform scope
// and the opacity of its group in place, adding the changed area to d (which
// may be nil). It allocates nothing in a steady state.
//
// It reports whether the list needs a full [Page.Paint] instead: the page was
// edited, laid out again or scrolled since l was painted, or an element
// animates something other than transform and opacity, or its animation has
// started or ended in a way that adds or removes a scope. A host loop calls
// SetTime or Advance, then PatchAnimations, and paints again when it answers
// true. l must be the list the last Paint of this page produced, unchanged
// but for earlier patches.
func (p *Page) PatchAnimations(l *DisplayList, d *DamageRegion) (needPaint bool) {
	e := p.anim
	if e == nil {
		return false
	}
	if l.frames {
		// A list that holds nested documents is painted afresh.
		return true
	}
	if !e.painted || e.paintLayouts != p.layouts || e.paintScroll != p.scrollGen || p.tree.dirty || !p.laidOut {
		return true
	}
	now := p.Time()
	for _, an := range e.list {
		if !an.listStale {
			continue
		}
		if !p.tree.valid(an.id) || an.hidden {
			an.listStale = false
			continue
		}
		if an.comp == nil {
			e.compile(an)
		}
		c := an.comp
		r := &c.rec
		if !c.ok || !r.valid || !r.plain {
			needPaint = true
			continue
		}
		rx, ry, rw, rh := boxTransformRef(r.f)
		_ = rx
		_ = ry
		m, empty := c.transformAt(now, rw, rh)
		op := c.opacityAt(now)
		if empty == r.hasT {
			needPaint = true
			continue
		}
		wantG := r.gOther || op < 1
		if wantG != r.hasG {
			needPaint = true
			continue
		}
		if r.hasT {
			mm := Matrix(boxTransformWith(r.f, r.x, r.y, m))
			if !r.patched || mm != r.lastM {
				if l.PatchTransform(MakeItemID(uint32(an.id), partEffect, 0), mm, d) != nil {
					needPaint = true
					continue
				}
				r.lastM = mm
			}
		}
		if r.hasG {
			o := math.Min(math.Max(op, 0), 1)
			if !r.patched || o != r.lastO {
				if l.PatchOpacity(MakeItemID(uint32(an.id), partEffect, 1), o, d) != nil {
					needPaint = true
					continue
				}
				r.lastO = o
			}
		}
		r.patched = true
		an.listStale = false
	}
	return needPaint
}

// LayoutCount is how many times the page has laid out since it was made: a
// host or test sees whether a change cost a layout.
func (p *Page) LayoutCount() int { return p.layouts }

// RepaintCount is how many changes the page has painted without a layout, such
// as an element's restyled in what it paints alone: a [ChangeRepaint] that did
// not raise it is an element pressed or let go, or a scroll.
func (p *Page) RepaintCount() uint64 { return p.repaints }

// boxOfNode is the box made for a node, nil before boxes exist.
func (p *Page) boxOfNode(id NodeID) *Box {
	if int(id) >= len(p.boxOf) {
		return nil
	}
	return p.boxOf[id]
}
