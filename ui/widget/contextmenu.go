package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
)

// ContextMenu gives a region a context menu: a right click anywhere on
// its child, a long press, or the Menu key (Shift+F10) while something
// inside it has the focus opens items as a menu at the pointer -
// submenus, check and radio items and shortcuts included, as Menu
// renders them. It styles as the `contextmenu` element.
type ContextMenu struct {
	composite
	face  render.Font
	items []MenuItem
}

// contextMenuTextPx is a context menu's text size at scale 1.
const contextMenuTextPx = 14

// NewContextMenu wraps child with a context menu of items.
func NewContextMenu(face render.Font, child Widget, items ...MenuItem) *ContextMenu {
	c := &ContextMenu{face: requireFace("widget.NewContextMenu", face), items: slices.Clone(items)}
	c.initComposite(c, child)
	c.boxed = true
	return c
}

func (c *ContextMenu) elementName() (Widget, string) { return c, "contextmenu" }

// SetItems replaces the menu's items.
func (c *ContextMenu) SetItems(items ...MenuItem) { c.items = slices.Clone(items) }

// Items returns the menu's items.
func (c *ContextMenu) Items() []MenuItem { return slices.Clone(c.items) }

// OpenContextMenu implements ContextMenuOpener: the menu opens at at.
func (c *ContextMenu) OpenContextMenu(at Point) {
	if len(c.items) == 0 {
		return
	}
	openContextMenuAt(c, c.face, at, c.items)
}

func openContextMenuAt(from Widget, face render.Font, at Point, items []MenuItem) {
	OpenMenu(from, pointAnchor{X: at.X, Y: at.Y, W: 1, H: 1}, TextFace{Font: face, Px: lengths().PxF(contextMenuTextPx)}, items, MenuOptions{})
}

// Gesture implements GestureHandler: a long press opens the menu where
// the finger is.
func (c *ContextMenu) Gesture(g Gesture) bool {
	if g.Kind != GestureLongPress {
		return false
	}
	c.OpenContextMenu(g.At)
	return true
}

// pointAnchor is a rect a popup opens beside: the pointer's pixel.
type pointAnchor render.Rect

// Bounds implements Boundser.
func (a pointAnchor) Bounds() render.Rect { return render.Rect(a) }
