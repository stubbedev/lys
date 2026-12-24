package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
)

func newTestContextMenu(t *testing.T) (*ContextMenu, *Button, *fakeSurfaceHost) {
	t.Helper()
	face := goldenFace(t)
	inner := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Right click here", 0), 8, 8)
	c := NewContextMenu(face, NewBox(Column, 0, 20).Append(inner, false),
		MenuItem{Label: "Back", Accel: "<Alt>Left", OnClick: func() {}},
		MenuItem{Label: "Reload", OnClick: func() {}})
	host := &fakeSurfaceHost{}
	SetSurfaceHost(c, host)
	arrangeTree(t, c, 300, 100)
	return c, inner, host
}

// A right click anywhere inside, a long press and the Menu key open
// the menu; a left click does not.
func TestContextMenuOpens(t *testing.T) {
	c, inner, host := newTestContextMenu(t)
	r := &Router{Root: c}
	b := inner.Bounds()
	at := Point{X: b.X + 4, Y: b.Y + 4}
	r.Press(evdev.BTNLeft, at, 0, NoInputTime)
	r.Release(evdev.BTNLeft, at, NoInputTime)
	if len(host.menus) != 0 {
		t.Fatal("a left click opened the menu")
	}
	r.Press(evdev.BTNRight, at, 0, NoInputTime)
	if len(host.menus) != 1 || host.menus[0][0].Label != "Back" {
		t.Fatalf("a right click opened %v", host.menus)
	}
	r.Gesture(Gesture{Kind: GestureLongPress, Phase: GestureEnd, At: at})
	r.SetFocus(inner)
	r.KeyAction(KeyContextMenu, 0)
	if len(host.menus) != 3 {
		t.Errorf("long press and Menu key opened %d menus in all, want 3", len(host.menus))
	}
}

// A widget whose pointer hook takes the right button keeps it.
func TestContextMenuYieldsToPointerHooks(t *testing.T) {
	face := goldenFace(t)
	own := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "mine", 0), 8, 8)
	var got []uint32
	own.SetOnPointer(func(e PointerEvent) bool {
		got = append(got, e.Button)
		return e.Button == evdev.BTNRight
	})
	c := NewContextMenu(face, own, MenuItem{Label: "x", OnClick: func() {}})
	host := &fakeSurfaceHost{}
	SetSurfaceHost(c, host)
	arrangeTree(t, c, 200, 60)
	r := &Router{Root: c}
	b := own.Bounds()
	r.Press(evdev.BTNRight, Point{X: b.X + 2, Y: b.Y + 2}, 0, NoInputTime)
	if len(got) != 1 || len(host.menus) != 0 {
		t.Errorf("pointer hook saw %v, menus %d", got, len(host.menus))
	}
}

// The entries are built each time the menu opens, each enabled as its
// action applies then; a menu without entries opens nothing.
func TestContextMenuBuildsItsEntriesAsItOpens(t *testing.T) {
	face := goldenFace(t)
	applies := false
	var entries []MenuItem
	c := NewContextMenuFunc(face, NewButton(NewLabel(TextFace{Font: face, Px: 14}, "row", 0), 8, 8), func() []MenuItem { return entries })
	host := &fakeSurfaceHost{}
	SetSurfaceHost(c, host)
	arrangeTree(t, c, 200, 60)
	r := &Router{Root: c}
	at := Point{X: 4, Y: 4}
	r.Press(evdev.BTNRight, at, 0, NoInputTime)
	if len(host.menus) != 0 {
		t.Fatalf("a menu without entries opened %v", host.menus)
	}
	entries = []MenuItem{{Label: "Run", OnClick: func() {}, Disabled: !applies}}
	r.Press(evdev.BTNRight, at, 0, NoInputTime)
	applies = true
	entries = []MenuItem{{Label: "Run", OnClick: func() {}, Disabled: !applies}}
	r.Gesture(Gesture{Kind: GestureLongPress, Phase: GestureEnd, At: at})
	if len(host.menus) != 2 || host.menus[0][0].Enabled() || !host.menus[1][0].Enabled() {
		t.Errorf("the menus opened %v, want Run disabled then enabled", host.menus)
	}
}

// TestGoldenMenu pins the context menu's look: shortcuts, a
// disabled row, a submenu, separators, checks and radios, a hovered
// row, in both palettes.
func TestGoldenMenu(t *testing.T) {
	face := goldenFace(t)
	for _, tc := range []struct {
		name string
		th   *Theme
	}{{"dark", DarkTheme()}, {"light", LightTheme()}} {
		t.Run(tc.name, func(t *testing.T) {
			SetTheme(tc.th)
			defer SetTheme(nil)
			m := NewMenu(TextFace{Font: face, Px: 14},
				MenuItem{Label: "Back", Accel: "Alt+Left", OnClick: func() {}},
				MenuItem{Label: "Forward", Accel: "Alt+Right", Disabled: true},
				MenuItem{Label: "Reload", Accel: "Ctrl+R", OnClick: func() {}},
				MenuItem{Label: "More Tools", Items: []MenuItem{{Label: "Save Page", OnClick: func() {}}}},
				MenuSeparator(),
				MenuItem{Label: "Show Bookmarks", Kind: ItemCheck, Checked: true, OnClick: func() {}},
				MenuItem{Label: "Show Full URLs", Kind: ItemCheck, OnClick: func() {}},
				MenuSeparator(),
				MenuItem{Label: "Pedro Duarte", Kind: ItemRadio, Checked: true, Group: "people", OnClick: func() {}},
				MenuItem{Label: "Colm Tuite", Kind: ItemRadio, Group: "people", OnClick: func() {}},
			)
			NewGolden(t, m, "menu-"+tc.name, goldenTheme(tc.th),
				goldenAfterArrange(func() { hoverMenuRow(m, 2) }))
		})
	}
}

// NewContextMenuAt builds its entries told where the menu opens: where
// the right click, the long press or the Menu key's focus put it, and
// the menu opens at that same pixel.
func TestAContextMenuAtBuildsItsEntriesForWhereItOpens(t *testing.T) {
	face := goldenFace(t)
	inner := NewButton(NewLabel(TextFace{Font: face, Px: 14}, "Right click here", 0), 8, 8)
	var asked []Point
	c := NewContextMenuAt(face, NewBox(Column, 0, 20).Append(inner, false), func(at Point) []MenuItem {
		asked = append(asked, at)
		return []MenuItem{{Label: "Here", OnClick: func() {}}}
	})
	host := &fakeSurfaceHost{}
	SetSurfaceHost(c, host)
	arrangeTree(t, c, 300, 100)
	r := &Router{Root: c}
	b := inner.Bounds()
	click, press := Point{X: b.X + 4, Y: b.Y + 4}, Point{X: b.X + 9, Y: b.Y + 2}
	r.Press(evdev.BTNRight, click, 0, NoInputTime)
	r.Gesture(Gesture{Kind: GestureLongPress, Phase: GestureEnd, At: press})
	r.SetFocus(inner)
	r.KeyAction(KeyContextMenu, 0)
	key := Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	if want := []Point{click, press, key}; len(asked) != 3 || asked[0] != want[0] || asked[1] != want[1] || asked[2] != want[2] {
		t.Fatalf("the entries were built for %v, want %v", asked, want)
	}
	for i, at := range asked {
		if got := host.menuAnchors[i]; got != AtPoint(at).Bounds() {
			t.Errorf("menu %d opened against %+v, want the pixel %+v", i, got, at)
		}
	}
}
