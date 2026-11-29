package harness

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

func (c *xclient) watchedWindow(rect image.Rectangle, props map[string][]byte) xproto.Window {
	c.t.Helper()
	return c.create(rect, xproto.CwBackPixel|xproto.CwEventMask, []uint32{0x00ff00, xproto.EventMaskStructureNotify}, props)
}

func (c *xclient) mappedAt(win xproto.Window, created image.Rectangle) image.Rectangle {
	c.t.Helper()
	at := created
	for {
		ev, open := c.event()
		if !open {
			c.t.Fatal("the X connection closed before the window mapped")
		}
		switch e := ev.(type) {
		case xproto.ConfigureNotifyEvent:
			if e.Window == win {
				at = image.Rect(int(e.X), int(e.Y), int(e.X)+int(e.Width), int(e.Y)+int(e.Height))
			}
		case xproto.MapNotifyEvent:
			if e.Window == win {
				return at
			}
		}
	}
}

func xRectOf(r wmipc.Rect) image.Rectangle {
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height)
}

func (c *xclient) settledAt(h *Harness, win xproto.Window, floating bool) image.Rectangle {
	c.t.Helper()
	var placed image.Rectangle
	h.Eventually("the X window settled", func(_ *headless.Backend, cm *compositor.Compositor) bool {
		ws := windowsOf(cm)
		if len(ws) != 1 || ws[0].Floating != floating || cm.Holding() {
			return false
		}
		placed = xRectOf(ws[0].Rect)
		return c.geometry(win) == placed
	})
	return placed
}

func TestATiledXWindowMapsAtItsTile(t *testing.T) {
	t.Parallel()
	h := StartXwayland(t, xReport(t), small)
	xc := xDial(t, h)
	created := image.Rect(10, 10, 100, 80)
	win := xc.watchedWindow(created, map[string][]byte{"WM_CLASS": []byte("tiled\x00XTest\x00")})
	at := xc.mappedAt(win, created)
	if at == created {
		t.Fatalf("the X window mapped at its own geometry %v, before lys-wm placed it", at)
	}
	if placed := xc.settledAt(h, win, false); at != placed {
		t.Errorf("the X window mapped at %v and was then moved to its tile %v", at, placed)
	}
}

func TestAFloatingXWindowMapsAtItsPlaceWithItsOwnSize(t *testing.T) {
	t.Parallel()
	h := StartXwayland(t, xReport(t), small)
	xc := xDial(t, h)
	created := image.Rect(0, 0, 40, 30)
	win := xc.watchedWindow(created, map[string][]byte{
		"WM_CLASS":            []byte("dialog\x00XTest\x00"),
		"_NET_WM_WINDOW_TYPE": xc.atom("_NET_WM_WINDOW_TYPE_DIALOG"),
	})
	at := xc.mappedAt(win, created)
	if at.Size() != created.Size() {
		t.Errorf("the dialog mapped at %v, want its own size %v", at, created.Size())
	}
	if at.Min == created.Min {
		t.Errorf("the dialog mapped where it was created, %v, before lys-wm placed it", at)
	}
	if placed := xc.settledAt(h, win, true); at != placed {
		t.Errorf("the dialog mapped at %v and was then moved to %v", at, placed)
	}
}

func TestATiledXWindowThatAsksForItsSizeAsItMapsKeepsItsTile(t *testing.T) {
	t.Parallel()
	h := StartXwayland(t, xReport(t), small)
	xc := xDial(t, h)
	created := image.Rect(0, 0, 90, 70)
	win := xc.watchedWindow(created, map[string][]byte{"WM_CLASS": []byte("asking\x00XTest\x00")})
	ask := uint16(xproto.ConfigWindowWidth | xproto.ConfigWindowHeight)
	if err := xproto.ConfigureWindowChecked(xc.x, win, ask, []uint32{90, 70}).Check(); err != nil {
		t.Fatal(err)
	}
	at := xc.mappedAt(win, created)
	placed := xc.settledAt(h, win, false)
	if at != placed {
		t.Errorf("the X window mapped at %v and was then moved to its tile %v", at, placed)
	}
	if placed.Size() == created.Size() {
		t.Errorf("the X window settled at the %v it asked for, not at its tile", placed)
	}
}
