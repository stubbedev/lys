package compositor

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/wm/internal/loop"
)

const TargetTrimAfter = time.Second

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
	c.trim.armed = true
	return c.trim.timer.Arm(TargetTrimAfter)
}

func (c *Compositor) trimDue() error {
	c.trim.armed = false
	if idle := c.clock() - c.trim.last; idle < TargetTrimAfter {
		c.trim.armed = true
		return c.trim.timer.Arm(TargetTrimAfter - idle)
	}
	var errs []error
	for _, sc := range c.scenes {
		errs = append(errs, sc.blurs.dropAbsent())
	}
	c.renderer.TrimTargets()
	return errors.Join(errs...)
}
