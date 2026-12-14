package sysinfo

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func procWithUptime(t *testing.T, uptime string) Kernel {
	t.Helper()
	proc := t.TempDir()
	if err := os.WriteFile(filepath.Join(proc, "uptime"), []byte(uptime), 0o600); err != nil {
		t.Fatal(err)
	}
	return Mounted(proc, t.TempDir())
}

func TestUptimeIsTheKernelsFirstField(t *testing.T) {
	got, err := procWithUptime(t, "273855.37 2071264.66\n").Uptime()
	if want := 273855*time.Second + 370*time.Millisecond; err != nil || got.Round(time.Millisecond) != want {
		t.Errorf("uptime %v, %v, want %v", got, err, want)
	}
}

func TestAnUptimeThatIsNoNumberIsAnError(t *testing.T) {
	for _, bad := range []string{"", "soon 1.0\n", "-4.0 1.0\n"} {
		if got, err := procWithUptime(t, bad).Uptime(); err == nil {
			t.Errorf("%q: uptime %v", bad, got)
		}
	}
	if _, err := Mounted(t.TempDir(), t.TempDir()).Uptime(); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no uptime file: %v", err)
	}
}

func TestTheDiskOfAPathIsTheNearestMountHoldingIt(t *testing.T) {
	k := Mounted(t.TempDir(), t.TempDir())
	var asked []string
	k.statfs = func(path string) (uint64, uint64, bool) {
		asked = append(asked, path)
		return 1000, 250, true
	}
	mounts := "/dev/a / ext4 rw 0 0\n/dev/b /home ext4 rw 0 0\n/dev/c /home2 xfs rw 0 0\n/dev/d /mnt/usb vfat rw 0 0\n"
	if err := os.WriteFile(filepath.Join(k.proc, "mounts"), []byte(mounts), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/home/u": "/home", "/home": "/home", "/home2/u/": "/home2", "/srv/data": "/"} {
		asked = nil
		d, ok := k.DiskOf(path)
		if !ok || d.MountPoint != want {
			t.Errorf("%s is on %q (%t), want %q", path, d.MountPoint, ok, want)
		}
		for _, a := range asked {
			if a == "/mnt/usb" {
				t.Errorf("%s asked a mount that cannot hold it: %q", path, asked)
			}
		}
	}
	if _, ok := Mounted(t.TempDir(), t.TempDir()).DiskOf("/home/u"); ok {
		t.Error("a disk without a mount table")
	}
}
