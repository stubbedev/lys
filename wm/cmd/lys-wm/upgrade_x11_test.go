package main

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

var xDisplayLine = regexp.MustCompile(`listening on \S+ and X display :(\d+) with`)

type xsession struct {
	t     *testing.T
	x     *xgb.Conn
	root  xproto.Window
	atoms map[string]xproto.Atom
}

func (s *running) xDisplay() string {
	s.t.Helper()
	var n string
	waittest.Until(s.t, func() bool {
		m := xDisplayLine.FindStringSubmatch(s.log())
		if m == nil {
			return false
		}
		n = m[1]
		return true
	}, "lys-wm to name its X display")
	return n
}

func (s *running) xDial() *xsession {
	s.t.Helper()
	conn, err := net.DialTimeout("unix", "/tmp/.X11-unix/X"+s.xDisplay(), testenv.HangLimit)
	if err != nil {
		s.t.Fatal(err)
	}
	x, err := xgb.NewConnNet(conn)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(x.Close)
	c := &xsession{t: s.t, x: x, root: xproto.Setup(x).DefaultScreen(x).Root, atoms: map[string]xproto.Atom{}}
	for _, name := range []string{"_NET_SUPPORTING_WM_CHECK", "WM_CLASS", "WM_NAME"} {
		r, err := xproto.InternAtom(x, false, uint16(len(name)), name).Reply()
		if err != nil {
			s.t.Fatal(err)
		}
		c.atoms[name] = r.Atom
	}
	return c
}

func (c *xsession) wmCheck() xproto.Window {
	c.t.Helper()
	r, err := xproto.GetProperty(c.x, false, c.root, c.atoms["_NET_SUPPORTING_WM_CHECK"], xproto.AtomWindow, 0, 1).Reply()
	if err != nil {
		c.t.Fatalf("read the window manager's window: %v", err)
	}
	if r.ValueLen == 0 {
		return 0
	}
	return xproto.Window(xgb.Get32(r.Value))
}

func (c *xsession) managed() xproto.Window {
	c.t.Helper()
	var check xproto.Window
	waittest.Until(c.t, func() bool {
		check = c.wmCheck()
		return check != 0
	}, "a window manager on Xwayland")
	return check
}

func (c *xsession) send(class, title string, mapped bool) xproto.Window {
	c.t.Helper()
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	classes := []byte(class + "\x00" + class + "\x00")
	xproto.CreateWindow(c.x, screen.RootDepth, win, c.root, 0, 0, 40, 30, 0, xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel, []uint32{0x00ff00})
	xproto.ChangeProperty(c.x, xproto.PropModeReplace, win, c.atoms["WM_CLASS"], xproto.AtomString, 8, uint32(len(classes)), classes)
	xproto.ChangeProperty(c.x, xproto.PropModeReplace, win, c.atoms["WM_NAME"], xproto.AtomString, 8, uint32(len(title)), []byte(title))
	if mapped {
		xproto.MapWindow(c.x, win)
	}
	return win
}

func (c *xsession) roundtrip() {
	c.t.Helper()
	if _, err := xproto.GetInputFocus(c.x).Reply(); err != nil {
		c.t.Fatalf("a round trip to Xwayland: %v", err)
	}
}

func xwaylandPid(t *testing.T, display string) int {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		exe, err := os.Readlink(filepathProcExe(pid))
		if err != nil || filepath.Base(exe) != "Xwayland" {
			continue
		}
		cmdline, err := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if err != nil {
			continue
		}
		if args := strings.Split(string(cmdline), "\x00"); len(args) > 1 && args[1] == ":"+display {
			if found != 0 {
				t.Fatalf("Xwayland runs twice on :%s, as pids %d and %d", display, found, pid)
			}
			found = pid
		}
	}
	return found
}

func (s *running) windowTitled(title string) {
	s.t.Helper()
	waittest.Until(s.t, func() bool {
		for _, w := range s.windows() {
			if w.Title == title {
				return true
			}
		}
		return false
	}, "the X window "+strconv.Quote(title)+" managed by lys-wm")
}

func TestUpgradeKeepsXwaylandAndItsWindowlessClients(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	display := s.xDisplay()
	pid := xwaylandPid(t, display)
	if pid == 0 {
		t.Fatalf("no Xwayland runs on :%s", display)
	}
	gone := x.send("before", "mapped before the upgrade", true)
	s.windowTitled("mapped before the upgrade")
	if err := xproto.DestroyWindowChecked(x.x, gone).Check(); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool { return len(s.windows()) == 0 }, "the destroyed X window to leave lys-wm")

	result, err := s.upgrade(buildCopy(t, binary))
	if err != nil || result.Refused != "" {
		t.Fatalf("upgrade with a windowless X client: %+v, %v\n%s", result, err, s.log())
	}
	if result.Clients != 1 {
		t.Fatalf("the upgrade kept %d Wayland clients, want Xwayland's", result.Clients)
	}
	x.roundtrip()
	if got := xwaylandPid(t, display); got != pid {
		t.Fatalf("Xwayland runs as pid %d after the upgrade, want %d kept", got, pid)
	}
	x.send("after", "mapped after the upgrade", true)
	s.windowTitled("mapped after the upgrade")
}

func TestAnXClientWithAWindowRefusesTheUpgradeAloneAndXwaylandMovesOnceItLeaves(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	bell := s.xDial()
	bell.managed()
	display := s.xDisplay()
	pid := xwaylandPid(t, display)
	hiding := s.xDial()
	hiding.send("Hidden", "hidden", false)
	hiding.roundtrip()
	next := buildCopy(t, binary)

	result, err := s.upgrade(next)
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	self := strconv.Itoa(os.Getpid())
	if !strings.Contains(result.Refused, "the X11 client Hidden (pid "+self+") with a window is connected and cannot be kept") || strings.Contains(result.Refused, "without a window") {
		t.Fatalf("an upgrade with a windowed and a windowless X client: %+v, want it refused naming only the windowed one", result)
	}
	bell.roundtrip()
	bell.send("refused", "mapped after the refusal", true)
	s.windowTitled("mapped after the refusal")

	hiding.x.Close()
	bell.x.Close()
	moving := s.xDial()
	waittest.Until(t, func() bool {
		result, err = s.upgrade(next)
		return err != nil || result.Refused == ""
	}, "an upgrade once the client with a window left")
	if err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	if got := xwaylandPid(t, display); got != pid {
		t.Fatalf("Xwayland runs as pid %d after the upgrade, want %d kept", got, pid)
	}
	moving.send("moved", "mapped after the second upgrade", true)
	s.windowTitled("mapped after the second upgrade")
}

func TestAnXWindowMappedWhileTheSessionMovesIsManagedByTheNewLysWM(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	next := buildCopy(t, binary)
	type upgraded struct {
		refused string
		err     error
	}
	done := make(chan upgraded, 1)
	go func() {
		result, err := s.upgrade(next)
		done <- upgraded{result.Refused, err}
	}()
	waittest.Until(t, func() bool { return strings.Count(s.log(), "lys-wm: listening on") == 2 }, "the new lys-wm to start")
	x.send("moving", "mapped while the session moves", true)
	if got := waittest.For(t, done, "the upgrade"); got.err != nil || got.refused != "" {
		t.Fatalf("upgrade: %+v\n%s", got, s.log())
	}
	s.windowTitled("mapped while the session moves")
}
