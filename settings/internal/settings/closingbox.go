package settings

import (
	"github.com/stubbedev/lys/ui/widget"
)

type closingBox struct {
	onBox
	release func()
}

func closingOver(content *widget.Box, release func()) *closingBox {
	c := &closingBox{release: release}
	c.root = rootBox{content, owned{c}}
	return c
}

func (c *closingBox) close() { c.release() }
