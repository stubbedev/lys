package proc

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/stubbedev/lys/desktop/spawn"
	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/polkit/internal/polkit"
)

type FS string

const System FS = kernfs.Proc

func (root FS) dir(pid polkit.PID) string {
	return filepath.Join(string(root), strconv.FormatUint(uint64(pid), 10))
}

// App is the id of the app that the process was started by, "" for none.
func (root FS) App(pid polkit.PID) (string, error) {
	cgroup, err := os.ReadFile(filepath.Join(root.dir(pid), "cgroup")) //nolint:gosec // a path under the proc root, built from a process id
	if err != nil {
		return "", fmt.Errorf("app of process %d: %w", pid, err)
	}
	return spawn.AppOf(string(cgroup)), nil
}

func (root FS) Name(pid polkit.PID) (string, error) {
	dir := root.dir(pid)
	if exe, err := os.Readlink(filepath.Join(dir, "exe")); err == nil {
		return filepath.Base(exe), nil
	}
	comm, err := os.ReadFile(filepath.Join(dir, "comm")) //nolint:gosec // a path under the proc root, built from a process id
	if err != nil {
		return "", fmt.Errorf("name of process %d: %w", pid, err)
	}
	return string(bytes.TrimSuffix(comm, []byte("\n"))), nil
}
