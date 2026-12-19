package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
)

// ContextMenu gives a region a context menu: a right click anywhere on
// its child, a long press, or the Menu key (Shift+F10) while something
// inside it has the focus opens its entries as a menu at the pointer -
// submenus, check and radio items and shortcuts included, as Menu
// renders them. The entries are built as the menu opens, so each is
// enabled exactly when its action applies then; none open no menu. A
// wrapped Item keeps its place in its ItemGroup's columns. It styles
// as the `contextmenu` element.
type ContextMenu struct {
	composite
	face  render.Font
	items func(at Point) []MenuItem
}

// contextMenuTextPx is a context menu's text size at scale 1.
const contextMenuTextPx = 14

// NewContextMenu wraps child with a context menu of the fixed items.
func NewContextMenu(face render.Font, child Widget, items ...MenuItem) *ContextMenu {
	fixed := slices.Clone(items)
	return NewContextMenuAt(face, child, func(Point) []MenuItem { return fixed })
}

// NewContextMenuFunc wraps child with a context menu of the entries
// items builds each time it opens.
func NewContextMenuFunc(face render.Font, child Widget, items func() []MenuItem) *ContextMenu {
	return NewContextMenuAt(face, child, func(Point) []MenuItem { return items() })
}

// NewContextMenuAt wraps child with a context menu of the entries items
// builds each time it opens at the pixel at: an entry that opens
// something of its own opens it there (AtPoint).
func NewContextMenuAt(face render.Font, child Widget, items func(at Point) []MenuItem) *ContextMenu {
	c := &ContextMenu{face: requireFace("widget.NewContextMenu", face), items: items}
	c.initComposite(c, child)
	c.boxed = true
	return c
}

func (c *ContextMenu) elementName() (Widget, string) { return c, "contextmenu" }

// Items returns the entries the menu opens with now over its middle,
// where the Menu key opens it.
func (c *ContextMenu) Items() []MenuItem {
	b := c.Bounds()
	return c.items(Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
}

func (c *ContextMenu) item() *Item { return itemOf(c.root) }

// OpenContextMenu implements ContextMenuOpener: the menu opens at at.
func (c *ContextMenu) OpenContextMenu(at Point) { OpenContextMenuAt(c, c.face, at, c.items(at)) }

// OpenContextMenuAt opens items, labelled in face, as from's context
// menu at the pointer's pixel at; no items open nothing.
func OpenContextMenuAt(from Widget, face render.Font, at Point, items []MenuItem) {
	if len(items) == 0 {
		return
	}
	OpenMenu(from, AtPoint(at), TextFace{Font: face, Px: lengths().PxF(contextMenuTextPx)}, items, MenuOptions{})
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

// AtPoint is the pixel at as what a popup opens beside: where a context
// menu opened, for what one of its entries opens.
func AtPoint(at Point) Boundser { return pointAnchor{X: at.X, Y: at.Y, W: 1, H: 1} }

// pointAnchor is a rect a popup opens beside: the pointer's pixel.
type pointAnchor render.Rect

// Bounds implements Boundser.
func (a pointAnchor) Bounds() render.Rect { return render.Rect(a) }
