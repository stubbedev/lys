package style

// Support for @keyframes: what a declaration of a keyframe block sets, and
// whether a cascaded value came out invalid once var() was substituted.

// HasVar reports whether the value holds var() (or another substitution
// function), so that its longhands are known only for an element.
func (d *Declaration) HasVar() bool { return d.hasVar }

// LonghandText is one longhand a declaration sets and the text it gets.
type LonghandText struct {
	Prop Prop
	Text string
}

// Expansion returns the longhands a declaration without var() sets, in the
// order the shorthand lists them, each with its value text. A longhand gives
// itself. The expansion of a declaration that holds var() is not known before
// substitution: Expansion returns nil for it, and Leaves names the longhands it
// will set. A shorthand the table has no grammar for also returns nil.
func (d *Declaration) Expansion() []LonghandText {
	if d.hasVar || d.Custom != "" {
		return nil
	}
	if !d.Prop.IsShorthand() {
		return []LonghandText{{d.Prop, d.val.text()}}
	}
	if d.val.kw != wideNone {
		var out []LonghandText
		for _, l := range d.Prop.leaves(nil) {
			out = append(out, LonghandText{l, d.val.text()})
		}
		return out
	}
	var out []LonghandText
	for _, l := range d.exp {
		text := l.v.keyword()
		if l.v.t != nil {
			text = l.v.text()
		}
		if l.p.IsShorthand() {
			for _, q := range l.p.leaves(nil) {
				out = append(out, LonghandText{q, text})
			}
			continue
		}
		out = append(out, LonghandText{l.p, text})
	}
	return out
}

// Leaves returns the longhand properties the declaration sets, shorthands
// expanded all the way down, in table order. It is nil for a custom property.
func (d *Declaration) Leaves() []Prop {
	if d.Custom != "" || d.Prop == 0 {
		return nil
	}
	return d.Prop.leaves(nil)
}

// AnimationLeaves is Leaves for animation: browsers treat box-shadow as one
// longhand, where the property table splits it into box-shadow-color and its
// siblings, so the declaration animates the one property.
func (d *Declaration) AnimationLeaves() []Prop {
	if d.Custom == "" && d.Prop != 0 && d.Prop.Name() == "box-shadow" {
		return []Prop{d.Prop}
	}
	return d.Leaves()
}

// AnimationName is the name browsers give a property in a keyframe: font-stretch,
// not its newer name font-width.
func (p Prop) AnimationName() string {
	if p.Name() == "font-width" {
		return "font-stretch"
	}
	return p.Name()
}

// keyword names the CSS-wide keyword of a value built without tokens.
func (v value) keyword() string {
	switch v.kw {
	case wideInitial:
		return "initial"
	case wideInherit:
		return "inherit"
	case wideUnset:
		return "unset"
	case wideRevert:
		return "revert"
	case wideRevertLayer:
		return "revert-layer"
	}
	return ""
}

// InvalidAtComputedValueTime reports whether the declaration that wins for the
// longhand p holds a var() that makes it invalid at computed-value time
// (Variables 1, section 3.1): the property then behaves as unset.
func (s *Style) InvalidAtComputedValueTime(p Prop) bool {
	wm, rtl := s.mode()
	r := s.resolve(physical(p, wm, rtl))
	if r.kind != resValue {
		return false
	}
	_, ok := s.finalString(p, r.e)
	return !ok
}

// ComputeFresh builds a style like Compute but keeps it out of the table's
// cache: it is for styles that are asked about once.
func (t *Table) ComputeFresh(parent *Style, decls []*Declaration) *Style {
	return Compute(t.ctx, parent, decls)
}

// SpecifiedValue returns the text of the winning declaration's value for the
// longhand p, after var() is substituted: what the author wrote, not the
// computed value. invalid reports a value that is invalid at computed-value
// time. ok is false when no declaration sets p or the winner is a CSS-wide
// keyword, which has no text of its own to report.
func (s *Style) SpecifiedValue(p Prop) (text string, invalid, ok bool) {
	wm, rtl := s.mode()
	r := s.resolve(physical(p, wm, rtl))
	if r.kind != resValue {
		return "", false, false
	}
	v, good := s.effective(p, r.e)
	if !good {
		return "", true, true
	}
	if _, valid := s.finalString(p, r.e); !valid {
		return "", true, true
	}
	return v.text(), false, true
}
