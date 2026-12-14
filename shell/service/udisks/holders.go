package udisks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// ProcRoot is the kernel's process table, which Holders reads.
const ProcRoot = "/proc"

// processLinks are the links of a process that name a file it holds:
// its working directory, its root and its executable; its open files
// are the links under fd/.
var processLinks = []string{"cwd", "root", "exe"}

// Holders names the processes in the process table at proc that hold
// something under dir open, as their working directory, root,
// executable or an open file: what keeps a filesystem mounted at dir
// busy. Each name, the process's command, comes once, sorted. A
// process the user may not look into is not seen, as fuser does not
// see it; a table that cannot be read is an error.
func Holders(proc, dir string) ([]string, error) {
	entries, err := os.ReadDir(proc)
	if err != nil {
		return nil, fmt.Errorf("udisks: what holds %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if _, err := strconv.ParseUint(e.Name(), 10, 32); err != nil || !e.IsDir() {
			continue
		}
		at := filepath.Join(proc, e.Name())
		if !holds(at, dir) {
			continue
		}
		comm, err := os.ReadFile(filepath.Join(at, "comm")) //nolint:gosec // a process's comm under the table the caller names
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("udisks: what holds %s: %w", dir, err)
		}
		if name := strings.TrimSpace(string(comm)); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

// holds reports whether the process at its directory under the table
// holds something under dir.
func holds(process, dir string) bool {
	for _, link := range processLinks {
		if target, err := os.Readlink(filepath.Join(process, link)); err == nil && under(target, dir) {
			return true
		}
	}
	fds, err := os.ReadDir(filepath.Join(process, "fd"))
	if err != nil {
		return false
	}
	for _, fd := range fds {
		if target, err := os.Readlink(filepath.Join(process, "fd", fd.Name())); err == nil && under(target, dir) {
			return true
		}
	}
	return false
}

// under reports whether path is dir or lies beneath it.
func under(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
}
