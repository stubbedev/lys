package outputs

import (
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/desktop/service/lyswm"
)

// ErrOff is a change that needs the output on, asked of one that is off.
var ErrOff = errors.New("outputs: the output is off")

// Layout tests and applies whole layouts: a Manager, or a fake.
type Layout interface {
	Test(settings []Setting) error
	Apply(settings []Setting) error
}

// Roles changes what the compositor makes of an output beyond its head:
// whether it mirrors another, and which output is primary.
type Roles interface {
	Mirror(output, source string) error
	Unmirror(output string) error
	SetPrimaryOutput(output string) error
	ClearPrimaryOutput() error
}

// LysWM is Roles over lys-wm's IPC.
type LysWM struct{}

// Mirror makes output show source.
func (LysWM) Mirror(output, source string) error { return lyswm.Mirror(output, source) }

// Unmirror gives output its own workspaces again.
func (LysWM) Unmirror(output string) error { return lyswm.Unmirror(output) }

// SetPrimaryOutput makes output the primary one.
func (LysWM) SetPrimaryOutput(output string) error { return lyswm.SetPrimaryOutput(output) }

// ClearPrimaryOutput leaves no output primary.
func (LysWM) ClearPrimaryOutput() error { return lyswm.ClearPrimaryOutput() }

// View is the outputs as a change finds them: the heads output management
// reports, and the outputs lys-wm reports with their mirrors and the
// primary one. A mirror is among Outputs only: output management leaves
// it out.
type View struct {
	Heads   []Head
	Outputs []wmipc.Output
}

func (v View) output(name string) (wmipc.Output, error) {
	if i := slices.IndexFunc(v.Outputs, func(o wmipc.Output) bool { return o.Name == name }); i >= 0 {
		return v.Outputs[i], nil
	}
	if slices.ContainsFunc(v.Heads, func(h Head) bool { return h.Name == name }) {
		return wmipc.Output{}, fmt.Errorf("%w: %s", ErrOff, name)
	}
	return wmipc.Output{}, errNoOutput(name)
}

// Undo puts back what one change changed.
type Undo func() error

// Control makes one change to one output at a time and returns its Undo.
type Control struct {
	layout Layout
	roles  Roles
}

// NewControl changes heads through layout and roles through roles.
func NewControl(layout Layout, roles Roles) Control {
	return Control{layout: layout, roles: roles}
}

// Edit makes edit to the head named name, testing the layout before it
// applies it; the Undo applies the layout the heads had.
func (c Control) Edit(v View, name string, edit Edit) (Undo, error) {
	next, err := Edited(v.Heads, name, edit)
	if err != nil {
		return nil, err
	}
	if err := c.layout.Test(next); err != nil {
		return nil, err
	}
	if err := c.layout.Apply(next); err != nil {
		return nil, err
	}
	previous := Settings(v.Heads)
	return func() error { return c.layout.Apply(previous) }, nil
}

// Mirror makes the output named name, which is on, show source; the Undo
// puts back what it showed before.
func (c Control) Mirror(v View, name, source string) (Undo, error) {
	o, err := v.output(name)
	if err != nil {
		return nil, err
	}
	if err := c.roles.Mirror(name, source); err != nil {
		return nil, err
	}
	return c.mirrorUndo(o), nil
}

// Unmirror gives the output named name its own workspaces again; the
// Undo makes it mirror what it did.
func (c Control) Unmirror(v View, name string) (Undo, error) {
	o, err := v.output(name)
	if err != nil {
		return nil, err
	}
	if err := c.roles.Unmirror(name); err != nil {
		return nil, err
	}
	return c.mirrorUndo(o), nil
}

func (c Control) mirrorUndo(was wmipc.Output) Undo {
	if was.MirrorOf == "" {
		return func() error { return c.roles.Unmirror(was.Name) }
	}
	return func() error { return c.roles.Mirror(was.Name, was.MirrorOf) }
}

// MakePrimary makes the output named name the primary one; the Undo makes
// primary the one that was, or none.
func (c Control) MakePrimary(v View, name string) (Undo, error) {
	if _, err := v.output(name); err != nil {
		return nil, err
	}
	was := slices.IndexFunc(v.Outputs, func(o wmipc.Output) bool { return o.Primary })
	if err := c.roles.SetPrimaryOutput(name); err != nil {
		return nil, err
	}
	if was < 0 {
		return c.roles.ClearPrimaryOutput, nil
	}
	previous := v.Outputs[was].Name
	return func() error { return c.roles.SetPrimaryOutput(previous) }, nil
}
