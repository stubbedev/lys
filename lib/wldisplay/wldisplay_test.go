package wldisplay_test

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/wldisplay"
	"github.com/stubbedev/lys/lib/xdg"
)

func socket(display, runtimeDir string) (string, error) {
	return wldisplay.Socket(func(name string) string {
		return map[string]string{"WAYLAND_DISPLAY": display, xdg.RuntimeDirEnv: runtimeDir}[name]
	})
}

func TestSocketIsWhereTheEnvironmentPutsTheDisplay(t *testing.T) {
	for _, c := range []struct{ display, runtimeDir, want string }{
		{"", "/run/user/1000", "/run/user/1000/wayland-0"},
		{"wayland-7", "/run/user/1000", "/run/user/1000/wayland-7"},
		{"/tmp/own/socket", "/run/user/1000", "/tmp/own/socket"},
		{"/tmp/own/socket", "", "/tmp/own/socket"},
	} {
		if got, err := socket(c.display, c.runtimeDir); err != nil || got != c.want {
			t.Errorf("%q in %q: %q, %v; want %q", c.display, c.runtimeDir, got, err, c.want)
		}
	}
}

func TestSocketNeedsARuntimeDirectoryForAName(t *testing.T) {
	for _, dir := range []string{"", "run"} {
		if got, err := socket("wayland-7", dir); err == nil || !strings.Contains(err.Error(), "wayland-7") {
			t.Errorf("in %q: %q, %v; want an error naming the display", dir, got, err)
		}
	}
}
