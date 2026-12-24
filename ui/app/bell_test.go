package app_test

import (
	"slices"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/wayland/wlclient"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

const systemBellRing = 1

// The error bell names the window holding the widget, also for one in a
// popover over it and in one nested in that, since a compositor marks
// windows. A widget on no surface rings for none.
func TestTheErrorBellNamesTheWindowItsWidgetIsIn(t *testing.T) {
	rings := make(chan uint32, 1)
	var window atomic.Uint32
	f, a := connectFakeWith(t, slices.Concat(kioskGlobals, []fakeGlobal{{"xdg_system_bell_v1", 1}}), func(f *fakeCompositor) {
		surfaces := map[uint32]uint32{}
		f.onRequest = func(iface string, obj, opcode uint32, body []byte) {
			switch {
			case iface == wlclient.WmBaseInterface && opcode == wmBaseGetXdgSurface:
				surfaces[word(body, 0)] = word(body, 1)
			case iface == "xdg_surface" && opcode == xdgSurfaceGetToplevel:
				window.Store(surfaces[obj])
			case iface == "xdg_system_bell_v1" && opcode == systemBellRing:
				rings <- word(body, 0)
			}
		}
	})
	root := widget.NewDrawingArea(fakeSurfaceW, fakeSurfaceH)
	win, err := a.NewWindow(app.WindowConfig{Title: "t", Width: fakeSurfaceW, Height: fakeSurfaceH, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	runUntilCleanup(t, a)
	f.awaitMapped(t, "the toplevel")

	inPopover, nested := square(), square()
	opened := make(chan error, 1)
	a.Invoke(func() {
		p, err := a.OpenPopover(win, app.PopoverConfig{Anchor: root, Content: widget.NewBox(widget.Column, 0, 0).Append(inPopover, false), Dismissal: app.PopoverSticky})
		if err == nil {
			_, err = a.OpenPopover(win, app.PopoverConfig{Anchor: root, Content: nested, Dismissal: app.PopoverSticky, Parent: p})
		}
		opened <- err
	})
	if err := waittest.For(t, opened, "the popovers to open"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		where  string
		widget widget.Widget
		window bool
	}{
		{"in the window", root, true},
		{"in a popover", inPopover, true},
		{"in a nested popover", nested, true},
		{"on no surface", square(), false},
	} {
		a.Invoke(func() { widget.ErrorBell(tc.widget) })
		var want uint32
		got := waittest.For(t, rings, "the bell of a widget "+tc.where)
		if tc.window {
			want = window.Load()
		}
		if got != want {
			t.Errorf("the bell of a widget %s names surface %d, want %d", tc.where, got, want)
		}
	}
}
