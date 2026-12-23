package meter

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/dirent"
	"github.com/stubbedev/lys/lib/kernfile"
	"github.com/stubbedev/lys/lib/procstat"
	"github.com/stubbedev/lys/power/energy"
)

// process samples process pid, false when it is gone.
func (s *sampler) process(pid uint32) (energy.Process, bool, error) {
	p, st, err := s.readProcess(pid)
	if Gone(err) {
		return energy.Process{}, false, nil
	}
	if err == nil {
		p.CPU, err = st.CPU()
	}
	if err != nil {
		return energy.Process{}, false, fmt.Errorf("process %d: %w", pid, err)
	}
	return p, true, nil
}

func (s *sampler) readProcess(pid uint32) (energy.Process, procstat.Stat, error) {
	s.path = append(append(s.path[:0], s.m.Proc...), '/')
	s.path = strconv.AppendUint(s.path, uint64(pid), 10)
	dir, err := s.OpenDirAt(unix.AT_FDCWD, s.path)
	if err != nil {
		return energy.Process{}, procstat.Stat{}, err
	}
	defer func() { _ = unix.Close(dir) }()
	return s.readProcessAt(dir, pid)
}

// readProcessAt reads process pid through its procfs directory, open at dir:
// once the process is gone nothing is read through it, even where another
// was given its id.
func (s *sampler) readProcessAt(dir int, pid uint32) (energy.Process, procstat.Stat, error) {
	raw, err := s.ReadAt(dir, []byte("stat"))
	if err != nil {
		return energy.Process{}, procstat.Stat{}, err
	}
	st, err := procstat.Parse(raw)
	if err != nil {
		return energy.Process{}, procstat.Stat{}, err
	}
	p := energy.Process{
		ID: energy.ProcessID{PID: pid, Start: st.StartTime}, Parent: st.Parent, Command: st.Comm,
		GPU: map[energy.DRMClient]map[string]energy.Engine{},
	}
	if mayBeShortened(st.Comm) {
		argv0, err := s.firstArg(dir)
		if err != nil {
			return energy.Process{}, procstat.Stat{}, err
		}
		p.Command = programName(st.Comm, argv0)
	}
	readable := true
	exe, err := s.ReadLinkAt(dir, []byte("exe"))
	switch {
	case errors.Is(err, fs.ErrPermission):
		s.gaps.ProcessesUnreadable++
		readable = false
	case err != nil:
		return energy.Process{}, procstat.Stat{}, err
	default:
		p.Exe = s.texts.of(exe)
	}
	if p.Threads, err = s.threads(dir); err != nil {
		return energy.Process{}, procstat.Stat{}, err
	}
	if !readable {
		return p, st, nil
	}
	return p, st, s.clients(&p, dir)
}

const commLen = 15

func mayBeShortened(comm string) bool {
	return len(comm) == commLen || strings.HasPrefix(comm, ".")
}

func programName(comm, argv0 string) string {
	if argv0 == "" {
		return comm
	}
	program := filepath.Base(argv0)
	truncated := len(comm) == commLen
	if truncated && strings.HasPrefix(program, comm) {
		return program
	}
	for _, suffix := range []string{"-wrapped", "-unwrapped"} {
		wrapper := "." + program + suffix
		if comm == wrapper || truncated && strings.HasPrefix(wrapper, comm) {
			return program
		}
	}
	return comm
}

// maxArg is how much of a command line is read for an end of its first
// argument.
const maxArg = 4096

func holdsFirstArg(cmdline []byte) bool {
	return len(cmdline) >= maxArg || bytes.IndexByte(cmdline, 0) >= 0
}

func (s *sampler) firstArg(dir int) (string, error) {
	raw, err := s.ReadUntil(dir, []byte("cmdline"), holdsFirstArg)
	if err != nil {
		return "", err
	}
	arg, _, _ := bytes.Cut(raw, []byte{0})
	return s.texts.of(arg), nil
}

func (s *sampler) threads(dir int) ([]energy.Thread, error) {
	if err := s.listThreads(dir); err != nil {
		return nil, err
	}
	threads := make([]energy.Thread, 0, len(s.tids))
	for _, tid := range s.tids {
		s.path = strconv.AppendUint(append(s.path[:0], "task/"...), uint64(tid), 10)
		s.path = append(s.path, "/status"...)
		raw, err := s.ReadUntil(dir, s.path, holdsSwitches)
		if Gone(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		name, switches, err := s.threadStatus(raw)
		if err != nil {
			return nil, fmt.Errorf("thread %d: %w", tid, err)
		}
		threads = append(threads, energy.Thread{TID: tid, Name: name, Switches: switches})
	}
	return threads, nil
}

// listThreads puts the ids of the threads of the process at dir in s.tids,
// sorted.
func (s *sampler) listThreads(dir int) error {
	tasks, err := s.OpenDirAt(dir, []byte("task"))
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(tasks) }()
	s.tids = s.tids[:0]
	var malformed error
	_, err = dirent.Each(tasks, s.entries, func(e dirent.Entry) bool {
		tid, err := strconv.ParseUint(string(e.Name), 10, 32)
		if err != nil {
			malformed = fmt.Errorf("a thread's id: %w", err)
			return false
		}
		s.tids = append(s.tids, uint32(tid))
		return true
	})
	slices.Sort(s.tids)
	return cmp.Or(malformed, err)
}

const (
	voluntarySwitches   = "voluntary_ctxt_switches"
	involuntarySwitches = "nonvoluntary_ctxt_switches"
)

// holdsSwitches tells a thread's status read as far as both its counts, of
// which the kernel writes the involuntary one last.
func holdsSwitches(status []byte) bool {
	return bytes.HasSuffix(status, []byte("\n")) && bytes.Contains(status, []byte("\n"+involuntarySwitches+":"))
}

var errNoSwitches = errors.New("its status holds no context switch counts")

func (s *sampler) threadStatus(raw []byte) (name string, switches uint64, err error) {
	found := 0
	for key, value := range kernfile.Fields(raw) {
		switch string(key) {
		case "Name":
			name = s.texts.of(value)
		case voluntarySwitches, involuntarySwitches:
			n, err := strconv.ParseUint(string(value), 10, 64)
			if err != nil {
				return "", 0, fmt.Errorf("parsing its %s: %w", key, err)
			}
			switches += n
			found++
		}
	}
	if found != 2 {
		return "", 0, errNoSwitches
	}
	return name, switches, nil
}

// clients adds to p the DRM clients of the process at dir no process
// before it holds.
func (s *sampler) clients(p *energy.Process, dir int) error {
	err := s.descriptors(dir, func(fds int, fd []byte) error {
		err := s.client(p, dir, fds, fd)
		if Gone(err) {
			return nil
		}
		return err
	})
	switch {
	case Gone(err):
		return nil
	case errors.Is(err, fs.ErrPermission):
		s.gaps.ProcessesUnreadable++
		return nil
	}
	return err
}

// descriptors hands visit each descriptor of the process at dir, a link in
// the directory open at fds, until visit fails.
func (s *sampler) descriptors(dir int, visit func(fds int, fd []byte) error) error {
	fds, err := s.OpenDirAt(dir, []byte("fd"))
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fds) }()
	var failed error
	_, err = dirent.Each(fds, s.entries, func(e dirent.Entry) bool {
		failed = visit(fds, e.Name)
		return failed == nil
	})
	return cmp.Or(failed, err)
}

// driPrefix starts the link of a descriptor open on a DRM device.
const driPrefix = "/dev/dri/"

func (s *sampler) client(p *energy.Process, dir, fds int, fd []byte) error {
	target, err := s.ReadLinkAt(fds, fd)
	if err != nil || !bytes.HasPrefix(target, []byte(driPrefix)) {
		return err
	}
	s.path = append(append(s.path[:0], "fdinfo/"...), fd...)
	raw, err := s.ReadAt(dir, s.path)
	if err != nil {
		return err
	}
	client, ok, err := s.drmClient(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	if !ok || s.seen[client] {
		return nil
	}
	engines, err := s.engines(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	s.seen[client] = true
	p.GPU[client] = engines
	return nil
}

// drmClient is the DRM client the fdinfo raw is of, false when it is of
// none.
func (s *sampler) drmClient(raw []byte) (client energy.DRMClient, ok bool, err error) {
	var driver string
	for key, value := range kernfile.Fields(raw) {
		switch string(key) {
		case "drm-driver":
			driver = s.texts.of(value)
		case "drm-pdev":
			client.Device = s.texts.of(value)
		case "drm-client-id":
			if client.ID, err = parseCount(key, value); err != nil {
				return energy.DRMClient{}, false, err
			}
			ok = true
		}
	}
	client.Device = cmp.Or(client.Device, driver)
	return client, ok, nil
}

// engines is the time each engine ran for the DRM client the fdinfo raw is
// of.
func (s *sampler) engines(raw []byte) (map[string]energy.Engine, error) {
	engines := map[string]energy.Engine{}
	for key, value := range kernfile.Fields(raw) {
		if bytes.HasPrefix(key, []byte("drm-engine-capacity-")) {
			continue
		}
		if engine, ok := bytes.CutPrefix(key, []byte("drm-engine-")); ok {
			ns, err := parseCount(key, bytes.TrimSuffix(value, []byte(" ns")))
			if err != nil {
				return nil, err
			}
			engines[s.texts.of(engine)] = energy.Engine{Clock: energy.EngineNanoseconds, Busy: ns}
		}
		if engine, ok := bytes.CutPrefix(key, []byte("drm-total-cycles-")); ok {
			n, err := parseCount(key, value)
			if err != nil {
				return nil, err
			}
			name := s.texts.of(engine)
			engines[name] = energy.Engine{Clock: energy.EngineCycles, Busy: engines[name].Busy, Total: n}
		}
		if engine, ok := bytes.CutPrefix(key, []byte("drm-cycles-")); ok {
			n, err := parseCount(key, value)
			if err != nil {
				return nil, err
			}
			name := s.texts.of(engine)
			engines[name] = energy.Engine{Clock: energy.EngineCycles, Busy: n, Total: engines[name].Total}
		}
	}
	return engines, nil
}

func parseCount(key, value []byte) (uint64, error) {
	n, err := strconv.ParseUint(string(value), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %q: %w", key, value, err)
	}
	return n, nil
}
