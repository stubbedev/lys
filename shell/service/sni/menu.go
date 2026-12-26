package sni

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/intconv"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/internal/vardict"
	"github.com/stubbedev/lys/shell/service/trayipc"
)

// MenuIface is the DBusMenu interface tray items publish their menus
// on.
const MenuIface = "com.canonical.dbusmenu"

// ToggleType is a menu row's toggle kind.
type ToggleType uint8

// Toggle types.
const (
	ToggleNone ToggleType = iota
	ToggleCheckmark
	ToggleRadio
)

// parseToggleType maps the toggle-type property; unknown is none.
func parseToggleType(s string) ToggleType {
	switch s {
	case "checkmark":
		return ToggleCheckmark
	case "radio":
		return ToggleRadio
	}
	return ToggleNone
}

// ToggleState is a toggle row's state; ToggleUnknown is the spec's -1.
type ToggleState int8

// Toggle states.
const (
	ToggleUnchecked ToggleState = 0
	ToggleChecked   ToggleState = 1
	ToggleUnknown   ToggleState = -1
)

// parseToggleState maps the toggle-state property.
func parseToggleState(v int32) ToggleState {
	switch v {
	case 0:
		return ToggleUnchecked
	case 1:
		return ToggleChecked
	}
	return ToggleUnknown
}

// MenuItem is one DBusMenu node with its children. The root is the invisible container whose children are
// the menu's rows.
type MenuItem struct {
	ID          int32
	Label       string
	Enabled     bool
	Visible     bool
	Separator   bool
	Toggle      ToggleType
	ToggleState ToggleState
	IconName    string
	// IconData is PNG data (the icon-data property).
	IconData []byte
	// Shortcut is the spec's shortcut list: each entry is modifiers
	// then the key ("Control", "Shift", "q").
	Shortcut [][]string
	Children []MenuItem
}

// Text is the row's label as it reads, the mnemonic underscores that
// lead it dropped.
func (m MenuItem) Text() string { return strings.TrimLeft(m.Label, "_") }

// Shown lists the entries that the menu under root m shows, each before
// those of its submenu: a hidden entry is left out with everything under
// it.
func (m MenuItem) Shown() []trayipc.Entry { return m.appendShown(nil, trayipc.Root, true) }

func (m MenuItem) appendShown(to []trayipc.Entry, parent int32, enabled bool) []trayipc.Entry {
	for _, child := range m.Children {
		if !child.Visible {
			continue
		}
		usable := enabled && child.Enabled
		to = append(to, trayipc.Entry{ID: child.ID, Parent: parent, Label: child.Text(), Enabled: usable, Separator: child.Separator})
		to = child.appendShown(to, child.ID, usable)
	}
	return to
}

// menuNode is one (ia{sv}av) layout node as GetLayout sends it, a child
// in a variant.
type menuNode struct {
	ID       int32
	Props    map[string]dbus.Variant
	Children []dbus.Variant
}

// menuNodeOf is a child as the wire typed it: dbus.Store would rebuild the
// variants of its own children and lose that they are structs.
func menuNodeOf(child dbus.Variant) (menuNode, error) {
	if fields, ok := child.Value().([]any); ok && len(fields) == 3 {
		id, okID := fields[0].(int32)
		props, okProps := fields[1].(map[string]dbus.Variant)
		children, okChildren := fields[2].([]dbus.Variant)
		if okID && okProps && okChildren {
			return menuNode{ID: id, Props: props, Children: children}, nil
		}
	}
	return menuNode{}, fmt.Errorf("the value is a %T of signature %s, not a menu entry (ia{sv}av)", child.Value(), child.Signature())
}

// parseMenuNode is node as a menu shows it. A mistyped property reads as
// absent and a malformed child is left out, each reported to refused.
func parseMenuNode(node menuNode, refused func(error)) MenuItem {
	at := func(err error) { refused(fmt.Errorf("menu entry %d: %w", node.ID, err)) }
	props := vardict.New(node.Props, at)
	item := MenuItem{
		ID:          node.ID,
		Label:       vardict.Value[string](props, "label"),
		Enabled:     vardict.Or(props, "enabled", true),
		Visible:     vardict.Or(props, "visible", true),
		Separator:   vardict.Value[string](props, "type") == "separator",
		Toggle:      parseToggleType(vardict.Value[string](props, "toggle-type")),
		ToggleState: parseToggleState(vardict.Value[int32](props, "toggle-state")),
		IconName:    vardict.Value[string](props, "icon-name"),
		IconData:    vardict.Value[[]byte](props, "icon-data"),
		Shortcut:    vardict.Value[[][]string](props, "shortcut"),
	}
	for i, child := range node.Children {
		kid, err := menuNodeOf(child)
		if err != nil {
			at(fmt.Errorf("child %d: %w", i, err))
			continue
		}
		item.Children = append(item.Children, parseMenuNode(kid, refused))
	}
	return item
}

// menuObject is the item's DBusMenu object; an item without a menu
// has none.
func (a *Actions) menuObject(it Item) (dbus.BusObject, error) {
	if it.MenuPath == "" {
		return nil, fmt.Errorf("sni: %s has no menu", it.Key())
	}
	return a.conn.Object(it.Bus, dbus.ObjectPath(it.MenuPath)), nil
}

// MenuOpening tells the app its menu is about to show (AboutToShow on
// the root, the spec's once per showing) without waiting for the answer,
// so an app slow to answer never holds the menu back: an app that
// changes the layout in answer announces it with LayoutUpdated, which
// reaches the open menu's change feed.
func (a *Actions) MenuOpening(ctx context.Context, it Item) error {
	obj, err := a.menuObject(it)
	if err != nil {
		return err
	}
	if err := obj.CallWithContext(ctx, MenuIface+".AboutToShow", dbus.FlagNoReplyExpected, int32(0)).Err; err != nil {
		return fmt.Errorf("sni: %s AboutToShow 0: %w", it.Key(), err)
	}
	return nil
}

// AboutToShow tells the app the (sub)menu id is about to show, the
// spec's once per showing; needUpdate is the app asking for its layout
// to be read again before it shows.
func (a *Actions) AboutToShow(ctx context.Context, it Item, id int32) (needUpdate bool, err error) {
	obj, err := a.menuObject(it)
	if err != nil {
		return false, err
	}
	if err := obj.CallWithContext(ctx, MenuIface+".AboutToShow", 0, id).Store(&needUpdate); err != nil {
		return false, fmt.Errorf("sni: %s AboutToShow %d: %w", it.Key(), id, err)
	}
	return needUpdate, nil
}

// MenuLayout reads the full layout (GetLayout) without AboutToShow:
// the re-read after a LayoutUpdated or ItemsPropertiesUpdated, which an
// app may itself send in answer to AboutToShow.
func (a *Actions) MenuLayout(ctx context.Context, it Item) (MenuItem, error) {
	obj, err := a.menuObject(it)
	if err != nil {
		return MenuItem{}, err
	}
	var revision uint32
	var layout menuNode
	if err := obj.CallWithContext(ctx, MenuIface+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&revision, &layout); err != nil {
		return MenuItem{}, fmt.Errorf("sni: %s GetLayout: %w", it.Key(), err)
	}
	return parseMenuNode(layout, func(err error) { log.Printf("sni: %s: %v", it.Key(), err) }), nil
}

// MenuClicked sends the clicked event for a row (Event "clicked", data
// 0, the Unix time).
func (a *Actions) MenuClicked(ctx context.Context, it Item, id int32) error {
	obj, err := a.menuObject(it)
	if err != nil {
		return err
	}
	ts := intconv.Clamp[uint32](time.Now().Unix())
	return obj.CallWithContext(ctx, MenuIface+".Event", dbus.FlagNoReplyExpected, id, "clicked", dbus.MakeVariant(int32(0)), ts).Err
}
