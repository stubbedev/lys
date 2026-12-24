package onehtml

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// @position-try rules (CSS Anchor Positioning 1, section 6.4): a named set of
// position declarations that position-try-fallbacks can name.

// PositionTryRule is the winning @position-try rule of a name; see
// [Styles.PositionTry].
type PositionTryRule struct {
	// Name is the rule's dashed identifier, as written (names are
	// case-sensitive).
	Name string
	// Declarations are the rule's declarations the specification accepts, in
	// the order written, with shorthands split into longhands: position-anchor,
	// position-area, the inset and margin properties, the sizing properties
	// and align-self, justify-self and place-self. Declarations of other
	// properties, invalid ones and !important ones are not here. A value may
	// hold anchor() and anchor-size() in the form the computed style gives.
	Declarations []PositionTryDeclaration
	// Origin is the origin of the style sheet that holds the rule.
	Origin Origin
	// Layer is the cascade layer the rule is in, as a dotted path, or "" for
	// the unlayered rules.
	Layer string
}

// PositionTryDeclaration is one declaration of a @position-try rule.
type PositionTryDeclaration struct {
	// Property is the lower-case property name.
	Property string
	// Value is the specified text of the value with its white space trimmed.
	Value string
	// UsesVar is true when the value holds var(), which the rule cannot
	// resolve: the property is then the shorthand as written.
	UsesVar bool
}

type ptRule struct {
	PositionTryRule
	set   *ruleSet
	layer *layerNode
	order int
}

// positionTryAllowed is what section 6.4 lists for the rule body.
func positionTryAllowed(name string) bool {
	switch name {
	case "position-anchor", "position-area", "top", "right", "bottom", "left",
		"inset", "inset-block", "inset-inline", "inset-block-start", "inset-block-end", "inset-inline-start", "inset-inline-end",
		"margin", "margin-block", "margin-inline", "margin-top", "margin-right", "margin-bottom", "margin-left",
		"margin-block-start", "margin-block-end", "margin-inline-start", "margin-inline-end",
		"width", "height", "min-width", "min-height", "max-width", "max-height",
		"block-size", "inline-size", "min-block-size", "min-inline-size", "max-block-size", "max-inline-size",
		"align-self", "justify-self", "place-self":
		return true
	}
	return false
}

// positionTry records the @position-try rule at node n. A rule whose name is
// not a dashed identifier, or that is inside a style rule, does not exist.
func (b *builder) positionTry(n int, layer *layerNode) {
	sh := b.sh
	t := sh.Tokens
	lo, hi := sh.Prelude(n)
	lo, hi = t.TrimWS(lo, hi)
	if lo >= hi || hi != t.Next(lo) || t.Kind(lo) != css.Ident || sh.Nodes[n].Block == css.None {
		return
	}
	name := t.Value(lo)
	if len(name) < 3 || !strings.HasPrefix(name, "--") {
		return
	}
	r := &ptRule{set: b.set, layer: layer, order: len(b.set.pts)}
	r.Name, r.Origin = name, b.set.origin
	for d := range sh.Children(n) {
		if sh.Nodes[d].Kind != css.NodeDeclaration {
			continue
		}
		dec, ok := style.FromNode(sh, d, b.set.dialect)
		if !ok || dec.Important || dec.Custom != "" || !positionTryAllowed(dec.Name()) {
			continue
		}
		if ex := dec.Expansion(); ex != nil {
			for _, l := range ex {
				r.Declarations = append(r.Declarations, PositionTryDeclaration{Property: l.Prop.Name(), Value: l.Text})
			}
			continue
		}
		r.Declarations = append(r.Declarations, PositionTryDeclaration{Property: dec.Name(), Value: dec.Text(), UsesVar: dec.HasVar()})
	}
	b.set.pts = append(b.set.pts, r)
}

// positionTryRules finds the winning rule of every name once, the way the
// keyframes rules are chosen.
func (e *engine) positionTryRules() map[string]*ptRule {
	e.ptOnce.Do(func() {
		type rank struct{ set, layer, order int }
		best := map[string]rank{}
		e.pt = map[string]*ptRule{}
		for si, rs := range e.sets {
			for _, r := range rs.pts {
				k := rank{si, int(rs.layerRank(r.layer, false)), r.order}
				if old, ok := best[r.Name]; ok && (old.set > k.set || old.set == k.set && (old.layer > k.layer || old.layer == k.layer && old.order > k.order)) {
					continue
				}
				best[r.Name] = k
				e.pt[r.Name] = r
			}
		}
		for _, r := range e.pt {
			r.Layer = r.layer.path()
		}
	})
	return e.pt
}

// PositionTry returns the @position-try rule the name (a dashed identifier,
// "--below") refers to: the winning rule among every rule the style sources
// hold, those inside @media, @supports and @layer included when they apply.
// The later rule of a name wins within an origin and layer, an unlayered rule
// beats a layered one, and the author origin beats the user origin. It reports
// false when no rule has the name. The result is shared; do not change it.
func (s *Styles) PositionTry(name string) (*PositionTryRule, bool) {
	if !s.ok() {
		return nil, false
	}
	r, ok := s.eng.positionTryRules()[name]
	if !ok {
		return nil, false
	}
	return &r.PositionTryRule, true
}
