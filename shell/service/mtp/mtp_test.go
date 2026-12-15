package mtp

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/vfs"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs/mtpfstest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/waittest"
)

func start(t *testing.T, bus *mtpfstest.Bus) *Client {
	t.Helper()
	dbusBus := dbustest.Start(t)
	release, err := NewDaemon(bus.Source()).Export(dbusBus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return NewClient(dbusBus.Conn(t))
}

func TestTheServiceMountsAPhoneAndServesItsFiles(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(mtpfstest.Device{
		USB:   usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"},
		Files: map[string]string{"/Internal shared storage/notes.txt": "notes"},
	})
	bus.Plug(mtpfstest.Device{
		USB: usb.Device{Name: "1-2", Manufacturer: "Canon Inc.", Product: "Canon Digital Camera", Protocol: usb.PTP},
	})
	c := start(t, bus)
	ctx := context.Background()
	devs, err := c.Devices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 2 || devs[0] != (Device{Name: "1-3", Label: "Google Pixel 7"}) || devs[1] != (Device{Name: "1-2", Label: "Canon Digital Camera", Camera: true}) {
		t.Fatalf("devices %+v", devs)
	}
	conn, err := c.Open(ctx, "1-3")
	if err != nil {
		t.Fatal(err)
	}
	infos, err := conn.ReadDir(ctx, "/")
	if err != nil || len(infos) != 1 || infos[0].Name != "Internal shared storage" || !infos[0].IsDir {
		t.Fatalf("root listing %+v, %v", infos, err)
	}
	infos, err = conn.ReadDir(ctx, "/Internal shared storage")
	if err != nil || len(infos) != 1 || infos[0].Name != "notes.txt" || infos[0].IsDir {
		t.Fatalf("storage listing %+v, %v", infos, err)
	}
	f, err := conn.Open(ctx, "/Internal shared storage/notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(f)
	if err != nil || string(data) != "notes" {
		t.Fatalf("read %q, %v", data, err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	w, err := conn.Create(ctx, "/Internal shared storage/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got, err := conn.Stat(ctx, "/Internal shared storage/new.txt"); err != nil || got.Size != 5 {
		t.Fatalf("written file stat %+v, %v", got, err)
	}
	if err := conn.Mkdir(ctx, "/Internal shared storage/Album"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Rename(ctx, "/Internal shared storage/new.txt", "/Internal shared storage/Album/new.txt"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Remove(ctx, "/Internal shared storage/Album/new.txt"); err != nil {
		t.Fatal(err)
	}
	devs, err = c.Devices(ctx)
	if err != nil || len(devs) != 2 || !devs[0].Mounted {
		t.Fatalf("mounted devices %+v, %v", devs, err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ReadDir(ctx, "/"); !errors.Is(err, ErrGone) {
		t.Fatalf("listing after unmount = %v, want ErrGone", err)
	}
	if devs, _ := c.Devices(ctx); devs[0].Mounted {
		t.Errorf("unmounted phone still mounted: %+v", devs)
	}
}

func TestALockedPhoneAndAMissingDeviceSayWhy(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(mtpfstest.Device{
		USB:    usb.Device{Name: "2-1", Manufacturer: "Samsung", Product: "SAMSUNG_Android"},
		Locked: true,
	})
	c := start(t, bus)
	ctx := context.Background()
	if err := c.Mount(ctx, "2-1"); !errors.Is(err, vfs.ErrLocked) {
		t.Errorf("mounting a locked phone = %v, want ErrLocked", err)
	}
	if err := c.Mount(ctx, "9-9"); !errors.Is(err, ErrGone) {
		t.Errorf("mounting a missing phone = %v, want ErrGone", err)
	}
	devs, err := c.Devices(ctx)
	if err != nil || len(devs) != 1 || devs[0].Mounted {
		t.Errorf("locked phone listed as %+v, %v", devs, err)
	}
	if err := c.Unmount(ctx, "9-9"); !errors.Is(err, ErrGone) {
		t.Errorf("unmounting a missing phone = %v, want ErrGone", err)
	}
}

func TestAnUnpluggedPhoneIsDroppedFromTheSession(t *testing.T) {
	bus := mtpfstest.New()
	bus.Plug(mtpfstest.Device{
		USB:   usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"},
		Files: map[string]string{"/Internal shared storage/a.txt": "a"},
	})
	c := start(t, bus)
	ctx := context.Background()
	conn, err := c.Open(ctx, "1-3")
	if err != nil {
		t.Fatal(err)
	}
	bus.Unplug("1-3")
	waittest.Until(t, func() bool {
		_, err := conn.ReadDir(ctx, "/")
		return errors.Is(err, ErrGone)
	}, "the unplugged phone's session to close")
	devs, err := c.Devices(ctx)
	if err != nil || len(devs) != 0 {
		t.Errorf("devices after unplug %+v, %v", devs, err)
	}
}

func TestChangedIsEmittedWhenADeviceIsPluggED(t *testing.T) {
	bus := mtpfstest.New()
	dbusBus := dbustest.Start(t)
	release, err := NewDaemon(bus.Source()).Export(dbusBus.Conn(t))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	c := NewClient(dbusBus.Conn(t))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	changed := make(chan struct{}, 4)
	go func() { _ = c.Watch(ctx, func() { changed <- struct{}{} }) }()
	waittest.Until(t, func() bool { return len(changed) > 0 }, "the initial change")
	bus.Plug(mtpfstest.Device{USB: usb.Device{Name: "1-4", Manufacturer: "Google", Product: "Pixel 8"}})
	waittest.Until(t, func() bool {
		for len(changed) > 0 {
			<-changed
		}
		devs, _ := c.Devices(context.Background())
		return slices.ContainsFunc(devs, func(d Device) bool { return d.Name == "1-4" })
	}, "the plugged phone to be listed")
	devs, err := c.Devices(ctx)
	if err != nil || len(devs) != 1 || devs[0].Name != "1-4" {
		t.Errorf("devices %+v, %v", devs, err)
	}
}
