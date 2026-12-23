package bar

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/mtp/usb"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/vfs/mtpfs/mtpfstest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/shellbus/shellbustest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	mtpservice "github.com/stubbedev/lys/shell/service/mtp"
	"github.com/stubbedev/lys/shell/service/udisks"
	"github.com/stubbedev/lys/shell/service/udisks/udiskstest"
	"github.com/stubbedev/lys/shell/service/udisks/volumename"
)

const (
	stickDrive  = dbus.ObjectPath("/org/freedesktop/UDisks2/drives/stick")
	fixedDrive  = dbus.ObjectPath("/org/freedesktop/UDisks2/drives/disk")
	stickVolume = dbus.ObjectPath("/org/freedesktop/UDisks2/block_devices/sdb1")
	homeVolume  = dbus.ObjectPath("/org/freedesktop/UDisks2/block_devices/sda3")
	vaultVolume = dbus.ObjectPath("/org/freedesktop/UDisks2/block_devices/sdb2")
)

// drivesOver is the launcher's drives over a fake UDisks2 holding a
// stick with a filesystem and a locked container, and an internal disk;
// busy processes are read from the table at proc.
func drivesOver(t *testing.T, proc string) (*udiskstest.UDisks, launcherDrives) {
	t.Helper()
	u := udiskstest.Start(t)
	u.AddDrive(t, stickDrive, udiskstest.Drive{Removable: true, CanPowerOff: true})
	u.AddDrive(t, fixedDrive, udiskstest.Drive{})
	u.AddVolume(t, stickVolume, udiskstest.Volume{Label: "STICK", Size: 16_000_000_000, Drive: stickDrive})
	u.AddVolume(t, vaultVolume, udiskstest.Volume{Size: 1_000_000, Drive: stickDrive, Encrypted: true})
	u.AddVolume(t, homeVolume, udiskstest.Volume{Label: "data", Drive: fixedDrive})
	return u, launcherDrives{client: udisks.New(u.Client(t), volumename.Localized), proc: proc}
}

func TestTheDrivesSourceListsTheRemovableVolumesItCanMount(t *testing.T) {
	_, l := drivesOver(t, t.TempDir())
	ctx := context.Background()
	drives, err := l.Drives(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(drives) != 1 || drives[0].Label != "STICK" || drives[0].MountPoint != "" || drives[0].Size == "" {
		t.Fatalf("drives %+v, want the stick's filesystem alone, unmounted", drives)
	}
	at, err := l.Mount(ctx, drives[0].Key)
	if err != nil || at == "" {
		t.Fatalf("mount = %q, %v", at, err)
	}
	if again, err := l.Mount(ctx, drives[0].Key); err != nil || again != at {
		t.Errorf("mounting a mounted drive = %q, %v, want where it is", again, err)
	}
	if drives, _ = l.Drives(ctx); drives[0].MountPoint != at {
		t.Errorf("the mounted drive is at %q, want %q", drives[0].MountPoint, at)
	}
	if err := l.Unmount(ctx, drives[0].Key); err != nil {
		t.Fatal(err)
	}
	if drives, _ = l.Drives(ctx); drives[0].MountPoint != "" {
		t.Errorf("still mounted at %q", drives[0].MountPoint)
	}
}

func TestABusyDriveNamesTheProcessesHoldingIt(t *testing.T) {
	proc := t.TempDir()
	u, l := drivesOver(t, proc)
	ctx := context.Background()
	at, err := l.Mount(ctx, string(stickVolume))
	if err != nil {
		t.Fatal(err)
	}
	for pid, comm := range map[string]string{"40": "vlc", "41": "bash"} {
		dir := filepath.Join(proc, pid)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "comm"), []byte(comm+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(at, filepath.Join(dir, "cwd")); err != nil {
			t.Fatal(err)
		}
	}
	u.Busy.Store(true)
	for name, do := range map[string]func(context.Context, string) error{"unmount": l.Unmount, "eject": l.Eject} {
		err := do(ctx, string(stickVolume))
		busy, ok := errors.AsType[*search.DriveBusyError](err)
		if !ok || !slices.Equal(busy.Holders, []string{"bash", "vlc"}) || !errors.Is(err, udisks.ErrBusy) {
			t.Errorf("a busy %s = %v, want bash and vlc named", name, err)
		}
	}
	if slices.Contains(u.Calls.Load(), udiskstest.CallPowerOff+" "+string(stickDrive)) {
		t.Error("a busy drive was powered off")
	}
}

func TestADriveUnpluggedIsGone(t *testing.T) {
	u, l := drivesOver(t, t.TempDir())
	u.Remove(t, stickVolume)
	ctx := context.Background()
	if _, err := l.Mount(ctx, string(stickVolume)); !errors.Is(err, search.ErrDriveGone) {
		t.Errorf("mounting an unplugged drive = %v", err)
	}
	if err := l.Eject(ctx, string(stickVolume)); !errors.Is(err, search.ErrDriveGone) {
		t.Errorf("ejecting an unplugged drive = %v", err)
	}
}

// trashed puts a file into the trash at dir, as the trash spec lays it
// out.
func trashed(t *testing.T, dir, name string) {
	t.Helper()
	for sub, data := range map[string]string{"files/" + name: "x", "info/" + name + ".trashinfo": "[Trash Info]\nPath=/home/me/" + name + "\nDeletionDate=2026-01-02T03:04:05\n"} {
		p := filepath.Join(dir, sub)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheTrashIsCountedAndEmptiedAcrossItsDirectories(t *testing.T) {
	home, stick := filepath.Join(t.TempDir(), "Trash"), filepath.Join(t.TempDir(), ".Trash-1000")
	trashed(t, home, "a.txt")
	trashed(t, home, "b.txt")
	trashed(t, stick, "c.txt")
	l := launcherTrash{dirs: func() []string { return []string{home, stick, filepath.Join(t.TempDir(), "none")} }}
	ctx := context.Background()
	if n, err := l.Count(ctx); err != nil || n != 3 {
		t.Fatalf("count = %d, %v, want 3", n, err)
	}
	if err := l.Empty(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := l.Count(ctx); err != nil || n != 0 {
		t.Errorf("count once emptied = %d, %v", n, err)
	}
}

func TestTheDrivesSourceFollowsUDisks2IntoTheNextSession(t *testing.T) {
	var ctx ModuleContext
	cfg := config.Defaults()
	deps := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{})
	if none := deps(); none.Drives != nil || none.Trash != nil {
		t.Fatalf("a shell without UDisks2 or a trash offers %+v %+v", none.Drives, none.Trash)
	}
	u := udiskstest.Start(t)
	ctx.Drives = udisks.New(u.Client(t), volumename.Localized)
	if deps().Drives == nil {
		t.Error("UDisks2 started, the session offers no drives")
	}
}

type fakePhones struct {
	devices []mtpservice.Device
	err     error
	calls   []string
}

func (f *fakePhones) Devices(context.Context) ([]mtpservice.Device, error) {
	if f.err != nil {
		return nil, f.err
	}
	return slices.Clone(f.devices), nil
}

func (f *fakePhones) Mount(_ context.Context, name string) error {
	if f.err != nil {
		return f.err
	}
	f.calls = append(f.calls, "mount "+name)
	return nil
}

func (f *fakePhones) Unmount(_ context.Context, name string) error {
	if f.err != nil {
		return f.err
	}
	f.calls = append(f.calls, "unmount "+name)
	return nil
}

func (f *fakePhones) Eject(_ context.Context, name string) error {
	if f.err != nil {
		return f.err
	}
	f.calls = append(f.calls, "eject "+name)
	return nil
}

func TestTheLauncherDrivesSourceOffersMTPPhones(t *testing.T) {
	f := &fakePhones{devices: []mtpservice.Device{
		{Name: "1-3", Label: "Google Pixel 7"},
		{Name: "1-2", Label: "Canon Digital Camera", Camera: true, Mounted: true},
	}}
	l := launcherDrives{mtp: f}
	ctx := context.Background()
	phones, err := l.Phones(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(phones) != 2 || phones[0].Key != "mtp:1-3" || phones[0].Icon != symbolic.Smartphone || phones[0].MountPoint != "" ||
		phones[1].Key != "mtp:1-2" || phones[1].Icon != symbolic.Camera || phones[1].MountPoint != "mtp://1-2/" {
		t.Fatalf("phones %+v", phones)
	}
	at, err := l.Mount(ctx, "mtp:1-3")
	if err != nil || at != "mtp://1-3/" {
		t.Fatalf("mount = %q, %v", at, err)
	}
	if err := l.Unmount(ctx, "mtp:1-3"); err != nil {
		t.Fatal(err)
	}
	if err := l.Eject(ctx, "mtp:1-2"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"mount 1-3", "unmount 1-3", "eject 1-2"}; !slices.Equal(f.calls, want) {
		t.Errorf("calls %q, want %q", f.calls, want)
	}
	f.err = mtpservice.ErrGone
	if _, err := l.Mount(ctx, "mtp:1-3"); !errors.Is(err, search.ErrDriveGone) {
		t.Errorf("mounting an unplugged phone = %v, want ErrDriveGone", err)
	}
	if err := l.Unmount(ctx, "mtp:1-3"); !errors.Is(err, search.ErrDriveGone) {
		t.Errorf("unmounting an unplugged phone = %v, want ErrDriveGone", err)
	}
	if err := l.Eject(ctx, "mtp:1-3"); !errors.Is(err, search.ErrDriveGone) {
		t.Errorf("ejecting an unplugged phone = %v, want ErrDriveGone", err)
	}
}

func TestTheLauncherOffersMTPPhonesWithoutUDisks2(t *testing.T) {
	bus := dbustest.Start(t)
	mtpBus := mtpfstest.New()
	mtpBus.Plug(mtpfstest.Device{USB: usb.Device{Name: "1-3", Manufacturer: "Google", Product: "Pixel 7"}})
	shellbustest.Serve(t, bus.Conn(t), mtpservice.NewDaemon(mtpBus.Source()).Export)
	var ctx ModuleContext
	ctx.MTP = mtpservice.NewClient(bus.Conn(t))
	cfg := config.Defaults()
	deps := panelDeps(func() *config.Config { return cfg }, func() ModuleContext { return ctx }, panelExtras{})
	d := deps()
	if d.Drives == nil {
		t.Fatal("a shell with MTP and no UDisks2 offers no drives")
	}
	phones, err := d.Drives.(search.Phones).Phones(context.Background())
	if err != nil || len(phones) != 1 || phones[0].Label != "Google Pixel 7" || phones[0].Key != "mtp:1-3" {
		t.Fatalf("phones %+v, %v", phones, err)
	}
}
