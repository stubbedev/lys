package xdisplay_test

import (
	"testing"

	"github.com/stubbedev/lys/lib/xdisplay"
)

func TestTheFilesOfADisplay(t *testing.T) {
	n := xdisplay.Number(12)
	if n.String() != ":12" || n.LockName() != ".X12-lock" || n.SocketName() != "X12" {
		t.Errorf("display 12 is %s with the lock %s and the socket %s", n, n.LockName(), n.SocketName())
	}
	if xdisplay.SocketDir != "/tmp/.X11-unix" || xdisplay.Root() != "/tmp" {
		t.Errorf("sockets in %s, locks in %s", xdisplay.SocketDir, xdisplay.Root())
	}
}

func TestParseReadsADisplay(t *testing.T) {
	for display, want := range map[string]xdisplay.Number{":0": 0, ":1": 1, ":1.0": 1, "host:10.2": 10, "unix:3": 3} {
		if n, err := xdisplay.Parse(display); err != nil || n != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", display, n, err, want)
		}
	}
	for _, display := range []string{"", "0", ":", ":x", ":-1", ":1x", ":99999999999", "host"} {
		if n, err := xdisplay.Parse(display); err == nil {
			t.Errorf("Parse(%q) = %v, want an error", display, n)
		}
	}
}

func TestOfLockReadsOnlyALocksName(t *testing.T) {
	for name, want := range map[string]xdisplay.Number{".X0-lock": 0, ".X1-lock": 1, ".X42-lock": 42} {
		if n, ok := xdisplay.OfLock(name); !ok || n != want {
			t.Errorf("OfLock(%q) = %v, %v; want %v", name, n, ok, want)
		}
	}
	for _, name := range []string{"", ".X", ".X-lock", ".X11-unix", ".X01-lock", ".X-1-lock", ".X+1-lock", ".X1-lock2", "X1-lock", ".X1-lock.stale.7", ".X99999999999-lock"} {
		if n, ok := xdisplay.OfLock(name); ok {
			t.Errorf("OfLock(%q) = %v, want none", name, n)
		}
	}
}
