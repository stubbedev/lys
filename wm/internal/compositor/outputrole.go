package compositor

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/backend"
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
