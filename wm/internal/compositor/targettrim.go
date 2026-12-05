package compositor

import (
	"time"

	"github.com/stubbedev/lys/wm/internal/loop"
)

const targetTrimAfter = time.Second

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
	return c.trim.timer.Arm(targetTrimAfter)
}

func (c *Compositor) trimDue() error {
	c.trim.armed = false
	if idle := c.clock() - c.trim.last; idle < targetTrimAfter {
		c.trim.armed = true
		return c.trim.timer.Arm(targetTrimAfter - idle)
	}
	c.renderer.TrimTargets()
	return nil
}
