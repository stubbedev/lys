// Package wldisplay finds the Wayland display the environment names.
package wldisplay

import (
	"fmt"
	"path/filepath"

	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// Env names the compositor's socket: a name in the runtime directory, or
	// an absolute path.
	Env = "WAYLAND_DISPLAY"
	// SocketEnv is the descriptor of a connection the parent made for this
	// client alone.
	SocketEnv = "WAYLAND_SOCKET"
	// Default is the display of an environment that names none.
	Default = "wayland-0"
)

// Socket is the path of the socket getenv names.
func Socket(getenv func(string) string) (string, error) {
	display := getenv(Env)
	if display == "" {
		display = Default
	}
	if filepath.IsAbs(display) {
		return display, nil
	}
	dir, ok := xdg.Env(getenv).RuntimeHome()
	if !ok {
		return "", fmt.Errorf("find the Wayland display %q: %s %q is not an absolute path", display, xdg.RuntimeDirEnv, getenv(xdg.RuntimeDirEnv))
	}
	return filepath.Join(dir, display), nil
}
