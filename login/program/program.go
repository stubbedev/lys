// Package program names lys-login's two programs, installed side by side:
// the screens, and the display manager that starts them. It has the names of
// the PAM services and the account they run with too.
package program

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// Login is the login screen: the greeter and the lock screen.
	Login = "lys-login"
	// Daemon is the display manager and its workers.
	Daemon = "lys-login-daemon"
	// Greeter is the account the greeter runs as, and the name of its state.
	Greeter = "lys-greeter"
)

// The PAM services besides the one of Login, which reads a password.
const (
	AutologinService   = "lys-login-autologin"
	FingerprintService = "lys-login-fingerprint"
)

// Self is the path to start the running program, name, again by: the
// program of that name beside it, which is a package's wrapper setting the
// library path, else the running one.
func Self(name string) (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("find %s: %w", name, err)
	}
	return selfAt(exe, name), nil
}

func selfAt(exe, name string) string {
	if sibling := Beside(exe, name); isFile(sibling) {
		return sibling
	}
	return exe
}

func isFile(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Beside is the path of the program name installed beside self.
func Beside(self, name string) string { return filepath.Join(filepath.Dir(self), name) }
