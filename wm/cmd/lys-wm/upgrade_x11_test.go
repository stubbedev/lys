package main

import (
	"fmt"
	"image"
	"maps"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/xdisplay"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wm"
	"github.com/stubbedev/lys/wm/third_party/xgb"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

var xDisplayLine = regexp.MustCompile(`listening on \S+ and X display :(\d+) with`)

type xsession struct {
	t        *testing.T
	x        *xgb.Conn
	root     xproto.Window
	atoms    map[string]xproto.Atom
	silent   bool
	requests chan xproto.Atom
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
	conn, err := net.DialTimeout("unix", xdisplay.SocketDir+"/X"+s.xDisplay(), testenv.HangLimit)
	if err != nil {
		s.t.Fatal(err)
	}
	x, err := xgb.NewConnNet(conn)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(x.Close)
	c := &xsession{t: s.t, x: x, root: xproto.Setup(x).DefaultScreen(x).Root, atoms: map[string]xproto.Atom{}}
	for _, name := range []string{"_NET_SUPPORTING_WM_CHECK", "_NET_ACTIVE_WINDOW", "WM_CLASS", "WM_NAME", "WM_TRANSIENT_FOR"} {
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

func (c *xsession) checkWindowCurrent(win xproto.Window) bool {
	c.t.Helper()
	if c.wmCheck() != win {
		return false
	}
	r, err := xproto.GetProperty(c.x, false, win, c.atoms["_NET_SUPPORTING_WM_CHECK"], xproto.AtomWindow, 0, 1).Reply()
	return err == nil && r.ValueLen > 0 && xproto.Window(xgb.Get32(r.Value)) == win
}

func (c *xsession) awaitActive(win xproto.Window) {
	c.t.Helper()
	waittest.Until(c.t, func() bool {
		r, err := xproto.GetProperty(c.x, false, c.root, c.atoms["_NET_ACTIVE_WINDOW"], xproto.AtomWindow, 0, 1).Reply()
		if err != nil {
			c.t.Fatalf("read the active window: %v", err)
		}
		return r.ValueLen > 0 && xproto.Window(xgb.Get32(r.Value)) == win
	}, fmt.Sprintf("the window manager to activate X window %#x", win))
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

func (c *xsession) watch(win xproto.Window) {
	c.t.Helper()
	if err := xproto.ChangeWindowAttributesChecked(c.x, win, xproto.CwEventMask, []uint32{xproto.EventMaskStructureNotify}).Check(); err != nil {
		c.t.Fatal(err)
	}
}

func (c *xsession) drain() []xgb.Event {
	c.t.Helper()
	c.roundtrip()
	var out []xgb.Event
	for {
		ev, err := c.x.PollForEvent()
		if ev == nil && err == nil {
			return out
		}
		if ev != nil {
			out = append(out, ev)
		}
	}
}

func structural(ev xgb.Event, win xproto.Window) string {
	switch e := ev.(type) {
	case xproto.MapNotifyEvent:
		if e.Window == win {
			return "MapNotify"
		}
	case xproto.UnmapNotifyEvent:
		if e.Window == win {
			return "UnmapNotify"
		}
	case xproto.ConfigureNotifyEvent:
		if e.Window == win {
			return fmt.Sprintf("ConfigureNotify %dx%d+%d+%d", e.Width, e.Height, e.X, e.Y)
		}
	}
	return ""
}

func structuralChange(ev xgb.Event, win xproto.Window, geom image.Rectangle) string {
	if e, ok := ev.(xproto.ConfigureNotifyEvent); ok && e.Window == win {
		if image.Rect(int(e.X), int(e.Y), int(e.X)+int(e.Width), int(e.Y)+int(e.Height)) == geom {
			return ""
		}
	}
	return structural(ev, win)
}

func TestAConfigureNotifyAtTheUnchangedGeometryIsNotAStructuralChange(t *testing.T) {
	geom := image.Rect(9, 9, 1911, 1071)
	same := xproto.ConfigureNotifyEvent{Window: 7, X: 9, Y: 9, Width: 1902, Height: 1062}
	if got := structuralChange(same, 7, geom); got != "" {
		t.Errorf("a ConfigureNotify at the unchanged geometry reported %q", got)
	}
	moved := xproto.ConfigureNotifyEvent{Window: 7, X: 8, Y: 9, Width: 1902, Height: 1062}
	if got := structuralChange(moved, 7, geom); got == "" {
		t.Error("a ConfigureNotify at another geometry was not reported")
	}
	unmapped := xproto.UnmapNotifyEvent{Window: 7}
	if got := structuralChange(unmapped, 7, geom); got == "" {
		t.Error("an UnmapNotify was not reported")
	}
}

func (c *xsession) geometry(win xproto.Window) (image.Rectangle, bool) {
	c.t.Helper()
	g, err := xproto.GetGeometry(c.x, xproto.Drawable(win)).Reply()
	if err != nil {
		c.t.Fatalf("read the geometry of window %#x: %v", win, err)
	}
	a, err := xproto.GetWindowAttributes(c.x, win).Reply()
	if err != nil {
		c.t.Fatalf("read the attributes of window %#x: %v", win, err)
	}
	return image.Rect(int(g.X), int(g.Y), int(g.X)+int(g.Width), int(g.Y)+int(g.Height)), a.MapState == xproto.MapStateViewable
}

func (c *xsession) order(want ...xproto.Window) []xproto.Window {
	c.t.Helper()
	tree, err := xproto.QueryTree(c.x, c.root).Reply()
	if err != nil {
		c.t.Fatalf("list the root's windows: %v", err)
	}
	var out []xproto.Window
	for _, w := range tree.Children {
		if slices.Contains(want, w) {
			out = append(out, w)
		}
	}
	return out
}

func (c *xsession) transient(win, parent xproto.Window) {
	c.t.Helper()
	b := make([]byte, 4)
	xgb.Put32(b, uint32(parent))
	xproto.ChangeProperty(c.x, xproto.PropModeReplace, win, c.atoms["WM_TRANSIENT_FOR"], xproto.AtomWindow, 32, 1, b)
}

func (c *xsession) override(class, title string) xproto.Window {
	c.t.Helper()
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	xproto.CreateWindow(c.x, screen.RootDepth, win, c.root, 10, 10, 30, 20, 0, xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel|xproto.CwOverrideRedirect, []uint32{0x0000ff, 1})
	classes := []byte(class + "\x00" + class + "\x00")
	xproto.ChangeProperty(c.x, xproto.PropModeReplace, win, c.atoms["WM_CLASS"], xproto.AtomString, 8, uint32(len(classes)), classes)
	xproto.ChangeProperty(c.x, xproto.PropModeReplace, win, c.atoms["WM_NAME"], xproto.AtomString, 8, uint32(len(title)), []byte(title))
	xproto.MapWindow(c.x, win)
	return win
}

func (s *running) xwaylandPid(display string) int {
	s.t.Helper()
	procs, err := s.processes()
	if err != nil {
		s.t.Fatal(err)
	}
	parents := map[int]int{}
	for _, p := range procs {
		if filepath.Base(p.exe) == "Xwayland" && len(p.args) > 1 && p.args[1] == ":"+display {
			parents[p.pid] = p.parent
		}
	}
	found := 0
	for _, pid := range slices.Sorted(maps.Keys(parents)) {
		if _, forked := parents[parents[pid]]; forked {
			continue
		}
		if found != 0 {
			s.t.Fatalf("Xwayland runs twice on :%s, as pids %d and %d", display, found, pid)
		}
		found = pid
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
	check := x.managed()
	display := s.xDisplay()
	pid := s.xwaylandPid(display)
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
	if got := s.xwaylandPid(display); got != pid {
		t.Fatalf("Xwayland runs as pid %d after the upgrade, want %d kept", got, pid)
	}
	if !x.checkWindowCurrent(check) {
		t.Fatalf("the window manager's check window is %#x after the upgrade, want %#x retained\n%s", x.wmCheck(), check, s.log())
	}
	x.send("after", "mapped after the upgrade", true)
	s.windowTitled("mapped after the upgrade")
}

func TestAnUpgradeKeepsAnXClientWithAWindowInPlace(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	check := x.managed()
	display := s.xDisplay()
	pid := s.xwaylandPid(display)
	win := x.send("XTerm", "kept across the upgrade", true)
	s.windowTitled("kept across the upgrade")
	if err := s.client().Dispatch(t.Context(), "movetoworkspace 2 follow"); err != nil {
		t.Fatal(err)
	}
	if err := s.client().Dispatch(t.Context(), "togglefloating"); err != nil {
		t.Fatal(err)
	}
	if err := s.client().Dispatch(t.Context(), "fullscreen on"); err != nil {
		t.Fatal(err)
	}
	waittest.Until(t, func() bool {
		for _, w := range s.windows() {
			return w.Title == "kept across the upgrade" && w.Workspace == 2 && w.Floating && w.Fullscreen && w.Focused
		}
		return false
	}, "the X window placed, floated, fullscreen and focused")
	rootGeom, _ := x.geometry(x.root)
	waittest.Until(t, func() bool {
		g, mapped := x.geometry(win)
		return mapped && g == rootGeom
	}, "the X window fullscreen at the output's size")
	before := s.windows()[0]
	geom, mapped := x.geometry(win)
	if !mapped {
		t.Fatal("the X window is not mapped before the upgrade")
	}
	x.watch(win)
	_ = x.drain()
	for i := range 2 {
		if _, err := s.upgrade(buildCopy(t, binary)); err != nil {
			t.Fatalf("upgrade %d: %v\n%s", i, err, s.log())
		}
		if got := s.xwaylandPid(display); got != pid {
			t.Fatalf("upgrade %d: Xwayland runs as pid %d, want %d kept", i, got, pid)
		}
		if !x.checkWindowCurrent(check) {
			t.Fatalf("upgrade %d: the window manager's check window is %#x, want %#x retained\n%s", i, x.wmCheck(), check, s.log())
		}
		after := s.windows()
		if len(after) != 1 || after[0].ID != before.ID || after[0].Workspace != before.Workspace || after[0].Rect != before.Rect || after[0].Floating != before.Floating || after[0].Fullscreen != before.Fullscreen || after[0].Focused != before.Focused || after[0].Title != before.Title {
			t.Fatalf("upgrade %d: window %+v, was %+v\n%s", i, after, before, s.log())
		}
		gotGeom, gotMapped := x.geometry(win)
		if !gotMapped || gotGeom != geom {
			t.Fatalf("upgrade %d: X window is %v at %v, want mapped at %v", i, gotMapped, gotGeom, geom)
		}
		for _, ev := range x.drain() {
			if what := structuralChange(ev, win, geom); what != "" {
				t.Fatalf("upgrade %d: the X client saw %s", i, what)
			}
		}
	}
}

func TestAnUpgradeKeepsSeveralXWindowsAndTheirStacking(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	main := x.send("Main", "main window", true)
	dialog := x.send("Dialog", "transient dialog", true)
	x.transient(dialog, main)
	s.windowTitled("main window")
	s.windowTitled("transient dialog")
	var mainID wm.WindowID
	waittest.Until(t, func() bool {
		floated := false
		for _, w := range s.windows() {
			switch w.Title {
			case "main window":
				mainID = w.ID
			case "transient dialog":
				floated = w.Floating
			}
		}
		return floated && mainID != 0
	}, "the transient dialog floated")
	x.awaitActive(dialog)
	menu := x.override("Menu", "override menu")
	x.roundtrip()
	if err := s.client().Dispatch(t.Context(), wm.FocusWindowAction{ID: mainID}.String()); err != nil {
		t.Fatalf("focus the main window: %v", err)
	}
	x.awaitActive(main)
	order := x.order(main, dialog, menu)
	if want := []xproto.Window{dialog, menu, main}; !slices.Equal(order, want) {
		t.Fatalf("the X windows stack as %v before the upgrade, want %v: the main window raised over the menu mapped after it", order, want)
	}
	for _, w := range []xproto.Window{main, dialog, menu} {
		x.watch(w)
	}
	_ = x.drain()
	if _, err := s.upgrade(buildCopy(t, binary)); err != nil {
		t.Fatalf("upgrade: %v\n%s", err, s.log())
	}
	titles := map[string]bool{}
	for _, w := range s.windows() {
		titles[w.Title] = true
	}
	for _, title := range []string{"main window", "transient dialog"} {
		if !titles[title] {
			t.Fatalf("the upgrade lost the window %q: %+v", title, s.windows())
		}
	}
	if got := x.order(main, dialog, menu); !slices.Equal(got, order) {
		t.Fatalf("the X windows stack as %v after the upgrade, were %v", got, order)
	}
	for _, w := range []xproto.Window{main, dialog, menu} {
		geom, mapped := x.geometry(w)
		if !mapped {
			t.Fatalf("window %#x is unmapped after the upgrade", w)
		}
		for _, ev := range x.drain() {
			if what := structuralChange(ev, w, geom); what != "" {
				t.Fatalf("window %#x saw %s", w, what)
			}
		}
	}
}

func TestXWindowsMadeOrRaisedWhileTheTakeoverWaitsStayAboveTheCarriedOnes(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "takeover-gate")
	if err := unix.Mkfifo(gate, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(takeoverGateEnv, gate)
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	main := x.send("Main", "main window", true)
	dialog := x.send("Dialog", "transient dialog", true)
	s.windowTitled("main window")
	s.windowTitled("transient dialog")
	x.awaitActive(dialog)
	menu := x.override("Menu", "override menu")
	x.roundtrip()
	if got, want := x.order(main, dialog, menu), []xproto.Window{main, dialog, menu}; !slices.Equal(got, want) {
		t.Fatalf("the X windows stack as %v before the upgrade, want %v", got, want)
	}
	next := buildCopy(t, binary)
	type upgraded struct {
		result wmipc.UpgradeResult
		err    error
	}
	done := make(chan upgraded, 1)
	go func() {
		result, err := s.upgrade(next)
		done <- upgraded{result, err}
	}()
	opened, err := os.OpenFile(gate, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	attrs, err := xproto.GetWindowAttributes(x.x, x.root).Reply()
	if err != nil {
		t.Fatal(err)
	}
	if attrs.AllEventMasks&xproto.EventMaskSubstructureRedirect != 0 {
		t.Fatal("a window manager redirects the root while the takeover waits at its gate")
	}
	xproto.ConfigureWindow(x.x, main, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
	late := x.override("Late", "made while the takeover waits")
	x.roundtrip()
	gap := []xproto.Window{dialog, menu, main, late}
	if got := x.order(main, dialog, menu, late); !slices.Equal(got, gap) {
		t.Fatalf("the X windows stack as %v in the gap, want %v", got, gap)
	}
	if _, err := opened.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, done, "the upgrade"); got.err != nil || got.result.Refused != "" {
		t.Fatalf("upgrade: %+v\n%s", got, s.log())
	}
	if got := x.order(main, dialog, menu, late); !slices.Equal(got, gap) {
		t.Fatalf("the X windows stack as %v after the upgrade, want %v: what was made or raised in the gap stays above the carried windows", got, gap)
	}
}

func TestAFailedUpgradeWithAnXWindowLeavesItAlone(t *testing.T) {
	binary := buildLysWM(t)
	s := startWithXwayland(t, binary, "")
	x := s.xDial()
	x.managed()
	win := x.send("XTerm", "kept through a failed upgrade", true)
	s.windowTitled("kept through a failed upgrade")
	before := s.windows()[0]
	geom := image.Rect(before.Rect.X, before.Rect.Y, before.Rect.X+before.Rect.Width, before.Rect.Y+before.Rect.Height)
	waittest.Until(t, func() bool {
		g, mapped := x.geometry(win)
		return mapped && g == geom
	}, "the X window mapped where lys-wm places it")
	x.watch(win)
	_ = x.drain()
	next := buildCopy(t, binary)
	wrapper := script(t, `case "$1" in --handover-info) exec `+next+` "$@";; esac
XDG_RUNTIME_DIR= exec `+next+` "$@"
`)
	if _, err := s.upgrade(wrapper); err == nil || !strings.Contains(err.Error(), "keeps running") {
		t.Fatalf("a binary that fails after adopting the display: %v\n%s", err, s.log())
	}
	after := s.windows()
	if len(after) != 1 || after[0].ID != before.ID || after[0].Rect != before.Rect || after[0].Workspace != before.Workspace {
		t.Fatalf("after the failed upgrade the windows are %+v, were %+v\n%s", after, before, s.log())
	}
	gotGeom, gotMapped := x.geometry(win)
	if !gotMapped || gotGeom != geom {
		t.Fatalf("after the failed upgrade the X window is %v at %v, want mapped at %v", gotMapped, gotGeom, geom)
	}
	for _, ev := range x.drain() {
		if what := structuralChange(ev, win, geom); what != "" {
			t.Fatalf("the X client saw %s during the failed upgrade", what)
		}
	}
	if _, err := s.upgrade(next); err != nil {
		t.Fatalf("an upgrade after the failure: %v\n%s", err, s.log())
	}
	s.windowTitled("kept through a failed upgrade")
	gotGeom, gotMapped = x.geometry(win)
	if !gotMapped || gotGeom != geom {
		t.Fatalf("after the later upgrade the X window is %v at %v, want mapped at %v", gotMapped, gotGeom, geom)
	}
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
