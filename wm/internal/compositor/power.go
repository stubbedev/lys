package compositor

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/output"
	sw "github.com/stubbedev/lys/wm/internal/protocol/server/wayland"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func (c *Compositor) Owner(res *sw.WlOutput) *output.Output {
	return c.layout.Owner(res)
}

func (c *Compositor) Powered(o *output.Output) bool {
	if f := c.powerFades[o]; f != nil && f.dimming() {
		return false
	}
	return o.Backend().State().Lit()
}

func (c *Compositor) SetPower(o *output.Output, on bool) error {
	b := o.Backend()
	st := b.State()
	if !st.Enabled() {
		return fmt.Errorf("compositor: power %s on=%v: the output is disabled", b.Name(), on)
	}
	if on == c.Powered(o) {
		return nil
	}
	var err error
	switch f := c.powerFades[o]; {
	case on && f != nil && f.dimming():
		c.stateChanged()
		err = c.fadeBackOn(o, f)
	case !on && c.animations.Curve(anim.FadeOut) != anim.Instant:
		c.stateChanged()
		err = c.fadeToOff(o, c.animations.Curve(anim.FadeOut))
	default:
		err = c.commitPower(o, on)
	}
	return errors.Join(err, c.power.Changed(o))
}

func (c *Compositor) commitPower(o *output.Output, on bool) error {
	b := o.Backend()
	st := b.State()
	want := backend.PoweredOff
	if on {
		want = backend.PoweredOn
	}
	if on {
		if err := c.settlePanelSaver(o); err != nil {
			return fmt.Errorf("compositor: power %s on=%v: %w", b.Name(), on, err)
		}
		st = b.State()
	}
	st.Power = want
	if err := b.Commit(st); err != nil {
		if on || backend.Fatal(err) {
			return fmt.Errorf("compositor: power %s on=%v: %w", b.Name(), on, err)
		}
		c.report(fmt.Errorf("compositor: power %s off: %w; it stays on", b.Name(), err))
		c.sceneOf(o).invalidate()
		return errors.Join(c.power.Changed(o), c.schedule(o))
	}
	c.stateChanged()
	if on {
		c.fadeInFromOff(o)
		c.sceneOf(o).invalidate()
		return c.schedule(o)
	}
	return errors.Join(c.fifo.Latched(nil), c.confirmLock(), c.throttleDark(o), c.answerHeld(), c.noteSeen(), c.dropCaptures(o, errOutputDark(o)))
}

func (c *Compositor) dpms(e wm.DPMSAction) error {
	targets, err := c.outputsNamed(e.Output)
	if err != nil {
		return err
	}
	var errs []error
	for _, o := range targets {
		on := e.Mode.From(c.Powered(o))
		errs = append(errs, c.SetPower(o, on))
	}
	return errors.Join(errs...)
}

func (c *Compositor) keepOff(name string) error {
	targets, err := c.outputsNamed(name)
	if err != nil {
		return err
	}
	var errs []error
	for _, o := range targets {
		if c.Powered(o) {
			errs = append(errs, c.commitPower(o, false), c.power.Changed(o))
		}
	}
	return errors.Join(errs...)
}

func (c *Compositor) outputsNamed(name string) ([]*output.Output, error) {
	var targets []*output.Output
	for _, o := range c.outputs {
		if name == "" || o.Backend().Name() == name {
			targets = append(targets, o)
		}
	}
	if len(targets) == 0 {
		return nil, errNoOutput(name)
	}
	return targets, nil
}
