package compositor

import (
	"fmt"

	"github.com/stubbedev/lys/wm/internal/render"
)

func (c *Compositor) BuildOffThread() error {
	b, ok := c.renderer.(render.OffThreadBuilder)
	if !ok {
		return nil
	}
	if err := b.BuildOffThread(); err != nil {
		return fmt.Errorf("build the renderer's pipelines off the compositor thread: %w", err)
	}
	return nil
}

func (c *Compositor) redrawIncomplete() error {
	n := c.renderer.Counts().Incomplete
	if n == c.incompletePasses {
		return nil
	}
	c.incompletePasses = n
	for _, sc := range c.scenes {
		sc.invalidate()
		sc.blurs.invalidate()
	}
	for _, w := range c.windows {
		w.jelly.version = 0
	}
	for _, cl := range c.closing {
		cl.jelly.version = 0
	}
	c.DirtyOverviewThumbs()
	if sw := c.switcher; sw != nil {
		for _, t := range sw.thumbs {
			t.dirty = true
		}
	}
	return c.scheduleAll()
}
