package gvfs_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/shell/service/gvfs"
	"github.com/stubbedev/lys/shell/service/gvfs/gvfstest"
)

const (
	phone     = "mtp://[usb:001,002]/"
	camera    = "gphoto2://[usb:001,003]/"
	phoneName = "Pixel 7"
	camName   = "Canon Digital Camera"
)

// quietWindow is how long a test watches for a change that must not
// come.
const quietWindow = 150 * time.Millisecond

func fixture(t *testing.T) (*gvfstest.GVfs, *gvfs.Client) {
	t.Helper()
	g := gvfstest.Start(t)
	g.Add(t, gvfs.MTPMonitor, phoneName, phone)
	g.Add(t, gvfs.GPhoto2Monitor, camName, camera)
	return g, gvfs.New(g.Client(t))
}

func volumes(t *testing.T, c *gvfs.Client) []gvfs.Volume {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	vols, err := c.Volumes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return vols
}

func byName(t *testing.T, vols []gvfs.Volume, name string) gvfs.Volume {
	t.Helper()
	i := slices.IndexFunc(vols, func(v gvfs.Volume) bool { return v.Name == name })
	if i < 0 {
		t.Fatalf("no volume %q among %v", name, vols)
	}
	return vols[i]
}

// A phone and a camera are listed, each with the server gvfs mounts it
// as; a bus whose monitors nobody runs lists nothing.
func TestVolumesListsThePhonesAndCameras(t *testing.T) {
	_, c := fixture(t)
	vols := volumes(t, c)
	if len(vols) != 2 {
		t.Fatalf("listed %v, want the phone and the camera", vols)
	}
	p, cam := byName(t, vols, phoneName), byName(t, vols, camName)
	if p.Camera() || !cam.Camera() {
		t.Errorf("camera flags: %s %v, %s %v", p.Name, p.Camera(), cam.Name, cam.Camera())
	}
	if got, want := p.Server(), (vfs.Server{Scheme: vfs.MTP, Host: "usb:001,002"}); got != want {
		t.Errorf("the phone mounts as %v, want %v", got, want)
	}
	if got, want := cam.Server(), (vfs.Server{Scheme: vfs.Scheme("gphoto2"), Host: "usb:001,003"}); got != want {
		t.Errorf("the camera mounts as %v, want %v", got, want)
	}
}

// A monitor nobody runs leaves the list empty rather than failing it.
func TestVolumesWithoutMonitorsListsNothing(t *testing.T) {
	c := gvfs.New(dbustest.Start(t).Conn(t))
	vols, err := c.Volumes(t.Context())
	if err != nil || len(vols) != 0 {
		t.Errorf("without a monitor: %v, %v", vols, err)
	}
}

// A device plugged in and out is a change, and a watch that stopped
// hears neither.
func TestWatchTellsOfDevicesComingAndGoing(t *testing.T) {
	g := gvfstest.Start(t)
	c := gvfs.New(g.Client(t))
	changed := make(chan struct{}, 4)
	stop, err := c.Watch(func() { changed <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	g.Add(t, gvfs.MTPMonitor, phoneName, phone)
	waittest.Until(t, func() bool { return len(volumes(t, c)) == 1 }, "the phone to be listed")
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("plugging the phone in told no one")
	}
	g.Remove(t, gvfs.MTPMonitor, phone)
	select {
	case <-changed:
	case <-time.After(5 * time.Second):
		t.Fatal("unplugging the phone told no one")
	}
	stop()
	g.Add(t, gvfs.GPhoto2Monitor, camName, camera)
	select {
	case <-changed:
		t.Error("a stopped watch still told of a camera")
	case <-time.After(quietWindow):
	}
}

// Mounting a device in gvfs reports the FUSE path it appears at, which
// is browsed as a local filesystem; one gvfs has mounted is not mounted
// twice.
func TestMountGivesTheFusePath(t *testing.T) {
	g, c := fixture(t)
	v := byName(t, volumes(t, c), phoneName)
	ctx := t.Context()
	at, err := c.Mount(ctx, v)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(at, g.FuseRoot) {
		t.Errorf("the phone mounts at %q, want under %q", at, g.FuseRoot)
	}
	conn := gvfs.Fuse{Root: at}
	entries, err := conn.ReadDir(ctx, "/")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "IMG_0001.JPG" {
		t.Errorf("the phone lists %v", entries)
	}
	if err := conn.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
	if got, want := g.Calls.Load(), []string{gvfstest.CallMount + " " + g.Volume(t, gvfs.MTPMonitor, phone)}; !slices.Equal(got, want) {
		t.Errorf("mounting called %v, want %v", got, want)
	}
	mounted := byName(t, volumes(t, c), phoneName)
	if !mounted.Mounted {
		t.Fatal("gvfs does not list the mounted phone as mounted")
	}
	if _, err := c.Mount(ctx, mounted); err != nil {
		t.Fatal(err)
	}
	if got := len(g.Calls.Load()); got != 1 {
		t.Errorf("mounting a mounted phone called %v", g.Calls.Load())
	}
	if err := c.Unmount(ctx, v); err != nil {
		t.Errorf("unmount a volume gvfs does not have mounted: %v", err)
	}
	if got := len(g.Calls.Load()); got != 1 {
		t.Errorf("unmounting an unmounted phone called %v", g.Calls.Load())
	}
}

// A phone whose screen is locked, or which was not allowed to share its
// files, is vfs.ErrLocked; another refusal is not.
func TestMountTellsLockedPhonesFromOtherFailures(t *testing.T) {
	g, c := fixture(t)
	ctx := t.Context()
	g.Refuse(t, gvfs.MTPMonitor, phone, gvfstest.Locked())
	if _, err := c.Mount(ctx, byName(t, volumes(t, c), phoneName)); !errors.Is(err, vfs.ErrLocked) {
		t.Errorf("a locked phone: %v, want %v", err, vfs.ErrLocked)
	}
	g.Refuse(t, gvfs.MTPMonitor, phone, gvfstest.Failed("the device went away"))
	if _, err := c.Mount(ctx, byName(t, volumes(t, c), phoneName)); err == nil || errors.Is(err, vfs.ErrLocked) || !strings.Contains(err.Error(), "went away") {
		t.Errorf("a failed mount: %v, want a failure that keeps gvfs's reason", err)
	}
	g.Refuse(t, gvfs.MTPMonitor, phone, nil)
	if _, err := c.Mount(ctx, byName(t, volumes(t, c), phoneName)); err != nil {
		t.Errorf("an unlocked phone: %v", err)
	}
}

// Unmounting a mounted device unmounts its mount in gvfs.
func TestUnmountUnmountsTheMount(t *testing.T) {
	g, c := fixture(t)
	ctx := t.Context()
	if _, err := c.Mount(ctx, byName(t, volumes(t, c), phoneName)); err != nil {
		t.Fatal(err)
	}
	v := byName(t, volumes(t, c), phoneName)
	if err := c.Unmount(ctx, v); err != nil {
		t.Fatal(err)
	}
	want := []string{gvfstest.CallMount + " " + v.ID, gvfstest.CallUnmount + " " + v.MountID}
	if got := g.Calls.Load(); !slices.Equal(got, want) {
		t.Errorf("unmounting called %v, want %v", got, want)
	}
	if byName(t, volumes(t, c), phoneName).Mounted {
		t.Error("gvfs still lists the phone as mounted")
	}
}
