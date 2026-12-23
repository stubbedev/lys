package compositor

import (
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
)

const (
	TargetTrimAfter = time.Second
	DeviceTrimAfter = 5 * time.Second
)

type targetTrim struct {
	timer *loop.Timer
	armed bool
	last  time.Duration
}

func (c *Compositor) keepTargets() error {
	c.trim.last = c.clock()
	if c.trim.armed {
		return nil
	}
	return c.armTrim(TargetTrimAfter)
}

func (c *Compositor) armTrim(after time.Duration) error {
	c.trim.armed = true
	return c.trim.timer.Arm(after)
}

func (c *Compositor) trimDue() error {
	c.trim.armed = false
	idle := c.clock() - c.trim.last
	if idle < TargetTrimAfter {
		return c.armTrim(TargetTrimAfter - idle)
	}
	var errs []error
	for _, sc := range c.scenes {
		errs = append(errs, sc.blurs.dropAbsent())
	}
	c.renderer.TrimTargets()
	device, ok := c.renderer.(render.DeviceTrimmer)
	switch {
	case !ok:
	case idle < DeviceTrimAfter:
		errs = append(errs, c.armTrim(DeviceTrimAfter-idle))
	default:
		if err := device.TrimDevice(); err != nil {
			c.report(fmt.Errorf("compositor: trim the renderer's device after %v without a frame: %w", idle, err))
		}
	}
	return errors.Join(errs...)
}
