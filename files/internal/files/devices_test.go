package files

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs/mtpfstest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/shell/filebrowser"
	"github.com/stubbedev/lys/ui/widget"
)

// phone is a phone a fake USB bus has plugged in.
var phone = mtpfstest.Device{
	USB:   usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"},
	Files: map[string]string{"/Internal shared storage/DCIM/IMG_0001.JPG": "jpeg"},
}

// shownDevices are the devices of a window whose first frame reached
// the screen.
func shownDevices(src mtpfs.Source) filebrowser.Devices {
	shown := make(chan struct{})
	close(shown)
	return devices(shown, src)
}

// Until the window's first frame reached the screen the devices list
// empty without reading sysfs, and Watch reports nothing; once it did,
// Watch reports a change, so the Locations list reads them.
func TestDevicesWaitForTheFirstFrame(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(phone)
	shown := make(chan struct{})
	d := devices(shown, bus.Source())
	found, err := d.List(context.Background())
	if err != nil || len(found) != 0 {
		t.Fatalf("before the first frame the devices listed %v, %v; want none and no error", found, err)
	}
	var changes atomic.Int32
	stop := d.Watch(func() { changes.Add(1) })
	defer stop()
	if n := changes.Load(); n != 0 {
		t.Fatalf("Watch reported %d changes before the first frame", n)
	}
	close(shown)
	waittest.Until(t, func() bool { return changes.Load() >= 1 }, "the change the first frame reports")
	if found, err := d.List(context.Background()); err != nil || len(found) != 1 || found[0].Label != "Google Pixel 7" {
		t.Errorf("after the first frame the devices listed %v, %v; want the phone", found, err)
	}
}

// A Watch stopped before the first frame reports nothing.
func TestDevicesStoppedBeforeTheFirstFrameReportNothing(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(phone)
	shown := make(chan struct{})
	var changes atomic.Int32
	stop := devices(shown, bus.Source()).Watch(func() { changes.Add(1) })
	stop()
	close(shown)
	if n := changes.Load(); n != 0 {
		t.Errorf("a stopped Watch reported %d changes", n)
	}
}

// A phone the shell lists is a Locations row of the file manager named
// the same way, opened at the same server; a locked one refuses to
// open as the shell's device does, and one unplugged is taken away.
func TestDevicesAreTheShells(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(phone)
	bus.Plug(mtpfstest.Device{
		USB:    usb.Device{Name: "2-1", Manufacturer: "Samsung", Product: "SAMSUNG_Android"},
		Locked: true,
	})
	src := bus.Source()
	found, err := shownDevices(src).List(context.Background())
	if err != nil || len(found) != 2 {
		t.Fatalf("the devices listed %v, %v; want the phone and the locked one", found, err)
	}
	if got, want := found[0].Label, "Google Pixel 7"; got != want {
		t.Errorf("the phone is named %q, want %q as the shell names it", got, want)
	}
	if got, want := found[0].Server, (vfs.Server{Scheme: vfs.MTP, Host: "1-3"}); got != want {
		t.Errorf("the phone opens as %v, want %v", got, want)
	}
	if _, _, err := found[1].Open(context.Background()); !errors.Is(err, vfs.ErrLocked) {
		t.Errorf("a locked phone opens with %v, want %v", err, vfs.ErrLocked)
	}
	conn, home, err := found[0].Open(context.Background())
	if err != nil {
		t.Fatalf("opening the phone: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if infos, err := conn.ReadDir(context.Background(), home+"/"); err != nil || len(infos) != 1 || infos[0].Name != "Internal shared storage" {
		t.Errorf("the phone lists %v, %v", infos, err)
	}
	bus.Unplug("1-3")
	found, err = shownDevices(src).List(context.Background())
	if err != nil || len(found) != 1 || found[0].Label != "SAMSUNG_Android" {
		t.Errorf("after unplugging, the devices listed %v, %v; want the locked phone alone", found, err)
	}
}

// The window's Locations show the phone the shell lists, and say what
// the shell says of a locked one; one unplugged leaves the window.
func TestTheWindowListsTheShellsDevices(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(phone)
	bus.Plug(mtpfstest.Device{
		USB:    usb.Device{Name: "2-1", Manufacturer: "Samsung", Product: "SAMSUNG_Android"},
		Locked: true,
	})
	hs := newHarnessWith(t, func(d *filebrowser.Deps) { d.Devices = shownDevices(bus.Source()) })
	hs.open(hs.root)
	waittest.Until(t, func() bool { return hs.location("Google Pixel 7") && hs.location("SAMSUNG_Android") }, "the devices in Locations")
	hs.pressLocation(t, "SAMSUNG_Android")
	if want := shelllocale.T("file-chooser-device-locked", i18n.Str("device", "SAMSUNG_Android")); !hs.shows(want) {
		t.Errorf("a locked phone does not say %q", want)
	}
	bus.Unplug("1-3")
	waittest.Until(t, func() bool { return !hs.location("Google Pixel 7") }, "the unplugged phone's row to go")
	if !hs.location("SAMSUNG_Android") {
		t.Error("the unplugged phone took the locked one's row with it")
	}
}

// location reports a Locations button named name in the window.
func (hs *harness) location(name string) bool {
	found := false
	hs.run(func() {
		treetest.Walk(hs.f.Root(), func(w widget.Widget) {
			if b, ok := w.(*widget.Button); ok && widget.Describe(b).Name == name {
				found = true
			}
		})
	})
	return found
}

// shows reports a label of the window reading text.
func (hs *harness) shows(text string) bool {
	found := false
	hs.run(func() {
		treetest.Walk(hs.f.Root(), func(w widget.Widget) {
			if l, ok := w.(*widget.Label); ok && l.Text() == text {
				found = true
			}
		})
	})
	return found
}

// pressLocation clicks the Locations button named name.
func (hs *harness) pressLocation(t *testing.T, name string) {
	t.Helper()
	hs.do(func() {
		root := hs.f.Root()
		widget.SizeWithin(root, widget.Size{W: 900, H: 600})
		root.Arrange(render.Rect{W: 900, H: 600})
		var target *widget.Button
		treetest.Walk(root, func(w widget.Widget) {
			if b, ok := w.(*widget.Button); ok && target == nil && widget.Describe(b).Name == name {
				target = b
			}
		})
		if target == nil {
			t.Fatalf("no Locations button %q", name)
		}
		b := target.Bounds()
		p := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
		r := &widget.Router{Root: root}
		r.Move(p)
		r.Press(evdev.BTNLeft, p, 0, widget.NoInputTime)
		r.Release(evdev.BTNLeft, p, widget.NoInputTime)
	})
}
