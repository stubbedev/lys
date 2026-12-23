package compositor

import (
	"errors"
	"image"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/wm/internal/surface"
)

func (c *Compositor) contentOf(s *surface.Surface) (wmipc.ContentType, wmipc.ContentSource) {
	if w := c.windowWithSurface(s); w != nil {
		if t := c.decision(w).Content; t != nil {
			return *t, wmipc.ContentFromRule
		}
	}
	return c.contentTypes.Of(s), wmipc.ContentFromClient
}

func (c *Compositor) contentType(s *surface.Surface) wmipc.ContentType {
	t, _ := c.contentOf(s)
	return t
}

func (c *Compositor) restate(w *window) error {
	now := *c.decision(w)
	if now == w.stated {
		return nil
	}
	w.stated = now
	err := c.refreshFrame(w.top)
	s := w.top.Surface()
	if s == nil {
		return err
	}
	whole := []image.Rectangle{{Max: s.Size()}}
	c.contentChanged(s)
	for _, o := range c.outputs {
		if !showsTree(c.shown[o], s) {
			continue
		}
		c.sceneOf(o).damaged(s, whole)
		err = errors.Join(err, c.schedule(o))
	}
	return err
}
