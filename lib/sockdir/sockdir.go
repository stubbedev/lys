// Package sockdir gives tests a directory short enough to hold Unix
// sockets. sun_path holds 108 bytes, and t.TempDir() nests the test's
// name under TMPDIR, which the flake dev shell puts at
// $RUNNER_TEMP/nix-shell.XXXXXX on CI: a socket bound there overflows
// and the bind fails with EINVAL. A test binary isolated by testhome
// has a short TMPDIR on /dev/shm; under any other TMPDIR too long to
// hold a socket path, Dir fails naming the path and the limit.
package sockdir

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// sunPathLen is the size of sun_path, the terminating NUL included.
const sunPathLen = len(unix.RawSockaddrUnix{}.Path)

// nameRoom is the length of the relative socket path, such as
// lys-secrets/control or .socket2.sock, every directory Dir returns has
// room for.
const nameRoom = 32

// Dir creates a fresh directory directly under TMPDIR and removes it
// when the test ends. Every socket path of up to 32 bytes under it fits
// sun_path; Dir fails the test where TMPDIR is too long for that.
func Dir(t testing.TB) string {
	t.Helper()
	dir, err := create()
	if err != nil {
		t.Fatalf("sockdir: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("sockdir: remove %s: %v", dir, err)
		}
	})
	return dir
}

func create() (string, error) {
	dir, err := os.MkdirTemp("", "ls")
	if err != nil {
		return "", fmt.Errorf("create a socket directory under %s: %w", os.TempDir(), err)
	}
	if err := fits(dir); err != nil {
		return "", errors.Join(err, os.Remove(dir))
	}
	return dir, nil
}

func fits(dir string) error {
	longest := filepath.Join(dir, strings.Repeat("s", nameRoom))
	if len(longest) < sunPathLen {
		return nil
	}
	return fmt.Errorf("a socket path under %s, such as %s, takes %d bytes and a NUL, over sun_path's %d: run the tests under testhome or a shorter TMPDIR", dir, longest, len(longest), sunPathLen)
}
