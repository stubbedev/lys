package settings

import (
	"github.com/stubbedev/lys/ui/widget"
)

type closingBox struct {
	*widget.Box
	release func()
}

func (c *closingBox) close() { c.release() }
