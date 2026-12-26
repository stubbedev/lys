package app

import (
	"errors"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// MenuPopoverConfig declares a menu tree opened as nested popovers.
type MenuPopoverConfig struct {
	// Anchor is the widget the root menu opens beside.
	Anchor widget.Boundser
	// Gravity picks the root menu's side.
	Gravity Gravity
	// Gap is the distance between the anchor and the root menu.
	Gap int
	// SubmenuSide picks the side of its row a submenu opens on: after
	// the row in its reading direction by default (right; left in a
	// right-to-left menu). The compositor flips it when there is no
	// room.
	SubmenuSide SubmenuSide
	// AccelLabel formats every row's Accel for display at every level
	// (widget.Menu.AccelLabel); nil writes it the canonical way,
	// "<Control>r" as Ctrl+R.
	AccelLabel func(accel string) string
	// Face and SizePx paint every level.
	Face   render.Font
	SizePx float64
	// Items is the root level; a row with Items opens a submenu.
	Items []widget.MenuItem
	// OnClosed runs once when the whole menu goes away.
	OnClosed func()
	// Parent, when set, nests the root menu under that open popover: a
	// menu opened from a popover's content.
	Parent *Popover
}

// SubmenuSide is the side of its row a submenu opens on.
type SubmenuSide uint8

// Submenu sides, relative to the menu's reading direction.
const (
	SubmenuAfter SubmenuSide = iota
	SubmenuBefore
)

// gravity resolves the side against the menu's direction.
func (s SubmenuSide) gravity(dir widget.Direction) Gravity {
	if (s == SubmenuAfter) == (dir == widget.DirectionRTL) {
		return GravityLeft
	}
	return GravityRight
}

// MenuPopover is a menu tree presented as nested popovers: GTK's
// PopoverMenu with the NESTED flag, where each submenu is its own
// popover beside its row, its card against its parent's, instead of
// taking the parent's place (MenuStack). A
// submenu opens when its row is hovered, clicked, or entered with
// Right or Enter; hovering a sibling row closes it; Esc or Left closes
// the innermost level only, Left and Right changing places in a
// right-to-left menu; a leaf row closes the whole chain before its
// action runs.
type MenuPopover struct {
	cfg    MenuPopoverConfig
	open   menuOpener
	levels []*menuLevel
}

// menuOpener opens one level's popover.
type menuOpener func(PopoverConfig) (*Popover, error)

// menuLevel is one open menu, its popover's card, and that popover.
type menuLevel struct {
	menu *widget.Menu
	pop  *Popover
}

// OpenMenuPopover opens the root level over host.
func (a *Application) OpenMenuPopover(host Host, cfg MenuPopoverConfig) (*MenuPopover, error) {
	cfg.Items = a.withAccels(cfg.Items)
	if cfg.AccelLabel == nil {
		cfg.AccelLabel = displayAccel
	}
	return openMenuPopover(cfg, func(pc PopoverConfig) (*Popover, error) { return a.OpenPopover(host, pc) })
}

func openMenuPopover(cfg MenuPopoverConfig, open menuOpener) (*MenuPopover, error) {
	if cfg.Anchor == nil || cfg.Face == nil {
		return nil, errors.New("app: a menu popover needs an anchor and a face")
	}
	m := &MenuPopover{cfg: cfg, open: open}
	root := m.newLevel(0, cfg.Items)
	pop, err := open(PopoverConfig{
		Anchor: cfg.Anchor, Content: root.menu, Parent: cfg.Parent, Gravity: cfg.Gravity, Gap: cfg.Gap,
		OnClosed: func() {
			m.levels = nil
			if cfg.OnClosed != nil {
				cfg.OnClosed()
			}
		},
	})
	if err != nil {
		return nil, err
	}
	root.pop = pop
	m.levels = []*menuLevel{root}
	return m, nil
}

// rows wraps a level's items: a leaf closes the whole chain, then
// acts.
func (m *MenuPopover) rows(items []widget.MenuItem) []widget.MenuItem {
	rows := make([]widget.MenuItem, len(items))
	for i, it := range items {
		if run := it.Run(); run != nil && len(it.Items) == 0 {
			it.OnClick = func() {
				m.Dismiss()
				run()
			}
		}
		rows[i] = it
	}
	return rows
}

// newLevel builds the menu for one level; depth is its index in the
// chain.
func (m *MenuPopover) newLevel(depth int, items []widget.MenuItem) *menuLevel {
	menu := widget.NewMenu(widget.TextFace{Font: m.cfg.Face, Px: m.cfg.SizePx}, m.rows(items)...)
	lvl := &menuLevel{menu: menu}
	lvl.menu.AccelLabel = m.cfg.AccelLabel
	lvl.menu.OnDismiss = func() {
		if lvl.pop != nil {
			lvl.pop.Dismiss()
		}
	}
	lvl.menu.OnSubmenu = func(row int, sub []widget.MenuItem) { m.openSubmenu(depth, row, sub) }
	lvl.menu.OnHover = func(row int) {
		if sub := lvl.menu.Items()[row].Items; len(sub) > 0 && lvl.menu.Items()[row].Enabled() {
			m.openSubmenu(depth, row, sub)
			return
		}
		m.closeBelow(depth)
	}
	return lvl
}

// openSubmenu opens row's submenu beside it at depth+1, closing what
// was open deeper; the row whose submenu is already open stays as is.
func (m *MenuPopover) openSubmenu(depth, row int, items []widget.MenuItem) {
	if depth >= len(m.levels) {
		return
	}
	parent := m.levels[depth]
	if parent.menu.OpenRow() == row && depth+1 < len(m.levels) {
		return
	}
	m.closeBelow(depth)
	if open := parent.menu.Items()[row].OnOpen; open != nil {
		open()
	}
	lvl := m.newLevel(depth+1, items)
	pop, err := m.open(PopoverConfig{
		Anchor: AnchorRect(parent.menu.RowBounds(row)), Content: lvl.menu, Parent: parent.pop,
		Gravity: m.cfg.SubmenuSide.gravity(parent.menu.ReadingDirection()), joined: true, styledBy: m.cfg.Anchor,
		OnClosed: func() {
			// Closed on its own (Esc, Left) or with its parent: the chain
			// ends above it.
			if depth+1 < len(m.levels) && m.levels[depth+1] == lvl {
				m.levels = m.levels[:depth+1]
				parent.menu.SubmenuClosed()
			}
		},
	})
	if err != nil {
		return
	}
	lvl.pop = pop
	parent.menu.SubmenuOpened(row)
	m.levels = append(m.levels, lvl)
}

// closeBelow closes every level deeper than depth.
func (m *MenuPopover) closeBelow(depth int) {
	if depth >= len(m.levels) {
		return
	}
	m.levels[depth].pop.closeChildren()
	if len(m.levels) > depth+1 {
		m.levels = m.levels[:depth+1]
	}
	m.levels[depth].menu.SubmenuClosed()
}

// SetItems updates the tree while it is open, in place - the shape a
// live model update takes (a tray application re-publishing its
// menu): every open level takes its new rows, and an open submenu
// stays open while its row still leads to one; where the path broke,
// the levels below close.
func (m *MenuPopover) SetItems(items ...widget.MenuItem) {
	if m.Closed() {
		return
	}
	m.cfg.Items = items
	level := items
	for depth, lvl := range m.levels {
		lvl.menu.SetItems(m.rows(level)...)
		r := lvl.menu.OpenRow()
		if r < 0 || depth+1 >= len(m.levels) {
			return
		}
		if r >= len(level) || len(level[r].Items) == 0 || !level[r].Enabled() {
			m.closeBelow(depth)
			return
		}
		level = level[r].Items
	}
}

// Depth is the number of open levels: 1 with no submenu open, 0 once
// closed.
func (m *MenuPopover) Depth() int { return len(m.levels) }

// Level returns the open menu at depth (0 is the root), nil past the
// chain.
func (m *MenuPopover) Level(depth int) *widget.Menu {
	if depth < 0 || depth >= len(m.levels) {
		return nil
	}
	return m.levels[depth].menu
}

// Dismiss closes the whole chain.
func (m *MenuPopover) Dismiss() {
	if len(m.levels) > 0 {
		m.levels[0].pop.Dismiss()
	}
}

// Closed reports whether the menu has gone away.
func (m *MenuPopover) Closed() bool { return len(m.levels) == 0 || m.levels[0].pop.Closed() }

func (a *Application) withAccels(items []widget.MenuItem) []widget.MenuItem {
	out := slices.Clone(items)
	for i := range out {
		if out[i].Accel == "" && out[i].Action != nil {
			out[i].Accel = a.accels.keysFor(out[i].Action)
		}
		if len(out[i].Items) > 0 {
			out[i].Items = a.withAccels(out[i].Items)
		}
	}
	return out
}

// displayAccel writes an accelerator the canonical way, Ctrl+R; a
// string that does not parse shows as it is.
func displayAccel(accel string) string {
	a, err := ParseAccel(accel)
	if err != nil {
		return accel
	}
	return a.String()
}
