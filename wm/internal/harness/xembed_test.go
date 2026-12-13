package harness

import (
	"encoding/binary"
	"fmt"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/seat"
	"github.com/stubbedev/lys/wm/internal/surface"
	"github.com/stubbedev/lys/wm/internal/traysni"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const (
	sniWatcherName  = "org.kde.StatusNotifierWatcher"
	sniWatcherPath  = dbus.ObjectPath("/StatusNotifierWatcher")
	sniWatcherIface = "org.kde.StatusNotifierWatcher"
	sniItemIface    = "org.kde.StatusNotifierItem"
	sniItemPath     = dbus.ObjectPath("/StatusNotifierItem")
)

type sniWatcher struct {
	registered chan string
}

func (w sniWatcher) RegisterStatusNotifierItem(service string) *dbus.Error {
	w.registered <- service
	return nil
}

func serveSNIWatcher(t *testing.T, bus *dbustest.Bus) <-chan string {
	t.Helper()
	w := sniWatcher{registered: make(chan string, 4)}
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: sniWatcherName, Path: sniWatcherPath, Interface: sniWatcherIface, Methods: w})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return w.registered
}

type sniPixmap struct {
	Width, Height int32
	Data          []byte
}

type trayRig struct {
	t          *testing.T
	h          *Harness
	c          *xclient
	bus        *dbustest.Bus
	registered <-chan string
	reports    chan error
	owner      xproto.Window
}

func startTray(t *testing.T) *trayRig {
	t.Helper()
	bus := dbustest.Session(t)
	r := &trayRig{t: t, bus: bus, registered: serveSNIWatcher(t, bus), reports: make(chan error, 16)}
	r.h = StartXwaylandTray(t, traysni.New(func(err error) { r.reports <- err }), xReport(t), small)
	r.c = xDial(t, r.h)
	r.c.intern("_NET_SYSTEM_TRAY_S0", "_NET_SYSTEM_TRAY_OPCODE", "_NET_SYSTEM_TRAY_VISUAL", "_XEMBED", "_XEMBED_INFO")
	r.owner = r.c.trayOwner()
	return r
}

func (r *trayRig) noReports() {
	r.t.Helper()
	select {
	case err := <-r.reports:
		r.t.Errorf("the tray reported %v", err)
	default:
	}
}

func (c *xclient) trayOwner() xproto.Window {
	c.t.Helper()
	var owner xproto.Window
	waittest.Until(c.t, func() bool {
		r, err := xproto.GetSelectionOwner(c.x, c.atoms["_NET_SYSTEM_TRAY_S0"]).Reply()
		if err != nil {
			c.t.Fatal(err)
		}
		owner = r.Owner
		return owner != 0
	}, "lys-wm to own the system tray")
	return owner
}

func (c *xclient) argbIcon(owner xproto.Window, background uint32, title, class string) xproto.Window {
	c.t.Helper()
	r, err := xproto.GetProperty(c.x, false, owner, c.atoms["_NET_SYSTEM_TRAY_VISUAL"], xproto.AtomVisualid, 0, 1).Reply()
	if err != nil || len(r.Value) != 4 {
		c.t.Fatalf("_NET_SYSTEM_TRAY_VISUAL %+v, %v", r, err)
	}
	visual := xproto.Visualid(binary.LittleEndian.Uint32(r.Value))
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	var depth byte
	for _, d := range screen.AllowedDepths {
		if slices.ContainsFunc(d.Visuals, func(v xproto.VisualInfo) bool { return v.VisualId == visual }) {
			depth = d.Depth
		}
	}
	if depth != 32 {
		c.t.Fatalf("the tray advertises visual %#x of depth %d, want the ARGB one", visual, depth)
	}
	cmap, err := xproto.NewColormapId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	icon, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	info := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, 0), 1)
	wmClass := []byte(class + "\x00Wine\x00")
	for _, ck := range []interface{ Check() error }{
		xproto.CreateColormapChecked(c.x, xproto.ColormapAllocNone, cmap, c.root, visual),
		xproto.CreateWindowChecked(c.x, depth, icon, c.root, 0, 0, 16, 16, 0, xproto.WindowClassInputOutput, visual,
			xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwEventMask|xproto.CwColormap,
			[]uint32{background, 0, xproto.EventMaskButtonPress | xproto.EventMaskButtonRelease | xproto.EventMaskEnterWindow | xproto.EventMaskLeaveWindow | xproto.EventMaskStructureNotify, uint32(cmap)}),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, icon, c.atoms["_XEMBED_INFO"], c.atoms["_XEMBED_INFO"], 32, 2, info),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, icon, xproto.AtomWmName, xproto.AtomString, 8, uint32(len(title)), []byte(title)),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, icon, c.atoms["WM_CLASS"], xproto.AtomString, 8, uint32(len(wmClass)), wmClass),
	} {
		if err := ck.Check(); err != nil {
			c.t.Fatal(err)
		}
	}
	return icon
}

func (c *xclient) dock(owner, icon xproto.Window) {
	c.t.Helper()
	ev := xproto.ClientMessageEvent{
		Format: 32, Window: icon, Type: c.atoms["_NET_SYSTEM_TRAY_OPCODE"],
		Data: xproto.ClientMessageDataUnionData32New([]uint32{xproto.TimeCurrentTime, 0, uint32(icon), 0, 0}),
	}
	if err := xproto.SendEventChecked(c.x, false, owner, xproto.EventMaskNoEvent, string(ev.Bytes())).Check(); err != nil {
		c.t.Fatal(err)
	}
}

func (c *xclient) await(what string, match func(xgb.Event) bool) xgb.Event {
	c.t.Helper()
	for {
		ev, open := c.event()
		if !open {
			c.t.Fatalf("the X connection ended waiting for %s", what)
		}
		if match(ev) {
			return ev
		}
	}
}

func (r *trayRig) docked(icon xproto.Window) xproto.Window {
	r.t.Helper()
	c := r.c
	c.dock(r.owner, icon)
	container := c.await("the icon reparented into the tray", func(ev xgb.Event) bool {
		e, ok := ev.(xproto.ReparentNotifyEvent)
		return ok && e.Window == icon && e.Parent != c.root
	}).(xproto.ReparentNotifyEvent).Parent
	c.await("XEMBED_EMBEDDED_NOTIFY", func(ev xgb.Event) bool {
		e, ok := ev.(xproto.ClientMessageEvent)
		return ok && e.Type == c.atoms["_XEMBED"] && e.Data.Data32[1] == 0
	})
	return container
}

func (c *xclient) bottommost() xproto.Window {
	c.t.Helper()
	tree, err := xproto.QueryTree(c.x, c.root).Reply()
	if err != nil {
		c.t.Fatal(err)
	}
	return tree.Children[0]
}

func (r *trayRig) pointer() (*surface.Surface, seat.Cursor) {
	r.t.Helper()
	var focus *surface.Surface
	var cursor seat.Cursor
	r.h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		focus, cursor = c.Seat().PointerFocus(), c.Seat().Cursor()
		return nil
	})
	return focus, cursor
}

func (r *trayRig) windows() int {
	r.t.Helper()
	var n int
	r.h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		n = len(windowsOf(c))
		return nil
	})
	return n
}

func TestAnXEmbedIconShowsAsAStatusNotifierItemAndTakesItsClicks(t *testing.T) {
	r := startTray(t)
	c := r.c
	icon := c.argbIcon(r.owner, 0x80008000, "Figma", "figma.exe")
	container := r.docked(icon)
	name := waittest.For(t, r.registered, "the icon's item to register")
	conn := r.bus.Conn(t)
	item := conn.Object(name, sniItemPath)
	var centre []byte
	waittest.UntilShowing(t, func() bool {
		var pixmaps []sniPixmap
		if err := item.Call(dbusx.PropertiesInterface+".Get", 0, sniItemIface, "IconPixmap").Store(&pixmaps); err != nil || len(pixmaps) != 1 {
			return false
		}
		p := pixmaps[0]
		o := 4 * (int(p.Width)*int(p.Height/2) + int(p.Width/2))
		if o+4 > len(p.Data) {
			return false
		}
		centre = p.Data[o : o+4]
		return slices.Equal(centre, []byte{0x80, 0, 0xff, 0})
	}, "the icon's half-transparent green in its item", func() string { return fmt.Sprintf("% x", centre) })
	var title, id string
	if err := item.Call(dbusx.PropertiesInterface+".Get", 0, sniItemIface, "Title").Store(&title); err != nil || title != "Figma" {
		t.Errorf("Title %q, %v", title, err)
	}
	if err := item.Call(dbusx.PropertiesInterface+".Get", 0, sniItemIface, "Id").Store(&id); err != nil || id != "figma.exe" {
		t.Errorf("Id %q, %v", id, err)
	}
	focus, cursor := r.pointer()
	for _, call := range []struct {
		method string
		args   []any
		button xproto.Button
	}{
		{"Activate", []any{int32(0), int32(0)}, 1},
		{"SecondaryActivate", []any{int32(0), int32(0)}, 2},
		{"ContextMenu", []any{int32(0), int32(0)}, 3},
		{"Scroll", []any{int32(-120), "vertical"}, 5},
		{"Scroll", []any{int32(120), "horizontal"}, 6},
	} {
		if err := item.Call(sniItemIface+"."+call.method, 0, call.args...).Err; err != nil {
			t.Fatalf("%s: %v", call.method, err)
		}
		enter := c.await("the pointer entering the icon for "+call.method, func(ev xgb.Event) bool {
			_, ok := ev.(xproto.EnterNotifyEvent)
			return ok
		}).(xproto.EnterNotifyEvent)
		press := c.await("the "+call.method+" press", func(ev xgb.Event) bool {
			_, ok := ev.(xproto.ButtonPressEvent)
			return ok
		}).(xproto.ButtonPressEvent)
		release := c.await("the "+call.method+" release", func(ev xgb.Event) bool {
			_, ok := ev.(xproto.ButtonReleaseEvent)
			return ok
		}).(xproto.ButtonReleaseEvent)
		leave := c.await("the pointer leaving the icon after "+call.method, func(ev xgb.Event) bool {
			_, ok := ev.(xproto.LeaveNotifyEvent)
			return ok
		}).(xproto.LeaveNotifyEvent)
		if enter.Event != icon || leave.Event != icon {
			t.Errorf("%s: enter %+v leave %+v, want the pointer to cross the icon", call.method, enter, leave)
		}
		if press.Event != icon || press.Detail != call.button || release.Detail != call.button {
			t.Errorf("%s: press %+v release %+v, want real X button %d input on the icon", call.method, press, release, call.button)
		}
		if centre := c.geometry(icon).Size().Div(2); int(press.EventX) != centre.X || int(press.EventY) != centre.Y {
			t.Errorf("%s: pressed at %d,%d in the icon, want its centre", call.method, press.EventX, press.EventY)
		}
		waittest.Until(t, func() bool { return c.bottommost() == container }, "the container lowered under every window again after "+call.method)
	}
	if gotFocus, gotCursor := r.pointer(); gotFocus != focus || gotCursor != cursor {
		t.Errorf("the taps left the pointer focus %v and cursor %v, want %v and %v as before", gotFocus, gotCursor, focus, cursor)
	}
	if n := r.windows(); n != 0 {
		t.Errorf("the compositor shows %d windows, want the tray icon and its container hidden", n)
	}
	c.destroy(icon)
	waittest.Until(t, func() bool {
		var owner string
		return conn.BusObject().Call("org.freedesktop.DBus.GetNameOwner", 0, name).Store(&owner) != nil
	}, "the destroyed icon's item to leave the bus")
	r.noReports()
}
