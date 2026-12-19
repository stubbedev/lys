package onehtml

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// registerProperty reads the @property rule at node n (CSS Properties and
// Values API 1, section 3): a custom property name and the descriptors syntax,
// inherits and initial-value. A rule that is not valid is ignored whole.
func (g *gather) registerProperty(sh *css.Sheet, n int) {
	t := sh.Tokens
	lo, hi := sh.Prelude(n)
	lo, hi = t.TrimWS(lo, hi)
	if hi != lo+1 || t.Kind(lo) != css.Ident || sh.Nodes[n].Block == css.None {
		return
	}
	name := t.Value(lo)
	var syntax, initial string
	var hasSyntax, hasInherits, hasInitial, inherits bool
	for d := range sh.Children(n) {
		if sh.Nodes[d].Kind != css.NodeDeclaration {
			continue
		}
		value := strings.TrimSpace(sh.ValueText(d))
		switch css.ASCIILower(sh.NodeName(d)) {
		case "syntax":
			if s, ok := stringToken(value); ok {
				syntax, hasSyntax = s, true
			}
		case "inherits":
			switch css.ASCIILower(value) {
			case "true":
				inherits, hasInherits = true, true
			case "false":
				inherits, hasInherits = false, true
			}
		case "initial-value":
			initial, hasInitial = value, true
		}
	}
	if !hasSyntax || !hasInherits {
		return
	}
	r, ok := style.NewRegistration(name, syntax, inherits, initial, hasInitial)
	if !ok {
		return
	}
	if g.registered == nil {
		g.registered = map[string]*style.Registration{}
	}
	g.registered[name] = r
}

// stringToken returns the value of text when it is one CSS string.
func stringToken(text string) (string, bool) {
	t, err := css.Tokenize(text, nil)
	if err != nil || len(t.Toks) != 1 || t.Kind(0) != css.String {
		return "", false
	}
	return t.Value(0), true
}

// PropertyRegistration is an @property rule: the syntax, inheritance and
// initial value of a registered custom property (CSS Properties and Values API
// 1).
type PropertyRegistration struct {
	// Name is the custom property's name, "--name".
	Name string
	// Syntax is the syntax string as written, "*" for any value.
	Syntax string
	// Inherits is the inherits descriptor.
	Inherits bool
	// InitialValue is the computed initial value; HasInitialValue is false
	// when the rule has none, which only the universal syntax allows.
	InitialValue    string
	HasInitialValue bool
}

// Registrations returns the document's valid @property rules, one per name
// (the last in sheet order wins), sorted by name. A custom property that is
// registered takes its initial value when nothing sets it, does not inherit
// when inherits is false, and has a value that does not match its syntax
// treated as unset; a keyframe that sets it is reported by ResolveAnimations so
// that a caller can interpolate it by its syntax.
func (s *Styles) Registrations() []PropertyRegistration {
	if s == nil || s.eng == nil || s.eng.table == nil {
		return nil
	}
	reg := s.eng.table.Registered()
	out := make([]PropertyRegistration, 0, len(reg))
	for _, r := range reg {
		out = append(out, PropertyRegistration{r.Name, r.Syntax, r.Inherits, r.Initial, r.HasInitial})
	}
	return out
}
