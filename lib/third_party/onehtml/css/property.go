package css

import (
	"iter"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// Inheritance says whether a property inherits by default.
type Inheritance uint8

// The values of [Property.Inheritance].
const (
	// InheritanceUnstated: the property table does not say (shorthands
	// whose longhands differ, or a source that is silent).
	InheritanceUnstated Inheritance = iota
	Inherited
	NotInherited
)

// Property is a row of the property table, generated from the CSS
// specifications' property definitions (W3C webref).
type Property struct {
	// Name is the property's name in lower case.
	Name string
	// AliasOf is the property this legacy alias (-webkit-box-shadow) stands
	// for, or "".
	AliasOf string
	// Longhands are the properties a shorthand sets, in table order; nested
	// shorthands appear as themselves. Empty for a longhand.
	Longhands []string
	// ResetLonghands are the longhands a shorthand resets without a way to
	// set them (for example font-size-adjust in font).
	ResetLonghands []string
	// LogicalGroup names the group of logical and physical counterparts the
	// property belongs to ("margin", "inset"), or "".
	LogicalGroup string
	// Inheritance says whether the property inherits by default.
	Inheritance Inheritance
	// Initial is the initial value as the specification writes it: a value
	// where the source gives one, otherwise prose or "" (shorthands, and
	// properties such as font-family whose initial value depends on the
	// user agent).
	Initial string
}

// IsShorthand reports whether the property sets other properties.
func (p Property) IsShorthand() bool { return len(p.Longhands) > 0 }

func propertyOf(in style.PropertyInfo) Property {
	p := Property{Name: in.Name, AliasOf: in.AliasOf, Longhands: in.Longhands,
		ResetLonghands: in.ResetLonghands, LogicalGroup: in.LogicalGroup, Initial: in.Initial}
	switch in.Inherited {
	case 1:
		p.Inheritance = Inherited
	case 0:
		p.Inheritance = NotInherited
	}
	return p
}

// LookupProperty reads the property table by name, ASCII case-insensitively.
// A legacy alias answers with its own row (see [Property.AliasOf]). Custom
// properties are not in the table.
func LookupProperty(name string) (Property, bool) {
	in := style.LookupProperty(name)
	if !in.Known {
		return Property{}, false
	}
	return propertyOf(in), true
}

// Properties iterates over the whole property table in alphabetical order,
// aliases included.
func Properties() iter.Seq[Property] {
	return func(yield func(Property) bool) {
		style.EachProperty(func(in style.PropertyInfo) bool { return yield(propertyOf(in)) })
	}
}

// ExpandStatus says how [ExpandShorthand] fared.
type ExpandStatus uint8

// The outcomes of expanding a value.
const (
	// ExpandNotShorthand: the property is not a shorthand (or unknown).
	ExpandNotShorthand ExpandStatus = iota
	// ExpandDone: the longhands were found.
	ExpandDone
	// ExpandUnsupported: the shorthand has no grammar here; keep its value as
	// written.
	ExpandUnsupported
	// ExpandInvalid: the value does not match the shorthand's grammar.
	ExpandInvalid
	// ExpandPending: the value holds var() and cannot be split until
	// the variables are known.
	ExpandPending
)

// String returns "not-shorthand", "expanded", "not-expanded", "invalid" or
// "pending-substitution".
func (s ExpandStatus) String() string {
	switch s {
	case ExpandDone:
		return "expanded"
	case ExpandUnsupported:
		return "not-expanded"
	case ExpandInvalid:
		return "invalid"
	case ExpandPending:
		return "pending-substitution"
	}
	return "not-shorthand"
}

// Longhand is one longhand of an expanded shorthand.
type Longhand struct {
	Name, Value string
}

// ExpandShorthand splits the value of a shorthand into its leaf longhands
// (nested shorthands flattened, reset-only longhands "initial"), in table
// order. A CSS-wide keyword gives every longhand that keyword. Shorthands
// with a grammar here: the box-edge shorthands (margin, padding, inset,
// border-color and the like), border and its sides, outline, column-rule,
// text-decoration, list-style, font (with the system font keywords),
// font-variant, font-synthesis, background, transition, animation, columns,
// grid-area, grid-row, grid-column and the two-longhand pairs including
// place-content, place-items and place-self; for the others the status is [ExpandUnsupported].
//
// The longhands are nil unless the status is [ExpandDone]. Input over 16 MiB
// is [ExpandInvalid].
func ExpandShorthand(property, value string) ([]Longhand, ExpandStatus) {
	if checkSize(value) != nil {
		return nil, ExpandInvalid
	}
	status, lh := style.ExpandShorthand(property, value)
	out := make([]Longhand, len(lh))
	for i, l := range lh {
		out[i] = Longhand{Name: l.Name, Value: l.Value}
	}
	switch status {
	case "expanded":
		return out, ExpandDone
	case "not-expanded":
		return nil, ExpandUnsupported
	case "invalid":
		return nil, ExpandInvalid
	case "pending-substitution":
		return nil, ExpandPending
	}
	return nil, ExpandNotShorthand
}

// ValidDeclaration reports whether "property: value" is a valid declaration
// of a known property or a custom property, under the property's value
// definition (CSS Syntax §5). A name that is not in the property table, and
// is not a custom property, is not valid. It is the check a style rule's
// declaration gets; [DeclarationSupported] is the same grammar check as
// "@supports (property: value)" evaluates it.
func ValidDeclaration(property, value string) bool {
	return checkSize(value) == nil && style.ValidDeclaration(property, value)
}

// SubstituteVars replaces the var() references in text using custom
// properties, a map from name ("--gap") to value text, following CSS
// Variables 1: fallbacks, nested references, and cycles (a property in a
// cycle is invalid, even where a fallback exists). It returns
// [ErrInvalid] when the result is invalid at computed-value time. The
// substitution never recurses on nesting depth.
func SubstituteVars(text string, custom map[string]string) (string, error) {
	if err := checkSize(text); err != nil {
		return "", err
	}
	out, ok, _ := style.SubstituteVar(text, custom)
	if !ok {
		return "", ErrInvalid
	}
	return out, nil
}

// ResolveCustomProperties computes the custom properties of a set: each
// value with its own var() references substituted. A property in a cycle, or
// one whose references fail, is left out of the result.
func ResolveCustomProperties(custom map[string]string) map[string]string {
	_, _, computed := style.SubstituteVar("0", custom)
	if computed == nil {
		return map[string]string{}
	}
	return computed
}
