package onehtml

import "iter"

// InvalidDeclaration is a declaration that won the cascade for an element but
// has no value for it, because it is invalid at computed-value time (CSS
// Custom Properties 1, section 3.1): a var() whose substituted value does not
// fit the property, a shorthand that does not expand once substituted, a
// custom property that refers to nothing, or one whose value does not fit its
// registered syntax. The property then behaves as if unset.
type InvalidDeclaration struct {
	// Property is the property the declaration names: a shorthand by its own
	// name, a custom property with its "--".
	Property string
	// Value is the declaration's value as written, trimmed.
	Value string
	// Source says where the declaration is.
	Source Source
}

// InvalidDeclarations returns the declarations that won the cascade for the
// element and are invalid at computed-value time, each once, in the order of
// the property table and then of custom property names. A declaration that is
// invalid when it is parsed never takes part in the cascade and is not
// listed. The result is nil for a nil style or when there is none.
func (c *ComputedStyle) InvalidDeclarations() []InvalidDeclaration {
	if c == nil || c.st == nil {
		return nil
	}
	var out []InvalidDeclaration
	for _, d := range c.st.InvalidDeclarations() {
		out = append(out, InvalidDeclaration{Property: d.Name(), Value: d.Text(), Source: sourceOf(d)})
	}
	return out
}

// InvalidDeclarations walks the elements of the document in document order and
// yields each declaration that is invalid at computed-value time for the
// element it applies to (see [ComputedStyle.InvalidDeclarations]). It computes
// the style of every element it passes. Computing is lazy, so this is how to
// get a complete report for a page.
func (s *Styles) InvalidDeclarations() iter.Seq2[Node, InvalidDeclaration] {
	return func(yield func(Node, InvalidDeclaration) bool) {
		if !s.ok() {
			return
		}
		for n := range s.doc.Root().DescendantElements() {
			for _, d := range s.ComputedStyle(n).InvalidDeclarations() {
				if !yield(n, d) {
					return
				}
			}
		}
	}
}
