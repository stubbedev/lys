package compositor

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/ipc"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func (c *Compositor) connected() []backend.Output {
	out := make([]backend.Output, 0, len(c.outputs)+len(c.mirrors)+len(c.disabled)+len(c.stalled))
	for _, o := range c.outputs {
		out = append(out, o.Backend())
	}
	for _, m := range c.mirrors {
		out = append(out, m.out)
	}
	return append(out, c.unplaced()...)
}

func (c *Compositor) connectedNamed(name string) (backend.Output, error) {
	all := c.connected()
	if i := slices.IndexFunc(all, func(b backend.Output) bool { return b.Name() == name }); i >= 0 {
		return all[i], nil
	}
	return nil, errNoOutput(name)
}

func (c *Compositor) showsDesktop(overrides map[string]OutputRule, b backend.Output) bool {
	rule := c.configuredRuleIn(overrides, b)
	return !rule.Disabled && rule.Mirror == nil
}

func (c *Compositor) keepsAnOutputLit(overrides map[string]OutputRule) error {
	if slices.ContainsFunc(c.connected(), func(b backend.Output) bool { return c.showsDesktop(overrides, b) }) {
		return nil
	}
	return wmipc.ErrNoOutputLit
}

func (c *Compositor) overridesToChange() map[string]OutputRule {
	overrides := maps.Clone(c.outputOverrides)
	if overrides == nil {
		return map[string]OutputRule{}
	}
	return overrides
}

func (c *Compositor) applyOverrides(overrides map[string]OutputRule) error {
	previous := c.outputOverrides
	c.outputOverrides = overrides
	if err := c.applyOutputRules(); err != nil {
		c.outputOverrides = previous
		return errors.Join(err, c.applyOutputRules())
	}
	return nil
}

func (c *Compositor) mirror(a wm.MirrorAction) error {
	b, err := c.connectedNamed(a.Output)
	if err != nil {
		return err
	}
	source, err := c.connectedNamed(a.Source)
	if err != nil {
		return err
	}
	overrides := c.overridesToChange()
	rule := c.configuredRule(b)
	rule.Mirror, rule.Disabled = &wm.OutputMatch{Name: a.Source}, false
	overrides[b.Name()] = rule
	if err := c.keepsAnOutputLit(overrides); err != nil {
		return err
	}
	if !c.showsDesktop(overrides, source) {
		return fmt.Errorf("output %s cannot mirror %s, which would not show the desktop", a.Output, a.Source)
	}
	return c.applyOverrides(overrides)
}

func (c *Compositor) unmirror(a wm.UnmirrorAction) error {
	b, err := c.connectedNamed(a.Output)
	if err != nil {
		return err
	}
	rule := c.configuredRule(b)
	if rule.Mirror == nil {
		return nil
	}
	rule.Mirror = nil
	overrides := c.overridesToChange()
	overrides[b.Name()] = rule
	return c.applyOverrides(overrides)
}

// OutputModes tells what every connected output can show, mirrors and those
// that are off included.
func (c *Compositor) OutputModes() []wmipc.OutputModes {
	connected := c.connected()
	off := c.unplaced()
	out := make([]wmipc.OutputModes, len(connected))
	for i, b := range connected {
		enabled, current := !slices.Contains(off, b), b.State().Mode
		modes := make([]wmipc.OfferedMode, len(b.Modes()))
		for j, m := range b.Modes() {
			modes[j] = wmipc.OfferedMode{
				Width: m.Size.X, Height: m.Size.Y, RefreshMHz: m.RefreshMHz,
				Preferred: m.Preferred,
				Current:   enabled && m.Size == current.Size && m.RefreshMHz == current.RefreshMHz,
			}
		}
		out[i] = wmipc.OutputModes{Output: b.Name(), Description: b.Description(), Enabled: enabled, Modes: modes}
	}
	slices.SortFunc(out, func(a, b wmipc.OutputModes) int { return strings.Compare(a.Output, b.Output) })
	return out
}

// SetOutput changes an output's rule until the next reload.
func (c *Compositor) SetOutput(change ipc.OutputChange) error {
	b, err := c.connectedNamed(change.Name)
	if err != nil {
		return err
	}
	rule := c.configuredRule(b)
	if change.Enabled != nil {
		rule.Disabled = !*change.Enabled
	}
	if change.Mode != nil {
		mode := ExactMode(*change.Mode)
		if _, err := mode.choose(b.Modes(), b.State().Mode); err != nil {
			return fmt.Errorf("output %s: %w", change.Name, err)
		}
		rule.Mode = mode
	}
	if change.Scale != 0 {
		if rule.Scale, err = output.ParseScale(change.Scale); err != nil {
			return fmt.Errorf("output %s: %w", change.Name, err)
		}
	}
	if change.Transform != nil {
		rule.Transform = change.Transform
	}
	overrides := c.overridesToChange()
	overrides[b.Name()] = rule
	if err := c.keepsAnOutputLit(overrides); err != nil {
		return err
	}
	return c.applyOverrides(overrides)
}

func (c *Compositor) setPrimary(match *wm.OutputMatch) {
	c.primaryOutput = match
	c.stateChanged()
}

func (c *Compositor) makePrimary(a wm.PrimaryOutputAction) error {
	if _, err := c.connectedNamed(a.Output); err != nil {
		return err
	}
	if !slices.ContainsFunc(c.outputs, func(o *output.Output) bool { return o.Backend().Name() == a.Output }) {
		return fmt.Errorf("output %s is off or mirrors another, so it cannot be primary", a.Output)
	}
	c.setPrimary(&wm.OutputMatch{Name: a.Output})
	return nil
}

func errNoOutput(name string) error {
	return wmipc.NotFound("no output %q", name)
}
