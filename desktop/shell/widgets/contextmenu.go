package widgets

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// ContextMenu is a widget.ContextMenu whose entries are built as it
// opens, each enabled exactly when its action applies then.
type ContextMenu struct {
	*widget.ContextMenu
	items func() []widget.MenuItem
}

// NewContextMenu wraps child with a context menu of the entries items
// builds as it opens.
func NewContextMenu(face render.Font, child widget.Widget, items func() []widget.MenuItem) *ContextMenu {
	return &ContextMenu{ContextMenu: widget.NewContextMenu(face, child), items: items}
}

// Items returns the entries the menu opens with now.
func (c *ContextMenu) Items() []widget.MenuItem { return c.items() }

// OpenContextMenu implements widget.ContextMenuOpener.
func (c *ContextMenu) OpenContextMenu(at widget.Point) {
	c.SetItems(c.items()...)
	c.ContextMenu.OpenContextMenu(at)
}

// Gesture implements widget.GestureHandler.
func (c *ContextMenu) Gesture(g widget.Gesture) bool {
	c.SetItems(c.items()...)
	return c.ContextMenu.Gesture(g)
}
