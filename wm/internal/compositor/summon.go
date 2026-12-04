package compositor

import (
	"github.com/stubbedev/lys/wm/internal/wm"
)

func (c *Compositor) summon(a wm.SummonAction) error {
	w := c.summoned(a)
	if w == nil {
		return c.spawn(a.Command, c.shownTarget())
	}
	c.layerFocus = nil
	s, err := c.familyRestored(w)
	if err != nil {
		return err
	}
	if s, err = s.Summon(w.id, c.settings.Autotile, c.settings.Focus.Stacking(c.focusBy)); err != nil {
		return err
	}
	return c.update(s, nil)
}

func (c *Compositor) summoned(a wm.SummonAction) *window {
	for _, w := range c.mruWindows(wm.ScopeAll) {
		if _, placed := c.wm.WorkspaceOf(w.id); placed && a.AppID.MatchString(w.top.AppID()) {
			return w
		}
	}
	return nil
}
