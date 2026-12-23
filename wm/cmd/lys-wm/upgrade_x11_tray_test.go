package main

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

type trayWatcher struct {
	registered chan string
}

func (w trayWatcher) RegisterStatusNotifierItem(service string) *dbus.Error {
	w.registered <- service
	return nil
}

func serveTrayWatcher(t *testing.T, bus *dbustest.Bus) <-chan string {
	t.Helper()
	w := trayWatcher{registered: make(chan string, 8)}
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{
		Name: statusnotifier.WatcherName, Path: statusnotifier.WatcherPath,
		Interface: statusnotifier.WatcherInterface, Methods: w,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return w.registered
}

func (c *xsession) trayOwner() xproto.Window {
	c.t.Helper()
	var owner xproto.Window
	waittest.Until(c.t, func() bool {
		r, err := xproto.GetSelectionOwner(c.x, c.atom("_NET_SYSTEM_TRAY_S0")).Reply()
		if err != nil {
			c.t.Fatal(err)
		}
		owner = r.Owner
		return owner != 0
	}, "lys-wm to own the XEmbed tray")
	return owner
}

func (c *xsession) trayIcon() xproto.Window {
	c.t.Helper()
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	classes := []byte("probe\x00Probe\x00")
	name := []byte("Probe")
	if err := errors.Join(
		xproto.CreateWindowChecked(c.x, screen.RootDepth, win, c.root, 0, 0, 16, 16, 0,
			xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel, []uint32{0xff00ff}).Check(),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atom("WM_CLASS"), xproto.AtomString, 8, uint32(len(classes)), classes).Check(),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atom("WM_NAME"), xproto.AtomString, 8, uint32(len(name)), name).Check(),
	); err != nil {
		c.t.Fatal(err)
	}
	return win
}

func (c *xsession) dock(owner, icon xproto.Window) {
	c.t.Helper()
	ev := xproto.ClientMessageEvent{
		Format: 32, Window: icon, Type: c.atom("_NET_SYSTEM_TRAY_OPCODE"),
		Data: xproto.ClientMessageDataUnionData32New([]uint32{0, 0, uint32(icon), 0, 0}),
	}
	if err := xproto.SendEventChecked(c.x, false, owner, xproto.EventMaskNoEvent, string(ev.Bytes())).Check(); err != nil {
		c.t.Fatal(err)
	}
}

func (c *xsession) parent(win xproto.Window) xproto.Window {
	c.t.Helper()
	r, err := xproto.QueryTree(c.x, win).Reply()
	if err != nil {
		c.t.Fatal(err)
	}
	return r.Parent
}

func (c *xsession) viewable(win xproto.Window) bool {
	c.t.Helper()
	a, err := xproto.GetWindowAttributes(c.x, win).Reply()
	if err != nil {
		c.t.Fatal(err)
	}
	return a.MapState == xproto.MapStateViewable
}

func (c *xsession) watchTray(win xproto.Window) {
	c.t.Helper()
	mask := uint32(xproto.EventMaskStructureNotify | xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease | xproto.EventMaskEnterWindow | xproto.EventMaskLeaveWindow)
	if err := xproto.ChangeWindowAttributesChecked(c.x, win, xproto.CwEventMask, []uint32{mask}).Check(); err != nil {
		c.t.Fatal(err)
	}
}

func (c *xsession) awaitPress(win xproto.Window) {
	c.t.Helper()
	waittest.Until(c.t, func() bool {
		c.roundtrip()
		for {
			ev, err := c.x.PollForEvent()
			if err != nil {
				c.t.Fatal(err)
			}
			if ev == nil {
				return false
			}
			if e, ok := ev.(xproto.ButtonPressEvent); ok && e.Event == win {
				return true
			}
		}
	}, "the tray icon to take its click")
}

func TestAnUpgradeKeepsAnXEmbedTrayIconInItsContainer(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	registered := serveTrayWatcher(t, bus)
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	owner := x.trayOwner()
	icon := x.trayIcon()
	x.watchTray(icon)
	x.dock(owner, icon)
	waittest.Until(t, func() bool { return x.parent(icon) != x.root }, "the tray icon to dock")
	container := x.parent(icon)
	registrations := 0
	var item string
	consume := func() {
		for {
			select {
			case item = <-registered:
				registrations++
			default:
				return
			}
		}
	}
	waittest.Until(t, func() bool {
		consume()
		return registrations == 1
	}, "the tray icon to join the session bus")
	conn := bus.Conn(t)
	activate := func() {
		t.Helper()
		if err := conn.Object(item, statusnotifier.ItemPath).Call(statusnotifier.ItemInterface+".Activate", 0, int32(0), int32(0)).Err; err != nil {
			t.Fatal(err)
		}
		x.awaitPress(icon)
	}
	activate()
	_ = x.drain()
	owner = x.trayOwner()
	for i := range 2 {
		if _, err := s.upgrade(buildCopy(t, binary)); err != nil {
			t.Fatalf("upgrade %d: %v\n%s", i, err, s.log())
		}
		if got := x.parent(icon); got != container {
			t.Fatalf("upgrade %d: the tray icon is in %#x, want its container %#x\n%s", i, got, container, s.log())
		}
		if !x.viewable(icon) {
			t.Fatalf("upgrade %d: the tray icon is not mapped\n%s", i, s.log())
		}
		for _, ev := range x.drain() {
			if what := structural(ev, icon); what != "" {
				t.Fatalf("upgrade %d: the tray icon saw %s", i, what)
			}
		}
		_ = x.drain()
		waittest.Until(t, func() bool {
			consume()
			return registrations >= i+2
		}, "the restored tray item to register")
		activate()
		_ = x.drain()
		nextOwner := x.trayOwner()
		if nextOwner == 0 || nextOwner == owner {
			t.Fatalf("upgrade %d: the tray is owned by %#x, was %#x", i, nextOwner, owner)
		}
		owner = nextOwner
		_ = x.drain()
	}
}
