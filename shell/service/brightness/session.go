package brightness

import (
	"os"
	"path/filepath"

	"github.com/stubbedev/lys/lib/xdg"
)

// SessionRootEnv names a configured root for the session's devices.
const SessionRootEnv = "LYS_SHELL_ROOT"

// SessionRoot is the file-tree root the shell's hardware services read
// devices from: $LYS_SHELL_ROOT when set, the private runtime directory
// for a session outside /run/user/<uid>, and "/" for the login session.
func SessionRoot() string {
	if root := os.Getenv(SessionRootEnv); filepath.IsAbs(root) {
		return filepath.Clean(root)
	}
	if runtime := os.Getenv(xdg.RuntimeDirEnv); filepath.IsAbs(runtime) {
		if clean := filepath.Clean(runtime); clean != xdg.LoginRuntimeDir(os.Getuid()) {
			return clean
		}
	}
	return "/"
}

func sessionPath(root, path string) string {
	if root == "/" || root == "" || !filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

// SessionPath places path under the session's root.
func SessionPath(path string) string {
	return sessionPath(SessionRoot(), path)
}
