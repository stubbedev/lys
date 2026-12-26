package main

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/logind"
	"github.com/stubbedev/lys/lib/logind/logindtest"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/looptest"
	"github.com/stubbedev/lys/wm/internal/session"
)

type upgradingHolder struct {
	h       *holder
	lysWM   int
	child   *holderWorker
	release *os.File
}

type lysWMState int

const (
	lysWMRuns lysWMState = iota
	lysWMGone
	lysWMGoneWithAMessageUnread
)

func holdUpgrade(t *testing.T, state lysWMState) upgradingHolder {
	t.Helper()
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if state == lysWMGoneWithAMessageUnread {
		if err := session.SendHolder(pair[0], session.HolderMsg{Op: session.OpSleep, On: true}); err != nil {
			t.Fatal(err)
		}
	}
	if state == lysWMRuns {
		t.Cleanup(func() { _ = unix.Close(pair[1]) })
	} else if err := unix.Close(pair[1]); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(pair[0]) })
	current := &holderWorker{pid: -1, fd: pair[0]}
	h := &holder{l: l, current: current, workers: map[int]*holderWorker{current.pid: current}, devices: map[session.Device]heldDevice{}, status: 1}
	held, release, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	t.Cleanup(func() { _ = release.Close() })
	child, err := h.spawn(shellPath(t), []string{"-c", "exec cat <&4 >/dev/null"}, []*os.File{held}, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	return upgradingHolder{h: h, lysWM: pair[1], child: child, release: release}
}

func (u upgradingHolder) childExits(t *testing.T) {
	t.Helper()
	if err := u.release.Close(); err != nil {
		t.Fatal(err)
	}
	looptest.RunUntil(t, u.h.l, "the holder to handle the upgrade child's exit", func() bool {
		_, running := u.h.workers[u.child.pid]
		return !running
	})
}

func TestTheHolderTellsARunningLysWMThatTheUpgradesChildExited(t *testing.T) {
	u := holdUpgrade(t, lysWMRuns)
	u.childExits(t)
	m, fds, err := session.RecvHolder(u.lysWM)
	if err != nil {
		t.Fatal(err)
	}
	if m.Op != session.OpExited || m.PID != u.child.pid || len(fds) != 0 {
		t.Fatalf("lys-wm received %+v with %d fds, want the exit of %d", m, len(fds), u.child.pid)
	}
}

func TestTheSessionEndsWithStatusZeroWhenTheUpgradesChildOutlivesLysWM(t *testing.T) {
	for name, state := range map[string]lysWMState{"nothing unread": lysWMGone, "a message unread": lysWMGoneWithAMessageUnread} {
		t.Run(name, func(t *testing.T) {
			u := holdUpgrade(t, state)
			u.childExits(t)
			u.h.l.Hand("the exit of lys-wm", func() error { return u.h.exited(u.h.current, nil) })
			if err := u.h.l.Run(); err != nil {
				t.Fatalf("the session ended with %v", err)
			}
			if u.h.status != 0 {
				t.Fatalf("the holder exits with status %d, want 0", u.h.status)
			}
		})
	}
}

const holderSession logind.SessionID = "1"

func holdDevices(t *testing.T) (*holder, *logindtest.Logind, int) {
	t.Helper()
	fake := logindtest.Start(t, logindtest.Config{Own: holderSession})
	l, err := loop.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(pair[0]); _ = unix.Close(pair[1]) })
	current := &holderWorker{pid: -1, fd: pair[0]}
	h := &holder{l: l, current: current, workers: map[int]*holderWorker{current.pid: current}, devices: map[session.Device]heldDevice{}}
	if h.lg, err = session.Open(l, fake.Bus.Address, func(k string) string {
		if k == logind.SessionIDEnv {
			return string(holderSession)
		}
		return ""
	}, h); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.lg.Close() })
	return h, fake, pair[1]
}

func (h *holder) takeOverTheSocket(t *testing.T, lysWM int, path string) session.HolderMsg {
	t.Helper()
	if err := h.handle(h.current, session.HolderMsg{Op: session.OpTake, ID: 1, Path: path}, nil); err != nil {
		t.Fatal(err)
	}
	for {
		m, fds, err := session.RecvHolder(lysWM)
		if err != nil {
			t.Fatal(err)
		}
		for _, fd := range fds {
			_ = unix.Close(fd)
		}
		if m.Op != session.OpReply {
			continue
		}
		if m.Err != "" || len(fds) != 1 {
			t.Fatalf("the holder took %s with %d fds: %s", path, len(fds), m.Err)
		}
		return m
	}
}

func TestTheHolderSaysWhetherTheSessionWasActiveForEachTake(t *testing.T) {
	h, fake, lysWM := holdDevices(t)
	null, err := session.DeviceOf(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	if m := h.takeOverTheSocket(t, lysWM, os.DevNull); m.Inactive {
		t.Fatal("a take while the session is active was marked inactive")
	}
	if err := h.DevicePaused(null); err != nil {
		t.Fatal(err)
	}
	if m := h.takeOverTheSocket(t, lysWM, os.DevNull); !m.Inactive {
		t.Fatal("a take of a held device logind paused was marked active")
	}
	fd, err := unix.Open(os.DevNull, unix.O_RDWR|unix.O_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.DeviceResumed(null, fd); err != nil {
		t.Fatal(err)
	}
	if m := h.takeOverTheSocket(t, lysWM, os.DevNull); m.Inactive {
		t.Fatal("a take of a held device logind resumed was marked inactive")
	}
	if err := h.release(h.current, null); err != nil {
		t.Fatal(err)
	}
	fake.SetActive(t, holderSession, false)
	if m := h.takeOverTheSocket(t, lysWM, os.DevNull); !m.Inactive {
		t.Fatal("a fresh take from logind while the session is inactive was marked active")
	}
}

func TestTheHolderRefusesSessionRequestsBeforeASessionIsOpen(t *testing.T) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_SEQPACKET|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Close(pair[0]); _ = unix.Close(pair[1]) })
	w := &holderWorker{pid: -1, fd: pair[0]}
	h := &holder{current: w, workers: map[int]*holderWorker{w.pid: w}, devices: map[session.Device]heldDevice{}}
	for i, op := range sessionOps {
		if err := h.handle(w, session.HolderMsg{Op: op, ID: uint64(i + 1), Path: os.DevNull}, nil); err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		m, fds, err := session.RecvHolder(pair[1])
		if err != nil {
			t.Fatal(err)
		}
		if m.Op != session.OpReply || len(fds) != 0 || !strings.Contains(m.Err, "before a logind session is open") {
			t.Errorf("%s with no session got %+v with %d fds, want a refusal", op, m, len(fds))
		}
	}
	if err := h.handle(w, session.HolderMsg{Op: session.OpHello, ID: 99}, nil); err != nil {
		t.Fatal(err)
	}
	if m, _, err := session.RecvHolder(pair[1]); err != nil || m.Err != "" || m.Protocol != session.HolderProtocol {
		t.Errorf("hello with no session got %+v, %v; want the protocol", m, err)
	}
}
