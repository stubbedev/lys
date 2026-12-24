package appnap

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/stubbedev/lys/lib/kernfs"
	"github.com/stubbedev/lys/power/nap"
	"github.com/stubbedev/lys/shell/service/brightness"
)

// UnitOf is the unit of a /proc/<pid>/cgroup in a user's manager.
func UnitOf(cgroup string) (nap.Unit, bool) {
	for line := range strings.Lines(cgroup) {
		path, ok := strings.CutPrefix(strings.TrimSpace(line), "0::")
		if !ok || !strings.Contains(path, "/user@") {
			continue
		}
		u, err := nap.ParseUnit(filepath.Base(path))
		return u, err == nil
	}
	return "", false
}

// ProcCgroup reads a process's cgroup file under proc.
func ProcCgroup(proc string) func(pid int32) ([]byte, error) {
	if proc == kernfs.Proc {
		proc = brightness.SessionPath(proc)
	}
	return func(pid int32) ([]byte, error) {
		return os.ReadFile(filepath.Join(proc, strconv.Itoa(int(pid)), "cgroup")) //nolint:gosec // under /proc
	}
}

// Units knows the unit of each process, read when it is first asked for
// and kept until Of is called without it. A process without a unit is
// read each time, and so is one in the unit of self, which starts apps
// there and moves them to their own.
type Units struct {
	cgroup func(pid int32) ([]byte, error)
	self   nap.Unit
	known  map[int32]nap.Unit
}

// NewUnits reads units with cgroup, for the process self.
func NewUnits(cgroup func(pid int32) ([]byte, error), self int32) (*Units, error) {
	u := &Units{cgroup: cgroup}
	own, _, err := u.read(self)
	u.self = own
	return u, err
}

// Of maps each pid to its unit; a process that is gone has none.
func (u *Units) Of(pids []int32) (map[int32]nap.Unit, error) {
	out := make(map[int32]nap.Unit, len(u.known))
	var errs error
	for _, pid := range pids {
		if _, done := out[pid]; done || pid <= 0 {
			continue
		}
		unit, ok := u.known[pid]
		if !ok || unit == u.self {
			var err error
			unit, ok, err = u.read(pid)
			errs = errors.Join(errs, err)
		}
		if ok {
			out[pid] = unit
		}
	}
	u.known = out
	return out, errs
}

func (u *Units) read(pid int32) (unit nap.Unit, ok bool, err error) {
	raw, err := u.cgroup(pid)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("the unit of process %d: %w", pid, err)
	}
	unit, ok = UnitOf(string(raw))
	return unit, ok, nil
}
