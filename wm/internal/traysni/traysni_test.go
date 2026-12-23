package traysni

import (
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/wm/internal/xwayland"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type watcher struct {
	registered chan string
}

func (w watcher) RegisterStatusNotifierItem(service string) *dbus.Error {
	w.registered <- service
	return nil
}

func serveWatcher(t *testing.T, bus *dbustest.Bus) <-chan string {
	t.Helper()
	w := watcher{registered: make(chan string, 4)}
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: statusnotifier.WatcherName, Path: statusnotifier.WatcherPath, Interface: statusnotifier.WatcherInterface, Methods: w})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return w.registered
}

type rig struct {
	t       *testing.T
	bus     *dbustest.Bus
	conn    *dbus.Conn
	presses chan xwayland.TrayButton
	reports chan error
	host    *Host
}

func newRig(t *testing.T) *rig {
	t.Helper()
	bus := dbustest.Session(t)
	r := &rig{t: t, bus: bus, conn: bus.Conn(t), presses: make(chan xwayland.TrayButton, 16), reports: make(chan error, 16)}
	r.host = New(func(err error) { r.reports <- err })
	return r
}

func (r *rig) dock(icon xwayland.TrayIcon) xwayland.TrayItem {
	r.t.Helper()
	it := r.host.Dock(icon, func(b xwayland.TrayButton) { r.presses <- b })
	r.t.Cleanup(it.Close)
	return it
}

func (r *rig) item(name string) dbus.BusObject {
	return r.conn.Object(name, statusnotifier.ItemPath)
}

func (r *rig) properties(name string) map[string]dbus.Variant {
	r.t.Helper()
	var props map[string]dbus.Variant
	if err := r.item(name).Call(dbusx.MethodGetAll, 0, statusnotifier.ItemInterface).Store(&props); err != nil {
		r.t.Fatal(err)
	}
	return props
}

func (r *rig) noReports() {
	r.t.Helper()
	select {
	case err := <-r.reports:
		r.t.Fatalf("reported %v", err)
	default:
	}
}

func icon(title string, c color.NRGBA) xwayland.TrayIcon {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	img.SetNRGBA(0, 0, c)
	return xwayland.TrayIcon{ID: "figma.exe", Title: title, Image: img}
}

func TestADockedIconRegistersAnItemWithItsTitleAndPixels(t *testing.T) {
	r := newRig(t)
	registered := serveWatcher(t, r.bus)
	r.dock(icon("Figma", color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 0x80}))
	name := waittest.For(t, registered, "the item's registration")
	props := r.properties(name)
	for key, want := range map[string]any{"Id": "figma.exe", "Title": "Figma", "Category": "ApplicationStatus", "Status": "Active", "ItemIsMenu": false, "IconName": ""} {
		if got := props[key].Value(); got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	var pixmaps []pixmap
	if err := props["IconPixmap"].Store(&pixmaps); err != nil {
		t.Fatal(err)
	}
	if want := []byte{0x80, 0x10, 0x20, 0x30, 0, 0, 0, 0}; len(pixmaps) != 1 || pixmaps[0].Width != 2 || pixmaps[0].Height != 1 || !slices.Equal(pixmaps[0].Data, want) {
		t.Errorf("IconPixmap %+v, want one 2x1 ARGB32 pixmap %v", pixmaps, want)
	}
	var tip toolTip
	if err := props["ToolTip"].Store(&tip); err != nil || tip.Title != "Figma" {
		t.Errorf("ToolTip %+v, %v, want the title", tip, err)
	}
	if _, ok := props["Menu"]; ok {
		t.Error("the item claims a DBusMenu, so a right click would not reach the icon")
	}
	r.noReports()
}

func TestItemActivationsPressTheIconsButtons(t *testing.T) {
	r := newRig(t)
	registered := serveWatcher(t, r.bus)
	r.dock(icon("Figma", color.NRGBA{A: 255}))
	obj := r.item(waittest.For(t, registered, "the item's registration"))
	for _, c := range []struct {
		method string
		args   []any
		want   xwayland.TrayButton
	}{
		{"Activate", []any{int32(5), int32(6)}, xwayland.TrayButtonLeft},
		{"SecondaryActivate", []any{int32(0), int32(0)}, xwayland.TrayButtonMiddle},
		{"ContextMenu", []any{int32(0), int32(0)}, xwayland.TrayButtonRight},
		{"Scroll", []any{int32(120), "vertical"}, xwayland.TrayScrollUp},
		{"Scroll", []any{int32(-120), "vertical"}, xwayland.TrayScrollDown},
		{"Scroll", []any{int32(120), "horizontal"}, xwayland.TrayScrollLeft},
		{"Scroll", []any{int32(-3), "Horizontal"}, xwayland.TrayScrollRight},
	} {
		if err := obj.Call(statusnotifier.ItemInterface+"."+c.method, 0, c.args...).Err; err != nil {
			t.Fatalf("%s%v: %v", c.method, c.args, err)
		}
		if got := waittest.For(t, r.presses, c.method); got != c.want {
			t.Errorf("%s%v pressed %d, want %d", c.method, c.args, got, c.want)
		}
	}
	for _, args := range [][]any{{int32(0), "vertical"}, {int32(120), "diagonal"}} {
		err := obj.Call(statusnotifier.ItemInterface+".Scroll", 0, args...).Err
		if derr, ok := errors.AsType[dbus.Error](err); !ok || derr.Name != dbusx.NameInvalidArgs {
			t.Errorf("Scroll%v: %v, want %s", args, err, dbusx.NameInvalidArgs)
		}
	}
	select {
	case b := <-r.presses:
		t.Fatalf("a refused scroll pressed %d", b)
	default:
	}
}

func TestAnUpdatedIconSignalsWhatChanged(t *testing.T) {
	r := newRig(t)
	registered := serveWatcher(t, r.bus)
	it := r.dock(icon("Figma", color.NRGBA{A: 255}))
	name := waittest.For(t, registered, "the item's registration")
	if err := r.conn.AddMatchSignal(dbus.WithMatchSender(name), dbus.WithMatchInterface(statusnotifier.ItemInterface)); err != nil {
		t.Fatal(err)
	}
	signals := make(chan *dbus.Signal, 8)
	r.conn.Signal(signals)
	it.Update(icon("Figma", color.NRGBA{G: 255, A: 255}))
	if s := waittest.For(t, signals, "NewIcon"); s.Name != statusnotifier.ItemInterface+".NewIcon" {
		t.Fatalf("a repaint signalled %s, want only NewIcon", s.Name)
	}
	it.Update(icon("Figma — 2 updates", color.NRGBA{G: 255, A: 255}))
	var got []string
	for range 3 {
		got = append(got, waittest.For(t, signals, "the title's signals").Name)
	}
	slices.Sort(got)
	if want := []string{statusnotifier.ItemInterface + ".NewIcon", statusnotifier.ItemInterface + ".NewTitle", statusnotifier.ItemInterface + ".NewToolTip"}; !slices.Equal(got, want) {
		t.Errorf("a retitle signalled %v, want %v", got, want)
	}
	if title := r.properties(name)["Title"].Value(); title != "Figma — 2 updates" {
		t.Errorf("Title %v after the update", title)
	}
}

func TestAClosedItemLeavesTheBus(t *testing.T) {
	r := newRig(t)
	registered := serveWatcher(t, r.bus)
	it := r.dock(icon("Figma", color.NRGBA{A: 255}))
	name := waittest.For(t, registered, "the item's registration")
	it.Close()
	it.Close()
	waittest.Until(t, func() bool {
		_, err := dbusx.NameOwner(t.Context(), r.conn, name)
		return err != nil
	}, "the item's connection to leave the bus")
}

func TestAnItemWaitsOnTheBusForAWatcherToFindIt(t *testing.T) {
	r := newRig(t)
	r.dock(icon("Figma", color.NRGBA{A: 255}))
	var found string
	waittest.Until(t, func() bool {
		names, err := dbusx.Names(t.Context(), r.conn)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if n[0] == ':' && n != r.conn.Names()[0] && r.item(n).Call(dbusx.MethodGet, 0, statusnotifier.ItemInterface, "Id").Err == nil {
				found = n
				return true
			}
		}
		return false
	}, "the item exported without a watcher")
	if id := r.properties(found)["Id"].Value(); id != "figma.exe" {
		t.Errorf("Id %v", id)
	}
	r.noReports()
}

type stalledWatcher struct {
	asked   chan string
	release chan struct{}
}

func (w stalledWatcher) RegisterStatusNotifierItem(service string) *dbus.Error {
	w.asked <- service
	<-w.release
	return nil
}

func TestAnItemClosedWhileRegisteringReportsNothing(t *testing.T) {
	r := newRig(t)
	w := stalledWatcher{asked: make(chan string, 1), release: make(chan struct{})}
	release, err := dbusx.Serve(r.bus.Conn(t), dbusx.Service{Name: statusnotifier.WatcherName, Path: statusnotifier.WatcherPath, Interface: statusnotifier.WatcherInterface, Methods: w})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	t.Cleanup(func() { close(w.release) })
	it := r.dock(icon("Figma", color.NRGBA{A: 255}))
	name := waittest.For(t, w.asked, "the item's registration to reach the watcher")
	it.Close()
	waittest.Until(t, func() bool {
		_, err := dbusx.NameOwner(t.Context(), r.conn, name)
		return err != nil
	}, "the item's connection to leave the bus")
	r.noReports()
}
