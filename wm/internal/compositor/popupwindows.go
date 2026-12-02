package compositor

import "github.com/stubbedev/lys/wm/internal/shell"

func (t xdgToplevel) requestedDecoration() shell.DecorationMode {
	return t.RequestedDecoration()
}

func (xToplevel) requestedDecoration() shell.DecorationMode {
	return shell.DecorationUnstated
}

func (c *Compositor) opener(t toplevel) toplevel {
	client := clientOf(t.Surface())
	if client == nil {
		return nil
	}
	for _, o := range c.shell.Toplevels() {
		if o.Surface() == t.Surface() {
			return nil
		}
		if clientOf(o.Surface()) == client && o.RequestedDecoration() != shell.DecorationUnstated {
			return xdgToplevel{o}
		}
	}
	return nil
}

func (c *Compositor) popupWindow(t toplevel) bool {
	if w := c.windowOf(t); w != nil {
		return w.popupWindow
	}
	mode := t.requestedDecoration()
	if !c.settings.FloatPopupWindows || mode == shell.DecorationUnstated {
		return false
	}
	o := c.opener(t)
	return o != nil && o.requestedDecoration() != mode
}

func (c *Compositor) anchorOf(t toplevel) *window {
	if p := c.windowOf(t.parent()); p != nil {
		return p
	}
	if !c.popupWindow(t) {
		return nil
	}
	if o := c.opener(t); o != nil {
		return c.windowOf(o)
	}
	return nil
}
