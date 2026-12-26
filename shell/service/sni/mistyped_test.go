package sni

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

func TestAnItemWithMistypedPropertiesIsShownWithoutThem(t *testing.T) {
	bus := dbustest.Start(t)
	store := NewStore()
	var refused dbustest.Var[[]string]
	host, err := newHost(bus.Conn(t), store, dbusx.AnswerTimeout, func(err error) {
		refused.Update(func(r []string) []string { return append(r, err.Error()) })
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close() })
	t.Cleanup(host.WantPixmapSize(22))
	conn := bus.Conn(t)
	props := countedItemProps()
	props.set("Menu", "/MenuBar")
	props.set("ItemIsMenu", "yes")
	props.set("ToolTip", "a tip")
	props.set("OverlayIconPixmap", []string{"overlay"})
	props.set("IconPixmap", wirePixmaps(0xaa, 22))
	if err := conn.Export(props, statusnotifier.ItemPath, dbusx.PropertiesInterface); err != nil {
		t.Fatal(err)
	}
	(&fakeItem{conn: conn}).register(t)
	item := waitItems(t, store, func(i []Item) bool { return len(i) == 1 })[0]
	if item.Title != "first title" || item.MenuPath != "/MenuBar" || !slices.Equal(pixmapWidths(item.IconPixmap), []int32{22}) {
		t.Errorf("item = %+v, want its well-typed properties", item)
	}
	if item.ItemIsMenu || item.Tooltip != (Tooltip{}) || item.OverlayIconPixmap != nil {
		t.Errorf("item = %+v, want nothing of the mistyped properties", item)
	}
	reports := refused.Load()
	for _, name := range []string{"ItemIsMenu", "ToolTip", "OverlayIconPixmap", "IconPixmap"} {
		if !slices.ContainsFunc(reports, func(r string) bool { return strings.Contains(r, "the "+name+" of the item ") }) {
			t.Errorf("reports %q do not name %s", reports, name)
		}
	}
	if len(reports) != 4 {
		t.Errorf("reports %q, want the four bad properties and no other", reports)
	}
}

func TestAMenuWithMistypedEntriesShowsTheRest(t *testing.T) {
	entry := func(id int32, props map[string]dbus.Variant) dbus.Variant {
		return dbus.MakeVariant([]any{id, props, []dbus.Variant{}})
	}
	var refused []string
	menu := parseMenuNode(menuNode{Children: []dbus.Variant{
		entry(1, map[string]dbus.Variant{"label": dbus.MakeVariant("Open"), "enabled": dbus.MakeVariant("no"), "toggle-state": dbus.MakeVariant(int32(1))}),
		dbus.MakeVariant("not an entry"),
		entry(3, map[string]dbus.Variant{"label": dbus.MakeVariant("Quit"), "visible": dbus.MakeVariant(false)}),
	}}, func(err error) { refused = append(refused, err.Error()) })
	if len(menu.Children) != 2 {
		t.Fatalf("children = %+v, want the two entries", menu.Children)
	}
	open, quit := menu.Children[0], menu.Children[1]
	if open.Label != "Open" || !open.Enabled || !open.Visible || open.ToggleState != ToggleChecked || quit.Label != "Quit" || quit.Visible {
		t.Errorf("entries = %+v", menu.Children)
	}
	if len(refused) != 2 || !strings.Contains(refused[0], "menu entry 1: enabled") || !strings.Contains(refused[1], "menu entry 0: child 1") {
		t.Errorf("reports %q, want the mistyped enabled and the malformed child", refused)
	}
}
