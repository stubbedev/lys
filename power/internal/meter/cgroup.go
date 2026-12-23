package meter

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dirent"
	"github.com/stubbedev/lys/power/energy"
)

// cgroups samples the group of every unit of the tree and is the CPU time
// of the whole of it.
func (s *sampler) cgroups() (time.Duration, error) {
	root, err := s.OpenDirAt(unix.AT_FDCWD, []byte(s.m.Cgroup))
	if err != nil {
		return 0, fmt.Errorf("the root cgroup: %w", err)
	}
	defer func() { _ = unix.Close(root) }()
	total, err := s.usage(root)
	if err != nil {
		return 0, fmt.Errorf("the root cgroup %s: %w", s.m.Cgroup, err)
	}
	children, err := s.subdirs(root)
	if err != nil {
		return 0, fmt.Errorf("the root cgroup %s: %w", s.m.Cgroup, err)
	}
	return total, s.units(root, ".", children)
}

// units samples the units among and below the children of the cgroup rel,
// open at dir.
func (s *sampler) units(dir int, rel string, children []string) error {
	for _, name := range children {
		child := filepath.Join(rel, name)
		if err := s.unit(dir, name, child); err != nil && !Gone(err) {
			return fmt.Errorf("cgroup %s: %w", child, err)
		}
	}
	return nil
}

// unit samples the cgroup rel, name in its parent, or the units in it when
// it holds slices or is one.
func (s *sampler) unit(parent int, name, rel string) error {
	dir, err := s.OpenDirAt(parent, []byte(name))
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dir) }()
	children, err := s.subdirs(dir)
	if err != nil {
		return err
	}
	if isSlice(name) || slices.ContainsFunc(children, isSlice) {
		return s.units(dir, rel, children)
	}
	return s.group(dir, rel, children)
}

func isSlice(name string) bool { return strings.HasSuffix(name, ".slice") }

func (s *sampler) group(dir int, rel string, children []string) error {
	cpu, err := s.usage(dir)
	if err != nil {
		return err
	}
	if s.pids, err = s.appendIDs(s.pids[:0], dir, "cgroup.procs", children); err != nil {
		return err
	}
	pids := unique(s.pids)
	g := energy.Group{Cgroup: rel, CPU: cpu, Processes: make([]energy.Process, 0, len(pids))}
	for _, pid := range pids {
		p, alive, err := s.process(pid)
		if err != nil {
			return err
		}
		if alive {
			g.Processes = append(g.Processes, p)
		}
	}
	s.groups = append(s.groups, g)
	return nil
}

// IDs is the ids the file, cgroup.procs or cgroup.threads, of the cgroup
// at dir and of every one below it lists.
func IDs(dir, file string) ([]uint32, error) {
	f := newFiles()
	ids, err := f.appendTreeIDs(nil, unix.AT_FDCWD, dir, file)
	if err != nil {
		return nil, err
	}
	return unique(ids), nil
}

func unique(ids []uint32) []uint32 {
	slices.Sort(ids)
	return slices.Compact(ids)
}

func (f *files) appendTreeIDs(ids []uint32, parent int, name, file string) ([]uint32, error) {
	dir, err := f.OpenDirAt(parent, []byte(name))
	if Gone(err) {
		return ids, nil
	}
	if err != nil {
		return ids, err
	}
	defer func() { _ = unix.Close(dir) }()
	children, err := f.subdirs(dir)
	if err == nil {
		ids, err = f.appendIDs(ids, dir, file, children)
	}
	if err != nil {
		return ids, fmt.Errorf("cgroup %s: %w", name, err)
	}
	return ids, nil
}

// appendIDs is appendTreeIDs of the cgroup open at dir, whose children are
// known.
func (f *files) appendIDs(ids []uint32, dir int, file string, children []string) ([]uint32, error) {
	raw, err := f.ReadAt(dir, []byte(file))
	if err != nil && !Gone(err) {
		return ids, err
	}
	for field := range bytes.FieldsSeq(raw) {
		id, err := strconv.ParseUint(string(field), 10, 32)
		if err != nil {
			return ids, fmt.Errorf("parsing %s: %w", file, err)
		}
		ids = append(ids, uint32(id))
	}
	for _, name := range children {
		if ids, err = f.appendTreeIDs(ids, dir, name, file); err != nil {
			return ids, err
		}
	}
	return ids, nil
}

// subdirs is the sorted names of the cgroups in the one open at dir, none
// when it is gone.
func (f *files) subdirs(dir int) ([]string, error) {
	names, err := f.names(dir, func(e dirent.Entry) bool { return e.Type == unix.DT_DIR })
	if Gone(err) {
		return nil, nil
	}
	return names, err
}

var errNoUsage = errors.New("cpu.stat holds no usage_usec")

func (f *files) usage(dir int) (time.Duration, error) {
	raw, err := f.ReadAt(dir, []byte("cpu.stat"))
	if err != nil {
		return 0, err
	}
	for line := range bytes.Lines(raw) {
		value, ok := bytes.CutPrefix(line, []byte("usage_usec "))
		if !ok {
			continue
		}
		usec, err := strconv.ParseInt(string(bytes.TrimSpace(value)), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parsing usage_usec in cpu.stat: %w", err)
		}
		return time.Duration(usec) * time.Microsecond, nil
	}
	return 0, errNoUsage
}
