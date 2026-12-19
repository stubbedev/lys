package onehtml

import (
	"math"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/cond"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// Container queries (CSS Containment 3, CSS Conditional 5). The cascade does
// not lay anything out: the caller measures the query containers and says how
// big each one is through StyleContext.Containers. Until it does, a container
// has no known size, so a size condition is unknown (and does not match) and
// a container query unit measures the small viewport. [Styles.WithContainerSizes]
// is the step after layout: it gives the styles under the measured sizes and
// names the elements whose style changed.

// ContainerSizer tells the cascade how big a query container is. It is asked
// lazily, only for elements whose computed container-type is size or
// inline-size, and at most once per element for one [Styles].
//
// Implementations are typically a view of the last layout. The cascade only
// reads the sizes: it does not interpret them beyond the container's writing
// mode, which decides which of width and height is the inline size.
type ContainerSizer interface {
	// ContainerSize returns the content-box width and height of the
	// container's principal box in CSS px. ok is false when the box has no
	// size yet (it has not been laid out, or generates no box); the container
	// then answers no size query.
	ContainerSize(container Node) (width, height float64, ok bool)
}

type containerSizerFunc func(Node) (float64, float64, bool)

func (f containerSizerFunc) ContainerSize(n Node) (float64, float64, bool) { return f(n) }

// ContainerSizes adapts a function to a [ContainerSizer]. It returns a pointer
// so a [StyleContext] holding it stays comparable.
func ContainerSizes(fn func(container Node) (width, height float64, ok bool)) ContainerSizer {
	f := containerSizerFunc(fn)
	return &f
}

// cqCond is one @container condition of a rule.
type cqCond struct {
	t         *css.Tokens
	q         cond.ContainerQuery
	needsSize bool      // the condition has a size feature: only size containers can answer
	alts      []*cqCond // a comma-separated list: the conditions, any of which may hold
}

// cqType is the container-type of an element as far as queries are concerned.
type cqType uint8

const (
	cqNone   cqType = iota // not a size container
	cqInline               // inline-size
	cqSize                 // size
)

// cqInfo is what the cascade knows about one potential query container.
type cqInfo struct {
	typ      cqType
	names    []string
	vertical bool
	w, h     float64 // content-box size; valid when sized
	sized    bool
	st       *style.Style
}

type cqKey struct {
	c         *cqCond
	container int32
}

// parseContainerRule reads the prelude of an @container rule.
//
// Conditional 5, "@container": the prelude is a comma-separated list of
// container conditions, each with its own optional name, and the rule applies
// when any of them holds for its container.
func parseContainerRule(t *css.Tokens, lo, hi int) (*cqCond, bool) {
	lo, hi = t.TrimWS(lo, hi)
	comma := false
	for i := lo; i < hi; i = t.Next(i) {
		if t.Kind(i) == css.Comma {
			comma = true
			break
		}
	}
	if comma {
		list := &cqCond{t: t}
		ok := true
		if t.Kind(hi-1) == css.Comma {
			return nil, false
		}
		t.SplitComma(lo, hi, func(a, b int) bool {
			c, good := parseContainerCond(t, a, b)
			if !good {
				ok = false
				return false
			}
			list.alts = append(list.alts, c)
			return true
		})
		if !ok {
			return nil, false
		}
		return list, true
	}
	return parseContainerCond(t, lo, hi)
}

// parseContainerCond reads one container condition: an optional name and a
// query.
func parseContainerCond(t *css.Tokens, lo, hi int) (*cqCond, bool) {
	q, ok := cond.ParseContainerPrelude(t, lo, hi)
	if !ok {
		return nil, false
	}
	return &cqCond{t: t, q: q, needsSize: hasSizeFeature(t, q.Lo, q.Hi)}, true
}

// hasSizeFeature reports whether the condition names a feature other than
// those inside style() and scroll-state().
func hasSizeFeature(t *css.Tokens, lo, hi int) bool {
	type frame struct{ i, hi int }
	stack := []frame{{lo, hi}}
	for len(stack) > 0 && len(stack) < 64 {
		f := &stack[len(stack)-1]
		if f.i >= f.hi {
			stack = stack[:len(stack)-1]
			continue
		}
		i := f.i
		switch t.Kind(i) {
		case css.Function:
			f.i = t.Next(i)
		case css.LParen:
			a, b := t.Inner(i)
			f.i = t.Next(i)
			stack = append(stack, frame{a, b})
		case css.Ident:
			f.i++
			switch css.ASCIILower(t.Value(i)) {
			case "and", "or", "not":
			default:
				return true
			}
		default:
			f.i++
		}
	}
	return len(stack) >= 64
}

// containerOf returns what the cascade knows about element id as a query
// container, computing its style first. The caller holds s.mu.
func (s *Styles) containerOf(id int32) *cqInfo {
	if ci, ok := s.cqInfos[id]; ok {
		return ci
	}
	if s.cqInfos == nil {
		s.cqInfos = map[int32]*cqInfo{}
	}
	st := s.get(id)
	ci := &cqInfo{st: st}
	switch t := st.Get("container-type"); {
	case strings.HasPrefix(t, "size"):
		ci.typ = cqSize
	case strings.HasPrefix(t, "inline-size"):
		ci.typ = cqInline
	}
	if n := st.Get("container-name"); n != "" && n != "none" {
		ci.names = strings.Fields(n)
	}
	wm := st.Get("writing-mode")
	ci.vertical = strings.HasPrefix(wm, "vertical") || strings.HasPrefix(wm, "sideways")
	if ci.typ != cqNone && s.ctx.Containers != nil {
		w, h, ok := s.ctx.Containers.ContainerSize(s.doc.h(id))
		if ok && !math.IsNaN(w) && !math.IsNaN(h) && w >= 0 && h >= 0 {
			ci.w, ci.h, ci.sized = w, h, true
		}
	}
	s.cqInfos[id] = ci
	return ci
}

// nearestContainer finds the closest container, starting at the element itself
// when inclusive (a pseudo-element looks from its originating element) and at
// its parent otherwise, that ok accepts.
func (s *Styles) nearestContainer(id int32, inclusive bool, ok func(*cqInfo) bool) (int32, *cqInfo) {
	d := s.doc
	start := d.nodes[id].parent
	if inclusive {
		start = id
	}
	for a, n := start, 0; a >= 0 && d.nodes[a].kind == ElementNode && n <= len(d.nodes); a, n = d.nodes[a].parent, n+1 {
		if ci := s.containerOf(a); ok(ci) {
			return a, ci
		}
	}
	return -1, nil
}

// containerQueriesMatch reports whether every @container condition holds for
// element n.
func (s *Styles) containerQueriesMatch(conds []*cqCond, n Node, inclusive bool) bool {
	for _, c := range conds {
		if !s.containerCondHolds(c, n, inclusive) {
			return false
		}
	}
	return true
}

// containerCondHolds evaluates one condition, or a list of them, for n.
func (s *Styles) containerCondHolds(c *cqCond, n Node, inclusive bool) bool {
	if c.alts != nil {
		for _, a := range c.alts {
			if s.containerCondHolds(a, n, inclusive) {
				return true
			}
		}
		return false
	}
	id, ci := s.nearestContainer(n.id, inclusive, func(ci *cqInfo) bool {
		if c.needsSize && ci.typ == cqNone {
			return false
		}
		return c.q.Name == "" || slices.Contains(ci.names, c.q.Name)
	})
	if ci == nil {
		return false
	}
	k := cqKey{c, id}
	res, seen := s.cqResults[k]
	if !seen {
		res = s.evalContainer(c, id, ci)
		if s.cqResults == nil {
			s.cqResults = map[cqKey]bool{}
		}
		s.cqResults[k] = res
	}
	return res
}

func (s *Styles) evalContainer(c *cqCond, id int32, ci *cqInfo) bool {
	nan := math.NaN()
	ce := &cond.ContainerEnv{Width: nan, Height: nan, InlineSize: nan, BlockSize: nan, StyleFeature: ci.st.StyleFeature}
	ce.FontSize = ci.st.FontSize()
	// Container units in the condition measure the container above this one.
	up := s.containerFunc(id, false)
	ce.QueryAxis = func(axis int) (float64, bool) { return up(style.CQAxis(axis)) }
	if root := s.rootElement(); root >= 0 {
		ce.RootFontSize = s.get(root).FontSize()
	}
	if ci.sized {
		switch ci.typ {
		case cqSize:
			ce.Width, ce.Height = ci.w, ci.h
			ce.InlineSize, ce.BlockSize = ci.w, ci.h
			if ci.vertical {
				ce.InlineSize, ce.BlockSize = ci.h, ci.w
			}
		case cqInline:
			if ci.vertical {
				ce.Height, ce.InlineSize = ci.h, ci.h
			} else {
				ce.Width, ce.InlineSize = ci.w, ci.w
			}
		}
	}
	env := s.eng.env
	env.Container = ce
	return cond.ContainerMatches(c.t, c.q, &env)
}

// rootElement is the document element, or -1.
func (s *Styles) rootElement() int32 {
	for c := s.doc.nodes[0].first; c >= 0; c = s.doc.nodes[c].next {
		if s.doc.nodes[c].kind == ElementNode {
			return c
		}
	}
	return -1
}

// containerFunc is the lookup the container query units of element id use.
func (s *Styles) containerFunc(id int32, inclusive bool) style.ContainerFunc {
	var res [4]struct {
		px   float64
		ok   bool
		done bool
	}
	return func(axis style.CQAxis) (float64, bool) {
		r := &res[axis]
		if r.done {
			return r.px, r.ok
		}
		r.done = true
		_, ci := s.nearestContainer(id, inclusive, func(ci *cqInfo) bool {
			return ci.typ != cqNone && ci.sized && ci.answers(axis)
		})
		if ci != nil {
			r.px, r.ok = ci.size(axis), true
		}
		return r.px, r.ok
	}
}

// answers reports whether the container's containment covers the axis: size
// containment covers both, inline-size containment only the inline one.
func (ci *cqInfo) answers(axis style.CQAxis) bool {
	if ci.typ == cqSize {
		return true
	}
	switch axis {
	case style.CQInline:
		return true
	case style.CQWidth:
		return !ci.vertical
	case style.CQHeight:
		return ci.vertical
	}
	return false
}

func (ci *cqInfo) size(axis style.CQAxis) float64 {
	switch axis {
	case style.CQWidth:
		return ci.w
	case style.CQHeight:
		return ci.h
	case style.CQInline:
		if ci.vertical {
			return ci.h
		}
		return ci.w
	}
	if ci.vertical {
		return ci.w
	}
	return ci.h
}

// WithContainerSizes returns the styles under another set of container sizes
// and the elements whose computed style differs from the receiver's, in
// document order. Only elements below a container whose size changed are
// looked at: their @container rules are matched again and their container
// query units measured again, and the styles of everything else are kept. The
// receiver is unchanged. It is the step a layout loop takes after measuring:
// compute styles, lay out, give the sizes here, lay out the restyled
// elements again, and repeat until the list is empty.
//
// Only elements whose style was computed before are considered, since any
// other is computed under the new sizes when first read. A container that was
// not asked about before counts as changed when it has a size now.
func (s *Styles) WithContainerSizes(sizer ContainerSizer) (*Styles, []Node) {
	if !s.ok() {
		return nil, nil
	}
	ctx := s.ctx
	ctx.Containers = sizer
	ns := newStyles(s.doc, ctx, s.eng)
	s.mu.Lock()
	copy(ns.styles, s.styles)
	old := slices.Clone(ns.styles)
	computed := make([]int32, 0, len(s.styles))
	for id, st := range s.styles {
		if st != nil {
			computed = append(computed, int32(id))
		}
	}
	s.mu.Unlock()
	d := s.doc
	sizeOf := func(z ContainerSizer, id int32) (w, h float64, ok bool) {
		if z == nil {
			return 0, 0, false
		}
		return z.ContainerSize(d.h(id))
	}
	ns.mu.Lock()
	defer ns.mu.Unlock()
	dirty := map[int32]bool{}
	dropped := map[int32]bool{}
	for _, id := range computed {
		if dropped[id] || ns.styles[id] == nil {
			continue
		}
		st := ns.styles[id]
		if t := st.Get("container-type"); !strings.HasPrefix(t, "size") && !strings.HasPrefix(t, "inline-size") {
			continue
		}
		ow, oh, ook := sizeOf(s.ctx.Containers, id)
		nw, nh, nok := sizeOf(sizer, id)
		if ook == nok && (!ook || ow == nw && oh == nh) {
			continue
		}
		// Everything below the container starts over, pre-order.
		for c := d.nodes[id].first; c >= 0; {
			if d.nodes[c].kind == ElementNode && !dropped[c] {
				if ns.styles[c] != nil {
					dirty[c] = true
				}
				dropped[c] = true
				ns.styles[c] = nil
			}
			if f := d.nodes[c].first; f >= 0 {
				c = f
				continue
			}
			for c >= 0 && c != id && d.nodes[c].next < 0 {
				c = d.nodes[c].parent
			}
			if c < 0 || c == id {
				break
			}
			c = d.nodes[c].next
		}
	}
	var changed []Node
	if len(dirty) > 0 {
		for n := range d.Root().Descendants() {
			if dirty[n.id] && ns.get(n.id) != old[n.id] {
				changed = append(changed, n)
			}
		}
	}
	return ns, changed
}
