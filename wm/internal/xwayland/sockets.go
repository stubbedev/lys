package xwayland

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/wm/internal/handover"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/spawn"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const maxDisplays = 32

type sockets struct {
	n        int
	lockPath string
	path     string
	fds      [2]int
}

func bindDisplay(dir string, first int, remove func(string) error) (*sockets, []error, error) {
	socketDir := filepath.Join(dir, ".X11-unix")
	switch err := os.Mkdir(socketDir, 0o700); {
	case errors.Is(err, os.ErrExist):
	case err != nil:
		return nil, nil, fmt.Errorf("xwayland: make %s: %w", socketDir, err)
	default:
		if err := os.Chmod(socketDir, 0o777|os.ModeSticky); err != nil {
			return nil, nil, fmt.Errorf("xwayland: open %s to every X server: %w", socketDir, err)
		}
	}
	var skipped []error
	for n := first; n < maxDisplays; n++ {
		s, err := claimDisplay(n, filepath.Join(dir, fmt.Sprintf(".X%d-lock", n)), filepath.Join(socketDir, fmt.Sprintf("X%d", n)), remove)
		if _, ok := errors.AsType[*foreignError](err); ok {
			skipped = append(skipped, fmt.Errorf(":%d %w", n, err))
			continue
		}
		if errors.Is(err, unix.EADDRINUSE) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		if s != nil {
			return s, skipped, nil
		}
	}
	return nil, nil, errors.Join(append([]error{fmt.Errorf("xwayland: displays :0 to :%d in %s are all in use", maxDisplays-1, dir)}, skipped...)...)
}

func claimDisplay(n int, lock, path string, remove func(string) error) (*sockets, error) {
	taken, err := takeLock(lock, os.ReadFile, remove)
	if err != nil || !taken {
		return nil, err
	}
	s := &sockets{n: n, lockPath: lock, path: path, fds: [2]int{-1, -1}}
	if err := s.listen(remove); err != nil {
		return nil, errors.Join(err, s.close())
	}
	return s, nil
}

type foreignError struct {
	err error
}

func (e *foreignError) Error() string {
	return "is another user's: " + e.err.Error()
}

func (e *foreignError) Unwrap() error {
	return e.err
}

func removeStale(path string, remove func(string) error) error {
	switch err := remove(path); {
	case err == nil, errors.Is(err, os.ErrNotExist):
		return nil
	case errors.Is(err, os.ErrPermission):
		return &foreignError{err: err}
	default:
		return fmt.Errorf("xwayland: remove stale %s: %w", path, err)
	}
}

func takeLock(lock string, read func(string) ([]byte, error), remove func(string) error) (bool, error) {
	for range 2 {
		err := createLock(lock)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return false, err
		}
		switch state, err := lockHolder(lock, read); {
		case err != nil:
			return false, err
		case state == lockLive:
			return false, nil
		case state == lockStale:
			if err := removeStale(lock, remove); err != nil {
				return false, err
			}
		}
	}
	return false, nil
}

func writeLockTemp(lock string) (string, error) {
	f, err := os.CreateTemp(filepath.Dir(lock), filepath.Base(lock)+"-*")
	if err != nil {
		return "", fmt.Errorf("xwayland: create a lock to put at %s: %w", lock, err)
	}
	tmp := f.Name()
	_, err = fmt.Fprintf(f, "%10d\n", os.Getpid())
	if err = errors.Join(err, f.Chmod(0o444), f.Close()); err != nil {
		return "", errors.Join(fmt.Errorf("xwayland: write %s for %s: %w", tmp, lock, err), os.Remove(tmp))
	}
	return tmp, nil
}

func createLock(lock string) error {
	tmp, err := writeLockTemp(lock)
	if err != nil {
		return err
	}
	linked := os.Link(tmp, lock)
	if err := os.Remove(tmp); err != nil {
		return errors.Join(fmt.Errorf("xwayland: remove %s after linking it to %s: %w", tmp, lock, err), linked)
	}
	if linked != nil {
		return fmt.Errorf("xwayland: link %s: %w", lock, linked)
	}
	return nil
}

type lockState int

const (
	lockGone lockState = iota
	lockStale
	lockLive
)

func lockHolder(lock string, read func(string) ([]byte, error)) (lockState, error) {
	data, err := read(lock)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return lockGone, nil
	case errors.Is(err, os.ErrPermission):
		return lockLive, &foreignError{err: err}
	case err != nil:
		return lockLive, fmt.Errorf("xwayland: read %s: %w", lock, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return lockLive, nil
	}
	if errors.Is(unix.Kill(pid, 0), unix.ESRCH) {
		return lockStale, nil
	}
	return lockLive, nil
}

func (s *sockets) own() error {
	tmp, err := writeLockTemp(s.lockPath)
	if err != nil {
		return fmt.Errorf("xwayland: own display :%d: %w", s.n, err)
	}
	if err := os.Rename(tmp, s.lockPath); err != nil {
		return errors.Join(fmt.Errorf("xwayland: own display :%d: put %s at %s: %w", s.n, tmp, s.lockPath, err), os.Remove(tmp))
	}
	return nil
}

func (s *sockets) listen(remove func(string) error) error {
	abstract, err := listenUnix("@" + s.path)
	if err != nil {
		return err
	}
	s.fds[0] = abstract
	if err := removeStale(s.path, remove); err != nil {
		return err
	}
	s.fds[1], err = listenUnix(s.path)
	return err
}

func listenUnix(name string) (int, error) {
	fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return -1, fmt.Errorf("xwayland: socket for %s: %w", name, err)
	}
	if err := unix.Bind(fd, &unix.SockaddrUnix{Name: name}); err != nil {
		return -1, errors.Join(fmt.Errorf("xwayland: bind %s: %w", name, err), unix.Close(fd))
	}
	if err := unix.Listen(fd, 1); err != nil {
		return -1, errors.Join(fmt.Errorf("xwayland: listen on %s: %w", name, err), unix.Close(fd))
	}
	return fd, nil
}

func (s *sockets) close() error {
	paths := []string{s.lockPath}
	if s.fds[1] >= 0 {
		paths = []string{s.path, s.lockPath}
	}
	var errs []error
	for i, fd := range s.fds {
		if fd >= 0 {
			errs = append(errs, unix.Close(fd))
			s.fds[i] = -1
		}
	}
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("xwayland: release display :%d: %w", s.n, err)
	}
	return nil
}

type HandoverState struct {
	N        int
	LockPath string
	Path     string
	FDs      [2]int
	Process  *ProcessState
	WM       *WMState
}

type ProcessState struct {
	Pid    int
	PidFD  int
	Client int
}

func (s *Server) HandoverState(t *handover.FDs, kept map[*server.Client]int) (HandoverState, error) {
	st := HandoverState{N: s.socks.n, LockPath: s.socks.lockPath, Path: s.socks.path, FDs: [2]int{t.Add(s.socks.fds[0]), t.Add(s.socks.fds[1])}}
	p := s.proc
	if p == nil || !p.kept {
		return st, nil
	}
	client, ok := kept[s.clientOf(p)]
	if !ok {
		return HandoverState{}, fmt.Errorf("xwayland: the Wayland client of Xwayland on %s (pid %d) is not kept", s.Display(), p.child.Pid)
	}
	pidfd, err := p.child.DupPidFD()
	if err != nil {
		return HandoverState{}, fmt.Errorf("xwayland: keep Xwayland on %s: %w", s.Display(), err)
	}
	st.Process = &ProcessState{Pid: p.child.Pid, PidFD: t.AddOwned([]int{pidfd})[0], Client: client}
	if p.wm != nil {
		st.WM = p.wm.handoverState()
		if st.WM.Order, err = p.wm.rootOrder(func(w xproto.Window) bool {
			return p.wm.ids.foreign(w) || p.wm.windows[w] != nil
		}); err != nil {
			return HandoverState{}, err
		}
	}
	return st, nil
}

func Adopt(l *loop.Loop, d *server.Display, opts Options, st HandoverState, t *handover.FDs) (*Server, error) {
	opts, err := opts.resolved()
	if err != nil {
		return nil, err
	}
	socks := &sockets{n: st.N, lockPath: st.LockPath, path: st.Path}
	for i, n := range st.FDs {
		if socks.fds[i], err = t.Get(n); err != nil {
			return nil, err
		}
	}
	s, err := serve(l, d, opts, socks)
	if err != nil {
		return nil, err
	}
	if st.Process == nil {
		if err := s.arm(); err != nil {
			return nil, errors.Join(err, s.Close())
		}
		return s, nil
	}
	pidfd, err := t.Get(st.Process.PidFD)
	if err != nil {
		return nil, errors.Join(err, s.Close())
	}
	s.handover = st.WM
	s.watchExit(&process{child: spawn.Adopt(st.Process.Pid, pidfd), restored: st.Process.Client, notify: -1, up: true, inherited: true})
	return s, nil
}
