package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func newTestNavMenu(t *testing.T) (*NavigationMenu, *fakeSurfaceHost, *int) {
	m, host, docs, _ := newTestNavMenuClock(t)
	return m, host, docs
}

func newTestNavMenuClock(t *testing.T) (*NavigationMenu, *fakeSurfaceHost, *int, *animClock) {
	t.Helper()
	c := pinAnimClock(t).still()
	face := goldenFace(t)
	docs := 0
	m := NewNavigationMenu(face,
		NavigationMenuItem{Label: "Getting started", Content: NewNavigationLinks(face, 2,
			NavigationLink{Title: "Introduction", Description: "Re-usable components built using Radix UI and Tailwind CSS."},
			NavigationLink{Title: "Installation", Description: "How to install dependencies and structure your app."},
		)},
		NavigationMenuItem{Label: "Components", Content: NewNavigationLinks(face, 1,
			NavigationLink{Title: "Alert Dialog", Description: "A modal dialog that interrupts the user."},
		)},
		NavigationMenuItem{Label: "Docs", OnActivate: func() { docs++ }},
	)
	host := &fakeSurfaceHost{}
	SetSurfaceHost(m, host)
	c.arrangeTree(t, m, 600, 40)
	return m, host, &docs, c
}

// caretInk reports whether the menu paints a caret under trigger i.
func caretInk(m *NavigationMenu, i int) bool {
	b, menu := m.triggers[i].Bounds(), m.Bounds()
	stride := render.Stride(menu.W)
	data := make([]byte, stride*menu.H)
	m.Paint(render.New(data, stride, menu.W, menu.H))
	return render.ColorFromBytes(data[(menu.H-1)*stride+(b.X+b.W/2)*4:]).A() != 0
}

// Clicking triggers swaps their panels in one viewport and puts the
// caret under the open one without a frame of animation; a link runs and
// closes; clicking the open trigger closes.
func TestNavigationMenuClicks(t *testing.T) {
	m, host, docs, c := newTestNavMenuClock(t)
	m.triggers[0].OnClick()
	if m.Active() != 0 || len(host.popovers) != 1 || !host.opts[0].NoGrab {
		t.Fatalf("active %d with %d popovers", m.Active(), len(host.popovers))
	}
	m.triggers[1].OnClick()
	if m.Active() != 1 || len(host.popovers) != 1 || m.viewport.Children()[0] != m.items[1].Content {
		t.Fatalf("the second trigger opened another popover (%d) or kept the first panel", len(host.popovers))
	}
	for i := range 2 {
		if got := caretInk(m, i); got != (i == 1) {
			t.Errorf("a caret under trigger %d: %v, want it under the second alone", i, got)
		}
	}
	if c.clock.Active() {
		t.Error("switching panels asked for animation frames")
	}
	m.triggers[2].OnClick()
	if m.Active() != -1 || *docs != 1 || host.closed != 1 {
		t.Errorf("the link: active %d, docs %d, closes %d", m.Active(), *docs, host.closed)
	}
}

// Resting the pointer on a trigger opens it; leaving the menu and the
// panel closes it.
func TestNavigationMenuHover(t *testing.T) {
	m, host, _, c := newTestNavMenuClock(t)
	r := &Router{Root: m}
	b := m.triggers[1].Bounds()
	r.Move(Point{X: b.X + 2, Y: b.Y + 2})
	if m.Active() != -1 {
		t.Fatal("the panel opened before its delay")
	}
	wakes, took := c.wakesUntil(func() bool { return m.Active() == 1 })
	if m.Active() != 1 {
		t.Fatalf("hovering the trigger opened %d", m.Active())
	}
	if wakes != 1 || took != navMenuOpenDelay {
		t.Errorf("the panel opened after %d wakes and %v, want 1 wake at %v", wakes, took, navMenuOpenDelay)
	}
	r.Leave()
	wakes, took = c.wakesUntil(func() bool { return m.Active() == -1 })
	if m.Active() != -1 || host.closed != 1 {
		t.Error("leaving the menu kept the panel open")
	}
	if wakes != 1 || took != navMenuCloseDelay {
		t.Errorf("the panel closed after %d wakes and %v, want 1 wake at %v", wakes, took, navMenuCloseDelay)
	}
}

// Enter on a focused trigger opens its panel with the keyboard in it;
// Right steps to the next trigger; Escape closes.
func TestNavigationMenuKeyboard(t *testing.T) {
	m, host, _ := newTestNavMenu(t)
	r := &Router{Root: m}
	r.SetFocus(m.triggers[0])
	r.KeyAction(KeyRight, 0)
	if r.Focused() != Widget(m.triggers[1]) {
		t.Fatalf("Right focused %T", r.Focused())
	}
	r.KeyAction(KeyEnter, 0)
	if m.Active() != 1 || host.opts[0].NoGrab || host.opts[0].Focus == nil {
		t.Fatalf("Enter: active %d, opts %+v", m.Active(), host.opts)
	}
	r.KeyAction(KeyDismiss, 0)
	if m.Active() != -1 {
		t.Error("Escape left the panel open")
	}
}

// Left and Right skip a disabled trigger instead of stalling on it.
func TestNavigationMenuKeyboardSkipsDisabled(t *testing.T) {
	m, _, _ := newTestNavMenu(t)
	m.triggers[1].SetEnabled(false)
	r := &Router{Root: m}
	focused := func() int {
		return slices.IndexFunc(m.triggers, func(b *Button) bool { return r.Focused() == Widget(b) })
	}
	r.SetFocus(m.triggers[0])
	r.KeyAction(KeyRight, 0)
	if got := focused(); got != 2 {
		t.Fatalf("Right past the disabled trigger focused trigger %d, want 2", got)
	}
	r.KeyAction(KeyLeft, 0)
	if got := focused(); got != 0 {
		t.Errorf("Left past the disabled trigger focused trigger %d, want 0", got)
	}
}

// TestGoldenNavigationMenu pins the menu with its first panel
// open and the panel itself, in both palettes.
func TestGoldenNavigationMenu(t *testing.T) {
	for _, tc := range []struct {
		name string
		th   *Theme
	}{{"dark", DarkTheme()}, {"light", LightTheme()}} {
		t.Run(tc.name, func(t *testing.T) {
			SetTheme(tc.th)
			defer SetTheme(nil)
			m, host, _ := newTestNavMenu(t)
			m.triggers[0].OnClick()
			col := NewBox(Column, 8, 0).Append(m, false).Append(host.popovers[0], false)
			NewGolden(t, col, "navmenu-"+tc.name, goldenTheme(tc.th))
		})
	}
}
