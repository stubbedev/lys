package harness

import (
	"encoding/binary"
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xwayland"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const xIdleGrace = time.Minute

func startXwaylandIdle(t *testing.T) *Harness {
	t.Helper()
	testenv.Require(t, xwayland.Path(os.Getenv))
	report := func(err error) { t.Errorf("xwayland reported: %v", err) }
	return start(t, setup{open: softBackend, configure: func(*compositor.Config) {}, traced: true, xwayland: report, xIdle: xIdleGrace}, small)
}

func (h *Harness) xPrograms() ([]xwayland.Program, int, error) {
	h.t.Helper()
	var programs []xwayland.Program
	var pid int
	var err error
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		programs, err = h.xwayland.Programs()
		pid = h.xwayland.Pid()
		return nil
	})
	return programs, pid, err
}

func (h *Harness) xServing(what string, want ...xwayland.Program) int {
	h.t.Helper()
	var pid int
	h.Eventually(what, func(*headless.Backend, *compositor.Compositor) bool {
		programs, err := h.xwayland.Programs()
		pid = h.xwayland.Pid()
		return err == nil && h.xwayland.Running() && slices.Equal(programs, want)
	})
	return pid
}

func (h *Harness) xStillServing(pid int, why string, want ...xwayland.Program) {
	h.t.Helper()
	programs, now, err := h.xPrograms()
	if err != nil || now != pid || !slices.Equal(programs, want) {
		h.t.Fatalf("%s: Xwayland pid %d serving %v (%v), want pid %d serving %v", why, now, programs, err, pid, want)
	}
}

func (c *xclient) hidden(class string, pid uint32) xproto.Window {
	c.t.Helper()
	c.intern("_NET_WM_PID")
	win, err := xproto.NewWindowId(c.x)
	if err != nil {
		c.t.Fatal(err)
	}
	screen := xproto.Setup(c.x).DefaultScreen(c.x)
	value := []byte(class + "\x00" + class + "\x00")
	for _, ck := range []interface{ Check() error }{
		xproto.CreateWindowChecked(c.x, screen.RootDepth, win, c.root, 0, 0, 10, 10, 0, xproto.WindowClassInputOutput, screen.RootVisual, 0, nil),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atoms["WM_CLASS"], xproto.AtomString, 8, uint32(len(value)), value),
		xproto.ChangePropertyChecked(c.x, xproto.PropModeReplace, win, c.atoms["_NET_WM_PID"], xproto.AtomCardinal, 32, 1, binary.LittleEndian.AppendUint32(nil, pid)),
	} {
		if err := ck.Check(); err != nil {
			c.t.Fatal(err)
		}
	}
	return win
}

func (c *xclient) destroy(win xproto.Window) {
	c.t.Helper()
	if err := xproto.DestroyWindowChecked(c.x, win).Check(); err != nil {
		c.t.Fatal(err)
	}
}

func (c *xclient) disconnected() {
	c.t.Helper()
	ended := make(chan struct{})
	go func() {
		for {
			if ev, err := c.x.WaitForEvent(); ev == nil && err == nil {
				close(ended)
				return
			}
		}
	}()
	waittest.For(c.t, ended, "the X connection to end")
}

func TestAnXwaylandServingOnlyWindowlessClientsStopsAfterItsGraceAndTheNextXClientStartsItAgain(t *testing.T) {
	t.Parallel()
	h := startXwaylandIdle(t)
	bell := xDial(t, h)
	pid := h.xServing("Xwayland up, serving a client without windows")
	h.Advance(xIdleGrace / 2)
	h.xStillServing(pid, "half the grace in")
	h.Advance(xIdleGrace)
	h.Eventually("the idle Xwayland stopped", func(*headless.Backend, *compositor.Compositor) bool {
		return !h.xwayland.Running() && h.xwayland.Pid() == 0
	})
	bell.disconnected()
	again := xDial(t, h)
	if restarted := h.xServing("Xwayland started again by the next X client"); restarted == pid {
		t.Fatalf("Xwayland kept pid %d across its stop", pid)
	}
	win := again.window(image.Rect(0, 0, 40, 30), 0x00ff00, false, map[string][]byte{"WM_CLASS": []byte("again\x00Again\x00")})
	h.Eventually("the restarted Xwayland's window managed", func(_ *headless.Backend, c *compositor.Compositor) bool {
		return len(windowsOf(c)) == 1
	})
	again.destroy(win)
}

func TestAnXwaylandKeepsRunningWhileAnyProgramHoldsAWindowMappedOrNot(t *testing.T) {
	t.Parallel()
	h := startXwaylandIdle(t)
	hiding := xDial(t, h)
	hidden := hiding.hidden("Hidden", 4242)
	hiddenProgram := xwayland.Program{Class: xwayland.Class{Instance: "Hidden", Class: "Hidden"}, Pid: 4242}
	pid := h.xServing("the program with an unmapped window named", hiddenProgram)
	h.Advance(10 * xIdleGrace)
	h.xStillServing(pid, "an unmapped window long past the grace", hiddenProgram)

	showing := xDial(t, h)
	shown := showing.window(image.Rect(0, 0, 40, 30), 0xff0000, false, map[string][]byte{"WM_CLASS": []byte("shown\x00Shown\x00"), "WM_NAME": []byte("a title")})
	shownProgram := xwayland.Program{Class: xwayland.Class{Instance: "shown", Class: "Shown"}, Title: "a title"}
	h.xServing("both programs named in the order they connected", hiddenProgram, shownProgram)
	hiding.destroy(hidden)
	h.xServing("the program whose window is mapped", shownProgram)
	h.Advance(10 * xIdleGrace)
	h.xStillServing(pid, "a mapped window long past the grace", shownProgram)

	showing.destroy(shown)
	h.xServing("no program once the last window is gone")
	h.Advance(xIdleGrace / 2)
	again := hiding.hidden("Again", 7)
	againProgram := xwayland.Program{Class: xwayland.Class{Instance: "Again", Class: "Again"}, Pid: 7}
	h.xServing("a window opened within the grace", againProgram)
	h.Advance(xIdleGrace)
	h.xStillServing(pid, "a window opened within the grace starts it over", againProgram)

	hiding.destroy(again)
	h.xServing("no program again")
	h.Advance(xIdleGrace + time.Second)
	h.Eventually("Xwayland stopped a grace after the last window", func(*headless.Backend, *compositor.Compositor) bool {
		return h.xwayland.Pid() == 0
	})
	hiding.disconnected()
	showing.disconnected()
}
