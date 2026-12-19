package cond

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Container queries (CSS Conditional 5, "Container Queries"): the size
// features of @container read the query container, not the viewport. The
// condition grammar is the media query's without a media type, led by an
// optional container name, with style() queries added.

// ContainerEnv describes the query container a condition is evaluated against.
type ContainerEnv struct {
	// Width, Height, InlineSize and BlockSize are the content-box size of the
	// container in px. A size that cannot be queried (the container does not
	// contain that axis, or its size is not known) is NaN, and a feature that
	// reads it is unknown.
	Width, Height, InlineSize, BlockSize float64
	// FontSize is the container's computed font size, which em means in its
	// queries; RootFontSize is the root element's, for rem. Zero means 16.
	FontSize, RootFontSize float64
	// StyleFeature evaluates one style feature, such as "--theme: dark" or
	// "--flag", against the container's computed style. ok is false when the
	// feature is not valid, which makes it unknown.
	StyleFeature func(t *css.Tokens, lo, hi int) (match, ok bool)
	// QueryAxis measures the container query units that appear in the
	// condition's lengths. They do not refer to the container being queried
	// but to the nearest container above it (Containment 3, "Container
	// Relative Lengths"; Conditional 5, "Container Queries"). It returns the
	// size in px of that container along axis 0 (width), 1 (height), 2
	// (inline) or 3 (block), and ok false when no container answers, in which
	// case the small viewport stands in. Nil means no container anywhere.
	QueryAxis func(axis int) (px float64, ok bool)
}

func (c *ContainerEnv) fontSize() float64 {
	if c.FontSize > 0 {
		return c.FontSize
	}
	return 16
}

func (c *ContainerEnv) rootFontSize() float64 {
	if c.RootFontSize > 0 {
		return c.RootFontSize
	}
	return 16
}

// cqPx converts a container query unit in a condition's length to px, against
// the container above the queried one (see QueryAxis).
func (c *ContainerEnv) cqPx(n float64, unit string, env *Env) (float64, bool) {
	u := css.ASCIILower(unit)
	if len(u) < 3 || u[0] != 'c' || u[1] != 'q' {
		return 0, false
	}
	vw, vh := env.width(), env.height()
	fallback := [4]float64{vw, vh, vw, vh}
	get := func(axis int) float64 {
		if c.QueryAxis != nil {
			if px, ok := c.QueryAxis(axis); ok && !math.IsNaN(px) && !math.IsInf(px, 0) {
				return px
			}
		}
		return fallback[axis]
	}
	switch u[2:] {
	case "w":
		return n * get(0) / 100, true
	case "h":
		return n * get(1) / 100, true
	case "i":
		return n * get(2) / 100, true
	case "b":
		return n * get(3) / 100, true
	case "min":
		return n * math.Min(get(2), get(3)) / 100, true
	case "max":
		return n * math.Max(get(2), get(3)) / 100, true
	}
	return 0, false
}

var containerFeatures = map[string]feature{
	"width":       {kind: fNumber, num: func(e *Env) float64 { return e.Container.Width }},
	"height":      {kind: fNumber, num: func(e *Env) float64 { return e.Container.Height }},
	"inline-size": {kind: fNumber, num: func(e *Env) float64 { return e.Container.InlineSize }},
	"block-size":  {kind: fNumber, num: func(e *Env) float64 { return e.Container.BlockSize }},
	"aspect-ratio": {kind: fRatio, num: func(e *Env) float64 {
		w, h := e.Container.Width, e.Container.Height
		if math.IsNaN(w) || math.IsNaN(h) {
			return math.NaN()
		}
		return w / h
	}},
	"orientation": {kind: fEnum, values: []string{"portrait", "landscape"}, enum: func(e *Env) string {
		w, h := e.Container.Width, e.Container.Height
		switch {
		case math.IsNaN(w) || math.IsNaN(h):
			return ""
		case h >= w:
			return "portrait"
		}
		return "landscape"
	}},
}

// feature finds a media feature, or a container feature in a container query.
func (e *Env) feature(name string) (feature, bool) {
	if e.Container != nil {
		f, ok := containerFeatures[name]
		return f, ok
	}
	f, ok := features[name]
	return f, ok
}

// lengthPxEnv is lengthPx with em and rem taken from the container in a
// container query.
func lengthPxEnv(n float64, unit string, env *Env) (float64, bool) {
	if env.Container != nil {
		switch css.ASCIILower(unit) {
		case "em":
			return n * env.Container.fontSize(), true
		case "rem":
			return n * env.Container.rootFontSize(), true
		}
		if px, ok := env.Container.cqPx(n, unit, env); ok {
			return px, true
		}
	}
	return lengthPx(n, unit)
}

// ContainerQuery is a parsed @container prelude: the optional container name
// and the range of tokens holding the condition (empty when only a name was
// given).
type ContainerQuery struct {
	Name   string
	Lo, Hi int
}

// ParseContainerPrelude splits the prelude in tokens [lo, hi) of t into the
// container name and the condition. It reports false when the prelude is
// empty or the name is not a valid one (none, and, or, not and the CSS-wide
// keywords are not).
func ParseContainerPrelude(t *css.Tokens, lo, hi int) (ContainerQuery, bool) {
	lo, hi = t.TrimWS(lo, hi)
	q := ContainerQuery{Lo: lo, Hi: hi}
	if lo >= hi {
		return q, false
	}
	if t.Kind(lo) == css.Ident {
		switch css.ASCIILower(t.Value(lo)) {
		case "none", "and", "or", "not", "initial", "inherit", "unset", "revert", "revert-layer", "default":
			if !t.ValueEquals(lo, "not") {
				return q, false
			}
		default:
			q.Name = t.Value(lo)
			q.Lo = t.SkipWS(lo+1, hi)
		}
	}
	return q, true
}

// ContainerMatches evaluates the condition of q against the container. A
// query with a name only (no condition) is true. The condition's result is
// true only when it is definitely true: unknown counts as false.
func ContainerMatches(t *css.Tokens, q ContainerQuery, env *Env) bool {
	if q.Lo >= q.Hi {
		return true
	}
	if env == nil || env.Container == nil {
		return false
	}
	p := &mp{t: t, i: q.Lo, hi: q.Hi, env: env}
	v, ok := p.condition()
	return ok && p.done() && v == triTrue
}

// styleQuery evaluates the inside of style( ... ): a style feature, or a
// condition of them joined by not, and, or.
func styleQuery(t *css.Tokens, lo, hi int, ce *ContainerEnv) tri {
	lo, hi = t.TrimWS(lo, hi)
	if lo >= hi {
		return triUnknown
	}
	sq := &sqp{t: t, i: lo, hi: hi, ce: ce}
	if k := t.Kind(lo); k != css.LParen && !(k == css.Ident && t.ValueEquals(lo, "not")) {
		return sq.feature(lo, hi)
	}
	v, ok := sq.condition()
	if !ok || !sq.done() {
		return triUnknown
	}
	return v
}

type sqp struct {
	t     *css.Tokens
	i, hi int
	ce    *ContainerEnv
	depth int
}

func (s *sqp) done() bool { s.i = s.t.SkipWS(s.i, s.hi); return s.i >= s.hi }

func (s *sqp) isIdent(w string) bool {
	return s.i < s.hi && s.t.Kind(s.i) == css.Ident && s.t.ValueEquals(s.i, w)
}

func (s *sqp) feature(lo, hi int) tri {
	if s.ce.StyleFeature == nil {
		return triUnknown
	}
	match, ok := s.ce.StyleFeature(s.t, lo, hi)
	if !ok {
		return triUnknown
	}
	return boolTri(match)
}

func (s *sqp) condition() (tri, bool) {
	s.i = s.t.SkipWS(s.i, s.hi)
	if s.isIdent("not") {
		s.i++
		v, ok := s.inParens()
		return triNot(v), ok
	}
	v, ok := s.inParens()
	if !ok {
		return triFalse, false
	}
	op := ""
	for {
		s.i = s.t.SkipWS(s.i, s.hi)
		var w string
		switch {
		case s.isIdent("and"):
			w = "and"
		case s.isIdent("or"):
			w = "or"
		default:
			return v, true
		}
		if op != "" && op != w {
			return triFalse, false
		}
		op = w
		s.i++
		n, ok := s.inParens()
		if !ok {
			return triFalse, false
		}
		if w == "and" {
			v = triAnd(v, n)
		} else {
			v = triOr(v, n)
		}
	}
}

func (s *sqp) inParens() (tri, bool) {
	s.i = s.t.SkipWS(s.i, s.hi)
	if s.i >= s.hi {
		return triFalse, false
	}
	switch s.t.Kind(s.i) {
	case css.LParen:
		lo, hi := s.t.Inner(s.i)
		s.i = s.t.Next(s.i)
		if s.depth >= maxDepth {
			return triUnknown, true
		}
		a, b := s.t.TrimWS(lo, hi)
		if a >= b {
			return triUnknown, true
		}
		if k := s.t.Kind(a); k == css.LParen || (k == css.Ident && s.t.ValueEquals(a, "not")) {
			sub := &sqp{t: s.t, i: a, hi: b, ce: s.ce, depth: s.depth + 1}
			v, ok := sub.condition()
			if ok && sub.done() {
				return v, true
			}
			return triUnknown, true
		}
		return s.feature(a, b), true
	case css.Function:
		s.i = s.t.Next(s.i)
		return triUnknown, true
	}
	return triFalse, false
}
