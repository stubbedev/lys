package onehtml

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"

// SourceKind says what kind of declaration supplied a computed value.
type SourceKind uint8

// The kinds of declaration source.
const (
	// SourceSheet is a declaration of a style rule in a style sheet.
	SourceSheet SourceKind = iota + 1
	// SourceInline is a declaration of the element's style attribute.
	SourceInline
	// SourceHint is a declaration a presentational attribute stands for.
	SourceHint
)

// String returns "sheet", "inline" or "hint".
func (k SourceKind) String() string {
	switch k {
	case SourceSheet:
		return "sheet"
	case SourceInline:
		return "inline"
	case SourceHint:
		return "hint"
	}
	return ""
}

// Source says where the computed value of a property came from.
type Source struct {
	// Initial is true when nothing set the property and its initial value
	// applies; Inherited when the value is the parent's. Kind is zero in both
	// cases, and the fields below are empty.
	Initial, Inherited bool
	// Kind is what kind of declaration supplied the value.
	Kind SourceKind
	// Origin is the origin of the winning declaration: the user agent, the
	// user or the author (a style attribute and a hint are the author's).
	Origin Origin
	// Important is true for a declaration marked !important.
	Important bool
	// Layer is the dotted name of the cascade layer of a sheet rule, empty when
	// unlayered.
	Layer string
	// Selector is the selector list of the winning rule as written. It is
	// empty for a style attribute and a hint.
	Selector string
	// Sheet is the index in [Styles.Sheets] of the sheet the rule is in, and
	// SheetURL its URL (empty for a <style> element and for sheets without
	// one); both are zero for a style attribute and a hint.
	Sheet    int
	SheetURL string
}

// Source reports where the computed value of the property (a longhand, by its
// lower-case name, or a custom property with its "--") came from: the
// declaration that won the cascade, or that it is inherited or the initial
// value. It reports false for an unknown property and for a shorthand, which
// has no value of its own.
//
// The answer says which declaration supplied the value after the cascade; a
// value that is invalid at computed-value time (var() with no value) still
// names the declaration. The Selector is the rule's whole selector list.
func (c *ComputedStyle) Source(name string) (Source, bool) {
	if c == nil || c.st == nil {
		return Source{}, false
	}
	d, inherited, initial, ok := c.st.Winner(name)
	if !ok {
		return Source{}, false
	}
	if d == nil {
		return Source{Inherited: inherited, Initial: initial}, true
	}
	return sourceOf(d), true
}

// sourceOf describes where a declaration came from.
func sourceOf(d *style.Declaration) Source {
	switch {
	case d.Inline:
		return Source{Kind: SourceInline, Origin: OriginAuthor, Important: d.Important}
	case d.Hint:
		return Source{Kind: SourceHint, Origin: OriginAuthor, Important: d.Important}
	}
	out := Source{Kind: SourceSheet, Important: d.Important, Origin: OriginAuthor}
	if r, ok := d.Owner.(*rule); ok {
		out.Origin, out.Selector, out.Layer, out.Sheet = r.set.origin, r.text, r.layer.path(), int(r.sheet)
		out.SheetURL = r.url
	}
	return out
}
