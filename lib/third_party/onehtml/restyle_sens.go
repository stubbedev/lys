package onehtml

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"

// What a style rule can notice. Restyling after an edit has to find every
// element whose rule matching the edit can change, and no more. The rules say
// which class names, ids and attributes their selectors read and where in the
// selector they read them: on the element the selector styles, on an
// ancestor of it, on a preceding sibling, or inside :has(). That decides how
// far from an edited element a change can reach.

// chain says what lies between a compound selector and the element the whole
// selector styles: a descendant or child combinator puts the compound on an
// ancestor, a sibling combinator on a preceding sibling.
type chain struct{ sub, sib bool }

// mention is where a class name, id or attribute is read.
type mention struct {
	sub, sib bool // on an ancestor / on a preceding sibling of the styled element
	sibAll   bool // inside the "of S" of :nth-child(): any sibling is affected
	has      bool // inside :has(): the elements :has() is on are affected
}

// structure is where a structural pseudo-class is used.
type structure struct {
	on, sub, sib bool
}

func (s *structure) add(c chain) {
	s.on = true
	s.sub = s.sub || c.sub
	s.sib = s.sib || c.sib
}

// sensitivity is what every rule of an engine reads.
type sensitivity struct {
	class, id, attr map[string]*mention
	state           map[InteractionState]*mention

	nth      structure // :nth-*, and the -of-type pseudo-classes
	firstEnd structure // :first-child, :last-child, :only-child
	empty    structure // :empty
	sibAdj   structure // the + combinator (sub: a descendant combinator lies to its right)
	sibGen   structure // the ~ combinator

	usesHas     bool
	hasSibling  bool // a sibling combinator inside :has()
	hasOuter    bool // a :has() on a compound that is not the styled element
	usesDir     bool // :dir() reads the text of dir=auto elements
	usesFieldse bool // :enabled and :disabled read the first legend of a fieldset
	fullAny     bool // a pseudo-class whose state reaches too far to follow
}

type analyzer struct {
	s      *sensitivity
	sibAll int
}

func newSensitivity(sets []*ruleSet) *sensitivity {
	s := &sensitivity{class: map[string]*mention{}, id: map[string]*mention{}, attr: map[string]*mention{}, state: map[InteractionState]*mention{}}
	a := &analyzer{s: s}
	for _, rs := range sets {
		for _, r := range rs.rules {
			if r.sel != nil && r.sel.list != nil {
				a.list(r.sel.list, chain{}, false)
			}
			if sc := r.scope; sc != nil {
				// The scoping root and limit decide which elements the rule
				// reaches, and every element it reaches is below the root.
				if sc.start != nil && sc.start.list != nil {
					a.list(sc.start.list, chain{sub: true}, false)
				}
				if sc.end != nil && sc.end.list != nil {
					a.list(sc.end.list, chain{sub: true}, false)
				}
			}
		}
	}
	return s
}

func (a *analyzer) list(l *selector.List, outer chain, inHas bool) {
	for i := range l.Items {
		c := &l.Items[i]
		if c.Invalid {
			continue
		}
		run := outer
		for j := len(c.Compounds) - 1; j >= 0; j-- {
			cp := &c.Compounds[j]
			a.compound(cp, run, inHas)
			switch cp.Comb {
			case selector.CombDescendant, selector.CombChild:
				run.sub = true
			case selector.CombNextSibling:
				if inHas {
					a.s.hasSibling = true
				} else {
					a.s.sibAdj.add(run)
				}
				run.sib = true
			case selector.CombSubsequentSibling:
				if inHas {
					a.s.hasSibling = true
				} else {
					a.s.sibGen.add(run)
				}
				run.sib = true
			}
		}
	}
}

func (a *analyzer) compound(cp *selector.Compound, run chain, inHas bool) {
	for i := range cp.Simples {
		sp := &cp.Simples[i]
		switch sp.Kind {
		case selector.KindClass:
			mentionIn(a, a.s.class, asciiLowerString(sp.Name), run, inHas)
		case selector.KindID:
			mentionIn(a, a.s.id, asciiLowerString(sp.Name), run, inHas)
		case selector.KindAttribute:
			mentionIn(a, a.s.attr, asciiLowerString(sp.Name), run, inHas)
		case selector.KindPseudoClass:
			a.pseudo(sp, run, inHas)
		}
	}
}

func mentionIn[K comparable](a *analyzer, m map[K]*mention, key K, run chain, inHas bool) {
	mm := m[key]
	if mm == nil {
		mm = &mention{}
		m[key] = mm
	}
	switch {
	case inHas:
		mm.has = true
	default:
		mm.sub = mm.sub || run.sub
		mm.sib = mm.sib || run.sib
	}
	if a.sibAll > 0 {
		mm.sibAll = true
		mm.sub = mm.sub || run.sub
	}
}

// implicit records an attribute a pseudo-class reads besides the element's
// own: sub for the ancestors', sibAll for the siblings'.
func (a *analyzer) implicit(name string, run chain, inHas, sub, sibAll bool) {
	r := run
	r.sub = r.sub || sub
	if sibAll {
		a.sibAll++
	}
	mentionIn(a, a.s.attr, name, r, inHas)
	if sibAll {
		a.sibAll--
	}
}

func (a *analyzer) pseudo(sp *selector.Simple, run chain, inHas bool) {
	s := a.s
	switch sp.Class {
	case selector.PseudoIs, selector.PseudoWhere, selector.PseudoNot:
		if sp.Sub != nil {
			a.list(sp.Sub, run, inHas)
		}
	case selector.PseudoHas:
		s.usesHas = true
		if run.sub || run.sib || inHas {
			s.hasOuter = true
		}
		if sp.Sub != nil {
			a.list(sp.Sub, run, true)
		}
	case selector.PseudoNthChild, selector.PseudoNthLastChild:
		s.nth.add(run)
		if sp.Sub != nil {
			a.sibAll++
			a.list(sp.Sub, run, inHas)
			a.sibAll--
		}
	case selector.PseudoNthOfType, selector.PseudoNthLastOfType, selector.PseudoFirstOfType,
		selector.PseudoLastOfType, selector.PseudoOnlyOfType, selector.PseudoNthCol, selector.PseudoNthLastCol:
		s.nth.add(run)
	case selector.PseudoFirstChild, selector.PseudoLastChild, selector.PseudoOnlyChild:
		s.firstEnd.add(run)
	case selector.PseudoEmpty:
		s.empty.add(run)
	case selector.PseudoHover:
		mentionIn(a, s.state, StateHover, run, inHas)
	case selector.PseudoActive:
		mentionIn(a, s.state, StateActive, run, inHas)
	case selector.PseudoFocus:
		mentionIn(a, s.state, StateFocus, run, inHas)
	case selector.PseudoFocusVisible:
		mentionIn(a, s.state, StateFocusVisible, run, inHas)
	case selector.PseudoFocusWithin:
		mentionIn(a, s.state, StateFocusWithin, run, inHas)
	case selector.PseudoEnabled, selector.PseudoDisabled:
		s.usesFieldse = true
		a.implicit("disabled", run, inHas, true, false)
	case selector.PseudoBorderAttr:
		a.implicit("border", run, inHas, false, false)
	case selector.PseudoListBox:
		a.implicit("multiple", run, inHas, false, false)
		a.implicit("size", run, inHas, false, false)
	case selector.PseudoLang:
		a.implicit("lang", run, inHas, true, false)
	case selector.PseudoDir:
		s.usesDir = true
		a.implicit("dir", run, inHas, true, false)
	case selector.PseudoReadOnly, selector.PseudoReadWrite:
		a.implicit("contenteditable", run, inHas, true, false)
		a.implicit("readonly", run, inHas, false, false)
		a.implicit("disabled", run, inHas, true, false)
	case selector.PseudoChecked:
		a.implicit("checked", run, inHas, false, true)
		a.implicit("selected", run, inHas, false, true)
	case selector.PseudoValid, selector.PseudoInvalid, selector.PseudoUserValid, selector.PseudoUserInvalid,
		selector.PseudoDefault, selector.PseudoIndeterminate, selector.PseudoTargetWithin, selector.PseudoCurrent,
		selector.PseudoState:
		s.fullAny = true
	}
}

// engineSens returns the engine's sensitivity, built on first use.
func (e *engine) engineSens() *sensitivity {
	e.sensOnce.Do(func() { e.sens = newSensitivity(e.sets) })
	return e.sens
}
