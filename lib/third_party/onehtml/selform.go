package onehtml

import "maps"

// FormKind names a piece of form state a document's markup gives an initial
// value to and a user can change.
type FormKind uint8

// The form states.
const (
	// FormChecked is the checkedness of a checkbox or radio button and the
	// selectedness of an option, what :checked reads. Making one radio button
	// of a group checked unchecks the others of its group; making one option
	// of a single-selection select selected deselects the others.
	FormChecked FormKind = iota
	// FormDisabled is whether a control is disabled, what :disabled and
	// :enabled read. On a fieldset it reaches the controls it contains.
	FormDisabled
	// FormIndeterminate is whether a checkbox, radio button or progress bar
	// is indeterminate, what :indeterminate reads.
	FormIndeterminate
)

// FormStates is a set of overrides of form state, as the user's changes to a
// form would be: a checkbox ticked, a control disabled, a checkbox set to
// indeterminate. The zero value overrides nothing, so the markup decides.
// A FormStates is immutable: its With… and Without methods return a new value
// and leave the receiver as it was, so one can be shared between queries and
// style contexts. Two FormStates are equal when they are the same value, not
// when they hold the same overrides.
type FormStates struct {
	p *formOverrides
}

type formKey struct {
	n    Node
	kind FormKind
}

type formOverrides struct {
	m map[formKey]bool
}

// WithChecked returns the states with n's checkedness set to v.
func (f FormStates) WithChecked(n Node, v bool) FormStates { return f.with(n, FormChecked, v) }

// WithDisabled returns the states with n's disabledness set to v.
func (f FormStates) WithDisabled(n Node, v bool) FormStates { return f.with(n, FormDisabled, v) }

// WithIndeterminate returns the states with n's indeterminacy set to v.
func (f FormStates) WithIndeterminate(n Node, v bool) FormStates {
	return f.with(n, FormIndeterminate, v)
}

// Without returns the states with the override of kind on n removed, so the
// markup decides again.
func (f FormStates) Without(n Node, kind FormKind) FormStates {
	if _, ok := f.Get(n, kind); !ok {
		return f
	}
	m := f.clone(0)
	delete(m, formKey{n, kind})
	if len(m) == 0 {
		return FormStates{}
	}
	return FormStates{&formOverrides{m}}
}

// Get returns the override of kind on n and whether there is one.
func (f FormStates) Get(n Node, kind FormKind) (value, ok bool) {
	if f.p == nil || !n.Valid() {
		return false, false
	}
	value, ok = f.p.m[formKey{n, kind}]
	return value, ok
}

// Len returns the number of overrides.
func (f FormStates) Len() int {
	if f.p == nil {
		return 0
	}
	return len(f.p.m)
}

func (f FormStates) equal(g FormStates) bool {
	if f.p == g.p {
		return true
	}
	if f.Len() != g.Len() {
		return false
	}
	return f.Len() == 0 || maps.Equal(f.p.m, g.p.m)
}

func (f FormStates) with(n Node, kind FormKind, v bool) FormStates {
	if !n.Valid() {
		return f
	}
	if old, ok := f.Get(n, kind); ok && old == v {
		return f
	}
	m := f.clone(1)
	m[formKey{n, kind}] = v
	return FormStates{&formOverrides{m}}
}

func (f FormStates) clone(extra int) map[formKey]bool {
	m := make(map[formKey]bool, f.Len()+extra)
	if f.p != nil {
		for k, v := range f.p.m {
			m[k] = v
		}
	}
	return m
}

// override returns the override of kind on element id of the matcher's
// document. Overrides given for nodes of another document are ignored.
func (m *matcher) override(id int32, kind FormKind) (value, ok bool) {
	if m.cfg.forms.p == nil {
		return false, false
	}
	value, ok = m.cfg.forms.p.m[formKey{m.d.h(id), kind}]
	return value, ok
}
