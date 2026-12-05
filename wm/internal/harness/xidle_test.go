package harness

import (
	"encoding/binary"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/xwayland"
	"github.com/stubbedev/lys/wm/third_party/xgb/xproto"
)

const (
	xIdleGrace  = time.Minute
	xIdleChecks = 5
)

func startXwaylandIdle(t *testing.T) *Harness {
	t.Helper()
	testenv.Require(t, xwayland.Path(os.Getenv))
	report := func(err error) { t.Errorf("xwayland reported: %v", err) }
	return start(t, setup{open: softBackend, configure: func(*compositor.Config) {}, traced: true, xwayland: report, xIdle: xIdleGrace}, small)
}

type xIdleState struct {
	pid    int
	checks int
	idle   bool
}

func (h *Harness) xIdle() xIdleState {
	h.t.Helper()
	var st xIdleState
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		st.pid = h.xwayland.Pid()
		st.checks, st.idle = h.xwayland.Idle()
		return nil
	})
	return st
}

func (h *Harness) xCheck() xIdleState {
	h.t.Helper()
	before := h.xIdle()
	if before.pid == 0 {
		return before
	}
	h.Advance(xIdleGrace)
	var st xIdleState
	h.Eventually("Xwayland checked for X clients once more, or stopped", func(*headless.Backend, *compositor.Compositor) bool {
		st.pid = h.xwayland.Pid()
		st.checks, st.idle = h.xwayland.Idle()
		return st.pid != before.pid || st.checks > before.checks
	})
	return st
}

type xStopped struct {
	clients []xwayland.Client
	err     error
}

func (h *Harness) xStopIdle() xStopped {
	h.t.Helper()
	answered := make(chan xStopped, 1)
	h.Do(func(*headless.Backend, *compositor.Compositor) error {
		return h.xwayland.StopIdle(func(clients []xwayland.Client, err error) error {
			answered <- xStopped{clients, err}
			return nil
		})
	})
	return waittest.For(h.t, answered, "Xwayland stopped or the X clients that keep it named")
}

func (h *Harness) xClients(what string) []xwayland.Client {
	h.t.Helper()
	var got xStopped
	waittest.Until(h.t, func() bool {
		got = h.xStopIdle()
		return got.err == nil || !strings.Contains(got.err.Error(), "is starting")
	}, what)
	if got.err != nil {
		h.t.Fatalf("%s: %v", what, got.err)
	}
	return got.clients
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

func TestAWindowlessXClientKeepsXwaylandUntilItLeavesThenXwaylandStopsAfterItsGraceAndTheNextXClientStartsItAgain(t *testing.T) {
	t.Parallel()
	h := startXwaylandIdle(t)
	bell := xDial(t, h)
	self := int32(os.Getpid())
	if got, want := h.xClients("the windowless client named"), []xwayland.Client{{Pid: self}}; !slices.Equal(got, want) {
		t.Fatalf("Xwayland serves %+v, want %+v", got, want)
	}
	pid := h.xIdle().pid
	for i := range xIdleChecks {
		if st := h.xCheck(); st.pid != pid || st.idle {
			t.Fatalf("check %d with a windowless client connected: Xwayland pid %d idle %v, want pid %d serving it", i+1, st.pid, st.idle, pid)
		}
	}

	bell.x.Close()
	var idled bool
	for range xIdleChecks {
		st := h.xCheck()
		if st.pid == 0 {
			break
		}
		if st.pid != pid {
			t.Fatalf("Xwayland pid %d, want %d until it stops", st.pid, pid)
		}
		idled = idled || st.idle
	}
	if st := h.xIdle(); st.pid != 0 || !idled {
		t.Fatalf("Xwayland pid %d after %d checks without a client, seen idle first %v; want it stopped one check after it was first found idle", st.pid, xIdleChecks, idled)
	}

	again := xDial(t, h)
	h.Eventually("Xwayland started again by the next X client", func(*headless.Backend, *compositor.Compositor) bool {
		return h.xwayland.Running() && h.xwayland.Pid() != 0
	})
	if restarted := h.xIdle().pid; restarted == pid {
		t.Fatalf("Xwayland kept pid %d across its stop", pid)
	}
	win := again.window(image.Rect(0, 0, 40, 30), 0x00ff00, false, map[string][]byte{"WM_CLASS": []byte("again\x00Again\x00")})
	h.Eventually("the restarted Xwayland's window managed", func(_ *headless.Backend, c *compositor.Compositor) bool {
		return len(windowsOf(c)) == 1
	})
	again.destroy(win)
}

func TestStoppingAnIdleXwaylandNamesEveryClientThatKeepsItAndStopsItOnceNoneIsLeft(t *testing.T) {
	t.Parallel()
	h := startXwaylandIdle(t)
	hiding := xDial(t, h)
	hiding.hidden("Hidden", 4242)
	bell := xDial(t, h)
	self := int32(os.Getpid())
	want := []xwayland.Client{{Pid: self, Window: true, Class: xwayland.Class{Instance: "Hidden", Class: "Hidden"}}, {Pid: self}}
	var got []xwayland.Client
	waittest.Until(t, func() bool {
		got = h.xClients("the clients named")
		return slices.Equal(got, want)
	}, "the client with an unmapped window and the windowless one named")
	pid := h.xIdle().pid
	if st := h.xIdle(); st.pid != pid || pid == 0 {
		t.Fatalf("Xwayland pid %d after naming its clients, want %d still running", st.pid, pid)
	}

	hiding.x.Close()
	waittest.Until(t, func() bool {
		got = h.xClients("the clients left named")
		return slices.Equal(got, want[1:])
	}, "only the windowless client named once the other left")
	if st := h.xIdle(); st.pid != pid {
		t.Fatalf("Xwayland pid %d with a windowless client left, want %d", st.pid, pid)
	}

	bell.x.Close()
	waittest.Until(t, func() bool {
		return len(h.xClients("no client left")) == 0
	}, "Xwayland stopped once no client was left")
	if st := h.xIdle(); st.pid != 0 {
		t.Fatalf("Xwayland pid %d after it was stopped, want none", st.pid)
	}
	if got := h.xClients("a stopped Xwayland"); len(got) != 0 {
		t.Fatalf("a stopped Xwayland names %+v", got)
	}

	xDial(t, h)
	h.Eventually("the next X client started Xwayland again", func(*headless.Backend, *compositor.Compositor) bool {
		return h.xwayland.Running() && h.xwayland.Pid() != pid
	})
}
