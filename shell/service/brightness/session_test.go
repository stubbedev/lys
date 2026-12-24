package brightness

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/service/backlight"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/lib/xdg"
)

func TestSessionRootFollowsTheLoginRuntimeOrAConfiguredRoot(t *testing.T) {
	host := xdg.LoginRuntimeDir(os.Getuid())
	configured := t.TempDir()
	private := t.TempDir()
	for name, tc := range map[string]struct {
		root, runtime, want string
	}{
		"configured root": {configured, private, configured},
		"private runtime": {"", private, private},
		"login runtime":   {"", host, "/"},
		"no runtime":      {"", "", "/"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(SessionRootEnv, tc.root)
			t.Setenv(xdg.RuntimeDirEnv, tc.runtime)
			if got := SessionRoot(); got != tc.want {
				t.Errorf("SessionRoot = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSessionPathPlacesHostPathsUnderTheSessionRoot(t *testing.T) {
	root := t.TempDir()
	t.Setenv(SessionRootEnv, root)
	if got, want := SessionPath(kernfs.Dev), filepath.Join(root, "dev"); got != want {
		t.Errorf("SessionPath(/dev) = %q, want %q", got, want)
	}
	if got, want := SessionPath(string(backlight.System)), filepath.Join(root, string(backlight.System)); got != want {
		t.Errorf("SessionPath(%s) = %q, want %q", backlight.System, got, want)
	}
	t.Setenv(SessionRootEnv, "/")
	if got := SessionPath(kernfs.Dev); got != kernfs.Dev {
		t.Errorf("host SessionPath(/dev) = %q, want /dev", got)
	}
}

func TestDDCScansTheDeviceRootOfItsSession(t *testing.T) {
	for name, configured := range map[string]bool{
		"configured root": true,
		"private runtime": false,
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			if configured {
				t.Setenv(SessionRootEnv, root)
				t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
			} else {
				t.Setenv(SessionRootEnv, "")
				t.Setenv(xdg.RuntimeDirEnv, root)
			}
			dev := filepath.Join(root, "dev")
			if err := os.MkdirAll(dev, 0o755); err != nil {
				t.Fatal(err)
			}
			node := filepath.Join(dev, i2cNodePrefix+"7")
			if err := os.WriteFile(node, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			hw := linuxHardware(SessionRoot())
			var opened []string
			hw.openBus = func(path string) (i2cBus, error) {
				opened = append(opened, path)
				return nil, os.ErrPermission
			}
			if found := hw.scan(); len(found) != 0 {
				t.Fatalf("scan found %v with no answering bus", found)
			}
			if len(opened) != 1 || opened[0] != node {
				t.Errorf("scan opened %v, want only %s", opened, node)
			}
		})
	}
}

func TestDDCScansNothingInAPrivateRuntimeWithoutADeviceTree(t *testing.T) {
	t.Setenv(SessionRootEnv, "")
	t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
	hw := linuxHardware(SessionRoot())
	var opened []string
	hw.openBus = func(path string) (i2cBus, error) {
		opened = append(opened, path)
		return nil, os.ErrPermission
	}
	if found := hw.scan(); len(found) != 0 {
		t.Fatalf("scan found %v in an empty session root", found)
	}
	if len(opened) != 0 {
		t.Errorf("scan opened %v, want nothing", opened)
	}
}

func TestTheLoginSessionKeepsHostDevices(t *testing.T) {
	t.Setenv(SessionRootEnv, "")
	t.Setenv(xdg.RuntimeDirEnv, xdg.LoginRuntimeDir(os.Getuid()))
	hw := linuxHardware(SessionRoot())
	if hw.devDir != kernfs.Dev || hw.i2cAdapterDir != "/sys/bus/i2c/devices" {
		t.Errorf("login session hardware = %+v, want host /dev and /sys", hw)
	}
}
