package filebrowser

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs/mtpfstest"
)

// mtpHarness is a chooser whose Locations list a fake USB bus's phone
// and camera through the one source of devices.
func mtpHarness(t *testing.T) (*harness, *mtpfstest.Bus) {
	t.Helper()
	bus := mtpfstest.New()
	bus.Plug(mtpfstest.Device{
		USB:   usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"},
		Files: map[string]string{"/Internal shared storage/DCIM/IMG_0001.JPG": "jpeg"},
	})
	bus.Plug(mtpfstest.Device{
		USB: usb.Device{Name: "1-2", Manufacturer: "Canon Inc.", Product: "Canon Digital Camera", Protocol: usb.PTP},
	})
	hs := newHarness(t, "")
	hs.c.d.Devices = MTPDevices(bus.Source())
	return hs, bus
}

// notice is what the browser's notice says, "" while it shows none.
func (hs *harness) notice() string {
	var notice string
	hs.run(func() {
		if hs.c.ui.notice.Visible() {
			notice = hs.c.ui.noticeLabel.Text()
		}
	})
	return notice
}

// A phone and a camera the USB devices list are Locations rows: opening
// one shows its files, ejecting it gives it back, and one unplugged is
// taken away.
func TestMTPDevicesAreLocationsToOpenAndEject(t *testing.T) {
	hs, bus := mtpHarness(t)
	hs.open(t, openFile)
	hs.waitButton(t, "Google Pixel 7", true)
	hs.waitButton(t, "Canon Digital Camera", true)
	hs.click(t, "Google Pixel 7")
	if got := hs.dir(); got != "mtp://1-3/" {
		t.Errorf("opening the phone shows %q, want its server's root", got)
	}
	if got := hs.shown(); !slices.Equal(got, []string{"Internal shared storage"}) {
		t.Errorf("the phone lists %v", got)
	}
	eject := shelllocale.T("file-chooser-eject", i18n.Str("volume", "Google Pixel 7"))
	hs.waitButton(t, eject, true)
	hs.click(t, eject)
	if hs.dir() != hs.root {
		t.Errorf("after ejecting the chooser shows %s, want home", hs.dir())
	}
	hs.waitButton(t, eject, false)
	bus.Unplug("1-3")
	hs.waitButton(t, "Google Pixel 7", false)
	bus.Plug(mtpfstest.Device{USB: usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"}})
	hs.waitButton(t, "Google Pixel 7", true)
	hs.hide()
}

// A device that refuses to open for another reason says so and opens
// nothing.
func TestMTPDeviceFailureOpensNothing(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(mtpfstest.Device{
		USB:  usb.Device{Name: "2-2", Manufacturer: "Google", Product: "Pixel 8"},
		Fail: errors.New("the device went away"),
	})
	hs := newHarness(t, "")
	hs.c.d.Devices = MTPDevices(bus.Source())
	hs.open(t, openFile)
	hs.waitButton(t, "Google Pixel 8", true)
	hs.click(t, "Google Pixel 8")
	if want := shelllocale.T("file-chooser-device-failed", i18n.Str("device", "Google Pixel 8")); hs.notice() != want {
		t.Errorf("a failed open says %q, want %q", hs.notice(), want)
	}
	if hs.dir() != hs.root {
		t.Errorf("a failed open shows %s, want home", hs.dir())
	}
	hs.waitButton(t, shelllocale.T("file-chooser-eject", i18n.Str("volume", "Google Pixel 8")), false)
	hs.hide()
}

// A phone that keeps its files until it is unlocked and allowed access
// says so, and one that then allows it opens without the notice.
func TestMTPLockedPhoneSaysToUnlockIt(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(mtpfstest.Device{
		USB:    usb.Device{Name: "2-1", Manufacturer: "Samsung", Product: "SAMSUNG_Android"},
		Files:  map[string]string{"/Internal shared storage/notes.txt": "notes"},
		Locked: true,
	})
	hs := newHarness(t, "")
	hs.c.d.Devices = MTPDevices(bus.Source())
	hs.open(t, openFile)
	hs.waitButton(t, "SAMSUNG_Android", true)
	hs.click(t, "SAMSUNG_Android")
	if want := shelllocale.T("file-chooser-device-locked", i18n.Str("device", "SAMSUNG_Android")); hs.notice() != want {
		t.Errorf("a locked phone says %q, want %q", hs.notice(), want)
	}
	if hs.dir() != hs.root {
		t.Errorf("a locked phone shows %s, want home", hs.dir())
	}
	bus.Lock("2-1", false)
	hs.click(t, "SAMSUNG_Android")
	if dir := hs.dir(); dir != "mtp://2-1/" {
		t.Errorf("an unlocked phone shows %q, want its server's root", dir)
	}
	if got := hs.notice(); strings.Contains(got, "Unlock") {
		t.Errorf("an unlocked phone still says %q", got)
	}
	hs.hide()
}
