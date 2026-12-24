// Package xdisplay names the files an X server claims its display with, as
// every X server and client on the machine knows them.
package xdisplay

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Env names the display a client connects to.
const Env = "DISPLAY"

const (
	// SocketDirName is the directory of the servers' sockets, in the one
	// that holds their lock files.
	SocketDirName = ".X11-unix"
	// SocketDir is that directory on a running system.
	SocketDir = "/tmp/" + SocketDirName

	lockPrefix = ".X"
	lockSuffix = "-lock"
)

// Root is the directory that holds SocketDir and the lock files.
func Root() string { return filepath.Dir(SocketDir) }

// Number is an X display: 1 is :1.
type Number int

// Parse reads the number of a display such as :1, host:1 or :1.0.
func Parse(display string) (Number, error) {
	_, rest, ok := strings.Cut(display, ":")
	if !ok {
		return 0, fmt.Errorf("bad X display %q: no colon before its number", display)
	}
	digits, _, _ := strings.Cut(rest, ".")
	n, err := strconv.ParseUint(digits, 10, 31)
	if err != nil {
		return 0, fmt.Errorf("bad X display %q: %w", display, err)
	}
	return Number(n), nil
}

// OfLock is the display whose lock file is called name.
func OfLock(name string) (Number, bool) {
	digits, ok := strings.CutPrefix(name, lockPrefix)
	if !ok {
		return 0, false
	}
	if digits, ok = strings.CutSuffix(digits, lockSuffix); !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(digits, 10, 31)
	return Number(n), err == nil && Number(n).LockName() == name
}

func (n Number) String() string { return ":" + strconv.Itoa(int(n)) }

// LockName is the file in Root that holds the process id of n's server.
func (n Number) LockName() string { return lockPrefix + strconv.Itoa(int(n)) + lockSuffix }

// SocketName is n's socket in SocketDir.
func (n Number) SocketName() string { return "X" + strconv.Itoa(int(n)) }
