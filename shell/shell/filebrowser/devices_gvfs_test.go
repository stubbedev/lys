package filebrowser

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"

	"github.com/stubbedev/lys/shell/service/gvfs"
	"github.com/stubbedev/lys/shell/service/gvfs/gvfstest"
)

const (
	phoneURI  = "mtp://[usb:001,002]/"
	cameraURI = "gphoto2://[usb:001,003]/"
)

// gvfsHarness is a chooser whose Locations list a fake gvfs's phone and
// camera.
func gvfsHarness(t *testing.T) (*harness, *gvfstest.GVfs) {
	t.Helper()
	hs := newHarness(t, "")
	g := gvfstest.Start(t)
	g.Add(t, gvfs.MTPMonitor, "Pixel 7", phoneURI)
	g.Add(t, gvfs.GPhoto2Monitor, "Canon Digital Camera", cameraURI)
	hs.c.d.Devices = GVfsDevices(gvfs.New(g.Client(t)))
	return hs, g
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

// A phone and a camera gvfs's monitors see are Locations rows: opening
// one mounts it in gvfs and shows its FUSE path, ejecting it unmounts
// it there, and one unplugged is taken away.
func TestGVfsDevicesAreLocationsToOpenAndEject(t *testing.T) {
	hs, g := gvfsHarness(t)
	hs.open(t, openFile)
	hs.waitButton(t, "Pixel 7", true)
	hs.waitButton(t, "Canon Digital Camera", true)
	hs.click(t, "Pixel 7")
	at := hs.dir()
	if !strings.HasPrefix(at, g.FuseRoot) {
		t.Errorf("opening the phone shows %q, want its FUSE path under %q", at, g.FuseRoot)
	}
	if got := hs.shown(); !slices.Equal(got, []string{"IMG_0001.JPG"}) {
		t.Errorf("the phone lists %v", got)
	}
	eject := i18n.T("file-chooser-eject", i18n.Str("volume", "Pixel 7"))
	hs.waitButton(t, eject, true)
	mount := g.MountID(t, gvfs.MTPMonitor, phoneURI)
	g.Calls.Store(nil)
	hs.click(t, eject)
	want := []string{gvfstest.CallUnmount + " " + mount}
	if got := g.Calls.Load(); !slices.Equal(got, want) {
		t.Errorf("ejecting called %v, want %v", got, want)
	}
	if hs.dir() != hs.root {
		t.Errorf("after ejecting the chooser shows %s, want home", hs.dir())
	}
	hs.waitButton(t, eject, false)
	g.Remove(t, gvfs.MTPMonitor, phoneURI)
	hs.waitButton(t, "Pixel 7", false)
	g.Add(t, gvfs.MTPMonitor, "Pixel 7", phoneURI)
	hs.waitButton(t, "Pixel 7", true)
	hs.hide()
}

// A mount gvfs refuses for another reason says so and opens nothing.
func TestGVfsMountFailureOpensNothing(t *testing.T) {
	hs, g := gvfsHarness(t)
	g.Refuse(t, gvfs.MTPMonitor, phoneURI, gvfstest.Failed("the device went away"))
	hs.open(t, openFile)
	hs.waitButton(t, "Pixel 7", true)
	hs.click(t, "Pixel 7")
	if want := i18n.T("file-chooser-device-failed", i18n.Str("device", "Pixel 7")); hs.notice() != want {
		t.Errorf("a failed mount says %q, want %q", hs.notice(), want)
	}
	if hs.dir() != hs.root {
		t.Errorf("a failed mount shows %s, want home", hs.dir())
	}
	hs.waitButton(t, i18n.T("file-chooser-eject", i18n.Str("volume", "Pixel 7")), false)
	hs.hide()
}

// A phone that keeps its files until it is unlocked and allowed access
// says so, and one that then allows it opens without the notice.
func TestGVfsLockedPhoneSaysToUnlockIt(t *testing.T) {
	hs, g := gvfsHarness(t)
	g.Refuse(t, gvfs.MTPMonitor, phoneURI, gvfstest.Locked())
	hs.open(t, openFile)
	hs.waitButton(t, "Pixel 7", true)
	hs.click(t, "Pixel 7")
	if want := i18n.T("file-chooser-device-locked", i18n.Str("device", "Pixel 7")); hs.notice() != want {
		t.Errorf("a locked phone says %q, want %q", hs.notice(), want)
	}
	if hs.dir() != hs.root {
		t.Errorf("a locked phone shows %s, want home", hs.dir())
	}
	g.Refuse(t, gvfs.MTPMonitor, phoneURI, nil)
	hs.click(t, "Pixel 7")
	if dir := hs.dir(); !strings.HasPrefix(dir, g.FuseRoot) {
		t.Errorf("an unlocked phone shows %q, want its FUSE path", dir)
	}
	if got := hs.notice(); strings.Contains(got, "Unlock") {
		t.Errorf("an unlocked phone still says %q", got)
	}
	hs.hide()
}
