package harness

import (
	"errors"
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	csb "github.com/stubbedev/lys/wm/internal/protocol/client/systembell"
	cw "github.com/stubbedev/lys/wm/internal/protocol/client/wayland"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func bellOf(t *testing.T, c *testclient.Client) *csb.XdgSystemBellV1 {
	t.Helper()
	bell, err := csb.NewXdgSystemBellV1(c.Display, 1)
	if err != nil {
		t.Fatal(err)
	}
	c.Bind(bell)
	return bell
}

func TestTheSystemBellMarksAnUnfocusedWindowUrgent(t *testing.T) {
	t.Parallel()
	h := Start(t, small)
	c := testclient.Connect(t, h.Socket())
	first := c.Window("first", testclient.Fill(0, 0, 0xff))
	first.AwaitMapped("the first window to map")
	second := c.Window("second", testclient.Fill(0, 0xff, 0))
	second.AwaitMapped("the second window to map")
	bell := bellOf(t, c)
	if err := errors.Join(bell.Ring(nil), bell.Ring(second.Surface), bell.Ring(first.Surface), c.Display.Roundtrip()); err != nil {
		t.Fatal(err)
	}
	h.Eventually("only the unfocused window urgent", func(_ *headless.Backend, comp *compositor.Compositor) bool {
		ws := windowsOf(comp)
		return len(ws) == 2 && ws[0].Title == "first" && ws[0].Urgent && !ws[0].Focused && !ws[1].Urgent && ws[1].Focused
	})
}

func TestTheBellOfWhatAWindowDrawsOnMarksTheWindow(t *testing.T) {
	t.Parallel()
	h := Start(t, desktop)
	lines := h.watch()
	c := testclient.Connect(t, h.Socket())
	window := c.Window("asks", quadrants)
	window.AwaitMapped("the window to map")
	focused := c.Window("focused", quadrants)
	focused.AwaitMapped("the focused window to map")
	bar := c.Layer(testclient.LayerSpec{Layer: cwlr.ZwlrLayerShellV1LayerTop, Anchor: cwlr.ZwlrLayerSurfaceV1AnchorTop, Size: image.Pt(200, 30)}, testclient.Fill(0, 0, 0xff))
	bar.AwaitMapped("the bar to map")

	on := func(parent *cw.WlSurface) *cw.WlSurface {
		s := c.Surface()
		if _, err := c.Subcompositor.GetSubsurface(s, parent); err != nil {
			t.Fatal(err)
		}
		return s
	}
	menuOf := func(parent *testclient.Window) *testclient.Window {
		p := c.Popup(parent, testclient.Placement{Size: image.Pt(40, 40), Anchor: image.Rect(0, 0, 10, 10)}, nil, testclient.Fill(0xff, 0, 0))
		p.AwaitMapped("the menu to map")
		return p
	}
	menu := menuOf(window)
	submenu := menuOf(menu)
	video := on(window.Surface)

	asks := windowIDTitled(t, h, "asks")
	bell := bellOf(t, c)
	ring := func(name string, from *testclient.Client, bell *csb.XdgSystemBellV1, s *cw.WlSurface) *wm.WindowID {
		t.Helper()
		if err := errors.Join(bell.Ring(s), from.Display.Roundtrip()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return awaitStreamed(t, lines, "the bell of "+name, func(e streamed) bool { return e.Event == "bell" }).Window
	}
	for _, tc := range []struct {
		name    string
		surface *cw.WlSurface
		marks   bool
	}{
		{"a layer surface", bar.Surface, false},
		{"a subsurface of a layer surface", on(bar.Surface), false},
		{"a popup of a layer surface", menuOf(bar).Surface, false},
		{"a surface that is not mapped", c.Surface(), false},
		{"a subsurface", video, true},
		{"a subsurface of a subsurface", on(video), true},
		{"a popup", menu.Surface, true},
		{"a popup of a popup", submenu.Surface, true},
		{"a subsurface of a popup", on(submenu.Surface), true},
	} {
		if marked := ring(tc.name, c, bell, tc.surface); tc.marks && (marked == nil || *marked != asks) || !tc.marks && marked != nil {
			t.Errorf("the bell of %s is for the window %v, want it to mark %d: %v", tc.name, marked, asks, tc.marks)
		}
		h.Do(func(_ *headless.Backend, comp *compositor.Compositor) error {
			for _, w := range windowsOf(comp) {
				if w.Urgent != (tc.marks && w.Title == "asks") {
					t.Errorf("after the bell of %s the window %q is urgent: %v", tc.name, w.Title, w.Urgent)
				}
			}
			return nil
		})
	}

	lock := lockSession(t, h)
	lock.seen("locked")
	cover := lock.c.Surface()
	if _, err := lock.lock.GetLockSurface(lock, cover, lock.c.Outputs[0]); err != nil {
		t.Fatal(err)
	}
	if marked := ring("a lock surface", lock.c, bellOf(t, lock.c), cover); marked != nil {
		t.Errorf("the bell of a lock surface is for the window %d, want none", *marked)
	}
}
