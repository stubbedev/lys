package onehtml

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

// The compiled form of a selector. It is built once from the parser's AST and
// carries what matching would otherwise recompute for every element: folded
// names, static atoms and the facts that let :has() use its caches.

type cList struct {
	items []*cComplex
}

// fast kinds of a relative selector (see matcher.hasFast).
const (
	fastNone uint8 = iota
	fastDesc       // :has(<compound>): a descendant matches
	fastSub        // :has(~ <compound>): a later sibling matches
)

// hasHostForm reports whether any simple selector of l is a host form.
func (l *cList) hasHostForm() bool {
	for _, c := range l.items {
		for i := range c.comps {
			for j := range c.comps[i].simples {
				if c.comps[i].simples[j].hostForm {
					return true
				}
			}
		}
	}
	return false
}

type cComplex struct {
	comps  []cCompound
	spec   selector.Specificity
	never  bool             // invalid forgiving item, "||", or a nesting that cannot match
	pseudo *selector.Simple // the pseudo-element the selector ends in, kept out of comps
	// pkey names the pseudo-element the selector styles, apart from ::slotted()
	// and ::part(): "before", or "before::marker" for a chain (Pseudo-Elements
	// 4, section 4.1). It is empty when the selector selects elements.
	pkey string
	// slotted and part are the ::slotted() and ::part() of the selector, when
	// it has one; they select across a shadow boundary, so the cascade
	// matches them apart from the other pseudo-elements. slottedArg is the
	// compiled argument of ::slotted().
	slotted, part *selector.Simple
	slottedArg    *cList
	fast          uint8
	scoped        bool // mentions :scope or &
}

type cCompound struct {
	comb    selector.Combinator
	simples []cSimple
}

type cSimple struct {
	*selector.Simple
	lname  string    // ASCII-lower-case Name
	atom   atom.Atom // static atom of Name, or 0
	latom  atom.Atom // static atom of lname, or 0
	lvalue string    // ASCII-lower-case Value
	sub    *cList
	ntype  bool // the -of-type pseudo-classes: positions count same-type siblings only
	// hostForm is true for :host, :host() and :host-context(), and for :is(),
	// :where() and :not() with one of them somewhere in their arguments: the
	// selectors that can match a shadow host seen from its own shadow tree.
	hostForm bool
}

type compiler struct{}

func (c *compiler) list(l *selector.List) *cList {
	out := &cList{items: make([]*cComplex, len(l.Items))}
	for i := range l.Items {
		out.items[i] = c.complex(&l.Items[i])
	}
	return out
}

func (c *compiler) complex(x *selector.Complex) *cComplex {
	out := &cComplex{spec: x.Specificity, never: x.Invalid}
	out.comps = make([]cCompound, len(x.Compounds))
	for i := range x.Compounds {
		src := &x.Compounds[i]
		cc := &out.comps[i]
		cc.comb = src.Comb
		if src.Comb == selector.CombColumn {
			out.never = true
		}
		cc.simples = make([]cSimple, 0, len(src.Simples))
		for j := range src.Simples {
			s := &src.Simples[j]
			if s.Kind == selector.KindPseudoElement {
				// Only the last compound may carry one; the parser enforces it.
				out.pseudo = s
				if s.Element != selector.ElementSlotted && s.Element != selector.ElementPart {
					nm := asciiLowerString(s.Name)
					if nm == "scroll-button" && len(s.Args) == 1 {
						nm += "(" + asciiLowerString(s.Args[0].Value) + ")"
					}
					if out.pkey != "" {
						nm = out.pkey + "::" + nm
					}
					out.pkey = nm
				}
				switch s.Element {
				case selector.ElementSlotted:
					out.slotted = s
					if s.Sub != nil {
						out.slottedArg = c.list(s.Sub)
					}
				case selector.ElementPart:
					out.part = s
				}
				continue
			}
			cs := c.simple(s)
			if cs.scopedSimple() {
				out.scoped = true
			}
			cc.simples = append(cc.simples, cs)
			if cs.sub != nil {
				for _, it := range cs.sub.items {
					if it.scoped {
						out.scoped = true
					}
				}
			}
		}
	}
	if x.Relative && len(out.comps) == 1 && len(out.comps[0].simples) > 0 {
		switch out.comps[0].comb {
		case selector.CombDescendant:
			out.fast = fastDesc
		case selector.CombSubsequentSibling:
			out.fast = fastSub
		}
	}
	return out
}

func (s *cSimple) scopedSimple() bool {
	return s.Kind == selector.KindNesting || (s.Kind == selector.KindPseudoClass && s.Class == selector.PseudoScope)
}

func (c *compiler) simple(s *selector.Simple) cSimple {
	cs := cSimple{Simple: s}
	switch s.Kind {
	case selector.KindID, selector.KindClass:
		cs.lname = asciiLowerString(s.Name) // for quirks mode, which folds both
	case selector.KindType, selector.KindAttribute:
		cs.lname = asciiLowerString(s.Name)
		cs.atom = atom.LookupString(s.Name)
		cs.latom = atom.LookupString(cs.lname)
		if s.Kind == selector.KindAttribute {
			cs.lvalue = asciiLowerString(s.Value)
		}
	case selector.KindPseudoClass:
		switch s.Class {
		case selector.PseudoNthOfType, selector.PseudoLastOfType, selector.PseudoFirstOfType, selector.PseudoOnlyOfType, selector.PseudoNthLastOfType:
			cs.ntype = true
		}
	}
	if s.Sub != nil && s.Kind == selector.KindPseudoClass {
		cs.sub = c.list(s.Sub)
	}
	if s.Kind == selector.KindPseudoClass {
		switch s.Class {
		case selector.PseudoHost, selector.PseudoHostContext:
			cs.hostForm = true
		case selector.PseudoIs, selector.PseudoWhere, selector.PseudoNot:
			if cs.sub != nil {
				cs.hostForm = cs.sub.hasHostForm()
			}
		}
	}
	return cs
}

// asciiLowerString folds ASCII upper case only, as the selector and HTML
// specifications ask for.
func asciiLowerString(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; 'A' <= c && c <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				b[j] = lowerASCII(b[j])
			}
			return string(b)
		}
	}
	return s
}
