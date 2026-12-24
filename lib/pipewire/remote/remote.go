// Package remote finds the sockets a PipeWire client reaches the daemon by.
package remote

import (
	"path/filepath"
	"strings"

	"github.com/stubbedev/lys/lib/xdg"
)

const (
	// Env names the daemon's socket: a name, an absolute path, or @ for an
	// abstract socket.
	Env = "PIPEWIRE_REMOTE"
	// RuntimeDirEnv is the directory a named socket is in, before the
	// session's runtime directory.
	RuntimeDirEnv = "PIPEWIRE_RUNTIME_DIR"
	// Default is the socket name libpipewire connects to.
	Default = "pipewire-0"
	// systemRuntimeDir is where a system-wide daemon puts its socket.
	systemRuntimeDir = "/run/pipewire"
)

// Paths are the sockets to try, in libpipewire's order: env's
// $PIPEWIRE_REMOTE or pipewire-0, under $PIPEWIRE_RUNTIME_DIR or
// $XDG_RUNTIME_DIR and then the system daemon's directory.
func Paths(env xdg.Env) []string {
	name := env(Env)
	if name == "" {
		name = Default
	}
	if filepath.IsAbs(name) || strings.HasPrefix(name, "@") {
		return []string{name}
	}
	var paths []string
	if dir := env(RuntimeDirEnv); dir != "" {
		paths = append(paths, filepath.Join(dir, name))
	} else if dir := env(xdg.RuntimeDirEnv); dir != "" {
		paths = append(paths, filepath.Join(dir, name))
	}
	return append(paths, filepath.Join(systemRuntimeDir, name))
}
