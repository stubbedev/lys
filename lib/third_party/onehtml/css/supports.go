package css

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/cond"
	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// SupportsOption configures [SupportsCondition.Evaluate].
type SupportsOption func(*supportsConfig)

type supportsConfig struct {
	selector func(string) bool
}

// WithSelectorSupport decides the selector() terms of a condition: fn receives
// the selector text and reports whether the engine supports it. By default a
// selector is supported when it is one valid complex selector of Selectors 4.
func WithSelectorSupport(fn func(selector string) bool) SupportsOption {
	return func(c *supportsConfig) { c.selector = fn }
}

func probes(c *supportsConfig) *cond.Probes {
	p := &cond.Probes{Declaration: declSupported, Selector: defaultSelector}
	if c != nil && c.selector != nil {
		p.Selector = func(t *icss.Tokens, lo, hi int) bool { return c.selector(t.Text(lo, hi)) }
	}
	return p
}

func declSupported(name string, t *icss.Tokens, lo, hi int) bool {
	_, ok := style.NewDeclaration(name, t, lo, hi, false)
	return ok
}

func defaultSelector(t *icss.Tokens, lo, hi int) bool {
	l, err := selector.ParseTokens(t, lo, hi, &selector.Options{}, false)
	return err == nil && len(l.Items) == 1 && !l.Items[0].Invalid
}

// SupportsCondition is a parsed @supports condition (CSS Conditional 3 and 4):
// "not", "and", "or" and parentheses around (property: value) and selector(...);
// a bare "property: value" is accepted as one declaration, as the supports()
// of an @import rule takes it.
type SupportsCondition struct {
	tk     *icss.Tokens
	lo, hi int
}

// ParseSupports parses the condition of an @supports rule. A malformed
// condition is not an error: it parses, reports [SupportsCondition.Valid]
// false and evaluates to false. The only error is a limit ([ErrLimit]).
func ParseSupports(text string, opts ...ParseOption) (SupportsCondition, error) {
	tk, err := icss.Tokenize(text, options(opts))
	if err != nil {
		return SupportsCondition{}, wrapErr(err)
	}
	lo, hi := tk.TrimWS(0, len(tk.Toks))
	return SupportsCondition{tk, lo, hi}, nil
}

// Valid reports whether the text is a well-formed condition, whatever it
// evaluates to.
func (c SupportsCondition) Valid() bool {
	return c.tk != nil && cond.SupportsValid(c.tk, c.lo, c.hi, probes(nil))
}

// String returns the condition as written, without the whitespace around it.
func (c SupportsCondition) String() string {
	if c.tk == nil {
		return ""
	}
	return c.tk.Text(c.lo, c.hi)
}

// Evaluate reports whether the condition holds: whether the library supports
// the properties and values, and the selectors, it names. A property is
// supported when it is known and the value matches its grammar; a value with
// var() is checked for var() syntax only. An invalid condition is false.
func (c SupportsCondition) Evaluate(opts ...SupportsOption) bool {
	if c.tk == nil {
		return false
	}
	var cfg supportsConfig
	for _, f := range opts {
		if f != nil {
			f(&cfg)
		}
	}
	return cond.SupportsImport(c.tk, c.lo, c.hi, probes(&cfg))
}

// DeclarationSupported reports whether the library knows the property and the
// value matches its grammar, as "@supports (property: value)" asks. A value that
// is beyond the input limit is not supported. [ValidDeclaration] asks the
// question of a declaration in a style rule.
func DeclarationSupported(property, value string) bool {
	tk, err := icss.Tokenize(value, nil)
	if err != nil {
		return false
	}
	lo, hi := tk.TrimWS(0, len(tk.Toks))
	return declSupported(property, tk, lo, hi)
}
